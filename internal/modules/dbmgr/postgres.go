package dbmgr

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"cnb.cool/hanyuxin/panel/internal/core"
)

type PgDBInfo struct {
	Name        string `json:"name"`
	Owner       string `json:"owner"`
	Encoding    string `json:"encoding"`
	SizeBytes   int64  `json:"size_bytes"`
	Connections int64  `json:"connections"`
}

type PgUserInfo struct {
	Name      string `json:"name"`
	Superuser bool   `json:"superuser"`
	CreateDB  bool   `json:"createdb"`
	CreateRole bool  `json:"createrole"`
	System    bool   `json:"system"`
	Current   bool   `json:"current"`
}

func pgConnTo(ctx context.Context, cfg PgCfg, database string) (*pgx.Conn, error) {
	dsn := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.User, cfg.Password),
		Host:   fmt.Sprintf("%s:%d", cfg.Host, cfg.Port),
		Path:   "/" + database,
	}
	dsn.RawQuery = url.Values{"sslmode": []string{cfg.SSLMode}}.Encode()
	return pgx.Connect(ctx, dsn.String())
}

func (m *Module) pgList(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	conn, err := pgConn(ctx, getPg(m.db))
	if err != nil {
		if connErr(err) {
			core.Err(c, 400, "PostgreSQL 服务未运行或连接已断开，请检查连接配置")
			return
		}
		core.Err(c, 500, err.Error())
		return
	}
	defer conn.Close(ctx)
	rows, err := conn.Query(ctx, `SELECT d.datname, pg_get_userbyid(d.datdba), pg_encoding_to_char(d.encoding),
		pg_database_size(d.datname), (SELECT count(*) FROM pg_stat_activity a WHERE a.datname = d.datname)
		FROM pg_database d WHERE NOT d.datistemplate ORDER BY d.datname`)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer rows.Close()
	items := []PgDBInfo{}
	for rows.Next() {
		var x PgDBInfo
		if rows.Scan(&x.Name, &x.Owner, &x.Encoding, &x.SizeBytes, &x.Connections) == nil {
			items = append(items, x)
		}
	}
	core.OK(c, items)
}

func (m *Module) pgCreateDB(c *gin.Context) {
	var req struct {
		Name  string `binding:"required"`
		Owner string `json:"owner"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	id, idErr := pgIdent(req.Name)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	conn, err := pgConn(ctx, getPg(m.db))
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer conn.Close(ctx)
	stmt := "CREATE DATABASE " + id
	if req.Owner != "" {
		ownerId, ownerErr := pgIdent(req.Owner)
		if ownerErr != nil {
			core.Err(c, 400, ownerErr.Error())
			return
		}
		var exists bool
		if err := conn.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname = $1)", req.Owner).Scan(&exists); err != nil || !exists {
			core.Err(c, 400, "属主角色不存在: "+req.Owner)
			return
		}
		stmt += " OWNER " + ownerId
	}
	if _, err := conn.Exec(ctx, stmt); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}

func (m *Module) pgDropDB(c *gin.Context) {
	name := c.Param("name")
	if name == "postgres" {
		core.Err(c, 400, "postgres 是面板维持管理连接的系统默认库，不可删除")
		return
	}
	id, idErr := pgIdent(name)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	conn, err := pgConn(ctx, getPg(m.db))
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer conn.Close(ctx)
	if c.Query("force") != "0" {
		// 默认断开该库残留会话，避免 DROP DATABASE 因活跃连接失败
		_, _ = conn.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()", name)
	}
	if _, err := conn.Exec(ctx, "DROP DATABASE "+id); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}

func (m *Module) pgUsers(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	conn, err := pgConn(ctx, getPg(m.db))
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer conn.Close(ctx)
	rows, err := conn.Query(ctx, "SELECT rolname, rolsuper, rolcreatedb, rolcreaterole FROM pg_roles WHERE rolcanlogin ORDER BY rolname")
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer rows.Close()
	cfgUser := getPg(m.db).User
	items := []PgUserInfo{}
	for rows.Next() {
		var x PgUserInfo
		if rows.Scan(&x.Name, &x.Superuser, &x.CreateDB, &x.CreateRole) == nil {
			x.System = x.Name == "postgres"
			x.Current = x.Name == cfgUser
			items = append(items, x)
		}
	}
	core.OK(c, items)
}

func (m *Module) pgCreateUser(c *gin.Context) {
	var req struct {
		Name      string `binding:"required"`
		Password  string `binding:"required,min=6"`
		Superuser bool   `json:"superuser"`
		CreateDB  bool   `json:"createdb"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	id, idErr := pgIdent(req.Name)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	conn, err := pgConn(ctx, getPg(m.db))
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer conn.Close(ctx)
	stmt := fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s' %s %s",
		id, sqlStr(req.Password), map[bool]string{true: "SUPERUSER", false: "NOSUPERUSER"}[req.Superuser], map[bool]string{true: "CREATEDB", false: "NOCREATEDB"}[req.CreateDB])
	if _, err := conn.Exec(ctx, stmt); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, nil)
}

func (m *Module) pgAlterPassword(c *gin.Context) {
	var req struct {
		Name     string `binding:"required"`
		Password string `binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	id, idErr := pgIdent(req.Name)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	conn, err := pgConn(ctx, getPg(m.db))
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "ALTER ROLE "+id+" WITH PASSWORD '"+sqlStr(req.Password)+"'"); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	cfgUpdated := false
	cfg := getPg(m.db)
	if req.Name == cfg.User {
		cfg.Password = req.Password
		if raw, err := json.Marshal(cfg); err == nil && core.SetSetting(m.db, core.KPgCfg, string(raw)) == nil {
			cfgUpdated = true
		}
	}
	core.OK(c, gin.H{"ok": true, "config_updated": cfgUpdated})
}

// pgPresetSQL 生成针对目标库 + public schema 的权限语句（需在目标库连接的事务内执行）。
func pgPresetSQL(dbId, roleId, preset string) ([]string, error) {
	stmts := []string{
		`REVOKE ALL PRIVILEGES ON DATABASE ` + dbId + ` FROM ` + roleId,
		`REVOKE ALL PRIVILEGES ON SCHEMA public FROM ` + roleId,
		`REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM ` + roleId,
		`REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM ` + roleId,
	}
	grant := func(dbPriv, schemaPriv, tablePriv, seqPriv string) {
		stmts = append(stmts,
			`GRANT `+dbPriv+` ON DATABASE `+dbId+` TO `+roleId,
			`GRANT `+schemaPriv+` ON SCHEMA public TO `+roleId,
			`GRANT `+tablePriv+` ON ALL TABLES IN SCHEMA public TO `+roleId,
			`GRANT `+seqPriv+` ON ALL SEQUENCES IN SCHEMA public TO `+roleId,
			`ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT `+tablePriv+` ON TABLES TO `+roleId,
			`ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT `+seqPriv+` ON SEQUENCES TO `+roleId,
		)
	}
	switch preset {
	case "", "all":
		grant("ALL PRIVILEGES", "ALL PRIVILEGES", "ALL PRIVILEGES", "ALL PRIVILEGES")
	case "readwrite":
		grant("CONNECT, CREATE, TEMPORARY", "USAGE, CREATE", "SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER", "USAGE, SELECT, UPDATE")
	case "readonly":
		grant("CONNECT", "USAGE", "SELECT", "SELECT")
	default:
		return nil, fmt.Errorf("权限预设需为 all / readwrite / readonly")
	}
	return stmts, nil
}

func (m *Module) pgGrant(c *gin.Context) {
	var req struct {
		User   string `binding:"required"`
		DB     string `binding:"required"`
		Preset string `json:"preset"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	roleId, roleErr := pgIdent(req.User)
	if roleErr != nil {
		core.Err(c, 400, roleErr.Error())
		return
	}
	dbId, dbErr := pgIdent(req.DB)
	if dbErr != nil {
		core.Err(c, 400, dbErr.Error())
		return
	}
	stmts, presetErr := pgPresetSQL(dbId, roleId, req.Preset)
	if presetErr != nil {
		core.Err(c, 400, presetErr.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	cfg := getPg(m.db)
	conn, err := pgConnTo(ctx, cfg, req.DB)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, stmt := range stmts {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			core.Err(c, 500, "授权失败（已整体回滚）: "+err.Error())
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, gin.H{"ok": true, "statements": strconv.Itoa(len(stmts))})
}

func (m *Module) pgDropUser(c *gin.Context) {
	name := c.Param("name")
	if name == "postgres" {
		core.Err(c, 400, "postgres 是 PostgreSQL 内置超级用户，不可删除")
		return
	}
	if name == getPg(m.db).User {
		core.Err(c, 400, "该角色是面板当前连接数据库使用的账号，删除会导致面板无法连接")
		return
	}
	id, idErr := pgIdent(name)
	if idErr != nil {
		core.Err(c, 400, idErr.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	conn, err := pgConn(ctx, getPg(m.db))
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "DROP ROLE "+id); err != nil {
		msg := err.Error()
		if strings.Contains(msg, "depend on it") {
			msg = "该角色仍拥有数据库或表等对象，请先清理或移交这些对象后再删除（" + msg + "）"
		}
		core.Err(c, 500, msg)
		return
	}
	core.OK(c, nil)
}
