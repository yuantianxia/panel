package dbmgr

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/dbbackup"
	"cnb.cool/hanyuxin/panel/internal/execx"
)

func (m *Module) backupsDir() string {
	dir := filepath.Join(m.dataDir, "backups")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

type backupReq struct {
	Engine   string `json:"engine" binding:"required"`
	Database string `json:"database" binding:"required"`
}

func (m *Module) backupCreate(c *gin.Context) {
	var req backupReq
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	job := dbbackup.Request{Engine: req.Engine, Database: req.Database}
	if err := job.Validate(); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Minute)
	defer cancel()
	f, err := dbbackup.Create(ctx, m.db, m.backupsDir(), job)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, gin.H{"file": f.Name, "size": f.Size})
}

func (m *Module) backupList(c *gin.Context) {
	dir := m.backupsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		core.OK(c, []gin.H{})
		return
	}
	out := make([]gin.H, 0, len(entries))
	for _, e := range entries {
		f, ok := dbbackup.Parse(e.Name())
		if !ok || !e.Type().IsRegular() {
			continue
		}
		fi, _ := e.Info()
		var size int64
		var modTime time.Time
		if fi != nil {
			size = fi.Size()
			modTime = fi.ModTime()
		}
		out = append(out, gin.H{
			"file":     e.Name(),
			"engine":   f.Engine,
			"database": f.Database,
			"task_id":  f.TaskID,
			"size":     size,
			"time":     modTime.Format("2006-01-02 15:04:05"),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["time"].(string) > out[j]["time"].(string)
	})
	core.OK(c, out)
}

func (m *Module) backupDownload(c *gin.Context) {
	name := c.Query("file")
	if _, ok := dbbackup.Parse(name); !ok {
		core.Err(c, 400, "文件名非法")
		return
	}
	p := filepath.Join(m.backupsDir(), name)
	if _, err := os.Stat(p); err != nil {
		core.Err(c, 404, "备份不存在")
		return
	}
	c.FileAttachment(p, name)
}

func (m *Module) backupDelete(c *gin.Context) {
	name := c.Query("file")
	if _, ok := dbbackup.Parse(name); !ok {
		core.Err(c, 400, "文件名非法")
		return
	}
	if err := os.Remove(filepath.Join(m.backupsDir(), name)); err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, gin.H{"ok": true})
}

// backupRestore 执行恢复：MySQL 按 dump 覆盖；PostgreSQL 若目标库已被删除先自动重建空库，
// 再在单事务中导入（不清空现有库，对象冲突整体回滚）。需 force=true 确认。
func (m *Module) backupRestore(c *gin.Context) {
	var req struct {
		File  string `json:"file" binding:"required"`
		Force bool   `json:"force"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if !req.Force {
		core.Err(c, 400, "恢复会执行备份 SQL，需传 force=true 确认")
		return
	}
	f, ok := dbbackup.Parse(req.File)
	if !ok {
		core.Err(c, 400, "文件名非法")
		return
	}
	engine, database := f.Engine, f.Database
	backupPath := filepath.Join(m.backupsDir(), req.File)
	if _, err := os.Stat(backupPath); err != nil {
		core.Err(c, 404, "备份文件不存在")
		return
	}
	if engine == "mysql" {
		cfg := getMysql(m.db)
		script := fmt.Sprintf("set -o pipefail\nexport MYSQL_PWD=%s\ngunzip -c %s | mysql -h %s -P %d -u %s %s",
			shQuote(cfg.Password), shQuote(backupPath), shQuote(cfg.Host), cfg.Port, shQuote(cfg.User), shQuote(database))
		if out, code, err := execx.RunShell("dbmgr:restore", 30*time.Minute, script); err != nil {
			core.Err(c, 500, fmt.Sprintf("恢复失败(exit %d): %s", code, tailOf(out)))
			return
		}
		core.OK(c, gin.H{"ok": true})
		return
	}
	cfg := getPg(m.db)
	// database 来自 dbbackup.Parse 白名单（仅字母数字下划线），可安全嵌入引号。
	env := fmt.Sprintf("export PGPASSWORD=%s\nexport PGSSLMODE=%s\n", shQuote(cfg.Password), shQuote(cfg.SSLMode))
	ensureDB := fmt.Sprintf("psql -X -h %s -p %d -U %s -d postgres -tAc \"SELECT 1 FROM pg_database WHERE datname = '%s'\" | grep -q 1 || psql -X -h %s -p %d -U %s -d postgres -c 'CREATE DATABASE \"%s\"'\n",
		shQuote(cfg.Host), cfg.Port, shQuote(cfg.User), database,
		shQuote(cfg.Host), cfg.Port, shQuote(cfg.User), database)
	if out, code, err := execx.RunShell("dbmgr:ensure-db", 60*time.Second, env+ensureDB); err != nil {
		core.Err(c, 500, fmt.Sprintf("检查/创建目标库失败(exit %d): %s", code, tailOf(out)))
		return
	}
	script := postgresRestoreScript(backupPath, cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.SSLMode, database)
	if out, code, err := execx.RunShell("dbmgr:restore", 30*time.Minute, script); err != nil {
		core.Err(c, 500, fmt.Sprintf("恢复失败(exit %d): %s", code, tailOf(out)))
		return
	}
	core.OK(c, gin.H{"ok": true})
}

// postgresRestoreScript 仅支持本模块 pg_dump 生成的普通 SQL（无 --create）。
// 必须先完整解压校验，再启动事务：流式管道在 gzip 尾部损坏时可能已被 psql 提交。
func postgresRestoreScript(path, host string, port int, user, password, sslMode, database string) string {
	return fmt.Sprintf(`set -eu
umask 077
stage=$(mktemp -d) || exit 1
trap 'rm -rf -- "$stage"' EXIT
export PGPASSWORD=%s
export PGSSLMODE=%s
gunzip -c -- %s > "$stage/restore.sql" || exit 1
psql -X --set=ON_ERROR_STOP=1 --single-transaction -h %s -p %d -U %s -d %s --file="$stage/restore.sql"
`, shQuote(password), shQuote(sslMode), shQuote(path), shQuote(host), port, shQuote(user), shQuote(database))
}
