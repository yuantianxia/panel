package ai

import (
	"errors"
	"testing"
	"unicode/utf8"
)

func TestTruncateStrRuneSafe(t *testing.T) {
	raw := `AI 服务错误（HTTP 403）：{"error":{"message":"该令牌点数不足，请前往控制台充值后重试"}}`
	got := truncateStr(raw, 28)
	if !utf8.ValidString(got) {
		t.Fatalf("截断结果出现非法 UTF-8 字节: %q", got)
	}
	if len([]rune(got)) != 29 { // 28 runes + '…'
		t.Fatalf("期望 29 个 rune，实际 %d: %q", len([]rune(got)), got)
	}
}

func TestIsNonRetryable(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("AI 服务错误（HTTP 403）：该令牌点数不足"), true},
		{errors.New("HTTP 401 unauthorized"), true},
		{errors.New("insufficient_quota"), true},
		{errors.New("HTTP 429 rate limit exceeded"), false},
		{errors.New("context deadline exceeded"), false},
	}
	for _, tc := range cases {
		if got := IsNonRetryable(tc.err); got != tc.want {
			t.Fatalf("IsNonRetryable(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
