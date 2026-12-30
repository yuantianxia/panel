package firewall

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/ipinfo"
	"cnb.cool/hanyuxin/panel/internal/websrv"
)

const (
	KBlockAutoBanCfg      = "firewall_blocklist_autoban"
	autoBanDefaultWindow  = 10
	autoBanScanMaxBytes   = 12 << 20 // 单站点单次分析最多回读 12MB 日志尾部
	autoBanMaxTrackedIPs  = 20000    // 单轮分析内存中跟踪的最大不同 IP 数（防随机源耗尽内存）
	autoBanMaxPathsPerIP  = 300
	candidateDefaultLimit = 200
)

var blockCombinedRe = regexp.MustCompile(`^(\S+) \S+ \S+ \[([^\]]+)\] "([^"]*)" (\d{3}) (\d+|-)(?: "([^"]*)" "([^"]*)")?(?: xff="([^"]*)")?`)

// scannerUAPatterns 常见漏扫/爆破工具特征 UA 子串（小写匹配）。
var scannerUAPatterns = []string{
	"sqlmap", "nikto", "nmap", "masscan", "nuclei", "acunetix", "nessus", "openvas",
	"gobuster", "dirsearch", "dirb", "wpscan", "zgrab", "zmap", "sqlninja", "havij",
	"commix", "wapiti", "skipfish", "arachni", "metasploit", "burpsuite", "webscarab",
	"appscan", "netsparker", "w3af", "zap/2", "owasp zap", "jaeles", "dalfox", "xray",
}

type accessReqLine struct {
	ip     string
	at     time.Time
	method string
	path   string
	ua     string
	status int
	bytes  int64
}

func isScannerUA(ua string) bool {
	l := strings.ToLower(ua)
	for _, p := range scannerUAPatterns {
		if strings.Contains(l, p) {
			return true
		}
	}
	return false
}

// logRealIP 与流量统计模块同口径：XFF 取最左侧公网 IP，否则取 remote_addr。
func logRealIP(remote, xff string) string {
	if xff != "" && xff != "-" {
		for _, part := range strings.Split(xff, ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			if host, _, err := net.SplitHostPort(p); err == nil {
				p = host
			}
			ip := net.ParseIP(p)
			if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
				continue
			}
			return p
		}
	}
	return remote
}

func headerFirst(headers map[string][]string, name string) string {
	for k, vs := range headers {
		if strings.EqualFold(k, name) && len(vs) > 0 {
			return vs[0]
		}
	}
	return ""
}

func parseBlockAccessLine(line string, caddy bool) (accessReqLine, bool) {
	if line == "" {
		return accessReqLine{}, false
	}
	if caddy {
		var rec struct {
			Ts      float64 `json:"ts"`
			Size    int64   `json:"size"`
			Status  int     `json:"status"`
			Request struct {
				ClientIP string              `json:"client_ip"`
				RemoteIP string              `json:"remote_ip"`
				Method   string              `json:"method"`
				URI      string              `json:"uri"`
				Headers  map[string][]string `json:"headers"`
			} `json:"request"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil || rec.Ts <= 0 {
			return accessReqLine{}, false
		}
		remote := rec.Request.ClientIP
		if remote == "" {
			remote = rec.Request.RemoteIP
		}
		ip := logRealIP(remote, headerFirst(rec.Request.Headers, "X-Forwarded-For"))
		if net.ParseIP(ip) == nil {
			return accessReqLine{}, false
		}
		at := time.Unix(int64(rec.Ts), int64((rec.Ts-float64(int64(rec.Ts)))*1e9))
		path := rec.Request.URI
		if len(path) > 120 {
			path = path[:120]
		}
		return accessReqLine{
			ip: ip, at: at, method: rec.Request.Method, path: path,
			ua: headerFirst(rec.Request.Headers, "User-Agent"), status: rec.Status, bytes: rec.Size,
		}, true
	}
	m := blockCombinedRe.FindStringSubmatch(line)
	if m == nil {
		return accessReqLine{}, false
	}
	at, err := time.Parse("02/Jan/2006:15:04:05 -0700", m[2])
	if err != nil {
		return accessReqLine{}, false
	}
	ip := logRealIP(m[1], m[8])
	if net.ParseIP(ip) == nil {
		return accessReqLine{}, false
	}
	status, _ := strconv.Atoi(m[4])
	var b int64
	if m[5] != "-" {
		b, _ = strconv.ParseInt(m[5], 10, 64)
	}
	method, path := "", m[3]
	if fields := strings.Fields(m[3]); len(fields) >= 2 {
		method = fields[0]
		path = fields[1]
	}
	if len(path) > 120 {
		path = path[:120]
	}
	return accessReqLine{ip: ip, at: at, method: method, path: path, ua: m[7], status: status, bytes: b}, true
}

func readLogTailBytes(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return nil, fmt.Errorf("无法读取日志文件 %s", path)
	}
	start := max(int64(0), st.Size()-maxBytes)
	data, err := io.ReadAll(io.NewSectionReader(f, start, st.Size()-start))
	if err != nil {
		return nil, err
	}
	if start > 0 {
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			return nil, nil
		}
		data = data[idx+1:]
	}
	return data, nil
}

type ipRiskStat struct {
	IP          string
	Requests    int
	Bytes       int64
	NotFound    int
	Status4xx   int
	Status5xx   int
	ScannerUA   int
	EmptyUA     int
	FirstAt     time.Time
	LastAt      time.Time
	Paths       map[string]int
	Sites       map[string]bool
	FromTraffic bool
}

func isPublicBlockCandidate(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast())
}

type blockSiteRef struct {
	Name      string `gorm:"column:name" json:"name"`
	WebServer string `gorm:"column:web_server" json:"web_server"`
}

func listEnabledBlockSites(db *gorm.DB) []blockSiteRef {
	sites := []blockSiteRef{}
	if db == nil {
		return sites
	}
	if err := db.Table("sites").Select("name, web_server").
		Where("enabled = 1 AND (system = 0 OR system IS NULL)").Find(&sites).Error; err != nil {
		if err2 := db.Table("sites").Select("name, web_server").Find(&sites).Error; err2 != nil {
			return []blockSiteRef{}
		}
	}
	return sites
}

var autoBanAnalyzeLogs = analyzeLogWindow

// analyzeLogWindow 解析站点访问日志尾部，聚合窗口内各来源 IP 的请求/404/4xx/5xx/扫描 UA 行为。
// 即使流量统计开关关闭也可独立工作；单个站点日志缺失或格式不符只跳过不影响其他站点。
func analyzeLogWindow(windowMin int, siteFilter string, maxBytes int64, now time.Time) (map[string]*ipRiskStat, int, int) {
	if windowMin <= 0 {
		windowMin = autoBanDefaultWindow
	}
	if maxBytes <= 0 {
		maxBytes = autoBanScanMaxBytes
	}
	cutoff := now.Add(-time.Duration(windowMin) * time.Minute)
	stats := map[string]*ipRiskStat{}
	scannedLines := 0
	sites := listEnabledBlockSites(dbh)
	for _, s := range sites {
		if siteFilter != "" && siteFilter != "all" && s.Name != siteFilter {
			continue
		}
		e, err := websrv.Resolve(s.WebServer)
		if err != nil {
			e, _ = websrv.Resolve(websrv.Nginx)
		}
		caddy := e.Family == websrv.FamilyCaddy
		path := filepath.Join(e.LogDir, fmt.Sprintf("clupanel_%s.access.log", s.Name))
		data, err := readLogTailBytes(path, maxBytes)
		if err != nil || len(data) == 0 {
			continue
		}
		scannedLines += ingestLogData(s.Name, data, caddy, cutoff, now, stats)
	}
	return stats, scannedLines, len(sites)
}

func ingestLogData(site string, data []byte, caddy bool, cutoff, now time.Time, stats map[string]*ipRiskStat) int {
	scanned := 0
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		var line []byte
		if i < 0 {
			line = data
			data = nil
		} else {
			line = data[:i]
			data = data[i+1:]
		}
		if len(line) == 0 {
			continue
		}
		req, ok := parseBlockAccessLine(string(line), caddy)
		if !ok {
			continue
		}
		if req.at.Before(cutoff) || req.at.After(now.Add(5*time.Minute)) {
			continue
		}
		scanned++
		if !isPublicBlockCandidate(req.ip) {
			continue
		}
		st := stats[req.ip]
		if st == nil {
			if len(stats) >= autoBanMaxTrackedIPs {
				continue
			}
			st = &ipRiskStat{
				IP: req.ip, FirstAt: req.at, Paths: map[string]int{},
				Sites: map[string]bool{},
			}
			stats[req.ip] = st
		}
		st.Requests++
		st.Bytes += req.bytes
		if req.status == 404 {
			st.NotFound++
		}
		if req.status >= 400 && req.status < 500 {
			st.Status4xx++
		}
		if req.status >= 500 {
			st.Status5xx++
		}
		if isScannerUA(req.ua) {
			st.ScannerUA++
		} else if req.ua == "" || req.ua == "-" {
			st.EmptyUA++
		}
		if len(st.Paths) < autoBanMaxPathsPerIP || st.Paths[req.path] > 0 {
			st.Paths[req.path]++
		}
		st.Sites[site] = true
		if req.at.Before(st.FirstAt) {
			st.FirstAt = req.at
		}
		if req.at.After(st.LastAt) {
			st.LastAt = req.at
		}
	}
	return scanned
}

// BlockAutoBanConfig 黑名单内置自动封禁策略（存于设置表 JSON，不走计划任务模块）。
type BlockAutoBanConfig struct {
	Enabled         bool `json:"enabled"`
	WindowMinutes   int  `json:"window_minutes"`
	MaxRequests     int  `json:"max_requests"`
	MaxNotFound     int  `json:"max_not_found"`
	MaxScannerUA    int  `json:"max_scanner_ua"`
	DurationMinutes int  `json:"duration_minutes"` // 0 = 永久封禁
	IPv4Prefix      int  `json:"ipv4_prefix"`      // 32 = 单个 IPv4，28/24 等 = 网段
	IPv6Prefix      int  `json:"ipv6_prefix"`      // 128 = 单个 IPv6，64/32 等 = 网段
}

func defaultBlockAutoBanConfig() BlockAutoBanConfig {
	return BlockAutoBanConfig{
		Enabled: false, WindowMinutes: autoBanDefaultWindow,
		MaxRequests: 600, MaxNotFound: 60, MaxScannerUA: 5,
		DurationMinutes: 1440, IPv4Prefix: 32, IPv6Prefix: 128,
	}
}

func sanitizeBlockAutoBanConfig(cfg BlockAutoBanConfig) BlockAutoBanConfig {
	if cfg.WindowMinutes < 1 || cfg.WindowMinutes > 1440 {
		cfg.WindowMinutes = autoBanDefaultWindow
	}
	if cfg.MaxRequests < 0 {
		cfg.MaxRequests = 0
	}
	if cfg.MaxRequests > 100000000 {
		cfg.MaxRequests = 100000000
	}
	if cfg.MaxNotFound < 0 {
		cfg.MaxNotFound = 0
	}
	if cfg.MaxScannerUA < 0 {
		cfg.MaxScannerUA = 0
	}
	if cfg.DurationMinutes < 0 || cfg.DurationMinutes > 525600 {
		cfg.DurationMinutes = 0
	}
	if cfg.IPv4Prefix < 8 || cfg.IPv4Prefix > 32 {
		cfg.IPv4Prefix = 32
	}
	if cfg.IPv6Prefix < 16 || cfg.IPv6Prefix > 128 {
		cfg.IPv6Prefix = 128
	}
	return cfg
}

func loadBlockAutoBanConfig() BlockAutoBanConfig {
	cfg := defaultBlockAutoBanConfig()
	if dbh == nil {
		return cfg
	}
	if raw := core.GetSetting(dbh, KBlockAutoBanCfg); raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	return sanitizeBlockAutoBanConfig(cfg)
}

// autoBanThresholdMatch 返回首个命中的封禁阈值原因；未命中返回空串。
func autoBanThresholdMatch(st *ipRiskStat, cfg BlockAutoBanConfig) string {
	if cfg.MaxRequests > 0 && st.Requests >= cfg.MaxRequests {
		return fmt.Sprintf("%d分钟请求 %d 次（阈值 %d）", cfg.WindowMinutes, st.Requests, cfg.MaxRequests)
	}
	if cfg.MaxNotFound > 0 && st.NotFound >= cfg.MaxNotFound {
		return fmt.Sprintf("%d分钟404探测 %d 次（阈值 %d）", cfg.WindowMinutes, st.NotFound, cfg.MaxNotFound)
	}
	if cfg.MaxScannerUA > 0 && st.ScannerUA >= cfg.MaxScannerUA {
		return fmt.Sprintf("%d分钟扫描UA %d 次（阈值 %d）", cfg.WindowMinutes, st.ScannerUA, cfg.MaxScannerUA)
	}
	return ""
}

func scoreIPRisk(st *ipRiskStat, windowMin int, cfg BlockAutoBanConfig) (string, int, []string) {
	reasons := []string{}
	score := 0
	if cfg.MaxRequests > 0 && st.Requests >= cfg.MaxRequests {
		score += 60
	}
	if cfg.MaxNotFound > 0 && st.NotFound >= cfg.MaxNotFound {
		score += 45
	}
	if cfg.MaxScannerUA > 0 && st.ScannerUA >= cfg.MaxScannerUA {
		score += 55
	}
	if reason := autoBanThresholdMatch(st, cfg); reason != "" {
		reasons = append(reasons, reason)
	}
	if st.ScannerUA > 0 && (cfg.MaxScannerUA == 0 || st.ScannerUA < cfg.MaxScannerUA) {
		score += 25
		reasons = append(reasons, fmt.Sprintf("扫描器特征 UA %d 次", st.ScannerUA))
	}
	if len(st.Paths) >= 50 && st.NotFound >= 20 {
		score += 30
		reasons = append(reasons, fmt.Sprintf("探测独立路径 %d 个（疑似目录爆破）", len(st.Paths)))
	}
	rate := float64(st.Requests) / float64(max(windowMin, 1))
	if rate >= 30 {
		score += min(30, int(rate/2))
		reasons = append(reasons, fmt.Sprintf("平均每分钟约 %.0f 次请求", rate))
	}
	if st.Status4xx >= 30 && st.Requests > 0 && float64(st.Status4xx)/float64(st.Requests) >= 0.5 {
		score += 20
		reasons = append(reasons, fmt.Sprintf("4xx 异常响应占比 %.0f%%", float64(st.Status4xx)/float64(st.Requests)*100))
	}
	if st.Status5xx >= 50 {
		score += 10
		reasons = append(reasons, fmt.Sprintf("5xx 响应 %d 次", st.Status5xx))
	}
	if score == 0 && st.Requests > 0 {
		return "normal", 0, []string{"窗口内未发现明显异常"}
	}
	level := "low"
	if score >= 60 {
		level = "high"
	} else if score >= 25 {
		level = "medium"
	}
	if len(reasons) > 4 {
		reasons = reasons[:4]
	}
	return level, score, reasons
}

type blockPrefixOption struct {
	Prefix int    `json:"prefix"`
	Label  string `json:"label"`
	Target string `json:"target"`
}

func blockPrefixOptions(ip string) []blockPrefixOption {
	family, _ := normalizeBlockFamilyOnly(ip)
	if family == "ipv4" {
		return []blockPrefixOption{
			{Prefix: 32, Label: "单个 IP (/32)", Target: formatIPWithPrefix(ip, 32)},
			{Prefix: 28, Label: "/28 网段 (16 个)", Target: formatIPWithPrefix(ip, 28)},
			{Prefix: 24, Label: "/24 网段 (256 个)", Target: formatIPWithPrefix(ip, 24)},
		}
	}
	return []blockPrefixOption{
		{Prefix: 128, Label: "单个 IP (/128)", Target: formatIPWithPrefix(ip, 128)},
		{Prefix: 64, Label: "/64 网段", Target: formatIPWithPrefix(ip, 64)},
		{Prefix: 32, Label: "/32 网段", Target: formatIPWithPrefix(ip, 32)},
	}
}

func normalizeBlockFamilyOnly(ipStr string) (string, error) {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return "", fmt.Errorf("invalid ip")
	}
	if ip.To4() != nil {
		return "ipv4", nil
	}
	return "ipv6", nil
}

type trafficIPStatRow struct {
	Site      string
	IP        string
	Hits      int64
	BytesSent int64
	LastAt    time.Time
	Country   string
	Province  string
	City      string
	ISP       string
}

// localProtectedIPs 收集本机网卡公网地址，自动封禁绝不封本机自身出口/入口 IP。
func localProtectedIPs() map[string]bool {
	out := map[string]bool{}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return out
	}
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP != nil {
			out[ipn.IP.String()] = true
		}
	}
	return out
}

var (
	autoBanRunMu     sync.Mutex
	autoBanStatusMu  sync.RWMutex
	autoBanLastRun   time.Time
	autoBanLastCount int
	autoBanTotalBan  int
	autoBanLastErr   string
)

func getBlockAutoBanStatus() gin.H {
	autoBanStatusMu.RLock()
	defer autoBanStatusMu.RUnlock()
	lastRun := ""
	if !autoBanLastRun.IsZero() {
		lastRun = autoBanLastRun.Format(time.RFC3339)
	}
	return gin.H{
		"last_run_at":    lastRun,
		"last_banned":    autoBanLastCount,
		"total_banned":   autoBanTotalBan,
		"last_error":     autoBanLastErr,
		"running":        autoBanRunning.Load(),
	}
}

func getBlockAutoBan(c *gin.Context) {
	core.OK(c, gin.H{"config": loadBlockAutoBanConfig(), "status": getBlockAutoBanStatus()})
}

func saveBlockAutoBan(c *gin.Context) {
	cfg := defaultBlockAutoBanConfig()
	if err := c.ShouldBindJSON(&cfg); err != nil {
		core.BindErr(c, err)
		return
	}
	cfg = sanitizeBlockAutoBanConfig(cfg)
	data, err := json.Marshal(cfg)
	if err != nil {
		core.Err(c, 500, "序列化策略失败")
		return
	}
	if err := core.SetSetting(dbh, KBlockAutoBanCfg, string(data)); err != nil {
		core.Err(c, 500, "保存策略失败: "+err.Error())
		return
	}
	msg := "自动封禁策略已保存（未开启自动执行）"
	if cfg.Enabled {
		msg = "自动封禁策略已保存并开启，将每分钟按策略自动检查访问日志"
	}
	core.OK(c, gin.H{"config": cfg, "message": msg, "status": getBlockAutoBanStatus()})
}

func runBlockAutoBanNow(c *gin.Context) {
	cfg := loadBlockAutoBanConfig()
	if raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 8192)); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &cfg)
		cfg = sanitizeBlockAutoBanConfig(cfg)
	}
	res := runBlockAutoBan(cfg, true)
	if errStr, _ := res["last_error"].(string); errStr != "" && res["created"] == 0 {
		core.Err(c, 500, errStr)
		return
	}
	core.OK(c, res)
}

var autoBanRunning atomic.Bool

// runBlockAutoBan 执行一轮策略扫描：按窗口日志阈值挑选候选 IP，按配置粒度与时长封禁。
// force=true 时即使自动开关关闭也会执行一次（供前端「立即扫描一次」测试策略）。
func runBlockAutoBan(cfg BlockAutoBanConfig, force bool) map[string]interface{} {
	cfg = sanitizeBlockAutoBanConfig(cfg)
	if !cfg.Enabled && !force {
		return map[string]interface{}{"skipped": true, "created": 0, "message": "自动封禁未开启"}
	}
	if !autoBanRunning.CompareAndSwap(false, true) {
		return map[string]interface{}{"created": 0, "message": "上一轮日志封禁扫描仍在执行中"}
	}
	defer autoBanRunning.CompareAndSwap(true, false)

	autoBanRunMu.Lock()
	defer autoBanRunMu.Unlock()

	now := time.Now()
	stats, scannedLines, _ := autoBanAnalyzeLogs(cfg.WindowMinutes, "all", autoBanScanMaxBytes, now)
	protectedLocal := localProtectedIPs()
	existing := []IPBlockEntry{}
	if dbh != nil {
		activeBlockScope(dbh, now).Find(&existing)
	}

	type banItem struct {
		target string
		reason string
	}
	banItems := []banItem{}
	for _, st := range stats {
		if !isPublicBlockCandidate(st.IP) || protectedLocal[st.IP] {
			continue
		}
		reason := autoBanThresholdMatch(st, cfg)
		if reason == "" {
			continue
		}
		covered := false
		for i := range existing {
			if targetContainsIP(existing[i].Address, st.IP) {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		target := formatIPWithPrefix(st.IP, cfg.IPv4Prefix)
		if strings.Contains(st.IP, ":") {
			target = formatIPWithPrefix(st.IP, cfg.IPv6Prefix)
		}
		banItems = append(banItems, banItem{target: target, reason: reason})
	}
	sort.Slice(banItems, func(i, j int) bool { return banItems[i].target < banItems[j].target })

	created, failedCount := 0, 0
	errs := []string{}
	var exp *time.Time
	if cfg.DurationMinutes > 0 {
		t := now.Add(time.Duration(cfg.DurationMinutes) * time.Minute)
		exp = &t
	}
	remarks := map[string]string{}
	for start := 0; start < len(banItems); start += 100 {
		end := min(start+100, len(banItems))
		chunk := make([]string, 0, end-start)
		for _, item := range banItems[start:end] {
			chunk = append(chunk, item.target)
			remarks[item.target] = "日志自动封禁: " + item.reason
		}
		res := createBlocks(blockCreateOptions{
			Targets:      chunk,
			Remarks:      remarks,
			Source:       blockSourceLabelLogAuto,
			ExpiresAt:    exp,
			SkipExisting: true,
		})
		created += res.Created
		failedCount += len(res.Errors)
		errs = append(errs, res.Errors...)
	}
	if created > 0 || failedCount > 0 {
		_ = syncNginxBlocklist()
	}
	errMsg := ""
	if len(errs) > 0 {
		errMsg = strings.Join(errs, "；")
		if len(errMsg) > 300 {
			errMsg = errMsg[:300]
		}
	}
	autoBanStatusMu.Lock()
	autoBanLastRun = now
	autoBanLastCount = created
	autoBanTotalBan += created
	autoBanLastErr = errMsg
	autoBanStatusMu.Unlock()

	msg := fmt.Sprintf("本轮扫描窗口日志 %d 行，新封禁 %d 个目标", scannedLines, created)
	if cfg.DurationMinutes > 0 {
		msg += fmt.Sprintf("（封禁 %d 分钟后自动解封）", cfg.DurationMinutes)
	} else {
		msg += "（永久封禁）"
	}
	if failedCount > 0 {
		msg += fmt.Sprintf("，失败 %d 个", failedCount)
	}
	if created > 0 {
		slog.Info("IP 黑名单日志自动封禁完成", "created", created, "scanned_lines", scannedLines, "duration_minutes", cfg.DurationMinutes)
	}
	out := map[string]interface{}{
		"created": created, "failed": failedCount, "scanned_lines": scannedLines,
		"matched": len(banItems), "message": msg, "last_error": errMsg,
	}
	return out
}

// getBlockCandidates 日志与流量分析候选 IP 列表：合并实时窗口日志分析与流量统计 IP 累计表，
// 标注风险原因、已有封禁覆盖关系、可选网段粒度（IPv4 /32 /28 /24、IPv6 /128 /64 /32）。
func getBlockCandidates(c *gin.Context) {
	windowMin, _ := strconv.Atoi(c.DefaultQuery("window", "15"))
	if windowMin < 1 || windowMin > 10080 {
		windowMin = 15
	}
	siteFilter := c.DefaultQuery("site", "all")
	if siteFilter == "" {
		siteFilter = "all"
	}
	family := c.Query("family")
	qFilter := strings.ToLower(strings.TrimSpace(c.Query("q")))
	sortBy := c.DefaultQuery("sort", "risk")
	onlyUnblocked := c.Query("only_unblocked") == "1" || c.Query("only_unblocked") == "true"
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", strconv.Itoa(candidateDefaultLimit)))
	if limit < 1 || limit > 1000 {
		limit = candidateDefaultLimit
	}

	now := time.Now()
	stats, scannedLines, siteCount := autoBanAnalyzeLogs(windowMin, siteFilter, autoBanScanMaxBytes, now)

	type ipExtra struct {
		totalHits  int64
		totalBytes int64
		lastAt     time.Time
		location   string
		isp        string
		fromSite   map[string]bool
	}
	extras := map[string]*ipExtra{}
	getExtra := func(ip string) *ipExtra {
		if extras[ip] == nil {
			extras[ip] = &ipExtra{fromSite: map[string]bool{}}
		}
		return extras[ip]
	}

	// 读取流量统计 IP 表（表不存在时静默跳过），补充累计请求/归属地并纳入高流量候选。
	if dbh.Migrator().HasTable("site_traffic_ips") {
		var tq *gorm.DB = dbh.Table("site_traffic_ips").Where("last_at >= ?", now.Add(-24*time.Hour))
		if siteFilter != "all" {
			tq = tq.Where("site = ?", siteFilter)
		}
		rows := []trafficIPStatRow{}
		if err := tq.Order("hits DESC").Limit(3000).Find(&rows).Error; err == nil {
			cutoff := now.Add(-time.Duration(max(windowMin, 60)) * time.Minute)
			for _, r := range rows {
				ip := r.IP
				parsed := net.ParseIP(ip)
				if parsed == nil || !isPublicBlockCandidate(ip) {
					continue
				}
				ex := getExtra(ip)
				ex.totalHits += r.Hits
				ex.totalBytes += r.BytesSent
				if r.LastAt.After(ex.lastAt) {
					ex.lastAt = r.LastAt
				}
				ex.fromSite[r.Site] = true
				if ex.location == "" {
					ex.location = strings.TrimSpace(strings.Join([]string{r.Country, r.Province, r.City}, " "))
				}
				if ex.isp == "" {
					ex.isp = r.ISP
				}
				st := stats[ip]
				if st == nil && !r.LastAt.Before(cutoff) {
					// 日志窗口外但流量统计活跃的高频 IP 也纳入候选，便于结合累计流量判断。
					stats[ip] = &ipRiskStat{
						IP: ip, LastAt: r.LastAt, FirstAt: r.LastAt, FromTraffic: true,
						Sites: map[string]bool{r.Site: true}, Paths: map[string]int{},
					}
				}
			}
		}
	}

	// 已入库封禁（含待生效计划）用于计算覆盖关系。
	allBlocks := []IPBlockEntry{}
	dbh.Find(&allBlocks)
	cfg := loadBlockAutoBanConfig()
	clientIP := c.ClientIP()

	items := make([]gin.H, 0, len(stats))
	for ip, st := range stats {
		fam, _ := normalizeBlockFamilyOnly(ip)
		if family != "" && family != fam {
			continue
		}
		if qFilter != "" && !strings.Contains(strings.ToLower(ip), qFilter) {
			continue
		}
		ex := extras[ip]
		if ex != nil {
			for s := range ex.fromSite {
				st.Sites[s] = true
			}
			if !st.FromTraffic && ex.totalHits > 0 && st.Requests == 0 {
				// 保留纯流量来源标记，避免累计数冒充窗口请求数。
				st.FromTraffic = true
			}
		}
		risk, score, reasons := scoreIPRisk(st, windowMin, cfg)
		if st.FromTraffic {
			if ex != nil && ex.totalHits > 0 {
				reasons = append([]string{fmt.Sprintf("流量统计累计请求 %d 次", ex.totalHits)}, reasons...)
			} else {
				reasons = append([]string{"来自流量统计活跃 IP"}, reasons...)
			}
			if len(reasons) > 4 {
				reasons = reasons[:4]
			}
		}
		blocked, blockID, blockedBy, blockPending := false, uint(0), "", false
		for i := range allBlocks {
			if targetContainsIP(allBlocks[i].Address, ip) {
				// 优先展示直接命中或最小网段（前缀最长）
				if !blocked || allBlocks[i].Address == ip || (strings.Contains(allBlocks[i].Address, "/") && strings.Contains(blockedBy, "/") && cidrOnes(allBlocks[i].Address) > cidrOnes(blockedBy)) {
					blocked = true
					blockID = allBlocks[i].ID
					blockedBy = allBlocks[i].Address
					blockPending = allBlocks[i].Backend == "" || (allBlocks[i].StartAt != nil && now.Before(*allBlocks[i].StartAt))
				}
			}
		}
		if onlyUnblocked && blocked {
			continue
		}
		prefixes := blockPrefixOptions(ip)

		topPaths := topPathsOf(st.Paths, st.NotFound, 3)
		sites := make([]string, 0, len(st.Sites))
		for s := range st.Sites {
			sites = append(sites, s)
		}
		sort.Strings(sites)
		loc := ""
		isp := ""
		lastAt := st.LastAt
		var totalHits, totalBytes int64
		if ex != nil {
			loc = ex.location
			isp = ex.isp
			totalHits = ex.totalHits
			totalBytes = ex.totalBytes
			if ex.lastAt.After(lastAt) {
				lastAt = ex.lastAt
			}
		}
		if loc == "" {
			if info, ok := ipinfo.LookupCached(ip); ok && !info.Empty() {
				loc = info.Display()
				isp = info.ISP
			}
		}
		prefixesOut := make([]gin.H, 0, len(prefixes))
		for _, p := range prefixes {
			disabled := clientIP != "" && targetContainsIP(p.Target, clientIP)
			label := p.Label
			if disabled {
				label += "（含登录 IP）"
			}
			prefixesOut = append(prefixesOut, gin.H{
				"prefix": p.Prefix, "label": label, "target": p.Target, "disabled": disabled,
			})
		}
		var firstAtStr interface{}
		if !st.FirstAt.IsZero() {
			firstAtStr = st.FirstAt
		}
		items = append(items, gin.H{
			"ip":             ip,
			"family":         fam,
			"requests":       st.Requests,
			"bytes":          st.Bytes,
			"not_found":      st.NotFound,
			"status_4xx":     st.Status4xx,
			"status_5xx":     st.Status5xx,
			"scanner_ua":     st.ScannerUA,
			"empty_ua":       st.EmptyUA,
			"unique_paths":   len(st.Paths),
			"top_paths":      topPaths,
			"sites":          sites,
			"first_at":       firstAtStr,
			"last_at":        lastAt,
			"location":       loc,
			"isp":            isp,
			"total_hits":     totalHits,
			"total_bytes":    totalBytes,
			"from_traffic":   st.FromTraffic,
			"risk":           risk,
			"score":          score,
			"reasons":        reasons,
			"blocked":        blocked,
			"block_id":       blockID,
			"blocked_by":     blockedBy,
			"block_pending":  blockPending,
			"protected":      clientIP != "" && ip == clientIP,
			"prefixes":       prefixesOut,
		})
	}

	rank := map[string]int{"high": 4, "medium": 3, "low": 2, "normal": 1}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		switch sortBy {
		case "requests":
			if a["requests"] != b["requests"] {
				return a["requests"].(int) > b["requests"].(int)
			}
		case "not_found":
			if a["not_found"] != b["not_found"] {
				return a["not_found"].(int) > b["not_found"].(int)
			}
		case "hits":
			if a["total_hits"] != b["total_hits"] {
				return a["total_hits"].(int64) > b["total_hits"].(int64)
			}
		case "last_at":
			ta, _ := a["last_at"].(time.Time)
			tb, _ := b["last_at"].(time.Time)
			if !ta.Equal(tb) {
				return ta.After(tb)
			}
		default:
			ra, rb := rank[a["risk"].(string)], rank[b["risk"].(string)]
			if ra != rb {
				return ra > rb
			}
			if a["score"] != b["score"] {
				return a["score"].(int) > b["score"].(int)
			}
		}
		if a["requests"].(int) != b["requests"].(int) {
			return a["requests"].(int) > b["requests"].(int)
		}
		return a["ip"].(string) < b["ip"].(string)
	})
	totalMatched := len(items)
	if len(items) > limit {
		items = items[:limit]
	}
	sites := listEnabledBlockSites(dbh)
	core.OK(c, gin.H{
		"items":          items,
		"total_matched":  totalMatched,
		"sites":          sites,
		"window_minutes": windowMin,
		"scanned_lines":  scannedLines,
		"site_count":     siteCount,
		"analyzed_at":    now.Format(time.RFC3339),
		"config":         cfg,
	})
}

func cidrOnes(address string) int {
	if !strings.Contains(address, "/") {
		if strings.Contains(address, ":") {
			return 128
		}
		return 32
	}
	_, ipnet, err := net.ParseCIDR(address)
	if err != nil {
		return 0
	}
	ones, _ := ipnet.Mask.Size()
	return ones
}

func topPathsOf(counts map[string]int, notFound int, n int) []string {
	type kv struct {
		k string
		v int
	}
	list := make([]kv, 0, len(counts))
	for k, v := range counts {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	out := []string{}
	for i := 0; i < len(list) && i < n; i++ {
		out = append(out, fmt.Sprintf("%s (%d)", list[i].k, list[i].v))
	}
	return out
}
