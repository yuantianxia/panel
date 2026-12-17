// traffic.go —— 仪表盘"流量包详情"卡片后端。
//
// 轻量服务器套餐流量包用量查询，仅支持三家：
//   - 腾讯云轻量应用服务器（Lighthouse）：DescribeInstancesTrafficPackages
//   - 阿里云轻量应用服务器（SWAS-OPEN）：ListInstancesTrafficPackages
//   - 华为云 Flexus L 实例：RMS ListAllResources 定位实例 → BSS ListFreeResourceUsages 查流量包用量
//
// 云凭据（AK/SK）AES-GCM 加密落库（模式与 dns 模块一致：dataDir 下独立密钥文件）；
// 面板所在服务器（本机）可经云元数据服务自动探测厂商/地域/实例 ID；远程节点需手动填写。
// 查询结果内存缓存 5 分钟（失败 1 分钟），避免仪表盘轮询打爆云 API。
package dashboard

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	tprofile "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	lighthouse "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/lighthouse/v20200324"
	swasclient "github.com/alibabacloud-go/swas-open-20200601/v2/client"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	"github.com/alibabacloud-go/tea/tea"
	"gorm.io/gorm/clause"

	"cnb.cool/hanyuxin/panel/internal/core"
)

// 云服务商 ID（配置存储与前端下拉共用）
const (
	trafficProviderTencent = "tencent"
	trafficProviderAliyun  = "aliyun"
	trafficProviderHuawei  = "huawei"
)

var trafficProviderLabels = map[string]string{
	trafficProviderTencent: "腾讯云轻量应用服务器",
	trafficProviderAliyun:  "阿里云轻量应用服务器",
	trafficProviderHuawei:  "华为云 Flexus L 实例",
}

const (
	trafficCacheTTL    = 5 * time.Minute  // 成功结果缓存
	trafficErrTTL      = time.Minute      // 失败结果缓存（避免轮询期反复外呼）
	trafficAPITimeout  = 20 * time.Second // 云 API 请求期限
	trafficMetaTimeout = 2 * time.Second  // 元数据服务探测期限（本机）
)

// TrafficCloudCfg 流量包查询的云凭据配置（按监控对象，node_id=0 表示本机面板服务器）。
// NodeID 显式声明非自增主键：否则 GORM 会把 0 值主键视为"待自增"而从 INSERT 中省略，
// 本机（node=0）的配置会被错误写到自增出的 node_id=1 行上（v0.42.224 修复）。
type TrafficCloudCfg struct {
	NodeID     uint      `gorm:"primaryKey;autoIncrement:false" json:"node_id"`
	Provider   string    `gorm:"size:16" json:"provider"`  // tencent | aliyun | huawei
	AccessKey  string    `gorm:"size:512" json:"-"`        // AK 密文（AES-GCM hex）
	SecretKey  string    `gorm:"size:512" json:"-"`        // SK 密文（AES-GCM hex）
	Region     string    `gorm:"size:64" json:"region"`    // 地域（本机可自动探测留空）
	InstanceID string    `gorm:"size:128" json:"instance_id"` // 实例 ID（华为云填云主机 UUID；本机可留空自动探测）
	UpdatedAt  time.Time `json:"updated_at"`
}

func (TrafficCloudCfg) TableName() string { return "dashboard_traffic_cfgs" }

// TrafficPackage 统一字节单位的流量包视图（三家 API 单位不一致，查询层统一换算）。
type TrafficPackage struct {
	Name      string  `json:"name"`
	Total     float64 `json:"total"`     // 字节
	Used      float64 `json:"used"`      // 字节
	Remaining float64 `json:"remaining"` // 字节
	Overflow  float64 `json:"overflow"`  // 字节（超额）
	StartTime string  `json:"start_time"` // ISO8601，无周期的为空
	EndTime   string  `json:"end_time"`
	Status    string  `json:"status"`
}

// TrafficResult 流量包卡片接口响应。
type TrafficResult struct {
	Configured    bool             `json:"configured"`
	Provider      string           `json:"provider,omitempty"`
	ProviderLabel string           `json:"provider_label,omitempty"`
	Region        string           `json:"region,omitempty"`
	InstanceID    string           `json:"instance_id,omitempty"`
	Packages      []TrafficPackage `json:"packages"`
	CheckedAt     int64            `json:"checked_at"`
	Error         string           `json:"error,omitempty"`
}

// TrafficCfgView 配置查看视图（凭据只回脱敏 AK）。
type TrafficCfgView struct {
	Configured  bool   `json:"configured"`
	Provider    string `json:"provider,omitempty"`
	AccessMask  string `json:"access_mask,omitempty"`
	Region      string `json:"region,omitempty"`
	InstanceID  string `json:"instance_id,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

type trafficCacheEntry struct {
	at  time.Time
	res TrafficResult
}

// ---- AES-GCM（模式与 dns 模块一致：dataDir 下独立密钥文件） ----

var trafficKey []byte

func initTrafficKey(dataDir string) {
	if b, err := os.ReadFile(dataDir + "/.traffic.key"); err == nil && len(b) >= 32 {
		trafficKey = b[:32]
		return
	}
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	_ = os.WriteFile(dataDir+"/.traffic.key", k, 0o600)
	trafficKey = k
}

func trafficEncrypt(s string) string {
	if s == "" || len(trafficKey) == 0 {
		return ""
	}
	block, _ := aes.NewCipher(trafficKey)
	gcm, _ := cipher.NewGCM(block)
	nonce := make([]byte, gcm.NonceSize())
	_, _ = io.ReadFull(rand.Reader, nonce)
	return hex.EncodeToString(gcm.Seal(nonce, nonce, []byte(s), nil))
}

func trafficDecrypt(hexStr string) string {
	if hexStr == "" || len(trafficKey) == 0 {
		return ""
	}
	raw, err := hex.DecodeString(hexStr)
	if err != nil {
		return ""
	}
	block, _ := aes.NewCipher(trafficKey)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return ""
	}
	return string(plain)
}

// ---- 路由 ----

func (m *Module) registerTraffic(protected, rw gin.IRouter) {
	protected.GET("/dashboard/traffic", m.trafficInfo)
	protected.GET("/dashboard/traffic/config", m.trafficCfgGet)
	protected.POST("/dashboard/traffic/detect", m.trafficDetect)
	rw.POST("/dashboard/traffic/config", m.trafficCfgSave)
	rw.DELETE("/dashboard/traffic/config", m.trafficCfgDelete)
}

func trafficNodeID(c *gin.Context) uint {
	id, err := strconv.Atoi(c.Query("node"))
	if err != nil || id < 0 {
		return 0
	}
	return uint(id)
}

// trafficInfo GET /dashboard/traffic?node=<id|0>：查询流量包详情（带缓存）。
func (m *Module) trafficInfo(c *gin.Context) {
	nodeID := trafficNodeID(c)
	m.trafficMu.Lock()
	if ent, ok := m.trafficCache[nodeID]; ok {
		ttl := trafficCacheTTL
		if ent.res.Error != "" {
			ttl = trafficErrTTL
		}
		if time.Since(ent.at) < ttl {
			res := ent.res
			m.trafficMu.Unlock()
			core.OK(c, res)
			return
		}
	}
	m.trafficMu.Unlock()

	res := m.fetchTraffic(nodeID)
	m.trafficMu.Lock()
	if m.trafficCache == nil {
		m.trafficCache = map[uint]trafficCacheEntry{}
	}
	m.trafficCache[nodeID] = trafficCacheEntry{at: time.Now(), res: res}
	m.trafficMu.Unlock()
	core.OK(c, res)
}

// trafficCfgGet GET /dashboard/traffic/config?node=<id|0>：配置查看（凭据脱敏）。
func (m *Module) trafficCfgGet(c *gin.Context) {
	var cfg TrafficCloudCfg
	nodeID := trafficNodeID(c)
	m.db.Where("node_id = ?", nodeID).First(&cfg)
	view := TrafficCfgView{
		Configured: cfg.Provider != "" && cfg.AccessKey != "",
		Provider:   cfg.Provider,
		Region:     cfg.Region,
		InstanceID: cfg.InstanceID,
	}
	if cfg.UpdatedAt != (time.Time{}) {
		view.UpdatedAt = cfg.UpdatedAt.Format(time.DateTime)
	}
	if ak := trafficDecrypt(cfg.AccessKey); ak != "" {
		view.AccessMask = maskSecret(ak)
	}
	core.OK(c, view)
}

// trafficCfgSaveReq POST /dashboard/traffic/config 请求体。
type trafficCfgSaveReq struct {
	Node       uint   `json:"node"`
	Provider   string `json:"provider"`
	AccessKey  string `json:"access_key"`
	SecretKey  string `json:"secret_key"`
	Region     string `json:"region"`
	InstanceID string `json:"instance_id"`
}

// trafficCfgSave POST /dashboard/traffic/config：保存/更新云凭据。
func (m *Module) trafficCfgSave(c *gin.Context) {
	var req trafficCfgSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if status, err := m.upsertTrafficCfg(req); err != nil {
		core.Err(c, status, err.Error())
		return
	}
	core.OK(c, gin.H{"saved": true})
}

// upsertTrafficCfg 校验并原子写入配置，返回 (HTTP 状态码, 错误)。
// 必须用 ON CONFLICT DO UPDATE 而非 Save：node=0 时 GORM 把 0 值主键视为
// "新记录"恒走 INSERT，同一监控对象第二次保存必撞 node_id 唯一约束
// （v0.42.225 线上回归：UNIQUE constraint failed: dashboard_traffic_cfgs.node_id）。
func (m *Module) upsertTrafficCfg(req trafficCfgSaveReq) (int, error) {
	req.Provider = strings.TrimSpace(req.Provider)
	if _, ok := trafficProviderLabels[req.Provider]; !ok {
		return 400, fmt.Errorf("仅支持腾讯云轻量、阿里云轻量、华为云 Flexus L")
	}
	var old TrafficCloudCfg
	m.db.Where("node_id = ?", req.Node).First(&old)
	// AK/SK 留空表示沿用旧值（便于只改地域/实例等字段）
	ak, sk := strings.TrimSpace(req.AccessKey), req.SecretKey
	if ak == "" {
		ak = trafficDecrypt(old.AccessKey)
	}
	if sk == "" {
		sk = trafficDecrypt(old.SecretKey)
	}
	if ak == "" || sk == "" {
		return 400, fmt.Errorf("请填写 AccessKey 与 SecretKey")
	}
	cfg := TrafficCloudCfg{
		NodeID:     req.Node,
		Provider:   req.Provider,
		AccessKey:  trafficEncrypt(ak),
		SecretKey:  trafficEncrypt(sk),
		Region:     strings.TrimSpace(req.Region),
		InstanceID: strings.TrimSpace(req.InstanceID),
		UpdatedAt:  time.Now(),
	}
	if err := m.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&cfg).Error; err != nil {
		return 500, err
	}
	m.invalidateTraffic(req.Node)
	return 200, nil
}

// trafficCfgDelete DELETE /dashboard/traffic/config?node=<id|0>：删除配置。
func (m *Module) trafficCfgDelete(c *gin.Context) {
	nodeID := trafficNodeID(c)
	if err := m.db.Where("node_id = ?", nodeID).Delete(&TrafficCloudCfg{}).Error; err != nil {
		core.Err(c, 500, "删除失败："+err.Error())
		return
	}
	m.invalidateTraffic(nodeID)
	core.OK(c, gin.H{"deleted": true})
}

// trafficDetect POST /dashboard/traffic/detect?node=<id|0>：自动探测云厂商/地域/实例 ID。
// 仅本机（node=0）可探测：元数据服务只在云实例自身内可达。
func (m *Module) trafficDetect(c *gin.Context) {
	nodeID := trafficNodeID(c)
	if nodeID != 0 {
		core.Err(c, 400, "远程节点无法从面板侧探测云元数据，请手动填写服务商、地域与实例 ID")
		return
	}
	p := detectLocalCloud()
	core.OK(c, p)
}

func maskSecret(s string) string {
	if len(s) <= 8 {
		return strings.Repeat("*", len(s))
	}
	return s[:4] + "****" + s[len(s)-4:]
}

func (m *Module) invalidateTraffic(nodeID uint) {
	m.trafficMu.Lock()
	delete(m.trafficCache, nodeID)
	m.trafficMu.Unlock()
}

// ---- 查询主流程 ----

func (m *Module) fetchTraffic(nodeID uint) TrafficResult {
	res := TrafficResult{CheckedAt: time.Now().Unix(), Packages: []TrafficPackage{}}
	var cfg TrafficCloudCfg
	m.db.Where("node_id = ?", nodeID).First(&cfg)
	if cfg.Provider == "" || cfg.AccessKey == "" {
		res.Error = "未配置：点击「配置」填写轻量服务器所在云账号的 AccessKey/SecretKey"
		return res
	}
	ak, sk := trafficDecrypt(cfg.AccessKey), trafficDecrypt(cfg.SecretKey)
	if ak == "" || sk == "" {
		res.Configured = true
		res.Provider, res.ProviderLabel = cfg.Provider, trafficProviderLabels[cfg.Provider]
		res.Error = "凭据解密失败，请重新保存配置"
		return res
	}
	region, instance := strings.TrimSpace(cfg.Region), strings.TrimSpace(cfg.InstanceID)
	res.Configured = true
	res.Provider, res.ProviderLabel = cfg.Provider, trafficProviderLabels[cfg.Provider]
	// 本机且未填地域/实例时走元数据自动探测
	if nodeID == 0 && (region == "" || instance == "") {
		if p := detectLocalCloud(); p.Provider == cfg.Provider {
			if region == "" {
				region = p.Region
			}
			if instance == "" {
				instance = p.InstanceID
			}
		}
	}
	res.Region, res.InstanceID = region, instance
	if region == "" || instance == "" {
		res.Error = "缺少地域或实例 ID：本机请在配置中点「自动探测」，远程节点请手动填写"
		return res
	}
	pkgs, err := fetchTrafficPackages(cfg.Provider, ak, sk, region, instance)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	res.Packages = pkgs
	return res
}

// trafficFetcher 各云服务商流量包查询函数签名（包级变量便于测试打桩）。
type trafficFetcher func(ak, sk, region, instance string) ([]TrafficPackage, error)

var trafficFetchers = map[string]trafficFetcher{
	trafficProviderTencent: tencentTrafficPackages,
	trafficProviderAliyun:  aliyunTrafficPackages,
	trafficProviderHuawei:  huaweiTrafficPackages,
}

func fetchTrafficPackages(provider, ak, sk, region, instance string) ([]TrafficPackage, error) {
	fetch, ok := trafficFetchers[provider]
	if !ok {
		return nil, fmt.Errorf("不支持的服务商 %s", provider)
	}
	return fetch(ak, sk, region, instance)
}

// ---- 本机云环境探测 ----

// LocalCloud 本机云环境探测结果。
type LocalCloud struct {
	Provider   string `json:"provider"`
	ProviderLabel string `json:"provider_label,omitempty"`
	Region     string `json:"region"`
	InstanceID string `json:"instance_id"`
}

// detectCloudProvider 依据 DMI 产品信息识别云厂商（零网络请求；模式与 firewall.detectCloud 一致）。
// 返回 trafficProvider* 常量，未知返回空串。
func detectCloudProvider() string {
	vendor := strings.ToLower(dmiRead("sys_vendor") + " " + dmiRead("board_vendor"))
	product := strings.ToLower(dmiRead("product_name"))
	asset := strings.ToUpper(dmiRead("chassis_asset_tag"))
	switch {
	case strings.Contains(asset, "HUAWEICLOUD"),
		strings.Contains(vendor, "huawei"), strings.Contains(product, "huawei"):
		return trafficProviderHuawei
	case strings.Contains(vendor, "alibaba"), strings.Contains(product, "alibaba"):
		return trafficProviderAliyun
	case strings.Contains(vendor, "tencent"), strings.Contains(product, "tencent"):
		return trafficProviderTencent
	}
	return ""
}

// detectLocalCloud 探测面板所在服务器（本机）的云厂商、地域与实例 ID。
// DMI 先判厂商，再取对应云元数据；DMI 未知时逐家试探元数据（各自仅在对应云内可达）。
func detectLocalCloud() LocalCloud {
	provider := detectCloudProvider()
	if provider == "" {
		for _, p := range []string{trafficProviderTencent, trafficProviderAliyun, trafficProviderHuawei} {
			if region, inst, ok := fetchCloudMetadata(p); ok {
				provider = p
				return LocalCloud{Provider: p, ProviderLabel: trafficProviderLabels[p], Region: region, InstanceID: inst}
			}
		}
		return LocalCloud{}
	}
	region, inst, ok := fetchCloudMetadata(provider)
	if !ok {
		return LocalCloud{Provider: provider, ProviderLabel: trafficProviderLabels[provider]}
	}
	return LocalCloud{Provider: provider, ProviderLabel: trafficProviderLabels[provider], Region: region, InstanceID: inst}
}

// dmiRead 读取 /sys/class/dmi/id 属性（Windows 等无此目录时返回空串，安全降级）。
func dmiRead(name string) string {
	b, err := os.ReadFile("/sys/class/dmi/id/" + name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// fetchCloudMetadata 拉取某厂商元数据中的地域与实例 ID。
func fetchCloudMetadata(provider string) (region, instID string, ok bool) {
	client := &http.Client{Timeout: trafficMetaTimeout}
	get := func(u string) (string, bool) {
		resp, err := client.Get(u)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", false
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if err != nil {
			return "", false
		}
		return strings.TrimSpace(string(b)), true
	}
	switch provider {
	case trafficProviderTencent:
		region, okR := get("http://metadata.tencentyun.com/latest/meta-data/placement/region")
		instID, okI := get("http://metadata.tencentyun.com/latest/meta-data/instance/id")
		return region, instID, okR && okI && instID != ""
	case trafficProviderAliyun:
		region, okR := get("http://100.100.100.200/latest/meta-data/region-id")
		instID, okI := get("http://100.100.100.200/latest/meta-data/instance-id")
		return region, instID, okR && okI && instID != ""
	case trafficProviderHuawei:
		body, okM := get("http://169.254.169.254/openstack/latest/meta_data.json")
		if !okM || body == "" {
			return "", "", false
		}
		var md struct {
			UUID string `json:"uuid"`
			Region string `json:"region"`
			AZ   string `json:"availability_zone"`
		}
		if json.Unmarshal([]byte(body), &md) != nil || md.UUID == "" {
			return "", "", false
		}
		r := md.Region
		if r == "" && md.AZ != "" {
			// cn-north-4a → cn-north-4（可用域去掉末尾小写序号）
			r = strings.TrimRight(md.AZ, "abcdefghijklmnopqrstuvwxyz")
		}
		return r, md.UUID, true
	}
	return "", "", false
}

// tval/ival 腾讯云 SDK 指针字段安全解引用（模式与 dns 模块 sval 一致）。
func tval(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func ival(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// ---- 腾讯云轻量（Lighthouse DescribeInstancesTrafficPackages，官方 SDK） ----

func tencentTrafficPackages(ak, sk, region, instance string) ([]TrafficPackage, error) {
	client, err := lighthouse.NewClient(common.NewCredential(ak, sk), region, tprofile.NewClientProfile())
	if err != nil {
		return nil, fmt.Errorf("腾讯云客户端创建失败：%w", err)
	}
	req := lighthouse.NewDescribeInstancesTrafficPackagesRequest()
	req.InstanceIds = []*string{&instance}
	resp, err := client.DescribeInstancesTrafficPackages(req)
	if err != nil {
		return nil, fmt.Errorf("腾讯云查询失败：%w", err)
	}
	pkgs := []TrafficPackage{}
	for _, itp := range resp.Response.InstanceTrafficPackageSet {
		for _, tp := range itp.TrafficPackageSet {
			pkgs = append(pkgs, TrafficPackage{
				Name:      tval(tp.TrafficPackageId),
				Total:     float64(ival(tp.TrafficPackageTotal)),
				Used:      float64(ival(tp.TrafficUsed)),
				Remaining: float64(ival(tp.TrafficPackageRemaining)),
				Overflow:  float64(ival(tp.TrafficOverflow)),
				StartTime: tval(tp.StartTime),
				EndTime:   tval(tp.EndTime),
				Status:    tval(tp.Status),
			})
		}
	}
	return pkgs, nil
}

// ---- 阿里云轻量（SWAS-OPEN ListInstancesTrafficPackages，官方 SDK） ----

func aliyunTrafficPackages(ak, sk, region, instance string) ([]TrafficPackage, error) {
	cfg := &openapi.Config{
		AccessKeyId:     tea.String(ak),
		AccessKeySecret: tea.String(sk),
		Endpoint:        tea.String("swas-open." + region + ".aliyuncs.com"),
	}
	client, err := swasclient.NewClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("阿里云客户端创建失败：%w", err)
	}
	req := &swasclient.ListInstancesTrafficPackagesRequest{
		RegionId:    tea.String(region),
		InstanceIds: tea.String(`["` + instance + `"]`),
	}
	resp, err := client.ListInstancesTrafficPackages(req)
	if err != nil {
		return nil, fmt.Errorf("阿里云查询失败：%w", err)
	}
	pkgs := []TrafficPackage{}
	if resp == nil || resp.Body == nil {
		return pkgs, nil
	}
	for _, u := range resp.Body.InstanceTrafficPackageUsages {
		if u == nil {
			continue
		}
		pkgs = append(pkgs, TrafficPackage{
			Name:      "本月流量配额",
			Total:     float64(tea.Int64Value(u.TrafficPackageTotal)),
			Used:      float64(tea.Int64Value(u.TrafficUsed)),
			Remaining: float64(tea.Int64Value(u.TrafficPackageRemaining)),
			Overflow:  float64(tea.Int64Value(u.TrafficOverflow)),
		})
	}
	return pkgs, nil
}

// ---- 华为云 Flexus L（AK/SK 签名直调：IAM 定 domain → RMS 定流量包 → BSS 查用量） ----

// huaweiTrafficPackages 查询 Flexus L 实例流量包用量。
// region：华为云地域（Flexus L 支持 cn-north-4/cn-east-3/cn-south-1/cn-southwest-2）；
// instance：云主机 UUID（ECS 实例 ID）。多个 L 实例共用一个流量包资源时按 UUID 匹配。
func huaweiTrafficPackages(ak, sk, region, instance string) ([]TrafficPackage, error) {
	s := hwSigner{ak: ak, sk: sk}
	// 1. IAM 查项目列表拿 domain_id（AK/SK 签名可调；同账号 domain_id 全局一致）
	domainID, err := huaweiDomainID(s)
	if err != nil {
		return nil, err
	}
	// 2. RMS 列举 Flexus L 实例资源，定位本实例关联的流量包资源 ID
	pkgIDs, err := huaweiTrafficPkgIDs(s, region, domainID, instance)
	if err != nil {
		return nil, err
	}
	if len(pkgIDs) == 0 {
		return nil, fmt.Errorf("未在地域 %s 找到与实例 %s 关联的 Flexus L 流量包资源，请核对地域与云主机 UUID", region, instance)
	}
	// 3. BSS 查询资源包使用量（流量剩余额度，单位随 measure_id）
	return huaweiPkgUsages(s, pkgIDs)
}

func huaweiDomainID(s hwSigner) (string, error) {
	body, err := s.do(http.MethodGet, "https://iam.myhuaweicloud.com", "/v3/projects", nil, nil)
	if err != nil {
		return "", fmt.Errorf("华为云 IAM 查询失败（请检查 AK/SK 与网络）：%w", err)
	}
	var v struct {
		Projects []struct {
			DomainID string `json:"domain_id"`
		} `json:"projects"`
	}
	if json.Unmarshal(body, &v) != nil || len(v.Projects) == 0 || v.Projects[0].DomainID == "" {
		return "", fmt.Errorf("华为云 IAM 未返回 domain_id，请确认 AK/SK 属于 Flexus L 实例所在账号")
	}
	return v.Projects[0].DomainID, nil
}

func huaweiTrafficPkgIDs(s hwSigner, region, domainID, instance string) ([]string, error) {
	q := url.Values{}
	q.Set("type", "hcss.l-instance")
	q.Set("limit", "200")
	if region != "" {
		q.Set("region_id", region)
	}
	// RMS 为全局服务，endpoint 不带地域子域（对齐官方 SDK rms/v1/region），地域经 region_id 参数过滤
	endpoint := "https://rms.myhuaweicloud.com"
	body, err := s.do(http.MethodGet, endpoint,
		"/v1/resource-manager/domains/"+domainID+"/all-resources", q, nil)
	if err != nil {
		return nil, fmt.Errorf("华为云 RMS 查询失败：%w", err)
	}
	var v struct {
		Resources []struct {
			ID   string                 `json:"id"`
			Name string                 `json:"name"`
			Properties map[string]any  `json:"properties"`
		} `json:"resources"`
		PageInfo struct {
			NextMarker string `json:"next_marker"`
			CurrentCount int  `json:"current_count"`
		} `json:"page_info"`
	}
	if json.Unmarshal(body, &v) != nil {
		return nil, fmt.Errorf("华为云 RMS 响应解析失败")
	}
	type linst struct {
		pkgIDs []string
		ecsIDs []string
		name   string
	}
	var list []linst
	for _, r := range v.Resources {
		it := linst{name: r.Name}
		// properties.resources: [{logical_resource_type, physical_resource_id}, ...]
		if res, ok := r.Properties["resources"].([]any); ok {
			for _, e := range res {
				m, _ := e.(map[string]any)
				lrt, _ := m["logical_resource_type"].(string)
				prid, _ := m["physical_resource_id"].(string)
				switch lrt {
				case "huaweicloudinternal_ecs_instance":
					it.ecsIDs = append(it.ecsIDs, prid)
				case "huaweicloudinternal_cbc_freeresource":
					it.pkgIDs = append(it.pkgIDs, prid)
				}
			}
		}
		if len(it.pkgIDs) > 0 {
			list = append(list, it)
		}
	}
	// 精确匹配云主机 UUID；仅一个 L 实例时直接采用（单机账号常见情形）
	for _, it := range list {
		for _, ecs := range it.ecsIDs {
			if ecs != "" && ecs == instance {
				return it.pkgIDs, nil
			}
		}
	}
	if len(list) == 1 {
		return list[0].pkgIDs, nil
	}
	return nil, nil
}

func huaweiPkgUsages(s hwSigner, pkgIDs []string) ([]TrafficPackage, error) {
	payload, _ := json.Marshal(map[string]any{"free_resource_ids": pkgIDs})
	body, err := s.do(http.MethodPost, "https://bss.myhuaweicloud.com",
		"/v2/payments/free-resources/usages/details/query", nil, payload)
	if err != nil {
		return nil, fmt.Errorf("华为云 BSS 查询失败：%w", err)
	}
	var v struct {
		FreeResources []struct {
			FreeResourceID       string    `json:"free_resource_id"`
			FreeResourceTypeName string    `json:"free_resource_type_name"`
			UsageTypeName        string    `json:"usage_type_name"`
			StartTime            string    `json:"start_time"`
			EndTime              string    `json:"end_time"`
			Amount               float64   `json:"amount"`        // 剩余额度
			OriginalAmount       float64   `json:"original_amount"` // 原始额度
			MeasureID            int32     `json:"measure_id"`
		} `json:"free_resources"`
	}
	if json.Unmarshal(body, &v) != nil {
		return nil, fmt.Errorf("华为云 BSS 响应解析失败")
	}
	pkgs := []TrafficPackage{}
	for _, fr := range v.FreeResources {
		unit := gbBytes
		switch fr.MeasureID {
		case 6:
			unit = mbBytes
		case 15:
			unit = tbBytes
		}
		total := fr.OriginalAmount * float64(unit)
		remaining := fr.Amount * float64(unit)
		name := fr.FreeResourceTypeName
		if name == "" {
			name = "流量包"
		}
		pkgs = append(pkgs, TrafficPackage{
			Name:      name,
			Total:     total,
			Used:      total - remaining,
			Remaining: remaining,
			StartTime: fr.StartTime,
			EndTime:   fr.EndTime,
		})
	}
	return pkgs, nil
}

// 华为云用量单位（measure_id → 字节系数）
const (
	mbBytes = 1 << 20
	gbBytes = 1 << 30
	tbBytes = 1 << 40
)

// hwSigner 华为云 AK/SK 请求签名器（SDK-HMAC-SHA256）。
// 规则逐条对齐官方 SDK core/auth/signer：canonical URI 强制补尾斜杠、
// SignedHeaders 恒为 x-sdk-date（host/content-type 不参与签名，与 SDK 一致）、
// RFC3986 转义（'_','-','~','.' 不转义）。
type hwSigner struct{ ak, sk string }

// hwSign 纯签名计算（不含网络），供官方测试向量回归对齐。
func (s hwSigner) hwSign(method, canonicalQ, path, bodyHash, sdkDate string) string {
	signedHeaders := "x-sdk-date"
	canonicalHeaders := "x-sdk-date:" + sdkDate + "\n"
	canonicalRequest := strings.Join([]string{method, canonicalURI(path), canonicalQ, canonicalHeaders, signedHeaders, bodyHash}, "\n")
	stringToSign := "SDK-HMAC-SHA256\n" + sdkDate + "\n" + hex.EncodeToString(sha256Sum([]byte(canonicalRequest)))
	mac := hmac.New(sha256.New, []byte(s.sk))
	mac.Write([]byte(stringToSign))
	return fmt.Sprintf("SDK-HMAC-SHA256 Access=%s, SignedHeaders=%s, Signature=%s",
		s.ak, signedHeaders, hex.EncodeToString(mac.Sum(nil)))
}

// do 签名并执行一次华为云 API 请求。
func (s hwSigner) do(method, endpoint, path string, query url.Values, body []byte) ([]byte, error) {
	u := endpoint + path
	q := canonicalQuery(query)
	if q != "" {
		u += "?" + q
	}
	sdkDate := time.Now().UTC().Format("20060102T150405Z")
	payload := body
	if payload == nil {
		payload = []byte{}
	}
	auth := s.hwSign(method, q, path, hex.EncodeToString(sha256Sum(payload)), sdkDate)

	req, err := http.NewRequest(method, u, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Sdk-Date", sdkDate)
	req.Header.Set("Authorization", auth)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: trafficAPITimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d：%s", resp.StatusCode, truncateErr(b))
	}
	return b, nil
}

func sha256Sum(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

// canonicalURI 规范化 URI：逐段转义后强制补尾斜杠。
// 官方 SDK 的 canonicalURI 会对不带尾斜杠的路径补 "/"，服务端按同一规则
// 规范化收到的 URI 再验签——不补斜杠签名必不匹配（APIGW.0301）。
func canonicalURI(path string) string {
	if path == "" {
		path = "/"
	}
	segs := strings.Split(path, "/")
	for i, seg := range segs {
		segs[i] = hwEscape(seg)
	}
	p := strings.Join(segs, "/")
	if p[len(p)-1] != '/' {
		p += "/"
	}
	return p
}

// canonicalQuery 规范化查询串：键排序 + RFC3986 转义（与官方 SDK escape 一致）。
func canonicalQuery(query url.Values) string {
	if len(query) == 0 {
		return ""
	}
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		vs := append([]string{}, query[k]...)
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, hwEscape(k)+"="+hwEscape(v))
		}
	}
	return strings.Join(parts, "&")
}

// hwEscape RFC3986 转义：仅 A-Za-z0-9 与 '_','-','~','.' 不转义（对齐 SDK escape）。
func hwEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' ||
			c == '_' || c == '-' || c == '~' || c == '.' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func truncateErr(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
