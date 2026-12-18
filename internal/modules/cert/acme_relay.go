package cert

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	googleACMEHost          = "dv.acme-v02.api.pki.goog"
	googleACMEDirectoryURL  = "https://" + googleACMEHost + "/directory"
	googleRelayHost         = "acme.hanyuxin.cv"
	googleRelayOrigin       = "https://" + googleRelayHost
	googleRelayPath         = "/relay"
	googleRelayTokenEnv     = "ACME_RELAY_TOKEN"
	googleRelayTargetHeader = "X-ACME-Target"
	googleRelayMethodHeader = "X-ACME-Original-Method"
	googleRelayTokenHeader  = "X-ACME-Relay-Token"
)

func isGoogleRelayDirectory(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), googleRelayHost) ||
		u.Port() != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return u.Path == "/google" || u.Path == "/acme/google/directory"
}

func canonicalACMEDirectoryURL(raw string) string {
	if isGoogleRelayDirectory(raw) {
		return googleACMEDirectoryURL
	}
	return raw
}

func withGoogleACMERelay(client *http.Client, token string) (*http.Client, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("%s 未配置，无法通过 Google ACME 网关签发", googleRelayTokenEnv)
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
