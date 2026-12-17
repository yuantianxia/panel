// hwsign_test.go —— 签名回归：直接复用官方 SDK core/auth/signer/signer_test.go
// 的两组测试向量（固定 AK/SK/日期与期望签名），保证签名与官方 SDK 逐字节一致。
package hwsign

import (
	"encoding/hex"
	"testing"
)

func hashHex(b []byte) string { return hex.EncodeToString(sha256Sum(b)) }

// 向量与官方 SDK signer_test.go 完全一致：
// GET https://example.huaweicloud.com/path?limit=1，X-Sdk-Date: 20060102T150405Z
// POST 同路径 ?key=value，同日期，body {"Name":"test","Id":1}\n
// （SDK 的 json.Encoder.Encode 会追加尾部换行），Content-Type: application/json（不参与签名）。
func TestSignerMatchesSDKVectors(t *testing.T) {
	s := Signer{AK: "AccessKey", SK: "SecretKey"}

	cases := []struct {
		name     string
		method   string
		query    string
		path     string
		bodyHash string
		want     string
	}{
		{
			name:     "get with query",
			method:   "GET",
			query:    "limit=1",
			path:     "/path",
			bodyHash: hashHex([]byte{}),
			want: "SDK-HMAC-SHA256 Access=AccessKey, SignedHeaders=x-sdk-date, " +
				"Signature=5a2ce64c865e0e6046321c6f3d5a77ba8413eeaf355c3166c03d58d02ac79624",
		},
		{
			name:     "post json body",
			method:   "POST",
			query:    "key=value",
			path:     "/path",
			bodyHash: hashHex([]byte("{\"Name\":\"test\",\"Id\":1}\n")),
			want: "SDK-HMAC-SHA256 Access=AccessKey, SignedHeaders=x-sdk-date, " +
				"Signature=cecc2af119b18ab70b4d094c0750f3b42c02f254903179a0fc2cc72fc9db4f59",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := s.Sign(c.method, c.query, c.path, c.bodyHash, "20060102T150405Z")
			if got != c.want {
				t.Fatalf("签名与官方 SDK 向量不符\n want: %s\n got:  %s", c.want, got)
			}
		})
	}

	// canonical URI 必须补尾斜杠（服务端按同规则规范化）
	if got := CanonicalURI("/v3/projects"); got != "/v3/projects/" {
		t.Fatalf("canonical URI 应补尾斜杠: %s", got)
	}
	// 转义：'.' 与 '-' 不转义，'/' 之外的特殊字符转大写 hex
	if got := escape("hcss.l-instance"); got != "hcss.l-instance" {
		t.Fatalf("escape 不应转义 . 与 -: %s", got)
	}
	if got := escape("a b"); got != "a%20b" {
		t.Fatalf("空格应转义为 %%20: %s", got)
	}
}
