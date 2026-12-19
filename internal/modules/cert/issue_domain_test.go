package cert

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGoogleRelayDirectoryUsesExistingAccountFiles(t *testing.T) {
	directKey, directRegistration := accountFiles(googleACMEDirectoryURL)
	relayKey, relayRegistration := accountFiles(googleRelayOrigin + "/google")
	if directKey != relayKey || directRegistration != relayRegistration {
		t.Fatalf("Google relay must reuse the existing account files: direct=(%s, %s) relay=(%s, %s)",
			directKey, directRegistration, relayKey, relayRegistration)
	}
}

func TestGoogleRelayDirectoryRecognition(t *testing.T) {
	for _, raw := range []string{
		googleRelayOrigin + "/google",
		googleRelayOrigin + "/acme/google/directory",
	} {
		if !isGoogleRelayDirectory(raw) {
			t.Errorf("expected Google relay directory %q to be recognized", raw)
		}
	}
	for _, raw := range []string{
		"http://acme.hanyuxin.cv/google",
		"https://acme.hanyuxin.cv/google/",
		"https://acme.hanyuxin.cv/google?next=/directory",
		"https://example.com/google",
	} {
		if isGoogleRelayDirectory(raw) {
			t.Errorf("expected %q not to be recognized as Google relay directory", raw)
		}
	}
}

func TestGoogleRelayRequiresEAB(t *testing.T) {
	google := FindCA("google")
	litessl := FindCA("litessl")
	custom := FindCA("custom")
	for name, tc := range map[string]struct {
		spec *caSpec
		dir  string
		want bool
	}{
		"Google preset":       {google, googleACMEDirectoryURL, true},
		"Google relay custom": {custom, googleRelayOrigin + "/google", true},
		"other required CA":   {litessl, "https://acme.example.com/directory", true},
		"other custom":        {custom, "https://acme.example.com/directory", false},
	} {
		t.Run(name, func(t *testing.T) {
			got := requiresExternalAccountBinding(tc.spec, tc.dir)
			if got != tc.want {
				t.Fatalf("requires EAB = %t, want %t", got, tc.want)
			}
		})
	}
}

// DNS-01 凭据不可用拦截：CLOUD-08 引用制 DNS-01 证书续期时账户凭据读取失败且无
// 签发时快照，renewDnsCfg 返回 nil——此前不拦截会退化走 HTTP-01：泛域名 HTTP-01
// 必败，且 nginx 80 让位白折腾。issueDomains 入口必须显式拒绝而非静默退化。
func TestIssueDomainsRejectsDNS01WithoutCredentials(t *testing.T) {
	m := New(nil, t.TempDir())
	// 泛域名 + dns01 挑战 + 凭据缺失：必须报错，且错误信息指向 DNS 凭据问题
	_, err := m.issueDomains("letsencrypt", []string{"*.missing.example.com"},
		"a@b.example.com", false, nil, "", "", "dns01", false, "", "")
	if err == nil {
		t.Fatal("dns01 挑战但凭据缺失应显式报错，不应退化 HTTP-01")
	}
	if !strings.Contains(err.Error(), "DNS-01") {
		t.Fatalf("错误信息应指明 DNS-01 凭据问题，got: %v", err)
	}
	// 普通 http01 签发（dns=nil）不受拦截影响：错误不应来自凭据拦截
	//（http01 会走到 nginx 让位/账户注册段才失败，此处仅验证拦截条件不含 http01）
	_, err2 := m.issueDomains("letsencrypt", []string{"defang.invalid"},
		"a@b.example.com", false, nil, "", "", "http01", false, "", "")
	if err2 != nil && strings.Contains(err2.Error(), "DNS-01") {
		t.Fatalf("http01 路径不应触发 DNS-01 凭据拦截，got: %v", err2)
	}
}

// 自定义 ACME 目录（ca=custom）：目录 URL 预检校验；目录地址真实接入 lego
// （TLS 私有证书测试服务收到请求 = skip-verify 生效且 URL 传递到位）。
func TestIssueDomainsCustomCADir(t *testing.T) {
	m := New(nil, t.TempDir())
	// 预检：空/非法目录 URL 直接拒绝，不触网不进让位
	for _, bad := range []string{"", "ftp://x/directory", "https://", "not a url"} {
		if _, err := m.issueDomains("custom", []string{"cust.example.com"},
			"a@b.example.com", false, nil, "", "", "http01", false, bad, ""); err == nil || !strings.Contains(err.Error(), "非法") {
			t.Fatalf("目录 URL %q 应被拒绝: %v", bad, err)
		}
	}

	// 私有 TLS 证书的假 ACME 服务：请求到达即证明 InsecureSkipVerify 生效；
	// 服务回 400 ACME 错误让注册如实失败
	var hit int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hit, 1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"type":"urn:ietf:params:acme:error:malformed","detail":"custom-ca-test"}`))
	}))
	defer srv.Close()
	_, err := m.issueDomains("custom", []string{"cust.example.com"},
		"a@b.example.com", false, nil, "", "", "http01", false, srv.URL, "")
	if err == nil {
		t.Fatal("假 ACME 服务应注册失败")
	}
	if strings.Contains(strings.ToLower(err.Error()), "x509") {
		t.Fatalf("自定义目录应对私有 TLS 证书跳过校验，got: %v", err)
	}
	if atomic.LoadInt32(&hit) == 0 {
		t.Fatalf("自定义目录 URL 未被 lego 使用（请求未到达服务）: %v", err)
	}
}
