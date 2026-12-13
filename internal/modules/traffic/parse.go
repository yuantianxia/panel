package traffic

import (
	"encoding/json"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Nginx clupanel 日志格式（combined 追加 xff 字段）：
//   $remote_addr - $remote_user [$time_local] "$request" $status $body_bytes_sent "$http_referer" "$http_user_agent" xff="$http_x_forwarded_for"
// 兼容旧 combined 行（无 xff 字段）。
var combinedRe = regexp.MustCompile(`^(\S+) \S+ \S+ \[([^\]]+)\] "([^"]*)" (\d{3}) (\d+|-)(?: "([^"]*)" "([^"]*)")?(?: xff="([^"]*)")?`)

// logLine 解析出的一行日志的统计所需子集。
type logLine struct {
	ip    string
	at    time.Time
	day   string
	bytes int64
}

// parseCombined 解析一行站点访问日志；非标准格式（用户改过 log_format）返回 false 丢弃。
func parseCombined(line string) (logLine, bool) {
	m := combinedRe.FindStringSubmatch(line)
	if m == nil {
		return logLine{}, false
	}
	at, err := time.Parse("02/Jan/2006:15:04:05 -0700", m[2])
	if err != nil {
		return logLine{}, false
	}
	var bytes int64
	if m[5] != "-" {
		bytes, _ = strconv.ParseInt(m[5], 10, 64)
	}
	return logLine{ip: realIP(m[1], m[8]), at: at, day: at.Format("2006-01-02"), bytes: bytes}, true
}

// realIP 提取真实访客 IP：
// CDN 回源时 $remote_addr 是 CDN 节点，X-Forwarded-For 链（client, proxy1, …）的
// 最左侧非内网 IP 即真实访客——取 XFF 第一个公网地址；无 XFF 或全为内网时回落 $remote_addr
// （直连访客通常不携带 XFF，$remote_addr 即真实 IP）。
func realIP(remote, xff string) string {
	if xff != "" && xff != "-" {
		for _, part := range strings.Split(xff, ",") {
			p := strings.TrimSpace(part)
			if p == "" {
				continue
			}
			if host, _, err := net.SplitHostPort(p); err == nil {
				p = host // 容错：个别代理会带端口
			}
			ip := net.ParseIP(p)
			if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
				continue // 内网/回环/非法片段：跳过，继续沿链找
			}
			return p
		}
	}
	return remote
}

// parseCaddyJSON 解析 Caddy JSON 访问日志一行（logging.logs.* access logger，
// file output 单行 JSON）。统计只需 ip/at/day/bytes，字段缺失或格式不符丢弃。
//   {"ts":1733..., "request":{"client_ip":"1.2.3.4","remote_ip":"5.6.7.8","headers":{...}}, "size":123}
// Caddy ≥2.7 写 client_ip（可被 trusted_proxies 还原），旧版只有 remote_ip；
// CDN 场景 XFF 取 headers 里的 X-Forwarded-For（与 nginx combined 的 xff 字段同口径）。
func parseCaddyJSON(line string) (logLine, bool) {
	var rec struct {
		Ts      float64 `json:"ts"`
		Size    int64   `json:"size"`
		Request struct {
			ClientIP string                     `json:"client_ip"`
			RemoteIP string                     `json:"remote_ip"`
			Headers  map[string][]string        `json:"headers"`
		} `json:"request"`
	}
	if err := json.Unmarshal([]byte(line), &rec); err != nil {
		return logLine{}, false
	}
	if rec.Ts <= 0 {
		return logLine{}, false
	}
	remote := rec.Request.ClientIP
	if remote == "" {
		remote = rec.Request.RemoteIP
	}
	if remote == "" {
		return logLine{}, false
	}
	xff := ""
	for k, vs := range rec.Request.Headers {
		if strings.EqualFold(k, "X-Forwarded-For") && len(vs) > 0 {
			xff = vs[0]
			break
		}
	}
	at := time.Unix(int64(rec.Ts), 0)
	return logLine{ip: realIP(remote, xff), at: at, day: at.Format("2006-01-02"), bytes: rec.Size}, true
}
