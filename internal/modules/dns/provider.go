// 各 DNS 服务商统一抽象：Provider 接口 + 注册表（spec 驱动前端动态表单）。
// 每个服务商一个实现文件，均使用官方 Go SDK（京东云/七牛暂不支持，见 Doc 说明）。
package dns

import (
	"fmt"
	"strings"
)

// Zone 一个解析域（zone）。
type Zone struct {
	ID   string `json:"id"`   // 服务商侧 zone 标识（name 或资源 ID）
	Name string `json:"name"` // 根域名（不带尾点）
}

// Record 一条解析记录。Name 统一为完整域名（小写、去尾点）。
type Record struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value"`
	TTL   int    `json:"ttl"`
	Line  string `json:"line,omitempty"` // 解析线路（国内厂商常见）
}

// Provider 服务商客户端统一接口。
type Provider interface {
	ListZones() ([]Zone, error)
	ListRecords(zone string) ([]Record, error)
	CreateRecord(zone, sub, rtype, value string, ttl int) (string, error)
	UpdateRecord(zone, recordID, sub, rtype, value string, ttl int) error
	DeleteRecord(zone, recordID string) error
}

// ---- 公共辅助 ----

// fullName 相对记录名转完整域名：""/"@" → zone。
func fullName(sub, zone string) string {
	zone = cleanName(zone)
	sub = cleanName(sub)
	if sub == "" || sub == "@" || sub == zone {
		return zone
	}
	return sub + "." + zone
}

// cleanName 规范化记录名：小写、去尾点、还原通配符转义（AWS \052）。
func cleanName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, ".")
	s = strings.ReplaceAll(s, "\\052", "*")
	return s
}

// fieldSpec 一个凭据字段（前端动态表单）。
type fieldSpec struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Secret      bool   `json:"secret,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
}

// providerSpec 服务商定义：ID 即账户持久化的 provider 值。
type providerSpec struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Sdk       string      `json:"sdk"` // 官方 SDK
	Supported bool        `json:"supported"`
	Doc       string      `json:"doc,omitempty"` // 暂不支持时的说明
	Fields    []fieldSpec `json:"fields"`
	Types     []string    `json:"types,omitempty"` // 支持的规范记录类型（前端过滤下拉）
	Build     func(map[string]string) (Provider, error) `json:"-"`
}

// PROVIDERS 支持的服务商（官方 SDK）。
var PROVIDERS = []providerSpec{
	{ID: "aliyun", Name: "阿里云解析 DNS", Sdk: "alibabacloud-go/alidns", Supported: true, Fields: []fieldSpec{
		{Key: "access_key", Label: "AccessKey ID", Required: true},
		{Key: "secret_key", Label: "AccessKey Secret", Secret: true, Required: true},
	}, Build: buildAliyun},
	{ID: "tencentcloud", Name: "腾讯云 DNSPod", Sdk: "tencentcloud-sdk-go", Supported: true, Fields: []fieldSpec{
		{Key: "secret_id", Label: "SecretId", Required: true},
		{Key: "secret_key", Label: "SecretKey", Secret: true, Required: true},
	}, Build: buildTencent},
	{ID: "huaweicloud", Name: "华为云解析 DNS", Sdk: "huaweicloud-sdk-go-v3", Supported: true, Fields: []fieldSpec{
		{Key: "access_key", Label: "Access Key Id", Required: true},
		{Key: "secret_key", Label: "Secret Access Key", Secret: true, Required: true},
		{Key: "region", Label: "Region（可选，默认 cn-north-4）", Placeholder: "cn-north-4"},
	}, Build: buildHuawei},
	{ID: "baiducloud", Name: "百度智能云解析", Sdk: "bce-sdk-go", Supported: true, Fields: []fieldSpec{
		{Key: "access_key", Label: "Access Key ID", Required: true},
		{Key: "secret_key", Label: "Secret Access Key", Secret: true, Required: true},
	}, Build: buildBaidu},
	{ID: "volcengine", Name: "火山引擎云解析 DNS", Sdk: "volcengine-go-sdk", Supported: true, Fields: []fieldSpec{
		{Key: "access_key", Label: "Access Key ID", Required: true},
		{Key: "secret_key", Label: "Secret Access Key", Secret: true, Required: true},
	}, Build: buildVolcengine},
	{ID: "jdcloud", Name: "京东云解析 DNS", Sdk: "jdcloud-api/jdcloud-sdk-go", Supported: true, Fields: []fieldSpec{
		{Key: "access_key", Label: "Access Key", Required: true},
		{Key: "secret_key", Label: "Secret Key", Secret: true, Required: true},
	}, Build: buildJDCloud},
	{ID: "azure", Name: "Azure DNS", Sdk: "azure-sdk-for-go", Supported: true, Fields: []fieldSpec{
		{Key: "tenant_id", Label: "Tenant ID", Required: true},
		{Key: "client_id", Label: "Client ID", Required: true},
		{Key: "client_secret", Label: "Client Secret", Secret: true, Required: true},
		{Key: "subscription_id", Label: "Subscription ID", Required: true},
	}, Build: buildAzure},
	{ID: "route53", Name: "AWS Route 53", Sdk: "aws-sdk-go-v2", Supported: true, Fields: []fieldSpec{
		{Key: "access_key", Label: "AWS Access Key ID", Required: true},
		{Key: "secret_key", Label: "AWS Secret Access Key", Secret: true, Required: true},
		{Key: "region", Label: "Region（可选，默认 us-east-1）", Placeholder: "us-east-1"},
	}, Build: buildAWS},
	{ID: "cloudflare", Name: "Cloudflare", Sdk: "cloudflare-go", Supported: true, Fields: []fieldSpec{
		{Key: "api_token", Label: "API Token", Secret: true, Required: true},
	}, Build: buildCloudflare},
}

// FindProvider 按 ID 查服务商定义。
func FindProvider(id string) *providerSpec {
	for i := range PROVIDERS {
		if PROVIDERS[i].ID == id {
			return &PROVIDERS[i]
		}
	}
	return nil
}

// PROVIDER_TYPES 各服务商支持的规范记录类型（canonical，见 recordtype.go）。
// SRV/CAA/PTR/URL/HTTPS/SVCB 各家 API 能力差异大，按 SDK/官方文档核实启用：
// 火山 SRV/CAA 值内嵌直传（官方解析记录类型文档含两者）；京东 SRV 拆 MxPriority/Port
// 独立字段、CAA 全串直传（SDK AddRR 模型注释 + 官方记录类型清单）；百度 SRV 文档
// 自相矛盾（一处列 SRV、两处仅 6 类）且 CAA 全部清单无，保守不启用。
var PROVIDER_TYPES = map[string][]string{
	"aliyun":       {"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "REDIRECT_URL", "FORWARD_URL"},
	"tencentcloud": {"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "REDIRECT_URL", "FORWARD_URL"},
	"huaweicloud":  {"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA"},
	"azure":        {"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "PTR"},
	"route53":      {"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "PTR", "HTTPS", "SVCB"},
	"cloudflare":   {"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA", "PTR", "HTTPS", "SVCB"},
	"baiducloud":   {"A", "AAAA", "CNAME", "TXT", "MX", "NS"},
	"volcengine":   {"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA"},
	"jdcloud":      {"A", "AAAA", "CNAME", "TXT", "MX", "NS", "SRV", "CAA"},
}

// supportedType 服务商是否支持该规范记录类型。
func supportedType(providerID, rtype string) bool {
	for _, t := range PROVIDER_TYPES[providerID] {
		if strings.EqualFold(t, rtype) {
			return true
		}
	}
	return false
}

// providerType 规范类型 → 服务商侧类型字符串（仅命名不同的服务商做映射）。
func providerType(providerID, rtype string) string {
	if providerID == "tencentcloud" {
		switch rtype {
		case "REDIRECT_URL":
			return "URL"
		case "FORWARD_URL":
			return "URL1"
		}
	}
	return rtype
}

func buildUnsupported(id string) (Provider, error) {
	if s := FindProvider(id); s != nil {
		return nil, fmt.Errorf("%s %s", s.Name, s.Doc)
	}
	return nil, fmt.Errorf("不支持的 DNS 服务商: %s", id)
}
