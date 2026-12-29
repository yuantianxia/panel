package appstore

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
)

const (
	msDefaultGateway = "https://openapi.1ms.run"
	msRegistriesTTL  = 12 * time.Hour
	msCatalogTTL     = 30 * time.Second
)

var (
	msTagRe        = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	msSourceRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*$`)
	msMirrorHostRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.1ms\.run$`)
)

var msFallbackMirrors = map[string]string{
	"docker.io": "docker.1ms.run",
	"ghcr.io":   "ghcr.1ms.run",
}

type msStoredCred struct {
	AppKey    string `json:"app_key"`
	AppSecret string `json:"app_secret"`
}

type msCacheEntry struct {
	data    json.RawMessage
	expires time.Time
}

type msRegistry struct {
	Origin                string   `json:"origin"`
	Label                 string   `json:"label"`
	PublicMirrorHost      string   `json:"public_mirror_host"`
	SupportsPublicFree    bool     `json:"supports_public_free"`
	ChannelDomainTemplate string   `json:"channel_domain_template"`
	PersonalDomainSuffix  string   `json:"personal_domain_suffix"`
	DockerRewriteRequired bool     `json:"docker_rewrite_required"`
	Aliases               []string `json:"aliases"`
}

func (m *Module) msGatewayBase() string {
	if m.msGateway != "" {
		return strings.TrimRight(m.msGateway, "/")
	}
	if v := strings.TrimSpace(os.Getenv("MS_RUN_GATEWAY_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return msDefaultGateway
}

func msSecretKey(dataDir string) ([]byte, error) {
	path := filepath.Join(dataDir, ".1ms-catalog.key")
	if b, err := os.ReadFile(path); err == nil && len(b) == 32 {
		return b, nil
	}
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, err
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, k, 0o600); err != nil {
		return nil, err
	}
	return k, nil
}

func sealMsSecret(dataDir, plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	key, err := msSecretKey(dataDir)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(mustAESCipher(key))
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return hex.EncodeToString(gcm.Seal(nonce, nonce, []byte(plain), nil)), nil
}

func openMsSecret(dataDir, sealed string) string {
	if sealed == "" {
		return ""
	}
	raw, err := hex.DecodeString(sealed)
	if err != nil {
		return ""
	}
	key, err := msSecretKey(dataDir)
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(mustAESCipher(key))
	if err != nil {
		return ""
	}
	ns := gcm.NonceSize()
	if len(raw) < ns {
		return ""
	}
	plain, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return ""
	}
	return string(plain)
}

func mustAESCipher(key []byte) cipher.Block {
	b, _ := aes.NewCipher(key)
	return b
}

func (m *Module) storedMsCred() msStoredCred {
	var out msStoredCred
	raw := core.GetSetting(m.db, core.KMsCatalogCfg)
	if raw == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	out.AppSecret = openMsSecret(m.dataDir, out.AppSecret)
	return out
}

// 内置毫秒镜像 Client 公开应用 AppKey（端侧公开凭证本就面向客户端分发；密文落源码避免明文直读）。
const msBuiltinKeyCipherHex = "387ccdf7a9b55991f935e2b704236cfa6d08843fe5f60da439f2593ce2a36725ff7a209545f4760c906472a990ac16f66b2a9529e3a89a1d"

func builtinMsAppKey() string {
	key := sha256.Sum256([]byte("clupanel/ms-catalog/builtin-client-key/v1"))
	raw, err := hex.DecodeString(msBuiltinKeyCipherHex)
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(mustAESCipher(key[:]))
	if err != nil || len(raw) < gcm.NonceSize() {
		return ""
	}
	ns := gcm.NonceSize()
	plain, err := gcm.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return ""
	}
	return string(plain)
}

func (m *Module) msCreds() (appKey, appSecret string) {
	st := m.storedMsCred()
	appKey, appSecret = st.AppKey, st.AppSecret
	if appKey == "" {
		appKey = strings.TrimSpace(os.Getenv("MS_RUN_APP_KEY"))
		if appKey != "" && appSecret == "" {
			appSecret = strings.TrimSpace(os.Getenv("MS_RUN_APP_SECRET"))
		}
	}
	if appKey == "" {
		appKey = builtinMsAppKey()
	}
	return
}

func msRFC3986(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexDigits[c>>4])
			b.WriteByte(hexDigits[c&15])
		}
	}
	return b.String()
}

func msCanonicalQuery(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for k, v := range params {
		if k == "" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, msRFC3986(k)+"="+msRFC3986(params[k]))
	}
	return strings.Join(parts, "&")
}

func (m *Module) msCatalogGet(ctx context.Context, path string, params map[string]string, ttl time.Duration) (json.RawMessage, error) {
	cq := msCanonicalQuery(params)
	cacheKey := path + "?" + cq
	if ttl > 0 {
		m.msCacheMu.Lock()
		if m.msCache != nil {
			if entry, ok := m.msCache[cacheKey]; ok && time.Now().Before(entry.expires) {
				data := entry.data
				m.msCacheMu.Unlock()
				return data, nil
			}
		}
		m.msCacheMu.Unlock()
	}

	data, err := m.msCatalogFetch(ctx, path, cq)
	if err != nil {
		return nil, err
	}
	if ttl > 0 {
		m.msCacheMu.Lock()
		if m.msCache == nil {
			m.msCache = make(map[string]msCacheEntry)
		}
		if len(m.msCache) > 256 {
			m.msCache = make(map[string]msCacheEntry)
		}
		m.msCache[cacheKey] = msCacheEntry{data: data, expires: time.Now().Add(ttl)}
		m.msCacheMu.Unlock()
	}
	return data, nil
}

func (m *Module) msCatalogFetch(ctx context.Context, path, canonicalQuery string) (json.RawMessage, error) {
	appKey, appSecret := m.msCreds()
	return m.msCatalogFetchWith(ctx, path, canonicalQuery, appKey, appSecret)
}

func (m *Module) msCatalogFetchWith(ctx context.Context, path, canonicalQuery, appKey, appSecret string) (json.RawMessage, error) {
	if appKey == "" {
		return nil, errors.New("尚未配置毫秒镜像（1ms.run）开放平台 AppKey，请点击「凭证设置」填写后重试")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	fullURL := m.msGatewayBase() + path
	if canonicalQuery != "" {
		fullURL += "?" + canonicalQuery
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Open-Key", appKey)
	if appSecret != "" {
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		nonceBytes := make([]byte, 12)
		if _, err := rand.Read(nonceBytes); err != nil {
			return nil, err
		}
		nonce := "req_" + hex.EncodeToString(nonceBytes)
		emptyBodyHash := sha256.Sum256(nil)
		canonical := strings.Join([]string{http.MethodGet, path, canonicalQuery, ts, nonce, hex.EncodeToString(emptyBodyHash[:])}, "\n")
		mac := hmac.New(sha256.New, []byte(appSecret))
		mac.Write([]byte(canonical))
		req.Header.Set("X-Open-Timestamp", ts)
		req.Header.Set("X-Open-Nonce", nonce)
		req.Header.Set("X-Open-Signature", hex.EncodeToString(mac.Sum(nil)))
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("连接 1ms.run 目录网关失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 1ms.run 响应失败: %w", err)
	}
	var env struct {
		Code      int             `json:"code"`
		ErrorCode string          `json:"error_code"`
		Message   string          `json:"message"`
		Data      json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(body, &env)
	if resp.StatusCode != http.StatusOK || env.Code != 0 {
		msg := strings.TrimSpace(env.Message)
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		if env.ErrorCode != "" {
			msg = fmt.Sprintf("[%s] %s", env.ErrorCode, msg)
		}
		if msg == "" {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		return nil, errors.New("1ms.run: " + msg)
	}
	if len(env.Data) == 0 {
		return json.RawMessage(`{}`), nil
	}
	return env.Data, nil
}

func (m *Module) msRegistries(ctx context.Context) ([]msRegistry, error) {
	raw, err := m.msCatalogGet(ctx, "/v1/catalog/registries", nil, msRegistriesTTL)
	if err != nil {
		return nil, err
	}
	var out struct {
		Registries []msRegistry `json:"registries"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("解析 1ms.run 镜像源清单失败: %w", err)
	}
	if out.Registries == nil {
		out.Registries = []msRegistry{}
	}
	return out.Registries, nil
}

func (m *Module) msMirrorHost(source string) string {
	if source == "" {
		source = "docker.io"
	}
	if regs, err := m.msRegistries(context.Background()); err == nil {
		for _, r := range regs {
			if r.Origin == source && msMirrorHostRe.MatchString(r.PublicMirrorHost) {
				return r.PublicMirrorHost
			}
		}
	}
	return msFallbackMirrors[source]
}

func msMirrorImage(image, source, mirrorHost string) string {
	image = strings.TrimSpace(image)
	image = strings.TrimPrefix(image, "https://")
	image = strings.TrimPrefix(image, "http://")
	mirrorHost = strings.Trim(mirrorHost, "/")
	image = strings.TrimPrefix(image, mirrorHost+"/")
	if source == "" || source == "docker.io" {
		return proxyImage(image, mirrorHost)
	}
	image = strings.TrimPrefix(image, source+"/")
	return mirrorHost + "/" + image
}

func msAppendTag(image, tag string) string {
	if tag == "" || strings.Contains(image, "@") {
		return image
	}
	slash := strings.LastIndex(image, "/")
	if colon := strings.LastIndex(image, ":"); colon > slash {
		image = image[:colon]
	}
	return image + ":" + tag
}

func msPageParams(c *gin.Context) (page, pageSize int) {
	page, _ = strconv.Atoi(c.Query("page"))
	if page < 1 {
		page = 1
	}
	pageSize, _ = strconv.Atoi(c.Query("page_size"))
	if pageSize < 1 {
		pageSize = 20
	}
	// 兼容 Client 公开应用单页上限 25，避免触发 MAX_PAGE_SIZE_EXCEEDED。
	if pageSize > 25 {
		pageSize = 25
	}
	return
}

func msQueryString(c *gin.Context, key string, maxRunes int) string {
	s := strings.TrimSpace(c.Query(key))
	if maxRunes > 0 {
		r := []rune(s)
		if len(r) > maxRunes {
			s = string(r[:maxRunes])
		}
	}
	return s
}

func (m *Module) dockerCatalogConfigGet(c *gin.Context) {
	st := m.storedMsCred()
	envKey := strings.TrimSpace(os.Getenv("MS_RUN_APP_KEY"))
	appKey, hasSecret := st.AppKey, st.AppSecret != ""
	source := "db"
	if appKey == "" && envKey != "" {
		appKey, source = envKey, "env"
	}
	if appKey == "" {
		appKey, source = builtinMsAppKey(), "builtin"
	}
	mode := ""
	if appKey != "" {
		mode = "client"
		if hasSecret || (source == "db" || source == "env") && appSecretStored(m, source) {
			mode = "server"
		}
	}
	core.OK(c, gin.H{
		"app_key":    appKey,
		"has_secret": mode == "server" || hasSecret,
		"configured": appKey != "",
		"mode":       mode,
		"source":     source,
	})
}

func appSecretStored(m *Module, source string) bool {
	if source == "db" {
		return m.storedMsCred().AppSecret != ""
	}
	return strings.TrimSpace(os.Getenv("MS_RUN_APP_SECRET")) != ""
}

func (m *Module) dockerCatalogConfigSave(c *gin.Context) {
	var req struct {
		AppKey      string `json:"app_key"`
		AppSecret   string `json:"app_secret"`
		ClearSecret bool   `json:"clear_secret"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	appKey := strings.TrimSpace(req.AppKey)
	appSecret := strings.TrimSpace(req.AppSecret)
	if len(appKey) > 200 || strings.IndexFunc(appKey, unicode.IsSpace) != -1 {
		core.Err(c, 400, "AppKey 格式不正确（不能包含空白字符）")
		return
	}
	if strings.IndexFunc(appSecret, unicode.IsSpace) != -1 {
		core.Err(c, 400, "AppSecret 格式不正确（不能包含空白字符）")
		return
	}
	sealedSecret := ""
	switch {
	case appKey == "" || req.ClearSecret:
	case appSecret != "":
		sealed, err := sealMsSecret(m.dataDir, appSecret)
		if err != nil {
			core.Err(c, 500, "加密保存 AppSecret 失败: "+err.Error())
			return
		}
		sealedSecret = sealed
	default:
		if oldRaw := core.GetSetting(m.db, core.KMsCatalogCfg); oldRaw != "" {
			var old msStoredCred
			_ = json.Unmarshal([]byte(oldRaw), &old)
			if old.AppKey == appKey {
				sealedSecret = old.AppSecret
			}
		}
	}
	payload, _ := json.Marshal(msStoredCred{AppKey: appKey, AppSecret: sealedSecret})
	if err := core.SetSetting(m.db, core.KMsCatalogCfg, string(payload)); err != nil {
		core.Err(c, 500, "保存配置失败: "+err.Error())
		return
	}
	// 清空短期缓存，避免旧凭证的错误/结果残留。
	m.msCacheMu.Lock()
	m.msCache = nil
	m.msCacheMu.Unlock()
	core.OK(c, gin.H{"configured": appKey != ""})
}

func (m *Module) dockerCatalogConfigTest(c *gin.Context) {
	var req struct {
		AppKey      string `json:"app_key"`
		AppSecret   string `json:"app_secret"`
		ClearSecret bool   `json:"clear_secret"`
	}
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			core.BindErr(c, err)
			return
		}
	}
	appKey := strings.TrimSpace(req.AppKey)
	appSecret := strings.TrimSpace(req.AppSecret)
	if appKey == "" {
		appKey, appSecret = m.msCreds()
	} else if appSecret == "" && !req.ClearSecret {
		st := m.storedMsCred()
		if st.AppKey == appKey {
			appSecret = st.AppSecret
		}
	}
	raw, err := m.msCatalogFetchWith(c.Request.Context(), "/v1/catalog/registries", "", appKey, appSecret)
	if err != nil {
		core.Err(c, 502, err.Error())
		return
	}
	var out struct {
		Registries []msRegistry `json:"registries"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		core.Err(c, 502, "解析 1ms.run 镜像源清单失败")
		return
	}
	if out.Registries == nil {
		out.Registries = []msRegistry{}
	}
	core.OK(c, gin.H{"ok": true, "registries": out.Registries})
}

func (m *Module) dockerCatalogRegistries(c *gin.Context) {
	regs, err := m.msRegistries(c.Request.Context())
	if err != nil {
		core.Err(c, 502, err.Error())
		return
	}
	core.OK(c, regs)
}

func (m *Module) dockerCatalogSearch(c *gin.Context) {
	sortBy := c.Query("sort")
	switch sortBy {
	case "", "pull_count", "star_count", "last_updated":
	default:
		core.Err(c, 400, "sort 仅支持 pull_count / star_count / last_updated")
		return
	}
	if sortBy == "" {
		sortBy = "pull_count"
	}
	page, pageSize := msPageParams(c)
	params := map[string]string{
		"q":         msQueryString(c, "term", 100),
		"source":    msQueryString(c, "source", 100),
		"sort":      sortBy,
		"page":      strconv.Itoa(page),
		"page_size": strconv.Itoa(pageSize),
	}
	if params["q"] == "" {
		if q := msQueryString(c, "q", 100); q != "" {
			params["q"] = q
		}
	}
	raw, err := m.msCatalogGet(c.Request.Context(), "/v1/catalog/repositories/search", params, msCatalogTTL)
	if err != nil {
		core.Err(c, 502, err.Error())
		return
	}
	var out struct {
		List     []map[string]any `json:"list"`
		Total    int64            `json:"total"`
		Page     int              `json:"page"`
		PageSize int              `json:"page_size"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		core.Err(c, 502, "解析 1ms.run 搜索结果失败")
		return
	}
	if out.List == nil {
		out.List = []map[string]any{}
	}
	core.OK(c, out)
}

func msRepoCoord(c *gin.Context) (source, namespace, name string, ok bool) {
	source = strings.TrimSpace(c.Query("source"))
	if source == "" {
		source = "docker.io"
	}
	if len(source) > 100 || !msSourceRe.MatchString(source) {
		return "", "", "", false
	}
	namespace = msQueryString(c, "namespace", 120)
	name = msQueryString(c, "name", 120)
	if (name == "" && !strings.Contains(namespace, "/")) || strings.ContainsAny(namespace+name, " \t\r\n") {
		return "", "", "", false
	}
	return source, namespace, name, true
}

func (m *Module) dockerCatalogDetail(c *gin.Context) {
	source, namespace, name, ok := msRepoCoord(c)
	if !ok {
		core.Err(c, 400, "缺少有效的镜像 namespace / name")
		return
	}
	params := map[string]string{"source": source, "namespace": namespace, "name": name}
	raw, err := m.msCatalogGet(c.Request.Context(), "/v1/catalog/repositories/detail", params, msCatalogTTL)
	if err != nil {
		core.Err(c, 502, err.Error())
		return
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		core.Err(c, 502, "解析 1ms.run 镜像详情失败")
		return
	}
	core.OK(c, out)
}

func (m *Module) dockerCatalogTags(c *gin.Context) {
	source, namespace, name, ok := msRepoCoord(c)
	if !ok {
		core.Err(c, 400, "缺少有效的镜像 namespace / name")
		return
	}
	page, pageSize := msPageParams(c)
	params := map[string]string{
		"source":    source,
		"namespace": namespace,
		"name":      name,
		"q":         msQueryString(c, "q", 100),
		"page":      strconv.Itoa(page),
		"page_size": strconv.Itoa(pageSize),
	}
	raw, err := m.msCatalogGet(c.Request.Context(), "/v1/catalog/repositories/tags", params, msCatalogTTL)
	if err != nil {
		core.Err(c, 502, err.Error())
		return
	}
	var out struct {
		List     []map[string]any `json:"list"`
		Total    int64            `json:"total"`
		Page     int              `json:"page"`
		PageSize int              `json:"page_size"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		core.Err(c, 502, "解析 1ms.run Tag 列表失败")
		return
	}
	if out.List == nil {
		out.List = []map[string]any{}
	}
	core.OK(c, out)
}
