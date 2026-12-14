package cdn

import "testing"

// TestRootDomain 根域推断：多段后缀取三段，普通取两段。
func TestRootDomain(t *testing.T) {
	cases := []struct{ in, want string }{
		{"example.com", "example.com"},
		{"www.example.com", "example.com"},
		{"a.b.example.com", "example.com"},
		{"www.example.com.cn", "example.com.cn"},
		{"cdn.example.co.uk", "example.co.uk"},
		{"EXAMPLE.COM.", "example.com"},
	}
	for _, tc := range cases {
		if got := rootDomain(tc.in); got != tc.want {
			t.Fatalf("rootDomain(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestGroupByRoot(t *testing.T) {
	got := groupByRoot([]string{"www.a.com", "b.a.com", "api.b.com", "a.com"})
	if len(got) != 2 {
		t.Fatalf("分组数 = %d, want 2", len(got))
	}
	if got[0].Root != "a.com" || len(got[0].Domains) != 3 {
		t.Fatalf("第一组 = %+v, want root a.com 3 域名", got[0])
	}
	if got[1].Root != "b.com" || got[1].Domains[0] != "api.b.com" {
		t.Fatalf("第二组 = %+v, want b.com", got[1])
	}
}

func TestCoverageMap(t *testing.T) {
	if coverageESA("cn") != "domestic" || coverageESA("except_cn") != "overseas" || coverageESA("global") != "global" {
		t.Fatalf("coverageESA 映射错误")
	}
	if coverageEO("cn") != "mainland" || coverageEO("except_cn") != "overseas" || coverageEO("global") != "global" {
		t.Fatalf("coverageEO 映射错误")
	}
}

func TestHostOfURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://www.a.com/x?y=1", "www.a.com"},
		{"http://a.com:8443/", "a.com"},
		{"www.a.com/", "www.a.com"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := hostOfURL(tc.in); got != tc.want {
			t.Fatalf("hostOfURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestActiveBindings(t *testing.T) {
	list := []CdnSite{
		{Domain: "hscdn-ok", CdnSiteID: 7},
		{Domain: "esa-ok", RemoteID: "123"},
		{Domain: "残缺待重试", CdnSiteID: 0, RemoteID: ""},
	}
	got := activeBindings(list)
	if len(got) != 2 {
		t.Fatalf("activeBindings = %d 条, want 2", len(got))
	}
}

func TestGroupByProvider(t *testing.T) {
	list := []CdnSite{
		{Provider: "", Domain: "旧数据"},
		{Provider: "hscdn", Domain: "恒枢云"},
		{Provider: "aliyun_esa", Domain: "esa1"},
		{Provider: "aliyun_esa", Domain: "esa2"},
	}
	got := groupByProvider(list)
	if len(got) != 2 {
		t.Fatalf("分组数 = %d, want 2", len(got))
	}
	if got[0].provider != "hscdn" || len(got[0].items) != 2 {
		t.Fatalf("第一组 = %s %d 项, want hscdn 2 项", got[0].provider, len(got[0].items))
	}
	if got[1].provider != "aliyun_esa" || len(got[1].items) != 2 {
		t.Fatalf("第二组 = %s %d 项, want aliyun_esa 2 项", got[1].provider, len(got[1].items))
	}
}

// TestCdnSources 阿里云 CDN Sources 参数：IP 走 ipaddr，域名走 domain。
func TestCdnSources(t *testing.T) {
	if got := cdnSources("1.2.3.4"); got != `[{"content":"1.2.3.4","priority":"20","type":"ipaddr","weight":"10"}]` {
		t.Fatalf("IP Sources = %s", got)
	}
	if got := cdnSources("origin.a.com"); got != `[{"content":"origin.a.com","priority":"20","type":"domain","weight":"10"}]` {
		t.Fatalf("域名 Sources = %s", got)
	}
}

// TestEsaOriginRecord ESA 回源记录：类型恒为组合字面量 "A/AAAA"（裸 A 会被
// CnameSiteRecordUnsupport 拒绝）、值逗号分隔且至少一个 IPv4、剥端口去协议、纯 IPv6 报错。
// 域名解析路径依赖网络，不在单测覆盖。
func TestEsaOriginRecord(t *testing.T) {
	cases := []struct {
		in        string
		wantType  string
		wantValue string
		wantWarn  bool
		wantErr   bool
	}{
		{"1.2.3.4", "A/AAAA", "1.2.3.4", false, false},
		{" 1.2.3.4 ", "A/AAAA", "1.2.3.4", false, false},
		{"1.2.3.4:8080", "A/AAAA", "1.2.3.4", false, false},
		{"http://5.6.7.8/api", "A/AAAA", "5.6.7.8", false, false},
		{"https://5.6.7.8?x=1", "A/AAAA", "5.6.7.8", false, false},
		{"2001:db8::1", "", "", false, true},
		{"[2001:db8::1]:443", "", "", false, true},
	}
	for _, tc := range cases {
		rtype, value, warn, err := esaOriginRecord(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("esaOriginRecord(%q) 应报错，得到 (%s, %s)", tc.in, rtype, value)
			}
			continue
		}
		if err != nil || rtype != tc.wantType || value != tc.wantValue || (warn != "") != tc.wantWarn {
			t.Fatalf("esaOriginRecord(%q) = (%s, %s, warn=%v, err=%v), want (%s, %s, warn=%v, nil)", tc.in, rtype, value, warn != "", err, tc.wantType, tc.wantValue, tc.wantWarn)
		}
	}
	if _, _, _, err := esaOriginRecord(""); err == nil {
		t.Fatalf("esaOriginRecord(\"\") 应报错")
	}
}
