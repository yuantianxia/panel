package setting

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func setupDNSTestEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	oldResolv, oldDropin, oldStub := dnsResolvConfPath, dnsResolvedDropinDir, dnsStubResolvPath
	oldActive, oldRun := dnsResolvedActiveFn, dnsRunCommand
	dnsResolvConfPath = filepath.Join(dir, "resolv.conf")
	dnsResolvedDropinDir = filepath.Join(dir, "resolved.conf.d")
	dnsStubResolvPath = filepath.Join(dir, "stub-resolv.conf")
	dnsResolvedActiveFn = func() bool { return false }
	dnsRunCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) { return nil, nil }
	t.Cleanup(func() {
		dnsResolvConfPath, dnsResolvedDropinDir, dnsStubResolvPath = oldResolv, oldDropin, oldStub
		dnsResolvedActiveFn, dnsRunCommand = oldActive, oldRun
	})
	return dir
}

func dnsRouter(m *Module) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/setting/dns", m.dnsGet)
	r.POST("/setting/dns", m.dnsSet)
	r.POST("/setting/dns/restore", m.dnsRestore)
	return r
}

func doDNSReq(r *gin.Engine, method, path string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestNormalizeDNSServers(t *testing.T) {
	got, err := normalizeDNSServers([]string{"223.5.5.5, 119.29.29.29", "2001:4860:4860::8888", "223.5.5.5"})
	if err != nil || len(got) != 3 || got[0] != "223.5.5.5" || got[2] != "2001:4860:4860::8888" {
		t.Fatalf("合法 DNS 规范化异常: %v %v", got, err)
	}
	for _, bad := range [][]string{
		nil,
		{"999.1.1.1"},
		{"dns.example.com"},
		{"223.5.5.5; rm -rf /"},
		{"1.1.1.1", "1.0.0.1", "8.8.8.8", "8.8.4.4", "9.9.9.9"},
	} {
		if _, err := normalizeDNSServers(bad); err == nil {
			t.Fatalf("非法 DNS 应被拒绝: %v", bad)
		}
	}
}

func TestDNSDirectSetAndRestore(t *testing.T) {
	setupDNSTestEnv(t)
	orig := "nameserver 10.0.0.1\nsearch example.com\noptions timeout:2\n"
	if err := os.WriteFile(dnsResolvConfPath, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	m := &Module{}
	r := dnsRouter(m)

	rec := doDNSReq(r, http.MethodPost, "/setting/dns", []byte(`{"servers":["223.5.5.5","119.29.29.29"]}`))
	if !strings.Contains(rec.Body.String(), `"code":0`) || !strings.Contains(rec.Body.String(), `"backup":true`) {
		t.Fatalf("首次设置 DNS 失败: %s", rec.Body.String())
	}
	b, _ := os.ReadFile(dnsResolvConfPath)
	if !strings.Contains(string(b), "nameserver 223.5.5.5") || !strings.Contains(string(b), "nameserver 119.29.29.29") ||
		!strings.Contains(string(b), "search example.com") || !strings.Contains(string(b), "options timeout:2") {
		t.Fatalf("resolv.conf 内容不符合预期:\n%s", b)
	}

	// 再次修改不覆盖最初备份
	rec = doDNSReq(r, http.MethodPost, "/setting/dns", []byte(`{"servers":["1.1.1.1"]}`))
	if !strings.Contains(rec.Body.String(), `"code":0`) {
		t.Fatalf("二次修改失败: %s", rec.Body.String())
	}
	b, _ = os.ReadFile(dnsResolvConfPath)
	if strings.Contains(string(b), "10.0.0.1") {
		t.Fatalf("二次修改后仍残留旧 DNS: %s", b)
	}

	rec = doDNSReq(r, http.MethodPost, "/setting/dns/restore", nil)
	if !strings.Contains(rec.Body.String(), `"code":0`) || !strings.Contains(rec.Body.String(), `"restored":true`) {
		t.Fatalf("恢复 DNS 失败: %s", rec.Body.String())
	}
	b, _ = os.ReadFile(dnsResolvConfPath)
	if string(b) != orig {
		t.Fatalf("恢复后内容应与原始逐字节一致: got %q want %q", string(b), orig)
	}

	// 非法参数不改动文件
	rec = doDNSReq(r, http.MethodPost, "/setting/dns", []byte(`{"servers":["not-an-ip"]}`))
	if !strings.Contains(rec.Body.String(), `"code":400`) {
		t.Fatalf("非法 IP 应返回 400: %s", rec.Body.String())
	}
}

func TestDNSRestoreWithoutBackup(t *testing.T) {
	setupDNSTestEnv(t)
	_ = os.WriteFile(dnsResolvConfPath, []byte("nameserver 10.0.0.1\n"), 0o644)
	rec := doDNSReq(dnsRouter(&Module{}), http.MethodPost, "/setting/dns/restore", nil)
	if !strings.Contains(rec.Body.String(), `"code":404`) {
		t.Fatalf("无备份恢复应返回 404: %s", rec.Body.String())
	}
}

func TestDNSSymlinkRestore(t *testing.T) {
	dir := setupDNSTestEnv(t)
	target := filepath.Join(dir, "real-resolv.conf")
	orig := "nameserver 10.0.0.2\n"
	if err := os.WriteFile(target, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, dnsResolvConfPath); err != nil {
		t.Skipf("当前环境不支持创建符号链接: %v", err)
	}
	m := &Module{}
	r := dnsRouter(m)
	if rec := doDNSReq(r, http.MethodPost, "/setting/dns", []byte(`{"servers":["223.5.5.5"]}`)); !strings.Contains(rec.Body.String(), `"code":0`) {
		t.Fatalf("设置 DNS 失败: %s", rec.Body.String())
	}
	fi, err := os.Lstat(dnsResolvConfPath)
	if err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("写入后 resolv.conf 应为独立普通文件: %v %v", fi, err)
	}
	if data, _ := os.ReadFile(target); string(data) != orig {
		t.Fatal("原符号链接目标文件不应被改写")
	}
	if rec := doDNSReq(r, http.MethodPost, "/setting/dns/restore", nil); !strings.Contains(rec.Body.String(), `"code":0`) {
		t.Fatalf("恢复符号链接失败: %s", rec.Body.String())
	}
	gotLink, err := os.Readlink(dnsResolvConfPath)
	if err != nil || gotLink != target {
		t.Fatalf("恢复后应还原为原符号链接: link=%q err=%v", gotLink, err)
	}
}

func TestDNSSystemdResolvedDropin(t *testing.T) {
	setupDNSTestEnv(t)
	_ = os.WriteFile(dnsResolvConfPath, []byte("nameserver 127.0.0.53\n"), 0o644)
	_ = os.WriteFile(dnsStubResolvPath, []byte("nameserver 127.0.0.53\n"), 0o644)
	dnsResolvedActiveFn = func() bool { return true }
	var calls [][]string
	dnsRunCommand = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		return nil, nil
	}

	m := &Module{}
	r := dnsRouter(m)
	rec := doDNSReq(r, http.MethodPost, "/setting/dns", []byte(`{"servers":["223.5.5.5","119.29.29.29"]}`))
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Servers []string `json:"servers"`
			Mode    string   `json:"mode"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Code != 0 {
		t.Fatalf("resolved 模式设置失败: %s", rec.Body.String())
	}
	dropin, err := os.ReadFile(dnsDropinPath())
	if err != nil || !strings.Contains(string(dropin), "DNS=223.5.5.5 119.29.29.29") || !strings.Contains(string(dropin), "Domains=~.") {
		t.Fatalf("drop-in 内容异常: %s err=%v", dropin, err)
	}
	if resp.Data.Mode != "systemd-resolved" || len(resp.Data.Servers) != 2 || resp.Data.Servers[0] != "223.5.5.5" {
		t.Fatalf("响应状态异常: %+v", resp.Data)
	}
	restarted := false
	for _, c := range calls {
		if len(c) >= 3 && c[0] == "systemctl" && c[1] == "restart" && c[2] == "systemd-resolved" {
			restarted = true
		}
	}
	if !restarted {
		t.Fatalf("应调用 systemctl restart systemd-resolved，实际调用: %v", calls)
	}

	if rec := doDNSReq(r, http.MethodPost, "/setting/dns/restore", nil); !strings.Contains(rec.Body.String(), `"code":0`) {
		t.Fatalf("resolved 模式恢复失败: %s", rec.Body.String())
	}
	if _, err := os.Stat(dnsDropinPath()); !os.IsNotExist(err) {
		t.Fatal("恢复后应移除面板 drop-in")
	}
}
