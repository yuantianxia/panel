// 恒枢云 SCDN 厂商实现（逻辑自原 cdn.go configure/uploadBindCert/DestroyForSite 迁入）。
package cdn

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/gin-gonic/gin"
)

type hscdnProvider struct {
	m  *Module
	cl *Client
}

// Connect 站点一键上恒枢云 CDN（幂等：已有绑定的域名跳过）：
// 每个绑定域名创建恒枢云站点 →（站点配了托管证书时）上传证书并绑定。
func (p *hscdnProvider) Connect(req ConnectRequest) ([]configItem, error) {
	cl := p.cl
	items := make([]configItem, 0, len(req.Domains))
	for _, d := range req.Domains {
		item := configItem{Domain: d, Provider: "hscdn"}
		// 幂等：已有绑定重跑只补建新域名/修 DNS；用户改选套餐/购买记录时换绑
		// （上游文档：修改接口支持 package_id+sold_package_id 双字段改绑，无需删站重建
		// ——2026-12-10 用户 #28 建成后想换 #43 的场景）。
		var exist CdnSite
		if err := p.m.db.Where("site_id = ? AND domain = ?", req.SiteID, d).First(&exist).Error; err == nil && exist.CdnSiteID > 0 {
			item.Action, item.CdnSiteID, item.Cname = "exists", exist.CdnSiteID, exist.Cname
			if needsRebound(exist, req.PackageID, req.SoldPackageID) {
				updates := map[string]any{"package_id": req.PackageID}
				if req.SoldPackageID > 0 {
					updates["sold_package_id"] = req.SoldPackageID
				}
				if _, uerr := cl.UpdateSite(exist.CdnSiteID, updates); uerr != nil {
					item.Warnings = append(item.Warnings, "换绑套餐失败（站点保留原绑定）: "+uerr.Error())
				} else if detail, derr := cl.SiteDetail(exist.CdnSiteID); derr != nil {
					// 详情读不到：按所选值落本地，下次应用时再次核对
					p.m.db.Model(&exist).Updates(map[string]any{"package_id": req.PackageID, "sold_package_id": req.SoldPackageID})
					item.Warnings = append(item.Warnings, "已提交换绑（上游核验失败，下次应用时自动重核）")
				} else {
					bound := toInt64(detail["sold_package_id"])
					if bound > 0 && req.SoldPackageID > 0 && bound != req.SoldPackageID {
						item.Warnings = append(item.Warnings, fmt.Sprintf("上游实际绑定购买记录 #%d 与所选 #%d 不一致，请到恒枢云控制台核对", bound, req.SoldPackageID))
					} else {
						item.Warnings = append(item.Warnings, fmt.Sprintf("已换绑到购买记录 #%d（套餐 #%d，CNAME 不变）", bound, req.PackageID))
						p.m.db.Model(&exist).Updates(map[string]any{"package_id": req.PackageID, "sold_package_id": bound})
					}
				}
			}
			items = append(items, item)
			continue
		}
		payload := map[string]any{
			"domain":          d,
			"origins":         []map[string]any{{"addr": req.OriginAddr, "weight": 1, "status": true}},
			"origin_protocol": req.OriginProtocol,
			"https_enabled":   true,
			"force_https":     req.ForceHTTPS,
		}
		if req.PackageID > 0 {
			payload["package_id"] = req.PackageID
			// 同款套餐多份购买记录时上游仅在唯一候选时自动绑定，其余必须明确选择（2026-12-10 报障）；
			// 文档语义：package_id=基础套餐，sold_package_id=本次购买记录，两值须对应。
			if req.SoldPackageID > 0 {
				payload["sold_package_id"] = req.SoldPackageID
			}
		}
		site, ignored, err := cl.CreateSite(payload)
		if err != nil {
			item.Action, item.Error = "failed", err.Error()
			items = append(items, item)
			continue
		}
		item.Action = "created"
		item.CdnSiteID = toInt64(site["id"])
		item.Cname = str(site["cname"], "")
		if len(ignored) > 0 {
			item.Warnings = append(item.Warnings, "未生效字段: "+strings.Join(ignored, "、"))
		}
		// 上传站点证书（幂等，按域名替换）并绑定到 CDN 站点
		if req.CertPEM != "" && req.KeyPEM != "" {
			certID, cerr := cl.UploadCert(d, req.CertPEM, req.KeyPEM)
			if cerr != nil {
				item.Warnings = append(item.Warnings, "证书上传失败（CDN 站点已创建，HTTPS 需在上游控制台绑定证书）: "+cerr.Error())
			} else if item.CdnSiteID > 0 {
				if ig, uerr := cl.UpdateSite(item.CdnSiteID, map[string]any{"cert_id": certID, "https_enabled": true}); uerr != nil {
					item.Warnings = append(item.Warnings, "证书绑定失败: "+uerr.Error())
				} else if len(ig) > 0 {
					item.Warnings = append(item.Warnings, "证书绑定未生效字段: "+strings.Join(ig, "、"))
				}
			}
		}
		// 以保存响应核对实际绑定（文档要求：HTTP 成功不能替代对所选购买记录的核验）
		if req.SoldPackageID > 0 {
			if bound := toInt64(site["sold_package_id"]); bound > 0 && bound != req.SoldPackageID {
				item.Warnings = append(item.Warnings, fmt.Sprintf("上游实际绑定购买记录 #%d 与所选 #%d 不一致，请到恒枢云控制台核对", bound, req.SoldPackageID))
			}
		}
		row := CdnSite{SiteID: req.SiteID, Provider: "hscdn", Domain: d, CdnSiteID: item.CdnSiteID, Cname: item.Cname, PackageID: req.PackageID, SoldPackageID: req.SoldPackageID, Enabled: true}
		if err := p.m.db.Create(&row).Error; err != nil {
			item.Warnings = append(item.Warnings, "绑定记录保存失败: "+err.Error())
		}
		items = append(items, item)
	}
	return items, nil
}

// PushCert 证书 PEM 上传恒枢云并绑定到给定 CDN 绑定（幂等）。
func (p *hscdnProvider) PushCert(list []CdnSite, certPEM, keyPEM string) []gin.H {
	items := make([]gin.H, 0, len(list))
	for _, b := range list {
		certID, err := p.cl.UploadCert(b.Domain, certPEM, keyPEM)
		if err == nil {
			var ig []string
			ig, err = p.cl.UpdateSite(b.CdnSiteID, map[string]any{"cert_id": certID, "https_enabled": true})
			if err == nil {
				item := gin.H{"domain": b.Domain, "ok": true}
				if len(ig) > 0 {
					item["warn"] = "绑定未生效字段: " + strings.Join(ig, "、")
				}
				items = append(items, item)
				continue
			}
		}
		items = append(items, gin.H{"domain": b.Domain, "ok": false, "error": err.Error()})
	}
	return items
}

func (p *hscdnProvider) Refresh(list []CdnSite, urls []string) error {
	return p.cl.RefreshCache(urls)
}

// RefreshCnames 站点详情里回读 CNAME。
func (p *hscdnProvider) RefreshCnames(list []CdnSite) map[string]string {
	out := map[string]string{}
	for _, b := range list {
		if b.CdnSiteID <= 0 {
			continue
		}
		if d, err := p.cl.SiteDetail(b.CdnSiteID); err == nil {
			if cn := str(d["cname"], ""); cn != "" {
				out[b.Domain] = cn
			}
		}
	}
	return out
}

// Destroy 删除恒枢云侧站点（尽力而为）。
func (p *hscdnProvider) Destroy(list []CdnSite) (deleted int, errs []string) {
	for _, b := range list {
		if b.CdnSiteID <= 0 {
			// 无远端资源（创建失败待重试的本地残留）：直接清除，无孤儿风险
			p.m.db.Delete(&b)
			continue
		}
		// 实测语义（恒枢云）：证书被站点占用时删证书报 cert_in_use；删站点不受证书影响
		// 且会自动解绑。故顺序=先读绑定证书 ID → 删站点 → 删证书（避免账户残留孤儿证书）。
		var certID int64
		if d, err := p.cl.SiteDetail(b.CdnSiteID); err == nil {
			certID = toInt64(d["cert_id"])
		} else {
			slog.Warn("CDN 清理：读取站点详情失败（直接删站点）", "site", b.CdnSiteID, "err", err)
		}
		if err := p.cl.DeleteSite(b.CdnSiteID); err != nil {
			errs = append(errs, b.Domain+": "+err.Error())
			// CLOUD-10：远端删除失败保留绑定（remote ID/归属/域名）作为待清理依据，
			// 下次清理重试——此前无条件清空本地绑定，远端孤儿从此无从追踪。
			continue
		}
		deleted++
		p.m.db.Delete(&b) // CLOUD-10：远端确认删除成功才清除本地绑定
		if certID > 0 {
			if derr := p.cl.DeleteCert(certID); derr != nil {
				// cert_in_use（证书被其他站点共用）等场景仅告警：站点已删，不影响删除结果
				slog.Warn("CDN 清理：删除证书失败", "site", b.CdnSiteID, "cert", certID, "err", derr)
			}
		}
	}
	return deleted, errs
}

// needsRebound 判断已有 CDN 绑定是否需要按本次所选换绑（套餐/购买记录任一变化）。
// 未选套餐（packageID<=0）时保持原绑定不动。
func needsRebound(exist CdnSite, packageID, soldPackageID int64) bool {
	if packageID <= 0 {
		return false
	}
	return exist.PackageID != packageID || (soldPackageID > 0 && exist.SoldPackageID != soldPackageID)
}
