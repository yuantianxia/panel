package audit

// 3.1 回归：锁外倒序分块扫描（reverseScanLines）、游标分页（跨天 resume 无
// 重复无遗漏）、扫描期间追加不被阻塞（写操作与查询解耦）。

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cnb.cool/hanyuxin/panel/internal/ipinfo"
)

// writeAuditLog 手写审计 JSONL 文件（绕过 append，固定 ID 与天数）。
func writeAuditLog(t *testing.T, m *Module, day string, ids []int64) string {
	t.Helper()
	if err := os.MkdirAll(m.auditDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, id := range ids {
		e := auditEntry{ID: id, Time: day + " 10:00:00", Username: "admin", Method: "POST", Path: fmt.Sprintf("/api/x/%d", id), Action: "op", IP: "10.0.0.1", Status: 200}
		raw, _ := json.Marshal(e)
		b.Write(raw)
		b.WriteByte('\n')
	}
	path := filepath.Join(m.auditDir(), "audit-"+day+".log")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReverseScanLinesReverseAndChunked(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.log")
	// 10000 行 × 24 字节 ≈ 240KB，跨越 4 个 64KB 块，验证跨块拼接。
	var b strings.Builder
	for i := 0; i < 10000; i++ {
		fmt.Fprintf(&b, "line-%05d-0123456789\n", i)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	st, _ := f.Stat()
	var got []string
	pos, finished := reverseScanLines(f, st.Size(), func(line []byte) bool {
		got = append(got, string(line))
		return true
	})
	if !finished || pos != 0 {
		t.Fatalf("want finished scan at 0, got pos=%d finished=%v", pos, finished)
	}
	if len(got) != 10000 || got[0] != "line-09999-0123456789" || got[len(got)-1] != "line-00000-0123456789" {
		t.Fatalf("want 10000 reverse lines, got %d (first=%q last=%q)", len(got), got[0], got[len(got)-1])
	}
}

func TestReverseScanLinesSkipsDamagedLines(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "damaged.log")
	content := "{\"id\":1}\n" + strings.Repeat("x", 13000) + "\n\n" + "{\"id\":2}\n" + "half-line-no-newline"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(path)
	defer f.Close()
	var got []string
	reverseScanLines(f, int64(len(content)), func(line []byte) bool {
		got = append(got, string(line))
		return true
	})
	// 产出顺序：half-line（损坏 JSON 由上层跳过）→ {"id":2} → {"id":1}；
	// 空行与超长行（13000 > maxBodyCapture+4096）丢弃。
	if len(got) != 3 || got[1] != "{\"id\":2}" || got[2] != "{\"id\":1}" {
		t.Fatalf("unexpected lines: %q", got)
	}
}

func TestReverseScanLinesStopsAndResumes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "r.log")
	var b strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&b, "line-%04d\n", i)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(path)
	defer f.Close()
	var got []string
	pos, finished := reverseScanLines(f, int64(len(b.String())), func(line []byte) bool {
		got = append(got, string(line))
		return len(got) < 3
	})
	if finished || len(got) != 3 || got[0] != "line-0099" {
		t.Fatalf("want stop after 3 reverse lines, got %d finished=%v", len(got), finished)
	}
	// 从 pos 续读：停止行（line-0097）在 resume 时重新出现（已产出、未消费语义），
	// 更晚的行（99/98）不再出现。
	got2 := []string{}
	reverseScanLines(f, pos, func(line []byte) bool {
		got2 = append(got2, string(line))
		return true
	})
	if len(got2) != 98 || got2[0] != "line-0097" || got2[len(got2)-1] != "line-0000" {
		t.Fatalf("want 98 resumed lines (first=%q last=%q), got %d", got2[0], got2[len(got2)-1], len(got2))
	}
}

func TestScanAuditCursorPaginationNoOverlap(t *testing.T) {
	m := New(nil, t.TempDir())
	writeAuditLog(t, m, "2026-12-14", []int64{1, 2, 3, 4, 5})
	writeAuditLog(t, m, "2026-12-15", []int64{6, 7, 8, 9, 10})
	// 游标分页 size=3，与全量 forEach 对比：无重复、无遗漏、顺序一致。
	var all []int64
	m.forEach("", "", "", func(e auditEntry) bool {
		all = append(all, e.ID)
		return true
	})
	var paged []int64
	var cur *auditCursor
	for round := 0; round < 10; round++ {
		var batch []int64
		cur2, hasMore := m.scanAudit("", "", "", cur, func(e auditEntry) bool {
			if len(batch) >= 3 {
				return false
			}
			batch = append(batch, e.ID)
			return true
		})
		paged = append(paged, batch...)
		cur = &cur2
		if !hasMore {
			break
		}
	}
	if len(paged) != len(all) {
		t.Fatalf("paged %d ids, want %d", len(paged), len(all))
	}
	for i := range all {
		if paged[i] != all[i] {
			t.Fatalf("page mismatch at %d: got %v, want %v", i, paged, all)
		}
	}
	if all[0] != 10 || all[len(all)-1] != 1 {
		t.Fatalf("want reverse order (newest first), got %v", all)
	}
}

// TestAppendNotBlockedByScan 复现 3.1 场景：扫描回调暂停期间并发追加不被
// dataMu 阻塞（旧实现锁内全量遍历，append 需等待遍历结束）。
func TestAppendNotBlockedByScan(t *testing.T) {
	m := New(nil, t.TempDir())
	for i := 0; i < 50; i++ {
		m.append(auditEntry{Method: "POST", Path: "/api/x", IP: "10.0.0.1", Status: 200})
	}
	scanned := 0
	slowed := make(chan struct{})
	done := make(chan struct{})
	go func() {
		m.forEach("", "", "", func(e auditEntry) bool {
			scanned++
			if scanned == 20 {
				close(slowed) // 通知追加方发起
				time.Sleep(200 * time.Millisecond)
			}
			return true
		})
		close(done)
	}()
	<-slowed
	appended := make(chan struct{})
	go func() {
		m.append(auditEntry{Method: "POST", Path: "/api/new-during-scan", Status: 200})
		close(appended)
	}()
	// 追加必须在扫描仍在进行时完成（解耦验证：旧实现会阻塞到遍历结束）。
	select {
	case <-appended:
	case <-time.After(150 * time.Millisecond):
		t.Fatal("append was blocked by the in-progress scan")
	}
	<-done
	if scanned < 50 {
		t.Fatalf("scan saw %d records, want >=50", scanned)
	}
}

func TestIPWarmupIntegration(t *testing.T) {
	// Warmup 由 withIPLocations 后台调用（并发≤4 由 ipinfo 包内测试覆盖），
	// 此处验证 audit 列表填充路径对内网 IP 即时命中、公网未命中占位。
	items := []auditEntry{
		{ID: 1, IP: "10.0.0.1", Method: "POST", Path: "/api/x", Status: 200},
		{ID: 2, IP: "203.0.113.50", Method: "POST", Path: "/api/y", Status: 200},
		{ID: 3, IP: "", Method: "POST", Path: "/api/z", Status: 200},
	}
	out := withIPLocations(items)
	if v, ok := out[0]["ip_location"].(ipinfo.Info); !ok || v.Country != "内网" {
		t.Fatalf("内网 IP 应即时命中: %+v", out[0]["ip_location"])
	}
	if v, ok := out[1]["ip_location"].(ipinfo.Info); !ok || v.Country != "" {
		t.Fatalf("未缓存公网 IP 应占位空值: %+v", out[1]["ip_location"])
	}
	if v, ok := out[2]["ip_location"].(ipinfo.Info); !ok || v.Country != "" {
		t.Fatalf("空 IP 应占位空值: %+v", out[2]["ip_location"])
	}
}