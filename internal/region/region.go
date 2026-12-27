// Package region detects the public egress IP and country of the server.
// Download-source decisions use the server egress location, not the browser IP.
package region

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	China   = "cn"
	Abroad  = "intl"
	Unknown = "unknown"

	cacheTTL = 30 * time.Minute
)

// Result describes the egress lookup used to select download sources.
type Result struct {
	Code        string    `json:"code"`
	CountryCode string    `json:"country_code,omitempty"`
	IP          string    `json:"public_ip,omitempty"`
	Provider    string    `json:"provider,omitempty"`
	CheckedAt   time.Time `json:"checked_at,omitempty"`
}

// IsChina reports whether the detected public egress IP is in mainland China.
func (r Result) IsChina() bool { return r.Code == China }

// Label returns a user-facing region label.
func (r Result) Label() string {
	switch r.Code {
	case China:
		return "中国大陆"
	case Abroad:
		return "海外"
	default:
		return "未知（按海外官方源处理）"
	}
}

// Classify maps an ISO 3166-1 alpha-2 country code to the supported source region.
func Classify(countryCode string) string {
	code := strings.ToUpper(strings.TrimSpace(countryCode))
	if len(code) != 2 || code[0] < 'A' || code[0] > 'Z' || code[1] < 'A' || code[1] > 'Z' {
		return Unknown
	}
	if code == "CN" {
		return China
	}
	return Abroad
}

type provider struct {
	name  string
	url   string
	parse func([]byte) (countryCode, ip string, err error)
}

type detector struct {
	mu        sync.Mutex
	client    *http.Client
	providers []provider
	cache     Result
	cacheTill time.Time
}

var defaultDetector = newDetector(&http.Client{Timeout: 4 * time.Second}, []provider{
	{
		name: "ipwho.is",
		url:  "https://ipwho.is/",
		parse: func(body []byte) (string, string, error) {
			var value struct {
				Success     bool   `json:"success"`
				CountryCode string `json:"country_code"`
				IP          string `json:"ip"`
			}
			if err := json.Unmarshal(body, &value); err != nil {
				return "", "", err
			}
			if !value.Success || value.CountryCode == "" {
				return "", "", fmt.Errorf("provider returned no country")
			}
			return value.CountryCode, value.IP, nil
		},
	},
	{
		name: "ipapi.co",
		url:  "https://ipapi.co/json/",
		parse: func(body []byte) (string, string, error) {
			var value struct {
				Error       bool   `json:"error"`
				CountryCode string `json:"country_code"`
				IP          string `json:"ip"`
			}
			if err := json.Unmarshal(body, &value); err != nil {
				return "", "", err
			}
			if value.Error || value.CountryCode == "" {
				return "", "", fmt.Errorf("provider returned no country")
			}
			return value.CountryCode, value.IP, nil
		},
	},
	{
		name: "ipip.net",
		url:  "https://myip.ipip.net/",
		parse: func(body []byte) (string, string, error) {
			// ipip.net provides a small text response rather than an API JSON
			// contract. Use it only as a positive mainland-China fallback. Other
			// locations remain unknown so they continue to select official sources.
			text := strings.TrimSpace(string(body))
			const locationMarker = "来自于"
			marker := strings.Index(text, locationMarker)
			if marker < 0 {
				return "", "", fmt.Errorf("provider returned no location")
			}
			location := strings.TrimLeft(strings.TrimSpace(text[marker+len(locationMarker):]), ":： ")
			parts := strings.Fields(location)
			if len(parts) < 2 || parts[0] != "中国" || isNonMainlandChinaRegion(parts[1]) {
				return "", "", fmt.Errorf("provider did not confirm mainland China")
			}
			ipStart := strings.Index(text, "IP")
			if ipStart < 0 {
				return "", "", fmt.Errorf("provider returned no IP")
			}
			ipText := strings.TrimLeft(strings.TrimSpace(text[ipStart+len("IP"):]), ":： ")
			ip, _, _ := strings.Cut(ipText, " ")
			if net.ParseIP(ip) == nil {
				return "", "", fmt.Errorf("provider returned invalid IP")
			}
			return "CN", ip, nil
		},
	},
})

func isNonMainlandChinaRegion(regionName string) bool {
	for _, prefix := range []string{"香港", "台湾", "澳门"} {
		if strings.HasPrefix(regionName, prefix) {
			return true
		}
	}
	return false
}

// Detect returns a cached public egress country lookup. Unknown or failed lookups
// select official sources and are briefly cached to avoid repeatedly probing.
func Detect() Result { return defaultDetector.detect(time.Now()) }

func newDetector(client *http.Client, providers []provider) *detector {
	return &detector{client: client, providers: providers}
}

func (d *detector) detect(now time.Time) Result {
	d.mu.Lock()
	defer d.mu.Unlock()
	if now.Before(d.cacheTill) {
		return d.cache
	}
	result := d.probe(now)
	d.cache = result
	ttl := cacheTTL
	if result.Code == Unknown {
		ttl = time.Minute
	}
	d.cacheTill = now.Add(ttl)
	return result
}

func (d *detector) probe(now time.Time) Result {
	for _, source := range d.providers {
		request, err := http.NewRequest(http.MethodGet, source.url, nil)
		if err != nil {
			continue
		}
		request.Header.Set("Accept", "application/json")
		response, err := d.client.Do(request)
		if err != nil {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 64<<10))
		closeErr := response.Body.Close()
		if response.StatusCode != http.StatusOK || readErr != nil || closeErr != nil {
			continue
		}
		country, ip, err := source.parse(body)
		code := Classify(country)
		ip = strings.TrimSpace(ip)
		if err == nil && code != Unknown && net.ParseIP(ip) != nil {
			return Result{Code: code, CountryCode: strings.ToUpper(strings.TrimSpace(country)), IP: ip, Provider: source.name, CheckedAt: now}
		}
	}
	return Result{Code: Unknown, CheckedAt: now}
}
