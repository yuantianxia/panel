package main

// cp 式命令行管理菜单（clupanel cp）：无 Web 界面时经 SSH 完成常用运维——
// 服务启停、改端口、改安全入口、重置管理员密码、看日志、命令行升级。
// 仅 Linux 目标机器可用；systemd 不可用时给出手动操作提示，不中断菜单。

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"cnb.cool/hanyuxin/panel/internal/config"
	"cnb.cool/hanyuxin/panel/internal/core"
)

const cliService = "clupanel"

// upgradeScriptURL 与 README「命令行升级」一致：按架构下载并校验 SHA256 后替换二进制
const upgradeScriptURL = "https://cnb.cool/hanyuxin/panel/-/git/raw/main/scripts/install.sh"

var (
	cliStdin   = bufio.NewReader(os.Stdin)
	cliCfgFile string
)

// cliConfigPath 解析菜单用的配置文件路径：环境变量 > 安装目录 > 当前目录。
func cliConfigPath() string {
	if cliCfgFile != "" {
		return cliCfgFile
	}
	if p := os.Getenv("CLUPANEL_CONFIG"); p != "" {
		return p
	}
	if _, err := os.Stat("/opt/clupanel/config.yaml"); err == nil {
		return "/opt/clupanel/config.yaml"
	}
	return "config.yaml"
}

// anchorCLICWD 把进程工作目录切到配置文件所在目录（与 systemd WorkingDirectory 一致）。
// 否则在 /root 下运行菜单时 config.Load 会把 data_dir: data 解析成 /root/data，
// 改端口后 Save 再把它写回 config.yaml，重启后面板就会读错数据库目录。
func anchorCLICWD() error {
	p := cliConfigPath()
	abs, err := filepath.Abs(p)
	if err != nil {
		return err
	}
	cliCfgFile = abs
	return os.Chdir(filepath.Dir(abs))
}

// runCLIMenu 命令行管理菜单主循环（clupanel cp；兼容别名 clupanel menu）。
func runCLIMenu() {
	if err := anchorCLICWD(); err != nil {
		fmt.Println("定位配置目录失败:", err)
	}
	for {
		fmt.Println(`
===============================================
 云枢面板命令行
===============================================
 (1) 启动面板服务          (6) 修改面板端口
 (2) 停止面板服务          (7) 修改安全入口
 (3) 重启面板服务          (8) 重置管理员密码
 (4) 查看面板运行状态      (9) 查看面板运行日志
 (5) 查看面板信息          (10) 命令行升级面板
 (0) 退出
===============================================`)
		fmt.Print("请输入命令编号: ")
		line, err := cliStdin.ReadString('\n')
		if err != nil {
			fmt.Println()
			return
		}
		switch strings.TrimSpace(line) {
		case "1":
			cliSystemctl("start")
		case "2":
			cliSystemctl("stop")
		case "3":
			cliSystemctl("restart")
		case "4":
			cliSystemctl("status")
		case "5":
			cliShowInfo()
		case "6":
			cliChangePort()
		case "7":
			cliChangeEntrance()
		case "8":
			cliResetPassword()
		case "9":
			cliShowLogs()
		case "10":
			cliUpgrade()
		case "0", "q", "quit", "exit":
			return
		default:
			fmt.Println("无效编号，请重新输入")
		}
	}
}

// cliSystemctl 执行 systemctl 动作；无 systemd（容器/手动运行）时降级提示。
func cliSystemctl(action string) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		fmt.Println("未检测到 systemctl（非 systemd 环境），请手动管理面板进程")
		return
	}
	out, err := exec.Command("systemctl", action, cliService).CombinedOutput()
	if len(strings.TrimSpace(string(out))) > 0 {
		fmt.Println(string(out))
	}
	if err != nil {
		fmt.Printf("systemctl %s %s 失败: %v（详情: journalctl -u %s -n 50）\n", action, cliService, err, cliService)
		return
	}
	fmt.Printf("已执行: systemctl %s %s\n", action, cliService)
}

// cliShowInfo 打印面板版本、监听地址、安全入口与完整访问 URL。
func cliShowInfo() {
	cfg, err := config.Load(cliConfigPath())
	if err != nil {
		fmt.Println("读取配置失败:", err)
		return
	}
	scheme := "https"
	if !cfg.Server.TLS.Enabled {
		scheme = "http"
	}
	host := strings.TrimPrefix(cfg.Server.Listen, ":")
	fmt.Println("面板版本 :", core.Version)
	fmt.Println("监听地址 :", cfg.Server.Listen)
	fmt.Println("安全入口 :", "/s/"+cfg.Server.Entrance)
	fmt.Printf("访问地址 : %s://<服务器IP>:%s/s/%s\n", scheme, host, cfg.Server.Entrance)
	fmt.Println("配置文件 :", cfg.Path)
	fmt.Println("数据目录 :", cfg.DataDir)
	fmt.Println("日志目录 :", cfg.LogDir)
}

// cliChangePort 修改面板监听端口：写回 config.yaml 并尝试重启服务与放行防火墙。
func cliChangePort() {
	cfg, err := config.Load(cliConfigPath())
	if err != nil {
		fmt.Println("读取配置失败:", err)
		return
	}
	fmt.Print("请输入新的面板端口 (1-65535): ")
	line, _ := cliStdin.ReadString('\n')
	port, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || port < 1 || port > 65535 {
		fmt.Println("端口无效，已取消")
		return
	}
	cfg.Server.Listen = fmt.Sprintf(":%d", port)
	if err := cfg.Save(cfg.Path); err != nil {
		fmt.Println("保存配置失败:", err)
		return
	}
	fmt.Println("端口已写入", cfg.Path)
	cliRestartAfterChange(port)
}

// cliChangeEntrance 修改安全入口：4-32 位字母/数字。
func cliChangeEntrance() {
	cfg, err := config.Load(cliConfigPath())
	if err != nil {
		fmt.Println("读取配置失败:", err)
		return
	}
	fmt.Print("请输入新的安全入口（4-32 位字母或数字）: ")
	line, _ := cliStdin.ReadString('\n')
	entrance := strings.TrimSpace(line)
	if !regexp.MustCompile(`^[a-zA-Z0-9]{4,32}$`).MatchString(entrance) {
		fmt.Println("入口格式无效，已取消")
		return
	}
	cfg.Server.Entrance = entrance
	if err := cfg.Save(cfg.Path); err != nil {
		fmt.Println("保存配置失败:", err)
		return
	}
	fmt.Println("安全入口已写入", cfg.Path)
	cliRestartAfterChange(0)
}

// cliRestartAfterChange 配置变更后重启面板服务（systemd 可用且服务在运行时），
// 并对新端口做防火墙放行兜底（ufw / firewalld，失败不影响流程）。
func cliRestartAfterChange(port int) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		fmt.Println("未检测到 systemctl，请手动重启面板进程使配置生效")
		return
	}
	if exec.Command("systemctl", "is-active", "--quiet", cliService).Run() != nil {
		fmt.Println("面板服务未在运行，配置将在下次启动时生效（clupanel cp → 1 启动）")
		return
	}
	fmt.Println("正在重启面板服务...")
	if err := exec.Command("systemctl", "restart", cliService).Run(); err != nil {
		fmt.Printf("重启失败: %v（详情: journalctl -u %s -n 50）\n", err, cliService)
		return
	}
	fmt.Println("面板已重启，新配置生效")
	if port > 0 {
		cliAllowPort(port)
	}
}

// cliAllowPort 防火墙放行端口（仅 ufw / firewalld，均未启用时跳过）。
func cliAllowPort(port int) {
	if _, err := exec.LookPath("ufw"); err == nil {
		if out, err := exec.Command("ufw", "status").CombinedOutput(); err == nil && strings.Contains(string(out), "Status: active") {
			if err := exec.Command("ufw", "allow", fmt.Sprintf("%d/tcp", port)).Run(); err == nil {
				fmt.Printf("ufw 已放行 %d/tcp\n", port)
			}
			return
		}
	}
	if _, err := exec.LookPath("firewall-cmd"); err == nil {
		if out, err := exec.Command("firewall-cmd", "--state").CombinedOutput(); err == nil && strings.Contains(string(out), "running") {
			_ = exec.Command("firewall-cmd", "--permanent", "--add-port", fmt.Sprintf("%d/tcp", port)).Run()
			if err := exec.Command("firewall-cmd", "--reload").Run(); err == nil {
				fmt.Printf("firewalld 已放行 %d/tcp\n", port)
			}
		}
	}
}

// cliResetPassword 重置第一个管理员账号的密码（bcrypt 回写 panel.db），
// 并按「改密后初始凭据文件自动删除」的约定清理 initial_admin.txt。
func cliResetPassword() {
	cfg, err := config.Load(cliConfigPath())
	if err != nil {
		fmt.Println("读取配置失败:", err)
		return
	}
	fmt.Print("请输入新的管理员密码（至少 6 位）: ")
	pass1, _ := cliReadPassword()
	fmt.Println()
	if len(strings.TrimSpace(pass1)) < 6 {
		fmt.Println("密码过短（至少 6 位），已取消")
		return
	}
	fmt.Print("请再次输入确认: ")
	pass2, _ := cliReadPassword()
	fmt.Println()
	if pass1 != pass2 {
		fmt.Println("两次输入不一致，已取消")
		return
	}
	db, err := core.OpenDB(cfg.DataDir)
	if err != nil {
		fmt.Println("打开数据库失败:", err)
		return
	}
	sqlDB, err := db.DB()
	if err == nil {
		defer sqlDB.Close()
	}
	var u core.User
	if err := db.Where("role = ?", "admin").Order("id").First(&u).Error; err != nil {
		fmt.Println("未找到管理员账号:", err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass1), bcrypt.DefaultCost)
	if err != nil {
		fmt.Println("密码哈希失败:", err)
		return
	}
	if err := db.Model(&core.User{}).Where("id = ?", u.ID).Update("password", string(hash)).Error; err != nil {
		fmt.Println("写入密码失败:", err)
		return
	}
	core.RemoveInitialAdminFile(cfg.DataDir)
	fmt.Printf("管理员 %s 的密码已重置，请用新密码重新登录\n", u.Username)
}

// cliReadPassword 读取一行密码：Linux 下临时关闭终端回显（best-effort，
// 失败则明文回显读取，功能不受影响）。
func cliReadPassword() (string, error) {
	echoOff := false
	if runtime.GOOS == "linux" {
		cmd := exec.Command("stty", "-echo")
		cmd.Stdin = os.Stdin
		if err := cmd.Run(); err == nil {
			echoOff = true
		}
	}
	defer func() {
		if echoOff {
			cmd := exec.Command("stty", "echo")
			cmd.Stdin = os.Stdin
			_ = cmd.Run()
		}
	}()
	line, err := cliStdin.ReadString('\n')
	return strings.TrimRight(line, "\r\n"), err
}

// cliShowLogs 查看面板运行日志：优先 journald，失败时回退日志目录最新的日志文件尾部。
func cliShowLogs() {
	if _, err := exec.LookPath("journalctl"); err == nil {
		out, err := exec.Command("journalctl", "-u", cliService, "--no-pager", "-n", "200").CombinedOutput()
		if err == nil && len(strings.TrimSpace(string(out))) > 0 {
			fmt.Println(string(out))
			return
		}
	}
	cfg, cfgErr := config.Load(cliConfigPath())
	if cfgErr != nil {
		fmt.Println("读取配置失败:", cfgErr)
		return
	}
	entries, err := os.ReadDir(cfg.LogDir)
	if err != nil {
		fmt.Println("journalctl 与日志目录均不可用:", err)
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() > entries[j].Name() })
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		data, err := os.ReadFile(cfg.LogDir + string(os.PathSeparator) + e.Name())
		if err != nil {
			continue
		}
		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		if n := 100; len(lines) > n {
			lines = lines[len(lines)-n:]
		}
		fmt.Println("== " + e.Name() + " 最后 100 行 ==")
		fmt.Println(strings.Join(lines, "\n"))
		return
	}
	fmt.Println("日志目录中未找到 .log 文件")
}

// cliUpgrade 命令行升级：复用官方安装脚本 --upgrade 模式（自动备份旧二进制、
// 校验 SHA256，配置与数据不变），升级完成由脚本自动重启服务。
func cliUpgrade() {
	fmt.Printf("将从 %s 拉取安装脚本执行 --upgrade（自动备份旧版本，配置与数据不变）\n", upgradeScriptURL)
	fmt.Print("确认升级? (y/N): ")
	line, _ := cliStdin.ReadString('\n')
	if v := strings.ToLower(strings.TrimSpace(line)); v != "y" && v != "yes" {
		fmt.Println("已取消")
		return
	}
	cmd := exec.Command("bash", "-c",
		fmt.Sprintf("curl -fsSL %s | bash -s -- --upgrade", upgradeScriptURL))
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	if err := cmd.Run(); err != nil {
		fmt.Printf("升级失败: %v（可检查网络后重试，或在面板「系统设置 → 面板版本」在线升级）\n", err)
		return
	}
	fmt.Println("升级流程已结束（结果见上方输出；服务由脚本自动重启）")
}
