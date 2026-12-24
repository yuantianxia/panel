package auth

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/config"
	"cnb.cool/hanyuxin/panel/internal/core"
)

func newBindTestServer(t *testing.T) (*gin.Engine, *Service, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	bindRate = newQRStore()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存数据库失败: %v", err)
	}
	if err := db.AutoMigrate(&core.User{}, &core.Session{}, &core.Setting{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("admin-pass"), bcrypt.MinCost)
	admin := core.User{Username: "admin", Password: string(hash), Role: "admin"}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("建管理员失败: %v", err)
	}
	adminTok := "admin-web-session-token"
	if err := db.Create(&core.Session{
		Token: adminTok, UserID: admin.ID, Client: SessionClientWeb,
		ExpiresAt: time.Now().Add(time.Hour), LastActiveAt: time.Now(),
	}).Error; err != nil {
		t.Fatalf("建管理员会话失败: %v", err)
	}
	cfg := &config.Config{DataDir: t.TempDir()}
	cfg.Server.Entrance = "ent888"
	svc := New(db, cfg)
	r := gin.New()
	svc.Register(r)
	return r, svc, adminTok
}

func doAuthReq(r *gin.Engine, method, path, cookieTok, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookieTok != "" {
		req.AddCookie(&http.Cookie{Name: CookieSession, Value: cookieTok})
	}
	req.Host = "panel.example.com:8443"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func decodeAPI(t *testing.T, rec *httptest.ResponseRecorder) captchaAPIResp {
	t.Helper()
	var resp captchaAPIResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败 (%d): %s", rec.Code, rec.Body.String())
	}
	return resp
}

func TestAppAndWindowsBindIsolation(t *testing.T) {
	r, svc, adminTok := newBindTestServer(t)

	// 1. 分别生成 APP 与 Windows 绑定密钥
	appGen := decodeAPI(t, doAuthReq(r, http.MethodPost, "/auth/bind/generate", adminTok, ""))
	if appGen.Code != 0 {
		t.Fatalf("APP 生成密钥失败: %+v", appGen)
	}
	appKey := appGen.Data["key"].(string)

	winGen := decodeAPI(t, doAuthReq(r, http.MethodPost, "/auth/windows-bind/generate", adminTok, ""))
	if winGen.Code != 0 {
		t.Fatalf("Windows 生成密钥失败: %+v", winGen)
	}
	winKey := winGen.Data["key"].(string)

	if appKey == winKey {
		t.Fatal("APP 与 Windows 密钥不应相同")
	}

	// 2. 刚生成未登录时，两端均为 enabled=true, bound=false
	appSt := decodeAPI(t, doAuthReq(r, http.MethodGet, "/auth/bind/status", adminTok, ""))
	if appSt.Data["enabled"] != true || appSt.Data["bound"] != false {
		t.Fatalf("APP 初始状态异常: %+v", appSt.Data)
	}
	winSt := decodeAPI(t, doAuthReq(r, http.MethodGet, "/auth/windows-bind/status", adminTok, ""))
	if winSt.Data["enabled"] != true || winSt.Data["bound"] != false {
		t.Fatalf("Windows 初始状态异常: %+v", winSt.Data)
	}

	// 3. Windows info 返回 host 与 entrance
	winInfo := decodeAPI(t, doAuthReq(r, http.MethodGet, "/auth/windows-bind/info", adminTok, ""))
	if winInfo.Code != 0 || winInfo.Data["entrance"] != "ent888" {
		t.Fatalf("Windows info 异常: %+v", winInfo)
	}

	// 4. 串用密钥应被拒绝
	cross1 := decodeAPI(t, doAuthReq(r, http.MethodPost, "/auth/bind/login", "", `{"bind_key":"`+winKey+`","device_name":"Phone"}`))
	if cross1.Code != http.StatusUnauthorized {
		t.Fatalf("Windows 密钥不应通过 APP 登录，实际 %+v", cross1)
	}
	cross2 := decodeAPI(t, doAuthReq(r, http.MethodPost, "/auth/windows-bind/login", "", `{"bind_key":"`+appKey+`","device_name":"WinPC"}`))
	if cross2.Code != http.StatusUnauthorized {
		t.Fatalf("APP 密钥不应通过 Windows 登录，实际 %+v", cross2)
	}

	// 5. APP 绑定登录 → client=app
	appLoginRec := doAuthReq(r, http.MethodPost, "/auth/bind/login", "", `{"bind_key":"`+appKey+`","device_name":"Pixel 9","device_model":"android"}`)
	appLogin := decodeAPI(t, appLoginRec)
	if appLogin.Code != 0 {
		t.Fatalf("APP 登录失败: %+v", appLogin)
	}
	appTok := appLogin.Data["token"].(string)

	// 6. Windows 绑定登录（带 set_cookie） → client=windows，不顶替 APP
	winLoginRec := doAuthReq(r, http.MethodPost, "/auth/windows-bind/login", "", `{"bind_key":"`+winKey+`","device_name":"CluPanel Windows 桌面端","device_model":"clupanel-desktop-winui3","set_cookie":true}`)
	winLogin := decodeAPI(t, winLoginRec)
	if winLogin.Code != 0 {
		t.Fatalf("Windows 登录失败: %+v", winLogin)
	}
	winTok := winLogin.Data["token"].(string)
	var hasCookie bool
	for _, ck := range winLoginRec.Result().Cookies() {
		if ck.Name == CookieSession && ck.Value == winTok {
			hasCookie = true
		}
	}
	if !hasCookie {
		t.Fatal("Windows 登录 set_cookie=true 未下发 wm_session Cookie")
	}

	// 7. 校验会话客户端类型且两者同时有效
	var appSess, winSess core.Session
	if err := svc.db.Where("token = ?", appTok).First(&appSess).Error; err != nil || appSess.Client != SessionClientApp {
		t.Fatalf("APP 会话异常: %+v err=%v", appSess, err)
	}
	if err := svc.db.Where("token = ?", winTok).First(&winSess).Error; err != nil || winSess.Client != SessionClientWindows {
		t.Fatalf("Windows 会话异常: %+v err=%v", winSess, err)
	}

	// 8. 两端状态各自显示独立设备
	appSt = decodeAPI(t, doAuthReq(r, http.MethodGet, "/auth/bind/status", adminTok, ""))
	winSt = decodeAPI(t, doAuthReq(r, http.MethodGet, "/auth/windows-bind/status", adminTok, ""))
	if appSt.Data["bound"] != true || appSt.Data["device_name"] != "Pixel 9" {
		t.Fatalf("APP 绑定状态异常: %+v", appSt.Data)
	}
	if winSt.Data["bound"] != true || winSt.Data["device_name"] != "CluPanel Windows 桌面端" {
		t.Fatalf("Windows 绑定状态异常: %+v", winSt.Data)
	}

	// 9. 解绑 Windows 不影响 APP 绑定与会话
	unbindWin := decodeAPI(t, doAuthReq(r, http.MethodPost, "/auth/windows-bind/unbind", adminTok, ""))
	if unbindWin.Code != 0 {
		t.Fatalf("Windows 解绑失败: %+v", unbindWin)
	}
	if err := svc.db.Where("token = ?", winTok).First(&core.Session{}).Error; err == nil {
		t.Fatal("Windows 会话应已被吊销")
	}
	if err := svc.db.Where("token = ?", appTok).First(&core.Session{}).Error; err != nil {
		t.Fatalf("解绑 Windows 不应影响 APP 会话: %v", err)
	}
	appSt = decodeAPI(t, doAuthReq(r, http.MethodGet, "/auth/bind/status", adminTok, ""))
	winSt = decodeAPI(t, doAuthReq(r, http.MethodGet, "/auth/windows-bind/status", adminTok, ""))
	if appSt.Data["bound"] != true || winSt.Data["enabled"] != false || winSt.Data["bound"] != false {
		t.Fatalf("解绑后状态异常: app=%+v win=%+v", appSt.Data, winSt.Data)
	}
}
