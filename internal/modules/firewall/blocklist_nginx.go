package firewall

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	nginxBlockFileName = "clupanel-ip-blocklist.conf"
	nginxBlockMarker   = "# Managed by CluPanel IP Blocklist"
)

// NginxBlockStatus 描述 IP 黑名单在 Nginx 应用层（HTTP access deny）的生效状态。
// 业务经过 Cloudflare 等 CDN 或本机反代时，三层防火墙看到的源 IP 是 CDN 边缘或 127.0.0.1，
// 必须依赖 Nginx real_ip 模块还原后的 $remote_addr 在七层拦截。
type NginxBlockStatus struct {
	Supported bool   `json:"supported"`
	Active    bool   `json:"active"`
	Path      string `json:"path,omitempty"`
	Entries   int    `json:"entries"`
	Error     string `json:"error,omitempty"`
}

var nginxBlockSyncMu sync.Mutex

type nginxBlockTarget struct {
	bin        string
	confPath   string
	includeDir string
}

var nginxBinCandidates = []string{
	"nginx",
	"/usr/sbin/nginx",
	"/usr/local/nginx/sbin/nginx",
	"/usr/local/openresty/nginx/sbin/nginx",
	"/usr/local/tengine/sbin/nginx",
}

func parseNginxConfPath(vOut, bin string) string {
	for _, field := range strings.Fields(vOut) {
		if strings.HasPrefix(field, "--conf-path=") {
			p := strings.TrimPrefix(field, "--conf-path=")
			if p != "" && !strings.Contains(p, "'") && !strings.Contains(p, `"`) {
				return p
			}
		}
	}
	for _, field := range strings.Fields(vOut) {
		if strings.HasPrefix(field, "--prefix=") {
			p := strings.TrimPrefix(field, "--prefix=")
			if p != "" && !strings.Contains(p, "'") && !strings.Contains(p, `"`) {
				return filepath.Join(p, "conf", "nginx.conf")
			}
		}
	}
	if strings.HasPrefix(bin, "/") {
		// /usr/local/nginx/sbin/nginx -> /usr/local/nginx/conf/nginx.conf
		return filepath.Join(filepath.Dir(filepath.Dir(bin)), "conf", "nginx.conf")
	}
	return "/etc/nginx/nginx.conf"
}

func tokenizeNginxConf(content string) []string {
	tokens := []string{}
	var b strings.Builder
	inQuote := byte(0)
	flush := func() {
		if b.Len() > 0 {
			tokens = append(tokens, b.String())
			b.Reset()
		}
	}
	for i := 0; i < len(content); i++ {
		c := content[i]
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			} else {
				b.WriteByte(c)
			}
			continue
		}
		switch c {
		case '\'', '"':
			inQuote = c
		case '#':
			for i < len(content) && content[i] != '\n' {
				i++
			}
			flush()
		case '{', '}', ';':
			flush()
			tokens = append(tokens, string(c))
		case ' ', '\t', '\r', '\n':
			flush()
		default:
			b.WriteByte(c)
		}
	}
	flush()
	return tokens
}

// httpConfDIncludeDir 找出 http {} 直接子级中包含 *.conf 通配的 include 目录，
// 避免把 http 模块的 deny 误写进 stream/mail/server 上下文或未被 include 的目录。
func httpConfDIncludeDir(content, confDir string) string {
	tokens := tokenizeNginxConf(content)
	stack := []string{}
	stmtStart := 0
	candidates := []string{}
	for i := 0; i < len(tokens); i++ {
		switch tokens[i] {
		case "}":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			stmtStart = i + 1
		case "{":
			blockName := ""
			if stmtStart < i {
				blockName = tokens[stmtStart]
			}
			stack = append(stack, blockName)
			stmtStart = i + 1
		case ";":
			stmtStart = i + 1
		case "include":
			if i != stmtStart {
				continue
			}
			j := i + 1
			for j < len(tokens) && tokens[j] != ";" && tokens[j] != "}" {
				j++
			}
			if len(stack) == 1 && stack[0] == "http" && i+1 < j {
				inc := tokens[i+1]
				if strings.HasSuffix(inc, ".conf") && strings.Contains(inc, "*") {
					p := inc
					if !filepath.IsAbs(p) {
						p = filepath.Join(confDir, p)
					}
					candidates = append(candidates, filepath.Dir(p))
				}
			}
			stmtStart = i + 1
		}
	}
	for _, d := range candidates {
		if base := filepath.Base(d); base == "conf.d" {
			return d
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return ""
}

func discoverNginxBlockTarget() (nginxBlockTarget, bool) {
	for _, bin := range nginxBinCandidates {
		out, code, err := runFirewall("firewall", 8*time.Second, bin, "-V")
		if err != nil || code != 0 {
			continue
		}
		if !strings.Contains(out, "nginx version:") && !strings.Contains(out, "Tengine version:") {
			continue
		}
		confPath := parseNginxConfPath(out, bin)
		data, rerr := os.ReadFile(confPath)
		if rerr != nil {
			continue
		}
		incDir := httpConfDIncludeDir(string(data), filepath.Dir(confPath))
		if incDir == "" {
			continue
		}
		if st, serr := os.Stat(incDir); serr != nil || !st.IsDir() {
			continue
		}
		return nginxBlockTarget{bin: bin, confPath: confPath, includeDir: incDir}, true
	}
	return nginxBlockTarget{}, false
}

func renderNginxBlocklist(rows []IPBlockEntry) (string, int) {
	seen := map[string]bool{}
	addrs := []string{}
	for i := range rows {
		addr, _, err := normalizeBlockTarget(rows[i].Address)
		if err != nil || seen[addr] {
			continue
		}
		seen[addr] = true
		addrs = append(addrs, addr)
	}
	sort.Strings(addrs)
	var sb strings.Builder
	sb.WriteString(nginxBlockMarker + " - DO NOT EDIT MANUALLY\n")
	sb.WriteString("# HTTP access layer deny rules (matched after ngx_http_real_ip_module rewrites $remote_addr).\n")
	for _, a := range addrs {
		sb.WriteString("deny " + a + ";\n")
	}
	return sb.String(), len(addrs)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".clupanel-blocklist-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmpName, 0o644)
	return os.Rename(tmpName, path)
}

func reloadNginxForBlocklist(loc nginxBlockTarget) error {
	if _, code, err := runFirewall("firewall", 20*time.Second, "systemctl", "reload", "nginx"); err == nil && code == 0 {
		return nil
	}
	if _, code, err := runFirewall("firewall", 20*time.Second, loc.bin, "-s", "reload"); err == nil && code == 0 {
		return nil
	}
	out, code, err := runFirewall("firewall", 20*time.Second, "service", "nginx", "reload")
	if err == nil && code == 0 {
		return nil
	}
	// Nginx 未在运行时配置已落盘，下次启动自然生效，不视为致命错误。
	if _, acode, aerr := runFirewall("firewall", 5*time.Second, "systemctl", "is-active", "--quiet", "nginx"); aerr == nil && acode != 0 {
		if _, pcode, perr := runFirewall("firewall", 5*time.Second, "pidof", "nginx"); perr != nil || pcode != 0 {
			return nil
		}
	}
	return fmt.Errorf("Nginx 热重载失败(exit %d): %s", code, firstNonEmptyLine(out))
}

func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 240 {
				return line[:240]
			}
			return line
		}
	}
	return "无输出"
}

func syncNginxBlocklist() NginxBlockStatus {
	nginxBlockSyncMu.Lock()
	defer nginxBlockSyncMu.Unlock()

	loc, ok := discoverNginxBlockTarget()
	if !ok {
		return NginxBlockStatus{Supported: false, Active: false}
	}
	target := filepath.Join(loc.includeDir, nginxBlockFileName)
	rows := []IPBlockEntry{}
	if dbh != nil {
		activeBlockScope(dbh, time.Now()).Find(&rows)
	}
	content, count := renderNginxBlocklist(rows)
	oldData, readErr := os.ReadFile(target)
	exists := readErr == nil || !errors.Is(readErr, os.ErrNotExist)
	if exists && readErr != nil {
		return NginxBlockStatus{Supported: true, Path: target, Error: "读取现有配置文件失败: " + readErr.Error()}
	}
	if exists && !strings.Contains(string(oldData), nginxBlockMarker) {
		return NginxBlockStatus{Supported: true, Path: target, Error: "同名配置文件已存在且非面板托管，已拒绝覆盖"}
	}

	rollback := func() {
		if exists {
			_ = writeFileAtomic(target, oldData)
		} else {
			_ = os.Remove(target)
		}
	}

	if count == 0 {
		if !exists {
			return NginxBlockStatus{Supported: true, Active: false, Path: target, Entries: 0}
		}
		if err := os.Remove(target); err != nil {
			return NginxBlockStatus{Supported: true, Active: true, Path: target, Error: "移除空黑名单文件失败: " + err.Error()}
		}
		if out, code, err := runFirewall("firewall", 20*time.Second, loc.bin, "-t", "-q"); err != nil || code != 0 {
			rollback()
			return NginxBlockStatus{Supported: true, Active: true, Path: target, Error: "nginx -t 校验失败已回滚: " + firstNonEmptyLine(out)}
		}
		errMsg := ""
		if err := reloadNginxForBlocklist(loc); err != nil {
			errMsg = err.Error()
		}
		return NginxBlockStatus{Supported: true, Active: false, Path: target, Entries: 0, Error: errMsg}
	}

	if exists && string(oldData) == content {
		return NginxBlockStatus{Supported: true, Active: true, Path: target, Entries: count}
	}
	if err := writeFileAtomic(target, []byte(content)); err != nil {
		return NginxBlockStatus{Supported: true, Active: false, Path: target, Error: "写入黑名单文件失败: " + err.Error()}
	}
	if out, code, err := runFirewall("firewall", 20*time.Second, loc.bin, "-t", "-q"); err != nil || code != 0 {
		rollback()
		return NginxBlockStatus{Supported: true, Active: false, Path: target, Entries: count, Error: "nginx -t 校验失败已回滚: " + firstNonEmptyLine(out)}
	}
	if err := reloadNginxForBlocklist(loc); err != nil {
		return NginxBlockStatus{Supported: true, Active: true, Path: target, Entries: count, Error: err.Error()}
	}
	return NginxBlockStatus{Supported: true, Active: true, Path: target, Entries: count}
}

func getNginxBlockStatus() NginxBlockStatus {
	loc, ok := discoverNginxBlockTarget()
	if !ok {
		return NginxBlockStatus{Supported: false}
	}
	target := filepath.Join(loc.includeDir, nginxBlockFileName)
	data, err := os.ReadFile(target)
	if err != nil || !strings.Contains(string(data), nginxBlockMarker) {
		return NginxBlockStatus{Supported: true, Active: false, Path: target}
	}
	count := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "deny ") {
			count++
		}
	}
	return NginxBlockStatus{Supported: true, Active: true, Path: target, Entries: count}
}
