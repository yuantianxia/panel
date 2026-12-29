package firewall

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type nftMockState struct {
	mu           sync.Mutex
	tables       bool
	chains       map[string]string
	v4           []string
	v6           []string
	batchCalls   []string
	singleCalls  []string
	ufwMutations []string
	chainDeletes []string
}

func (s *nftMockState) handle(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	joined := strings.Join(args, " ")
	switch name {
	case "ufw":
		if joined == "--version" {
			return "ufw 0.36", 0, nil
		}
		if joined == "status" {
			return "Status: active", 0, nil
		}
		s.ufwMutations = append(s.ufwMutations, joined)
		return "Rule added", 0, nil
	case "iptables", "ip6tables":
		if joined == "-S" {
			return "-P INPUT ACCEPT", 0, nil
		}
		if len(args) > 1 && args[0] == "-C" {
			return "", 0, nil
		}
		return "", 0, nil
	case "nft":
		switch {
		case joined == "list tables":
			if !s.tables {
				return "", 1, fmt.Errorf("nft missing")
			}
			return "table inet filter", 0, nil
		case joined == "list table inet "+nftBlockTable:
			return "table inet " + nftBlockTable, 0, nil
		case strings.HasPrefix(joined, "list chain "):
			parts := strings.Fields(joined)
			ch := parts[len(parts)-1]
			if body, ok := s.chains[ch]; ok {
				return body, 0, nil
			}
			return "", 1, fmt.Errorf("no such chain")
		case strings.HasPrefix(joined, "add chain "):
			parts := strings.Fields(joined)
			s.chains[parts[4]] = "hook " + parts[7]
			return "", 0, nil
		case strings.HasPrefix(joined, "add rule "):
			parts := strings.Fields(joined)
			ch := parts[4]
			s.chains[ch] += "\nrule: " + joined
			return "", 0, nil
		case strings.HasPrefix(joined, "list set "):
			parts := strings.Fields(joined)
			set := parts[len(parts)-1]
			els := s.v4
			if set == "block_v6" {
				els = s.v6
			}
			if len(els) == 0 {
				return "table inet " + nftBlockTable + " {\n\tset " + set + " {\n\t\ttype ipv4_addr\n\t\tflags interval\n\t}\n}", 0, nil
			}
			return "set " + set + " {\n\t\telements = { " + strings.Join(els, ", ") + " }\n\t}", 0, nil
		case strings.HasPrefix(joined, "add element "):
			parts := strings.Split(joined, "{")
			set := strings.Fields(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(parts[0]), "add element inet "+nftBlockTable)))[0]
			list := strings.Split(strings.TrimSpace(strings.TrimSuffix(parts[1], "}")), ",")
			for _, e := range list {
				e = strings.TrimSpace(e)
				if e == "" {
					continue
				}
				if set == "block_v4" {
					s.v4 = append(s.v4, e)
				} else {
					s.v6 = append(s.v6, e)
				}
			}
			if strings.Contains(joined, ",") {
				s.batchCalls = append(s.batchCalls, joined)
			} else {
				s.singleCalls = append(s.singleCalls, joined)
			}
			return "", 0, nil
		case strings.HasPrefix(joined, "get element "):
			return "", 1, fmt.Errorf("not found")
		case strings.HasPrefix(joined, "delete element "):
			return "", 0, nil
		}
		return "", 0, nil
	}
	return "", 0, nil
}

func TestBlocklistPrefersNftOverActiveUfw(t *testing.T) {
	db := setupBlocklistTestDB(t)
	st := &nftMockState{tables: true, chains: map[string]string{}}
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	runFirewall = st.handle
	resetDetect()
	t.Cleanup(resetDetect)

	r := gin.New()
	r.POST("/blocklist", addIPBlocklist)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/blocklist", strings.NewReader(`{"addresses":["203.0.113.0/24","2001:db8:abcd::/48"]}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "198.51.100.200:12345"
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"created":2`) {
		t.Fatalf("拉黑失败: %s", w.Body.String())
	}

	var rows []IPBlockEntry
	db.Order("id ASC").Find(&rows)
	if len(rows) != 2 || rows[0].Backend != blockBackendNft || rows[1].Backend != blockBackendNft {
		t.Fatalf("ufw 激活时也应优先使用原生 nftables: %+v", rows)
	}
	st.mu.Lock()
	ufwMut := append([]string(nil), st.ufwMutations...)
	v4, v6 := append([]string(nil), st.v4...), append([]string(nil), st.v6...)
	chainIn := st.chains["input"]
	chainFw := st.chains["forward"]
	st.mu.Unlock()
	if len(ufwMut) != 0 {
		t.Fatalf("原生 nft 可用时不应写 ufw 规则，实际: %v", ufwMut)
	}
	if !strings.Contains(strings.Join(v4, " "), "203.0.113.0/24") || !strings.Contains(strings.Join(v6, " "), "2001:db8:abcd::/48") {
		t.Fatalf("nft 集合元素缺失: v4=%v v6=%v", v4, v6)
	}
	if !strings.Contains(chainIn, "@block_v4") || !strings.Contains(chainFw, "@block_v4") || !strings.Contains(chainFw, "@block_v6") {
		t.Fatalf("nft 链必须同时包含 input/forward 的 v4+v6 规则: in=%q fw=%q", chainIn, chainFw)
	}
}

func TestNftInfraRepairsFlushedChains(t *testing.T) {
	st := &nftMockState{tables: true, chains: map[string]string{
		"input":   "chain input {\n type filter hook input priority -150;\n}\n",
		"forward": "chain forward {\n type filter hook forward priority -150;\n ip saddr @block_v4 drop\n}\n",
	}}
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	runFirewall = st.handle

	if err := ensureNftBlockInfra(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(st.chains["input"], "@block_v4") || !strings.Contains(st.chains["input"], "@block_v6") {
		t.Fatalf("缺失规则的 input 链未被补齐: %q", st.chains["input"])
	}
	if strings.Count(st.chains["forward"], "rule:") != 1 {
		t.Fatalf("forward 链只应补缺失的 @block_v6，不应重复加 @block_v4: %q", st.chains["forward"])
	}
}

func TestBlocklistSyncMigratesLegacyUfwAndBatches(t *testing.T) {
	db := setupBlocklistTestDB(t)
	for _, e := range []IPBlockEntry{
		{Address: "74.7.227.0/24", Family: "ipv4", Backend: blockBackendUfw},
		{Address: "20.0.0.0/8", Family: "ipv4", Backend: blockBackendUfw},
		{Address: "2a03:2880::/32", Family: "ipv6", Backend: blockBackendNft},
	} {
		if err := db.Create(&e).Error; err != nil {
			t.Fatal(err)
		}
	}
	// 2a03:2880::/32 已经在 nft 集合里，不应重复下发；2 条 ufw 记录应合并成一次批量 nft add。
	st := &nftMockState{tables: true, chains: map[string]string{}, v6: []string{"2a03:2880::/32"}}
	st.chains["input"] = "ip saddr @block_v4 drop ip6 saddr @block_v6 drop"
	st.chains["forward"] = "ip saddr @block_v4 drop ip6 saddr @block_v6 drop"
	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	runFirewall = st.handle
	resetDetect()
	t.Cleanup(resetDetect)

	r := gin.New()
	r.POST("/blocklist/sync", syncIPBlocklist)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/blocklist/sync", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"migrated":2`) {
		t.Fatalf("同步迁移响应异常: %s", w.Body.String())
	}
	rows := []IPBlockEntry{}
	db.Find(&rows)
	for _, row := range rows {
		if row.Backend != blockBackendNft {
			t.Fatalf("迁移后 backend 应为 nftables: %+v", row)
		}
	}
	st.mu.Lock()
	batches := append([]string(nil), st.batchCalls...)
	singles := append([]string(nil), st.singleCalls...)
	st.mu.Unlock()
	if len(batches) != 1 || !strings.Contains(batches[0], "74.7.227.0/24") || !strings.Contains(batches[0], "20.0.0.0/8") {
		t.Fatalf("应一次性批量下发 2 个缺失 v4 网段: batches=%v singles=%v", batches, singles)
	}
	if len(singles) != 0 {
		t.Fatalf("已存在于集合的 IPv6 不应重复下发，也不应有单条回退: %v", singles)
	}
}

func setupNginxDirForTest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf.d")
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	inc := filepath.ToSlash(confDir) + "/*.conf"
	conf := "events {}\nhttp {\n    include " + filepath.ToSlash(filepath.Join(dir, "mime.types")) + ";\n    include " + inc + ";\n}\nstream {\n    include /tmp/should-not-pick/*.conf;\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "nginx.conf"), []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestNginxBlocklistWriteReloadRollbackAndCleanup(t *testing.T) {
	db := setupBlocklistTestDB(t)
	dir := setupNginxDirForTest(t)
	confPath := filepath.Join(dir, "nginx.conf")
	blockFile := filepath.Join(dir, "conf.d", nginxBlockFileName)

	oldRunner := runFirewall
	t.Cleanup(func() { drainLegacyCleanup(); runFirewall = oldRunner })
	testFailNginxT := false
	reloads := 0
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		joined := strings.Join(args, " ")
		switch name {
		case "nginx":
			if joined == "-V" {
				return "nginx version: nginx/1.26.0\nconfigure arguments: --prefix=/etc/nginx --conf-path=" + filepath.ToSlash(confPath), 0, nil
			}
			if strings.HasPrefix(joined, "-t") {
				if testFailNginxT {
					return "nginx: [emerg] invalid directive", 1, fmt.Errorf("exit 1")
				}
				return "", 0, nil
			}
			if joined == "-s reload" {
				reloads++
				return "", 0, nil
			}
		case "systemctl":
			if joined == "reload nginx" {
				reloads++
				return "", 0, nil
			}
			return "", 1, fmt.Errorf("inactive")
		}
		return "", 1, fmt.Errorf("not found")
	}

	db.Create(&IPBlockEntry{Address: "74.7.227.0/24", Family: "ipv4", Backend: blockBackendNft})
	db.Create(&IPBlockEntry{Address: "2a03:2880::/32", Family: "ipv6", Backend: blockBackendNft})
	// 构造一条异常历史数据，渲染时必须被安全过滤，不能污染 nginx 配置。
	db.Create(&IPBlockEntry{Address: "127.0.0.1", Family: "ipv4", Backend: blockBackendNft})

	st := syncNginxBlocklist()
	if !st.Supported || !st.Active || st.Entries != 2 || st.Error != "" {
		t.Fatalf("首次同步 Nginx L7 失败: %+v", st)
	}
	data, _ := os.ReadFile(blockFile)
	text := string(data)
	if !strings.Contains(text, "deny 74.7.227.0/24;") || !strings.Contains(text, "deny 2a03:2880::/32;") || strings.Contains(text, "127.0.0.1") {
		t.Fatalf("Nginx deny 文件内容不符: %s", text)
	}
	if reloads != 1 {
		t.Fatalf("首次写入应触发 1 次 reload，实际 %d", reloads)
	}

	// 内容未变：幂等跳过，不重复 reload。
	st = syncNginxBlocklist()
	if reloads != 1 || !st.Active {
		t.Fatalf("内容未变化不应重复 reload: reloads=%d st=%+v", reloads, st)
	}

	// nginx -t 失败：新内容被回滚成旧内容，磁盘上绝不留坏配置。
	testFailNginxT = true
	db.Create(&IPBlockEntry{Address: "192.0.2.55", Family: "ipv4", Backend: blockBackendNft})
	st = syncNginxBlocklist()
	testFailNginxT = false
	if st.Error == "" || !strings.Contains(st.Error, "已回滚") {
		t.Fatalf("nginx -t 失败应返回回滚错误: %+v", st)
	}
	after, _ := os.ReadFile(blockFile)
	if string(after) != text {
		t.Fatalf("回滚后文件内容应恢复为旧内容，实际:\n%s", after)
	}
	if reloads != 1 {
		t.Fatalf("校验失败回滚后不应 reload 坏配置，实际 reloads=%d", reloads)
	}

	// 清空黑名单：托管文件应被自动删除并 reload。
	db.Exec("DELETE FROM ip_block_entries")
	st = syncNginxBlocklist()
	if st.Active || st.Entries != 0 || st.Error != "" {
		t.Fatalf("清空黑名单后 Nginx 文件应移除: %+v", st)
	}
	if _, err := os.Stat(blockFile); !os.IsNotExist(err) {
		t.Fatalf("黑名单清空后托管文件仍存在: %v", err)
	}
	if reloads != 2 {
		t.Fatalf("清空黑名单后应 reload 生效，实际 reloads=%d", reloads)
	}

	// 同名非托管文件拒绝覆盖。
	foreign := "# user own config\ndeny 1.2.3.4;\n"
	_ = os.WriteFile(blockFile, []byte(foreign), 0o644)
	st = syncNginxBlocklist()
	if st.Error == "" || !strings.Contains(st.Error, "拒绝覆盖") {
		t.Fatalf("非托管同名文件应拒绝覆盖: %+v", st)
	}
	got, _ := os.ReadFile(blockFile)
	if string(got) != foreign {
		t.Fatalf("非托管文件内容被篡改: %s", got)
	}
}
