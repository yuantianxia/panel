package firewall

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestBlockTargetFamilyPrefixes(t *testing.T) {
	cases := []struct {
		raw     string
		v4, v6  int
		want    string
	}{
		{"1.2.3.44", 24, 128, "1.2.3.0/24"},
		{"1.2.3.44", 28, 128, "1.2.3.32/28"},
		{"1.2.3.44", 32, 128, "1.2.3.44"},
		{"1.2.3.44", 0, 128, "1.2.3.44"},
		{"2001:db8::1234", 24, 64, "2001:db8::/64"},
		{"2001:db8::1234", 24, 32, "2001:db8::/32"},
		{"2001:db8::1234", 24, 128, "2001:db8::1234"},
		{"1.2.3.44/16", 24, 64, "1.2.3.44/16"}, // 显式 CIDR 不被粒度覆盖，normalize 阶段再归一化网络地址
	}
	for _, tc := range cases {
		got := applyFamilyPrefix(tc.raw, tc.v4, tc.v6)
		if got != tc.want {
			t.Fatalf("applyFamilyPrefix(%q,%d,%d)=%q want %q", tc.raw, tc.v4, tc.v6, got, tc.want)
		}
	}
}

func TestBlockCreatePrefixSelfProtection(t *testing.T) {
	db := setupBlocklistTestDB(t)
	st := &nftMockState{tables: true, chains: map[string]string{}}
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	runFirewall = st.handle
	resetDetect()
	t.Cleanup(resetDetect)

	r := gin.New()
	r.POST("/blocklist", addIPBlocklist)
	// 登录来源为 198.51.100.77，尝试把同段另一个 IP 按 /24 粒度拉黑，整批必须被拒绝。
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/blocklist", strings.NewReader(`{"addresses":["198.51.100.10"],"ipv4_prefix":24}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.77:1234"
	r.ServeHTTP(w, req)
	var body struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body.Code == 0 {
		t.Fatalf("包含当前登录 IP 的 /24 网段不得封禁: %s", w.Body.String())
	}
	var count int64
	db.Model(&IPBlockEntry{}).Count(&count)
	if count != 0 {
		t.Fatalf("预检失败不应入库，实际 %d", count)
	}
}

func TestBlockScheduleAddActivateExpireLifecycle(t *testing.T) {
	db := setupBlocklistTestDB(t)
	dir := setupNginxDirForTest(t)
	confPath := filepath.Join(dir, "nginx.conf")
	blockFile := filepath.Join(dir, "conf.d", nginxBlockFileName)

	st := &nftMockState{tables: true, chains: map[string]string{}}
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		if name == "nginx" {
			joined := strings.Join(args, " ")
			if joined == "-V" {
				return "nginx version: nginx/1.26.0\nconfigure arguments: --conf-path=" + filepath.ToSlash(confPath), 0, nil
			}
			return "", 0, nil
		}
		if name == "systemctl" {
			return "", 0, nil
		}
		if name == "nft" {
			joined := strings.Join(args, " ")
			if strings.HasPrefix(joined, "delete element ") {
				st.mu.Lock()
				for i, el := range st.v4 {
					if el == args[len(args)-1] || strings.TrimSpace(args[len(args)-2]) == el {
						st.v4 = append(st.v4[:i], st.v4[i+1:]...)
						break
					}
				}
				st.mu.Unlock()
			}
		}
		return st.handle("", 0, name, args...)
	}
	resetDetect()
	t.Cleanup(resetDetect)

	r := gin.New()
	r.POST("/blocklist", addIPBlocklist)
	r.PUT("/blocklist/:id", updateIPBlockSchedule)
	r.DELETE("/blocklist/:id", delIPBlocklist)

	now := time.Now()
	startStr := now.Add(30 * time.Minute).Format(time.RFC3339)
	expStr := now.Add(90 * time.Minute).Format(time.RFC3339)
	w := httptest.NewRecorder()
	body := fmt.Sprintf(`{"addresses":["203.0.113.88"],"start_at":%q,"expires_at":%q,"remark":"定时封禁"}`, startStr, expStr)
	req := httptest.NewRequest(http.MethodPost, "/blocklist", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.200:1234"
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"created":1`) {
		t.Fatalf("创建定时封禁失败: %s", w.Body.String())
	}

	var row IPBlockEntry
	if err := db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Backend != "" || row.StartAt == nil || row.ExpiresAt == nil {
		t.Fatalf("待生效条目不应有后端且应带起止时间: %+v", row)
	}
	st.mu.Lock()
	v4Count := len(st.v4)
	st.mu.Unlock()
	if v4Count != 0 {
		t.Fatalf("未到开始时间不应下发 nft 元素: %v", st.v4)
	}
	if _, err := os.Stat(blockFile); !os.IsNotExist(err) {
		t.Fatalf("待生效条目不应写入 Nginx 黑名单文件: %v", err)
	}

	// 直接删除待生效记录应成功（无需后端解封命令）。
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/blocklist/%d", row.ID), nil)
	r.ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), `"deleted":true`) {
		t.Fatalf("删除待生效记录失败: %s", w.Body.String())
	}

	// 重新创建一条限时封禁（duration_minutes=60），验证立即下发与到期自动解封。
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/blocklist", strings.NewReader(`{"addresses":["203.0.113.99"],"duration_minutes":60}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.200:1234"
	r.ServeHTTP(w, req)
	var row2 IPBlockEntry
	if err := db.First(&row2).Error; err != nil || row2.Backend != blockBackendNft || row2.ExpiresAt == nil || row2.Address != "203.0.113.99" {
		t.Fatalf("限时封禁应立即生效并记录到期时间: %+v err=%v body=%s", row2, err, w.Body.String())
	}
	_ = syncNginxBlocklist()
	data, _ := os.ReadFile(blockFile)
	if !strings.Contains(string(data), "deny 203.0.113.99;") {
		t.Fatalf("限时封禁应立即写入 Nginx deny: %s", data)
	}

	// 模拟到期：把 expires_at 改为过去时间后触发调度 tick。
	past := time.Now().Add(-time.Minute)
	db.Model(&row2).Update("expires_at", past)
	act, exp := processBlockScheduleTick()
	if act != 0 || exp != 1 {
		t.Fatalf("到期调度应解封 1 条，实际 activated=%d expired=%d", act, exp)
	}
	var count int64
	db.Model(&IPBlockEntry{}).Count(&count)
	if count != 0 {
		t.Fatalf("到期记录应已删除，剩余 %d", count)
	}
	st.mu.Lock()
	for _, el := range st.v4 {
		if el == "203.0.113.99" {
			t.Fatalf("到期后 nft 集合中仍存在已解封 IP: %v", st.v4)
		}
	}
	st.mu.Unlock()
	if _, err := os.Stat(blockFile); !os.IsNotExist(err) {
		t.Fatalf("全部解封后 Nginx 黑名单文件应被移除: %v", err)
	}
}

func TestBlockSchedulePendingBecomesActive(t *testing.T) {
	db := setupBlocklistTestDB(t)
	st := &nftMockState{tables: true, chains: map[string]string{}}
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	runFirewall = st.handle
	resetDetect()
	t.Cleanup(resetDetect)

	pastStart := time.Now().Add(-time.Minute)
	futureExp := time.Now().Add(time.Hour)
	if err := db.Create(&IPBlockEntry{
		Address: "192.0.2.123", Family: "ipv4", Source: blockSourceLabelSchedule,
		StartAt: &pastStart, ExpiresAt: &futureExp,
	}).Error; err != nil {
		t.Fatal(err)
	}
	act, exp := processBlockScheduleTick()
	if act != 1 || exp != 0 {
		t.Fatalf("已到点的待生效条目应被激活: act=%d exp=%d", act, exp)
	}
	var row IPBlockEntry
	if err := db.First(&row).Error; err != nil || row.Backend != blockBackendNft {
		t.Fatalf("激活后应记录后端: %+v err=%v", row, err)
	}

	// 再把已生效条目改到未来生效：应立即从后端撤下并进入待生效状态。
	r := gin.New()
	r.PUT("/blocklist/:id", updateIPBlockSchedule)
	w := httptest.NewRecorder()
	futureStart := time.Now().Add(2 * time.Hour).Format(time.RFC3339)
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/blocklist/%d", row.ID), strings.NewReader(`{"start_at":"`+futureStart+`"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if err := db.First(&row, row.ID).Error; err != nil || row.Backend != "" || row.StartAt == nil {
		t.Fatalf("改期到未来后应撤下后端并进入待生效: %+v body=%s", row, w.Body.String())
	}
}

func TestBlockLogParsingAndRiskIngest(t *testing.T) {
	now := time.Now()
	line1 := fmt.Sprintf(`74.7.227.49 - - [%s] "GET /.env HTTP/1.1" 404 12 "-" "sqlmap/1.8" xff="74.7.227.49, 172.69.1.1"`, now.Add(-time.Minute).Format("02/Jan/2006:15:04:05 -0700"))
	line2 := fmt.Sprintf(`10.0.0.5 - - [%s] "GET / HTTP/1.1" 200 100 "-" "curl/8.0" xff="198.51.100.23"`, now.Add(-30*time.Second).Format("02/Jan/2006:15:04:05 -0700"))
	oldLine := fmt.Sprintf(`74.7.227.50 - - [%s] "GET / HTTP/1.1" 200 10 "-" "curl/8.0"`, now.Add(-2*time.Hour).Format("02/Jan/2006:15:04:05 -0700"))
	data := []byte(line1 + "\n" + line2 + "\n" + oldLine + "\n")

	stats := map[string]*ipRiskStat{}
	scanned := ingestLogData("git.example.com", data, false, now.Add(-10*time.Minute), now, stats)
	if scanned != 2 {
		t.Fatalf("窗口外日志不应计入，scanned=%d", scanned)
	}
	// 内网 IP 10.0.0.5 被 XFF 公网 198.51.100.23 取代；127/内网地址不入候选。
	if len(stats) != 2 || stats["74.7.227.49"] == nil || stats["198.51.100.23"] == nil {
		t.Fatalf("IP 聚合异常: %+v", stats)
	}
	st := stats["74.7.227.49"]
	if st.NotFound != 1 || st.ScannerUA != 1 || st.Paths["/.env"] != 1 {
		t.Fatalf("404/UA/路径统计异常: %+v", st)
	}

	caddyLine := `{"ts":` + fmt.Sprintf("%.3f", float64(now.UnixMilli())/1000) + `,"status":403,"size":88,"request":{"remote_ip":"203.0.113.7","method":"POST","uri":"/wp-login.php","headers":{"User-Agent":["nikto"],"X-Forwarded-For":["203.0.113.7, 10.1.1.1"]}}}`
	req, ok := parseBlockAccessLine(caddyLine, true)
	if !ok || req.ip != "203.0.113.7" || req.status != 403 || !isScannerUA(req.ua) || req.path != "/wp-login.php" {
		t.Fatalf("Caddy JSON 日志解析失败: %+v ok=%v", req, ok)
	}
}

func TestBlockAutoBanPolicyCreatesTimedEntriesAndSkipsExisting(t *testing.T) {
	db := setupBlocklistTestDB(t)
	st := &nftMockState{tables: true, chains: map[string]string{}}
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	runFirewall = st.handle
	resetDetect()
	t.Cleanup(resetDetect)

	// 已有人工永久封禁 203.0.113.50 不应被自动策略改写期限或重复计数。
	existing := IPBlockEntry{Address: "203.0.113.50", Family: "ipv4", Backend: blockBackendNft, Source: blockSourceLabelManual}
	if err := db.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}

	oldAnalyzer := autoBanAnalyzeLogs
	t.Cleanup(func() { autoBanAnalyzeLogs = oldAnalyzer })
	now := time.Now()
	autoBanAnalyzeLogs = func(windowMin int, site string, maxBytes int64, t time.Time) (map[string]*ipRiskStat, int, int) {
		return map[string]*ipRiskStat{
			"203.0.113.50": {IP: "203.0.113.50", Requests: 5000, LastAt: now, Sites: map[string]bool{"a": true}},
			"203.0.113.60": {IP: "203.0.113.60", Requests: 900, NotFound: 10, LastAt: now, Sites: map[string]bool{"a": true}},
			"203.0.113.70": {IP: "203.0.113.70", Requests: 10, LastAt: now, Sites: map[string]bool{"a": true}}, // 未超阈值
			"10.1.2.3":     {IP: "10.1.2.3", Requests: 9000, LastAt: now, Sites: map[string]bool{"a": true}}, // 内网绝不自动封
		}, 1000, 1
	}

	cfg := defaultBlockAutoBanConfig()
	cfg.Enabled = true
	cfg.MaxRequests = 600
	cfg.IPv4Prefix = 28 // 网段粒度封禁
	cfg.DurationMinutes = 120
	res := runBlockAutoBan(cfg, true)
	if created, _ := res["created"].(int); created != 1 {
		t.Fatalf("自动封禁应只新增 1 个网段目标（已封跳过、未超阈值跳过、内网跳过），实际: %v", res)
	}
	rows := []IPBlockEntry{}
	db.Order("id ASC").Find(&rows)
	if len(rows) != 2 {
		t.Fatalf("数据库应共 2 条记录: %+v", rows)
	}
	autoRow := rows[1]
	if autoRow.Address != "203.0.113.48/28" || autoRow.Source != blockSourceLabelLogAuto || autoRow.ExpiresAt == nil {
		t.Fatalf("自动封禁网段粒度/来源/到期时间异常: %+v", autoRow)
	}
	manualRow := rows[0]
	if manualRow.ExpiresAt != nil {
		t.Fatalf("已有永久封禁不得被自动策略改成限时: %+v", manualRow)
	}
}
