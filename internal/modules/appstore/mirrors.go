// 镜像源：安装应用时可选的下载/拉取加速。
//   - compose（Docker 镜像）：将 YAML 中的 image 改写为加速代理仓库
//   - native（原生二进制）：GitHub Release 下载地址追加加速代理前缀
package appstore

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/region"
)

// MirrorDef 一个镜像源定义：Docker 代理主机与 GitHub 加速前缀可同时提供。
type MirrorDef struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Docker string `json:"docker"` // 如 docker.m.daocloud.io（空=不支持 Docker 加速）
	GitHub string `json:"github"` // 如 https://ghfast.top（空=不支持 GitHub 加速）
	Desc   string `json:"desc"`
}

var mirrors = []MirrorDef{
	{ID: "auto", Name: "自动（按出口 IP 选源）", Desc: "中国大陆优先国内镜像，海外优先官方源"},
	{ID: "off", Name: "官方直连", Desc: "不使用任何加速，直连官方源"},
	{ID: "daocloud", Name: "DaoCloud", Docker: "docker.m.daocloud.io", Desc: "Docker Hub 镜像加速"},
	{ID: "1ms", Name: "毫秒镜像", Docker: "docker.1ms.run", Desc: "Docker Hub 镜像加速"},
	{ID: "ratdev", Name: "Rat.Dev", Docker: "hub.rat.dev", Desc: "Docker Hub 镜像加速"},
	{ID: "nju", Name: "南京大学", Docker: "docker.nju.edu.cn", Desc: "Docker Hub 镜像加速"},
	{ID: "ustc", Name: "中科大", Docker: "docker.mirrors.ustc.edu.cn", Desc: "Docker Hub 镜像加速"},
	{ID: "163", Name: "网易 163", Docker: "hub-mirror.c.163.com", Desc: "Docker Hub 镜像加速"},
	{ID: "ghfast", Name: "GitHub 加速 ghfast", GitHub: "https://ghfast.top", Desc: "GitHub Release 下载加速"},
	{ID: "ghproxy", Name: "GitHub 加速 gh-proxy", GitHub: "https://gh-proxy.com", Desc: "GitHub Release 下载加速"},
}

func findMirror(id string) (MirrorDef, bool) {
	for _, m := range mirrors {
		if m.ID == id {
			return m, true
		}
	}
	return MirrorDef{}, false
}

// findSoftSource 按 ID 查软件源。
func findSoftSource(id string) (SoftwareSource, bool) {
	for _, s := range softwareSources {
		if s.ID == id {
			return s, true
		}
	}
	return SoftwareSource{}, false
}

// regionCNForMirror 包装公网出口地域判定（单测可替换以避免真实外呼）。
var regionCNForMirror = outboundRegionCN

// aptMirrorSource 解析系统包安装所选镜像站。auto（含空）在国内自动挑选第一个收录 apt
// 仓库的镜像站（阿里云），海外自动走官方源；official/off 返回 false 走官方。
func aptMirrorSource(srcID string) (SoftwareSource, bool) {
	switch srcID {
	case "official", "off":
		return SoftwareSource{}, false
	}
	id := srcID
	if srcID == "" || srcID == "auto" {
		if !regionCNForMirror() {
			return SoftwareSource{}, false
		}
		id = "aliyun"
	}
	s, ok := findSoftSource(id)
	if !ok || s.AptUbuntu == "" {
		return SoftwareSource{}, false
	}
	return s, true
}

// resolveMirror 解析用户选择的镜像源。kind: compose | native。
// 返回实际生效的定义与描述文案（auto 会自动挑选）。
func resolveMirror(id, kind string) (MirrorDef, string) {
	switch id {
	case "off":
		return MirrorDef{ID: "off", Name: "官方直连"}, "官方直连"
	case "", "auto":
		if !regionCNForMirror() {
			return MirrorDef{ID: "off", Name: "官方直连"}, "官方直连（海外自动官方源）"
		}
		for _, m := range mirrors {
			if kind == "compose" && m.Docker != "" {
				return m, "中国大陆出口自动 → " + m.Name
			}
			if kind == "native" && m.GitHub != "" {
				return m, "中国大陆出口自动 → " + m.Name
			}
		}
		return MirrorDef{}, "官方直连（无可用加速源）"
	default:
		if m, ok := findMirror(id); ok {
			if kind == "compose" && m.Docker == "" {
				return m, m.Name + "（该源不支持 Docker 加速，已按官方直连拉取）"
			}
			if kind == "native" && m.GitHub == "" {
				return m, m.Name + "（该源不支持 GitHub 加速，已按官方直连下载）"
			}
			return m, m.Name
		}
		return MirrorDef{ID: "off", Name: "官方直连"}, "官方直连（未知镜像源 ID）"
	}
}

// 注意：全部用 [ \t] 而非 \s，避免跨行吞掉换行破坏 YAML 结构。
var imageLineRe = regexp.MustCompile(`(?m)^([ \t]*-?[ \t]*image:[ \t]*)(?:"([^"]+)"|'([^']+)'|([^# \t]+))([ \t]*(?:#.*)?)$`)

// applyDockerMirror 将 Docker Hub image 行改写为经代理拉取，并保留其他仓库引用。
func applyDockerMirror(content, proxy string) string {
	proxy = strings.Trim(strings.TrimSpace(proxy), "/")
	if proxy == "" {
		return content
	}
	return imageLineRe.ReplaceAllStringFunc(content, func(line string) string {
		m := imageLineRe.FindStringSubmatch(line)
		if m == nil {
			return line
		}
		image, quote := m[4], ""
		if m[2] != "" {
			image, quote = m[2], `"`
		} else if m[3] != "" {
			image, quote = m[3], "'"
		}
		if strings.ContainsAny(image, "${") || strings.Contains(image, "{{") || !dockerHubImage(image) {
			return line
		}
		return m[1] + quote + proxyImage(image, proxy) + quote + m[5]
	})
}

// unproxyDockerMirrors removes only the mirror hosts managed by this panel.
// Saved Compose files can outlive a server's egress region, so normalize those
// references before applying the source selected for the current request.
func unproxyDockerMirrors(content string) string {
	return imageLineRe.ReplaceAllStringFunc(content, func(line string) string {
		m := imageLineRe.FindStringSubmatch(line)
		if m == nil {
			return line
		}
		image, quote := m[4], ""
		if m[2] != "" {
			image, quote = m[2], `"`
		} else if m[3] != "" {
			image, quote = m[3], "'"
		}
		for _, mirror := range mirrors {
			if mirror.Docker == "" {
				continue
			}
			prefix := strings.Trim(mirror.Docker, "/") + "/"
			if strings.HasPrefix(image, prefix) {
				image = strings.TrimPrefix(image, prefix)
				return m[1] + quote + image + quote + m[5]
			}
		}
		return line
	})
}

// proxyImage 将单个镜像引用改写为经代理仓库的引用。
//   - mysql:8            → <proxy>/library/mysql:8
//   - user/app:1         → <proxy>/user/app:1
//   - ghcr.io/x/y:2      → <proxy>/ghcr.io/x/y:2
//   - localhost:5000/a   → <proxy>/localhost:5000/a
func proxyImage(img, proxy string) string {
	proxy = strings.Trim(proxy, "/")
	if strings.HasPrefix(img, proxy+"/") {
		return img
	}
	img = strings.TrimPrefix(img, "docker.io/")
	img = strings.TrimPrefix(img, "index.docker.io/")
	// registry 判定只看第一段路径（避免把 tag 的冒号误判为 registry 端口）
	first := ""
	if i := strings.Index(img, "/"); i >= 0 {
		first = img[:i]
	}
	hasRegistry := first != "" &&
		(strings.Contains(first, ".") || strings.Contains(first, ":") || first == "localhost")
	var name string
	switch {
	case hasRegistry:
		name = img
	case first == "":
		name = "library/" + img
	default:
		name = img
	}
	return proxy + "/" + name
}

func dockerHubImage(img string) bool {
	img = strings.TrimSpace(img)
	img = strings.TrimPrefix(img, "docker.io/")
	img = strings.TrimPrefix(img, "index.docker.io/")
	first, _, hasPath := strings.Cut(img, "/")
	if !hasPath || first == "" {
		return true
	}
	return !strings.Contains(first, ".") && !strings.Contains(first, ":") && first != "localhost"
}

// applyGitHubMirror 对 GitHub 下载地址追加加速前缀（ghproxy 风格）。
func applyGitHubMirror(rawURL, ghProxy string) string {
	ghProxy = strings.TrimRight(strings.TrimSpace(ghProxy), "/")
	if ghProxy == "" || !strings.Contains(rawURL, "github.com/") {
		return rawURL
	}
	return ghProxy + "/" + rawURL
}

// ---- 路由 ----

func listMirrors(c *gin.Context) {
	core.OK(c, mirrors)
}

// sourcePolicy reports the same egress-IP-based source decision used by each
// installer. Detection failures deliberately select official sources.
func (m *Module) sourcePolicy(c *gin.Context) {
	r := region.Detect()
	native, docker, apt := "official", "official", "official"
	if r.IsChina() {
		native, docker, apt = "ghfast", "daocloud", "aliyun"
	}
	core.OK(c, gin.H{
		"region":                r,
		"label":                 r.Label(),
		"recommended":           gin.H{"native": native, "docker": docker, "apt": apt, "runtime": "auto"},
		"unknown_uses_official": r.Code == region.Unknown,
	})
}

// ---- 软件商店源（原生二进制下载通道）----

// SoftwareSource 软件商店下载源：GitHub 加速前缀或大镜像站根地址。
type SoftwareSource struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// GitHub 加速前缀（ghproxy 风格），与 Base 互斥
	GitHub string `json:"github,omitempty"`
	// 镜像站根地址（如 https://mirrors.aliyun.com），命中模板 MirrorPaths 时使用
	Base string `json:"base,omitempty"`

	// 系统包（apt）镜像仓库地址（空=未收录，回退官方源）
	AptUbuntu string `json:"-"`
	AptDebian string `json:"-"`
	PgdgApt   string `json:"-"`
	PgdgYum   string `json:"-"`
	Scope     string `json:"scope,omitempty"`

	Desc string `json:"desc"`
}

var softwareSources = []SoftwareSource{
	{ID: "auto", Name: "自动（按出口 IP 选源）", Desc: "中国大陆优先镜像站，海外优先官方源"},
	{ID: "official", Name: "官方直连", Desc: "不经任何加速"},
	{ID: "ghfast", Name: "GitHub 加速 ghfast", GitHub: "https://ghfast.top", Desc: "GitHub Release 下载加速"},
	{ID: "ghproxy", Name: "GitHub 加速 gh-proxy", GitHub: "https://gh-proxy.com", Desc: "GitHub Release 下载加速"},
	{ID: "aliyun", Name: "阿里云镜像站", Base: "https://mirrors.aliyun.com",
		AptUbuntu: "http://mirrors.aliyun.com/ubuntu", AptDebian: "http://mirrors.aliyun.com/debian",
		PgdgApt: "https://mirrors.aliyun.com/postgresql/repos/apt", PgdgYum: "https://mirrors.aliyun.com/postgresql/repos/yum", Desc: "mirrors.aliyun.com"},
	{ID: "tencent", Name: "腾讯云镜像站", Base: "https://mirrors.cloud.tencent.com",
		AptUbuntu: "https://mirrors.cloud.tencent.com/ubuntu", AptDebian: "https://mirrors.cloud.tencent.com/debian",
		PgdgApt: "https://mirrors.cloud.tencent.com/postgresql/repos/apt", PgdgYum: "https://mirrors.cloud.tencent.com/postgresql/repos/yum", Desc: "mirrors.cloud.tencent.com"},
	{ID: "tuna", Name: "清华大学镜像站", Base: "https://mirrors.tuna.tsinghua.edu.cn",
		AptUbuntu: "https://mirrors.tuna.tsinghua.edu.cn/ubuntu", AptDebian: "https://mirrors.tuna.tsinghua.edu.cn/debian",
		Desc: "mirrors.tuna.tsinghua.edu.cn"},
	{ID: "ustc", Name: "中科大镜像站", Base: "https://mirrors.ustc.edu.cn",
		AptUbuntu: "https://mirrors.ustc.edu.cn/ubuntu", AptDebian: "https://mirrors.ustc.edu.cn/debian",
		Desc: "mirrors.ustc.edu.cn"},
	{ID: "tencent-in", Name: "腾讯云内网 · 仅腾讯云服务器", Scope: "internal",
		AptUbuntu: "http://mirrors.tencentyun.com/ubuntu", AptDebian: "http://mirrors.tencentyun.com/debian",
		Desc: "mirrors.tencentyun.com（内网免流量）"},
	{ID: "aliyun-in", Name: "阿里云内网 · 仅阿里云 ECS", Scope: "internal",
		AptUbuntu: "http://mirrors.cloud.aliyuncs.com/ubuntu", AptDebian: "http://mirrors.cloud.aliyuncs.com/debian",
		Desc: "mirrors.cloud.aliyuncs.com（内网免流量）"},
	{ID: "huawei", Name: "华为云镜像站", Scope: "public",
		AptUbuntu: "https://mirrors.huaweicloud.com/ubuntu", AptDebian: "https://mirrors.huaweicloud.com/debian",
		Desc: "mirrors.huaweicloud.com"},
	{ID: "minio-cn", Name: "MinIO 中国镜像", Base: "https://dl.minio.org.cn",
		Desc: "dl.minio.org.cn"},
}

func listSoftSources(c *gin.Context) {
	core.OK(c, softwareSources)
}

// listSoftSourcesView 软件源列表（含用户自定义 GitHub 加速条目）。
func (m *Module) listSoftSourcesView(c *gin.Context) {
	core.OK(c, effectiveSoftSources(core.GetSetting(m.db, core.KGithubAccel)))
}

// getGithubAccel 查看用户配置的 GitHub 加速前缀（空=未启用）。
func (m *Module) getGithubAccel(c *gin.Context) {
	core.OK(c, gin.H{"url": core.GetSetting(m.db, core.KGithubAccel)})
}

// setGithubAccel 配置 GitHub 加速前缀（ghproxy 风格：实际下载 = 前缀 + / + 原始 GitHub URL）。
// 空=清除，回退内置公共加速源。解决国内服务器直连 GitHub Release 下载失败。
func (m *Module) setGithubAccel(c *gin.Context) {
	var req struct {
		URL string `json:"url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	u := strings.TrimRight(strings.TrimSpace(req.URL), "/")
	if u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		core.Err(c, 400, "加速地址需以 http(s):// 开头（ghproxy 风格前缀，如 https://ghfast.top），留空=不启用")
		return
	}
	if err := core.SetSetting(m.db, core.KGithubAccel, u); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	if u == "" {
		slog.Info("GitHub 加速已清除", "by", c.GetString("user"))
	} else {
		slog.Info("GitHub 加速已配置", "url", u, "by", c.GetString("user"))
	}
	core.OK(c, gin.H{"url": u})
}

// effectiveSoftSources 内置软件源 + 用户自定义 GitHub 加速条目（ID=github）。
// 配置了自定义地址时插到内置公共加速源之前——auto 模式优先用用户自己的加速。
func effectiveSoftSources(ghAccel string) []SoftwareSource {
	if strings.TrimSpace(ghAccel) == "" {
		return softwareSources
	}
	custom := SoftwareSource{ID: "github", Name: "GitHub 加速（自定义）", GitHub: ghAccel, Desc: "自定义加速前缀：" + ghAccel}
	out := make([]SoftwareSource, 0, len(softwareSources)+1)
	inserted := false
	for _, s := range softwareSources {
		if !inserted && s.GitHub != "" {
			out = append(out, custom)
			inserted = true
		}
		out = append(out, s)
	}
	if !inserted {
		out = append(out, custom)
	}
	return out
}

// resolveNativeURL 按软件源解析原生应用下载地址。auto 根据服务器出口 IP
// 决定首选源，下载器在失败时尝试受支持的回退候选；显式指定源时尊重用户选择。
//   - auto：按出口地域选择国内镜像或官方源
//   - official：官方直连（GitHub 下载失败时自动切 CDN）
//   - github：用户自定义 GitHub 加速前缀直链首选（未配置或非 GitHub 发布报错）
//   - ghfast/ghproxy：内置 GitHub 加速前缀直链首选（非 GitHub 发布报错）
//   - aliyun/tencent/tuna/ustc：查模板 MirrorPaths[源ID][架构]，未收录报错
//
// 返回 primary（首选直链）、note（来源说明）、raw（未加速原始直链）。
func resolveNativeURL(urls map[string]string, mirrorPaths map[string]map[string]string, arch, srcID string, p map[string]string, ghAccel string) (string, string, string, error) {
	raw := substitute(urls[arch], p)
	if raw == "" {
		return "", "", "", fmt.Errorf("模板不支持架构 %s", arch)
	}
	isGh := strings.Contains(raw, "github.com/")
	ghNote := "官方直连（失败自动切 CDN 加速）"
	switch srcID {
	case "", "auto":
		if isGh {
			if regionCNForMirror() {
				if custom := strings.TrimSpace(ghAccel); custom != "" {
					return applyGitHubMirror(raw, custom), "国内出口自动 → GitHub 自定义镜像", raw, nil
				}
				for _, source := range softwareSources {
					if source.GitHub != "" {
						return applyGitHubMirror(raw, source.GitHub), "国内出口自动 → " + source.Name, raw, nil
					}
				}
			}
			return raw, "海外或探测失败 → GitHub 官方源优先", raw, nil
		}
		if regionCNForMirror() {
			for _, s := range softwareSources {
				if s.Base == "" {
					continue
				}
				if path, ok := mirrorPaths[s.ID][arch]; ok && path != "" {
					path = substitute(path, p)
					if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
						path = strings.TrimRight(s.Base, "/") + "/" + strings.TrimLeft(path, "/")
					}
					return path, "国内出口自动 → " + s.Name, raw, nil
				}
			}
		}
		return raw, "海外或未收录镜像 → 官方源", raw, nil
	case "official":
		if isGh {
			return raw, ghNote, raw, nil
		}
		return raw, "官方直连", raw, nil
	case "github":
		if !isGh {
			return "", "", "", fmt.Errorf("该应用不从 GitHub 发布，请选择官方直连或镜像站")
		}
		if ghAccel == "" {
			return "", "", "", fmt.Errorf("未配置 GitHub 加速地址：软件商店「下载源」页设置后再选此项，或改用内置加速源/官方直连")
		}
		return applyGitHubMirror(raw, ghAccel), "GitHub 加速（自定义）→ CDN 自动加速", raw, nil
	case "ghfast", "ghproxy":
		for _, s := range softwareSources {
			if s.ID == srcID {
				if !isGh {
					return "", "", "", fmt.Errorf("该应用不从 GitHub 发布，请选择官方直连或镜像站")
				}
				return applyGitHubMirror(raw, s.GitHub), s.Name + "（失败自动切其他加速）", raw, nil
			}
		}
		return "", "", "", fmt.Errorf("未知软件源: %s", srcID)
	default:
		for _, s := range softwareSources {
			if s.ID == srcID && s.Base != "" {
				paths, ok := mirrorPaths[srcID]
				if !ok {
					return "", "", "", fmt.Errorf("%s 未收录此软件（该源无对应目录），请改用 GitHub 加速或官方直连", s.Name)
				}
				u, ok := paths[arch]
				if !ok || u == "" {
					return "", "", "", fmt.Errorf("%s 未收录架构 %s 的此软件", s.Name, arch)
				}
				u = substitute(u, p)
				if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
					u = strings.TrimRight(s.Base, "/") + "/" + strings.TrimLeft(u, "/")
				}
				return u, s.Name, raw, nil
			}
		}
		return "", "", "", fmt.Errorf("未知软件源: %s", srcID)
	}
}
