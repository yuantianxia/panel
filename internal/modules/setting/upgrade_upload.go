// upgrade_upload.go —— 手动上传 CNB 构建二进制升级：SHA256 + ELF 架构校验通过后走统一备份/原子替换/重启链路。
package setting

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"runtime"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
)

const maxUpgradeUploadBytes int64 = 600 << 20 // 600 MiB（原始包与解压后包各自上限）

func isHexSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9') && !(r >= 'a' && r <= 'f') && !(r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

func elfMachineForArch(goarch string) uint16 {
	switch goarch {
	case "amd64":
		return 62 // EM_X86_64
	case "arm64":
		return 183 // EM_AARCH64
	case "386":
		return 3 // EM_386
	case "arm":
		return 40 // EM_ARM
	}
	return 0
}

// checkELFForArch 校验文件为 ELF 可执行文件且目标机器架构与当前面板一致，防止误传脚本/文本/异架构包变砖。
func checkELFForArch(f *os.File, goarch string) error {
	var hdr [20]byte
	if _, err := f.ReadAt(hdr[:], 0); err != nil {
		return fmt.Errorf("文件不足 ELF 头大小（%v），不是有效的 Linux 二进制", err)
	}
	if hdr[0] != 0x7f || hdr[1] != 'E' || hdr[2] != 'L' || hdr[3] != 'F' {
		return fmt.Errorf("文件缺少 ELF 魔数（非 ELF 可执行文件）")
	}
	want := elfMachineForArch(goarch)
	if want == 0 {
		return nil
	}
	var machine uint16
	switch hdr[5] {
	case 1:
		machine = binary.LittleEndian.Uint16(hdr[18:20])
	case 2:
		machine = binary.BigEndian.Uint16(hdr[18:20])
	default:
		return fmt.Errorf("未知 ELF 字节序标识 %d", hdr[5])
	}
	if machine != want {
		return fmt.Errorf("二进制目标机器类型 %d 与当前面板架构 %s（期望 %d）不符", machine, goarch, want)
	}
	return nil
}

// readSmallPart 读取文本/manifest 小部件并限制大小，防止内存被撑大。
func readSmallPart(part *multipart.Part, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(part, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("表单部件超出大小上限")
	}
	return b, nil
}

func (m *Module) upgradeUpload(c *gin.Context) {
	// 外层路由已豁免全局 64MiB body 限制，这里独立限制整个 multipart 请求体（含 1MiB 边界/字段余量）。
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUpgradeUploadBytes+(1<<20))
	mr, err := c.Request.MultipartReader()
	if err != nil {
		core.Err(c, 400, "请求须为 multipart/form-data")
		return
	}
	if !m.upProgress.tryStart() {
		core.Err(c, 409, "已有升级任务在进行中，请等待其完成后再试")
		return
	}

	// 单遍流式解析 multipart：file 直接写临时文件，避免 Gin ParseMultipartForm 再落盘一份 /tmp/multipart-*。
	var sha, version string
	var mfBytes []byte
	var rawTmp *os.File
	var binTmp *os.File
	handedOff := false
	defer func() {
		if rawTmp != nil {
			_ = rawTmp.Close()
			_ = os.Remove(rawTmp.Name())
		}
		if binTmp != nil && !handedOff {
			_ = binTmp.Close()
			_ = os.Remove(binTmp.Name())
		}
	}()
	fail := func(msg string) {
		m.upProgress.fail(msg)
		core.Err(c, 400, msg)
	}

	for {
		part, perr := mr.NextPart()
		if perr == io.EOF {
			break
		}
		if perr != nil {
			msg := "解析上传表单失败: " + perr.Error()
			if strings.Contains(perr.Error(), "request body too large") {
				msg = "上传请求超过大小上限（600 MB）"
			}
			fail(msg)
			return
		}
		name := part.FormName()
		switch name {
		case "file":
			if rawTmp != nil {
				part.Close()
				fail("不能重复上传多个二进制文件")
				return
			}
			f, ferr := os.CreateTemp("", "clupanel-upgrade-upload-raw-*")
			if ferr != nil {
				part.Close()
				fail("创建临时文件失败: " + ferr.Error())
				return
			}
			rawTmp = f
			n, cerr := io.Copy(f, io.LimitReader(part, maxUpgradeUploadBytes+1))
			if cerr == nil {
				// 排空本部件剩余字节（受外层 MaxBytesReader 约束），避免提前中断请求体触发客户端连接错误。
				_, _ = io.Copy(io.Discard, part)
			}
			_ = f.Sync()
			part.Close()
			if cerr != nil {
				fail("写入上传临时文件失败: " + cerr.Error())
				return
			}
			if n > maxUpgradeUploadBytes {
				fail("上传文件超过大小上限（600 MB）")
				return
			}
		case "sha256":
			b, rerr := readSmallPart(part, 256)
			part.Close()
			if rerr != nil {
				fail("读取 sha256 字段失败")
				return
			}
			sha = strings.TrimSpace(string(b))
		case "version":
			b, rerr := readSmallPart(part, 256)
			part.Close()
			if rerr != nil {
				fail("读取 version 字段失败")
				return
			}
			version = strings.TrimSpace(string(b))
		case "manifest":
			b, rerr := readSmallPart(part, 1<<20)
			part.Close()
			if rerr != nil {
				fail("manifest 文件过大（上限 1 MB）")
				return
			}
			mfBytes = b
		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(part, 64<<10))
			part.Close()
		}
	}

	if len(mfBytes) > 0 {
		manifestSha := ""
		var mf upgradeManifest
		if jerr := json.Unmarshal(mfBytes, &mf); jerr != nil {
			fail("manifest 不是合法的 JSON: " + jerr.Error())
			return
		}
		if entry, ok := mf.Arch[runtime.GOARCH]; ok {
			manifestSha = strings.TrimSpace(entry.SHA256)
		}
		if manifestSha == "" {
			manifestSha = strings.TrimSpace(mf.SHA256)
		}
		if manifestSha != "" && !isHexSHA256(manifestSha) {
			fail("manifest 中的 SHA256 格式非法")
			return
		}
		if manifestSha != "" {
			if sha != "" && !strings.EqualFold(sha, manifestSha) {
				fail("填写的 SHA256 与清单中 " + runtime.GOARCH + " 架构的 SHA256 不一致")
				return
			}
			sha = manifestSha
		}
		if version == "" {
			version = strings.TrimSpace(mf.Version)
		}
	}
	if !isHexSHA256(sha) {
		fail("缺少有效的 64 位 SHA256：请填写期望 SHA256 或同时上传 upgrade-manifest.json")
		return
	}
	if rawTmp == nil {
		fail("缺少上传文件（字段名 file）")
		return
	}
	if _, err := rawTmp.Seek(0, io.SeekStart); err != nil {
		fail("重置临时文件失败: " + err.Error())
		return
	}

	// 若为 gzip 包自动解压后校验（SHA256 口径与清单一致：解压后的原始二进制）
	reader, closer, err := gunzipIfNeeded(rawTmp, "")
	if err != nil {
		fail("解压上传包失败: " + err.Error())
		return
	}

	binTmp, err = os.CreateTemp("", "clupanel-upgrade-upload-bin-*")
	if err != nil {
		closer()
		fail("创建二进制临时文件失败: " + err.Error())
		return
	}
	binPath := binTmp.Name()
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(binTmp, h), io.LimitReader(reader, maxUpgradeUploadBytes+1))
	closer()
	if err != nil || size > maxUpgradeUploadBytes {
		fail("处理上传二进制失败或文件超限")
		return
	}
	if size < 1024 {
		fail(fmt.Sprintf("上传内容过小（%d 字节），不是有效的面板二进制", size))
		return
	}

	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, sha) {
		fail("SHA256 校验失败：文件实际 SHA256 为 " + got + "，与期望不符，已拒绝安装")
		return
	}

	if err := checkELFForArch(binTmp, runtime.GOARCH); err != nil {
		fail("二进制校验失败：" + err.Error())
		return
	}
	if err := binTmp.Close(); err != nil {
		fail("关闭临时文件失败: " + err.Error())
		return
	}
	handedOff = true

	m.upProgress.set("verify", 96, "SHA256 与 ELF 架构校验通过，准备备份替换…")
	go func() {
		defer os.Remove(binPath)
		m.installVerifiedBinary(binPath, size)
	}()

	core.OK(c, gin.H{"ok": true, "started": true, "sha256": got, "version": version, "size": size})
}
