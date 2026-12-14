package website

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cnb.cool/hanyuxin/panel/internal/websrv"
)

// TestApacheLogFormatContent LogFormat 指令合法性：每个 %{ 必须在格式串内闭合
//（花括号参数吞到下一个 } 才停，闭合前出现 \ 或空格 = 指令落在引号上，apache
// 报 Unrecognized LogFormat directive 起不来——2026-12-14 真机踩中）。
func TestApacheLogFormatContent(t *testing.T) {
	line := apacheLogFormatContent
	start := strings.Index(line, `"`)
	end := strings.LastIndex(line, `"`)
	if start < 0 || end <= start {
		t.Fatalf("LogFormat 格式串缺失: %s", line)
	}
	format := line[start+1 : end]
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		rest := format[i:]
		if !strings.HasPrefix(rest, "%{") {
			continue
		}
		closeIdx := strings.Index(rest, "}")
		if esc, sp := strings.Index(rest, "\\"), strings.Index(rest, " "); closeIdx < 0 ||
			(esc >= 0 && esc < closeIdx) || (sp >= 0 && sp < closeIdx) {
			t.Fatalf("%%{ 未在格式串内闭合（下一个 } 前出现 \\ 或空格）: %q", rest)
		}
		i += closeIdx
	}
}

// TestEngineShellScriptsParse 全部安装/卸载脚本过 bash -n 语法门：bash 的语法错误
// 只在远端执行时才炸（如 openresty 脚本漏分号在 Debian 真机上 exit 2），必须前移。
func TestEngineShellScriptsParse(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash 不可用，跳过脚本语法检查")
	}
	scripts := map[string]string{
		"nginx-install-pin-official":    nginxInstallScript(srcOfficial, "1.30.9"),
		"nginx-install-pin-mirror":      nginxInstallScript(srcMirror, "1.31.11"),
		"nginx-install-latest-official": nginxInstallScript(srcOfficial, ""),
		"nginx-install-latest-mirror":   nginxInstallScript(srcMirror, ""),
		"openresty-install-official":    openRestyInstallScript(srcOfficial, ""),
		"openresty-install-mirror-pin":  openRestyInstallScript(srcMirror, "1.31.9.1"),
		"tengine-install-310":           tengineInstallScript("3.1.0"),
		"tengine-install-321":           tengineInstallScript("3.2.1"),
		"tengine-install-default":       tengineInstallScript(""),
		"caddy-install":                 caddyInstallScript(""),
		"caddy-install-pin":             caddyInstallScript("2.11.9"),
		"apache-install":                apacheInstallScript(""),
		"apache-install-pin":            apacheInstallScript("2.4.63"),
		"nginx-uninstall":               nginxUninstallScript,
		"openresty-uninst":              openRestyUninstallScript,
		"tengine-uninst":                tengineUninstallScript,
		"caddy-uninstall":               caddyUninstallScript,
		"apache-uninstall":              apacheUninstallScript,
		"nginx-versions-official":       mustVersionsScript(t, websrv.Nginx, srcOfficial),
		"nginx-versions-mirror":         mustVersionsScript(t, websrv.Nginx, srcMirror),
		"openresty-versions-mirror":     mustVersionsScript(t, websrv.OpenResty, srcMirror),
		"caddy-versions":                mustVersionsScript(t, websrv.Caddy, srcOfficial),
		"apache-versions":               mustVersionsScript(t, websrv.Apache, srcOfficial),
	}
	for name, script := range scripts {
		cmd := exec.Command(bash, "-n")
		cmd.Stdin = strings.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s 脚本语法错误: %v\n%s", name, err, out)
		}
	}
}

// mustVersionsScript 生成版本清单脚本（未知引擎直接失败）。
func mustVersionsScript(t *testing.T, name, source string) string {
	t.Helper()
	s, ok := versionsScriptFor(name, source)
	if !ok {
		t.Fatalf("versionsScriptFor(%s) 应返回脚本", name)
	}
	return s
}

// TestInstallVersionSourceOptions 版本号钉装 × 安装源：版本白名单、按地域选源、
// 脚本内容按版本/源分发、tengine 直链选择。
func TestInstallVersionSourceOptions(t *testing.T) {
	if !validInstallVersion("") || !validInstallVersion("1.30.9") || !validInstallVersion("3.2.1") {
		t.Fatal("空与常规版本号应通过校验")
	}
	for _, bad := range []string{"1.30.9; rm -rf /", "latest", "1.x", ".9", "1.", "v1.2", "1 2"} {
		if validInstallVersion(bad) {
			t.Fatalf("非法版本号 %q 应被拒绝", bad)
		}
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

	// nginx 双仓库：stable+mainline 仓库行都在（版本列表才能同时看到两条线），
	// 镜像=USTC 域名
	off := nginxInstallScript(srcOfficial, "1.30.9")
	if !strings.Contains(off, `https://nginx.org/packages/$ID $codename nginx`) ||
		!strings.Contains(off, `https://nginx.org/packages/mainline/$ID $codename nginx`) {
		t.Fatalf("nginx official 脚本应同时写入 stable+mainline 仓库行:\n%s", off)
	}
	if !strings.Contains(off, `apt-get install -y --allow-downgrades "nginx=$DEBVER"`) || !strings.Contains(off, `UPVER="1.30.9"`) {
		t.Fatalf("nginx 钉版安装应解析 madison 后以 --allow-downgrades 钉装:\n%s", off)
	}
	mir := nginxInstallScript(srcMirror, "")
	if !strings.Contains(mir, "https://mirrors.ustc.edu.cn/nginx/$ID $codename nginx") ||
		!strings.Contains(mir, "https://mirrors.ustc.edu.cn/nginx/mainline/$ID $codename nginx") ||
		!strings.Contains(mir, "https://mirrors.ustc.edu.cn/nginx/mainline/centos/$releasever/$basearch/") {
		t.Fatalf("nginx mirror 脚本双仓库行不符:\n%s", mir)
	}
	if strings.Contains(mir, "https://nginx.org/packages/") {
		t.Fatal("nginx mirror 脚本不应回退官方域名")
	}

	orm := openRestyInstallScript(srcMirror, "1.31.9.1")
	if !strings.Contains(orm, "https://mirrors.ustc.edu.cn/openresty/$repo $codename $comp") ||
		!strings.Contains(orm, "https://mirrors.ustc.edu.cn/openresty/pubkey.gpg") ||
		!strings.Contains(orm, `UPVER="1.31.9.1"`) {
		t.Fatalf("openresty mirror 钉版脚本不符:\n%s", orm)
	}

	ten := tengineInstallScript("3.1.0")
	if !strings.Contains(ten, `TE_VER="3.1.0"`) || !strings.Contains(ten, "https://tengine.taobao.org/download/tengine-3.1.0.tar.gz") {
		t.Fatal("tengine 3.1.0 应为 taobao.org 直链")
	}
	tenMain := tengineInstallScript("3.2.1")
	if !strings.Contains(tenMain, `TE_VER="3.2.1"`) ||
		!strings.Contains(tenMain, "https://github.com/alibaba/tengine/archive/refs/tags/3.2.1.tar.gz") ||
		!strings.Contains(tenMain, "https://ghfast.top/https://github.com/alibaba/tengine/archive/refs/tags/3.2.1.tar.gz") ||
		!strings.Contains(tenMain, "gzip -t /tmp/tengine.tar.gz") {
		t.Fatal("tengine 3.2.1 应为 GitHub 直链 + CDN 回退链 + gzip 校验")
	}
	if !strings.Contains(tengineInstallScript(""), `TE_VER="3.1.0"`) {
		t.Fatal("tengine 空版本应默认 3.1.0")
	}
	if got := tengineTarballURL("3.1.0"); got != "https://tengine.taobao.org/download/tengine-3.1.0.tar.gz" {
		t.Fatalf("tengineTarballURL(3.1.0) = %s", got)
	}
	if got := tengineTarballURL("3.2.1"); got != "https://github.com/alibaba/tengine/archive/refs/tags/3.2.1.tar.gz" {
		t.Fatalf("tengineTarballURL(3.2.1) = %s", got)
	}
	if tengineOnGitHub("3.1.0") || !tengineOnGitHub("3.2.0") || tengineOnGitHub("2.2.2") {
		t.Fatal("tengineOnGitHub 版本线判定不符")
	}

	// apache 双包名钉版：deb apache2 / rpm httpd（+mod_ssl）
	ap := apacheInstallScript("2.4.63")
	if !strings.Contains(ap, `apt-get install -y --allow-downgrades "apache2=$DEBVER"`) ||
		!strings.Contains(ap, `dnf install -y "$PKGVER" mod_ssl`) {
		t.Fatalf("apache 钉版脚本应区分 apache2/httpd 包名:\n%s", ap)
	}

	// installScriptFor 分发：非法引擎报错；合法引擎脚本非空
	if s, ok := installScriptFor(websrv.Nginx, srcMirror, "1.30.9"); !ok || s == "" {
		t.Fatal("installScriptFor(nginx) 应返回脚本")
	}
	if _, ok := installScriptFor("lighttpd", srcAuto, ""); ok {
		t.Fatal("未知引擎应返回 false")
	}

	// versionsScriptFor：nginx/openresty/caddy/apache 生成清单脚本
	if _, ok := versionsScriptFor("lighttpd", srcAuto); ok {
		t.Fatal("未知引擎的版本清单脚本应返回 false")
	}
	vs := mustVersionsScript(t, websrv.Nginx, srcMirror)
	if !strings.Contains(vs, "apt-cache madison nginx") && !strings.Contains(vs, "dnf --showduplicates list nginx") {
		t.Fatalf("nginx 版本清单应拉 madison/dnf:\n%s", vs)
	}
}

// TestParseRepoVersions madison / dnf 清单解析：提上游版本、去后缀与 epoch、
// 去重、降序。
func TestParseRepoVersions(t *testing.T) {
	madison := `nginx | 1.31.11-1~bookworm | https://nginx.org/packages/mainline/debian
nginx | 1.30.9-1~bookworm | https://nginx.org/packages/debian
nginx | 1.30.9-1~bullseye | https://nginx.org/packages/debian
`
	got := parseRepoVersions(madison)
	want := []string{"1.31.11", "1.30.9"}
	if len(got) != len(want) {
		t.Fatalf("madison 解析去重失败: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("madison 解析 = %v, want %v", got, want)
		}
	}

	dnf := `Last metadata expiration check: 0:01:01 ago.
Available Packages
nginx.x86_64                1.31.11-1.el9.ngx        clupanel-nginx-mainline
nginx.x86_64                1.30.9-1.el9.ngx         clupanel-nginx-stable
`
	got = parseRepoVersions(dnf)
	if len(got) != 2 || got[0] != "1.31.11" || got[1] != "1.30.9" {
		t.Fatalf("dnf 清单解析 = %v", got)
	}

	epoch := `apache2 | 2:2.4.63-1ubuntu2 | http://archive.ubuntu.com/ubuntu
`
	got = parseRepoVersions(epoch)
	if len(got) != 1 || got[0] != "2.4.63" {
		t.Fatalf("epoch 前缀应被剥离: %v", got)
	}

	if got := parseRepoVersions("Available Packages\nnginx.x86_64 (none)"); len(got) != 0 {
		t.Fatalf("非版本行应被跳过: %v", got)
	}

	// apt 进度噪音混入清单：Fetched/Need 行的两段以内数字不算版本
	noise := `Fetched 168 kB in 1s (3,284 kB/s)
Need to get 14.8 MB of archives.
nginx | 1.30.9-1~bookworm | https://nginx.org/packages/debian
`
	got = parseRepoVersions(noise)
	if len(got) != 1 || got[0] != "1.30.9" {
		t.Fatalf("进度噪音行应被跳过: %v", got)
	}
}

// TestVersionLess 数字段逐段比较。
func TestVersionLess(t *testing.T) {
	if !versionLess("1.30.9", "1.31.11") || !versionLess("1.9", "1.10") || versionLess("2.0", "1.30") {
		t.Fatal("versionLess 数字比较不符")
	}
	if !versionLess("1.2", "1.2.1") || versionLess("1.2.1", "1.2") {
		t.Fatal("缺段应视为更小")
	}
}

// TestValidInstallVersionNginxPin nginx 钉版脚本运行时解析段防注入：版本号白名单
// 已在 Go 侧校验，这里确认脚本对正常版本号的 madison 匹配逻辑形态正确。
func TestValidInstallVersionNginxPin(t *testing.T) {
	s := nginxInstallScript(srcOfficial, "1.30.9")
	for _, want := range []string{
		`apt-cache madison nginx | awk -F'|' -v want="$UPVER"`,
		`if ($2==want || $2 ~ "^"want"[-~+]")`,
		`仓库中不存在版本 $UPVER`,
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("nginx 钉版解析段缺 %q", want)
		}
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
// 证书（强制与否）https://，强制 HTTPS 额外输出 http:// 接管块（挑战直通+重定向）。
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
	// 裸域名地址会让 Caddy 自动建 80→443 跳转（杀掉 ACME HTTP-01 挑战直通）：
	// 主块 https:// 前缀 + 独立 http:// 接管块（挑战直通 + 其余重定向）
	if !strings.Contains(out, "\nhttps://a.com, https://b.com {\n") {
		t.Fatalf("强制 HTTPS 主块应为 https:// 前缀，got:\n%s", out)
	}
	if !strings.Contains(out, "\nhttp://a.com, http://b.com {\n") {
		t.Fatalf("80 接管块缺失，got:\n%s", out)
	}
	if !strings.Contains(out, "@acme path /.well-known/acme-challenge/*") {
		t.Fatalf("挑战直通路径缺失，got:\n%s", out)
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
