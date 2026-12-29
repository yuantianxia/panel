package traffic

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestIPsFilterAndExport(t *testing.T) {
	m := collectorDB(t)
	now := time.Now()
	dayToday := now.Format("2006-01-02")
	dayAgo5 := now.AddDate(0, 0, -5).Format("2006-01-02")
	dayAgo20 := now.AddDate(0, 0, -20).Format("2006-01-02")
	rows := []SiteTrafficIP{
		{Site: "s1", IP: "1.2.3.4", Hits: 100, BytesSent: 2048, LastDay: dayToday, LastAt: now, FirstAt: now, Country: "美国"},
		{Site: "s1", IP: "5.6.7.8", Hits: 50, BytesSent: 1024, LastDay: dayAgo5, LastAt: now.AddDate(0, 0, -5), FirstAt: now.AddDate(0, 0, -5)},
		{Site: "s1", IP: "2001:db8::1", Hits: 80, BytesSent: 4096, LastDay: dayToday, LastAt: now, FirstAt: now, Country: "日本"},
		{Site: "s1", IP: "2a03:2880::2", Hits: 30, BytesSent: 512, LastDay: dayAgo5, LastAt: now.AddDate(0, 0, -5), FirstAt: now.AddDate(0, 0, -5)},
		{Site: "s1", IP: "9.9.9.9", Hits: 10, BytesSent: 100, LastDay: dayAgo20, LastAt: now.AddDate(0, 0, -20), FirstAt: now.AddDate(0, 0, -20)},
		{Site: "s2", IP: "8.8.8.8", Hits: 999, BytesSent: 9999, LastDay: dayToday, LastAt: now, FirstAt: now},
	}
	for i := range rows {
		rows[i].LocDone = true
		if err := m.db.Create(&rows[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	m.Register(r)

	queryList := func(url string) (int64, []string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, url, nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		var body struct {
			Data struct {
				Total int64 `json:"total"`
				Items []struct {
					IP string `json:"ip"`
				} `json:"items"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal: %v body=%s", err, w.Body.String())
		}
		ips := make([]string, 0, len(body.Data.Items))
		for _, it := range body.Data.Items {
			ips = append(ips, it.IP)
		}
		return body.Data.Total, ips
	}

	if total, _ := queryList("/traffic/ips?site=s1&days=1&family=ipv4"); total != 1 {
		t.Fatalf("today ipv4 total=%d, want 1", total)
	}
	if total, _ := queryList("/traffic/ips?site=s1&days=7&family=ipv4"); total != 2 {
		t.Fatalf("7d ipv4 total=%d, want 2", total)
	}
	if total, _ := queryList("/traffic/ips?site=s1&days=30&family=ipv6"); total != 2 {
		t.Fatalf("30d ipv6 total=%d, want 2", total)
	}
	if total, _ := queryList("/traffic/ips?site=s1&family=ipv6"); total != 2 {
		t.Fatalf("all-time ipv6 total=%d, want 2", total)
	}
	if total, _ := queryList("/traffic/ips?site=s1&days=30"); total != 5 {
		t.Fatalf("30d all-family total=%d, want 5", total)
	}

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/traffic/ips/export?site=s1&days=7&family=ipv6", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("export status=%d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/csv") {
		t.Fatalf("Content-Type=%q", ct)
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, "ipv6") {
		t.Fatalf("Content-Disposition=%q", cd)
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "\ufeff") {
		t.Fatal("CSV missing UTF-8 BOM")
	}
	if !strings.Contains(body, "2001:db8::1,IPv6,80,4096") || !strings.Contains(body, "2a03:2880::2,IPv6,30,512") {
		t.Fatalf("unexpected IPv6 export rows:\n%s", body)
	}
	if strings.Contains(body, "1.2.3.4") || strings.Contains(body, "8.8.8.8") {
		t.Fatalf("export leaked IPv4 or other-site rows:\n%s", body)
	}
}
