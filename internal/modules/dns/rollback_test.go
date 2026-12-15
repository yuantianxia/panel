package dns

// 3.4-3 验收：接入切换失败补偿——恢复旧记录失败必须如实反馈（全部恢复/
// 部分恢复/全部未恢复三态，未恢复项明确列出），恢复成功后重查服务商记录
// 确认落位；模拟新建与补偿都失败时页面消息明确列出未恢复项。

import (
	"fmt"
	"strings"
	"testing"
)

// failingProvider 内存服务商失败注入：CreateRecord 按 value 命中即失败
//（value 区分「新建失败」与「旧记录恢复成功」——同名记录靠值区分场景）。
type failingProvider struct {
	*memoryProvider
	failValue map[string]bool
}

func (p *failingProvider) CreateRecord(zone, sub, typ, value string, ttl int) (string, error) {
	if p.failValue[value] {
		return "", fmt.Errorf("injected create failure for value %s", value)
	}
	return p.memoryProvider.CreateRecord(zone, sub, typ, value, ttl)
}

func TestRestoreRecordsReportsFailures(t *testing.T) {
	// failValue 按记录值拦截：两条 removed 值不同（www/api）才可分别注入。
	p := &failingProvider{memoryProvider: &memoryProvider{zones: []Zone{{Name: "example.com"}}},
		failValue: map[string]bool{"cdn2.example.com": true}}
	m := New(dnsTestDB(t), "")
	removed := []Record{
		{ID: "1", Name: "www.example.com", Type: "CNAME", Value: "cdn.example.com", TTL: 600},
		{ID: "2", Name: "api.example.com", Type: "CNAME", Value: "cdn2.example.com", TTL: 600},
	}
	restored, failed := m.restoreRecords(p, "memory", "site", "example.com", removed)
	if restored != 1 || len(failed) != 1 {
		t.Fatalf("want 1 restored + 1 failed, got %d/%v", restored, failed)
	}
	if !strings.Contains(failed[0], "api.example.com") {
		t.Fatalf("失败明细应含未恢复记录名: %v", failed)
	}
	// 部分恢复三态拼接。
	if msg := rollbackMessage("CNAME", 1, failed); !strings.Contains(msg, "部分旧 CNAME 解析未恢复") || !strings.Contains(msg, "api.example.com") {
		t.Fatalf("partial message: %s", msg)
	}
	// 全部失败三态拼接（两条值都拦截）。
	p2 := &failingProvider{memoryProvider: &memoryProvider{zones: []Zone{{Name: "example.com"}}},
		failValue: map[string]bool{"cdn.example.com": true, "cdn2.example.com": true}}
	restored2, failed2 := m.restoreRecords(p2, "memory", "site", "example.com", removed)
	if msg := rollbackMessage("CNAME", restored2, failed2); restored2 != 0 || len(failed2) != 2 || !strings.Contains(msg, "未能恢复") {
		t.Fatalf("total-failure message: restored=%d failed=%v msg=%s", restored2, failed2, msg)
	}
	// 全部恢复：复核重查服务商记录已落位。
	p3 := &failingProvider{memoryProvider: &memoryProvider{zones: []Zone{{Name: "example.com"}}}}
	restored3, failed3 := m.restoreRecords(p3, "memory", "site", "example.com", removed)
	if restored3 != 2 || len(failed3) != 0 {
		t.Fatalf("full restore: %d/%v", restored3, failed3)
	}
	recs, _ := p3.ListRecords("example.com")
	if len(recs) != 2 {
		t.Fatalf("恢复后服务商记录数 = %d, want 2", len(recs))
	}
}

// TestResolveForSiteSyncRollbackAllFailed 模拟新建失败 + 补偿同样失败
//（同名记录重建被拒，靠 value 区分：新建 A 的 IP 值被拦截、旧 CNAME 的
// CDN 值也被拦截）：页面消息明确列出未恢复项，不得拼接"已回滚"。
func TestResolveForSiteSyncRollbackAllFailed(t *testing.T) {
	p := &failingProvider{memoryProvider: &memoryProvider{zones: []Zone{{Name: "example.com"}}},
		failValue: map[string]bool{"1.2.3.4": true, "cdn-old.example.com": true}}
	// 预置旧 CNAME（接入前原记录）。
	pre := &memoryProvider{zones: p.zones}
	if _, err := pre.CreateRecord("example.com", "svc", "CNAME", "cdn-old.example.com", 600); err != nil {
		t.Fatal(err)
	}
	p.records = pre.records
	p.next = pre.next

	db := dnsTestDB(t)
	db.Create(&DnsAccount{Name: "mem", Provider: "memory"})
	m := New(db, "")
	m.testProvider = p
	m.testIP = "1.2.3.4"

	items := m.resolveForSiteSync(1, "site", []string{"svc.example.com"})
	failedItem := failedResolveItem(items)
	if failedItem == nil {
		t.Fatalf("新建失败应包含 failed 项: %+v", items)
	}
	msg := failedItem.Message
	if strings.Contains(msg, "已回滚恢复") {
		t.Fatalf("补偿失败不得拼接已回滚: %s", msg)
	}
	if !strings.Contains(msg, "需人工核对") || !strings.Contains(msg, "svc.example.com") {
		t.Fatalf("消息应列出未恢复项: %s", msg)
	}
	// 补偿失败的旧记录不在服务商中（未被重建）。
	recs, _ := p.ListRecords("example.com")
	for _, rec := range recs {
		if rec.Type == "CNAME" {
			t.Fatalf("补偿失败的旧 CNAME 不应存在: %+v", rec)
		}
	}
}

// failedResolveItem 取解析结果中失败的最终项（跳过清理产生的 delete success）。
func failedResolveItem(items []ResolveItem) *ResolveItem {
	for i := range items {
		if items[i].Status == "failed" {
			return &items[i]
		}
	}
	return nil
}

// TestResolveForSiteSyncRollbackFull 全链路全部恢复：新建 A 失败、旧 CNAME
// 原样回到服务商，消息如实说明恢复条数（变更后重查确认）。
func TestResolveForSiteSyncRollbackFull(t *testing.T) {
	p := &failingProvider{memoryProvider: &memoryProvider{zones: []Zone{{Name: "example.com"}}},
		failValue: map[string]bool{"1.2.3.4": true}} // 仅新建 A 失败，旧 CNAME 值不被拦截
	pre := &memoryProvider{zones: p.zones}
	if _, err := pre.CreateRecord("example.com", "svc", "CNAME", "cdn-old.example.com", 600); err != nil {
		t.Fatal(err)
	}
	p.records = pre.records
	p.next = pre.next

	db := dnsTestDB(t)
	db.Create(&DnsAccount{Name: "mem", Provider: "memory"})
	m := New(db, "")
	m.testProvider = p
	m.testIP = "1.2.3.4"

	items := m.resolveForSiteSync(1, "site", []string{"svc.example.com"})
	failedItem := failedResolveItem(items)
	if failedItem == nil {
		t.Fatalf("新建失败应包含 failed 项: %+v", items)
	}
	msg := failedItem.Message
	if !strings.Contains(msg, "已回滚恢复旧 CNAME 解析 1 条") {
		t.Fatalf("全部恢复消息应说明条数: %s", msg)
	}
	// 变更后重查服务商记录：旧 CNAME 已落位。
	recs, _ := p.ListRecords("example.com")
	found := false
	for _, rec := range recs {
		if rec.Type == "CNAME" && rec.Name == "svc.example.com" && rec.Value == "cdn-old.example.com" {
			found = true
		}
	}
	if !found {
		t.Fatalf("旧 CNAME 应已恢复到服务商: %+v", recs)
	}
}