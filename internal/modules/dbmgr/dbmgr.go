// Package dbmgr 数据库管理：MySQL/MariaDB 与 PostgreSQL 的连接配置、服务运维、
// 库/账号/权限管理与备份恢复。连接凭据存于面板 Setting；标识符严格校验防注入。
package dbmgr

import (
	"context"
	cryptorand "crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/core"
)

var identRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_$-]{0,62}$`)

type MysqlCfg struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
}

type PgCfg struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	SSLMode  string `json:"ssl_mode"`
}

func getMysql(db *gorm.DB) MysqlCfg {
	var c MysqlCfg
	_ = json.Unmarshal([]byte(core.GetSetting(db, core.KMysqlCfg)), &c)
	if c.Host == "" {
		c.Host = "127.0.0.1"
	}
	if c.Port == 0 {
		c.Port = 3306
	}
	if c.User == "" {
		c.User = "root"
	}
	return c
}

func getPg(db *gorm.DB) PgCfg {
	var c PgCfg
	_ = json.Unmarshal([]byte(core.GetSetting(db, core.KPgCfg)), &c)
	if c.Host == "" {
		c.Host = "127.0.0.1"
	}
	if c.Port == 0 {
		c.Port = 5432
	}
	if c.SSLMode == "" {
		c.SSLMode = "disable"
	}
	return c
}

func validIdent(name string) error {
	if !identRe.MatchString(name) {
		return fmt.Errorf("标识符非法（仅字母/数字/下划线/短横线/$，以字母数字下划线开头，≤63 字符）: %s", name)
	}
	return nil
}

// sqlStr 转义 SQL 字符串字面量中的单引号（双写风格，仅用于 PostgreSQL——
// standard_conforming_strings=on 下反斜杠为字面字符，双写是正确转义）。
func sqlStr(s string) string { return strings.ReplaceAll(s, "'", "''") }

// mysqlStr MySQL 字符串字面量转义：统一转义反斜杠与单引号。
// Host 是字符串值而非标识符，用单引号包裹。
func mysqlStr(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "'", `\'`)
	return "'" + s + "'"
}

func mysqlIdent(name string) (string, error) {
	if err := validIdent(name); err != nil {
		return "", err
	}
	return "`" + strings.ReplaceAll(name, "`", "") + "`", nil
}

func pgIdent(name string) (string, error) {
	if err := validIdent(name); err != nil {
		return "", err
	}
	return `"` + strings.ReplaceAll(name, `"`, "") + `"`, nil
}

func hostPort(host string, port int) string {
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func mysqlDB(c MysqlCfg) (*sql.DB, error) {
	cfg := mysql.NewConfig()
	cfg.User = c.User
	cfg.Passwd = c.Password
	cfg.Net = "tcp"
	cfg.Addr = hostPort(c.Host, c.Port)
	cfg.Timeout = 5 * time.Second
	cfg.Params = map[string]string{"charset": "utf8mb4"}
	return sql.Open("mysql", cfg.FormatDSN())
}

func pgConn(ctx context.Context, c PgCfg) (*pgx.Conn, error) {
	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   hostPort(c.Host, c.Port),
		Path:   "/postgres",
	}
	dsn.RawQuery = url.Values{"sslmode": []string{c.SSLMode}}.Encode()
	return pgx.Connect(ctx, dsn.String())
}

// ---- 路由 ----

type Module struct {
	db      *gorm.DB
	dataDir string
}

func New(db *gorm.DB, dataDir string) *Module { return &Module{db: db, dataDir: dataDir} }

func (m *Module) Register(api gin.IRouter) {
	g := api.Group("/dbmgr")
	g.GET("/config", m.getConfig)
	g.GET("/local-addresses", m.localAddresses)
	g.GET("/status", m.dbStatus)
	g.GET("/overview", m.overview)
	g.POST("/install-mariadb", m.installMariaDB)
	g.POST("/install-mysql", m.installMySQL)
	g.POST("/install-postgresql", m.installPostgres)
	g.POST("/service", m.serviceControl)
	g.POST("/uninstall", m.uninstall)
	g.POST("/mysql-config", m.saveMysql)
	g.POST("/pg-config", m.savePg)
	g.POST("/test", m.test)
	g.POST("/mysql-repair", m.mysqlRepair)
	g.POST("/backup", m.backupCreate)
	g.GET("/backup/list", m.backupList)
	g.GET("/backup/download", m.backupDownload)
	g.POST("/backup/restore", m.backupRestore)
	g.DELETE("/backup", m.backupDelete)
	g.POST("/export", m.exportCreate)
	g.GET("/export/list", m.exportList)
	g.GET("/export/download", m.exportDownload)
	g.POST("/import", m.importSQL)

	mg := g.Group("/mysql")
	mg.GET("/databases", m.mysqlList)
	mg.POST("/databases", m.mysqlCreateDB)
	mg.DELETE("/databases/:name", m.mysqlDropDB)
	mg.GET("/users", m.mysqlUsers)
	mg.POST("/users", m.mysqlCreateUser)
	mg.POST("/users/password", m.mysqlAlterPassword)
	mg.GET("/grants", m.mysqlGrants)
	mg.POST("/grant", m.mysqlGrant)
	mg.POST("/revoke", m.mysqlRevoke)
	mg.DELETE("/users/:name/:host", m.mysqlDropUser)

	pg := g.Group("/pg")
	pg.GET("/databases", m.pgList)
	pg.POST("/databases", m.pgCreateDB)
	pg.DELETE("/databases/:name", m.pgDropDB)
	pg.GET("/users", m.pgUsers)
	pg.POST("/users", m.pgCreateUser)
	pg.POST("/users/password", m.pgAlterPassword)
	pg.POST("/grant", m.pgGrant)
	pg.DELETE("/users/:name", m.pgDropUser)
}

// connErr 判断是否为「服务未安装/未监听」类连接错误。
func connErr(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "connection refused") ||
		strings.Contains(s, "dial tcp") ||
		strings.Contains(s, "no such host") ||
		strings.Contains(s, "no such file") ||
		strings.Contains(s, "i/o timeout")
}

// dbStatus 探测 MySQL/PG 端口是否在监听（1.5s 超时，绝不报错弹窗）。
func (m *Module) dbStatus(c *gin.Context) {
	mq := getMysql(m.db)
	mAddr := hostPort(mq.Host, mq.Port)
	mOk := probeTCP(mAddr)
	pg := getPg(m.db)
	pAddr := hostPort(pg.Host, pg.Port)
	pOk := probeTCP(pAddr)
	core.OK(c, gin.H{
		"mysql": gin.H{"installed": mOk, "addr": mAddr},
		"pg":    gin.H{"installed": pOk, "addr": pAddr},
	})
}

func probeTCP(addr string) bool {
	conn, err := net.DialTimeout("tcp", addr, 1500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func (m *Module) getConfig(c *gin.Context) {
	// 面板管理员等同 root，返回真实密码供连接配置页查看
	core.OK(c, gin.H{"mysql": getMysql(m.db), "pg": getPg(m.db)})
}

func (m *Module) localAddresses(c *gin.Context) {
	core.OK(c, gin.H{"addresses": localPrivateIPs()})
}

func isContainerDBInterface(name string) bool {
	name = strings.ToLower(name)
	for _, prefix := range []string{
		"docker", "br-", "veth", "cni", "podman", "virbr", "lxcbr", "lxdbr",
		"flannel", "cali", "cilium", "kube", "vmnet", "vboxnet",
	} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func localPrivateDBAddress(iface string, flags net.Flags, ip net.IP) (string, bool) {
	if flags&net.FlagUp == 0 || flags&net.FlagLoopback != 0 || isContainerDBInterface(iface) ||
		ip == nil || !ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return "", false
	}
	return ip.String(), true
}

// localPrivateIPs returns private addresses on active host interfaces. Container
// bridges are omitted because they are transient and are not the server's LAN.
func localPrivateIPs() []string {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	for _, iface := range interfaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch value := addr.(type) {
			case *net.IPNet:
				ip = value.IP
			case *net.IPAddr:
				ip = value.IP
			default:
				continue
			}
			host, ok := localPrivateDBAddress(iface.Name, iface.Flags, ip)
			if !ok {
				continue
			}
			if _, ok := seen[host]; ok {
				continue
			}
			seen[host] = struct{}{}
			out = append(out, host)
		}
	}
	sort.Strings(out)
	return out
}

func (m *Module) saveMysql(c *gin.Context) {
	var req MysqlCfg
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if req.Password == "******" {
		req.Password = getMysql(m.db).Password
	}
	data, _ := json.Marshal(req)
	if err := core.SetSetting(m.db, core.KMysqlCfg, string(data)); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}

func (m *Module) savePg(c *gin.Context) {
	var req PgCfg
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if req.Password == "******" {
		req.Password = getPg(m.db).Password
	}
	data, _ := json.Marshal(req)
	if err := core.SetSetting(m.db, core.KPgCfg, string(data)); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}

// test 支持直接传表单未保存的 config 试连，避免「测试连接」强制落库错误配置。
func (m *Module) test(c *gin.Context) {
	var req struct {
		Engine string          `binding:"required,oneof=mysql pg"`
		Config json.RawMessage `json:"config"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	start := time.Now()
	if req.Engine == "mysql" {
		cfg := getMysql(m.db)
		if len(req.Config) > 0 {
			if err := json.Unmarshal(req.Config, &cfg); err != nil {
				core.BindErr(c, err)
				return
			}
			if cfg.Port == 0 {
				cfg.Port = 3306
			}
		}
		d, err := mysqlDB(cfg)
		if err != nil {
			core.Err(c, 500, "连接失败: "+err.Error())
			return
		}
		defer d.Close()
		if err := d.PingContext(ctx); err != nil {
			core.Err(c, 500, "连接失败: "+err.Error())
			return
		}
		var version string
		_ = d.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version)
		core.OK(c, gin.H{"ok": true, "latency_ms": time.Since(start).Milliseconds(), "version": version})
		return
	}
	cfg := getPg(m.db)
	if len(req.Config) > 0 {
		if err := json.Unmarshal(req.Config, &cfg); err != nil {
			core.BindErr(c, err)
			return
		}
		if cfg.Port == 0 {
			cfg.Port = 5432
		}
		if cfg.SSLMode == "" {
			cfg.SSLMode = "disable"
		}
	}
	conn, err := pgConn(ctx, cfg)
	if err != nil {
		core.Err(c, 500, "连接失败: "+err.Error())
		return
	}
	defer conn.Close(ctx)
	if err := conn.Ping(ctx); err != nil {
		core.Err(c, 500, "连接失败: "+err.Error())
		return
	}
	var version string
	_ = conn.QueryRow(ctx, "SHOW server_version").Scan(&version)
	core.OK(c, gin.H{"ok": true, "latency_ms": time.Since(start).Milliseconds(), "version": version})
}

// classifyFailure 区分连接失败原因：timeout（连接超时/队列溢出/防火墙 DROP）、
// network（拒绝连接/解析失败/路由不可达）、auth（账号密码/认证插件/主机权限被拒）、other。
func classifyFailure(err error) string {
	if err == nil {
		return ""
	}
	var me *mysql.MySQLError
	if errors.As(err, &me) {
		switch me.Number {
		case 1044, 1045, 1130, 1251, 1524, 1698:
			return "auth"
		}
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		if strings.HasPrefix(pe.Code, "28") || strings.Contains(pe.Message, "pg_hba.conf") {
			return "auth"
		}
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout"
	}
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "i/o timeout") {
		return "timeout"
	}
	s := err.Error()
	if strings.Contains(s, "dial tcp") || strings.Contains(s, "connection refused") ||
		strings.Contains(s, "no such host") || strings.Contains(s, "network is unreachable") ||
		strings.Contains(s, "no route to host") || strings.Contains(s, "no such file") {
		return "network"
	}
	return "other"
}

// overview 汇总单引擎运行指标；连接失败以 connected:false + error + failure 返回 200，
// 让前端区分「连接超时」「服务未监听/网络不可达」「端口在听但认证/权限失败」与正常状态。
func (m *Module) overview(c *gin.Context) {
	engine := c.Query("engine")
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	failOut := func(out gin.H, host, addr string, err error) {
		out["listening"] = probeTCP(addr)
		out["error"] = err.Error()
		out["failure"] = classifyFailure(err)
		if isLocalHost(host) {
			installed, state := localEngineStatus(engine)
			out["local_installed"] = installed
			out["service_state"] = state
		}
		core.OK(c, out)
	}
	switch engine {
	case "mysql":
		cfg := getMysql(m.db)
		addr := hostPort(cfg.Host, cfg.Port)
		out := gin.H{"engine": "mysql", "connected": false, "addr": addr}
		d, err := mysqlDB(cfg)
		if err != nil {
			failOut(out, cfg.Host, addr, err)
			return
		}
		defer d.Close()
		var version string
		if err := d.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version); err != nil {
			failOut(out, cfg.Host, addr, err)
			return
		}
		out["connected"] = true
		out["listening"] = true
		out["version"] = version
		out["database"] = "mysql"
		out["charset"] = "utf8mb4"
		readStatus := func(key string) (int64, bool) {
			var name string
			var val int64
			err := d.QueryRowContext(ctx, "SHOW GLOBAL STATUS LIKE '"+key+"'").Scan(&name, &val)
			return val, err == nil
		}
		if uptime, ok := readStatus("Uptime"); ok {
			out["uptime_seconds"] = uptime
		}
		if threads, ok := readStatus("Threads_connected"); ok {
			out["active_connections"] = threads
		}
		var maxConn int64
		if err := d.QueryRowContext(ctx, "SELECT @@max_connections").Scan(&maxConn); err == nil {
			out["max_connections"] = maxConn
		}
		var totalSize int64
		if err := d.QueryRowContext(ctx, "SELECT COALESCE(SUM(DATA_LENGTH + INDEX_LENGTH), 0) FROM information_schema.TABLES WHERE TABLE_SCHEMA NOT IN ('information_schema','mysql','performance_schema','sys')").Scan(&totalSize); err == nil {
			out["total_size"] = totalSize
		}
		core.OK(c, out)
	case "pg":
		cfg := getPg(m.db)
		addr := hostPort(cfg.Host, cfg.Port)
		out := gin.H{"engine": "pg", "connected": false, "addr": addr}
		conn, err := pgConn(ctx, cfg)
		if err != nil {
			failOut(out, cfg.Host, addr, err)
			return
		}
		defer conn.Close(ctx)
		var version string
		if err := conn.QueryRow(ctx, "SHOW server_version").Scan(&version); err != nil {
			failOut(out, cfg.Host, addr, err)
			return
		}
		out["connected"] = true
		out["listening"] = true
		out["version"] = "PostgreSQL " + version
		var maxConn, active, totalSize int64
		if err := conn.QueryRow(ctx, "SELECT setting::bigint FROM pg_settings WHERE name='max_connections'").Scan(&maxConn); err == nil {
			out["max_connections"] = maxConn
		}
		if err := conn.QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname IS NOT NULL").Scan(&active); err == nil {
			out["active_connections"] = active
		}
		if err := conn.QueryRow(ctx, "SELECT COALESCE(SUM(pg_database_size(datname)),0) FROM pg_database WHERE NOT datistemplate").Scan(&totalSize); err == nil {
			out["total_size"] = totalSize
		}
		core.OK(c, out)
	default:
		core.Err(c, 400, "engine 需为 mysql 或 pg")
	}
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = cryptorand.Read(b)
	return hex.EncodeToString(b)
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func tailMsg(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		return "..." + s[len(s)-300:]
	}
	return s
}

func tailOf(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 600 {
		return s
	}
	return s[len(s)-600:]
}
