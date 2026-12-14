// Web 服务器引擎层：按 Site.WebServer 分发配置生成（nginx 家族共用模板 /
// Caddyfile / Apache vhost）、站点 conf 与日志路径、运行时资产保障与安装。
package website

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"cnb.cool/hanyuxin/panel/internal/execx"
	"cnb.cool/hanyuxin/panel/internal/websrv"
)

// engineNameOf 站点所属引擎（历史数据无 web_server 字段 → nginx）。
func engineNameOf(s *Site) string {
	if _, err := websrv.Resolve(s.WebServer); err == nil {
		return s.WebServer
	}
	return websrv.Nginx
}

func engineOf(s *Site) websrv.Engine {
	e, _ := websrv.Resolve(engineNameOf(s))
	return e
}

// validEngineName 引擎名是否受支持（空 = 默认 nginx）。
func validEngineName(name string) bool {
	if name == "" {
		return true
	}
	_, err := websrv.Resolve(name)
	return err == nil
}

// pickDefaultEngine 面板自建站点（容器反代等）的默认引擎：nginx 优先（历史
// 行为锚定），未安装时回退到任一已装引擎。
func pickDefaultEngine() string {
	for _, name := range []string{websrv.Nginx, websrv.OpenResty, websrv.Tengine, websrv.Caddy, websrv.Apache} {
		e, err := websrv.Resolve(name)
		if err == nil && e.Installed() {
			return name
		}
	}
	return websrv.Nginx
}

// ---- 配置生成 ----

func genConf(s *Site) string {
	switch engineOf(s).Family {
	case websrv.FamilyCaddy:
		return genCaddyConf(engineOf(s), s)
	case websrv.FamilyApache:
		return genApacheConf(engineOf(s), s)
	default:
		return genNginxConf(s)
	}
}

// confPath 站点配置文件路径（按站点引擎解析目录与扩展名）。
func confPath(s *Site, enabled bool) string {
	e := engineOf(s)
	name := "clupanel_" + s.Name + e.SiteConfExt
	if enabled {
		return filepath.Join(e.SiteConfDir, name)
	}
	return filepath.Join(e.SiteConfDir, name+".off")
}

// siteLogPathFor 站点访问/错误日志路径。nginx 引擎经 nginxLogDir 变量取值
// （测试注入临时目录）；其余引擎按运行时解析的日志目录。Caddy 只有 JSON
// 访问日志，无 per-site 错误日志。
func siteLogPathFor(s *Site, kind string) string {
	e := engineOf(s)
	dir := e.LogDir
	if e.Name == websrv.Nginx {
		dir = nginxLogDir
	}
	if e.Family == websrv.FamilyCaddy && kind != "access" {
		kind = "access"
	}
	return filepath.Join(dir, fmt.Sprintf("clupanel_%s.%s.log", s.Name, kind))
}

// phpSocketPath 归一化 PHP-FPM Socket（去掉可选的 unix: 前缀，返回裸路径）。
func phpSocketPath(s *Site) string {
	sock := s.PHPSocket
	if sock == "" {
		sock = "/run/php/php-fpm.sock"
	}
	return strings.TrimPrefix(sock, "unix:")
}

func genNginxConf(s *Site) string {
	domains := strings.Join(splitDomains(s.Domains), " ")
	logAcc := fmt.Sprintf("%s/clupanel_%s.access.log", engineOf(s).LogDir, s.Name)
	logErr := fmt.Sprintf("%s/clupanel_%s.error.log", engineOf(s).LogDir, s.Name)
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }

	if s.SSLCert != "" && s.SSLKey != "" {
		if s.ForceHTTPS {
			// 强制 HTTPS 的 301 不能放 server 块顶（return 在 location 选择前执行，
			// 会杀掉 ACME HTTP-01 挑战直通）——挑战路径豁免 + 其余请求在 location / 内跳转
			w("server {\n    listen 80;\n    server_name %s;\n", domains)
			w("    location ^~ /.well-known/acme-challenge/ {\n        root %s;\n    }\n", acmeChallengeRootDir)
			w("    location / {\n        return 301 https://$host$request_uri;\n    }\n}\n\n")
		}
		w("server {\n    listen 443 ssl;\n    server_name %s;\n", domains)
		w("    ssl_certificate %s;\n    ssl_certificate_key %s;\n", s.SSLCert, s.SSLKey)
	} else {
		w("server {\n    listen 80;\n    server_name %s;\n", domains)
	}
	w("    access_log %s clupanel;\n    error_log %s;\n", logAcc, logErr)
	if s.Antimap {
		// 反测绘与蜜罐：站点 conf 内唯一与片段的连接点，genConf 按 DB 状态输出；
		// 片段内自带 404 归一版 error_page，下方 static/php 分支不再重复输出原行
		//（同 server 块两条同 code 的 error_page 会取先声明条目，双来源易歧义）。
		w("    # 反测绘与蜜罐（404 归一/慢速陷阱/canary 令牌）——由面板站点管理维护，勿手工删除\n")
		w("    include %s;\n", antimapInclude)
	}
	if s.RealIPHeader != "" {
		// 客户端真实 IP（CDN 透传）：nginx realip 模块按信任网段把指定请求头还原
		// 进 $remote_addr，访问日志、流量统计与反代透传给上游的 IP 均为真实访客。
		// recursive on 自右向左跳过信任段 IP：CDN 回源追加的链路 IP 被剔除，
		// 客户端伪造的头仅在整体位于信任网段之外时才可能生效。
		w("    # 客户端真实 IP（CDN 透传）——由面板站点管理维护，勿手工删除\n")
		for _, from := range realIPFromList(s.RealIPFrom) {
			w("    set_real_ip_from %s;\n", from)
		}
		w("    real_ip_header %s;\n    real_ip_recursive on;\n", s.RealIPHeader)
	}

	switch s.Type {
	case "static":
		w("    root %s;\n    index index.html index.htm;\n", s.Root)
		// 默认 404 页：根目录 404.html（创建站点时自动写入，接入腾讯公益404）；
		// try_files 兜底改 =404，否则任意路径都回 index.html，404 页永远不会触发。
		// 反测绘片段自带归一版 error_page（403/405/410 等一并改写），此处跳过
		if !s.Antimap {
			w("    error_page 404 /404.html;\n")
		}
		w("    location / {\n        try_files $uri $uri/ =404;\n    }\n")
	case "php":
		w("    root %s;\n    index index.php index.html;\n", s.Root)
		// nginx 层 404 兜底到 404.html；动态路由 404 仍由 PHP 框架输出
		if !s.Antimap {
			w("    error_page 404 /404.html;\n")
		}
		w("    location / {\n        try_files $uri $uri/ /index.php?$query_string;\n    }\n")
		sock := phpSocketPath(s)
		if strings.HasPrefix(sock, "/") {
			sock = "unix:" + sock
		}
		w("    location ~ \\.php$ {\n        fastcgi_pass %s;\n        fastcgi_index index.php;\n        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;\n        include fastcgi_params;\n    }\n", sock)
	case "proxy":
		w("    location / {\n        proxy_pass %s;\n", s.Upstream)
		// upstream 为 https（如反代面板自身 TLS）时不校验后端证书（自签/私有 CA 常见）
		if strings.HasPrefix(s.Upstream, "https://") {
			w("        proxy_ssl_verify off;\n")
		}
		w("        proxy_set_header Host $host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n        proxy_http_version 1.1;\n        proxy_set_header Upgrade $http_upgrade;\n        proxy_set_header Connection \"upgrade\";\n        proxy_read_timeout 300s;\n    }\n")
		var extra []proxyLoc
		_ = json.Unmarshal([]byte(s.Locations), &extra)
		for _, l := range extra {
			if l.Prefix == "" || l.Target == "" {
				continue
			}
			w("    location %s {\n        proxy_pass %s;\n        proxy_set_header Host $host;\n        proxy_set_header X-Real-IP $remote_addr;\n        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n        proxy_set_header X-Forwarded-Proto $scheme;\n        proxy_http_version 1.1;\n        proxy_set_header Upgrade $http_upgrade;\n        proxy_set_header Connection \"upgrade\";\n    }\n", l.Prefix, l.Target)
		}
	}
	w("}\n")
	return b.String()
}

// genCaddyConf Caddyfile 站点块。地址方案与 nginx genConf 语义对齐：
//   - 无证书：http:// 前缀（仅 80，无自动 HTTPS）；
//   - 有证书（强制与否）：https:// 前缀（仅 443）；强制 HTTPS 额外输出独立
//     http:// 接管块（挑战直通 + 其余 80 请求重定向）——裸域名地址会让 Caddy
//     自动建 80→443 跳转，把 ACME HTTP-01 挑战一并重定向杀掉。
func genCaddyConf(e websrv.Engine, s *Site) string {
	domains := splitDomains(s.Domains)
	hasTLS := s.SSLCert != "" && s.SSLKey != ""
	addrs := make([]string, 0, len(domains))
	for _, d := range domains {
		if hasTLS {
			addrs = append(addrs, "https://"+d)
		} else {
			addrs = append(addrs, "http://"+d)
		}
	}
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	w("# 云枢面板站点配置（clupanel_%s）——由面板站点管理维护，勿手工删除\n", s.Name)
	if hasTLS && s.ForceHTTPS {
		w("%s", caddyForceHTTPSHTTPBlock(domains, acmeChallengeRootDir))
	}
	w("%s {\n", strings.Join(addrs, ", "))
	w("\tlog {\n\t\toutput file %s\n\t}\n", filepath.Join(e.LogDir, fmt.Sprintf("clupanel_%s.access.log", s.Name)))
	if hasTLS {
		w("\ttls %s %s\n", s.SSLCert, s.SSLKey)
	}
	// 反测绘与蜜罐、realip 为 nginx 家族特性，Caddy 站点不输出（部署入口已拦截）
	switch s.Type {
	case "static", "php":
		w("\troot * %s\n", s.Root)
		if !s.Antimap {
			w("\thandle_errors 404 {\n\t\trewrite * /404.html\n\t\tfile_server\n\t}\n")
		}
		if s.Type == "php" {
			// php_fastcgi 自带前端控制器回退（try_files {path} {path}/index.php index.php）
			w("\tphp_fastcgi unix//%s\n", strings.TrimPrefix(phpSocketPath(s), "/"))
		}
		w("\tfile_server\n")
	case "proxy":
		var extra []proxyLoc
		_ = json.Unmarshal([]byte(s.Locations), &extra)
		// route 保序 + 长前缀优先，近似 nginx 最长前缀匹配；主反代兜底放最后
		sort.Slice(extra, func(i, j int) bool { return len(extra[i].Prefix) > len(extra[j].Prefix) })
		n := 0
		for _, l := range extra {
			if l.Prefix == "" || l.Target == "" {
				continue
			}
			w("\t@loc%d path %s*\n", n, l.Prefix)
			n++
		}
		w("\troute {\n")
		n = 0
		for _, l := range extra {
			if l.Prefix == "" || l.Target == "" {
				continue
			}
			w("\t\thandle @loc%d {\n", n)
			writeCaddyProxy(w, "\t\t\t", l.Target)
			w("\t\t}\n")
			n++
		}
		writeCaddyProxy(w, "\t\t", s.Upstream)
		w("\t}\n")
	}
	w("}\n")
	return b.String()
}

// writeCaddyProxy 反代块：Host 透传（对齐 nginx proxy_set_header Host $host）、
// X-Real-IP 注入（X-Forwarded-For/Proto 与 WebSocket 升级由 reverse_proxy 自动处理）；
// https 上游不校验后端证书（对齐 proxy_ssl_verify off，自签/私有 CA 常见）。
func writeCaddyProxy(w func(string, ...any), indent, upstream string) {
	target := upstream
	https := strings.HasPrefix(upstream, "https://")
	if strings.HasPrefix(upstream, "unix:") {
		target = "unix//" + strings.TrimPrefix(strings.TrimPrefix(upstream, "unix:"), "/")
	}
	w("%sreverse_proxy %s {\n", indent, target)
	w("%s\theader_up Host {host}\n", indent)
	w("%s\theader_up X-Real-IP {http.request.remote.host}\n", indent)
	if https {
		w("%s\ttransport http {\n%s\t\ttls_insecure_skip_verify\n%s\t}\n", indent, indent, indent)
	}
	w("%s}\n", indent)
}

// genApacheConf Apache vhost（conf-enabled/conf.d 目录加载）。SSL 依赖
// mod_ssl（安装时确保）；PHP 走 mod_proxy_fcgi 的 unix socket SetHandler。
func genApacheConf(e websrv.Engine, s *Site) string {
	domains := splitDomains(s.Domains)
	serverName, aliases := domains[0], strings.Join(domains[1:], " ")
	logAcc := filepath.Join(e.LogDir, fmt.Sprintf("clupanel_%s.access.log", s.Name))
	logErr := filepath.Join(e.LogDir, fmt.Sprintf("clupanel_%s.error.log", s.Name))
	hasTLS := s.SSLCert != "" && s.SSLKey != ""

	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	w("# 云枢面板站点配置（clupanel_%s）——由面板站点管理维护，勿手工删除\n", s.Name)

	if hasTLS && s.ForceHTTPS {
		// 挑战豁免：RewriteCond 跳过 ACME 路径，Alias 按 URI 直通挑战文件
		//（RewriteRule 在 vhost 级先于 Alias 执行，豁免后 Alias 才能命中）
		w("<VirtualHost *:80>\n")
		w("    ServerName %s\n", serverName)
		if aliases != "" {
			w("    ServerAlias %s\n", aliases)
		}
		w("    RewriteEngine On\n")
		w("    RewriteCond %%{REQUEST_URI} !^/\\.well-known/acme-challenge/\n")
		w("    RewriteRule ^ https://%%{HTTP_HOST}%%{REQUEST_URI} [R=301,L,NE]\n")
		w("    Alias /.well-known/acme-challenge/ %s/.well-known/acme-challenge/\n", acmeChallengeRootDir)
		w("    <Directory %s/.well-known/acme-challenge>\n        Require all granted\n    </Directory>\n", acmeChallengeRootDir)
		w("    ErrorLog %s\n    CustomLog \"%s\" clupanel\n", logErr, logAcc)
		w("</VirtualHost>\n\n")
	}

	port := "80"
	if hasTLS {
		port = "443"
	}
	w("<VirtualHost *:%s>\n", port)
	w("    ServerName %s\n", serverName)
	if aliases != "" {
		w("    ServerAlias %s\n", aliases)
	}
	if hasTLS {
		w("    SSLEngine on\n")
		w("    SSLCertificateFile %s\n", s.SSLCert)
		w("    SSLCertificateKeyFile %s\n", s.SSLKey)
	}
	switch s.Type {
	case "static", "php":
		w("    DocumentRoot %s\n", s.Root)
		w("    <Directory %s>\n        Options -Indexes +FollowSymLinks\n        AllowOverride All\n        Require all granted\n    </Directory>\n", s.Root)
		if s.Type == "php" {
			w("    DirectoryIndex index.php index.html\n")
			w("    <FilesMatch \\.php$>\n        SetHandler \"proxy:unix:%s|fcgi://localhost\"\n    </FilesMatch>\n", phpSocketPath(s))
			// 前端控制器回退（对齐 nginx try_files …/index.php）
			w("    <IfModule mod_rewrite.c>\n        RewriteEngine On\n        RewriteCond %%{REQUEST_FILENAME} !-f\n        RewriteCond %%{REQUEST_FILENAME} !-d\n        RewriteRule . /index.php [L]\n    </IfModule>\n")
		} else {
			w("    DirectoryIndex index.html index.htm\n")
		}
		if !s.Antimap {
			w("    ErrorDocument 404 /404.html\n")
		}
	case "proxy":
		if strings.HasPrefix(s.Upstream, "https://") {
			// 对齐 proxy_ssl_verify off：不校验 https 上游证书（自签/私有 CA 常见）
			w("    SSLProxyEngine on\n    SSLProxyVerify none\n    SSLProxyCheckPeerName off\n    SSLProxyCheckPeerExpire off\n")
		}
		w("    ProxyPreserveHost On\n")
		w("    RequestHeader set X-Forwarded-Proto \"https\" \"expr=%%{HTTPS}\"\n")
		w("    RequestHeader set X-Forwarded-Proto \"http\" \"expr=! %%{HTTPS}\"\n")
		writeApacheProxy(w, "/", s.Upstream)
		var extra []proxyLoc
		_ = json.Unmarshal([]byte(s.Locations), &extra)
		for _, l := range extra {
			if l.Prefix == "" || l.Target == "" {
				continue
			}
			writeApacheProxy(w, l.Prefix, l.Target)
		}
	}
	w("    ErrorLog %s\n    CustomLog \"%s\" clupanel\n", logErr, logAcc)
	w("</VirtualHost>\n")
	return b.String()
}

// writeApacheProxy 反代 Location：root 映射到上游根路径，附加前缀按“前缀保留”
// 拼进目标（对齐 nginx proxy_pass 不带 URI 的行为）；unix socket 走 pipe 语法。
func writeApacheProxy(w func(string, ...any), prefix, upstream string) {
	var target string
	switch {
	case strings.HasPrefix(upstream, "unix:"):
		target = strings.TrimSuffix(upstream, "/") + "|http://localhost"
		if prefix != "/" {
			target += prefix
		}
	default:
		target = strings.TrimSuffix(upstream, "/")
		if prefix == "/" {
			target += "/"
		} else {
			target += prefix
		}
	}
	w("    <Location \"%s\">\n        ProxyPass \"%s\"\n        ProxyPassReverse \"%s\"\n    </Location>\n", prefix, target, target)
}

// ---- 运行时资产保障（幂等） ----

// confRunner 站点配置操作边界：目录 + 校验/重载命令 + 写入 + 运行态探测。
// nginx 引擎保持 siteRuntime 注入语义（测试替身）；其余引擎生产路径构造。
type confRunner struct {
	dir     string
	check   func() error
	signal  func() error
	running func() (bool, bool)
	write   func(path string, data []byte, mode os.FileMode) error
}

// engineRunner 站点操作运行时。测试注入（m.runtime 非空）只覆盖 nginx 形态；
// 非 nginx 引擎在生产路径上按引擎构造命令。
func (m *Module) engineRunner(e websrv.Engine) confRunner {
	r := m.siteRuntime()
	// 仅 nginx 主引擎走 siteRuntime（legacy 语义锚定系统 nginx 的二进制与 conf 目录）；
	// openresty 同属 nginx 家族但二进制/conf 目录各是各的，走下方引擎自身路径
	if e.Name == websrv.Nginx {
		return confRunner{
			dir:     r.dir,
			check:   func() error { return r.run("-t") },
			signal:  func() error { return r.run("-s", "reload") },
			running: r.running,
			write:   r.write,
		}
	}
	if m.runtime != nil {
		// 测试注入非 nginx 引擎（预留）：走注入替身，默认放行；目录跟随注入
		//（默认 e.SiteConfDir 是真实系统路径，测试不得触写）
		dir := e.SiteConfDir
		if m.runtime.dir != "" {
			dir = m.runtime.dir
		}
		check := func() error { return nil }
		signal := func() error { return nil }
		running := func() (bool, bool) { return true, true }
		if r.run != nil {
			check = func() error { return r.run("check") }
			signal = func() error { return r.run("signal") }
		}
		if m.runtime.running != nil {
			running = m.runtime.running
		}
		return confRunner{dir: dir, check: check, signal: signal, running: running, write: r.write}
	}
	return confRunner{
		dir: e.SiteConfDir,
		check: func() error {
			if e.Family == websrv.FamilyCaddy {
				m.healCaddyOwnership(e) // validate（root）要打开日志 writer，先保目录在
			}
			out, err := e.CheckConfig()
			if err != nil {
				return fmt.Errorf("%s", strings.TrimSpace(out+" "+err.Error()))
			}
			return nil
		},
		signal: func() error {
			if e.Family == websrv.FamilyCaddy {
				// validate 刚以 root 属主创建/打开过日志文件，reload 前归还 caddy
				m.healCaddyOwnership(e)
			}
			out, err := e.ReloadSignal()
			if err != nil {
				return fmt.Errorf("%s", strings.TrimSpace(out+" "+err.Error()))
			}
			return nil
		},
		running: func() (bool, bool) { return e.Active() },
		write:   atomicConfigWrite,
	}
}

// EnsureAllAssets 为全部已安装引擎保障运行时资产（启动/安装后调用，幂等）。
func (m *Module) EnsureAllAssets() error {
	var firstErr error
	for _, e := range websrv.List() {
		if !e.Installed() {
			continue
		}
		if err := m.ensureEngineAssets(e); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (m *Module) ensureEngineAssets(e websrv.Engine) error {
	switch e.Family {
	case websrv.FamilyNginx:
		if err := m.ensureNginxFamilyAssets(e); err != nil {
			return err
		}
	case websrv.FamilyCaddy:
		if err := m.ensureCaddyAssets(e); err != nil {
			return err
		}
	default:
		if err := m.ensureApacheAssets(e); err != nil {
			return err
		}
	}
	// ACME HTTP-01 直通（catch-all 配置 + 存量强制 HTTPS conf 豁免升级）；
	// 失败不阻断其他资产（签发侧有让位兜底）
	if err := m.ensureACMEChallengeAssets(e); err != nil {
		slog.Warn("ACME 直通资产保障失败（签发时将回退让位停站）", "engine", e.Name, "err", err)
		return nil
	}
	return nil
}

// ensureNginxFamilyAssets nginx 家族：日志目录 + clupanel 日志格式文件；
// 仅 nginx 主引擎执行存量站点 conf 的 access_log 升级（其余引擎无存量）。
func (m *Module) ensureNginxFamilyAssets(e websrv.Engine) error {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	if e.Name == websrv.OpenResty || e.Name == websrv.Tengine {
		// 这两家 nginx.conf 默认不含 conf.d include（Debian nginx 自带），
		// 缺它面板写入 conf/conf.d 的站点配置全部不生效（真机 0.42.191 验证）
		if err := m.ensureNginxMainConfInclude(e); err != nil {
			return err
		}
	}
	return m.ensureLogFormatFor(e, e.Name == websrv.Nginx)
}

// mainConfHTTPBlockRe 定位 nginx.conf 的 http { 块首；nginxConfIncludeRe 判定 include 已存在。
var (
	mainConfHTTPBlockRe = regexp.MustCompile(`(?m)^[\t ]*http\b[^\{]*\{`)
	nginxConfIncludeRe  = regexp.MustCompile(`(?m)^\s*include\s+conf\.d/\*\.conf\s*;`)
)

// ensureNginxMainConfInclude 往引擎主 nginx.conf 的 http 块首幂等插入
// include conf.d/*.conf。相对路径按主配置文件所在目录解析（nginx conf_prefix），
// openresty（/usr/local/openresty/nginx/conf）与 tengine（/usr/local/tengine/conf）同构。
func (m *Module) ensureNginxMainConfInclude(e websrv.Engine) error {
	confFile := strings.TrimSuffix(e.SiteConfDir, "/conf.d") + "/nginx.conf"
	data, err := os.ReadFile(confFile)
	if err != nil {
		if m.runtime != nil {
			return nil // 测试注入且文件缺失：保持资产保障静默跳过语义
		}
		return err
	}
	content := string(data)
	if nginxConfIncludeRe.MatchString(content) {
		return nil
	}
	loc := mainConfHTTPBlockRe.FindStringIndex(content)
	if loc == nil {
		return fmt.Errorf("%s 中未找到 http 块，无法插入 conf.d include", confFile)
	}
	updated := content[:loc[1]] + "\n    include conf.d/*.conf;" + content[loc[1]:]
	return atomicConfigWrite(confFile, []byte(updated), 0o644)
}

// ensureLogFormatFor 写入/校准日志格式定义文件并按需升级存量 conf（幂等）。
// legacyUpgrade=false 时只保证格式文件存在（新引擎无存量 conf）。
func (m *Module) ensureLogFormatFor(e websrv.Engine, legacyUpgrade bool) error {
	r := m.engineRunner(e)
	if _, err := os.Stat(r.dir); err != nil {
		if m.runtime != nil {
			return nil // 测试注入且目录缺失：保持 EnsureLogFormat 静默跳过语义
		}
		_ = os.MkdirAll(r.dir, 0o755)
		_ = os.MkdirAll(e.LogDir, 0o755)
	}

	type edit struct {
		path    string
		orig    []byte
		created bool
	}
	var edits []edit
	changed := false

	formatPath := filepath.Join(r.dir, logFormatFile)
	if data, err := os.ReadFile(formatPath); err != nil || strings.TrimSpace(string(data)) != strings.TrimSpace(logFormatContent) {
		edits = append(edits, edit{path: formatPath, orig: data, created: err != nil})
		if err := r.write(formatPath, []byte(logFormatContent), 0o644); err != nil {
			return err
		}
		changed = true
	}

	if legacyUpgrade {
		entries, err := os.ReadDir(r.dir)
		if err == nil {
			for _, en := range entries {
				name := en.Name()
				if en.IsDir() || !strings.HasPrefix(name, "clupanel_") ||
					(!strings.HasSuffix(name, ".conf") && !strings.HasSuffix(name, ".conf.off")) {
					continue
				}
				full := filepath.Join(r.dir, name)
				data, err := os.ReadFile(full)
				if err != nil || !accLogPlainRe.MatchString(string(data)) {
					continue
				}
				edits = append(edits, edit{path: full, orig: data})
				// ${1} 不能写成 $1access_log：Go 模板把 "$1access_log" 整体当变量名
				// 解析失败替换为空串，access_log 关键字丢失 → nginx unknown directive
				newText := accLogPlainRe.ReplaceAllString(string(data), "${1}access_log $2 clupanel;")
				if err := r.write(full, []byte(newText), 0o644); err != nil {
					slog.Warn("日志格式升级失败", "file", full, "err", err)
				}
				changed = true
			}
		}
	}

	if !changed {
		return nil
	}
	if err := r.check(); err != nil {
		for _, ed := range edits {
			if ed.created {
				_ = os.Remove(ed.path)
			} else {
				_ = r.write(ed.path, ed.orig, 0o644)
			}
		}
		return fmt.Errorf("配置校验失败，已回滚: %v", err)
	}
	if running, known := r.running(); known && !running {
		slog.Warn(e.Label + " 未运行，日志格式升级已写入（启动后生效），跳过 reload")
	} else if err := r.signal(); err != nil {
		slog.Warn("日志格式升级后 reload 失败（重启后生效）", "engine", e.Name, "err", err)
	}
	return nil
}

// healCaddyOwnership 把 caddy 进程（caddy 用户）需要读取的面板资产归还 caddy
// （幂等、best-effort，check/reload 前都调用）：
// ① 日志目录——check 时 validate（面板 root 身份）会以 root 属主创建站点日志
//
//	文件，reload 前不归还实例就打不开（permission denied）；
//
// ② certs-managed 证书托管树——写入侧统一 root 私密权限（0700/0600），站点
//
//	conf 的 tls 行引用证书路径，caddy 实例加载证书必须可读。
//
// nginx/openresty/apache 主进程以 root 运行，不受属主影响。
func (m *Module) healCaddyOwnership(e websrv.Engine) {
	if m.runtime != nil {
		return // 测试注入不碰真实 FS
	}
	uid, gid, ok := caddyUIDGID()
	if !ok {
		uid, gid = -1, -1 // caddy 未装（或无此用户）：只保目录存在
	}
	healTreeOwner(e.LogDir, uid, gid)
	healTreeOwner(filepath.Join(m.dataDir, "certs-managed"), uid, gid)
}

// caddyUIDGID 解析 caddy 用户 uid/gid；用户不存在（未安装）时返回 false。
func caddyUIDGID() (int, int, bool) {
	u, err := user.Lookup("caddy")
	if err != nil {
		return 0, 0, false
	}
	uid, uerr := strconv.Atoi(u.Uid)
	gid, gerr := strconv.Atoi(u.Gid)
	if uerr != nil || gerr != nil {
		return 0, 0, false
	}
	return uid, gid, true
}

// healTreeOwner 整棵目录树 chown 给目标用户（目录缺失先创建；uid<0 仅建目录
// 不改属主），单点失败不阻断。
func healTreeOwner(dir string, uid, gid int) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	if uid >= 0 {
		_ = os.Chown(dir, uid, gid)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, en := range entries {
		p := filepath.Join(dir, en.Name())
		if en.IsDir() {
			healTreeOwner(p, uid, gid)
			continue
		}
		if uid >= 0 {
			_ = os.Chown(p, uid, gid)
		}
	}
}

// ensureCaddyAssets Caddy：站点 conf 目录（官方包不预置 conf.d，缺失会让
// 站点保存的暂存写入直接失败）+ 日志目录（caddy 用户可写）+ 主 Caddyfile 的
// conf.d import 行（缺失时追加，校验失败回滚）。
func (m *Module) ensureCaddyAssets(e websrv.Engine) error {
	_ = os.MkdirAll(e.SiteConfDir, 0o755)
	m.healCaddyOwnership(e)
	mainConf := "/etc/caddy/Caddyfile"
	data, err := os.ReadFile(mainConf)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // Caddy 未初始化主配置（未安装/手动裸装），跳过
		}
		return err
	}
	const importLine = "import /etc/caddy/conf.d/*.caddy"
	if strings.Contains(string(data), importLine) {
		return nil
	}
	text := strings.TrimRight(string(data), "\n") + "\n\n# 云枢面板站点配置目录（勿删除本行）\n" + importLine + "\n"
	bak := data
	if err := os.WriteFile(mainConf, []byte(text), 0o644); err != nil {
		return err
	}
	if out, err := e.CheckConfig(); err != nil {
		_ = os.WriteFile(mainConf, bak, 0o644)
		return fmt.Errorf("Caddyfile 校验失败，已回滚: %s", strings.TrimSpace(out))
	}
	if running, known := e.Active(); known && running {
		if out, err := e.ReloadSignal(); err != nil {
			slog.Warn("Caddyfile import 行追加后 reload 失败（重启后生效）", "err", err, "out", out)
		}
	}
	slog.Info("Caddy 主配置已接入面板站点目录", "file", mainConf)
	return nil
}

// apacheLogFormatContent 与 nginx clupanel 格式逐字段对齐（%a 配合
// mod_remoteip 还原真实 IP；未配置 remoteip 时 %a 等价 %h）。
// 注意 %{User-Agent}i 的闭合花括号：曾写成 %{User-Agenti}（缺 }），mod_log_config
// 顺着格式串吞到下一个 } 才停，指令落在引号上报 Unrecognized LogFormat
// directive %"，apache 起不来（2026-12-14 真机多引擎安装时踩中）。
const apacheLogFormatContent = `# 云枢面板：站点访问日志格式（combined + X-Forwarded-For，识别 CDN 接入的真实访客 IP）
LogFormat "%a %l %u %t \"%r\" %>s %b \"%{Referer}i\" \"%{User-Agent}i\" xff=\"%{X-Forwarded-For}i\"" clupanel
`

// ensureApacheAssets Apache：日志目录 + clupanel LogFormat 片段（conf-enabled/
// conf.d 按字典序加载，clupanel-logformat 先于 clupanel_<site> 生效）+ Debian
// 必需模块启用。
func (m *Module) ensureApacheAssets(e websrv.Engine) error {
	_ = os.MkdirAll(e.SiteConfDir, 0o755)
	_ = os.MkdirAll(e.LogDir, 0o755)
	if strings.Contains(e.Binary, "apache2") {
		if out, code, err := execx.Run("website", 30*time.Second, "a2enmod", "-q", "ssl", "proxy", "proxy_http", "proxy_fcgi", "rewrite", "headers", "remoteip"); err != nil || code != 0 {
			slog.Warn("Apache 模块启用失败（SSL/反代功能可能不可用）", "out", strings.TrimSpace(out), "err", err)
		}
	}
	formatPath := filepath.Join(e.SiteConfDir, "clupanel-logformat.conf")
	if data, err := os.ReadFile(formatPath); err == nil && strings.TrimSpace(string(data)) == strings.TrimSpace(apacheLogFormatContent) {
		return nil
	}
	if err := antimapWrite(formatPath, []byte(apacheLogFormatContent), 0o644); err != nil {
		return fmt.Errorf("写入 Apache 日志格式片段失败: %w", err)
	}
	if out, err := e.CheckConfig(); err != nil {
		_ = os.Remove(formatPath)
		return fmt.Errorf("Apache 配置校验失败，已回滚: %s", strings.TrimSpace(out))
	}
	slog.Info("Apache 日志格式片段已就绪", "file", formatPath)
	return nil
}

// ---- 安装 ----

// nginxRepoSetupShell 配置 nginx.org 仓库（stable+mainline 双仓库都接入，供
// 版本列表与安装共用）：官方 https://nginx.org/packages[/mainline]/<distro>，
// 镜像 https://mirrors.ustc.edu.cn/nginx[/mainline]/<distro>。nginx.org 包与
// 发行版包同名同路径（/etc/nginx、conf.d、nginx.service），站点目录语义不变。
func nginxRepoSetupShell(source string) string {
	base := "https://nginx.org/packages"
	key := base + "/keys/nginx_signing.key"
	if source == srcMirror {
		base = "https://mirrors.ustc.edu.cn/nginx"
		key = base + "/keys/nginx_signing.key"
	}
	return `if command -v apt-get >/dev/null 2>&1; then
  . /etc/os-release
  case "${ID:-}" in ubuntu|debian) ;; *) echo "nginx.org 仓库仅支持 ubuntu/debian（当前: ${ID:-unknown}）"; exit 1 ;; esac
  codename="${VERSION_CODENAME:-$(lsb_release -sc 2>/dev/null)}"
  [ -n "$codename" ] || { echo "无法识别发行版代号"; exit 1; }
  apt-get update
  DEBIAN_FRONTEND=noninteractive apt-get install -y curl gnupg2 ca-certificates
  install -d /usr/share/keyrings
  curl -fsSL ` + key + ` | gpg --dearmor --yes -o /usr/share/keyrings/nginx-archive-keyring.gpg
  printf "deb [signed-by=/usr/share/keyrings/nginx-archive-keyring.gpg] ` + base + `/$ID $codename nginx\ndeb [signed-by=/usr/share/keyrings/nginx-archive-keyring.gpg] ` + base + `/mainline/$ID $codename nginx\n" > /etc/apt/sources.list.d/nginx.list
  apt-get update
elif command -v dnf >/dev/null 2>&1 || command -v yum >/dev/null 2>&1; then
  rpm --import ` + key + `
  printf '[clupanel-nginx-stable]\nname=CluPanel nginx stable\nbaseurl=` + base + `/centos/$releasever/$basearch/\ngpgcheck=1\nenabled=1\nmodule_hotfixes=true\n\n[clupanel-nginx-mainline]\nname=CluPanel nginx mainline\nbaseurl=` + base + `/mainline/centos/$releasever/$basearch/\ngpgcheck=1\nenabled=1\nmodule_hotfixes=true\n' > /etc/yum.repos.d/clupanel-nginx.repo
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi`
}

// pkgInstallSh 按上游版本号钉版安装的运行时解析段：deb 用 apt-cache madison
// 把上游版本解析成仓库全版本（want 精确命中或后缀 -~+），rpm 用 dnf/yum
// --showduplicates 解析成 NVR；找不到时报错。UPVER 为空则装最新版。
// UPVER 已过 ^[0-9][0-9.]*$ 校验，进入 awk -v 与 shell 拼接无注入面。
func pkgInstallSh(debPkg, rpmPkg, extraRPM string) string {
	return `if [ -n "$UPVER" ]; then
  if command -v apt-get >/dev/null 2>&1; then
    DEBVER=$(apt-cache madison ` + debPkg + ` | awk -F'|' -v want="$UPVER" '{gsub(/ /,"",$2); gsub(/^[0-9]+:/,"",$2); if ($2==want || $2 ~ "^"want"[-~+]") {print $2; exit}}')
    [ -n "$DEBVER" ] || { echo "仓库中不存在版本 $UPVER（可安装版本见版本下拉列表）"; exit 1; }
    DEBIAN_FRONTEND=noninteractive apt-get install -y --allow-downgrades "` + debPkg + `=$DEBVER"
  else
    PKGVER=$( (dnf --showduplicates list ` + rpmPkg + ` 2>/dev/null || yum list --showduplicates ` + rpmPkg + ` 2>/dev/null) | awk -v want="$UPVER" '$1 ~ /^` + rpmPkg + `\./ && $2 ~ "^"want"-" {n=$1; sub(/\.[^.]*$/, "", n); print n"-"$2; exit}')
    [ -n "$PKGVER" ] || { echo "仓库中不存在版本 $UPVER（可安装版本见版本下拉列表）"; exit 1; }
    if command -v dnf >/dev/null 2>&1; then dnf install -y "$PKGVER"` + extraRPM + ` 2>/dev/null || dnf downgrade -y "$PKGVER"; else yum install -y "$PKGVER"` + extraRPM + ` 2>/dev/null || yum downgrade -y "$PKGVER"; fi
  fi
else
  if command -v apt-get >/dev/null 2>&1; then DEBIAN_FRONTEND=noninteractive apt-get install -y ` + debPkg + `
  elif command -v dnf >/dev/null 2>&1; then dnf install -y ` + rpmPkg + extraRPM + `
  else yum install -y ` + rpmPkg + extraRPM + `; fi
fi`
}

// nginxInstallScript 安装 nginx（source 选源；version 指定上游版本号，空 = 最新版）。
func nginxInstallScript(source, version string) string {
	return `set -e
UPVER="` + version + `"
if [ -z "$UPVER" ] && command -v nginx >/dev/null 2>&1; then echo "nginx 已安装"; exit 0; fi
` + nginxRepoSetupShell(source) + `
` + pkgInstallSh("nginx", "nginx", "")
}

// openRestyRepoSetupShell 配置 OpenResty 仓库（official openresty.org /
// mirror 中科大 USTC 镜像），供版本列表与安装共用。
func openRestyRepoSetupShell(source string) string {
	base := "https://openresty.org/package"
	key := base + "/pubkey.gpg"
	if source == srcMirror {
		base = "https://mirrors.ustc.edu.cn/openresty"
		key = base + "/pubkey.gpg"
	}
	return `if command -v apt-get >/dev/null 2>&1; then
  . /etc/os-release
  # openresty.org 2026-12 重构 debian 仓库：组件名 main→openresty（ubuntu 未变），取错组件 apt 装不到包
  case "${ID:-}" in
    ubuntu) repo="ubuntu"; comp="main" ;;
    debian) repo="debian"; comp="openresty" ;;
    *) echo "OpenResty 仓库仅支持 ubuntu/debian（当前: ${ID:-unknown}），请手动安装"; exit 1 ;;
  esac
  codename="${VERSION_CODENAME:-$(lsb_release -sc 2>/dev/null)}"
  [ -n "$codename" ] || { echo "无法识别发行版代号"; exit 1; }
  install -d /usr/share/keyrings
  curl -fsSL ` + key + ` -o /tmp/openresty.pubkey
  gpg --dearmor --yes -o /usr/share/keyrings/openresty.gpg /tmp/openresty.pubkey
  echo "deb [signed-by=/usr/share/keyrings/openresty.gpg] ` + base + `/$repo $codename $comp" > /etc/apt/sources.list.d/openresty.list
  apt-get update
elif command -v dnf >/dev/null 2>&1 || command -v yum >/dev/null 2>&1; then
  elver=$(rpm -E '%{rhel}' 2>/dev/null)
  case "$elver" in 7|8|9) ;; *) echo "不支持的 EL 版本: $elver，请手动安装 OpenResty"; exit 1 ;; esac
  printf '[openresty]\nname=OpenResty Repository\nbaseurl=` + base + `/centos/%s/$basearch/\nenabled=1\ngpgcheck=1\ngpgkey=` + key + `\n' "$elver" > /etc/yum.repos.d/openresty.repo
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi`
}

// openRestyInstallScript 安装 OpenResty（source 选源；version 指定上游版本号，空 = 最新版）。
func openRestyInstallScript(source, version string) string {
	return `set -e
UPVER="` + version + `"
if [ -z "$UPVER" ] && command -v openresty >/dev/null 2>&1; then echo "OpenResty 已安装"; exit 0; fi
` + openRestyRepoSetupShell(source) + `
` + pkgInstallSh("openresty", "openresty", "")
}

// caddyRepoSetupShell 配置 Caddy 官方 Cloudsmith 仓库，供版本列表与安装共用。
func caddyRepoSetupShell() string {
	return `if command -v apt-get >/dev/null 2>&1; then
  DEBIAN_FRONTEND=noninteractive apt-get install -y debian-keyring debian-archive-keyring apt-transport-https curl
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | gpg --dearmor --yes -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' > /etc/apt/sources.list.d/caddy-stable.list
  apt-get update
elif command -v dnf >/dev/null 2>&1 || command -v yum >/dev/null 2>&1; then
  printf '[caddy-stable]\nname=Caddy Stable Repository\nbaseurl=https://dl.cloudsmith.io/public/caddy/stable/rpm/redhat/$releasever/$basearch/\nenabled=1\ngpgcheck=1\ngpgkey=https://dl.cloudsmith.io/public/caddy/stable/gpg.key\n' > /etc/yum.repos.d/caddy.repo
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi`
}

// caddyInstallScript 安装 Caddy（version 指定上游版本号，空 = 最新版）。
func caddyInstallScript(version string) string {
	return `set -e
UPVER="` + version + `"
if [ -z "$UPVER" ] && command -v caddy >/dev/null 2>&1; then echo "Caddy 已安装"; exit 0; fi
` + caddyRepoSetupShell() + `
` + pkgInstallSh("caddy", "caddy", "") + `
install -d -m 0755 /var/log/caddy; chown caddy:caddy /var/log/caddy 2>/dev/null || true`
}

// apacheInstallScript 安装 Apache（version 指定上游版本号，空 = 最新版；
// deb 包名 apache2 / rpm 包名 httpd，rpm 侧补装 mod_ssl）。
func apacheInstallScript(version string) string {
	return `set -e
UPVER="` + version + `"
if [ -z "$UPVER" ] && command -v apache2 >/dev/null 2>&1; then echo "Apache 已安装"; exit 0; fi
if command -v apt-get >/dev/null 2>&1; then
  apt-get update
elif command -v dnf >/dev/null 2>&1 || command -v yum >/dev/null 2>&1; then
  :
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi
` + pkgInstallSh("apache2", "httpd", " mod_ssl") + `
if command -v apt-get >/dev/null 2>&1; then
  a2enmod -q ssl proxy proxy_http proxy_fcgi rewrite headers remoteip
fi`
}

// tengineTarballURL 返回指定版本的源码包直链：3.2 起官方只发 GitHub
// （archive tag tarball），更早版本挂 tengine.taobao.org（国内直连快）。
func tengineTarballURL(ver string) string {
	if tengineOnGitHub(ver) {
		return "https://github.com/alibaba/tengine/archive/refs/tags/" + ver + ".tar.gz"
	}
	return "https://tengine.taobao.org/download/tengine-" + ver + ".tar.gz"
}

// tengineOnGitHub 判断该版本是否只有 GitHub tarball（3.2 及以上主线线）。
func tengineOnGitHub(ver string) bool {
	parts := strings.SplitN(ver, ".", 3)
	if len(parts) < 2 || parts[0] != "3" {
		return false
	}
	minor, err := strconv.Atoi(parts[1])
	return err == nil && minor >= 2
}

// tengineInstallScript 源码编译安装 Tengine（无发行版仓库）。version 指定版本
// 号（空 = 3.1.0 长期维护版）；3.2+ 走 GitHub 直链并内置「官方直链 → CDN 加速
// 直链」自动检测（ghfast/gh-proxy），gzip 完整性校验通过才算成功。固定前缀
// /usr/local/tengine、站点 conf.d 与日志目录由面板接管；tengine 3.2+ 默认装成
// sbin/tengine + conf/tengine.conf，configure 显式钉回 sbin/nginx + conf/nginx.conf
// 与面板 websrv 布局一致；装完不启动（安装≠启动），systemd unit 由脚本生成。
func tengineInstallScript(version string) string {
	if version == "" {
		version = "3.1.0"
	}
	url := tengineTarballURL(version)
	candidates := []string{url}
	if tengineOnGitHub(version) {
		candidates = append(candidates, "https://ghfast.top/"+url, "https://gh-proxy.com/"+url)
	}
	dlList := ""
	for i, u := range candidates {
		if i > 0 {
			dlList += " "
		}
		dlList += `"` + u + `"`
	}
	return `set -e
TE_VER="` + version + `"
if [ -x /usr/local/tengine/sbin/nginx ]; then echo "Tengine 已安装"; exit 0; fi
if command -v apt-get >/dev/null 2>&1; then
  apt-get update
  DEBIAN_FRONTEND=noninteractive apt-get install -y gcc make libpcre2-dev zlib1g-dev libssl-dev curl ca-certificates
elif command -v dnf >/dev/null 2>&1; then
  dnf install -y gcc make pcre2-devel zlib-devel openssl-devel curl
elif command -v yum >/dev/null 2>&1; then
  yum install -y gcc make pcre-devel zlib-devel openssl-devel curl
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi
mkdir -p /usr/local/src && cd /usr/local/src
rm -rf "tengine-$TE_VER"
dl_ok=""
for u in ` + dlList + `; do
  rm -f /tmp/tengine.tar.gz
  curl -fSL --retry 2 --connect-timeout 15 --max-time 600 -o /tmp/tengine.tar.gz "$u" 2>/dev/null || continue
  [ "$(stat -c%s /tmp/tengine.tar.gz 2>/dev/null || echo 0)" -gt 100000 ] || continue
  gzip -t /tmp/tengine.tar.gz 2>/dev/null || continue
  dl_ok="$u"; break
done
[ -n "$dl_ok" ] || { echo "所有下载直链均失败（官方直链与 CDN 加速已自动检测）"; exit 1; }
echo "使用直链: $dl_ok"
tar xzf /tmp/tengine.tar.gz -C /usr/local/src && rm -f /tmp/tengine.tar.gz
cd "/usr/local/src/tengine-$TE_VER"
./configure --prefix=/usr/local/tengine \
  --sbin-path=/usr/local/tengine/sbin/nginx --conf-path=/usr/local/tengine/conf/nginx.conf \
  --with-http_ssl_module --with-http_v2_module --with-http_realip_module \
  --with-http_stub_status_module --with-http_sub_module --with-http_gzip_static_module \
  --with-threads
make -j"$(nproc)"
make install
mkdir -p /usr/local/tengine/conf/conf.d /var/log/tengine
if id www-data >/dev/null 2>&1; then
  sed -i 's/^#\s*user\s*nobody;/user  www-data;/' /usr/local/tengine/conf/nginx.conf
fi
sed -i 's/^#\s*pid\s.*;/pid  logs\/tengine.pid;/' /usr/local/tengine/conf/nginx.conf
cat > /etc/systemd/system/tengine.service <<'UNIT'
[Unit]
Description=Tengine Web Server
After=network-online.target
Wants=network-online.target

[Service]
Type=forking
PIDFile=/usr/local/tengine/logs/tengine.pid
ExecStartPre=/usr/local/tengine/sbin/nginx -t -q
ExecStart=/usr/local/tengine/sbin/nginx
ExecReload=/usr/local/tengine/sbin/nginx -s reload
ExecStop=/usr/local/tengine/sbin/nginx -s quit
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
echo "Tengine 安装完成"`
}

// ---- 安装源与版本 ----

const (
	srcAuto     = "auto"
	srcOfficial = "official"
	srcMirror   = "mirror"
)

// engineMirrorSite 有国内镜像站（中科大 USTC）的引擎。tengine 官方源本身在国内、
// caddy 无成熟镜像、apache 用发行版自带镜像，均不参与镜像切换。
func engineMirrorSite(name string) bool {
	switch name {
	case websrv.Nginx, websrv.OpenResty:
		return true
	}
	return false
}

// resolveInstallSource 返回实际使用的安装源（official|mirror）。auto：国内出口
// IP 走镜像站、海外/未知走官方源；手动指定镜像站但引擎无镜像时回落官方源。
func resolveInstallSource(name, source, region string) string {
	if !engineMirrorSite(name) {
		return srcOfficial
	}
	switch source {
	case srcMirror:
		return srcMirror
	case srcOfficial:
		return srcOfficial
	default: // auto 或空
		if region == "cn" {
			return srcMirror
		}
		return srcOfficial
	}
}

func installScriptFor(name, source, version string) (string, bool) {
	switch name {
	case websrv.Nginx:
		return nginxInstallScript(source, version), true
	case websrv.OpenResty:
		return openRestyInstallScript(source, version), true
	case websrv.Caddy:
		return caddyInstallScript(version), true
	case websrv.Apache:
		return apacheInstallScript(version), true
	case websrv.Tengine:
		return tengineInstallScript(version), true
	}
	return "", false
}

// versionsScriptFor 输出「仓库实际可安装版本」的原始清单脚本（madison /
// dnf --showduplicates），由 parseRepoVersions 解析。仓库配置与安装脚本共用。
func versionsScriptFor(name, source string) (string, bool) {
	var setup string
	switch name {
	case websrv.Nginx:
		setup = nginxRepoSetupShell(source)
	case websrv.OpenResty:
		setup = openRestyRepoSetupShell(source)
	case websrv.Caddy:
		setup = caddyRepoSetupShell()
	case websrv.Apache:
		setup = ""
	default:
		return "", false
	}
	pkg := "nginx"
	if name == websrv.OpenResty {
		pkg = "openresty"
	} else if name == websrv.Caddy {
		pkg = "caddy"
	} else if name == websrv.Apache {
		pkg = "apache2"
	}
	rpmPkg := pkg
	if name == websrv.Apache {
		rpmPkg = "httpd"
	}
	setupBlock := ""
	if setup != "" {
		// setup 段（apt update/装依赖/写仓库）的 stdout 重定向到 stderr，
		// 避免其进度输出混进 madison/dnf 清单被当成版本号解析
		setupBlock = "{\n" + setup + "\n} 1>&2\n"
	}
	return `set -e
` + setupBlock + `if command -v apt-get >/dev/null 2>&1; then
  apt-cache madison ` + pkg + `
elif command -v dnf >/dev/null 2>&1; then
  dnf --showduplicates list ` + rpmPkg + ` 2>/dev/null || true
elif command -v yum >/dev/null 2>&1; then
  yum list --showduplicates ` + rpmPkg + ` 2>/dev/null || true
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi`, true
}

// ---- 卸载 ----
// 卸载脚本：停服务 → 包管理器逐包 purge（候选包逐个尝试，避免单个不存在的
// 包名让整条 apt 命令中止）→ 清理面板添加的软件源 → 清理面板生成的站点 conf。
// 不动网站根目录/证书/日志；面板站点仍绑定时后端先拒绝（见 engineUninstall）。

const nginxUninstallScript = `set -e
systemctl disable --now nginx 2>/dev/null || true
if command -v apt-get >/dev/null 2>&1; then
  for p in nginx nginx-common nginx-core nginx-full nginx-light nginx-extras nginx-data; do DEBIAN_FRONTEND=noninteractive apt-get purge -y "$p" 2>/dev/null || true; done
  DEBIAN_FRONTEND=noninteractive apt-get autoremove -y || true
elif command -v dnf >/dev/null 2>&1; then
  dnf remove -y nginx || true
elif command -v yum >/dev/null 2>&1; then
  yum remove -y nginx || true
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi
rm -f /etc/nginx/conf.d/clupanel_*.conf /etc/nginx/conf.d/clupanel_*.conf.off 2>/dev/null || true`

const openRestyUninstallScript = `set -e
systemctl disable --now openresty 2>/dev/null || true
if command -v apt-get >/dev/null 2>&1; then
  DEBIAN_FRONTEND=noninteractive apt-get purge -y openresty 2>/dev/null || true
  DEBIAN_FRONTEND=noninteractive apt-get autoremove -y || true
  rm -f /etc/apt/sources.list.d/openresty.list /usr/share/keyrings/openresty.gpg
elif command -v dnf >/dev/null 2>&1; then
  dnf remove -y openresty || true
  rm -f /etc/yum.repos.d/openresty.repo
elif command -v yum >/dev/null 2>&1; then
  yum remove -y openresty || true
  rm -f /etc/yum.repos.d/openresty.repo
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi
rm -f /usr/local/openresty/nginx/conf/conf.d/clupanel_*.conf 2>/dev/null || true`

const caddyUninstallScript = `set -e
systemctl disable --now caddy 2>/dev/null || true
if command -v apt-get >/dev/null 2>&1; then
  DEBIAN_FRONTEND=noninteractive apt-get purge -y caddy 2>/dev/null || true
  DEBIAN_FRONTEND=noninteractive apt-get autoremove -y || true
  rm -f /etc/apt/sources.list.d/caddy-stable.list /usr/share/keyrings/caddy-stable-archive-keyring.gpg
elif command -v dnf >/dev/null 2>&1; then
  dnf remove -y caddy || true
  rm -f /etc/yum.repos.d/caddy.repo
elif command -v yum >/dev/null 2>&1; then
  yum remove -y caddy || true
  rm -f /etc/yum.repos.d/caddy.repo
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi
rm -f /etc/caddy/conf.d/clupanel_*.caddy /etc/caddy/conf.d/clupanel_*.caddy.off 2>/dev/null || true`

const apacheUninstallScript = `set -e
if command -v apt-get >/dev/null 2>&1; then
  systemctl disable --now apache2 2>/dev/null || true
  for p in apache2 apache2-bin apache2-data apache2-utils; do DEBIAN_FRONTEND=noninteractive apt-get purge -y "$p" 2>/dev/null || true; done
  DEBIAN_FRONTEND=noninteractive apt-get autoremove -y || true
elif command -v dnf >/dev/null 2>&1; then
  systemctl disable --now httpd 2>/dev/null || true
  dnf remove -y httpd mod_ssl || true
elif command -v yum >/dev/null 2>&1; then
  systemctl disable --now httpd 2>/dev/null || true
  yum remove -y httpd mod_ssl || true
else
  echo "未找到 apt-get/dnf/yum"; exit 1
fi
rm -f /etc/apache2/conf-enabled/clupanel_*.conf /etc/httpd/conf.d/clupanel_*.conf 2>/dev/null || true`

// tengineUninstallScript 卸载源码编译的 Tengine：停服务 + 删 unit + 整树删除
// /usr/local/tengine 与源码目录。构建依赖（gcc 等）不回滚——可能本来就在系统里。
const tengineUninstallScript = `set -e
systemctl disable --now tengine 2>/dev/null || true
rm -f /etc/systemd/system/tengine.service
systemctl daemon-reload 2>/dev/null || true
rm -rf /usr/local/tengine
rm -rf /usr/local/src/tengine-*
echo "Tengine 卸载完成"`

func uninstallScriptFor(name string) (string, bool) {
	switch name {
	case websrv.Nginx:
		return nginxUninstallScript, true
	case websrv.OpenResty:
		return openRestyUninstallScript, true
	case websrv.Caddy:
		return caddyUninstallScript, true
	case websrv.Apache:
		return apacheUninstallScript, true
	case websrv.Tengine:
		return tengineUninstallScript, true
	}
	return "", false
}

// postInstall 帮助安装后的收敛：新装引擎若与其他运行中引擎冲突占用 80/443
// 则停掉新引擎（面板不擅自启动引擎）；再保障运行时资产。
func (m *Module) postInstall(e websrv.Engine) {
	if others := websrv.ActiveOthers(e.Name); len(others) > 0 {
		if _, err := e.Action("stop"); err != nil {
			slog.Warn("新装引擎停止失败（可能与其他引擎端口冲突）", "engine", e.Name, "err", err)
		} else {
			slog.Info("新装引擎已停止（80/443 被"+strings.Join(others, "、")+"占用，启用前先停止对方）", "engine", e.Name)
		}
	}
	if err := m.ensureEngineAssets(e); err != nil {
		slog.Warn("引擎安装后运行时资产初始化失败", "engine", e.Name, "err", err)
	}
}
