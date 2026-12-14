// ACME HTTP-01 挑战直通（不停站签发/续期）：cert 模块把 token 落盘到挑战根目录
//（websrv.ACMEChallengeDirName），本文件保障各引擎 catch-all 配置按 URI 对外
// 服务挑战文件，并把存量站点 conf 的强制 HTTPS 301 升级出豁免路径。签发侧
// （cert.issueDomains）在引擎运行且直通配置就位时优先走文件挑战，让位停站仅作
// 兜底——IP 证书 ~6 天一续，让位式停站不可接受。
package website

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"cnb.cool/hanyuxin/panel/internal/websrv"
)

// nginxForceHTTPSRedirectRe 存量强制 HTTPS conf 的 301 形态（genNginxConf 旧版
// 产物，return 直接位于 server 块）。升级后 return 移入 location /，形态不再命中。
var nginxForceHTTPSRedirectRe = regexp.MustCompile(
	`(server \{\n    listen 80;\n    server_name [^\n]+;\n)    return 301 https://\$host\$request_uri;\n\}`)

// caddyBareAddrRe Caddy 存量强制 HTTPS conf 的裸域名地址行（Caddy 自动建
// 80→443 跳转，挑战被重定向杀掉）；新版拆成 http:// 块 + https:// 主块。
var caddyBareAddrRe = regexp.MustCompile(`^([A-Za-z0-9*_.-]+(, [A-Za-z0-9*_.-]+)*) \{$`)

// apacheForceHTTPSRule 存量强制 HTTPS conf 的重写规则行（升级时在其前插入
// 挑战豁免 RewriteCond、其后插入 Alias/Directory 直通段）。
const apacheForceHTTPSRule = `RewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [R=301,L,NE]`

// acmeChallengeConfContent 引擎 catch-all 直通配置：URI /.well-known/acme-challenge/
// <token> 映射到挑战根目录（root 布局 = root + 完整 URI），其余请求按家族默认
// 行为（nginx 404 / Caddy 重定向 https / Apache 404）。nginx 家族 defaultServer
// 冲突时降级为普通 server 块（此时 IP 挑战依赖本块恰为首个 server 块命中）。
func acmeChallengeConfContent(e websrv.Engine, root string, defaultServer bool) string {
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	switch e.Family {
	case websrv.FamilyCaddy:
		w("# 云枢面板 ACME HTTP-01 挑战直通（勿删除）——未命中站点块的 Host 由本块\n")
		w("# 服务挑战文件，其余请求重定向 https。由面板站点管理维护。\n")
		w("http:// {\n")
		w("\t@acme path /.well-known/acme-challenge/*\n")
		w("\thandle @acme {\n\t\troot * %s\n\t\tfile_server\n\t}\n", root)
		w("\thandle {\n\t\tredir https://{host}{uri} 301\n\t}\n")
		w("}\n")
	case websrv.FamilyApache:
		w("# 云枢面板 ACME HTTP-01 挑战直通（勿删除）——未命中站点 vhost 的 Host\n")
		w("# （IP 证书签发/续期等）由本 vhost 按 URI 直通挑战文件。由面板站点管理维护。\n")
		w("<VirtualHost *:80>\n")
		w("    DocumentRoot %s\n", root)
		w("    <Directory %s>\n        Options -Indexes\n        Require all granted\n    </Directory>\n", root)
		w("</VirtualHost>\n")
	default: // nginx 家族（nginx/openresty/tengine）
		w("# 云枢面板 ACME HTTP-01 挑战直通（勿删除）——未命中站点 vhost 的 Host\n")
		w("# （IP 证书签发/续期等）由本块按 URI 直通挑战文件。由面板站点管理维护。\n")
		w("server {\n    listen 80")
		if defaultServer {
			w(" default_server")
		}
		w(";\n    server_name _;\n")
		w("    location ^~ /.well-known/acme-challenge/ {\n        root %s;\n    }\n", root)
		w("    location / {\n        return 404;\n    }\n")
		w("}\n")
	}
	return b.String()
}

// caddyForceHTTPSHTTPBlock 站点域名的 80 端口接管块：挑战直通 + 其余重定向。
// genCaddyConf（新版生成）与存量 conf 升级共用。
func caddyForceHTTPSHTTPBlock(domains []string, root string) string {
	addrs := make([]string, 0, len(domains))
	for _, d := range domains {
		addrs = append(addrs, "http://"+d)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s {\n", strings.Join(addrs, ", "))
	fmt.Fprintf(&b, "\t@acme path /.well-known/acme-challenge/*\n")
	fmt.Fprintf(&b, "\thandle @acme {\n\t\troot * %s\n\t\tfile_server\n\t}\n", root)
	fmt.Fprintf(&b, "\thandle {\n\t\tredir https://{host}{uri} 301\n\t}\n")
	fmt.Fprintf(&b, "}\n\n")
	return b.String()
}

// confEdit 一次 conf 文件改动（回滚快照）。
type confEdit struct {
	path    string
	orig    []byte
	existed bool
}

// ensureACMEChallengeAssets ACME HTTP-01 直通资产（幂等）：
// ① 挑战文件目录（各家族 catch-all 均按 root+URI 取文件）；
// ② 引擎 catch-all 直通配置（nginx 家族 default_server 冲突时降级普通块）；
// ③ 存量站点 conf 的强制 HTTPS 301 升级（加挑战豁免）；
// ④ Caddy 主配置原装 :80 欢迎页兜底块停用（与直通 catch-all 同特异性先者胜）。
// 改动先落盘、统一校验，失败整体回滚；有变更且引擎运行中才 reload。
func (m *Module) ensureACMEChallengeAssets(e websrv.Engine) error {
	root := acmeChallengeRootDir
	if err := os.MkdirAll(filepath.Join(root, ".well-known", "acme-challenge"), 0o755); err != nil {
		return err
	}
	r := m.engineRunner(e)
	acmePath := filepath.Join(r.dir, websrv.ACMEConfName+e.SiteConfExt)

	var edits []confEdit
	record := func(path string) confEdit {
		data, err := os.ReadFile(path)
		if err != nil {
			return confEdit{path: path, existed: false}
		}
		return confEdit{path: path, orig: data, existed: true}
	}
	rollback := func() {
		for _, ed := range edits {
			if ed.existed {
				_ = r.write(ed.path, ed.orig, 0o644)
			} else {
				_ = os.Remove(ed.path)
			}
		}
	}

	// ① catch-all 直通 conf：内容一致跳过；nginx 家族 default_server 与存量
	// default 站点冲突 → 校验报错降级为普通块重试（校验通过即采纳）
	content := acmeChallengeConfContent(e, root, true)
	if data, err := os.ReadFile(acmePath); err != nil || string(data) != content {
		edits = append(edits, record(acmePath))
		if err := r.write(acmePath, []byte(content), 0o644); err != nil {
			rollback()
			return err
		}
	}
	upgraded := m.upgradeForceHTTPSConf(e, r.dir, root, func(ed confEdit) { edits = append(edits, ed) })
	// Caddy 家族：原装欢迎页 :80 兜底块与直通 catch-all 同特异性并列（先者胜），
	// 不停用会让 IP Host 的挑战请求 404（LE 验证失败，每次续期都退化为停站让位）
	if e.Family == websrv.FamilyCaddy {
		upgraded += m.neutralizeCaddyStockCatchAll("/etc/caddy/Caddyfile", func(ed confEdit) { edits = append(edits, ed) })
	}

	if len(edits) == 0 {
		return nil
	}
	checkErr := r.check()
	if checkErr != nil && e.Family == websrv.FamilyNginx && strings.Contains(checkErr.Error(), "default server") {
		plain := acmeChallengeConfContent(e, root, false)
		if werr := r.write(acmePath, []byte(plain), 0o644); werr == nil {
			if cerr := r.check(); cerr == nil {
				content = plain
				checkErr = nil
				slog.Info("ACME 直通配置降级为普通 server 块（80 已有其他 default_server，IP 挑战依赖首个 server 块命中）", "engine", e.Label)
			} else {
				checkErr = cerr
			}
		}
	}
	if checkErr != nil {
		rollback()
		return fmt.Errorf("ACME 直通配置校验失败，已回滚: %v", checkErr)
	}
	if running, known := r.running(); known && !running {
		slog.Warn(e.Label + " 未运行，ACME 直通配置已写入（启动后生效），跳过 reload")
		return nil
	}
	if err := r.signal(); err != nil {
		slog.Warn("ACME 直通配置写入后 reload 失败（重启后生效）", "engine", e.Name, "err", err)
	}
	slog.Info("ACME HTTP-01 直通配置已就绪", "engine", e.Label, "conf", acmePath, "upgraded", upgraded)
	return nil
}

// ReloadCertBoundSites 证书文件被续期覆盖后重载引用它的站点引擎（cert 模块
// 经 webReloadHook 回调）：nginx/caddy 在配置加载时读取证书，磁盘更新不会
// 热生效。无绑定站点或引擎未运行时为空操作（启动时自然加载新证书）。
func (m *Module) ReloadCertBoundSites(certPath string) {
	if m.db == nil {
		return
	}
	for _, name := range m.certBoundEngines(certPath) {
		e, err := websrv.Resolve(name)
		if err != nil || !e.Installed() {
			continue
		}
		if running, known := e.Active(); !known || !running {
			continue
		}
		// Reload 自取生命周期锁并先校验配置，失败不打断续期流程
		if _, err := e.Reload(); err != nil {
			slog.Warn("证书续期后重载站点引擎失败（引擎内存中仍是旧证书，需人工 reload）", "engine", e.Label, "cert", certPath, "err", err)
			continue
		}
		slog.Info("证书续期后已重载站点引擎，新证书生效", "engine", e.Label, "cert", certPath)
	}
}

// certBoundEngines 引用该证书文件的站点所属引擎（去重，仅有效引擎名）。
func (m *Module) certBoundEngines(certPath string) []string {
	var rows []struct {
		WebServer string `gorm:"column:web_server"`
	}
	if err := m.db.Table("sites").
		Select("DISTINCT web_server").
		Where("ssl_cert = ?", certPath).
		Scan(&rows).Error; err != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, r := range rows {
		n := strings.TrimSpace(r.WebServer)
		if n == "" || seen[n] {
			continue
		}
		if _, err := websrv.Resolve(n); err != nil {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out
}

// neutralizeCaddyStockCatchAll 停用主 Caddyfile 的原装欢迎页 :80 兜底块
//（root /usr/share/caddy 签名）：它与面板直通 catch-all 同为无 host 兜底，
// Caddyfile 适配后同特异性按出现顺序取胜，而原装块先于 conf.d import 出现，
// IP Host 的挑战请求会命中它 404（LE 验证失败 → 每次续期退化为停站让位）。
// 仅动原装签名块，用户自定义兜底块不碰（文件挑战失败仍有让位兜底）。幂等，
// 返回停用块数；改动经 via 记入回滚清单，随直通配置统一校验。
func (m *Module) neutralizeCaddyStockCatchAll(mainConf string, via func(confEdit)) int {
	data, err := os.ReadFile(mainConf)
	if err != nil {
		return 0
	}
	lines := strings.Split(string(data), "\n")
	changed := false
	for i := 0; i < len(lines); i++ {
		addr := strings.TrimSpace(lines[i])
		if addr != ":80 {" && addr != "http:// {" && addr != "http://:80 {" {
			continue
		}
		end, stock := -1, false
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if t == "root * /usr/share/caddy" {
				stock = true
			}
			if t == "}" {
				end = j
				break
			}
		}
		if !stock || end < 0 {
			continue
		}
		lines = append(lines[:i],
			append([]string{"# 云枢面板：停用原装 :80 欢迎页兜底块（与 ACME 挑战直通 catch-all 冲突，IP Host 挑战被它 404）"},
				lines[i:]...)...)
		i++
		end++
		for j := i; j <= end; j++ {
			lines[j] = "# " + lines[j]
		}
		i = end
		changed = true
	}
	if !changed {
		return 0
	}
	via(confEdit{path: mainConf, orig: data, existed: true})
	if err := atomicConfigWrite(mainConf, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		slog.Warn("原装 :80 兜底块停用写入失败", "file", mainConf, "err", err)
		return 0
	}
	return 1
}

// upgradeForceHTTPSConf 存量站点 conf 的强制 HTTPS 301 升级：301 前插入挑战
// 豁免（nginx location / caddy 80 块拆分 / apache RewriteCond+Alias）。幂等，
// 新版生成器产物不再命中。via 收集改动文件供统一校验回滚。返回升级文件数。
func (m *Module) upgradeForceHTTPSConf(e websrv.Engine, dir, root string, via func(confEdit)) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, en := range entries {
		name := en.Name()
		if en.IsDir() || !strings.HasPrefix(name, "clupanel_") ||
			!strings.HasSuffix(name, e.SiteConfExt) || strings.HasSuffix(name, ".off") {
			continue
		}
		full := filepath.Join(dir, name)
		data, err := os.ReadFile(full)
		if err != nil {
			continue
		}
		updated, ok := upgradeForceHTTPSConfText(e, string(data), root)
		if !ok {
			continue
		}
		via(confEdit{path: full, orig: data, existed: true})
		if err := atomicConfigWrite(full, []byte(updated), 0o644); err != nil {
			slog.Warn("强制 HTTPS 挑战豁免升级写入失败", "file", full, "err", err)
			continue
		}
		n++
	}
	return n
}

// upgradeForceHTTPSConfText 单个站点 conf 的升级文本变换（无改动返回 false）。
func upgradeForceHTTPSConfText(e websrv.Engine, text, root string) (string, bool) {
	switch e.Family {
	case websrv.FamilyCaddy:
		// 裸域名地址行 + tls 指令 = 旧版强制 HTTPS 块 → 拆 http:// 块 + https:// 主块
		var addr string
		for _, ln := range strings.Split(text, "\n") {
			ln = strings.TrimRight(ln, "\r")
			if ln == "" || strings.HasPrefix(ln, "#") {
				continue
			}
			addr = ln
			break
		}
		m := caddyBareAddrRe.FindStringSubmatch(addr)
		if m == nil || !strings.Contains(text, "\ttls ") {
			return text, false
		}
		domains := strings.Split(m[1], ", ")
		https := make([]string, 0, len(domains))
		for _, d := range domains {
			https = append(https, "https://"+d)
		}
		// 地址行整行替换：http 接管块 + https 主块头（块体原样保留）
		var b strings.Builder
		b.WriteString(caddyForceHTTPSHTTPBlock(domains, root))
		b.WriteString(strings.Join(https, ", "))
		b.WriteString(" {")
		if idx := strings.Index(text, addr); idx >= 0 {
			b.WriteString(text[idx+len(addr):])
		}
		return b.String(), true
	case websrv.FamilyApache:
		if !strings.Contains(text, apacheForceHTTPSRule) || strings.Contains(text, "acme-challenge") {
			return text, false
		}
		old := "    RewriteEngine On\n    " + apacheForceHTTPSRule + "\n"
		new := "    RewriteEngine On\n" +
			"    RewriteCond %{REQUEST_URI} !^/\\.well-known/acme-challenge/\n" +
			"    " + apacheForceHTTPSRule + "\n" +
			"    Alias /.well-known/acme-challenge/ " + root + "/.well-known/acme-challenge/\n" +
			"    <Directory " + root + "/.well-known/acme-challenge>\n" +
			"        Require all granted\n" +
			"    </Directory>\n"
		return strings.Replace(text, old, new, 1), true
	default: // nginx 家族
		m := nginxForceHTTPSRedirectRe.FindStringSubmatchIndex(text)
		if m == nil {
			return text, false
		}
		// ${1} 引用 server 头三行；$$ 转义字面 $（$host/$request_uri 不展开）
		repl := "${1}    location ^~ /.well-known/acme-challenge/ {\n        root " + root +
			";\n    }\n    location / {\n        return 301 https://$$host$$request_uri;\n    }\n}"
		return nginxForceHTTPSRedirectRe.ReplaceAllString(text, repl), true
	}
}
