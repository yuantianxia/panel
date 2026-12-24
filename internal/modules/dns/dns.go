// Package dns 域名解析管理：多云服务商解析账户托管、解析记录 CRUD、
// 网站创建后自动解析（A 记录指向服务器公网 IP）。
// 凭据 AES-GCM 加密落库；各服务商走官方 Go SDK。
package dns

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/config"
	"cnb.cool/hanyuxin/panel/internal/core"
)

// DnsAccount 解析账户（云服务商 API 凭据，加密存储）。
type DnsAccount struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:128" json:"name"`    // 备注名
	Provider  string    `gorm:"size:32" json:"provider"` // 服务商 ID，见 PROVIDERS
	Fields    string    `gorm:"size:8192" json:"-"`      // 凭据 JSON 密文（AES-GCM hex）
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (DnsAccount) TableName() string { return "dns_accounts" }

// ResolveLog 解析操作留痕（自动解析 / 手动操作共用）。
type ResolveLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	Site       string    `gorm:"size:64" json:"site"`         // 来源站点（手动为空）
	Domain     string    `gorm:"size:256" json:"domain"`      // 完整域名（如 www.example.com）
	Provider   string    `gorm:"size:32" json:"provider"`     // 服务商
	RecordType string    `gorm:"size:16" json:"record_type"`  // A/AAAA/CNAME/TXT/MX/SRV/CAA...
	Value      string    `gorm:"size:256" json:"value"`       // 记录值
	Action     string    `gorm:"size:16;index" json:"action"` // create | update | skip | delete | set_ttl
	Status     string    `gorm:"size:16;index" json:"status"` // success | failed | skipped
	Message    string    `gorm:"size:512" json:"message"`     // 失败原因或说明
	CreatedAt  time.Time `gorm:"index" json:"created_at"`
}

func (ResolveLog) TableName() string { return "dns_resolve_logs" }

// AccountView 账户列表视图：凭据不回传，只给 has_xxx 标记。
type AccountView struct {
	ID        uint      `json:"id"`
	Name      string    `json:"name"`
	Provider  string    `json:"provider"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ---- AES-GCM 加密（模式与终端主机凭据一致：server.secret 优先，缺省落 dataDir/.dns.key） ----

var cryptKey []byte

func initCrypt(cfg *config.Config) {
	if cfg.Server.Secret != "" {
		if k, err := hex.DecodeString(cfg.Server.Secret); err == nil && len(k) >= 32 {
			cryptKey = k[:32]
			return
		}
	}
	keyPath := cfg.DataDir + "/.dns.key"
	if b, err := os.ReadFile(keyPath); err == nil && len(b) >= 32 {
		cryptKey = b[:32]
		return
	}
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	_ = os.WriteFile(keyPath, k, 0o600)
	cryptKey = k
	slog.Info("已生成 DNS 凭据加密密钥", "path", keyPath)
}

func encryptJSON(fields map[string]string) string {
	raw, _ := json.Marshal(fields)
	if len(cryptKey) == 0 {
		return ""
	}
	block, _ := aes.NewCipher(cryptKey)
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ""
	}
	nonce := make([]byte, gcm.NonceSize())
	_, _ = io.ReadFull(rand.Reader, nonce)
	return hex.EncodeToString(gcm.Seal(nonce, nonce, raw, nil))
}

func (m *Module) accountFields(a *DnsAccount) map[string]string {
	if a == nil || a.Fields == "" || len(cryptKey) == 0 {
		return map[string]string{}
	}
	b, err := hex.DecodeString(a.Fields)
	if err != nil || len(b) < 12 {
		return map[string]string{}
	}
	block, _ := aes.NewCipher(cryptKey)
	gcm, _ := cipher.NewGCM(block)
	ns := gcm.NonceSize()
	plain, err := gcm.Open(nil, b[:ns], b[ns:], nil)
	if err != nil {
		return map[string]string{}
	}
	var out map[string]string
	if json.Unmarshal(plain, &out) != nil {
		return map[string]string{}
	}
	return out
}

// ---- Module ----

type Module struct {
	db      *gorm.DB
	dataDir string
	// testProvider/testIP 测试注入替身（ResolveForSiteSync 全链路内存服务商
	// 测试；生产恒为零值，providerFor/取 IP 路径短路）。
	testProvider Provider
	testIP       string
}

func New(db *gorm.DB, dataDir string) *Module {
	return &Module{db: db, dataDir: dataDir}
}

func (m *Module) Register(api gin.IRouter) {
	g := api.Group("/dns")
	g.GET("/providers", providersMeta)
	g.GET("/accounts", m.listAccounts)
	g.POST("/accounts", m.createAccount)
	g.PUT("/accounts/:id", m.updateAccount)
	g.DELETE("/accounts/:id", m.removeAccount)
	g.POST("/accounts/test", m.testAccountPrecheck)
	g.POST("/accounts/:id/test", m.testAccount)
	g.GET("/accounts/:id/zones", m.listZones)
	g.GET("/accounts/:id/records", m.listRecords)
	g.POST("/accounts/:id/records", m.createRecord)
	g.POST("/accounts/:id/records/import", m.importRecords)
	g.POST("/accounts/:id/records/batch", m.batchRecords)
	g.PUT("/accounts/:id/records/:rid", m.updateRecord)
	g.DELETE("/accounts/:id/records/:rid", m.deleteRecord)
	g.POST("/resolve", m.manualResolve)
	g.POST("/resolve-site", m.resolveSite)
	g.GET("/logs", m.logs)
	g.GET("/logs/page", m.logsPage)
	g.GET("/logs/stats", m.logsStats)
	g.DELETE("/logs", m.clearLogs)
}

func (m *Module) Start() error {
	if err := m.db.AutoMigrate(&DnsAccount{}, &ResolveLog{}); err != nil {
		return err
	}
	return nil
}

// InitCrypt 由主程序在模块组装时调用（需 config）。
func (m *Module) InitCrypt(cfg *config.Config) { initCrypt(cfg) }

// providersMeta 前端动态表单数据（服务商列表 + 凭据字段 spec + 各家支持的记录类型）。
func providersMeta(c *gin.Context) {
	specs := make([]providerSpec, 0, len(PROVIDERS))
	for _, p := range PROVIDERS {
		p.Build = nil // 函数不可序列化
		p.Types = PROVIDER_TYPES[p.ID]
		specs = append(specs, p)
	}
	core.OK(c, specs)
}

// providerFor 按账户构造或复用服务商客户端。
func (m *Module) providerFor(a *DnsAccount) (Provider, error) {
	if m.testProvider != nil {
		return m.testProvider, nil // 测试替身短路（内存服务商）
	}
	return m.providerCached(a)
}

func (m *Module) buildProvider(a *DnsAccount) (Provider, error) {
	spec := FindProvider(a.Provider)
	if spec == nil {
		return nil, fmt.Errorf("不支持的 DNS 服务商: %s", a.Provider)
	}
	if !spec.Supported {
		return nil, fmt.Errorf("%s %s", spec.Name, spec.Doc)
	}
	fields := m.accountFields(a)
	if err := validateFields(spec, fields); err != nil {
		return nil, err
	}
	return spec.Build(fields)
}

func validateFields(spec *providerSpec, fields map[string]string) error {
	var missing []string
	for _, f := range spec.Fields {
		if f.Required && strings.TrimSpace(fields[f.Key]) == "" {
			missing = append(missing, f.Label)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s 缺少凭据: %s", spec.Name, strings.Join(missing, "、"))
	}
	return nil
}

func (m *Module) loadAccount(id int) (*DnsAccount, error) {
	var a DnsAccount
	if err := m.db.First(&a, id).Error; err != nil {
		return nil, fmt.Errorf("账户不存在")
	}
	return &a, nil
}

// AccountCredentials 解密返回 DNS 账户凭据（证书 DNS-01 自动签发等跨模块用途；
// 调用方自行映射到目标服务商，凭据不得落盘或回传前端）。
func (m *Module) AccountCredentials(accountID uint) (provider string, fields map[string]string, err error) {
	a, err := m.loadAccount(int(accountID))
	if err != nil {
		return "", nil, err
	}
	if spec := FindProvider(a.Provider); spec == nil || !spec.Supported {
		return "", nil, fmt.Errorf("不支持的 DNS 服务商: %s", a.Provider)
	}
	return a.Provider, m.accountFields(a), nil
}

// CreateRecordOnAccount 在指定解析账户上创建记录（付费证书 DNS 验证一键写入等模块间复用）。
func (m *Module) CreateRecordOnAccount(accountID uint, zone, sub, rtype, value string, ttl int) (string, error) {
	a, err := m.loadAccount(int(accountID))
	if err != nil {
		return "", err
	}
	p, err := m.providerFor(a)
	if err != nil {
		return "", err
	}
	return m.createOn(p, a, zone, sub, rtype, value, ttl)
}

// FindZoneAccount 自动匹配能管理 domain 的托管解析账户（zone 与 domain 相等或为其后缀），
// 返回 (账户ID, zone)。付费证书 DNS 验证未指定账户时自动选择。
func (m *Module) FindZoneAccount(domain string) (uint, string, error) {
	var accounts []DnsAccount
	m.db.Order("id ASC").Find(&accounts)
	var errs []string
	for i := range accounts {
		a := &accounts[i]
		p, err := m.providerFor(a)
		if err != nil {
			errs = append(errs, a.Name+": "+err.Error())
			continue
		}
		zones, _, err := m.zonesCached(a, p, false)
		if err != nil {
			errs = append(errs, a.Name+": "+err.Error())
			continue
		}
		d := cleanName(domain)
		for _, z := range zones {
			zn := cleanName(z.Name)
			if d == zn || strings.HasSuffix(d, "."+zn) {
				return a.ID, zn, nil
			}
		}
	}
	if len(errs) > 0 {
		return 0, "", fmt.Errorf("匹配解析账户失败: %s", strings.Join(errs, "；"))
	}
	return 0, "", fmt.Errorf("没有托管账户能解析 %s（请先在「域名解析」添加对应服务商账户）", domain)
}

// ---- 账户 CRUD ----

func (m *Module) listAccounts(c *gin.Context) {
	var list []DnsAccount
	m.db.Order("id ASC").Find(&list)
	views := make([]AccountView, 0, len(list))
	for i := range list {
		views = append(views, AccountView{
			ID: list[i].ID, Name: list[i].Name, Provider: list[i].Provider,
			CreatedAt: list[i].CreatedAt, UpdatedAt: list[i].UpdatedAt,
		})
	}
	core.OK(c, views)
}

func validName(s string) bool {
	s = strings.TrimSpace(s)
	return s != "" && len(s) <= 128
}

func (m *Module) createAccount(c *gin.Context) {
	var req struct {
		Name     string            `binding:"required"`
		Provider string            `binding:"required"`
		Fields   map[string]string `json:"fields"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if !validName(req.Name) {
		core.Err(c, 400, "名称不能为空")
		return
	}
	spec := FindProvider(req.Provider)
	if spec == nil {
		core.Err(c, 400, "不支持的 DNS 服务商: "+req.Provider)
		return
	}
	if !spec.Supported {
		core.Err(c, 400, spec.Name+" "+spec.Doc)
		return
	}
	var missing []string
	for _, f := range spec.Fields {
		if f.Required && strings.TrimSpace(req.Fields[f.Key]) == "" {
			missing = append(missing, f.Label)
		}
	}
	if len(missing) > 0 {
		core.Err(c, 400, spec.Name+" 需填写: "+strings.Join(missing, "、"))
		return
	}
	a := DnsAccount{Name: strings.TrimSpace(req.Name), Provider: req.Provider, Fields: encryptJSON(req.Fields)}
	if err := m.db.Create(&a).Error; err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	m.invalidateAccount(a.ID)
	core.OK(c, a)
}

// mergeFields 用非空新字段覆盖旧字段；全空时不改动原凭据。
func (m *Module) mergeFields(a *DnsAccount, patch map[string]string) (map[string]string, bool) {
	merged := m.accountFields(a)
	changed := false
	for k, v := range patch {
		if strings.TrimSpace(v) != "" {
			merged[k] = strings.TrimSpace(v)
			changed = true
		}
	}
	return merged, changed
}

func (m *Module) updateAccount(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	var req struct {
		Name   *string           `json:"name"`
		Fields map[string]string `json:"fields"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if req.Name != nil {
		if !validName(*req.Name) {
			core.Err(c, 400, "名称不能为空")
			return
		}
		a.Name = strings.TrimSpace(*req.Name)
	}
	merged, changed := m.mergeFields(a, req.Fields)
	if changed {
		spec := FindProvider(a.Provider)
		if spec == nil || !spec.Supported {
			core.Err(c, 400, "不支持的 DNS 服务商: "+a.Provider)
			return
		}
		if err := validateFields(spec, merged); err != nil {
			core.Err(c, 400, spec.Name+" 需填写完整必填凭据: "+err.Error())
			return
		}
		a.Fields = encryptJSON(merged)
	}
	if err := m.db.Save(a).Error; err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	m.invalidateAccount(a.ID)
	core.OK(c, nil)
}

func (m *Module) removeAccount(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	m.db.Delete(a)
	m.invalidateAccount(a.ID)
	core.OK(c, nil)
}

func zoneNames(zones []Zone) []string {
	names := make([]string, 0, len(zones))
	for _, z := range zones {
		names = append(names, z.Name)
	}
	return names
}

// testAccount 连通性测试：强制回源 ListZones 并预热 zones 缓存。
func (m *Module) testAccount(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	p, err := m.providerFor(a)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	zones, err := p.ListZones()
	if err != nil {
		core.Err(c, 400, "连接失败: "+err.Error())
		return
	}
	m.storeZones(a, zones)
	core.OK(c, gin.H{"zones": zoneNames(zones), "count": len(zones)})
}

// testAccountPrecheck 预保存连通性测试：纯验证，不读写 zones 缓存。
func (m *Module) testAccountPrecheck(c *gin.Context) {
	var req struct {
		Provider string            `json:"provider"`
		ID       uint              `json:"id"`
		Fields   map[string]string `json:"fields"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	fields := map[string]string{}
	providerID := strings.TrimSpace(req.Provider)
	if req.ID > 0 {
		a, err := m.loadAccount(int(req.ID))
		if err != nil {
			core.Err(c, 404, err.Error())
			return
		}
		providerID = a.Provider
		merged, _ := m.mergeFields(a, req.Fields)
		fields = merged
	} else {
		for k, v := range req.Fields {
			if strings.TrimSpace(v) != "" {
				fields[k] = strings.TrimSpace(v)
			}
		}
	}
	spec := FindProvider(providerID)
	if spec == nil {
		core.Err(c, 400, "不支持的 DNS 服务商: "+providerID)
		return
	}
	if !spec.Supported {
		core.Err(c, 400, spec.Name+" "+spec.Doc)
		return
	}
	if err := validateFields(spec, fields); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	var p Provider
	if m.testProvider != nil {
		p = m.testProvider
	} else {
		built, buildErr := spec.Build(fields)
		if buildErr != nil {
			core.Err(c, 400, "构造服务商客户端失败: "+buildErr.Error())
			return
		}
		p = built
	}
	zones, err := p.ListZones()
	if err != nil {
		core.Err(c, 400, "连接失败: "+err.Error())
		return
	}
	core.OK(c, gin.H{"zones": zoneNames(zones), "count": len(zones)})
}

// ---- Zone / Record ----

func refreshQuery(c *gin.Context) bool {
	v := c.Query("refresh")
	return v == "1" || strings.EqualFold(v, "true")
}

func (m *Module) listZones(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	p, err := m.providerFor(a)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	zones, hit, err := m.zonesCached(a, p, refreshQuery(c))
	if err != nil {
		core.Err(c, 500, "获取域名列表失败: "+err.Error())
		return
	}
	cacheHeader(c, hit)
	core.OK(c, nonNilZones(zones))
}

func (m *Module) listRecords(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	zone := c.Query("zone")
	if zone == "" {
		core.Err(c, 400, "缺少 zone 参数")
		return
	}
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	p, err := m.providerFor(a)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	recs, hit, err := m.recordsCached(a, p, zone, refreshQuery(c))
	if err != nil {
		core.Err(c, 500, "获取解析记录失败: "+err.Error())
		return
	}
	cacheHeader(c, hit)
	core.OK(c, nonNilRecords(recs))
}

type recordReq struct {
	Zone     string `binding:"required"`
	Sub      string `json:"sub"`
	Type     string `binding:"required"`
	Value    string `binding:"required"`
	TTL      int    `json:"ttl"`
	Priority int    `json:"priority"` // MX 优先级 / SRV 优先级（分离输入）
	Weight   int    `json:"weight"`   // SRV 权重
	Port     int    `json:"port"`     // SRV 端口
}

func (r *recordReq) norm() {
	r.Zone = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.Zone), "."))
	r.Sub = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(r.Sub, ".")))
	r.Type = canonicalType(r.Type)
	r.Value = strings.TrimSpace(r.Value)
	if r.Sub == "@" {
		r.Sub = ""
	}
	if r.TTL <= 0 || r.TTL > 86400*7 {
		r.TTL = 600
	}
	if r.Type == "MX" && r.Priority <= 0 {
		r.Priority = 10 // MX 优先级缺省 10
	}
}

// compose 组装规范记录值（MX/SRV 优先级等分离输入并入值字符串）并校验。
func (r *recordReq) compose() (string, error) {
	return normalizeValue(r.Type, r.Value, r.Priority, r.Weight, r.Port)
}

// checkType 校验服务商是否支持该规范记录类型（未知服务商如测试替身跳过）。
func (m *Module) checkType(a *DnsAccount, rtype string) error {
	if spec := FindProvider(a.Provider); spec != nil && !supportedType(a.Provider, rtype) {
		return fmt.Errorf("%s 不支持 %s 记录", spec.Name, TYPE_META[rtype].Label)
	}
	return nil
}

func (m *Module) createRecord(c *gin.Context) {
	var req recordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	req.norm()
	id, _ := strconv.Atoi(c.Param("id"))
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	if err := m.checkType(a, req.Type); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	value, err := req.compose()
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	p, err := m.providerFor(a)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	recID, err := m.createOn(p, a, req.Zone, req.Sub, req.Type, value, req.TTL)
	if err != nil {
		m.log(a.Provider, "", fullName(req.Sub, req.Zone), req.Type, value, "create", "failed", err.Error())
		core.Err(c, 500, "创建记录失败: "+err.Error())
		return
	}
	m.log(a.Provider, "", fullName(req.Sub, req.Zone), req.Type, value, "create", "success", "")
	core.OK(c, Record{ID: recID, Name: fullName(req.Sub, req.Zone), Type: req.Type, Value: value, TTL: req.TTL})
}

func (m *Module) updateRecord(c *gin.Context) {
	var req recordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	req.norm()
	id, _ := strconv.Atoi(c.Param("id"))
	rid := c.Param("rid")
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	if err := m.checkType(a, req.Type); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	value, err := req.compose()
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	p, err := m.providerFor(a)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	if err := m.updateOn(p, a, req.Zone, rid, req.Sub, req.Type, value, req.TTL); err != nil {
		m.log(a.Provider, "", fullName(req.Sub, req.Zone), req.Type, value, "update", "failed", err.Error())
		core.Err(c, 500, "更新记录失败: "+err.Error())
		return
	}
	m.log(a.Provider, "", fullName(req.Sub, req.Zone), req.Type, value, "update", "success", "")
	core.OK(c, Record{ID: rid, Name: fullName(req.Sub, req.Zone), Type: req.Type, Value: value, TTL: req.TTL})
}

func (m *Module) deleteRecord(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	rid := c.Param("rid")
	zone := c.Query("zone")
	if zone == "" {
		core.Err(c, 400, "缺少 zone 参数")
		return
	}
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	p, err := m.providerFor(a)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	if err := m.deleteOn(p, a, zone, rid); err != nil {
		core.Err(c, 500, "删除记录失败: "+err.Error())
		return
	}
	m.log(a.Provider, "", zone, "", "", "delete", "success", "")
	core.OK(c, nil)
}

// ---- 批量导入 ----

// importItem 单条导入/预检结果。
type importItem struct {
	Line    int    `json:"line"`
	Domain  string `json:"domain"`
	Type    string `json:"type"`
	Value   string `json:"value"`
	TTL     int    `json:"ttl"`
	Status  string `json:"status"` // success | failed | skipped | valid
	Message string `json:"message,omitempty"`
	ID      string `json:"id,omitempty"`
	Action  string `json:"action,omitempty"` // create | update | skip
}

type importLineResult struct {
	rec  parsedRecord
	err  error
	line int
}

// parseImportLines 按原始行序解析，保留真实行号以便前端重试失败行。
func parseImportLines(text, zone string, defaultTTL int) []importLineResult {
	var out []importLineResult
	for i, raw := range strings.Split(text, "\n") {
		lineNo := i + 1
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		rec, err := parseRecordLine(line, zone, defaultTTL)
		rec.Line = lineNo
		out = append(out, importLineResult{rec: rec, err: err, line: lineNo})
	}
	return out
}

// importRecords 批量导入解析记录：支持 dry_run 预检、create/upsert 与 4 并发写入。
func (m *Module) importRecords(c *gin.Context) {
	var req struct {
		Zone   string `binding:"required"`
		Text   string `binding:"required"`
		Mode   string `json:"mode"`
		DryRun bool   `json:"dry_run"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		mode = "create"
	}
	if mode != "create" && mode != "upsert" {
		core.Err(c, 400, "不支持的导入模式: "+mode)
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	zone := cleanName(req.Zone)
	parsed := parseImportLines(req.Text, zone, 600)
	items := make([]importItem, len(parsed))
	validCount := 0
	for i, pl := range parsed {
		rec := pl.rec
		if pl.err != nil {
			items[i] = importItem{Line: pl.line, Status: "failed", Message: pl.err.Error(), Action: "create"}
			continue
		}
		item := importItem{Line: rec.Line, Domain: fullName(rec.Sub, zone), Type: rec.Type, Value: rec.Value, TTL: rec.TTL, Action: "create"}
		if err := m.checkType(a, rec.Type); err != nil {
			item.Status, item.Message = "failed", err.Error()
		} else {
			validCount++
		}
		items[i] = item
	}
	if req.DryRun {
		for i := range items {
			items[i].Action = ""
			if items[i].Status != "failed" {
				items[i].Status = "valid"
			}
		}
		valid := 0
		for _, it := range items {
			if it.Status == "valid" {
				valid++
			}
		}
		core.OK(c, gin.H{"total": len(items), "success": 0, "failed": len(items) - valid, "skipped": 0, "valid": valid, "items": items})
		return
	}

	p, err := m.providerFor(a)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	type plannedJob struct {
		index  int
		sub    string
		id     string
		action string
	}
	var jobs []plannedJob
	existing := map[string][]Record{}
	if mode == "upsert" {
		recs, err := p.ListRecords(zone)
		if err != nil {
			core.Err(c, 500, "查询现有解析记录失败: "+err.Error())
			return
		}
		for _, r := range recs {
			k := cleanName(r.Name) + "\x00" + strings.ToUpper(r.Type)
			existing[k] = append(existing[k], r)
		}
	}
	for i := range items {
		if items[i].Status == "failed" {
			continue
		}
		it := &items[i]
		j := plannedJob{index: i, action: "create", sub: parsed[i].rec.Sub}
		if mode == "upsert" {
			list := existing[strings.ToLower(it.Domain)+"\x00"+it.Type]
			if len(list) > 0 {
				same := -1
				for idx, ex := range list {
					if strings.TrimSpace(ex.Value) == it.Value && ex.TTL == it.TTL {
						same = idx
						break
					}
				}
				if same >= 0 {
					it.Status, it.Action, it.ID = "skipped", "skip", list[same].ID
					continue
				}
				j.action, j.id = "update", list[0].ID
			}
		}
		it.Action = j.action
		jobs = append(jobs, j)
	}

	workers := 4
	if len(jobs) < workers {
		workers = len(jobs)
	}
	var wg sync.WaitGroup
	jobCh := make(chan int)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobCh {
				j := jobs[idx]
				it := &items[j.index]
				var err error
				if j.action == "update" {
					err = m.updateOn(p, a, zone, j.id, j.sub, it.Type, it.Value, it.TTL)
					it.ID = j.id
				} else {
					var id string
					id, err = m.createOn(p, a, zone, j.sub, it.Type, it.Value, it.TTL)
					it.ID = id
				}
				if err != nil {
					it.Status, it.Message = "failed", err.Error()
				} else {
					it.Status = "success"
				}
			}
		}()
	}
	for i := range jobs {
		jobCh <- i
	}
	close(jobCh)
	wg.Wait()
	m.invalidateRecords(a.ID, zone)

	success, failed, skipped := 0, 0, 0
	logs := make([]ResolveLog, 0, len(items))
	for _, it := range items {
		switch it.Status {
		case "success":
			success++
		case "skipped":
			skipped++
		case "failed":
			failed++
		}
		if it.Status == "skipped" {
			continue
		}
		action := it.Action
		if action == "" || action == "skip" {
			action = "create"
		}
		msg := it.Message
		if it.Status == "success" {
			msg = "批量导入"
		} else if msg != "" {
			msg = "批量导入: " + msg
		}
		logs = append(logs, ResolveLog{Provider: a.Provider, Domain: it.Domain, RecordType: it.Type, Value: it.Value, Action: action, Status: it.Status, Message: msg})
	}
	if len(logs) > 0 {
		_ = m.db.CreateInBatches(logs, 100).Error
	}
	core.OK(c, gin.H{"total": len(items), "success": success, "failed": failed, "skipped": skipped, "valid": validCount, "items": items})
}

// ---- 批量操作 ----

type batchItemResult struct {
	ID      string `json:"id"`
	Domain  string `json:"domain,omitempty"`
	Type    string `json:"type,omitempty"`
	Value   string `json:"value,omitempty"`
	Status  string `json:"status"` // success | failed
	Message string `json:"message,omitempty"`
}

func (m *Module) batchRecords(c *gin.Context) {
	var req struct {
		Zone   string `binding:"required"`
		Action string `binding:"required"`
		TTL    int    `json:"ttl"`
		Items  []struct {
			ID    string `json:"id"`
			Sub   string `json:"sub"`
			Type  string `json:"type"`
			Value string `json:"value"`
			TTL   int    `json:"ttl"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	zone := cleanName(req.Zone)
	action := strings.TrimSpace(req.Action)
	if action != "delete" && action != "set_ttl" {
		core.Err(c, 400, "不支持的批量操作: "+action)
		return
	}
	if len(req.Items) > 500 {
		core.Err(c, 400, "每批最多操作 500 条记录")
		return
	}
	if action == "set_ttl" && (req.TTL < 1 || req.TTL > 604800) {
		core.Err(c, 400, "set_ttl 的 TTL 必须在 1-604800 之间")
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	a, err := m.loadAccount(id)
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	p, err := m.providerFor(a)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	results := make([]batchItemResult, len(req.Items))
	for i, item := range req.Items {
		results[i] = batchItemResult{ID: item.ID, Domain: fullName(item.Sub, zone), Type: canonicalType(item.Type), Value: strings.TrimSpace(item.Value)}
	}
	workers := 4
	if len(req.Items) < workers {
		workers = len(req.Items)
	}
	var wg sync.WaitGroup
	jobCh := make(chan int)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobCh {
				item := req.Items[i]
				res := &results[i]
				if strings.TrimSpace(item.ID) == "" {
					res.Status, res.Message = "failed", "记录 ID 不能为空"
					continue
				}
				if action == "delete" {
					if err := m.deleteOn(p, a, zone, item.ID); err != nil {
						res.Status, res.Message = "failed", err.Error()
					} else {
						res.Status = "success"
					}
					continue
				}
				ttl := req.TTL
				if ttl < 1 || ttl > 604800 {
					res.Status, res.Message = "failed", "TTL 必须在 1-604800 之间"
					continue
				}
				rtype := canonicalType(item.Type)
				sub := cleanName(item.Sub)
				if sub == "@" {
					sub = ""
				}
				if err := m.checkType(a, rtype); err != nil {
					res.Status, res.Message = "failed", err.Error()
					continue
				}
				val, err := normalizeValue(rtype, item.Value, 0, 0, 0)
				if err != nil {
					res.Status, res.Message = "failed", err.Error()
					continue
				}
				res.Type, res.Value = rtype, val
				if err := m.updateOn(p, a, zone, item.ID, sub, rtype, val, ttl); err != nil {
					res.Status, res.Message = "failed", err.Error()
				} else {
					res.Status = "success"
				}
			}
		}()
	}
	for i := range req.Items {
		jobCh <- i
	}
	close(jobCh)
	wg.Wait()
	m.invalidateRecords(a.ID, zone)

	success, failed := 0, 0
	logs := make([]ResolveLog, 0, len(results))
	for _, res := range results {
		if res.Status == "success" {
			success++
		} else {
			failed++
		}
		logAction := action
		if logAction == "set_ttl" {
			logAction = "update"
		}
		logs = append(logs, ResolveLog{
			Provider: a.Provider, Domain: res.Domain, RecordType: res.Type, Value: res.Value,
			Action: logAction, Status: res.Status, Message: res.Message,
		})
	}
	if len(logs) > 0 {
		_ = m.db.CreateInBatches(logs, 100).Error
	}
	core.OK(c, gin.H{"total": len(results), "success": success, "failed": failed, "items": results})
}

// ---- 手动解析 ----

func (m *Module) manualResolve(c *gin.Context) {
	var req struct {
		AccountID uint   `binding:"required"`
		Domain    string `binding:"required"`
		Type      string `binding:"required"`
		Value     string `binding:"required"`
		TTL       int    `json:"ttl"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	a, err := m.loadAccount(int(req.AccountID))
	if err != nil {
		core.Err(c, 404, err.Error())
		return
	}
	p, err := m.providerFor(a)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	res, err := m.upsertOnWith(a, p, a.Provider, req.Domain, strings.ToUpper(req.Type), req.Value, req.TTL, nil)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, res)
}

// resolveSite 站点域名接入解析（同步，网站建站流程调用）：对站点绑定域名
// upsert A 记录指向服务器公网 IP（先清理同名 CNAME 冲突），逐域名返回结果。
func (m *Module) resolveSite(c *gin.Context) {
	var req struct {
		SiteID       uint `json:"site_id" binding:"required"`
		DnsAccountID uint `json:"dns_account_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	var s siteRef
	if err := m.db.First(&s, req.SiteID).Error; err != nil {
		core.Err(c, 404, "站点不存在")
		return
	}
	res := ResolveForSiteSync(m.db, req.DnsAccountID, s.Name, splitSiteDomains(s.Domains))
	core.OK(c, res)
}

// ---- 日志 ----

func (m *Module) log(provider, site, domain, rtype, value, action, status, msg string) {
	m.db.Create(&ResolveLog{
		Site: site, Domain: domain, Provider: provider, RecordType: rtype,
		Value: value, Action: action, Status: status, Message: msg,
	})
}

type logFilter struct {
	limit   int
	offset  int
	status  string
	action  string
	keyword string
}

func logFilterQuery(c *gin.Context, defaultLimit int) logFilter {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", strconv.Itoa(defaultLimit)))
	if limit < 1 || limit > 500 {
		limit = defaultLimit
	}
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if offset < 0 {
		offset = 0
	}
	return logFilter{limit: limit, offset: offset, status: strings.TrimSpace(c.Query("status")), action: strings.TrimSpace(c.Query("action")), keyword: strings.TrimSpace(c.Query("keyword"))}
}

func (f logFilter) apply(q *gorm.DB) *gorm.DB {
	if f.status != "" {
		q = q.Where("status = ?", f.status)
	}
	if f.action != "" {
		q = q.Where("action = ?", f.action)
	}
	if f.keyword != "" {
		like := "%" + f.keyword + "%"
		q = q.Where("domain LIKE ? OR value LIKE ? OR message LIKE ? OR provider LIKE ?", like, like, like, like)
	}
	return q
}

func (m *Module) logs(c *gin.Context) {
	f := logFilterQuery(c, 100)
	list := make([]ResolveLog, 0)
	f.apply(m.db.Model(&ResolveLog{})).Order("id DESC").Limit(f.limit).Offset(f.offset).Find(&list)
	core.OK(c, list)
}

func (m *Module) logsPage(c *gin.Context) {
	f := logFilterQuery(c, 50)
	var total int64
	f.apply(m.db.Model(&ResolveLog{})).Count(&total)
	items := make([]ResolveLog, 0)
	f.apply(m.db.Model(&ResolveLog{})).Order("id DESC").Limit(f.limit).Offset(f.offset).Find(&items)
	core.OK(c, gin.H{"items": items, "total": total, "limit": f.limit, "offset": f.offset})
}

func (m *Module) logsStats(c *gin.Context) {
	countByStatus := func(status string) int64 {
		var n int64
		m.db.Model(&ResolveLog{}).Where("status = ?", status).Count(&n)
		return n
	}
	var total int64
	m.db.Model(&ResolveLog{}).Count(&total)
	core.OK(c, gin.H{"total": total, "success": countByStatus("success"), "failed": countByStatus("failed"), "skipped": countByStatus("skipped")})
}

func (m *Module) clearLogs(c *gin.Context) {
	m.db.Where("1 = 1").Delete(&ResolveLog{})
	core.OK(c, nil)
}
