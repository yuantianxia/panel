package cert

// 3.4-4 验收：建站自动签发页面等待超时转后台任务——任务号可查询状态
//（running/success/failed），签发完成返回产物目录；模拟超时与失败注入，
// 状态端点对不存在任务返回 404（重启后提示人工确认）。

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestIssueTaskTimeoutThenStatusQuery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &Module{}
	// 模拟超时：runner 慢于页面等待（80ms > 50ms ctx）。
	started := make(chan struct{})
	release := make(chan struct{})
	task := m.dispatchIssueTask(func() (string, error) {
		close(started)
		<-release
		return "/certs/live/www.example.com", nil
	}, []string{"www.example.com"})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	select {
	case <-task.Done:
		t.Fatal("页面超时前任务不应完成")
	case <-ctx.Done():
		// 页面等待超时：签发仍在后台继续（running）。
	}
	if task.Status != "running" {
		t.Fatalf("超时时任务应仍在运行, got %s", task.Status)
	}
	// 状态端点：running（无 dir、无 err）。
	r := gin.New()
	r.GET("/status/:task", m.issueStatus)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/status/"+task.ID, nil))
	if w.Code != 200 || !containsJSON(w.Body.String(), `"status":"running"`) {
		t.Fatalf("running 状态查询异常: %d %s", w.Code, w.Body.String())
	}
	// 签发完成后查询：success + 产物目录（不重复发起签发，续查即得结果）。
	close(release)
	<-task.Done
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/status/"+task.ID, nil))
	if w.Code != 200 || !containsJSON(w.Body.String(), `"status":"success"`) || !containsJSON(w.Body.String(), "/certs/live/www.example.com") {
		t.Fatalf("success 状态查询异常: %d %s", w.Code, w.Body.String())
	}
}

func TestIssueTaskFailureReported(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &Module{}
	task := m.dispatchIssueTask(func() (string, error) {
		return "", errors.New("dns 验证超时")
	}, []string{"fail.example.com"})
	<-task.Done
	r := gin.New()
	r.GET("/status/:task", m.issueStatus)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/status/"+task.ID, nil))
	if w.Code != 200 || !containsJSON(w.Body.String(), `"status":"failed"`) || !containsJSON(w.Body.String(), "dns 验证超时") {
		t.Fatalf("failed 状态查询异常: %d %s", w.Code, w.Body.String())
	}
}

func TestIssueStatusUnknownTask404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := &Module{}
	r := gin.New()
	r.GET("/status/:task", m.issueStatus)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/status/iss-missing", nil))
	if w.Code != 200 {
		t.Fatalf("core.Err 契约 HTTP 200, got %d", w.Code)
	}
	if !containsJSON(w.Body.String(), `"code":404`) {
		t.Fatalf("未知任务应返回业务 404: %s", w.Body.String())
	}
}

func containsJSON(body, sub string) bool {
	return len(body) >= len(sub) && stringsIndex(body, sub) >= 0
}

func stringsIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}