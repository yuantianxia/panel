package dns

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type safeFakeProvider struct {
	mu    sync.Mutex
	zones []Zone

	records map[string][]Record // key: clean zone
	next    int

	zoneCalls   int
	recordCalls int
	createCalls int
	updateCalls int
	deleteCalls int

	zoneDelay    time.Duration
	writeDelay   time.Duration
	activeWrites int
	maxWrites    int

	zoneErr       error
	createFailVal map[string]bool
	updateFailID  map[string]bool
	deleteFailID  map[string]bool
}

func newSafeFake() *safeFakeProvider {
	return &safeFakeProvider{
		zones:         []Zone{{ID: "z1", Name: "example.com"}},
		records:       make(map[string][]Record),
		createFailVal: make(map[string]bool),
		updateFailID:  make(map[string]bool),
		deleteFailID:  make(map[string]bool),
	}
}

func (p *safeFakeProvider) seed(zone, sub, rtype, val string, ttl int) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.next++
	id := fmt.Sprintf("r%d", p.next)
	zone = cleanName(zone)
	p.records[zone] = append(p.records[zone], Record{ID: id, Name: fullName(sub, zone), Type: rtype, Value: val, TTL: ttl})
	return id
}

func (p *safeFakeProvider) counts() (z, r, c, u, d int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.zoneCalls, p.recordCalls, p.createCalls, p.updateCalls, p.deleteCalls
}

func (p *safeFakeProvider) ListZones() ([]Zone, error) {
	p.mu.Lock()
	p.zoneCalls++
	delay, err := p.zoneDelay, p.zoneErr
	out := append([]Zone(nil), p.zones...)
	p.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	return out, err
}

func (p *safeFakeProvider) ListRecords(zone string) ([]Record, error) {
	p.mu.Lock()
	p.recordCalls++
	z := cleanName(zone)
	out := make([]Record, 0, len(p.records[z]))
	out = append(out, p.records[z]...)
	p.mu.Unlock()
	return out, nil
}

func (p *safeFakeProvider) CreateRecord(zone, sub, rtype, value string, ttl int) (string, error) {
	p.mu.Lock()
	p.createCalls++
	p.activeWrites++
	if p.activeWrites > p.maxWrites {
		p.maxWrites = p.activeWrites
	}
	fail := p.createFailVal[value]
	delay := p.writeDelay
	p.mu.Unlock()

	if delay > 0 {
		time.Sleep(delay)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.activeWrites--
	if fail {
		return "", fmt.Errorf("创建失败 %s", value)
	}
	p.next++
	id := fmt.Sprintf("r%d", p.next)
	zone = cleanName(zone)
	p.records[zone] = append(p.records[zone], Record{ID: id, Name: fullName(sub, zone), Type: rtype, Value: value, TTL: ttl})
	return id, nil
}

func (p *safeFakeProvider) UpdateRecord(zone, id, sub, rtype, value string, ttl int) error {
	p.mu.Lock()
	p.updateCalls++
	p.activeWrites++
	if p.activeWrites > p.maxWrites {
		p.maxWrites = p.activeWrites
	}
	fail := p.updateFailID[id]
	delay := p.writeDelay
	p.mu.Unlock()

	if delay > 0 {
		time.Sleep(delay)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.activeWrites--
	if fail {
		return fmt.Errorf("更新失败 %s", id)
	}
	z := cleanName(zone)
	for i := range p.records[z] {
		if p.records[z][i].ID == id {
			p.records[z][i] = Record{ID: id, Name: fullName(sub, zone), Type: rtype, Value: value, TTL: ttl}
			return nil
		}
	}
	return fmt.Errorf("记录不存在 %s", id)
}

func (p *safeFakeProvider) DeleteRecord(zone, id string) error {
	p.mu.Lock()
	p.deleteCalls++
	p.activeWrites++
	if p.activeWrites > p.maxWrites {
		p.maxWrites = p.activeWrites
	}
	fail := p.deleteFailID[id]
	delay := p.writeDelay
	p.mu.Unlock()

	if delay > 0 {
		time.Sleep(delay)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.activeWrites--
	if fail {
		return fmt.Errorf("删除失败 %s", id)
	}
	z := cleanName(zone)
	for i := range p.records[z] {
		if p.records[z][i].ID == id {
			p.records[z] = append(p.records[z][:i], p.records[z][i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("记录不存在 %s", id)
}

type testResp struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func dnsRouter(m *Module) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	m.Register(r.Group("/api"))
	return r
}

func doDNSReq(r http.Handler, method, path string, body any) (int, testResp, http.Header) {
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var out testResp
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Header()
}

func setupCrypt(t *testing.T) {
	t.Helper()
	old := cryptKey
	k := make([]byte, 32)
	for i := range k {
		k[i] = byte(i + 1)
	}
	cryptKey = k
	t.Cleanup(func() { cryptKey = old })
}

func useFakeBuild(t *testing.T, build func(map[string]string) (Provider, error)) {
	t.Helper()
	idx := -1
	for i := range PROVIDERS {
		if PROVIDERS[i].ID == "cloudflare" {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.Fatal("cloudflare provider missing")
	}
	orig := PROVIDERS[idx].Build
	PROVIDERS[idx].Build = build
	t.Cleanup(func() { PROVIDERS[idx].Build = orig })
}

func seedAccount(t *testing.T, db *gorm.DB, m *Module, name string, fields map[string]string) DnsAccount {
	t.Helper()
	a := DnsAccount{Name: name, Provider: "cloudflare", Fields: encryptJSON(fields)}
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	m.invalidateAccount(a.ID)
	return a
}

func TestAccountMergePrecheckAndProviderReuse(t *testing.T) {
	setupCrypt(t)
	db := dnsTestDB(t)
	fake := newSafeFake()
	var mu sync.Mutex
	builds := 0
	useFakeBuild(t, func(map[string]string) (Provider, error) {
		mu.Lock()
		builds++
		mu.Unlock()
		return fake, nil
	})
	m := New(db, t.TempDir())
	r := dnsRouter(m)

	_, resp, _ := doDNSReq(r, http.MethodPost, "/api/dns/accounts", gin.H{
		"name": "acc", "provider": "cloudflare", "fields": gin.H{"api_token": "token-one"},
	})
	if resp.Code != 0 {
		t.Fatalf("create account: %+v", resp)
	}
	var created map[string]any
	_ = json.Unmarshal(resp.Data, &created)
	id := uint(created["id"].(float64))
	a, err := m.loadAccount(int(id))
	if err != nil {
		t.Fatal(err)
	}
	origCipher := a.Fields

	for _, fields := range []any{nil, gin.H{}, gin.H{"api_token": "   "}} {
		body := gin.H{"name": "renamed"}
		if fields != nil {
			body["fields"] = fields
		}
		_, resp, _ = doDNSReq(r, http.MethodPut, fmt.Sprintf("/api/dns/accounts/%d", id), body)
		if resp.Code != 0 {
			t.Fatalf("update fields %v: %+v", fields, resp)
		}
	}
	a, _ = m.loadAccount(int(id))
	if a.Name != "renamed" || a.Fields != origCipher || m.accountFields(a)["api_token"] != "token-one" {
		t.Fatalf("empty fields patch changed credentials: %+v", a)
	}

	// 预保存测试：编辑态留空沿用原凭据，且不读写 zones 缓存。
	_, resp, _ = doDNSReq(r, http.MethodPost, "/api/dns/accounts/test", gin.H{
		"id": id, "fields": gin.H{"api_token": " "},
	})
	if resp.Code != 0 {
		t.Fatalf("precheck saved: %+v", resp)
	}
	var pre struct {
		Count int      `json:"count"`
		Zones []string `json:"zones"`
	}
	_ = json.Unmarshal(resp.Data, &pre)
	if pre.Count != 1 || len(pre.Zones) != 1 || pre.Zones[0] != "example.com" {
		t.Fatalf("precheck result: %+v", pre)
	}
	_, resp, h := doDNSReq(r, http.MethodGet, fmt.Sprintf("/api/dns/accounts/%d/zones", id), nil)
	if resp.Code != 0 || h.Get("X-DNS-Cache") != "MISS" {
		t.Fatalf("precheck should not fill zones cache: code=%d hdr=%v", resp.Code, h)
	}

	// 预保存测试：新凭据校验必填并回源。
	_, resp, _ = doDNSReq(r, http.MethodPost, "/api/dns/accounts/test", gin.H{
		"provider": "cloudflare", "fields": gin.H{"api_token": "new-token"},
	})
	if resp.Code != 0 {
		t.Fatalf("precheck new: %+v", resp)
	}
	_, resp, _ = doDNSReq(r, http.MethodPost, "/api/dns/accounts/test", gin.H{
		"provider": "cloudflare", "fields": gin.H{"api_token": " "},
	})
	if resp.Code != 400 {
		t.Fatalf("precheck missing required should return code 400: %+v", resp)
	}

	// 生产 provider 实例按账户复用；update 后自然换 key 重建。
	p1, err := m.providerFor(a)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := m.providerFor(a)
	if err != nil || p1 != p2 {
		t.Fatalf("provider instance not reused: %v", err)
	}
	mu.Lock()
	gotBuilds := builds
	mu.Unlock()
	if gotBuilds != 3 { // 两次预保存各 Build 1 次（不进客户端缓存）+ 首次 providerFor 1 次
		t.Fatalf("build count = %d, want 3", gotBuilds)
	}

}

func TestAliyunPartialCredentialMerge(t *testing.T) {
	setupCrypt(t)
	db := dnsTestDB(t)
	a := DnsAccount{Name: "ali", Provider: "aliyun", Fields: encryptJSON(map[string]string{"access_key": "ak1", "secret_key": "sk1"})}
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	m := New(db, t.TempDir())
	r := dnsRouter(m)
	_, resp, _ := doDNSReq(r, http.MethodPut, fmt.Sprintf("/api/dns/accounts/%d", a.ID), gin.H{
		"fields": gin.H{"secret_key": "sk2", "access_key": " "},
	})
	if resp.Code != 0 {
		t.Fatalf("partial merge failed: %+v", resp)
	}
	a2, _ := m.loadAccount(int(a.ID))
	got := m.accountFields(a2)
	if got["access_key"] != "ak1" || got["secret_key"] != "sk2" {
		t.Fatalf("merged fields = %+v", got)
	}
}

func TestZonesRecordsCacheRefreshSingleflightAndPrewarm(t *testing.T) {
	setupCrypt(t)
	db := dnsTestDB(t)
	fake := newSafeFake()
	fake.zoneDelay = 20 * time.Millisecond
	fake.seed("example.com", "www", "A", "1.1.1.1", 600)
	useFakeBuild(t, func(map[string]string) (Provider, error) { return fake, nil })
	m := New(db, t.TempDir())
	a := seedAccount(t, db, m, "acc", map[string]string{"api_token": "tok"})
	t.Cleanup(func() { m.invalidateAccount(a.ID) })
	r := dnsRouter(m)
	base := fmt.Sprintf("/api/dns/accounts/%d", a.ID)

	// 并发 miss 只回源一次。
	const n = 16
	codes := make(chan int, n)
	headers := make(chan string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, resp, h := doDNSReq(r, http.MethodGet, base+"/zones", nil)
			codes <- resp.Code
			headers <- h.Get("X-DNS-Cache")
		}()
	}
	wg.Wait()
	close(codes)
	close(headers)
	for code := range codes {
		if code != 0 {
			t.Fatalf("zone code %d", code)
		}
	}
	missSeen := false
	for h := range headers {
		if h == "MISS" {
			missSeen = true
		}
	}
	if !missSeen {
		t.Fatal("expected at least one MISS header")
	}
	zc, _, _, _, _ := fake.counts()
	if zc != 1 {
		t.Fatalf("concurrent ListZones calls = %d, want 1", zc)
	}

	_, _, h := doDNSReq(r, http.MethodGet, base+"/zones", nil)
	if h.Get("X-DNS-Cache") != "HIT" {
		t.Fatalf("expected cache HIT, got %s", h.Get("X-DNS-Cache"))
	}
	_, _, h = doDNSReq(r, http.MethodGet, base+"/zones?refresh=1", nil)
	if h.Get("X-DNS-Cache") != "MISS" {
		t.Fatalf("expected refresh MISS, got %s", h.Get("X-DNS-Cache"))
	}
	zc, _, _, _, _ = fake.counts()
	if zc != 2 {
		t.Fatalf("after refresh ListZones calls = %d, want 2", zc)
	}

	// testAccount 强制回源并预热 zones 缓存。
	_, resp, _ := doDNSReq(r, http.MethodPost, base+"/test", nil)
	if resp.Code != 0 {
		t.Fatalf("testAccount: %+v", resp)
	}
	_, resp, h = doDNSReq(r, http.MethodGet, base+"/zones", nil)
	if resp.Code != 0 || h.Get("X-DNS-Cache") != "HIT" {
		t.Fatalf("prewarmed zones should hit cache: code=%d hdr=%s", resp.Code, h.Get("X-DNS-Cache"))
	}
	zc, _, _, _, _ = fake.counts()
	if zc != 3 {
		t.Fatalf("prewarm ListZones calls = %d, want 3", zc)
	}

	// records 缓存命中、CRUD 失效与返回 Record 对象。
	_, resp, h = doDNSReq(r, http.MethodGet, base+"/records?zone=example.com", nil)
	if resp.Code != 0 || h.Get("X-DNS-Cache") != "MISS" {
		t.Fatalf("records first: %+v %v", resp, h)
	}
	_, _, h = doDNSReq(r, http.MethodGet, base+"/records?zone=example.com", nil)
	if h.Get("X-DNS-Cache") != "HIT" {
		t.Fatalf("records second should HIT, got %s", h.Get("X-DNS-Cache"))
	}
	_, _, h = doDNSReq(r, http.MethodGet, base+"/records?zone=example.com&refresh=true", nil)
	if h.Get("X-DNS-Cache") != "MISS" {
		t.Fatalf("records refresh=true should MISS, got %s", h.Get("X-DNS-Cache"))
	}
	_, _, h = doDNSReq(r, http.MethodGet, base+"/records?zone=example.com", nil)
	if h.Get("X-DNS-Cache") != "HIT" {
		t.Fatalf("refreshed records should HIT, got %s", h.Get("X-DNS-Cache"))
	}
	_, resp, _ = doDNSReq(r, http.MethodPost, base+"/records", gin.H{
		"zone": "example.com", "sub": "api", "type": "A", "value": "2.2.2.2", "ttl": 300,
	})
	if resp.Code != 0 {
		t.Fatalf("create record: %+v", resp)
	}
	var rec Record
	_ = json.Unmarshal(resp.Data, &rec)
	if rec.ID == "" || rec.Name != "api.example.com" || rec.Type != "A" || rec.Value != "2.2.2.2" || rec.TTL != 300 {
		t.Fatalf("create returned record: %+v", rec)
	}
	_, _, h = doDNSReq(r, http.MethodGet, base+"/records?zone=example.com", nil)
	if h.Get("X-DNS-Cache") != "MISS" {
		t.Fatalf("create should invalidate records cache: %s", h.Get("X-DNS-Cache"))
	}
	_, resp, _ = doDNSReq(r, http.MethodPut, base+"/records/"+rec.ID, gin.H{
		"zone": "example.com", "sub": "api", "type": "A", "value": "3.3.3.3", "ttl": 400,
	})
	_ = json.Unmarshal(resp.Data, &rec)
	if resp.Code != 0 || rec.ID == "" || rec.Value != "3.3.3.3" || rec.TTL != 400 {
		t.Fatalf("update record response: code=%d rec=%+v msg=%s", resp.Code, rec, resp.Msg)
	}
	_, _, h = doDNSReq(r, http.MethodGet, base+"/records?zone=example.com", nil)
	if h.Get("X-DNS-Cache") != "MISS" {
		t.Fatalf("update should invalidate records cache: %s", h.Get("X-DNS-Cache"))
	}
	_, resp, _ = doDNSReq(r, http.MethodDelete, base+"/records/"+rec.ID+"?zone=example.com", nil)
	if resp.Code != 0 {
		t.Fatalf("delete record: %+v", resp)
	}
	_, resp, h = doDNSReq(r, http.MethodGet, base+"/records?zone=example.com", nil)
	if h.Get("X-DNS-Cache") != "MISS" {
		t.Fatalf("delete should invalidate records cache: %s", h.Get("X-DNS-Cache"))
	}
	var recs []Record
	_ = json.Unmarshal(resp.Data, &recs)
	if recs == nil {
		t.Fatal("records slice should be non-nil")
	}
}

func TestImportDryRunUpsertAndBatchConcurrency(t *testing.T) {
	setupCrypt(t)
	db := dnsTestDB(t)
	fake := newSafeFake()
	m := New(db, t.TempDir())
	m.testProvider = fake
	a := seedAccount(t, db, m, "acc", map[string]string{"api_token": "tok"})
	r := dnsRouter(m)
	base := fmt.Sprintf("/api/dns/accounts/%d/records", a.ID)

	text := "www A 1.2.3.4\ninvalid\napi A not-an-ip\n# comment\nmail MX 10 mx.example.com\n"
	_, resp, _ := doDNSReq(r, http.MethodPost, base+"/import", gin.H{
		"zone": "example.com", "text": text, "dry_run": true, "mode": "upsert",
	})
	if resp.Code != 0 {
		t.Fatalf("dry_run: %+v", resp)
	}
	var dry struct {
		Total, Success, Failed, Skipped, Valid int
		Items                                  []importItem `json:"items"`
	}
	_ = json.Unmarshal(resp.Data, &dry)
	if dry.Total != 4 || dry.Valid != 2 || dry.Failed != 2 || dry.Success != 0 || dry.Skipped != 0 {
		t.Fatalf("dry_run summary: %+v", dry)
	}
	if dry.Items[1].Line != 2 || dry.Items[1].Status != "failed" || dry.Items[2].Line != 3 || dry.Items[0].Status != "valid" || dry.Items[3].Line != 5 {
		t.Fatalf("dry_run lines/status: %+v", dry.Items)
	}
	zc, rc, cc, uc, dc := fake.counts()
	if zc+rc+cc+uc+dc != 0 {
		t.Fatalf("dry_run called cloud API: %d %d %d %d %d", zc, rc, cc, uc, dc)
	}
	var logCount int64
	db.Model(&ResolveLog{}).Count(&logCount)
	if logCount != 0 {
		t.Fatalf("dry_run wrote %d logs", logCount)
	}

	// upsert：skip / update / create / failed 混合与顺序保持。
	fake.seed("example.com", "www", "A", "1.1.1.1", 600)
	fake.seed("example.com", "api", "A", "1.1.1.1", 600)
	fake.createFailVal["9.9.9.9"] = true
	upsertText := "www A 1.1.1.1\nbad line\napi A 2.2.2.2\nnew A 3.3.3.3\nfail A 9.9.9.9\n"
	_, resp, _ = doDNSReq(r, http.MethodPost, base+"/import", gin.H{
		"zone": "example.com", "text": upsertText, "mode": "upsert",
	})
	if resp.Code != 0 {
		t.Fatalf("upsert: %+v", resp)
	}
	var up struct {
		Total, Success, Failed, Skipped, Valid int
		Items                                  []importItem `json:"items"`
	}
	_ = json.Unmarshal(resp.Data, &up)
	if up.Total != 5 || up.Success != 2 || up.Failed != 2 || up.Skipped != 1 || up.Valid != 4 {
		t.Fatalf("upsert summary: %+v", up)
	}
	wantStatus := []string{"skipped", "failed", "success", "success", "failed"}
	wantAction := []string{"skip", "create", "update", "create", "create"}
	for i := range up.Items {
		if up.Items[i].Line != i+1 || up.Items[i].Status != wantStatus[i] || up.Items[i].Action != wantAction[i] {
			t.Fatalf("upsert item[%d] = %+v", i, up.Items[i])
		}
	}
	if up.Items[0].ID == "" || up.Items[2].ID == "" || up.Items[3].ID == "" {
		t.Fatalf("upsert should return record IDs: %+v", up.Items)
	}
	_, rc, _, _, _ = fake.counts()
	// 真实 upsert 只 ListRecords 一次。
	if rc != 1 {
		t.Fatalf("upsert ListRecords calls = %d, want 1", rc)
	}
	db.Model(&ResolveLog{}).Count(&logCount)
	if logCount != 4 { // skip 不写日志
		t.Fatalf("upsert logs = %d, want 4", logCount)
	}

	// batch set_ttl：并发上限 4、失败汇总、结果顺序与单次批量日志。
	for i := 0; i < 12; i++ {
		fake.seed("example.com", fmt.Sprintf("h%d", i), "A", "10.0.0.1", 600)
	}
	fake.mu.Lock()
	fake.updateFailID = make(map[string]bool)
	var failID string
	for _, rec := range fake.records["example.com"] {
		if rec.Name == "h2.example.com" {
			failID = rec.ID
		}
	}
	fake.updateFailID[failID] = true
	fake.writeDelay = 20 * time.Millisecond
	fake.mu.Unlock()

	batchItems := []gin.H{}
	// 明确按输入 ID 顺序断言。
	var targetIDs []string
	fake.mu.Lock()
	for _, rec := range fake.records["example.com"] {
		if strings.HasPrefix(rec.Name, "h") && rec.Type == "A" {
			targetIDs = append(targetIDs, rec.ID)
		}
	}
	fake.mu.Unlock()
	for _, id := range targetIDs[:8] {
		batchItems = append(batchItems, gin.H{"id": id, "sub": "x", "type": "A", "value": "10.0.0.2"})
	}
	_, resp, _ = doDNSReq(r, http.MethodPost, base+"/batch", gin.H{
		"zone": "example.com", "action": "set_ttl", "ttl": 300, "items": batchItems,
	})
	if resp.Code != 0 {
		t.Fatalf("batch set_ttl: %+v", resp)
	}
	var br struct {
		Total, Success, Failed int
		Items                  []batchItemResult `json:"items"`
	}
	_ = json.Unmarshal(resp.Data, &br)
	if br.Total != 8 || br.Success != 7 || br.Failed != 1 {
		t.Fatalf("batch summary: %+v", br)
	}
	for i := range br.Items {
		if br.Items[i].ID != targetIDs[i] || (br.Items[i].Status == "failed") != (br.Items[i].ID == failID) {
			t.Fatalf("batch item[%d] = %+v", i, br.Items[i])
		}
	}
	fake.mu.Lock()
	maxW := fake.maxWrites
	fake.mu.Unlock()
	if maxW < 2 || maxW > 4 {
		t.Fatalf("batch write concurrency = %d, want 2..4", maxW)
	}

	// batch delete 与参数校验。
	delItems := []gin.H{{"id": targetIDs[0]}, {"id": targetIDs[1]}}
	fake.deleteFailID[targetIDs[1]] = true
	_, resp, _ = doDNSReq(r, http.MethodPost, base+"/batch", gin.H{
		"zone": "example.com", "action": "delete", "items": delItems,
	})
	_ = json.Unmarshal(resp.Data, &br)
	if resp.Code != 0 || br.Success != 1 || br.Failed != 1 || br.Items[1].Message == "" {
		t.Fatalf("batch delete: code=%d %+v", resp.Code, br)
	}
	_, resp, _ = doDNSReq(r, http.MethodPost, base+"/batch", gin.H{"zone": "example.com", "action": "bad", "items": []any{}})
	if resp.Code != 400 {
		t.Fatalf("bad batch action code = %d", resp.Code)
	}
	_, resp, _ = doDNSReq(r, http.MethodPost, base+"/batch", gin.H{"zone": "example.com", "action": "set_ttl", "ttl": 0, "items": []any{}})
	if resp.Code != 400 {
		t.Fatalf("bad batch ttl code = %d", resp.Code)
	}
	many := make([]gin.H, 501)
	for i := range many {
		many[i] = gin.H{"id": "x"}
	}
	_, resp, _ = doDNSReq(r, http.MethodPost, base+"/batch", gin.H{"zone": "example.com", "action": "delete", "items": many})
	if resp.Code != 400 {
		t.Fatalf("batch >500 code = %d", resp.Code)
	}
}

func TestLogsPageAndStats(t *testing.T) {
	db := dnsTestDB(t)
	m := New(db, t.TempDir())
	rows := []ResolveLog{
		{Domain: "a.example.com", Provider: "p1", Action: "create", Status: "success", Value: "1.1.1.1"},
		{Domain: "b.example.com", Provider: "p1", Action: "create", Status: "failed", Message: "denied"},
		{Domain: "c.example.com", Provider: "p2", Action: "update", Status: "success"},
		{Domain: "d.example.com", Provider: "p2", Action: "delete", Status: "skipped"},
		{Domain: "a.example.com", Provider: "p1", Action: "delete", Status: "success"},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	r := dnsRouter(m)
	_, resp, _ := doDNSReq(r, http.MethodGet, "/api/dns/logs?limit=2&offset=1", nil)
	var list []ResolveLog
	_ = json.Unmarshal(resp.Data, &list)
	if len(list) != 2 {
		t.Fatalf("logs limit: %+v", list)
	}

	_, resp, _ = doDNSReq(r, http.MethodGet, "/api/dns/logs/page?status=success&action=create&limit=1&offset=0", nil)
	var page struct {
		Items  []ResolveLog
		Total  int64
		Limit  int
		Offset int
	}
	_ = json.Unmarshal(resp.Data, &page)
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Domain != "a.example.com" || page.Limit != 1 {
		t.Fatalf("logs/page filter: %+v", page)
	}
	_, resp, _ = doDNSReq(r, http.MethodGet, "/api/dns/logs/page?keyword=a.example.com", nil)
	_ = json.Unmarshal(resp.Data, &page)
	if page.Total != 2 {
		t.Fatalf("keyword filter total = %d, want 2", page.Total)
	}
	_, resp, _ = doDNSReq(r, http.MethodGet, "/api/dns/logs/page?keyword=%27%20OR%201%3D1--", nil)
	_ = json.Unmarshal(resp.Data, &page)
	if page.Total != 0 || page.Items == nil {
		t.Fatalf("injection-like keyword should return non-nil empty page: %+v", page)
	}
	_, resp, _ = doDNSReq(r, http.MethodGet, "/api/dns/logs/stats", nil)
	var stats struct{ Total, Success, Failed, Skipped int }
	_ = json.Unmarshal(resp.Data, &stats)
	if stats.Total != 5 || stats.Success != 3 || stats.Failed != 1 || stats.Skipped != 1 {
		t.Fatalf("stats: %+v", stats)
	}
}

func TestTestProviderBypassesGlobalCacheAndSiteSyncUsesZonesOnce(t *testing.T) {
	db1, db2 := dnsTestDB(t), dnsTestDB(t)
	p1, p2 := newSafeFake(), newSafeFake()
	p1.zones = []Zone{{ID: "1", Name: "one.com"}}
	p2.zones = []Zone{{ID: "2", Name: "two.com"}}
	m1, m2 := New(db1, ""), New(db2, "")
	m1.testProvider, m2.testProvider = p1, p2
	m1.db.Create(&DnsAccount{Name: "a", Provider: "memory"})
	m2.db.Create(&DnsAccount{Name: "a", Provider: "memory"})
	r1, r2 := dnsRouter(m1), dnsRouter(m2)
	_, resp1, _ := doDNSReq(r1, http.MethodGet, "/api/dns/accounts/1/zones", nil)
	_, resp2, _ := doDNSReq(r2, http.MethodGet, "/api/dns/accounts/1/zones", nil)
	var z1, z2 []Zone
	_ = json.Unmarshal(resp1.Data, &z1)
	_ = json.Unmarshal(resp2.Data, &z2)
	if !reflect.DeepEqual(z1, p1.zones) || !reflect.DeepEqual(z2, p2.zones) {
		t.Fatalf("testProvider cache pollution: %+v %+v", z1, z2)
	}

	// 多域名站点接入只拉一次 zones（testProvider 也仅按本次调用取一次）。
	p1.zones = []Zone{{ID: "1", Name: "example.com"}}
	m1.testIP = "1.2.3.4"
	beforeZ, _, _, _, _ := p1.counts()
	items := m1.resolveForSiteSync(1, "site", []string{"a.example.com", "b.example.com", "c.example.com"})
	afterZ, _, _, _, _ := p1.counts()
	if afterZ-beforeZ != 1 {
		t.Fatalf("site sync ListZones calls = %d, want 1 (items=%+v)", afterZ-beforeZ, items)
	}
}

func TestParseRecordLineTrailingTTL(t *testing.T) {
	rec, err := parseRecordLine("www A 1.2.3.4 600", "example.com", 600)
	if err != nil || rec.Sub != "www" || rec.Type != "A" || rec.Value != "1.2.3.4" || rec.TTL != 600 {
		t.Fatalf("trailing TTL A parse failed: %+v err=%v", rec, err)
	}
	mx, err := parseRecordLine("@ MX 10 mail.example.com 300", "example.com", 600)
	if err != nil || mx.TTL != 300 || mx.Priority != 10 || !strings.HasSuffix(mx.Value, "mail.example.com") {
		t.Fatalf("trailing TTL MX parse failed: %+v err=%v", mx, err)
	}
	txt, err := parseRecordLine("www TXT \"123\"", "example.com", 600)
	if err != nil || txt.TTL != 600 {
		t.Fatalf("quoted numeric TXT must not strip value: %+v err=%v", txt, err)
	}
}
