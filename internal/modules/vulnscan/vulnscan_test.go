package vulnscan

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestTruncateRuneSafeAndCompactCVEList(t *testing.T) {
	s := "该令牌点数不足，请前往控制台充值后重新尝试分析"
	got := truncate(s, 8)
	if !utf8.ValidString(got) || got != "该令牌点数不足，…" {
		t.Fatalf("rune 截断异常: %q", got)
	}

	cves := compactCVEList("CVE-2024-0001, CVE-2024-0002, CVE-2024-0003, CVE-2024-0004, CVE-2024-0005", 3)
	if !strings.Contains(cves, "CVE-2024-0003") || !strings.Contains(cves, "等 5 个 CVE") || strings.Contains(cves, "CVE-2024-0004") {
		t.Fatalf("CVE 摘要折叠异常: %q", cves)
	}
}

func TestParseFixSummaryCounts(t *testing.T) {
	summary := "升级完成：12 个组件，实际升级 5，无修复版本 6，失败 1。 建议重新扫描验证修复结果。"
	total, upgraded, noFix, failed, ok := parseFixSummaryCounts(summary)
	if !ok || total != 12 || upgraded != 5 || noFix != 6 || failed != 1 {
		t.Fatalf("解析修复计数失败: total=%d upgraded=%d noFix=%d failed=%d ok=%v", total, upgraded, noFix, failed, ok)
	}
}

func TestBatchIgnoreFindingsAndSummaryIgnoredCount(t *testing.T) {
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
	if err := db.AutoMigrate(&VulnScan{}, &VulnFinding{}); err != nil {
		t.Fatal(err)
	}

	scan := VulnScan{Status: "done", ComponentCount: 3, HighCount: 1, MedCount: 1, LowCount: 1}
	if err := db.Create(&scan).Error; err != nil {
		t.Fatal(err)
	}
	f1 := VulnFinding{ScanID: scan.ID, Component: "openssl", Severity: "high", Kind: "system_pkg"}
	f2 := VulnFinding{ScanID: scan.ID, Component: "curl", Severity: "medium", Kind: "system_pkg"}
	f3 := VulnFinding{ScanID: scan.ID, Component: "bash", Severity: "low", Kind: "system_pkg"}
	db.Create(&f1)
	db.Create(&f2)
	db.Create(&f3)

	m := &Module{db: db}
	router := gin.New()
	router.POST("/findings/batch-ignore", m.batchIgnoreFindings)
	router.GET("/summary", m.summary)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/findings/batch-ignore", strings.NewReader(`{"ids":[1,2],"ignored":true}`))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("batch-ignore 失败: %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/summary", nil)
	router.ServeHTTP(w, req)
	var resp struct {
		Code int `json:"code"`
		Data struct {
			IgnoredCount int64 `json:"ignored_count"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Code != 0 || resp.Data.IgnoredCount != 2 {
		t.Fatalf("期望 ignored_count=2，实际 %+v", resp)
	}
}
