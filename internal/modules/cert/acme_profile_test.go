package cert

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func newTestCertModule(t *testing.T) (*Module, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	m := New(db, t.TempDir())
	r := gin.New()
	m.Register(r)
	return m, r
}

func doJSON(t *testing.T, r *gin.Engine, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &body)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestAcmeProfileCRUDAndSecretEncryption(t *testing.T) {
	m, r := newTestCertModule(t)

	// 1. Create custom profile with EAB + Google Relay Token
	w := doJSON(t, r, http.MethodPost, "/certs/acme-profiles", map[string]any{
		"name":               "Google 中继生产",
		"ca":                 "custom",
		"ca_dir":             "https://acme.hanyuxin.cv/google/",
		"email":              "ops@example.com",
		"eab_kid":            "kid-abc-123",
		"eab_hmac":           "dGVzdC1obWFjLXNlY3JldA",
		"google_relay_token": "relay-secret-xyz",
		"default_challenge":  "dns01",
		"is_default":         true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create failed: %d %s", w.Code, w.Body.String())
	}
	// Ensure plaintext secrets never leak in JSON response
	if strings.Contains(w.Body.String(), "dGVzdC1obWFjLXNlY3JldA") || strings.Contains(w.Body.String(), "relay-secret-xyz") {
		t.Fatalf("plaintext secret leaked in create response: %s", w.Body.String())
	}
	var createResp struct {
		Code int             `json:"code"`
		Data AcmeProfileView `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &createResp); err != nil {
		t.Fatal(err)
	}
	if createResp.Code != 0 || createResp.Data.ID == 0 {
		t.Fatalf("unexpected create response: %+v", createResp)
	}
	if !createResp.Data.HasEABHmac || !createResp.Data.HasRelayToken || !createResp.Data.IsDefault {
		t.Fatalf("expected flags set: %+v", createResp.Data)
	}
	id := createResp.Data.ID

	// 2. Verify DB stores ciphertext, not plaintext
	var raw AcmeProfile
	if err := m.db.First(&raw, id).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw.EABHmacEnc, "v1:") || !strings.HasPrefix(raw.RelayTokenEnc, "v1:") {
		t.Fatalf("expected encrypted secrets in DB, got hmac=%q relay=%q", raw.EABHmacEnc, raw.RelayTokenEnc)
	}

	// 3. resolveProfileSecrets decrypts for matching CA/dir (including equivalent Google relay path)
	_, hmac, relay, err := m.resolveProfileSecrets(id, "custom", "https://acme.hanyuxin.cv/acme/google/directory")
	if err != nil {
		t.Fatal(err)
	}
	if hmac != "dGVzdC1obWFjLXNlY3JldA" || relay != "relay-secret-xyz" {
		t.Fatalf("decrypted mismatch: hmac=%q relay=%q", hmac, relay)
	}

	// 4. resolveProfileSecrets refuses to leak secrets across different custom directories or CAs
	_, hmacOther, relayOther, err := m.resolveProfileSecrets(id, "custom", "https://evil.example.com/directory")
	if err != nil {
		t.Fatal(err)
	}
	if hmacOther != "" || relayOther != "" {
		t.Fatalf("secrets leaked across different custom directory: hmac=%q relay=%q", hmacOther, relayOther)
	}
	_, hmacOtherCA, relayOtherCA, err := m.resolveProfileSecrets(id, "zerossl", "")
	if err != nil {
		t.Fatal(err)
	}
	if hmacOtherCA != "" || relayOtherCA != "" {
		t.Fatalf("secrets leaked across different CA: hmac=%q relay=%q", hmacOtherCA, relayOtherCA)
	}

	// 5. Update profile leaving secrets blank preserves existing secrets
	w = doJSON(t, r, http.MethodPut, "/certs/acme-profiles/"+strconv.FormatUint(uint64(id), 10), map[string]any{
		"name":              "Google 中继（已改名）",
		"ca":                "custom",
		"ca_dir":            "https://acme.hanyuxin.cv/google",
		"email":             "ops2@example.com",
		"eab_kid":           "kid-abc-123",
		"default_challenge": "http01",
		"is_default":        true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("update failed: %d %s", w.Code, w.Body.String())
	}
	_, hmac, relay, err = m.resolveProfileSecrets(id, "custom", "https://acme.hanyuxin.cv/google")
	if err != nil || hmac != "dGVzdC1obWFjLXNlY3JldA" || relay != "relay-secret-xyz" {
		t.Fatalf("expected secrets preserved on blank update, got err=%v hmac=%q relay=%q", err, hmac, relay)
	}

	// 6. Update with clear flags removes secrets
	w = doJSON(t, r, http.MethodPut, "/certs/acme-profiles/"+strconv.FormatUint(uint64(id), 10), map[string]any{
		"name":              "Google 中继（清空凭据）",
		"ca":                "custom",
		"ca_dir":            "https://acme.hanyuxin.cv/google",
		"clear_eab_hmac":    true,
		"clear_relay_token": true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("clear update failed: %d %s", w.Code, w.Body.String())
	}
	var clearResp struct {
		Data AcmeProfileView `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &clearResp)
	if clearResp.Data.HasEABHmac || clearResp.Data.HasRelayToken {
		t.Fatalf("expected secrets cleared: %+v", clearResp.Data)
	}

	// 7. Create second profile as default -> clears default on first
	w = doJSON(t, r, http.MethodPost, "/certs/acme-profiles", map[string]any{
		"name":       "Let's Encrypt 主账号",
		"ca":         "letsencrypt",
		"email":      "le@example.com",
		"is_default": true,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create second failed: %d %s", w.Code, w.Body.String())
	}
	var listResp struct {
		Data []AcmeProfileView `json:"data"`
	}
	w = doJSON(t, r, http.MethodGet, "/certs/acme-profiles", nil)
	_ = json.Unmarshal(w.Body.Bytes(), &listResp)
	if len(listResp.Data) != 2 {
		t.Fatalf("expected 2 profiles, got %d", len(listResp.Data))
	}
	if !listResp.Data[0].IsDefault || listResp.Data[0].CA != "letsencrypt" || listResp.Data[1].IsDefault {
		t.Fatalf("default ordering/exclusivity broken: %+v", listResp.Data)
	}

	// 8. Delete profile
	w = doJSON(t, r, http.MethodDelete, "/certs/acme-profiles/"+strconv.FormatUint(uint64(id), 10), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("delete failed: %d %s", w.Code, w.Body.String())
	}
}

func TestProbeAcmeDirectory(t *testing.T) {
	_, r := newTestCertModule(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/directory":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"newNonce": "https://acme.local/nonce",
				"newAccount": "https://acme.local/acct",
				"newOrder": "https://acme.local/order",
				"meta": {"externalAccountRequired": true, "website": "https://acme.local"}
			}`))
		case "/bad":
			w.WriteHeader(http.StatusBadGateway)
		default:
			_, _ = w.Write([]byte(`{"hello":"world"}`))
		}
	}))
	defer ts.Close()

	// Valid ACME directory
	w := doJSON(t, r, http.MethodPost, "/certs/acme-profiles/probe", map[string]any{
		"ca":     "custom",
		"ca_dir": ts.URL + "/directory",
	})
	var okResp struct {
		Code int `json:"code"`
		Data struct {
			OK                      bool   `json:"ok"`
			ExternalAccountRequired bool   `json:"external_account_required"`
			Website                 string `json:"website"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &okResp); err != nil {
		t.Fatal(err)
	}
	if okResp.Code != 0 || !okResp.Data.OK || !okResp.Data.ExternalAccountRequired || okResp.Data.Website != "https://acme.local" {
		t.Fatalf("unexpected probe ok response: %s", w.Body.String())
	}

	// Missing ACME endpoints
	w = doJSON(t, r, http.MethodPost, "/certs/acme-profiles/probe", map[string]any{
		"ca":     "custom",
		"ca_dir": ts.URL + "/not-acme",
	})
	if !strings.Contains(w.Body.String(), `"ok":false`) {
		t.Fatalf("expected ok=false for non-acme json: %s", w.Body.String())
	}

	// HTTP error status
	w = doJSON(t, r, http.MethodPost, "/certs/acme-profiles/probe", map[string]any{
		"ca":     "custom",
		"ca_dir": ts.URL + "/bad",
	})
	if !strings.Contains(w.Body.String(), `HTTP 502`) {
		t.Fatalf("expected HTTP 502 message: %s", w.Body.String())
	}
}

func TestNormalizeDirKeyEquivalence(t *testing.T) {
	a := normalizeDirKey("https://acme.hanyuxin.cv/google")
	b := normalizeDirKey("HTTPS://ACME.HANYUXIN.CV/acme/google/directory/")
	if a != b {
		t.Fatalf("expected equivalent Google relay dir keys, got %q vs %q", a, b)
	}
}
