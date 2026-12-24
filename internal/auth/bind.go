// bind.go —— 面板与移动 APP、Windows 桌面端的两套独立一对一绑定模型。
//   - APP 绑定：app_bind_key / app_bind_device → /auth/bind/{status,generate,unbind,login}，签发 client=app 会话
//   - Windows 绑定：win_bind_key / win_bind_device → /auth/windows-bind/{info,status,generate,unbind,login}，签发 client=windows 会话
//   - 两套通道完全隔离：各自独立生成/解绑/顶替，同时使用移动 APP 与 Windows 客户端不会互相踢下线
package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/core"
)

type bindDevice struct {
	UID          uint      `json:"uid"`
	DeviceName   string    `json:"device_name"`
	DeviceModel  string    `json:"device_model"`
	BoundAt      time.Time `json:"bound_at,omitempty"`
	SessionToken string    `json:"session_token,omitempty"`
}

// bindKeyRec 只存 SHA-256 哈希，90 天有效期。
type bindKeyRec struct {
	KeyHash   string    `json:"key_hash,omitempty"`
	Legacy    string    `json:"legacy_key,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	LastUsed  time.Time `json:"last_used,omitempty"`
}

type bindTarget struct {
	keySetting    string
	deviceSetting string
	sessionClient string
	sessionTTL    time.Duration
	ratePrefix    string
	label         string
	mu            sync.Mutex
}

const (
	kBindKey        = "app_bind_key"
	kBindDevice     = "app_bind_device"
	kWinBindKey     = "win_bind_key"
	kWinBindDevice  = "win_bind_device"
	bindKeyTTL      = 90 * 24 * time.Hour
)

var (
	appBindTarget = &bindTarget{
		keySetting:    kBindKey,
		deviceSetting: kBindDevice,
		sessionClient: SessionClientApp,
		sessionTTL:    appSessionTTL,
		ratePrefix:    "bind:",
		label:         "APP",
	}
	windowsBindTarget = &bindTarget{
		keySetting:    kWinBindKey,
		deviceSetting: kWinBindDevice,
		sessionClient: SessionClientWindows,
		sessionTTL:    windowsSessionTTL,
		ratePrefix:    "winbind:",
		label:         "Windows",
	}
)

// parseBindKey 解析绑定密钥存储值（哈希结构 / 旧明文 hex 兼容）。
func parseBindKey(raw string) *bindKeyRec {
	if raw == "" {
		return nil
	}
	rec := &bindKeyRec{}
	if json.Unmarshal([]byte(raw), rec) == nil && (rec.KeyHash != "" || rec.Legacy != "") {
		return rec
	}
	return &bindKeyRec{Legacy: raw, CreatedAt: time.Now()}
}

func (rec *bindKeyRec) bindMatchKey(input string) bool {
	if rec.KeyHash != "" {
		sum := sha256.Sum256([]byte(input))
		return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(rec.KeyHash)) == 1
	}
	if rec.Legacy != "" {
		return subtle.ConstantTimeCompare([]byte(input), []byte(rec.Legacy)) == 1
	}
	return false
}

// bindRate 绑定登录限频（IP 级滑动窗口，由 auth.go 周期清扫）。
var bindRate = newQRStore()

// ---- APP 绑定路由 ----

func (s *Service) bindGenerate(c *gin.Context) { s.handleBindGenerate(c, appBindTarget) }
func (s *Service) bindStatus(c *gin.Context)   { s.handleBindStatus(c, appBindTarget) }
func (s *Service) bindUnbind(c *gin.Context)   { s.handleBindUnbind(c, appBindTarget) }
func (s *Service) bindLogin(c *gin.Context)    { s.handleBindLogin(c, appBindTarget) }

// ---- Windows 客户端绑定路由 ----

func (s *Service) windowsBindInfo(c *gin.Context) {
	core.OK(c, gin.H{
		"host":     s.publicHost(c),
		"entrance": s.cfg.Server.Entrance,
	})
}

func (s *Service) windowsBindGenerate(c *gin.Context) { s.handleBindGenerate(c, windowsBindTarget) }
func (s *Service) windowsBindStatus(c *gin.Context)   { s.handleBindStatus(c, windowsBindTarget) }
func (s *Service) windowsBindUnbind(c *gin.Context)   { s.handleBindUnbind(c, windowsBindTarget) }
func (s *Service) windowsBindLogin(c *gin.Context)    { s.handleBindLogin(c, windowsBindTarget) }

// ---- 公共绑定核心（按 target 严格隔离） ----

func (s *Service) handleBindGenerate(c *gin.Context, target *bindTarget) {
	if c.GetString("role") != "admin" {
		core.Err(c, 403, "仅管理员可生成绑定密钥")
		return
	}
	target.mu.Lock()
	defer target.mu.Unlock()
	uid := c.GetUint("uid")
	key := randomToken(32)
	if raw := core.GetSetting(s.db, target.deviceSetting); raw != "" {
		var dev bindDevice
		if json.Unmarshal([]byte(raw), &dev) == nil && dev.SessionToken != "" {
			s.db.Table("sessions").Where("token = ?", dev.SessionToken).Delete(nil)
		}
	}
	sum := sha256.Sum256([]byte(key))
	rec, _ := json.Marshal(bindKeyRec{KeyHash: hex.EncodeToString(sum[:]), CreatedAt: time.Now()})
	if err := core.SetSetting(s.db, target.keySetting, string(rec)); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	// 只落库生成者 UID，不置 SessionToken/DeviceName，确保客户端登录前 status.bound 为 false
	newDev, _ := json.Marshal(bindDevice{UID: uid})
	if err := core.SetSetting(s.db, target.deviceSetting, string(newDev)); err != nil {
		core.Err(c, 500, "绑定密钥已生成但设备归属写入失败，请重新生成: "+err.Error())
		return
	}
	slog.Info("绑定密钥已生成", "target", target.label, "uid", uid, "ip", c.ClientIP())
	core.OK(c, gin.H{"key": key, "expires_at": time.Now().Add(bindKeyTTL).Format("2006-01-02 15:04")})
}

func (s *Service) handleBindStatus(c *gin.Context, target *bindTarget) {
	rawKey := core.GetSetting(s.db, target.keySetting)
	out := gin.H{"enabled": rawKey != "", "bound": false}
	if rec := parseBindKey(rawKey); rec != nil {
		expired := time.Since(rec.CreatedAt) > bindKeyTTL
		out["expired"] = expired
		if !rec.CreatedAt.IsZero() {
			out["created_at"] = rec.CreatedAt.Format("2006-01-02 15:04")
			out["expires_at"] = rec.CreatedAt.Add(bindKeyTTL).Format("2006-01-02 15:04")
		}
		if !rec.LastUsed.IsZero() {
			out["last_used"] = rec.LastUsed.Format("2006-01-02 15:04")
		}
	}
	if raw := core.GetSetting(s.db, target.deviceSetting); raw != "" {
		var dev bindDevice
		if json.Unmarshal([]byte(raw), &dev) == nil {
			out["uid"] = dev.UID
			if dev.SessionToken != "" || dev.DeviceName != "" {
				out["bound"] = true
				out["device_name"] = dev.DeviceName
				out["device_model"] = dev.DeviceModel
				if !dev.BoundAt.IsZero() {
					out["bound_at"] = dev.BoundAt.Format("2006-01-02 15:04")
				}
			}
		}
	}
	core.OK(c, out)
}

func (s *Service) handleBindUnbind(c *gin.Context, target *bindTarget) {
	if c.GetString("role") != "admin" {
		core.Err(c, 403, "仅管理员可解绑")
		return
	}
	target.mu.Lock()
	defer target.mu.Unlock()
	if raw := core.GetSetting(s.db, target.deviceSetting); raw != "" {
		var dev bindDevice
		if json.Unmarshal([]byte(raw), &dev) == nil && dev.SessionToken != "" {
			s.db.Table("sessions").Where("token = ?", dev.SessionToken).Delete(nil)
		}
	}
	if err := core.SetSetting(s.db, target.deviceSetting, ""); err != nil {
		core.Err(c, 500, "设备记录清除失败: "+err.Error())
		return
	}
	if err := core.SetSetting(s.db, target.keySetting, ""); err != nil {
		core.Err(c, 500, "密钥记录清除失败: "+err.Error())
		return
	}
	slog.Info("客户端绑定已解绑", "target", target.label, "ip", c.ClientIP())
	core.OK(c, gin.H{"ok": true})
}

func (s *Service) handleBindLogin(c *gin.Context, target *bindTarget) {
	ip := c.ClientIP()
	if !bindRate.allow(target.ratePrefix+ip, 5, time.Minute) {
		core.Err(c, 429, "尝试次数过多，请 1 分钟后再试")
		return
	}
	var req struct {
		BindKey     string `json:"bind_key" binding:"required"`
		DeviceName  string `json:"device_name"`
		DeviceModel string `json:"device_model"`
		SetCookie   bool   `json:"set_cookie"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	rec := parseBindKey(core.GetSetting(s.db, target.keySetting))
	if rec == nil {
		core.Err(c, 404, fmt.Sprintf("面板尚未生成 %s 绑定密钥（请在 Web 端生成）", target.label))
		return
	}
	if time.Since(rec.CreatedAt) > bindKeyTTL {
		core.Err(c, 401, fmt.Sprintf("%s 绑定密钥已过期（有效期 90 天），请在 Web 端重新生成", target.label))
		return
	}
	input := strings.TrimSpace(req.BindKey)
	if !rec.bindMatchKey(input) {
		slog.Warn("绑定密钥校验失败", "target", target.label, "ip", ip)
		core.Err(c, 401, "绑定密钥错误")
		return
	}
	target.mu.Lock()
	defer target.mu.Unlock()
	recNow := parseBindKey(core.GetSetting(s.db, target.keySetting))
	if recNow == nil || !recNow.CreatedAt.Equal(rec.CreatedAt) {
		core.Err(c, 409, "绑定密钥已更新，请使用最新密钥重试")
		return
	}
	if recNow.Legacy != "" {
		sum := sha256.Sum256([]byte(input))
		upgraded, _ := json.Marshal(bindKeyRec{KeyHash: hex.EncodeToString(sum[:]), CreatedAt: recNow.CreatedAt, LastUsed: time.Now()})
		core.SetSetting(s.db, target.keySetting, string(upgraded))
	} else {
		recNow.LastUsed = time.Now()
		if updated, err := json.Marshal(recNow); err == nil {
			core.SetSetting(s.db, target.keySetting, string(updated))
		}
	}
	var token string
	var boundUser core.User
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var dev bindDevice
		if raw := core.GetSetting(tx, target.deviceSetting); raw != "" {
			_ = json.Unmarshal([]byte(raw), &dev)
		}
		var u core.User
		if err := tx.First(&u, dev.UID).Error; err != nil {
			return errors.New("绑定密钥的生成账号已不存在，请在 Web 端重新生成密钥")
		}
		if u.Disabled {
			return errors.New("绑定密钥的生成账号已被禁用")
		}
		boundUser = u
		if dev.SessionToken != "" {
			if err := tx.Table("sessions").Where("token = ?", dev.SessionToken).Delete(nil).Error; err != nil {
				return fmt.Errorf("吊销旧绑定会话失败: %w", err)
			}
		}
		token = randomToken(32)
		sess := core.Session{
			Token: token, UserID: u.ID, IP: ip, UA: c.Request.UserAgent(),
			Client:     target.sessionClient,
			DeviceName: strings.TrimSpace(req.DeviceName),
			ExpiresAt:  time.Now().Add(target.sessionTTL),
		}
		if err := tx.Create(&sess).Error; err != nil {
			return fmt.Errorf("创建会话失败: %w", err)
		}
		newDev, _ := json.Marshal(bindDevice{
			UID: u.ID, DeviceName: strings.TrimSpace(req.DeviceName),
			DeviceModel: strings.TrimSpace(req.DeviceModel),
			BoundAt:     time.Now(), SessionToken: token,
		})
		return core.SetSetting(tx, target.deviceSetting, string(newDev))
	})
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	slog.Info("客户端绑定登录成功", "target", target.label, "username", boundUser.Username, "device", req.DeviceName, "ip", ip)
	if req.SetCookie {
		http.SetCookie(c.Writer, &http.Cookie{
			Name: CookieSession, Value: token, Path: "/", HttpOnly: true,
			SameSite: http.SameSiteLaxMode, MaxAge: int(target.sessionTTL.Seconds()),
			Secure: s.secureCookies(),
		})
	}
	core.OK(c, gin.H{
		"token":      token,
		"expires_at": time.Now().Add(target.sessionTTL).Unix(),
		"username":   boundUser.Username,
		"role":       boundUser.Role,
	})
}
