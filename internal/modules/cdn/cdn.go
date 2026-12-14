// Package cdn CDN 加速：网站一键上 CDN（恒枢云 SCDN / 阿里云 ESA / 阿里云 CDN / 腾讯云 EdgeOne）。
// 自动创建厂商侧加速资源（回源本机/自定义）、上传绑定面板托管证书、
// 委托 DNS 模块把加速域名 CNAME 到厂商分配值（清理同名 A 记录）。
// 凭据 AES-GCM 加密落库（模式与 DNS 模块一致）；厂商抽象见 provider.go。
package cdn

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/config"
	"cnb.cool/hanyuxin/panel/internal/core"
	dnsm "cnb.cool/hanyuxin/panel/internal/modules/dns"
	"cnb.cool/hanyuxin/panel/internal/selfcert"
)

// CdnSite CDN 站点绑定：面板站点域名 ↔ 厂商侧加速资源。
type CdnSite struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	SiteID        uint      `gorm:"index" json:"site_id"`
	Provider      string    `gorm:"size:32;index;default:hscdn" json:"provider"` // hscdn | aliyun_esa | aliyun_cdn | tencent_eo
	Domain        string    `gorm:"size:256" json:"domain"`                      // 加速域名
	CdnSiteID     int64     `json:"cdn_site_id"`                                 // 恒枢云站点 ID（0=创建失败待重试）
	RemoteID      string    `gorm:"size:128" json:"remote_id"`                   // 厂商侧资源 ID（ESA 记录 ID；域名型厂商=域名）
	ZoneID        string    `gorm:"size:128" json:"zone_id"`                     // zone 型厂商的站点/zone ID
	Cname         string    `gorm:"size:256" json:"cname"`                       // 厂商分配的 CNAME 目标
	PackageID     int64     `gorm:"default:0" json:"package_id"`                 // 恒枢云基础套餐 ID（0=系统自动选取套餐）
	SoldPackageID int64     `gorm:"default:0" json:"sold_package_id"`            // 恒枢云本次购买记录 ID（同款多份购买消歧，0=未指定）
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (CdnSite) TableName() string { return "cdn_sites" }

// panelSite sites 表只读投影（避免反向依赖 website 模块）。
type panelSite struct {
	ID      uint   `gorm:"primaryKey"`
	Name    string
	Domains string
	SSLCert string
	SSLKey  string
}

func (panelSite) TableName() string { return "sites" }

// ---- AES-GCM 加密（模式与 DNS 模块一致：server.secret 优先，缺省落 dataDir/.cdn.key） ----

var cryptKey []byte

func initCrypt(cfg *config.Config) {
	if cfg.Server.Secret != "" {
		if k, err := hex.DecodeString(cfg.Server.Secret); err == nil && len(k) >= 32 {
			cryptKey = k[:32]
			return
		}
	}
	keyPath := cfg.DataDir + "/.cdn.key"
	if b, err := os.ReadFile(keyPath); err == nil && len(b) >= 32 {
		cryptKey = b[:32]
		return
	}
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	_ = os.WriteFile(keyPath, k, 0o600)
	cryptKey = k
	slog.Info("已生成 CDN 凭据加密密钥", "path", keyPath)
}

func sealGCM(raw []byte) string {
	if len(cryptKey) == 0 {
		return ""
	}
	block, err := aes.NewCipher(cryptKey)
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ""
	}
	nonce := make([]byte, gcm.NonceSize())
	_, _ = io.ReadFull(rand.Reader, nonce)
	return hex.EncodeToString(gcm.Seal(nonce, nonce, raw, nil))
}

func openGCM(s string) []byte {
	if s == "" || len(cryptKey) == 0 {
		return nil
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b) < 12 {
		return nil
	}
	block, _ := aes.NewCipher(cryptKey)
	gcm, _ := cipher.NewGCM(block)
	ns := gcm.NonceSize()
	plain, err := gcm.Open(nil, b[:ns], b[ns:], nil)
	if err != nil {
		return nil
	}
	return plain
}

// encryptSecret 恒枢云单键格式（兼容旧数据：{"key": s}）。
func encryptSecret(s string) string { return encryptJSON(map[string]string{"key": s}) }

func decryptSecret(s string) string { return decryptJSON(s)["key"] }

// encryptJSON/decryptJSON 通用凭据 JSON 加密落库。
func encryptJSON(v any) string {
	raw, _ := json.Marshal(v)
	return sealGCM(raw)
}

func decryptJSON(s string) map[string]string {
	plain := openGCM(s)
	if plain == nil {
		return nil
	}
	var out map[string]string
	if json.Unmarshal(plain, &out) != nil {
		return nil
	}
	return out
}

type Module struct {
	db      *gorm.DB
	dataDir string
}

func New(db *gorm.DB, dataDir string) *Module { return &Module{db: db, dataDir: dataDir} }

// InitCrypt 由主程序在模块组装时调用（需 config）。
func (m *Module) InitCrypt(cfg *config.Config) { initCrypt(cfg) }

func (m *Module) Start() error {
	if err := m.db.AutoMigrate(&CdnSite{}); err != nil {
		return err
	}
	// 旧数据回填：历史绑定均为恒枢云
	m.db.Model(&CdnSite{}).Where("provider = '' OR provider IS NULL").Update("provider", "hscdn")
	return nil
}

func (m *Module) Register(api gin.IRouter) {
	g := api.Group("/cdn")
	g.GET("/status", m.status)
	g.GET("/options", m.options)
	g.POST("/key", m.saveKey)
	g.DELETE("/key", m.clearKey)
	g.GET("/bindings", m.allBindings)
	g.GET("/sites/:siteID", m.siteBindings)
	g.POST("/sites/:siteID", m.configure)
	g.POST("/sites/:siteID/cname", m.syncCname)
	g.POST("/sites/:siteID/push-cert", m.pushCert)
	g.POST("/sites/:siteID/refresh", m.refresh)
	g.DELETE("/sites/:siteID", m.destroy)
}

// ---- 凭据 ----

// status 各厂商凭据配置/有效性（含兼容旧前端的顶层 hscdn 字段）与服务器公网 IP（默认回源）。
func (m *Module) status(c *gin.Context) {
	out := gin.H{"server_ip": publicIPv4()}
	var hs gin.H
	for i := range credGroups {
		g := &credGroups[i]
		info := gin.H{"configured": false, "valid": false}
		creds := m.creds(g.ID)
		if creds != nil {
			info["configured"] = true
			if v, err := g.Validate(creds); err == nil {
				info["valid"] = true
				for k, val := range v {
					info[k] = val
				}
				if g.ID == "hscdn" {
					if pkgs, perr := NewClient(creds["key"]).Packages(); perr == nil {
						info["packages"] = pkgs
					}
				}
			} else {
				info["error"] = err.Error()
			}
		}
		out[g.ID] = info
		if g.ID == "hscdn" {
			hs = info
		}
	}
	// 兼容旧字段：顶层 = 恒枢云状态
	for _, k := range []string{"configured", "valid", "username", "packages", "error"} {
		out[k] = hs[k]
	}
	core.OK(c, out)
}

// saveKey 保存凭据组：{provider, key | access_key_id+access_key_secret | secret_id+secret_key}。
func (m *Module) saveKey(c *gin.Context) {
	var req map[string]string
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	group := strings.TrimSpace(req["provider"])
	if group == "" {
		group = "hscdn"
	}
	info, err := m.saveCreds(group, req)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	core.OK(c, gin.H{"provider": group, "info": info})
}

func (m *Module) clearKey(c *gin.Context) {
	group := c.DefaultQuery("provider", "hscdn")
	g := findCredGroup(group)
	if g == nil {
		core.Err(c, 400, "未知凭据组: "+group)
		return
	}
	if err := core.SetSetting(m.db, g.Setting, ""); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}

// options 厂商接入选项（zone 型厂商的套餐列表）。
func (m *Module) options(c *gin.Context) {
	switch c.Query("provider") {
	case "aliyun_esa":
		pv, err := m.providerFor("aliyun_esa")
		if err != nil {
			core.Err(c, 400, err.Error())
			return
		}
		core.OK(c, gin.H{"instances": pv.(*esaProvider).ESAOptions()})
	case "tencent_eo":
		pv, err := m.providerFor("tencent_eo")
		if err != nil {
			core.Err(c, 400, err.Error())
			return
		}
		core.OK(c, gin.H{"plans": pv.(*eoProvider).EOOptions()})
	default:
		core.OK(c, gin.H{})
	}
}

// ---- 绑定 ----

func (m *Module) allBindings(c *gin.Context) {
	var list []CdnSite
	m.db.Order("id ASC").Find(&list)
	core.OK(c, list)
}

func (m *Module) siteBindings(c *gin.Context) {
	siteID, _ := strconv.Atoi(c.Param("siteID"))
	var list []CdnSite
	m.db.Where("site_id = ?", siteID).Order("id ASC").Find(&list)
	core.OK(c, list)
}

// ---- 一键配置 ----

type configItem struct {
	Domain    string   `json:"domain"`
	Provider  string   `json:"provider,omitempty"`
	Action    string   `json:"action"` // created | exists | failed
	CdnSiteID int64    `json:"cdn_site_id,omitempty"`
	ZoneID    string   `json:"zone_id,omitempty"`
	Cname     string   `json:"cname,omitempty"`
	Verify    string   `json:"verify,omitempty"` // 公网解析验证结果（开通成功且已分配 CNAME 值时）
	Error     string   `json:"error,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
}

// verifyCname 自动验证加速域名的公网解析是否已指向厂商分配的 CNAME 值（开通后立即验证，
// 覆盖未选 DNS 账户手动配置 CNAME 的场景）。判定：CNAME 链命中目标值，或解析 IP 与
// 目标值解析 IP 有交集（边缘按域名分配节点名，多跳链路用 IP 才可比）。
func verifyCname(domain, target string) string {
	target = strings.TrimSuffix(strings.TrimSpace(target), ".")
	if target == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	r := net.DefaultResolver
	cur := ""
	if cname, err := r.LookupCNAME(ctx, domain); err == nil {
		cname = strings.TrimSuffix(cname, ".")
		if strings.EqualFold(cname, target) {
			return "已生效（解析已指向 " + target + "）"
		}
		if cname != "" && !strings.EqualFold(cname, domain) {
			cur = "CNAME → " + cname
		}
	}
	dips, err1 := r.LookupIPAddr(ctx, domain)
	tips, err2 := r.LookupIPAddr(ctx, target)
	if err1 == nil && err2 == nil && len(dips) > 0 && len(tips) > 0 {
		set := map[string]bool{}
		for _, ip := range tips {
			set[ip.IP.String()] = true
		}
		for _, ip := range dips {
			if set[ip.IP.String()] {
				return "已生效（解析 IP 与加速目标一致）"
			}
		}
	}
	if cur == "" && err1 == nil && len(dips) > 0 {
		parts := make([]string, 0, 2)
		for _, ip := range dips {
			if len(parts) == 2 {
				break
			}
			parts = append(parts, ip.IP.String())
		}
		cur = "A → " + strings.Join(parts, ",")
	}
	if cur == "" {
		cur = "无解析"
	}
	return "未生效：当前解析 " + cur + "，请添加 CNAME 记录 → " + target + "（若刚配置，DNS 生效需几分钟到数小时）"
}

// configure 站点一键上 CDN（幂等：已有绑定的域名跳过）：按所选厂商创建加速资源 →
// （站点配了托管证书时）上传证书并绑定 → 选了 DNS 账户时后台自动写 CNAME。
func (m *Module) configure(c *gin.Context) {
	siteID, _ := strconv.Atoi(c.Param("siteID"))
	var req struct {
		Provider       string `json:"provider"`         // hscdn（默认）| aliyun_esa | aliyun_cdn | tencent_eo
		PackageID      int64  `json:"package_id"`       // 恒枢云基础套餐 ID（0=系统自动选取）
		SoldPackageID  int64  `json:"sold_package_id"`  // 恒枢云本次购买记录 ID
		OriginAddr     string `json:"origin_addr"`
		OriginProtocol string `json:"origin_protocol"` // http | https | follow（空=follow）
		ForceHTTPS     bool   `json:"force_https"`
		Coverage       string `json:"coverage"` // cn | global | except_cn
		InstanceID     string `json:"instance_id"` // ESA 套餐实例（空=自动选取）
		PlanID         string `json:"plan_id"`     // EdgeOne 套餐（空=自动选取）
		DnsAccountID   uint   `json:"dns_account_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	provider := strings.TrimSpace(req.Provider)
	if provider == "" {
		provider = "hscdn"
	}
	meta := findProviderMeta(provider)
	if meta == nil {
		core.Err(c, 400, "不支持的 CDN 厂商: "+provider)
		return
	}
	var ps panelSite
	if err := m.db.First(&ps, siteID).Error; err != nil {
		core.Err(c, 404, "站点不存在")
		return
	}
	// 同一站点不混用厂商（CNAME 归属与证书链路都按厂商成套）
	var mixed int64
	m.db.Model(&CdnSite{}).Where("site_id = ? AND provider <> ? AND provider <> ''", siteID, provider).Count(&mixed)
	if mixed > 0 {
		var old CdnSite
		m.db.Where("site_id = ?", siteID).First(&old)
		core.Err(c, 400, fmt.Sprintf("该站点已接入 %s，不能混用多个 CDN 厂商；请先在 CDN 管理中删除现有绑定后再切换", old.Provider))
		return
	}
	pv, err := m.providerFor(provider)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	proto := strings.TrimSpace(req.OriginProtocol)
	if proto == "" {
		proto = "follow"
	}
	if proto != "http" && proto != "https" && proto != "follow" {
		core.Err(c, 400, "回源协议仅支持 http / https / follow")
		return
	}
	addr := strings.TrimSpace(req.OriginAddr)
	if addr == "" {
		addr = publicIPv4()
	}
	if addr == "" {
		core.Err(c, 400, "未探测到服务器公网 IPv4，请手动填写回源地址（如服务器有公网 IPv4 直填即可）")
		return
	}
	domains := cdnDomains(ps.Domains)
	if len(domains) == 0 {
		core.Err(c, 400, "站点没有可加速的域名（泛域名/纯 IP 不支持）")
		return
	}
	if len(domains) > 20 {
		core.Err(c, 400, fmt.Sprintf("域名数超过上限（%d 个），请精简后重试", len(domains)))
		return
	}
	var certPEM, keyPEM string
	if ps.SSLCert != "" && ps.SSLKey != "" {
		// 站点已配托管证书：读出后按域名上传绑定，保证 CDN 边缘 HTTPS 可用
		if b, err := os.ReadFile(ps.SSLCert); err == nil {
			certPEM = string(b)
		}
		if b, err := os.ReadFile(ps.SSLKey); err == nil {
			keyPEM = string(b)
		}
	}
	items, err := pv.Connect(ConnectRequest{
		SiteID:         uint(siteID),
		SiteName:       ps.Name,
		Domains:        domains,
		OriginAddr:     addr,
		OriginProtocol: proto,
		ForceHTTPS:     req.ForceHTTPS,
		Coverage:       req.Coverage,
		CertPEM:        certPEM,
		KeyPEM:         keyPEM,
		InstanceID:     req.InstanceID,
		PlanID:         req.PlanID,
		DnsAccountID:   req.DnsAccountID,
		PackageID:      req.PackageID,
		SoldPackageID:  req.SoldPackageID,
	})
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	// DNS 接入解析（同步执行，失败不阻断 CDN 站点开通）：CNAME 指向厂商分配值，清理同名 A/AAAA 记录
	var pairs []dnsm.CnamePair
	for _, it := range items {
		if it.Error == "" && it.Cname != "" {
			pairs = append(pairs, dnsm.CnamePair{Domain: it.Domain, Cname: it.Cname})
		}
	}
	var dnsItems []dnsm.ResolveItem
	if req.DnsAccountID > 0 && len(pairs) > 0 {
		dnsItems = dnsm.CnameForSiteSync(m.db, req.DnsAccountID, ps.Name, pairs)
	}
	// 解析自动化验证：开通成功的域名查公网解析是否已指向厂商分配值（选/未选 DNS 账户都验证）
	for i := range items {
		if items[i].Error == "" && items[i].Cname != "" {
			items[i].Verify = verifyCname(items[i].Domain, items[i].Cname)
		}
	}
	core.OK(c, gin.H{"items": items, "dns": dnsItems})
}

// cdnDomains 站点绑定域名里可加速的部分：跳过泛域名/纯 IP/非法形态。
func cdnDomains(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ' ' || r == ',' || r == ';' || r == '\n' })
	var out []string
	seen := map[string]bool{}
	for _, f := range fields {
		d := strings.ToLower(strings.TrimSpace(f))
		if d == "" || !strings.Contains(d, ".") || strings.HasPrefix(d, "*.") || net.ParseIP(d) != nil || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

// ---- 绑定运维 ----

// providerBindingGroup 按厂商分组的绑定（运维操作按厂商分发）。
type providerBindingGroup struct {
	provider string
	items    []CdnSite
}

func groupByProvider(list []CdnSite) []providerBindingGroup {
	seen := map[string]int{}
	var out []providerBindingGroup
	for _, b := range list {
		p := b.Provider
		if p == "" {
			p = "hscdn"
		}
		if idx, ok := seen[p]; ok {
			out[idx].items = append(out[idx].items, b)
			continue
		}
		seen[p] = len(out)
		out = append(out, providerBindingGroup{provider: p, items: []CdnSite{b}})
	}
	return out
}

// activeBindings 生效绑定（恒枢云：cdn_site_id>0；其他厂商：remote_id 非空）。
func activeBindings(list []CdnSite) []CdnSite {
	out := make([]CdnSite, 0, len(list))
	for _, b := range list {
		if b.CdnSiteID > 0 || b.RemoteID != "" {
			out = append(out, b)
		}
	}
	return out
}

// syncCname 重新同步 CNAME 解析（先从厂商回读最新分配值，再写 DNS）。
func (m *Module) syncCname(c *gin.Context) {
	siteID, _ := strconv.Atoi(c.Param("siteID"))
	var req struct {
		DnsAccountID uint `binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	var list []CdnSite
	m.db.Where("site_id = ?", siteID).Find(&list)
	list = activeBindings(list)
	if len(list) == 0 {
		core.Err(c, 400, "该站点还没有生效的 CDN 绑定")
		return
	}
	ps := panelSite{Name: fmt.Sprintf("site-%d", siteID)}
	_ = m.db.First(&ps, siteID).Error // 名字仅用于解析日志留痕，查不到用占位
	var fetchErrs []string
	pairs := make([]dnsm.CnamePair, 0, len(list))
	for _, grp := range groupByProvider(list) {
		pv, err := m.providerFor(grp.provider)
		if err != nil {
			fetchErrs = append(fetchErrs, err.Error())
			continue
		}
		latest := pv.RefreshCnames(grp.items)
		for _, b := range grp.items {
			cn := b.Cname
			if v, ok := latest[b.Domain]; ok && v != "" {
				cn = v
				if v != b.Cname {
					m.db.Model(&CdnSite{}).Where("id = ?", b.ID).Update("cname", v)
				}
			}
			if cn != "" {
				pairs = append(pairs, dnsm.CnamePair{Domain: b.Domain, Cname: cn})
			}
		}
	}
	res := dnsm.CnameForSiteSync(m.db, req.DnsAccountID, ps.Name, pairs)
	failed := 0
	for _, it := range res {
		if it.Status == "failed" {
			failed++
		}
	}
	core.OK(c, gin.H{"synced": len(res), "failed": failed, "items": res, "errors": fetchErrs})
}

// pushCert 将站点当前托管证书上传厂商并绑定到全部 CDN 绑定
// （建站接入、证书签发/续期/手动上传后的链路同步共用入口，见 PushCertForSite）。
func (m *Module) pushCert(c *gin.Context) {
	siteID, _ := strconv.Atoi(c.Param("siteID"))
	items, err := PushCertForSite(m.db, uint(siteID))
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	okCount := 0
	for _, it := range items {
		if v, _ := it["ok"].(bool); v {
			okCount++
		}
	}
	core.OK(c, gin.H{"items": items, "ok": okCount})
}

// PushCertForSite 证书链路同步的可复用入口：读取站点托管证书上传厂商并绑定到
// 全部 CDN 绑定（按厂商分发，上传幂等）。供 Web 流程与证书模块
// （续期/手动上传后自动推送边缘）共用。无绑定/无证书时返回空结果。
func PushCertForSite(db *gorm.DB, siteID uint) ([]gin.H, error) {
	m := New(db, "")
	var ps panelSite
	if err := m.db.First(&ps, siteID).Error; err != nil {
		return nil, fmt.Errorf("站点不存在")
	}
	if ps.SSLCert == "" || ps.SSLKey == "" {
		return []gin.H{}, nil // 站点未配证书：无事可做（不算错误）
	}
	certPEM, err1 := os.ReadFile(ps.SSLCert)
	keyPEM, err2 := os.ReadFile(ps.SSLKey)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("读取证书文件失败（证书可能已被删除）")
	}
	var list []CdnSite
	m.db.Where("site_id = ?", siteID).Find(&list)
	list = activeBindings(list)
	if len(list) == 0 {
		return []gin.H{}, nil // 未接入 CDN：无事可做
	}
	return m.pushCertTo(list, string(certPEM), string(keyPEM)), nil
}

func (m *Module) pushCertTo(list []CdnSite, certPEM, keyPEM string) []gin.H {
	items := make([]gin.H, 0, len(list))
	for _, grp := range groupByProvider(list) {
		pv, err := m.providerFor(grp.provider)
		if err != nil {
			for _, b := range grp.items {
				items = append(items, gin.H{"domain": b.Domain, "ok": false, "error": err.Error()})
			}
			continue
		}
		items = append(items, pv.PushCert(grp.items, certPEM, keyPEM)...)
	}
	return items
}

// refresh 缓存刷新：urls 为空时默认刷新各绑定域名首页（https://<domain>/）。
func (m *Module) refresh(c *gin.Context) {
	siteID, _ := strconv.Atoi(c.Param("siteID"))
	var req struct {
		Urls []string `json:"urls"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	var list []CdnSite
	m.db.Where("site_id = ?", siteID).Find(&list)
	list = activeBindings(list)
	if len(list) == 0 {
		core.Err(c, 400, "该站点还没有生效的 CDN 绑定")
		return
	}
	urls := req.Urls
	if len(urls) == 0 {
		for _, b := range list {
			urls = append(urls, "https://"+b.Domain+"/")
		}
	}
	var lastErr error
	for _, grp := range groupByProvider(list) {
		pv, err := m.providerFor(grp.provider)
		if err != nil {
			lastErr = err
			continue
		}
		if err := pv.Refresh(grp.items, urls); err != nil {
			lastErr = err
		}
	}
	if lastErr != nil {
		core.Err(c, 500, lastErr.Error())
		return
	}
	core.OK(c, gin.H{"count": len(urls)})
}

// destroy 删除该站点的全部 CDN 绑定（厂商侧资源一并删除，不可撤销）。
// 凭据失效/删除失败时仅删本地绑定并逐条返回原因。
func (m *Module) destroy(c *gin.Context) {
	siteID, _ := strconv.Atoi(c.Param("siteID"))
	deleted, errs := DestroyForSite(m.db, uint(siteID))
	core.OK(c, gin.H{"deleted": deleted, "errors": errs})
}

// DestroyForSite 删除链路的可复用入口：删除面板站点对应的全部厂商侧 CDN 资源并清除本地绑定。
// 供 CDN 管理端点与网站删除链路共用。未配置凭据时仅清本地绑定并把原因计入 errs。
func DestroyForSite(db *gorm.DB, siteID uint) (deleted int, errs []string) {
	m := New(db, "")
	var list []CdnSite
	m.db.Where("site_id = ?", siteID).Find(&list)
	if len(list) == 0 {
		return 0, nil
	}
	for _, grp := range groupByProvider(list) {
		pv, err := m.providerFor(grp.provider)
		if err != nil {
			errs = append(errs, grp.provider+": "+err.Error()+"——本地清理依据已保留，配置凭据后重新删除即可重试")
			continue
		}
		d, es := pv.Destroy(grp.items)
		deleted += d
		errs = append(errs, es...)
	}
	return deleted, errs
}

// ---- 辅助 ----

// publicIPv4 回源默认地址：严格公网 IPv4（用户指定默认 IPv4；CDN 回源走 v4 兼容性最好，
// 探测链路含外部服务出口探测，NAT 云机同样能拿到真实公网 IPv4）。探测不到返回空串，绝不回退 IPv6。
func publicIPv4() string {
	for _, ip := range selfcert.PublicIPs() {
		if ip.To4() != nil {
			return ip.String()
		}
	}
	return ""
}

// hostOfURL 取 URL 的主机名（小写；无 scheme 按 https 处理）。
func hostOfURL(u string) string {
	s := strings.TrimSpace(u)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	if parsed, err := url.Parse(s); err == nil {
		return strings.ToLower(parsed.Hostname())
	}
	return ""
}
