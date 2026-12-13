// 安装版本清单：从引擎仓库（apt madison / dnf --showduplicates）或官方发布页
// 抓取「实际可安装」的版本号，供前端下拉选择；安装脚本按版本号精确钉装。
package website

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"cnb.cool/hanyuxin/panel/internal/execx"
	"cnb.cool/hanyuxin/panel/internal/websrv"
)

// validInstallVersion 版本号白名单（^[0-9][0-9.]*$）：进入 awk -v 与 shell 拼接
// 前的最后防线，杜绝注入。空 = 最新版（不钉版）。
func validInstallVersion(v string) bool {
	if v == "" {
		return true
	}
	if len(v) > 24 || v[0] < '0' || v[0] > '9' || strings.HasSuffix(v, ".") {
		return false
	}
	for _, r := range v {
		if (r < '0' || r > '9') && r != '.' {
			return false
		}
	}
	return true
}

var (
	versionNumRe     = regexp.MustCompile(`^[0-9][0-9.]*$`)
	versionEpochRe   = regexp.MustCompile(`^[0-9]+:`)
	tenginePageVerRe = regexp.MustCompile(`tengine-([0-9]+\.[0-9]+\.[0-9]+)\.tar\.gz`)
	tengineTagRe     = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	versionsCacheMu  sync.Mutex
	versionsCache    = map[string]cachedVersions{}
	versionsCacheTTL = 10 * time.Minute
)

type cachedVersions struct {
	list []string
	at   time.Time
}

// parseRepoVersions 解析 apt-cache madison / dnf --showduplicates 的输出，
// 提取上游版本号（去掉 deb 发行版后缀 -1~codename / rpm release -1.el9.ngx /
// epoch 前缀），去重并按版本号降序。
func parseRepoVersions(out string) []string {
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var full string
		if strings.Contains(line, "|") { // madison: pkg | version | source
			parts := strings.Split(line, "|")
			if len(parts) < 2 {
				continue
			}
			full = strings.TrimSpace(parts[1])
		} else { // dnf/yum list: nevra version repo
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			full = fields[1]
		}
		full = versionEpochRe.ReplaceAllString(full, "")
		up := full
		if i := strings.IndexAny(up, "-+~"); i > 0 {
			up = up[:i]
		}
		// 引擎包版本至少 major.minor.patch 三段；单段/两段的数字行是 apt/dnf
		// 的进度噪音（如「Fetched 168 kB」「14.8 MB」），不视为版本
		if !versionNumRe.MatchString(up) || strings.Count(up, ".") < 2 {
			continue
		}
		seen[up] = true
	}
	list := make([]string, 0, len(seen))
	for v := range seen {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool { return versionLess(list[j], list[i]) })
	return list
}

// versionLess 数字段逐段比较（1.30 < 1.31 < 2.0）；缺段视为更小。
func versionLess(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) || i < len(bs); i++ {
		var x, y int
		if i < len(as) {
			x, _ = strconv.Atoi(as[i])
		}
		if i < len(bs) {
			y, _ = strconv.Atoi(bs[i])
		}
		if x != y {
			return x < y
		}
	}
	return len(as) < len(bs)
}

// fetchTengineVersions Tengine 无仓库，版本清单 = 官方下载页（国内可达）+ GitHub
// tags API（主线 3.2+，国内可能超时，失败忽略）合并去重降序。
func fetchTengineVersions() []string {
	seen := map[string]bool{}
	client := &http.Client{Timeout: 8 * time.Second}
	if body, err := httpGetBody(client, "https://tengine.taobao.org/download.html"); err == nil {
		for _, m := range tenginePageVerRe.FindAllStringSubmatch(string(body), -1) {
			seen[m[1]] = true
		}
	}
	if body, err := httpGetBody(client, "https://api.github.com/repos/alibaba/tengine/tags?per_page=100"); err == nil {
		var tags []struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(body, &tags) == nil {
			for _, tag := range tags {
				if tengineTagRe.MatchString(tag.Name) {
					seen[tag.Name] = true
				}
			}
		}
	}
	list := make([]string, 0, len(seen))
	for v := range seen {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool { return versionLess(list[j], list[i]) })
	return list
}

// engineVersionsList 按引擎返回可选安装版本（10 分钟缓存）。仓库型引擎先配置
// 软件源再拉 madison/dnf 清单；tengine 解析官方页+GitHub 标签。
func (m *Module) engineVersionsList(name, source string) ([]string, error) {
	key := name + "|" + source
	versionsCacheMu.Lock()
	cv, ok := versionsCache[key]
	versionsCacheMu.Unlock()
	if ok && time.Since(cv.at) < versionsCacheTTL {
		return cv.list, nil
	}
	var list []string
	if name == websrv.Tengine {
		list = fetchTengineVersions()
		if len(list) == 0 {
			return nil, errors.New("无法获取 Tengine 版本列表（官方下载页与 GitHub 均不可达）")
		}
	} else {
		script, known := versionsScriptFor(name, source)
		if !known {
			return nil, errors.New("未知引擎")
		}
		out, code, err := execx.RunShell("website:versions", 3*time.Minute, script)
		if err != nil {
			return nil, fmt.Errorf("获取版本清单失败(exit %d): %s", code, strings.TrimSpace(out))
		}
		list = parseRepoVersions(out)
	}
	if len(list) == 0 {
		return nil, errors.New("仓库中没有可用版本")
	}
	versionsCacheMu.Lock()
	versionsCache[key] = cachedVersions{list: list, at: time.Now()}
	versionsCacheMu.Unlock()
	return list, nil
}
