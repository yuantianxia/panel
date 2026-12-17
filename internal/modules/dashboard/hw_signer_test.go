// hw_signer_test.go —— 华为云 AK/SK 签名回归：直接复用官方 SDK
// core/auth/signer/signer_test.go 的两组测试向量（固定 AK/SK/日期与期望签名），
// 保证手写签名器与官方 SDK 逐字节一致（APIGW.0301 验签失败回归）。
package dashboard

import (
	"encoding/hex"
	"testing"
)

func hexEncodeHash(b []byte) string {
	return hex.EncodeToString(sha256Sum(b))
}


// 向量与官方 SDK signer_test.go 完全一致：
// GET https://example.huaweicloud.com/path?limit=1，X-Sdk-Date: 20060102T150405Z
// POST https://example.huaweicloud.com/path?key=value，同日期，
// body {"Name":"test","Id":1}，Content-Type: application/json（不参与签名）。
func TestHuaweiSignerMatchesSDKVectors(t *testing.T) {
	s := hwSigner{ak: "AccessKey", sk: "SecretKey"}
	emptyHash := hexEncodeHash([]byte{})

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
			bodyHash: emptyHash,
			want: "SDK-HMAC-SHA256 Access=AccessKey, SignedHeaders=x-sdk-date, " +
				"Signature=5a2ce64c865e0e6046321c6f3d5a77ba8413eeaf355c3166c03d58d02ac79624",
		},
		{
			// SDK 的 json.Encoder.Encode 会追加尾部换行，官方向量 body 为 {...}\n
			name:     "post json body",
			method:   "POST",
			query:    "key=value",
			path:     "/path",
			bodyHash: hexEncodeHash([]byte("{\"Name\":\"test\",\"Id\":1}\n")),
			want: "SDK-HMAC-SHA256 Access=AccessKey, SignedHeaders=x-sdk-date, " +
				"Signature=cecc2af119b18ab70b4d094c0750f3b42c02f254903179a0fc2cc72fc9db4f59",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := s.hwSign(c.method, c.query, c.path, c.bodyHash, "20060102T150405Z")
			if got != c.want {
				t.Fatalf("签名与官方 SDK 向量不符\n want: %s\n got:  %s", c.want, got)
			}
		})
	}

	// canonical URI 必须补尾斜杠（服务端按同规则规范化）
	if got := canonicalURI("/v3/projects"); got != "/v3/projects/" {
		t.Fatalf("canonical URI 应补尾斜杠: %s", got)
	}
}
