package cert

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	sqlite "github.com/glebarez/sqlite"
	"github.com/gin-gonic/gin"
	"github.com/go-acme/lego/v4/certificate"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"cnb.cool/hanyuxin/panel/internal/selfcert"
)

func newRenewTestModule(t *testing.T) (*Module, string) {
	t.Helper()
	root := t.TempDir()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	return New(db, root), root
}

// publishACME 发布一张 ACME 来源的测试证书，返回证书目录。
func publishACME(t *testing.T, m *Module, domain string) string {
	t.Helper()
	caPEM, caKeyPEM, err := selfcert.BuiltinCA(selfcert.BuiltinFRPCA)
	if err != nil {
		t.Fatal(err)
	}
	certPEM, keyPEM, err := selfcert.IssueFromCA(caPEM, caKeyPEM, nil, []string{domain})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := m.saveCert(domain, certPEM, keyPEM, certMeta{Source: "acme", CA: "letsencrypt", Domains: []string{domain}})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestTryRenewThrottleAndState 续期节流与状态落盘：失败原因持久化、退避期内
// 不重试、成功后 24h 去重。失败路径用 DNS-01 无凭据的前置拦截触发（不触网）。
func TestTryRenewThrottleAndState(t *testing.T) {
	m, _ := newRenewTestModule(t)
	domain := "renew.example.com"
	dir := publishACME(t, m, domain)
	info := Info{Domain: domain, DaysLeft: 4, Domains: []string{domain}}
	// dns01 + 无凭据：issueDomains 前置拦截直接失败，全程不触网
	meta := certMeta{Source: "acme", CA: "letsencrypt", Domains: []string{domain}, Challenge: "dns01"}

	attempted, err := m.tryRenew(info, meta, false)
	if !attempted || err == nil {
		t.Fatalf("应尝试续期且失败（DNS-01 无凭据前置拦截）: attempted=%v err=%v", attempted, err)
	}
	st := readRenewState(dir)
	if st.LastAttempt.IsZero() || st.LastError == "" {
		t.Fatalf("失败状态未落盘: %+v", st)
	}
	if st.LastNotified.IsZero() {
		t.Fatalf("失败通知时间未记录: %+v", st)
	}

	// 失败退避期内不重试
	if attempted2, _ := m.tryRenew(info, meta, false); attempted2 {
		t.Fatal("失败退避期内不应重试")
	}

	// 手动续期 force=true 绕过失败退避，真实尝试（返回真实失败原因而非假成功）
	if attemptedF, errF := m.tryRenew(info, meta, true); !attemptedF || errF == nil {
		t.Fatalf("手动续期应绕过退避并真实尝试: attempted=%v err=%v", attemptedF, errF)
	}

	// 模拟成功续期：清除错误并标记成功 → 24h 去重生效
	st.LastError = ""
	st.LastSuccess = time.Now()
	writeRenewState(dir, st)
	if attempted3, _ := m.tryRenew(info, meta, false); attempted3 {
		t.Fatal("成功后 24h 内不应重试")
	}
	// 手动续期同样绕过成功去重
	if attemptedM, _ := m.tryRenew(info, meta, true); !attemptedM {
		t.Fatal("手动续期不应受成功去重约束")
	}
}

// TestRenewThresholdDays needsRenew 阈值：普通证书 30 天；短有效期（IP 证书
// ≈6 天）按 2/3 缩放（4 天触发），且边界口径为 ≤。
func TestRenewThresholdDays(t *testing.T) {
	now := time.Now()
	long := Info{NotBefore: now.Add(-60 * 24 * time.Hour), NotAfter: now.Add(30 * 24 * time.Hour), DaysLeft: 30}
	if !needsRenew(long) {
		t.Fatal("剩余 30 天应触发续期（≤ 阈值）")
	}
	short := Info{NotBefore: now.Add(-2 * 24 * time.Hour), NotAfter: now.Add(4 * 24 * time.Hour), DaysLeft: 4}
	if !needsRenew(short) {
		t.Fatal("IP 证书剩 4 天应触发续期（2/3 阈值）")
	}
	fresh := Info{NotBefore: now.Add(-2 * 24 * time.Hour), NotAfter: now.Add(4 * 24 * time.Hour), DaysLeft: 5}
	if needsRenew(fresh) {
		t.Fatal("IP 证书剩 5 天不应触发续期")
	}
	expired := Info{DaysLeft: -31}
	if needsRenew(expired) {
		t.Fatal("过期超 30 天不再触发续期")
	}
}

// TestScanCertMetadataAndBoundSites scan() 应带出 CA/自动续期/续期状态与站点绑定。
func TestScanCertMetadataAndBoundSites(t *testing.T) {
	m, _ := newRenewTestModule(t)
	domain := "meta.example.com"
	dir := publishACME(t, m, domain)

	// 站点引用该证书
	if err := m.db.Exec("CREATE TABLE sites (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT, ssl_cert TEXT, web_server TEXT, domains TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "fullchain.pem")
	if err := m.db.Exec("INSERT INTO sites (name, ssl_cert) VALUES ('mc-site', ?)", certPath).Error; err != nil {
		t.Fatal(err)
	}

	// 写入续期失败状态（晚于 meta.IssuedAt → scan 应带出）
	writeRenewState(dir, RenewState{LastAttempt: time.Now(), LastError: "验证失败"})

	infos, metas := m.scan()
	if len(infos) != 1 || len(metas) != 1 {
		t.Fatalf("scan 应返回 1 张证书: %d", len(infos))
	}
	info := infos[0]
	if !info.AutoRenew || info.CA != "letsencrypt" {
		t.Fatalf("AutoRenew/CA 未带出: %+v", info)
	}
	if info.Renew == nil || info.Renew.LastError != "验证失败" {
		t.Fatalf("续期状态未带出: %+v", info.Renew)
	}
	if len(info.BoundSites) != 1 || info.BoundSites[0] != "mc-site" {
		t.Fatalf("站点绑定未带出: %+v", info.BoundSites)
	}
}

// TestRenewEndpoint 手动续期端点：不存在的证书 404；上传证书拒绝（仅 ACME
// 可续期）；ACME 证书走续期链路（DNS-01 无凭据 → 前置拦截错误不触网）。
func TestRenewEndpoint(t *testing.T) {
	m, _ := newRenewTestModule(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/certs/:domain/renew", m.renew)

	type bodyResp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	do := func(domain string) bodyResp {
		req := httptest.NewRequest(http.MethodPost, "/certs/"+domain+"/renew", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var b bodyResp
		if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
			t.Fatalf("响应非 JSON: %s", w.Body.String())
		}
		return b
	}

	if b := do("ghost.example.com"); b.Code != 404 {
		t.Fatalf("不存在的证书应 404: %+v", b)
	}

	// 上传证书（source=upload）不支持续期
	caPEM, caKeyPEM, err := selfcert.BuiltinCA(selfcert.BuiltinFRPCA)
	if err != nil {
		t.Fatal(err)
	}
	certPEM, keyPEM, err := selfcert.IssueFromCA(caPEM, caKeyPEM, nil, []string{"up.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.saveCert("up.example.com", certPEM, keyPEM, certMeta{Source: "upload", Domains: []string{"up.example.com"}}); err != nil {
		t.Fatal(err)
	}
	if b := do("up.example.com"); b.Code != 400 || !strings.Contains(b.Msg, "仅 ACME") {
		t.Fatalf("上传证书应拒绝续期: %+v", b)
	}

	// ACME 证书：续期链路走通（DNS-01 无凭据前置拦截，不触网）
	if _, err := m.saveCert("ac.example.com", certPEM, keyPEM, certMeta{Source: "acme", CA: "letsencrypt", Domains: []string{"ac.example.com"}, Challenge: "dns01"}); err != nil {
		t.Fatal(err)
	}
	if b := do("ac.example.com"); b.Code != 500 || !strings.Contains(b.Msg, "DNS-01") {
		t.Fatalf("ACME 续期应走到签发前置校验: %+v", b)
	}
}

// TestUploadBinding 上传端点绑定：载荷必须用 snake_case（cert_pem/key_pem，
// 前端契约）。此前结构体无 json tag，encoding/json 对 cert_pem 与 CertPEM
// 不匹配（下划线打断大小写不敏感匹配），上传恒报参数错误。
func TestUploadBinding(t *testing.T) {
	m, _ := newRenewTestModule(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/certs/upload", m.upload)

	caPEM, caKeyPEM, err := selfcert.BuiltinCA(selfcert.BuiltinFRPCA)
	if err != nil {
		t.Fatal(err)
	}
	certPEM, keyPEM, err := selfcert.IssueFromCA(caPEM, caKeyPEM, nil, []string{"bind.example.com"})
	if err != nil {
		t.Fatal(err)
	}

	type bodyResp struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data struct {
			Domain string `json:"domain"`
		} `json:"data"`
	}
	req := httptest.NewRequest(http.MethodPost, "/certs/upload",
		strings.NewReader(`{"cert_pem":`+strconv.Quote(string(certPEM))+`,"key_pem":`+strconv.Quote(string(keyPEM))+`}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var b bodyResp
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("响应非 JSON: %s", w.Body.String())
	}
	if b.Code != 0 || b.Data.Domain != "bind.example.com" {
		t.Fatalf("snake_case 上传应成功: %+v", b)
	}
}

// TestBuildPreflight 预检：端口探测齐全、内网 IP 标记 private、非法域名提示。
// 公网域名解析依赖环境网络，只断言条目存在，不断言解析结果。
func TestBuildPreflight(t *testing.T) {
	m, _ := newRenewTestModule(t)
	rep := m.buildPreflight([]string{"192.168.1.10", "not a domain", "example.com"})

	if len(rep.Ports) != 2 {
		t.Fatalf("应探测 80/443 两个端口: %+v", rep.Ports)
	}
	if _, ok := rep.Ports["80"]; !ok {
		t.Fatal("缺 80 端口探测")
	}
	if _, ok := rep.Ports["443"]; !ok {
		t.Fatal("缺 443 端口探测")
	}

	var private, invalid, host bool
	for _, d := range rep.Domains {
		switch d.Domain {
		case "192.168.1.10":
			private = true
			if !d.IsIP || !d.Private || d.Warning == "" {
				t.Fatalf("内网 IP 应标记 private 且带告警: %+v", d)
			}
		case "not a domain":
			invalid = true
			if d.Warning == "" {
				t.Fatalf("非法域名应带告警: %+v", d)
			}
		case "example.com":
			host = true
		}
	}
	if !private || !invalid || !host {
		t.Fatalf("预检条目缺失: private=%v invalid=%v host=%v", private, invalid, host)
	}
}

// TestTransientNetErr 瞬时传输层错误判定：net.Error 超时（含 lego obtainError
// 多层 %w 包装）与常见链路抖动文案命中；协议层错误（acme: error 限频/拒收）不命中。
func TestTransientNetErr(t *testing.T) {
	urlTimeout := &url.Error{Op: "Post", URL: "https://acme-v02.api.letsencrypt.org/acme/authz/1/2",
		Err: errors.New("net/http: timeout awaiting response headers")}
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"裸 url.Error 超时", urlTimeout, true},
		{"lego 多层包装", fmt.Errorf("failed to initiate challenge: %w", urlTimeout), true},
		{"connection reset", errors.New("read tcp 1.2.3.4:5->5.6.7.8:443: connection reset by peer"), true},
		{"TLS 握手超时", errors.New("net/http: TLS handshake timeout"), true},
		{"no such host", errors.New("Post \"https://x\": dial tcp: lookup acme-v02.api.letsencrypt.org: no such host"), true},
		{"acme 协议层拒收", errors.New(`acme: error: 0 :: https://acme-v02.api.letsencrypt.org/acme/finalize :: "Invalid response" 404`), false},
		{"ACME 限频", errors.New("acme: error: 429 :: too many failed authorizations"), false},
		{"普通业务错误", errors.New("签发被更新的请求取代"), false},
	}
	for _, c := range cases {
		if got := transientNetErr(c.err); got != c.want {
			t.Errorf("%s: transientNetErr=%v want %v (err=%v)", c.name, got, c.want, c.err)
		}
	}
}

// TestObtainWithRetry 瞬时网络错误重试：超时后重试成功；协议层错误不重试；
// 连续超时三次耗尽如实上抛。
func TestObtainWithRetry(t *testing.T) {
	urlTimeout := &url.Error{Op: "Post", URL: "https://acme-v02.api.letsencrypt.org/x",
		Err: errors.New("net/http: timeout awaiting response headers")}

	ok := &certificate.Resource{Domain: "1.94.177.173"}
	calls := 0
	res, err := obtainWithRetry(func() (*certificate.Resource, error) {
		calls++
		if calls == 1 {
			return nil, fmt.Errorf("error: one or more domains had a problem:\n[1.94.177.173] %w", urlTimeout)
		}
		return ok, nil
	})
	if err != nil || res != ok || calls != 2 {
		t.Fatalf("瞬时错误后重试应成功: calls=%d res=%v err=%v", calls, res, err)
	}

	calls = 0
	_, err = obtainWithRetry(func() (*certificate.Resource, error) {
		calls++
		return nil, errors.New("acme: error: 429 :: rate limited")
	})
	if err == nil || calls != 1 {
		t.Fatalf("协议层错误不应重试: calls=%d err=%v", calls, err)
	}

	calls = 0
	_, err = obtainWithRetry(func() (*certificate.Resource, error) {
		calls++
		return nil, urlTimeout
	})
	if err == nil || calls != 3 {
		t.Fatalf("连续瞬时错误应尝试 3 次: calls=%d err=%v", calls, err)
	}
}
