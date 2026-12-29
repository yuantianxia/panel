package setting

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func fakeELFBinary(t *testing.T, fill byte) []byte {
	t.Helper()
	b := make([]byte, 4096)
	for i := range b {
		b[i] = fill
	}
	copy(b[0:4], []byte{0x7f, 'E', 'L', 'F'})
	b[4] = 2 // ELFCLASS64
	b[5] = 1 // little endian
	machine := elfMachineForArch(runtime.GOARCH)
	b[18] = byte(machine & 0xff)
	b[19] = byte(machine >> 8)
	return b
}

func doUploadReq(r *gin.Engine, fields map[string]string, files map[string]multipartFileSpec) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	for field, spec := range files {
		part, err := w.CreateFormFile(field, spec.name)
		if err != nil {
			panic(err)
		}
		_, _ = part.Write(spec.data)
	}
	_ = w.Close()

	req := httptest.NewRequest(http.MethodPost, "/setting/upgrade/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

type multipartFileSpec struct {
	name string
	data []byte
}

func uploadRouter(m *Module) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/setting/upgrade/upload", m.upgradeUpload)
	return r
}

func TestUpgradeUploadValidation(t *testing.T) {
	bin := fakeELFBinary(t, 0x5a)
	sum := sha256.Sum256(bin)
	sumHex := hex.EncodeToString(sum[:])
	mShared := &Module{}
	r := uploadRouter(mShared)

	// 缺 SHA256 且无 manifest → 拒绝且不占用任务槽
	rec := doUploadReq(r, nil, map[string]multipartFileSpec{"file": {"clupanel-linux-amd64", bin}})
	if !strings.Contains(rec.Body.String(), "SHA256") || strings.Contains(rec.Body.String(), `"code":0`) {
		t.Fatalf("缺 SHA256 应拒绝: %s", rec.Body.String())
	}
	wrongPayload := bytes.Repeat([]byte("w"), 4096)
	if rec2 := doUploadReq(r, map[string]string{"sha256": sumHex}, map[string]multipartFileSpec{"file": {"bad", wrongPayload}}); !strings.Contains(rec2.Body.String(), "SHA256 校验失败") {
		t.Fatalf("哈希不符应拒绝: %s", rec2.Body.String())
	}
	if !mShared.upProgress.tryStart() {
		t.Fatal("校验失败的请求不应占用升级任务槽")
	}
	mShared.upProgress.mu.Lock()
	mShared.upProgress.running = false
	mShared.upProgress.mu.Unlock()

	// 哈希正确但非 ELF → 拒绝
	textBin := bytes.Repeat([]byte("x"), 4096)
	textSum := sha256.Sum256(textBin)
	rec = doUploadReq(r, map[string]string{"sha256": hex.EncodeToString(textSum[:])}, map[string]multipartFileSpec{"file": {"fake", textBin}})
	if !strings.Contains(rec.Body.String(), "ELF") {
		t.Fatalf("非 ELF 文件应拒绝: %s", rec.Body.String())
	}

	// 哈希正确但架构不符 → 拒绝
	wrongArch := append([]byte(nil), bin...)
	if elfMachineForArch(runtime.GOARCH) == 62 {
		wrongArch[18] = 183 & 0xff
		wrongArch[19] = 183 >> 8
	} else {
		wrongArch[18] = 62
		wrongArch[19] = 0
	}
	waSum := sha256.Sum256(wrongArch)
	rec = doUploadReq(r, map[string]string{"sha256": hex.EncodeToString(waSum[:])}, map[string]multipartFileSpec{"file": {"clupanel-linux-other", wrongArch}})
	if !strings.Contains(rec.Body.String(), "不符") {
		t.Fatalf("异架构二进制应拒绝: %s", rec.Body.String())
	}

	// 以上失败均释放任务槽
	m := &Module{}
	if !m.upProgress.tryStart() {
		t.Fatal("前置 tryStart 失败")
	}
	m.upProgress.mu.Lock()
	m.upProgress.running = false
	m.upProgress.mu.Unlock()
	// 任务运行中上传 → 409 冲突提示
	m2 := &Module{}
	m2.upProgress.tryStart()
	r2 := uploadRouter(m2)
	rec = doUploadReq(r2, map[string]string{"sha256": sumHex}, map[string]multipartFileSpec{"file": {"clupanel", bin}})
	if !strings.Contains(rec.Body.String(), "已有升级任务") {
		t.Fatalf("运行中应拒绝并发上传升级: %s", rec.Body.String())
	}
}

func TestUpgradeUploadFullInstall(t *testing.T) {
	for _, gzipped := range []bool{false, true} {
		t.Run(fmt.Sprintf("gzip=%v", gzipped), func(t *testing.T) {
			dir := t.TempDir()
			exePath := filepath.Join(dir, "clupanel")
			oldBin := []byte("OLD-PANEL-BINARY")
			if err := os.WriteFile(exePath, oldBin, 0o755); err != nil {
				t.Fatal(err)
			}
			bin := fakeELFBinary(t, 0x33)
			sum := sha256.Sum256(bin)
			sumHex := hex.EncodeToString(sum[:])

			restarted := make(chan struct{}, 1)
			m := &Module{
				upgradeExePath: exePath,
				restartHook:    func() { restarted <- struct{}{} },
			}
			r := uploadRouter(m)

			// 不传 sha256 字段，改传 upgrade-manifest.json 由后端提取哈希与版本
			mf := upgradeManifest{
				Version: "0.42.999",
				Arch:    map[string]upgradeArchEntry{runtime.GOARCH: {SHA256: sumHex}},
			}
			mfBytes, _ := json.Marshal(mf)

			payload := bin
			if gzipped {
				var gzBuf bytes.Buffer
				gz := gzip.NewWriter(&gzBuf)
				_, _ = gz.Write(bin)
				_ = gz.Close()
				payload = gzBuf.Bytes()
			}

			rec := doUploadReq(r,
				map[string]string{},
				map[string]multipartFileSpec{
					"file":     {"clupanel-linux-" + runtime.GOARCH, payload},
					"manifest": {"upgrade-manifest.json", mfBytes},
				})
			if !strings.Contains(rec.Body.String(), `"started":true`) || !strings.Contains(rec.Body.String(), `"version":"0.42.999"`) {
				t.Fatalf("上传受理失败: %s", rec.Body.String())
			}

			select {
			case <-restarted:
			case <-time.After(5 * time.Second):
				t.Fatal("升级后未触发重启钩子")
			}

			gotNew, _ := os.ReadFile(exePath)
			if !bytes.Equal(gotNew, bin) {
				t.Fatal("替换后的二进制内容与新包不一致")
			}
			gotBak, _ := os.ReadFile(exePath + ".bak")
			if !bytes.Equal(gotBak, oldBin) {
				t.Fatal(".bak 备份内容应为旧二进制")
			}
			snap := m.upProgress.snapshot()
			if snap["stage"] != "restart" || snap["running"] != false {
				t.Fatalf("升级完成后进度状态异常: %v", snap)
			}
		})
	}
}
