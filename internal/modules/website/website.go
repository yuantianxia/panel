// Package website 网站管理：多 Web 服务器引擎（nginx / openresty / caddy / apache）
// 的静态站/PHP 站/反向代理。配置生成按站点引擎分发到对应目录，写入前校验，
// 失败自动回滚；nginx 家族共用模板（conf.d/*.conf），Caddy 写 Caddyfile，
// Apache 写 vhost。
package website

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/execx"
	"cnb.cool/hanyuxin/panel/internal/modules/cdn"
	dnsm "cnb.cool/hanyuxin/panel/internal/modules/dns"
	"cnb.cool/hanyuxin/panel/internal/websrv"
)

const confDir = "/etc/nginx/conf.d"

// siteRootBase 新建站点根目录的统一基础目录（前端按站点名自动填充，后端新建强制锚定；
// 「同步系统站点」导入与编辑既有站点不受限）。
const siteRootBase = "/www/wwwroot"

// 占位符页面模板：新建站点开箱可访问，用户部署正式内容时删除/替换即可（已有同名文件绝不覆盖）。
//
//go:embed placeholders/index.html
var placeholderIndex string

//go:embed placeholders/404.html
var placeholder404 string

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,62}[a-z0-9]$`)

// Site 站点定义。
type Site struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Name         string    `gorm:"uniqueIndex;size:64" json:"name"` // 小写域名式标识
	WebServer    string    `gorm:"size:16" json:"web_server"`       // 所属引擎：nginx|openresty|tengine|caddy|apache（''=历史数据，按 nginx 处理）
	Type         string    `gorm:"size:16" json:"type"`             // static | php | proxy
	Root         string    `gorm:"size:256" json:"root"`            // 静态/PHP 站根目录
	PHPSocket    string    `gorm:"size:128" json:"php_socket"`      // unix:/run/php/php-fpm.sock 或 127.0.0.1:9000
	Upstream     string    `gorm:"size:256" json:"upstream"`        // proxy_pass 目标
	Locations    string    `gorm:"type:text" json:"locations"`      // 附加反代规则 JSON: [{prefix,target}]
	Domains      string    `gorm:"size:512" json:"domains"`         // 空格分隔
	SSLCert      string    `gorm:"size:256" json:"ssl_cert"`
	SSLKey       string    `gorm:"size:256" json:"ssl_key"`
	SubType      string    `json:"sub_type"` // 分类：html|php|proxy|java|node|go|python|dotnet|other（Tab 区分）
	ForceHTTPS   bool      `json:"force_https"`
	DnsAccountID uint      `gorm:"default:0" json:"dns_account_id"` // 建站/改站自动解析用的 DNS 账户（0=不解析）
	AccessMode   string    `gorm:"size:8" json:"access_mode"`       // 域名接入模式：direct|cdn|none（''=旧调用方未声明，后端自动异步解析）
	Enabled      bool      `json:"enabled"`
	System       bool      `json:"system"`                        // 系统站点（面板反代等），不在网站页显示
	SourceFile   string    `gorm:"size:256" json:"source_file"`   // CLOUD-14：导入站点源配置（接管后指向备份路径）
	Antimap      bool      `json:"antimap"`                       // 反测绘与蜜罐规则（genConf 注入 snippets/antimap-server.conf，站点管理 API 维护）
	RealIPHeader string    `gorm:"size:64" json:"real_ip_header"` // 客户端真实 IP 请求头（CDN 透传 realip；空=不启用），如 X-Forwarded-For
	RealIPFrom   string    `gorm:"size:256" json:"real_ip_from"`  // realip 信任网段（空格分隔 IP/CIDR；空=信任所有来源）
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type proxyLoc struct {
	Prefix string `json:"prefix"`
	Target string `json:"target"`
}

type Module struct {
	db      *gorm.DB
	dataDir string
	runtime *siteRuntime // nil 使用真实 I/O；回归测试注入临时目录/模拟命令
}

func New(db *gorm.DB, dataDir string) *Module {
	// ACME HTTP-01 挑战根目录（cert 模块签发侧写文件、catch-all 配置按 URI
	// 映射到此；生成器/资产保障共用同一包级根，生产经 New 锚定真实数据目录）
	acmeChallengeRootDir = filepath.Join(dataDir, websrv.ACMEChallengeDirName)
	return &Module{db: db, dataDir: dataDir}
}

func (m *Module) Register(api gin.IRouter) {
	g := api.Group("/sites")
	g.GET("", m.list)
	g.POST("", m.create)
	g.PUT("/:id", m.update)
	g.DELETE("/:id", m.remove)
	g.POST("/:id/toggle", m.toggle)
	g.GET("/:id/log", m.siteLog)
	// 站点日志导出下载（全量文件流式传输，日志大不占内存）
	g.GET("/:id/log/download", m.siteLogDownload)
	g.GET("/panel-proxy", m.panelProxySite)
	g.POST("/:id/backup", m.siteBackup)
	g.GET("/backups", m.siteBackupList)
	g.GET("/backups/download", m.siteBackupDownload)
	g.POST("/backups/restore", m.siteBackupRestore)
	g.DELETE("/backups", m.siteBackupDelete)
	g.POST("/panel-proxy/toggle", m.panelProxyToggle)
	g.GET("/nginx/status", nginxStatus)
	g.POST("/nginx/reload", nginxReload)
	g.POST("/nginx/install", m.nginxInstall)
	g.POST("/nginx/action", nginxAction)
	g.GET("/nginx/configs", m.nginxConfigList)
	g.GET("/nginx/config", m.nginxConfigRead)
	g.POST("/nginx/config/save", m.nginxConfigSave)
	g.POST("/nginx/import", m.nginxImportScan)
	// 多引擎：全部 Web 服务器状态、按引擎的服务操作/安装/配置编辑
	//（静态段 webservers 优先于 :id 参数段，与 /panel-proxy 同段共存先例一致）
	g.GET("/webservers", webserversStatus)
	g.GET("/webservers/install-options", m.engineInstallOptions)
	g.GET("/webservers/:name/versions", m.engineVersions)
	g.POST("/webservers/:name/action", engineAction)
	g.POST("/webservers/:name/install", m.engineInstall)
	g.POST("/webservers/:name/uninstall", m.engineUninstall)
	g.GET("/webservers/:name/configs", m.engineConfigList)
	g.GET("/webservers/:name/config", m.engineConfigRead)
	g.POST("/webservers/:name/config/save", m.engineConfigSave)
	g.POST("/import", m.importScan)
	// 新建站点默认页面模板（index.html / 404.html 自定义，空 = 内置默认）
	g.GET("/placeholder", m.placeholderGet)
	g.POST("/placeholder", m.placeholderSet)
	// SSL 证书页「部署到网站」：证书 SAN 覆盖站点域名校验 + 绑定证书启用 HTTPS
	g.POST("/apply-cert", m.applyCert)
	g.POST("/redeploy-cert", m.redeployCert)
	// 站点反测绘与蜜罐（404 归一 + 慢速陷阱 + canary 令牌 + 自动封禁）：
	// 静态路由 /antimap/* 优先于 /:id 参数段（与 /panel-proxy 同段共存先例一致）
	g.GET("/antimap/status", m.antimapStatus)
	g.POST("/antimap/uninstall", m.antimapUninstall)
	g.POST("/:id/antimap/deploy", m.antimapDeploy)
	g.POST("/:id/antimap/remove", m.antimapRemove)
	// 站点客户端真实 IP（CDN 透传 realip）：每站点独立配置，genConf 注入
	// set_real_ip_from / real_ip_header / real_ip_recursive
	g.POST("/:id/realip", m.realipSet)
}

func (m *Module) Start() error {
	if err := m.db.AutoMigrate(&Site{}); err != nil {
		return err
	}
	// 历史数据回填：多引擎上线前全部站点都由 nginx 管理
	return m.db.Model(&Site{}).Where("web_server IS NULL OR web_server = ''").Update("web_server", websrv.Nginx).Error
}

// ---- 配置生成 ----

func splitDomains(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' || r == ';' || r == '\n' })
	out := fields[:0]
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// realIPFromList realip 信任网段列表：配置为空时信任所有来源——CDN 回源网段
// 不固定时的唯一可行口径（客户端伪造请求头可自行填假 IP，属开启功能时的已知
// 取舍，real_ip_recursive on 已把非信任段伪造链剔除）；非空按空格/逗号/分号/
// 换行拆分（与 Domains 同口径，逐项经 validate 校验）。
func realIPFromList(from string) []string {
	fields := splitDomains(from)
	if len(fields) == 0 {
		return []string{"0.0.0.0/0", "::/0"}
	}
	return fields
}

// headerNameRe HTTP 请求头名称白名单：字母开头，字母/数字/中划线/下划线。
var headerNameRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// validIPField realip 信任网段单项校验：单个 IP 或 CIDR（IPv4/IPv6 均可）。
func validIPField(f string) bool {
	if strings.Contains(f, "/") {
		_, _, err := net.ParseCIDR(f)
		return err == nil
	}
	return net.ParseIP(f) != nil
}

// genConf / confPath 已移至 engine.go（按站点引擎分发：nginx 家族共用模板、
// Caddyfile、Apache vhost）。

// ---- 日志格式（真实访客 IP）----

// logFormatFile clupanel 日志格式定义文件（log_format 只能定义在 http 块；
// conf.d/*.conf 由 nginx.conf 的 http 块 include，天然满足上下文要求）。
// 文件名用中划线，避开站点 conf 的 clupanel_<name>.conf 命名空间。
const logFormatFile = "clupanel-logformat.conf"

// logFormatContent combined 基础上追加 xff 字段：CDN 回源时 $remote_addr 是
// CDN 节点 IP，X-Forwarded-For 的最左侧非内网 IP 才是真实访客。
const logFormatContent = `# 云枢面板：站点访问日志格式（combined + X-Forwarded-For，识别 CDN 接入的真实访客 IP）
log_format clupanel '$remote_addr - $remote_user [$time_local] '
                    '"$request" $status $body_bytes_sent '
                    '"$http_referer" "$http_user_agent" '
                    'xff="$http_x_forwarded_for"';
`

// accLogPlainRe 匹配「未指定格式名」的站点 access_log 行（已带 clupanel 的不匹配）。
var accLogPlainRe = regexp.MustCompile(`(?m)^(\s*)access_log\s+(/var/log/nginx/clupanel_[^\s;]+\.access\.log)\s*;`)

// EnsureLogFormat 确保 Nginx 站点日志使用带 X-Forwarded-For 的 clupanel 格式
// （幂等，可重复调用）：写 conf.d/clupanel-logformat.conf、存量站点 conf
// 升级、校验失败整体回滚，成功后 reload。未安装 nginx（conf.d 不存在）时
// 静默跳过。openresty 的同构保障见 engine.go ensureNginxFamilyAssets。
func (m *Module) EnsureLogFormat() error {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	e, _ := websrv.Resolve(websrv.Nginx)
	return m.ensureLogFormatFor(e, true)
}

func reloadNginx() (string, error) {
	e, _ := websrv.Resolve(websrv.Nginx)
	if running, known := e.Active(); known && !running {
		return "", fmt.Errorf("nginx 未运行，跳过 reload（配置在 nginx 启动后生效）")
	}
	if out, err := e.CheckConfig(); err != nil {
		return out, err
	}
	return e.ReloadSignal()
}

// ---- 路由处理 ----

// engineStatus 单引擎状态快照（列表与 legacy nginx/status 共用口径）。
func engineStatus(e websrv.Engine) gin.H {
	running, known := e.Active()
	confDirOK := false
	if e.Installed() {
		if _, err := os.Stat(e.SiteConfDir); err == nil {
			confDirOK = true
		}
	}
	return gin.H{
		"name": e.Name, "label": e.Label, "family": e.Family, "unit": e.Unit,
		"installed": e.Installed(), "version": e.Version(),
		"conf_dir": e.SiteConfDir, "conf_dir_ok": confDirOK,
		"log_dir": e.LogDir, "running": running, "running_known": known,
	}
}

func nginxStatus(c *gin.Context) {
	e, err := websrv.Resolve(websrv.Nginx)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	core.OK(c, engineStatus(e))
}

// webserversStatus 全部引擎状态（GET /sites/webservers）：网站页引擎状态条数据源。
func webserversStatus(c *gin.Context) {
	engines := make([]gin.H, 0, 4)
	for _, e := range websrv.List() {
		engines = append(engines, engineStatus(e))
	}
	core.OK(c, gin.H{"engines": engines, "default": websrv.DefaultName()})
}

func nginxReload(c *gin.Context) {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	e, _ := websrv.Resolve(websrv.Nginx)
	if running, known := e.Active(); known && !running {
		core.Err(c, 400, "nginx 未运行，无法重载（请先启动 nginx）")
		return
	}
	if out, err := e.CheckConfig(); err != nil {
		core.Err(c, 500, out+" "+err.Error())
		return
	}
	if out, err := e.ReloadSignal(); err != nil {
		core.Err(c, 500, out+" "+err.Error())
		return
	}
	core.OK(c, nil)
}

// engineAction 引擎服务操作（POST /sites/webservers/:name/action）：
// body {action: start|stop|restart|reload|activate}。四引擎共用 80/443，
// 同一时刻只允许一个引擎运行：start/restart 前检查其他引擎占用（占用时拒绝）；
// activate = 停掉其他引擎 + 启动本引擎（引擎切换）。
func engineAction(c *gin.Context) {
	e, err := websrv.Resolve(c.Param("name"))
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	if !e.Installed() {
		core.Err(c, 400, e.Label+" 未安装")
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	switch req.Action {
	case "reload":
		if out, err := e.Reload(); err != nil {
			core.Err(c, 400, out+" "+err.Error())
			return
		}
		core.OK(c, nil)
		return
	case "start", "restart", "stop", "activate":
	default:
		core.Err(c, 400, "不支持的操作: "+req.Action)
		return
	}
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	if req.Action == "activate" {
		websrv.StopOthers(e.Name)
		req.Action = "start"
	} else if req.Action == "start" || req.Action == "restart" {
		if others := websrv.ActiveOthers(e.Name); len(others) > 0 {
			core.Err(c, 400, fmt.Sprintf("端口 80/443 正被 %s 占用：请先停止对方，或使用「切换到此引擎」", strings.Join(others, "、")))
			return
		}
	}
	if out, err := e.Action(req.Action); err != nil {
		core.Err(c, 500, out+" "+err.Error())
		return
	}
	core.OK(c, nil)
}

func (m *Module) nginxInstall(c *gin.Context) {
	// legacy /sites/nginx/install：与多引擎安装同语义（最新版 + 按地域选源）
	source := resolveInstallSource(websrv.Nginx, srcAuto, detectRegion().Code)
	out, code, err := execx.RunShell("website:install", 10*time.Minute, nginxInstallScript(source, ""))
	if err != nil {
		core.Err(c, 500, fmt.Sprintf("安装失败(exit %d): %s", code, out))
		return
	}
	core.OK(c, nil)
	// 面板可能先于 nginx 启动，启动时的日志格式升级会静默跳过；装完立即补齐，
	// 否则首个站点 conf 引用 clupanel 格式时 nginx -t 会 unknown log format
	if err := m.EnsureLogFormat(); err != nil {
		slog.Warn("nginx 安装后日志格式初始化失败", "err", err)
	}
}

// engineInstallOptions 各引擎是否支持镜像站，以及按当前服务器出口地域解析出的
// 实际安装源（GET /sites/webservers/install-options）。可选版本号列表由
// GET /sites/webservers/:name/versions 单独提供（拉取较慢，前端并行请求）。
func (m *Module) engineInstallOptions(c *gin.Context) {
	region := detectRegion()
	engines := map[string]gin.H{}
	for _, name := range websrv.Names() {
		engines[name] = gin.H{
			"mirror": engineMirrorSite(name),
			"source": resolveInstallSource(name, srcAuto, region.Code),
		}
	}
	core.OK(c, gin.H{"region": region.Code, "ip": region.IP, "engines": engines})
}

// engineVersions 可安装版本号清单（GET /sites/webservers/:name/versions）：
// 仓库型引擎从 apt madison / dnf --showduplicates 拉取（自动配置官方/镜像仓库），
// tengine 解析官方下载页 + GitHub 标签；10 分钟缓存。
func (m *Module) engineVersions(c *gin.Context) {
	name := c.Param("name")
	if _, err := websrv.Resolve(name); err != nil {
		core.Err(c, 404, "未知的 Web 服务器引擎: "+name)
		return
	}
	region := detectRegion()
	source := resolveInstallSource(name, srcAuto, region.Code)
	versions, err := m.engineVersionsList(name, source)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, gin.H{"versions": versions, "source": source, "mirror": engineMirrorSite(name)})
}

// engineInstall 安装指定引擎（POST /sites/webservers/:name/install）。
// body 可选 {version, source}：version 为精确版本号（空 = 最新版），source 为
// auto（按服务器出口地域，国内镜像站/海外官方源）、official、mirror。
// 耗时较长（apt/yum 外呼 + 官方源配置；tengine 为源码编译），超时 10 分钟。
// openresty 的 apt postinst 会自动起服务：80/443 被其他引擎占用时 postinst 失败
// → apt exit 100，安装被误判失败。装前停其他引擎、装后恢复原状（安装不切换）；
// 其余引擎的 postinst 不自动启动（0.42.190 真机实测），不打扰在役站点。
func (m *Module) engineInstall(c *gin.Context) {
	name := c.Param("name")
	var req struct {
		Version string `json:"version"`
		Source  string `json:"source"`
	}
	if body, err := io.ReadAll(c.Request.Body); err == nil && len(strings.TrimSpace(string(body))) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			core.Err(c, 400, "参数解析失败: "+err.Error())
			return
		}
	}
	if !validInstallVersion(req.Version) {
		core.Err(c, 400, "版本号非法: "+req.Version)
		return
	}
	if req.Source == "" {
		req.Source = srcAuto
	}
	if req.Source != srcAuto && req.Source != srcOfficial && req.Source != srcMirror {
		core.Err(c, 400, "不支持的安装源: "+req.Source)
		return
	}
	region := detectRegion()
	source := resolveInstallSource(name, req.Source, region.Code)
	script, ok := installScriptFor(name, source, req.Version)
	if !ok {
		core.Err(c, 404, "未知的 Web 服务器引擎: "+name)
		return
	}
	wasActive := false
	if e, err := websrv.Resolve(name); err == nil {
		if running, known := e.Active(); known && running {
			wasActive = true
		}
	}
	var warns []string
	var restore []string
	nginxLifecycleMu.Lock()
	if name == websrv.OpenResty && !wasActive {
		restore = websrv.StopOthers(name)
	}
	out, code, err := execx.RunShell("website:install", 10*time.Minute, script)
	if err == nil && !wasActive {
		// postinst 自动拉起的新引擎（如 openresty）停回原位：安装≠启动
		if e, rerr := websrv.Resolve(name); rerr == nil {
			if running, known := e.Active(); known && running {
				if _, serr := e.Action("stop"); serr != nil {
					warns = append(warns, e.Label+" 安装后自动启动但停止失败: "+serr.Error())
				}
			}
		}
	}
	nginxLifecycleMu.Unlock()
	if err != nil {
		m.restoreEngines(restore)
		core.Err(c, 500, fmt.Sprintf("安装失败(exit %d): %s", code, out))
		return
	}
	// postInstall 的 nginx 家族资产初始化自取 lifecycleMu，必须放锁外（非重入）
	if e, rerr := websrv.Resolve(name); rerr == nil {
		m.postInstall(e)
	}
	warns = append(warns, m.restoreEngines(restore)...)
	core.OK(c, gin.H{"restore_warnings": warns, "version": req.Version, "source": source})
}

// restoreEngines 恢复安装前处于运行状态的引擎（best-effort，失败进告警不阻断）。
func (m *Module) restoreEngines(names []string) []string {
	var warns []string
	for _, name := range names {
		e, err := websrv.Resolve(name)
		if err != nil {
			continue
		}
		if _, err := e.Action("start"); err != nil {
			slog.Warn("安装后恢复引擎失败", "engine", name, "err", err)
			warns = append(warns, e.Label+" 恢复启动失败: "+err.Error())
		}
	}
	return warns
}

// engineUninstall 卸载指定引擎（POST /sites/webservers/:name/uninstall）。
// 仍有站点托管在该引擎时拒绝（提示先删除/迁移）；包管理器逐包 purge +
// 清理面板软件源与站点 conf，不动网站根目录。耗时较长，超时 10 分钟。
func (m *Module) engineUninstall(c *gin.Context) {
	e, err := websrv.Resolve(c.Param("name"))
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	script, ok := uninstallScriptFor(e.Name)
	if !ok {
		core.Err(c, 404, "未知的 Web 服务器引擎: "+e.Name)
		return
	}
	if !e.Installed() {
		core.Err(c, 400, e.Label+" 未安装")
		return
	}
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	var bound int64
	m.db.Model(&Site{}).Where("web_server = ?", e.Name).Count(&bound)
	if bound > 0 {
		core.Err(c, 400, fmt.Sprintf("仍有 %d 个站点托管在 %s：请先删除这些站点，或把站点迁移到其他引擎后再卸载", bound, e.Label))
		return
	}
	out, code, err := execx.RunShell("website:uninstall", 10*time.Minute, script)
	if err != nil {
		core.Err(c, 500, fmt.Sprintf("卸载失败(exit %d): %s", code, out))
		return
	}
	slog.Info("Web 服务器已卸载", "engine", e.Name, "by", c.GetString("user"))
	core.OK(c, nil)
}

func (m *Module) list(c *gin.Context) {
	var sites []Site
	if err := m.db.Where("system = ?", false).Order("id").Find(&sites).Error; err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	items := make([]gin.H, 0, len(sites))
	for _, s := range sites {
		_, err := os.Stat(confPath(&s, true))
		items = append(items, gin.H{
			"site": s, "conf_exists": err == nil,
		})
	}
	core.OK(c, items)
}

func (m *Module) validate(s *Site) error {
	if !nameRe.MatchString(s.Name) {
		return fmt.Errorf("站点标识非法（小写字母/数字/点/短横线，2-64 位）")
	}
	if !validEngineName(s.WebServer) {
		return fmt.Errorf("不支持的 Web 服务器引擎: %s", s.WebServer)
	}
	if s.RealIPHeader != "" && engineOf(s).Family != websrv.FamilyNginx {
		return fmt.Errorf("CDN 真实 IP 透传暂不支持 %s 站点（仅 nginx/openresty）", engineOf(s).Label)
	}
	switch s.Type {
	case "static", "php":
		if s.Root == "" || !filepath.IsAbs(s.Root) {
			return fmt.Errorf("站点根目录必须为绝对路径")
		}
	case "proxy":
		if s.Upstream == "" {
			return fmt.Errorf("反代目标不能为空")
		}
		if !strings.HasPrefix(s.Upstream, "http://") && !strings.HasPrefix(s.Upstream, "https://") &&
			!strings.HasPrefix(s.Upstream, "unix:") {
			return fmt.Errorf("反代目标需以 http:// https:// 或 unix: 开头")
		}
	default:
		return fmt.Errorf("不支持的站点类型: %s", s.Type)
	}
	if len(splitDomains(s.Domains)) == 0 {
		return fmt.Errorf("至少填写一个域名")
	}
	if (s.SSLCert == "") != (s.SSLKey == "") {
		return fmt.Errorf("证书与私钥需同时提供")
	}
	switch s.AccessMode {
	case "", "direct", "cdn", "none":
	default:
		return fmt.Errorf("接入方式非法")
	}
	// 客户端真实 IP（CDN 透传）配置校验（/sites/:id/realip 独立端点也走这里）
	if s.RealIPHeader != "" {
		if !headerNameRe.MatchString(s.RealIPHeader) {
			return fmt.Errorf("真实 IP 请求头名称非法（字母开头，仅字母/数字/中划线/下划线）")
		}
		for _, from := range splitDomains(s.RealIPFrom) {
			if !validIPField(from) {
				return fmt.Errorf("信任网段非法: %s（应为 IP 或 CIDR，如 173.245.48.0/20）", from)
			}
		}
	}
	return nil
}

func (m *Module) create(c *gin.Context) {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	var s Site
	if err := c.ShouldBindJSON(&s); err != nil {
		core.BindErr(c, err)
		return
	}
	s.ID = 0
	s.Enabled = true
	if s.Name == "panel-proxy" {
		s.System = true
		s.WebServer = websrv.Nginx // 面板 TLS 反代锚定 nginx
	}
	if s.WebServer == "" {
		s.WebServer = pickDefaultEngine()
	}
	// 根目录留空：新建的静态/PHP 站按站点标识自动生成默认目录（如 /www/wwwroot/new-site）
	if s.Root == "" && (s.Type == "static" || s.Type == "php") && s.Name != "" {
		s.Root = siteRootBase + "/" + s.Name
	}
	if err := m.validate(&s); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	// 新建站点根目录统一锚定 /www/wwwroot 下（导入站点与编辑不受限），并自动创建目录
	if s.Type == "static" || s.Type == "php" {
		root := filepath.Clean(s.Root)
		if !strings.HasPrefix(root, siteRootBase+"/") || len(root) <= len(siteRootBase)+1 {
			core.Err(c, 400, "网站根目录需位于 "+siteRootBase+" 下（如 /www/wwwroot/站点标识）")
			return
		}
		_ = os.MkdirAll(root, 0o755) // 尽力而为：目录建好 nginx 才能直接服务
		// 占位符页面（index.html/404.html）：开箱可访问，部署正式内容时删除/替换即可；
		// 用户在「默认页面模板」配置了自定义模板时优先使用，空 = 内置默认
		writePlaceholder(filepath.Join(root, "index.html"), m.tplFor(core.KSiteTplIndexHTML, placeholderIndex))
		writePlaceholder(filepath.Join(root, "404.html"), m.tplFor(core.KSiteTpl404HTML, placeholder404))
	}
	if err := m.saveSite(&s, true); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	// 站点启用 80/443 对外服务：放行防火墙（未装防火墙时静默跳过）
	openWebPorts()
	// 自动解析：仅旧调用方（未声明接入模式）保留建站后异步解析；
	// Web 流程声明了 access_mode，由前端建站完成后调 /dns/resolve-site 同步解析并反馈结果
	if s.DnsAccountID > 0 && s.AccessMode == "" {
		dnsm.ResolveForSiteAsync(m.db, s.DnsAccountID, s.Name, splitDomains(s.Domains))
	}
	core.OK(c, s)
}

// openWebPorts 放行 80/443（ufw/firewalld），失败仅记录日志。
func openWebPorts() {
	if _, _, err := execx.Run("website", 30*time.Second, "ufw", "allow", "80/tcp"); err == nil {
		_, _, _ = execx.Run("website", 30*time.Second, "ufw", "allow", "443/tcp")
		return
	}
	if _, _, err := execx.Run("website", 5*time.Second, "firewall-cmd", "--version"); err == nil {
		_, _, _ = execx.RunShell("website", 30*time.Second, "firewall-cmd --permanent --add-service=http --permanent --add-service=https && firewall-cmd --reload")
	}
}

func (m *Module) update(c *gin.Context) {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	id, _ := strconv.Atoi(c.Param("id"))
	var s Site
	if err := m.db.First(&s, id).Error; err != nil {
		core.Err(c, 404, "站点不存在")
		return
	}
	var req Site
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	// Name/Enabled/System/CreatedAt 使用锁内读取的旧值，编辑不能改变启停状态。
	s.Type, s.Root, s.PHPSocket = req.Type, req.Root, req.PHPSocket
	s.Upstream, s.Locations, s.Domains = req.Upstream, req.Locations, req.Domains
	s.SSLCert, s.SSLKey, s.ForceHTTPS = req.SSLCert, req.SSLKey, req.ForceHTTPS
	s.DnsAccountID = req.DnsAccountID
	s.AccessMode = req.AccessMode
	if err := m.validate(&s); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	if err := m.saveSite(&s, false); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	// 域名变更时自动解析（仅旧调用方；Web 流程声明 access_mode 由同步接入接管）
	if s.DnsAccountID > 0 && s.AccessMode == "" {
		dnsm.ResolveForSiteAsync(m.db, s.DnsAccountID, s.Name, splitDomains(s.Domains))
	}
	core.OK(c, s)
}

func (m *Module) remove(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var s Site
	// CLOUD-10：Nginx 生命周期锁只覆盖本地必要变更（查站/删库/配置/reload）；
	// 云端清理（CDN/DNS 慢外呼）与网站文件删除移到锁外执行，不阻塞其他站点更新。
	nginxLifecycleMu.Lock()
	var sErr error
	var notFound bool
	if err := m.db.First(&s, id).Error; err != nil {
		notFound = true
	} else {
		sErr = m.applySiteConfig(&s, nil, func(tx *gorm.DB) error { return tx.Delete(&s).Error })
	}
	nginxLifecycleMu.Unlock()
	if notFound {
		core.Err(c, 404, "站点不存在")
		return
	}
	if sErr != nil {
		core.Err(c, 500, sErr.Error())
		return
	}
	// files=1：同时删除网站文件。仅限锚定目录 /www/wwwroot 下的根目录（导入站点等
	// 任意路径一律不动，防误删）；删除失败不阻断站点移除，原因随响应带回。
	var warn string
	if c.Query("files") == "1" && (s.Type == "static" || s.Type == "php") && s.Root != "" {
		root := filepath.Clean(s.Root)
		if strings.HasPrefix(root, siteRootBase+"/") && len(root) > len(siteRootBase)+1 {
			if err := os.RemoveAll(root); err != nil {
				warn = "网站文件删除失败: " + err.Error()
			}
		} else {
			warn = "根目录不在 " + siteRootBase + " 下，未删除网站文件"
		}
	}
	// 删除链路（尽力而为，不阻断站点移除）：恒枢云 CDN 站点 + 接入解析记录。
	// CLOUD-10：DNS 清理结果不再丢弃，随响应带回（失败项可见，非全部成功）。
	_, cdnErrs := cdn.DestroyForSite(m.db, s.ID)
	dnsItems := dnsm.RemoveForSite(m.db, s.DnsAccountID, s.Name, splitDomains(s.Domains))
	var dnsErrs []string
	for _, item := range dnsItems {
		if item.Status != "success" && item.Status != "skipped" {
			dnsErrs = append(dnsErrs, item.Domain+": "+item.Status)
		}
	}
	core.OK(c, gin.H{"warn": warn, "cdn_errors": cdnErrs, "dns_errors": dnsErrs})
}

func (m *Module) toggle(c *gin.Context) {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	id, _ := strconv.Atoi(c.Param("id"))
	var s Site
	if err := m.db.First(&s, id).Error; err != nil {
		core.Err(c, 404, "站点不存在")
		return
	}
	s.Enabled = !s.Enabled
	if err := m.saveSite(&s, false); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, gin.H{"enabled": s.Enabled})
}

// panelProxySite 返回面板反代站点（system 站点，不在网站页显示）。
func (m *Module) panelProxySite(c *gin.Context) {
	var s Site
	if err := m.db.Where("system = ? AND name = ?", true, "panel-proxy").First(&s).Error; err != nil {
		core.OK(c, nil)
		return
	}
	_, confErr := os.Stat(confPath(&s, true))
	core.OK(c, gin.H{"site": s, "conf_exists": confErr == nil})
}

// panelProxyToggle 启用/停用面板反代（设置页开关）。
func (m *Module) panelProxyToggle(c *gin.Context) {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	var s Site
	if err := m.db.Where("system = ? AND name = ?", true, "panel-proxy").First(&s).Error; err != nil {
		core.Err(c, 404, "面板反代站点不存在")
		return
	}
	s.Enabled = !s.Enabled
	if err := m.saveSite(&s, false); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	if s.Enabled {
		openWebPorts()
	}
	core.OK(c, gin.H{"enabled": s.Enabled})
}

// nginxLogDir Nginx 站点日志目录（测试注入临时目录；包级变量仅测试改写，运行期只读）。
var nginxLogDir = "/var/log/nginx"

// acmeChallengeRootDir ACME HTTP-01 挑战文件根目录（website.New 锚定真实数据
// 目录；默认值仅兜底测试直调生成器——断言子串 acme-challenge 即可）。
var acmeChallengeRootDir = websrv.ACMEChallengeDirName

// siteLogFilePath 站点日志文件路径（nginx 形态，测试注入 nginxLogDir 后断言用）。
// 站点名经 validate 的 nameRe 白名单校验（小写字母/数字/点/短横线），无路径穿越风险。
func siteLogFilePath(name, kind string) string {
	return filepath.Join(nginxLogDir, fmt.Sprintf("clupanel_%s.%s.log", name, kind))
}

func (m *Module) siteLog(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var s Site
	if err := m.db.First(&s, id).Error; err != nil {
		core.Err(c, 404, "站点不存在")
		return
	}
	n, _ := strconv.Atoi(c.DefaultQuery("lines", "100"))
	if n < 1 || n > 1000 {
		n = 100
	}
	kind := c.DefaultQuery("type", "access")
	if kind != "access" && kind != "error" {
		kind = "access"
	}
	path := siteLogPathFor(&s, kind)
	out, err := tailFile(path, n)
	if err != nil {
		core.Err(c, 404, "日志文件不存在或不可读: "+path)
		return
	}
	core.OK(c, gin.H{"path": path, "content": out})
}

// siteLogDownload 站点日志导出下载（GET /sites/:id/log/download?type=access|error）。
// FileAttachment 流式传输整个日志文件，日志再大也不占内存；文件名与实际日志文件一致。
func (m *Module) siteLogDownload(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var s Site
	if err := m.db.First(&s, id).Error; err != nil {
		core.Err(c, 404, "站点不存在")
		return
	}
	kind := c.DefaultQuery("type", "access")
	if kind != "access" && kind != "error" {
		kind = "access" // 与 siteLog 同口径：非法类型回退访问日志
	}
	path := siteLogPathFor(&s, kind)
	name := fmt.Sprintf("clupanel_%s.%s.log", s.Name, kind)
	if _, err := os.Stat(path); err != nil {
		core.Err(c, 404, "日志文件不存在或不可读: "+path)
		return
	}
	slog.Info("站点日志导出", "site", s.Name, "kind", kind, "by", c.GetString("user"))
	c.FileAttachment(path, name)
}

// writePlaceholder 写入占位符文件；目标已存在（用户内容或上次占位）一律跳过，绝不覆盖。
func writePlaceholder(path, content string) {
	if _, err := os.Stat(path); err == nil {
		return
	}
	_ = os.WriteFile(path, []byte(content), 0o644)
}

// ---- 默认页面模板：新建站点占位页可自定义，空 = 内置默认 ----

// maxTplSize 单份模板大小上限（存 Setting KV，防止超大文本拖垮配置读写）。
const maxTplSize = 256 << 10

// tplFor 返回新建站点占位页模板：自定义内容（TrimSpace 非空）优先，否则内置默认。
func (m *Module) tplFor(key, fallback string) string {
	if v := core.GetSetting(m.db, key); strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

// placeholderGet 回读自定义模板原文（前端编辑用；空串 = 当前用内置默认）。
func (m *Module) placeholderGet(c *gin.Context) {
	core.OK(c, gin.H{
		"index_html":    core.GetSetting(m.db, core.KSiteTplIndexHTML),
		"notfound_html": core.GetSetting(m.db, core.KSiteTpl404HTML),
	})
}

// placeholderSet 保存自定义模板（两份可分别设置，空串 = 恢复内置默认）。
func (m *Module) placeholderSet(c *gin.Context) {
	var req struct {
		IndexHTML    string `json:"index_html"`
		NotfoundHTML string `json:"notfound_html"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	for name, content := range map[string]string{"index.html": req.IndexHTML, "404.html": req.NotfoundHTML} {
		if len(content) > maxTplSize {
			core.Err(c, 400, fmt.Sprintf("%s 模板过大（上限 %dKB）", name, maxTplSize>>10))
			return
		}
	}
	if err := core.SetSetting(m.db, core.KSiteTplIndexHTML, req.IndexHTML); err != nil {
		core.Err(c, 500, "保存模板失败: "+err.Error())
		return
	}
	if err := core.SetSetting(m.db, core.KSiteTpl404HTML, req.NotfoundHTML); err != nil {
		core.Err(c, 500, "保存模板失败: "+err.Error())
		return
	}
	slog.Info("新建站点默认页面模板已更新", "by", c.GetString("user"),
		"index_custom", strings.TrimSpace(req.IndexHTML) != "", "404_custom", strings.TrimSpace(req.NotfoundHTML) != "")
	core.OK(c, gin.H{"ok": true})
}

// tailFile Go 原生读文件末尾（替代 fork tail 子进程，日志弹窗秒开）：
// 最多回读 1MB，返回最后 n 行；文件更大时丢弃可能被截断的首行并标注。
func tailFile(path string, n int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	const maxRead = int64(1 << 20)
	read := st.Size()
	if read > maxRead {
		read = maxRead
	}
	text := ""
	if read > 0 {
		buf := make([]byte, read)
		if _, err := f.ReadAt(buf, st.Size()-read); err != nil && err != io.EOF {
			return "", err
		}
		text = strings.TrimRight(string(buf), "\n")
	}
	if text == "" {
		return "", nil
	}
	lines := strings.Split(text, "\n")
	truncated := int64(read) < st.Size()
	if truncated {
		if len(lines) > 1 {
			lines = lines[1:] // 首行多半被截断，丢弃
		} else {
			lines = []string{"…"}
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := strings.Join(lines, "\n")
	if truncated {
		out = "…（日志较大，仅显示末尾部分）\n" + out
	}
	return out, nil
}
