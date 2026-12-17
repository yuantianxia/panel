package dns

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestNormalizeValue(t *testing.T) {
	cases := []struct {
		name             string
		rtype, value     string
		priority, weight, port int
		want             string
		wantErr          bool
	}{
		{name: "A ok", rtype: "A", value: "1.2.3.4", want: "1.2.3.4"},
		{name: "A bad", rtype: "A", value: "999.1.2.3", wantErr: true},
		{name: "AAAA ok", rtype: "AAAA", value: "2001:db8::1", want: "2001:db8::1"},
		{name: "AAAA v4", rtype: "AAAA", value: "1.2.3.4", wantErr: true},
		{name: "CNAME ok", rtype: "CNAME", value: "cdn.example.com.", want: "cdn.example.com"},
		{name: "CNAME bad", rtype: "CNAME", value: "not a domain", wantErr: true},
		{name: "MX compose", rtype: "MX", value: "mail.example.com", priority: 10, want: "10 mail.example.com"},
		{name: "MX prefix", rtype: "MX", value: "20 mail.example.com", want: "20 mail.example.com"},
		{name: "MX prefix+field", rtype: "MX", value: "20 mail.example.com", priority: 30, want: "30 mail.example.com"},
		{name: "MX default", rtype: "MX", value: "mail.example.com", want: "10 mail.example.com"},
		{name: "MX bad domain", rtype: "MX", value: "in valid", priority: 10, wantErr: true},
		{name: "SRV full", rtype: "SRV", value: "10 60 5060 sip.example.com", want: "10 60 5060 sip.example.com"},
		{name: "SRV parts", rtype: "SRV", value: "sip.example.com", priority: 10, weight: 60, port: 5060, want: "10 60 5060 sip.example.com"},
		{name: "SRV missing port", rtype: "SRV", value: "sip.example.com", priority: 10, weight: 60, wantErr: true},
		{name: "CAA ok", rtype: "CAA", value: `0 issue "letsencrypt.org"`, want: `0 issue "letsencrypt.org"`},
		{name: "CAA no quotes", rtype: "CAA", value: `0 issue letsencrypt.org`, want: `0 issue "letsencrypt.org"`},
		{name: "CAA bad tag", rtype: "CAA", value: `0 bogus "ca.com"`, wantErr: true},
		{name: "URL ok", rtype: "REDIRECT_URL", value: "https://example.com/x", want: "https://example.com/x"},
		{name: "URL bad", rtype: "REDIRECT_URL", value: "example.com", wantErr: true},
		{name: "TXT quotes", rtype: "TXT", value: `"v=spf1 ~all"`, want: "v=spf1 ~all"},
		{name: "TXT plain", rtype: "TXT", value: "v=spf1 ~all", want: "v=spf1 ~all"},
		{name: "SVCB ok", rtype: "SVCB", value: "1 example.com alpn=h2", want: "1 example.com alpn=h2"},
		{name: "HTTPS apex", rtype: "HTTPS", value: "1 .", want: "1 ."},
		{name: "SVCB bad", rtype: "SVCB", value: "example.com", wantErr: true},
		{name: "NS ok", rtype: "NS", value: "ns1.example.com", want: "ns1.example.com"},
		{name: "PTR ok", rtype: "PTR", value: "host.example.com", want: "host.example.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := normalizeValue(c.rtype, c.value, c.priority, c.weight, c.port)
			if c.wantErr {
				if err == nil {
					t.Fatalf("want error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != c.want {
				t.Fatalf("got %q want %q", got, c.want)
			}
		})
	}
}

func TestParseRecordText(t *testing.T) {
	text := `# 注释
; 注释2

www A 1.2.3.4
@ MX 10 mail.example.com
mx2 MX mail2.example.com
_sip._tcp SRV 10 60 5060 sip.example.com
@ CAA 0 issue "letsencrypt.org"
txt TXT "v=spf1 ~all"
aliyun REDIRECT_URL https://target.example.com
tx URL https://t2.example.com
fwd FORWARD_URL https://hide.example.com
fqdn.www.example.com. 600 IN CNAME cdn.example.com.
*.wild A 192.0.2.9
sub 3600 A 192.0.2.10
`
	recs, errs := parseRecordText(text, "example.com", 600)
	if len(errs) != 0 {
		t.Fatalf("unexpected parse errors: %v", errs)
	}
	if len(recs) != 12 {
		t.Fatalf("parsed %d records: %+v", len(recs), recs)
	}
	assert := []parsedRecord{
		{Line: 4, Sub: "www", Type: "A", Value: "1.2.3.4", TTL: 600},
		{Line: 5, Sub: "@", Type: "MX", Value: "10 mail.example.com", TTL: 600},
		{Line: 6, Sub: "mx2", Type: "MX", Value: "10 mail2.example.com", TTL: 600},
		{Line: 7, Sub: "_sip._tcp", Type: "SRV", Value: "10 60 5060 sip.example.com", TTL: 600},
		{Line: 8, Sub: "@", Type: "CAA", Value: `0 issue "letsencrypt.org"`, TTL: 600},
		{Line: 9, Sub: "txt", Type: "TXT", Value: "v=spf1 ~all", TTL: 600},
		{Line: 10, Sub: "aliyun", Type: "REDIRECT_URL", Value: "https://target.example.com", TTL: 600},
		{Line: 11, Sub: "tx", Type: "REDIRECT_URL", Value: "https://t2.example.com", TTL: 600},
		{Line: 12, Sub: "fwd", Type: "FORWARD_URL", Value: "https://hide.example.com", TTL: 600},
		{Line: 13, Sub: "fqdn.www", Type: "CNAME", Value: "cdn.example.com", TTL: 600},
		{Line: 14, Sub: "*.wild", Type: "A", Value: "192.0.2.9", TTL: 600},
		{Line: 15, Sub: "sub", Type: "A", Value: "192.0.2.10", TTL: 3600},
	}
	for i, want := range assert {
		got := recs[i]
		if got.Line != want.Line || got.Sub != want.Sub || got.Type != want.Type || got.Value != want.Value || got.TTL != want.TTL {
			t.Fatalf("rec[%d] = %+v want %+v", i, got, want)
		}
	}
}

func TestParseRecordTextErrors(t *testing.T) {
	text := `www A 1.2.3.4
www BOGUS x
@ MX
_only SRV 10 60 5060
api A not-an-ip
`
	recs, errs := parseRecordText(text, "example.com", 600)
	if len(recs) != 1 {
		t.Fatalf("only line 1 should parse, got %+v", recs)
	}
	if len(errs) != 4 {
		t.Fatalf("want 4 errors, got %d: %v", len(errs), errs)
	}
	if !strings.Contains(errs[0].Error(), "第 2 行") {
		t.Fatalf("error line numbering: %v", errs[0])
	}
}

func TestTranslateOut(t *testing.T) {
	// 阿里云 MX：值拆为域名 + 独立优先级
	tr, _ := translateOut("aliyun", "MX", "10 mail.example.com")
	if tr.Value != "mail.example.com" || tr.Priority != 10 {
		t.Fatalf("aliyun MX: %+v", tr)
	}
	// 华为 MX：值保持 "10 mail" 原样
	tr, _ = translateOut("huaweicloud", "MX", "10 mail.example.com")
	if tr.Value != "10 mail.example.com" || tr.Priority != 0 {
		t.Fatalf("huawei MX: %+v", tr)
	}
	// 腾讯 URL 类型改名
	tr, _ = translateOut("tencentcloud", "REDIRECT_URL", "https://a.com")
	if tr.Type != "URL" {
		t.Fatalf("tencent REDIRECT_URL: %+v", tr)
	}
	tr, _ = translateOut("tencentcloud", "FORWARD_URL", "https://a.com")
	if tr.Type != "URL1" {
		t.Fatalf("tencent FORWARD_URL: %+v", tr)
	}
	// 其他服务商 URL 类型名不变
	tr, _ = translateOut("aliyun", "REDIRECT_URL", "https://a.com")
	if tr.Type != "REDIRECT_URL" {
		t.Fatalf("aliyun REDIRECT_URL: %+v", tr)
	}
	// SRV 拆字段（结构化服务商用）
	tr, _ = translateOut("cloudflare", "SRV", "10 60 5060 sip.example.com")
	if tr.Priority != 10 || tr.Weight != 60 || tr.Port != 5060 || tr.Value != "sip.example.com" {
		t.Fatalf("cloudflare SRV: %+v", tr)
	}
	// 火山 SRV/CAA：值内嵌直传，与规范格式一致
	tr, _ = translateOut("volcengine", "SRV", "0 3 3000 sipserver.example.com")
	if tr.Value != "0 3 3000 sipserver.example.com" || tr.Priority != 0 || tr.Port != 0 {
		t.Fatalf("volcengine SRV: %+v", tr)
	}
	tr, _ = translateOut("volcengine", "CAA", `0 issue "letsencrypt.org"`)
	if tr.Value != `0 issue "letsencrypt.org"` || tr.Tag != "" {
		t.Fatalf("volcengine CAA: %+v", tr)
	}
	// 京东 SRV：优先级/端口独立字段，值存 "权重 目标"
	tr, _ = translateOut("jdcloud", "SRV", "10 60 5060 sip.example.com")
	if tr.Priority != 10 || tr.Weight != 60 || tr.Port != 5060 || tr.Value != "60 sip.example.com" {
		t.Fatalf("jdcloud SRV: %+v", tr)
	}
	// 京东 CAA：全串直传
	tr, _ = translateOut("jdcloud", "CAA", `0 issue "letsencrypt.org"`)
	if tr.Value != `0 issue "letsencrypt.org"` || tr.Priority != 0 {
		t.Fatalf("jdcloud CAA: %+v", tr)
	}
	// CAA 拆字段
	tr, _ = translateOut("azure", "CAA", `0 issue "letsencrypt.org"`)
	if tr.Priority != 0 || tr.Tag != "issue" || tr.Value != "letsencrypt.org" {
		t.Fatalf("azure CAA: %+v", tr)
	}
}

func TestCanonicalHelpers(t *testing.T) {
	if got := canonicalMX("mail.example.com", 15); got != "15 mail.example.com" {
		t.Fatalf("canonicalMX: %q", got)
	}
	if got := canonicalMX("10 mail.example.com", 15); got != "10 mail.example.com" {
		t.Fatalf("canonicalMX double prefix: %q", got)
	}
	if got := canonicalMX("mail.example.com", 0); got != "mail.example.com" {
		t.Fatalf("canonicalMX zero: %q", got)
	}
	if got := canonicalSRV(10, 60, 5060, "sip.example.com"); got != "10 60 5060 sip.example.com" {
		t.Fatalf("canonicalSRV: %q", got)
	}
	if got := canonicalCAA(0, "issue", "letsencrypt.org"); got != `0 issue "letsencrypt.org"` {
		t.Fatalf("canonicalCAA: %q", got)
	}
}

func TestProviderTypeRegistry(t *testing.T) {
	if !supportedType("aliyun", "SRV") || !supportedType("aliyun", "redirect_url") {
		t.Fatal("aliyun should support SRV/REDIRECT_URL")
	}
	if supportedType("huaweicloud", "PTR") || supportedType("baiducloud", "SRV") || supportedType("baiducloud", "CAA") {
		t.Fatal("huawei PTR / baidu SRV+CAA should be disabled")
	}
	// v0.42.233：火山 SRV/CAA 值内嵌直传（官方文档确认）；京东 SRV 拆 MxPriority/Port、CAA 全串直传
	if !supportedType("volcengine", "SRV") || !supportedType("volcengine", "CAA") {
		t.Fatal("volcengine should support SRV/CAA")
	}
	if !supportedType("jdcloud", "SRV") || !supportedType("jdcloud", "CAA") {
		t.Fatal("jdcloud should support SRV/CAA")
	}
	if !supportedType("route53", "HTTPS") || !supportedType("cloudflare", "SVCB") {
		t.Fatal("route53/cloudflare should support HTTPS/SVCB")
	}
	// 基础类型全服务商可用
	for id := range PROVIDER_TYPES {
		for _, base := range []string{"A", "AAAA", "CNAME", "TXT", "MX", "NS"} {
			if !supportedType(id, base) {
				t.Fatalf("%s missing base type %s", id, base)
			}
		}
	}
}

// 回归：/dns/providers 必须下发各服务商类型清单，缺失则前端静默回退基础 6 类
// （v0.42.231 漏挂 Types 导致下拉始终只有基础类型的根因）。
func TestProvidersMetaExposesTypes(t *testing.T) {
	for _, p := range PROVIDERS {
		if len(PROVIDER_TYPES[p.ID]) == 0 {
			t.Fatalf("provider %s missing PROVIDER_TYPES entry", p.ID)
		}
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/dns/providers", nil)
	providersMeta(c)
	if w.Code != 200 {
		t.Fatalf("status: %d", w.Code)
	}
	var body struct {
		Code int `json:"code"`
		Data []struct {
			ID    string   `json:"id"`
			Types []string `json:"types"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != 0 || len(body.Data) != len(PROVIDERS) {
		t.Fatalf("code=%d specs=%d want %d", body.Code, len(body.Data), len(PROVIDERS))
	}
	for _, spec := range body.Data {
		want := PROVIDER_TYPES[spec.ID]
		if len(spec.Types) != len(want) {
			t.Fatalf("%s types = %v want %v", spec.ID, spec.Types, want)
		}
		for i, typ := range want {
			if spec.Types[i] != typ {
				t.Fatalf("%s types[%d] = %s want %s", spec.ID, i, spec.Types[i], typ)
			}
		}
	}
}
