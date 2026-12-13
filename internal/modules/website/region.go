package website

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// 引擎安装按地域选源：检测到国内出口 IP 走镜像站，海外走官方源。
// ip-api.com 免费端点只有 HTTP（HTTPS 返回空体），ipwho.is 走 HTTPS 兜底；
// 两者都失败时用官方源（安全默认）。成功结果缓存 30 分钟，避免每次安装都外呼。

const regionCacheTTL = 30 * time.Minute

var (
	regionMu    sync.Mutex
	regionCache regionResult
)

type regionResult struct {
	Code    string // "cn" | "intl" | "unknown"
	IP      string
	checked time.Time
}

// detectRegion 探测面板所在服务器的公网出口地域。
func detectRegion() regionResult {
	regionMu.Lock()
	defer regionMu.Unlock()
	if regionCache.Code != "" && time.Since(regionCache.checked) < regionCacheTTL {
		return regionCache
	}
	r := regionProbe()
	if r.Code != "unknown" {
		regionCache = r
	}
	return r
}

func regionProbe() regionResult {
	client := &http.Client{Timeout: 6 * time.Second}
	var v struct {
		CountryCode string `json:"countryCode"`
		Query       string `json:"query"`
	}
	if body, err := httpGetBody(client, "http://ip-api.com/json/?fields=countryCode,query"); err == nil &&
		json.Unmarshal(body, &v) == nil && v.CountryCode != "" {
		return regionResult{Code: classifyRegion(v.CountryCode), IP: v.Query, checked: time.Now()}
	}
	var w struct {
		Success     bool   `json:"success"`
		CountryCode string `json:"country_code"`
		IP          string `json:"ip"`
	}
	if body, err := httpGetBody(client, "https://ipwho.is/"); err == nil &&
		json.Unmarshal(body, &w) == nil && w.Success && w.CountryCode != "" {
		return regionResult{Code: classifyRegion(w.CountryCode), IP: w.IP, checked: time.Now()}
	}
	return regionResult{Code: "unknown", checked: time.Now()}
}

func httpGetBody(client *http.Client, url string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<10))
}

func classifyRegion(countryCode string) string {
	if strings.EqualFold(strings.TrimSpace(countryCode), "cn") {
		return "cn"
	}
	return "intl"
}
