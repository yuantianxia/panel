// Package hwsign 华为云 AK/SK 请求签名（SDK-HMAC-SHA256）。
// 规则逐条对齐官方 SDK huaweicloud-sdk-go-v3 core/auth/signer：
//   - canonical URI 逐段 RFC3986 转义后强制补尾斜杠（服务端按同规则规范化后验签）；
//   - SignedHeaders 恒为 x-sdk-date（host/content-type 不参与签名，与 SDK 一致）；
//   - 转义仅 A-Za-z0-9 与 '_','-','~','.' 不转义；
//   - body 哈希恒为 sha256（JSON 内容型，无 UNSIGNED-PAYLOAD 分支）。
package hwsign

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const apiTimeout = 20 * time.Second

// Signer 持有一对云凭据。
type Signer struct{ AK, SK string }

// Sign 纯签名计算（不含网络），可对固定输入做向量回归。
// canonicalQ 为已规范化的查询串（CanonicalQueryString）。
func (s Signer) Sign(method, canonicalQ, path, bodyHash, sdkDate string) string {
	signedHeaders := "x-sdk-date"
	canonicalHeaders := "x-sdk-date:" + sdkDate + "\n"
	canonicalRequest := strings.Join([]string{method, CanonicalURI(path), canonicalQ, canonicalHeaders, signedHeaders, bodyHash}, "\n")
	stringToSign := "SDK-HMAC-SHA256\n" + sdkDate + "\n" + hex.EncodeToString(sha256Sum([]byte(canonicalRequest)))
	mac := hmac.New(sha256.New, []byte(s.SK))
	mac.Write([]byte(stringToSign))
	return fmt.Sprintf("SDK-HMAC-SHA256 Access=%s, SignedHeaders=%s, Signature=%s",
		s.AK, signedHeaders, hex.EncodeToString(mac.Sum(nil)))
}

// Do 签名并执行一次华为云 API 请求。
func (s Signer) Do(method, endpoint, path string, query url.Values, body []byte) ([]byte, error) {
	u := endpoint + path
	q := CanonicalQuery(query)
	if q != "" {
		u += "?" + q
	}
	sdkDate := time.Now().UTC().Format("20060102T150405Z")
	payload := body
	if payload == nil {
		payload = []byte{}
	}
	auth := s.Sign(method, q, path, hex.EncodeToString(sha256Sum(payload)), sdkDate)

	req, err := http.NewRequest(method, u, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Sdk-Date", sdkDate)
	req.Header.Set("Authorization", auth)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: apiTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d：%s", resp.StatusCode, truncateErr(b))
	}
	return b, nil
}

// CanonicalURI 规范化 URI：逐段转义后强制补尾斜杠。
// 官方 SDK 的 canonicalURI 会对不带尾斜杠的路径补 "/"，服务端按同一规则
// 规范化收到的 URI 再验签——不补斜杠签名必不匹配（APIGW.0301）。
func CanonicalURI(path string) string {
	if path == "" {
		path = "/"
	}
	segs := strings.Split(path, "/")
	for i, seg := range segs {
		segs[i] = escape(seg)
	}
	p := strings.Join(segs, "/")
	if p[len(p)-1] != '/' {
		p += "/"
	}
	return p
}

// CanonicalQuery 规范化查询串：键排序 + RFC3986 转义（与官方 SDK escape 一致）。
func CanonicalQuery(query url.Values) string {
	if len(query) == 0 {
		return ""
	}
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		vs := append([]string{}, query[k]...)
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, escape(k)+"="+escape(v))
		}
	}
	return strings.Join(parts, "&")
}

// escape RFC3986 转义：仅 A-Za-z0-9 与 '_','-','~','.' 不转义（对齐 SDK escape）。
func escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' ||
			c == '_' || c == '-' || c == '~' || c == '.' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func sha256Sum(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

func truncateErr(b []byte) string {
	s := strings.TrimSpace(string(b))
	runes := []rune(s)
	if len(runes) > 300 {
		return string(runes[:300]) + "…"
	}
	return s
}
