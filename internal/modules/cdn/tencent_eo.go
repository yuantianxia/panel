// 腾讯云 EdgeOne 厂商实现（官方 SDK：tencentcloud-sdk-go/teo + ssl）。
// CNAME 接入（partial）：按根域建站点（绑定套餐）→ TXT 归属权校验（VerifyOwnership，
// 站点级通过后覆盖全部子域名）→ 每加速域名建加速域名（取 CNAME，站点未验证时响应带
// 域名级归属校验信息）→ SSL 服务上传证书并 ModifyHostsCertificate 绑定。
package cdn

import (
	"fmt"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	ssl "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/ssl/v20191205"
	teo "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/teo/v20220901"

	dnsm "cnb.cool/hanyuxin/panel/internal/modules/dns"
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

// eoFriendlyErr EdgeOne 常见接入限制错误码 → 可操作的中文提示（官方错误码表原文）。
func eoFriendlyErr(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "ResourceUnavailable.DomainAlreadyExists"):
		return fmt.Errorf("该域名已接入 EdgeOne（可能在本账号或其他账号下）：如确认需要接入当前账号，请到 EdgeOne 控制台完成域名找回后重试（%v）", err)
	case strings.Contains(msg, "ResourceInUse.DnsRecord"):
		return fmt.Errorf("该域名当前存在解析记录，EdgeOne 要求先在 DNS 记录页开启加速：请到 EdgeOne 控制台处理冲突记录后重试（%v）", err)
	case strings.Contains(msg, "OperationDenied.DomainNoICP"):
		return fmt.Errorf("域名尚未完成 ICP 备案，EdgeOne 拒绝接入（%v）", err)
	case strings.Contains(msg, "InvalidParameterValue.DomainNotMatchZone"):
		return fmt.Errorf("加速域名与站点不匹配：该域名不属于此站点根域之下（%v）", err)
	case strings.Contains(msg, "OperationDenied.ErrZoneIsAlreadyPaused"):
		return fmt.Errorf("站点处于停用状态：请到 EdgeOne 控制台开启站点后重试（%v）", err)
	case strings.Contains(msg, "UnauthorizedOperation"):
		return fmt.Errorf("腾讯云凭据权限不足：请到 CAM 控制台为该凭据授予 EdgeOne 相关接口权限（%v）", err)
	case strings.Contains(msg, "InvalidParameter.InvalidOriginIp"):
		return fmt.Errorf("EdgeOne 源站 IP 不合法：不支持内网/回环地址（%v）", err)
	case strings.Contains(msg, "InvalidParameter.InvalidOrigin"):
		return fmt.Errorf("EdgeOne 源站地址无效：请检查回源地址是否为合法的 IPv4/IPv6 或域名（%v）", err)
	}
	return err
}

// eoDomainTXTName 归属权校验 TXT 完整记录名。接口返回的 Subdomain（主机记录）可能是
// 相对校验域名的裸前缀（"edgeonereclaim"）、根域 zone 相对形态（含校验域名根域之上的
// 标签，如域名 a.example.com 时为 "edgeonereclaim.a"）或完整名；按形态甄别拼接，
// 避免记录写错名。站点级校验即 eoDomainTXTName(sub, root, root)。
func eoDomainTXTName(subdomain, domain, root string) string {
	sub := strings.Trim(strings.TrimSpace(subdomain), ".")
	domain = strings.Trim(domain, ".")
	root = strings.Trim(root, ".")
	if sub == "" {
		return domain
	}
	if sub == domain || strings.HasSuffix(sub, "."+domain) {
		return sub
	}
	if rel := strings.TrimSuffix(domain, "."+root); rel != "" && rel != domain && (sub == rel || strings.HasSuffix(sub, "."+rel)) {
		return sub + "." + root
	}
	return sub + "." + domain
}

// eoZoneInfo 站点信息（含归属权校验要素）。新建站点时取 CreateZone 响应的
// OwnershipVerification；存量站点取 DescribeZones 的 CnameStatus + CNAMEDetail（仅
// partial 站点返回，Zone 顶层 OwnershipVerification 为历史保留字段不读）。
type eoZoneInfo struct {
	ZoneID      string
	Status      string // active/pending/moved/deactivated/initializing
	CnameStatus string // finished=站点已验证 / pending=验证中
	DnsVerify   *teo.DnsVerification
}

// ensureZone 查/建 EdgeOne 站点（CNAME 接入 partial）。created=true 表示本次新建。
func (p *eoProvider) ensureZone(root, planID, coverage string) (eoZoneInfo, bool, error) {
	offset := int64(0)
	for {
		resp, rerr := p.teo.DescribeZones(&teo.DescribeZonesRequest{Offset: common.Int64Ptr(offset), Limit: common.Int64Ptr(100)})
		if rerr != nil {
			return eoZoneInfo{}, false, fmt.Errorf("查询 EdgeOne 站点列表: %v", rerr)
		}
		if resp.Response != nil {
			for _, z := range resp.Response.Zones {
				if teoStr(z.ZoneName) == root {
					info := eoZoneInfo{ZoneID: teoStr(z.ZoneId), Status: teoStr(z.Status), CnameStatus: teoStr(z.CnameStatus)}
					if z.CNAMEDetail != nil && z.CNAMEDetail.OwnershipVerification != nil {
						info.DnsVerify = z.CNAMEDetail.OwnershipVerification.DnsVerification
					}
					return info, false, nil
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
		return eoZoneInfo{}, false, fmt.Errorf("创建 EdgeOne 站点 %s: %v", root, eoFriendlyErr(cerr))
	}
	if cr.Response == nil || teoStr(cr.Response.ZoneId) == "" {
		return eoZoneInfo{}, false, fmt.Errorf("创建 EdgeOne 站点 %s: 响应为空", root)
	}
	info := eoZoneInfo{ZoneID: teoStr(cr.Response.ZoneId), CnameStatus: "pending"}
	if cr.Response.OwnershipVerification != nil {
		info.DnsVerify = cr.Response.OwnershipVerification.DnsVerification
	}
	return info, true, nil
}

// verifyOwnership 站点归属权校验：CNAME 接入站点未验证时无法正常服务（官方 CreateZone
// 文档：需添加 TXT 记录后调用 VerifyOwnership 完成验证）。先触发验证（已验证站点零噪音），
// 未通过且有 TXT 校验信息时经 DNS 账户写入或提示手动添加，再复验一次；校验是异步的，
// 失败进 warnings 不阻断（站点级通过后覆盖全部子域名）。
func (p *eoProvider) verifyOwnership(zone eoZoneInfo, root string, req ConnectRequest) []string {
	var warnings []string
	verify := func(domain string) (string, string) {
		resp, err := p.teo.VerifyOwnership(&teo.VerifyOwnershipRequest{Domain: common.StringPtr(domain)})
		if err != nil {
			return "", err.Error()
		}
		if resp.Response != nil && teoStr(resp.Response.Status) == "fail" {
			return "fail", teoStr(resp.Response.Result)
		}
		return teoStr(resp.Response.Status), ""
	}
	if status, _ := verify(root); status == "success" {
		return nil
	}
	recName, recValue := "", ""
	if zone.DnsVerify != nil {
		recName = eoDomainTXTName(teoStr(zone.DnsVerify.Subdomain), root, root)
		recValue = teoStr(zone.DnsVerify.RecordValue)
	}
	if recValue == "" {
		warnings = append(warnings, "站点归属权校验未完成且未获取到校验信息：请到 EdgeOne 控制台该站点完成归属权校验（DNS 解析验证：添加 TXT 记录后验证），校验通过前加速不生效")
		return warnings
	}
	if req.DnsAccountID > 0 {
		r := dnsm.TxtForSiteSync(p.m.db, req.DnsAccountID, req.SiteName, recName, recValue)
		if r.Status != "success" {
			warnings = append(warnings, "归属校验 TXT 写入失败: "+r.Message+"（可到 DNS 服务商手动添加 "+recName+" = "+recValue+"）")
		}
	} else {
		warnings = append(warnings, "请在 DNS 服务商添加 TXT 记录："+recName+" = "+recValue+"（站点归属权校验，校验通过前加速不生效）")
	}
	if status, detail := verify(root); status != "success" {
		if detail != "" {
			warnings = append(warnings, "归属权校验未通过（TXT 生效有延迟，稍后重新应用即可）："+detail)
		} else {
			warnings = append(warnings, "归属权校验未通过（TXT 生效有延迟，稍后重新应用即可）")
		}
	}
	return warnings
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

// ensureAccelerationDomain 建/复用加速域名，返回 CNAME、是否新建与域名级归属校验 warnings。
// CNAME 模式接入且站点归属权校验未完成时，CreateAccelerationDomain 响应会带域名归属权
// 验证信息（官方文档：「本接口将为您返回域名归属权验证信息，您可以单独对域名进行归属权
// 验证」）——面板经 DNS 账户写入 TXT 并触发域名级 VerifyOwnership。
func (p *eoProvider) ensureAccelerationDomain(zoneID, domain, origin, proto string, req ConnectRequest, root string) (string, bool, []string, error) {
	var owns []string
	existing, err := p.accelerationDomains(zoneID)
	if err != nil {
		return "", false, owns, fmt.Errorf("查询加速域名列表: %v", err)
	}
	for _, ad := range existing {
		if teoStr(ad.DomainName) == domain {
			return teoStr(ad.Cname), false, owns, nil
		}
	}
	cr, cerr := p.teo.CreateAccelerationDomain(&teo.CreateAccelerationDomainRequest{
		ZoneId:         common.StringPtr(zoneID),
		DomainName:     common.StringPtr(domain),
		OriginInfo:     &teo.OriginInfo{OriginType: common.StringPtr("IP_DOMAIN"), Origin: common.StringPtr(origin)},
		OriginProtocol: common.StringPtr(protoOriginProtocol(proto)),
	})
	if cerr != nil {
		return "", false, owns, eoFriendlyErr(fmt.Errorf("创建加速域名 %s: %v", domain, cerr))
	}
	if cr.Response != nil && cr.Response.OwnershipVerification != nil && cr.Response.OwnershipVerification.DnsVerification != nil {
		dv := cr.Response.OwnershipVerification.DnsVerification
		if val := teoStr(dv.RecordValue); val != "" {
			recName := eoDomainTXTName(teoStr(dv.Subdomain), domain, root)
			if req.DnsAccountID > 0 {
				r := dnsm.TxtForSiteSync(p.m.db, req.DnsAccountID, req.SiteName, recName, val)
				if r.Status != "success" {
					owns = append(owns, "域名归属校验 TXT 写入失败: "+r.Message+"（可到 DNS 服务商手动添加 "+recName+" = "+val+"）")
				}
			} else {
				owns = append(owns, "请在 DNS 服务商添加 TXT 记录："+recName+" = "+val+"（域名归属权校验，站点归属权校验未完成时需单独验证）")
			}
			vresp, verr := p.teo.VerifyOwnership(&teo.VerifyOwnershipRequest{Domain: common.StringPtr(domain)})
			switch {
			case verr != nil:
				owns = append(owns, "域名归属校验触发失败（TXT 生效有延迟，稍后重新应用即可）: "+verr.Error())
			case vresp.Response != nil && teoStr(vresp.Response.Status) == "fail":
				if result := teoStr(vresp.Response.Result); result != "" {
					owns = append(owns, "域名归属校验未通过（TXT 生效有延迟，稍后重新应用即可）："+result)
				} else {
					owns = append(owns, "域名归属校验未通过（TXT 生效有延迟，稍后重新应用即可）")
				}
			}
		}
	}
	// CNAME 分配可能延迟：读列表兜底
	existing, err = p.accelerationDomains(zoneID)
	if err != nil {
		return "", true, owns, nil
	}
	for _, ad := range existing {
		if teoStr(ad.DomainName) == domain {
			return teoStr(ad.Cname), true, owns, nil
		}
	}
	return "", true, owns, nil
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
		fail := func(errMsg string) {
			for _, d := range g.Domains {
				items = append(items, configItem{Domain: d, Provider: "tencent_eo", Action: "failed", Error: errMsg})
			}
		}
		area := coverageEO(req.Coverage)
		plan := strings.TrimSpace(req.PlanID)
		if plan == "" {
			var perr error
			plan, perr = p.pickPlan(area)
			if perr != nil {
				fail(perr.Error())
				continue
			}
		}
		zone, created, err := p.ensureZone(g.Root, plan, req.Coverage)
		if err != nil {
			fail(err.Error())
			continue
		}
		var warnings []string
		if created {
			warnings = append(warnings, "已在 EdgeOne 创建 CNAME 接入站点 "+g.Root+"（套餐 "+plan+"）")
		}
		// 站点归属权校验：CNAME 接入站点未验证时无法正常服务；站点级通过后覆盖全部子域名
		if zone.CnameStatus != "finished" {
			warnings = append(warnings, p.verifyOwnership(zone, g.Root, req)...)
		}
		for _, d := range g.Domains {
			item := configItem{Domain: d, Provider: "tencent_eo", ZoneID: zone.ZoneID}
			item.Warnings = append(item.Warnings, warnings...)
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
			cn, isNew, owns, rerr := p.ensureAccelerationDomain(zone.ZoneID, d, req.OriginAddr, req.OriginProtocol, req, g.Root)
			if rerr != nil {
				item.Action, item.Error = "failed", rerr.Error()
				if strings.Contains(rerr.Error(), "InvalidParameter.") || strings.Contains(rerr.Error(), "OperationDenied") {
					diag := fmt.Sprintf("\n站点 %s 状态：CNAME 接入，站点状态=%s，CNAME 配置状态=%s", g.Root, zone.Status, zone.CnameStatus)
					if zone.CnameStatus != "finished" {
						diag += "（站点归属权校验未完成，校验通过前 EdgeOne 会拒绝加速域名操作：请在 DNS 服务商添加上方提示的 TXT 记录后重新应用）"
					}
					item.Error += diag
				}
				items = append(items, item)
				continue
			}
			item.Warnings = append(item.Warnings, owns...)
			if isNew && cn == "" {
				item.Warnings = append(item.Warnings, "EdgeOne 加速域名已创建，CNAME 分配中（稍后重新应用或点「同步 CNAME」获取）")
			}
			item.Action, item.Cname = "created", cn
			// 证书：SSL 上传 + 域名绑定（CNAME 未就绪时绑定也可先做，证书随域名生效）
			if req.CertPEM != "" && req.KeyPEM != "" {
				if cerr := p.uploadBindCert(zone.ZoneID, d, req.CertPEM, req.KeyPEM); cerr != nil {
					item.Warnings = append(item.Warnings, "证书绑定失败（加速域名已创建，HTTPS 需在 EdgeOne 控制台绑定证书）: "+cerr.Error())
				}
			}
			row := CdnSite{SiteID: req.SiteID, Provider: "tencent_eo", Domain: d, RemoteID: d, ZoneID: zone.ZoneID, Cname: cn, Enabled: true}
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

// zonesByPlan 各套餐已绑定的站点名（分页拉全量站点，按 Resources[].PlanId 归组；
// Zone.Resources 是站点计费资源列表，PlanId 即绑定套餐）。
func (p *eoProvider) zonesByPlan() map[string][]string {
	byPlan := map[string][]string{}
	offset := int64(0)
	for {
		resp, err := p.teo.DescribeZones(&teo.DescribeZonesRequest{Offset: common.Int64Ptr(offset), Limit: common.Int64Ptr(100)})
		if err != nil || resp.Response == nil {
			break
		}
		for _, z := range resp.Response.Zones {
			name := teoStr(z.ZoneName)
			if name == "" {
				continue
			}
			for _, r := range z.Resources {
				if pid := teoStr(r.PlanId); pid != "" {
					byPlan[pid] = append(byPlan[pid], name)
				}
			}
		}
		if len(resp.Response.Zones) < 100 {
			break
		}
		offset += 100
	}
	return byPlan
}

// EOOptions EdgeOne 套餐列表（接入时选择 PlanId，需为已购买套餐），附带各套餐已绑定的
// 站点域名（同款套餐多份时靠域名辨认，如免费版一套餐一站点）。
func (p *eoProvider) EOOptions() []gin.H {
	resp, err := p.teo.DescribePlans(&teo.DescribePlansRequest{Limit: common.Int64Ptr(100), Offset: common.Int64Ptr(0)})
	if err != nil || resp.Response == nil {
		return nil
	}
	byPlan := p.zonesByPlan()
	out := []gin.H{}
	for _, pl := range resp.Response.Plans {
		pid := teoStr(pl.PlanId)
		out = append(out, gin.H{
			"plan_id":   pid,
			"plan_type": teoStr(pl.PlanType),
			"area":      teoStr(pl.Area),
			"status":    teoStr(pl.Status),
			"sites":     byPlan[pid],
		})
	}
	return out
}
