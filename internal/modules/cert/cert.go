// Package cert SSL 证书管理：手动上传、Let's Encrypt 自动签发（HTTP-01）、
// 到期监控与自动续期（ACME 签发的证书剩余 <30 天自动续）。
package cert

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-acme/lego/v4/certcrypto"
	"github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/challenge/dns01"
	"github.com/go-acme/lego/v4/challenge/http01"
	"github.com/go-acme/lego/v4/challenge/tlsalpn01"
	"github.com/go-acme/lego/v4/lego"
	"github.com/go-acme/lego/v4/providers/dns/acmedns"
	"github.com/go-acme/lego/v4/providers/dns/alidns"
	"github.com/go-acme/lego/v4/providers/dns/azuredns"
	"github.com/go-acme/lego/v4/providers/dns/baiducloud"
	"github.com/go-acme/lego/v4/providers/dns/cloudflare"
	"github.com/go-acme/lego/v4/providers/dns/desec"
	"github.com/go-acme/lego/v4/providers/dns/dnspod"
	"github.com/go-acme/lego/v4/providers/dns/duckdns"
	"github.com/go-acme/lego/v4/providers/dns/gandiv5"
	"github.com/go-acme/lego/v4/providers/dns/gcloud"
	"github.com/go-acme/lego/v4/providers/dns/godaddy"
	"github.com/go-acme/lego/v4/providers/dns/hetzner"
	"github.com/go-acme/lego/v4/providers/dns/huaweicloud"
	"github.com/go-acme/lego/v4/providers/dns/namecheap"
	"github.com/go-acme/lego/v4/providers/dns/ovh"
	"github.com/go-acme/lego/v4/providers/dns/porkbun"
	"github.com/go-acme/lego/v4/providers/dns/route53"
	"github.com/go-acme/lego/v4/providers/dns/tencentcloud"
	"github.com/go-acme/lego/v4/providers/dns/volcengine"
	"github.com/go-acme/lego/v4/providers/dns/westcn"
	"github.com/go-acme/lego/v4/registration"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/modules/cdn"
	dnsm "cnb.cool/hanyuxin/panel/internal/modules/dns"
	"cnb.cool/hanyuxin/panel/internal/notify"
	"cnb.cool/hanyuxin/panel/internal/selfcert"
	"cnb.cool/hanyuxin/panel/internal/websrv"
)

var domainRe = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// domainDirRe 证书存储目录名（取自 DNSNames[0]）安全字符集（N28：拒绝 "/" 等路径字符）。
var domainDirRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*$`)

type certMeta struct {
	Domains          []string          `json:"domains"`
	Source           string            `json:"source"` // upload | acme
	Email            string            `json:"email,omitempty"`
	Staging          bool              `json:"staging,omitempty"`
	CA               string            `json:"ca,omitempty"`        // ACME CA（letsencrypt/zerossl/google/sslcom/litessl/custom）
	CADir            string            `json:"ca_dir,omitempty"`    // 自定义 ACME 目录 URL（仅 ca=custom，续期沿用）
	Challenge        string            `json:"challenge,omitempty"` // http01 | tlsalpn01 | dns01（续期沿用）
	EABKid           string            `json:"eab_kid,omitempty"`   // EAB KeyID（续期沿用）
	EABHmac          string            `json:"eab_hmac,omitempty"`
	GoogleRelayToken string            `json:"google_relay_token,omitempty"` // AES-GCM 密文，仅供 Google 网关续期
	DNSProvider      string            `json:"dns_provider,omitempty"`
	DNSAPIKey        string            `json:"dns_api_key,omitempty"`
	DNSAPISecret     string            `json:"dns_api_secret,omitempty"`
	DNSFields        map[string]string `json:"dns_fields,omitempty"`
	// DnsAccountID「域名解析」模块账户引用（CLOUD-08）：非 0 时续期运行时取
	// 当前凭据（账户轮换后继续续期）；存量证书（仅快照）回退旧字段不中断。
	DnsAccountID uint `json:"dns_account_id,omitempty"`
	// PanelTLS 该证书是面板 HTTPS 当前使用的证书（系统设置页签发）：自动续期成功后
	// 经 panelHook 回写面板证书文件，TLS 握手按 mtime 动态加载，无需重启即生效。
	PanelTLS bool      `json:"panel_tls,omitempty"`
	IssuedAt time.Time `json:"issued_at"`
}

// RenewState 单张证书的续期状态（持久化到证书目录 renew-state.json，
// 重启不丢失；同时供证书列表展示"最近一次续期结果"）。
type RenewState struct {
	LastAttempt  time.Time `json:"last_attempt,omitempty"`  // 最近一次续期尝试（成功或失败）
	LastSuccess  time.Time `json:"last_success,omitempty"`  // 最近一次续期成功
	LastError    string    `json:"last_error,omitempty"`    // 最近一次失败原因（空 = 最近尝试成功）
	LastNotified time.Time `json:"last_notified,omitempty"` // 最近一次失败通知（24h 去重）
}

// readRenewState 读续期状态（不存在/损坏时返回零值）。
func readRenewState(dir string) RenewState {
	var st RenewState
	if raw, err := os.ReadFile(filepath.Join(dir, "renew-state.json")); err == nil {
		_ = json.Unmarshal(raw, &st)
	}
	return st
}

// writeRenewState 原子写入续期状态（复用 meta 的 tmp+rename 通道，失败仅记日志）。
func writeRenewState(dir string, st RenewState) {
	raw, err := json.Marshal(st)
	if err != nil {
		return
	}
	if err := writeMetaAtomic(filepath.Join(dir, "renew-state.json"), raw); err != nil {
		slog.Warn("写入续期状态失败", "dir", dir, "err", err)
	}
}

// Info 对外展示的证书信息。
type Info struct {
	Domain     string      `json:"domain"`
	Domains    []string    `json:"domains"`
	NotBefore  time.Time   `json:"not_before"`
	NotAfter   time.Time   `json:"not_after"`
	DaysLeft   int         `json:"days_left"`
	Source     string      `json:"source"`
	CA         string      `json:"ca,omitempty"`          // ACME CA id（letsencrypt/zerossl/...）
	Challenge  string      `json:"challenge,omitempty"`   // http01 | tlsalpn01 | dns01
	Staging    bool        `json:"staging,omitempty"`     // 测试环境签发（不受信任）
	PanelTLS   bool        `json:"panel_tls,omitempty"`   // 面板 HTTPS 托管证书
	AutoRenew  bool        `json:"auto_renew"`            // ACME 签发 → 到期自动续期
	IssuedAt   time.Time   `json:"issued_at,omitempty"`   // 最近一次签发/续期时间
	Renew      *RenewState `json:"renew,omitempty"`       // 最近续期尝试状态（ACME 证书）
	BoundSites []string    `json:"bound_sites,omitempty"` // 引用该证书的站点名
	CertPath   string      `json:"cert_path"`             // 绝对路径（nginx 反代引用）
	KeyPath    string      `json:"key_path"`
}

type Module struct {
	db                *gorm.DB
	dataDir           string
	alerted           map[string]time.Time
	googleRelayKey    []byte
	googleRelayKeyErr error
	// panelHook 面板 HTTPS 证书续期成功后的回写回调（cmd/server 装配时注入 setting 模块），
	// 把续期出的新证书写到面板证书路径；面板 TLS 握手按 mtime 动态加载，免重启生效。
	panelHook func(certPEM, keyPEM []byte)
	// CLOUD-07：按域的发布互斥（同域签发/续期/导入串行，避免交错写
	// 同一目录留下失配的证书/元数据代次）。
	certMu    sync.Mutex
	certLocks map[string]*sync.Mutex
	// http01Probe HTTP-01 文件挑战可用性探测（运行中的引擎 + 直通配置就位）；
	// 测试注入替身。nil 时视为不可用。
	http01Probe func() (websrv.Engine, bool)
	// webReloadHook ACME 证书发布后重载引用该证书的站点引擎（cmd/server 装配
	// 时指向 website 模块）：文件挑战不停站续期后引擎内存中仍是旧证书，须
	// reload 才生效；dns01/tlsalpn01 续期此前也从未 reload，一并修复。
	webReloadHook func(certPath string)
}

func New(db *gorm.DB, dataDir string) *Module {
	m := &Module{db: db, dataDir: dataDir, alerted: map[string]time.Time{}}
	m.googleRelayKey, m.googleRelayKeyErr = loadGoogleRelayKey(dataDir)
	if m.googleRelayKeyErr != nil {
		slog.Warn("Google ACME 网关令牌加密初始化失败", "err", m.googleRelayKeyErr)
	}
	m.http01Probe = m.probeHTTP01Serving
	m.ensureProfileSchema()
	return m
}

// SetWebReloadHook 注入证书发布后的站点引擎重载回调。
func (m *Module) SetWebReloadHook(fn func(certPath string)) {
	m.webReloadHook = fn
}

// SetPanelCertHook 注入面板证书续期回写回调。
func (m *Module) SetPanelCertHook(fn func(certPEM, keyPEM []byte)) {
	m.panelHook = fn
}

// PanelManagedCert 面板 HTTPS 正在使用的 ACME 托管证书（meta.panel_tls 标记）；
// 不存在时返回 nil。系统设置页据此展示"公共 CA 自动续期中"状态。
func (m *Module) PanelManagedCert() *Info {
	infos, metas := m.scan()
	for i := range metas {
		if metas[i].PanelTLS && i < len(infos) {
			return &infos[i]
		}
	}
	return nil
}

func (m *Module) Register(api gin.IRouter) {
	g := api.Group("/certs")
	g.GET("", m.list)
	g.GET("/dns-providers", dnsProvidersMeta)
	g.GET("/cas", casMeta)
	g.GET("/acme-profiles", m.listAcmeProfiles)
	g.POST("/acme-profiles", m.createAcmeProfile)
	g.PUT("/acme-profiles/:id", m.updateAcmeProfile)
	g.DELETE("/acme-profiles/:id", m.deleteAcmeProfile)
	g.POST("/acme-profiles/:id/default", m.setDefaultAcmeProfile)
	g.POST("/acme-profiles/probe", m.probeAcmeDirectory)
	g.POST("/upload", m.upload)
	g.POST("/issue", m.issue)
	g.POST("/issue-account", m.issueAccount)
	// 3.4：签发后台任务状态查询（页面超时后按任务号续查，不重复签发）。
	g.GET("/issue/status/:task", m.issueStatus)
	g.POST("/preflight", m.preflight)
	g.POST("/:domain/download", m.download)
	g.POST("/:domain/renew", m.renew)
	g.DELETE("/:domain", m.remove)
}

func (m *Module) Start() {
	go func() {
		time.Sleep(time.Minute)
		for {
			m.checkExpiry()
			time.Sleep(time.Hour)
		}
	}()
}

func (m *Module) certsDir() string { return filepath.Join(m.dataDir, "certs-managed") }

func (m *Module) acmeDir() string { return filepath.Join(m.dataDir, "acme") }

// ---- 证书库 ----

func (m *Module) list(c *gin.Context) {
	items, _ := m.scan()
	sort.Slice(items, func(i, j int) bool { return items[i].NotAfter.Before(items[j].NotAfter) })
	if items == nil {
		// 空库序列化成 [] 而非 null：前端直接 .map，null 会把整个页面崩掉
		items = []Info{}
	}
	core.OK(c, items)
}

func (m *Module) scan() ([]Info, []certMeta) {
	var items []Info
	var metas []certMeta
	// 站点证书引用一次查出（列表页"绑定站点"展示 + 重部署提示）；测试 Module 无 db 时跳过。
	boundByPath := map[string][]string{}
	if m.db != nil {
		var rows []struct {
			Name    string `gorm:"column:name"`
			SSLCert string `gorm:"column:ssl_cert"`
		}
		if err := m.db.Table("sites").Select("name, ssl_cert").Find(&rows).Error; err == nil {
			for _, r := range rows {
				if r.SSLCert != "" {
					boundByPath[r.SSLCert] = append(boundByPath[r.SSLCert], r.Name)
				}
			}
		}
	}
	entries, err := os.ReadDir(m.certsDir())
	if err != nil {
		return items, metas
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		certPath := filepath.Join(m.certsDir(), e.Name(), "fullchain.pem")
		data, err := os.ReadFile(certPath)
		if err != nil {
			continue
		}
		block, _ := pem.Decode(data)
		if block == nil {
			continue
		}
		leaf, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		meta := certMeta{Source: "upload"}
		if raw, err := os.ReadFile(filepath.Join(m.certsDir(), e.Name(), "meta.json")); err == nil {
			_ = json.Unmarshal(raw, &meta)
		}
		metas = append(metas, meta)
		days := int(time.Until(leaf.NotAfter).Hours() / 24)
		// SAN 全集 = DNS 名 + IP：IP 证书的 SAN 落在 IPAddresses（DNSNames 为空），此前只取
		// DNSNames 致 IP 托管证书 Domains 空——CLOUD-18 惰性迁移条件 len(Domains)>0 永不
		// 成立、权威绑定补不上，面板 HTTPS 续期回写被误跳过，panel.crt 停留旧证书到期失效。
		doms := make([]string, 0, len(leaf.DNSNames)+len(leaf.IPAddresses))
		doms = append(doms, leaf.DNSNames...)
		for _, ip := range leaf.IPAddresses {
			doms = append(doms, ip.String())
		}
		info := Info{
			Domain: e.Name(), Domains: doms,
			NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter, DaysLeft: days, Source: meta.Source,
			CA: meta.CA, Challenge: meta.Challenge, Staging: meta.Staging, PanelTLS: meta.PanelTLS,
			AutoRenew: meta.Source == "acme", IssuedAt: meta.IssuedAt,
			CertPath: absPath(filepath.Join(m.certsDir(), e.Name(), "fullchain.pem")),
			KeyPath:  absPath(filepath.Join(m.certsDir(), e.Name(), "privkey.pem")),
		}
		if meta.Source == "acme" {
			if st := readRenewState(filepath.Join(m.certsDir(), e.Name())); st.LastAttempt.After(meta.IssuedAt) {
				info.Renew = &st
			}
		}
		if names := boundByPath[info.CertPath]; len(names) > 0 {
			info.BoundSites = names
		}
		items = append(items, info)
	}
	return items, metas
}

func absPath(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// saveCert 发布一张证书（CLOUD-07 一致性边界）：
//   - 按域串行——同域并发签发/续期不会交错写同一目录；
//   - 元数据先原子落盘（tmp+rename）：失败立即中止，磁盘保留完整旧代；
//     meta 描述的是同域签发来源与 DNS 账户引用（CLOUD-08），即使随后的
//     证书对发布失败回滚，账户引用对新旧证书同样有效；
//   - 证书/私钥复用 SEC-10 的成对发布（selfcert.WriteCertPair）：先内存
//     配对校验，发布失败回滚，不留下 cert/key 失配的一代。
func (m *Module) saveCert(domain string, certPEM, keyPEM []byte, meta certMeta) (string, error) {
	unlock := m.lockDomain(domain)
	defer unlock()
	dir := filepath.Join(m.certsDir(), domain)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	meta.IssuedAt = time.Now()
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return "", err
	}
	metaPath := filepath.Join(dir, "meta.json")
	if err := writeMetaAtomic(metaPath, metaJSON); err != nil {
		return "", fmt.Errorf("写入证书元数据失败: %w", err)
	}
	certPath := filepath.Join(dir, "fullchain.pem")
	keyPath := filepath.Join(dir, "privkey.pem")
	if err := selfcert.WriteCertPair(certPath, keyPath, certPEM, keyPEM); err != nil {
		return "", err
	}
	m.afterCertChain(dir)
	return dir, nil
}

// writeMetaAtomic 元数据原子写入：先写临时文件再 rename，中途失败不会
// 留下半截 meta.json（旧内容完整保留），rename 失败清理 tmp 不留残料。
func writeMetaAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// lockDomain 获取按域的发布互斥（同域签发/续期/导入串行，异域互不阻塞）。
func (m *Module) lockDomain(domain string) func() {
	m.certMu.Lock()
	if m.certLocks == nil {
		m.certLocks = map[string]*sync.Mutex{}
	}
	l := m.certLocks[domain]
	if l == nil {
		l = &sync.Mutex{}
		m.certLocks[domain] = l
	}
	m.certMu.Unlock()
	l.Lock()
	return l.Unlock
}

// afterCertChain 证书落盘后的链路同步（尽力而为，失败仅记日志不阻断）：
// ① 证书绑定站点的引擎 reload——经 websrv 统一协调边界（CLOUD-07）：与站点
//
//	编辑/日志格式升级全局串行；校验失败不 reload，运行中的旧配置继续服务；
//	reload 失败且引擎明确未运行 → 自动 start 恢复（启动即读磁盘配置，等效
//	reload；2026-12-09 现场曾因 reload 失败被当"未运行属正常"忽略而停摆）；
//
// ② 引用该证书的站点若已接入恒枢云 CDN，自动把新证书推送绑定到边缘。
func (m *Module) afterCertChain(certDir string) {
	for _, name := range m.certBoundEngines(filepath.Join(certDir, "fullchain.pem")) {
		m.reloadCertEngine(name)
	}
	fp := filepath.Join(certDir, "fullchain.pem")
	var ids []uint
	// CLOUD-06：Pluck 返回 *gorm.DB，错误必须读 .Error——原代码把结果对象当 error，
	// 正常成功也会提前 return，证书更新后的 CDN 边缘推送永远不可达。
	if err := m.db.Table("sites").Where("ssl_cert = ?", fp).Pluck("id", &ids).Error; err != nil {
		slog.Warn("证书更新后查询绑定站点失败，跳过 CDN 推送", "err", err)
		return
	}
	for _, id := range ids {
		items, err := cdn.PushCertForSite(m.db, id)
		if err != nil {
			slog.Warn("证书更新后推送 CDN 边缘失败", "site", id, "err", err)
			continue
		}
		if len(items) > 0 {
			slog.Info("证书更新后已推送 CDN 边缘", "site", id, "pushed", len(items))
		}
	}
}

// certBoundEngines 证书绑定站点的引擎列表（去重，保序）；无绑定站点回退
// nginx（面板 TLS 等历史行为锚定）。
func (m *Module) certBoundEngines(certPath string) []string {
	var servers []string
	if err := m.db.Table("sites").Where("ssl_cert = ?", certPath).
		Distinct().Pluck("web_server", &servers).Error; err != nil || len(servers) == 0 {
		return []string{websrv.Nginx}
	}
	out := make([]string, 0, len(servers))
	for _, n := range servers {
		if n == "" {
			n = websrv.Nginx
		}
		if _, err := websrv.Resolve(n); err == nil {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return []string{websrv.Nginx}
	}
	return out
}

// reloadCertEngine 单引擎 reload + 未运行自动 start 恢复（尽力而为）。
func (m *Module) reloadCertEngine(name string) {
	e, err := websrv.Resolve(name)
	if err != nil || !e.Installed() {
		return
	}
	_, rerr := e.Reload()
	if rerr == nil {
		return
	}
	running, known := e.Active()
	if known && !running {
		if others := websrv.ActiveOthers(e.Name); len(others) > 0 {
			// 80/443 正由其他受管引擎提供服务（多引擎共存，用户已选择对方）：
			// 启动必撞端口冲突，徒劳尝试只会留下 failed 陈旧态——清除历史
			// 失败标记并如实归因，不进启动路径
			if ferr := e.ResetFailed(); ferr != nil {
				slog.Warn("引擎 failed 状态清除失败", "engine", e.Label, "err", ferr)
			}
			slog.Warn("证书更新后引擎未运行：80/443 正由 "+strings.Join(others, "、")+
				" 提供服务（多引擎共存），保持停止；绑定站点服务未恢复，如需切换请在网站管理中操作", "engine", e.Label)
			return
		}
		if _, serr := e.Action("start"); serr != nil {
			slog.Warn("证书更新后引擎未运行且自动启动失败，站点/反代服务未恢复，需人工检查", "engine", e.Label, "err", serr)
		} else if r2, k2 := e.Active(); k2 && r2 {
			slog.Info("证书更新后引擎未运行，已自动启动加载新配置", "engine", e.Label)
		} else {
			slog.Warn("证书更新后已执行服务启动，但服务未进入 active，需人工检查", "engine", e.Label)
		}
		return
	}
	if known {
		slog.Warn("证书更新后引擎 reload 未成功（运行中，旧配置继续服务，需人工检查）", "engine", e.Label, "err", rerr)
	} else {
		slog.Warn("证书更新后引擎 reload 未成功（服务状态未知，启动后配置即生效）", "engine", e.Label, "err", rerr)
	}
}

// dnsCfg DNS-01 挑战的 DNS 服务商凭据。
type dnsCfg struct {
	Provider  string            `json:"provider"` // alidns | dnspod | cloudflare | tencentcloud | ... 见 DNS_PROVIDERS
	APIKey    string            `json:"api_key"`  // 旧字段（兼容），并入 Fields
	APISecret string            `json:"api_secret"`
	Fields    map[string]string `json:"fields"` // 各服务商凭据（key 见 DNS_PROVIDERS 元数据）
	// AccountID「域名解析」模块账户引用（CLOUD-08）：非 0 时 meta 记录引用而非
	// 仅快照——续期运行时取当前凭据，账户轮换后继续可用，不依赖长期明文副本。
	AccountID uint `json:"account_id,omitempty"`
}

// fieldsMap 合并旧字段与新 Fields（旧字段优先级低）。
func (c *dnsCfg) fieldsMap() map[string]string {
	m := map[string]string{}
	for k, v := range c.Fields {
		m[k] = v
	}
	if c.APIKey != "" {
		m["api_key"] = c.APIKey
	}
	if c.APISecret != "" {
		m["api_secret"] = c.APISecret
	}
	return m
}

// ---- ACME CA 注册表：多 CA 免费证书（lego 支持任意 ACME 目录）----

type caSpec struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Dir      string `json:"-"`
	DirStage string `json:"-"`   // 空 = 无测试环境
	EAB      string `json:"eab"` // required | optional | ""（不需要）
	Doc      string `json:"doc,omitempty"`
}

// CA_PROVIDERS 免费 ACME CA（目录 URL 与 lego 官方常量一致）。
var CA_PROVIDERS = []caSpec{
	{ID: "letsencrypt", Name: "Let's Encrypt", Dir: "https://acme-v02.api.letsencrypt.org/directory",
		DirStage: "https://acme-staging-v02.api.letsencrypt.org/directory", EAB: ""},
	{ID: "zerossl", Name: "ZeroSSL", Dir: "https://acme.zerossl.com/v2/DV90", EAB: "optional",
		Doc: "EAB 可选：不填时以邮箱直接注册；可在 ZeroSSL 开发者面板生成 EAB 提升配额"},
	{ID: "google", Name: "Google Trust Services", Dir: "https://acme.hanyuxin.cv/google",
		DirStage: "https://dv.acme-v02.test-api.pki.goog/directory", EAB: "required",
		Doc: "经 ACME 网关转发；需在 GCP「证书管理器 → ACME 账号」获取 EAB KeyID 与 HMAC Key"},
	{ID: "sslcom", Name: "SSL.com（免费 90 天 DV）", Dir: "https://acme.ssl.com/sslcom-dv/directory", EAB: "optional",
		Doc: "EAB 可选：首次注册后 SSL.com 会邮件发送 EAB 凭据，填入可关联账户；需在 SSL.com 完善账单资料"},
	{ID: "litessl", Name: "LiteSSL（亚数 TrustAsia 免费 DV）", Dir: "https://acme.litessl.com/acme/v2/directory", EAB: "required",
		Doc: "需在 FreeSSL.cn「证书自动化 → ACME 账户管理」获取 EAB KeyID 与 HMAC Key"},
	{ID: "custom", Name: "自定义 ACME 目录", EAB: "optional",
		Doc: "填入自建/私有 ACME 服务的 directory 地址；Google 网关地址 https://acme.hanyuxin.cv/google 也可在此使用；EAB 视服务而定"},
}

// FindCA 按 ID 取 CA 定义（空/未知回退 Let's Encrypt）。
func FindCA(id string) *caSpec {
	if id != "" {
		for i := range CA_PROVIDERS {
			if CA_PROVIDERS[i].ID == id {
				return &CA_PROVIDERS[i]
			}
		}
	}
	return &CA_PROVIDERS[0]
}

// validateCADir 自定义 ACME 目录 URL 校验：必须是结构合法的 http(s) 地址且带主机名。
// 目录地址由管理员显式配置（面板自身会向其提交账户密钥与订单），scheme 仅约束格式；
// 内网纯 http 的自建 ACME 服务也允许。
func validateCADir(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("ACME 目录 URL 非法（应为 https://host/directory 形式）")
	}
	return nil
}

// casMeta 前端 CA 选择元数据。
func casMeta(c *gin.Context) {
	out := make([]map[string]any, 0, len(CA_PROVIDERS))
	for _, ca := range CA_PROVIDERS {
		out = append(out, map[string]any{
			"id": ca.ID, "name": ca.Name, "eab": ca.EAB,
			"has_staging": ca.DirStage != "", "doc": ca.Doc,
		})
	}
	core.OK(c, out)
}

// decodeEABHmac EAB HMAC Key 校验：base64url 字符串（lego 内部解码）。
func decodeEABHmac(s string) error {
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{
		base64.RawURLEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.StdEncoding,
	} {
		if b, err := enc.DecodeString(s); err == nil && len(b) > 0 {
			return nil
		}
	}
	return fmt.Errorf("EAB HMAC Key 格式非法（应为 base64url 字符串）")
}

// ---- DNS 服务商元数据（spec 驱动：前端动态表单 + 后端 env 注入共用一份定义） ----

// dnsFieldSpec 一个凭据字段。
type dnsFieldSpec struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Env         string `json:"-"`
	Secret      bool   `json:"secret,omitempty"`
	Textarea    bool   `json:"textarea,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
}

// dnsSpec 一个服务商：id 与 lego 包名一致（持久化记录沿用）。
type dnsSpec struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Fields []dnsFieldSpec `json:"fields"`
}

// DNS_PROVIDERS 主流 DNS 服务商（国内 + 国际）。
var DNS_PROVIDERS = []dnsSpec{
	{ID: "alidns", Name: "阿里云 DNS", Fields: []dnsFieldSpec{
		{Key: "api_key", Label: "AccessKey ID", Env: "ALIYUN_ACCESS_KEY_ID", Required: true},
		{Key: "api_secret", Label: "AccessKey Secret", Env: "ALIYUN_ACCESS_KEY_SECRET", Secret: true, Required: true},
	}},
	{ID: "dnspod", Name: "腾讯云 DNSPod", Fields: []dnsFieldSpec{
		{Key: "api_key", Label: "API Token ID", Env: "DNSPOD_ID", Required: true, Placeholder: "ID,Token 的前半段"},
		{Key: "api_secret", Label: "API Token", Env: "DNSPOD_TOKEN", Secret: true, Required: true},
	}},
	{ID: "tencentcloud", Name: "腾讯云（API 密钥）", Fields: []dnsFieldSpec{
		{Key: "secret_id", Label: "SecretId", Env: "TENCENTCLOUD_SECRET_ID", Required: true},
		{Key: "secret_key", Label: "SecretKey", Env: "TENCENTCLOUD_SECRET_KEY", Secret: true, Required: true},
	}},
	{ID: "huaweicloud", Name: "华为云 DNS", Fields: []dnsFieldSpec{
		{Key: "access_key", Label: "Access Key Id", Env: "HUAWEICLOUD_ACCESS_KEY_ID", Required: true},
		{Key: "secret_key", Label: "Secret Access Key", Env: "HUAWEICLOUD_SECRET_ACCESS_KEY", Secret: true, Required: true},
		{Key: "region", Label: "Region（可选，如 cn-north-4）", Env: "HUAWEICLOUD_REGION"},
	}},
	{ID: "baiducloud", Name: "百度智能云 DNS", Fields: []dnsFieldSpec{
		{Key: "access_key", Label: "Access Key ID", Env: "BAIDUCLOUD_ACCESS_KEY_ID", Required: true},
		{Key: "secret_key", Label: "Secret Access Key", Env: "BAIDUCLOUD_SECRET_ACCESS_KEY", Secret: true, Required: true},
	}},
	{ID: "volcengine", Name: "火山引擎云解析 DNS", Fields: []dnsFieldSpec{
		{Key: "access_key", Label: "Access Key ID", Env: "VOLC_ACCESSKEY", Required: true},
		{Key: "secret_key", Label: "Secret Access Key", Env: "VOLC_SECRETKEY", Secret: true, Required: true},
	}},
	{ID: "cloudflare", Name: "Cloudflare", Fields: []dnsFieldSpec{
		{Key: "api_token", Label: "API Token", Env: "CF_DNS_API_TOKEN", Secret: true, Required: true},
	}},
	{ID: "westcn", Name: "西部数码", Fields: []dnsFieldSpec{
		{Key: "username", Label: "用户名", Env: "WESTCN_USERNAME", Required: true},
		{Key: "password", Label: "密码", Env: "WESTCN_PASSWORD", Secret: true, Required: true},
	}},
	{ID: "route53", Name: "AWS Route 53", Fields: []dnsFieldSpec{
		{Key: "access_key", Label: "AWS Access Key ID", Env: "AWS_ACCESS_KEY_ID", Required: true},
		{Key: "secret_key", Label: "AWS Secret Access Key", Env: "AWS_SECRET_ACCESS_KEY", Secret: true, Required: true},
		{Key: "region", Label: "Region（可选，如 us-east-1）", Env: "AWS_REGION"},
	}},
	{ID: "gcloud", Name: "Google Cloud DNS", Fields: []dnsFieldSpec{
		{Key: "project", Label: "项目 ID（可选，SA 内含时可留空）", Env: "GCE_PROJECT"},
		{Key: "sa_json", Label: "服务账号 JSON", Env: "", Textarea: true, Required: true, Placeholder: `{"type": "service_account", ...}`},
	}},
	{ID: "azuredns", Name: "Azure DNS", Fields: []dnsFieldSpec{
		{Key: "client_id", Label: "Client ID", Env: "AZURE_CLIENT_ID", Required: true},
		{Key: "client_secret", Label: "Client Secret", Env: "AZURE_CLIENT_SECRET", Secret: true, Required: true},
		{Key: "tenant_id", Label: "Tenant ID", Env: "AZURE_TENANT_ID", Required: true},
		{Key: "subscription_id", Label: "Subscription ID", Env: "AZURE_SUBSCRIPTION_ID", Required: true},
		{Key: "resource_group", Label: "Resource Group（可选）", Env: "AZURE_RESOURCE_GROUP"},
	}},
	{ID: "godaddy", Name: "GoDaddy", Fields: []dnsFieldSpec{
		{Key: "api_key", Label: "API Key", Env: "GODADDY_API_KEY", Required: true},
		{Key: "api_secret", Label: "API Secret", Env: "GODADDY_API_SECRET", Secret: true, Required: true},
	}},
	{ID: "namecheap", Name: "Namecheap", Fields: []dnsFieldSpec{
		{Key: "api_user", Label: "API User", Env: "NAMECHEAP_API_USER", Required: true},
		{Key: "api_key", Label: "API Key", Env: "NAMECHEAP_API_KEY", Secret: true, Required: true},
	}},
	{ID: "ovh", Name: "OVH", Fields: []dnsFieldSpec{
		{Key: "endpoint", Label: "Endpoint（可选，默认 ovh-eu）", Env: "OVH_ENDPOINT", Placeholder: "ovh-eu / ovh-ca / kimsufi-eu"},
		{Key: "app_key", Label: "Application Key", Env: "OVH_APPLICATION_KEY", Required: true},
		{Key: "app_secret", Label: "Application Secret", Env: "OVH_APPLICATION_SECRET", Secret: true, Required: true},
		{Key: "consumer_key", Label: "Consumer Key", Env: "OVH_CONSUMER_KEY", Secret: true, Required: true},
	}},
	{ID: "gandiv5", Name: "Gandi", Fields: []dnsFieldSpec{
		{Key: "api_token", Label: "Personal Access Token", Env: "GANDIV5_PERSONAL_ACCESS_TOKEN", Secret: true, Required: true},
	}},
	{ID: "hetzner", Name: "Hetzner", Fields: []dnsFieldSpec{
		{Key: "api_token", Label: "API Token", Env: "HETZNER_API_TOKEN", Secret: true, Required: true},
	}},
	{ID: "porkbun", Name: "Porkbun", Fields: []dnsFieldSpec{
		{Key: "api_key", Label: "API Key", Env: "PORKBUN_API_KEY", Required: true},
		{Key: "secret_key", Label: "Secret API Key", Env: "PORKBUN_SECRET_API_KEY", Secret: true, Required: true},
	}},
	{ID: "duckdns", Name: "DuckDNS（免费动态域名）", Fields: []dnsFieldSpec{
		{Key: "token", Label: "Token", Env: "DUCKDNS_TOKEN", Secret: true, Required: true},
	}},
	{ID: "desec", Name: "deSEC（免费安全 DNS）", Fields: []dnsFieldSpec{
		{Key: "token", Label: "Token", Env: "DESEC_TOKEN", Secret: true, Required: true},
	}},
	{ID: "acmedns", Name: "ACME-DNS（CNAME 委托中转）", Fields: []dnsFieldSpec{
		{Key: "api_base", Label: "API 地址", Env: "ACME_DNS_API_BASE", Required: true, Placeholder: "https://auth.example.acme-dns.io"},
		{Key: "storage_path", Label: "凭据存储文件路径", Env: "ACME_DNS_STORAGE_PATH", Required: true, Placeholder: "/opt/clupanel/data/acme-dns.json"},
	}},
}

// dnsEnvMu 串行化 env 注入式签发（os.Setenv 是进程级全局，并发会串凭据）。
var dnsEnvMu sync.Mutex

func dnsProvider(cfg *dnsCfg) (challenge.Provider, func(), error) {
	id := cfg.Provider
	if id == "aliyun" { // 旧记录兼容
		id = "alidns"
	}
	var spec *dnsSpec
	for i := range DNS_PROVIDERS {
		if DNS_PROVIDERS[i].ID == id {
			spec = &DNS_PROVIDERS[i]
			break
		}
	}
	if spec == nil {
		return nil, nil, fmt.Errorf("不支持的 DNS 服务商: %s", cfg.Provider)
	}
	vals := cfg.fieldsMap()

	dnsEnvMu.Lock()
	// SEC-13：sets 改为「键 → 原值/原先是否存在」——cleanup 恢复原状
	//（此前无条件 Unsetenv 会抹掉管理员预先设置的同名环境变量）。
	sets := map[string]struct {
		value   string
		existed bool
		prev    string
	}{}
	var missing []string
	for _, f := range spec.Fields {
		v := strings.TrimSpace(vals[f.Key])
		if f.Required && v == "" {
			missing = append(missing, f.Label)
			continue
		}
		if v != "" && f.Env != "" {
			prev, existed := os.LookupEnv(f.Env)
			sets[f.Env] = struct {
				value   string
				existed bool
				prev    string
			}{v, existed, prev}
			os.Setenv(f.Env, v)
		}
	}
	if len(missing) > 0 {
		dnsEnvMu.Unlock()
		return nil, nil, fmt.Errorf("%s 需填写: %s", spec.Name, strings.Join(missing, "、"))
	}
	cleanup := func() {
		for k, rec := range sets {
			if rec.existed {
				os.Setenv(k, rec.prev) // 恢复管理员预先设置的原值
			} else {
				os.Unsetenv(k)
			}
		}
		dnsEnvMu.Unlock()
	}
	p, err := buildDNSProvider(id, cfg, vals)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return p, cleanup, nil
}

// buildDNSProvider 各服务商构造（默认读 env；特例走显式构造）。
func buildDNSProvider(id string, cfg *dnsCfg, vals map[string]string) (challenge.Provider, error) {
	switch id {
	case "alidns":
		// SEC-13：显式配置构造，凭据不进进程环境（高频 provider 逐个迁移）。
		cfgA := alidns.NewDefaultConfig()
		cfgA.APIKey = vals["api_key"]
		cfgA.SecretKey = vals["api_secret"]
		return alidns.NewDNSProviderConfig(cfgA)
	case "tencentcloud":
		cfgT := tencentcloud.NewDefaultConfig()
		cfgT.SecretID = vals["secret_id"]
		cfgT.SecretKey = vals["secret_key"]
		return tencentcloud.NewDNSProviderConfig(cfgT)
	case "huaweicloud":
		cfgH := huaweicloud.NewDefaultConfig()
		cfgH.AccessKeyID = vals["access_key"]
		cfgH.SecretAccessKey = vals["secret_key"]
		cfgH.Region = vals["region"]
		return huaweicloud.NewDNSProviderConfig(cfgH)
	case "cloudflare":
		cfgC := cloudflare.NewDefaultConfig()
		cfgC.AuthToken = vals["api_token"]
		return cloudflare.NewDNSProviderConfig(cfgC)
	case "route53":
		cfgR := route53.NewDefaultConfig()
		cfgR.AccessKeyID = vals["access_key"]
		cfgR.SecretAccessKey = vals["secret_key"]
		cfgR.Region = vals["region"]
		return route53.NewDNSProviderConfig(cfgR)
	case "gcloud":
		if sa := strings.TrimSpace(vals["sa_json"]); sa != "" {
			return gcloud.NewDNSProviderServiceAccountKey([]byte(sa))
		}
		return gcloud.NewDNSProvider()
	case "dnspod":
		// CLOUD-19：lego v4.35.2 dnspod 读 DNSPOD_API_KEY（第一方注释写的
		// DNSPOD_API_TOKEN 是错的），且环境变量是进程级全局——并发签发互相
		// 覆盖、业务子进程继承秘密（SEC-13 边界）。改用显式配置构造：
		// 身份完全来自本次表单，不依赖也不污染进程环境。
		if vals["api_key"] == "" || vals["api_secret"] == "" {
			return nil, fmt.Errorf("DNSPod 需要 API Token ID 与 API Token")
		}
		cfg := dnspod.NewDefaultConfig()
		cfg.LoginToken = strings.TrimSpace(vals["api_key"]) + "," + strings.TrimSpace(vals["api_secret"])
		return dnspod.NewDNSProviderConfig(cfg)

	case "gandiv5":
		// 新版 lego 用 PAT env；同时兼容旧 API_KEY
		if tok := vals["api_token"]; tok != "" {
			os.Setenv("GANDIV5_PERSONAL_ACCESS_TOKEN", tok)
		}
		return gandiv5.NewDNSProvider()
	default:
		switch id {
		case "alidns":
			return alidns.NewDNSProvider()
		case "cloudflare":
			return cloudflare.NewDNSProvider()
		case "tencentcloud":
			return tencentcloud.NewDNSProvider()
		case "huaweicloud":
			return huaweicloud.NewDNSProvider()
		case "baiducloud":
			return baiducloud.NewDNSProvider()
		case "volcengine":
			return volcengine.NewDNSProvider()
		case "westcn":
			return westcn.NewDNSProvider()
		case "azuredns":
			return azuredns.NewDNSProvider()
		case "godaddy":
			return godaddy.NewDNSProvider()
		case "namecheap":
			return namecheap.NewDNSProvider()
		case "ovh":
			return ovh.NewDNSProvider()
		case "hetzner":
			return hetzner.NewDNSProvider()
		case "porkbun":
			return porkbun.NewDNSProvider()
		case "duckdns":
			return duckdns.NewDNSProvider()
		case "desec":
			return desec.NewDNSProvider()
		case "acmedns":
			return acmedns.NewDNSProvider()
		}
		return nil, fmt.Errorf("不支持的 DNS 服务商: %s", id)
	}
}

// dnsProvidersMeta 前端动态表单数据。
func dnsProvidersMeta(c *gin.Context) {
	core.OK(c, DNS_PROVIDERS)
}

func validDomains(domains []string) error {
	if len(domains) == 0 || len(domains) > 20 {
		return fmt.Errorf("域名数量 1-20 个")
	}
	for _, d := range domains {
		// IP 地址（RFC 8738）：Let's Encrypt 支持 IP 证书（http-01/tls-alpn-01）
		if net.ParseIP(strings.ToLower(d)) != nil {
			continue
		}
		if !domainRe.MatchString(strings.ToLower(d)) {
			return fmt.Errorf("域名非法: %s", d)
		}
	}
	return nil
}

// hasIPCert 标识列表中是否包含 IP（LE IP 证书走 shortlived profile，短有效期）。
func hasIPCert(domains []string) bool {
	for _, d := range domains {
		if net.ParseIP(strings.TrimSpace(d)) != nil {
			return true
		}
	}
	return false
}

// profileStr LE IP 证书必须使用 shortlived profile（约 6 天短有效期）。
func profileStr(ipCert bool) string {
	if ipCert {
		return "shortlived"
	}
	return ""
}

// ImportResult 导入结果（主域名 / 存储目录 / 到期时间）。
type ImportResult struct {
	Domain   string    `json:"domain"`
	Dir      string    `json:"dir"`
	NotAfter time.Time `json:"not_after"`
}

// ImportCert 导入外部签发的证书（付费 SSL 等来源），复用上传校验与落盘链路：
// PEM 解析、私钥配对校验、meta 落盘（source 标记来源）、nginx reload 与 CDN 推送联动。
func (m *Module) ImportCert(certPEM, keyPEM []byte, source string) (*ImportResult, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, fmt.Errorf("证书 PEM 解析失败")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("证书解析失败: %w", err)
	}
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, fmt.Errorf("私钥 PEM 解析失败")
	}
	var priv crypto.PrivateKey
	// N2：按 PEM 类型精确分派（旧逻辑用 Contains 且分支顺序反了："RSA PRIVATE KEY"
	// 同样命中第二个 case，PKCS#8 失败后直接报错，default 永远不可达；PKCS#8 成功后
	// 又被 PKCS#1 覆盖成错误，导致 RSA/PKCS#8 等主流格式全部解析失败）。
	switch keyBlock.Type {
	case "RSA PRIVATE KEY":
		priv, err = x509.ParsePKCS1PrivateKey(keyBlock.Bytes)
	case "EC PRIVATE KEY":
		priv, err = x509.ParseECPrivateKey(keyBlock.Bytes)
	default:
		if strings.Contains(keyBlock.Type, "PRIVATE KEY") {
			priv, err = x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
		} else {
			err = fmt.Errorf("不支持的私钥类型: %s", keyBlock.Type)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("私钥解析失败: %w", err)
	}
	// 证书与私钥配对校验
	var privPub crypto.PublicKey
	switch k := priv.(type) {
	case *ecdsa.PrivateKey:
		privPub = k.Public()
	case *rsa.PrivateKey:
		privPub = k.Public()
	case ed25519.PrivateKey:
		privPub = k.Public()
	default:
		return nil, fmt.Errorf("私钥类型不支持")
	}
	privDER, err := x509.MarshalPKIXPublicKey(privPub)
	if err != nil {
		return nil, fmt.Errorf("私钥序列化失败: %w", err)
	}
	leafDER, err := x509.MarshalPKIXPublicKey(leaf.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("证书公钥序列化失败: %w", err)
	}
	if !bytes.Equal(privDER, leafDER) {
		return nil, fmt.Errorf("证书与私钥不匹配")
	}
	if len(leaf.DNSNames) == 0 {
		return nil, fmt.Errorf("证书不含 DNS 域名")
	}
	domain := leaf.DNSNames[0]
	// N28：目录名取自 leaf.DNSNames[0]，x509 的 dNSName 可含 "/" 等字符，
	// 未校验可在任意目录创建文件；限定为安全域名字符集。
	if len(domain) > 253 || domainDirRe.FindStringSubmatch(domain) == nil {
		return nil, fmt.Errorf("证书域名含非法字符，无法作为存储目录: %s", domain)
	}
	dir, err := m.saveCert(domain, certPEM, keyPEM, certMeta{Domains: leaf.DNSNames, Source: source})
	if err != nil {
		return nil, err
	}
	return &ImportResult{Domain: domain, Dir: absPath(dir), NotAfter: leaf.NotAfter}, nil
}

func (m *Module) upload(c *gin.Context) {
	var req struct {
		// JSON tag 必须显式：encoding/json 对 cert_pem 与 CertPEM 不匹配（下划线
		// 打断大小写不敏感匹配），无 tag 时前端 snake_case 载荷全部落空、上传恒报
		// 参数错误（HeroUI 迁移后一直处于损坏状态）。
		CertPEM string `json:"cert_pem" binding:"required"`
		KeyPEM  string `json:"key_pem" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	res, err := m.ImportCert([]byte(req.CertPEM), []byte(req.KeyPEM), "upload")
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	core.OK(c, gin.H{"domain": res.Domain, "dir": res.Dir, "not_after": res.NotAfter})
}

func (m *Module) remove(c *gin.Context) {
	domain := c.Param("domain")
	dir := filepath.Join(m.certsDir(), filepath.Clean("/"+domain))
	if dir == m.certsDir() || !strings.HasPrefix(dir, m.certsDir()) {
		core.Err(c, 400, "非法证书名")
		return
	}
	if err := os.RemoveAll(dir); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}

// ---- Let's Encrypt (lego, HTTP-01) ----

type acmeUser struct {
	email string
	reg   *registration.Resource
	key   crypto.PrivateKey
}

func (u *acmeUser) GetEmail() string                        { return u.email }
func (u *acmeUser) GetRegistration() *registration.Resource { return u.reg }
func (u *acmeUser) GetPrivateKey() crypto.PrivateKey        { return u.key }

// accountFiles 按实际 CA 目录分区账户文件（CLOUD-15）：staging/生产/不同目录
// 各自独立，不能把一个目录的账户 URI 复用到另一目录。letsencrypt 生产沿用旧
// 文件名（存量账户无缝续用）；letsencrypt staging 与其他所有目录按目录 URL
// 哈希命名。
func accountFiles(dirURL string) (string, string) {
	dirURL = canonicalACMEDirectoryURL(dirURL)
	if dirURL == "https://acme-v02.api.letsencrypt.org/directory" {
		return "account.key", "account.json"
	}
	sum := sha256.Sum256([]byte(dirURL))
	tag := hex.EncodeToString(sum[:6])
	return "account_" + tag + ".key", "account_" + tag + ".json"
}

// acmeMu 账户加载/注册/保存全程串行（CLOUD-16：并发首次创建会分叉账户身份，
// 仅在写 json 时加锁不能恢复已分叉的身份；锁不含后续证书签发，不影响签发并发）。
var acmeMu sync.Mutex

func (m *Module) ensureAccount(dirURL, email, kid, hmac string) (*acmeUser, error) {
	if err := os.MkdirAll(m.acmeDir(), 0o700); err != nil {
		return nil, err
	}
	keyName, regName := accountFiles(dirURL)
	keyPath := filepath.Join(m.acmeDir(), keyName)
	var key *ecdsa.PrivateKey
	data, err := os.ReadFile(keyPath)
	if err != nil && !os.IsNotExist(err) {
		// CLOUD-16 故障入口一：读取错误（权限/IO/临时失败）不当作不存在——
		// 生成并覆盖新密钥会造成「新 key＋旧账户 URI」的失配组合。
		return nil, fmt.Errorf("读取 ACME 账户密钥失败（%v）——为避免覆盖既有账户已中止，请人工检查 %s", err, keyPath)
	}
	if err == nil {
		block, _ := pem.Decode(data)
		if block == nil {
			return nil, fmt.Errorf("ACME 账户密钥损坏")
		}
		key, err = x509.ParseECPrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
	} else {
		var err error
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		der, err := x509.MarshalECPrivateKey(key)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600); err != nil {
			return nil, err
		}
	}
	u := &acmeUser{email: email, key: key}
	if raw, err := os.ReadFile(filepath.Join(m.acmeDir(), regName)); err == nil {
		var reg registration.Resource
		// CLOUD-16 故障入口三：解析成功但 URI 为空（如 {} 残片）不算有效注册
		// 资源——走注册/恢复分支重新取得身份。
		if json.Unmarshal(raw, &reg) == nil && reg.URI != "" {
			u.reg = &reg
		}
	}
	return u, nil
}

func (m *Module) saveAccount(dirURL string, u *acmeUser) error {
	_, regName := accountFiles(dirURL)
	if u.reg == nil || u.reg.URI == "" {
		// CLOUD-16 故障入口三：注册资源缺失/无效不写文件（调用方继续签发前必须拿到有效身份）
		return fmt.Errorf("注册资源为空，拒绝写入账户文件（%s）", regName)
	}
	raw, err := json.Marshal(u.reg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(m.acmeDir(), regName), raw, 0o600); err != nil {
		// CLOUD-16：写入失败必须传播——此前静默忽略，调用方以为已持久化
		return fmt.Errorf("保存 ACME 账户注册资源失败: %w", err)
	}
	return nil
}

// IssuePublicCert 面板 HTTPS 用：HTTP-01 给域名或 IP 签发公共免费 CA 证书（Let's Encrypt），
// 返回证书/私钥目录。签发标记 panel_tls：自动续期成功后经 panelHook 回写面板证书文件（免重启）。
// 独立于「SSL 证书」页的常规签发（那边支持多 CA/DNS-01/泛域名/测试环境）。
// IP 证书走 LE shortlived profile（约 6 天有效期），面板自动续期。
func (m *Module) IssuePublicCert(domain, email string) (string, error) {
	// CLOUD-18：面板签发入口写权威绑定记录（单一事实来源）——此后仅该域名的
	// 续期可以回写面板，历史托管标记的迟到续期被核验拒绝。
	if err := os.MkdirAll(m.acmeDir(), 0o700); err == nil {
		core.SetSetting(m.db, core.KPanelTLSBinding, domain)
	}
	return m.issueDomains("letsencrypt", []string{domain}, email, false, nil, "", "", "http01", true, "", "")
}

// certIntents 同域签发意图版本（CLOUD-17）：发布前核验发起请求仍是当前意图——
// HTTP 等待超时重试后，旧执行者的迟到结果不再覆盖同域目录。
var certIntents sync.Map // domain → 最新意图序号
var certIntentSeq atomic.Uint64

func takeCertIntent(domain string) uint64 {
	n := certIntentSeq.Add(1)
	certIntents.Store(domain, n)
	return n
}

func currentCertIntent(domain string) uint64 {
	v, _ := certIntents.Load(domain)
	if v == nil {
		return 0
	}
	return v.(uint64)
}

// yieldMu 串行化 HTTP-01 签发期间的 80 端口让位（stop→签发→start），避免并发续期交错启停。
var yieldMu sync.Mutex

// transientNetErr 瞬时传输层网络错误判定：只对这类错误自动重试 ACME 链路
// （目录抓取 / 账户注册 / 签发）。
// 国内服务器到 LE API 链路抖动实测（2026-12-15 真机：5 连请求 1 次整超时、其余
// 1.3~8s 高方差），challenge 常已被 LE 验证通过、只是回读 authz 的 POST 撞上
// lego 的 30s ResponseHeaderTimeout——重试即秒签。协议层拒绝（acme: error 的
// 限频/挑战拒收）不在此列，重试会撞限频。
func transientNetErr(err error) bool {
	if err == nil {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, s := range []string{
		"timeout awaiting response headers", "connection reset", "connection refused",
		"broken pipe", "tls handshake timeout", "i/o timeout", "no such host", "eof",
	} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// retryTransient ACME 链路瞬时网络抖动重试：最多 3 次尝试（间隔 5s/15s），仅
// transientNetErr 命中的错误重试。lego 客户端默认每请求 30s 头超时、2min 总超时，
// 三连全败即认为链路当下不可用，如实上抛（自动续期 2h 退避兜底）。
// 覆盖三处网络步：lego.NewClient 内部即急切抓取 ACME directory（api.New），
// 账户注册（Register/new-account），以及 Obtain——任一脱离重试都会让续期在
// 链路抖动时直接失败（v0.42.211 只包了 Obtain，directory 超时漏网）。
func retryTransient(step string, fn func() error) error {
	var err error
	for attempt := 1; ; attempt++ {
		err = fn()
		if err == nil || !transientNetErr(err) || attempt >= 3 {
			return err
		}
		backoff := 5 * time.Second
		if attempt == 2 {
			backoff = 15 * time.Second
		}
		slog.Warn("ACME 链路遇瞬时网络错误，稍后重试", "step", step, "attempt", attempt, "next_wait", backoff.String(), "err", err)
		time.Sleep(backoff)
	}
}

func obtainWithRetry(obtain func() (*certificate.Resource, error)) (*certificate.Resource, error) {
	var res *certificate.Resource
	err := retryTransient("obtain", func() error {
		var e error
		res, e = obtain()
		return e
	})
	return res, err
}

// issueDomains 申请证书（阻塞，HTTP-01 需 80 端口可达面板所在服务器）。
// ca 为空默认 Let's Encrypt；EAB（kid/hmac）仅注册新账户时使用，已注册账户自动忽略。
// challenge：http01（默认，占 80）/ tlsalpn01（占 443）/ dns01（仅域名，不支持 IP）。
// caDir 仅 ca=custom 时生效：自定义 ACME 目录 URL（签发时校验，续期沿用 meta.CADir）。
// IP 证书：仅 Let's Encrypt，强制 shortlived profile（短有效期 ~6 天），不支持 DNS 验证。
// panelTLS：面板 HTTPS 用证书（自动续期后回写面板证书文件）。
func (m *Module) issueDomains(ca string, domains []string, email string, staging bool, dns *dnsCfg, eabKid, eabHmac, challenge string, panelTLS bool, caDir, googleRelayToken string) (string, error) {
	// DNS-01 凭据不可用拦截：CLOUD-08 引用制 DNS-01 证书续期时账户凭据读取失败且
	// 无签发时快照，renewDnsCfg 返回 nil——不拦截会退化走 HTTP-01：泛域名 HTTP-01
	// 必败，且 nginx 80 让位白折腾。显式报错走续期失败通知 + 30 分钟退避重试。
	if challenge == "dns01" && (dns == nil || dns.Provider == "") {
		return "", fmt.Errorf("DNS-01 验证凭据不可用（账户凭据读取失败且无签发时快照），请检查「域名解析」模块账户")
	}
	// CLOUD-17：登记本次签发意图——同域并发/超时重试后，旧执行者发布前核验失败
	// 即放弃发布，迟到结果不再覆盖同域目录。
	primary := domains[0]
	intent := takeCertIntent(primary)
	spec := FindCA(ca)
	effDir, err := effectiveACMEDirectory(spec, staging, caDir)
	if err != nil {
		return "", err
	}
	relayToken := ""
	encryptedRelayToken := ""
	if isGoogleRelayDirectory(effDir) {
		relayToken = strings.TrimSpace(googleRelayToken)
		if relayToken == "" {
			return "", fmt.Errorf("Google ACME 网关令牌未填写，请在「SSL 证书 → 申请证书」中填写")
		}
		if m.googleRelayKeyErr != nil {
			return "", fmt.Errorf("Google ACME 网关令牌加密不可用，请检查面板数据目录权限")
		}
		encryptedRelayToken, err = encryptGoogleRelayToken(m.googleRelayKey, relayToken)
		if err != nil {
			return "", fmt.Errorf("加密 Google ACME 网关令牌失败")
		}
	}
	if requiresExternalAccountBinding(spec, effDir) && (strings.TrimSpace(eabKid) == "" || strings.TrimSpace(eabHmac) == "") {
		if isGoogleRelayDirectory(effDir) {
			return "", fmt.Errorf("Google ACME 需要填写 EAB KeyID 与 EAB HMAC Key")
		}
		return "", fmt.Errorf("%s 需要填写 EAB KeyID 与 EAB HMAC Key", spec.Name)
	}
	ipCert := hasIPCert(domains)
	if ipCert {
		if spec.ID != "letsencrypt" {
			return "", fmt.Errorf("IP 证书目前仅 Let's Encrypt 支持，请将 CA 切换为 Let's Encrypt")
		}
		if dns != nil && dns.Provider != "" {
			return "", fmt.Errorf("IP 证书不支持 DNS 验证，请使用 HTTP-01（80 端口）或 TLS-ALPN-01（443 端口）")
		}
	}
	// HTTP-01 挑战占 80：面板托管引擎运行中且直通配置就位 → 文件挑战（token
	// 由引擎对外服务，全程不停站——IP 证书 ~6 天一续，让位式停站不再发生）；
	// 否则退回让位路径（含自动续期）。文件挑战被验证方拒绝（直通未生效/引擎
	// 状态漂移）时，Obtain 后回退让位重试一次。
	useFileChallenge := false
	if dns == nil && challenge != "tlsalpn01" {
		if _, ok := m.http01Probe(); ok {
			useFileChallenge = true
		} else {
			yieldMu.Lock()
			restore := m.yieldAllWebServers()
			if restore != nil {
				defer func() {
					restore()
					yieldMu.Unlock()
				}()
			} else {
				yieldMu.Unlock()
			}
		}
	}
	// CLOUD-16：账户加载/注册/保存全程串行——并发首次创建会分叉账户身份
	//（仅在写 json 时加锁不能恢复已分叉的身份）；锁不含后续证书签发。
	acmeMu.Lock()
	u, err := m.ensureAccount(effDir, email, eabKid, eabHmac)
	if err != nil {
		acmeMu.Unlock()
		return "", err
	}
	cfg := lego.NewConfig(u)
	cfg.CADirURL = effDir
	// 自建/私有 ACME 服务常用私有根签发的 TLS 证书（step-ca 等），系统信任库
	// 不含其根——管理员显式配置的目录地址，跳过校验避免不可用（ACME 协议本身
	// 由 JWS 账户密钥与订单防篡改）。
	if spec.ID == "custom" && !isGoogleRelayDirectory(effDir) {
		if tr, ok := cfg.HTTPClient.Transport.(*http.Transport); ok {
			tr = tr.Clone()
			tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
			cfg.HTTPClient.Transport = tr
		}
	}
	if relayToken != "" {
		cfg.HTTPClient, err = withGoogleACMERelay(cfg.HTTPClient, relayToken)
		if err != nil {
			acmeMu.Unlock()
			return "", err
		}
	}
	// 证书私钥统一 RSA-4096：规避 P-256 潜在密码学安全风险（Chrome 拟自 2027-03-15 起
	// 不再信任 P-256 密钥的 CA 证书）。签发与自动续期共用本函数，一处即覆盖全部
	// ACME 路径（SSL 证书页 / 建站 DNS-01 / 面板 HTTPS 托管 / IP 证书）。
	cfg.Certificate.KeyType = certcrypto.RSA4096
	// LE 的 IP 证书拒绝 CSR 的 CommonName 含 IP（badCSR: "CSR contains IP address in
	// Common Name"，finalize 阶段才报、挑战已通过）——IP 证书置空 CN（IP 只进 SAN）；
	// 域名证书保持 CN=主域 不变，不影响存量签发。
	if ipCert {
		cfg.Certificate.DisableCommonName = true
	}
	var client *lego.Client
	// lego.NewClient 急切抓取 ACME directory（api.New），链路抖动时在此即失败，
	// 必须与 Obtain 同样享受瞬时网络重试（acmeMu 持锁段内重试：注册段本就全程串行）。
	err = retryTransient("new-client", func() error {
		var buildErr error
		client, buildErr = lego.NewClient(cfg)
		return buildErr
	})
	if err != nil {
		acmeMu.Unlock() // CLOUD-16 锁纪律：acmeMu 持锁段内任一 error return 必须先解锁——漏一次即永久锁死
		return "", err
	}
	// 挑战类型：dns01（支持泛域名，经 DNS 服务商 API）；http01（占 80）；tlsalpn01（占 443）
	if dns != nil && dns.Provider != "" {
		p, cleanup, err := dnsProvider(dns)
		if err != nil {
			acmeMu.Unlock()
			return "", err
		}
		if err := client.Challenge.SetDNS01Provider(p, dns01.AddRecursiveNameservers([]string{"119.29.29.29:53", "223.5.5.5:53"})); err != nil {
			cleanup()
			acmeMu.Unlock()
			return "", err
		}
		defer cleanup()
	} else if challenge == "tlsalpn01" {
		if err := client.Challenge.SetTLSALPN01Provider(tlsalpn01.NewProviderServer("", "443")); err != nil {
			acmeMu.Unlock()
			return "", err
		}
	} else {
		if useFileChallenge {
			if err := client.Challenge.SetHTTP01Provider(fileHTTP01Provider{root: m.acmeChallengeRoot()}); err != nil {
				acmeMu.Unlock()
				return "", err
			}
		} else if err := client.Challenge.SetHTTP01Provider(http01.NewProviderServer("", "80")); err != nil {
			acmeMu.Unlock()
			return "", err
		}
	}
	if u.reg == nil {
		// Register（new-account POST）同为网络步，纳入瞬时重试；首次尝试服务端
		// 已注册但响应超时时，重试的 Register 撞 "already exist" 由既有回退解析兜住。
		regErr := retryTransient("register", func() error {
			var reg *registration.Resource
			var regErr error
			if eabKid != "" && eabHmac != "" {
				reg, regErr = client.Registration.RegisterWithExternalAccountBinding(registration.RegisterEABOptions{
					TermsOfServiceAgreed: true, Kid: eabKid, HmacEncoded: eabHmac,
				})
			} else {
				reg, regErr = client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
			}
			if regErr != nil {
				// 密钥已注册过账户时改用解析
				if strings.Contains(strings.ToLower(regErr.Error()), "already exist") {
					if reg2, err2 := client.Registration.ResolveAccountByKey(); err2 == nil {
						reg = reg2
						regErr = nil
					}
				}
				if regErr != nil {
					return fmt.Errorf("ACME 注册失败: %w", regErr)
				}
			}
			u.reg = reg
			// CLOUD-16：注册资源保存失败必须传播——静默忽略会让调用方以为已持久化
			return m.saveAccount(effDir, u)
		})
		if regErr != nil {
			acmeMu.Unlock()
			return "", regErr
		}
	}
	acmeMu.Unlock()
	obtain := func() (*certificate.Resource, error) {
		return client.Certificate.Obtain(certificate.ObtainRequest{Domains: domains, Bundle: true,
			Profile: profileStr(ipCert)})
	}
	res, err := obtainWithRetry(obtain)
	if err != nil && useFileChallenge && !transientNetErr(err) && strings.Contains(err.Error(), "acme: error") {
		// 文件挑战被验证方拒绝（直通配置未生效/引擎状态漂移/防火墙等）：让位
		// 重试一次——临时停引擎 → 内置监听 80 签发 → 结束恢复。无运行引擎时
		// 直接以内置监听重试（80 空闲）。纯传输层网络错误不进让位：停站救不了
		// 链路抖动，obtainWithRetry 已重试过。
		slog.Warn("ACME HTTP-01 文件挑战签发失败，回退让位重试", "domains", strings.Join(domains, ","), "err", err)
		yieldMu.Lock()
		restore := m.yieldAllWebServers()
		if restore != nil {
			defer func() {
				restore()
				yieldMu.Unlock()
			}()
		} else {
			yieldMu.Unlock()
		}
		if serr := client.Challenge.SetHTTP01Provider(http01.NewProviderServer("", "80")); serr != nil {
			return "", serr
		}
		res, err = obtainWithRetry(obtain)
	}
	if err != nil {
		return "", fmt.Errorf("签发失败: %w", err)
	}
	// CLOUD-17：发布前意图核验——HTTP 等待已超时重试后，本次迟到结果不发布
	if currentCertIntent(primary) != intent {
		slog.Warn("证书签发结果因意图过期不发布（已有更新的签发请求）", "domain", primary, "ca", spec.ID)
		return "", fmt.Errorf("该域名的签发已被更新的请求取代，本次结果不发布")
	}
	meta := certMeta{Domains: domains, Source: "acme", Email: email, Staging: staging,
		CA: spec.ID, EABKid: eabKid, EABHmac: eabHmac, GoogleRelayToken: encryptedRelayToken, PanelTLS: panelTLS}
	if spec.ID == "custom" {
		meta.CADir = effDir // 自定义目录续期沿用（内置 CA 按 ID+staging 重解析）
	}
	if dns != nil && dns.Provider != "" {
		meta.Challenge = "dns01"
		meta.DNSProvider = dns.Provider
		meta.DNSAPIKey = dns.APIKey
		meta.DNSAPISecret = dns.APISecret
		meta.DNSFields = dns.Fields
		meta.DnsAccountID = dns.AccountID // CLOUD-08：账户引用（续期运行时取当前凭据）
	} else if challenge == "tlsalpn01" {
		meta.Challenge = "tlsalpn01"
	} else {
		meta.Challenge = "http01"
	}
	certDir, err := m.saveCert(primary, res.Certificate, res.PrivateKey, meta)
	if err != nil {
		return "", err
	}
	// 文件挑战不停站续期：引擎内存中仍是旧证书，重载引用该证书的站点引擎使
	// 新证书生效（无绑定站点时空操作；让位路径恢复时自然加载，此处幂等）
	if m.webReloadHook != nil {
		m.webReloadHook(filepath.Join(certDir, "fullchain.pem"))
	}
	// 面板 HTTPS 证书：续期出的新证书立即回写面板路径（TLS 握手按 mtime 动态加载，免重启）
	if meta.PanelTLS && m.panelHook != nil {
		// CLOUD-18：权威绑定核验——仅当前面板仍绑定该证书时才回写；历史托管
		// 标记（切换后残留）的迟到续期不得覆盖当前选择。绑定缺失时惰性迁移。
		bound := core.GetSetting(m.db, core.KPanelTLSBinding)
		if bound == "" {
			if found := m.PanelManagedCert(); found != nil && len(found.Domains) > 0 {
				core.SetSetting(m.db, core.KPanelTLSBinding, found.Domains[0])
				bound = found.Domains[0]
			}
		}
		if bound == "" || bound != primary {
			slog.Warn("证书带面板托管标记但权威绑定已变更，跳过面板回写（CLOUD-18）", "cert", primary, "bound", bound)
		} else {
			m.panelHook(res.Certificate, res.PrivateKey)
		}
	}
	slog.Info("证书签发成功", "ca", spec.ID, "domains", strings.Join(domains, ","), "staging", staging)
	return certDir, nil
}

func (m *Module) issue(c *gin.Context) {
	var req struct {
		Domains          []string          `binding:"required"`
		Email            string            `binding:"required,email"`
		Staging          bool              `json:"staging"`
		ProfileID        uint              `json:"profile_id"` // 可选：引用已保存的 ACME 配置，缺省凭据从服务端密文读取
		CA               string            `json:"ca"`         // letsencrypt（默认）| zerossl | google | sslcom | litessl | custom
		CADir            string            `json:"ca_dir"`     // ca=custom 时的 ACME 目录 URL
		EABKid           string            `json:"eab_kid"`
		EABHmac          string            `json:"eab_hmac"`
		GoogleRelayToken string            `json:"google_relay_token"`
		Challenge        string            `json:"challenge"` // http01（默认，占 80）| tlsalpn01（占 443）| dns01（不支持 IP）
		DNSProvider      string            `json:"dns_provider"`
		DNSAPIKey        string            `json:"dns_api_key"`
		DNSAPISecret     string            `json:"dns_api_secret"`
		DNSFields        map[string]string `json:"dns_fields"`
		DNSAccountID     uint              `json:"dns_account_id"` // 引用「域名解析」模块账户（CLOUD-08），优先于手填凭据
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if req.ProfileID > 0 {
		prof, storedHmac, storedRelay, err := m.resolveProfileSecrets(req.ProfileID, req.CA, req.CADir)
		if err != nil {
			core.Err(c, 400, err.Error())
			return
		}
		if prof != nil {
			if strings.TrimSpace(req.CA) == "" {
				req.CA = prof.CA
			}
			if req.CA == "custom" && strings.TrimSpace(req.CADir) == "" {
				req.CADir = prof.CADir
			}
			if strings.TrimSpace(req.EABKid) == "" && req.CA == prof.CA {
				req.EABKid = prof.EABKid
			}
			if strings.TrimSpace(req.EABHmac) == "" && storedHmac != "" {
				req.EABHmac = storedHmac
			}
			if strings.TrimSpace(req.GoogleRelayToken) == "" && storedRelay != "" {
				req.GoogleRelayToken = storedRelay
			}
		}
	}
	caSpec := FindCA(req.CA)
	effDir, err := effectiveACMEDirectory(caSpec, req.Staging, req.CADir)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	googleRelay := isGoogleRelayDirectory(effDir)
	if googleRelay && strings.TrimSpace(req.GoogleRelayToken) == "" {
		core.Err(c, 400, "Google ACME 网关令牌未填写，请在「SSL 证书 → 申请证书」中填写")
		return
	}
	if requiresExternalAccountBinding(caSpec, effDir) && (strings.TrimSpace(req.EABKid) == "" || strings.TrimSpace(req.EABHmac) == "") {
		if googleRelay {
			core.Err(c, 400, "Google ACME 需要填写 EAB KeyID 与 EAB HMAC Key")
			return
		}
		core.Err(c, 400, caSpec.Name+" 需要填写 EAB KeyID 与 EAB HMAC Key（"+caSpec.Doc+"）")
		return
	}
	if req.EABKid != "" && req.EABHmac != "" {
		if err := decodeEABHmac(req.EABHmac); err != nil {
			core.Err(c, 400, err.Error())
			return
		}
	}
	// IP 证书前置校验：仅 LE、仅 http01/tlsalpn01（签发时双重校验，提前给出明确提示）
	if hasIPCert(req.Domains) {
		if caSpec.ID != "letsencrypt" {
			core.Err(c, 400, "IP 证书目前仅 Let's Encrypt 支持，请将 CA 切换为 Let's Encrypt")
			return
		}
		if req.Challenge == "dns01" {
			core.Err(c, 400, "IP 证书不支持 DNS 验证，请使用 HTTP-01（80 端口）或 TLS-ALPN-01（443 端口）")
			return
		}
	}
	for i := range req.Domains {
		req.Domains[i] = strings.ToLower(strings.TrimSpace(req.Domains[i]))
	}
	if err := validDomains(req.Domains); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Minute)
	defer cancel()
	done := make(chan struct{})
	var dir string
	var issueErr error
	// DNS-01 凭据在进签发 goroutine 前组装：账户引用读取失败可立即 400 反馈，
	// 不必等挑战流程走完才报错。
	var dns *dnsCfg
	if req.Challenge == `dns01` {
		if req.DNSAccountID > 0 {
			// CLOUD-08 引用制：凭据运行时取自「域名解析」模块账户（签发不落盘，
			// meta 记录 DnsAccountID——账户轮换密钥后自动续期仍取当前凭据）。
			var derr error
			if dns, derr = m.dnsCfgFromAccount(req.DNSAccountID); derr != nil {
				core.Err(c, 400, derr.Error())
				return
			}
		} else {
			dns = &dnsCfg{Provider: req.DNSProvider, APIKey: req.DNSAPIKey, APISecret: req.DNSAPISecret, Fields: req.DNSFields}
		}
	}
	go func() {
		defer close(done)
		dir, issueErr = m.issueDomains(req.CA, req.Domains, req.Email, req.Staging, dns, req.EABKid, req.EABHmac, req.Challenge, false, req.CADir, req.GoogleRelayToken)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		core.Err(c, 500, "签发超时")
		return
	}
	if issueErr != nil {
		core.Err(c, 500, issueErr.Error())
		return
	}
	if req.ProfileID > 0 {
		m.touchProfileUsed(req.ProfileID)
	}
	core.OK(c, gin.H{"domain": req.Domains[0], "dir": absPath(dir)})
}

// ---- 建站自动签发（复用域名解析模块账户，DNS-01 验证） ----

// dnsAccountToLego 「域名解析」模块账户凭据 → lego DNS 服务商（重叠厂商键名映射，
// 对齐 cert 模块 dnsSpec.Fields 键名）。仅签发期间注入进程环境，凭据不落盘。
func dnsAccountToLego(provider string, f map[string]string) (string, map[string]string, error) {
	g := func(k string) string { return strings.TrimSpace(f[k]) }
	switch provider {
	case "aliyun":
		return "alidns", map[string]string{"api_key": g("access_key"), "api_secret": g("secret_key")}, nil
	case "tencentcloud":
		return "tencentcloud", map[string]string{"secret_id": g("secret_id"), "secret_key": g("secret_key")}, nil
	case "huaweicloud":
		m := map[string]string{"access_key": g("access_key"), "secret_key": g("secret_key")}
		if v := g("region"); v != "" {
			m["region"] = v
		} else {
			m["region"] = "cn-north-4" // lego 华为云 provider 必填 region（缺省报 HUAWEICLOUD_REGION missing），与解析模块默认一致
		}
		return "huaweicloud", m, nil
	case "baiducloud":
		return "baiducloud", map[string]string{"access_key": g("access_key"), "secret_key": g("secret_key")}, nil
	case "volcengine":
		return "volcengine", map[string]string{"access_key": g("access_key"), "secret_key": g("secret_key")}, nil
	case "cloudflare":
		return "cloudflare", map[string]string{"api_token": g("api_token")}, nil
	case "route53":
		m := map[string]string{"access_key": g("access_key"), "secret_key": g("secret_key")}
		if v := g("region"); v != "" {
			m["region"] = v
		}
		return "route53", m, nil
	case "azure":
		return "azuredns", map[string]string{
			"tenant_id": g("tenant_id"), "client_id": g("client_id"),
			"client_secret": g("client_secret"), "subscription_id": g("subscription_id"),
		}, nil
	}
	return "", nil, fmt.Errorf("DNS 服务商 %s 暂不支持证书自动签发（京东云等可在「SSL 证书」页手动签发）", provider)
}

// dnsCfgFromAccount 按「域名解析」模块账户 ID 组装 DNS-01 凭据（CLOUD-08 引用制）：
// 运行时解密账户当前凭据并映射为 lego 服务商；dnsCfg 携带账户引用（meta 记录
// DnsAccountID），后续自动续期仍运行时取凭据——账户轮换密钥后继续可用，
// 无需在证书侧重新配置。凭据不落盘、不回传前端。
func (m *Module) dnsCfgFromAccount(accountID uint) (*dnsCfg, error) {
	providerID, fields, err := dnsm.New(m.db, "").AccountCredentials(accountID)
	if err != nil {
		return nil, fmt.Errorf("读取 DNS 账户失败: %w", err)
	}
	legoID, vals, err := dnsAccountToLego(providerID, fields)
	if err != nil {
		return nil, err
	}
	return &dnsCfg{Provider: legoID, Fields: vals, AccountID: accountID}, nil
}

// issueTask 建站自动签发的后台任务登记（3.4）：页面等待超时后签发继续在
// 后台执行，任务号可查询状态与产物目录——前端超时后按任务号续查，
// 签发完成后绑定（不重复发起同域签发）。
type issueTask struct {
	ID        string    `json:"task"`
	Status    string    `json:"status"` // running | success | failed
	Domains   []string  `json:"domains"`
	Dir       string    `json:"dir,omitempty"`
	Err       string    `json:"err,omitempty"`
	StartedAt time.Time `json:"started_at"`
	Done      chan struct{}
}

var issueTasks sync.Map // taskID → *issueTask

// dispatchIssueTask 启动后台签发任务并登记。runner 参数化（生产=真实
// issueDomains 调用，测试=可控函数模拟超时/失败）；完成（无论成败）更新状态。
func (m *Module) dispatchIssueTask(runner func() (string, error), domains []string) *issueTask {
	t := &issueTask{
		ID: fmt.Sprintf("iss-%d", time.Now().UnixNano()), Status: "running",
		Domains: domains, StartedAt: time.Now(), Done: make(chan struct{}),
	}
	issueTasks.Store(t.ID, t)
	go func() {
		defer close(t.Done)
		dir, err := runner()
		if err != nil {
			t.Err = err.Error()
			t.Status = "failed"
			return
		}
		t.Dir = dir
		t.Status = "success"
	}()
	return t
}

// issueStatus 建站自动签发任务状态查询（3.4）：running/success/failed，
// 成功时返回证书目录供前端绑定；任务不存在（重启后）返回 404——
// 前端据此提示到证书列表人工确认。
func (m *Module) issueStatus(c *gin.Context) {
	v, ok := issueTasks.Load(c.Param("task"))
	if !ok {
		core.Err(c, 404, "任务不存在（面板可能已重启），请在证书列表查看签发结果")
		return
	}
	t := v.(*issueTask)
	core.OK(c, gin.H{"task": t.ID, "status": t.Status, "domains": t.Domains, "dir": t.Dir, "err": t.Err})
}

// issueAccount 建站流程自动签发：用「域名解析」模块的 DNS 账户凭据走 DNS-01 验证申请
// Let's Encrypt 证书——不占 80/443（nginx 不停机）、支持泛域名、与接入方式无关
// （CDN 加速下域名解析指向 CDN 也同样可用）。签发后凭据存 certMeta 供自动续期沿用。
// 3.4：页面等待超时（5 分钟）转后台任务并返回任务号——签发继续执行、结果可查询，
// 不再"继续签发但无人跟踪"；及时完成仍返回目录（旧契约不变）。
func (m *Module) issueAccount(c *gin.Context) {
	var req struct {
		Domains      []string `binding:"required"`
		Email        string   `json:"email"`
		DnsAccountID uint     `json:"dns_account_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	var domains []string
	for _, d := range req.Domains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" || net.ParseIP(d) != nil {
			continue // DNS-01 不支持 IP 记录（IP 证书仅 HTTP-01/TLS-ALPN-01）
		}
		domains = append(domains, d)
	}
	if len(domains) == 0 {
		core.Err(c, 400, "没有可签发的域名（DNS 验证不支持 IP，泛域名请写 *.example.com）")
		return
	}
	if err := validDomains(domains); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	// CLOUD-08：dnsCfg 携带账户引用（meta 记录 DnsAccountID，续期运行时取当前凭据）
	dns, err := m.dnsCfgFromAccount(req.DnsAccountID)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	// 3.4：签发转入可查询的后台任务——及时完成返回目录（旧契约），页面等待
	// 超时返回任务号（签发继续，前端按任务号续查状态，不重复发起签发）。
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Minute)
	defer cancel()
	task := m.dispatchIssueTask(func() (string, error) {
		return m.issueDomains("letsencrypt", domains, strings.TrimSpace(req.Email), false, dns, "", "", "dns01", false, "", "")
	}, domains)
	select {
	case <-task.Done:
		if task.Status == "failed" {
			core.Err(c, 500, task.Err)
			return
		}
		core.OK(c, gin.H{"domain": domains[0], "dir": absPath(task.Dir), "domains": domains})
	case <-ctx.Done():
		core.OK(c, gin.H{"status": "accepted", "task": task.ID, "domains": domains,
			"message": "签发已受理并转入后台继续执行（DNS 记录生效较慢时可能延迟数分钟），请稍后按任务号查询状态；请勿重复发起同域签发"})
		return
	}
}

// ---- 到期监控与自动续期 ----

// 续期节流常量：成功续期后 24h 内不再尝试（防 ACME 速率限制）；失败退避 2h 后
// 随下一轮巡检重试；失败通知 24h 去重。巡检每 1 小时一轮（短有效期 IP 证书
// ≈6 天在剩 4 天即触发，1h 粒度足够）。状态持久化在 renew-state.json，重启不丢。
const (
	renewSuccessDedup = 24 * time.Hour
	renewFailureRetry = 2 * time.Hour
	renewNotifyDedup  = 24 * time.Hour
)

// renewDnsCfg 续期凭据解析（CLOUD-08）：优先按 meta.DnsAccountID 引用运行时取
// 「域名解析」模块当前凭据（账户轮换后继续可用）；引用缺失/读取失败回退签发时
// 快照（存量证书兼容，续期不中断）。返回 nil 表示非 DNS-01 续期。
func (m *Module) renewDnsCfg(meta certMeta) *dnsCfg {
	if meta.DnsAccountID > 0 {
		dm := dnsm.New(m.db, "")
		providerID, fields, err := dm.AccountCredentials(meta.DnsAccountID)
		if err == nil {
			if legoID, vals, lerr := dnsAccountToLego(providerID, fields); lerr == nil {
				return &dnsCfg{Provider: legoID, Fields: vals, AccountID: meta.DnsAccountID}
			}
		}
		slog.Warn("续期按账户引用取当前凭据失败，回退签发时快照", "account", meta.DnsAccountID, "err", err)
	}
	// 存量证书（仅快照）或引用失效：回退快照字段
	if meta.DNSProvider == "" {
		return nil
	}
	return &dnsCfg{Provider: meta.DNSProvider, APIKey: meta.DNSAPIKey, APISecret: meta.DNSAPISecret, Fields: meta.DNSFields}
}

// renewThresholdDays N13：续期阈值随有效期缩放——普通证书剩余 ≤30 天续期；短有效期
// 证书（如 IP 证书 ≈6 天）按有效期的 2/3（至少 1 天）触发，避免签完即处于"待续期"状态。
func renewThresholdDays(info Info) int {
	const fixed = 30
	if info.NotBefore.IsZero() || !info.NotAfter.After(info.NotBefore) {
		return fixed
	}
	lifetime := info.NotAfter.Sub(info.NotBefore)
	if d := int(lifetime.Hours() * 2 / 3 / 24); d > 0 && d < fixed {
		return d
	}
	return fixed
}

// needsRenew ACME 托管证书续期判定：剩余天数**低于或等于**阈值即触发。
// 此前为严格小于（<）：DaysLeft 是整数天数截断，剩 4 天整恰好等于 IP 证书
// 2/3 阈值时不满足 <，整个"剩 4 天"窗口（一天、4 轮巡检）都空转，拖到剩
// 3 天才续——即截图报障"剩 4 天没自动续"的根因。口径为 ≤阈值即续。
func needsRenew(info Info) bool {
	return info.DaysLeft <= renewThresholdDays(info) && info.DaysLeft > -30
}

// renewDomains 按证书元数据执行一次续期签发（自动续期与手动续期共用）。
// 存量证书 meta.Domains 可能为空（旧版 IP 证书），回退证书 SAN 全集。
func (m *Module) renewDomains(info Info, meta certMeta) (string, error) {
	domains := meta.Domains
	if len(domains) == 0 {
		domains = info.Domains
	}
	if len(domains) == 0 {
		return "", fmt.Errorf("证书元数据缺少域名，无法续期")
	}
	var dns *dnsCfg
	if meta.DNSProvider != "" || meta.DnsAccountID > 0 {
		dns = m.renewDnsCfg(meta)
	}
	effDir, err := effectiveACMEDirectory(FindCA(meta.CA), meta.Staging, meta.CADir)
	if err != nil {
		return "", err
	}
	relayToken := ""
	if isGoogleRelayDirectory(effDir) {
		if m.googleRelayKeyErr != nil || meta.GoogleRelayToken == "" {
			return "", fmt.Errorf("Google ACME 网关令牌不可用，请在「SSL 证书」页重新签发并填写网关令牌")
		}
		relayToken, err = decryptGoogleRelayToken(m.googleRelayKey, meta.GoogleRelayToken)
		if err != nil || relayToken == "" {
			return "", fmt.Errorf("Google ACME 网关令牌无法读取，请在「SSL 证书」页重新签发并填写网关令牌")
		}
	}
	return m.issueDomains(meta.CA, domains, meta.Email, meta.Staging, dns, meta.EABKid, meta.EABHmac, meta.Challenge, meta.PanelTLS, meta.CADir, relayToken)
}

// tryRenew 对单张 ACME 证书做一次续期尝试（带状态持久化与节流）。
// attempted=false 表示被节流跳过；err 非空表示尝试了但失败。
// force=true 供手动续期使用：用户显式点击即明确意图，绕过成功去重与失败退避
// （否则节流窗口内的手动续期会"假成功"——未尝试却返回成功提示）。
// 不持按域锁进入签发：saveCert 内部自带 lockDomain（不可重入），并发手动+
// 自动续期由 certIntents 语义收敛（新意图覆盖旧结果）；状态文件为 tmp+rename
// 原子写，并发写互不损坏。
func (m *Module) tryRenew(info Info, meta certMeta, force bool) (attempted bool, err error) {
	dir := filepath.Join(m.certsDir(), info.Domain)
	st := readRenewState(dir)
	now := time.Now()
	if !st.LastAttempt.IsZero() {
		backoff := renewSuccessDedup
		if st.LastError != "" {
			backoff = renewFailureRetry
		}
		if now.Sub(st.LastAttempt) < backoff {
			if force {
				slog.Info("手动续期绕过节流（退避期内显式重试）", "domain", info.Domain,
					"last_attempt", st.LastAttempt.Format("15:04:05"), "last_error", st.LastError)
			} else {
				if st.LastError != "" {
					slog.Info("证书续期处于失败退避期，本轮跳过", "domain", info.Domain,
						"next_retry", st.LastAttempt.Add(backoff).Format("15:04:05"))
				}
				return false, nil
			}
		}
	}
	st.LastAttempt = now
	writeRenewState(dir, st)
	slog.Info("证书即将到期，尝试自动续期", "domain", info.Domain, "days_left", info.DaysLeft)
	if _, err := m.renewDomains(info, meta); err != nil {
		st.LastError = err.Error()
		// 失败通知 24h 去重，避免每轮巡检重复推送
		shouldNotify := st.LastNotified.IsZero() || now.Sub(st.LastNotified) >= renewNotifyDedup
		if shouldNotify {
			st.LastNotified = now
		}
		writeRenewState(dir, st)
		if shouldNotify {
			notify.Send(m.db, "证书续期失败: "+info.Domain,
				fmt.Sprintf("域名 %s 证书剩余 %d 天，自动续期失败: %v（2 小时后自动重试）", info.Domain, info.DaysLeft, err))
		}
		return true, err
	}
	st.LastError = ""
	st.LastSuccess = now
	writeRenewState(dir, st)
	slog.Info("证书自动续期成功", "domain", info.Domain, "days_left", info.DaysLeft)
	return true, nil
}

func (m *Module) checkExpiry() {
	infos, metas := m.scan()
	for i, info := range infos {
		meta := metas[i]
		switch {
		case meta.Source == "acme" && needsRenew(info):
			if _, err := m.tryRenew(info, meta, false); err != nil {
				slog.Warn("证书自动续期失败", "domain", info.Domain, "err", err)
			}
		case info.DaysLeft <= 15 && info.DaysLeft > -15:
			if last, ok := m.alerted[info.Domain]; ok && time.Since(last) < 7*24*time.Hour {
				continue
			}
			m.alerted[info.Domain] = time.Now()
			notify.Send(m.db, "证书即将到期: "+info.Domain,
				fmt.Sprintf("域名 %s 证书将于 %s 到期（剩余 %d 天），请及时更新", info.Domain,
					info.NotAfter.Format("2006-01-02"), info.DaysLeft))
		}
	}
}

// renew POST /certs/:domain/renew：手动立即续期（复用签发元数据与凭据引用）。
// force=true 绕过节流——面板按钮点下去必须是真实尝试；失败如实带原因返回。
// 与自动续期共用 tryRenew 的状态记录。
func (m *Module) renew(c *gin.Context) {
	domain := c.Param("domain")
	dir := filepath.Join(m.certsDir(), filepath.Clean("/"+domain))
	if dir == m.certsDir() || !strings.HasPrefix(dir, m.certsDir()) {
		core.Err(c, 400, "非法证书名")
		return
	}
	var meta certMeta
	if raw, err := os.ReadFile(filepath.Join(dir, "meta.json")); err != nil {
		core.Err(c, 404, "证书不存在: "+domain)
		return
	} else if json.Unmarshal(raw, &meta) != nil {
		core.Err(c, 400, "证书元数据损坏")
		return
	}
	if meta.Source != "acme" {
		core.Err(c, 400, "仅 ACME 签发的证书支持续期（上传证书请重新上传或换用 ACME 签发）")
		return
	}
	for _, info := range func() []Info { items, _ := m.scan(); return items }() {
		if info.Domain == domain {
			if _, err := m.tryRenew(info, meta, true); err != nil {
				core.Err(c, 500, err.Error())
				return
			}
			core.OK(c, gin.H{"domain": domain, "dir": absPath(dir)})
			return
		}
	}
	core.Err(c, 404, "证书不存在: "+domain)
}

// ---- 签发环境预检 ----

// preflightPort 一个挑战端口的本机可用性。
type preflightPort struct {
	Free        bool   `json:"free"`                   // 本机可绑定（挑战能直接监听）
	EngineLabel string `json:"engine_label,omitempty"` // 被占时若是已知 Web 引擎
	Yieldable   bool   `json:"yieldable"`              // 被占时签发流程可自动让位（临时停引擎）
	// FileChallenge 被面板托管引擎占用且 ACME 直通配置就位：80 端口挑战经
	// 引擎 catch-all 直通服务（token 文件），不停站。
	FileChallenge bool `json:"file_challenge,omitempty"`
}

// preflightDomain 单个域名/IP 的预检结论。
type preflightDomain struct {
	Domain           string   `json:"domain"`
	IsIP             bool     `json:"is_ip"`
	Private          bool     `json:"private,omitempty"`            // 内网/保留地址（无法签公网证书）
	Resolves         bool     `json:"resolves,omitempty"`           // 域名可解析
	ResolvedAddrs    []string `json:"resolved_addrs,omitempty"`     // 解析结果
	ResolvesToServer bool     `json:"resolves_to_server,omitempty"` // 解析指向本服务器公网 IP
	Warning          string   `json:"warning,omitempty"`
}

// preflightReport 预检报告（前端申请抽屉的环境检测卡）。
type preflightReport struct {
	PublicIPs []string                 `json:"public_ips"`
	Ports     map[string]preflightPort `json:"ports"` // key: "80" | "443"
	Domains   []preflightDomain        `json:"domains"`
}

// probePort 本机端口绑定探测：可绑定 → 挑战可直接监听；被占时尝试归属到已知
// Web 引擎（引擎运行中即视为占用者——nginx/caddy/apache 默认监听 80/443：
// 80 挑战可经文件直通或让位，443 仅可让位）。无法归属的占用者不可让位，
// HTTP-01/TLS-ALPN-01 会失败。
func (m *Module) probePort(port string) preflightPort {
	ln, err := net.Listen("tcp", ":"+port)
	if err == nil {
		_ = ln.Close()
		return preflightPort{Free: true, Yieldable: true}
	}
	for _, e := range websrv.List() {
		if !e.Installed() {
			continue
		}
		if running, known := e.Active(); known && running {
			p := preflightPort{Free: false, EngineLabel: e.Label, Yieldable: true}
			if port == "80" && m.acmeConfExists(e) {
				p.FileChallenge = true
			}
			return p
		}
	}
	return preflightPort{Free: false, Yieldable: false}
}

// isPrivateIP 内网/回环/链路本地/未指定地址（这些不能签发公网证书）。
func isPrivateIP(ip net.IP) bool {
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
}

// buildPreflight 组装预检报告：公网 IP、80/443 端口占用、逐域解析校验。
// 域名解析并行执行（单域 3s 超时，总体 6s 封顶），不阻塞前端抽屉打开。
func (m *Module) buildPreflight(domains []string) preflightReport {
	rep := preflightReport{Ports: map[string]preflightPort{"80": m.probePort("80"), "443": m.probePort("443")}}
	for _, ip := range selfcert.PublicIPs() {
		rep.PublicIPs = append(rep.PublicIPs, ip.String())
	}
	serverIPs := map[string]bool{}
	for _, ip := range rep.PublicIPs {
		serverIPs[ip] = true
	}
	for _, d := range domains {
		d = strings.ToLower(strings.TrimSpace(d))
		if d == "" {
			continue
		}
		pd := preflightDomain{Domain: d}
		if ip := net.ParseIP(d); ip != nil {
			pd.IsIP = true
			if isPrivateIP(ip) {
				pd.Private = true
				pd.Warning = "内网/保留地址无法签发公网证书，请填写服务器公网 IP"
			} else {
				pd.Warning = "IP 证书：Let's Encrypt shortlived 短有效期（约 6 天），到期前自动续期；仅支持 HTTP-01/TLS-ALPN-01"
			}
			rep.Domains = append(rep.Domains, pd)
			continue
		}
		if !domainRe.MatchString(d) {
			pd.Warning = "域名格式非法"
			rep.Domains = append(rep.Domains, pd)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		addrs, err := net.DefaultResolver.LookupHost(ctx, d)
		cancel()
		if err != nil || len(addrs) == 0 {
			pd.Warning = "域名当前无法解析（DNS 未生效或无记录）；HTTP-01/TLS-ALPN-01 需域名解析到本服务器，DNS-01 不受影响"
		} else {
			pd.Resolves = true
			pd.ResolvedAddrs = addrs
			for _, a := range addrs {
				if serverIPs[a] {
					pd.ResolvesToServer = true
					break
				}
			}
			if !pd.ResolvesToServer {
				pd.Warning = fmt.Sprintf("域名解析到 %s，未指向本服务器公网 IP（%s）——HTTP-01/TLS-ALPN-01 可能失败（经 CDN/代理接入时请改用 DNS-01）",
					strings.Join(addrs, "、"), strings.Join(rep.PublicIPs, "、"))
			}
		}
		rep.Domains = append(rep.Domains, pd)
	}
	return rep
}

func (m *Module) preflight(c *gin.Context) {
	var req struct {
		Domains []string `json:"domains"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	core.OK(c, m.buildPreflight(req.Domains))
}
