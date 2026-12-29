package firewall

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func drainLegacyCleanup() {
	legacyCleanupMu.Lock()
	legacyCleanupMu.Unlock()
}

func setupBlocklistTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&IPBlockEntry{}, &FirewallRule{}); err != nil {
		t.Fatal(err)
	}
	oldDB := dbh
	dbh = db
	t.Cleanup(func() { dbh = oldDB })
	return db
}

func TestNormalizeBlockTarget(t *testing.T) {
	cases := map[string][2]string{
		"203.0.113.9":       {"203.0.113.9", "ipv4"},
		"192.168.1.7/24":    {"192.168.1.0/24", "ipv4"},
		"2001:DB8::0001":    {"2001:db8::1", "ipv6"},
		"2001:db8::1234/64": {"2001:db8::/64", "ipv6"},
	}
	for in, want := range cases {
		addr, fam, err := normalizeBlockTarget(in)
		if err != nil || addr != want[0] || fam != want[1] {
			t.Fatalf("normalizeBlockTarget(%q) = %q, %q, %v; want %v", in, addr, fam, err, want)
		}
	}
	invalid := []string{
		"", "not-an-ip", "999.1.1.1", "1.2.3.4/33", "2001:db8::/129",
		"0.0.0.0/0", "::/0", "127.0.0.1", "::1", "127.0.0.0/8", "::1/128",
		"224.0.0.1", "0.0.0.0", "2001:db8::1; rm -rf /", "1.2.3.4 5.6.7.8", "fe80::1%eth0",
	}
	for _, s := range invalid {
		if _, _, err := normalizeBlockTarget(s); err == nil {
			t.Fatalf("非法封禁目标 %q 应被拒绝", s)
		}
	}
}

func TestValidateBlockTargetSelfProtection(t *testing.T) {
	if _, _, err := validateBlockTarget("203.0.113.0/24", "203.0.113.44"); err == nil || !strings.Contains(err.Error(), "当前登录") {
		t.Fatalf("包含当前登录 IP 的网段必须拦截: %v", err)
	}
	if _, _, err := validateBlockTarget("2001:db8::/32", "2001:db8::9"); err == nil {
		t.Fatal("IPv6 网段包含当前登录 IP 必须拦截")
	}
	if _, _, err := validateBlockTarget("2001:db8:1::/48", "2001:db8::9"); err != nil {
		t.Fatalf("不包含当前登录 IP 的网段应放行: %v", err)
	}
}

func TestDualProtocolApplyAndRemoveUfwIPv6(t *testing.T) {
	old := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = old })
	var calls [][]string
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		calls = append(calls, append([]string{name}, args...))
		return "", 0, nil
	}
	r := &FirewallRule{Protocol: "tcp+udp", Ports: "80,443,9000-9001", Source: "2001:db8::/32", Action: "accept", Direction: "in", Remark: "dual"}
	cmds, err := applyRule(r, "ufw")
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 4 {
		t.Fatalf("2 组端口（单端口组+范围组）× 2 协议应生成 4 条 ufw 记录，实际 %d", len(cmds))
	}
	// ufw 删除参数不应携带 comment（ufw delete 语法不接受 comment）
	calls = nil
	if err := removeRuleWithTool(r, "ufw", true); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 4 {
		t.Fatalf("删除应执行 4 条 ufw delete，实际 %d", len(calls))
	}
	for _, c := range calls {
		if !reflect.DeepEqual(c[:2], []string{"ufw", "delete"}) {
			t.Fatalf("非删除命令: %v", c)
		}
		for _, a := range c {
			if a == "comment" || a == "dual" {
				t.Fatalf("ufw delete 不应携带 comment: %v", c)
			}
		}
	}
}

func TestDualProtocolRollbackOnPartialFailure(t *testing.T) {
	old := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = old })
	var calls []string
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		joined := strings.Join(append([]string{name}, args...), " ")
		calls = append(calls, joined)
		if strings.Contains(joined, "proto udp") {
			return "bad udp", 1, fmt.Errorf("exit 1")
		}
		return "", 0, nil
	}
	r := &FirewallRule{Protocol: "tcp+udp", Ports: "53", Action: "accept", Direction: "in", Source: "198.51.100.7"}
	cmds, err := applyRule(r, "ufw")
	if err == nil || len(cmds) != 0 {
		t.Fatalf("双协议部分失败应整体报错且不返回记录: %v %v", cmds, err)
	}
	foundRollback := false
	for _, c := range calls {
		if strings.HasPrefix(c, "ufw delete allow from 198.51.100.7 to any port 53 proto tcp") {
			foundRollback = true
		}
	}
	if !foundRollback {
		t.Fatalf("UDP 失败后应回滚已下发的 TCP 规则，实际调用: %v", calls)
	}
}

func TestDualProtocolFirewalldOnceReload(t *testing.T) {
	old := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = old })
	calls := 0
	reloads := 0
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		if name == "firewall-cmd" {
			if len(args) == 1 && args[0] == "--reload" {
				reloads++
			} else {
				calls++
				if !strings.Contains(args[len(args)-1], "protocol=tcp") && !strings.Contains(args[len(args)-1], "protocol=udp") {
					t.Errorf("缺少协议字段: %v", args)
				}
			}
		}
		return "", 0, nil
	}
	r := &FirewallRule{Protocol: "tcp+udp", Ports: "443", Source: "2001:db8::1", Action: "deny", Direction: "in"}
	if _, err := applyRule(r, "firewalld"); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || reloads != 1 {
		t.Fatalf("firewalld 双协议应下发 2 条 rich rule 并仅 reload 1 次，实际 calls=%d reloads=%d", calls, reloads)
	}
}

func TestBlocklistUfwIPv4AndIPv6Lifecycle(t *testing.T) {
	db := setupBlocklistTestDB(t)
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	resetDetect()
	t.Cleanup(resetDetect)
	var ufwCalls []string
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		if name == "nft" || name == "iptables" || name == "ip6tables" {
			return "", 1, fmt.Errorf("not installed")
		}
		if name == "ufw" && len(args) == 1 && args[0] == "--version" {
			return "ufw 0.36", 0, nil
		}
		if name == "ufw" && len(args) == 1 && args[0] == "status" {
			return "Status: active", 0, nil
		}
		if name == "ufw" {
			ufwCalls = append(ufwCalls, strings.Join(args, " "))
		}
		return "", 0, nil
	}
	r := gin.New()
	r.POST("/blocklist", addIPBlocklist)
	r.DELETE("/blocklist/:id", delIPBlocklist)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/blocklist", strings.NewReader(`{"addresses":["203.0.113.10","2001:db8::5/128"],"remark":"扫描器"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.200:12345"
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("封禁失败: %s", w.Body.String())
	}
	var body struct {
		Code int `json:"code"`
		Data struct {
			Created int `json:"created"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Code != 0 || body.Data.Created != 2 {
		t.Fatalf("响应异常: %s", w.Body.String())
	}
	var rows []IPBlockEntry
	db.Order("id ASC").Find(&rows)
	if len(rows) != 2 || rows[0].Backend != "ufw" || rows[1].Family != "ipv6" {
		t.Fatalf("入库记录异常: %+v", rows)
	}
	if !reflect.DeepEqual(ufwCalls, []string{
		"insert 1 deny from 203.0.113.10 to any",
		"insert 1 deny from 2001:db8::5/128 to any",
	}) {
		t.Fatalf("ufw 封禁命令异常: %v", ufwCalls)
	}

	ufwCalls = nil
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/blocklist/%d", rows[0].ID), nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("解封失败: %s", w.Body.String())
	}
	if !reflect.DeepEqual(ufwCalls, []string{"delete deny from 203.0.113.10 to any"}) {
		t.Fatalf("ufw 解封命令异常: %v", ufwCalls)
	}
}

func TestBlocklistPreflightRejectsSelfBeforeAnyCommand(t *testing.T) {
	db := setupBlocklistTestDB(t)
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	mutating := 0
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		if strings.Join(args, " ") == "--version" {
			return "ufw 0.36", 0, nil
		}
		if name == "ufw" {
			mutating++
		}
		return "", 0, nil
	}
	r := gin.New()
	r.POST("/blocklist", addIPBlocklist)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/blocklist", strings.NewReader(`{"addresses":["203.0.113.10","198.51.100.0/24"]}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.77:5555"
	r.ServeHTTP(w, req)
	if mutating != 0 {
		t.Fatalf("整批预检失败不得执行任何封禁命令，实际执行 %d 条", mutating)
	}
	var count int64
	db.Model(&IPBlockEntry{}).Count(&count)
	if count != 0 {
		t.Fatalf("预检失败不应写库，实际 %d 条", count)
	}
}

func TestBlocklistNftablesFallback(t *testing.T) {
	db := setupBlocklistTestDB(t)
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	resetDetect()
	t.Cleanup(resetDetect)
	tableCreated := false
	var addedElements, deletedElements []string
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		joined := strings.Join(args, " ")
		if name == "ufw" || name == "firewall-cmd" {
			return "", 1, fmt.Errorf("not installed")
		}
		if name == "nft" {
			switch {
			case joined == "list tables":
				return "table inet filter", 0, nil
			case joined == "list table inet "+nftBlockTable:
				if tableCreated {
					return "table inet " + nftBlockTable, 0, nil
				}
				return "", 1, fmt.Errorf("No such file or directory")
			case joined == "add table inet "+nftBlockTable:
				tableCreated = true
				return "", 0, nil
			case strings.HasPrefix(joined, "list set ") || strings.HasPrefix(joined, "list chain "):
				return "", 1, fmt.Errorf("not found")
			case strings.HasPrefix(joined, "add element "):
				addedElements = append(addedElements, joined)
				return "", 0, nil
			case strings.HasPrefix(joined, "delete element "):
				deletedElements = append(deletedElements, joined)
				return "", 0, nil
			}
		}
		return "", 0, nil
	}
	r := gin.New()
	r.POST("/blocklist", addIPBlocklist)
	r.DELETE("/blocklist/:id", delIPBlocklist)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/blocklist", strings.NewReader(`{"address":"2001:db8::dead","remark":"v6 攻击源"}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("nft 兜底封禁失败: %s", w.Body.String())
	}
	var entry IPBlockEntry
	if err := db.First(&entry).Error; err != nil {
		t.Fatal(err)
	}
	if entry.Backend != blockBackendNft || entry.Family != "ipv6" {
		t.Fatalf("应使用 nftables ipv6 后端: %+v", entry)
	}
	if len(addedElements) == 0 || !strings.Contains(addedElements[len(addedElements)-1], "block_v6 { 2001:db8::dead }") {
		t.Fatalf("应向 block_v6 集合写入地址，实际: %v", addedElements)
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/blocklist/%d", entry.ID), nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || len(deletedElements) == 0 {
		t.Fatalf("nft 解封失败: %s deletes=%v", w.Body.String(), deletedElements)
	}
}

func TestCloudIPv6Helpers(t *testing.T) {
	if c4, c6 := tencentCIDRBlocks("2001:db8::/32"); c4 != "" || c6 != "2001:db8::/32" {
		t.Fatalf("腾讯云 IPv6 来源应写入 Ipv6CidrBlock: %q %q", c4, c6)
	}
	if c4, c6 := tencentCIDRBlocks(""); c4 != "0.0.0.0/0" || c6 != "" {
		t.Fatalf("空来源默认 IPv4 全网段: %q %q", c4, c6)
	}
	if cloudEthertype("2001:db8::1") != "IPv6" || cloudEthertype("10.0.0.1") != "IPv4" || cloudEthertype("") != "IPv4" {
		t.Fatal("ethertype 推断异常")
	}
}
