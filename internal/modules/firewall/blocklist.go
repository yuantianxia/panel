package firewall

import (
	"fmt"
	"net"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
)

const (
	blockBackendUfw       = "ufw"
	blockBackendFirewalld = "firewalld"
	blockBackendNft       = "nftables"
	blockBackendIPTables  = "iptables"
	nftBlockTable         = "clupanel_security"
)

// IPBlockEntry 独立 IP/网段封禁条目：默认阻断该来源的全部入站协议与端口（含转发到容器的流量）。
type IPBlockEntry struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Address   string    `gorm:"size:64;uniqueIndex" json:"address"`
	Family    string    `gorm:"size:8;index" json:"family"` // ipv4 | ipv6
	Backend   string    `gorm:"size:16" json:"backend"`     // ufw | firewalld | nftables | iptables
	Remark    string    `gorm:"size:128" json:"remark"`
	CreatedAt time.Time `json:"created_at"`
}

func (IPBlockEntry) TableName() string { return "ip_block_entries" }

func registerIPBlocklist(g, w gin.IRouter) {
	g.GET("/blocklist", listIPBlocklist)
	w.POST("/blocklist", addIPBlocklist)
	w.DELETE("/blocklist/:id", delIPBlocklist)
	w.POST("/blocklist/batch-delete", batchDelIPBlocklist)
	w.POST("/blocklist/sync", syncIPBlocklist)
}

func isLoopbackIP(ip net.IP) bool {
	return ip != nil && ip.IsLoopback()
}

// normalizeBlockTarget 规范化 IPv4/IPv6 单地址或 CIDR，拒绝默认全网段与环回网段。
func normalizeBlockTarget(raw string) (address, family string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", fmt.Errorf("IP / 网段不能为空")
	}
	if strings.IndexFunc(raw, unicode.IsSpace) >= 0 || strings.Contains(raw, "%") {
		return "", "", fmt.Errorf("非法 IP / 网段格式: %s", raw)
	}
	if strings.Contains(raw, "/") {
		_, ipnet, cerr := net.ParseCIDR(raw)
		if cerr != nil {
			return "", "", fmt.Errorf("非法 CIDR 网段: %s", raw)
		}
		ones, _ := ipnet.Mask.Size()
		if ones == 0 {
			return "", "", fmt.Errorf("不能使用 /0 全网段封禁（会阻断所有访问导致失联）")
		}
		ipnet.IP = ipnet.IP.Mask(ipnet.Mask)
		if ipnet.IP.To4() != nil {
			family = "ipv4"
		} else {
			family = "ipv6"
		}
		loop := net.ParseIP("127.0.0.1")
		if family == "ipv6" {
			loop = net.ParseIP("::1")
		}
		if ipnet.Contains(loop) {
			return "", "", fmt.Errorf("不能封禁包含环回地址的网段: %s", raw)
		}
		ip := ipnet.IP
		if ip.IsUnspecified() || ip.IsMulticast() {
			return "", "", fmt.Errorf("不能封禁未指定或多播地址网段: %s", raw)
		}
		return ipnet.String(), family, nil
	}
	ip := net.ParseIP(raw)
	if ip == nil {
		return "", "", fmt.Errorf("非法 IP 地址: %s（支持 IPv4 / IPv6 或 CIDR）", raw)
	}
	if ip.IsUnspecified() || ip.IsMulticast() {
		return "", "", fmt.Errorf("不能封禁未指定或多播地址: %s", raw)
	}
	if isLoopbackIP(ip) {
		return "", "", fmt.Errorf("不能封禁本机环回地址: %s", raw)
	}
	if ip.To4() != nil {
		family = "ipv4"
	} else {
		family = "ipv6"
	}
	return ip.String(), family, nil
}

func targetContainsIP(address, targetIP string) bool {
	ip := net.ParseIP(targetIP)
	if ip == nil {
		return false
	}
	if strings.Contains(address, "/") {
		_, ipnet, err := net.ParseCIDR(address)
		return err == nil && ipnet.Contains(ip)
	}
	parsed := net.ParseIP(address)
	return parsed != nil && parsed.Equal(ip)
}

func validateBlockTarget(raw, clientIP string) (string, string, error) {
	address, family, err := normalizeBlockTarget(raw)
	if err != nil {
		return "", "", err
	}
	if clientIP != "" && targetContainsIP(address, clientIP) {
		return "", "", fmt.Errorf("%s 包含当前登录来源 IP（%s），已拦截以防面板失联", address, clientIP)
	}
	return address, family, nil
}

func blockBackendCandidates(family string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(b string) {
		if b != "" && !seen[b] {
			seen[b] = true
			out = append(out, b)
		}
	}
	if tool, err := detect(); err == nil {
		if tool == "ufw" {
			if out, _, err := runFirewall("firewall", 10*time.Second, "ufw", "status"); err == nil && strings.Contains(out, "Status: active") {
				add(blockBackendUfw)
			}
		} else if tool == "firewalld" {
			if out, _, err := runFirewall("firewall", 10*time.Second, "firewall-cmd", "--state"); err == nil && strings.TrimSpace(out) == "running" {
				add(blockBackendFirewalld)
			}
		}
	}
	if _, code, err := runFirewall("firewall", 8*time.Second, "nft", "list", "tables"); err == nil && code == 0 {
		add(blockBackendNft)
	}
	bin := "iptables"
	if family == "ipv6" {
		bin = "ip6tables"
	}
	if _, code, err := runFirewall("firewall", 8*time.Second, bin, "-S"); err == nil && code == 0 {
		add(blockBackendIPTables)
	}
	return out
}

func firewalldBlockRich(entry *IPBlockEntry) string {
	family := "ipv4"
	if entry.Family == "ipv6" {
		family = "ipv6"
	}
	return fmt.Sprintf("rule family=%s source address=%s drop", family, entry.Address)
}

func ufwBlockAddArgs(address string) []string {
	return []string{"insert", "1", "deny", "from", address, "to", "any"}
}

func ufwBlockDelArgs(address string) []string {
	return []string{"delete", "deny", "from", address, "to", "any"}
}

func isBenignFirewallMsg(out string) bool {
	s := strings.ToLower(out)
	return strings.Contains(s, "already") ||
		strings.Contains(s, "not found") ||
		strings.Contains(s, "no such") ||
		strings.Contains(s, "does not exist")
}

func iptablesBin(entry *IPBlockEntry) string {
	if entry.Family == "ipv6" {
		return "ip6tables"
	}
	return "iptables"
}

func ensureIptablesBlock(entry *IPBlockEntry) error {
	bin := iptablesBin(entry)
	_, code, err := runFirewall("firewall", 10*time.Second, bin, "-C", "INPUT", "-s", entry.Address, "-j", "DROP")
	if err != nil || code != 0 {
		out, code, err := runFirewall("firewall", 15*time.Second, bin, "-I", "INPUT", "1", "-s", entry.Address, "-j", "DROP")
		if err != nil || code != 0 {
			return fmt.Errorf("%s 封禁失败(exit %d): %s", bin, code, strings.TrimSpace(out))
		}
	}
	if _, code, err := runFirewall("firewall", 10*time.Second, bin, "-S", "DOCKER-USER"); err == nil && code == 0 {
		_, ccode, cerr := runFirewall("firewall", 10*time.Second, bin, "-C", "DOCKER-USER", "-s", entry.Address, "-j", "DROP")
		if cerr != nil || ccode != 0 {
			_, _, _ = runFirewall("firewall", 10*time.Second, bin, "-I", "DOCKER-USER", "1", "-s", entry.Address, "-j", "DROP")
		}
	}
	return nil
}

func nftSetSpec(setName, addrType string) []string {
	return []string{"add", "set", "inet", nftBlockTable, setName, "{", "type", addrType, ";", "flags", "interval", ";", "}"}
}

func nftChainSpec(chain, hook string) []string {
	return []string{"add", "chain", "inet", nftBlockTable, chain, "{", "type", "filter", "hook", hook, "priority", "-150", ";", "policy", "accept", ";", "}"}
}

func nftChainRules(chain string) [][]string {
	return [][]string{
		{"add", "rule", "inet", nftBlockTable, chain, "ip", "saddr", "@block_v4", "drop"},
		{"add", "rule", "inet", nftBlockTable, chain, "ip6", "saddr", "@block_v6", "drop"},
	}
}

func ensureNftBlockInfra() error {
	runNFT := func(args ...string) (string, int, error) {
		return runFirewall("firewall", 15*time.Second, "nft", args...)
	}
	if _, code, err := runNFT("list", "table", "inet", nftBlockTable); err != nil || code != 0 {
		if out, code, err := runNFT("add", "table", "inet", nftBlockTable); err != nil || code != 0 {
			return fmt.Errorf("创建 nftables 封禁表失败(exit %d): %s", code, strings.TrimSpace(out))
		}
	}
	for _, s := range []struct{ name, typ string }{{"block_v4", "ipv4_addr"}, {"block_v6", "ipv6_addr"}} {
		if _, code, err := runNFT("list", "set", "inet", nftBlockTable, s.name); err != nil || code != 0 {
			if out, code, err := runNFT(nftSetSpec(s.name, s.typ)...); err != nil || code != 0 {
				return fmt.Errorf("创建 nftables 封禁集合失败(exit %d): %s", code, strings.TrimSpace(out))
			}
		}
	}
	for _, ch := range []struct{ name, hook string }{{"input", "input"}, {"forward", "forward"}} {
		if _, code, err := runNFT("list", "chain", "inet", nftBlockTable, ch.name); err == nil && code == 0 {
			continue
		}
		if out, code, err := runNFT(nftChainSpec(ch.name, ch.hook)...); err != nil || code != 0 {
			return fmt.Errorf("创建 nftables %s 链失败(exit %d): %s", ch.name, code, strings.TrimSpace(out))
		}
		for _, ruleArgs := range nftChainRules(ch.name) {
			if out, code, err := runNFT(ruleArgs...); err != nil || code != 0 {
				return fmt.Errorf("写入 nftables %s 链规则失败(exit %d): %s", ch.name, code, strings.TrimSpace(out))
			}
		}
	}
	return nil
}

func nftAddBlockElement(entry *IPBlockEntry) error {
	set := "block_v4"
	if entry.Family == "ipv6" {
		set = "block_v6"
	}
	out, code, err := runFirewall("firewall", 15*time.Second, "nft", "add", "element", "inet", nftBlockTable, set, "{", entry.Address, "}")
	if (err != nil || code != 0) && !strings.Contains(strings.ToLower(out), "exist") {
		return fmt.Errorf("nftables 封禁 %s 失败(exit %d): %s", entry.Address, code, strings.TrimSpace(out))
	}
	return nil
}

func applyBlockOnBackend(entry *IPBlockEntry, backend string) error {
	switch backend {
	case blockBackendUfw:
		out, code, err := runFirewall("firewall", 20*time.Second, "ufw", ufwBlockAddArgs(entry.Address)...)
		if err != nil || code != 0 {
			return fmt.Errorf("ufw 封禁失败(exit %d): %s", code, strings.TrimSpace(out))
		}
		return nil
	case blockBackendFirewalld:
		rich := firewalldBlockRich(entry)
		out, code, err := runFirewall("firewall", 20*time.Second, "firewall-cmd", "--permanent", "--add-rich-rule="+rich)
		if (err != nil || code != 0) && !isBenignFirewallMsg(out) {
			return fmt.Errorf("firewalld 永久封禁失败(exit %d): %s", code, strings.TrimSpace(out))
		}
		out, code, err = runFirewall("firewall", 20*time.Second, "firewall-cmd", "--add-rich-rule="+rich)
		if (err != nil || code != 0) && !isBenignFirewallMsg(out) {
			_, _, _ = runFirewall("firewall", 20*time.Second, "firewall-cmd", "--permanent", "--remove-rich-rule="+rich)
			return fmt.Errorf("firewalld 运行时封禁失败(exit %d): %s", code, strings.TrimSpace(out))
		}
		return nil
	case blockBackendNft:
		if err := ensureNftBlockInfra(); err != nil {
			return err
		}
		return nftAddBlockElement(entry)
	case blockBackendIPTables:
		return ensureIptablesBlock(entry)
	default:
		return fmt.Errorf("未知封禁后端: %s", backend)
	}
}

func removeBlockFromBackend(entry *IPBlockEntry) error {
	switch entry.Backend {
	case blockBackendUfw:
		out, code, err := runFirewall("firewall", 20*time.Second, "ufw", ufwBlockDelArgs(entry.Address)...)
		if (err != nil || code != 0) && !isBenignFirewallMsg(out) {
			return fmt.Errorf("ufw 解除封禁失败(exit %d): %s", code, strings.TrimSpace(out))
		}
	case blockBackendFirewalld:
		rich := firewalldBlockRich(entry)
		_, _, _ = runFirewall("firewall", 20*time.Second, "firewall-cmd", "--permanent", "--remove-rich-rule="+rich)
		_, _, _ = runFirewall("firewall", 20*time.Second, "firewall-cmd", "--remove-rich-rule="+rich)
	case blockBackendNft:
		if _, code, err := runFirewall("firewall", 10*time.Second, "nft", "list", "table", "inet", nftBlockTable); err != nil || code != 0 {
			return nil
		}
		set := "block_v4"
		if entry.Family == "ipv6" {
			set = "block_v6"
		}
		out, code, err := runFirewall("firewall", 15*time.Second, "nft", "delete", "element", "inet", nftBlockTable, set, "{", entry.Address, "}")
		if (err != nil || code != 0) && !isBenignFirewallMsg(out) {
			return fmt.Errorf("nftables 解除封禁失败(exit %d): %s", code, strings.TrimSpace(out))
		}
	case blockBackendIPTables:
		bin := iptablesBin(entry)
		_, _, _ = runFirewall("firewall", 15*time.Second, bin, "-D", "INPUT", "-s", entry.Address, "-j", "DROP")
		_, _, _ = runFirewall("firewall", 15*time.Second, bin, "-D", "DOCKER-USER", "-s", entry.Address, "-j", "DROP")
	default:
		return fmt.Errorf("未知封禁后端 %s，请先在系统中检查规则", entry.Backend)
	}
	return nil
}

// restoreNativeBlocklist 恢复非持久化的 nftables / iptables 封禁（重启后自愈）。
func restoreNativeBlocklist() int {
	if dbh == nil {
		return 0
	}
	var rows []IPBlockEntry
	if err := dbh.Where("backend IN ?", []string{blockBackendNft, blockBackendIPTables}).Find(&rows).Error; err != nil {
		return 0
	}
	restored := 0
	nftChecked := false
	for i := range rows {
		entry := &rows[i]
		if entry.Backend == blockBackendNft {
			if !nftChecked {
				nftChecked = true
				if err := ensureNftBlockInfra(); err != nil {
					continue
				}
			}
			if nftAddBlockElement(entry) == nil {
				restored++
			}
		} else if entry.Backend == blockBackendIPTables {
			if ensureIptablesBlock(entry) == nil {
				restored++
			}
		}
	}
	return restored
}

func listIPBlocklist(c *gin.Context) {
	rows := []IPBlockEntry{}
	dbh.Order("id DESC").Find(&rows)
	core.OK(c, gin.H{"items": rows, "client_ip": c.ClientIP()})
}

func addIPBlocklist(c *gin.Context) {
	var req struct {
		Address   string   `json:"address"`
		Addresses []string `json:"addresses"`
		Remark    string   `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	rawList := append([]string(nil), req.Addresses...)
	if strings.TrimSpace(req.Address) != "" {
		rawList = append(rawList, req.Address)
	}
	if len(rawList) == 0 {
		core.Err(c, 400, "请填写要拉黑的 IPv4 / IPv6 地址或网段")
		return
	}
	if len(rawList) > 100 {
		core.Err(c, 400, "单次最多封禁 100 个地址或网段")
		return
	}
	// 整批预检：任一非法或包含当前登录 IP 时整批拒绝，避免封了一半才发现问题。
	type target struct{ address, family string }
	targets := make([]target, 0, len(rawList))
	seen := map[string]bool{}
	for _, raw := range rawList {
		address, family, err := validateBlockTarget(raw, c.ClientIP())
		if err != nil {
			core.Err(c, 400, err.Error())
			return
		}
		if !seen[address] {
			seen[address] = true
			targets = append(targets, target{address, family})
		}
	}
	addrList := make([]string, 0, len(targets))
	for _, t := range targets {
		addrList = append(addrList, t.address)
	}
	existing := []IPBlockEntry{}
	dbh.Where("address IN ?", addrList).Find(&existing)
	existingSet := map[string]bool{}
	for _, row := range existing {
		existingSet[row.Address] = true
	}
	remark := strings.TrimSpace(req.Remark)
	created := 0
	skipped := 0
	failures := []string{}
	usedNft := false
	for _, t := range targets {
		if existingSet[t.address] {
			skipped++
			continue
		}
		entry := IPBlockEntry{Address: t.address, Family: t.family, Remark: remark}
		candidates := blockBackendCandidates(t.family)
		if len(candidates) == 0 {
			failures = append(failures, fmt.Sprintf("%s：未找到可用的防火墙后端（ufw/firewalld/nftables/iptables）", t.address))
			continue
		}
		var lastErr error
		appliedBackend := ""
		for _, b := range candidates {
			if err := applyBlockOnBackend(&entry, b); err != nil {
				lastErr = err
				continue
			}
			appliedBackend = b
			break
		}
		if appliedBackend == "" {
			failures = append(failures, fmt.Sprintf("%s：%v", t.address, lastErr))
			continue
		}
		entry.Backend = appliedBackend
		if err := dbh.Create(&entry).Error; err != nil {
			_ = removeBlockFromBackend(&entry)
			failures = append(failures, fmt.Sprintf("%s：保存失败 %v", t.address, err))
			continue
		}
		if appliedBackend == blockBackendNft {
			usedNft = true
		}
		created++
	}
	if usedNft {
		restoreNativeBlocklist()
	}
	if created == 0 && len(failures) > 0 {
		core.Err(c, 500, strings.Join(failures, "；"))
		return
	}
	msg := fmt.Sprintf("已拉黑 %d 个 IP / 网段", created)
	if skipped > 0 {
		msg += fmt.Sprintf("，%d 个已在黑名单中", skipped)
	}
	if len(failures) > 0 {
		msg += fmt.Sprintf("，失败 %d 个（%s）", len(failures), strings.Join(failures, "；"))
	}
	core.OK(c, gin.H{"created": created, "skipped": skipped, "failed": len(failures), "errors": failures, "message": msg})
}

func delIPBlocklist(c *gin.Context) {
	var row IPBlockEntry
	if err := dbh.First(&row, c.Param("id")).Error; err != nil {
		core.Err(c, 404, "封禁记录不存在")
		return
	}
	if err := removeBlockFromBackend(&row); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	dbh.Delete(&row)
	core.OK(c, gin.H{"deleted": true})
}

func batchDelIPBlocklist(c *gin.Context) {
	var req struct {
		IDs []uint `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		core.Err(c, 400, "请选择要解除封禁的记录")
		return
	}
	if len(req.IDs) > 200 {
		core.Err(c, 400, "单次批量操作最多 200 条")
		return
	}
	rows := []IPBlockEntry{}
	dbh.Where("id IN ?", req.IDs).Find(&rows)
	deleted, failed := 0, 0
	lastErr := ""
	for i := range rows {
		if err := removeBlockFromBackend(&rows[i]); err != nil {
			failed++
			lastErr = err.Error()
			continue
		}
		dbh.Delete(&rows[i])
		deleted++
	}
	msg := fmt.Sprintf("已解除 %d 个 IP 封禁", deleted)
	if failed > 0 {
		msg += fmt.Sprintf("，失败 %d 个（%s）", failed, lastErr)
	}
	core.OK(c, gin.H{"deleted": deleted, "failed": failed, "message": msg})
}

func syncIPBlocklist(c *gin.Context) {
	rows := []IPBlockEntry{}
	dbh.Find(&rows)
	applied, failed := 0, 0
	for i := range rows {
		entry := &rows[i]
		if entry.Backend != blockBackendNft && entry.Backend != blockBackendIPTables {
			continue
		}
		if err := applyBlockOnBackend(entry, entry.Backend); err != nil {
			failed++
		} else {
			applied++
		}
	}
	core.OK(c, gin.H{"applied": applied, "failed": failed, "message": fmt.Sprintf("已同步 %d 条原生封禁规则到当前防火墙", applied)})
}
