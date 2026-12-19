package cert

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	googleACMEHost          = "dv.acme-v02.api.pki.goog"
	googleACMEDirectoryURL  = "https://" + googleACMEHost + "/directory"
	googleRelayHost         = "acme.hanyuxin.cv"
	googleRelayOrigin       = "https://" + googleRelayHost
	googleRelayPath         = "/relay"
	googleRelayTargetHeader = "X-ACME-Target"
	googleRelayMethodHeader = "X-ACME-Original-Method"
	googleRelayTokenHeader  = "X-ACME-Relay-Token"
	googleRelayKeyFile      = ".acme-relay.key"
)

func isGoogleRelayDirectory(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), googleRelayHost) ||
		u.Port() != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return u.Path == "/google" || u.Path == "/acme/google/directory"
}

func requiresExternalAccountBinding(spec *caSpec, directory string) bool {
	return (spec != nil && spec.EAB == "required") || isGoogleRelayDirectory(directory)
}

func canonicalACMEDirectoryURL(raw string) string {
	if isGoogleRelayDirectory(raw) {
		return googleACMEDirectoryURL
	}
	return raw
}

func effectiveACMEDirectory(spec *caSpec, staging bool, customDir string) (string, error) {
	dir := spec.Dir
	if staging && spec.DirStage != "" {
		dir = spec.DirStage
	}
	if spec.ID == "custom" {
		dir = strings.TrimSpace(customDir)
		if err := validateCADir(dir); err != nil {
			return "", err
		}
	}
	return dir, nil
}

func loadGoogleRelayKey(dataDir string) ([]byte, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dataDir, googleRelayKeyFile)
	readKey := func() ([]byte, error) {
		key, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if len(key) != 32 {
			return nil, fmt.Errorf("网关令牌加密密钥长度无效")
		}
		if err := os.Chmod(path, 0o600); err != nil {
			return nil, err
		}
		return key, nil
	}
	if key, err := readKey(); err == nil {
		return key, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if os.IsExist(err) {
		return readKey()
	}
	if err != nil {
		return nil, err
	}
	if _, err = f.Write(key); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return key, nil
}

func encryptGoogleRelayToken(key []byte, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(token), nil)
	return "v1:" + hex.EncodeToString(sealed), nil
}

func decryptGoogleRelayToken(key []byte, sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	if !strings.HasPrefix(sealed, "v1:") {
		return "", fmt.Errorf("网关令牌密文格式无效")
	}
	raw, err := hex.DecodeString(strings.TrimPrefix(sealed, "v1:"))
	if err != nil {
		return "", fmt.Errorf("网关令牌密文格式无效")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("网关令牌密文无效")
	}
	token, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", fmt.Errorf("网关令牌无法解密")
	}
	return string(token), nil
}

func withGoogleACMERelay(client *http.Client, token string) (*http.Client, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("Google ACME 网关令牌未填写，请在「SSL 证书 → 申请证书」中填写")
	}

	if client == nil {
		client = &http.Client{}
	}
	clientCopy := *client
	clientCopy.Transport = &googleACMERelayTransport{
		Base:  client.Transport,
		Token: token,
	}
	return &clientCopy, nil
}

type googleACMERelayTransport struct {
	Base  http.RoundTripper
	Token string
}

func (t *googleACMERelayTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, errors.New("Google ACME relay: request URL is required")
	}
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	if isGoogleRelayDirectoryRequest(req.URL) || !isGoogleACMEURL(req.URL) {
		return base.RoundTrip(req)
	}
	if req.Method != http.MethodGet && req.Method != http.MethodHead && req.Method != http.MethodPost {
		return nil, fmt.Errorf("Google ACME relay: method %q is not supported", req.Method)
	}

	forwarded := req.Clone(req.Context())
	forwarded.URL = &url.URL{Scheme: "https", Host: googleRelayHost, Path: googleRelayPath}
	forwarded.Method = http.MethodPost
	forwarded.Host = ""
	forwarded.RequestURI = ""
	forwarded.Header = req.Header.Clone()
	if forwarded.Header == nil {
		forwarded.Header = make(http.Header)
	}
	forwarded.Header.Del("Proxy-Authorization")
	forwarded.Header.Del("Proxy-Connection")
	forwarded.Header.Set(googleRelayTargetHeader, req.URL.String())
	forwarded.Header.Set(googleRelayMethodHeader, req.Method)
	forwarded.Header.Set(googleRelayTokenHeader, t.Token)

	resp, err := base.RoundTrip(forwarded)
	if err != nil {
		return nil, err
	}
	resp.Request = req
	return resp, nil
}

func isGoogleRelayDirectoryRequest(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), googleRelayHost) || u.Port() != "" {
		return false
	}
	return u.Path == "/google" || u.Path == "/acme/google/directory"
}

func isGoogleACMEURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && strings.EqualFold(u.Hostname(), googleACMEHost) &&
		u.Port() == "" && u.User == nil && u.Fragment == "" && u.Opaque == ""
}
