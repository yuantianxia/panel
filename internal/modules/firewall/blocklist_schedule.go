package firewall

import (
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/core"
)

// activeBlockScope 仅匹配当前应处于生效状态的条目：已到开始时间且未到期。
// 待生效（start_at 未来）与已过期待清理条目都不会下发到 nftables / ufw / Nginx。
func activeBlockScope(q *gorm.DB, now time.Time) *gorm.DB {
	return q.Where("(start_at IS NULL OR start_at <= ?) AND (expires_at IS NULL OR expires_at > ?)", now, now)
}

func blockEntryPending(e *IPBlockEntry, now time.Time) bool {
	if e.StartAt != nil && now.Before(*e.StartAt) {
		return true
	}
	return e.Backend == ""
}

// formatIPWithPrefix 将单个 IP 按指定前缀长度转为封禁目标：
// 前缀等于地址全宽（IPv4 /32、IPv6 /128）时返回裸 IP（单个地址），否则返回规范 CIDR 网段。
func formatIPWithPrefix(ipStr string, prefix int) string {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil || prefix <= 0 {
		return strings.TrimSpace(ipStr)
	}
	full := 128
	if ip.To4() != nil {
		full = 32
		ip = ip.To4()
	}
	if prefix > full || prefix == full {
		return ip.String()
	}
	mask := net.CIDRMask(prefix, full)
	return (&net.IPNet{IP: ip.Mask(mask), Mask: mask}).String()
}

// applyFamilyPrefix 对入参中的裸 IP 按地址族套用所选网段粒度；已显式带 / 的 CIDR 保持原样。
func applyFamilyPrefix(raw string, v4Prefix, v6Prefix int) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, "/") {
		return raw
	}
	ip := net.ParseIP(raw)
	if ip == nil {
		return raw
	}
	if ip.To4() != nil {
		return formatIPWithPrefix(raw, v4Prefix)
	}
	return formatIPWithPrefix(raw, v6Prefix)
}

func parseBlockTime(raw string) (*time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		var (
			t   time.Time
			err error
		)
		if layout == time.RFC3339 {
			t, err = time.Parse(layout, s)
		} else {
			t, err = time.ParseInLocation(layout, s, time.Local)
		}
		if err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("无效的时间格式 %q（请使用 YYYY-MM-DD HH:MM 或 RFC3339）", raw)
}

type blockCreateRequest struct {
	Address         string   `json:"address"`
	Addresses       []string `json:"addresses"`
	Remark          string   `json:"remark"`
	StartAt         string   `json:"start_at"`
	ExpiresAt       string   `json:"expires_at"`
	DurationMinutes int      `json:"duration_minutes"`
	IPv4Prefix      int      `json:"ipv4_prefix"`
	IPv6Prefix      int      `json:"ipv6_prefix"`
}

type blockCreateOptions struct {
	Targets      []string
	ClientIP     string
	Remark       string
	Remarks      map[string]string // 按规范化后的目标地址指定备注（可选，优先于 Remark）
	Source       string            // manual（默认）| log_auto
	StartAt      *time.Time
	ExpiresAt    *time.Time
	DurationMinutes int
	IPv4Prefix   int
	IPv6Prefix   int
	SkipExisting bool // 自动封禁策略只新增，不改写已有条目的期限或备注
}

type blockCreateResult struct {
	Created   int
	Scheduled int
	Updated   int
	Skipped   int
	Errors    []string
	Addresses []string
	L7        NginxBlockStatus
	L7Error   string
}

func (r blockCreateResult) FailedAll() bool {
	return r.Created == 0 && r.Updated == 0 && len(r.Errors) > 0
}

func (r blockCreateResult) response() gin.H {
	var failures []string
	if r.Errors != nil {
		failures = r.Errors
	} else {
		failures = []string{}
	}
	resp := gin.H{
		"created":   r.Created,
		"scheduled": r.Scheduled,
		"updated":   r.Updated,
		"skipped":   r.Skipped,
		"failed":    len(failures),
		"errors":    failures,
		"message":   r.message(),
		"nginx_l7":  r.L7,
	}
	if len(r.Addresses) > 0 {
		resp["addresses"] = r.Addresses
	}
	if r.L7Error != "" {
		resp["l7_error"] = r.L7Error
	}
	return resp
}

func (r blockCreateResult) message() string {
	msg := fmt.Sprintf("已拉黑 %d 个 IP / 网段", r.Created)
	if r.Scheduled > 0 {
		msg += fmt.Sprintf("（含 %d 个定时生效）", r.Scheduled)
	}
	if r.Updated > 0 {
		msg += fmt.Sprintf("，%d 个已更新定时/期限", r.Updated)
	}
	if r.Skipped > 0 {
		msg += fmt.Sprintf("，%d 个已在黑名单中", r.Skipped)
	}
	if len(r.Errors) > 0 {
		msg += fmt.Sprintf("，失败 %d 个（%s）", len(r.Errors), strings.Join(r.Errors, "；"))
	}
	if r.L7.Supported && r.L7.Active {
		msg += fmt.Sprintf("；已同步 Nginx 应用层拦截（%d 条）", r.L7.Entries)
	}
	if r.L7Error != "" {
		msg += "；警告：Nginx 应用层拦截同步异常（" + r.L7Error + "），三层防火墙封禁已生效"
	}
	return msg
}

func (r blockCreateResult) withNginx() blockCreateResult {
	r.L7 = syncNginxBlocklist()
	r.L7Error = r.L7.Error
	return r
}

func blockTimeInput(raw *string, emptyLabel string) (string, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return "", nil
	}
	t, err := parseBlockTime(*raw)
	if err != nil || t == nil {
		return "", fmt.Errorf("%s时间格式无效", emptyLabel)
	}
	return t.Format(time.RFC3339), nil
}

func applyBlockWithCandidates(entry *IPBlockEntry) (string, error) {
	candidates := blockBackendCandidates(entry.Family)
	if len(candidates) == 0 {
		return "", fmt.Errorf("未找到可用的防火墙后端（ufw/firewalld/nftables/iptables）")
	}
	var lastErr error
	for _, b := range candidates {
		if err := applyBlockOnBackend(entry, b); err != nil {
			lastErr = err
			continue
		}
		return b, nil
	}
	return "", lastErr
}

// createBlocks 统一封禁入口（手动拉黑、定时计划、日志自动封禁共用），复用防自锁校验、
// 原生 nftables/iptables 优先下发与 Nginx L7 同步语义。返回结果后再同步 Nginx，避免锁嵌套。
func createBlocks(opts blockCreateOptions) blockCreateResult {
	res := blockCreateResult{}
	if dbh == nil {
		res.Errors = append(res.Errors, "数据库未初始化")
		return res
	}
	if len(opts.Targets) == 0 {
		res.Errors = append(res.Errors, "请填写要拉黑的 IPv4 / IPv6 地址或网段")
		return res
	}
	if len(opts.Targets) > 100 {
		res.Errors = append(res.Errors, "单次最多封禁 100 个地址或网段")
		return res
	}
	now := time.Now()
	startAt := opts.StartAt
	if startAt != nil && !startAt.After(now) {
		startAt = nil // 已到开始时间按立即生效处理，保持数据整洁
	}
	expiresAt := opts.ExpiresAt
	if expiresAt == nil && opts.DurationMinutes > 0 {
		base := now
		if startAt != nil {
			base = *startAt
		}
		t := base.Add(time.Duration(opts.DurationMinutes) * time.Minute)
		expiresAt = &t
	}
	if expiresAt != nil && !expiresAt.After(now) {
		res.Errors = append(res.Errors, "自动解封时间必须晚于当前时间")
		return res
	}
	if startAt != nil && expiresAt != nil && !expiresAt.After(*startAt) {
		res.Errors = append(res.Errors, "自动解封时间必须晚于定时生效时间")
		return res
	}

	type target struct{ address, family string }
	targets := make([]target, 0, len(opts.Targets))
	seen := map[string]bool{}
	for _, raw := range opts.Targets {
		scoped := applyFamilyPrefix(raw, opts.IPv4Prefix, opts.IPv6Prefix)
		address, family, err := validateBlockTarget(scoped, opts.ClientIP)
		if err != nil {
			res.Errors = append(res.Errors, err.Error())
			return res // 整批预检失败，不下发任何规则
		}
		if !seen[address] {
			seen[address] = true
			targets = append(targets, target{address, family})
		}
	}
	remark := strings.TrimSpace(opts.Remark)
	if len([]rune(remark)) > 128 {
		remark = string([]rune(remark)[:128])
	}
	source := opts.Source
	if source == "" {
		source = blockSourceLabelManual
	}
	if startAt != nil && source == blockSourceLabelManual {
		source = blockSourceLabelSchedule
	}

	blocklistSyncMu.Lock()
	defer blocklistSyncMu.Unlock()

	addrList := make([]string, 0, len(targets))
	for _, t := range targets {
		addrList = append(addrList, t.address)
	}
	existingRows := []IPBlockEntry{}
	dbh.Where("address IN ?", addrList).Find(&existingRows)
	existingMap := map[string]IPBlockEntry{}
	for _, row := range existingRows {
		existingMap[row.Address] = row
	}

	for _, t := range targets {
		res.Addresses = append(res.Addresses, t.address)
		if old, ok := existingMap[t.address]; ok {
			if opts.SkipExisting {
				res.Skipped++
				if old.Backend != "" {
					_ = applyBlockOnBackend(&old, old.Backend)
				}
				continue
			}
			oldPending := old.Backend == ""
			newPending := startAt != nil && startAt.After(now)
			switch {
			case oldPending && newPending:
				// 待生效计划改期
				old.StartAt = startAt
				if expiresAt != nil {
					old.ExpiresAt = expiresAt
				}
				if remark != "" {
					old.Remark = remark
				}
				if err := dbh.Save(&old).Error; err != nil {
					res.Errors = append(res.Errors, fmt.Sprintf("%s：更新计划失败 %v", old.Address, err))
					continue
				}
				res.Updated++
			case oldPending && !newPending:
				// 立即生效请求激活已有待生效条目
				b, err := applyBlockWithCandidates(&old)
				if err != nil {
					res.Errors = append(res.Errors, fmt.Sprintf("%s：%v", old.Address, err))
					continue
				}
				old.Backend = b
				old.StartAt = nil
				if expiresAt != nil {
					old.ExpiresAt = expiresAt
				} else if old.ExpiresAt != nil && !old.ExpiresAt.After(now) {
					old.ExpiresAt = nil
				}
				if remark != "" {
					old.Remark = remark
				}
				if err := dbh.Save(&old).Error; err != nil {
					_ = removeBlockFromBackend(&old)
					res.Errors = append(res.Errors, fmt.Sprintf("%s：保存失败 %v", old.Address, err))
					continue
				}
				res.Created++
				res.Updated++
			case !oldPending && newPending:
				// 已生效条目改为未来定时生效：先从三层与七层撤下，到期由调度器下发
				if err := removeBlockFromBackend(&old); err != nil {
					res.Errors = append(res.Errors, fmt.Sprintf("%s：撤回当前封禁失败 %v", old.Address, err))
					continue
				}
				legacy := []IPBlockEntry{}
				for _, b := range []string{blockBackendUfw, blockBackendFirewalld} {
					if old.Backend != b {
						legacy = append(legacy, IPBlockEntry{Address: old.Address, Family: old.Family, Backend: b})
					}
				}
				cleanupLegacyBlockRules(legacy)
				old.Backend = ""
				old.StartAt = startAt
				if expiresAt != nil {
					old.ExpiresAt = expiresAt
				}
				if remark != "" {
					old.Remark = remark
				}
				if old.Source == blockSourceLabelManual {
					old.Source = blockSourceLabelSchedule
				}
				if err := dbh.Save(&old).Error; err != nil {
					res.Errors = append(res.Errors, fmt.Sprintf("%s：更新计划失败 %v", old.Address, err))
					continue
				}
				res.Updated++
			default:
				// 已生效且立即生效：幂等重放规则；显式给出期限时更新自动解封时间
				_ = applyBlockOnBackend(&old, old.Backend)
				changed := false
				if expiresAt != nil || opts.ExpiresAt != nil {
					old.ExpiresAt = expiresAt
					changed = true
				}
				if remark != "" {
					old.Remark = remark
					changed = true
				}
				if changed {
					if err := dbh.Save(&old).Error; err != nil {
						res.Errors = append(res.Errors, fmt.Sprintf("%s：更新失败 %v", old.Address, err))
						continue
					}
					res.Updated++
				} else {
					res.Skipped++
				}
			}
			continue
		}

		pending := startAt != nil && startAt.After(now)
		entryRemark := remark
		if custom, ok := opts.Remarks[t.address]; ok && custom != "" {
			entryRemark = custom
			if len([]rune(entryRemark)) > 128 {
				entryRemark = string([]rune(entryRemark)[:128])
			}
		}
		entry := IPBlockEntry{
			Address:   t.address,
			Family:    t.family,
			Remark:    entryRemark,
			Source:    source,
			StartAt:   startAt,
			ExpiresAt: expiresAt,
		}
		if !pending {
			b, err := applyBlockWithCandidates(&entry)
			if err != nil {
				res.Errors = append(res.Errors, fmt.Sprintf("%s：%v", t.address, err))
				continue
			}
			entry.Backend = b
			entry.StartAt = nil
		}
		if err := dbh.Create(&entry).Error; err != nil {
			if entry.Backend != "" {
				_ = removeBlockFromBackend(&entry)
			}
			res.Errors = append(res.Errors, fmt.Sprintf("%s：保存失败 %v", t.address, err))
			continue
		}
		res.Created++
		if pending {
			res.Scheduled++
		}
	}
	return res
}

const (
	blockSourceLabelManual   = "manual"
	blockSourceLabelSchedule = "schedule"
	blockSourceLabelLogAuto  = "log_auto"
)

func updateIPBlockSchedule(c *gin.Context) {
	var req struct {
		StartAt         string `json:"start_at"`
		ExpiresAt       string `json:"expires_at"`
		DurationMinutes int    `json:"duration_minutes"`
		Remark          string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	startAt, err := parseBlockTime(req.StartAt)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	expiresAt, err := parseBlockTime(req.ExpiresAt)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	now := time.Now()
	if startAt != nil && !startAt.After(now) {
		startAt = nil
	}
	if expiresAt == nil && req.DurationMinutes > 0 {
		base := now
		if startAt != nil {
			base = *startAt
		}
		t := base.Add(time.Duration(req.DurationMinutes) * time.Minute)
		expiresAt = &t
	}
	if expiresAt != nil && !expiresAt.After(now) {
		core.Err(c, 400, "自动解封时间必须晚于当前时间")
		return
	}
	if startAt != nil && expiresAt != nil && !expiresAt.After(*startAt) {
		core.Err(c, 400, "自动解封时间必须晚于定时生效时间")
		return
	}

	blocklistSyncMu.Lock()
	var row IPBlockEntry
	if err := dbh.First(&row, c.Param("id")).Error; err != nil {
		blocklistSyncMu.Unlock()
		core.Err(c, 404, "封禁记录不存在")
		return
	}
	pending := startAt != nil && startAt.After(now)
	if pending && row.Backend != "" {
		if err := removeBlockFromBackend(&row); err != nil {
			blocklistSyncMu.Unlock()
			core.Err(c, 500, "撤回当前封禁失败: "+err.Error())
			return
		}
		row.Backend = ""
	}
	if !pending && row.Backend == "" {
		b, aerr := applyBlockWithCandidates(&row)
		if aerr != nil {
			blocklistSyncMu.Unlock()
			core.Err(c, 500, "立即生效封禁失败: "+aerr.Error())
			return
		}
		row.Backend = b
	}
	row.StartAt = startAt
	row.ExpiresAt = expiresAt
	if req.Remark != "" {
		row.Remark = strings.TrimSpace(req.Remark)
	}
	if pending && row.Source == blockSourceLabelManual {
		row.Source = blockSourceLabelSchedule
	}
	if err := dbh.Save(&row).Error; err != nil {
		blocklistSyncMu.Unlock()
		core.Err(c, 500, "保存失败: "+err.Error())
		return
	}
	blocklistSyncMu.Unlock()

	l7 := syncNginxBlocklist()
	msg := "封禁计划已更新"
	if pending {
		msg = "已保存定时封禁计划，将在 " + startAt.Format("2006-01-02 15:04:05") + " 自动生效"
	}
	core.OK(c, gin.H{"updated": true, "item": row, "message": msg, "nginx_l7": l7, "l7_error": l7.Error})
}

// reconcileBlockScheduleLocked 处理到期解封与到点激活。调用方须持有 blocklistSyncMu。
func reconcileBlockScheduleLocked(now time.Time) (activated, expired int, changed bool) {
	if dbh == nil {
		return 0, 0, false
	}
	expiredRows := []IPBlockEntry{}
	dbh.Where("expires_at IS NOT NULL AND expires_at <= ?", now).Find(&expiredRows)
	legacyClean := []IPBlockEntry{}
	for i := range expiredRows {
		row := &expiredRows[i]
		if row.Backend != "" {
			if err := removeBlockFromBackend(row); err != nil {
				slog.Warn("黑名单到期解封失败，将在下次调度重试", "address", row.Address, "err", err)
				continue
			}
			for _, b := range []string{blockBackendUfw, blockBackendFirewalld} {
				if row.Backend != b {
					legacyClean = append(legacyClean, IPBlockEntry{Address: row.Address, Family: row.Family, Backend: b})
				}
			}
		}
		if err := dbh.Delete(row).Error; err == nil {
			expired++
			changed = true
		}
	}
	if len(legacyClean) > 0 {
		cleanupLegacyBlockRules(legacyClean)
	}

	dueRows := []IPBlockEntry{}
	dbh.Where("(backend = '' OR backend IS NULL) AND (start_at IS NULL OR start_at <= ?) AND (expires_at IS NULL OR expires_at > ?)", now, now).Find(&dueRows)
	for i := range dueRows {
		row := &dueRows[i]
		b, err := applyBlockWithCandidates(row)
		if err != nil {
			slog.Warn("黑名单定时生效下发失败，将在下次调度重试", "address", row.Address, "err", err)
			continue
		}
		if err := dbh.Model(row).Updates(map[string]interface{}{"backend": b, "start_at": nil}).Error; err == nil {
			activated++
			changed = true
		}
	}
	return activated, expired, changed
}

func processBlockScheduleTick() (activated, expired int) {
	if dbh == nil {
		return 0, 0
	}
	blocklistSyncMu.Lock()
	activated, expired, changed := reconcileBlockScheduleLocked(time.Now())
	blocklistSyncMu.Unlock()
	if changed {
		l7 := syncNginxBlocklist()
		slog.Info("黑名单定时调度执行完成", "activated", activated, "expired", expired, "nginx_l7", l7.Active, "nginx_entries", l7.Entries)
	}
	return activated, expired
}

var blockSchedulerOnce sync.Once

// startBlocklistScheduler 启动 IP 黑名单专属调度循环（不依赖计划任务模块）：
// 每 15 秒处理定时生效与到期解封，每分钟执行一次访问日志自动封禁策略评估。
func startBlocklistScheduler() {
	blockSchedulerOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(15 * time.Second)
			defer ticker.Stop()
			lastAuto := time.Time{}
			for range ticker.C {
				if dbh == nil {
					continue
				}
				processBlockScheduleTick()
				if time.Since(lastAuto) >= time.Minute {
					lastAuto = time.Now()
					if cfg := loadBlockAutoBanConfig(); cfg.Enabled {
						runBlockAutoBan(cfg, false)
					}
				}
			}
		}()
	})
}
