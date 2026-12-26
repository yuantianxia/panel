package dbmgr

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/aptrepo"
	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/execx"
)

// installMariaDB 一键安装 MariaDB（备选；默认走 installMySQL）。
func (m *Module) installMariaDB(c *gin.Context) {
	var out string
	var code int
	var err error
	if _, _, e := execx.Run("db", 5*time.Second, "apt-get", "--version"); e == nil {
		aptBase := aptrepo.Options{DebianMirror: aptrepo.DefaultDebianMirror, UbuntuMirror: aptrepo.DefaultUbuntuMirror}
		script := "( " + aptBase.InstallShell([]string{"mariadb-server"}, false) + " ) && systemctl enable --now mariadb"
		out, code, err = execx.Run("db", 600*time.Second, "sh", "-c", script)
	} else if _, _, e := execx.Run("db", 5*time.Second, "dnf", "--version"); e == nil {
		out, code, err = execx.Run("db", 600*time.Second, "sh", "-c",
			"dnf install -y mariadb-server && systemctl enable --now mariadb")
	} else if _, _, e := execx.Run("db", 5*time.Second, "yum", "--version"); e == nil {
		out, code, err = execx.Run("db", 600*time.Second, "sh", "-c",
			"yum install -y mariadb-server && systemctl enable --now mariadb")
	} else {
		core.Err(c, 400, "未识别的包管理器（仅支持 apt/dnf/yum）")
		return
	}
	if err != nil {
		core.Err(c, 500, fmt.Sprintf("安装失败(exit %d): %s", code, out))
		return
	}
	m.waitForPort(getMysql(m.db).Port)
	msg := m.ConfigureMysqlRoot()
	m.applyMySQLLightweight("mariadb")
	slog.Info("MariaDB 安装完成")
	core.OK(c, gin.H{"ok": true, "message": "MariaDB 已安装并启动。" + msg})
}

// installMySQL 一键安装 MySQL：
//   - Ubuntu：apt 官方源直接安装 mysql-server；
//   - Debian：apt 无 mysql 包，添加 MySQL 官方 APT 仓库后安装（失败时提示改用 MariaDB 备选）。
//   - RHEL：dnf/yum 官方 mysql-server 包。
func (m *Module) installMySQL(c *gin.Context) {
	var out string
	var code int
	var err error
	if _, _, e := execx.Run("db", 5*time.Second, "apt-get", "--version"); e == nil {
		isDebian := false
		if b, e2 := os.ReadFile("/etc/os-release"); e2 == nil && strings.Contains(string(b), "ID=debian") {
			isDebian = true
		}
		if isDebian {
			// DATA-02：默认安装只面向确认无冲突实例的新环境——检测到已有
			// MariaDB/MySQL 服务或非空数据目录时拒绝隐式转换，防止静默删库。
			aptBase := aptrepo.Options{DebianMirror: aptrepo.DefaultDebianMirror, UbuntuMirror: aptrepo.DefaultUbuntuMirror}
			keyShell := aptrepo.KeyDownloadShell("/usr/share/keyrings/mysql.gpg",
				"BCA43417C3B485DD128EC6D4B7B3B788A8D3785C", "https://repo.mysql.com/RPM-GPG-KEY-mysql-2025")
			mysqlList := "/etc/apt/sources.list.d/mysql.list"
			var repoSteps []string
			repoSteps = append(repoSteps, "cn=$(. /etc/os-release && echo $VERSION_CODENAME); ok=0")
			for _, base := range []string{"https://mirrors.tuna.tsinghua.edu.cn/mysql/apt/debian", "https://repo.mysql.com/apt/debian"} {
				line := `deb [signed-by=/usr/share/keyrings/mysql.gpg] ` + base + ` $cn mysql-8.4-lts`
				vo := aptrepo.Options{ExtraLists: []string{mysqlList}, SkipBaseOS: true}
				repoSteps = append(repoSteps,
					`if [ $ok -eq 0 ]; then echo "`+line+`" > `+mysqlList+` && ( `+vo.UpdateShell()+` ) && ok=1; fi`)
			}
			repoSteps = append(repoSteps, `if [ $ok -ne 1 ]; then rm -f `+mysqlList+`; echo "MySQL 官方仓库/镜像更新失败" >&2; exit 1; fi`)
			instOpt := aptBase
			instOpt.ExtraLists = []string{mysqlList}
			instOpt.PinRelease = "o=MySQL"
			steps := []string{
				aptBase.InstallShell([]string{"gnupg", "ca-certificates", "curl", "lsb-release"}, false),
				keyShell,
				strings.Join(repoSteps, "\n"),
				instOpt.InstallShell([]string{"mysql-community-server", "mysql-community-client"}, false),
			}
			wrapped := make([]string, 0, len(steps))
			for _, st := range steps {
				wrapped = append(wrapped, "( "+st+" )")
			}
			script := `set -e; ` +
				`if dpkg -l 2>/dev/null | grep -qE 'ii +(mariadb-server|mysql-server|mysql-community-server)'; then echo ALREADY_INSTALLED; exit 3; fi; ` +
				`if [ -d /var/lib/mysql ] && [ -n "$(ls -A /var/lib/mysql 2>/dev/null)" ]; then echo DATA_DIR_NOT_EMPTY; exit 3; fi; ` +
				`systemctl stop mariadb mysql 2>/dev/null || true; ` +
				`rm -rf /var/lib/mysql; ` + "\n" +
				strings.Join(wrapped, "\n") + "\nsystemctl enable --now mysql"
			out, code, err = execx.Run("db", 900*time.Second, "sh", "-c", script)
		} else {
			aptBase := aptrepo.Options{DebianMirror: aptrepo.DefaultDebianMirror, UbuntuMirror: aptrepo.DefaultUbuntuMirror}
			script := "( " + aptBase.InstallShell([]string{"mysql-server"}, false) + " ) && systemctl enable --now mysql"
			out, code, err = execx.Run("db", 900*time.Second, "sh", "-c", script)
		}
	} else if _, _, e := execx.Run("db", 5*time.Second, "dnf", "--version"); e == nil {
		out, code, err = execx.Run("db", 900*time.Second, "sh", "-c", "dnf install -y mysql-server && systemctl enable --now mysqld")
	} else if _, _, e := execx.Run("db", 5*time.Second, "yum", "--version"); e == nil {
		out, code, err = execx.Run("db", 900*time.Second, "sh", "-c", "yum install -y mysql-server && systemctl enable --now mysqld")
	} else {
		core.Err(c, 400, "未识别的包管理器（仅支持 apt/dnf/yum）")
		return
	}
	if err != nil || code != 0 {
		if strings.Contains(out, "ALREADY_INSTALLED") {
			// 本机已有 MySQL/MariaDB 软件包但连接失败（常见于服务未启动、假死或防火墙 DROP）：
			// 不重复安装也不清空数据，改为拉起已有服务并校验 root 认证。
			startOut, startCode, startErr := execx.Run("db", 120*time.Second, "sh", "-c",
				"systemctl enable --now mysql 2>/dev/null || systemctl enable --now mariadb 2>/dev/null || systemctl enable --now mysqld 2>/dev/null")
			m.waitForPort(getMysql(m.db).Port)
			msg := m.ConfigureMysqlRoot()
			if startErr == nil && startCode == 0 {
				core.OK(c, gin.H{"ok": true, "message": "检测到本机已安装 MySQL/MariaDB，已启动服务并完成认证检查。" + msg})
			} else {
				core.OK(c, gin.H{"ok": true, "message": "本机已安装 MySQL/MariaDB，自动拉起服务未成功（" + tailMsg(startOut) + "），请使用「重启服务」或检查系统防火墙/日志。" + msg})
			}
			return
		}
		if strings.Contains(out, "DATA_DIR_NOT_EMPTY") {
			core.Err(c, 409, "检测到本机已有 MySQL/MariaDB 实例或非空数据目录：为保护既有数据，默认安装不会卸载或清空。"+
				"请先备份并迁移数据，或手动卸载后再安装（engine 转换请走独立迁移流程）。")
			return
		}
		core.Err(c, 500, fmt.Sprintf("MySQL 安装失败(exit %d): %s。Debian 可改用「安装 MariaDB」备选，或检查外网可达性。", code, tailMsg(out)))
		return
	}
	m.waitForPort(getMysql(m.db).Port)
	msg := m.ConfigureMysqlRoot()
	m.applyMySQLLightweight("mysql")
	slog.Info("MySQL 安装完成")
	core.OK(c, gin.H{"ok": true, "message": "MySQL 已安装并启动。" + msg})
}

// installPostgres 一键安装 PostgreSQL（Debian/Ubuntu 用发行版默认包，RHEL 用 AppStream 模块）。
func (m *Module) installPostgres(c *gin.Context) {
	var out string
	var code int
	var err error
	if _, _, e := execx.Run("db", 5*time.Second, "apt-get", "--version"); e == nil {
		aptBase := aptrepo.Options{DebianMirror: aptrepo.DefaultDebianMirror, UbuntuMirror: aptrepo.DefaultUbuntuMirror}
		script := "( " + aptBase.InstallShell([]string{"postgresql", "postgresql-contrib"}, false) + " ) && systemctl enable --now postgresql"
		out, code, err = execx.Run("db", 900*time.Second, "sh", "-c", script)
	} else if _, _, e := execx.Run("db", 5*time.Second, "dnf", "--version"); e == nil {
		out, code, err = execx.Run("db", 900*time.Second, "sh", "-c",
			"dnf install -y postgresql-server postgresql-contrib && (postgresql-setup --initdb || true) && systemctl enable --now postgresql")
	} else if _, _, e := execx.Run("db", 5*time.Second, "yum", "--version"); e == nil {
		out, code, err = execx.Run("db", 900*time.Second, "sh", "-c",
			"yum install -y postgresql-server postgresql-contrib && (postgresql-setup initdb || true) && systemctl enable --now postgresql")
	} else {
		core.Err(c, 400, "未识别的包管理器（仅支持 apt/dnf/yum）")
		return
	}
	if err != nil || code != 0 {
		core.Err(c, 500, fmt.Sprintf("PostgreSQL 安装失败(exit %d): %s", code, tailMsg(out)))
		return
	}
	m.waitForPort(getPg(m.db).Port)
	msg := m.ConfigurePgRoot()
	slog.Info("PostgreSQL 安装完成")
	core.OK(c, gin.H{"ok": true, "message": "PostgreSQL 已安装并启动。" + msg})
}

// ConfigurePgRoot 经本机 unix socket 免密通道（postgres 系统用户）为 postgres 设置随机密码，
// 并保存到面板连接配置；已有可用 TCP 凭据时不重置。
func (m *Module) ConfigurePgRoot() string {
	if cfg := getPg(m.db); cfg.Password != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		conn, err := pgConn(ctx, cfg)
		if err == nil {
			err = conn.Ping(ctx)
			_ = conn.Close(ctx)
		}
		cancel()
		if err == nil {
			return "postgres 认证已可用（现有连接配置有效，未重置密码）"
		}
	}
	pw := randHex(8) + "Pg" + randHex(8)
	sqlCmd := fmt.Sprintf("ALTER USER postgres WITH PASSWORD '%s';", sqlStr(pw))
	out, code, err := execx.Run("db", 20*time.Second, "su", "-s", "/bin/sh", "postgres", "-c", "psql -X -v ON_ERROR_STOP=1 -c "+shQuote(sqlCmd))
	if err != nil {
		return fmt.Sprintf("（postgres 密码自动配置失败 exit %d: %s，请手动设置后保存连接配置）", code, tailMsg(out))
	}
	cfg := PgCfg{Host: "127.0.0.1", Port: getPg(m.db).Port, User: "postgres", Password: pw, SSLMode: "disable"}
	data, _ := json.Marshal(cfg)
	_ = core.SetSetting(m.db, core.KPgCfg, string(data))
	return "postgres 密码已自动配置并保存到面板连接配置。"
}

// ConfigureMysqlRoot 修复 Error 1698/1045：root@localhost 默认 unix_socket 免密认证，
// TCP(127.0.0.1) 带密码登录必被拒。经 unix socket 为 root@localhost 设密码，
// 并创建 root@127.0.0.1（TCP 专用同密码），验证 TCP 登录后写入面板连接配置。
func (m *Module) ConfigureMysqlRoot() string {
	if cfg := getMysql(m.db); cfg.Password != "" {
		if d, err := mysqlDB(cfg); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			pingErr := d.PingContext(ctx)
			cancel()
			if pingErr == nil {
				d.Close()
				return "root 认证已可用（现有连接配置有效，未重置密码）"
			}
			d.Close()
		}
	}
	pw := randHex(8) + "Mx" + randHex(8)
	ver, _, _ := execx.Run("db", 15*time.Second, "sh", "-c", "mysql --version 2>/dev/null || mariadb --version 2>/dev/null")
	var sql string
	if strings.Contains(ver, "MariaDB") {
		sql = fmt.Sprintf(`ALTER USER 'root'@'localhost' IDENTIFIED VIA mysql_native_password USING PASSWORD('%s') OR unix_socket; `+
			`CREATE USER IF NOT EXISTS 'root'@'127.0.0.1' IDENTIFIED BY '%s'; `+
			`GRANT ALL PRIVILEGES ON *.* TO 'root'@'127.0.0.1' WITH GRANT OPTION; FLUSH PRIVILEGES;`, pw, pw)
	} else {
		sql = fmt.Sprintf(`ALTER USER 'root'@'localhost' IDENTIFIED BY '%s'; `+
			`CREATE USER IF NOT EXISTS 'root'@'127.0.0.1' IDENTIFIED BY '%s'; `+
			`GRANT ALL PRIVILEGES ON *.* TO 'root'@'127.0.0.1' WITH GRANT OPTION; FLUSH PRIVILEGES;`, pw, pw)
	}
	if _, code, err := execx.RunStdin("db", 30*time.Second, sql, "sh", "-c", "mysql -uroot"); err != nil {
		return "（root 密码自动配置失败 exit " + strconv.Itoa(code) + "，请手动执行 mysql_secure_installation）"
	}
	if _, _, err := execx.Run("db", 15*time.Second, "sh", "-c", "mysql -h127.0.0.1 -uroot -p'"+pw+"' -e 'SELECT 1' >/dev/null 2>&1"); err != nil {
		return "（root 密码已设置但 TCP 验证未通过，请检查 bind-address）"
	}
	cfg := MysqlCfg{Host: "127.0.0.1", Port: getMysql(m.db).Port, User: "root", Password: pw}
	data, _ := json.Marshal(cfg)
	_ = core.SetSetting(m.db, core.KMysqlCfg, string(data))
	return "root 认证已修复（Error 1698/1045）：root@localhost 保留 socket 免密、root@127.0.0.1 走 TCP 密码登录，连接配置已保存到面板。"
}

func isLocalHost(host string) bool {
	switch strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]")) {
	case "", "127.0.0.1", "localhost", "::1", "0.0.0.0":
		return true
	}
	return false
}

// localEngineStatus 探测本机数据库软件包是否已安装及 systemd 服务状态（最多 4s 超时）。
func localEngineStatus(engine string) (bool, string) {
	if runtime.GOOS != "linux" {
		return false, ""
	}
	script := `i=0; (command -v mysqld >/dev/null 2>&1 || command -v mariadbd >/dev/null 2>&1 || command -v mysql >/dev/null 2>&1 || rpm -q mysql-server mysql-community-server mariadb-server >/dev/null 2>&1 || dpkg -l 2>/dev/null | grep -qE '^ii +(mysql-server|mysql-community-server|mariadb-server)')) && i=1; echo "installed=$i"; st=inactive; for u in mysql mariadb mysqld; do s=$(systemctl is-active "$u" 2>/dev/null); if [ "$s" = active ]; then st=active; break; elif [ "$s" = failed ]; then st=failed; fi; done; echo "state=$st"`
	if engine == "pg" {
		script = `i=0; (command -v postgres >/dev/null 2>&1 || ls /usr/lib/postgresql/*/bin/postgres >/dev/null 2>&1 || rpm -q postgresql-server >/dev/null 2>&1 || dpkg -l 2>/dev/null | grep -qE '^ii +postgresql(-[0-9]+)? ')) && i=1; echo "installed=$i"; st=$(systemctl is-active postgresql 2>/dev/null || true); [ "$st" = active ] || st="inactive"; echo "state=$st"`
	}
	out, _, _ := execx.Run("db", 4*time.Second, "sh", "-c", script)
	installed := strings.Contains(out, "installed=1")
	state := ""
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "state=") {
			state = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "state="))
		}
	}
	return installed, state
}

// serviceControl 启动或重启本机数据库 systemd 服务（用于已安装但端口超时/未监听时自救）。
func (m *Module) serviceControl(c *gin.Context) {
	var req struct {
		Engine string `binding:"required,oneof=mysql mariadb postgresql"`
		Action string `binding:"required,oneof=start restart"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if runtime.GOOS != "linux" {
		core.Err(c, 400, "仅 Linux 系统支持 systemd 服务管理")
		return
	}
	units := "mysql mariadb mysqld"
	if req.Engine == "postgresql" {
		units = "postgresql"
	}
	script := `action=` + req.Action + `; for u in ` + units + `; do
  if systemctl cat "$u.service" >/dev/null 2>&1; then
    systemctl "$action" "$u" && exit 0
    exit 1
  fi
done
` + map[bool]string{false: `echo "未找到数据库 systemd 服务单元（服务可能未安装）" >&2; exit 1`, true: `u=$(systemctl list-unit-files 'postgresql@*.service' --no-legend 2>/dev/null | awk 'NR==1{print $1}'); if [ -n "$u" ]; then systemctl "$action" "$u" && exit 0; exit 1; fi; echo "未找到 PostgreSQL systemd 服务单元（服务可能未安装）" >&2; exit 1`}[req.Engine == "postgresql"]

	out, code, err := execx.Run("db", 120*time.Second, "sh", "-c", script)
	if err != nil || code != 0 {
		core.Err(c, 500, "操作服务失败（exit "+strconv.Itoa(code)+"）: "+tailMsg(out))
		return
	}
	if req.Engine == "postgresql" {
		m.waitForPort(getPg(m.db).Port)
	} else {
		m.waitForPort(getMysql(m.db).Port)
	}
	label := map[string]string{"mysql": "MySQL", "mariadb": "MariaDB", "postgresql": "PostgreSQL"}[req.Engine]
	verb := map[string]string{"start": "已启动", "restart": "已重启"}[req.Action]
	core.OK(c, gin.H{"ok": true, "message": label + " 服务" + verb})
}

func (m *Module) waitForPort(port int) {
	for i := 0; i < 15; i++ {
		if probeTCP(fmt.Sprintf("127.0.0.1:%d", port)) {
			return
		}
		time.Sleep(1 * time.Second)
	}
}

func (m *Module) uninstall(c *gin.Context) {
	var req struct {
		Engine     string `binding:"required,oneof=mysql mariadb postgresql"`
		RemoveData bool   `json:"remove_data"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	var script string
	var rmData string
	switch req.Engine {
	case "mysql", "mariadb":
		if _, _, e := execx.Run("db", 5*time.Second, "apt-get", "--version"); e == nil {
			script = "systemctl stop mysql mariadb 2>/dev/null; DEBIAN_FRONTEND=noninteractive apt-get purge -y 'mysql-*' 'mariadb-*' 'default-mysql-*' 2>/dev/null; apt-get autoremove -y -qq"
		} else {
			script = "systemctl stop mysqld mariadb 2>/dev/null; (dnf remove -y mysql-server mariadb-server || yum remove -y mysql-server mariadb-server) 2>/dev/null"
		}
		rmData = "rm -rf /var/lib/mysql /etc/mysql /etc/my.cnf.d /var/log/mysql"
	case "postgresql":
		if _, _, e := execx.Run("db", 5*time.Second, "apt-get", "--version"); e == nil {
			script = "systemctl stop postgresql 2>/dev/null; DEBIAN_FRONTEND=noninteractive apt-get purge -y 'postgresql-*' 2>/dev/null; apt-get autoremove -y -qq"
		} else {
			script = "systemctl stop postgresql 2>/dev/null; (dnf remove -y postgresql-server || yum remove -y postgresql-server) 2>/dev/null"
		}
		rmData = "rm -rf /var/lib/postgresql /etc/postgresql /var/lib/pgsql"
	}
	out, code, err := execx.Run("db", 600*time.Second, "sh", "-c", script)
	if err != nil {
		core.Err(c, 500, fmt.Sprintf("卸载失败(exit %d): %s", code, tailMsg(out)))
		return
	}
	if req.RemoveData {
		if _, code, err := execx.Run("db", 60*time.Second, "sh", "-c", rmData); err != nil {
			core.Err(c, 500, fmt.Sprintf("数据目录删除失败(exit %d)", code))
			return
		}
	}
	if req.Engine == "postgresql" {
		_ = core.SetSetting(m.db, core.KPgCfg, "")
	} else {
		_ = core.SetSetting(m.db, core.KMysqlCfg, "")
	}
	slog.Info("数据库服务已卸载", "engine", req.Engine, "remove_data", req.RemoveData)
	core.OK(c, gin.H{"ok": true, "message": "卸载完成" + map[bool]string{true: "（数据目录已删除）", false: "（数据目录保留在原位置）"}[req.RemoveData]})
}

func (m *Module) mysqlRepair(c *gin.Context) {
	cfg := getMysql(m.db)
	if !probeTCP(hostPort(cfg.Host, cfg.Port)) {
		core.Err(c, 400, "无法连接 MySQL/MariaDB 端口（未监听或连接超时），请先在终端检查数据库服务状态后再修复认证")
		return
	}
	msg := m.ConfigureMysqlRoot()
	if strings.Contains(msg, "失败") || strings.Contains(msg, "未通过") {
		core.Err(c, 500, msg)
		return
	}
	slog.Info("MySQL root 认证修复完成", "msg", msg)
	core.OK(c, gin.H{"ok": true, "message": msg})
}

func (m *Module) applyMySQLLightweight(kind string) {
	total := memTotalBytes()
	if total <= 0 || total > 4<<30 {
		return
	}
	bufferPool, maxConn := "32M", "30"
	if total > 2<<30 {
		bufferPool, maxConn = "128M", "80"
	}
	var dir, unit string
	if kind == "mariadb" {
		unit = "mariadb"
		if _, e := os.Stat("/etc/mysql/mariadb.conf.d"); e == nil {
			dir = "/etc/mysql/mariadb.conf.d"
		} else {
			dir = "/etc/my.cnf.d"
		}
	} else {
		if _, e := os.Stat("/etc/mysql/mysql.conf.d"); e == nil {
			dir, unit = "/etc/mysql/mysql.conf.d", "mysql"
		} else if _, e2 := os.Stat("/etc/my.cnf.d"); e2 == nil {
			dir, unit = "/etc/my.cnf.d", "mysqld"
		} else {
			return
		}
	}
	conf := fmt.Sprintf("# 云枢面板小内存机轻量化（自动写入；删除本文件并重启 %s 即恢复发行版默认）\n[mysqld]\ninnodb_buffer_pool_size = %s\nmax_connections = %s\ninnodb_log_buffer_size = 8M\ntable_open_cache = 200\nthread_cache_size = 8\n", unit, bufferPool, maxConn)
	if total <= 2<<30 {
		conf += "performance_schema = OFF\n"
	}
	path := filepath.Join(dir, "zz-clupanel-light.cnf")
	if e := os.WriteFile(path, []byte(conf), 0644); e != nil {
		slog.Warn("MySQL 轻量化配置写入失败（不影响使用）", "err", e)
		return
	}
	if _, _, e := execx.Run("db", 90*time.Second, "systemctl", "restart", unit); e != nil {
		_ = os.Remove(path)
		_, _, _ = execx.Run("db", 90*time.Second, "systemctl", "restart", unit)
		slog.Warn("MySQL 轻量化重启失败，已回滚删除配置", "err", e)
		return
	}
	slog.Info("MySQL 轻量化配置已生效", "path", path, "buffer_pool", bufferPool)
}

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
