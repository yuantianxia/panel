// 站点配置管理：服务启停、系统站点扫描导入、配置文件查看/编辑（宝塔式管理）。
// nginx 形态的 legacy 路由（/sites/nginx/*）与多引擎路由（/sites/webservers/*）
// 共用同一组实现，仅引擎参数不同。
package website

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/websrv"
)

// nginxAction 服务控制（legacy /sites/nginx/action）：等价于
// /sites/webservers/nginx/action。
func nginxAction(c *gin.Context) {
	c.Params = append(c.Params, gin.Param{Key: "name", Value: websrv.Nginx})
	engineAction(c)
}

// nginxConfigList 配置文件清单（legacy /sites/nginx/configs）：
// 与 /sites/webservers/nginx/configs 同口径。
func (m *Module) nginxConfigList(c *gin.Context) {
	c.Params = append(c.Params, gin.Param{Key: "name", Value: websrv.Nginx})
	m.engineConfigList(c)
}

// engineConfigList 配置文件清单（GET /sites/webservers/:name/configs）：
// 扫描该引擎允许编辑的全部目录。
func (m *Module) engineConfigList(c *gin.Context) {
	e, err := websrv.Resolve(c.Param("name"))
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	items := []gin.H{}
	for _, dir := range e.EditorDirs {
		if !confDirExists(dir) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range entries {
			if f.IsDir() || !confNameAllowed(e, f.Name()) {
				continue
			}
			info, _ := f.Info()
			items = append(items, gin.H{
				"file":    f.Name(),
				"dir":     dir,
				"size":    info.Size(),
				"time":    info.ModTime().Format("2006-01-02 15:04:05"),
				"system":  strings.HasPrefix(f.Name(), "clupanel_"),
				"managed": m.managedConf(f.Name()),
			})
		}
	}
	core.OK(c, items)
}

// confNameAllowed 引擎下允许展示/编辑的配置文件名。
func confNameAllowed(e websrv.Engine, name string) bool {
	if strings.HasPrefix(name, ".") || strings.Contains(name, ".bak") {
		return false
	}
	if e.Family == websrv.FamilyCaddy && name == "Caddyfile" {
		return true
	}
	return strings.HasSuffix(name, e.SiteConfExt)
}

// managedConf 判断 conf 是否由面板站点生成（clupanel_<name>.conf）。
func (m *Module) managedConf(fileName string) bool {
	rows := []Site{}
	m.db.Find(&rows)
	for i := range rows {
		if filepath.Base(confPath(&rows[i], true)) == fileName {
			return true
		}
	}
	return false
}

// nginxConfigRead 读取配置文件内容（legacy /sites/nginx/config）。
func (m *Module) nginxConfigRead(c *gin.Context) {
	c.Params = append(c.Params, gin.Param{Key: "name", Value: websrv.Nginx})
	m.engineConfigRead(c)
}

func (m *Module) engineConfigRead(c *gin.Context) {
	e, ok := engineFromConfigReq(c, c.Query("file"), c.Query("dir"))
	if !ok {
		return
	}
	data, err := os.ReadFile(filepath.Join(c.Query("dir"), c.Query("file")))
	if err != nil {
		core.Err(c, 404, "文件不存在")
		return
	}
	core.OK(c, gin.H{"file": c.Query("file"), "dir": c.Query("dir"), "engine": e.Name, "content": string(data)})
}

// engineFromConfigReq 校验引擎存在 + 目录在引擎白名单 + 文件名安全。
// 校验失败时已写响应，返回 ok=false。
func engineFromConfigReq(c *gin.Context, file, dir string) (websrv.Engine, bool) {
	e, err := websrv.Resolve(c.Param("name"))
	if err != nil {
		core.Err(c, 404, err.Error())
		return e, false
	}
	if !isSafeConfName(e, file) || !isConfDirAllowed(dir) {
		core.Err(c, 400, "路径非法")
		return e, false
	}
	return e, true
}

// engineConfigSave 保存配置文件：引擎校验（失败不写入）→ 写入 → reload。
// legacy /sites/nginx/config/save 与 /sites/webservers/:name/config/save 共用。
func (m *Module) nginxConfigSave(c *gin.Context) {
	c.Params = append(c.Params, gin.Param{Key: "name", Value: websrv.Nginx})
	m.engineConfigSave(c)
}

func (m *Module) engineConfigSave(c *gin.Context) {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	var req struct {
		File    string `binding:"required"`
		Dir     string `binding:"required"`
		Content string `binding:"required"`
		Reload  bool   `json:"reload"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	e, ok := engineFromConfigReq(c, req.File, req.Dir)
	if !ok {
		return
	}
	full := filepath.Join(req.Dir, req.File)
	// 校验临时文件不可行（include 关系在主配置里）：备份原文件后写入，校验失败则回滚
	bak := full + ".bak-" + strconv.FormatInt(time.Now().Unix(), 10)
	orig, origErr := os.ReadFile(full)
	if origErr == nil {
		_ = os.WriteFile(bak, orig, 0o644)
	}
	if err := os.WriteFile(full, []byte(req.Content), 0o644); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	if out, err := e.CheckConfig(); err != nil {
		// 回滚
		if origErr == nil {
			_ = os.WriteFile(full, orig, 0o644)
		} else {
			_ = os.Remove(full)
		}
		core.Err(c, 400, fmt.Sprintf("%s 校验失败，已回滚: %s", e.Label, strings.TrimSpace(out+" "+err.Error())))
		return
	}
	// reload 前置探测：引擎明确未运行时跳过（配置已保存，启动后生效）；
	// 状态未知/运行中 → 真实执行 reload。
	pending := false
	if req.Reload {
		if running, known := e.Active(); known && !running {
			pending = true
		} else if out, err := e.ReloadSignal(); err != nil {
			core.Err(c, 400, out+" "+err.Error())
			return
		}
	}
	slog.Info("Web 服务器配置已保存", "engine", e.Name, "file", req.File, "by", c.GetString("user"), "pending_reload", pending)
	core.OK(c, gin.H{"ok": true, "pending_reload": pending})
}

// isSafeConfName 配置文件名防穿越（按引擎扩展名白名单）。
func isSafeConfName(e websrv.Engine, name string) bool {
	if name == "" || strings.ContainsAny(name, "/\\") || strings.Contains(name, "..") || strings.HasPrefix(name, ".") {
		return false
	}
	return confNameAllowed(e, name) && filepath.Base(name) == name
}

// isConfDirAllowed 只允许各引擎登记的配置目录（全部引擎白名单并集）。
func isConfDirAllowed(dir string) bool {
	for _, name := range websrv.Names() {
		e, err := websrv.Resolve(name)
		if err != nil {
			continue
		}
		for _, d := range e.EditorDirs {
			if dir == d {
				return true
			}
		}
	}
	return false
}

// confDirExists 兼容不同发行版的 include 目录。
func confDirExists(dir string) bool {
	st, err := os.Stat(dir)
	return err == nil && st.IsDir()
}

// ---- 系统站点扫描导入 ----

type parsedServer struct {
	ServerName string
	Listen443  bool
	SSLCert    string
	SSLKey     string
	Root       string
	ProxyPass  string
	PHP        bool
	ForceHTTPS bool
}

var serverNameRe = regexp.MustCompile(`server_name\s+([^;]+);`)
var sslCertRe = regexp.MustCompile(`ssl_certificate\s+([^;]+);`)
var sslKeyRe = regexp.MustCompile(`ssl_certificate_key\s+([^;]+);`)
var rootRe = regexp.MustCompile(`(?m)^\s*root\s+([^;]+);`)
var proxyPassRe = regexp.MustCompile(`proxy_pass\s+(https?://[^;]+);`)
var listenRe = regexp.MustCompile(`listen\s+[^;]*443[^;]*;`)
var phpRe = regexp.MustCompile(`fastcgi_pass`)
var httpsRedirectRe = regexp.MustCompile(`return\s+301\s+https`)

// parseServers 拆分 conf 文本中的 server 块并提取关键信息。
func parseServers(content string) []parsedServer {
	var out []parsedServer
	depth := 0
	var buf strings.Builder
	inServer := false
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inServer && strings.HasPrefix(trimmed, "server") && strings.HasSuffix(trimmed, "{") {
			inServer = true
			depth = 1
			buf.Reset()
			continue
		}
		if inServer {
			buf.WriteString(line + "\n")
			depth += strings.Count(line, "{") - strings.Count(line, "}")
			if depth <= 0 {
				body := buf.String()
				m := serverNameRe.FindStringSubmatch(body)
				if m != nil {
					ps := parsedServer{ServerName: strings.TrimSpace(m[1])}
					if listenRe.MatchString(body) {
						ps.Listen443 = true
					}
					if mm := sslCertRe.FindStringSubmatch(body); mm != nil {
						ps.SSLCert = strings.TrimSpace(mm[1])
					}
					if mm := sslKeyRe.FindStringSubmatch(body); mm != nil {
						ps.SSLKey = strings.TrimSpace(mm[1])
					}
					if mm := rootRe.FindStringSubmatch(body); mm != nil {
						ps.Root = strings.TrimSpace(mm[1])
					}
					if mm := proxyPassRe.FindStringSubmatch(body); mm != nil {
						ps.ProxyPass = strings.TrimSpace(mm[1])
					}
					ps.PHP = phpRe.MatchString(body)
					ps.ForceHTTPS = httpsRedirectRe.MatchString(body)
					out = append(out, ps)
				}
				inServer = false
			}
		}
	}
	return out
}

// importScan 扫描系统 Web 服务器配置，解析 server 块导入为面板站点
// （POST /sites/import，body {engine}）。已导入（同名）跳过；面板自管 conf
// （clupanel_ 前缀）跳过；80 跳转段与 443 段合并为一个站点。
// 暂仅支持 nginx 家族（caddy/apache 配置形态差异大，不做文本解析导入）。
func (m *Module) importScan(c *gin.Context) {
	var req struct {
		Engine string `json:"engine"`
	}
	_ = c.ShouldBindJSON(&req)
	m.runImportScan(c, req.Engine)
}

// nginxImportScan 扫描系统 nginx 配置导入（legacy /sites/nginx/import）。
func (m *Module) nginxImportScan(c *gin.Context) {
	m.runImportScan(c, websrv.Nginx)
}

func (m *Module) runImportScan(c *gin.Context, engineName string) {
	if engineName == "" {
		engineName = websrv.Nginx
	}
	e, err := websrv.Resolve(engineName)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	if e.Family != websrv.FamilyNginx {
		core.Err(c, 400, "站点扫描导入暂仅支持 nginx/openresty")
		return
	}
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	type importItem struct {
		File   string `json:"file"`
		Name   string `json:"name"`
		Domain string `json:"domain"`
		Type   string `json:"type"`
		Status string `json:"status"` // imported | exists | skipped
	}
	results := []importItem{}
	imported := 0
	exists := 0
	for _, dir := range e.EditorDirs {
		if !confDirExists(dir) {
			continue
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range entries {
			if f.IsDir() || !strings.HasSuffix(f.Name(), e.SiteConfExt) || strings.HasPrefix(f.Name(), "clupanel_") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, f.Name()))
			if err != nil {
				continue
			}
			servers := parseServers(string(data))
			if len(servers) == 0 {
				continue
			}
			// 合并：同 server_name 首域取第一个 server（443 优先）
			main := servers[0]
			for _, sv := range servers {
				if sv.Listen443 {
					main = sv
					break
				}
			}
			name := strings.TrimSuffix(f.Name(), e.SiteConfExt)
			name = strings.ReplaceAll(name, ".", "-")
			if !nameRe.MatchString(name) {
				name = "site-" + strconv.Itoa(imported+exists+1)
			}
			var cnt int64
			m.db.Model(&Site{}).Where("name = ?", name).Count(&cnt)
			if cnt > 0 {
				exists++
				results = append(results, importItem{File: f.Name(), Name: name, Domain: main.ServerName, Status: "exists"})
				continue
			}
			typ := "proxy"
			root := ""
			if main.Root != "" && main.ProxyPass == "" {
				typ = "static"
				root = main.Root
			}
			if main.PHP && main.Root != "" {
				typ = "php"
			}
			row := Site{
				Name: name, Type: typ, Root: root,
				Domains:  main.ServerName,
				Upstream: main.ProxyPass,
				SSLCert:  main.SSLCert, SSLKey: main.SSLKey,
				ForceHTTPS: main.ForceHTTPS,
				WebServer:  e.Name,
				Enabled:    true,
				System:     false,
				// CLOUD-14：记录源配置归属——导入后原文件保持生效（只读发现），
				// 用户第一次经面板修改时才原子接管（原文件备份，面板 conf 生效）。
				SourceFile: filepath.Join(dir, f.Name()),
			}
			if err := m.db.Create(&row).Error; err != nil {
				results = append(results, importItem{File: f.Name(), Name: name, Domain: main.ServerName, Status: "error"})
				continue
			}
			imported++
			results = append(results, importItem{File: f.Name(), Name: name, Domain: main.ServerName, Type: typ, Status: "imported"})
		}
	}
	slog.Info("系统站点扫描完成", "engine", e.Name, "imported", imported, "exists", exists)
	core.OK(c, gin.H{"imported": imported, "exists": exists, "items": results})
}
