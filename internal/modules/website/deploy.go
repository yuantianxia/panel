// 证书一键部署：SSL 证书页「部署到网站」——把 certs-managed 托管证书绑定到站点并启用 HTTPS。
// 按域名匹配命中：证书 SAN 全集（DNSNames+IPAddresses）须覆盖站点任一域名
// （精确相等或单层泛域名），不匹配显式拒绝，避免部署出浏览器告警的假 HTTPS。
package website

import (
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/modules/cdn"
)

// certSANs 解析证书链叶子证书的 SAN 全集（DNSNames+IPAddresses——IP 证书 SAN 落
// IPAddresses，v0.42.166 教训：凡从证书反解域名列表处都要合并两者）。
func certSANs(certPEM []byte) ([]string, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, fmt.Errorf("证书 PEM 无效")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("证书解析失败: %w", err)
	}
	out := make([]string, 0, len(leaf.DNSNames)+len(leaf.IPAddresses))
	out = append(out, leaf.DNSNames...)
	for _, ip := range leaf.IPAddresses {
		out = append(out, ip.String())
	}
	return out, nil
}

// domainCovered 单个站点域名是否被证书 SAN 覆盖：
//   - 精确相等（大小写不敏感，IP 同此口径）；
//   - 证书泛域名 *.suffix 单层覆盖 foo.suffix（多级 a.b.suffix 与裸域 suffix 均不受
//     泛域名证书信任，不覆盖）；
//   - 站点域名本身是泛域名时仅与 SAN 相等命中（泛域名站点只可信同泛域证书）。
func domainCovered(host string, sans []string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	for _, san := range sans {
		san = strings.ToLower(strings.TrimSpace(san))
		if san == "" {
			continue
		}
		if san == host {
			return true
		}
		if strings.HasPrefix(san, "*.") && !strings.HasPrefix(host, "*.") {
			suffix := san[1:] // ".example.com"
			rest := strings.TrimSuffix(host, suffix)
			if len(rest) < len(host) && rest != "" && !strings.Contains(rest, ".") {
				return true
			}
		}
	}
	return false
}

func domainsCovered(hosts, sans []string) bool {
	for _, h := range hosts {
		if domainCovered(h, sans) {
			return true
		}
	}
	return false
}

// applyCertReq 部署请求：site_ids 批量部署（site_id 单站兼容旧调用）。
type applyCertReq struct {
	SiteID     uint   `json:"site_id"`
	SiteIDs    []uint `json:"site_ids"`
	CertDomain string `json:"cert_domain"` // 证书主域名（certs-managed 目录名）
	ForceHTTPS *bool  `json:"force_https"`
}

// applyCertResult 单站部署结果。
type applyCertResult struct {
	SiteID uint   `json:"site_id"`
	Site   string `json:"site"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

// loadManagedCert 读取 certs-managed 托管证书并解析 SAN 全集（部署/重部署共用）。
func (m *Module) loadManagedCert(certDomain string) ([]string, error) {
	certPath := filepath.Join(m.dataDir, "certs-managed", certDomain, "fullchain.pem")
	keyPath := filepath.Join(m.dataDir, "certs-managed", certDomain, "privkey.pem")
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("证书不存在: %s", certDomain)
	}
	if _, err := os.ReadFile(keyPath); err != nil {
		return nil, fmt.Errorf("证书私钥不存在: %s", certDomain)
	}
	sans, err := certSANs(certPEM)
	if err != nil {
		return nil, err
	}
	return sans, nil
}

// bindCertToSite 把证书写入站点配置并生效（调用方须持 nginxLifecycleMu）。
func (m *Module) bindCertToSite(siteID uint, certDomain string, sans []string, forceHTTPS *bool) applyCertResult {
	res := applyCertResult{SiteID: siteID}
	var s Site
	if err := m.db.First(&s, siteID).Error; err != nil {
		res.Error = "站点不存在"
		return res
	}
	res.Site = s.Name
	hosts := splitDomains(s.Domains)
	if !domainsCovered(hosts, sans) {
		res.Error = fmt.Sprintf("证书 %s 的域名（%s）不覆盖站点 %s 的域名（%s）",
			certDomain, strings.Join(sans, "、"), s.Name, strings.Join(hosts, "、"))
		return res
	}
	certPath := filepath.Join(m.dataDir, "certs-managed", certDomain, "fullchain.pem")
	keyPath := filepath.Join(m.dataDir, "certs-managed", certDomain, "privkey.pem")
	s.SSLCert, s.SSLKey = certPath, keyPath
	if forceHTTPS != nil {
		s.ForceHTTPS = *forceHTTPS
	}
	if err := m.saveSite(&s, false); err != nil {
		res.Error = err.Error()
		return res
	}
	res.OK = true
	return res
}

// applyCert POST /sites/apply-cert {site_ids | site_id, cert_domain, force_https}：
// 校验证书 SAN 覆盖站点域名后写入 ssl_cert/ssl_key 路径并走站点配置链路
// （nginx -t → 原子写 conf → reload 前置探测/补偿 → DB 提交）。支持批量
// site_ids——一次部署把证书铺到多个匹配站点。force_https 传值才改，未传保持
// 站点现值。部署路径为 certs-managed 固定目录自算，不取用户输入。
func (m *Module) applyCert(c *gin.Context) {
	var req applyCertReq
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	certDomain := strings.ToLower(strings.TrimSpace(req.CertDomain))
	if certDomain == "" || (req.SiteID == 0 && len(req.SiteIDs) == 0) {
		core.Err(c, 400, "缺少站点 ID 或证书域名")
		return
	}
	ids := req.SiteIDs
	if len(ids) == 0 {
		ids = []uint{req.SiteID}
	}
	sans, err := m.loadManagedCert(certDomain)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	// saveSite/applySiteConfig 调用方必须持 nginxLifecycleMu（锁内查站→写 conf→reload→DB）
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	results := make([]applyCertResult, 0, len(ids))
	for _, id := range ids {
		results = append(results, m.bindCertToSite(id, certDomain, sans, req.ForceHTTPS))
	}
	core.OK(c, gin.H{"cert": certDomain, "results": results})
}

// redeployCert POST /sites/redeploy-cert {cert_domain}：同步重部署——把当前托管
// 证书重新铺到所有引用它的站点（重新生成 conf + reload），并推送 CDN 边缘。
// 用途：站点配置异常/证书续期后 HTTPS 未生效时的一键修复（续期路径不变，
// 常规续期会经 afterCertChain 自动 reload 与推送，此处覆盖人工修复场景）。
func (m *Module) redeployCert(c *gin.Context) {
	var req struct {
		CertDomain string `json:"cert_domain"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	certDomain := strings.ToLower(strings.TrimSpace(req.CertDomain))
	if certDomain == "" {
		core.Err(c, 400, "缺少证书域名")
		return
	}
	if _, err := m.loadManagedCert(certDomain); err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	certPath := filepath.Join(m.dataDir, "certs-managed", certDomain, "fullchain.pem")
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	var sites []Site
	if err := m.db.Where("ssl_cert = ?", certPath).Order("id").Find(&sites).Error; err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	if len(sites) == 0 {
		core.Err(c, 404, "没有站点引用该证书（请先用「部署」把证书绑定到站点）")
		return
	}
	results := make([]applyCertResult, 0, len(sites))
	for _, s := range sites {
		res := applyCertResult{SiteID: s.ID, Site: s.Name}
		if err := m.saveSite(&s, false); err != nil {
			res.Error = err.Error()
		} else {
			res.OK = true
			if items, perr := cdn.PushCertForSite(m.db, s.ID); perr != nil {
				slog.Warn("重部署后推送 CDN 边缘失败", "site", s.Name, "err", perr)
			} else if len(items) > 0 {
				slog.Info("重部署后已推送 CDN 边缘", "site", s.Name, "pushed", len(items))
			}
		}
		results = append(results, res)
	}
	core.OK(c, gin.H{"cert": certDomain, "sites": len(sites), "results": results})
}