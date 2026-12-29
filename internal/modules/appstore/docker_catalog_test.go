package appstore

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
)

func TestMsCanonicalQueryRFC3986(t *testing.T) {
	got := msCanonicalQuery(map[string]string{
		"q":    "bitnami/redis 1.0!~*'()",
		"page": "1",
		"skip": "",
	})
	want := "page=1&q=bitnami%2Fredis%201.0%21~%2A%27%28%29"
	if got != want {
		t.Fatalf("canonical query = %q, want %q", got, want)
	}
}

func TestMsMirrorImageAndAppendTag(t *testing.T) {
	cases := []struct{ image, source, mirror, want string }{
		{"nginx", "docker.io", "docker.1ms.run", "docker.1ms.run/library/nginx"},
		{"nginx:1.27-alpine", "docker.io", "docker.1ms.run", "docker.1ms.run/library/nginx:1.27-alpine"},
		{"bitnami/redis", "docker.io", "docker.1ms.run", "docker.1ms.run/bitnami/redis"},
		{"ghcr.io/linuxserver/webtop", "ghcr.io", "ghcr.1ms.run", "ghcr.1ms.run/linuxserver/webtop"},
		{"linuxserver/webtop:latest", "ghcr.io", "ghcr.1ms.run", "ghcr.1ms.run/linuxserver/webtop:latest"},
	}
	for _, tc := range cases {
		if got := msMirrorImage(tc.image, tc.source, tc.mirror); got != tc.want {
			t.Errorf("msMirrorImage(%q, %q) = %q, want %q", tc.image, tc.source, got, tc.want)
		}
	}
	if got := msAppendTag("nginx:old", "1.27"); got != "nginx:1.27" {
		t.Fatalf("append tag replace = %q", got)
	}
	if got := msAppendTag("ghcr.io/ns/app", "v1.2"); got != "ghcr.io/ns/app:v1.2" {
		t.Fatalf("append tag = %q", got)
	}
}

func newMsTestModule(t *testing.T, srvURL, appKey, appSecret string) *Module {
	t.Helper()
	dir := t.TempDir()
	db, err := core.OpenDB(dir)
	if err != nil {
		t.Fatalf("OpenDB: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	m := &Module{db: db, dataDir: dir, msGateway: srvURL}
	if appKey != "" {
		sealed, err := sealMsSecret(dir, appSecret)
		if err != nil {
			t.Fatalf("seal secret: %v", err)
		}
		raw, _ := json.Marshal(msStoredCred{AppKey: appKey, AppSecret: sealed})
		if err := core.SetSetting(db, core.KMsCatalogCfg, string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func TestMsCatalogFetchServerSignatureAndSearch(t *testing.T) {
	const secret = "ops_test_secret_123456"
	sawRequest := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.Header.Get("X-Open-Key") != "opk_test_key" {
			t.Errorf("X-Open-Key = %q", r.Header.Get("X-Open-Key"))
		}
		ts := r.Header.Get("X-Open-Timestamp")
		nonce := r.Header.Get("X-Open-Nonce")
		sig := r.Header.Get("X-Open-Signature")
		if ts == "" || len(nonce) < 8 || sig == "" {
			t.Errorf("missing signature headers: ts=%q nonce=%q sig=%q", ts, nonce, sig)
		}
		bodyHash := sha256.Sum256(nil)
		canonical := strings.Join([]string{"GET", r.URL.Path, r.URL.RawQuery, ts, nonce, hex.EncodeToString(bodyHash[:])}, "\n")
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(canonical))
		if want := hex.EncodeToString(mac.Sum(nil)); sig != want {
			t.Errorf("signature = %s, want %s (query=%s)", sig, want, r.URL.RawQuery)
		}
		if r.URL.Path == "/v1/catalog/repositories/search" {
			if r.URL.Query().Get("q") != "nginx" || r.URL.Query().Get("page_size") != "20" {
				t.Errorf("unexpected search query: %s", r.URL.RawQuery)
			}
			fmt.Fprint(w, `{"code":0,"error_code":"","message":"ok","data":{"list":[{"source":"docker.io","namespace":"library","name":"nginx","full_name":"nginx"}],"total":1,"page":1,"page_size":20}}`)
			return
		}
		w.WriteHeader(404)
	}))
	defer srv.Close()

	m := newMsTestModule(t, srv.URL, "opk_test_key", secret)
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/apps/docker/search?term=nginx&source=docker.io&page=1&page_size=20", nil)
	m.dockerCatalogSearch(c)
	if w.Code != http.StatusOK || !sawRequest {
		t.Fatalf("status=%d saw=%v body=%s", w.Code, sawRequest, w.Body.String())
	}
	var resp struct {
		Code int `json:"code"`
		Data struct {
			Total int              `json:"total"`
			List  []map[string]any `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp.Code != 0 || resp.Data.Total != 1 || len(resp.Data.List) != 1 {
		t.Fatalf("unexpected search resp: %s (err=%v)", w.Body.String(), err)
	}
}

func TestMsCatalogClientModeAndErrorEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Open-Key") != "opk_client" {
			t.Errorf("unexpected key %q", r.Header.Get("X-Open-Key"))
		}
		if r.Header.Get("X-Open-Signature") != "" || r.Header.Get("X-Open-Nonce") != "" {
			t.Error("client app should not send signature headers")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"code":403,"error_code":"MAX_PAGE_DEPTH_EXCEEDED","message":"端侧公开应用最大允许翻页深度为 5 页"}`)
	}))
	defer srv.Close()
	m := newMsTestModule(t, srv.URL, "opk_client", "")
	_, err := m.msCatalogFetch(t.Context(), "/v1/catalog/repositories/search", "page=9")
	if err == nil || !strings.Contains(err.Error(), "MAX_PAGE_DEPTH_EXCEEDED") {
		t.Fatalf("expected error_code surfaced, got %v", err)
	}
}

func TestMsCatalogBuiltinFallbackAndAppKeyRequired(t *testing.T) {
	t.Setenv("MS_RUN_APP_KEY", "")
	t.Setenv("MS_RUN_APP_SECRET", "")
	m := newMsTestModule(t, "http://127.0.0.1:1", "", "")
	appKey, secret := m.msCreds()
	if appKey != "opk_021269c13ae5c480fd86e1b7" || secret != "" {
		t.Fatalf("builtin creds = (%q, %q)", appKey, secret)
	}
	if _, err := m.msCatalogFetchWith(t.Context(), "/v1/catalog/registries", "", "", ""); err == nil || !strings.Contains(err.Error(), "AppKey") {
		t.Fatalf("expected explicit AppKey error, got %v", err)
	}

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/apps/docker/catalog/config", nil)
	m.dockerCatalogConfigGet(c)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"source":"builtin"`) || !strings.Contains(w.Body.String(), `"mode":"client"`) {
		t.Fatalf("unexpected builtin config resp: %s", w.Body.String())
	}
}

func TestMsSecretRoundTripAndTamper(t *testing.T) {
	dir := t.TempDir()
	sealed, err := sealMsSecret(dir, "ops_topsecret")
	if err != nil || sealed == "ops_topsecret" {
		t.Fatalf("seal failed: %v", err)
	}
	if got := openMsSecret(dir, sealed); got != "ops_topsecret" {
		t.Fatalf("open = %q", got)
	}
	if got := openMsSecret(dir, "zzzz"); got != "" {
		t.Fatalf("tampered secret should decrypt to empty, got %q", got)
	}
}
