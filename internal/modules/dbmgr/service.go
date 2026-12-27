package dbmgr

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/aptrepo"
	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/execx"
	"cnb.cool/hanyuxin/panel/internal/region"
)

// mysqlServerPkgRE 精确匹配已安装的 MySQL/MariaDB 服务端主包，
// 必须带结尾空白，避免把 mariadb-server-core / mysql-community-server-core 误判成主包。
const mysqlServerPkgRE = `^ii[[:space:]]+(mariadb-server|mysql-server|mysql-community-server)(:[a-z0-9]+)?[[:space:]]`

const localMysqlEngineScript = `i=0; if command -v mysqld >/dev/null 2>&1 || command -v mariadbd >/dev/null 2>&1 || rpm -q mysql-server mysql-community-server mariadb-server >/dev/null 2>&1 || dpkg -l 2>/dev/null | grep -qE '` + mysqlServerPkgRE + `'; then i=1; fi; echo "installed=$i"; st=inactive; for u in mysql mariadb mysqld; do s=$(systemctl is-active "$u" 2>/dev/null); if [ "$s" = active ]; then st=active; break; elif [ "$s" = failed ]; then st=failed; fi; done; echo "state=$st"`

const localPgEngineScript = `i=0; if command -v postgres >/dev/null 2>&1 || ls /usr/lib/postgresql/*/bin/postgres >/dev/null 2>&1 || rpm -q postgresql-server >/dev/null 2>&1 || dpkg -l 2>/dev/null | grep -qE '^ii[[:space:]]+postgresql(-[0-9]+)?(:[a-z0-9]+)?[[:space:]]'; then i=1; fi; echo "installed=$i"; st=$(systemctl is-active postgresql 2>/dev/null || true); [ "$st" = active ] || st="inactive"; echo "state=$st"`

func databaseAptOptions(regionCode string) aptrepo.Options {
	return aptrepo.BaseOptionsForRegion(regionCode)
}

func databaseInstallSource(r region.Result, pkgManager string) string {
	if pkgManager != "apt" {
		return "发行版配置的软件仓库"
	}
	if r.IsChina() {
		return "阿里云 Debian/Ubuntu 镜像站"
	}
	return "Debian/Ubuntu 官方源"
}

// loopbackRepairShell best-effort repairs lo directly inline (never depending on
// /usr/local/sbin/clupanel-fix-loopback, which may be missing, zero-byte or non-executable).
// IPv6 is optional on hosts booted with IPv6 disabled; loopback repair must never
// block a database package postinst or service start.
func loopbackRepairShell() string {
	return `( if command -v ip >/dev/null 2>&1; then
    ip link show dev lo >/dev/null 2>&1 || ip link add name lo type loopback >/dev/null 2>&1 || true
    ip link set dev lo up >/dev/null 2>&1 || true
    if ! ip -o -4 address show dev lo 2>/dev/null | awk '$3 == "inet" && $4 ~ /^127\.0\.0\.1\// { found=1 } END { exit !found }'; then
      ip -4 address add 127.0.0.1/8 dev lo >/dev/null 2>&1 || true
    fi
    if ! ip -o -6 address show dev lo 2>/dev/null | awk '$3 == "inet6" && $4 ~ /^::1\// { found=1 } END { exit !found }'; then
      sysctl -w net.ipv6.conf.lo.disable_ipv6=0 >/dev/null 2>&1 || true
      ip -6 address add ::1/128 dev lo >/dev/null 2>&1 || true
    fi
  fi ) || true`
}

// legacyLoopbackDropInsCleanupShell removes only the panel's own DB drop-ins
// (verified by marker). Older installers wrote Requires=clupanel-loopback.service
// plus an ExecStartPre into these drop-ins; a failed/empty helper then blocks
// mysql/mariadb/postgresql from ever starting.
func legacyLoopbackDropInsCleanupShell() string {
	return `clu_cleaned=0; for f in /etc/systemd/system/postgresql@.service.d/20-clupanel-loopback.conf /etc/systemd/system/mysql.service.d/20-clupanel-loopback.conf /etc/systemd/system/mariadb.service.d/20-clupanel-loopback.conf /etc/systemd/system/mysqld.service.d/20-clupanel-loopback.conf; do
  if [ -f "$f" ] && grep -q 'clupanel-loopback\.service' "$f" 2>/dev/null; then rm -f "$f"; clu_cleaned=1; fi
done
if [ "$clu_cleaned" = 1 ]; then systemctl daemon-reload >/dev/null 2>&1 || true; fi`
}

// dbPreInstallPrepShell runs before package installation so postinst-triggered
// service starts are not blocked by legacy drop-ins or missing loopback addresses.
func dbPreInstallPrepShell() string {
	return loopbackRepairShell() + "; " + legacyLoopbackDropInsCleanupShell()
}

// mysqlServiceStartShell starts an installed MySQL/MariaDB unit (resetting failed
// state first). On failure it appends the unit status and tail of mysqld's own
// error log so the API error shows the real cause rather than only socket errors.
func mysqlServiceStartShell() string {
	return `set +e; ` + dbPreInstallPrepShell() + `; found=0; failed=""; for u in mysql mariadb mysqld; do
  if systemctl cat "$u.service" >/dev/null 2>&1; then
    found=1
    systemctl reset-failed "$u.service" >/dev/null 2>&1 || true
    systemctl enable "$u.service" >/dev/null 2>&1 || true
    if systemctl restart "$u.service"; then exit 0; fi
    failed="$failed $u.service"
  fi
done
if [ "$found" -eq 0 ]; then echo "未找到可启动的数据库服务单元（mysql/mariadb/mysqld）" >&2; exit 1; fi
echo "数据库服务单元启动失败:$failed" >&2
systemctl status $failed --no-pager -l 2>&1 | tail -n 15
for log in /var/log/mysql/error.log /var/log/mysqld.log; do
  if [ -f "$log" ]; then echo "--- $log ---" >&2; tail -n 20 "$log" >&2; break; fi
done
exit 1`
}

// postgresStartShell starts each Debian/Ubuntu cluster explicitly. The
// postgresql.service unit is only a oneshot meta-unit on those systems, so
// enabling it alone can succeed while every actual cluster remains stopped.
func postgresStartShell(pkgManager string) string {
	if pkgManager != "apt" {
		return "systemctl enable --now postgresql"
	}
	return `if command -v pg_lsclusters >/dev/null 2>&1; then clusters=$(pg_lsclusters --no-header) || exit $?; [ -n "$clusters" ] || { echo "未找到 PostgreSQL 集群" >&2; exit 1; }; printf '%s' "$clusters" | awk '{print $1, $2}' | while read -r ver cluster; do systemctl enable --now "postgresql@${ver}-${cluster}" || exit 1; done; else systemctl enable --now postgresql; fi`
}

func mysqlRepoInstallBases(regionCode, osID string) []string {
	if osID != "ubuntu" {
		osID = "debian"
	}
	official := "https://repo.mysql.com/apt/" + osID
	if regionCode == region.China {
		return []string{"https://mirrors.tuna.tsinghua.edu.cn/mysql/apt/" + osID, official}
	}
	return []string{official}
}

func installFailMsg(action string, code int, err error, out string) string {
	reason := tailOf(out)
	if reason == "" && err != nil {
		reason = err.Error()
	} else if code == 0 && err != nil {
		reason = err.Error() + "；" + reason
	}
	return fmt.Sprintf("%s失败(exit %d): %s", action, code, reason)
}

// finishMysqlSetup 等待端口、配置/校验 root 认证并应用小内存调优。
// 任一步失败都返回 error，调用方必须返回 500，严禁把失败拼进 message 报成功。
func (m *Module) finishMysqlSetup(label, kind string) (string, error) {
	m.waitForPort(getMysql(m.db).Port)
	msg, err := m.ConfigureMysqlRoot()
	if err != nil {
		return "", err
	}
	m.applyMySQLLightweight(kind)
	return label + " 已安装并启动。" + msg, nil
}

// installMariaDB 一键安装 MariaDB（备选；默认走 installMySQL）。
func (m *Module) installMariaDB(c *gin.Context) {
	regionInfo := region.Detect()
	var out string
	var code int
	var err error
	if _, _, e := execx.Run("db", 5*time.Second, "apt-get", "--version"); e == nil {
		aptBase := databaseAptOptions(regionInfo.Code)
		script := dbPreInstallPrepShell() + " && ( " + aptBase.InstallShell([]string{"mariadb-server"}, false) + " ) && " + mysqlServiceStartShell()
		out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c", script)
	} else if _, _, e := execx.Run("db", 5*time.Second, "dnf", "--version"); e == nil {
		out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c",
			dbPreInstallPrepShell()+" && dnf install -y mariadb-server && "+mysqlServiceStartShell())
	} else if _, _, e := execx.Run("db", 5*time.Second, "yum", "--version"); e == nil {
		out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c",
			dbPreInstallPrepShell()+" && yum install -y mariadb-server && "+mysqlServiceStartShell())
	} else {
		core.Err(c, 400, "未识别的包管理器（仅支持 apt/dnf/yum）")
		return
	}
	if err != nil || code != 0 {
		core.Err(c, 500, installFailMsg("MariaDB 安装/启动", code, err, out))
		return
	}
	msg, err := m.finishMysqlSetup("MariaDB", "mariadb")
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	slog.Info("MariaDB 安装完成")
	core.OK(c, gin.H{"ok": true, "message": msg, "region": regionInfo, "source": databaseInstallSource(regionInfo, detectDBPkgManager())})
}

// installMySQL 一键安装 MySQL：
//   - Ubuntu：apt 官方源直接安装 mysql-server；
//   - Debian：apt 无 mysql 包，添加 MySQL 官方 APT 仓库后安装（失败时提示改用 MariaDB 备选）。
//   - RHEL：dnf/yum 官方 mysql-server 包。
func (m *Module) installMySQL(c *gin.Context) {
	regionInfo := region.Detect()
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
			aptBase := databaseAptOptions(regionInfo.Code)
			keyShell := aptrepo.KeyDownloadShell("/usr/share/keyrings/mysql.gpg",
				"BCA43417C3B485DD128EC6D4B7B3B788A8D3785C", "https://repo.mysql.com/RPM-GPG-KEY-mysql-2025")
			mysqlList := "/etc/apt/sources.list.d/mysql.list"
			var repoSteps []string
			repoSteps = append(repoSteps, "cn=$(. /etc/os-release && echo $VERSION_CODENAME); ok=0")
			for _, base := range mysqlRepoInstallBases(regionInfo.Code, "debian") {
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
			script := `set -e; ` + dbPreInstallPrepShell() + `; ` +
				`if dpkg -l 2>/dev/null | grep -qE '` + mysqlServerPkgRE + `'; then echo ALREADY_INSTALLED; exit 3; fi; ` +
				`if [ -d /var/lib/mysql ] && [ -n "$(ls -A /var/lib/mysql 2>/dev/null)" ]; then echo DATA_DIR_NOT_EMPTY; exit 3; fi; ` +
				`systemctl stop mariadb mysql mysqld 2>/dev/null || true; ` +
				`rm -rf /var/lib/mysql; ` + "\n" +
				strings.Join(wrapped, "\n") + "\n" + mysqlServiceStartShell()
			out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c", script)
		} else {
			aptBase := databaseAptOptions(regionInfo.Code)
			script := dbPreInstallPrepShell() + " && ( " + aptBase.InstallShell([]string{"mysql-server"}, false) + " ) && " + mysqlServiceStartShell()
			out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c", script)
		}
	} else if _, _, e := execx.Run("db", 5*time.Second, "dnf", "--version"); e == nil {
		out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c", dbPreInstallPrepShell()+" && dnf install -y mysql-server && "+mysqlServiceStartShell())
	} else if _, _, e := execx.Run("db", 5*time.Second, "yum", "--version"); e == nil {
		out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c", dbPreInstallPrepShell()+" && yum install -y mysql-server && "+mysqlServiceStartShell())
	} else {
		core.Err(c, 400, "未识别的包管理器（仅支持 apt/dnf/yum）")
		return
	}
	if err != nil || code != 0 {
		if strings.Contains(out, "ALREADY_INSTALLED") {
			// 本机已有 MySQL/MariaDB 服务端主包但连接失败：拉起已有服务并强制验证 TCP 认证，
			// 拉起失败或认证仍不通时必须报错返回，不能回 200 假成功。
			startOut, startCode, startErr := execx.Run("db", 120*time.Second, "sh", "-c", mysqlServiceStartShell())
			if startErr != nil || startCode != 0 {
				core.Err(c, 500, "本机已有数据库服务端主包，但服务启动失败："+tailOf(startOut))
				return
			}
			m.waitForPort(getMysql(m.db).Port)
			msg, cfgErr := m.ConfigureMysqlRoot()
			if cfgErr != nil {
				core.Err(c, 500, "本机已有数据库服务端主包，服务已拉起但连接验证未通过："+cfgErr.Error())
				return
			}
			core.OK(c, gin.H{
				"ok": true, "message": "检测到本机已安装 MySQL/MariaDB，服务已启动并完成连接验证。" + msg,
				"region": regionInfo, "source": databaseInstallSource(regionInfo, detectDBPkgManager()),
			})
			return
		}
		if strings.Contains(out, "DATA_DIR_NOT_EMPTY") {
			core.Err(c, 409, "检测到本机已有 MySQL/MariaDB 实例或非空数据目录：为保护既有数据，默认安装不会卸载或清空。"+
				"请先备份并迁移数据，或手动卸载后再安装（engine 转换请走独立迁移流程）。")
			return
		}
		core.Err(c, 500, installFailMsg("MySQL 安装", code, err, out)+"。Debian 可改用「安装 MariaDB」备选，或检查软件源/外网可达性。")
		return
	}
	msg, err := m.finishMysqlSetup("MySQL", "mysql")
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	slog.Info("MySQL 安装完成")
	core.OK(c, gin.H{"ok": true, "message": msg, "region": regionInfo, "source": databaseInstallSource(regionInfo, detectDBPkgManager())})
}

// installPostgres 一键安装 PostgreSQL（Debian/Ubuntu 用发行版默认包，RHEL 用 AppStream 模块）。
func (m *Module) installPostgres(c *gin.Context) {
	regionInfo := region.Detect()
	var out string
	var code int
	var err error
	if _, _, e := execx.Run("db", 5*time.Second, "apt-get", "--version"); e == nil {
		aptBase := databaseAptOptions(regionInfo.Code)
		script := dbPreInstallPrepShell() + " && ( " + aptBase.InstallShell([]string{"postgresql", "postgresql-contrib"}, false) + " ) && " + postgresStartShell("apt")
		out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c", script)
	} else if _, _, e := execx.Run("db", 5*time.Second, "dnf", "--version"); e == nil {
		out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c",
			dbPreInstallPrepShell()+" && dnf install -y postgresql-server postgresql-contrib && (postgresql-setup --initdb || true) && "+postgresStartShell("dnf"))
	} else if _, _, e := execx.Run("db", 5*time.Second, "yum", "--version"); e == nil {
		out, code, err = execx.Run("db", 1200*time.Second, "sh", "-c",
			dbPreInstallPrepShell()+" && yum install -y postgresql-server postgresql-contrib && (postgresql-setup initdb || true) && "+postgresStartShell("yum"))
	} else {
		core.Err(c, 400, "未识别的包管理器（仅支持 apt/dnf/yum）")
		return
	}
	if err != nil || code != 0 {
		core.Err(c, 500, installFailMsg("PostgreSQL 安装", code, err, out))
		return
	}
	m.waitForPort(getPg(m.db).Port)
	msg, err := m.ConfigurePgRoot()
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	slog.Info("PostgreSQL 安装完成")
	core.OK(c, gin.H{"ok": true, "message": "PostgreSQL 已安装并启动。" + msg, "region": regionInfo, "source": databaseInstallSource(regionInfo, detectDBPkgManager())})
}

func detectDBPkgManager() string {
	if _, err := exec.LookPath("apt-get"); err == nil {
		return "apt"
	}
	if _, err := exec.LookPath("dnf"); err == nil {
		return "dnf"
	}
	if _, err := exec.LookPath("yum"); err == nil {
		return "yum"
	}
	return ""
}

func pingPgCfg(cfg PgCfg) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgConn(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	return conn.Ping(ctx)
}

// ConfigurePgRoot 经本机 unix socket 免密通道（postgres 系统用户）为 postgres 设置随机密码，
// 并保存到面板连接配置；已有可用 TCP 凭据时不重置。失败返回 error。
func (m *Module) ConfigurePgRoot() (string, error) {
	if cfg := getPg(m.db); cfg.Password != "" && pingPgCfg(cfg) == nil {
		return "postgres 认证已可用（现有连接配置有效，未重置密码）", nil
	}
	pw := randHex(8) + "Pg" + randHex(8)
	sqlCmd := fmt.Sprintf("ALTER USER postgres WITH PASSWORD '%s';", sqlStr(pw))
	out, code, err := execx.Run("db", 20*time.Second, "su", "-s", "/bin/sh", "postgres", "-c", "psql -X -v ON_ERROR_STOP=1 -c "+shQuote(sqlCmd))
	if err != nil || code != 0 {
		return "", fmt.Errorf("postgres 密码自动配置失败(exit %d): %s，请手动设置后保存连接配置", code, tailOf(out))
	}
	cfg := PgCfg{Host: "127.0.0.1", Port: getPg(m.db).Port, User: "postgres", Password: pw, SSLMode: "disable"}
	if err := pingPgCfg(cfg); err != nil {
		return "", fmt.Errorf("postgres 密码已写入但 TCP 验证未通过: %v（请检查端口配置与监听地址）", err)
	}
	data, _ := json.Marshal(cfg)
	_ = core.SetSetting(m.db, core.KPgCfg, string(data))
	return "postgres 密码已自动配置并保存到面板连接配置。", nil
}

func pingMysqlCfg(cfg MysqlCfg) error {
	d, err := mysqlDB(cfg)
	if err != nil {
		return err
	}
	defer d.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return d.PingContext(ctx)
}

// ConfigureMysqlRoot 修复 Error 1698/1045：root@localhost 默认 unix_socket 免密认证，
// TCP(127.0.0.1) 带密码登录必被拒。经 unix socket 为 root@localhost 设密码，
// 并创建 root@127.0.0.1（TCP 专用同密码），用 Go 驱动验证 TCP 登录后写入面板连接配置。
func (m *Module) ConfigureMysqlRoot() (string, error) {
	if cfg := getMysql(m.db); cfg.Password != "" && pingMysqlCfg(cfg) == nil {
		return "root 认证已可用（现有连接配置有效，未重置密码）", nil
	}
	pw := randHex(8) + "Mx" + randHex(8)
	ver, _, _ := execx.Run("db", 15*time.Second, "sh", "-c", "mysql --version 2>/dev/null || mariadb --version 2>/dev/null")
	pwLit := mysqlStr(pw)
	var sql string
	if strings.Contains(strings.ToLower(ver), "mariadb") {
		sql = fmt.Sprintf(`ALTER USER 'root'@'localhost' IDENTIFIED VIA mysql_native_password USING PASSWORD(%s) OR unix_socket; `+
			`CREATE USER IF NOT EXISTS 'root'@'127.0.0.1' IDENTIFIED BY %s; `+
			`GRANT ALL PRIVILEGES ON *.* TO 'root'@'127.0.0.1' WITH GRANT OPTION; FLUSH PRIVILEGES;`, pwLit, pwLit)
	} else {
		sql = fmt.Sprintf(`ALTER USER 'root'@'localhost' IDENTIFIED BY %s; `+
			`CREATE USER IF NOT EXISTS 'root'@'127.0.0.1' IDENTIFIED BY %s; `+
			`GRANT ALL PRIVILEGES ON *.* TO 'root'@'127.0.0.1' WITH GRANT OPTION; FLUSH PRIVILEGES;`, pwLit, pwLit)
	}
	out, code, err := execx.RunStdin("db", 30*time.Second, sql, "sh", "-c", "mysql -uroot")
	if err != nil || code != 0 {
		// root socket 密码未知时尝试 Debian/Ubuntu 维护账号（/etc/mysql/debian.cnf）
		if _, statErr := os.Stat("/etc/mysql/debian.cnf"); statErr == nil {
			out, code, err = execx.RunStdin("db", 30*time.Second, sql, "mysql", "--defaults-file=/etc/mysql/debian.cnf")
		}
		if err != nil || code != 0 {
			return "", fmt.Errorf("root 密码自动配置失败(exit %d): %s（请手动执行 mysql_secure_installation 或在连接配置中填写正确密码）", code, tailOf(out))
		}
	}
	port := getMysql(m.db).Port
	// 新装实例默认 3306：若面板配置端口未监听而 3306 在监听（本机安装场景），以实际监听端口为准
	if !probeTCP(hostPort("127.0.0.1", port)) && probeTCP(hostPort("127.0.0.1", 3306)) {
		port = 3306
	}
	cfg := MysqlCfg{Host: "127.0.0.1", Port: port, User: "root", Password: pw}
	var lastPingErr error
	for i := 0; i < 8; i++ {
		if lastPingErr = pingMysqlCfg(cfg); lastPingErr == nil {
			break
		}
		time.Sleep(1 * time.Second)
	}
	if lastPingErr != nil {
		return "", fmt.Errorf("root 密码已写入，但面板 TCP(%s) 验证未通过: %v（请检查 bind-address / 端口 / 本机回环网络）", hostPort(cfg.Host, cfg.Port), lastPingErr)
	}
	data, _ := json.Marshal(cfg)
	_ = core.SetSetting(m.db, core.KMysqlCfg, string(data))
	return "root 认证已修复（Error 1698/1045）：root@localhost 保留 socket 免密、root@127.0.0.1 走 TCP 密码登录，连接配置已保存到面板。", nil
}

func isLocalHost(host string) bool {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	switch strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]")) {
	case "", "127.0.0.1", "localhost", "::1", "0.0.0.0":
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	for _, iface := range interfaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var local net.IP
			switch value := addr.(type) {
			case *net.IPNet:
				local = value.IP
			case *net.IPAddr:
				local = value.IP
			default:
				continue
			}
			if local != nil && local.Equal(ip) {
				return true
			}
		}
	}
	return false
}

// localEngineStatus 探测本机数据库软件包是否已安装及 systemd 服务状态。
func localEngineStatus(engine string) (bool, string) {
	if runtime.GOOS != "linux" {
		return false, ""
	}
	script := localMysqlEngineScript
	if engine == "pg" {
		script = localPgEngineScript
	}
	out, _, _ := execx.Run("db", 8*time.Second, "sh", "-c", script)
	installed := strings.Contains(out, "installed=1")
	state := ""
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "state=") {
			state = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "state="))
		}
	}
	return installed, state
}

func serviceControlShell(action, units string, isPG bool) string {
	findUnit := `if [ -z "$unit" ]; then echo "未找到数据库 systemd 服务单元（服务可能未安装）" >&2; exit 1; fi`
	if isPG {
		findUnit = `if [ -z "$unit" ]; then unit=$(systemctl list-unit-files 'postgresql@*.service' --no-legend 2>/dev/null | awk 'NR==1{print $1}'); fi
if [ -z "$unit" ]; then echo "未找到 PostgreSQL systemd 服务单元（服务可能未安装）" >&2; exit 1; fi`
	}
	return `set +e; ` + dbPreInstallPrepShell() + `; action=` + action + `; unit=""; for u in ` + units + `; do
  if systemctl cat "$u.service" >/dev/null 2>&1; then unit="$u.service"; break; fi
done
` + findUnit + `
systemctl reset-failed "$unit" >/dev/null 2>&1 || true
systemctl "$action" "$unit" && exit 0
systemctl status "$unit" --no-pager -l 2>&1 | tail -n 12
for log in /var/log/mysql/error.log /var/log/mysqld.log /var/log/postgresql/postgresql-*-main.log; do
  if [ -f "$log" ]; then echo "--- $log ---" >&2; tail -n 15 "$log" >&2; break; fi
done
exit 1`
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
	script := serviceControlShell(req.Action, units, req.Engine == "postgresql")

	out, code, err := execx.Run("db", 120*time.Second, "sh", "-c", script)
	if err != nil || code != 0 {
		core.Err(c, 500, "操作服务失败（exit "+strconv.Itoa(code)+"）: "+tailOf(out))
		return
	}
	label := map[string]string{"mysql": "MySQL", "mariadb": "MariaDB", "postgresql": "PostgreSQL"}[req.Engine]
	verb := map[string]string{"start": "已启动", "restart": "已重启"}[req.Action]
	if req.Engine == "postgresql" {
		if !m.waitForPort(getPg(m.db).Port) {
			core.Err(c, 500, label+" 服务命令已执行，但端口 "+hostPort("127.0.0.1", getPg(m.db).Port)+" 在 15 秒内仍未监听，请检查服务日志")
			return
		}
	} else if !m.waitForPort(getMysql(m.db).Port) {
		if probeTCP(hostPort("127.0.0.1", 3306)) {
			core.OK(c, gin.H{"ok": true, "message": label + " 服务" + verb + "（实际监听端口 3306，请检查连接配置端口）"})
			return
		}
		core.Err(c, 500, label+" 服务命令已执行，但端口 "+hostPort("127.0.0.1", getMysql(m.db).Port)+" 在 15 秒内仍未监听，请检查服务日志")
		return
	}
	core.OK(c, gin.H{"ok": true, "message": label + " 服务" + verb})
}

func (m *Module) waitForPort(port int) bool {
	for i := 0; i < 15; i++ {
		if probeTCP(fmt.Sprintf("127.0.0.1:%d", port)) {
			return true
		}
		time.Sleep(1 * time.Second)
	}
	return false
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
			// 只按精确前缀收集当前实际存在的包，连同 -core 等依赖一起 purge 并 autoremove --purge，
			// 不吞 stderr、不用末尾 autoremove 掩盖 purge 失败。
			script = `systemctl stop mysql mariadb mysqld 2>/dev/null || true; ` +
				`pkgs=$(dpkg-query -W -f='${Package} ${db:Status-Status}\n' 2>/dev/null | awk '$2 != "not-installed" && ($1 ~ /^mysql-/ || $1 ~ /^mariadb-/ || $1 ~ /^default-mysql-/) {print $1}' | tr '\n' ' '); ` +
				`if [ -n "$pkgs" ]; then DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 purge -y $pkgs || exit 1; ` +
				`DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 autoremove -y --purge || exit 1; fi; ` +
				`rm -f /etc/apt/sources.list.d/mysql.list`
		} else {
			script = "systemctl stop mysqld mariadb mysql 2>/dev/null || true; dnf remove -y mysql-server mariadb-server 2>/dev/null || yum remove -y mysql-server mariadb-server"
		}
		rmData = "rm -rf /var/lib/mysql /etc/mysql /etc/my.cnf.d /var/log/mysql"
	case "postgresql":
		if _, _, e := execx.Run("db", 5*time.Second, "apt-get", "--version"); e == nil {
			script = `systemctl stop postgresql 2>/dev/null || true; ` +
				`pkgs=$(dpkg-query -W -f='${Package} ${db:Status-Status}\n' 2>/dev/null | awk '$2 != "not-installed" && ($1 ~ /^postgresql(-[0-9].*)?$/ || $1 ~ /^postgresql-common$/) {print $1}' | tr '\n' ' '); ` +
				`if [ -n "$pkgs" ]; then DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 purge -y $pkgs || exit 1; ` +
				`DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 autoremove -y --purge || exit 1; fi`
		} else {
			script = "systemctl stop postgresql 2>/dev/null || true; dnf remove -y postgresql-server 2>/dev/null || yum remove -y postgresql-server"
		}
		rmData = "rm -rf /var/lib/postgresql /etc/postgresql /var/lib/pgsql"
	}
	out, code, err := execx.Run("db", 900*time.Second, "sh", "-c", script)
	if err != nil || code != 0 {
		core.Err(c, 500, installFailMsg("卸载", code, err, out))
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
	if !probeTCP(hostPort(cfg.Host, cfg.Port)) && isLocalHost(cfg.Host) {
		// 本机目标端口未监听时先尝试拉起已有 systemd 服务，再修复认证
		startOut, startCode, startErr := execx.Run("db", 120*time.Second, "sh", "-c", mysqlServiceStartShell())
		if startErr != nil || startCode != 0 {
			core.Err(c, 500, "数据库服务启动失败："+tailOf(startOut))
			return
		}
		m.waitForPort(cfg.Port)
	}
	if !probeTCP(hostPort(cfg.Host, cfg.Port)) {
		core.Err(c, 400, "无法连接 MySQL/MariaDB 端口（未监听或连接超时），请先启动数据库服务或检查端口配置后再修复认证")
		return
	}
	msg, err := m.ConfigureMysqlRoot()
	if err != nil {
		core.Err(c, 500, err.Error())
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
