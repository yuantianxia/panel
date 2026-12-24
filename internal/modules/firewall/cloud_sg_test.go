// cloud_sg_test.go —— 云侧安全组规则统一视图映射回归（纯内存，零外呼）。
package firewall

import (
	"encoding/json"
	"strings"
	"testing"

	lighthouse "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/lighthouse/v20200324"
	swasclient "github.com/alibabacloud-go/swas-open-20200601/v2/client"
	"github.com/alibabacloud-go/tea/tea"
)

func TestMapTencentRules(t *testing.T) {
	rules := mapTencentRules([]*lighthouse.FirewallRuleInfo{
		{Protocol: tea.String("TCP"), Port: tea.String("22"), CidrBlock: tea.String("0.0.0.0/0"),
			Action: tea.String("accept"), FirewallRuleDescription: tea.String("SSH")},
		{Protocol: tea.String("ICMP"), Port: tea.String(""), CidrBlock: tea.String(""),
			Ipv6CidrBlock: tea.String("::/0"), Action: tea.String("accept")},
	})
	if len(rules) != 2 {
		t.Fatalf("应映射 2 条规则: %d", len(rules))
	}
	r := rules[0]
	if r.Protocol != "tcp" || r.Port != "22" || r.Source != "0.0.0.0/0" || r.Action != "accept" || r.Description != "SSH" {
		t.Fatalf("规则字段映射不符: %+v", r)
	}
	// ref 必须携带删除所需的规则属性（腾讯云删除按属性而非 ID）
	var spec map[string]string
	if err := json.Unmarshal([]byte(r.Ref), &spec); err != nil {
		t.Fatalf("ref 应为规则属性 JSON: %v", err)
	}
	if spec["protocol"] != "TCP" || spec["port"] != "22" || spec["cidr"] != "0.0.0.0/0" || spec["action"] != "accept" {
		t.Fatalf("ref 属性不符: %s", r.Ref)
	}
	// 仅 IPv6 时来源回退到 Ipv6CidrBlock
	if rules[1].Source != "::/0" {
		t.Fatalf("IPv6 来源回退不符: %+v", rules[1])
	}
}

func TestMapAliyunRules(t *testing.T) {
	rules := mapAliyunRules([]*swasclient.ListFirewallRulesResponseBodyFirewallRules{
		{RuleId: tea.String("rule-1"), RuleProtocol: tea.String("TCP"), Port: tea.String("443/443"),
			SourceCidrIp: tea.String("0.0.0.0/0"), Policy: tea.String("Accept"), Remark: tea.String("web")},
	})
	if len(rules) != 1 {
		t.Fatalf("应映射 1 条规则: %d", len(rules))
	}
	r := rules[0]
	if r.Ref != "rule-1" || r.Protocol != "tcp" || r.Port != "443/443" || r.Action != "accept" {
		t.Fatalf("规则字段映射不符: %+v", r)
	}
	if !strings.EqualFold(r.Description, "web") {
		t.Fatalf("备注不符: %+v", r)
	}
}

func TestParsePortRange(t *testing.T) {
	s, e, err := parsePortRange("80")
	if err != nil || s != 80 || e != 80 {
		t.Fatalf("单端口解析不符: %d-%d %v", s, e, err)
	}
	s, e, err = parsePortRange("1000-2000")
	if err != nil || s != 1000 || e != 2000 {
		t.Fatalf("范围解析不符: %d-%d %v", s, e, err)
	}
	if _, _, err := parsePortRange("abc"); err == nil {
		t.Fatal("非法端口应报错")
	}
	if _, _, err := parsePortRange("2000-1000"); err == nil {
		t.Fatal("倒序范围应报错")
	}
}

func TestMapHuaweiV3AndV1Rules(t *testing.T) {
	v3 := mapHuaweiV3Rules([]huaweiV3Rule{
		{ID: "r1", Direction: "ingress", Ethertype: "IPv4", Protocol: "tcp", Multiport: "80,443", RemoteIPPrefix: "0.0.0.0/0", Action: "allow", Description: "web"},
		{ID: "r2", Direction: "ingress", Ethertype: "IPv6", Protocol: "", Multiport: "", RemoteIPPrefix: "::/0", Action: "deny", Description: "Deny All Ipv6 Inbound Traffic"},
		{ID: "r3", Direction: "egress", Ethertype: "IPv4", Protocol: "tcp", Multiport: "443", RemoteIPPrefix: "0.0.0.0/0", Action: "allow"},
	})
	if len(v3) != 2 {
		t.Fatalf("应仅映射 2 条入站规则，实际 %d", len(v3))
	}
	if v3[0].Action != "accept" || v3[0].Port != "80,443" || v3[0].Ethertype != "IPv4" {
		t.Fatalf("v3 allow 规则映射异常: %+v", v3[0])
	}
	if v3[1].Action != "drop" || v3[1].Protocol != "all" || v3[1].Port != "ALL" || v3[1].Ethertype != "IPv6" {
		t.Fatalf("v3 deny IPv6 规则应映射为 drop: %+v", v3[1])
	}

	v1 := mapHuaweiV1Rules([]huaweiV1Rule{
		{ID: "v1-deny", Direction: "ingress", Ethertype: "IPv6", Protocol: "", PortRangeMin: 0, PortRangeMax: 0, RemoteIPPrefix: "::/0", Action: "deny"},
		{ID: "v1-range", Direction: "ingress", Ethertype: "IPv4", Protocol: "TCP", PortRangeMin: 8000, PortRangeMax: 8080, RemoteIPPrefix: "10.0.0.0/8"},
	})
	if len(v1) != 2 || v1[0].Action != "drop" || v1[1].Action != "accept" || v1[1].Port != "8000-8080" {
		t.Fatalf("v1 规则映射异常: %+v", v1)
	}
}
