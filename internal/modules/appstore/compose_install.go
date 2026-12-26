package appstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"cnb.cool/hanyuxin/panel/internal/execx"
)

// composePostStartWaits 启动后的累计观察间隔（3s 首查、再过 6s 复查），末次仍异常才回滚。
var composePostStartWaits = []time.Duration{3 * time.Second, 6 * time.Second}
var composeHealthPollInterval = 4 * time.Second

var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
var imageDeniedRe = regexp.MustCompile(`pull access denied for ([^\s,]+)`)

// normalizeComposeImages 修正历史远程清单缓存中的已知镜像名笔误（源刷新前也能装对）。
func normalizeComposeImages(content string) string {
	return strings.ReplaceAll(content, "gitea/act-runner", "gitea/act_runner")
}

// normalizeComposeParams 补齐声明默认值并校验必填项与下拉选项，在拉镜像前拦截空 token/空密码。
func normalizeComposeParams(params []Param, raw map[string]string) (map[string]string, error) {
	p := cloneParams(raw)
	for _, prm := range params {
		if strings.TrimSpace(p[prm.Key]) == "" && prm.Def != "" {
			p[prm.Key] = prm.Def
		}
	}
	if err := checkParamOptions(params, p); err != nil {
		return nil, err
	}
	for _, prm := range params {
		if prm.Required && strings.TrimSpace(p[prm.Key]) == "" {
			return nil, fmt.Errorf("请填写必填参数「%s」", prm.Label)
		}
	}
	return p, nil
}

func (m *Module) runComposeRaw(timeout time.Duration, args ...string) (string, int, error) {
	run := m.dataCommand
	if run == nil {
		run = execx.Run
	}
	return run("appstore:compose", timeout, "docker", args...)
}

func composeProjectArgs(projectDir, file string, sub ...string) []string {
	args := []string{"compose"}
	if projectDir != "" {
		args = append(args, "--project-directory", projectDir)
	}
	args = append(args, "-f", file)
	return append(args, sub...)
}

var composeNoiseWords = []string{
	"Pulling", "Pulled", "Downloading", "Extracting", "Download complete", "Pull complete",
	"Digest:", "Status: Image", "Creating", "Created", "Starting", "Started", "Stopping",
	"Stopped", "Removing", "Removed", "Recreate", "Recreated", "Waiting", "Healthy",
	"Building", "Resolving", "CACHED", "DONE", "=>", "transferring",
}

func cleanComposeLines(out string, maxLines, maxBytes int) string {
	lines := make([]string, 0, 16)
	seen := map[string]bool{}
	for _, raw := range strings.Split(ansiEscapeRe.ReplaceAllString(out, ""), "\n") {
		line := strings.TrimSpace(raw)
		low := strings.ToLower(line)
		if line == "" || strings.HasPrefix(low, "exit status ") {
			continue
		}
		noise := false
		for _, w := range composeNoiseWords {
			if strings.Contains(line, w) && !strings.Contains(low, "error") && !strings.Contains(low, "failed") {
				noise = true
				break
			}
		}
		if noise || seen[line] {
			continue
		}
		seen[line] = true
		lines = append(lines, line)
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	joined := strings.Join(lines, "\n")
	if len(joined) > maxBytes {
		joined = "..." + joined[len(joined)-maxBytes:]
	}
	return joined
}

// explainComposeError 把 compose 原始输出翻译成可操作的错误提示，并保留关键细节。
func explainComposeError(out string, code int) error {
	clean := cleanComposeLines(out, 6, 900)
	low := strings.ToLower(out)
	repo := ""
	if m := imageDeniedRe.FindStringSubmatch(out); len(m) > 1 {
		repo = "（" + strings.TrimRight(m[1], "，。") + "）"
	}
	switch {
	case strings.Contains(low, "pull access denied") || strings.Contains(low, "repository does not exist") ||
		strings.Contains(low, "requested access to the resource is denied"):
		return fmt.Errorf("镜像不存在、镜像名有误或仓库拒绝拉取%s；请核对镜像名与 tag（私有镜像请先「镜像仓库登录」，镜像名错误请反馈更新应用源）：%s", repo, clean)
	case strings.Contains(low, "manifest unknown") || strings.Contains(low, "manifest for") || strings.Contains(low, "tag does not exist"):
		return fmt.Errorf("镜像标签（tag）不存在或镜像名有误%s：%s", repo, clean)
	case strings.Contains(low, "unauthorized") || strings.Contains(low, "authentication required") || strings.Contains(low, "login required"):
		return fmt.Errorf("镜像仓库需要登录认证或账号无拉取权限%s：%s", repo, clean)
	case strings.Contains(low, "i/o timeout") || strings.Contains(low, "timeout") || strings.Contains(low, "dial tcp") ||
		strings.Contains(low, "no such host") || strings.Contains(low, "network is unreachable") || strings.Contains(low, "tls handshake"):
		return fmt.Errorf("拉取镜像网络超时或无法连接仓库：%s（可切换镜像源或检查服务器网络代理）", clean)
	case strings.Contains(low, "port is already allocated") || strings.Contains(low, "address already in use") || strings.Contains(low, "bind for"):
		return fmt.Errorf("宿主机端口已被占用，请修改映射端口或先停止占用进程：%s", clean)
	case strings.Contains(low, "no space left on device"):
		return errors.New("服务器磁盘空间不足，无法拉取镜像或写入数据，请清理磁盘后重试")
	case strings.Contains(low, "permission denied"):
		return fmt.Errorf("目录或挂载权限不足：%s", clean)
	}
	if clean == "" {
		return fmt.Errorf("docker compose 执行失败（退出码 %d）", code)
	}
	return errors.New(clean)
}

// prePullCompose 在触碰实例目录/数据卷前显式拉镜像；加速源失败时自动用官方镜像引用回退一次。
func prePullCompose(m *Module, projectDir, file, officialContent string, mirrored bool, report func(int, string)) (content string, fallback bool, err error) {
	if report != nil {
		report(24, "正在拉取镜像（拉取成功前不改动原配置与数据）")
	}
	out, code, runErr := m.runComposeRaw(15*time.Minute, composeProjectArgs(projectDir, file, "pull")...)
	if runErr == nil && code == 0 {
		return "", false, nil
	}
	if mirrored && officialContent != "" {
		if report != nil {
			report(28, "加速源拉取失败，自动回退官方直连重试")
		}
		if werr := os.WriteFile(file, []byte(officialContent), 0600); werr != nil {
			return "", false, fmt.Errorf("回退官方镜像配置写入失败: %w", werr)
		}
		o2, c2, e2 := m.runComposeRaw(15*time.Minute, composeProjectArgs(projectDir, file, "pull")...)
		if e2 == nil && c2 == 0 {
			return officialContent, true, nil
		}
		return "", false, fmt.Errorf("加速源拉取失败，回退官方直连仍失败：%w", explainComposeError(o2, c2))
	}
	return "", false, explainComposeError(out, code)
}

type composePsEntry struct {
	Service  string `json:"Service"`
	Name     string `json:"Name"`
	State    string `json:"State"`
	Health   string `json:"Health"`
	Status   string `json:"Status"`
	ExitCode int    `json:"ExitCode"`
}

func parseComposePs(out string) ([]composePsEntry, bool) {
	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return nil, true
	}
	var arr []composePsEntry
	if json.Unmarshal([]byte(trimmed), &arr) == nil {
		return arr, true
	}
	for _, line := range strings.Split(trimmed, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var e composePsEntry
		if json.Unmarshal([]byte(line), &e) == nil {
			arr = append(arr, e)
		}
	}
	return arr, len(arr) > 0
}

func badComposeServices(entries []composePsEntry, expected []string) []string {
	bySvc := map[string][]composePsEntry{}
	for _, e := range entries {
		bySvc[e.Service] = append(bySvc[e.Service], e)
	}
	seen := map[string]bool{}
	for _, s := range expected {
		seen[s] = true
	}
	var bad []string
	for svc, list := range bySvc {
		if !seen[svc] {
			continue
		}
		for _, e := range list {
			state := strings.ToLower(e.State)
			exitedOK := state == "exited" && e.ExitCode == 0
			if (state != "running" && !exitedOK) || strings.EqualFold(e.Health, "unhealthy") {
				bad = append(bad, fmt.Sprintf("%s(%s %s)", svc, e.State, e.Health))
				break
			}
		}
	}
	for _, s := range expected {
		if _, ok := bySvc[s]; !ok {
			bad = append(bad, s+"(容器未创建)")
		}
	}
	sort.Strings(bad)
	return bad
}

func startingComposeServices(entries []composePsEntry, expected []string) bool {
	want := map[string]bool{}
	for _, s := range expected {
		want[s] = true
	}
	for _, e := range entries {
		if want[e.Service] && strings.EqualFold(e.Health, "starting") {
			return true
		}
	}
	return false
}

// verifyComposeContainers 观察容器在启动后是否保持运行/健康；若容器 healthcheck 仍在 starting
// 则继续有界等待其收敛（避免健康检查尚未跑完就误报安装成功），失败时附带最近日志供直接定位。
func verifyComposeContainers(m *Module, projectDir, file string, services []string) error {
	if len(composePostStartWaits) == 0 {
		return nil
	}
	var bad []string
	checked := false
	var lastEntries []composePsEntry
	poll := func() bool {
		out, code, err := m.runComposeRaw(30*time.Second, composeProjectArgs(projectDir, file, "ps", "--format", "json")...)
		if err != nil || code != 0 {
			return false
		}
		entries, ok := parseComposePs(out)
		if !ok {
			return false
		}
		lastEntries = entries
		return true
	}
	for _, d := range composePostStartWaits {
		if d > 0 {
			time.Sleep(d)
		}
		if !poll() {
			slog.Warn("compose ps 状态检查不可用，跳过运行态复核")
			return nil
		}
		checked = true
		bad = badComposeServices(lastEntries, services)
	}
	// 仅在配置了 healthcheck 且仍处 start_period 的容器上延长观察（最长 75s），不影响无健康检查模板。
	for extra, n := time.Duration(0), 0; checked && len(bad) == 0 && startingComposeServices(lastEntries, services) && extra < 75*time.Second && n < 50; extra, n = extra+composeHealthPollInterval, n+1 {
		time.Sleep(composeHealthPollInterval)
		if !poll() {
			return nil
		}
		bad = badComposeServices(lastEntries, services)
	}
	if !checked || len(bad) == 0 {
		return nil
	}
	logOut, _, _ := m.runComposeRaw(30*time.Second, composeProjectArgs(projectDir, file, "logs", "--tail=120", "--no-color")...)
	tail := cleanComposeLines(logOut, 14, 1400)
	if tail != "" {
		return fmt.Errorf("容器启动后状态异常（%s）。最近日志：\n%s", strings.Join(bad, ", "), tail)
	}
	return fmt.Errorf("容器启动后状态异常（%s），请检查模板参数与挂载权限", strings.Join(bad, ", "))
}
