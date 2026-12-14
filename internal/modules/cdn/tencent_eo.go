// 腾讯云 EdgeOne 厂商实现（官方 SDK：tencentcloud-sdk-go/teo + ssl）。
// CNAME 接入（partial）：按根域建站点（绑定套餐）→ 每加速域名建加速域名（取 CNAME）→
// SSL 服务上传证书并 ModifyHostsCertificate 绑定。
package cdn

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	ssl "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/ssl/v20191205"
	teo "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/teo/v20220901"
)

type eoProvider struct {
	m   *Module
	teo *teo.Client
	ssl *ssl.Client
}

func buildEOTeoClient(creds map[string]string) (*teo.Client, error) {
	cred := common.NewCredential(creds["secret_id"], creds["secret_key"])
	cpf := profile.NewClientProfile()
	return teo.NewClient(cred, "", cpf)
}

// teoStr 安全解引用（SDK 未提供单值 helper）。
func teoStr(p *string) string {
	if p != nil {
		return *p
	}
	return ""
}

func buildEOSslClient(creds map[string]string) (*ssl.Client, error) {
	cred := common.NewCredential(creds["secret_id"], creds["secret_key"])
	cpf := profile.NewClientProfile()
	return ssl.NewClient(cred, "", cpf)
}

func buildEO(m *Module, creds map[string]string) (Provider, error) {
	if creds == nil || creds["secret_id"] == "" || creds["secret_key"] == "" {
		return nil, fmt.Errorf("未配置腾讯云凭据（SecretId / SecretKey）")
	}
	teoC, err := buildEOTeoClient(creds)
	if err != nil {
		return nil, fmt.Errorf("构造 EdgeOne 客户端失败: %v", err)
	}
	sslC, err := buildEOSslClient(creds)
	if err != nil {
		return nil, fmt.Errorf("构造 SSL 客户端失败: %v", err)
	}
	return &eoProvider{m: m, teo: teoC, ssl: sslC}, nil
}

// validateTencentCreds 腾讯云凭据校验：EdgeOne 站点列表（Limit 1）。
func validateTencentCreds(creds map[string]string) (map[string]any, error) {
	c, err := buildEOTeoClient(creds)
	if err != nil {
		return nil, err
	}
	if _, err := c.DescribeZones(&teo.DescribeZonesRequest{Limit: common.Int64Ptr(1), Offset: common.Int64Ptr(0)}); err != nil {
		return nil, fmt.Errorf("腾讯云凭据校验失败: %v", err)
	}
	return map[string]any{"username": creds["secret_id"]}, nil
}

// ensureZone 查/建 EdgeOne 站点（CNAME 接入 partial）。created=true 表示本次新建。
func (p *eoProvider) ensureZone(root, planID, coverage string) (zoneID string, created bool, err error) {
	offset := int64(0)
	for {
		resp, rerr := p.teo.DescribeZones(&teo.DescribeZonesRequest{Offset: common.Int64Ptr(offset), Limit: common.Int64Ptr(100)})
		if rerr != nil {
			return "", false, fmt.Errorf("查询 EdgeOne 站点列表: %v", rerr)
		}
		if resp.Response != nil {
			for _, z := range resp.Response.Zones {
				if teoStr(z.ZoneName) == root {
					return teoStr(z.ZoneId), false, nil
				}
			}
			if len(resp.Response.Zones) < 100 {
				break
			}
		} else {
			break
		}
		offset += 100
	}
	req := &teo.CreateZoneRequest{
		ZoneName: common.StringPtr(root),
		Type:     common.StringPtr("partial"),
		Area:     common.StringPtr(coverageEO(coverage)),
	}
	if planID != "" {
		req.PlanId = common.StringPtr(planID)
	}
	cr, cerr := p.teo.CreateZone(req)
	if cerr != nil {
		return "", false, fmt.Errorf("创建 EdgeOne 站点 %s: %v", root, cerr)
	}
	if cr.Response == nil || teoStr(cr.Response.ZoneId) == "" {
		return "", false, fmt.Errorf("创建 EdgeOne 站点 %s: 响应为空", root)
	}
	return teoStr(cr.Response.ZoneId), true, nil
}

// pickPlan 未显式选择套餐时的自动兜底：优先区域匹配，退而求其次取第一个。
func (p *eoProvider) pickPlan(area string) (string, error) {
	resp, err := p.teo.DescribePlans(&teo.DescribePlansRequest{Limit: common.Int64Ptr(100), Offset: common.Int64Ptr(0)})
	if err != nil {
		return "", fmt.Errorf("查询 EdgeOne 套餐列表: %v", err)
	}
	if resp.Response == nil || len(resp.Response.Plans) == 0 {
		return "", fmt.Errorf("未找到 EdgeOne 套餐：请先在腾讯云 EdgeOne 控制台购买套餐，并在接入选项中选择")
	}
	first := teoStr(resp.Response.Plans[0].PlanId)
	for _, pl := range resp.Response.Plans {
		if teoStr(pl.Area) == area {
			return teoStr(pl.PlanId), nil
		}
	}
	return first, nil
}

// accelerationDomains 拉取站点全部加速域名（分页）。
func (p *eoProvider) accelerationDomains(zoneID string) ([]*teo.AccelerationDomain, error) {
	var out []*teo.AccelerationDomain
	offset := int64(0)
	for {
		resp, err := p.teo.DescribeAccelerationDomains(&teo.DescribeAccelerationDomainsRequest{
			ZoneId: common.StringPtr(zoneID),
			Offset: common.Int64Ptr(offset),
			Limit:  common.Int64Ptr(200),
		})
		if err != nil {
			return nil, err
		}
		if resp.Response == nil {
			break
		}
		out = append(out, resp.Response.AccelerationDomains...)
		if len(resp.Response.AccelerationDomains) < 200 {
			break
		}
		offset += 200
	}
	return out, nil
}

// ensureAccelerationDomain 建/复用加速域名，返回 CNAME 与是否新建。
func (p *eoProvider) ensureAccelerationDomain(zoneID, domain, origin, proto string) (string, bool, error) {
	existing, err := p.accelerationDomains(zoneID)
	if err != nil {
		return "", false, fmt.Errorf("查询加速域名列表: %v", err)
	}
	for _, ad := range existing {
		if teoStr(ad.DomainName) == domain {
			return teoStr(ad.Cname), false, nil
		}
	}
	cr, cerr := p.teo.CreateAccelerationDomain(&teo.CreateAccelerationDomainRequest{
		ZoneId:     common.StringPtr(zoneID),
		DomainName: common.StringPtr(domain),
		OriginInfo: &teo.OriginInfo{OriginType: common.StringPtr("IP_DOMAIN"), Origin: common.StringPtr(origin)},
		OriginProtocol: common.StringPtr(protoOriginProtocol(proto)),
	})
	if cerr != nil {
		return "", false, fmt.Errorf("创建加速域名 %s: %v", domain, cerr)
	}
	_ = cr
	// CNAME 分配可能延迟：读列表兜底
	existing, err = p.accelerationDomains(zoneID)
	if err != nil {
		return "", true, nil
	}
	for _, ad := range existing {
		if teoStr(ad.DomainName) == domain {
			return teoStr(ad.Cname), true, nil
		}
	}
	return "", true, nil
}

// uploadBindCert SSL 服务上传证书并绑定到加速域名（Repeatable=true：重复推送生成新版本，直接取新 CertId）。
func (p *eoProvider) uploadBindCert(zoneID, domain, certPEM, keyPEM string) error {
	up, err := p.ssl.UploadCertificate(&ssl.UploadCertificateRequest{
		CertificatePublicKey:  common.StringPtr(certPEM),
		CertificatePrivateKey: common.StringPtr(keyPEM),
		Alias:                 common.StringPtr(domain + "-panel"),
		CertificateUse:        common.StringPtr("CDN"),
		Repeatable:            common.BoolPtr(true),
	})
	if err != nil {
		return fmt.Errorf("上传证书到 SSL 服务: %v", err)
	}
	certID := ""
	if up.Response != nil {
		certID = teoStr(up.Response.CertificateId)
		if certID == "" {
			certID = teoStr(up.Response.RepeatCertId)
		}
	}
	if certID == "" {
		return fmt.Errorf("上传证书到 SSL 服务: 响应未返回证书 ID")
	}
	if _, err := p.teo.ModifyHostsCertificate(&teo.ModifyHostsCertificateRequest{
		ZoneId: common.StringPtr(zoneID),
		Hosts:  common.StringPtrs([]string{domain}),
		Mode:   common.StringPtr("sslcert"),
		ServerCertInfo: []*teo.ServerCertInfo{{CertId: common.StringPtr(certID)}},
	}); err != nil {
		return fmt.Errorf("绑定证书到加速域名: %v", err)
	}
	return nil
}

func (p *eoProvider) Connect(req ConnectRequest) ([]configItem, error) {
	items := make([]configItem, 0, len(req.Domains))
	for _, g := range groupByRoot(req.Domains) {
		area := coverageEO(req.Coverage)
		plan := strings.TrimSpace(req.PlanID)
		if plan == "" {
			var perr error
			plan, perr = p.pickPlan(area)
			if perr != nil {
				for _, d := range g.Domains {
					items = append(items, configItem{Domain: d, Provider: "tencent_eo", Action: "failed", Error: perr.Error()})
				}
				continue
			}
		}
		zoneID, created, err := p.ensureZone(g.Root, plan, req.Coverage)
		if err != nil {
			for _, d := range g.Domains {
				items = append(items, configItem{Domain: d, Provider: "tencent_eo", Action: "failed", Error: err.Error()})
			}
			continue
		}
		var warnings []string
		if created {
			warnings = append(warnings, "已在 EdgeOne 创建 CNAME 接入站点 "+g.Root+"（套餐 "+plan+"）")
		}
		for _, d := range g.Domains {
			item := configItem{Domain: d, Provider: "tencent_eo", ZoneID: zoneID}
			if len(warnings) > 0 {
				item.Warnings = append(item.Warnings, warnings...)
			}
			var exist CdnSite
			if serr := p.m.db.Where("site_id = ? AND domain = ?", req.SiteID, d).First(&exist).Error; serr == nil && exist.RemoteID != "" {
				// 已有绑定：回读最新 CNAME（就绪延迟场景）
				if ads, aerr := p.accelerationDomains(exist.ZoneID); aerr == nil {
					for _, ad := range ads {
						if teoStr(ad.DomainName) == d && teoStr(ad.Cname) != "" {
							cn := teoStr(ad.Cname)
							if cn != exist.Cname {
								p.m.db.Model(&exist).Updates(map[string]any{"cname": cn})
								exist.Cname = cn
							}
							break
						}
					}
				}
				item.Action, item.Cname = "exists", exist.Cname
				items = append(items, item)
				continue
			}
			cn, isNew, rerr := p.ensureAccelerationDomain(zoneID, d, req.OriginAddr, req.OriginProtocol)
			if rerr != nil {
				item.Action, item.Error = "failed", rerr.Error()
				items = append(items, item)
				continue
			}
			if isNew && cn == "" {
				item.Warnings = append(item.Warnings, "EdgeOne 加速域名已创建，CNAME 分配中（稍后重新应用或点「同步 CNAME」获取）")
			}
			item.Action, item.Cname = "created", cn
			// 证书：SSL 上传 + 域名绑定（CNAME 未就绪时绑定也可先做，证书随域名生效）
			if req.CertPEM != "" && req.KeyPEM != "" {
				if cerr := p.uploadBindCert(zoneID, d, req.CertPEM, req.KeyPEM); cerr != nil {
					item.Warnings = append(item.Warnings, "证书绑定失败（加速域名已创建，HTTPS 需在 EdgeOne 控制台绑定证书）: "+cerr.Error())
				}
			}
			row := CdnSite{SiteID: req.SiteID, Provider: "tencent_eo", Domain: d, RemoteID: d, ZoneID: zoneID, Cname: cn, Enabled: true}
			if serr := p.m.db.Create(&row).Error; serr != nil {
				item.Warnings = append(item.Warnings, "绑定记录保存失败: "+serr.Error())
			}
			items = append(items, item)
		}
	}
	return items, nil
}

func (p *eoProvider) PushCert(list []CdnSite, certPEM, keyPEM string) []gin.H {
	items := make([]gin.H, 0, len(list))
	for _, b := range list {
		if err := p.uploadBindCert(b.ZoneID, b.Domain, certPEM, keyPEM); err != nil {
			items = append(items, gin.H{"domain": b.Domain, "ok": false, "error": err.Error()})
		} else {
			items = append(items, gin.H{"domain": b.Domain, "ok": true})
		}
	}
	return items
}

// Refresh 按 zone 分组提交 URL 刷新（purge_url，Targets 需带协议）。
func (p *eoProvider) Refresh(list []CdnSite, urls []string) error {
	zoneByDomain := map[string]string{}
	for _, b := range list {
		zoneByDomain[b.Domain] = b.ZoneID
	}
	byZone := map[string][]string{}
	var order []string
	for _, u := range urls {
		zid := zoneByDomain[hostOfURL(u)]
		if zid == "" {
			continue
		}
		if _, ok := byZone[zid]; !ok {
			order = append(order, zid)
		}
		byZone[zid] = append(byZone[zid], u)
	}
	if len(order) == 0 {
		return fmt.Errorf("刷新 URL 均不在该站点的 EdgeOne 绑定内")
	}
	for _, zid := range order {
		if _, err := p.teo.CreatePurgeTask(&teo.CreatePurgeTaskRequest{
			ZoneId:  common.StringPtr(zid),
			Type:    common.StringPtr("purge_url"),
			Targets: common.StringPtrs(byZone[zid]),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (p *eoProvider) RefreshCnames(list []CdnSite) map[string]string {
	cache := map[string][]*teo.AccelerationDomain{}
	out := map[string]string{}
	for _, b := range list {
		if b.RemoteID == "" || b.ZoneID == "" {
			continue
		}
		ads, ok := cache[b.ZoneID]
		if !ok {
			var err error
			if ads, err = p.accelerationDomains(b.ZoneID); err != nil {
				cache[b.ZoneID] = nil
				continue
			}
			cache[b.ZoneID] = ads
		}
		for _, ad := range ads {
			if ad != nil && teoStr(ad.DomainName) == b.Domain && teoStr(ad.Cname) != "" {
				out[b.Domain] = teoStr(ad.Cname)
				break
			}
		}
	}
	return out
}

// Destroy 删除 EdgeOne 加速域名（站点保留——套餐/归属在用户账户下，重建时复用）。
func (p *eoProvider) Destroy(list []CdnSite) (deleted int, errs []string) {
	for _, b := range list {
		if b.RemoteID == "" || b.ZoneID == "" {
			p.m.db.Delete(&b)
			continue
		}
		if _, err := p.teo.DeleteAccelerationDomains(&teo.DeleteAccelerationDomainsRequest{
			ZoneId:      common.StringPtr(b.ZoneID),
			DomainNames: common.StringPtrs([]string{b.Domain}),
		}); err != nil {
			errs = append(errs, b.Domain+": "+err.Error())
			continue
		}
		deleted++
		p.m.db.Delete(&b)
	}
	return deleted, errs
}

// EOOptions EdgeOne 套餐列表（接入时选择 PlanId，需为已购买套餐）。
func (p *eoProvider) EOOptions() []gin.H {
	resp, err := p.teo.DescribePlans(&teo.DescribePlansRequest{Limit: common.Int64Ptr(100), Offset: common.Int64Ptr(0)})
	if err != nil || resp.Response == nil {
		return nil
	}
	out := []gin.H{}
	for _, pl := range resp.Response.Plans {
		out = append(out, gin.H{
			"plan_id":   teoStr(pl.PlanId),
			"plan_type": teoStr(pl.PlanType),
			"area":      teoStr(pl.Area),
			"status":    teoStr(pl.Status),
		})
	}
	return out
}
