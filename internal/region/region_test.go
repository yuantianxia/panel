package region

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"CN", China}, {" cn ", China}, {"US", Abroad}, {"", Unknown}, {"USA", Unknown}, {"??", Unknown},
	} {
		if got := Classify(tc.input); got != tc.want {
			t.Errorf("Classify(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestDefaultProvidersUseHTTPSAndParseCountry(t *testing.T) {
	if len(defaultDetector.providers) != 3 {
		t.Fatalf("expected three region providers, got %d", len(defaultDetector.providers))
	}
	bodies := [][]byte{
		[]byte(`{"success":true,"country_code":"CN","ip":"203.0.113.7"}`),
		[]byte(`{"country_code":"US","ip":"203.0.113.9"}`),
		[]byte("当前 IP：203.0.113.11  来自于：中国 河北 唐山  移动\n"),
	}
	for i, source := range defaultDetector.providers {
		parsed, err := url.Parse(source.url)
		if err != nil || parsed.Scheme != "https" {
			t.Errorf("provider %q must use HTTPS, url=%q err=%v", source.name, source.url, err)
		}
		country, ip, err := source.parse(bodies[i])
		if err != nil || country == "" || ip == "" {
			t.Errorf("provider %q response parse failed, country=%q ip=%q err=%v", source.name, country, ip, err)
		}
	}
}

func TestIPIPFallbackOnlyConfirmsChina(t *testing.T) {
	parse := defaultDetector.providers[2].parse
	country, ip, err := parse([]byte("当前 IP：203.0.113.7  来自于：中国 河北 唐山  移动\n"))
	if err != nil || country != "CN" || ip != "203.0.113.7" {
		t.Fatalf("China response parse = %q %q %v", country, ip, err)
	}
	if _, _, err := parse([]byte("当前 IP：203.0.113.8  来自于：美国 加利福尼亚\n")); err == nil {
		t.Fatal("non-China response must not claim an overseas country code")
	}
	for _, location := range []string{"中国香港", "中国台湾", "中国澳门", "中国 香港", "中国 台湾", "中国 台湾省", "中国 澳门特别行政区"} {
		if _, _, err := parse([]byte("当前 IP：203.0.113.8  来自于：" + location + "\n")); err == nil {
			t.Errorf("non-mainland location %q must not select mainland mirrors", location)
		}
	}
	if _, _, err := parse([]byte("当前 IP：not-an-ip  来自于：中国 河北\n")); err == nil {
		t.Fatal("invalid reported IP must be rejected")
	}
}

func TestDetectUsesProviderFallbackAndCaches(t *testing.T) {
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer first.Close()
	secondCalls := 0
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		secondCalls++
		_, _ = w.Write([]byte(`{"success":true,"country_code":"CN","ip":"203.0.113.7"}`))
	}))
	defer second.Close()
	d := newDetector(second.Client(), []provider{
		{name: "first", url: first.URL, parse: func([]byte) (string, string, error) { return "", "", nil }},
		{name: "second", url: second.URL, parse: func(body []byte) (string, string, error) {
			if !strings.Contains(string(body), "CN") {
				return "", "", nil
			}
			return "CN", "203.0.113.7", nil
		}},
	})
	now := time.Now()
	got := d.detect(now)
	if !got.IsChina() || got.IP != "203.0.113.7" || got.Provider != "second" {
		t.Fatalf("unexpected result: %+v", got)
	}
	_ = d.detect(now.Add(10 * time.Minute))
	if secondCalls != 1 {
		t.Fatalf("cached result should not probe again, calls=%d", secondCalls)
	}
}

func TestDetectFallsBackToIPIPForMainlandEgress(t *testing.T) {
	failed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer failed.Close()
	ipip := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("当前 IP：203.0.113.7  来自于：中国 河北 唐山  移动\n"))
	}))
	defer ipip.Close()
	d := newDetector(ipip.Client(), []provider{
		{name: "first", url: failed.URL, parse: func([]byte) (string, string, error) { return "", "", nil }},
		{name: "second", url: failed.URL, parse: func([]byte) (string, string, error) { return "", "", nil }},
		{name: "ipip.net", url: ipip.URL, parse: defaultDetector.providers[2].parse},
	})
	got := d.detect(time.Now())
	if !got.IsChina() || got.IP != "203.0.113.7" || got.Provider != "ipip.net" {
		t.Fatalf("unexpected fallback result: %+v", got)
	}
}

func TestDetectFailureDefaultsUnknownThenRetries(t *testing.T) {
	d := newDetector(&http.Client{Timeout: time.Second}, []provider{{
		name: "bad", url: "http://127.0.0.1:1", parse: func([]byte) (string, string, error) { return "", "", nil },
	}})
	now := time.Now()
	if got := d.detect(now); got.Code != Unknown || got.IsChina() {
		t.Fatalf("failure should return unknown: %+v", got)
	}
	if got := d.detect(now.Add(30 * time.Second)); got.Code != Unknown {
		t.Fatalf("unknown result should be briefly cached: %+v", got)
	}
	if !d.cacheTill.Equal(now.Add(time.Minute)) {
		t.Fatalf("unknown cache TTL mismatch: %s", d.cacheTill)
	}
}

func TestDetectRequiresReportedPublicIP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"country_code":"CN"}`))
	}))
	defer server.Close()
	d := newDetector(server.Client(), []provider{{
		name: "missing-ip", url: server.URL,
		parse: func(body []byte) (string, string, error) {
			var value struct {
				CountryCode string `json:"country_code"`
				IP          string `json:"ip"`
			}
			if err := json.Unmarshal(body, &value); err != nil {
				return "", "", err
			}
			return value.CountryCode, value.IP, nil
		},
	}})
	if got := d.detect(time.Now()); got.Code != Unknown || got.IP != "" {
		t.Fatalf("missing public IP must not drive source selection: %+v", got)
	}
}

func TestDetectRejectsMalformedReportedIP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"country_code":"CN","ip":"not-an-ip"}`))
	}))
	defer server.Close()
	d := newDetector(server.Client(), []provider{{
		name: "malformed-ip", url: server.URL,
		parse: func(body []byte) (string, string, error) {
			var value struct {
				CountryCode string `json:"country_code"`
				IP          string `json:"ip"`
			}
			if err := json.Unmarshal(body, &value); err != nil {
				return "", "", err
			}
			return value.CountryCode, value.IP, nil
		},
	}})
	if got := d.detect(time.Now()); got.Code != Unknown {
		t.Fatalf("malformed IP must not drive source selection: %+v", got)
	}
}
