// 网站域名接入解析：直连模式 upsert A 记录指向服务器公网 IP；CDN 模式 upsert CNAME
// 指向 CDN 分配值。两者均先清理同名冲突记录（A/CNAME 不能共存），同步接口返回逐域名结果，
// 异步包装（旧调用方）复用同一执行体，结果写解析日志。
package dns

import (
	"fmt"
	"log/slog"
	"net"
	"strings"

	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/selfcert"
)

// matchZone 找域名所属 zone：最长后缀匹配。
func matchZone(p Provider, domain string) (*Zone, error) {
	zones, err := p.ListZones()
	if err != nil {
		return nil, fmt.Errorf("获取域名列表失败: %v", err)
	}
	return matchZoneIn(zones, domain)
}

func matchZoneIn(zones []Zone, domain string) (*Zone, error) {
	d := strings.TrimPrefix(cleanName(domain), "*.")
	var best *Zone
	for i := range zones {
		z := cleanName(zones[i].Name)
		if d == z || strings.HasSuffix(d, "."+z) {
			if best == nil || len(z) > len(cleanName(best.Name)) {
				cp := zones[i]
				cp.Name = z
				best = &cp
			}
		}
	}
	if best == nil {
		return nil, fmt.Errorf("账户中未找到与 %s 匹配的主域名（请先在服务商控制台添加该域名）", d)
	}
	return best, nil
}

func (m *Module) accountZones(a *DnsAccount, p Provider) ([]Zone, error) {
	if a == nil {
		return p.ListZones()
	}
	zones, _, err := m.zonesCached(a, p, false)
	return zones, err
}

func (m *Module) resolveZones(a *DnsAccount, p Provider, zones []Zone) ([]Zone, error) {
	if zones != nil {
		return zones, nil
	}
	if a != nil {
		return m.accountZones(a, p)
	}
	return p.ListZones()
}

func (m *Module) accountRecords(a *DnsAccount, p Provider, zone string) ([]Record, error) {
	if a == nil {
		return p.ListRecords(zone)
	}
	recs, _, err := m.recordsCached(a, p, zone, false)
	return recs, err
}

// UpsertResult 单域名解析结果。
type UpsertResult struct {
	Domain string `json:"domain"`
	Zone   string `json:"zone"`
	Action string `json:"action"` // create | update | skip
	Record string `json:"record"`
}

// ResolveItem 域名接入解析的逐域名执行结果（同步接口返回）。
type ResolveItem struct {
	Domain  string `json:"domain"`
	Type    string `json:"type"`              // A | CNAME | AAAA
	Value   string `json:"value"`             // 解析目标（IP 或 CNAME 值）
	Action  string `json:"action"`            // create | update | skip | delete | failed
	Status  string `json:"status"`            // success | failed
	Message string `json:"message,omitempty"` // 失败原因
}

// upsertOn 幂等写入一条记录：已一致跳过，存在不同值更新，不存在创建。
func (m *Module) upsertOn(p Provider, providerID, domain, rtype, value string, ttl int) (*UpsertResult, error) {
	return m.upsertOnWith(nil, p, providerID, domain, rtype, value, ttl, nil)
}

func (m *Module) upsertOnWith(a *DnsAccount, p Provider, providerID, domain, rtype, value string, ttl int, zones []Zone) (*UpsertResult, error) {
	zs, err := m.resolveZones(a, p, zones)
	if err != nil {
		return nil, fmt.Errorf("获取域名列表失败: %v", err)
	}
	zone, err := matchZoneIn(zs, domain)
	if err != nil {
		return nil, err
	}
	z := cleanName(zone.Name)
	d := cleanName(domain)
	sub := strings.TrimSuffix(d, z)
	sub = strings.TrimSuffix(sub, ".")
	if sub == d { // TrimSuffix 未命中（不应发生，兜底）
		sub = ""
	}
	full := fullName(sub, z)

	recs, err := m.accountRecords(a, p, z)
	if err != nil {
		return nil, fmt.Errorf("查询解析记录失败: %v", err)
	}
	var hit *Record
	for i := range recs {
		if strings.EqualFold(recs[i].Type, rtype) && cleanName(recs[i].Name) == full {
			hit = &recs[i]
			break
		}
	}
	if hit != nil && strings.TrimSpace(hit.Value) == strings.TrimSpace(value) {
		return &UpsertResult{Domain: d, Zone: z, Action: "skip", Record: hit.ID}, nil
	}
	if hit != nil {
		if err := m.updateOn(p, a, z, hit.ID, sub, rtype, value, ttl); err != nil {
			return nil, err
		}
		return &UpsertResult{Domain: d, Zone: z, Action: "update", Record: hit.ID}, nil
	}
	id, err := m.createOn(p, a, z, sub, rtype, value, ttl)
	if err != nil {
		return nil, err
	}
	return &UpsertResult{Domain: d, Zone: z, Action: "create", Record: id}, nil
}

// pickPublicIPv4 严格取公网 IPv4（A 记录只能写 IPv4；探测不到返回空串，绝不回退 IPv6）。
func pickPublicIPv4() string {
	for _, ip := range selfcert.PublicIPs() {
		if ip.To4() != nil {
			return ip.String()
		}
	}
	return ""
}

// zoneFor 域名 → zone / 相对记录名（sub）/ 完整记录名（full）。
func zoneFor(p Provider, domain string) (zone, sub, full string, err error) {
	zones, err := p.ListZones()
	if err != nil {
		return "", "", "", fmt.Errorf("获取域名列表失败: %v", err)
	}
	return zoneForIn(zones, domain)
}

func zoneForIn(zones []Zone, domain string) (zone, sub, full string, err error) {
	d := cleanName(domain)
	z, err := matchZoneIn(zones, d)
	if err != nil {
		return "", "", "", err
	}
	zone = cleanName(z.Name)
	sub = strings.TrimSuffix(d, zone)
	sub = strings.TrimSuffix(sub, ".")
	if sub == d { // TrimSuffix 未命中（不应发生，兜底）
		sub = ""
	}
	full = fullName(sub, zone)
	return zone, sub, full, nil
}

// clearNamedRecords 删除域名同名的指定类型记录（接入方式切换时清理冲突：A/AAAA 与 CNAME 不能共存）。
// 返回值第二项为「删除成功」的记录快照（完整 Name/Type/Value/TTL）——CLOUD-11：
// 接入切换先删后建，新记录创建失败时用它补偿回滚，避免留下断解析窗口。
func (m *Module) clearNamedRecords(p Provider, provider, site, domain string, types []string) ([]ResolveItem, []Record) {
	return m.clearNamedRecordsWith(nil, p, provider, site, domain, types, nil)
}

func (m *Module) clearNamedRecordsWith(a *DnsAccount, p Provider, provider, site, domain string, types []string, zones []Zone) ([]ResolveItem, []Record) {
	var items []ResolveItem
	var removed []Record
	zs, err := m.resolveZones(a, p, zones)
	if err != nil {
		return append(items, ResolveItem{Domain: domain, Type: types[0], Action: "failed", Status: "failed", Message: err.Error()}), removed
	}
	zone, _, full, err := zoneForIn(zs, domain)
	if err != nil {
		return append(items, ResolveItem{Domain: domain, Type: types[0], Action: "failed", Status: "failed", Message: err.Error()}), removed
	}
	recs, err := m.accountRecords(a, p, zone)
	if err != nil {
		return append(items, ResolveItem{Domain: domain, Type: types[0], Action: "failed", Status: "failed", Message: "查询解析记录失败: " + err.Error()}), removed
	}
	for i := range recs {
		rt := strings.ToUpper(recs[i].Type)
		wanted := false
		for _, t := range types {
			if rt == t {
				wanted = true
				break
			}
		}
		if !wanted || cleanName(recs[i].Name) != full {
			continue
		}
		if err := m.deleteOn(p, a, zone, recs[i].ID); err != nil {
			m.log(provider, site, domain, rt, recs[i].Value, "delete", "failed", err.Error())
			items = append(items, ResolveItem{Domain: domain, Type: rt, Value: recs[i].Value, Action: "delete", Status: "failed", Message: err.Error()})
		} else {
			m.log(provider, site, domain, rt, recs[i].Value, "delete", "success", "接入方式切换，移除冲突记录")
			items = append(items, ResolveItem{Domain: domain, Type: rt, Value: recs[i].Value, Action: "delete", Status: "success"})
			removed = append(removed, recs[i])
		}
	}
	return items, removed
}

// restoreRecords 补偿回滚（CLOUD-11）：把接入切换中被删除的记录原样重建
// （TTL 保留；解析线路为服务商接口未暴露能力，重建后为默认线路——失败时日志可查）。
// 3.4：返回恢复数与失败明细——调用方必须如实反馈，恢复失败不得拼接"已回滚"；
// 恢复成功后重查服务商记录确认落位（查询失败仅日志，不改已恢复结论）。
func (m *Module) restoreRecords(p Provider, provider, site string, zone string, removed []Record) (int, []string) {
	restored := 0
	var failed []string
	for _, rec := range removed {
		sub := strings.TrimSuffix(cleanName(rec.Name), "."+cleanName(zone))
		if sub == cleanName(rec.Name) { // TrimSuffix 未命中：zone 根记录或已带 zone 后缀异常
			sub = cleanName(rec.Name)
		}
		if sub == cleanName(zone) {
			sub = "@"
		}
		if _, err := p.CreateRecord(zone, sub, rec.Type, rec.Value, rec.TTL); err != nil {
			slog.Warn("接入切换补偿：旧解析记录回滚失败", "site", site, "record", rec.Name, "err", err)
			m.log(provider, site, cleanName(rec.Name), rec.Type, rec.Value, "create", "failed", "接入切换失败补偿回滚未成功（需手动恢复）: "+err.Error())
			failed = append(failed, cleanName(rec.Name)+"（"+rec.Type+"）: "+err.Error())
			continue
		}
		// 变更后重查服务商记录：确认恢复落位（复核失败不改已恢复结论，日志可查）。
		if recs, err := p.ListRecords(zone); err == nil {
			found := false
			for _, r := range recs {
				if strings.EqualFold(r.Type, rec.Type) && cleanName(r.Name) == cleanName(rec.Name) && r.Value == rec.Value {
					found = true
					break
				}
			}
			if !found {
				slog.Warn("接入切换补偿：旧解析记录已重建但复核未命中，请人工核对", "site", site, "record", rec.Name)
			}
		}
		m.log(provider, site, cleanName(rec.Name), rec.Type, rec.Value, "create", "success", "接入切换失败，已回滚恢复旧解析记录")
		restored++
	}
	return restored, failed
}

// rollbackMessage 按恢复结果如实拼接补偿说明（3.4：全部恢复/部分恢复/全部
// 未恢复三态，未恢复项明确列出待人工核对）。
func rollbackMessage(kind string, restored int, failed []string) string {
	switch {
	case len(failed) == 0:
		return fmt.Sprintf("（已回滚恢复旧 %s 解析 %d 条，避免断解析窗口）", kind, restored)
	case restored == 0:
		return fmt.Sprintf("（旧 %s 解析未能恢复，需人工核对：%s）", kind, strings.Join(failed, "；"))
	default:
		return fmt.Sprintf("（部分旧 %s 解析未恢复，需人工核对：%s）", kind, strings.Join(failed, "；"))
	}
}

// ResolveForSiteSync 同步执行直连接入解析（包级入口；核心逻辑在
// (*Module).resolveForSiteSync，测试经 Module 注入内存服务商与 IP）。
func ResolveForSiteSync(db *gorm.DB, accountID uint, site string, domains []string) []ResolveItem {
	return New(db, "").resolveForSiteSync(accountID, site, domains)
}

func (m *Module) resolveForSiteSync(accountID uint, site string, domains []string) []ResolveItem {
	var items []ResolveItem
	a, err := m.loadAccount(int(accountID))
	if err != nil {
		slog.Warn("网站接入解析失败", "site", site, "err", err)
		for _, d := range domains {
			items = append(items, ResolveItem{Domain: d, Type: "A", Action: "failed", Status: "failed", Message: "解析账户不存在"})
		}
		return items
	}
	ip := m.testIP
	if ip == "" {
		ip = pickPublicIPv4()
	}
	if ip == "" {
		slog.Warn("未探测到公网 IP，网站接入解析跳过", "site", site)
		m.log(a.Provider, site, "", "A", "", "create", "failed", "未探测到服务器公网 IP")
		for _, d := range domains {
			items = append(items, ResolveItem{Domain: d, Type: "A", Action: "failed", Status: "failed", Message: "未探测到服务器公网 IP"})
		}
		return items
	}
	p, err := m.providerFor(a)
	if err != nil {
		slog.Warn("网站接入解析失败", "site", site, "err", err)
		for _, d := range domains {
			items = append(items, ResolveItem{Domain: d, Type: "A", Action: "failed", Status: "failed", Message: err.Error()})
		}
		return items
	}
	zones, zerr := m.accountZones(a, p)
	if zerr != nil {
		slog.Warn("网站接入解析获取域名列表失败", "site", site, "err", zerr)
		return items
	}
	slog.Info("开始网站接入解析", "site", site, "domains", strings.Join(domains, ","), "ip", ip)
	for _, d := range domains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" || !strings.Contains(d, ".") || net.ParseIP(d) != nil {
			continue // 跳过空值/纯 IP/非法形态
		}
		zone, _, _, zerr := zoneForIn(zones, d)
		if zerr != nil {
			continue // zone 不在该账户
		}
		clearItems, removed := m.clearNamedRecordsWith(a, p, a.Provider, site, d, []string{"CNAME"}, zones)
		items = append(items, clearItems...)
		res, err := m.upsertOnWith(a, p, a.Provider, d, "A", ip, 600, zones)
		if err != nil {
			slog.Warn("网站接入解析失败", "site", site, "domain", d, "err", err)
			m.log(a.Provider, site, d, "A", ip, "create", "failed", err.Error())
			// CLOUD-11：A 记录创建失败补偿——回滚已删除的 CNAME，不留断解析窗口
			msg := err.Error()
			if len(removed) > 0 {
				restored, failed := m.restoreRecords(p, a.Provider, site, zone, removed)
				m.invalidateRecords(a.ID, zone)
				msg += rollbackMessage("CNAME", restored, failed)
			}
			items = append(items, ResolveItem{Domain: d, Type: "A", Value: ip, Action: "failed", Status: "failed", Message: msg})
			continue
		}
		m.log(a.Provider, site, d, "A", ip, res.Action, "success", "")
		items = append(items, ResolveItem{Domain: d, Type: "A", Value: ip, Action: res.Action, Status: "success"})
	}
	return items
}

// ResolveForSite 后台自动解析（兼容旧调用方）：复用同步执行体，结果写解析日志。
func ResolveForSite(db *gorm.DB, accountID uint, site string, domains []string) {
	ResolveForSiteSync(db, accountID, site, domains)
}

// ResolveForSiteAsync 后台执行（建站流程不阻塞，旧调用方兼容）。
func ResolveForSiteAsync(db *gorm.DB, accountID uint, site string, domains []string) {
	if accountID == 0 {
		return
	}
	cp := make([]string, len(domains))
	copy(cp, domains)
	go ResolveForSite(db, accountID, site, cp)
}

// CnamePair CDN 加速解析对：加速域名 → CDN 分配的 CNAME。
type CnamePair struct {
	Domain string
	Cname  string
}

// CnameForSiteSync 同步执行 CDN 接入解析（包级入口；核心逻辑在
// (*Module).cnameForSiteSync，测试经 Module 注入内存服务商）。
func CnameForSiteSync(db *gorm.DB, accountID uint, site string, pairs []CnamePair) []ResolveItem {
	return New(db, "").cnameForSiteSync(accountID, site, pairs)
}

func (m *Module) cnameForSiteSync(accountID uint, site string, pairs []CnamePair) []ResolveItem {
	var items []ResolveItem
	a, err := m.loadAccount(int(accountID))
	if err != nil {
		slog.Warn("CDN 接入解析失败", "site", site, "err", err)
		for _, pair := range pairs {
			items = append(items, ResolveItem{Domain: pair.Domain, Type: "CNAME", Value: pair.Cname, Action: "failed", Status: "failed", Message: "解析账户不存在"})
		}
		return items
	}
	p, err := m.providerFor(a)
	if err != nil {
		slog.Warn("CDN 接入解析失败", "site", site, "err", err)
		for _, pair := range pairs {
			items = append(items, ResolveItem{Domain: pair.Domain, Type: "CNAME", Value: pair.Cname, Action: "failed", Status: "failed", Message: err.Error()})
		}
		return items
	}
	zones, err := m.accountZones(a, p)
	if err != nil {
		slog.Warn("CDN 接入解析获取域名列表失败", "site", site, "err", err)
		return items
	}
	for _, pair := range pairs {
		d := cleanName(pair.Domain)
		cname := strings.TrimSpace(pair.Cname)
		if d == "" || !strings.Contains(d, ".") || cname == "" {
			continue
		}
		zone, sub, full, err := zoneForIn(zones, d)
		if err != nil {
			slog.Warn("CDN 接入解析失败", "site", site, "domain", d, "err", err)
			m.log(a.Provider, site, d, "CNAME", cname, "create", "failed", err.Error())
			items = append(items, ResolveItem{Domain: d, Type: "CNAME", Value: cname, Action: "failed", Status: "failed", Message: err.Error()})
			continue
		}
		clearItems, removed := m.clearNamedRecordsWith(a, p, a.Provider, site, d, []string{"A", "AAAA"}, zones)
		items = append(items, clearItems...)
		recs, err := m.accountRecords(a, p, zone)
		if err != nil {
			slog.Warn("CDN 接入解析失败", "site", site, "domain", d, "err", err)
			m.log(a.Provider, site, d, "CNAME", cname, "create", "failed", err.Error())
			// CLOUD-11：状态未知补偿——A/AAAA 已删、CNAME 未确认，回滚旧解析避免断解析窗口
			msg := "查询解析记录失败: " + err.Error()
			if len(removed) > 0 {
				restored, failed := m.restoreRecords(p, a.Provider, site, zone, removed)
				m.invalidateRecords(a.ID, zone)
				msg += rollbackMessage("A/AAAA", restored, failed)
			}
			items = append(items, ResolveItem{Domain: d, Type: "CNAME", Value: cname, Action: "failed", Status: "failed", Message: msg})
			continue
		}
		var hit *Record
		for i := range recs {
			if strings.EqualFold(recs[i].Type, "CNAME") && cleanName(recs[i].Name) == full {
				hit = &recs[i]
				break
			}
		}
		if hit != nil && strings.TrimSpace(hit.Value) == cname {
			m.log(a.Provider, site, d, "CNAME", cname, "skip", "success", "")
			items = append(items, ResolveItem{Domain: d, Type: "CNAME", Value: cname, Action: "skip", Status: "success"})
			continue
		}
		if hit != nil {
			if err := m.updateOn(p, a, zone, hit.ID, sub, "CNAME", cname, 600); err != nil {
				slog.Warn("CDN 接入解析失败", "site", site, "domain", d, "err", err)
				m.log(a.Provider, site, d, "CNAME", cname, "update", "failed", err.Error())
				// CLOUD-11：更新失败旧 CNAME 仍在（未被动过），无需补偿回滚
				items = append(items, ResolveItem{Domain: d, Type: "CNAME", Value: cname, Action: "update", Status: "failed", Message: err.Error()})
				continue
			}
			m.log(a.Provider, site, d, "CNAME", cname, "update", "success", "")
			items = append(items, ResolveItem{Domain: d, Type: "CNAME", Value: cname, Action: "update", Status: "success"})
			continue
		}
		if _, err := m.createOn(p, a, zone, sub, "CNAME", cname, 600); err != nil {
			slog.Warn("CDN 接入解析失败", "site", site, "domain", d, "err", err)
			m.log(a.Provider, site, d, "CNAME", cname, "create", "failed", err.Error())
			// CLOUD-11：CNAME 创建失败补偿——回滚已删除的 A/AAAA，不留断解析窗口
			msg := err.Error()
			if len(removed) > 0 {
				restored, failed := m.restoreRecords(p, a.Provider, site, zone, removed)
				msg += rollbackMessage("A/AAAA", restored, failed)
			}
			items = append(items, ResolveItem{Domain: d, Type: "CNAME", Value: cname, Action: "failed", Status: "failed", Message: msg})
			continue
		}
		m.log(a.Provider, site, d, "CNAME", cname, "create", "success", "")
		items = append(items, ResolveItem{Domain: d, Type: "CNAME", Value: cname, Action: "create", Status: "success"})
	}
	return items
}

// CnameForSite 后台自动解析（兼容旧调用方）。
func CnameForSite(db *gorm.DB, accountID uint, site string, pairs []CnamePair) {
	CnameForSiteSync(db, accountID, site, pairs)
}

// CnameForSiteAsync 后台执行（建站流程不阻塞，旧调用方兼容）。
func CnameForSiteAsync(db *gorm.DB, accountID uint, site string, pairs []CnamePair) {
	if accountID == 0 || len(pairs) == 0 {
		return
	}
	cp := make([]CnamePair, len(pairs))
	copy(cp, pairs)
	go CnameForSite(db, accountID, site, cp)
}

// TxtForSiteSync 在指定 DNS 账户下幂等写入一条 TXT 记录（CDN 厂商站点归属校验用，
// 如阿里云 ESA 的 _esaauth.<站点> 记录）。TXT 允许同名多条，命中同名 TXT 直接改值，
// 不清理其他 TXT。失败返回 failed 结果，不 panic。
func TxtForSiteSync(db *gorm.DB, accountID uint, site, domain, value string) ResolveItem {
	m := New(db, "")
	item := ResolveItem{Domain: cleanName(domain), Type: "TXT", Value: value, Action: "create"}
	a, err := m.loadAccount(int(accountID))
	if err != nil {
		item.Status, item.Message = "failed", "解析账户不存在"
		return item
	}
	p, err := m.providerFor(a)
	if err != nil {
		item.Status, item.Message = "failed", err.Error()
		return item
	}
	res, err := m.upsertOnWith(a, p, a.Provider, domain, "TXT", value, 600, nil)
	if err != nil {
		m.log(a.Provider, site, cleanName(domain), "TXT", value, "create", "failed", err.Error())
		item.Status, item.Message = "failed", err.Error()
		return item
	}
	m.log(a.Provider, site, cleanName(domain), "TXT", value, res.Action, "success", "")
	item.Action, item.Status = res.Action, "success"
	return item
}

// RemoveForSite 删除站点的接入解析记录（删除网站链路调用）：对每个绑定域名删除
// 同名 A/AAAA/CNAME 记录（直连与 CDN 接入写入的都可能存在）。accountID>0 只用该账户；
// 否则遍历全部 DNS 账户（记录在哪个账户的 zone 下就在哪删，zone 不在该账户属正常跳过）。
// CLOUD-12：只自动删除「本站接入写入」的记录，防误删共享域名与手工记录——
//
//	① 其他现存站点也绑定该域名（共享域名）→ 跳过，不误删他站接入；
//	② 解析日志中无本站点对该 (provider, 域名, 类型, 值) 的写入痕迹 → 疑似手工记录跳过；
//
// 两类跳过均计入结果（status=skipped），界面可见非全部成功。
// 尽力而为：结果写解析日志并返回，失败不阻断删除。
func RemoveForSite(db *gorm.DB, accountID uint, site string, domains []string) []ResolveItem {
	m := New(db, "")
	var items []ResolveItem
	var accounts []DnsAccount
	if accountID > 0 {
		if a, err := m.loadAccount(int(accountID)); err == nil {
			accounts = append(accounts, *a)
		} else {
			slog.Warn("网站删除清理解析：账户不存在", "site", site, "err", err)
		}
	} else {
		m.db.Order("id ASC").Find(&accounts)
	}
	// ① 共享域名集合：其他现存站点也绑定的域名不可自动清理
	var others []siteRef
	if err := m.db.Find(&others).Error; err != nil {
		// sites 表不可用时保守跳过共享判定？不行——保守方向应是「不删」：
		// 归属判定②（日志痕迹）仍然生效，未验证共享状态时依赖②兜底。
		slog.Warn("网站删除清理解析：查询共享域名失败（仅依赖日志痕迹判定）", "site", site, "err", err)
	}
	shared := map[string]bool{}
	for _, o := range others {
		if o.Name == site {
			continue
		}
		for _, d := range splitSiteDomains(o.Domains) {
			shared[strings.ToLower(strings.TrimSpace(d))] = true
		}
	}
	for i := range accounts {
		a := &accounts[i]
		p, err := m.providerFor(a)
		if err != nil {
			continue // 凭据失效等：跳过该账户
		}
		zones, err := m.accountZones(a, p)
		if err != nil {
			continue
		}
		for _, d := range domains {
			d = strings.ToLower(strings.TrimSpace(d))
			if d == "" || !strings.Contains(d, ".") || net.ParseIP(d) != nil {
				continue
			}
			if shared[d] {
				m.log(a.Provider, site, d, "", "", "delete", "skipped", "共享域名：其他站点也绑定了该域名，未自动清理解析")
				items = append(items, ResolveItem{Domain: d, Action: "delete", Status: "skipped",
					Message: "共享域名：其他站点也绑定了该域名，未自动清理解析（请确认后手动处理）"})
				continue
			}
			zone, _, full, err := zoneForIn(zones, d)
			if err != nil {
				continue // zone 不在该账户：正常（换下一账户）
			}
			recs, err := m.accountRecords(a, p, zone)
			if err != nil {
				slog.Warn("网站删除清理解析：查询记录失败", "site", site, "domain", d, "provider", a.Provider, "err", err)
				continue
			}
			for j := range recs {
				rt := strings.ToUpper(recs[j].Type)
				if rt != "A" && rt != "AAAA" && rt != "CNAME" {
					continue
				}
				if cleanName(recs[j].Name) != full {
					continue
				}
				// ② 归属判定：解析日志有本站点对该 (provider, 域名, 类型, 值) 的成功写入
				//    （create/update）才自动删除；无痕迹视为手工记录，保留并提示。
				var trace int64
				m.db.Model(&ResolveLog{}).Where(
					"provider = ? AND LOWER(domain) = ? AND record_type = ? AND value = ? AND site = ? AND action IN ? AND status = ?",
					a.Provider, strings.ToLower(d), rt, recs[j].Value, site, []string{"create", "update"}, "success",
				).Count(&trace)
				if trace == 0 {
					m.log(a.Provider, site, d, rt, recs[j].Value, "delete", "skipped", "解析日志无本站写入痕迹，疑似手工记录，未自动删除")
					items = append(items, ResolveItem{Domain: d, Type: rt, Value: recs[j].Value, Action: "delete", Status: "skipped",
						Message: "疑似手工记录（解析日志无本站写入痕迹），未自动删除"})
					continue
				}
				if err := m.deleteOn(p, a, zone, recs[j].ID); err != nil {
					m.log(a.Provider, site, d, rt, recs[j].Value, "delete", "failed", err.Error())
					items = append(items, ResolveItem{Domain: d, Type: rt, Value: recs[j].Value, Action: "delete", Status: "failed", Message: err.Error()})
				} else {
					m.log(a.Provider, site, d, rt, recs[j].Value, "delete", "success", "删除网站，清理接入解析")
					items = append(items, ResolveItem{Domain: d, Type: rt, Value: recs[j].Value, Action: "delete", Status: "success"})
				}
			}
		}
	}
	return items
}

// siteRef sites 表只读投影（域名接入同步解析用，避免反向依赖 website 模块）。
type siteRef struct {
	ID      uint `gorm:"primaryKey"`
	Name    string
	Domains string
}

func (siteRef) TableName() string { return "sites" }

// splitSiteDomains 拆分站点绑定域名字段（空格/逗号/分号/换行分隔）。
func splitSiteDomains(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == ' ' || r == ',' || r == ';' || r == '\n' })
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}
