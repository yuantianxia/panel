// cloud_sg.go —— 防火墙页"云侧安全组/防火墙 API 托管"。
//
// 云服务器的端口放通在云侧（腾讯云轻量实例防火墙 / 阿里云轻量防火墙规则 /
// 华为云 VPC 安全组），此前页面只提示去控制台手工放行；本文件让面板直接经
// 云 API 查看/新增/删除入站规则，凭据复用仪表盘"流量包详情"的云凭据配置
// （dashboard.GetTrafficCloudCreds，含加密落库与本机元数据自动探测）。
//
// 各家差异：
//   - 腾讯云轻量：实例级防火墙规则列表（无方向概念，仅入站），删除按规则属性而非 ID；
//   - 阿里云轻量：实例级防火墙规则（仅入站，来源固定 0.0.0.0/0），按 RuleId 删；
//   - 华为云 Flexus L：VPC 安全组（先经 ECS 详情定位实例所属安全组，需 project_id），
//     规则带方向，面板仅托管入站；删除按规则 ID。
package firewall

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	swasclient "github.com/alibabacloud-go/swas-open-20200601/v2/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/gin-gonic/gin"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	tprofile "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	lighthouse "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/lighthouse/v20200324"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/hwsign"
	"cnb.cool/hanyuxin/panel/internal/modules/dashboard"
)

const cloudSGCacheTTL = 60 * time.Second

// CloudSGRule 统一入站规则视图。
type CloudSGRule struct {
	Ref         string `json:"ref"`      // 删除凭证：华为/阿里=规则 ID；腾讯=规则属性 JSON
	Protocol    string `json:"protocol"` // tcp | udp | icmp | all
	Port        string `json:"port"`     // "ALL" | "80" | "80-90" | "80,110"
	Source      string `json:"source"`   // 0.0.0.0/0
	Action      string `json:"action"`   // accept | drop
	Ethertype   string `json:"ethertype,omitempty"`
	Description string `json:"description"` // 备注
}

// CloudSGGroup 安全组（华为云多组；腾讯/阿里云为单实例防火墙一组）。
type CloudSGGroup struct {
	ID    string        `json:"id"`
	Name  string        `json:"name"`
	Rules []CloudSGRule `json:"rules"`
}

// CloudSGResult GET /firewall/cloud-sg 响应。
type CloudSGResult struct {
	Supported     bool           `json:"supported"` // 服务商是否在托管支持范围内
	Configured    bool           `json:"configured"`
	Provider      string         `json:"provider,omitempty"`
	ProviderLabel string         `json:"provider_label,omitempty"`
	Region        string         `json:"region,omitempty"`
	InstanceID    string         `json:"instance_id,omitempty"`
	Groups        []CloudSGGroup `json:"groups"`
	CheckedAt     int64          `json:"checked_at"`
	Error         string         `json:"error,omitempty"`
}

type cloudSGEntry struct {
	at  time.Time
	res CloudSGResult
}

type cloudSGInflight struct {
	done chan struct{}
	res  CloudSGResult
}

var (
	cloudSGMu       sync.Mutex
	cloudSGCache    = map[uint]cloudSGEntry{}
	cloudSGInFlight = map[uint]*cloudSGInflight{}
)

func invalidateCloudSG(nodeID uint) {
	cloudSGMu.Lock()
	delete(cloudSGCache, nodeID)
	cloudSGMu.Unlock()
}

func registerCloudSG(g, rw *gin.RouterGroup) {
	g.GET("/cloud-sg", cloudSGList)
	rw.POST("/cloud-sg/rule", cloudSGCreate)
	rw.POST("/cloud-sg/rule/delete", cloudSGDelete)
	rw.POST("/cloud-sg/rules/batch-delete", cloudSGBatchDelete)
}

func cloudSGNodeID(c *gin.Context) uint {
	id, err := strconv.Atoi(c.Query("node"))
	if err != nil || id < 0 {
		return 0
	}
	return uint(id)
}

// cloudSGList GET /firewall/cloud-sg?node=<id|0>[&refresh=1]：查询云侧入站规则（60s 缓存 + 并发合并）。
func cloudSGList(c *gin.Context) {
	nodeID := cloudSGNodeID(c)
	forceRefresh := c.Query("refresh") == "1" || strings.EqualFold(c.Query("refresh"), "true")

	cloudSGMu.Lock()
	if !forceRefresh {
		if ent, ok := cloudSGCache[nodeID]; ok && time.Since(ent.at) < cloudSGCacheTTL {
			res := ent.res
			cloudSGMu.Unlock()
			c.Header("X-Firewall-Cache", "HIT")
			core.OK(c, res)
			return
		}
		if call, ok := cloudSGInFlight[nodeID]; ok {
			cloudSGMu.Unlock()
			<-call.done
			c.Header("X-Firewall-Cache", "HIT")
			core.OK(c, call.res)
			return
		}
	}
	call := &cloudSGInflight{done: make(chan struct{})}
	cloudSGInFlight[nodeID] = call
	cloudSGMu.Unlock()

	res := fetchCloudSG(nodeID)
	call.res = res

	cloudSGMu.Lock()
	cloudSGCache[nodeID] = cloudSGEntry{at: time.Now(), res: res}
	if cloudSGInFlight[nodeID] == call {
		delete(cloudSGInFlight, nodeID)
	}
	close(call.done)
	cloudSGMu.Unlock()

	c.Header("X-Firewall-Cache", "MISS")
	core.OK(c, res)
}

func fetchCloudSG(nodeID uint) CloudSGResult {
	res := CloudSGResult{CheckedAt: time.Now().Unix(), Groups: []CloudSGGroup{}}
	creds, ok := dashboard.GetTrafficCloudCreds(dbh, nodeID)
	// supported：已配置云凭据，或本机识别为受支持的云厂商——其余情形前端隐藏卡片
	res.Supported = ok || (nodeID == 0 && dashboard.DetectCloudCached().Provider != "")
	if !ok {
		res.Configured = false
		if res.Supported {
			res.Error = "未配置云凭据：请到仪表盘「流量包详情 → 配置」填写本服务器所在云账号的 AK/SK"
		}
		return res
	}
	res.Configured = true
	res.Provider, res.ProviderLabel = creds.Provider, dashboard.CloudProviderLabel(creds.Provider)
	res.Region, res.InstanceID = creds.Region, creds.InstanceID
	if creds.Region == "" || creds.InstanceID == "" {
		res.Error = "缺少地域或实例 ID：请到仪表盘「流量包详情 → 配置」补全"
		return res
	}
	groups, err := fetchCloudSGRules(creds.Provider, creds)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Groups = groups
	return res
}

// cloudSGFetcher 各服务商规则列表查询（包级变量便于测试打桩）。
type cloudSGFetcher func(creds dashboard.CloudCreds) ([]CloudSGGroup, error)

var cloudSGFetchers = map[string]cloudSGFetcher{
	dashboard.CloudProviderTencent: tencentSGRules,
	dashboard.CloudProviderAliyun:  aliyunSGRules,
	dashboard.CloudProviderHuawei:  huaweiSGRules,
}

func fetchCloudSGRules(provider string, creds dashboard.CloudCreds) ([]CloudSGGroup, error) {
	fetch, ok := cloudSGFetchers[provider]
	if !ok {
		return nil, fmt.Errorf("该云服务商暂不支持安全组 API 托管")
	}
	return fetch(creds)
}

// ---- 腾讯云轻量（Lighthouse 实例防火墙，官方 SDK） ----

func tencentClient(ak, sk, region string) (*lighthouse.Client, error) {
	return lighthouse.NewClient(common.NewCredential(ak, sk), region, tprofile.NewClientProfile())
}

func tencentSGRules(creds dashboard.CloudCreds) ([]CloudSGGroup, error) {
	client, err := tencentClient(creds.AccessKey, creds.SecretKey, creds.Region)
	if err != nil {
		return nil, fmt.Errorf("腾讯云客户端创建失败：%w", err)
	}
	req := lighthouse.NewDescribeFirewallRulesRequest()
	req.InstanceId = tea.String(creds.InstanceID)
	req.Limit = tea.Int64(100)
	resp, err := client.DescribeFirewallRules(req)
	if err != nil {
		return nil, fmt.Errorf("腾讯云防火墙规则查询失败：%w", err)
	}
	rules := mapTencentRules(resp.Response.FirewallRuleSet)
	return []CloudSGGroup{{ID: "instance", Name: "实例防火墙", Rules: rules}}, nil
}

func mapTencentRules(set []*lighthouse.FirewallRuleInfo) []CloudSGRule {
	rules := []CloudSGRule{}
	for _, r := range set {
		if r == nil {
			continue
		}
		spec, _ := json.Marshal(map[string]string{
			"protocol": tea.StringValue(r.Protocol), "port": tea.StringValue(r.Port),
			"cidr": tea.StringValue(r.CidrBlock), "ipv6": tea.StringValue(r.Ipv6CidrBlock), "action": tea.StringValue(r.Action),
		})
		src := tea.StringValue(r.CidrBlock)
		if src == "" {
			src = tea.StringValue(r.Ipv6CidrBlock)
		}
		rules = append(rules, CloudSGRule{
			Ref:         string(spec),
			Protocol:    strings.ToLower(tea.StringValue(r.Protocol)),
			Port:        tea.StringValue(r.Port),
			Source:      src,
			Action:      strings.ToLower(tea.StringValue(r.Action)),
			Description: tea.StringValue(r.FirewallRuleDescription),
		})
	}
	return rules
}

// ---- 阿里云轻量（SWAS-OPEN 防火墙规则，官方 SDK） ----

func aliyunSGClient(ak, sk, region string) (*swasclient.Client, error) {
	cfg := &openapi.Config{
		AccessKeyId:     tea.String(ak),
		AccessKeySecret: tea.String(sk),
		Endpoint:        tea.String("swas-open." + region + ".aliyuncs.com"),
	}
	return swasclient.NewClient(cfg)
}

func aliyunSGRules(creds dashboard.CloudCreds) ([]CloudSGGroup, error) {
	client, err := aliyunSGClient(creds.AccessKey, creds.SecretKey, creds.Region)
	if err != nil {
		return nil, fmt.Errorf("阿里云客户端创建失败：%w", err)
	}
	req := &swasclient.ListFirewallRulesRequest{InstanceId: tea.String(creds.InstanceID)}
	resp, err := client.ListFirewallRules(req)
	if err != nil {
		return nil, fmt.Errorf("阿里云防火墙规则查询失败：%w", err)
	}
	rules := []CloudSGRule{}
	if resp != nil && resp.Body != nil {
		rules = mapAliyunRules(resp.Body.FirewallRules)
	}
	return []CloudSGGroup{{ID: "instance", Name: "实例防火墙", Rules: rules}}, nil
}

func mapAliyunRules(set []*swasclient.ListFirewallRulesResponseBodyFirewallRules) []CloudSGRule {
	rules := []CloudSGRule{}
	for _, r := range set {
		if r == nil {
			continue
		}
		rules = append(rules, CloudSGRule{
			Ref:         tea.StringValue(r.RuleId),
			Protocol:    strings.ToLower(tea.StringValue(r.RuleProtocol)),
			Port:        tea.StringValue(r.Port),
			Source:      tea.StringValue(r.SourceCidrIp),
			Action:      strings.ToLower(tea.StringValue(r.Policy)),
			Description: tea.StringValue(r.Remark),
		})
	}
	return rules
}

// ---- 华为云 Flexus L（VPC 安全组；签名直调，凭据同流量包） ----

func huaweiSGRules(creds dashboard.CloudCreds) ([]CloudSGGroup, error) {
	s := hwsign.Signer{AK: creds.AccessKey, SK: creds.SecretKey}
	projectID, err := huaweiProjectID(s, creds.Region)
	if err != nil {
		return nil, err
	}
	// ECS 详情定位实例所属安全组
	body, err := s.Do("GET", "https://ecs."+creds.Region+".myhuaweicloud.com",
		"/v1/"+projectID+"/cloudservers/"+creds.InstanceID, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("华为云 ECS 查询失败：%w", err)
	}
	var sv struct {
		Server struct {
			SecurityGroups []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"security_groups"`
		} `json:"server"`
	}
	if json.Unmarshal(body, &sv) != nil {
		return nil, fmt.Errorf("华为云 ECS 响应解析失败")
	}
	if len(sv.Server.SecurityGroups) == 0 {
		return nil, fmt.Errorf("实例未关联任何安全组")
	}
	endpoint := "https://vpc." + creds.Region + ".myhuaweicloud.com"
	groups := []CloudSGGroup{}
	for _, sg := range sv.Server.SecurityGroups {
		rules, err := huaweiFetchGroupRules(s, endpoint, projectID, sg.ID)
		if err != nil {
			return nil, err
		}
		groups = append(groups, CloudSGGroup{ID: sg.ID, Name: sg.Name, Rules: rules})
	}
	return groups, nil
}

type huaweiV3Rule struct {
	ID             string `json:"id"`
	Direction      string `json:"direction"`
	Ethertype      string `json:"ethertype"`
	Protocol       string `json:"protocol"`
	Multiport      string `json:"multiport"`
	RemoteIPPrefix string `json:"remote_ip_prefix"`
	Action         string `json:"action"`
	Description    string `json:"description"`
}

type huaweiV1Rule struct {
	ID             string `json:"id"`
	Direction      string `json:"direction"`
	Ethertype      string `json:"ethertype"`
	Protocol       string `json:"protocol"`
	PortRangeMin   int    `json:"port_range_min"`
	PortRangeMax   int    `json:"port_range_max"`
	RemoteIPPrefix string `json:"remote_ip_prefix"`
	Action         string `json:"action"`
	Description    string `json:"description"`
}

func mapHuaweiV3Rules(raw []huaweiV3Rule) []CloudSGRule {
	rules := []CloudSGRule{}
	for _, r := range raw {
		if r.Direction != "ingress" {
			continue
		}
		port := strings.TrimSpace(r.Multiport)
		if port == "" || strings.EqualFold(port, "all") {
			port = "ALL"
		}
		proto := strings.ToLower(strings.TrimSpace(r.Protocol))
		if proto == "" {
			proto = "all"
		}
		action := "accept"
		if strings.EqualFold(strings.TrimSpace(r.Action), "deny") {
			action = "drop"
		}
		rules = append(rules, CloudSGRule{
			Ref:         r.ID,
			Protocol:    proto,
			Port:        port,
			Source:      r.RemoteIPPrefix,
			Action:      action,
			Ethertype:   r.Ethertype,
			Description: r.Description,
		})
	}
	return rules
}

func mapHuaweiV1Rules(raw []huaweiV1Rule) []CloudSGRule {
	rules := []CloudSGRule{}
	for _, r := range raw {
		if r.Direction != "ingress" {
			continue
		}
		port := "ALL"
		if r.PortRangeMin > 0 {
			port = fmt.Sprintf("%d", r.PortRangeMin)
			if r.PortRangeMax != r.PortRangeMin && r.PortRangeMax > 0 {
				port = fmt.Sprintf("%d-%d", r.PortRangeMin, r.PortRangeMax)
			}
		}
		proto := strings.ToLower(strings.TrimSpace(r.Protocol))
		if proto == "" {
			proto = "all"
		}
		action := "accept"
		if strings.EqualFold(strings.TrimSpace(r.Action), "deny") {
			action = "drop"
		}
		rules = append(rules, CloudSGRule{
			Ref:         r.ID,
			Protocol:    proto,
			Port:        port,
			Source:      r.RemoteIPPrefix,
			Action:      action,
			Ethertype:   r.Ethertype,
			Description: r.Description,
		})
	}
	return rules
}

// huaweiFetchGroupRules 优先走 VPC v3 接口以准确获取 action（allow/deny）与 multiport，失败自动回退 v1。
func huaweiFetchGroupRules(s hwsign.Signer, endpoint, projectID, sgID string) ([]CloudSGRule, error) {
	q := url.Values{}
	q.Set("security_group_id", sgID)
	q.Set("limit", "200")
	if body, err := s.Do("GET", endpoint, "/v3/"+projectID+"/vpc/security-group-rules", q, nil); err == nil {
		var v3 struct {
			SecurityGroupRules []huaweiV3Rule `json:"security_group_rules"`
		}
		if json.Unmarshal(body, &v3) == nil {
			return mapHuaweiV3Rules(v3.SecurityGroupRules), nil
		}
	}
	rbody, err := s.Do("GET", endpoint, "/v1/"+projectID+"/security-group-rules", q, nil)
	if err != nil {
		return nil, fmt.Errorf("华为云安全组规则查询失败：%w", err)
	}
	var vr struct {
		SecurityGroupRules []huaweiV1Rule `json:"security_group_rules"`
	}
	if json.Unmarshal(rbody, &vr) != nil {
		return nil, fmt.Errorf("华为云安全组规则响应解析失败")
	}
	return mapHuaweiV1Rules(vr.SecurityGroupRules), nil
}

type hwProjectCacheEntry struct {
	id string
	at time.Time
}

var (
	hwProjectMu    sync.RWMutex
	hwProjectCache = map[string]hwProjectCacheEntry{}
)

const hwProjectCacheTTL = 30 * time.Minute

func resetHuaweiProjectCache() {
	hwProjectMu.Lock()
	hwProjectCache = map[string]hwProjectCacheEntry{}
	hwProjectMu.Unlock()
}

// huaweiProjectID 查询项目列表，取与地域同名项目的 project_id（兜底取第一个），带 30 分钟缓存。
func huaweiProjectID(s hwsign.Signer, region string) (string, error) {
	key := s.AK + "|" + region
	hwProjectMu.RLock()
	if ent, ok := hwProjectCache[key]; ok && time.Since(ent.at) < hwProjectCacheTTL {
		hwProjectMu.RUnlock()
		return ent.id, nil
	}
	hwProjectMu.RUnlock()

	body, err := s.Do("GET", "https://iam.myhuaweicloud.com", "/v3/projects", nil, nil)
	if err != nil {
		return "", fmt.Errorf("华为云 IAM 查询失败（请检查 AK/SK 与网络）：%w", err)
	}
	var v struct {
		Projects []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"projects"`
	}
	if json.Unmarshal(body, &v) != nil || len(v.Projects) == 0 {
		return "", fmt.Errorf("华为云 IAM 未返回项目列表，请确认 AK/SK 可用")
	}
	chosen := v.Projects[0].ID
	for _, p := range v.Projects {
		if region != "" && p.Name == region && p.ID != "" {
			chosen = p.ID
			break
		}
	}
	hwProjectMu.Lock()
	hwProjectCache[key] = hwProjectCacheEntry{id: chosen, at: time.Now()}
	hwProjectMu.Unlock()
	return chosen, nil
}

// ---- 新增/删除规则 ----

// cloudSGCreate POST /firewall/cloud-sg/rule：新增一条入站放行规则。
func cloudSGCreate(c *gin.Context) {
	var req struct {
		Node        uint   `json:"node"`
		GroupID     string `json:"group_id"` // 华为云安全组 ID；腾讯/阿里忽略
		Protocol    string `json:"protocol"` // tcp | udp | icmp | all
		Port        string `json:"port"`     // "80" | "80-90" | "ALL"（阿里云 ICMP 固定 -1/-1）
		Source      string `json:"source"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	creds, ok := dashboard.GetTrafficCloudCreds(dbh, req.Node)
	if !ok {
		core.Err(c, 400, "未配置云凭据：请到仪表盘「流量包详情 → 配置」填写")
		return
	}
	proto := strings.ToLower(strings.TrimSpace(req.Protocol))
	var protos []string
	if proto == "tcp+udp" || proto == "both" {
		protos = []string{"tcp", "udp"}
	} else {
		protos = []string{proto}
	}
	source := strings.TrimSpace(req.Source)
	if err := validateSource(source); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	description := strings.TrimSpace(req.Description)
	created, failures := 0, []string{}
	for _, p := range protos {
		if err := createCloudSGRule(creds, req.GroupID, p, req.Port, source, description); err != nil {
			failures = append(failures, fmt.Sprintf("%s：%v", strings.ToUpper(p), err))
		} else {
			created++
		}
	}
	if created == 0 && len(failures) > 0 {
		core.Err(c, 500, strings.Join(failures, "；"))
		return
	}
	invalidateCloudSG(req.Node)
	msg := fmt.Sprintf("已创建 %d 条云侧入站规则", created)
	if len(failures) > 0 {
		msg += "，部分失败：" + strings.Join(failures, "；")
	}
	core.OK(c, gin.H{"created": created, "failed": len(failures), "message": msg})
}

func tencentCIDRBlocks(source string) (cidr4, cidr6 string) {
	if strings.Contains(source, ":") {
		return "", source
	}
	if source == "" {
		return "0.0.0.0/0", ""
	}
	return source, ""
}

func cloudEthertype(source string) string {
	if strings.Contains(source, ":") {
		return "IPv6"
	}
	return "IPv4"
}

// createCloudSGRule 按服务商分发新增入站放行规则。
func createCloudSGRule(creds dashboard.CloudCreds, groupID, protocol, port, source, description string) error {
	proto := strings.ToLower(strings.TrimSpace(protocol))
	if proto != "tcp" && proto != "udp" && proto != "icmp" && proto != "all" {
		return fmt.Errorf("协议须为 tcp/udp/icmp/all：%s", protocol)
	}
	if err := validateSource(source); err != nil {
		return err
	}
	switch creds.Provider {
	case dashboard.CloudProviderTencent:
		client, err := tencentClient(creds.AccessKey, creds.SecretKey, creds.Region)
		if err != nil {
			return err
		}
		portV := strings.TrimSpace(port)
		if portV == "" {
			portV = "ALL"
		}
		if proto != "all" && portV != "ALL" && !portSpecRe.MatchString(portV) {
			return fmt.Errorf("端口格式须为 80 / 80-90 / 80,110：%s", port)
		}
		cidr4, cidr6 := tencentCIDRBlocks(source)
		rule := &lighthouse.FirewallRule{
			Protocol:                tea.String(strings.ToUpper(proto)),
			Port:                    tea.String(portV),
			Action:                  tea.String("accept"),
			FirewallRuleDescription: tea.String(description),
		}
		if cidr4 != "" {
			rule.CidrBlock = tea.String(cidr4)
		}
		if cidr6 != "" {
			rule.Ipv6CidrBlock = tea.String(cidr6)
		}
		req := lighthouse.NewCreateFirewallRulesRequest()
		req.InstanceId = tea.String(creds.InstanceID)
		req.FirewallRules = []*lighthouse.FirewallRule{rule}
		if _, err := client.CreateFirewallRules(req); err != nil {
			return fmt.Errorf("腾讯云创建规则失败：%w", err)
		}
		return nil
	case dashboard.CloudProviderAliyun:
		if strings.Contains(source, ":") {
			return fmt.Errorf("阿里云轻量防火墙 API 仅支持 IPv4 来源，IPv6 请使用本机防火墙或 IP 黑名单")
		}
		if proto == "all" {
			return fmt.Errorf("阿里云轻量不支持 ALL 协议规则，请分别添加 TCP 与 UDP")
		}
		if proto == "icmp" {
			port = "-1/-1"
		} else {
			p := strings.TrimSpace(port)
			if p == "" || strings.EqualFold(p, "all") {
				return fmt.Errorf("请填写端口或端口范围")
			}
			p = strings.ReplaceAll(p, "-", "/")
			if !strings.Contains(p, "/") {
				p = p + "/" + p
			}
			if !portSpecRe.MatchString(strings.ReplaceAll(strings.ReplaceAll(p, "/", "-"), "/-/-", "-1")) {
				return fmt.Errorf("端口格式须为 80 / 80-90：%s", port)
			}
			port = p
		}
		client, err := aliyunSGClient(creds.AccessKey, creds.SecretKey, creds.Region)
		if err != nil {
			return err
		}
		req := &swasclient.CreateFirewallRuleRequest{
			InstanceId:   tea.String(creds.InstanceID),
			RegionId:     tea.String(creds.Region),
			RuleProtocol: tea.String(strings.ToUpper(proto)),
			Port:         tea.String(port),
			Remark:       tea.String(description),
		}
		if _, err := client.CreateFirewallRule(req); err != nil {
			return fmt.Errorf("阿里云创建规则失败：%w", err)
		}
		return nil
	case dashboard.CloudProviderHuawei:
		s := hwsign.Signer{AK: creds.AccessKey, SK: creds.SecretKey}
		if groupID == "" {
			return fmt.Errorf("请选择安全组")
		}
		projectID, err := huaweiProjectID(s, creds.Region)
		if err != nil {
			return err
		}
		rule := map[string]any{
			"security_group_id": groupID,
			"direction":         "ingress",
			"ethertype":         cloudEthertype(source),
		}
		if proto != "all" {
			rule["protocol"] = proto
		}
		portV := strings.TrimSpace(port)
		if proto != "icmp" && proto != "all" && portV != "ALL" && portV != "" {
			start, end, err := parsePortRange(portV)
			if err != nil {
				return err
			}
			rule["port_range_min"] = start
			rule["port_range_max"] = end
		}
		if source != "" {
			rule["remote_ip_prefix"] = source
		}
		if description != "" {
			rule["description"] = description
		}
		payload, _ := json.Marshal(map[string]any{"security_group_rule": rule})
		if _, err := s.Do("POST", "https://vpc."+creds.Region+".myhuaweicloud.com",
			"/v1/"+projectID+"/security-group-rules", nil, payload); err != nil {
			return fmt.Errorf("华为云创建规则失败：%w", err)
		}
		return nil
	}
	return fmt.Errorf("该云服务商暂不支持安全组 API 托管")
}

// parsePortRange "80" → 80/80；"80-90" → 80/90。
func parsePortRange(spec string) (int, int, error) {
	startS, endS := spec, spec
	if i := strings.IndexByte(spec, '-'); i > 0 {
		startS, endS = spec[:i], spec[i+1:]
	}
	start, err1 := strconv.Atoi(startS)
	end, err2 := strconv.Atoi(endS)
	if err1 != nil || err2 != nil || start < 1 || end < start || end > 65535 {
		return 0, 0, fmt.Errorf("端口格式须为 80 / 80-90：%s", spec)
	}
	return start, end, nil
}

// cloudSGDelete POST /firewall/cloud-sg/rule/delete：按 ref 删除规则。
func cloudSGDelete(c *gin.Context) {
	var req struct {
		Node uint   `json:"node"`
		Ref  string `json:"ref"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if strings.TrimSpace(req.Ref) == "" {
		core.Err(c, 400, "缺少规则删除凭证 ref")
		return
	}
	creds, ok := dashboard.GetTrafficCloudCreds(dbh, req.Node)
	if !ok {
		core.Err(c, 400, "未配置云凭据：请到仪表盘「流量包详情 → 配置」填写")
		return
	}
	if err := deleteCloudSGRule(creds, req.Ref); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	invalidateCloudSG(req.Node)
	core.OK(c, gin.H{"deleted": true})
}

func cloudSGBatchDelete(c *gin.Context) {
	var req struct {
		Node uint     `json:"node"`
		Refs []string `json:"refs"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Refs) == 0 {
		core.Err(c, 400, "请选择要删除的云侧规则")
		return
	}
	if len(req.Refs) > 100 {
		core.Err(c, 400, "单次批量删除最多 100 条")
		return
	}
	creds, ok := dashboard.GetTrafficCloudCreds(dbh, req.Node)
	if !ok {
		core.Err(c, 400, "未配置云凭据：请到仪表盘「流量包详情 → 配置」填写")
		return
	}
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		deleted int
		failed  int
		lastErr string
	)
	sem := make(chan struct{}, 4)
	for _, rawRef := range req.Refs {
		ref := strings.TrimSpace(rawRef)
		if ref == "" {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(ref string) {
			defer wg.Done()
			defer func() { <-sem }()
			err := deleteCloudSGRule(creds, ref)
			mu.Lock()
			if err != nil {
				failed++
				lastErr = err.Error()
			} else {
				deleted++
			}
			mu.Unlock()
		}(ref)
	}
	wg.Wait()
	if deleted > 0 {
		invalidateCloudSG(req.Node)
	}
	msg := fmt.Sprintf("已删除 %d 条云侧规则", deleted)
	if failed > 0 {
		msg += fmt.Sprintf("，失败 %d 条（%s）", failed, lastErr)
	}
	core.OK(c, gin.H{"deleted": deleted, "failed": failed, "message": msg})
}

// deleteCloudSGRule 按服务商分发删除：腾讯按规则属性，阿里/华为按规则 ID。
func deleteCloudSGRule(creds dashboard.CloudCreds, ref string) error {
	switch creds.Provider {
	case dashboard.CloudProviderTencent:
		var spec struct{ Protocol, Port, Cidr, Ipv6, Action string }
		if json.Unmarshal([]byte(ref), &spec) != nil || spec.Protocol == "" {
			return fmt.Errorf("腾讯云删除凭证无效，请刷新规则列表后重试")
		}
		client, err := tencentClient(creds.AccessKey, creds.SecretKey, creds.Region)
		if err != nil {
			return err
		}
		req := lighthouse.NewDeleteFirewallRulesRequest()
		req.InstanceId = tea.String(creds.InstanceID)
		rule := &lighthouse.FirewallRule{
			Protocol: tea.String(spec.Protocol),
			Port:     tea.String(spec.Port),
			Action:   tea.String(spec.Action),
		}
		if spec.Cidr != "" {
			rule.CidrBlock = tea.String(spec.Cidr)
		}
		if spec.Ipv6 != "" {
			rule.Ipv6CidrBlock = tea.String(spec.Ipv6)
		}
		req.FirewallRules = []*lighthouse.FirewallRule{rule}
		if _, err := client.DeleteFirewallRules(req); err != nil {
			return fmt.Errorf("腾讯云删除规则失败：%w", err)
		}
		return nil
	case dashboard.CloudProviderAliyun:
		client, err := aliyunSGClient(creds.AccessKey, creds.SecretKey, creds.Region)
		if err != nil {
			return err
		}
		req := &swasclient.DeleteFirewallRuleRequest{
			InstanceId: tea.String(creds.InstanceID),
			RegionId:   tea.String(creds.Region),
			RuleId:     tea.String(ref),
		}
		if _, err := client.DeleteFirewallRule(req); err != nil {
			return fmt.Errorf("阿里云删除规则失败：%w", err)
		}
		return nil
	case dashboard.CloudProviderHuawei:
		s := hwsign.Signer{AK: creds.AccessKey, SK: creds.SecretKey}
		projectID, err := huaweiProjectID(s, creds.Region)
		if err != nil {
			return err
		}
		if _, err := s.Do("DELETE", "https://vpc."+creds.Region+".myhuaweicloud.com",
			"/v1/"+projectID+"/security-group-rules/"+ref, nil, nil); err != nil {
			return fmt.Errorf("华为云删除规则失败：%w", err)
		}
		return nil
	}
	return fmt.Errorf("该云服务商暂不支持安全组 API 托管")
}
