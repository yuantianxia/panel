package dbmgr

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
)

var systemMysqlDBs = map[string]bool{"information_schema": true, "mysql": true, "performance_schema": true, "sys": true}

var builtinMysqlUsers = map[string]bool{"mysql.infoschema": true, "mysql.session": true, "mysql.sys": true, "mariadb.sys": true, "debian-sys-maint": true, "mysql": true}

var mysqlCharsets = map[string]bool{"utf8mb4": true, "utf8mb3": true, "gbk": true, "gb18030": true, "latin1": true, "ascii": true}

var mysqlPrivilegeWhitelist = map[string]bool{
	"ALL PRIVILEGES": true, "SELECT": true, "INSERT": true, "UPDATE": true, "DELETE": true,
	"CREATE": true, "DROP": true, "ALTER": true, "INDEX": true, "REFERENCES": true,
	"CREATE VIEW": true, "SHOW VIEW": true, "TRIGGER": true, "EXECUTE": true, "EVENT": true,
	"CREATE ROUTINE": true, "ALTER ROUTINE": true, "LOCK TABLES": true, "USAGE": true,
}

var mysqlGrantPresets = map[string]string{
	"all":       "ALL PRIVILEGES",
	"readwrite": "SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, DROP, REFERENCES, CREATE VIEW, SHOW VIEW, TRIGGER, LOCK TABLES",
	"readonly":  "SELECT, SHOW VIEW",
}

type MysqlDBInfo struct {
	Name      string `json:"name"`
	Charset   string `json:"charset"`
	Collation string `json:"collation"`
	SizeBytes int64  `json:"size_bytes"`
	Tables    int64  `json:"tables"`
}

type MysqlUserInfo struct {
	User    string `json:"user"`
	Host    string `json:"host"`
	System  bool   `json:"system"`
	Current bool   `json:"current"`
}

// MysqlGrantScope 一条授权层级（如 *.* 或 dvbbs.*）聚合后的权限。
type MysqlGrantScope struct {
	Scope      string   `json:"scope"`
	Privileges []string `json:"privileges"`
}

// parseMysqlGrants 解析 SHOW GRANTS 输出为按库范围聚合的权限列表（纯函数便于单测）。
func parseMysqlGrants(lines []string) []MysqlGrantScope {
	merged := map[string][]string{}
	order := []string{}
	for _, line := range lines {
		upper := strings.ToUpper(line)
		onIdx := strings.Index(upper, " ON ")
		if !strings.HasPrefix(upper, "GRANT ") || onIdx < 0 {
			continue
		}
		rest := line[onIdx+4:]
		restUpper := upper[onIdx+4:]
		toIdx := strings.Index(restUpper, " TO ")
		if toIdx < 0 {
			continue
		}
		scope := strings.ReplaceAll(strings.TrimSpace(rest[:toIdx]), "`", "")
		privPart := strings.TrimSpace(line[6:onIdx])
		var privs []string
		for _, p := range strings.Split(privPart, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				privs = append(privs, strings.ToUpper(p))
			}
		}
		if _, exists := merged[scope]; !exists {
			order = append(order, scope)
		}
		for _, p := range privs {
			if !containsStr(merged[scope], p) {
				merged[scope] = append(merged[scope], p)
			}
		}
	}
	sort.Slice(order, func(i, j int) bool {
		if order[i] == "*.*" {
			return true
		}
		if order[j] == "*.*" {
			return false
		}
		return order[i] < order[j]
	})
	out := make([]MysqlGrantScope, 0, len(order))
	for _, s := range order {
		out = append(out, MysqlGrantScope{Scope: s, Privileges: merged[s]})
	}
	return out
}

func containsStr(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func resolveMysqlPrivs(preset string, custom []string) (string, error) {
	if len(custom) > 0 {
		clean := make([]string, 0, len(custom))
		for _, p := range custom {
			p = strings.ToUpper(strings.TrimSpace(p))
			if !mysqlPrivilegeWhitelist[p] {
				return "", fmt.Errorf("不支持的权限项: %s", p)
			}
			clean = append(clean, p)
		}
		return strings.Join(clean, ", "), nil
	}
	if preset == "" {
		preset = "all"
	}
	privs, ok := mysqlGrantPresets[preset]
	if !ok {
		return "", fmt.Errorf("权限预设需为 all / readwrite / readonly")
	}
	return privs, nil
}

func mysqlScopeExpr(db string) (string, error) {
	if db == "*" {
		return "*.*", nil
	}
	id, err := mysqlIdent(db)
	if err != nil {
		return "", err
	}
	return id + ".*", nil
}

func (m *Module) mysqlConn(c *gin.Context) (*sql.DB, bool) {
	d, err := mysqlDB(getMysql(m.db))
	if err != nil {
		core.Err(c, 500, err.Error())
		return nil, false
	}
	return d, true
}

func (m *Module) mysqlList(c *gin.Context) {
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	rows, err := d.Query("SELECT s.SCHEMA_NAME, s.DEFAULT_CHARACTER_SET_NAME, s.DEFAULT_COLLATION_NAME, COALESCE(SUM(t.DATA_LENGTH + t.INDEX_LENGTH), 0), COUNT(t.TABLE_NAME) FROM information_schema.SCHEMATA s LEFT JOIN information_schema.TABLES t ON t.TABLE_SCHEMA = s.SCHEMA_NAME WHERE s.SCHEMA_NAME NOT IN ('information_schema','mysql','performance_schema','sys') GROUP BY s.SCHEMA_NAME, s.DEFAULT_CHARACTER_SET_NAME, s.DEFAULT_COLLATION_NAME ORDER BY s.SCHEMA_NAME")
	if err != nil {
		if connErr(err) {
			core.Err(c, 400, "数据库服务未运行或连接已断开，请检查连接配置")
			return
		}
		core.Err(c, 500, err.Error())
		return
	}
	defer rows.Close()
	items := []MysqlDBInfo{}
	for rows.Next() {
		var x MysqlDBInfo
		if rows.Scan(&x.Name, &x.Charset, &x.Collation, &x.SizeBytes, &x.Tables) == nil {
			items = append(items, x)
		}
	}
	core.OK(c, items)
}

func (m *Module) mysqlCreateDB(c *gin.Context) {
	var req struct {
		Name      string `binding:"required"`
		Charset   string `json:"charset"`
		Collation string `json:"collation"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	id, idErr := mysqlIdent(req.Name)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	if req.Charset == "" {
		req.Charset = "utf8mb4"
	}
	if !mysqlCharsets[req.Charset] {
		core.Err(c, 400, "不支持的字符集: "+req.Charset)
		return
	}
	if req.Collation == "" {
		if req.Charset == "utf8mb4" {
			req.Collation = "utf8mb4_general_ci"
		} else {
			req.Collation = req.Charset + "_general_ci"
			if req.Charset == "utf8mb3" {
				req.Collation = "utf8_general_ci"
			}
		}
	}
	if !safeCharsetToken(req.Collation) {
		core.Err(c, 400, "排序规则格式非法")
		return
	}
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	var exists int
	if err := d.QueryRow("SELECT 1 FROM information_schema.COLLATIONS WHERE COLLATION_NAME = ? AND CHARACTER_SET_NAME = ?", req.Collation, req.Charset).Scan(&exists); err != nil {
		core.Err(c, 400, fmt.Sprintf("排序规则 %s 不属于字符集 %s 或当前数据库不支持", req.Collation, req.Charset))
		return
	}
	if _, err := d.Exec("CREATE DATABASE " + id + " CHARACTER SET " + req.Charset + " COLLATE " + req.Collation); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}

func safeCharsetToken(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

func (m *Module) mysqlDropDB(c *gin.Context) {
	name := c.Param("name")
	if systemMysqlDBs[name] {
		core.Err(c, 400, "系统库不可删除: "+name)
		return
	}
	id, idErr := mysqlIdent(name)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	if _, err := d.Exec("DROP DATABASE " + id); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}

func (m *Module) mysqlUsers(c *gin.Context) {
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	curName, curHost := currentMysqlAccount(d)
	rows, err := d.Query("SELECT user, host FROM mysql.user ORDER BY user, host")
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer rows.Close()
	cfgUser := getMysql(m.db).User
	items := []MysqlUserInfo{}
	for rows.Next() {
		var x MysqlUserInfo
		if rows.Scan(&x.User, &x.Host) == nil {
			x.System = builtinMysqlUsers[x.User] || x.User == "root"
			if curName != "" {
				x.Current = x.User == curName && x.Host == curHost
			} else {
				x.Current = x.User == cfgUser
			}
			items = append(items, x)
		}
	}
	core.OK(c, items)
}

func (m *Module) mysqlCreateUser(c *gin.Context) {
	var req struct {
		Name      string   `binding:"required"`
		Host      string   `binding:"required"`
		Password  string   `binding:"required,min=6"`
		DB        string   `json:"db"`
		Preset    string   `json:"preset"`
		Privileges []string `json:"privileges"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if strings.TrimSpace(req.Host) == "" {
		req.Host = "%"
	}
	if err := validIdent(req.Name); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	scopeExpr := ""
	privSQL := ""
	if req.DB != "" {
		var scopeErr error
		scopeExpr, scopeErr = mysqlScopeExpr(req.DB)
		if scopeErr != nil {
			core.Err(c, 400, scopeErr.Error())
			return
		}
		privSQL, scopeErr = resolveMysqlPrivs(req.Preset, req.Privileges)
		if scopeErr != nil {
			core.Err(c, 400, scopeErr.Error())
			return
		}
	}
	id, _ := mysqlIdent(req.Name)
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	if _, err := d.Exec("CREATE USER " + id + "@" + mysqlStr(req.Host) + " IDENTIFIED BY " + mysqlStr(req.Password)); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	if scopeExpr != "" {
		if _, err := d.Exec("GRANT " + privSQL + " ON " + scopeExpr + " TO " + id + "@" + mysqlStr(req.Host)); err != nil {
			// 建用户成功但授权失败：回滚刚建的空账号，避免留下半成品
			_, _ = d.Exec("DROP USER " + id + "@" + mysqlStr(req.Host))
			core.Err(c, 500, "授权失败（新建账号已回滚清理）: "+err.Error())
			return
		}
		_, _ = d.Exec("FLUSH PRIVILEGES")
	}
	core.OK(c, nil)
}

func currentMysqlAccount(d *sql.DB) (string, string) {
	var full string
	if err := d.QueryRow("SELECT CURRENT_USER()").Scan(&full); err != nil {
		return "", ""
	}
	idx := strings.LastIndex(full, "@")
	if idx <= 0 {
		return full, ""
	}
	return full[:idx], strings.Trim(full[idx+1:], "`")
}

func (m *Module) mysqlAlterPassword(c *gin.Context) {
	var req struct {
		Name     string `binding:"required"`
		Host     string `binding:"required"`
		Password string `binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if builtinMysqlUsers[req.Name] {
		core.Err(c, 400, "内置系统账号不允许修改密码")
		return
	}
	id, idErr := mysqlIdent(req.Name)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	if _, err := d.Exec("ALTER USER " + id + "@" + mysqlStr(req.Host) + " IDENTIFIED BY " + mysqlStr(req.Password)); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	cfgUpdated := false
	cfg := getMysql(m.db)
	curName, curHost := currentMysqlAccount(d)
	if curName != "" {
		cfgUpdated = req.Name == curName && req.Host == curHost
	} else {
		cfgUpdated = req.Name == cfg.User
	}
	if cfgUpdated {
		cfg.Password = req.Password
		if raw, err := json.Marshal(cfg); err == nil && core.SetSetting(m.db, core.KMysqlCfg, string(raw)) == nil {
			cfgUpdated = true
		}
	}
	core.OK(c, gin.H{"ok": true, "config_updated": cfgUpdated})
}

func (m *Module) mysqlGrants(c *gin.Context) {
	user, host := c.Query("user"), c.Query("host")
	if err := validIdent(user); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	if host == "" {
		host = "%"
	}
	id, _ := mysqlIdent(user)
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	rows, err := d.Query("SHOW GRANTS FOR " + id + "@" + mysqlStr(host))
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer rows.Close()
	lines := []string{}
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			lines = append(lines, s)
		}
	}
	core.OK(c, gin.H{"grants": lines, "scopes": parseMysqlGrants(lines)})
}

func (m *Module) mysqlGrant(c *gin.Context) {
	var req struct {
		User       string   `binding:"required"`
		Host       string   `binding:"required"`
		DB         string   `binding:"required"`
		Preset     string   `json:"preset"`
		Privileges []string `json:"privileges"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	userId, idErr := mysqlIdent(req.User)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	if builtinMysqlUsers[req.User] {
		core.Err(c, 400, "内置系统账号不允许调整权限")
		return
	}
	scopeExpr, scopeErr := mysqlScopeExpr(req.DB)
	if scopeErr != nil {
		core.Err(c, 400, scopeErr.Error())
		return
	}
	privSQL, privErr := resolveMysqlPrivs(req.Preset, req.Privileges)
	if privErr != nil {
		core.Err(c, 400, privErr.Error())
		return
	}
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	var cnt int
	if err := d.QueryRow("SELECT COUNT(*) FROM mysql.user WHERE user = ? AND host = ?", req.User, req.Host).Scan(&cnt); err == nil && cnt == 0 {
		core.Err(c, 400, "用户不存在（或 Host 不匹配），请先创建用户再授权")
		return
	}
	if _, err := d.Exec("GRANT " + privSQL + " ON " + scopeExpr + " TO " + userId + "@" + mysqlStr(req.Host)); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	_, _ = d.Exec("FLUSH PRIVILEGES")
	core.OK(c, nil)
}

func (m *Module) mysqlRevoke(c *gin.Context) {
	var req struct {
		User string `binding:"required"`
		Host string `binding:"required"`
		DB   string `binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	userId, idErr := mysqlIdent(req.User)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	if builtinMysqlUsers[req.User] {
		core.Err(c, 400, "内置系统账号不允许调整权限")
		return
	}
	scopeExpr, scopeErr := mysqlScopeExpr(req.DB)
	if scopeErr != nil {
		core.Err(c, 400, scopeErr.Error())
		return
	}
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	if _, err := d.Exec("REVOKE ALL PRIVILEGES ON " + scopeExpr + " FROM " + userId + "@" + mysqlStr(req.Host)); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	_, _ = d.Exec("FLUSH PRIVILEGES")
	core.OK(c, nil)
}

func (m *Module) mysqlDropUser(c *gin.Context) {
	name, host := c.Param("name"), c.Param("host")
	if builtinMysqlUsers[name] {
		core.Err(c, 400, name+" 是 MySQL 内置系统账号（供服务器内部组件使用），不可删除")
		return
	}
	if name == "root" {
		core.Err(c, 400, "root 账号被面板用于管理数据库，不可删除；如需隔离请另建账号")
		return
	}
	if name == getMysql(m.db).User {
		core.Err(c, 400, "该账号是面板当前连接数据库使用的凭据，删除会导致面板无法管理数据库")
		return
	}
	userId, idErr := mysqlIdent(name)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	d, ok := m.mysqlConn(c)
	if !ok {
		return
	}
	defer d.Close()
	if _, err := d.Exec("DROP USER " + userId + "@" + mysqlStr(host)); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}
