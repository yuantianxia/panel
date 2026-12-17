// 服务商转译层：规范记录类型/值 ↔ 各服务商 SDK 期望的表示。
// 差异点：
//   - MX 优先级：阿里云/腾讯云/百度/京东走独立参数，值只存域名；
//     华为/火山/Route53 把 "优先级 域名" 放在记录值字符串里；
//     Cloudflare 走 Priority 参数。
//   - SRV：阿里云/腾讯云/华为/Route53/火山 值为 "优先级 权重 端口 目标"；
//     京东云 优先级/端口走独立字段，值存 "权重 目标"；
//     Azure/Cloudflare 为结构化字段。
//   - CAA：字符串型（'0 issue "ca.com"'，火山/京东直传）除 Azure/Cloudflare 结构化。
//   - URL 转发：阿里云 REDIRECT_URL/FORWARD_URL，腾讯云 URL/URL1。
//   - TXT：Route53 值需带引号，其余原样。
package dns

import (
	"fmt"
	"strings"
)

// providerOut 转译结果：服务商侧类型与值及结构化字段。
type providerOut struct {
	Type     string
	Value    string
	Priority int // MX/SRV 优先级、CAA flags（独立参数的服务商使用）
	Weight   int // SRV 权重
	Port     int // SRV 端口
	Tag      string // CAA tag（issue/issuewild/iodef）
}

// 优先级走独立参数的服务商（MX 需拆值）；其余（华为/火山/Route53）优先级嵌在值字符串里。
var mxPriorityParamProviders = map[string]bool{
	"aliyun": true, "tencentcloud": true, "baiducloud": true,
	"jdcloud": true, "azure": true, "cloudflare": true,
}

// SRV/CAA 使用结构化字段的服务商（其余为字符串 RFC 格式直传）。
var structuredRecordProviders = map[string]bool{"azure": true, "cloudflare": true}

// SRV 优先级/端口走独立字段的服务商（值只存 "权重 目标"，京东云 AddRR 模型 MxPriority/Port 注释如此定义）。
var srvPortProviders = map[string]bool{"jdcloud": true}

// translateOut 规范 (类型, 值) → 服务商侧表示。
func translateOut(providerID, rtype, value string) (providerOut, error) {
	out := providerOut{Type: providerType(providerID, rtype), Value: value}
	switch rtype {
	case "MX":
		parts := strings.Fields(value)
		if len(parts) == 2 {
			if p, ok := validUint(parts[0], 65535); ok && validDomain(parts[1]) {
				if mxPriorityParamProviders[providerID] {
					out.Value = parts[1]
					out.Priority = p
				}
				// 字符串型服务商：值保持 "优先级 域名" 原样
			}
		}
	case "SRV":
		parts := strings.Fields(value)
		if len(parts) == 4 {
			p, _ := validUint(parts[0], 65535)
			w, _ := validUint(parts[1], 65535)
			pt, _ := validUint(parts[2], 65535)
			if structuredRecordProviders[providerID] {
				out.Priority, out.Weight, out.Port = p, w, pt
				out.Value = parts[3]
			} else if srvPortProviders[providerID] {
				out.Priority, out.Weight, out.Port = p, w, pt
				out.Value = fmt.Sprintf("%d %s", w, parts[3])
			}
			// 其余字符串型服务商：值保持 "优先级 权重 端口 目标" 原样
		}
	case "CAA":
		parts := splitQuoted(value)
		if len(parts) == 3 {
			p, _ := validUint(parts[0], 255)
			if structuredRecordProviders[providerID] {
				out.Priority = p
				out.Tag = parts[1]
				out.Value = strings.Trim(parts[2], `"`)
			}
			// 字符串型服务商：值保持 'flags tag "value"' 原样
		}
	}
	return out, nil
}

// canonicalMX 服务商列表值 → 规范 "优先级 域名"（独立优先级参数的服务商回读时拼装）。
func canonicalMX(value string, priority int) string {
	value = strings.TrimSpace(value)
	if priority <= 0 {
		return value
	}
	if parts := strings.Fields(value); len(parts) == 2 {
		if _, ok := validUint(parts[0], 65535); ok {
			return value // 已带优先级前缀
		}
	}
	return fmt.Sprintf("%d %s", priority, value)
}

// canonicalSRV 结构化 SRV → 规范 "优先级 权重 端口 目标"。
func canonicalSRV(priority, weight, port int, target string) string {
	return fmt.Sprintf("%d %d %d %s", priority, weight, port, strings.TrimSpace(target))
}

// canonicalCAA 结构化 CAA → 规范 'flags tag "value"'。
func canonicalCAA(flags int, tag, value string) string {
	return fmt.Sprintf(`%d %s "%s"`, flags, strings.TrimSpace(tag), strings.TrimSpace(value))
}

// stripTXTQuotes 服务商 TXT 展示值去引号（Route53 等 RRset 存储带引号形式）。
func stripTXTQuotes(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && strings.HasPrefix(v, `"`) && strings.HasSuffix(v, `"`) {
		return v[1 : len(v)-1]
	}
	return v
}
