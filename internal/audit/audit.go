// Package audit 操作审计：写操作留痕（操作人/中文操作说明/脱敏请求体/来源/状态）。
// 存储为按天分文件的 JSONL（data/audit/audit-YYYY-MM-DD.log），不写数据库；
// 仅保留 7 天，写入时自动清理过期文件；查询 API 直接读文件（供 APP 审计页与导出）。
package audit

import (

	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/ipinfo"
)

const (
	maxBodyCapture  = 8 << 10 // 8KB
	auditRetention  = 7 * 24 * time.Hour
	terminalLogTTL  = 180 * 24 * time.Hour // 终端会话日志（DB）保留期不变
	auditDateLayout = "2006-01-02"
)

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

var sensitiveKeys = regexp.MustCompile(`(?i)(pass(word|wd|phrase)|pwd|secret|token|bind[_ -]?key|api[_ -]?key|private[_ -]?key|auth|credential)`)

// 路由级零秘密策略（SEC-01）：正文携带密码/旧密码但键名（old/new）不命中通用敏感键
// 规则的路由，直接不记录请求正文——只保留操作者、动作、状态与耗时元信息。
// 历史记录读取时经过同一净化，旧日志中已落盘的秘密不会再展示。
var secretFreeRoutes = map[string]bool{
	"/api/setting/password": true, // 改密：old/new 为新旧密码，任何分支（成功/失败）都不落盘
}

// 认证端点默认不记录任何自由字段；登录仅保留已知的非秘密标识。
// 不对认证秘密生成摘要，历史记录也在读取时经过同一白名单。
func sanitizeRequestBody(path string, raw []byte) string {
	if secretFreeRoutes[path] {
		return "{}"
	}
	if path == "/api/auth" || strings.HasPrefix(path, "/api/auth/") {
		out := map[string]any{}
		var fields map[string]any
		if len(raw) <= maxBodyCapture && json.Unmarshal(raw, &fields) == nil && path == "/api/auth/login" {
			if username, ok := fields["username"].(string); ok {
				out["username"] = truncate(username, 64)
			}
		}
		b, _ := json.Marshal(out)
		return string(b)
	}
	return sanitizeBody(raw)
}

// 回放已采样前缀后继续读取原流；Close 必须传给原始 Body。
type sampledBody struct {
	io.Reader
	io.Closer
}

// maskValue 递归脱敏：命中敏感键的值打码，数组与嵌套对象继续下探，
// 确保 SSH 私钥（private_key/passphrase 等嵌套字段）不会以明文落盘。
func maskValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, vv := range t {
			if sensitiveKeys.MatchString(k) {
				t[k] = "******"
			} else {
				t[k] = maskValue(vv)
			}
		}
		return t
	case []any:
		for i, vv := range t {
			t[i] = maskValue(vv)
		}
		return t
	default:
		return v
	}
}

// sanitizeBody 脱敏请求体：密码/密钥字段（含嵌套）打码，超长截断。
// 非 JSON 或超过 8KB 的请求体不落原文，只记录长度与 SHA-256 摘要前 16 位。
func sanitizeBody(raw []byte) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil && len(raw) <= maxBodyCapture {
		masked := make(map[string]any, len(m))
		for k, v := range m {
			if sensitiveKeys.MatchString(k) {
				masked[k] = "******"
			} else {
				masked[k] = maskValue(v)
			}
		}
		if b, err := json.Marshal(masked); err == nil {
			return truncate(string(b), maxBodyCapture)
		}
	}
	sum := sha256.Sum256(raw)
	return fmt.Sprintf("<body 未落盘: %d 字节, sha256:%x>", len(raw), sum[:8])
}

// ---- 中文操作描述 ----

var opRules = []struct {
	re   *regexp.Regexp
	desc string
}{
	{regexp.MustCompile(`^POST /api/auth/login$`), "用户登录"},
	{regexp.MustCompile(`^POST /api/auth/bind/generate$`), "生成 APP 绑定密钥"},
	{regexp.MustCompile(`^POST /api/auth/bind/unbind$`), "解绑 APP 设备"},
	{regexp.MustCompile(`^POST /api/auth/bind/login$`), "APP 密钥绑定登录"},
	{regexp.MustCompile(`^POST /api/auth/windows-bind/generate$`), "生成 Windows 绑定密钥"},
	{regexp.MustCompile(`^POST /api/auth/windows-bind/unbind$`), "解绑 Windows 客户端"},
	{regexp.MustCompile(`^POST /api/auth/windows-bind/login$`), "Windows 密钥绑定登录"},
	{regexp.MustCompile(`^POST /api/auth/oauth/bind$`), "OAuth 第三方账号绑定登录"},
	{regexp.MustCompile(`^POST /api/auth/oauth/unbind/[^/]+$`), "解绑 OAuth 第三方账号"},
	{regexp.MustCompile(`^PUT /api/auth/oauth/config$`), "修改第三方登录（OAuth）配置"},
	{regexp.MustCompile(`^POST /api/auth/logout$`), "退出登录"},
	{regexp.MustCompile(`^POST /api/tasks$`), "创建计划任务"},
	{regexp.MustCompile(`^PUT /api/tasks/[^/]+$`), "修改计划任务"},
	{regexp.MustCompile(`^DELETE /api/tasks/[^/]+$`), "删除计划任务"},
	{regexp.MustCompile(`^POST /api/tasks/[^/]+/toggle$`), "启停计划任务"},
	{regexp.MustCompile(`^POST /api/tasks/[^/]+/run$`), "手动执行计划任务"},
	{regexp.MustCompile(`^POST /api/apps$`), "部署应用"},
	{regexp.MustCompile(`^POST /api/apps/docker/install$`), "安装 Docker"},
	{regexp.MustCompile(`^POST /api/apps/docker/mirrors$`), "配置 Docker 镜像源"},
	{regexp.MustCompile(`^PUT /api/apps/docker/credentials$`), "修改容器预设密码"},
	{regexp.MustCompile(`^POST /api/apps/docker/containers/[^/]+/(start|stop|restart)$`), "容器启停/重启"},
	{regexp.MustCompile(`^POST /api/apps/docker/containers/[^/]+/remove$`), "删除容器"},
	{regexp.MustCompile(`^POST /api/apps/docker/images/prune$`), "清理未使用镜像"},
	{regexp.MustCompile(`^POST /api/apps/docker/pull$`), "拉取镜像"},
	{regexp.MustCompile(`^POST /api/apps/docker/login$`), "登录镜像仓库"},
	{regexp.MustCompile(`^POST /api/apps/docker/networks$`), "创建 Docker 网络"},
	{regexp.MustCompile(`^DELETE /api/apps/docker/networks/[^/]+$`), "删除 Docker 网络"},
	{regexp.MustCompile(`^DELETE /api/apps/docker/volumes/[^/]+$`), "删除 Docker 存储卷"},
	{regexp.MustCompile(`^POST /api/apps/docker/compose$`), "保存 Compose 编排"},
	{regexp.MustCompile(`^POST /api/apps/docker/compose-deploy$`), "部署自定义 Compose"},
	{regexp.MustCompile(`^POST /api/apps/sources$`), "添加仓库应用源"},
	{regexp.MustCompile(`^POST /api/apps/[^/]+/start$`), "启动应用"},
	{regexp.MustCompile(`^POST /api/apps/[^/]+/stop$`), "停止应用"},
	{regexp.MustCompile(`^POST /api/apps/[^/]+/restart$`), "重启应用"},
	{regexp.MustCompile(`^POST /api/apps/[^/]+/uninstall$`), "卸载应用"},
	{regexp.MustCompile(`^POST /api/nodes/ssh-install$`), "SSH 接入节点（自动安装 Agent）"},
	{regexp.MustCompile(`^POST /api/mcp/token$`), "生成开放 API Token"},
	{regexp.MustCompile(`^PUT /api/mcp/token$`), "更新开放 API Token 权限"},
	{regexp.MustCompile(`^DELETE /api/mcp/token$`), "禁用开放 API Token"},
	{regexp.MustCompile(`^POST /api/mcp$`), "MCP 工具调用"},
	{regexp.MustCompile(`^POST /api/runtimes/[^/]+/install$`), "安装运行时"},
	{regexp.MustCompile(`^POST /api/runtimes/[^/]+/set-default$`), "设置默认运行时版本"},
	{regexp.MustCompile(`^DELETE /api/runtimes/[^/]+$`), "卸载运行时版本"},
	{regexp.MustCompile(`^POST /api/runtimes/php/composer$`), "设置 Composer 源"},
	{regexp.MustCompile(`^POST /api/runtimes/php/composer/install$`), "安装 Composer"},
	{regexp.MustCompile(`^POST /api/runtimes/php/pecl$`), "设置 PECL 源"},
	{regexp.MustCompile(`^POST /api/runtimes/php/extensions/install$`), "安装 PHP 扩展"},
	{regexp.MustCompile(`^POST /api/runtimes/php/extensions/remove$`), "卸载 PHP 扩展"},
	{regexp.MustCompile(`^POST /api/runtimes/[^/]+/pypi$`), "设置 pypi 源"},
	{regexp.MustCompile(`^POST /api/runtimes/[^/]+/registry$`), "设置 npm registry"},
	{regexp.MustCompile(`^POST /api/sites$`), "创建网站"},
	{regexp.MustCompile(`^PUT /api/sites/[^/]+$`), "修改网站"},
	{regexp.MustCompile(`^DELETE /api/sites/[^/]+$`), "删除网站"},
	{regexp.MustCompile(`^POST /api/sites/[^/]+/toggle$`), "启停网站"},
	{regexp.MustCompile(`^POST /api/sites/nginx/reload$`), "重载 Nginx"},
	{regexp.MustCompile(`^POST /api/sites/nginx/install$`), "安装 Nginx"},
	{regexp.MustCompile(`^POST /api/sites/webservers/[^/]+/action$`), "Web 服务器服务操作"},
	{regexp.MustCompile(`^POST /api/sites/webservers/[^/]+/install$`), "安装 Web 服务器"},
	{regexp.MustCompile(`^POST /api/sites/webservers/[^/]+/uninstall$`), "卸载 Web 服务器"},
	{regexp.MustCompile(`^POST /api/sites/webservers/[^/]+/config/save$`), "保存 Web 服务器配置"},
	{regexp.MustCompile(`^POST /api/sites/import$`), "扫描导入网站"},
	{regexp.MustCompile(`^(POST|DELETE|PUT) /api/dbmgr/`), "数据库管理操作"},
	{regexp.MustCompile(`^POST /api/certs/upload$`), "上传证书"},
	{regexp.MustCompile(`^POST /api/certs/issue$`), "签发证书"},
	{regexp.MustCompile(`^DELETE /api/certs/[^/]+$`), "删除证书"},
	{regexp.MustCompile(`^POST /api/firewall/port$`), "防火墙端口操作"},
	{regexp.MustCompile(`^POST /api/firewall/switch$`), "防火墙开关"},
	{regexp.MustCompile(`^POST /api/proc/kill$`), "结束进程"},
	{regexp.MustCompile(`^POST /api/proc/service$`), "服务管理操作"},
	{regexp.MustCompile(`^POST /api/nodes/[^/]+/exec$`), "节点远程命令"},
	{regexp.MustCompile(`^POST /api/users$`), "创建用户"},
	{regexp.MustCompile(`^PUT /api/users/[^/]+$`), "修改用户"},
	{regexp.MustCompile(`^DELETE /api/users/[^/]+$`), "删除用户"},
	{regexp.MustCompile(`^POST /api/setting/password$`), "修改管理员密码"},
	{regexp.MustCompile(`^PUT /api/auth/session-policy$`), "修改会话自动踢出策略"},
	{regexp.MustCompile(`^POST /api/notify/`), "通知配置"},
	{regexp.MustCompile(`^POST /api/s3/`), "对象存储配置"},
	{regexp.MustCompile(`^POST /api/files/mkdir$`), "创建目录"},
	{regexp.MustCompile(`^POST /api/files/rename$`), "重命名文件"},
	{regexp.MustCompile(`^POST /api/files/move$`), "移动文件"},
	{regexp.MustCompile(`^POST /api/files/delete$`), "删除文件"},
	{regexp.MustCompile(`^POST /api/files/save$`), "保存文件"},
	{regexp.MustCompile(`^POST /api/files/upload$`), "上传文件"},
	{regexp.MustCompile(`^POST /api/files/chmod$`), "修改权限"},
	{regexp.MustCompile(`^POST /api/files/compress$`), "压缩文件"},
	{regexp.MustCompile(`^POST /api/files/decompress$`), "解压文件"},
	{regexp.MustCompile(`^(POST|PUT|DELETE) /api/alerts`), "告警规则操作"},
	{regexp.MustCompile(`^POST /api/runtimes/php/versions`), "PHP 版本操作"},
	{regexp.MustCompile(`^POST /api/scripts/upload`), "上传脚本"},
	{regexp.MustCompile(`^DELETE /api/scripts/`), "删除脚本"},
	{regexp.MustCompile(`^POST /api/vulnscan/run$`), "启动漏洞扫描"},
	{regexp.MustCompile(`^POST /api/vulnscan/findings/[^/]+/ignore$`), "忽略/恢复漏洞条目"},
	{regexp.MustCompile(`^PUT /api/vulnscan/config$`), "修改安全中心配置"},
	{regexp.MustCompile(`^POST /api/vulnscan/(ai|osv)/test$`), "测试安全中心数据源"},
	{regexp.MustCompile(`^POST /api/vulnscan/fix$`), "一键升级漏洞组件"},
}

func describe(method, path string) string {
	key := method + " " + path
	for _, r := range opRules {
		if r.re.MatchString(key) {
			return r.desc
		}
	}
	return method + " " + path
}

// auditEntry 审计记录（JSONL 文件行；字段名与旧 DB 模型保持一致，APP 审计页无感）。
type auditEntry struct {
	ID        int64  `json:"id"`
	Time      string `json:"time"`
	CreatedAt string `json:"created_at"`
	Username  string `json:"username"`
	Role      string `json:"role"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Action    string `json:"action"`
	IP        string `json:"ip"`
	UA        string `json:"ua"`
	Status    int    `json:"status"`
	CostMS    int64  `json:"cost_ms"`
	Body      string `json:"body,omitempty"`
}

// Module 审计模块。
type Module struct {
	db *gorm.DB
	// dataDir 审计目录基准（取配置的数据目录，而非工作目录相对路径——D4）。
	dataDir string
	dataMu  sync.Mutex
	seq     int64 // 当日行序号（id 生成用）
	clean   string
}

func New(db *gorm.DB, dataDir string) *Module { return &Module{db: db, dataDir: dataDir} }

// auditDir 审计文件目录（<dataDir>/audit）。
func (m *Module) auditDir() string {
	d, err := filepath.Abs(filepath.Join(m.dataDir, "audit"))
	if err != nil {
		return filepath.Join(m.dataDir, "audit")
	}
	return d
}

// Start 启动定期清理：审计文件保留 7 天，终端会话日志（DB）保留期不变。
func (m *Module) Start() {
	m.cleanupAuditFiles()
	go func() {
		for {
			time.Sleep(time.Hour)
			m.cleanupAuditFiles()
			cut := time.Now().Add(-terminalLogTTL)
			m.db.Where("created_at < ?", cut).Delete(&core.TerminalLog{})
		}
	}()
}

// cleanupAuditFiles 删除 7 天前的审计日志文件（按文件名日期判定）。
func (m *Module) cleanupAuditFiles() {
	m.dataMu.Lock()
	defer m.dataMu.Unlock()
	cut := time.Now().Add(-auditRetention).Format(auditDateLayout)
	entries, err := os.ReadDir(m.auditDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "audit-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		day := strings.TrimSuffix(strings.TrimPrefix(name, "audit-"), ".log")
		if day < cut {
			_ = os.Remove(filepath.Join(m.auditDir(), name))
			slog.Info("过期审计日志已清理", "file", name)
		}
	}
}

// append 写入一条审计记录（JSONL 追加；每小时首写顺带清理过期文件）。
func (m *Module) append(entry auditEntry) {
	day := time.Now().Format(auditDateLayout)
	m.dataMu.Lock()
	defer m.dataMu.Unlock()
	hour := time.Now().Format(auditDateLayout + "-15")
	if m.clean != hour {
		m.clean = hour
		go m.cleanupAuditFiles()
	}
	m.seq++
	entry.ID = time.Now().UnixNano() + m.seq
	if entry.Time == "" {
		entry.Time = time.Now().Format("2006-01-02 15:04:05")
	}
	if entry.CreatedAt == "" {
		entry.CreatedAt = entry.Time
	}
	if err := os.MkdirAll(m.auditDir(), 0o700); err != nil {
		slog.Warn("审计目录创建失败", "err", err)
		return
	}
	f, err := os.OpenFile(filepath.Join(m.auditDir(), "audit-"+day+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		slog.Warn("审计文件打开失败", "err", err)
		return
	}
	defer f.Close()
	raw, _ := json.Marshal(entry)
	if _, err := f.Write(append(raw, '\n')); err != nil {
		slog.Warn("审计记录写入失败", "err", err)
	}
}

// readAll 倒序读取全部保留期内的审计记录（新文件在前，文件内行倒序）。
func (m *Module) readAll() []auditEntry {
	out := []auditEntry{}
	m.forEach("", "", "", func(e auditEntry) bool {
		out = append(out, e)
		return true
	})
	return out
}

// auditSnapshot 审计文件快照：锁内取列表与大小，锁外按快照读取——
// 追加方在扫描期间不被阻塞（3.1：导出暂停 2 秒期间其他审计仍可写入）。
type auditSnapshot struct {
	day  string
	size int64
}

// snapshotAuditFiles 锁内收集 audit-*.log 与各自大小（文件名日期降序）。
// 当天文件的 size 为锁内时刻的截止位置：锁外追加的新行不进入本次扫描
//（快照语义，与旧锁内全量遍历的可见性差异可忽略）。
func (m *Module) snapshotAuditFiles() []auditSnapshot {
	m.dataMu.Lock()
	defer m.dataMu.Unlock()
	entries, err := os.ReadDir(m.auditDir())
	if err != nil {
		return nil
	}
	files := []auditSnapshot{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "audit-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		day := strings.TrimSuffix(strings.TrimPrefix(name, "audit-"), ".log")
		st, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, auditSnapshot{day: day, size: st.Size()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].day > files[j].day }) // 日期降序
	return files
}

// auditCursor 游标位置：day=audit-<day>.log 的日期；offset=该文件已完整消费
// 的向前边界（字节）。Offset=0 表示该文件已扫完，下次直接从更早的文件继续。
type auditCursor struct {
	Day    string
	Offset int64
}

// reverseScanLines 从 endOffset 向文件头分块倒序产出完整行（不含换行符），
// 处理跨块拼接；超长行（写入方半行/损坏数据）丢弃后继续。fn 返回 false 终止。
// 返回停止位置的下一行起点（游标继续读取的向前边界）与是否自然扫完。
func reverseScanLines(f *os.File, endOffset int64, fn func(line []byte) bool) (int64, bool) {
	const chunkSize = 64 << 10
	maxLine := maxBodyCapture + 4096
	var carry []byte // 未闭合行的前段（文件头方向残余）
	cursor := endOffset
	for cursor > 0 {
		n := int64(chunkSize)
		if cursor < n {
			n = cursor
		}
		cursor -= n
		block := make([]byte, n)
		if _, err := f.ReadAt(block, cursor); err != nil && err != io.EOF {
			return cursor, true // 读取错误：放弃该文件剩余部分
		}
		data := append(block, carry...)
		segs := bytes.Split(data, []byte{'\n'})
		// 段 i 的文件内起始位置：data 与物理区间 [cursor, cursor+len(data)) 一一对应。
		starts := make([]int64, len(segs))
		linePos := cursor
		for i := range segs {
			starts[i] = linePos
			linePos += int64(len(segs[i])) + 1
		}
		for i := len(segs) - 1; i >= 1; i-- {
			line := segs[i]
			if len(line) > 0 && len(line) <= maxLine && !fn(line) {
				// 返回该行末尾：fn 拒收的停止行视为「已产出、未消费」，resume
				// 从 [0, pos) 倒序读取时该行重新出现（分页方多取一条判下一页，
				// 重复的判断条目不入页），更晚的行不再出现——无重复无遗漏。
				return starts[i] + int64(len(line)), false
			}
		}
		carry = segs[0]
		if len(carry) > maxLine {
			carry = nil // 超长残余丢弃（损坏防护，防止内存被无边界行撑大）
		}
	}
	if len(carry) > 0 && len(carry) <= maxLine && !fn(carry) { // 文件第一行
		// 与行停止语义一致：返回该行末尾，resume 时该行重新出现。
		return int64(len(carry)), false
	}
	return 0, true
}

// scanAudit 倒序扫描审计记录：锁内快照、锁外读取。cursor=nil 从头开始；
// 否则从指定位置继续（文件已被轮转清理时从头开始，调用方按 ID 去重兜底）。
// 返回停止时的游标与是否自然扫完。脱敏规则与写入侧共用同一净化入口。
func (m *Module) scanAudit(method, q, u string, cur *auditCursor, fn func(e auditEntry) bool) (auditCursor, bool) {
	files := m.snapshotAuditFiles()
	startIdx, startOffset := 0, int64(-1)
	if cur != nil && cur.Day != "" {
		for i, fs := range files {
			if fs.day == cur.Day {
				startIdx, startOffset = i, cur.Offset
				break
			}
		}
		if startOffset < 0 {
			startIdx, startOffset = 0, -1 // 游标文件已不存在：从头开始
		}
	}
	for i := startIdx; i < len(files); i++ {
		fs := files[i]
		end := fs.size
		if i == startIdx && startOffset >= 0 {
			end = startOffset
		}
		if end <= 0 {
			continue
		}
		f, err := os.Open(filepath.Join(m.auditDir(), "audit-"+fs.day+".log"))
		if err != nil {
			continue // 文件被并发清理：跳过
		}
		pos, finished := reverseScanLines(f, end, func(line []byte) bool {
			var e auditEntry
			if json.Unmarshal(line, &e) != nil {
				return true // 损坏行（含写入半行）跳过
			}
			if e.Body != "" {
				e.Body = sanitizeRequestBody(e.Path, []byte(e.Body))
			}
			if method != "" && e.Method != method {
				return true
			}
			if q != "" && !strings.Contains(e.Path, q) {
				return true
			}
			if u != "" && e.Username != u {
				return true
			}
			return fn(e)
		})
		f.Close()
		if !finished {
			// pos==0 表示停在文件头：Offset=0 的游标在 resume 时自动跳过
			// 该文件从前一天继续。
			return auditCursor{Day: fs.day, Offset: pos}, true
		}
	}
	return auditCursor{}, false
}

// forEach 流式遍历保留期内的审计记录（OBS-01：逐文件扫描、文件内行倒序、
// 过滤后回调；回调返回 false 时提前终止）。3.1 重构：锁内仅取文件快照，
// 分块倒序读取在锁外完成——遍历不再阻塞追加（追加方为请求路径）。
func (m *Module) forEach(method, q, u string, fn func(e auditEntry) bool) {
	_, _ = m.scanAudit(method, q, u, nil, fn)
}

// Register 审计查询 API（挂载于鉴权组；Web 前台已移除展示，接口保留供 APP 审计页与导出使用）。
// 列表、导出和终端命令均含操作明细，只向管理员组开放。
func (m *Module) Register(api gin.IRouter, admin gin.IRouter) {
	admin.GET("/audit/list", m.list)
	admin.GET("/audit/export", m.exportCSV)
	admin.GET("/terminal-logs", m.terminalLogs)
}

// formatAuditCursor 游标序列化为 "day:offset"。
func formatAuditCursor(cur auditCursor) string {
	return cur.Day + ":" + strconv.FormatInt(cur.Offset, 10)
}

func parseAuditCursor(s string) (auditCursor, error) {
	day, off, ok := strings.Cut(s, ":")
	if !ok || day == "" {
		return auditCursor{}, fmt.Errorf("游标格式非法")
	}
	offset, err := strconv.ParseInt(off, 10, 64)
	if err != nil || offset < 0 {
		return auditCursor{}, fmt.Errorf("游标偏移非法")
	}
	return auditCursor{Day: day, Offset: offset}, nil
}

// withIPLocations 页内归属地填充：缓存优先即时返回；未命中 IP 交给并发≤4
// 的后台预热（结果只写缓存，下次刷新生效）——冷 IP 不阻塞列表返回。
// 兼容原有字段（ip_location 仍为 Info 对象）。
func withIPLocations(items []auditEntry) []gin.H {
	misses := map[string]bool{}
	out := make([]gin.H, 0, len(items))
	for _, e := range items {
		raw, _ := json.Marshal(e)
		var h gin.H
		_ = json.Unmarshal(raw, &h)
		if info, ok := ipinfo.LookupCached(e.IP); ok {
			h["ip_location"] = info
		} else {
			h["ip_location"] = ipinfo.Info{}
			if e.IP != "" {
				misses[e.IP] = true
			}
		}
		out = append(out, h)
	}
	if len(misses) > 0 {
		ips := make([]string, 0, len(misses))
		for ip := range misses {
			ips = append(ips, ip)
		}
		go ipinfo.Warmup(ips, 4)
	}
	return out
}

func (m *Module) list(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	method := c.Query("method")
	q := c.Query("q")
	u := c.Query("username")
	// 游标模式（3.1）：以日期+字节偏移继续读取，多取一条判断下一页——
	// 首屏只扫描到所需区间，无需全量计数。
	if cursorStr := c.Query("cursor"); cursorStr != "" {
		cur, err := parseAuditCursor(cursorStr)
		if err != nil {
			core.Err(c, 400, err.Error())
			return
		}
		items := make([]auditEntry, 0, size+1)
		cur2, _ := m.scanAudit(method, q, u, &cur, func(e auditEntry) bool {
			if len(items) >= size+1 {
				return false
			}
			items = append(items, e)
			return true
		})
		hasMore := len(items) > size
		if hasMore {
			items = items[:size]
		}
		core.OK(c, gin.H{"items": withIPLocations(items), "has_more": hasMore, "next_cursor": formatAuditCursor(cur2)})
		return
	}
	// OBS-01：流式分页——过滤在扫描层完成（forEach），内存仅持有当前页条目，
	// 不随保留期总记录数线性增长；total 为过滤后全量计数（需扫全量，时间不变）。
	var total int64
	start := (page - 1) * size
	end := start + size
	pageItems := make([]auditEntry, 0, size)
	m.forEach(method, q, u, func(e auditEntry) bool {
		total++
		if int(total) > start && int(total) <= end {
			pageItems = append(pageItems, e)
		}
		return true
	})
	core.OK(c, gin.H{"total": total, "items": withIPLocations(pageItems)})
}

func (m *Module) terminalLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	qry := m.db.Model(&core.TerminalLog{})
	if u := c.Query("user"); u != "" {
		qry = qry.Where("username = ?", u)
	}
	if q := c.Query("q"); q != "" {
		qry = qry.Where("line LIKE ?", "%"+q+"%")
	}
	var total int64
	qry.Count(&total)
	var items []core.TerminalLog
	qry.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&items)
	core.OK(c, gin.H{"total": total, "items": items})
}

// Middleware 写操作审计中间件：预读并回填请求体（供脱敏记录），
// 记录发生在响应后（届时鉴权已注入操作人/角色信息），写入当日审计文件。
func Middleware(m *Module) gin.HandlerFunc {
	return func(c *gin.Context) {
		var bodyRaw []byte
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead &&
			c.Request.Body != nil && !strings.HasPrefix(c.Request.Header.Get("Content-Type"), "multipart/form-data") {
			original := c.Request.Body
			defer original.Close()
			b, err := io.ReadAll(io.LimitReader(original, maxBodyCapture+1))
			if err != nil {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"code": 400, "msg": "读取请求体失败"})
				return
			}
			bodyRaw = b
			c.Request.Body = &sampledBody{Reader: io.MultiReader(bytes.NewReader(b), original), Closer: original}
		}
		start := time.Now()
		c.Next()
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
			return
		}
		entry := auditEntry{
			Username: c.GetString("user"),
			Role:     c.GetString("role"),
			Method:   c.Request.Method,
			Path:     truncate(c.Request.URL.Path, 256),
			Action:   truncate(describe(c.Request.Method, c.Request.URL.Path), 128),
			IP:       c.ClientIP(),
			UA:       truncate(c.Request.UserAgent(), 256),
			Status:   c.Writer.Status(),
			CostMS:   time.Since(start).Milliseconds(),
			Time:     start.Format("2006-01-02 15:04:05"),
		}
		if bodyRaw != nil {
			entry.Body = sanitizeRequestBody(c.Request.URL.Path, bodyRaw)
		}
		m.append(entry)
	}
}

// exportCSV 审计日志全量导出（OBS-01：forEach 流式边读边写，内存不随保留期
// 总记录数增长；过滤在扫描层完成）。3.1：请求取消或响应写失败立即结束扫描，
// 不再为已断开的连接继续读完全量。
func (m *Module) exportCSV(c *gin.Context) {
	method := c.Query("method")
	q := c.Query("q")
	u := c.Query("username")
	ctx := c.Request.Context()

	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=clupanel-audit.csv")
	// BOM 使 Excel 正确识别 UTF-8
	_, _ = c.Writer.WriteString("\ufeff")
	_, _ = c.Writer.WriteString("id,time,username,method,path,status,action\n")
	m.forEach(method, q, u, func(it auditEntry) bool {
		if ctx.Err() != nil {
			return false
		}
		action := strings.ReplaceAll(strings.ReplaceAll(it.Action, "\n", " "), "\r", "")
		action = strings.ReplaceAll(action, ",", "，")
		_, err := fmt.Fprintf(c.Writer, "%d,%s,%s,%s,%s,%d,%s\n",
			it.ID, it.CreatedAt, csvField(it.Username),
			it.Method, it.Path, it.Status, action)
		return err == nil // 写失败（客户端断开）即结束
	})
}

// csvField CSV 单元格转义（引号包裹 + 双写内引号）。
func csvField(v string) string {
	return "\"" + strings.ReplaceAll(v, "\"", "\"\"") + "\""
}
