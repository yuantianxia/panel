// 容器反代 helper：供 Docker 模块跨包调用（appstore→website 单向依赖）。
// 以 proxy 类型站点复用既有 genConf/校验/nginx reload 链路。
package website

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"
)

// CreateProxySite 创建反代站点（容器一键反代入口）。
// name: 站点标识（小写域名式）；domains: 空格分隔域名；upstream: http(s)://host:port。
// 幂等：同名站点已存在时报错（面板层提示去网站模块管理）。
func CreateProxySite(db *gorm.DB, dataDir, name, domains, upstream string) error {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	if !nameRe.MatchString(name) {
		return fmt.Errorf("站点标识非法（小写字母/数字/点/短横线，2-64 位）")
	}
	if upstream == "" || (!strings.HasPrefix(upstream, "http://") && !strings.HasPrefix(upstream, "https://") && !strings.HasPrefix(upstream, "unix:")) {
		return fmt.Errorf("反代目标需以 http:// https:// 或 unix: 开头")
	}
	if splitDomains(domains) == nil {
		return fmt.Errorf("至少填写一个域名")
	}
	var count int64
	db.Model(&Site{}).Where("name = ?", name).Count(&count)
	if count > 0 {
		return fmt.Errorf("同名站点已存在（%s），可在「网站」模块管理", name)
	}
	m := New(db, dataDir)
	s := Site{
		Name:      name,
		Type:      "proxy",
		Upstream:  upstream,
		Domains:   domains,
		SubType:   "proxy",
		WebServer: pickDefaultEngine(),
		Enabled:   true,
	}
	if err := m.validate(&s); err != nil {
		return err
	}
	if err := m.saveSite(&s, true); err != nil {
		return err
	}
	openWebPorts()
	slog.Info("容器反代站点已创建", "site", name, "upstream", upstream, "at", time.Now().Format("15:04:05"))
	return nil
}

// UpsertProxySite 创建或更新反代站点（应用商店实例一键绑定域名入口）。
// 同名站点不存在时创建；已存在且是反代类型时仅更新域名与上游（保留 SSL 证书、
// 强制 HTTPS 与启用状态），实现换域名/改端口后重绑定。返回站点（含 ID，供绑定证书）。
func UpsertProxySite(db *gorm.DB, dataDir, name, domains, upstream string) (*Site, error) {
	nginxLifecycleMu.Lock()
	defer nginxLifecycleMu.Unlock()
	if !nameRe.MatchString(name) {
		return nil, fmt.Errorf("站点标识非法（小写字母/数字/点/短横线，2-64 位）")
	}
	if upstream == "" || (!strings.HasPrefix(upstream, "http://") && !strings.HasPrefix(upstream, "https://") && !strings.HasPrefix(upstream, "unix:")) {
		return nil, fmt.Errorf("反代目标需以 http:// https:// 或 unix: 开头")
	}
	if splitDomains(domains) == nil {
		return nil, fmt.Errorf("至少填写一个域名")
	}
	m := New(db, dataDir)
	var s Site
	err := db.Where("name = ?", name).First(&s).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		s = Site{
			Name:      name,
			Type:      "proxy",
			Upstream:  upstream,
			Domains:   domains,
			SubType:   "proxy",
			WebServer: pickDefaultEngine(),
			Enabled:   true,
		}
		if err := m.validate(&s); err != nil {
			return nil, err
		}
		if err := m.saveSite(&s, true); err != nil {
			return nil, err
		}
		openWebPorts()
		slog.Info("应用反代站点已创建", "site", name, "upstream", upstream, "at", time.Now().Format("15:04:05"))
	case err != nil:
		return nil, err
	default:
		if s.Type != "proxy" {
			return nil, fmt.Errorf("同名站点已存在（%s）且不是反代站点，可在「网站」模块处理后重试", name)
		}
		s.Domains, s.Upstream = domains, upstream
		if err := m.validate(&s); err != nil {
			return nil, err
		}
		if err := m.saveSite(&s, false); err != nil {
			return nil, err
		}
		slog.Info("应用反代站点已更新", "site", name, "upstream", upstream, "at", time.Now().Format("15:04:05"))
	}
	return &s, nil
}
