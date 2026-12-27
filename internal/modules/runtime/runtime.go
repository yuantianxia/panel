// Package runtime 编程语言运行时版本管理器（宝塔式）：
// 支持多版本共存、设默认版本（软链 /usr/local/bin）、卸载。
// 版本清单从官方或各大镜像站（阿里云/腾讯云/清华/中科大）拉取。
package rtm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/aptrepo"
	"cnb.cool/hanyuxin/panel/internal/archive"
	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/dl"
	"cnb.cool/hanyuxin/panel/internal/execx"
	"cnb.cool/hanyuxin/panel/internal/region"
)

const httpLimit = 64 << 20

// RuntimeInst 已安装的运行时实例。
type RuntimeInst struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Lang      string    `gorm:"size:32;index" json:"lang"`
	Version   string    `gorm:"size:64" json:"version"`
	Dir       string    `gorm:"size:256" json:"dir"`
	Binary    string    `gorm:"size:128" json:"binary"` // 服务单元名（phpX.Y-fpm 等）
	Pkgs      string    `gorm:"size:512" json:"pkgs"`   // 安装的包（卸载用）
	IsDefault bool      `json:"is_default"`
	CreatedAt time.Time `json:"created_at"`
}

type sourceDef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Base  string `json:"base"`
	Scope string `json:"scope,omitempty"` // public（默认）| internal（云厂商内网）
}

type binLink struct {
	Link string `json:"link"`
	Rel  string `json:"rel"`
}

// linkBinDir 命令软链目录（测试可覆盖到临时目录；生产 /usr/local/bin）。
var linkBinDir = "/usr/local/bin"

// defaultSwitchMu 默认版本切换串行化（3.4：同一语言的并发切换互相破坏链接）。
var defaultSwitchMu sync.Mutex

type runtimeVersion struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	LTS     bool   `json:"lts,omitempty"`
	Date    string `json:"date,omitempty"`
	Tag     string `json:"tag,omitempty"`
	Npm     string `json:"npm,omitempty"`
	V8      string `json:"v8,omitempty"`
}

type langDef struct {
	Key, Name, Desc string
	Sources         []sourceDef
	Bins            []binLink
	// VendorArch goarch → 厂商命名（node: x64；python: x86_64）
	VendorArch func(goarch string) string
	// List 拉取版本清单（按时间降序）
	List func(source, goarch, vendor string) ([]runtimeVersion, error)
	// Resolve 给定版本与源 → 下载地址
	Resolve func(version, source, goarch, vendor string) (string, error)
	// DirName 版本对应的安装目录名
	DirName func(version string) string
	// InstallOverride 非下载式安装（如 PHP 经发行版仓库装 FPM），nil 走通用下载流程
	InstallOverride func(m *Module, version, source string) ([]string, error)
	// UninstallOverride 非下载式卸载
	UninstallOverride func(m *Module, version string) ([]string, error)
	// NoDefault true 表示该语言多版本独立运行，无“默认版本”概念（如 PHP-FPM）
	NoDefault bool
}

var langs = map[string]*langDef{}
var langOrder = []string{"nodejs", "golang", "python", "openjdk", "php"}

var httpUA = "clupanel-panel/" + core.Version

func httpGet(url string, timeout time.Duration, limit int64) ([]byte, error) {
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", httpUA)
	req.Header.Set("Accept", "*/*")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

var hrefRe = regexp.MustCompile(`href="([^"]+)"`)
var goVerInListingRe = regexp.MustCompile(`go(\d+\.\d+\.\d+)\.linux-amd64\.tar\.gz`)
var jdkFileRe = regexp.MustCompile(`(OpenJDK\d+U-jdk_[^"/]+_linux_hotspot_[\d._]+)\.tar\.gz`)
var cleanNodeVerRe = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
var cleanGoVerRe = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func parseHrefs(html string) []string {
	out := []string{}
	for _, m := range hrefRe.FindAllStringSubmatch(html, -1) {
		out = append(out, m[1])
	}
	return out
}

// ---- 语言定义 ----

var nodeSources = []sourceDef{
	{ID: "auto", Name: "自动（按出口 IP 选源）"},
	{ID: "aliyun", Name: "阿里云镜像站", Base: "https://mirrors.aliyun.com/nodejs-release"},
	{ID: "tencent", Name: "腾讯云镜像站（公网）", Base: "https://mirrors.cloud.tencent.com/nodejs-release"},
	{ID: "tencent-in", Name: "腾讯云内网 · 仅腾讯云服务器", Base: "https://mirrors.tencentyun.com/nodejs-release", Scope: "internal"},
	{ID: "official", Name: "官方 nodejs.org", Base: "https://nodejs.org/dist"},
	{ID: "tuna", Name: "清华大学镜像站", Base: "https://mirrors.tuna.tsinghua.edu.cn/nodejs-release"},
	{ID: "ustc", Name: "中科大镜像站", Base: "https://mirrors.ustc.edu.cn/nodejs-release"},
}

var goSources = []sourceDef{
	{ID: "auto", Name: "自动（按出口 IP 选源）"},
	{ID: "aliyun", Name: "阿里云镜像站", Base: "https://mirrors.aliyun.com/golang"},
	{ID: "official", Name: "官方 go.dev"},
	{ID: "goproxy", Name: "七牛 Goproxy 中国", Base: "https://goproxy.cn"},
	{ID: "tencent", Name: "腾讯云镜像站", Base: "https://mirrors.cloud.tencent.com/golang"},
	{ID: "ustc", Name: "中科大镜像站", Base: "https://mirrors.ustc.edu.cn/golang"},
}

var pythonSources = []sourceDef{
	{ID: "auto", Name: "自动（按出口 IP 选源）"},
	{ID: "npmmirror", Name: "npmmirror 镜像", Base: "https://registry.npmmirror.com/-/binary/python-build-standalone"},
	{ID: "official", Name: "官方 GitHub（自动检测 CDN 加速）", Base: "https://github.com/astral-sh/python-build-standalone"},
}

type jdkSourceDef struct {
	ID     string
	Name   string
	Base   string
	Distro string // adoptium(Temurin) | openjdk(Oracle 通用构建)
}

var jdkSources = []jdkSourceDef{
	{ID: "official", Name: "Eclipse Temurin 官方源", Distro: "adoptium-api"},
	{ID: "tuna-adoptium", Name: "清华大学 · Temurin", Base: "https://mirrors.tuna.tsinghua.edu.cn", Distro: "adoptium"},
	{ID: "huawei-openjdk", Name: "华为云 · OpenJDK", Base: "https://mirrors.huaweicloud.com", Distro: "openjdk"},
}

func runtimeSourceForRegion(lang, source, regionCode string) string {
	if source != "" && source != "auto" {
		return source
	}
	if lang == "php" {
		return "repo"
	}
	if regionCode != region.China {
		return "official"
	}
	switch lang {
	case "nodejs", "golang":
		return "aliyun"
	case "python":
		return "npmmirror"
	case "openjdk":
		return "tuna-adoptium"
	default:
		return source
	}
}

func runtimeSourceForHost(lang, source string) string {
	if source != "" && source != "auto" {
		return source
	}
	return runtimeSourceForRegion(lang, source, region.Detect().Code)
}

func runtimeAptOptions(regionCode string) aptrepo.Options {
	return aptrepo.BaseOptionsForRegion(regionCode)
}

func phpRepoBases(regionCode string) []string {
	official := "https://packages.sury.org/php"
	if regionCode == region.China {
		return []string{"https://mirrors.ustc.edu.cn/sury/php", official}
	}
	return []string{official}
}

func phpKeyURLs(regionCode string) []string {
	urls := []string{}
	if regionCode == region.China {
		urls = append(urls, "https://mirrors.ustc.edu.cn/sury/php/apt.gpg")
	}
	return append(urls, "https://packages.sury.org/php/apt.gpg")
}

func remiReleaseInstallCommand(regionCode, el string) string {
	urls := []string{"https://rpms.remirepo.net/enterprise/remi-release-" + el + ".rpm"}
	if regionCode == region.China {
		urls = append([]string{"https://mirrors.tuna.tsinghua.edu.cn/remi/enterprise/remi-release-" + el + ".rpm"}, urls...)
	}
	return "dnf install -y epel-release || exit 1; ok=0; for remi_url in " + strings.Join(urls, " ") + `; do dnf install -y "$remi_url" && { ok=1; break; }; done; [ "$ok" = 1 ]`
}

func findJdkSource(id string) *jdkSourceDef {
	for i := range jdkSources {
		if jdkSources[i].ID == id {
			return &jdkSources[i]
		}
	}
	return nil // 兼容旧 ID
}

func nodeSourceBase(source string) (string, error) {
	source = runtimeSourceForHost("nodejs", source)
	for _, s := range nodeSources {
		if s.ID == source {
			return s.Base, nil
		}
	}
	return "", fmt.Errorf("未知 Node.js 下载源: %s", source)
}

// listNode 从镜像站 index.json 拉取全部 Node.js 版本。
func listNode(source, goarch, vendor string) ([]runtimeVersion, error) {
	base, err := nodeSourceBase(source)
	if err != nil {
		return nil, err
	}
	data, err := httpGet(base+"/index.json", 30*time.Second, httpLimit)
	if err != nil {
		return nil, err
	}
	return parseNodeIndex(data, base, vendor), nil
}

// parseNodeIndex 解析 nodejs-release index.json（纯函数，便于测试）。
func parseNodeIndex(data []byte, base, vendor string) []runtimeVersion {
	var arr []struct {
		Version string `json:"version"`
		Date    string `json:"date"`
		LTS     any    `json:"lts"`
		Npm     string `json:"npm"`
		V8      string `json:"v8"`
	}
	if json.Unmarshal(data, &arr) != nil {
		return nil
	}
	out := []runtimeVersion{}
	for i := 0; i < len(arr) && len(out) < 300; i++ { // 清单新版本在前
		v := arr[i]
		if !cleanNodeVerRe.MatchString(v.Version) {
			continue
		}
		lts := false
		switch t := v.LTS.(type) {
		case bool:
			lts = t
		case string:
			lts = t != "" && t != "false"
		}
		out = append(out, runtimeVersion{
			Version: v.Version, Date: v.Date, LTS: lts, Npm: v.Npm, V8: v.V8,
			URL: base + "/" + v.Version + "/node-" + v.Version + "-linux-" + vendor + ".tar.gz",
		})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := versionNums(strings.TrimPrefix(out[i].Version, "v")), versionNums(strings.TrimPrefix(out[j].Version, "v"))
		for k := 0; k < 3; k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return false
	})
	return out
}

func resolveNode(version, source, goarch, vendor string) (string, error) {
	base, err := nodeSourceBase(source)
	if err != nil {
		return "", err
	}
	return base + "/" + version + "/node-" + version + "-linux-" + vendor + ".tar.gz", nil
}

// listGo 镜像站走目录列表解析；官方走 JSON API。
func listGo(source, goarch, vendor string) ([]runtimeVersion, error) {
	source = runtimeSourceForHost("golang", source)
	out := []runtimeVersion{}
	switch source {
	case "goproxy":
		data, err := httpGet("https://goproxy.cn/golang.org/toolchain/@v/list", 30*time.Second, httpLimit)
		if err != nil {
			return nil, err
		}
		return parseToolchainList(string(data), goarch), nil
	case "official":
		data, err := httpGet("https://go.dev/dl/?mode=json&include=all", 30*time.Second, httpLimit)
		if err != nil {
			return nil, err
		}
		var arr []struct {
			Version string `json:"version"`
			Files   []struct {
				Filename string `json:"filename"`
				OS       string `json:"os"`
				Arch     string `json:"arch"`
				Kind     string `json:"kind"`
				SHA256   string `json:"sha256"`
			} `json:"files"`
		}
		if err := json.Unmarshal(data, &arr); err != nil {
			return nil, err
		}
		for _, rel := range arr {
			if !strings.HasPrefix(rel.Version, "go") {
				continue
			}
			ver := strings.TrimPrefix(rel.Version, "go")
			if !cleanGoVerRe.MatchString(ver) {
				continue
			}
			for _, f := range rel.Files {
				if f.OS == "linux" && f.Arch == goarch && f.Kind == "archive" && strings.HasSuffix(f.Filename, ".tar.gz") {
					out = append(out, runtimeVersion{Version: ver, URL: "https://go.dev/dl/" + f.Filename})
					break
				}
			}
		}
		return out, nil
	default:
		var base string
		for _, s := range goSources {
			if s.ID == source && s.Base != "" {
				base = s.Base
			}
		}
		if base == "" {
			return nil, fmt.Errorf("未知 Go 下载源: %s", source)
		}
		html, err := httpGet(base+"/", 30*time.Second, httpLimit)
		if err != nil {
			return nil, err
		}
		return parseGoListing(string(html), base, goarch), nil
	}
}

func resolveGo(version, source, goarch, vendor string) (string, error) {
	source = runtimeSourceForHost("golang", source)
	switch source {
	case "goproxy":
		// Go 1.21+ 工具链以 golang.org/toolchain 模块发布（zip 格式）
		return "https://goproxy.cn/golang.org/toolchain/@v/v0.0.1-go" + version + ".linux-" + goarch + ".zip", nil
	case "", "auto":
		// 默认走阿里云镜像（go.dev 国内直连慢，tarball 结构与官方一致）
		return "https://mirrors.aliyun.com/golang/go" + version + ".linux-" + goarch + ".tar.gz", nil
	case "official":
		return "https://go.dev/dl/go" + version + ".linux-" + goarch + ".tar.gz", nil
	default:
		for _, s := range goSources {
			if s.ID == source && s.Base != "" {
				return s.Base + "/go" + version + ".linux-" + goarch + ".tar.gz", nil
			}
		}
		return "", fmt.Errorf("未知 Go 下载源: %s", source)
	}
}

// listPython 走 python-build-standalone GitHub Releases：官方 API 优先，
// 国内不可达时自动回退 npmmirror 镜像清单（下载同样自动检测加速）。
func listPython(source, goarch, vendor string) ([]runtimeVersion, error) {
	source = runtimeSourceForHost("python", source)
	if source == "npmmirror" {
		return listPythonNpmmirror(vendor)
	}
	data, err := httpGet("https://api.github.com/repos/astral-sh/python-build-standalone/releases?per_page=50", 30*time.Second, httpLimit)
	if err != nil {
		return listPythonNpmmirror(vendor)
	}
	var arr []struct {
		TagName   string `json:"tag_name"`
		Published string `json:"published_at"`
		Assets    []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(data, &arr); err != nil {
		return nil, err
	}
	out := []runtimeVersion{}
	for _, rel := range arr {
		for _, a := range rel.Assets {
			name := a.Name
			if !strings.HasPrefix(name, "cpython-") || !strings.Contains(name, "-"+vendor+"-unknown-linux-gnu-install_only.tar.gz") {
				continue
			}
			body := strings.TrimSuffix(strings.TrimPrefix(name, "cpython-"), "-"+vendor+"-unknown-linux-gnu-install_only.tar.gz")
			ver, _, ok := strings.Cut(body, "+")
			if !ok || !strings.Contains(ver, ".") {
				continue
			}
			out = append(out, runtimeVersion{
				Version: ver, Tag: rel.TagName,
				Date: strings.Split(rel.Published, "T")[0],
				URL:  a.BrowserDownloadURL,
			})
			break // 同 tag 同版本取第一个匹配架构
		}
		if len(out) >= 60 {
			break
		}
	}
	return out, nil
}

func resolvePython(version, source, goarch, vendor string) (string, error) {
	source = runtimeSourceForHost("python", source)
	ver, tag, _ := strings.Cut(version, "+")
	if tag == "" {
		return "", fmt.Errorf("Python 版本需带构建标签，如 3.12.7+20241016")
	}
	file := fmt.Sprintf("cpython-%s+%s-%s-unknown-linux-gnu-install_only.tar.gz", ver, tag, vendor)
	if source == "npmmirror" {
		return "https://registry.npmmirror.com/-/binary/python-build-standalone/" + tag + "/" + file, nil
	}
	// official（及兼容旧源 ID ghfast/ghproxy）→ 官方直链，下载时自动检测 CDN 加速
	if source != "official" && source != "" && source != "ghfast" && source != "ghproxy" {
		return "", fmt.Errorf("未知 Python 下载源: %s", source)
	}
	return "https://github.com/astral-sh/python-build-standalone/releases/download/" + tag + "/" + file, nil
}

// listOpenJDK 从清华/中科大 Adoptium 目录解析：先列主版本，再列各主版本文件。
func listOpenJDK(source, goarch, vendor string) ([]runtimeVersion, error) {
	source = runtimeSourceForHost("openjdk", source)
	def := findJdkSource(source)
	if source == "tuna" {
		def = findJdkSource("tuna-adoptium") // 兼容旧源 ID
	}
	if def == nil {
		return nil, fmt.Errorf("未知 OpenJDK 下载源: %s", source)
	}
	if def.Distro == "adoptium-api" {
		return listAdoptiumOfficial(goarch, vendor)
	}
	if def.Distro == "openjdk" {
		return listHuaweiOpenJDK(def.Base, goarch, vendor)
	}
	base := def.Base
	html, err := httpGet(base+"/Adoptium/?C=N;O=A", 30*time.Second, httpLimit)
	if err != nil {
		return nil, err
	}
	majors := []int{}
	for _, h := range parseHrefs(string(html)) {
		h = strings.Trim(h, "/")
		if n, err := strconv.Atoi(h); err == nil && n >= 8 {
			majors = append(majors, n)
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(majors)))
	if len(majors) > 5 {
		majors = majors[:5] // 最新 5 个大版本，避免过多请求
	}
	out := []runtimeVersion{}
	for _, major := range majors {
		filesHTML, err := httpGet(fmt.Sprintf("%s/Adoptium/%d/jdk/%s/linux/?C=N;O=A", base, major, vendor), 30*time.Second, httpLimit)
		if err != nil {
			continue // 个别大版本可能无此架构
		}
		for _, h := range parseHrefs(string(filesHTML)) {
			m := jdkFileRe.FindStringSubmatch(h)
			if m == nil || !strings.Contains(m[1], "_"+vendor+"_") {
				continue
			}
			file := m[1] + ".tar.gz"
			tail := file[strings.Index(file, "hotspot_")+len("hotspot_"):]
			tail = strings.TrimSuffix(tail, ".tar.gz")
			ver := strings.ReplaceAll(tail, "_", "+")
			out = append(out, runtimeVersion{
				Version: ver,
				URL:     fmt.Sprintf("%s/Adoptium/%d/jdk/%s/linux/%s", base, major, vendor, file),
				Date:    "",
			})
		}
	}
	// 按版本号数值排序（字符串比较会跨位数出错，如 9.x vs 25.x）
	sort.Slice(out, func(i, j int) bool {
		a, b := versionNums(out[i].Version), versionNums(out[j].Version)
		for k := 0; k < 2; k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return false
	})
	return out, nil
}

func resolveOpenJDK(version, source, goarch, vendor string) (string, error) {
	source = runtimeSourceForHost("openjdk", source)
	def := findJdkSource(source)
	if source == "tuna" {
		def = findJdkSource("tuna-adoptium")
	}
	if def == nil {
		return "", fmt.Errorf("未知 OpenJDK 下载源: %s", source)
	}
	if def.Distro == "adoptium-api" {
		return fmt.Sprintf("https://api.adoptium.net/v3/binary/version/jdk-%s/linux/%s/jdk/hotspot/normal/eclipse", version, vendor), nil
	}
	major := strings.Split(version, ".")[0]
	if def.Distro == "openjdk" {
		// 华为云通用构建：/openjdk/<版本>/openjdk-<版本>_linux-<架构>_bin.tar.gz
		return def.Base + "/openjdk/" + version + "/openjdk-" + version + "_linux-" + vendor + "_bin.tar.gz", nil
	}
	file := fmt.Sprintf("OpenJDK%sU-jdk_%s_linux_hotspot_%s.tar.gz",
		major, vendor, strings.ReplaceAll(version, "+", "_"))
	return def.Base + "/Adoptium/" + major + "/jdk/" + vendor + "/linux/" + file, nil
}

func vendorArchOf(lang, goarch string) string {
	switch lang {
	case "nodejs", "openjdk":
		if goarch == "amd64" {
			return "x64"
		}
		return goarch
	case "python":
		if goarch == "amd64" {
			return "x86_64"
		}
		return goarch
	}
	return goarch
}

func init() {
	langs["nodejs"] = &langDef{
		Key: "nodejs", Name: "Node.js",
		Desc:       "JavaScript 运行时；版本清单来自官方或镜像站 index.json",
		Sources:    nodeSources,
		Bins:       nil, // 依赖版本，运行时计算
		VendorArch: func(g string) string { return vendorArchOf("nodejs", g) },
		List:       listNode,
		Resolve:    resolveNode,
	}
	langs["golang"] = &langDef{
		Key: "golang", Name: "Golang",
		Desc:       "Go 编译工具链；镜像站目录解析版本清单",
		Sources:    goSources,
		Bins:       []binLink{{Link: "go", Rel: "go/bin/go"}, {Link: "gofmt", Rel: "go/bin/gofmt"}},
		VendorArch: func(g string) string { return g },
		List:       listGo,
		Resolve:    resolveGo,
	}
	langs["python"] = &langDef{
		Key: "python", Name: "Python",
		Desc:       "python-build-standalone 独立发行版；清单来自 GitHub Releases，下载可加速",
		Sources:    pythonSources,
		Bins:       []binLink{{Link: "python3", Rel: "python/bin/python3"}, {Link: "python", Rel: "python/bin/python3"}},
		VendorArch: func(g string) string { return vendorArchOf("python", g) },
		List:       listPython,
		Resolve:    resolvePython,
	}
	jdkSrcs := []sourceDef{}
	jdkSrcs = append(jdkSrcs, sourceDef{ID: "auto", Name: "自动（按出口 IP 选源）"})
	for _, js := range jdkSources {
		jdkSrcs = append(jdkSrcs, sourceDef{ID: js.ID, Name: js.Name})
	}
	langs["php"] = &langDef{
		Key: "php", Name: "PHP",
		Desc:    "多版本 PHP-FPM；Debian/Ubuntu 经 ondrej/sury 仓库，RHEL 经 Remi 仓库安装，各版本独立 systemd 服务",
		Sources: []sourceDef{{ID: "auto", Name: "自动（按出口 IP 选源）"}, {ID: "repo", Name: "发行版仓库 (ondrej/Remi)"}},
		Bins:    []binLink{},
		List:    listPHP,
		InstallOverride: func(m *Module, version, source string) ([]string, error) {
			return m.installPHP(version)
		},
		UninstallOverride: (*Module).uninstallPHP,
		NoDefault:         true,
	}
	langs["openjdk"] = &langDef{
		Key: "openjdk", Name: "OpenJDK",
		Desc:       "Java 开发工具包；Temurin(清华)与华为云通用构建",
		Sources:    jdkSrcs,
		Bins:       nil, // 依赖版本
		VendorArch: func(g string) string { return vendorArchOf("openjdk", g) },
		List:       listOpenJDK,
		Resolve:    resolveOpenJDK,
	}
}

// binsFor 计算某语言某版本需要软链的二进制（相对运行时安装根目录）。
func binsFor(lang, version, vendor string) []binLink {
	l := langs[lang]
	switch lang {
	case "nodejs":
		return []binLink{{Link: "node", Rel: "node-" + version + "-linux-" + vendor + "/bin/node"}}
	case "openjdk":
		return []binLink{{Link: "java", Rel: "jdk-" + version + "/bin/java"}}
	default:
		return l.Bins
	}
}

// dirNameFor 安装目录名（data/runtimes/<lang>/<dirName>）。
func dirNameFor(lang, version string) string {
	switch lang {
	case "golang":
		return "go" + version
	case "python":
		return "cpython-" + version
	case "openjdk":
		return "jdk-" + version
	}
	return version
}

// ---- 模块 ----

type Module struct {
	db      *gorm.DB
	dataDir string
	rtBusy  sync.Map // lang -> struct{}，安装互斥：同一语言并发安装会撞 apt/dnf 锁并重复配仓库
}

func New(db *gorm.DB, dataDir string) *Module {
	return &Module{db: db, dataDir: dataDir}
}

func (m *Module) Start() error {
	return m.db.AutoMigrate(&RuntimeInst{})
}

func (m *Module) Register(api gin.IRouter) {
	g := api.Group("/runtimes")
	g.GET("", m.installed)
	g.GET("/langs", m.langs)
	g.GET("/:lang/versions", m.versions)
	g.GET("/:lang/registry", m.getRegistry)
	g.POST("/:lang/registry", m.setRegistry)
	g.GET("/:lang/pypi", m.getPypi)
	g.POST("/:lang/pypi", m.setPypi)
	g.GET("/:lang/composer", m.getComposer)
	g.POST("/:lang/composer", m.setComposer)
	g.POST("/:lang/composer/install", m.installComposer)
	g.GET("/:lang/pecl", m.getPecl)
	g.POST("/:lang/pecl", m.setPecl)
	g.GET("/:lang/extensions", m.listExtensions)
	g.POST("/:lang/extensions/install", func(c *gin.Context) { m.mutateExtensions(c, "install") })
	g.POST("/:lang/extensions/remove", func(c *gin.Context) { m.mutateExtensions(c, "remove") })
	g.POST("/:lang/install", m.install)
	g.POST("/:lang/set-default", m.setDefault)
	g.DELETE("/:id", m.remove)
}

func (m *Module) langs(c *gin.Context) {
	items := []gin.H{}
	for _, key := range langOrder {
		l := langs[key]
		srcs := []gin.H{}
		for _, s := range l.Sources {
			srcs = append(srcs, gin.H{"id": s.ID, "name": s.Name})
		}
		items = append(items, gin.H{"key": l.Key, "name": l.Name, "desc": l.Desc, "sources": srcs})
	}
	core.OK(c, items)
}

func (m *Module) versions(c *gin.Context) {
	lang := c.Param("lang")
	l, ok := langs[lang]
	if !ok {
		core.Err(c, 404, "未知语言: "+lang)
		return
	}
	source := runtimeSourceForHost(lang, c.DefaultQuery("source", "auto"))
	vendor := vendorArchOf(lang, goruntime.GOARCH)
	list, err := l.List(source, goruntime.GOARCH, vendor)
	if err != nil {
		core.Err(c, 500, "获取版本清单失败: "+err.Error())
		return
	}
	core.OK(c, list)
}

var dirSanitizer = regexp.MustCompile(`[^A-Za-z0-9.+_-]+`)

// versionSafeRe N3：运行时版本号白名单——拒绝 shell 元字符、路径分隔符与空白，
// 防止版本号经 InstallOverride 直拼进 apt/dnf 命令（仅授予 runtimes 范围的
// API Token 也无法借版本号注入）。
var versionSafeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_~-]{0,63}$`)

// phpVerRe PHP 分支号（dnf remi 模块名 / apt 包名后缀）：主.次两段数字。
var phpVerRe = regexp.MustCompile(`^[0-9]{1,2}\.[0-9]{1,2}$`)

func (m *Module) install(c *gin.Context) {
	lang := c.Param("lang")
	if _, ok := langs[lang]; !ok {
		core.Err(c, 404, "未知语言: "+lang)
		return
	}
	if goruntime.GOOS != "linux" {
		core.Err(c, 400, "运行时安装仅支持在 Linux 服务器上执行")
		return
	}
	var req struct {
		Version string `binding:"required"`
		Source  string `json:"source"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if !versionSafeRe.MatchString(req.Version) {
		core.Err(c, 400, "版本号非法")
		return
	}
	if _, busy := m.rtBusy.LoadOrStore(lang, struct{}{}); busy {
		core.Err(c, 409, lang+" 已有安装任务进行中，请稍候")
		return
	}
	defer m.rtBusy.Delete(lang)
	source := runtimeSourceForHost(lang, req.Source)
	links, err := m.installRuntime(lang, req.Version, source)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, gin.H{"links": links, "source": source, "region": region.Detect()})
}

// setDefault 设默认版本（3.4 重写：验证 → 临时链接原子替换 → 事务更新 →
// 失败逆序恢复原目标；同一语言串行，链接与 DB 状态一致）。
func (m *Module) setDefault(c *gin.Context) {
	var body struct {
		InstanceID uint `json:"instance_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		core.BindErr(c, err)
		return
	}
	id := int(body.InstanceID)
	var inst RuntimeInst
	if err := m.db.First(&inst, id).Error; err != nil {
		core.Err(c, 404, "实例不存在")
		return
	}
	l := langs[inst.Lang]
	if l == nil {
		core.Err(c, 404, "未知语言")
		return
	}
	if l.NoDefault {
		core.Err(c, 400, "该运行时各版本独立 systemd 服务，无需设默认")
		return
	}
	defaultSwitchMu.Lock()
	defer defaultSwitchMu.Unlock()
	vendor := vendorArchOf(inst.Lang, goruntime.GOARCH)
	dirAbs, _ := filepath.Abs(inst.Dir)
	type linkPlan struct {
		link, target string
	}
	// 先验证所有目标存在（计划完整才动手——半路失败不留悬空命令）。
	var plans []linkPlan
	for _, b := range binsFor(inst.Lang, inst.Version, vendor) {
		target := filepath.Join(dirAbs, filepath.FromSlash(b.Rel))
		if _, err := os.Stat(target); err != nil {
			core.Err(c, 500, "默认版本目标缺失: "+b.Rel)
			return
		}
		plans = append(plans, linkPlan{link: filepath.Join(linkBinDir, b.Link), target: target})
	}
	// 记录现有链接目标（失败恢复用；不存在的链接恢复时移除）。
	orig := map[string]string{}
	for _, p := range plans {
		if dest, err := os.Readlink(p.link); err == nil {
			orig[p.link] = dest
		}
	}
	restoreLinks := func(applied []linkPlan) {
		for _, p := range applied {
			tmp := p.link + ".clu-new"
			_ = os.Remove(tmp)
			if old, ok := orig[p.link]; ok {
				if err := os.Symlink(old, tmp); err == nil {
					_ = os.Rename(tmp, p.link)
				}
			} else {
				_ = os.Remove(p.link)
			}
		}
	}
	// 临时链接替换（原子 rename）：单条命令无「已删未建」窗口。
	var applied []linkPlan
	for _, p := range plans {
		tmp := p.link + ".clu-new"
		_ = os.Remove(tmp)
		if err := os.Symlink(p.target, tmp); err != nil {
			restoreLinks(applied)
			core.Err(c, 500, "切换软链失败: "+err.Error())
			return
		}
		if err := os.Rename(tmp, p.link); err != nil {
			_ = os.Remove(tmp)
			restoreLinks(applied)
			core.Err(c, 500, "切换软链失败: "+err.Error())
			return
		}
		applied = append(applied, p)
	}
	// 事务更新默认记录：清旧默认与设新默认原子提交。
	if err := m.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&RuntimeInst{}).Where("lang = ?", inst.Lang).Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Model(&RuntimeInst{}).Where("id = ?", inst.ID).Update("is_default", true).Error
	}); err != nil {
		// 数据库写失败：软链恢复原目标，各命令仍与唯一默认版本（旧版）一致。
		restoreLinks(applied)
		core.Err(c, 500, "默认版本记录更新失败，软链已恢复原目标: "+err.Error())
		return
	}
	core.OK(c, nil)
}

func (m *Module) remove(c *gin.Context) {
	id, _ := strconv.Atoi(c.Param("id"))
	var inst RuntimeInst
	if err := m.db.First(&inst, id).Error; err != nil {
		core.Err(c, 404, "实例不存在")
		return
	}
	l := langs[inst.Lang]
	if l != nil && l.UninstallOverride != nil {
		if _, err := l.UninstallOverride(m, inst.Version); err != nil {
			core.Err(c, 500, err.Error())
			return
		}
		m.db.Delete(&inst)
		core.OK(c, nil)
		return
	}
	if l != nil {
		vendor := vendorArchOf(inst.Lang, goruntime.GOARCH)
		// N15：软链名与版本无关（node/java...），仅默认版本持有它——卸载非默认版本
		// 不能把默认软链一并删掉。
		if inst.IsDefault {
			for _, b := range binsFor(inst.Lang, inst.Version, vendor) {
				_ = os.Remove(filepath.Join(linkBinDir, b.Link))
			}
		}
	}
	_ = os.RemoveAll(inst.Dir)
	m.db.Delete(&inst)
	core.OK(c, nil)
}

func (m *Module) installed(c *gin.Context) {
	var rows []RuntimeInst
	m.db.Order("lang, is_default DESC, id DESC").Find(&rows)
	items := []gin.H{}
	for _, key := range langOrder {
		l := langs[key]
		mine := []RuntimeInst{}
		for _, r := range rows {
			if r.Lang == key {
				mine = append(mine, r)
			}
		}
		srcs := []string{}
		for _, s := range l.Sources {
			srcs = append(srcs, s.ID)
		}
		items = append(items, gin.H{
			"key": l.Key, "name": l.Name, "desc": l.Desc,
			"sources": l.Sources, "installed": mine,
		})
	}
	core.OK(c, items)
}

// execDownload 下载文件到 local（统一走执行层，超时 15 分钟）：GitHub 直链
// 自动检测——官方直链优先，失败依次切自定义加速前缀与内置 CDN 加速直链。
func execDownload(m *Module, local, url string) (string, int, error) {
	if dl.IsGitHubURL(url) {
		used, err := dl.CurlFallback("runtime", local, url, url, core.GetSetting(m.db, core.KGithubAccel), 15*time.Minute)
		if err != nil {
			return "", 1, err
		}
		slog.Info("运行时制品下载完成", "url", used)
		return "", 0, nil
	}
	return execx.Run("runtime", 15*time.Minute, "curl", "-fSL", "--retry", "3", "--connect-timeout", "30", "-o", local, url)
}

// sha256SumFile 计算文件 SHA256 十六进制摘要（RUN-10 制品校验）。
func sha256SumFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// untar 解压 tar.gz 到目标目录（整包解压，含顶层目录）。运行时包常含包内相对
// 符号链接（JDK 的 legal/、man/），走安全还原而非整包拒绝。
func untar(local, dir string) error {
	return archive.UnTarGzSafeLinks(local, dir)
}

// versionNums 提取三段版本号用于排序比较。
func versionNums(v string) [3]int {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "go"), ".")
	for i := 0; i < 3 && i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}

// installRuntime 下载→解压→软链→入库，返回软链路径列表。
func (m *Module) installRuntime(lang, version, source string) ([]string, error) {
	l := langs[lang]
	source = runtimeSourceForHost(lang, source)
	if l.InstallOverride != nil {
		return l.InstallOverride(m, version, source)
	}
	var count int64
	m.db.Model(&RuntimeInst{}).Where("lang = ? AND version = ?", lang, version).Count(&count)
	if count > 0 {
		return nil, fmt.Errorf("该版本已安装")
	}
	vendor := vendorArchOf(lang, goruntime.GOARCH)
	url, err := l.Resolve(version, source, goruntime.GOARCH, vendor)
	if err != nil {
		return nil, err
	}
	dirName := dirSanitizer.ReplaceAllString(dirNameFor(lang, version), "_")
	// N14：".." 通过 sanitize 后原样保留，dir 会指向 runtimes 上级，失败回滚时
	// RemoveAll 将删掉整个 runtimes 目录；显式拒绝点路径。
	if dirName == "" || dirName == "." || dirName == ".." {
		return nil, fmt.Errorf("版本目录名非法")
	}
	dir, _ := filepath.Abs(filepath.Join(m.dataDir, "runtimes", lang, dirName))
	_ = os.MkdirAll(dir, 0o755)
	// RUN-06：预占标记防并发查重竞争——Count 查重与目录创建之间仍有窗口，
	// O_EXCL claim 失败说明另一任务已占该目录，本次拒绝而非覆盖其成果。
	claim, cerr := os.OpenFile(dir+".claim", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if cerr != nil {
		return nil, fmt.Errorf("该版本正在安装（目录已预占），请稍后重试")
	}
	_ = claim.Close()
	fail := func(err error) error {
		_ = os.RemoveAll(dir)
		_ = os.Remove(dir + ".claim")
		return err
	}
	local := filepath.Join(dir, "download.tmp")
	if _, code, derr := execDownload(m, local, url); derr != nil {
		return nil, fail(fmt.Errorf("下载失败(exit %d): %s", code, url))
	}
	defer os.Remove(local)
	// RUN-10：制品校验区分「已验证」与「仅下载成功」——官方源制品旁有 .sha256
	//（go.dev/dl 标准位置）则校验；来源未提供摘要时如实记录「未验证」，不虚报完整性。
	if sumOut, _, serr := execx.Run("runtime", 90*time.Second, "curl", "-fsSL", "--connect-timeout", "30", "--max-time", "60", url+".sha256"); serr == nil {
		fields := strings.Fields(strings.TrimSpace(sumOut))
		if len(fields) > 0 {
			sum, ferr := sha256SumFile(local)
			if ferr != nil {
				return nil, fail(fmt.Errorf("计算制品摘要失败: %w", ferr))
			}
			if !strings.EqualFold(sum, fields[0]) {
				return nil, fail(fmt.Errorf("制品完整性校验失败（sha256 不符：期望 %s… 实际 %s…）", fields[0][:12], sum[:12]))
			}
			slog.Info("runtime 制品完整性校验通过", "lang", lang, "version", version)
		}
	} else {
		slog.Warn("runtime 制品来源未提供摘要，跳过完整性校验（未验证）", "lang", lang, "version", version, "url", url)
	}
	if strings.HasSuffix(url, ".zip") {
		if err := archive.UnZip(local, dir); err != nil {
			return nil, fail(fmt.Errorf("解压失败: %w", err))
		}
	} else if err := untar(local, dir); err != nil {
		return nil, fail(fmt.Errorf("解压失败: %w", err))
	}
	links := []string{}
	// RUN-06：软链切换可补偿——切换前记录各命令的旧目标，失败时已新建的删除、
	// 有旧目标的恢复旧目标，不留悬空/混合命令（此前逐条切换失败只删目录）。
	processed := []string{}
	oldTargets := map[string]string{}
	for _, b := range binsFor(lang, version, vendor) {
		target := filepath.Join(dir, filepath.FromSlash(b.Rel))
		if _, err := os.Stat(target); err != nil {
			// zip 顶层目录结构不同（如 goproxy 工具链包），按文件名在解压树中探索
			found, ferr := findInTree(dir, filepath.Base(b.Rel))
			if ferr != nil {
				for _, l := range processed {
					if prev, ok := oldTargets[l]; ok {
						_ = os.Remove(l)
						_ = os.Symlink(prev, l)
					} else {
						_ = os.Remove(l)
					}
				}
				return nil, fail(fmt.Errorf("解压包内未找到 %s", b.Rel))
			}
			target = found
		}
		_ = os.Chmod(target, 0o755)
		link := filepath.Join(linkBinDir, b.Link)
		if prev, rerr := os.Readlink(link); rerr == nil {
			oldTargets[link] = prev
		}
		processed = append(processed, link)
		_ = os.Remove(link)
		if err := os.Symlink(target, link); err != nil {
			for _, l := range processed {
				if prev, ok := oldTargets[l]; ok {
					_ = os.Remove(l)
					_ = os.Symlink(prev, l)
				} else {
					_ = os.Remove(l)
				}
			}
			return nil, fail(fmt.Errorf("创建软链失败: %w", err))
		}
		links = append(links, link)
	}
	// 3.4：清默认标记与新建默认记录在同一事务——数据库失败时不会出现
	// 「旧默认已清、新默认未落」的中间态；软链同步恢复旧目标。
	if err := m.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&RuntimeInst{}).Where("lang = ?", lang).Update("is_default", false).Error; err != nil {
			return err
		}
		return tx.Create(&RuntimeInst{Lang: lang, Version: version, Dir: dir, IsDefault: true}).Error
	}); err != nil {
		for _, l := range processed {
			if prev, ok := oldTargets[l]; ok {
				tmp := l + ".clu-new"
				_ = os.Remove(tmp)
				if e := os.Symlink(prev, tmp); e == nil {
					_ = os.Rename(tmp, l)
				}
			} else {
				_ = os.Remove(l)
			}
		}
		links = nil
		return nil, fail(fmt.Errorf("安装记录写入失败（软链已恢复原目标）: %w", err))
	}
	_ = os.Remove(dir + ".claim") // 安装成功释放预占
	return links, nil
}

// Tool 判断该语言是否解压型（下载解压即用，无 systemd 服务单元）。
func (l *langDef) Tool() bool {
	return l.Key == "nodejs" || l.Key == "golang" || l.Key == "python" || l.Key == "openjdk"
}

// parseGoListing 解析镜像站 golang/ 目录列表（纯函数）。
func parseGoListing(html, base, goarch string) []runtimeVersion {
	out := []runtimeVersion{}
	seen := map[string]bool{}
	for _, m := range goVerInListingRe.FindAllStringSubmatch(html, -1) {
		ver := m[1]
		if seen[ver] {
			continue
		}
		seen[ver] = true
		out = append(out, runtimeVersion{Version: ver, URL: base + "/go" + ver + ".linux-" + goarch + ".tar.gz"})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := versionNums(out[i].Version), versionNums(out[j].Version)
		for k := 0; k < 3; k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return false
	})
	return out
}

// jdkVerFromFile 从 Temurin 文件名推出版本号（纯函数）。
// OpenJDK17U-jdk_x64_linux_hotspot_17.0.12_7.tar.gz → "17.0.12+7"。
func jdkVerFromFile(file string) (string, bool) {
	idx := strings.Index(file, "hotspot_")
	if idx < 0 {
		return "", false
	}
	tail := strings.TrimSuffix(file[idx+len("hotspot_"):], ".tar.gz")
	if tail == "" || !strings.Contains(tail, "_") {
		return "", false
	}
	return strings.ReplaceAll(tail, "_", "+"), true
}

// listPythonNpmmirror 从 npmmirror 镜像目录拉取 python-build-standalone 版本清单。
func listPythonNpmmirror(vendor string) ([]runtimeVersion, error) {
	base := "https://registry.npmmirror.com/-/binary/python-build-standalone"
	rootJSON, err := httpGet(base+"/", 30*time.Second, httpLimit)
	if err != nil {
		return nil, err
	}
	var dirs []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if json.Unmarshal(rootJSON, &dirs) != nil {
		return nil, fmt.Errorf("npmmirror 目录解析失败")
	}
	tags := []string{}
	for _, d := range dirs {
		if d.Type == "dir" && strings.HasSuffix(d.Name, "/") {
			tags = append(tags, strings.TrimSuffix(d.Name, "/"))
		}
	}
	sort.Strings(tags)
	if len(tags) > 20 {
		tags = tags[len(tags)-20:]
	}
	out := []runtimeVersion{}
	for _, tag := range tags {
		tagJSON, err := httpGet(base+"/"+tag+"/", 30*time.Second, httpLimit)
		if err != nil {
			continue
		}
		var files []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		}
		if json.Unmarshal(tagJSON, &files) != nil {
			continue
		}
		for _, f := range files {
			m := strings.HasPrefix(f.Name, "cpython-") && strings.Contains(f.Name, "-"+vendor+"-unknown-linux-gnu-install_only.tar.gz")
			if !m {
				continue
			}
			body := strings.TrimSuffix(strings.TrimPrefix(f.Name, "cpython-"), "-"+vendor+"-unknown-linux-gnu-install_only.tar.gz")
			ver, tag0, ok := strings.Cut(body, "+")
			if !ok || tag0 != tag {
				continue
			}
			out = append(out, runtimeVersion{Version: ver + "+" + tag0, Tag: tag, URL: f.URL})
			break
		}
		if len(out) >= 40 {
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := versionNums(strings.Split(out[i].Version, "+")[0]), versionNums(strings.Split(out[j].Version, "+")[0])
		for k := 0; k < 3; k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return false
	})
	return out, nil
}

// nodeNpmPath 默认 nodejs 实例的 npm 可执行路径（无默认实例返回空）。
func (m *Module) nodeNpmPath() string {
	var inst RuntimeInst
	if err := m.db.Where("lang = ? AND is_default = ?", "nodejs", true).First(&inst).Error; err != nil {
		return ""
	}
	vendor := vendorArchOf("nodejs", goruntime.GOARCH)
	return filepath.Join(inst.Dir, "node-"+inst.Version+"-linux-"+vendor, "bin", "npm")
}

func (m *Module) getRegistry(c *gin.Context) {
	registry := ""
	if npm := m.nodeNpmPath(); npm != "" {
		if out, code, err := execx.Run("runtime", 60*time.Second, npm, "config", "get", "registry"); err == nil && code == 0 {
			registry = strings.TrimSpace(out)
		}
	}
	core.OK(c, gin.H{"registry": registry})
}

func (m *Module) setRegistry(c *gin.Context) {
	var req struct {
		Registry string `binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if !strings.HasPrefix(req.Registry, "http://") && !strings.HasPrefix(req.Registry, "https://") {
		core.Err(c, 400, "registry 需以 http(s):// 开头")
		return
	}
	npm := m.nodeNpmPath()
	if npm == "" {
		core.Err(c, 400, "未找到默认 Node.js（请先安装并设为默认）")
		return
	}
	if out, code, err := execx.Run("runtime", 60*time.Second, npm, "config", "set", "registry", req.Registry); err != nil {
		core.Err(c, 500, fmt.Sprintf("设置失败(exit %d): %s", code, out))
		return
	}
	slog.Info("npm registry 已设置", "registry", req.Registry, "by", c.GetString("user"))
	core.OK(c, gin.H{"registry": req.Registry})
}

// parseToolchainList 解析 goproxy toolchain @v/list（纯函数，仅保留 linux-arch 条目）。
func parseToolchainList(list string, goarch string) []runtimeVersion {
	suffix := ".linux-" + goarch
	out := []runtimeVersion{}
	for _, line := range strings.Split(list, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasSuffix(line, suffix) {
			continue
		}
		// v0.0.1-go1.23.4.linux-amd64 → 1.23.4
		body := strings.TrimSuffix(strings.TrimPrefix(line, "v0.0.1-go"), suffix)
		if !cleanGoVerRe.MatchString(body) {
			continue
		}
		out = append(out, runtimeVersion{Version: body, URL: "https://goproxy.cn/golang.org/toolchain/@v/" + line + ".zip"})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := versionNums(out[i].Version), versionNums(out[j].Version)
		for k := 0; k < 3; k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return false
	})
	return out
}

// findInTree 在解压树中按文件名查找第一个匹配文件。
func findInTree(root, name string) (string, error) {
	var found string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == name {
			found = path
			return filepath.SkipAll
		}
		return nil
	})
	if found == "" {
		return "", err
	}
	return found, nil
}

// pythonPipPath 默认 python 实例的 pip3 路径（无默认实例返回空）。
func (m *Module) pythonPipPath() string {
	var inst RuntimeInst
	if err := m.db.Where("lang = ? AND is_default = ?", "python", true).First(&inst).Error; err != nil {
		return ""
	}
	return filepath.Join(inst.Dir, "python", "bin", "pip3")
}

func (m *Module) getPypi(c *gin.Context) {
	indexURL := ""
	if pip := m.pythonPipPath(); pip != "" {
		if out, code, err := execx.Run("runtime", 60*time.Second, pip, "config", "get", "global.index-url"); err == nil && code == 0 {
			out = strings.TrimSpace(out)
			if strings.HasPrefix(out, "http://") || strings.HasPrefix(out, "https://") {
				indexURL = out
			}
		}
	}
	core.OK(c, gin.H{"index_url": indexURL})
}

func (m *Module) setPypi(c *gin.Context) {
	var req struct {
		IndexURL string `json:"index_url" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if !strings.HasPrefix(req.IndexURL, "http://") && !strings.HasPrefix(req.IndexURL, "https://") {
		core.Err(c, 400, "pypi 源需以 http(s):// 开头")
		return
	}
	pip := m.pythonPipPath()
	if pip == "" {
		core.Err(c, 400, "未找到默认 Python（请先安装并设为默认）")
		return
	}
	if out, code, err := execx.Run("runtime", 60*time.Second, pip, "config", "set", "global.index-url", req.IndexURL); err != nil {
		core.Err(c, 500, fmt.Sprintf("设置失败(exit %d): %s", code, out))
		return
	}
	slog.Info("pip index-url 已设置", "url", req.IndexURL, "by", c.GetString("user"))
	core.OK(c, gin.H{"index_url": req.IndexURL})
}

// parseHuaweiOpenJDKDirs 从华为 /openjdk/ 目录列表提取版本目录（纯函数）。
func parseHuaweiOpenJDKDirs(html string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, h := range parseHrefs(html) {
		h = strings.Trim(h, "/")
		if h == "" || !isVerDir(h) || seen[h] {
			continue
		}
		seen[h] = true
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := versionNums(out[i]), versionNums(out[j])
		for k := 0; k < 4; k++ {
			var ai, bi int
			if k < len(a) {
				ai = a[k]
			}
			if k < len(b) {
				bi = b[k]
			}
			if ai != bi {
				return ai > bi
			}
		}
		return false
	})
	return out
}

func isVerDir(s string) bool {
	for _, seg := range strings.Split(s, ".") {
		if seg == "" {
			return false
		}
		for _, r := range seg {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// listHuaweiOpenJDK 华为通用构建清单（目录名即版本，文件名可推导）。
func listHuaweiOpenJDK(base, goarch, vendor string) ([]runtimeVersion, error) {
	html, err := httpGet(base+"/openjdk/", 30*time.Second, httpLimit)
	if err != nil {
		return nil, err
	}
	dirs := parseHuaweiOpenJDKDirs(string(html))
	if len(dirs) > 30 {
		dirs = dirs[:30]
	}
	out := []runtimeVersion{}
	for _, v := range dirs {
		out = append(out, runtimeVersion{
			Version: v,
			URL:     base + "/openjdk/" + v + "/openjdk-" + v + "_linux-" + vendor + "_bin.tar.gz",
		})
	}
	return out, nil
}

func listAdoptiumOfficial(goarch, vendor string) ([]runtimeVersion, error) {
	const apiBase = "https://api.adoptium.net/v3"
	infoData, err := httpGet(apiBase+"/info/available_releases", 30*time.Second, 2<<20)
	if err != nil {
		return nil, err
	}
	var info struct {
		AvailableLTS []int `json:"available_lts_releases"`
	}
	if err := json.Unmarshal(infoData, &info); err != nil {
		return nil, fmt.Errorf("解析 Temurin 官方版本清单失败: %w", err)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(info.AvailableLTS)))
	if len(info.AvailableLTS) > 5 {
		info.AvailableLTS = info.AvailableLTS[:5]
	}
	out := []runtimeVersion{}
	for _, feature := range info.AvailableLTS {
		apiURL := fmt.Sprintf("%s/assets/feature_releases/%d/ga?architecture=%s&heap_size=normal&image_type=jdk&jvm_impl=hotspot&os=linux&page_size=20&page=0&project=jdk&vendor=eclipse", apiBase, feature, vendor)
		data, err := httpGet(apiURL, 30*time.Second, 8<<20)
		if err != nil {
			continue
		}
		var releases []struct {
			ReleaseName string `json:"release_name"`
			Timestamp   string `json:"timestamp"`
			Binaries    []struct {
				Architecture string `json:"architecture"`
				OS           string `json:"os"`
				ImageType    string `json:"image_type"`
				Package      struct {
					Link string `json:"link"`
				} `json:"package"`
			} `json:"binaries"`
		}
		if err := json.Unmarshal(data, &releases); err != nil {
			continue
		}
		for _, release := range releases {
			for _, binary := range release.Binaries {
				if binary.Architecture != vendor || binary.OS != "linux" || binary.ImageType != "jdk" || binary.Package.Link == "" {
					continue
				}
				version := strings.TrimPrefix(release.ReleaseName, "jdk-")
				out = append(out, runtimeVersion{Version: version, URL: binary.Package.Link, Date: strings.Split(release.Timestamp, "T")[0]})
				break
			}
		}
	}
	return out, nil
}

// phpBranches 已知的 PHP 稳定/EOL 分支（安装按分支装发行版包）。
// phpSourceDirs 提供 PHP 全历史版本(tar.gz)的镜像站目录。
var phpSourceDirs = []sourceDef{
	{ID: "sohu", Name: "搜狐镜像", Base: "https://mirrors.sohu.com/php"},
	{ID: "official", Name: "php.net", Base: "https://www.php.net/distributions"},
}

var phpBranchesFallback = []string{"8.5", "8.4", "8.3", "8.2", "8.1", "8.0", "7.4", "7.3", "7.2", "7.1", "7.0", "5.6"}

// listPHP 版本清单：全历史分支（搜狐目录解析，失败回退静态表）+ php.net JSON 补日期。
func listPHP(source, goarch, vendor string) ([]runtimeVersion, error) {
	dates := map[string]string{}
	if data, err := httpGet("https://www.php.net/releases/index.php?json&max=100", 20*time.Second, 8<<20); err == nil {
		dates = parsePHPJson(data)
	}
	branches := phpBranchesFallback
	if html, err := httpGet(phpSourceDirs[0].Base+"/", 30*time.Second, 8<<20); err == nil {
		if dyn := branchesFromPHPListing(string(html), phpBranchesFallback); len(dyn) > 0 {
			branches = dyn
		}
	}
	out := []runtimeVersion{}
	for _, br := range branches {
		out = append(out, runtimeVersion{Version: br, Date: dates[br]})
	}
	return out, nil
}

// parsePHPJson 解析 php.net releases JSON（键为major），返回分支 → 最新补丁日期。
func parsePHPJson(data []byte) map[string]string {
	out := map[string]string{}
	var m map[string]struct {
		Date   string `json:"date"`
		Source []struct {
			Filename string `json:"filename"`
			Date     string `json:"date"`
		} `json:"source"`
	}
	if json.Unmarshal(data, &m) != nil {
		return out
	}
	for _, files := range m {
		for _, f := range files.Source {
			name := f.Filename
			if !strings.HasPrefix(name, "php-") || !strings.HasSuffix(name, ".tar.gz") {
				continue
			}
			ver := strings.TrimSuffix(strings.TrimPrefix(name, "php-"), ".tar.gz")
			parts := strings.Split(ver, ".")
			if len(parts) < 2 {
				continue
			}
			br := parts[0] + "." + parts[1]
			if _, exists := out[br]; !exists {
				out[br] = f.Date
			}
			break
		}
	}
	return out
}

const hostsFile = "/etc/hosts"

var ipv4Re = regexp.MustCompile(`^(\d{1,3}\.){3}\d{1,3}$`)

// dohJSONEndpoints 服务器自身 DNS 解析失败时的兜底：国内公共 DoH 直连 IP 的 JSON API
// （不依赖系统 DNS，两端 Accept 头不限均可返回 JSON，2026-12-15 实测）。
var dohJSONEndpoints = []string{
	"https://223.5.5.5/resolve?name=%s&type=A",      // AliDNS
	"https://120.53.53.53/dns-query?name=%s&type=A", // DNSPod
}

// ensureHostsPin 境外仓库域名（packages.sury.org 等）在服务器 DNS 解析失败（污染/上游故障）
// 时，经国内公共 DoH 直连取 A 记录写入 /etc/hosts，供后续 curl 与 apt 访问；DNS 正常或
// 兜底也失败时不动作（后继命令自身报错已可定位）。钉住的 IP 随 CDN 演进可能过期，
// 届时手动删除 /etc/hosts 对应行即可恢复系统解析。
func ensureHostsPin(host string) {
	if ip, err := net.LookupHost(host); err == nil && len(ip) > 0 {
		return
	}
	for _, tpl := range dohJSONEndpoints {
		data, err := httpGet(fmt.Sprintf(tpl, host), 8*time.Second, 64<<10)
		if err != nil {
			continue
		}
		ip := firstIPv4Answer(data)
		if ip == "" {
			continue
		}
		if err := appendHostsPin(hostsFile, host, ip); err != nil {
			slog.Warn("hosts 兜底写入失败", "host", host, "err", err)
			return
		}
		slog.Warn("服务器 DNS 解析失败，已经 DoH 兜底写入 /etc/hosts", "host", host, "ip", ip)
		return
	}
	slog.Warn("服务器 DNS 解析失败且 DoH 兜底未取得 IP", "host", host)
}

// firstIPv4Answer 从 DoH JSON 应答取第一条 A 记录（跳过 CNAME 链），取不到返回空串。
func firstIPv4Answer(data []byte) string {
	var out struct {
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if json.Unmarshal(data, &out) != nil {
		return ""
	}
	for _, a := range out.Answer {
		if a.Type == 1 && ipv4Re.MatchString(a.Data) {
			return a.Data
		}
	}
	return ""
}

// appendHostsPin 向 hosts 追加 "IP host"；该 host 已有条目（注释行不算）时不动，可重复执行。
func appendHostsPin(path, host, ip string) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && strings.HasPrefix(fields[0], "#") {
			continue
		}
		if len(fields) >= 2 {
			for _, f := range fields[1:] {
				if f == host {
					return nil
				}
			}
		}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "# clupanel DoH 兜底\n%s %s\n", ip, host)
	return err
}

// installPHP 经发行版仓库安装指定分支的 PHP-FPM（多版本共存，各自独立 systemd 服务）。
func (m *Module) installPHP(version string) ([]string, error) {
	// N3：版本号拼包名/dnf 模块名前强校验（入口 InstallOverride 直接放行，不能只靠入口 binding）
	if !phpVerRe.MatchString(version) {
		return nil, fmt.Errorf("PHP 版本号非法: %s", version)
	}
	if goruntime.GOOS != "linux" {
		return nil, fmt.Errorf("PHP 安装仅支持在 Linux 服务器上执行")
	}
	osID, verID, codename := osRelease()
	var cmds []string
	var unit string
	var pkgs []string
	var aptExtraLists []string
	var aptPinRelease string
	baseOpt := runtimeAptOptions(region.Detect().Code)
	baseOpt.LockTimeout = 600
	switch osID {
	case "ubuntu":
		// 直接写 signed-by 源并隔离预检：避免 add-apt-repository 生成 deb822 .sources 或触发全局 apt update
		if codename == "" {
			codename = shellOut("lsb_release -cs")
		}
		if codename == "" {
			return nil, fmt.Errorf("无法识别 Ubuntu 发行版代号")
		}
		ondrejList := "/etc/apt/sources.list.d/ondrej-php.list"
		line := `deb [signed-by=/usr/share/keyrings/ondrej-php.gpg] https://ppa.launchpadcontent.net/ondrej/php/ubuntu ` + codename + ` main`
		vo := aptrepo.Options{ExtraLines: []string{line}, SkipBaseOS: true}
		verify := `echo "` + line + `" > ` + ondrejList + ` && ( ` + vo.UpdateShell() + ` ) || { rm -f ` + ondrejList + `; echo "Ondrej PHP PPA 源更新失败" >&2; exit 1; }`
		cmds = append(cmds,
			baseOpt.InstallShell([]string{"ca-certificates", "gnupg", "curl"}, false),
			aptrepo.KeyDownloadShell("/usr/share/keyrings/ondrej-php.gpg", "14AA40EC0831756756D7F66C4F4EA0AAE5267A6C",
				"https://keyserver.ubuntu.com/pks/lookup?op=get&search=0x14aa40ec0831756756d7f66c4f4ea0aae5267a6c"),
			verify,
		)
		aptExtraLists = []string{ondrejList}
		aptPinRelease = "o=LP-PPA-ondrej-php"
		pkgs = []string{"php" + version + "-fpm", "php" + version + "-mysql", "php" + version + "-curl", "php" + version + "-gd", "php" + version + "-xml", "php" + version + "-mbstring"}
		unit = "php" + version + "-fpm"
	case "debian":
		if codename == "" {
			codename = shellOut("lsb_release -cs")
		}
		if codename == "" {
			return nil, fmt.Errorf("无法识别 Debian 发行版代号")
		}
		// 国内优先走 USTC Sury 镜像（同签名密钥），packages.sury.org 官方源兜底并保留 DoH hosts 钉扎兜底 DNS 污染
		ensureHostsPin("packages.sury.org")
		suryList := "/etc/apt/sources.list.d/sury-php.list"
		var verifyParts []string
		verifyParts = append(verifyParts, `ok=0`)
		for _, base := range phpRepoBases(region.Detect().Code) {
			line := `deb [signed-by=/usr/share/keyrings/sury-php.gpg] ` + base + ` ` + codename + ` main`
			vo := aptrepo.Options{ExtraLines: []string{line}, SkipBaseOS: true}
			verifyParts = append(verifyParts,
				`if [ $ok -eq 0 ]; then echo "`+line+`" > `+suryList+` && ( `+vo.UpdateShell()+` ) && ok=1; fi`)
		}
		verifyParts = append(verifyParts,
			`if [ $ok -ne 1 ]; then rm -f `+suryList+`; echo "Sury PHP 镜像与官方源均更新失败" >&2; exit 1; fi`)
		cmds = append(cmds,
			baseOpt.InstallShell([]string{"gnupg", "curl", "ca-certificates"}, false),
			aptrepo.KeyDownloadShell("/usr/share/keyrings/sury-php.gpg", "15058500A0235D97F5D10063B188E2B695BD4743", phpKeyURLs(region.Detect().Code)...),
			strings.Join(verifyParts, "\n"),
		)
		aptExtraLists = []string{suryList}
		aptPinRelease = "o=deb.sury.org"
		pkgs = []string{"php" + version + "-fpm", "php" + version + "-mysql", "php" + version + "-curl", "php" + version + "-gd", "php" + version + "-xml", "php" + version + "-mbstring"}
		unit = "php" + version + "-fpm"
	case "centos", "rocky", "almalinux", "rhel", "ol", "fedora":
		el := verID
		if i := strings.Index(el, "."); i > 0 {
			el = el[:i]
		}
		cmds = append(cmds,
			remiReleaseInstallCommand(region.Detect().Code, el),
			"dnf module reset php -y",
			"dnf module enable php:remi-"+version+" -y",
		)
		pkgs = []string{"php-fpm", "php-mysqlnd", "php-gd", "php-curl", "php-xml", "php-mbstring"}
		unit = "php-fpm"
	default:
		return nil, fmt.Errorf("暂不支持发行版 %s 的 PHP 仓库安装", osID)
	}
	// 逐条执行仓库配置命令（PPA/sury/Remi），失败即中止并带回显输出
	for _, cmd := range cmds {
		if out, code, err := execx.RunShell("runtime:php", 15*time.Minute, cmd); err != nil || code != 0 {
			return nil, fmt.Errorf("仓库配置失败(exit %d): %s", code, tailOf(out))
		}
	}
	if osID == "ubuntu" || osID == "debian" {
		// 隔离 sourcelist 更新+安装：仅系统基础源 + 本次 PHP 源，残留失效第三方仓库不影响 PHP 安装
		aptOpt := baseOpt
		aptOpt.ExtraLists = aptExtraLists
		aptOpt.PinRelease = aptPinRelease
		aptOpt.LockTimeout = 1800
		if out, code, err := execx.RunShell("runtime:php", 30*time.Minute, aptOpt.InstallShell(pkgs, false)); err != nil {
			return nil, fmt.Errorf("php%s-fpm 安装失败(exit %d): %s", version, code, tailOf(out))
		}
	} else if out, code, err := execx.Run("runtime:php", 30*time.Minute, "dnf", append([]string{"install", "-y"}, pkgs...)...); err != nil {
		return nil, fmt.Errorf("php%s-fpm 安装失败(exit %d): %s", version, code, tailOf(out))
	}
	if _, code, err := execx.Run("runtime", 60*time.Second, "systemctl", "enable", "--now", unit); err != nil {
		return nil, fmt.Errorf("服务启动失败(exit %d): %s", code, unit)
	}
	time.Sleep(2 * time.Second)
	if stateOut, _, _ := execx.Run("runtime", 10*time.Second, "systemctl", "is-active", unit); strings.TrimSpace(stateOut) != "active" {
		return nil, fmt.Errorf("php%s-fpm 未进入 active 状态，请检查 journalctl -u %s", version, unit)
	}
	applyFPMLightweight(unit)
	if err := ensureComposer(); err != nil {
		slog.Warn("Composer 自动安装失败（不影响 PHP 使用）", "err", err)
	}
	var dup int64
	m.db.Model(&RuntimeInst{}).Where("lang = ? AND version = ?", "php", version).Count(&dup)
	if dup == 0 {
		inst := RuntimeInst{Lang: "php", Version: version, Binary: unit, Pkgs: strings.Join(pkgs, " "), IsDefault: true}
		m.db.Create(&inst)
	}
	return []string{unit + " 服务已启动"}, nil
}

// uninstallPHP 卸载指定分支的 PHP（停服 + 移除包）。
func (m *Module) uninstallPHP(version string) ([]string, error) {
	// N3：版本号入库后会在卸载时再次拼命令，这里同样强校验
	if !phpVerRe.MatchString(version) {
		return nil, fmt.Errorf("PHP 版本号非法: %s", version)
	}
	osID, _, _ := osRelease()
	unit := "php" + version + "-fpm"
	_, _, _ = execx.Run("runtime", 60*time.Second, "systemctl", "disable", "--now", unit)
	switch osID {
	case "ubuntu", "debian":
		_, _, _ = execx.RunShell("runtime:php", 10*time.Minute, "DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 purge -y php"+version+"-*")
	case "centos", "rocky", "almalinux", "rhel", "ol", "fedora":
		_, _, _ = execx.RunShell("runtime:php", 10*time.Minute, "dnf remove -y php-*")
	}
	return []string{"php" + version + " 已卸载"}, nil
}

// osRelease 读取 /etc/os-release 关键字段。
func osRelease() (id, versionID, codename string) {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "", "", ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(line, "ID="):
			id = strings.Trim(strings.TrimPrefix(line, "ID="), "\"")
		case strings.HasPrefix(line, "VERSION_ID="):
			versionID = strings.Trim(strings.TrimPrefix(line, "VERSION_ID="), "\"")
		case strings.HasPrefix(line, "VERSION_CODENAME="):
			codename = strings.Trim(strings.TrimPrefix(line, "VERSION_CODENAME="), "\"")
		}
	}
	return
}

// shellOut 执行 shell 命令并返回 trim 后输出（内部辅助）。
func shellOut(cmd string) string {
	out, _, err := execx.RunShell("runtime", 30*time.Second, cmd)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// tailOf 截取输出末尾（错误提示用）。
func tailOf(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 1024 {
		return "..." + s[len(s)-1024:]
	}
	return s
}

// branchesFromPHPListing 从镜像站目录 HTML 提取 PHP 分支列表（如 7.4/8.3），纯函数。
var phpTarRe = regexp.MustCompile(`php-(\d+)\.(\d+)\.\d+\.tar\.gz`)

func branchesFromPHPListing(html string, fallback []string) []string {
	seen := map[string]bool{}
	for _, m := range phpTarRe.FindAllStringSubmatch(html, -1) {
		br := m[1] + "." + m[2]
		seen[br] = true
	}
	if len(seen) == 0 {
		return fallback
	}
	out := []string{}
	for br := range seen {
		out = append(out, br)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := versionNums(out[i]), versionNums(out[j])
		for k := 0; k < 2; k++ {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return false
	})
	return out
}

// composerPhar / composerBin 路径。
func composerPhar() string { return "/usr/local/share/composer.phar" }
func composerBin() string  { return "/usr/local/bin/composer" }

// ensureComposer 下载 composer.phar（阿里云优先，官方回退）并创建包装脚本。
func ensureComposer() error {
	if _, err := os.Stat(composerPhar()); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(composerPhar()), 0o755); err != nil {
		return err
	}
	urls := []string{"https://getcomposer.org/composer-stable.phar"}
	if region.Detect().IsChina() {
		urls = append([]string{"https://mirrors.aliyun.com/composer/composer.phar"}, urls...)
	}
	var lastErr error
	for _, u := range urls {
		if _, _, err := execx.Run("runtime", 10*time.Minute, "curl", "-fSL", "--retry", "2", "--connect-timeout", "20", "-o", composerPhar(), u); err == nil {
			lastErr = nil
			break
		} else {
			lastErr = fmt.Errorf("下载失败: %s", u)
		}
	}
	if lastErr != nil {
		return lastErr
	}
	wrapper := "#!/bin/bash\nexec /usr/bin/php " + composerPhar() + " \"$@\"\n"
	if err := os.WriteFile(composerBin(), []byte(wrapper), 0o755); err != nil {
		return err
	}
	return nil
}

// getComposer Composer 安装状态与当前 packagist 源。
func (m *Module) getComposer(c *gin.Context) {
	installed := false
	if _, err := os.Stat(composerPhar()); err == nil {
		if _, err2 := os.Stat(composerBin()); err2 == nil {
			installed = true
		}
	}
	url := ""
	if installed {
		home := os.Getenv("HOME")
		for _, cfgPath := range []string{filepath.Join(home, ".config", "composer", "config.json"), filepath.Join(home, ".composer", "config.json")} {
			data, err := os.ReadFile(cfgPath)
			if err != nil {
				continue
			}
			var cfg struct {
				Repositories []struct {
					Packagist any    `json:"packagist.org"`
					URL       string `json:"url"`
				} `json:"repositories"`
			}
			if json.Unmarshal(data, &cfg) != nil {
				continue
			}
			for _, repo := range cfg.Repositories {
				if repo.URL != "" {
					url = repo.URL
					break
				}
			}
			if url != "" {
				break
			}
		}
	}
	core.OK(c, gin.H{"installed": installed, "url": url})
}

// setComposer 设置 Composer packagist 源（url 为空则清除自定义源）。
func (m *Module) setComposer(c *gin.Context) {
	var req struct {
		URL string `json:"url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if _, err := os.Stat(composerBin()); err != nil {
		core.Err(c, 400, "Composer 未安装，请先安装 PHP（会自动附带）或使用安装按钮")
		return
	}
	if req.URL != "" && !strings.HasPrefix(req.URL, "http://") && !strings.HasPrefix(req.URL, "https://") {
		core.Err(c, 400, "源地址需以 http(s):// 开头")
		return
	}
	var args []string
	if req.URL == "" {
		args = []string{"config", "-g", "--unset", "repos.packagist"}
	} else {
		args = []string{"config", "-g", "repo.packagist", "composer", req.URL}
	}
	if out, code, err := execx.Run("runtime", 60*time.Second, composerBin(), args...); err != nil {
		core.Err(c, 500, fmt.Sprintf("设置失败(exit %d): %s", code, out))
		return
	}
	slog.Info("Composer 源已设置", "url", req.URL, "by", c.GetString("user"))
	core.OK(c, gin.H{"url": req.URL})
}

// installComposer 为已装 PHP 补装 Composer。
func (m *Module) installComposer(c *gin.Context) {
	if goruntime.GOOS != "linux" {
		core.Err(c, 400, "Composer 安装仅支持在 Linux 服务器上执行")
		return
	}
	if err := ensureComposer(); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	if out, code, err := execx.Run("runtime", 60*time.Second, composerBin(), "-V"); err != nil {
		core.Err(c, 500, fmt.Sprintf("Composer 验证失败(exit %d): %s", code, out))
		return
	}
	core.OK(c, gin.H{"bin": composerBin()})
}

// getPecl PECL 源状态（需 php-pear 包提供 pear/pecl 命令）。
func (m *Module) getPecl(c *gin.Context) {
	installed := false
	mirror := ""
	if _, err := os.Stat("/usr/bin/pecl"); err == nil {
		installed = true
		if out, code, err := execx.Run("runtime", 30*time.Second, "pear", "config-get", "preferred_mirror"); err == nil && code == 0 {
			mirror = strings.TrimSpace(out)
		}
	}
	core.OK(c, gin.H{"installed": installed, "mirror": mirror})
}

// setPecl 设置 PECL 镜像（pear config-set preferred_mirror）。
func (m *Module) setPecl(c *gin.Context) {
	var req struct {
		Mirror string `binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if _, err := os.Stat("/usr/bin/pecl"); err != nil {
		core.Err(c, 400, "未找到 pear/pecl（需先安装 php-pear 包）")
		return
	}
	host := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(req.Mirror), "https://"), "http://")
	host = strings.Trim(host, "/")
	if strings.ContainsAny(host, " /\\") {
		core.Err(c, 400, "镜像地址非法")
		return
	}
	_, _, _ = execx.Run("runtime", 60*time.Second, "pear", "channel-update", "pecl.php.net")
	if out, code, err := execx.Run("runtime", 30*time.Second, "pear", "config-set", "preferred_mirror", host); err != nil {
		core.Err(c, 500, fmt.Sprintf("设置失败(exit %d): %s", code, out))
		return
	}
	slog.Info("PECL 镜像已设置", "mirror", host, "by", c.GetString("user"))
	core.OK(c, gin.H{"mirror": host})
}

// ---- PHP 扩展管理 ----
// 不做精选目录：可用清单从 apt-cache/dnf repoquery 全量动态枚举（所有扩展都能看到、都能装），
// 扩展按 PHP 版本独立安装——php8.3-redis 与 php8.4-redis 是不同包，各自装卸互不影响。

// phpExtsInfra SAPI/工具链等基础设施包（非扩展），不展示、不可装卸。
var phpExtsInfra = map[string]bool{
	"fpm": true, "cli": true, "cgi": true, "phpdbg": true, "dbg": true,
	"dev": true, "devel": true, "common": true, "readline": true, "config": true, "lint": true,
}

// phpExtSegmentRe 扩展段字符集（php{ver}- 后缀 / 集合包末段），杜绝拼包名注入面。
var phpExtSegmentRe = regexp.MustCompile(`^[a-z0-9][a-z0-9+._-]{0,63}$`)

// phpExtInfraSuffix 包名末段（php8.3-fpm→fpm、php-pecl-redis5→redis5）是否基础设施。
func phpExtInfraSuffix(pkg string) bool {
	suffix := pkg
	if i := strings.LastIndex(pkg, "-"); i >= 0 {
		suffix = pkg[i+1:]
	}
	return phpExtsInfra[suffix]
}

// sortedKeys map 键排序输出（扩展清单稳定展示顺序）。
func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// phpValidateExtPkgs 校验安装/卸载包名严格落在该版本 PHP 包命名空间内，非法返回 nil。
func phpValidateExtPkgs(osID, version string, pkgs []string) []string {
	out := make([]string, 0, len(pkgs))
	if osID == "ubuntu" || osID == "debian" {
		re := regexp.MustCompile(`^php` + regexp.QuoteMeta(version) + `-` + phpExtSegmentRe.String()[1:] + `$`)
		for _, p := range pkgs {
			if !re.MatchString(p) || phpExtInfraSuffix(p) {
				return nil
			}
			out = append(out, p)
		}
		return out
	}
	for _, p := range pkgs {
		if !strings.HasPrefix(p, "php") || !phpExtSegmentRe.MatchString(p) || phpExtInfraSuffix(p) {
			return nil
		}
		out = append(out, p)
	}
	return out
}

// listExtensions 指定 PHP 版本的全量扩展清单 + 安装状态。
// Debian/Ubuntu：apt-cache 动态枚举 php{ver}-*（sury 仓库内所有扩展包），dpkg-query 实查已装；
// RHEL/Remi：dnf repoquery 枚举模块流 php-*/php-pecl-* 与集合包 phpNN-php-*（按版本前缀过滤），rpm 实查已装。
func (m *Module) listExtensions(c *gin.Context) {
	if c.Param("lang") != "php" {
		core.Err(c, 400, "仅 PHP 支持扩展管理")
		return
	}
	version := c.Query("version")
	if !phpVerRe.MatchString(version) {
		core.Err(c, 400, "版本号非法")
		return
	}
	if goruntime.GOOS != "linux" {
		core.Err(c, 400, "扩展管理仅支持在 Linux 服务器上执行")
		return
	}
	osID, _, _ := osRelease()
	type extRow struct {
		Name      string `json:"name"`
		Pkg       string `json:"pkg"`
		Desc      string `json:"desc"`
		Installed bool   `json:"installed"`
	}
	var items []extRow
	switch osID {
	case "ubuntu", "debian":
		installed := map[string]bool{}
		if out, _, err := execx.Run("runtime", 30*time.Second, "dpkg-query", "-W", "-f=${binary:Package}\\t${db:Status-Status}\\n", "php"+version+"-*"); err == nil {
			for _, line := range strings.Split(out, "\n") {
				parts := strings.Split(strings.TrimSpace(line), "\t")
				if len(parts) != 2 || parts[1] != "installed" {
					continue
				}
				name := strings.TrimPrefix(parts[0], "php"+version+"-")
				if !phpExtsInfra[name] {
					installed[name] = true
				}
			}
		}
		pat := "^php" + regexp.QuoteMeta(version) + "-"
		out, _, err := execx.Run("runtime", 60*time.Second, "apt-cache", "search", "--names-only", pat)
		if err == nil {
			for _, line := range strings.Split(out, "\n") {
				nameDesc := strings.SplitN(strings.TrimSpace(line), " - ", 2)
				if len(nameDesc) != 2 {
					continue
				}
				pkgName := nameDesc[0]
				// apt-cache 还会按源码包名匹配（libapache2-mod-php8.3、libphp8.3-embed），
				// 只保留真实以 php{ver}- 开头的二进制扩展包，调试符号包一并剔除
				if !strings.HasPrefix(pkgName, "php"+version+"-") ||
					strings.HasSuffix(pkgName, "-dbgsym") || strings.HasSuffix(pkgName, "-dbg") {
					continue
				}
				name := strings.TrimPrefix(pkgName, "php"+version+"-")
				if !phpExtSegmentRe.MatchString(name) || phpExtsInfra[name] {
					continue
				}
				items = append(items, extRow{Name: name, Pkg: pkgName, Desc: strings.TrimSpace(nameDesc[1]), Installed: installed[name]})
				delete(installed, name)
			}
		}
		for _, name := range sortedKeys(installed) {
			items = append(items, extRow{Name: name, Pkg: "php" + version + "-" + name, Desc: "已安装", Installed: true})
		}
	default:
		installed := map[string]bool{}
		if out, _, err := execx.Run("runtime", 30*time.Second, "rpm", "-qa", "--qf", "%{NAME}\\n", "php-*"); err == nil {
			for _, n := range strings.Fields(out) {
				if !phpExtInfraSuffix(n) {
					installed[n] = true
				}
			}
		}
		verJoin := strings.ReplaceAll(version, ".", "")
		collRe := regexp.MustCompile(`^php\d+-php-(.+)$`)
		out, _, err := execx.Run("runtime", 120*time.Second, "dnf", "-q", "repoquery", "--qf", "%{name}|%{summary}\\n", "php-*", "php-pecl-*")
		if err == nil {
			for _, line := range strings.Split(out, "\n") {
				parts := strings.SplitN(strings.TrimSpace(line), "|", 2)
				if len(parts) != 2 {
					continue
				}
				pkg, desc := parts[0], strings.TrimSpace(parts[1])
				if phpExtInfraSuffix(pkg) {
					continue
				}
				name := pkg
				// 集合命名 php83-php-redis → 展示名 redis，仅保留当前版本分支
				if m := collRe.FindStringSubmatch(pkg); m != nil {
					if !strings.HasPrefix(pkg, "php"+verJoin+"-php-") {
						continue
					}
					name = m[1]
				}
				items = append(items, extRow{Name: name, Pkg: pkg, Desc: desc, Installed: installed[pkg]})
				delete(installed, pkg)
			}
		}
		for _, pkg := range sortedKeys(installed) {
			items = append(items, extRow{Name: pkg, Pkg: pkg, Desc: "已安装", Installed: true})
		}
	}
	if items == nil {
		items = []extRow{}
	}
	core.OK(c, gin.H{"version": version, "items": items})
}

// mutateExtensions 扩展安装/卸载共用：包名空间校验 → apt/dnf（带锁等待）→ 重启 FPM。
// op=install 装；op=remove 卸（apt 用 purge 清配置，dnf 用 remove）。
func (m *Module) mutateExtensions(c *gin.Context, op string) {
	if c.Param("lang") != "php" {
		core.Err(c, 400, "仅 PHP 支持扩展管理")
		return
	}
	if goruntime.GOOS != "linux" {
		core.Err(c, 400, "扩展管理仅支持在 Linux 服务器上执行")
		return
	}
	var req struct {
		Version string   `binding:"required"`
		Pkgs    []string `binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if !phpVerRe.MatchString(req.Version) {
		core.Err(c, 400, "版本号非法")
		return
	}
	if len(req.Pkgs) == 0 || len(req.Pkgs) > 32 {
		core.Err(c, 400, "单次操作 1~32 个扩展")
		return
	}
	osID, _, _ := osRelease()
	pkgs := phpValidateExtPkgs(osID, req.Version, req.Pkgs)
	if pkgs == nil {
		core.Err(c, 400, "存在非法的扩展包名")
		return
	}
	// 与版本安装共用 "php" 互斥键：apt 独占，装扩展和装版本不能并行
	if _, busy := m.rtBusy.LoadOrStore("php", struct{}{}); busy {
		core.Err(c, 409, "PHP 已有安装任务进行中，请稍候")
		return
	}
	defer m.rtBusy.Delete("php")
	var name string
	var args []string
	if osID == "ubuntu" || osID == "debian" {
		aptVerb := "purge"
		if op == "install" {
			aptVerb = "install"
		}
		name = "env"
		args = []string{"DEBIAN_FRONTEND=noninteractive", "apt-get", "-o", "DPkg::Lock::Timeout=600", aptVerb, "-y"}
	} else {
		name = "dnf"
		args = []string{op, "-y"}
	}
	args = append(args, pkgs...)
	if out, code, err := execx.Run("runtime:php", 20*time.Minute, name, args...); err != nil {
		opZh := "安装"
		if op != "install" {
			opZh = "卸载"
		}
		core.Err(c, 500, fmt.Sprintf("扩展%s失败(exit %d): %s", opZh, code, tailOf(out)))
		return
	}
	m.restartFPMIfActive(osID, req.Version)
	opZh := "安装"
	if op != "install" {
		opZh = "卸载"
	}
	slog.Info("PHP 扩展已"+opZh, "version", req.Version, "exts", strings.Join(pkgs, ","), "by", c.GetString("user"))
	core.OK(c, gin.H{"version": req.Version, "pkgs": pkgs})
}

// restartFPMIfActive 扩展装卸后重启运行中的 FPM 使扩展生效；服务未运行则无需动作。
func (m *Module) restartFPMIfActive(osID, version string) {
	unit := "php" + version + "-fpm"
	if osID != "ubuntu" && osID != "debian" {
		unit = "php-fpm"
	}
	if out, _, err := execx.Run("runtime", 10*time.Second, "systemctl", "is-active", unit); err != nil || strings.TrimSpace(out) != "active" {
		return
	}
	if _, code, err := execx.Run("runtime", 120*time.Second, "systemctl", "restart", unit); err != nil || code != 0 {
		slog.Warn("PHP-FPM 重启失败（扩展需手动重启后生效）", "unit", unit)
	}
}

// applyFPMLightweight 小内存机（≤4GB）PHP-FPM 安装后轻量化：
// www.conf 的 pm 改 ondemand（worker 零常驻，请求触发、空闲 10s 回收）。
// 改前备份，重启探活失败自动回滚还原；任何异常只记日志，不影响 PHP 已装好的状态。
func applyFPMLightweight(unit string) {
	if total := memTotalBytes(); total <= 0 || total > 4<<30 {
		return
	}
	var pools []string
	for _, pat := range []string{"/etc/php/*/fpm/pool.d/www.conf", "/etc/php-fpm.d/www.conf"} {
		if ms, e := filepath.Glob(pat); e == nil {
			pools = append(pools, ms...)
		}
	}
	if len(pools) == 0 {
		return
	}
	changed := false
	for _, pf := range pools {
		b, e := os.ReadFile(pf)
		if e != nil || !strings.Contains(string(b), "pm = dynamic") {
			continue // 已是 ondemand/static 或读不到：不动
		}
		if e := os.WriteFile(pf+".clupanel-bak", b, 0644); e != nil {
			continue
		}
		s := strings.Replace(string(b), "pm = dynamic", "pm = ondemand", 1)
		if !strings.Contains(s, "pm.process_idle_timeout") {
			s = strings.Replace(s, "pm = ondemand", "pm = ondemand\npm.process_idle_timeout = 10s", 1)
		}
		if e := os.WriteFile(pf, []byte(s), 0644); e != nil {
			continue
		}
		changed = true
	}
	if !changed {
		return
	}
	if _, _, e := execx.Run("runtime", 60*time.Second, "systemctl", "restart", unit); e != nil {
		for _, pf := range pools {
			if b, e2 := os.ReadFile(pf + ".clupanel-bak"); e2 == nil {
				_ = os.WriteFile(pf, b, 0644)
			}
			_ = os.Remove(pf + ".clupanel-bak")
		}
		_, _, _ = execx.Run("runtime", 60*time.Second, "systemctl", "restart", unit)
		slog.Warn("PHP-FPM 轻量化重启失败，已回滚 www.conf", "err", e)
		return
	}
	slog.Info("PHP-FPM ondemand 轻量化已生效", "unit", unit)
}

// memTotalBytes 读取 /proc/meminfo 的 MemTotal（字节；失败返回 0）。
func memTotalBytes() int64 {
	b, e := os.ReadFile("/proc/meminfo")
	if e != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			if f := strings.Fields(line); len(f) >= 2 {
				if kb, e2 := strconv.ParseInt(f[1], 10, 64); e2 == nil {
					return kb * 1024
				}
			}
		}
	}
	return 0
}
