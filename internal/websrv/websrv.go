// Package websrv Web 服务器引擎抽象层（nginx / openresty / tengine / caddy / apache）。
// 服务探测、启停、配置校验与重载的统一入口；站点配置文件的目录与扩展名
// 约定也定义在此，网站模块按引擎分发配置生成。
// 生命周期全局锁与原 nginxcoord 同源：所有引擎共享一把锁，站点编辑、
// 证书发布、日志格式升级等跨模块操作串行执行。
package websrv

import (
	"fmt"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cnb.cool/hanyuxin/panel/internal/execx"
)

// 引擎规范名（Site.WebServer 取值）。
const (
	Nginx     = "nginx"
	OpenResty = "openresty"
	Tengine   = "tengine"
	Caddy     = "caddy"
	Apache    = "apache"
)

// ACME HTTP-01 直通的跨模块布局约定（cert 签发侧写挑战文件 / website 保障
// 引擎 catch-all 配置，两侧共用同一目录与文件名，改动即断链）：
//   - 挑战文件：panel dataDir/<ACMEChallengeDirName>/.well-known/acme-challenge/<token>
//     （统一 root 布局：nginx root 指令 / Caddy file_server / Apache DocumentRoot
//     都按「root + 完整 URI」取文件，无需各自 alias/strip）；
//   - 直通配置：<SiteConfDir>/<ACMEConfName><SiteConfExt>，catch-all 监听 80。
const (
	ACMEChallengeDirName = "acme-challenge"
	ACMEConfName         = "clupanel-acme"
)

// ACMEConfPath 引擎 ACME HTTP-01 直通配置文件路径（站点 conf 目录内）。
func (e Engine) ACMEConfPath() string {
	return filepath.Join(e.SiteConfDir, ACMEConfName+e.SiteConfExt)
}

// 语法/日志格式族：nginx 家族共用一套配置模板与 combined 日志；
// caddy 用 Caddyfile 与 JSON 日志；apache 用 vhost 与 combined 日志。
const (
	FamilyNginx  = "nginx"
	FamilyCaddy  = "caddy"
	FamilyApache = "apache"
)

// Engine 解析后的引擎描述。元数据按发行版运行时探测（apache2 vs httpd、
// openresty 前缀路径），未安装时 Binary 为空但目录约定仍然可用。
type Engine struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Unit        string   `json:"unit"`
	Family      string   `json:"family"`
	Binary      string   `json:"-"`           // 探测命中的主二进制（未安装为空）
	SiteConfDir string   `json:"conf_dir"`    // 站点配置目录
	SiteConfExt string   `json:"conf_ext"`    // ".conf" | ".caddy"
	LogDir      string   `json:"log_dir"`     // 站点访问日志目录
	EditorDirs  []string `json:"editor_dirs"` // 配置编辑器允许的目录
}

// spec 引擎静态元数据：按命中的二进制解析出具体路径与命令。
type spec struct {
	name, label string
	family      string
	binaries    []string // 探测候选（按序取第一个 LookPath 命中）
	resolve     func(bin string) (unit, siteConfDir, ext, logDir string, editorDirs []string)
}

var specs = []spec{
	{
		name: Nginx, label: "Nginx", family: FamilyNginx,
		binaries: []string{"nginx"},
		resolve: func(bin string) (string, string, string, string, []string) {
			return "nginx", "/etc/nginx/conf.d", ".conf", "/var/log/nginx",
				[]string{"/etc/nginx/conf.d", "/etc/nginx/sites-enabled"}
		},
	},
	{
		name: OpenResty, label: "OpenResty", family: FamilyNginx,
		// 官方包：openresty 命令 / 固定前缀两条探测路径都覆盖
		binaries: []string{"openresty", "/usr/local/openresty/bin/openresty", "/usr/local/openresty/nginx/sbin/nginx"},
		resolve: func(bin string) (string, string, string, string, []string) {
			prefix := openRestyPrefix(bin)
			conf := prefix + "/nginx/conf"
			return "openresty", conf + "/conf.d", ".conf", "/var/log/openresty",
				[]string{conf, conf + "/conf.d"}
		},
	},
	{
		name: Tengine, label: "Tengine", family: FamilyNginx,
		// 阿里系 nginx 分支：无发行版仓库，面板源码编译安装到固定前缀
		//（二进制名 nginx 但不在 PATH，不会与系统 nginx 探测撞车）
		binaries: []string{"/usr/local/tengine/sbin/nginx"},
		resolve: func(bin string) (string, string, string, string, []string) {
			return "tengine", "/usr/local/tengine/conf/conf.d", ".conf", "/var/log/tengine",
				[]string{"/usr/local/tengine/conf", "/usr/local/tengine/conf/conf.d"}
		},
	},
	{
		name: Caddy, label: "Caddy", family: FamilyCaddy,
		binaries: []string{"caddy", "/usr/bin/caddy"},
		resolve: func(bin string) (string, string, string, string, []string) {
			return "caddy", "/etc/caddy/conf.d", ".caddy", "/var/log/caddy",
				[]string{"/etc/caddy", "/etc/caddy/conf.d"}
		},
	},
	{
		name: Apache, label: "Apache", family: FamilyApache,
		// Debian/Ubuntu 是 apache2 家族，RHEL/CentOS 系是 httpd
		binaries: []string{"apache2ctl", "/usr/sbin/apache2ctl", "httpd", "/usr/sbin/httpd"},
		resolve: func(bin string) (string, string, string, string, []string) {
			if strings.HasSuffix(bin, "apache2ctl") || strings.Contains(bin, "apache2") {
				return "apache2", "/etc/apache2/conf-enabled", ".conf", "/var/log/apache2",
					[]string{"/etc/apache2/conf-enabled", "/etc/apache2/sites-enabled", "/etc/apache2"}
			}
			return "httpd", "/etc/httpd/conf.d", ".conf", "/var/log/httpd",
				[]string{"/etc/httpd/conf.d", "/etc/httpd/conf"}
		},
	},
}

// openRestyPrefix 从探测命中的二进制路径推断 OpenResty 安装前缀。
func openRestyPrefix(bin string) string {
	for _, marker := range []string{"/openresty/nginx/sbin/", "/openresty/bin/"} {
		if i := strings.Index(bin, marker); i >= 0 {
			return bin[:i+len("/openresty")]
		}
	}
	return "/usr/local/openresty"
}

// lookup 按候选顺序探测二进制。
func lookup(candidates []string) string {
	for _, bin := range candidates {
		if !strings.ContainsRune(bin, '/') {
			if path, err := exec.LookPath(bin); err == nil {
				return path
			}
			continue
		}
		if _, err := exec.LookPath(bin); err == nil {
			return bin
		}
	}
	return ""
}

// Names 全部引擎规范名（固定顺序：nginx, openresty, tengine, caddy, apache）。
func Names() []string {
	out := make([]string, 0, len(specs))
	for _, s := range specs {
		out = append(out, s.name)
	}
	return out
}

// Resolve 解析引擎描述；name 未知时报错（不依赖安装状态）。
func Resolve(name string) (Engine, error) {
	for _, s := range specs {
		if s.name != name {
			continue
		}
		bin := lookup(s.binaries)
		unit, confDir, ext, logDir, editorDirs := s.resolve(bin)
		return Engine{
			Name: s.name, Label: s.label, Unit: unit, Family: s.family,
			Binary: bin, SiteConfDir: confDir, SiteConfExt: ext,
			LogDir: logDir, EditorDirs: editorDirs,
		}, nil
	}
	return Engine{}, fmt.Errorf("未知的 Web 服务器引擎: %s", name)
}

// List 全部引擎的解析结果（状态页展示口径）。
func List() []Engine {
	out := make([]Engine, 0, len(specs))
	for _, s := range specs {
		e, err := Resolve(s.name)
		if err == nil {
			out = append(out, e)
		}
	}
	return out
}

// DefaultName 默认引擎：nginx（历史行为与面板自建反代站点都锚定它）。
func DefaultName() string { return Nginx }

// ---- 探测 ----

// Installed 二进制是否可用。
func (e Engine) Installed() bool {
	return e.Binary != ""
}

// Version 引擎版本号（未安装返回空串）。
func (e Engine) Version() string {
	if !e.Installed() {
		return ""
	}
	out, _, err := execx.Run("websrv", 15*time.Second, e.Binary, "-v")
	if err != nil {
		// apache2ctl 不支持 -v（configtest 形态），httpd 支持；caddy 用 version
		if e.Family == FamilyCaddy {
			out, _, err = execx.Run("websrv", 15*time.Second, e.Binary, "version")
		} else if e.Family == FamilyApache {
			out, _, err = execx.Run("websrv", 15*time.Second, e.Binary, "-V")
		}
		if err != nil {
			return ""
		}
	}
	line := strings.TrimSpace(strings.SplitN(strings.TrimSpace(out), "\n", 2)[0])
	return line
}

// Active systemd 探测服务是否运行。返回 (running, known)：
// known=false 表示 systemctl 不可用（容器/非 systemd），状态未知。
func (e Engine) Active() (running, known bool) {
	_, code, err := execx.Run("websrv", 10*time.Second, "systemctl", "is-active", e.Unit)
	if err != nil && code == 0 {
		return false, false
	}
	return code == 0, true
}

// ---- 服务控制 ----

// Action systemctl 服务操作：start | stop | restart。
func (e Engine) Action(action string) (string, error) {
	out, code, err := execx.Run("websrv", 60*time.Second, "systemctl", action, e.Unit)
	if err != nil || code != 0 {
		return out, fmt.Errorf("%s %s 失败(exit %d): %s", e.Unit, action, code, strings.TrimSpace(out))
	}
	return "", nil
}

// ResetFailed 清除 systemd 的 failed 状态（failed → inactive，纯簿记复位，
// 不触碰进程）。引擎刻意保持停止（如端口由其他受管引擎提供服务）时清掉
// 历史失败标记，避免 failed 陈旧态长期挂在服务列表里。
func (e Engine) ResetFailed() error {
	_, code, err := execx.Run("websrv", 10*time.Second, "systemctl", "reset-failed", e.Unit)
	if err != nil || code != 0 {
		return fmt.Errorf("%s reset-failed 失败(exit %d)", e.Unit, code)
	}
	return nil
}

// CheckConfig 校验全量配置（nginx -t / caddy validate / apache configtest）。
func (e Engine) CheckConfig() (string, error) {
	var bin string
	var args []string
	switch e.Family {
	case FamilyNginx:
		bin, args = e.Binary, []string{"-t"}
	case FamilyCaddy:
		bin, args = e.Binary, []string{"validate", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"}
	default: // apache：Debian 用 apache2ctl configtest（自动 source envvars），RHEL 用 httpd -t
		if strings.Contains(e.Binary, "apache2") {
			bin, args = e.Binary, []string{"configtest"}
		} else {
			bin, args = e.Binary, []string{"-t"}
		}
	}
	out, code, err := execx.Run("websrv", 30*time.Second, bin, args...)
	if err != nil || code != 0 {
		return out, fmt.Errorf("配置校验失败(exit %d): %s", code, strings.TrimSpace(out))
	}
	return "", nil
}

// ReloadSignal 只发重载信号，不做前置探测（调用方负责探测运行态）。
func (e Engine) ReloadSignal() (string, error) {
	var bin string
	var args []string
	switch e.Family {
	case FamilyNginx:
		bin, args = e.Binary, []string{"-s", "reload"}
	case FamilyCaddy:
		// 走 admin API，与 systemd 无关，服务在运行即生效
		bin, args = e.Binary, []string{"reload", "--config", "/etc/caddy/Caddyfile", "--adapter", "caddyfile"}
	default:
		bin, args = "systemctl", []string{"reload", e.Unit}
	}
	out, code, err := execx.Run("websrv", 30*time.Second, bin, args...)
	if err != nil || code != 0 {
		return out, fmt.Errorf("reload 失败(exit %d): %s", code, strings.TrimSpace(out))
	}
	return "", nil
}

// Reload 校验并平滑重载（原 nginxcoord.Reload 语义）：服务明确未运行时
// 不执行（返回明确错误）；校验失败不 reload，旧配置继续服务；未安装或
// 状态未知时按原行为执行。自取生命周期锁——已持锁的调用方不得调用。
func (e Engine) Reload() (string, error) {
	lifecycleMu.Lock()
	defer lifecycleMu.Unlock()
	if !e.Installed() {
		return "", fmt.Errorf("%s 未安装", e.Label)
	}
	if running, known := e.Active(); known && !running {
		return "", fmt.Errorf("%s 未运行，跳过 reload（配置在启动后生效）", e.Label)
	}
	if out, err := e.CheckConfig(); err != nil {
		return out, fmt.Errorf("%s", err.Error())
	}
	return e.ReloadSignal()
}

// ---- 生命周期全局锁（跨引擎共享） ----

// lifecycleMu 全局唯一的 Web 服务器生命周期锁：站点编辑、证书发布、日志
// 格式升级等跨模块操作串行执行，避免校验窗口撞上 reload。所有引擎共用
// 一把锁（配置编辑是低频操作，单锁简单且足够）。
var lifecycleMu sync.Mutex

// LifecycleMu 返回共享生命周期锁。调用方持锁执行"读状态→改配置→reload"
// 的完整链路；Engine.Reload 会自取锁，持锁方不得调用。
func LifecycleMu() *sync.Mutex { return &lifecycleMu }

// ---- 跨引擎端口协调 ----

// ActiveOthers 返回当前正在运行的其他引擎名列表（80/443 端口占用冲突判定）。
// 状态未知的引擎不计入（非 systemd 环境无法判定，维持可操作）。
func ActiveOthers(self string) []string {
	var active []string
	for _, name := range Names() {
		if name == self {
			continue
		}
		e, err := Resolve(name)
		if err != nil || !e.Installed() {
			continue
		}
		if running, known := e.Active(); known && running {
			active = append(active, name)
		}
	}
	return active
}

// StopOthers 停止其他运行中的引擎（引擎切换用）。返回已停止的引擎名。
func StopOthers(self string) []string {
	var stopped []string
	for _, name := range ActiveOthers(self) {
		e, err := Resolve(name)
		if err != nil {
			continue
		}
		if _, err := e.Action("stop"); err != nil {
			slog.Warn("切换引擎时停止其他引擎失败", "engine", name, "err", err)
			continue
		}
		stopped = append(stopped, name)
	}
	return stopped
}
