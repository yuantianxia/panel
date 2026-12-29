// upgrade_upload.go —— 手动上传 CNB 构建二进制升级：SHA256 + ELF 架构校验通过后走统一备份/原子替换/重启链路。
package setting

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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

func (m *Module) upgradeUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUpgradeUploadBytes)

	sha := strings.TrimSpace(c.PostForm("sha256"))
	version := strings.TrimSpace(c.PostForm("version"))
	manifestSha := ""
	if mfHeader, err := c.FormFile("manifest"); err == nil && mfHeader != nil {
		mfFile, oerr := mfHeader.Open()
		if oerr != nil {
			core.Err(c, 400, "读取 manifest 文件失败: "+oerr.Error())
			return
		}
		mfBytes, rerr := io.ReadAll(io.LimitReader(mfFile, 1<<20))
		mfFile.Close()
		if rerr != nil {
			core.Err(c, 400, "读取 manifest 内容失败: "+rerr.Error())
			return
		}
		var mf upgradeManifest
		if jerr := json.Unmarshal(mfBytes, &mf); jerr != nil {
			core.Err(c, 400, "manifest 不是合法的 JSON: "+jerr.Error())
			return
		}
		if entry, ok := mf.Arch[runtime.GOARCH]; ok {
			manifestSha = strings.TrimSpace(entry.SHA256)
		}
		if manifestSha == "" {
			manifestSha = strings.TrimSpace(mf.SHA256)
		}
		if version == "" {
			version = strings.TrimSpace(mf.Version)
		}
	}
	if manifestSha != "" {
		if !isHexSHA256(manifestSha) {
			core.Err(c, 400, "manifest 中的 SHA256 格式非法")
			return
		}
		if sha != "" && !strings.EqualFold(sha, manifestSha) {
			core.Err(c, 400, "填写的 SHA256 与清单中 "+runtime.GOARCH+" 架构的 SHA256 不一致")
			return
		}
		sha = manifestSha
	}
	if !isHexSHA256(sha) {
		core.Err(c, 400, "缺少有效的 64 位 SHA256：请填写期望 SHA256 或同时上传 upgrade-manifest.json")
		return
	}

	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		msg := "缺少上传文件（字段名 file）"
		if err != nil && strings.Contains(err.Error(), "too large") {
			msg = "上传请求超过大小上限（600 MB）"
		}
		core.Err(c, 400, msg)
		return
	}

	if !m.upProgress.tryStart() {
		core.Err(c, 409, "已有升级任务在进行中，请等待其完成后再试")
		return
	}
	fail := func(msg string) {
		m.upProgress.fail(msg)
		core.Err(c, 400, msg)
	}

	src, err := fh.Open()
	if err != nil {
		fail("读取上传文件失败: " + err.Error())
		return
	}
	rawTmp, err := os.CreateTemp("", "clupanel-upgrade-upload-raw-*")
	if err != nil {
		src.Close()
		fail("创建临时文件失败: " + err.Error())
		return
	}
	rawPath := rawTmp.Name()
	defer os.Remove(rawPath)

	rawSize, err := io.Copy(rawTmp, io.LimitReader(src, maxUpgradeUploadBytes+1))
	src.Close()
	if err != nil || rawSize > maxUpgradeUploadBytes {
		rawTmp.Close()
		if err != nil && strings.Contains(err.Error(), "http: request body too large") {
			fail("上传请求超过大小上限（600 MB）")
		} else {
			fail("写入上传临时文件失败或文件超限")
		}
		return
	}
	if _, err := rawTmp.Seek(0, io.SeekStart); err != nil {
		rawTmp.Close()
		fail(err.Error())
		return
	}

	// 若为 gzip 包自动解压后校验（SHA256 口径与清单一致：解压后的原始二进制）
	reader, closer, err := gunzipIfNeeded(rawTmp, "")
	if err != nil {
		rawTmp.Close()
		fail("解压上传包失败: " + err.Error())
		return
	}

	binTmp, err := os.CreateTemp("", "clupanel-upgrade-upload-bin-*")
	if err != nil {
		closer()
		rawTmp.Close()
		fail("创建二进制临时文件失败: " + err.Error())
		return
	}
	binPath := binTmp.Name()
	h := sha256.New()
	size, err := io.Copy(io.MultiWriter(binTmp, h), io.LimitReader(reader, maxUpgradeUploadBytes+1))
	closer()
	rawTmp.Close()
	if err != nil || size > maxUpgradeUploadBytes {
		binTmp.Close()
		os.Remove(binPath)
		fail("处理上传二进制失败或文件超限")
		return
	}
	if size < 1024 {
		binTmp.Close()
		os.Remove(binPath)
		fail(fmt.Sprintf("上传内容过小（%d 字节），不是有效的面板二进制", size))
		return
	}

	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, sha) {
		binTmp.Close()
		os.Remove(binPath)
		fail("SHA256 校验失败：文件实际 SHA256 为 " + got + "，与期望不符，已拒绝安装")
		return
	}

	if err := checkELFForArch(binTmp, runtime.GOARCH); err != nil {
		binTmp.Close()
		os.Remove(binPath)
		fail("二进制校验失败：" + err.Error())
		return
	}
	if err := binTmp.Close(); err != nil {
		os.Remove(binPath)
		fail("关闭临时文件失败: " + err.Error())
		return
	}
	_ = os.Remove(rawPath)

	m.upProgress.set("verify", 96, "SHA256 与 ELF 架构校验通过，准备备份替换…")
	go func() {
		defer os.Remove(binPath)
		m.installVerifiedBinary(binPath, size)
	}()

	core.OK(c, gin.H{"ok": true, "started": true, "sha256": got, "version": version, "size": size})
}
