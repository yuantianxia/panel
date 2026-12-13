package website

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/hanyuxin/panel/internal/websrv"
)

// TestEngineShellScriptsParse 全部安装/卸载脚本过 bash -n 语法门：bash 的语法错误
// 只在远端执行时才炸（如 openresty 脚本漏分号在 Debian 真机上 exit 2），必须前移。
func TestEngineShellScriptsParse(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash 不可用，跳过脚本语法检查")
	}
	scripts := map[string]string{
		"nginx-install-stable-official": nginxInstallScript(branchStable, srcOfficial),
		"nginx-install-stable-mirror":   nginxInstallScript(branchStable, srcMirror),
		"nginx-install-mainline-offic":  nginxInstallScript(branchMainline, srcOfficial),
		"nginx-install-mainline-mirror": nginxInstallScript(branchMainline, srcMirror),
		"openresty-install-official":    openRestyInstallScript(srcOfficial),
		"openresty-install-mirror":      openRestyInstallScript(srcMirror),
		"tengine-install-stable":        tengineInstallScript(branchStable),
		"tengine-install-mainline":      tengineInstallScript(branchMainline),
		"caddy-install":                 caddyInstallScript,
		"apache-install":                apacheInstallScript,
		"nginx-uninstall":               nginxUninstallScript,
		"openresty-uninst":              openRestyUninstallScript,
		"tengine-uninst":                tengineUninstallScript,
		"caddy-uninstall":               caddyUninstallScript,
		"apache-uninstall":              apacheUninstallScript,
	}
	for name, script := range scripts {
		cmd := exec.Command(bash, "-n")
		cmd.Stdin = strings.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s 脚本语法错误: %v\n%s", name, err, out)
		}
	}
}

// TestInstallBranchSourceOptions 版本分支 × 安装源：选项清单、枚举校验、
// 按地域选源、脚本内容按分支/源分发。
func TestInstallBranchSourceOptions(t *testing.T) {
	if n := len(installBranchOptions(websrv.Nginx)); n != 2 {
		t.Fatalf("nginx 应有 stable/mainline 两个分支选项，got %d", n)
	}
	if n := len(installBranchOptions(websrv.Tengine)); n != 2 {
		t.Fatalf("tengine 应有 stable/mainline 两个分支选项，got %d", n)
	}
	for _, name := range []string{websrv.OpenResty, websrv.Caddy, websrv.Apache} {
		if n := len(installBranchOptions(name)); n != 1 {
			t.Fatalf("%s 应只有最新版一个选项，got %d", name, n)
		}
	}
	if !validInstallBranch(websrv.Nginx, branchMainline) || !validInstallBranch(websrv.Nginx, branchStable) {
		t.Fatal("nginx stable/mainline 应通过校验")
	}
	if validInstallBranch(websrv.Nginx, branchLatest) || validInstallBranch(websrv.Nginx, "1.29.0; rm -rf /") {
		t.Fatal("nginx 传入 latest 或任意字符串应被拒绝")
	}
	if defaultInstallBranch(websrv.Nginx) != branchStable || defaultInstallBranch(websrv.Tengine) != branchStable || defaultInstallBranch(websrv.Caddy) != branchLatest {
		t.Fatal("默认分支应为各引擎首选项（stable/latest）")
	}

	// 选源：有镜像的引擎国内走镜像、海外/未知走官方；手动指定优先；
	// 无镜像引擎（caddy/apache/tengine）一律官方源
	if got := resolveInstallSource(websrv.Nginx, srcAuto, "cn"); got != srcMirror {
		t.Fatalf("nginx auto+cn 应走镜像站，got %s", got)
	}
	if got := resolveInstallSource(websrv.Nginx, srcAuto, "intl"); got != srcOfficial {
		t.Fatalf("nginx auto+intl 应走官方源，got %s", got)
	}
	if got := resolveInstallSource(websrv.Nginx, srcAuto, "unknown"); got != srcOfficial {
		t.Fatalf("nginx auto+unknown 应回落官方源，got %s", got)
	}
	if got := resolveInstallSource(websrv.Nginx, srcOfficial, "cn"); got != srcOfficial {
		t.Fatalf("手动官方源不应被地域覆盖，got %s", got)
	}
	if got := resolveInstallSource(websrv.Caddy, srcMirror, "cn"); got != srcOfficial {
		t.Fatalf("caddy 无镜像，指定镜像站应回落官方源，got %s", got)
	}
	if got := resolveInstallSource(websrv.Apache, srcMirror, "cn"); got != srcOfficial {
		t.Fatalf("apache 用发行版镜像，指定镜像站应回落官方源，got %s", got)
	}

	// 脚本按分支/源分发：nginx 分支=URL 路径段，镜像=USTC 域名
	off := nginxInstallScript(branchStable, srcOfficial)
	if !strings.Contains(off, `deb [signed-by=/usr/share/keyrings/nginx-archive-keyring.gpg] https://nginx.org/packages/$ID $codename nginx`) {
		t.Fatalf("nginx stable+official 仓库行不符:\n%s", off)
	}
	if strings.Contains(off, "/mainline") {
		t.Fatal("nginx stable 脚本不应包含 /mainline 路径")
	}
	mainMir := nginxInstallScript(branchMainline, srcMirror)
	if !strings.Contains(mainMir, "https://mirrors.ustc.edu.cn/nginx/mainline/$ID $codename nginx") {
		t.Fatalf("nginx mainline+mirror 仓库行不符:\n%s", mainMir)
	}
	if !strings.Contains(mainMir, "https://mirrors.ustc.edu.cn/nginx/mainline/centos/$releasever/$basearch/") {
		t.Fatal("nginx mainline+mirror yum baseurl 不符")
	}

	orm := openRestyInstallScript(srcMirror)
	if !strings.Contains(orm, "https://mirrors.ustc.edu.cn/openresty/$repo $codename $comp") ||
		!strings.Contains(orm, "https://mirrors.ustc.edu.cn/openresty/pubkey.gpg") {
		t.Fatalf("openresty mirror 脚本未指向 USTC:\n%s", orm)
	}
	oroff := openRestyInstallScript(srcOfficial)
	if !strings.Contains(oroff, "https://openresty.org/package/$repo $codename $comp") {
		t.Fatalf("openresty official 脚本仓库行不符:\n%s", oroff)
	}

	ten := tengineInstallScript(branchStable)
	if !strings.Contains(ten, "TE_VER=3.1.0") || !strings.Contains(ten, "https://tengine.taobao.org/download/tengine-3.1.0.tar.gz") {
		t.Fatal("tengine stable 应为 3.1.0 + taobao.org")
	}
	tenMain := tengineInstallScript(branchMainline)
	if !strings.Contains(tenMain, "TE_VER=3.2.1") || !strings.Contains(tenMain, "https://github.com/alibaba/tengine/archive/refs/tags/3.2.1.tar.gz") {
		t.Fatal("tengine mainline 应为 3.2.1 + GitHub tag tarball")
	}

	// installScriptFor 分发：非法引擎报错；合法引擎脚本非空
	if s, ok := installScriptFor(websrv.Nginx, branchStable, srcMirror); !ok || s == "" {
		t.Fatal("installScriptFor(nginx) 应返回脚本")
	}
	if _, ok := installScriptFor("lighttpd", branchLatest, srcAuto); ok {
		t.Fatal("未知引擎应返回 false")
	}
}

// TestClassifyRegion 地域归类：CN 大小写不敏感归 cn，其余归 intl。
func TestClassifyRegion(t *testing.T) {
	if got := classifyRegion("CN"); got != "cn" {
		t.Fatalf("CN 应归 cn，got %s", got)
	}
	if got := classifyRegion("us"); got != "intl" {
		t.Fatalf("us 应归 intl，got %s", got)
	}
}

func caddyEngine() websrv.Engine {
	return websrv.Engine{Name: websrv.Caddy, Family: websrv.FamilyCaddy, LogDir: "/var/log/caddy", SiteConfDir: "/etc/caddy/conf.d", SiteConfExt: ".caddy"}
}

func apacheEngine() websrv.Engine {
	return websrv.Engine{Name: websrv.Apache, Family: websrv.FamilyApache, LogDir: "/var/log/apache2", SiteConfDir: "/etc/apache2/conf-enabled", SiteConfExt: ".conf"}
}

// TestGenCaddyConfAddressScheme 地址方案映射 nginx 语义：无证书 http://、
// 证书+强制 HTTPS 裸域名（Caddy 自动 80→443 跳转）、仅证书 https://。
func TestGenCaddyConfAddressScheme(t *testing.T) {
	e := caddyEngine()
	base := Site{WebServer: websrv.Caddy, Name: "demo", Domains: "a.com b.com", Type: "static", Root: "/www/wwwroot/demo"}

	out := genCaddyConf(e, &base)
	if !strings.Contains(out, "http://a.com, http://b.com") {
		t.Fatalf("无证书应为 http:// 前缀，got:\n%s", out)
	}
	if strings.Contains(out, "\ttls ") {
		t.Fatalf("无证书不应输出 tls 行，got:\n%s", out)
	}

	tlsNoForce := base
	tlsNoForce.SSLCert, tlsNoForce.SSLKey = "/certs/a.pem", "/certs/a.key"
	out = genCaddyConf(e, &tlsNoForce)
	if !strings.Contains(out, "https://a.com, https://b.com") {
		t.Fatalf("仅证书应为 https:// 前缀，got:\n%s", out)
	}
	if !strings.Contains(out, "\ttls /certs/a.pem /certs/a.key\n") {
		t.Fatalf("证书行缺失，got:\n%s", out)
	}

	tlsForce := tlsNoForce
	tlsForce.ForceHTTPS = true
	out = genCaddyConf(e, &tlsForce)
	if strings.Contains(out, "http://") || strings.Contains(out, "https://") {
		t.Fatalf("强制 HTTPS 应为裸域名（Caddy 自动跳转），got:\n%s", out)
	}
	if !strings.Contains(out, "\na.com, b.com {\n") {
		t.Fatalf("裸域名地址块缺失，got:\n%s", out)
	}
}

func TestGenCaddyConfStaticPHPProxy(t *testing.T) {
	e := caddyEngine()

	php := Site{WebServer: websrv.Caddy, Name: "php1", Domains: "p.com", Type: "php", Root: "/www/p"}
	out := genCaddyConf(e, &php)
	if !strings.Contains(out, "\tphp_fastcgi unix//run/php/php-fpm.sock\n") {
		t.Fatalf("php_fastcgi unix socket 缺失，got:\n%s", out)
	}
	if !strings.Contains(out, "\tfile_server\n") {
		t.Fatalf("file_server 缺失，got:\n%s", out)
	}

	proxy := Site{WebServer: websrv.Caddy, Name: "px", Domains: "x.com", Type: "proxy",
		Upstream: "http://127.0.0.1:8080", Locations: `[{"prefix":"/api","target":"http://127.0.0.1:9000"}]`}
	out = genCaddyConf(e, &proxy)
	for _, want := range []string{
		"@loc0 path /api*",
		"handle @loc0 {",
		"reverse_proxy http://127.0.0.1:9000",
		"reverse_proxy http://127.0.0.1:8080",
		"header_up Host {host}",
		"header_up X-Real-IP {http.request.remote.host}",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("反代块缺 %q，got:\n%s", want, out)
		}
	}

	tlsUp := proxy
	tlsUp.Upstream = "https://127.0.0.1:8443"
	out = genCaddyConf(e, &tlsUp)
	if !strings.Contains(out, "tls_insecure_skip_verify") {
		t.Fatalf("https 上游应跳过后端证书校验，got:\n%s", out)
	}

	unixUp := proxy
	unixUp.Upstream = "unix:/run/app.sock"
	out = genCaddyConf(e, &unixUp)
	if !strings.Contains(out, "reverse_proxy unix//run/app.sock") {
		t.Fatalf("unix socket 上游应转 unix// 形态，got:\n%s", out)
	}
}

func TestGenApacheConf(t *testing.T) {
	e := apacheEngine()
	base := Site{WebServer: websrv.Apache, Name: "demo", Domains: "a.com b.com", Type: "static", Root: "/www/wwwroot/demo"}

	out := genApacheConf(e, &base)
	logAcc := filepath.Join("/var/log/apache2", "clupanel_demo.access.log")
	logErr := filepath.Join("/var/log/apache2", "clupanel_demo.error.log")
	for _, want := range []string{
		"<VirtualHost *:80>",
		"ServerName a.com",
		"ServerAlias b.com",
		"DocumentRoot /www/wwwroot/demo",
		"ErrorDocument 404 /404.html",
		`CustomLog "` + logAcc + `" clupanel`,
		"ErrorLog " + logErr,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("静态 vhost 缺 %q，got:\n%s", want, out)
		}
	}

	tlsForce := base
	tlsForce.SSLCert, tlsForce.SSLKey, tlsForce.ForceHTTPS = "/certs/a.pem", "/certs/a.key", true
	out = genApacheConf(e, &tlsForce)
	if !strings.Contains(out, "RewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [R=301,L,NE]") {
		t.Fatalf("强制 HTTPS 跳转 vhost 缺失，got:\n%s", out)
	}
	for _, want := range []string{"<VirtualHost *:443>", "SSLEngine on", "SSLCertificateFile /certs/a.pem", "SSLCertificateKeyFile /certs/a.key"} {
		if !strings.Contains(out, want) {
			t.Fatalf("SSL vhost 缺 %q，got:\n%s", want, out)
		}
	}

	php := base
	php.Name, php.Type = "php1", "php"
	out = genApacheConf(e, &php)
	if !strings.Contains(out, `SetHandler "proxy:unix:/run/php/php-fpm.sock|fcgi://localhost"`) {
		t.Fatalf("php SetHandler 缺失，got:\n%s", out)
	}
	if !strings.Contains(out, "RewriteRule . /index.php [L]") {
		t.Fatalf("前端控制器回退缺失，got:\n%s", out)
	}

	proxy := base
	proxy.Name, proxy.Type, proxy.Upstream = "px", "proxy", "http://127.0.0.1:8080"
	out = genApacheConf(e, &proxy)
	for _, want := range []string{"ProxyPreserveHost On", "<Location \"/\">", "ProxyPass \"http://127.0.0.1:8080/\"", "X-Forwarded-Proto"} {
		if !strings.Contains(out, want) {
			t.Fatalf("反代 vhost 缺 %q，got:\n%s", want, out)
		}
	}
	tlsUp := proxy
	tlsUp.Upstream = "https://10.0.0.2:8443"
	out = genApacheConf(e, &tlsUp)
	if !strings.Contains(out, "SSLProxyVerify none") {
		t.Fatalf("https 上游应关闭证书校验，got:\n%s", out)
	}
}

// TestConfPathPerEngine 配置文件目录与扩展名按引擎分发。
func TestConfPathPerEngine(t *testing.T) {
	cases := []struct {
		webServer string
		dir       string
		ext       string
	}{
		{websrv.Nginx, "/etc/nginx/conf.d", ".conf"},
		{websrv.Tengine, "/usr/local/tengine/conf/conf.d", ".conf"},
		{websrv.Caddy, "/etc/caddy/conf.d", ".caddy"},
	}
	for _, tc := range cases {
		s := Site{WebServer: tc.webServer, Name: "demo"}
		wantOn := filepath.Join(tc.dir, "clupanel_demo"+tc.ext)
		wantOff := wantOn + ".off"
		if got := confPath(&s, true); got != wantOn {
			t.Fatalf("confPath(%s) = %s, want %s", tc.webServer, got, wantOn)
		}
		if got := confPath(&s, false); got != wantOff {
			t.Fatalf("confPath off(%s) = %s, want %s", tc.webServer, got, wantOff)
		}
	}
	// Apache 目录按发行版运行时探测（apache2 vs httpd），只断言扩展名与文件名
	s := Site{WebServer: websrv.Apache, Name: "demo"}
	if got := confPath(&s, true); filepath.Base(got) != "clupanel_demo.conf" {
		t.Fatalf("apache confPath = %s", got)
	}
}

// TestSiteLogPathFor 引擎感知的站点日志路径：nginx 经测试变量注入，caddy 无
// 独立错误日志回退 access。
func TestSiteLogPathFor(t *testing.T) {
	old := nginxLogDir
	nginxLogDir = "/tmp/test-nginx-log"
	t.Cleanup(func() { nginxLogDir = old })

	s := Site{Name: "demo"}
	if got := siteLogPathFor(&s, "error"); got != filepath.Join(nginxLogDir, "clupanel_demo.error.log") {
		t.Fatalf("nginx error log = %s", got)
	}
	if got := siteLogPathFor(&s, "access"); got != filepath.Join(nginxLogDir, "clupanel_demo.access.log") {
		t.Fatalf("nginx access log = %s", got)
	}
	cs := Site{WebServer: websrv.Caddy, Name: "demo"}
	if got := siteLogPathFor(&cs, "error"); got != filepath.Join("/var/log/caddy", "clupanel_demo.access.log") {
		t.Fatalf("caddy error 应回退 access 日志，got %s", got)
	}
}

func TestEngineNameHelpers(t *testing.T) {
	s := Site{}
	if got := engineNameOf(&s); got != websrv.Nginx {
		t.Fatalf("空 web_server 应回退 nginx，got %s", got)
	}
	s.WebServer = "lighttpd"
	if got := engineNameOf(&s); got != websrv.Nginx {
		t.Fatalf("未知引擎应回退 nginx，got %s", got)
	}
	if !validEngineName("") || !validEngineName(websrv.OpenResty) || !validEngineName(websrv.Tengine) || validEngineName("lighttpd") {
		t.Fatal("validEngineName 判定不符")
	}
}

// TestGenNginxConfTengine tengine 站点走 nginx 家族模板，日志路径按引擎
// 解析到 /var/log/tengine（conf 里的路径必须与引擎侧实际目录一致）。
func TestGenNginxConfTengine(t *testing.T) {
	s := Site{WebServer: websrv.Tengine, Name: "demo", Domains: "a.com", Type: "static", Root: "/www/wwwroot/demo"}
	out := genConf(&s)
	for _, want := range []string{
		"/var/log/tengine/clupanel_demo.access.log",
		"/var/log/tengine/clupanel_demo.error.log",
		"root /www/wwwroot/demo",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("tengine 站点 conf 缺 %q，got:\n%s", want, out)
		}
	}
	if got := siteLogPathFor(&s, "access"); got != filepath.Join("/var/log/tengine", "clupanel_demo.access.log") {
		t.Fatalf("tengine 日志路径 = %s", got)
	}
}
