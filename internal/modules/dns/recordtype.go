// 规范记录类型（canonical）：面板侧统一的类型与记录值表示，与各服务商
// API 的差异由 translate.go 转译。规范格式：
//
//	MX    "优先级 邮箱域名"        如 10 mail.example.com
//	SRV   "优先级 权重 端口 目标"   如 10 60 5060 sip.example.com
//	CAA   'flags tag "value"'      如 0 issue "letsencrypt.org"
//	URL   完整跳转地址              如 https://example.com/path
//	HTTPS/SVCB  RFC 9460          如 1 example.com alpn=h2
package dns

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// typeMeta 规范类型元数据（服务端校验 + 导入解析共用）。
type typeMeta struct {
	Label string // 展示名
	Kind  string // ipv4 | ipv6 | domain | text | url | mx | srv | caa | ptr | svcb
}

var TYPE_META = map[string]typeMeta{
	"A":           {Label: "A", Kind: "ipv4"},
	"AAAA":        {Label: "AAAA", Kind: "ipv6"},
	"CNAME":       {Label: "CNAME", Kind: "domain"},
	"TXT":         {Label: "TXT", Kind: "text"},
	"MX":          {Label: "MX", Kind: "mx"},
	"NS":          {Label: "NS", Kind: "domain"},
	"SRV":         {Label: "SRV", Kind: "srv"},
	"CAA":         {Label: "CAA", Kind: "caa"},
	"PTR":         {Label: "PTR", Kind: "domain"},
	"REDIRECT_URL": {Label: "显性URL", Kind: "url"},
	"FORWARD_URL":  {Label: "隐性URL", Kind: "url"},
	"HTTPS":       {Label: "HTTPS", Kind: "svcb"},
	"SVCB":        {Label: "SVCB", Kind: "svcb"},
}

// typeAliases 导入/输入时的别名 → 规范类型。
var typeAliases = map[string]string{
	"显性URL": "REDIRECT_URL", "URL": "REDIRECT_URL",
	"隐性URL": "FORWARD_URL", "URL1": "FORWARD_URL",
}

// canonicalType 输入类型 → 规范类型（未知返回空）。
func canonicalType(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if _, ok := TYPE_META[s]; ok {
		return s
	}
	return typeAliases[strings.TrimSpace(s)]
}

// validDomain 宽松域名校验：标签合法、无空格、允许通配符与下划线（SRV 服务名）。
func validDomain(s string) bool {
	s = strings.TrimSuffix(s, ".")
	if s == "" || len(s) > 253 {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "*" || label == "" {
			continue
		}
		if len(label) > 63 {
			return false
		}
		for _, r := range label {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
				r == '-', r == '_', r == '*':
			default:
				return false
			}
		}
	}
	return true
}

func validUint(s string, max int) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > max {
		return 0, false
	}
	return n, true
}

// normalizeValue 把「分离输入」（MX 优先级、SRV 权重端口等独立字段）与可能
// 已带前缀的 value 组装为规范格式；value 已是规范格式时原样校验返回。
func normalizeValue(rtype, value string, priority, weight, port int) (string, error) {
	value = strings.TrimSpace(value)
	meta, ok := TYPE_META[rtype]
	if !ok {
		return "", fmt.Errorf("不支持的记录类型: %s", rtype)
	}
	if value == "" {
		return "", fmt.Errorf("%s 记录值不能为空", meta.Label)
	}
	switch meta.Kind {
	case "ipv4":
		if net.ParseIP(value) == nil || net.ParseIP(value).To4() == nil {
			return "", fmt.Errorf("A 记录值应为 IPv4 地址，如 1.2.3.4")
		}
	case "ipv6":
		ip := net.ParseIP(value)
		if ip == nil || !strings.Contains(value, ":") {
			return "", fmt.Errorf("AAAA 记录值应为 IPv6 地址，如 2001:db8::1")
		}
	case "domain":
		value = strings.TrimSuffix(value, ".")
		if !validDomain(value) {
			return "", fmt.Errorf("%s 记录值应为合法域名: %s", meta.Label, value)
		}
	case "url":
		if !strings.HasPrefix(value, "http://") && !strings.HasPrefix(value, "https://") {
			return "", fmt.Errorf("%s 记录值应为完整跳转地址，以 http:// 或 https:// 开头", meta.Label)
		}
	case "mx":
		return normalizeMX(value, priority)
	case "srv":
		return normalizeSRV(strings.TrimSuffix(value, "."), priority, weight, port)
	case "caa":
		return normalizeCAA(value)
	case "svcb":
		return normalizeSVCB(value)
	case "text":
		return strings.Trim(value, `"`), nil
	}
	return value, nil
}

// normalizeMX MX：分离优先级 + 域名，或 value 已带 "10 mail" 前缀。
func normalizeMX(value string, priority int) (string, error) {
	if parts := strings.Fields(value); len(parts) == 2 {
		if p, ok := validUint(parts[0], 65535); ok && validDomain(parts[1]) {
			if priority > 0 {
				p = priority
			}
			return fmt.Sprintf("%d %s", p, strings.TrimSuffix(parts[1], ".")), nil
		}
	}
	value = strings.TrimSuffix(value, ".")
	if !validDomain(value) {
		return "", fmt.Errorf("MX 记录值应为邮件服务器域名，如 mail.example.com")
	}
	if priority <= 0 {
		priority = 10
	}
	if priority > 65535 {
		return "", fmt.Errorf("MX 优先级超出范围 0-65535")
	}
	return fmt.Sprintf("%d %s", priority, value), nil
}

// normalizeSRV SRV：value 为 "优先级 权重 端口 目标"，或分离字段 + 目标域名。
func normalizeSRV(value string, priority, weight, port int) (string, error) {
	parts := strings.Fields(value)
	if len(parts) == 4 {
		p, ok1 := validUint(parts[0], 65535)
		w, ok2 := validUint(parts[1], 65535)
		pt, ok3 := validUint(parts[2], 65535)
		if ok1 && ok2 && ok3 && validDomain(parts[3]) {
			return fmt.Sprintf("%d %d %d %s", p, w, pt, strings.TrimSuffix(parts[3], ".")), nil
		}
		return "", fmt.Errorf("SRV 记录值格式应为：优先级 权重 端口 目标域名（如 10 60 5060 sip.example.com）")
	}
	value = strings.TrimSuffix(value, ".")
	if !validDomain(value) {
		return "", fmt.Errorf("SRV 记录值格式应为：优先级 权重 端口 目标域名（如 10 60 5060 sip.example.com）")
	}
	if port <= 0 || port > 65535 || priority < 0 || priority > 65535 || weight < 0 || weight > 65535 {
		return "", fmt.Errorf("SRV 需填写端口（1-65535），优先级/权重取值 0-65535")
	}
	return fmt.Sprintf("%d %d %d %s", priority, weight, port, value), nil
}

// normalizeCAA CAA：'flags tag "value"'，value 可整体或分离输入。
func normalizeCAA(value string) (string, error) {
	parts := splitQuoted(value)
	if len(parts) != 3 {
		return "", fmt.Errorf(`CAA 记录值格式应为：0 issue "ca.example.com"`)
	}
	if _, ok := validUint(parts[0], 255); !ok {
		return "", fmt.Errorf("CAA flags 应为 0-255 的数字")
	}
	tag := strings.ToLower(parts[1])
	if tag != "issue" && tag != "issuewild" && tag != "iodef" {
		return "", fmt.Errorf("CAA tag 应为 issue / issuewild / iodef")
	}
	return fmt.Sprintf(`%s %s "%s"`, parts[0], tag, strings.Trim(parts[2], `"`)), nil
}

// normalizeSVCB HTTPS/SVCB：RFC 9460 "priority target [svcbparams]"。
func normalizeSVCB(value string) (string, error) {
	parts := strings.Fields(value)
	if len(parts) < 2 {
		return "", fmt.Errorf("%s 记录值格式应为：优先级 目标域名 [参数]，如 1 example.com alpn=h2", strings.ToUpper(value))
	}
	if _, ok := validUint(parts[0], 65535); !ok {
		return "", fmt.Errorf("优先级应为 0-65535 的数字")
	}
	target := parts[1]
	if target != "." {
		target = strings.TrimSuffix(target, ".")
	}
	if !validDomain(target) && target != "." {
		return "", fmt.Errorf("目标应为合法域名或 .")
	}
	parts[1] = target
	return strings.Join(parts, " "), nil
}

// splitQuoted 按空白分词，双引号内视为一个词（保留引号）。
func splitQuoted(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			cur.WriteRune(r)
		case (r == ' ' || r == '\t') && !inQuote:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// parsedRecord 导入解析出的单条记录。
type parsedRecord struct {
	Line     int    // 源文本行号（1 起）
	Sub      string // 相对记录名（"" 即根域名）
	Type     string // 规范类型
	Value    string // 规范记录值
	TTL      int
	Priority int
	Weight   int
	Port     int
}

// parseRecordText 批量导入文本解析：zone 文件风格，每行一条——
//
//	www A 1.2.3.4
//	@ MX 10 mail.example.com
//	_sip._tcp SRV 10 60 5060 sip.example.com
//	@ CAA 0 issue "letsencrypt.org"
//	www 600 IN CNAME cdn.example.com.
//
// 支持注释（# 或 ;）、@ 表示根域名、TTL 可省略（用 defaultTTL）。
func parseRecordText(text, zone string, defaultTTL int) ([]parsedRecord, []error) {
	var out []parsedRecord
	var errs []error
	for i, line := range strings.Split(text, "\n") {
		lineNo := i + 1
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		rec, err := parseRecordLine(line, zone, defaultTTL)
		if err != nil {
			errs = append(errs, fmt.Errorf("第 %d 行: %v", lineNo, err))
			continue
		}
		rec.Line = lineNo
		out = append(out, rec)
	}
	return out, errs
}

// parseRecordLine 单行解析：name [ttl] [IN] type rdata...（ttl 与 IN 可省略可换位）。
func parseRecordLine(line, zone string, defaultTTL int) (parsedRecord, error) {
	tokens := splitQuoted(line)
	if len(tokens) < 3 {
		return parsedRecord{}, fmt.Errorf("格式应为：名称 类型 记录值 [TTL]，如 www A 1.2.3.4")
	}
	idx := 0
	// 首个 token：记录名（含 @）。若为纯数字则其为 TTL（值优先格式）。
	name := tokens[idx]
	ttl := defaultTTL
	idx++
	if _, err := strconv.Atoi(name); err == nil {
		ttl, _ = validUint(name, 86400*7)
		name = tokens[idx]
		idx++
	}
	if name == "" {
		return parsedRecord{}, fmt.Errorf("缺少记录名")
	}
	// 类型 token（允许中间夹 IN / TTL）。
	rtype := ""
	for ; idx < len(tokens); idx++ {
		tok := tokens[idx]
		if strings.EqualFold(tok, "IN") {
			continue
		}
		if t, err := strconv.Atoi(tok); err == nil && t >= 0 && t <= 86400*7 {
			ttl = t
			continue
		}
		if ct := canonicalType(tok); ct != "" {
			rtype = ct
			idx++
			break
		}
		return parsedRecord{}, fmt.Errorf("未知记录类型: %s", tok)
	}
	if rtype == "" {
		return parsedRecord{}, fmt.Errorf("缺少记录类型")
	}
	rdataTokens := tokens[idx:]
	if len(rdataTokens) >= 2 {
		last := rdataTokens[len(rdataTokens)-1]
		if t, err := strconv.Atoi(last); err == nil && t >= 0 && t <= 86400*7 {
			// 兼容「名称 类型 记录值 [TTL]」末尾 TTL；TXT 仅在值带引号时剥离，避免误吞纯数字文本
			if rtype != "TXT" || strings.HasSuffix(rdataTokens[len(rdataTokens)-2], "\"") {
				ttl = t
				rdataTokens = rdataTokens[:len(rdataTokens)-1]
			}
		}
	}
	rdata := strings.Join(rdataTokens, " ")
	if rdata == "" {
		return parsedRecord{}, fmt.Errorf("缺少记录值")
	}

	// 记录名 → 相对名：去尾点；匹配 zone 后缀则剥离；@ 表示根域名。
	sub := strings.TrimSuffix(strings.TrimSpace(name), ".")
	if sub != "@" && sub != "" {
		z := strings.ToLower(zone)
		lower := strings.ToLower(sub)
		if lower == z {
			sub = "@"
		} else if strings.HasSuffix(lower, "."+z) {
			sub = sub[:len(sub)-len(z)-1]
		}
	}

	value, priority, weight, port, err := parseRData(rtype, rdata)
	if err != nil {
		return parsedRecord{}, err
	}
	value, err = normalizeValue(rtype, value, priority, weight, port)
	if err != nil {
		return parsedRecord{}, err
	}
	return parsedRecord{Sub: sub, Type: rtype, Value: value, TTL: ttl, Priority: priority, Weight: weight, Port: port}, nil
}

// parseRData 规范类型对应的记录值解析：返回分离字段（MX 优先级、SRV 三元组），
// 其余类型返回整体字符串。
func parseRData(rtype, rdata string) (value string, priority, weight, port int, err error) {
	meta := TYPE_META[rtype]
	switch meta.Kind {
	case "mx":
		parts := strings.Fields(rdata)
		if len(parts) == 2 {
			if p, ok := validUint(parts[0], 65535); ok {
				return parts[1], p, 0, 0, nil
			}
		}
		return rdata, 0, 0, 0, nil
	case "srv":
		parts := strings.Fields(rdata)
		if len(parts) == 4 {
			p, ok1 := validUint(parts[0], 65535)
			w, ok2 := validUint(parts[1], 65535)
			pt, ok3 := validUint(parts[2], 65535)
			if !ok1 || !ok2 || !ok3 {
				return "", 0, 0, 0, fmt.Errorf("SRV 优先级/权重/端口应为 0-65535 数字")
			}
			return parts[3], p, w, pt, nil
		}
		return rdata, 0, 0, 0, nil
	case "caa":
		parts := splitQuoted(rdata)
		if len(parts) == 3 {
			p, ok := validUint(parts[0], 255)
			if !ok {
				return "", 0, 0, 0, fmt.Errorf("CAA flags 应为 0-255 数字")
			}
			return rdata, p, 0, 0, nil
		}
		return rdata, 0, 0, 0, nil
	case "text":
		return strings.Trim(rdata, `"`), 0, 0, 0, nil
	default:
		return rdata, 0, 0, 0, nil
	}
}
