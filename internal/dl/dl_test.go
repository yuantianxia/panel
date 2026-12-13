package dl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsGitHubURL(t *testing.T) {
	for _, u := range []string{
		"https://github.com/alibaba/tengine/archive/refs/tags/3.2.1.tar.gz",
		"https://github.com/fatedier/frp/releases/download/v0.61.1/frp_0.61.1_linux_amd64.tar.gz",
		"https://raw.githubusercontent.com/x/y/main/a.txt",
	} {
		if !IsGitHubURL(u) {
			t.Fatalf("IsGitHubURL(%s) 应为 true", u)
		}
	}
	for _, u := range []string{
		"https://registry.npmmirror.com/-/binary/python-build-standalone/a.tar.gz",
		"https://mirrors.aliyun.com/nodejs-release/v20/node.tar.gz",
		"https://ghfast.top/https://github.com/x/y.tar.gz",
		"https://github.com.evil.example/x.tar.gz",
	} {
		if IsGitHubURL(u) {
			t.Fatalf("IsGitHubURL(%s) 应为 false", u)
		}
	}
}

func TestCandidates(t *testing.T) {
	raw := "https://github.com/x/y/releases/download/v1/y.tar.gz"

	// official 直链首选 → 官方 → 内置 CDN，无重复
	got := Candidates(raw, raw, "")
	want := []string{raw, raw, "https://ghfast.top/" + raw, "https://gh-proxy.com/" + raw}
	if len(got) != 3 || got[0] != raw || got[1] != "https://ghfast.top/"+raw || got[2] != "https://gh-proxy.com/"+raw {
		t.Fatalf("Candidates official = %v", got)
	}
	_ = want

	// 自定义加速前缀插在官方之前
	got = Candidates(raw, raw, "https://my-accel.example")
	if len(got) != 4 || got[1] != "https://my-accel.example/"+raw {
		t.Fatalf("自定义前缀应紧跟首选之后: %v", got)
	}

	// primary 已是加速直链：去重后官方直链仍在候选中
	prefixed := "https://ghfast.top/" + raw
	got = Candidates(prefixed, raw, "")
	if got[0] != prefixed || got[1] != raw || got[2] != "https://gh-proxy.com/"+raw {
		t.Fatalf("加速首选应去重并保留官方回退: %v", got)
	}

	// 非 GitHub raw：只有 primary
	got = Candidates("https://dl.min.io/a", "https://dl.min.io/a", "https://my-accel.example")
	if len(got) != 1 || got[0] != "https://dl.min.io/a" {
		t.Fatalf("非 GitHub 直链不应派生候选: %v", got)
	}
}

func TestValidateDownload(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateDownload(empty); err == nil || !strings.Contains(err.Error(), "为空") {
		t.Fatalf("空文件应报错: %v", err)
	}

	html := filepath.Join(dir, "page")
	if err := os.WriteFile(html, []byte("<html><body>rate limited</body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateDownload(html); err == nil || !strings.Contains(err.Error(), "HTML") {
		t.Fatalf("HTML 页面应报错: %v", err)
	}

	doctype := filepath.Join(dir, "page2")
	if err := os.WriteFile(doctype, []byte("<!DOCTYPE html><html>err</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateDownload(doctype); err == nil {
		t.Fatal("DOCTYPE 页面应报错")
	}

	bin := filepath.Join(dir, "bin")
	payload := "\x1f\x8b\x08\x00 binary payload bytes padded so that any html-like marker sits past the sniff window boundary; <html>"
	if err := os.WriteFile(bin, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateDownload(bin); err != nil {
		t.Fatalf("非 HTML 内容应通过: %v", err)
	}

	early := filepath.Join(dir, "early")
	if err := os.WriteFile(early, []byte("\x1f\x8b<html>fake</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateDownload(early); err == nil {
		t.Fatal("开头即 HTML 应报错")
	}

	if err := validateDownload(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("缺失文件应报错")
	}
}

// TestCurlFallbackLocal 非网络路径：无候选报错、未知 scheme 快速失败不悬挂。
func TestCurlFallbackLocal(t *testing.T) {
	if _, err := CurlFallback("test", filepath.Join(t.TempDir(), "o"), "", "", "", time.Second); err == nil {
		t.Fatal("无候选应报错")
	}
	_, err := CurlFallback("test", filepath.Join(t.TempDir(), "o"), "https://127.0.0.1:1/nope", "", "", 5*time.Second)
	if err == nil || !strings.Contains(err.Error(), "下载失败") {
		t.Fatalf("全候选失败应汇总错误: %v", err)
	}
}
