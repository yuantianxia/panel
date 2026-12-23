package cert

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/core"
)

type AcmeProfile struct {
	ID                  uint       `gorm:"primaryKey" json:"id"`
	Name                string     `gorm:"size:128;not null" json:"name"`
	CA                  string     `gorm:"size:32;not null" json:"ca"`
	CADir               string     `gorm:"size:512" json:"ca_dir"`
	Email               string     `gorm:"size:256" json:"email"`
	EABKid              string     `gorm:"size:256" json:"eab_kid"`
	EABHmacEnc          string     `gorm:"size:2048" json:"-"`
	RelayTokenEnc       string     `gorm:"size:2048" json:"-"`
	DefaultChallenge    string     `gorm:"size:24" json:"default_challenge"`
	DefaultDNSAccountID uint       `json:"default_dns_account_id"`
	Staging             bool       `json:"staging"`
	IsDefault           bool       `json:"is_default"`
	LastUsedAt          *time.Time `json:"last_used_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

func (AcmeProfile) TableName() string { return "acme_profiles" }

type AcmeProfileView struct {
	ID                  uint       `json:"id"`
	Name                string     `json:"name"`
	CA                  string     `json:"ca"`
	CADir               string     `json:"ca_dir"`
	Email               string     `json:"email"`
	EABKid              string     `json:"eab_kid"`
	HasEABHmac          bool       `json:"has_eab_hmac"`
	HasRelayToken       bool       `json:"has_relay_token"`
	DefaultChallenge    string     `json:"default_challenge"`
	DefaultDNSAccountID uint       `json:"default_dns_account_id"`
	Staging             bool       `json:"staging"`
	IsDefault           bool       `json:"is_default"`
	LastUsedAt          *time.Time `json:"last_used_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

func (p AcmeProfile) toView() AcmeProfileView {
	return AcmeProfileView{
		ID:                  p.ID,
		Name:                p.Name,
		CA:                  p.CA,
		CADir:               p.CADir,
		Email:               p.Email,
		EABKid:              p.EABKid,
		HasEABHmac:          p.EABHmacEnc != "",
		HasRelayToken:       p.RelayTokenEnc != "",
		DefaultChallenge:    p.DefaultChallenge,
		DefaultDNSAccountID: p.DefaultDNSAccountID,
		Staging:             p.Staging,
		IsDefault:           p.IsDefault,
		LastUsedAt:          p.LastUsedAt,
		CreatedAt:           p.CreatedAt,
		UpdatedAt:           p.UpdatedAt,
	}
}

func (m *Module) ensureProfileSchema() {
	if m.db == nil {
		return
	}
	if err := m.db.AutoMigrate(&AcmeProfile{}); err != nil {
		slog.Warn("ACME 配置表迁移失败", "err", err)
	}
}

func (m *Module) sealProfileSecret(plain string) (string, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return "", nil
	}
	if m.googleRelayKeyErr != nil || len(m.googleRelayKey) == 0 {
		return "", fmt.Errorf("加密密钥未就绪，无法保存敏感凭据")
	}
	return encryptGoogleRelayToken(m.googleRelayKey, plain)
}

func (m *Module) openProfileSecret(sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	if m.googleRelayKeyErr != nil || len(m.googleRelayKey) == 0 {
		return "", fmt.Errorf("加密密钥未就绪，无法读取已保存凭据")
	}
	return decryptGoogleRelayToken(m.googleRelayKey, sealed)
}

func normalizeDirKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return strings.ToLower(raw)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	if len(u.Path) > 1 {
		u.Path = strings.TrimRight(u.Path, "/")
	}
	if isGoogleRelayDirectory(u.String()) {
		return googleRelayOrigin + "/google"
	}
	return u.String()
}

func isValidCAID(id string) bool {
	for i := range CA_PROVIDERS {
		if CA_PROVIDERS[i].ID == id {
			return true
		}
	}
	return false
}

func isValidChallenge(ch string) bool {
	return ch == "" || ch == "http01" || ch == "tlsalpn01" || ch == "dns01"
}

type acmeProfileReq struct {
	Name                string `json:"name"`
	CA                  string `json:"ca"`
	CADir               string `json:"ca_dir"`
	Email               string `json:"email"`
	EABKid              string `json:"eab_kid"`
	EABHmac             string `json:"eab_hmac"`
	GoogleRelayToken    string `json:"google_relay_token"`
	ClearEABHmac        bool   `json:"clear_eab_hmac"`
	ClearRelayToken     bool   `json:"clear_relay_token"`
	DefaultChallenge    string `json:"default_challenge"`
	DefaultDNSAccountID uint   `json:"default_dns_account_id"`
	Staging             bool   `json:"staging"`
	IsDefault           bool   `json:"is_default"`
}

func validateProfileReq(req *acmeProfileReq) error {
	req.Name = strings.TrimSpace(req.Name)
	req.CA = strings.TrimSpace(req.CA)
	req.CADir = strings.TrimSpace(req.CADir)
	req.Email = strings.TrimSpace(req.Email)
	req.EABKid = strings.TrimSpace(req.EABKid)
	req.EABHmac = strings.TrimSpace(req.EABHmac)
	req.GoogleRelayToken = strings.TrimSpace(req.GoogleRelayToken)
	req.DefaultChallenge = strings.TrimSpace(req.DefaultChallenge)

	if req.Name == "" {
		return errors.New("请填写配置名称")
	}
	if len([]rune(req.Name)) > 64 {
		return errors.New("配置名称不能超过 64 个字符")
	}
	if req.CA == "" {
		req.CA = "custom"
	}
	if !isValidCAID(req.CA) {
		return fmt.Errorf("不支持的 CA 类型: %s", req.CA)
	}
	spec := FindCA(req.CA)
	if req.CA == "custom" {
		if err := validateCADir(req.CADir); err != nil {
			return err
		}
	} else {
		req.CADir = ""
	}
	if spec.DirStage == "" {
		req.Staging = false
	}
	if req.EABHmac != "" {
		if err := decodeEABHmac(req.EABHmac); err != nil {
			return err
		}
	}
	if !isValidChallenge(req.DefaultChallenge) {
		return fmt.Errorf("不支持的校验方式: %s", req.DefaultChallenge)
	}
	if req.DefaultChallenge != "dns01" {
		req.DefaultDNSAccountID = 0
	}
	return nil
}

func (m *Module) listAcmeProfiles(c *gin.Context) {
	if m.db == nil {
		core.OK(c, []AcmeProfileView{})
		return
	}
	var rows []AcmeProfile
	if err := m.db.Order("is_default DESC, last_used_at DESC, updated_at DESC, id DESC").Find(&rows).Error; err != nil {
		core.Err(c, 500, "读取 ACME 配置失败: "+err.Error())
		return
	}
	out := make([]AcmeProfileView, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toView())
	}
	core.OK(c, out)
}

func (m *Module) createAcmeProfile(c *gin.Context) {
	if m.db == nil {
		core.Err(c, 500, "数据库未就绪")
		return
	}
	var req acmeProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if err := validateProfileReq(&req); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	hmacEnc, err := m.sealProfileSecret(req.EABHmac)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	relayEnc, err := m.sealProfileSecret(req.GoogleRelayToken)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}

	row := AcmeProfile{
		Name:                req.Name,
		CA:                  req.CA,
		CADir:               req.CADir,
		Email:               req.Email,
		EABKid:              req.EABKid,
		EABHmacEnc:          hmacEnc,
		RelayTokenEnc:       relayEnc,
		DefaultChallenge:    req.DefaultChallenge,
		DefaultDNSAccountID: req.DefaultDNSAccountID,
		Staging:             req.Staging,
		IsDefault:           req.IsDefault,
	}
	err = m.db.Transaction(func(tx *gorm.DB) error {
		if row.IsDefault {
			if err := tx.Model(&AcmeProfile{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&row).Error
	})
	if err != nil {
		core.Err(c, 500, "保存 ACME 配置失败: "+err.Error())
		return
	}
	core.OK(c, row.toView())
}

func (m *Module) updateAcmeProfile(c *gin.Context) {
	if m.db == nil {
		core.Err(c, 500, "数据库未就绪")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		core.Err(c, 400, "无效的配置 ID")
		return
	}
	var existing AcmeProfile
	if err := m.db.First(&existing, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			core.Err(c, 404, "ACME 配置不存在")
			return
		}
		core.Err(c, 500, "读取配置失败: "+err.Error())
		return
	}
	var req acmeProfileReq
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if err := validateProfileReq(&req); err != nil {
		core.Err(c, 400, err.Error())
		return
	}

	existing.Name = req.Name
	existing.CA = req.CA
	existing.CADir = req.CADir
	existing.Email = req.Email
	existing.EABKid = req.EABKid
	existing.DefaultChallenge = req.DefaultChallenge
	existing.DefaultDNSAccountID = req.DefaultDNSAccountID
	existing.Staging = req.Staging
	existing.IsDefault = req.IsDefault

	if req.ClearEABHmac {
		existing.EABHmacEnc = ""
	} else if req.EABHmac != "" {
		sealed, err := m.sealProfileSecret(req.EABHmac)
		if err != nil {
			core.Err(c, 500, err.Error())
			return
		}
		existing.EABHmacEnc = sealed
	}

	if req.ClearRelayToken {
		existing.RelayTokenEnc = ""
	} else if req.GoogleRelayToken != "" {
		sealed, err := m.sealProfileSecret(req.GoogleRelayToken)
		if err != nil {
			core.Err(c, 500, err.Error())
			return
		}
		existing.RelayTokenEnc = sealed
	}

	err = m.db.Transaction(func(tx *gorm.DB) error {
		if existing.IsDefault {
			if err := tx.Model(&AcmeProfile{}).Where("id <> ? AND is_default = ?", existing.ID, true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Save(&existing).Error
	})
	if err != nil {
		core.Err(c, 500, "更新 ACME 配置失败: "+err.Error())
		return
	}
	core.OK(c, existing.toView())
}

func (m *Module) deleteAcmeProfile(c *gin.Context) {
	if m.db == nil {
		core.Err(c, 500, "数据库未就绪")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		core.Err(c, 400, "无效的配置 ID")
		return
	}
	res := m.db.Delete(&AcmeProfile{}, uint(id))
	if res.Error != nil {
		core.Err(c, 500, "删除 ACME 配置失败: "+res.Error.Error())
		return
	}
	if res.RowsAffected == 0 {
		core.Err(c, 404, "ACME 配置不存在")
		return
	}
	core.OK(c, gin.H{"deleted": true})
}

func (m *Module) setDefaultAcmeProfile(c *gin.Context) {
	if m.db == nil {
		core.Err(c, 500, "数据库未就绪")
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		core.Err(c, 400, "无效的配置 ID")
		return
	}
	var body struct {
		IsDefault *bool `json:"is_default"`
	}
	_ = c.ShouldBindJSON(&body)
	targetDefault := true
	if body.IsDefault != nil {
		targetDefault = *body.IsDefault
	}
	var existing AcmeProfile
	if err := m.db.First(&existing, uint(id)).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			core.Err(c, 404, "ACME 配置不存在")
			return
		}
		core.Err(c, 500, "读取配置失败: "+err.Error())
		return
	}
	err = m.db.Transaction(func(tx *gorm.DB) error {
		if targetDefault {
			if err := tx.Model(&AcmeProfile{}).Where("is_default = ?", true).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		existing.IsDefault = targetDefault
		return tx.Model(&existing).Update("is_default", targetDefault).Error
	})
	if err != nil {
		core.Err(c, 500, "更新默认配置失败: "+err.Error())
		return
	}
	core.OK(c, existing.toView())
}

// resolveProfileSecrets loads stored secrets from a saved ACME profile when the issue request
// targets the same CA (and same normalized directory URL for custom CA), preventing credential leakage across CAs.
func (m *Module) resolveProfileSecrets(profileID uint, ca, caDir string) (*AcmeProfile, string, string, error) {
	if profileID == 0 || m.db == nil {
		return nil, "", "", nil
	}
	var p AcmeProfile
	if err := m.db.First(&p, profileID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", "", fmt.Errorf("引用的 ACME 配置不存在，请重新选择")
		}
		return nil, "", "", fmt.Errorf("读取 ACME 配置失败: %w", err)
	}
	reqCA := strings.TrimSpace(ca)
	if reqCA == "" {
		reqCA = p.CA
	}
	if reqCA != p.CA {
		return &p, "", "", nil
	}
	if p.CA == "custom" && strings.TrimSpace(caDir) != "" && normalizeDirKey(caDir) != normalizeDirKey(p.CADir) {
		return &p, "", "", nil
	}
	eabHmac, err := m.openProfileSecret(p.EABHmacEnc)
	if err != nil {
		return nil, "", "", err
	}
	relayToken, err := m.openProfileSecret(p.RelayTokenEnc)
	if err != nil {
		return nil, "", "", err
	}
	return &p, eabHmac, relayToken, nil
}

func (m *Module) touchProfileUsed(profileID uint) {
	if profileID == 0 || m.db == nil {
		return
	}
	now := time.Now()
	_ = m.db.Model(&AcmeProfile{}).Where("id = ?", profileID).Update("last_used_at", &now).Error
}

type acmeDirectoryDoc struct {
	NewNonce   string `json:"newNonce"`
	NewAccount string `json:"newAccount"`
	NewOrder   string `json:"newOrder"`
	Meta       struct {
		ExternalAccountRequired bool   `json:"externalAccountRequired"`
		Website                 string `json:"website"`
		TermsOfService          string `json:"termsOfService"`
	} `json:"meta"`
}

var probeHTTPClientFactory = func(insecureSkipVerify bool) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if insecureSkipVerify {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &http.Client{Timeout: 10 * time.Second, Transport: tr}
}

func (m *Module) probeAcmeDirectory(c *gin.Context) {
	var req struct {
		ProfileID uint   `json:"profile_id"`
		CA        string `json:"ca"`
		CADir     string `json:"ca_dir"`
		Staging   bool   `json:"staging"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if req.ProfileID > 0 && m.db != nil {
		var p AcmeProfile
		if err := m.db.First(&p, req.ProfileID).Error; err != nil {
			core.Err(c, 404, "ACME 配置不存在")
			return
		}
		if req.CA == "" {
			req.CA = p.CA
		}
		if req.CADir == "" {
			req.CADir = p.CADir
		}
	}
	spec := FindCA(req.CA)
	dirURL, err := effectiveACMEDirectory(spec, req.Staging, req.CADir)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	start := time.Now()
	client := probeHTTPClientFactory(spec.ID == "custom" && !isGoogleRelayDirectory(dirURL))
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, dirURL, nil)
	if err != nil {
		core.Err(c, 400, "目录 URL 无效: "+err.Error())
		return
	}
	httpReq.Header.Set("Accept", "application/json")
	resp, err := client.Do(httpReq)
	latency := time.Since(start).Milliseconds()
	if err != nil {
		core.OK(c, gin.H{
			"ok": false, "directory": dirURL, "latency_ms": latency,
			"is_google_relay": isGoogleRelayDirectory(dirURL),
			"error":           "连接 ACME 目录失败: " + err.Error(),
		})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		core.OK(c, gin.H{
			"ok": false, "directory": dirURL, "latency_ms": latency,
			"is_google_relay": isGoogleRelayDirectory(dirURL),
			"error":           fmt.Sprintf("ACME 目录返回异常状态码 HTTP %d", resp.StatusCode),
		})
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		core.OK(c, gin.H{
			"ok": false, "directory": dirURL, "latency_ms": latency,
			"is_google_relay": isGoogleRelayDirectory(dirURL),
			"error":           "读取目录响应失败: " + err.Error(),
		})
		return
	}
	var doc acmeDirectoryDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		core.OK(c, gin.H{
			"ok": false, "directory": dirURL, "latency_ms": latency,
			"is_google_relay": isGoogleRelayDirectory(dirURL),
			"error":           "响应不是合法的 ACME Directory JSON",
		})
		return
	}
	if doc.NewNonce == "" || doc.NewAccount == "" || doc.NewOrder == "" {
		core.OK(c, gin.H{
			"ok": false, "directory": dirURL, "latency_ms": latency,
			"is_google_relay": isGoogleRelayDirectory(dirURL),
			"error":           "JSON 缺少标准 ACME 端点（newNonce / newAccount / newOrder）",
		})
		return
	}
	core.OK(c, gin.H{
		"ok":                        true,
		"directory":                 dirURL,
		"latency_ms":                latency,
		"external_account_required": doc.Meta.ExternalAccountRequired || requiresExternalAccountBinding(spec, dirURL),
		"website":                   doc.Meta.Website,
		"terms_of_service":          doc.Meta.TermsOfService,
		"is_google_relay":           isGoogleRelayDirectory(dirURL),
	})
}
