// CDN 厂商抽象：Provider 接口 + 厂商注册表 + 凭据组。
// 每家厂商一个实现文件（hscdn / aliyun_esa / aliyun_cdn / tencent_eo），
// cdn.go 只负责路由、绑定表与按厂商分发。
package cdn

import (
	"fmt"
	"net"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
)

// ConnectRequest 一键接入参数（厂商特有选项单独成字段）。
type ConnectRequest struct {
	SiteID         uint
	SiteName       string
	Domains        []string
	OriginAddr     string
	OriginProtocol string // http | https | follow（空=follow）
	ForceHTTPS     bool
	Coverage       string // cn | global | except_cn（统一键，各厂商映射后下发）
	CertPEM        string
	KeyPEM         string
	InstanceID     string // ESA 套餐实例（CreateSite 必填）
	PlanID         string // EdgeOne 套餐（CreateZone 绑定）
	DnsAccountID   uint   // ESA 归属校验 TXT 写入用
	PackageID      int64  // 恒枢云基础套餐 ID（0=系统自动选取）
	SoldPackageID  int64  // 恒枢云本次购买记录 ID（同款多份购买消歧）
}

// Provider 厂商接入实现统一接口。
type Provider interface {
	// Connect 建/补加速接入（幂等：本地已有绑定且远端在的域名跳过），返回逐域名结果。
	Connect(req ConnectRequest) ([]configItem, error)
	// PushCert 上传并绑定证书（幂等），返回逐域名结果（domain/ok/error/warn）。
	PushCert(list []CdnSite, certPEM, keyPEM string) []gin.H
	// Refresh 提交缓存刷新（list=站点绑定，zone 型厂商按其归属分发；urls 完整 URL）。
	Refresh(list []CdnSite, urls []string) error
	// RefreshCnames 重新拉取每条绑定的最新加速 CNAME（厂商侧分配值可能变更/就绪延迟）。
	RefreshCnames(list []CdnSite) map[string]string
	// Destroy 删除远端资源（尽力而为），返回删除数量与逐条错误。
	Destroy(list []CdnSite) (deleted int, errs []string)
}

// providerMeta 厂商元数据（前端下拉选项）。
type providerMeta struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Cred string `json:"cred"` // 凭据组: hscdn | aliyun | tencent
	Zone bool   `json:"zone"` // zone 型厂商（ESA 站点 / EdgeOne 站点级资源）
}

var providerList = []providerMeta{
	{ID: "hscdn", Name: "恒枢云 SCDN", Cred: "hscdn"},
	{ID: "aliyun_esa", Name: "阿里云 ESA", Cred: "aliyun", Zone: true},
	{ID: "aliyun_cdn", Name: "阿里云 CDN", Cred: "aliyun"},
	{ID: "tencent_eo", Name: "腾讯云 EdgeOne", Cred: "tencent", Zone: true},
}

func findProviderMeta(id string) *providerMeta {
	for i := range providerList {
		if providerList[i].ID == id {
			return &providerList[i]
		}
	}
	return nil
}

// coverage 统一加速区域键 → 厂商侧取值。
// ESA 与阿里云 CDN 同义（domestic/global/overseas）；EdgeOne 用 mainland。
func coverageESA(k string) string {
	switch k {
	case "cn":
		return "domestic"
	case "except_cn":
		return "overseas"
	default:
		return "global"
	}
}

func coverageEO(k string) string {
	switch k {
	case "cn":
		return "mainland"
	case "except_cn":
		return "overseas"
	default:
		return "global"
	}
}

// credField 凭据表单字段（前端动态渲染）。
type credField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Secret      bool   `json:"secret,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
}

// credGroup 凭据组：一家云账户可服务多个厂商（阿里云 ESA/CDN 共用 AK）。
type credGroup struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Setting string      `json:"-"`
	Fields  []credField `json:"fields"`
	// Validate 校验凭据，返回状态展示信息（username 等）。
	Validate func(creds map[string]string) (info map[string]any, err error)
}

var credGroups = []credGroup{
	{
		ID: "hscdn", Name: "恒枢云 SCDN", Setting: core.KCdnKey,
		Fields: []credField{{Key: "key", Label: "API 密钥", Secret: true, Required: true, Placeholder: "恒枢云控制台 →「API 密钥」复制"}},
		Validate: func(creds map[string]string) (map[string]any, error) {
			u, err := NewClient(creds["key"]).Me()
			if err != nil {
				return nil, err
			}
			return map[string]any{"username": u["username"]}, nil
		},
	},
	{
		ID: "aliyun", Name: "阿里云（ESA / CDN 共用）", Setting: core.KCdnAliyunKey,
		Fields: []credField{
			{Key: "access_key_id", Label: "AccessKey ID", Required: true, Placeholder: "阿里云 RAM 控制台创建"},
			{Key: "access_key_secret", Label: "AccessKey Secret", Secret: true, Required: true},
		},
		Validate: validateAliyunCreds,
	},
	{
		ID: "tencent", Name: "腾讯云（EdgeOne）", Setting: core.KCdnTencentKey,
		Fields: []credField{
			{Key: "secret_id", Label: "SecretId", Required: true, Placeholder: "腾讯云访问管理 API 密钥"},
			{Key: "secret_key", Label: "SecretKey", Secret: true, Required: true},
		},
		Validate: validateTencentCreds,
	},
}

func findCredGroup(id string) *credGroup {
	for i := range credGroups {
		if credGroups[i].ID == id {
			return &credGroups[i]
		}
	}
	return nil
}

// ---- 凭据存取 ----

// creds 解密指定凭据组（hscdn 兼容旧单键格式）。
func (m *Module) creds(group string) map[string]string {
	g := findCredGroup(group)
	if g == nil {
		return nil
	}
	raw := core.GetSetting(m.db, g.Setting)
	if raw == "" {
		return nil
	}
	if group == "hscdn" {
		if key := decryptSecret(raw); key != "" {
			return map[string]string{"key": key}
		}
		return nil
	}
	return decryptJSON(raw)
}

// saveCreds 校验并加密保存凭据组，返回展示信息。
func (m *Module) saveCreds(group string, creds map[string]string) (map[string]any, error) {
	g := findCredGroup(group)
	if g == nil {
		return nil, fmt.Errorf("未知凭据组: %s", group)
	}
	for _, f := range g.Fields {
		if f.Required && strings.TrimSpace(creds[f.Key]) == "" {
			return nil, fmt.Errorf("%s 不能为空", f.Label)
		}
	}
	info, err := g.Validate(creds)
	if err != nil {
		return nil, err
	}
	var raw string
	if group == "hscdn" {
		raw = encryptSecret(creds["key"])
	} else {
		raw = encryptJSON(creds)
	}
	if err := core.SetSetting(m.db, g.Setting, raw); err != nil {
		return nil, err
	}
	return info, nil
}

// providerFor 组装厂商实现（凭据缺失返回错误）。
func (m *Module) providerFor(id string) (Provider, error) {
	meta := findProviderMeta(id)
	if meta == nil {
		return nil, fmt.Errorf("不支持的 CDN 厂商: %s", id)
	}
	creds := m.creds(meta.Cred)
	switch id {
	case "hscdn":
		key := creds["key"]
		if key == "" {
			return nil, fmt.Errorf("未配置恒枢云 API 密钥")
		}
		return &hscdnProvider{m: m, cl: NewClient(key)}, nil
	case "aliyun_esa":
		return buildESA(m, creds)
	case "aliyun_cdn":
		return buildAliyunCDN(m, creds)
	case "tencent_eo":
		return buildEO(m, creds)
	}
	return nil, fmt.Errorf("不支持的 CDN 厂商: %s", id)
}

// ---- 公共辅助 ----

// multiTLDs 常见多段后缀（根域推断用，取注册域 = 后缀前一标签）。
var multiTLDs = map[string]bool{
	"co.uk": true, "org.uk": true, "me.uk": true, "co.jp": true, "co.kr": true,
	"com.cn": true, "net.cn": true, "org.cn": true, "gov.cn": true, "com.hk": true,
	"org.hk": true, "com.tw": true, "org.tw": true, "com.au": true, "net.au": true,
	"co.in": true, "net.in": true, "org.in": true, "com.sg": true, "com.br": true,
	"com.mx": true, "co.nz": true, "org.nz": true, "net.nz": true, "com.tr": true,
	"co.za": true, "com.ar": true, "com.vn": true, "com.my": true, "co.id": true,
	"co.th": true, "com.ph": true, "com.ua": true, "com.pl": true, "co.il": true,
}

// rootDomain 推断注册根域（zone 型厂商按根域建站点）：多段后缀取前三段，否则取后两段。
func rootDomain(d string) string {
	d = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(d)), ".")
	labels := strings.Split(d, ".")
	if len(labels) <= 2 {
		return d
	}
	tail := strings.Join(labels[len(labels)-2:], ".")
	if multiTLDs[tail] && len(labels) >= 3 {
		return strings.Join(labels[len(labels)-3:], ".")
	}
	return tail
}

// rootGroup 按根域分组的有序结果。
type rootGroup struct {
	Root    string
	Domains []string
}

// groupByRoot 按根域分组（保持出现顺序）。
func groupByRoot(domains []string) []rootGroup {
	seen := map[string]int{}
	var out []rootGroup
	for _, d := range domains {
		r := rootDomain(d)
		if idx, ok := seen[r]; ok {
			out[idx].Domains = append(out[idx].Domains, d)
			continue
		}
		seen[r] = len(out)
		out = append(out, rootGroup{Root: r, Domains: []string{d}})
	}
	return out
}

// isIP 判断回源地址是否为 IP（zone 型厂商记录类型选择）。
func isIP(addr string) bool { return net.ParseIP(addr) != nil }

// protoOriginProtocol 统一回源协议 → EdgeOne 枚举。
func protoOriginProtocol(proto string) string {
	switch proto {
	case "http":
		return "HTTP"
	case "https":
		return "HTTPS"
	default:
		return "FOLLOW"
	}
}
