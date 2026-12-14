// ACME HTTP-01 文件挑战（不停站直通）与让位兜底。
// 首选：token 落盘到面板挑战目录，由运行中的面板托管 Web 服务器 catch-all
// 配置（website 模块保障）按 URI 对外服务——IP 证书 ~6 天一续，全程不停站。
// 兜底：临时停止全部运行中的面板托管引擎释放 80，lego 内置监听签发后恢复。
package cert

import (
	"log/slog"
	"os"
	"path/filepath"

	"cnb.cool/hanyuxin/panel/internal/websrv"
)

// fileHTTP01Provider 文件挑战 Provider：Present 把 keyAuth 写入挑战目录
//（统一 root 布局 = <root>/.well-known/acme-challenge/<token>，nginx root 指令 /
// Caddy file_server / Apache DocumentRoot 均按「root + 完整 URI」取文件）。
// keyAuth 本就是对外公开的挑战数据，0644 世界可读即语义正确（nginx worker /
// caddy 等非 root 用户须可读；数据目录链路默认 0755 可穿行）。
type fileHTTP01Provider struct{ root string }

func (p fileHTTP01Provider) Present(domain, token, keyAuth string) error {
	dir := filepath.Join(p.root, ".well-known", "acme-challenge")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, token), []byte(keyAuth), 0o644)
}

func (p fileHTTP01Provider) CleanUp(domain, token, keyAuth string) error {
	_ = os.Remove(filepath.Join(p.root, ".well-known", "acme-challenge", token))
	return nil
}

// acmeChallengeRoot ACME HTTP-01 挑战文件根目录（与 website 模块同源布局约定）。
func (m *Module) acmeChallengeRoot() string {
	return filepath.Join(m.dataDir, websrv.ACMEChallengeDirName)
}

// acmeConfExists 引擎的 ACME 直通配置是否已落盘（website 模块保障）。
func (m *Module) acmeConfExists(e websrv.Engine) bool {
	_, err := os.Stat(e.ACMEConfPath())
	return err == nil
}

// probeHTTP01Serving 任一已装面板托管引擎正在运行且直通配置就位 → 文件挑战可用。
// http01Probe 测试注入点（New 绑定本实现）。
func (m *Module) probeHTTP01Serving() (websrv.Engine, bool) {
	for _, name := range websrv.Names() {
		e, err := websrv.Resolve(name)
		if err != nil || !e.Installed() {
			continue
		}
		if running, known := e.Active(); !known || !running {
			continue
		}
		if m.acmeConfExists(e) {
			return e, true
		}
	}
	return websrv.Engine{}, false
}

// yieldAllWebServers 临时停止所有运行中的面板托管引擎释放 80（HTTP-01 让位
// 兜底），返回恢复函数；无运行引擎返回 nil。不再按签发域名猜归属引擎——IP 证书
// 无绑定站点会误判默认引擎，真实占用者可能是任意已装引擎（现场：让位失败后
// 挑战监听报 listen tcp :80: bind: address already in use）。
func (m *Module) yieldAllWebServers() func() {
	var stopped []websrv.Engine
	for _, name := range websrv.Names() {
		e, err := websrv.Resolve(name)
		if err != nil || !e.Installed() {
			continue
		}
		// is-active 退出码 0 = 运行中且无 stdout，必须依据退出码判断（CLOUD-05）
		if running, known := e.Active(); !known || !running {
			continue
		}
		if _, err := e.Action("stop"); err != nil {
			slog.Warn("ACME HTTP-01：停止引擎释放 80 端口失败", "engine", e.Label, "err", err)
			continue
		}
		slog.Info("ACME HTTP-01：已临时停止引擎释放 80 端口", "engine", e.Label)
		stopped = append(stopped, e)
	}
	if len(stopped) == 0 {
		return nil
	}
	return func() {
		for _, e := range stopped {
			// start 失败（或面板进程在签发中途死亡致 defer 丢失）后服务停摆
			// 无人知晓，站点/反代持续不可用——必须显式告警。
			if _, err := e.Action("start"); err != nil {
				slog.Warn("ACME HTTP-01 结束后恢复引擎失败，服务未启动，需人工检查", "engine", e.Label, "err", err)
				continue
			}
			// start 返回 0 不代表服务真 active（空 pid 文件残留等发行版怪癖），复验。
			if running, known := e.Active(); !known || !running {
				slog.Warn("ACME HTTP-01 结束后已执行引擎启动，但服务未进入 active，需人工检查", "engine", e.Label)
				continue
			}
			slog.Info("ACME HTTP-01 完成，引擎已恢复", "engine", e.Label)
		}
	}
}
