package website

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sqlite "github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cnb.cool/hanyuxin/panel/internal/websrv"
)

func nginxTestEngine() websrv.Engine {
	return websrv.Engine{Name: websrv.Nginx, Family: websrv.FamilyNginx, LogDir: "/var/log/nginx", SiteConfDir: "/etc/nginx/conf.d", SiteConfExt: ".conf"}
}

// withAcmeRoot 测试期锚定挑战根目录到临时目录。
func withAcmeRoot(t *testing.T, root string) {
	t.Helper()
	old := acmeChallengeRootDir
	acmeChallengeRootDir = root
	t.Cleanup(func() { acmeChallengeRootDir = old })
}

// TestAcmeChallengeConfContent 三家族 catch-all 直通配置的形态。
func TestAcmeChallengeConfContent(t *testing.T) {
	root := "/acme-root"
	nginx := acmeChallengeConfContent(nginxTestEngine(), root, true)
	for _, want := range []string{
		"listen 80 default_server;",
		"server_name _;",
		"location ^~ /.well-known/acme-challenge/ {",
		"root " + root + ";",
		"return 404;",
	} {
		if !strings.Contains(nginx, want) {
			t.Fatalf("nginx 直通配置缺 %q:\n%s", want, nginx)
		}
	}
	plain := acmeChallengeConfContent(nginxTestEngine(), root, false)
	if strings.Contains(plain, "default_server") {
		t.Fatalf("降级形态不应含 default_server:\n%s", plain)
	}

	caddy := acmeChallengeConfContent(caddyEngine(), root, true)
	for _, want := range []string{
		"http:// {",
		"@acme path /.well-known/acme-challenge/*",
		"root * " + root,
		"file_server",
		"redir https://{host}{uri} 301",
	} {
		if !strings.Contains(caddy, want) {
			t.Fatalf("caddy 直通配置缺 %q:\n%s", want, caddy)
		}
	}

	apache := acmeChallengeConfContent(apacheEngine(), root, true)
	for _, want := range []string{
		"<VirtualHost *:80>",
		"DocumentRoot " + root,
		"Require all granted",
	} {
		if !strings.Contains(apache, want) {
			t.Fatalf("apache 直通配置缺 %q:\n%s", want, apache)
		}
	}
}

// TestNeutralizeCaddyStockCatchAll 主 Caddyfile 原装 :80 欢迎页兜底块停用：
// 签名命中才注释、自定义兜底块不碰、幂等。
func TestNeutralizeCaddyStockCatchAll(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Caddyfile")
	importLine := "# 云枢面板站点配置目录（勿删除本行）\nimport /etc/caddy/conf.d/*.caddy\n"

	// 原装块（含注释行与空行）→ 整块注释，import 行不动
	main := "stock\n:80 {\n\t# Set this path to your site's directory.\n\troot * /usr/share/caddy\n\n\tfile_server\n}\n" + importLine
	if err := os.WriteFile(path, []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := (&Module{}).neutralizeCaddyStockCatchAll(path, func(confEdit) {}); n != 1 {
		t.Fatalf("应停用 1 个原装块: %d", n)
	}
	out := readText(t, path)
	for _, want := range []string{
		"# 云枢面板：停用原装 :80 欢迎页兜底块",
		"# :80 {",
		"# \troot * /usr/share/caddy",
		"# }",
		"\nimport /etc/caddy/conf.d/*.caddy\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("停用产物缺 %q:\n%s", want, out)
		}
	}

	// 幂等：已注释不再命中
	if n := (&Module{}).neutralizeCaddyStockCatchAll(path, func(confEdit) {}); n != 0 {
		t.Fatalf("已注释块应幂等跳过: %d", n)
	}

	// 自定义兜底块（root 非 /usr/share/caddy）不碰
	if err := os.WriteFile(path, []byte("x.com {\n\troot * /www\n}\n:80 {\n\troot * /srv/custom\n\tfile_server\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := (&Module{}).neutralizeCaddyStockCatchAll(path, func(confEdit) {}); n != 0 {
		t.Fatalf("自定义兜底块不应被停用: %d", n)
	}
	if out = readText(t, path); strings.Contains(out, "# 云枢面板") {
		t.Fatalf("自定义块被误注释:\n%s", out)
	}

	// http:// 形式的原装兜底块同样停用
	if err := os.WriteFile(path, []byte("http:// {\n\troot * /usr/share/caddy\n\tfile_server\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := (&Module{}).neutralizeCaddyStockCatchAll(path, func(confEdit) {}); n != 1 {
		t.Fatalf("http:// 形式应停用: %d", n)
	}
	if out = readText(t, path); !strings.Contains(out, "# http:// {") {
		t.Fatalf("http:// 块未注释:\n%s", out)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestUpgradeForceHTTPSConfText 存量强制 HTTPS conf 的三家族升级与幂等。
func TestUpgradeForceHTTPSConfText(t *testing.T) {
	root := "/acme-root"

	// nginx：server 块顶 return → 挑战豁免 location + location / 内跳转
	oldNginx := "server {\n    listen 80;\n    server_name a.com;\n    return 301 https://$host$request_uri;\n}\n\n" +
		"server {\n    listen 443 ssl;\n    server_name a.com;\n    ssl_certificate /c.pem;\n}\n"
	got, ok := upgradeForceHTTPSConfText(nginxTestEngine(), oldNginx, root)
	if !ok {
		t.Fatal("nginx 旧版强制 HTTPS conf 应被升级")
	}
	for _, want := range []string{
		"location ^~ /.well-known/acme-challenge/ {",
		"root /acme-root;",
		"location / {\n        return 301 https://$host$request_uri;\n    }",
		"server {\n    listen 80;\n    server_name a.com;\n    location ^~",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("nginx 升级产物缺 %q:\n%s", want, got)
		}
	}
	if _, ok := upgradeForceHTTPSConfText(nginxTestEngine(), got, root); ok {
		t.Fatalf("升级产物应幂等:\n%s", got)
	}

	// caddy：裸域名地址 → http 接管块 + https 主块，块体保留
	oldCaddy := "# 云枢面板站点配置（clupanel_c）\na.com, b.com {\n\tlog {\n\t\toutput file /log/a\n\t}\n\ttls /c.pem /c.key\n\troot * /www\n}\n"
	got, ok = upgradeForceHTTPSConfText(caddyEngine(), oldCaddy, root)
	if !ok {
		t.Fatal("caddy 旧版强制 HTTPS conf 应被升级")
	}
	for _, want := range []string{
		"http://a.com, http://b.com {\n",
		"@acme path /.well-known/acme-challenge/*",
		"\nhttps://a.com, https://b.com {\n",
		"\ttls /c.pem /c.key\n",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("caddy 升级产物缺 %q:\n%s", want, got)
		}
	}
	if _, ok := upgradeForceHTTPSConfText(caddyEngine(), got, root); ok {
		t.Fatalf("caddy 升级产物应幂等:\n%s", got)
	}
	// 非 tls 块（无证书 http:// 站点）不升级
	if _, ok := upgradeForceHTTPSConfText(caddyEngine(), "# c\nx.com {\n\troot * /www\n}\n", root); ok {
		t.Fatal("无 tls 的站点 conf 不应升级")
	}

	// apache：RewriteRule 前插豁免 RewriteCond、后插 Alias/Directory
	oldApache := "<VirtualHost *:80>\n    ServerName a.com\n    RewriteEngine On\n    " +
		"RewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [R=301,L,NE]\n    ErrorLog /log/e\n</VirtualHost>\n"
	got, ok = upgradeForceHTTPSConfText(apacheEngine(), oldApache, root)
	if !ok {
		t.Fatal("apache 旧版强制 HTTPS conf 应被升级")
	}
	for _, want := range []string{
		"RewriteCond %{REQUEST_URI} !^/\\.well-known/acme-challenge/",
		"Alias /.well-known/acme-challenge/ /acme-root/.well-known/acme-challenge/",
		"<Directory /acme-root/.well-known/acme-challenge>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("apache 升级产物缺 %q:\n%s", want, got)
		}
	}
	if got2, ok := upgradeForceHTTPSConfText(apacheEngine(), got, root); ok {
		t.Fatalf("apache 升级产物应幂等:\n%s", got2)
	}
}

// runner 计数运行时注入：统计校验与 reload 调用；run 字段可替换自定义逻辑。
type runner struct {
	checks, reloads int
	checkErr        error
	run             func(args ...string) error
}

func (r *runner) invoke(args ...string) error {
	if strings.Join(args, " ") == "-t" {
		r.checks++
		return r.checkErr
	}
	r.reloads++
	return nil
}

func (r *runner) running() (bool, bool) { return true, true }

func (r *runner) runFn() func(args ...string) error {
	if r.run != nil {
		return r.run
	}
	return r.invoke
}

// TestEnsureACMEChallengeAssets 注入运行时的 nginx 引擎：直通 conf 落盘、幂等、
// default_server 冲突降级、存量 conf 升级与失败回滚。
func TestEnsureACMEChallengeAssets(t *testing.T) {
	root := t.TempDir()
	withAcmeRoot(t, root)

	newModule := func(dir string, r *runner) *Module {
		m := &Module{}
		m.runtime = &siteRuntime{dir: dir, run: r.runFn(), write: atomicConfigWrite, running: r.running}
		return m
	}
	oldConf := "server {\n    listen 80;\n    server_name a.com;\n    return 301 https://$host$request_uri;\n}\n"

	// 首次保障：直通 conf 写入 + 校验 + reload
	dir := t.TempDir()
	r := &runner{}
	if err := newModule(dir, r).ensureACMEChallengeAssets(nginxTestEngine()); err != nil {
		t.Fatalf("ensure 失败: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "clupanel-acme.conf"))
	if err != nil {
		t.Fatalf("直通 conf 未写入: %v", err)
	}
	if !strings.Contains(string(data), "root "+root+";") {
		t.Fatalf("直通 conf 缺挑战根:\n%s", string(data))
	}
	if r.checks != 1 || r.reloads != 1 {
		t.Fatalf("首次保障应校验+reload 各一次: checks=%d reloads=%d", r.checks, r.reloads)
	}

	// 幂等：内容一致不再校验/reload
	r2 := &runner{}
	r2.checkErr = errors.New("不应触发校验")
	if err := newModule(dir, r2).ensureACMEChallengeAssets(nginxTestEngine()); err != nil {
		t.Fatalf("幂等 ensure 失败: %v", err)
	}
	if r2.checks != 0 || r2.reloads != 0 {
		t.Fatalf("内容一致不应触发校验/reload: checks=%d reloads=%d", r2.checks, r2.reloads)
	}

	// 存量强制 HTTPS conf 升级（acme conf 已一致 → 仅升级 + 校验 + reload）
	if err := os.WriteFile(filepath.Join(dir, "clupanel_old.conf"), []byte(oldConf), 0o644); err != nil {
		t.Fatal(err)
	}
	r3 := &runner{}
	if err := newModule(dir, r3).ensureACMEChallengeAssets(nginxTestEngine()); err != nil {
		t.Fatalf("升级 ensure 失败: %v", err)
	}
	up, err := os.ReadFile(filepath.Join(dir, "clupanel_old.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(up), "location ^~ /.well-known/acme-challenge/") {
		t.Fatalf("存量 conf 未升级:\n%s", string(up))
	}
	if r3.checks != 1 || r3.reloads != 1 {
		t.Fatalf("升级后应统一校验+reload 各一次: checks=%d reloads=%d", r3.checks, r3.reloads)
	}

	// default_server 冲突：新建 conf 首次校验失败 → 降级普通块重试通过
	dir2 := t.TempDir()
	r4 := &runner{}
	r4.run = func(args ...string) error {
		if strings.Join(args, " ") == "-t" {
			r4.checks++
			if r4.checks == 1 {
				return errors.New("nginx: [emerg] a duplicate default server for 0.0.0.0:80")
			}
			return nil
		}
		r4.reloads++
		return nil
	}
	if err := newModule(dir2, r4).ensureACMEChallengeAssets(nginxTestEngine()); err != nil {
		t.Fatalf("降级 ensure 失败: %v", err)
	}
	data, err = os.ReadFile(filepath.Join(dir2, "clupanel-acme.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "default_server") {
		t.Fatalf("冲突后应降级为普通块:\n%s", string(data))
	}

	// 校验始终失败：整体回滚（新建文件删除、存量还原）
	dir3 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir3, "clupanel_old.conf"), []byte(oldConf), 0o644); err != nil {
		t.Fatal(err)
	}
	r5 := &runner{checkErr: errors.New("nginx: configuration file test failed")}
	if err := newModule(dir3, r5).ensureACMEChallengeAssets(nginxTestEngine()); err == nil {
		t.Fatal("校验失败应报错")
	}
	if _, err := os.Stat(filepath.Join(dir3, "clupanel-acme.conf")); !os.IsNotExist(err) {
		t.Fatal("校验失败应回滚删除新建直通 conf")
	}
	if data, err := os.ReadFile(filepath.Join(dir3, "clupanel_old.conf")); err != nil || string(data) != oldConf {
		t.Fatalf("校验失败应还原存量 conf: %v %s", err, string(data))
	}
	if r5.reloads != 0 {
		t.Fatalf("校验失败不应 reload: %d", r5.reloads)
	}
}

// TestCertBoundEngines 引用证书路径的站点引擎去重查询（ReloadCertBoundSites 的
// 站点筛选部分）。
func TestCertBoundEngines(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE sites (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, ssl_cert TEXT, web_server TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	m := New(db, t.TempDir())
	certPath := "/data/certs-managed/a.com/fullchain.pem"
	if err := db.Exec("INSERT INTO sites (name, ssl_cert, web_server) VALUES ('s1', ?, 'nginx')", certPath).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sites (name, ssl_cert, web_server) VALUES ('s2', ?, 'nginx')", certPath).Error; err != nil {
		t.Fatal(err)
	}
	// 空引擎名（历史数据）与无效引擎名被剔除；无关证书不命中
	if err := db.Exec("INSERT INTO sites (name, ssl_cert, web_server) VALUES ('s3', ?, '')", certPath).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sites (name, ssl_cert, web_server) VALUES ('s4', '/other/cert.pem', 'caddy')").Error; err != nil {
		t.Fatal(err)
	}
	got := m.certBoundEngines(certPath)
	if len(got) != 1 || got[0] != "nginx" {
		t.Fatalf("应仅返回 nginx 一个引擎: %v", got)
	}
	if got := m.certBoundEngines("/none.pem"); len(got) != 0 {
		t.Fatalf("无绑定站点应返回空: %v", got)
	}
}
