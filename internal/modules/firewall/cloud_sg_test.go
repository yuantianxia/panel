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
