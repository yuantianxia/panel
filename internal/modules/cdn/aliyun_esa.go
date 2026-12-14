// 阿里云 ESA（边缘安全加速）厂商实现（官方 SDK：alibabacloud-go/esa-20240910/v2）。
// CNAME 接入：按根域建站点（需套餐实例）→ TXT 归属校验 → 每加速域名建 proxied 记录 →
// 记录分配的加速 CNAME 下发 DNS → 站点级上传证书。
package cdn

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	alicdn "github.com/alibabacloud-go/cdn-20180510/v5/client"
	esa "github.com/alibabacloud-go/esa-20240910/v2/client"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/gin-gonic/gin"

	dnsm "cnb.cool/hanyuxin/panel/internal/modules/dns"
)

const esaEndpoint = "esa.cn-hangzhou.aliyuncs.com"

type esaProvider struct {
	m *Module
	c *esa.Client
}

// buildESAClient ESA 客户端（凭据校验复用，不依赖 Module）。
func buildESAClient(creds map[string]string) (*esa.Client, error) {
	return esa.NewClient(&openapi.Config{
		AccessKeyId:     tea.String(creds["access_key_id"]),
		AccessKeySecret: tea.String(creds["access_key_secret"]),
		Endpoint:        tea.String(esaEndpoint),
	})
}

func buildESA(m *Module, creds map[string]string) (Provider, error) {
	if creds == nil || creds["access_key_id"] == "" || creds["access_key_secret"] == "" {
		return nil, fmt.Errorf("未配置阿里云凭据（AccessKey ID / Secret）")
	}
	c, err := buildESAClient(creds)
	if err != nil {
		return nil, fmt.Errorf("构造阿里云 ESA 客户端失败: %v", err)
	}
	return &esaProvider{m: m, c: c}, nil
}

// validateAliyunCreds 阿里云凭据校验：先试 ESA 站点列表，未开通 ESA 时回退 CDN 域名列表。
func validateAliyunCreds(creds map[string]string) (map[string]any, error) {
	info := map[string]any{"username": creds["access_key_id"]}
	c, err := buildESAClient(creds)
	if err == nil {
		if _, lerr := c.ListSites(&esa.ListSitesRequest{PageSize: tea.Int32(1), PageNumber: tea.Int32(1)}); lerr == nil {
			return info, nil
		}
	}
	cc, cerr := alicdn.NewClient(&openapi.Config{
		AccessKeyId:     tea.String(creds["access_key_id"]),
		AccessKeySecret: tea.String(creds["access_key_secret"]),
		Endpoint:        tea.String(alicdnEndpoint),
	})
	if cerr != nil {
		if err != nil {
			return nil, fmt.Errorf("阿里云凭据校验失败: %v", err)
		}
		return nil, fmt.Errorf("构造阿里云 CDN 客户端失败: %v", cerr)
	}
	if _, derr := cc.DescribeUserDomains(&alicdn.DescribeUserDomainsRequest{PageSize: tea.Int32(1), PageNumber: tea.Int32(1)}); derr != nil {
		if err != nil {
			return nil, fmt.Errorf("阿里云凭据校验失败（ESA 与 CDN 均不可用）: ESA: %v；CDN: %v", err, derr)
		}
		return nil, fmt.Errorf("阿里云凭据校验失败: %v", derr)
	}
	return info, nil
}

// esaFriendlyErr ESA 常见配额/接入限制错误码 → 可操作的中文提示（CNAME 接入模型：根域站点下逐域名挂加速记录）。
func esaFriendlyErr(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "QuotaExceed.RecordCount"):
		return fmt.Errorf("ESA 站点记录数已达套餐上限（常见 100 条）：请到 ESA 控制台清理该站点不再使用的记录，或升级套餐后重试（%v）", err)
	case strings.Contains(msg, "QuotaExceed.WildCardRecord"):
		return fmt.Errorf("ESA 泛域名记录数已达上限：请清理该站点不再使用的泛域名记录后重试（%v）", err)
	case strings.Contains(msg, "InvalidParameter.CnameSiteRecordUnsupport"):
		return fmt.Errorf("ESA 拒绝该加速记录请求（官方文案称 CNAME 接入站点仅支持 A/AAAA/CNAME 类型记录，但实测同类型请求也被拒，文案与实际限制不符；真实原因以报错附带的诊断信息为准）（%v）", err)
	case strings.Contains(msg, "InvalidParameter.InvalidBiz"):
		return fmt.Errorf("ESA 记录业务类型（BizName）缺失或取值不合法：proxied=true 时必传，取值 web/api/image_video（%v）", err)
	case strings.Contains(msg, "InvalidParameter.CnameSiteRecordNoProxied"):
		return fmt.Errorf("CNAME 接入的 ESA 站点记录必须开启代理加速（%v）", err)
	case strings.Contains(msg, "Record.Conflict"):
		return fmt.Errorf("ESA 同名记录冲突或超过同名上限：请到 ESA 控制台检查该域名已有记录（%v）", err)
	}
	return err
}

type esaSiteInfo struct {
	SiteID     int64
	Status     string
	VerifyCode string
	InstanceID string
	AccessType string
}

type esaSiteRef struct {
	id   int64
	name string
}

// siteDetail GetSite 拉站点详情（ListSites 响应实测可能不回 InstanceId，实例归属以 GetSite 为准）。
func (p *esaProvider) siteDetail(siteID int64) (inst, accessType, status, verifyCode string, err error) {
	resp, err := p.c.GetSite(&esa.GetSiteRequest{SiteId: tea.Int64(siteID)})
	if err != nil {
		return "", "", "", "", err
	}
	if resp.Body == nil || resp.Body.SiteModel == nil {
		return "", "", "", "", fmt.Errorf("GetSite 响应为空")
	}
	sm := resp.Body.SiteModel
	return tea.StringValue(sm.InstanceId), tea.StringValue(sm.AccessType), tea.StringValue(sm.Status), tea.StringValue(sm.VerifyCode), nil
}

// ensureSite 查/建 ESA 站点（CNAME 接入）。created=true 表示本次新建。
func (p *esaProvider) ensureSite(root, instanceID, coverage string) (esaSiteInfo, bool, error) {
	resp, err := p.c.ListSites(&esa.ListSitesRequest{SiteName: tea.String(root), PageSize: tea.Int32(20), PageNumber: tea.Int32(1)})
	if err == nil && resp.Body != nil {
		for _, s := range resp.Body.Sites {
			if tea.StringValue(s.SiteName) == root {
				out := esaSiteInfo{
					SiteID:     tea.Int64Value(s.SiteId),
					Status:     tea.StringValue(s.Status),
					VerifyCode: tea.StringValue(s.VerifyCode),
					InstanceID: tea.StringValue(s.InstanceId),
					AccessType: tea.StringValue(s.AccessType),
				}
				if out.InstanceID == "" || out.AccessType == "" {
					if inst, at, st, vc, derr := p.siteDetail(out.SiteID); derr == nil {
						if out.InstanceID == "" {
							out.InstanceID = inst
						}
						if out.AccessType == "" {
							out.AccessType = at
						}
						if out.Status == "" {
							out.Status = st
						}
						if out.VerifyCode == "" {
							out.VerifyCode = vc
						}
					}
				}
				return out, false, nil
			}
		}
	}
	cr, err := p.c.CreateSite(&esa.CreateSiteRequest{
		SiteName:   tea.String(root),
		Coverage:   tea.String(coverageESA(coverage)),
		AccessType: tea.String("CNAME"),
		InstanceId: tea.String(instanceID),
	})
	if err != nil {
		return esaSiteInfo{}, false, fmt.Errorf("创建 ESA 站点 %s: %v", root, esaFriendlyErr(err))
	}
	out := esaSiteInfo{Status: "pending", InstanceID: instanceID, AccessType: "CNAME"}
	if cr.Body != nil {
		out.SiteID = tea.Int64Value(cr.Body.SiteId)
		out.VerifyCode = tea.StringValue(cr.Body.VerifyCode)
	}
	return out, true, nil
}

// verifyOwnership 归属校验：写 _esaauth TXT（可选 DNS 账户）→ 触发 VerifySite。
// 校验是异步的，返回的 warnings 供前端提示后续动作。
func (p *esaProvider) verifyOwnership(site esaSiteInfo, root string, req ConnectRequest) []string {
	var warnings []string
	if site.VerifyCode != "" {
		if req.DnsAccountID > 0 {
			r := dnsm.TxtForSiteSync(p.m.db, req.DnsAccountID, req.SiteName, "_esaauth."+root, site.VerifyCode)
			if r.Status != "success" {
				warnings = append(warnings, "归属校验 TXT 写入失败: "+r.Message+"（可到 DNS 服务商手动添加）")
			}
		} else {
			warnings = append(warnings, "请在 DNS 服务商添加 TXT 记录：_esaauth."+root+" = "+site.VerifyCode+"（站点归属校验，未完成前加速不生效）")
		}
	}
	if _, err := p.c.VerifySite(&esa.VerifySiteRequest{SiteId: tea.Int64(site.SiteID)}); err != nil {
		warnings = append(warnings, "归属校验触发失败（TXT 生效有延迟，稍后重新应用即可）: "+err.Error())
	}
	return warnings
}

// ensureRecord 建/复用 proxied 加速记录，返回记录 ID 与分配的加速 CNAME。
// 实测 CNAME 接入站点对 A/AAAA+BizName=web+proxied 请求也回 CnameSiteRecordUnsupport
// （官方文案称仅支持 A/AAAA/CNAME 类型记录，与实测不符），而 proxied=true 时 BizName
// 又必填（缺它报 InvalidBiz），故按参数变体阶梯自动降级：
// 代理+BizName=web → 不开代理（成功后用 UpdateRecord 补开代理）；
// 参数类错误（InvalidParameter.*）继续尝试下一变体，全拒时附站点状态与已有记录清单。
func (p *esaProvider) ensureRecord(siteID int64, domain, rtype, origin string) (string, string, error) {
	resp, lerr := p.c.ListRecords(&esa.ListRecordsRequest{SiteId: tea.Int64(siteID), RecordName: tea.String(domain), PageSize: tea.Int32(100), PageNumber: tea.Int32(1)})
	if lerr == nil && resp.Body != nil {
		for _, r := range resp.Body.Records {
			if tea.StringValue(r.RecordName) != domain {
				continue
			}
			id := strconv.FormatInt(tea.Int64Value(r.RecordId), 10)
			if r.Proxied == nil || tea.BoolValue(r.Proxied) {
				return id, tea.StringValue(r.RecordCname), nil
			}
			// 同名记录未开代理（此前降级创建的）：补开代理后复用
			if uerr := p.recordProxyOn(id, rtype, origin); uerr != nil {
				return id, "", fmt.Errorf("ESA 记录 %s 已存在但未开启代理加速，自动开启被拒：%v。请到 ESA 控制台该站点 DNS 记录页手动开启「代理加速」后重新应用，或改用阿里云 CDN / EdgeOne%s", domain, esaFriendlyErr(uerr), p.siteStatusHint(siteID))
			}
			cn, _ := p.recordCname(id)
			return id, cn, nil
		}
	}
	buildReq := func(proxied, biz bool) *esa.CreateRecordRequest {
		req := &esa.CreateRecordRequest{
			SiteId:     tea.Int64(siteID),
			RecordName: tea.String(domain),
			Type:       tea.String(rtype),
			Ttl:        tea.Int32(1),
			Data:       &esa.CreateRecordRequestData{Value: tea.String(origin)},
		}
		req.Proxied = tea.Bool(proxied)
		if biz {
			req.BizName = tea.String("web")
		}
		return req
	}
	attempts := []struct {
		desc string
		req  *esa.CreateRecordRequest
	}{
		{"代理加速+BizName=web", buildReq(true, true)},
		{"不开代理", buildReq(false, false)},
	}
	var tried []string
	unproxiedID := ""
	for _, at := range attempts {
		resp2, err := p.c.CreateRecord(at.req)
		if err == nil && resp2.Body != nil {
			id := strconv.FormatInt(tea.Int64Value(resp2.Body.RecordId), 10)
			if tea.BoolValue(at.req.Proxied) {
				cn, cerr := p.recordCname(id)
				if cerr != nil {
					return id, "", nil // CNAME 未就绪不视为失败（归属校验生效后重新应用可取到）
				}
				return id, cn, nil
			}
			unproxiedID = id
			break
		}
		if err == nil {
			return "", "", fmt.Errorf("创建 ESA 加速记录 %s: 响应为空", domain)
		}
		// 参数类错误（InvalidParameter.*）随变体变化，继续尝试下一变体；
		// 配额/冲突/欠费等与参数无关的错误直接失败
		if !strings.Contains(err.Error(), "InvalidParameter.") {
			return "", "", fmt.Errorf("创建 ESA 加速记录 %s: %v", domain, esaFriendlyErr(err))
		}
		tried = append(tried, at.desc+" → "+err.Error())
	}
	if unproxiedID != "" {
		uerr := p.recordProxyOn(unproxiedID, rtype, origin)
		if uerr == nil {
			cn, _ := p.recordCname(unproxiedID)
			return unproxiedID, cn, nil
		}
		return unproxiedID, "", fmt.Errorf("ESA 记录 %s 已创建（未开代理），自动开启代理加速被拒：%v。请到 ESA 控制台该站点 DNS 记录页手动开启「代理加速」后重新应用，或改用阿里云 CDN / EdgeOne%s", domain, esaFriendlyErr(uerr), p.siteStatusHint(siteID))
	}
	// 全部变体被拒：错误文案与实测不符，附站点状态与站点下已有记录定位真实原因
	diag := "已自动尝试参数组合：\n  " + strings.Join(tried, "\n  ")
	if _, at, st, _, derr := p.siteDetail(siteID); derr == nil {
		diag += fmt.Sprintf("\n站点状态：接入方式=%s 状态=%s", at, st)
	}
	if dump := p.recordsDump(siteID); dump != "" {
		diag += "\n站点下已有记录：" + dump
	}
	return "", "", fmt.Errorf("创建 ESA 加速记录 %s 被拒：%s", domain, diag)
}

// siteStatusHint 站点归属校验未完成时的可操作提示（归属校验完成前 ESA 拒绝加速记录，
// 报错文案误导为 CnameSiteRecordUnsupport）。
func (p *esaProvider) siteStatusHint(siteID int64) string {
	_, _, st, vc, err := p.siteDetail(siteID)
	if err != nil || st == "" || st == "active" {
		return ""
	}
	hint := fmt.Sprintf("。站点归属校验未完成（状态=%s），归属校验完成前 ESA 会拒绝加速记录：请添加 TXT 记录 _esaauth.<根域> = %s 后重新应用", st, vc)
	if vc == "" {
		hint = fmt.Sprintf("。站点归属校验未完成（状态=%s），归属校验完成前 ESA 会拒绝加速记录：请到 ESA 控制台该站点完成归属校验后重新应用", st)
	}
	return hint
}

// recordProxyOn 用 UpdateRecord 为未开代理的记录补开代理加速（降级链路用）。
func (p *esaProvider) recordProxyOn(recordID, rtype, origin string) error {
	id, err := strconv.ParseInt(recordID, 10, 64)
	if err != nil {
		return err
	}
	_, err = p.c.UpdateRecord(&esa.UpdateRecordRequest{
		RecordId: tea.Int64(id),
		Type:     tea.String(rtype),
		Proxied:  tea.Bool(true),
		BizName:  tea.String("web"),
		Ttl:      tea.Int32(1),
		Data:     &esa.UpdateRecordRequestData{Value: tea.String(origin)},
	})
	return err
}

// recordsDump 站点下已有记录概览（诊断用，最多 10 条）。
func (p *esaProvider) recordsDump(siteID int64) string {
	resp, err := p.c.ListRecords(&esa.ListRecordsRequest{SiteId: tea.Int64(siteID), PageSize: tea.Int32(10), PageNumber: tea.Int32(1)})
	if err != nil || resp.Body == nil || len(resp.Body.Records) == 0 {
		return ""
	}
	parts := make([]string, 0, len(resp.Body.Records))
	for _, r := range resp.Body.Records {
		px := "?"
		if r.Proxied != nil {
			px = strconv.FormatBool(tea.BoolValue(r.Proxied))
		}
		parts = append(parts, fmt.Sprintf("%s/%s/proxied=%s/ttl=%d/biz=%s", tea.StringValue(r.RecordName), tea.StringValue(r.RecordType), px, tea.Int64Value(r.Ttl), tea.StringValue(r.BizName)))
	}
	return strings.Join(parts, "、")
}

func (p *esaProvider) recordCname(recordID string) (string, error) {
	id, err := strconv.ParseInt(recordID, 10, 64)
	if err != nil {
		return "", err
	}
	resp, err := p.c.GetRecord(&esa.GetRecordRequest{RecordId: tea.Int64(id)})
	if err != nil {
		return "", err
	}
	if resp.Body != nil && resp.Body.RecordModel != nil {
		return tea.StringValue(resp.Body.RecordModel.RecordCname), nil
	}
	return "", nil
}

func (p *esaProvider) uploadSiteCert(siteID int64, root, certPEM, keyPEM string) error {
	sum := sha256.Sum256([]byte(certPEM))
	_, err := p.c.SetCertificate(&esa.SetCertificateRequest{
		SiteId:      tea.Int64(siteID),
		Certificate: tea.String(certPEM),
		PrivateKey:  tea.String(keyPEM),
		// 名称带证书内容摘要：同名即同证书，重复应用不会撞 Certificate.Duplicated
		Name: tea.String(fmt.Sprintf("%s-panel-%x", root, sum[:4])),
		Type: tea.String("upload"),
	})
	if err != nil && strings.Contains(err.Error(), "Certificate.Duplicated") {
		// 同名证书已存在（内容相同的此前上传过并绑定到该站点），视为成功
		return nil
	}
	return err
}

// autoInstance 自动选套餐实例：优先「未承载站点」的 active 实例（ESA 各套餐版本支持 1 个
// 站点接入，企业版除外——实例被占用时建站可成功但站点无法生效），其次任意空闲实例；全部占用时报错。
func (p *esaProvider) autoInstance(busy map[string][]string) (string, error) {
	resp, err := p.c.ListUserRatePlanInstances(&esa.ListUserRatePlanInstancesRequest{PageSize: tea.Int32(20), PageNumber: tea.Int32(1)})
	if err != nil {
		return "", err
	}
	freeActive, freeAny := "", ""
	if resp.Body != nil {
		for _, i := range resp.Body.InstanceInfo {
			id := tea.StringValue(i.InstanceId)
			if id == "" || len(busy[id]) > 0 {
				continue
			}
			if freeAny == "" {
				freeAny = id
			}
			if tea.StringValue(i.Status) == "active" && freeActive == "" {
				freeActive = id
			}
		}
	}
	if freeActive != "" {
		return freeActive, nil
	}
	if freeAny != "" {
		return freeAny, nil
	}
	return "", fmt.Errorf("所有 ESA 套餐实例均已绑定站点（ESA 各套餐版本支持 1 个站点接入，企业版除外）：请购买新套餐或升级企业版，或改用阿里云 CDN / EdgeOne")
}

// sitesByInstance 各套餐实例已承载的站点名（分页拉全量站点按 InstanceId 归组；
// ListSites 不回 InstanceId 的站点用 GetSite 补齐，保证占用检测可靠）。
func (p *esaProvider) sitesByInstance() map[string][]string {
	sitesByInst := map[string][]string{}
	var needDetail []esaSiteRef
	for page := int32(1); page <= 10; page++ {
		sr, serr := p.c.ListSites(&esa.ListSitesRequest{PageSize: tea.Int32(100), PageNumber: tea.Int32(page)})
		if serr != nil || sr.Body == nil {
			break
		}
		for _, s := range sr.Body.Sites {
			name := tea.StringValue(s.SiteName)
			if name == "" {
				continue
			}
			if inst := tea.StringValue(s.InstanceId); inst != "" {
				sitesByInst[inst] = append(sitesByInst[inst], name)
			} else {
				needDetail = append(needDetail, esaSiteRef{id: tea.Int64Value(s.SiteId), name: name})
			}
		}
		if total := tea.Int32Value(sr.Body.TotalCount); total == 0 || total <= page*100 {
			break
		}
	}
	for _, r := range needDetail {
		if inst, _, _, _, err := p.siteDetail(r.id); err == nil && inst != "" {
			sitesByInst[inst] = append(sitesByInst[inst], r.name)
		}
	}
	return sitesByInst
}

// siteEmpty 站点下是否没有任何记录（查询失败按非空处理，避免误删）。
func (p *esaProvider) siteEmpty(siteID int64) bool {
	resp, err := p.c.ListRecords(&esa.ListRecordsRequest{SiteId: tea.Int64(siteID), PageSize: tea.Int32(1), PageNumber: tea.Int32(1)})
	if err != nil || resp.Body == nil {
		return false
	}
	return tea.Int32Value(resp.Body.TotalCount) == 0
}

// esaOriginRecord ESA CNAME 接入站点的加速记录仅支持 A/AAAA（实测 CNAME 型 proxied 记录被
// InvalidParameter.CnameSiteRecordUnsupport 拒绝）：IP 直用（IPv6 走 AAAA，带端口剥端口）；
// 域名回源现场解析为 IP（IPv4 优先，超出 8/4 条上限截断），解析失败返回带指引的错误。
func esaOriginRecord(origin string) (rtype, value, warning string, err error) {
	origin = strings.TrimSpace(origin)
	origin = strings.TrimPrefix(strings.TrimPrefix(origin, "https://"), "http://")
	if i := strings.IndexAny(origin, "/?"); i >= 0 {
		origin = origin[:i]
	}
	if host, _, perr := net.SplitHostPort(origin); perr == nil && host != "" && (isIP(host) || !strings.Contains(host, ":")) {
		origin = host
	}
	if origin == "" {
		return "", "", "", fmt.Errorf("回源地址为空")
	}
	if isIP(origin) {
		if ip := net.ParseIP(origin); ip != nil && ip.To4() == nil {
			return "AAAA", origin, "", nil
		}
		return "A", origin, "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	addrs, lerr := net.DefaultResolver.LookupIPAddr(ctx, origin)
	if lerr != nil || len(addrs) == 0 {
		return "", "", "", fmt.Errorf("ESA 加速记录仅支持 IP 回源：回源域名 %s 解析失败，请直接填服务器 IP，或改用支持域名回源的阿里云 CDN / EdgeOne", origin)
	}
	var v4, v6 []string
	for _, a := range addrs {
		if a.IP.To4() != nil {
			if len(v4) < 8 {
				v4 = append(v4, a.IP.String())
			}
		} else if len(v6) < 4 {
			v6 = append(v6, a.IP.String())
		}
	}
	if len(v4) == 0 && len(v6) == 0 {
		return "", "", "", fmt.Errorf("ESA 加速记录仅支持 IP 回源：回源域名 %s 无可用 A/AAAA 解析结果，请直接填服务器 IP", origin)
	}
	if len(v4) > 0 {
		val := strings.Join(v4, ",")
		return "A", val, "ESA 加速记录仅支持 IP 回源：回源域名 " + origin + " 已解析为 " + val + "，源站 IP 变更后请重新「应用 CDN 配置」刷新记录值", nil
	}
	val := strings.Join(v6, ",")
	return "AAAA", val, "ESA 加速记录仅支持 IP 回源：回源域名 " + origin + " 已解析为 " + val + "（IPv6），源站 IP 变更后请重新「应用 CDN 配置」刷新记录值", nil
}

func (p *esaProvider) Connect(req ConnectRequest) ([]configItem, error) {
	recType, recValue, recWarn, oerr := esaOriginRecord(req.OriginAddr)
	items := make([]configItem, 0, len(req.Domains))
	if oerr != nil {
		for _, d := range req.Domains {
			items = append(items, configItem{Domain: d, Provider: "aliyun_esa", Action: "failed", Error: oerr.Error()})
		}
		return items, nil
	}
	var recWarnings []string
	if recWarn != "" {
		recWarnings = append(recWarnings, recWarn)
	}
	sitesByInst := p.sitesByInstance()
	for _, g := range groupByRoot(req.Domains) {
		fail := func(errMsg string) {
			for _, d := range g.Domains {
				items = append(items, configItem{Domain: d, Provider: "aliyun_esa", Action: "failed", Error: errMsg})
			}
		}
		inst := strings.TrimSpace(req.InstanceID)
		if inst == "" {
			var aerr error
			inst, aerr = p.autoInstance(sitesByInst)
			if aerr != nil {
				fail(aerr.Error())
				continue
			}
			if inst == "" {
				fail("未找到 ESA 套餐实例：请先在阿里云 ESA 控制台购买套餐，或填写实例 ID")
				continue
			}
		}
		site, created, err := p.ensureSite(g.Root, inst, req.Coverage)
		if err != nil {
			fail(err.Error())
			continue
		}
		if created {
			sitesByInst[site.InstanceID] = append(sitesByInst[site.InstanceID], g.Root)
		}
		var warnings []string
		// 自愈：站点已存在但其套餐实例被多个站点共用（各套餐一实例一站点，站点无法生效）
		// 且站点下无任何记录 → 删除空壳站点，在空闲实例上重建
		if !created && len(sitesByInst[site.InstanceID]) > 1 && p.siteEmpty(site.SiteID) {
			oldZone := strconv.FormatInt(site.SiteID, 10)
			oldInst := site.InstanceID
			if _, derr := p.c.DeleteSite(&esa.DeleteSiteRequest{SiteId: tea.Int64(site.SiteID)}); derr == nil {
				if idx := slices.Index(sitesByInst[oldInst], g.Root); idx >= 0 {
					sitesByInst[oldInst] = slices.Delete(sitesByInst[oldInst], idx, idx+1)
				}
				ninst, nerr := p.autoInstance(sitesByInst)
				if nerr == nil && ninst != "" {
					nsite, ncreated, nerr2 := p.ensureSite(g.Root, ninst, req.Coverage)
					if nerr2 == nil && ncreated {
						site = nsite
						created = true
						sitesByInst[ninst] = append(sitesByInst[ninst], g.Root)
						p.m.db.Where("site_id = ? AND provider = ? AND zone_id = ?", req.SiteID, "aliyun_esa", oldZone).Delete(&CdnSite{})
						warnings = append(warnings, fmt.Sprintf("原 ESA 站点位于已被共用的套餐实例上（各套餐一实例一站点，无法生效），已自动在空闲实例 %s 重建", ninst))
					}
				}
			}
		}
		if created {
			warnings = append(warnings, "已在 ESA 创建 CNAME 接入站点 "+g.Root+"（根域归属校验一次即可；站点下可继续添加子域名加速记录，数量受套餐配额限制）")
		}
		if site.Status != "active" {
			warnings = append(warnings, p.verifyOwnership(site, g.Root, req)...)
		}
		// 站点级证书上传（归属校验未完成时也会保留在站点上，生效后自动应用）
		certWarn := ""
		if req.CertPEM != "" && req.KeyPEM != "" {
			if cerr := p.uploadSiteCert(site.SiteID, g.Root, req.CertPEM, req.KeyPEM); cerr != nil {
				certWarn = "证书上传失败（站点已创建，HTTPS 证书需稍后在 ESA 控制台绑定）: " + cerr.Error()
			}
		}
		baseWarnings := append(append([]string{}, recWarnings...), warnings...)
		if certWarn != "" {
			baseWarnings = append(baseWarnings, certWarn)
		}
		var failedDoms []string
		var recordErr error
		createdN := 0
		for _, d := range g.Domains {
			item := configItem{Domain: d, Provider: "aliyun_esa", ZoneID: strconv.FormatInt(site.SiteID, 10)}
			item.Warnings = append(item.Warnings, baseWarnings...)
			var exist CdnSite
			if err := p.m.db.Where("site_id = ? AND domain = ?", req.SiteID, d).First(&exist).Error; err == nil && exist.RemoteID != "" {
				cn, gerr := p.recordCname(exist.RemoteID)
				if gerr == nil && cn != "" && cn != exist.Cname {
					p.m.db.Model(&exist).Updates(map[string]any{"cname": cn})
					exist.Cname = cn
				}
				item.Action, item.Cname = "exists", exist.Cname
				items = append(items, item)
				continue
			}
			recID, cn, rerr := p.ensureRecord(site.SiteID, d, recType, recValue)
			if rerr != nil {
				if recordErr == nil {
					recordErr = rerr
				}
				failedDoms = append(failedDoms, d)
				continue
			}
			createdN++
			item.Action = "created"
			item.Cname = cn
			if cn == "" {
				item.Warnings = append(item.Warnings, "ESA 加速 CNAME 尚未分配（归属校验生效后自动出现，稍后重新应用或点「同步 CNAME」）")
			}
			row := CdnSite{SiteID: req.SiteID, Provider: "aliyun_esa", Domain: d, RemoteID: recID, ZoneID: strconv.FormatInt(site.SiteID, 10), Cname: cn, Enabled: true}
			if serr := p.m.db.Create(&row).Error; serr != nil {
				item.Warnings = append(item.Warnings, "绑定记录保存失败: "+serr.Error())
			}
			items = append(items, item)
		}
		if len(failedDoms) > 0 {
			errMsg := recordErr.Error()
			zone := strconv.FormatInt(site.SiteID, 10)
			shared := len(sitesByInst[site.InstanceID]) > 1
			if created && createdN == 0 && shared {
				// 本次新建的站点落在已被占用的实例上，记录全部被拒 → 回滚空壳站点并报明确原因
				if _, derr := p.c.DeleteSite(&esa.DeleteSiteRequest{SiteId: tea.Int64(site.SiteID)}); derr == nil {
					if idx := slices.Index(sitesByInst[site.InstanceID], g.Root); idx >= 0 {
						sitesByInst[site.InstanceID] = slices.Delete(sitesByInst[site.InstanceID], idx, idx+1)
					}
					errMsg = fmt.Sprintf("ESA 套餐实例 %s 已被其他站点占用（ESA 各套餐版本支持 1 个站点接入，企业版除外）：面板已自动清理本次创建的空壳站点 %s，请更换空闲套餐实例后重新应用", site.InstanceID, g.Root)
				} else {
					errMsg = fmt.Sprintf("ESA 套餐实例 %s 已被其他站点占用（ESA 各套餐版本支持 1 个站点接入，企业版除外）：请到 ESA 控制台删除空壳站点 %s，并更换空闲套餐实例后重新应用", site.InstanceID, g.Root)
				}
			} else if !created && createdN == 0 && shared {
				errMsg = fmt.Sprintf("ESA 站点 %s 位于已被共用的套餐实例上（ESA 各套餐版本支持 1 个站点接入，企业版除外），无法生效：请到 ESA 控制台删除该站点后重新应用（面板将自动在空闲实例重建），或购买新套餐/升级企业版（诊断：实例 %s 当前承载站点：%s）", g.Root, site.InstanceID, strings.Join(sitesByInst[site.InstanceID], "、"))
			} else if site.Status != "" && site.Status != "active" {
				if site.VerifyCode != "" {
					errMsg = fmt.Sprintf("站点归属校验未完成（状态=%s）：归属校验完成前 ESA 会拒绝加速记录（报错文案误导为记录类型不支持）。请添加 TXT 记录 _esaauth.%s = %s 完成归属校验（或选择 DNS 账户让面板自动添加），完成后重新应用；%s", site.Status, g.Root, site.VerifyCode, errMsg)
				} else {
					errMsg = fmt.Sprintf("站点归属校验未完成（状态=%s）：归属校验完成前 ESA 会拒绝加速记录（报错文案误导为记录类型不支持）。请到 ESA 控制台该站点完成归属校验（TXT 记录 _esaauth.%s）后重新应用；%s", site.Status, g.Root, errMsg)
				}
			} else if site.InstanceID != "" {
				errMsg += fmt.Sprintf("（诊断：站点状态=%s 接入方式=%s，套餐实例 %s 当前承载站点：%s）", site.Status, site.AccessType, site.InstanceID, strings.Join(sitesByInst[site.InstanceID], "、"))
			}
			for _, d := range failedDoms {
				items = append(items, configItem{Domain: d, Provider: "aliyun_esa", ZoneID: zone, Action: "failed", Error: errMsg, Warnings: append([]string(nil), baseWarnings...)})
			}
		}
	}
	return items, nil
}

// PushCert 站点级证书上传：同一站点（ZoneID）只上传一次，逐绑定返回结果。
func (p *esaProvider) PushCert(list []CdnSite, certPEM, keyPEM string) []gin.H {
	uploaded := map[string]error{}
	items := make([]gin.H, 0, len(list))
	for _, b := range list {
		if err, done := uploaded[b.ZoneID]; done {
			if err != nil {
				items = append(items, gin.H{"domain": b.Domain, "ok": false, "error": err.Error()})
			} else {
				items = append(items, gin.H{"domain": b.Domain, "ok": true})
			}
			continue
		}
		siteID, _ := strconv.ParseInt(b.ZoneID, 10, 64)
		err := p.uploadSiteCert(siteID, rootDomain(b.Domain), certPEM, keyPEM)
		uploaded[b.ZoneID] = err
		if err != nil {
			items = append(items, gin.H{"domain": b.Domain, "ok": false, "error": err.Error()})
		} else {
			items = append(items, gin.H{"domain": b.Domain, "ok": true})
		}
	}
	return items
}

// Refresh 按 URL 域名分组到站点，file 类型刷新。
func (p *esaProvider) Refresh(list []CdnSite, urls []string) error {
	zoneByDomain := map[string]string{}
	for _, b := range list {
		zoneByDomain[b.Domain] = b.ZoneID
	}
	byZone := map[string][]string{}
	var order []string
	for _, u := range urls {
		host := hostOfURL(u)
		zid := zoneByDomain[host]
		if zid == "" {
			continue
		}
		if _, ok := byZone[zid]; !ok {
			order = append(order, zid)
		}
		byZone[zid] = append(byZone[zid], u)
	}
	if len(order) == 0 {
		return fmt.Errorf("刷新 URL 均不在该站点的 ESA 绑定内")
	}
	for _, zid := range order {
		id, err := strconv.ParseInt(zid, 10, 64)
		if err != nil {
			continue
		}
		files := make([]any, 0, len(byZone[zid]))
		for _, u := range byZone[zid] {
			files = append(files, u)
		}
		if _, err := p.c.PurgeCaches(&esa.PurgeCachesRequest{
			SiteId:  tea.Int64(id),
			Type:    tea.String("file"),
			Content: &esa.PurgeCachesRequestContent{Files: files},
		}); err != nil {
			return err
		}
	}
	return nil
}

func (p *esaProvider) RefreshCnames(list []CdnSite) map[string]string {
	out := map[string]string{}
	for _, b := range list {
		if b.RemoteID == "" {
			continue
		}
		if cn, err := p.recordCname(b.RemoteID); err == nil && cn != "" {
			out[b.Domain] = cn
		}
	}
	return out
}

// Destroy 删除 ESA 加速记录（站点保留——归属/套餐在用户账户下，重建时复用）。
func (p *esaProvider) Destroy(list []CdnSite) (deleted int, errs []string) {
	for _, b := range list {
		if b.RemoteID == "" {
			p.m.db.Delete(&b)
			continue
		}
		id, err := strconv.ParseInt(b.RemoteID, 10, 64)
		if err != nil {
			errs = append(errs, b.Domain+": 记录 ID 非法")
			continue
		}
		if _, err := p.c.DeleteRecord(&esa.DeleteRecordRequest{RecordId: tea.Int64(id)}); err != nil {
			errs = append(errs, b.Domain+": "+err.Error())
			continue
		}
		deleted++
		p.m.db.Delete(&b)
	}
	return deleted, errs
}

// ESAOptions ESA 套餐实例列表（接入时选择 InstanceId），附带各实例已绑定的站点域名（免费/入门套餐常一实例一站点，靠域名辨认实例）。
func (p *esaProvider) ESAOptions() []gin.H {
	resp, err := p.c.ListUserRatePlanInstances(&esa.ListUserRatePlanInstancesRequest{PageSize: tea.Int32(50), PageNumber: tea.Int32(1)})
	if err != nil {
		return nil
	}
	sitesByInst := p.sitesByInstance()
	out := []gin.H{}
	if resp.Body != nil {
		for _, i := range resp.Body.InstanceInfo {
			id := tea.StringValue(i.InstanceId)
			out = append(out, gin.H{
				"instance_id": id,
				"plan_name":   tea.StringValue(i.PlanName),
				"status":      tea.StringValue(i.Status),
				"expire_time": tea.StringValue(i.ExpireTime),
				"sites":       sitesByInst[id],
			})
		}
	}
	return out
}
