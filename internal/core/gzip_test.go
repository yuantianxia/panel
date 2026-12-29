package core

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func gzipTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api", Gzip())
	api.GET("/small", func(c *gin.Context) { OK(c, gin.H{"ok": true}) })
	api.GET("/large", func(c *gin.Context) {
		OK(c, gin.H{"data": strings.Repeat("面板指标数据-", 300)}) // > 1KB
	})
	api.GET("/zip", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/zip", bytes.Repeat([]byte{0x50, 0x4b}, 1024))
	})
	api.GET("/ws-skip", func(c *gin.Context) {
		OK(c, gin.H{"data": strings.Repeat("x", 3000)})
	})
	api.GET("/csv-large", func(c *gin.Context) {
		c.Header("Content-Type", "text/csv; charset=utf-8")
		_, _ = c.Writer.WriteString("\ufeff")
		for i := 0; i < 200; i++ {
			_, _ = c.Writer.WriteString("2001:db8::1,IPv6,80,4096,2026-12-29 10:00:00,2026-12-29 12:00:00,美国\n")
		}
	})
	api.GET("/csv-small", func(c *gin.Context) {
		c.Header("Content-Type", "text/csv; charset=utf-8")
		_, _ = c.Writer.WriteString("\ufeffIP,协议\n")
	})
	return r
}

func gzipCall(path, acceptEnc string, upgrade string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if acceptEnc != "" {
		req.Header.Set("Accept-Encoding", acceptEnc)
	}
	if upgrade != "" {
		req.Header.Set("Upgrade", upgrade)
		req.Header.Set("Connection", "Upgrade")
	}
	w := httptest.NewRecorder()
	gzipTestRouter().ServeHTTP(w, req)
	return w
}

// NET-OPT P1-6（E3）：小响应原样输出；大 JSON 压缩且可解压还原；
// 已压缩格式（zip）与 WS/Upgrade 请求直通。
func TestGzipDisabled(t *testing.T) {
	for _, s := range []string{"gzip;q=0", "*;q=1, gzip;q=0", "gzip;q=bogus"} {
		if w := gzipCall("/api/large", s, ""); w.Header().Get("Content-Encoding") != "" {
			t.Error(s)
		}
	}
}
func TestGzipMiddleware(t *testing.T) {
	// 小响应：不压缩
	w := gzipCall("/api/small", "gzip, deflate, br", "")
	if w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("小响应不应压缩: %q", w.Header().Get("Content-Encoding"))
	}
	if !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("小响应体不符: %s", w.Body.String())
	}

	// 大 JSON：压缩、可解压还原
	w = gzipCall("/api/large", "gzip, deflate, br", "")
	if w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("大 JSON 应压缩: %q", w.Header().Get("Content-Encoding"))
	}
	if w.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatal("缺 Vary: Accept-Encoding")
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatalf("响应体不是合法 gzip: %v", err)
	}
	raw, _ := io.ReadAll(zr)
	if !strings.Contains(string(raw), "面板指标数据-") {
		t.Fatalf("解压后应还原原始 JSON: %.60s", raw)
	}

	// 无 Accept-Encoding：不压缩
	w = gzipCall("/api/large", "", "")
	if w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("无 Accept-Encoding 不应压缩: %q", w.Header().Get("Content-Encoding"))
	}

	// zip 下载：直通不压缩
	w = gzipCall("/api/zip", "gzip, deflate, br", "")
	if w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("zip 响应不应压缩: %q", w.Header().Get("Content-Encoding"))
	}
	if len(w.Body.Bytes()) != 2048 {
		t.Fatalf("zip 响应体应原样透传: %d", len(w.Body.Bytes()))
	}

	// WebSocket 升级请求：跳过
	w = gzipCall("/api/large", "gzip, deflate, br", "websocket")
	if w.Header().Get("Content-Encoding") != "" {
		t.Fatalf("Upgrade 请求不应压缩: %q", w.Header().Get("Content-Encoding"))
	}

	// WriteString 前缀 + 超阈值文本：压缩流必须从第 0 字节就是合法 gzip，
	// 解压后完整还原含 BOM 的全文，且响应头携带 Content-Encoding: gzip。
	w = gzipCall("/api/csv-large", "gzip, deflate, br", "")
	if w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("大 CSV 应有 Content-Encoding: gzip，实际 %q", w.Header().Get("Content-Encoding"))
	}
	zr2, err := gzip.NewReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatalf("大 CSV 响应体非纯 gzip 流（疑似 BOM 被提前裸写）: %v", err)
	}
	raw2, _ := io.ReadAll(zr2)
	if !strings.HasPrefix(string(raw2), "\ufeff") || strings.Count(string(raw2), "2001:db8::1") != 200 {
		t.Fatalf("大 CSV 解压内容不完整: len=%d", len(raw2))
	}

	// 小 CSV（WriteString 但未过阈值）：不压缩，原样输出
	w = gzipCall("/api/csv-small", "gzip, deflate, br", "")
	if w.Header().Get("Content-Encoding") != "" || w.Body.String() != "\ufeffIP,协议\n" {
		t.Fatalf("小 CSV 输出异常: enc=%q body=%q", w.Header().Get("Content-Encoding"), w.Body.String())
	}
}
