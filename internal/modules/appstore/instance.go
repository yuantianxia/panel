// 实例增强能力：域名一键绑定（反代站点自动生成）与配置文件管理。
// 反代站点经 website.UpsertProxySite 创建/更新；证书签发与绑定由前端串接
// （/certs/issue 同步签发 → /sites/apply-cert 绑定），本模块只负责站点与端口。
// 配置文件管理限定 script（自管目录）/ native（nativeDir）两种 kind。
package appstore

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/execx"
	"cnb.cool/hanyuxin/panel/internal/modules/website"
)

var appDomainRe = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// appSiteName 实例名 → 反代站点标识（app-<实例名>）。实例名本身已过 nameRe
// （小写字母数字短横线），归一化仅为兜底历史数据；"app-" 前缀保证 2-64 位合法。
func appSiteName(name string) string {
	s := strings.Trim(strings.ToLower(name), "-")
	s = regexp.MustCompile(`[^a-z0-9-]+`).ReplaceAllString(s, "-")
	if s == "" {
		s = "app"
	}
	return "app-" + s
}

// appInstancePort 推断应用监听端口：安装参数 port 类键优先（如 devbbs-bin 的
// port），其次脚本回显/放行端口（OpenPorts），都无返回 0（由调用方要求手填）。
func (m *Module) appInstancePort(r *AppInst) int {
	var p map[string]string
	_ = json.Unmarshal([]byte(r.Params), &p)
	for _, k := range []string{"port", "http_port", "web_port", "listen_port"} {
		if n, err := strconv.Atoi(strings.TrimSpace(p[k])); err == nil && n >= 1 && n <= 65535 {
			return n
		}
	}
	for _, s := range strings.Split(r.OpenPorts, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n >= 1 && n <= 65535 {
			return n
		}
	}
	return 0
}

// domainSiteName 查域名已被哪个站点占用（通配符按单层覆盖匹配，口径同
// website deploy.go 的 domainCovered）；own 为自身站点名时跳过（重绑定场景）。
func (m *Module) domainSiteName(domain, own string) string {
	var sites []website.Site
	if err := m.db.Find(&sites).Error; err != nil {
		return ""
	}
	for _, s := range sites {
		if s.Name == own {
			continue
		}
		for _, f := range strings.FieldsFunc(s.Domains, func(r rune) bool { return r == ' ' || r == ',' || r == ';' || r == '\n' }) {
			f = strings.ToLower(strings.TrimSpace(f))
			if f == "" {
				continue
			}
			if f == domain {
				return s.Name
			}
			if rest, ok := strings.CutPrefix(f, "*."); ok && strings.HasSuffix(domain, "."+rest) && domain != rest && len(domain) > len(rest)+1 {
				return s.Name
			}
		}
	}
	return ""
}

func siteBrief(s *website.Site) gin.H {
	return gin.H{
		"id": s.ID, "name": s.Name, "domains": s.Domains, "upstream": s.Upstream,
		"ssl_cert": s.SSLCert, "force_https": s.ForceHTTPS, "enabled": s.Enabled,
		"web_server": s.WebServer,
	}
}

// appProxy GET /apps/:id/proxy：实例的域名绑定状态与推荐端口。
func (m *Module) appProxy(c *gin.Context) {
	r, ok := m.loadInst(c)
	if !ok {
		return
	}
	if r.Kind == "compose" {
		core.Err(c, 400, "容器应用请在容器详情使用「一键反代」，或直接在「网站」模块绑定域名")
		return
	}
	name := appSiteName(r.Name)
	var s website.Site
	hasSite := m.db.Where("name = ?", name).First(&s).Error == nil
	resp := gin.H{
		"port":       m.appInstancePort(r),
		"site":       nil,
		"site_name":  name,
		"can_manage": r.Kind != "script" || r.Unit != "",
	}
	if hasSite {
		resp["site"] = siteBrief(&s)
	}
	core.OK(c, resp)
}

// appProxyBind POST /apps/:id/proxy {domain, port?}：生成/更新反代站点
// （站点名 app-<实例名>，上游 http://127.0.0.1:<端口>），换域名/改端口重提交即更新。
// 证书签发与绑定由前端在拿到站点 ID 后调 /certs/issue 与 /sites/apply-cert 完成。
func (m *Module) appProxyBind(c *gin.Context) {
	r, ok := m.loadInst(c)
	if !ok {
		return
	}
	if r.Kind == "compose" {
		core.Err(c, 400, "容器应用请在容器详情使用「一键反代」，或直接在「网站」模块绑定域名")
		return
	}
	var req struct {
		Domain string `json:"domain" binding:"required"`
		Port   int    `json:"port"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	fields := strings.FieldsFunc(strings.ToLower(req.Domain), func(r rune) bool { return r == ' ' || r == ',' || r == ';' || r == '\n' })
	var domains []string
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !appDomainRe.MatchString(f) {
			core.Err(c, 400, "域名格式非法: "+f+"（示例 example.com 或 *.example.com）")
			return
		}
		domains = append(domains, f)
	}
	if len(domains) == 0 {
		core.Err(c, 400, "请填写要绑定的域名")
		return
	}
	port := req.Port
	if port == 0 {
		port = m.appInstancePort(r)
	}
	if port < 1 || port > 65535 {
		core.Err(c, 400, "无法确定应用端口，请手动填写")
		return
	}
	siteName := appSiteName(r.Name)
	for _, d := range domains {
		if owner := m.domainSiteName(d, siteName); owner != "" {
			core.Err(c, 400, "域名 "+d+" 已被站点「"+owner+"」绑定，可先在「网站」模块解除绑定或更换域名")
			return
		}
	}
	upstream := fmt.Sprintf("http://127.0.0.1:%d", port)
	s, err := website.UpsertProxySite(m.db, m.dataDir, siteName, strings.Join(domains, " "), upstream)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, gin.H{"site": siteBrief(s), "upstream": upstream})
}

// ---- 配置文件管理 ----

const appConfigMaxSize = 1 << 20 // 1MB

// appConfigEditable 可编辑的配置文件扩展名（脚本/二进制应用的常见配置载体）。
var appConfigExts = map[string]bool{
	".env": true, ".json": true, ".yaml": true, ".yml": true, ".toml": true,
	".conf": true, ".ini": true, ".properties": true, ".xml": true, ".cfg": true, ".service": true,
}

func appConfigEditableName(base string) bool {
	if strings.HasPrefix(base, ".env") || strings.HasPrefix(base, "env.") {
		return true
	}
	return appConfigExts[strings.ToLower(filepath.Ext(base))]
}

// appConfigBase 实例的可编辑目录：脚本应用用自管目录（PANEL_INFO_DIR 回显），
// native 用面板托管目录；其余 kind 不支持。
func (m *Module) appConfigBase(r *AppInst) (string, string) {
	if r.Kind == "script" {
		if r.AppDir == "" {
			return "", "该脚本应用未上报应用目录（旧版安装），请先执行一次「升级」让脚本回填"
		}
		return r.AppDir, ""
	}
	if r.Kind == "native" {
		return m.nativeDir(r.Name), ""
	}
	return "", "该应用形态不支持配置文件编辑"
}

// appConfigSafePath 相对路径 → 目录内绝对路径；越界（..、绝对路径、符号链接逃逸）
// 一律拒绝。
func appConfigSafePath(base, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" || strings.Contains(rel, "\x00") {
		return "", fmt.Errorf("路径非法")
	}
	clean := filepath.Clean("/" + rel)
	full := filepath.Join(base, clean)
	absBase, err1 := filepath.Abs(base)
	absFull, err2 := filepath.Abs(full)
	if err1 != nil || err2 != nil || absFull == absBase || !strings.HasPrefix(absFull, absBase+string(filepath.Separator)) {
		return "", fmt.Errorf("路径越界，仅允许目录内文件")
	}
	if fi, err := os.Lstat(full); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("不允许编辑符号链接")
	}
	return full, nil
}

// appConfigList GET /apps/:id/config：列出可编辑的配置文件（深度 ≤2，≤1MB）。
func (m *Module) appConfigList(c *gin.Context) {
	r, ok := m.loadInst(c)
	if !ok {
		return
	}
	base, errMsg := m.appConfigBase(r)
	if errMsg != "" {
		core.Err(c, 400, errMsg)
		return
	}
	type cfgFile struct {
		Path     string `json:"path"`
		Size     int64  `json:"size"`
		Modified string `json:"modified"`
	}
	var files []cfgFile
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p == base {
				return nil
			}
			// 仅扫根目录与一级子目录；隐藏目录（.git 等）整棵跳过
			rel, rerr := filepath.Rel(base, p)
			if rerr != nil || strings.HasPrefix(d.Name(), ".") || strings.Count(rel, string(filepath.Separator)) >= 1 {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 || !appConfigEditableName(d.Name()) {
			return nil
		}
		fi, err := d.Info()
		if err != nil || fi.Size() > appConfigMaxSize {
			return nil
		}
		rel, err := filepath.Rel(base, p)
		if err != nil {
			return nil
		}
		files = append(files, cfgFile{Path: filepath.ToSlash(rel), Size: fi.Size(), Modified: fi.ModTime().Format("2006-01-02 15:04:05")})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if files == nil {
		files = []cfgFile{}
	}
	core.OK(c, gin.H{"base_dir": base, "files": files})
}

// appConfigRead GET /apps/:id/config/file?path=：读取单个配置文件内容。
func (m *Module) appConfigRead(c *gin.Context) {
	r, ok := m.loadInst(c)
	if !ok {
		return
	}
	base, errMsg := m.appConfigBase(r)
	if errMsg != "" {
		core.Err(c, 400, errMsg)
		return
	}
	full, err := appConfigSafePath(base, c.Query("path"))
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	fi, err := os.Stat(full)
	if err != nil {
		core.Err(c, 404, "文件不存在")
		return
	}
	if fi.Size() > appConfigMaxSize {
		core.Err(c, 400, "文件超过 1MB，请在「文件」模块编辑")
		return
	}
	data, err := os.ReadFile(full)
	if err != nil {
		core.Err(c, 500, "读取失败: "+err.Error())
		return
	}
	rel, _ := filepath.Rel(base, full)
	core.OK(c, gin.H{"path": filepath.ToSlash(rel), "content": string(data)})
}

// appConfigWrite PUT /apps/:id/config/file {path, content, restart}：原子写入
// （.tmp 中转 + rename，保留原权限），原内容备份 <file>.bak；可选重启服务。
func (m *Module) appConfigWrite(c *gin.Context) {
	r, ok := m.loadInst(c)
	if !ok {
		return
	}
	base, errMsg := m.appConfigBase(r)
	if errMsg != "" {
		core.Err(c, 400, errMsg)
		return
	}
	var req struct {
		Path    string `json:"path" binding:"required"`
		Content string `json:"content"`
		Restart bool   `json:"restart"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	full, err := appConfigSafePath(base, req.Path)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	if len(req.Content) > appConfigMaxSize {
		core.Err(c, 400, "内容超过 1MB 上限")
		return
	}
	if fi, err := os.Stat(full); err == nil && fi.IsDir() {
		core.Err(c, 400, "目标是目录，不能作为文件保存")
		return
	}
	mode := os.FileMode(0o644)
	var owner os.FileInfo
	if fi, err := os.Stat(full); err == nil {
		mode = fi.Mode().Perm()
		owner = fi
		if backup, ferr := os.ReadFile(full); ferr == nil {
			_ = os.WriteFile(full+".bak", backup, mode)
		}
	} else if !os.IsNotExist(err) {
		core.Err(c, 500, err.Error())
		return
	}
	tmp := full + ".tmp"
	if err := os.WriteFile(tmp, []byte(req.Content), mode); err != nil {
		core.Err(c, 500, "写入失败: "+err.Error())
		return
	}
	if err := os.Rename(tmp, full); err != nil {
		_ = os.Remove(tmp)
		core.Err(c, 500, "保存失败: "+err.Error())
		return
	}
	if owner != nil {
		preserveFileOwner(full, owner)
	}
	restarted := false
	message := "已保存（原内容备份为 .bak）"
	if req.Restart {
		unit := ""
		switch r.Kind {
		case "script":
			unit = r.Unit
		case "native":
			unit = m.unitName(r.Name)
		}
		if unit == "" {
			message += "；未重启（无可用服务单元）"
		} else if _, code, rerr := execx.Run("appstore", 60*time.Second, "systemctl", "restart", unit); rerr != nil {
			message += fmt.Sprintf("；重启失败(exit %d)，请查看日志", code)
		} else {
			restarted = true
			message += "；服务已重启"
		}
	}
	slog.Info("应用配置文件已保存", "app", r.Name, "path", req.Path, "restart", restarted)
	core.OK(c, gin.H{"ok": true, "restarted": restarted, "message": message})
}
