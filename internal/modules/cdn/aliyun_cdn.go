// 阿里云 CDN（经典加速）厂商实现（官方 SDK：alibabacloud-go/cdn-20180510/v5，RPC 风格）。
// 每加速域名一个 CDN 域名：AddCdnDomain → Detail 取 CNAME → 上传绑定证书 →
// https_force / forward_scheme 配置。
package cdn

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	alicdn "github.com/alibabacloud-go/cdn-20180510/v5/client"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/gin-gonic/gin"
)

const alicdnEndpoint = "cdn.aliyuncs.com"

type aliyunCDNProvider struct {
	m *Module
	c *alicdn.Client
}

func buildAliyunCDN(m *Module, creds map[string]string) (Provider, error) {
	if creds == nil || creds["access_key_id"] == "" || creds["access_key_secret"] == "" {
		return nil, fmt.Errorf("未配置阿里云凭据（AccessKey ID / Secret）")
	}
	c, err := alicdn.NewClient(&openapi.Config{
		AccessKeyId:     tea.String(creds["access_key_id"]),
		AccessKeySecret: tea.String(creds["access_key_secret"]),
		Endpoint:        tea.String(alicdnEndpoint),
	})
	if err != nil {
		return nil, fmt.Errorf("构造阿里云 CDN 客户端失败: %v", err)
	}
	return &aliyunCDNProvider{m: m, c: c}, nil
}

// cdnSources Sources 参数 JSON（单源：IP 用 ipaddr，域名用 domain）。
func cdnSources(addr string) string {
	typ := "domain"
	if isIP(addr) {
		typ = "ipaddr"
	}
	b, _ := json.Marshal([]map[string]string{{
		"content":  addr,
		"type":     typ,
		"weight":   "10",
		"priority": "20",
	}})
	return string(b)
}

// domainDetail 查 CDN 域名详情（不存在返回 nil，不视为错误）。
func (p *aliyunCDNProvider) domainDetail(domain string) (*alicdn.DescribeCdnDomainDetailResponseBodyGetDomainDetailModel, error) {
	resp, err := p.c.DescribeCdnDomainDetail(&alicdn.DescribeCdnDomainDetailRequest{DomainName: tea.String(domain)})
	if err != nil {
		// 域名不存在等业务错误视为「无详情」；凭据/参数错误同样会被吞掉，
		// 由后续 Add/配置接口暴露真实错误，可接受。
		return nil, nil
	}
	if resp.Body == nil || resp.Body.GetDomainDetailModel == nil {
		return nil, nil
	}
	return resp.Body.GetDomainDetailModel, nil
}

// bindCert 上传并绑定自定义证书。
func (p *aliyunCDNProvider) bindCert(domain, certPEM, keyPEM string) error {
	_, err := p.c.SetDomainServerCertificate(&alicdn.SetDomainServerCertificateRequest{
		DomainName:              tea.String(domain),
		ServerCertificateStatus: tea.String("on"),
		ServerCertificate:       tea.String(certPEM),
		PrivateKey:              tea.String(keyPEM),
		CertType:                tea.String("custom"),
		CertName:                tea.String(domain + "-panel"),
		ForceSet:                tea.String("1"),
	})
	return err
}

// applyConfigs 回源协议与强制 HTTPS（BatchSetCdnDomainConfig，逐域名下发）。
func (p *aliyunCDNProvider) applyConfigs(domain, proto string, forceHTTPS bool) []string {
	var warns []string
	type fnArg struct {
		ArgName  string `json:"argName"`
		ArgValue string `json:"argValue"`
	}
	type fnDef struct {
		FunctionName string  `json:"functionName"`
		FunctionArgs []fnArg `json:"functionArgs"`
	}
	push := func(fns []fnDef) {
		b, _ := json.Marshal(fns)
		if _, err := p.c.BatchSetCdnDomainConfig(&alicdn.BatchSetCdnDomainConfigRequest{
			DomainNames: tea.String(domain),
			Functions:   tea.String(string(b)),
		}); err != nil {
			warns = append(warns, "配置下发失败: "+err.Error())
		}
	}
	var fns []fnDef
	scheme := proto
	if scheme == "" {
		scheme = "follow"
	}
	fns = append(fns, fnDef{FunctionName: "forward_scheme", FunctionArgs: []fnArg{
		{ArgName: "enable", ArgValue: "on"},
		{ArgName: "scheme_origin", ArgValue: scheme},
	}})
	if forceHTTPS {
		fns = append(fns, fnDef{FunctionName: "https_force", FunctionArgs: []fnArg{{ArgName: "enable", ArgValue: "on"}}})
	}
	push(fns)
	return warns
}

func (p *aliyunCDNProvider) Connect(req ConnectRequest) ([]configItem, error) {
	items := make([]configItem, 0, len(req.Domains))
	for _, d := range req.Domains {
		item := configItem{Domain: d, Provider: "aliyun_cdn"}
		detail, err := p.domainDetail(d)
		created := false
		if err != nil {
			item.Action, item.Error = "failed", err.Error()
			items = append(items, item)
			continue
		}
		if detail == nil {
			if _, aerr := p.c.AddCdnDomain(&alicdn.AddCdnDomainRequest{
				DomainName: tea.String(d),
				CdnType:    tea.String("web"),
				Sources:    tea.String(cdnSources(req.OriginAddr)),
				Scope:      tea.String(coverageESA(req.Coverage)),
			}); aerr != nil {
				item.Action, item.Error = "failed", aerr.Error()
				items = append(items, item)
				continue
			}
			created = true
			// 新建域名异步初始化：CNAME 分配有几秒延迟，退避重试读取
			for i := 0; i < 6; i++ {
				time.Sleep(time.Duration(i+1) * time.Second)
				detail, err = p.domainDetail(d)
				if err != nil {
					break
				}
				if detail != nil && tea.StringValue(detail.Cname) != "" {
					break
				}
			}
			if err != nil {
				item.Action, item.Error = "failed", err.Error()
				items = append(items, item)
				continue
			}
		}
		if created {
			item.Action = "created"
			if warns := p.applyConfigs(d, req.OriginProtocol, req.ForceHTTPS); len(warns) > 0 {
				item.Warnings = append(item.Warnings, warns...)
			}
		} else {
			item.Action = "exists"
		}
		if detail != nil {
			item.Cname = tea.StringValue(detail.Cname)
		}
		if created && item.Cname == "" {
			item.Warnings = append(item.Warnings, "CDN 域名已创建，CNAME 分配中（稍后重新应用或点「同步 CNAME」获取）")
		}
		if created && req.CertPEM != "" && req.KeyPEM != "" {
			if cerr := p.bindCert(d, req.CertPEM, req.KeyPEM); cerr != nil {
				item.Warnings = append(item.Warnings, "证书绑定失败（CDN 域名已创建，HTTPS 需在阿里云控制台绑定证书）: "+cerr.Error())
			}
		}
		// 本地绑定落库（exists 且已有本地记录时跳过，幂等）
		if item.Action == "exists" {
			var cnt int64
			p.m.db.Model(&CdnSite{}).Where("site_id = ? AND domain = ?", req.SiteID, d).Count(&cnt)
			if cnt > 0 {
				items = append(items, item)
				continue
			}
		}
		row := CdnSite{SiteID: req.SiteID, Provider: "aliyun_cdn", Domain: d, RemoteID: d, Cname: item.Cname, Enabled: true}
		if serr := p.m.db.Create(&row).Error; serr != nil {
			item.Warnings = append(item.Warnings, "绑定记录保存失败: "+serr.Error())
		}
		items = append(items, item)
	}
	return items, nil
}

func (p *aliyunCDNProvider) PushCert(list []CdnSite, certPEM, keyPEM string) []gin.H {
	items := make([]gin.H, 0, len(list))
	for _, b := range list {
		if err := p.bindCert(b.Domain, certPEM, keyPEM); err != nil {
			items = append(items, gin.H{"domain": b.Domain, "ok": false, "error": err.Error()})
		} else {
			items = append(items, gin.H{"domain": b.Domain, "ok": true})
		}
	}
	return items
}

func (p *aliyunCDNProvider) Refresh(list []CdnSite, urls []string) error {
	if len(urls) == 0 {
		return nil
	}
	// ObjectType=file：完整 URL 换行分隔
	if _, err := p.c.RefreshObjectCaches(&alicdn.RefreshObjectCachesRequest{
		ObjectPath: tea.String(strings.Join(urls, "\n")),
		ObjectType: tea.String("file"),
	}); err != nil {
		return err
	}
	return nil
}

func (p *aliyunCDNProvider) RefreshCnames(list []CdnSite) map[string]string {
	out := map[string]string{}
	for _, b := range list {
		if d, err := p.domainDetail(b.Domain); err == nil && d != nil {
			if cn := tea.StringValue(d.Cname); cn != "" {
				out[b.Domain] = cn
			}
		}
	}
	return out
}

// Destroy 删除阿里云 CDN 域名。
func (p *aliyunCDNProvider) Destroy(list []CdnSite) (deleted int, errs []string) {
	for _, b := range list {
		if b.RemoteID == "" {
			p.m.db.Delete(&b)
			continue
		}
		if _, err := p.c.DeleteCdnDomain(&alicdn.DeleteCdnDomainRequest{DomainName: tea.String(b.Domain)}); err != nil {
			errs = append(errs, b.Domain+": "+err.Error())
			continue
		}
		deleted++
		p.m.db.Delete(&b)
	}
	return deleted, errs
}
