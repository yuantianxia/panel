// Package dl 统一「GitHub 官方直链 → CDN 加速直链」自动检测下载：
// 依次尝试候选直链，第一个下载成功且内容校验通过的生效。
// 所有从 github.com 下载制品的模块（运行时、软件商店、Web 引擎）统一走这里。
package dl

import (
	"fmt"
	"os"
	"strings"
	"time"

	"cnb.cool/hanyuxin/panel/internal/execx"
)

// BuiltinCDNPrefixes 内置 GitHub 加速直链前缀（ghproxy 风格：前缀 + 原始 URL）。
// 2026-12 从国内网络实测可用（完整文件、非错误页）；ghproxy.net 等
// 返回 200 错误页的站点不收录，靠 validateHTML 兜底拦截。
var BuiltinCDNPrefixes = []string{
	"https://ghfast.top/",
	"https://gh-proxy.com/",
}

// IsGitHubURL 判断是否 GitHub 下载直链（host 为 github.com / *.githubusercontent.com；
// 已带加速前缀的改写 URL 不算，避免候选链二次套前缀）。
func IsGitHubURL(u string) bool {
	i := strings.Index(u, "://")
	if i < 0 {
		return false
	}
	rest := u[i+3:]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	host := strings.ToLower(rest)
	return host == "github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}

// Candidates 构造下载候选链：primary 在前，随后是 raw 的官方直链与各 CDN 直链
// （custom 用户自定义加速前缀优先），去重。raw 非 GitHub 直链时只返回 primary。
func Candidates(primary, raw, custom string) []string {
	var out []string
	add := func(u string) {
		if u == "" {
			return
		}
		for _, v := range out {
			if v == u {
				return
			}
		}
		out = append(out, u)
	}
	add(primary)
	if IsGitHubURL(raw) {
		var prefixes []string
		if c := strings.TrimRight(strings.TrimSpace(custom), "/"); c != "" {
			prefixes = append(prefixes, c+"/")
		}
		prefixes = append(prefixes, "") // 官方直链
		prefixes = append(prefixes, BuiltinCDNPrefixes...)
		for _, p := range prefixes {
			add(p + raw)
		}
	}
	return out
}

// validateDownload 基础内容校验：文件非空且不是 HTML 错误页（部分加速站
// 对超限/失效请求返回 200 + HTML，仅看 HTTP 状态会当成功）。
func validateDownload(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.Size() == 0 {
		return fmt.Errorf("下载内容为空")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	head := make([]byte, 1024)
	n, _ := f.Read(head)
	sniff := strings.ToLower(string(head[:n]))
	if i := strings.Index(sniff, "<html"); i >= 0 && i < 64 {
		return fmt.Errorf("下载内容为 HTML 页面而非制品")
	}
	if strings.Contains(sniff, "<!doctype html") {
		return fmt.Errorf("下载内容为 HTML 页面而非制品")
	}
	return nil
}

// CurlFallback 把制品下载到 local：按 Candidates(primary, raw, custom) 顺序
// 自动检测，单个候选 curl -fSL 下载后做内容校验，失败换下一个；全部失败
// 返回最后一个错误。返回实际生效的直链。
func CurlFallback(scope, local, primary, raw, custom string, timeout time.Duration) (string, error) {
	candidates := Candidates(primary, raw, custom)
	if len(candidates) == 0 {
		return "", fmt.Errorf("无下载地址")
	}
	var lastErr error
	for _, u := range candidates {
		if err := os.Remove(local); err != nil && !os.IsNotExist(err) {
			return "", err
		}
		_, code, err := execx.Run(scope, timeout, "curl", "-fSL", "--retry", "2", "--connect-timeout", "15",
			"--max-time", fmt.Sprintf("%d", int(timeout.Seconds())), "-o", local, u)
		if err != nil {
			lastErr = fmt.Errorf("直链不可用(exit %d): %s", code, u)
			continue
		}
		if err := validateDownload(local); err != nil {
			lastErr = fmt.Errorf("直链内容校验失败(%v): %s", err, u)
			continue
		}
		return u, nil
	}
	return "", fmt.Errorf("所有直链均下载失败（官方直链与 CDN 加速已自动检测）：(%d 个候选) 最后错误: %w", len(candidates), lastErr)
}
