package cert

import (
	"os"
	"path/filepath"
	"testing"

	"cnb.cool/hanyuxin/panel/internal/websrv"
)

// TestFileHTTP01Provider token 落盘布局（root + 完整 URI）与 CleanUp。
func TestFileHTTP01Provider(t *testing.T) {
	root := t.TempDir()
	p := fileHTTP01Provider{root: root}
	if err := p.Present("a.com", "tok1", "tok1.keyAuth"); err != nil {
		t.Fatalf("Present 失败: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, ".well-known", "acme-challenge", "tok1"))
	if err != nil || string(data) != "tok1.keyAuth" {
		t.Fatalf("挑战文件缺失或内容不对: %v %s", err, string(data))
	}
	// 并发多域 Present：多 token 共存
	if err := p.Present("b.com", "tok2", "tok2.keyAuth"); err != nil {
		t.Fatalf("Present 失败: %v", err)
	}
	if err := p.CleanUp("a.com", "tok1", ""); err != nil {
		t.Fatalf("CleanUp 失败: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".well-known", "acme-challenge", "tok1")); !os.IsNotExist(err) {
		t.Fatal("CleanUp 后 token 应删除")
	}
	if _, err := os.Stat(filepath.Join(root, ".well-known", "acme-challenge", "tok2")); err != nil {
		t.Fatal("其他 token 不应被误删")
	}
}

// TestAcmeConfExists 引擎直通配置存在性探测（websrv.ACMEConfPath 约定）。
func TestAcmeConfExists(t *testing.T) {
	m, _ := newRenewTestModule(t)
	dir := t.TempDir()
	e := websrv.Engine{SiteConfDir: dir, SiteConfExt: ".conf"}
	if m.acmeConfExists(e) {
		t.Fatal("未写配置不应探测为存在")
	}
	if err := os.WriteFile(e.ACMEConfPath(), []byte("server {}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !m.acmeConfExists(e) {
		t.Fatal("配置落盘后应探测为存在")
	}
}

// TestYieldAllWebServersIdle 无运行引擎时让位返回 nil（无需恢复）。
// 本机装有任一引擎时跳过（无法在测试环境安全执行 systemctl 停启）。
func TestYieldAllWebServersIdle(t *testing.T) {
	for _, e := range websrv.List() {
		if e.Installed() {
			t.Skipf("本机已安装 %s，跳过让位测试", e.Label)
		}
	}
	m, _ := newRenewTestModule(t)
	m.http01Probe = func() (websrv.Engine, bool) { return websrv.Engine{}, false }
	if restore := m.yieldAllWebServers(); restore != nil {
		t.Fatal("无运行引擎应返回 nil（无需恢复）")
	}
}
