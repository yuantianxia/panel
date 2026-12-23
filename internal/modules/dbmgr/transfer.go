package dbmgr

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/dbbackup"
	"cnb.cool/hanyuxin/panel/internal/execx"
)

// defaultExportDir 位于面板 dataDir 之外：filem 安全策略禁止浏览 dataDir，
// 导出到这里才能保证「跳转至所在文件夹」在文件管理中可用。
const defaultExportDir = "/var/backups/clupanel"

func pathWithinDir(child, parent string) bool {
	rel, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(child))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isAbsPathAnyOS(s string) bool {
	return filepath.IsAbs(s) || strings.HasPrefix(filepath.ToSlash(s), "/")
}

func cleanExportDir(raw, dataDir string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = defaultExportDir
	}
	if strings.ContainsAny(s, "\n\r\x00") {
		return "", fmt.Errorf("导出目录包含非法字符")
	}
	clean := filepath.Clean(s)
	if !isAbsPathAnyOS(clean) {
		return "", fmt.Errorf("导出目录需为服务器绝对路径（如 %s）", defaultExportDir)
	}
	if clean == "/" || clean == string(filepath.Separator) || (filepath.VolumeName(clean) != "" && filepath.Dir(clean) == clean) {
		return "", fmt.Errorf("不能导出到磁盘根目录")
	}
	if dataDir != "" {
		if absChild, err := filepath.Abs(clean); err == nil {
			if absData, err2 := filepath.Abs(dataDir); err2 == nil && pathWithinDir(absChild, absData) {
				return "", fmt.Errorf("导出目录不能位于面板数据目录（%s）内，文件管理无法访问该目录", absData)
			}
		}
	}
	return clean, nil
}

func isSQLFileName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".sql") || strings.HasSuffix(lower, ".sql.gz")
}

func sqlDecompressCmd(path string) string {
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		return "gunzip -c --"
	}
	return "cat --"
}

func mysqlImportScript(path, host string, port int, user, password, database string) string {
	// 剥离 dump 自带的建库/切库语句，防止导入新库时 USE 把表写回源库。
	return fmt.Sprintf("set -o pipefail\nexport MYSQL_PWD=%s\n%s %s | sed -e '/^USE /d' -e '/^CREATE DATABASE /d' | mysql --default-character-set=utf8mb4 -h %s -P %d -u %s %s",
		shQuote(password), sqlDecompressCmd(path), shQuote(path), shQuote(host), port, shQuote(user), shQuote(database))
}

// postgresImportScript 支持 .sql 与 .sql.gz：先完整落盘校验再单事务执行，
// 避免 gzip 损坏时半截 SQL 已被提交。
func postgresImportScript(path, host string, port int, user, password, sslMode, database string) string {
	return fmt.Sprintf(`set -eu
umask 077
stage=$(mktemp -d) || exit 1
trap 'rm -rf -- "$stage"' EXIT
export PGPASSWORD=%s
export PGSSLMODE=%s
%s %s > "$stage/import.sql"
psql -X --set=ON_ERROR_STOP=1 --single-transaction -h %s -p %d -U %s -d %s --file="$stage/import.sql"
`, shQuote(password), shQuote(sslMode), sqlDecompressCmd(path), shQuote(path), shQuote(host), port, shQuote(user), shQuote(database))
}

// exportCreate 将数据库导出（mysqldump / pg_dump + gzip）到指定服务器目录。
func (m *Module) exportCreate(c *gin.Context) {
	var req struct {
		Engine   string `json:"engine" binding:"required"`
		Database string `json:"database" binding:"required"`
		Dir      string `json:"dir"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	job := dbbackup.Request{Engine: req.Engine, Database: req.Database}
	if err := job.Validate(); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	dir, err := cleanExportDir(req.Dir, m.dataDir)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		core.Err(c, 500, "创建导出目录失败: "+err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 25*time.Minute)
	defer cancel()
	f, err := dbbackup.CreateExport(ctx, m.db, dir, job)
	if err != nil {
		core.Err(c, 500, err.Error())
		return
	}
	core.OK(c, gin.H{
		"file": f.Name, "dir": dir, "size": f.Size,
		"time": time.Now().Format("2006-01-02 15:04:05"),
	})
}

func (m *Module) exportList(c *gin.Context) {
	dir, err := cleanExportDir(c.Query("dir"), m.dataDir)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	files := []gin.H{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			core.OK(c, gin.H{"dir": dir, "files": files})
			return
		}
		core.Err(c, 500, "读取导出目录失败: "+err.Error())
		return
	}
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
		files = append(files, gin.H{
			"file": e.Name(), "engine": f.Engine, "database": f.Database,
			"size": size, "time": modTime.Format("2006-01-02 15:04:05"),
		})
	}
	sort.Slice(files, func(i, j int) bool { return files[i]["time"].(string) > files[j]["time"].(string) })
	core.OK(c, gin.H{"dir": dir, "files": files})
}

func (m *Module) exportDownload(c *gin.Context) {
	dir, err := cleanExportDir(c.Query("dir"), m.dataDir)
	if err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	name := c.Query("file")
	if _, ok := dbbackup.Parse(name); !ok {
		core.Err(c, 400, "文件名非法")
		return
	}
	p := filepath.Join(dir, name)
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() {
		core.Err(c, 404, "导出文件不存在")
		return
	}
	c.FileAttachment(p, name)
}

func (m *Module) importSQL(c *gin.Context) {
	var req struct {
		Engine   string `json:"engine" binding:"required"`
		Database string `json:"database" binding:"required"`
		File     string `json:"file"`    // 备份中心（dataDir/backups）内的文件名
		Path     string `json:"path"`    // 服务器绝对路径（.sql 或 .sql.gz）
		CreateDB bool   `json:"create_db"`
		Force    bool   `json:"force"`
		Cleanup  bool   `json:"cleanup"` // 导入结束后删除上传暂存文件（仅对 path 生效）
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		core.BindErr(c, err)
		return
	}
	if req.Engine != "mysql" && req.Engine != "pg" {
		core.Err(c, 400, "engine 需为 mysql 或 pg")
		return
	}
	if err := validIdent(req.Database); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	if !req.Force {
		core.Err(c, 400, "导入会执行 SQL 语句，需确认风险后传 force=true")
		return
	}

	var sourcePath string
	if req.File != "" {
		if filepath.Base(req.File) != req.File || !isSQLFileName(req.File) {
			core.Err(c, 400, "备份文件名非法（仅支持 .sql / .sql.gz）")
			return
		}
		sourcePath = filepath.Join(m.backupsDir(), req.File)
	} else if strings.TrimSpace(req.Path) != "" {
		raw := strings.TrimSpace(req.Path)
		if strings.ContainsAny(raw, "\n\r\x00") {
			core.Err(c, 400, "文件路径包含非法字符")
			return
		}
		clean := filepath.Clean(raw)
		if !isAbsPathAnyOS(clean) || !isSQLFileName(clean) {
			core.Err(c, 400, "服务器文件需为绝对路径，且以 .sql 或 .sql.gz 结尾")
			return
		}
		if absP, err := filepath.Abs(clean); err == nil {
			if absData, err2 := filepath.Abs(m.dataDir); err2 == nil && pathWithinDir(absP, absData) {
				core.Err(c, 400, "不能从面板数据目录导入文件")
				return
			}
		}
		sourcePath = clean
	} else {
		core.Err(c, 400, "请提供备份文件名 file 或服务器文件路径 path")
		return
	}
	fi, err := os.Stat(sourcePath)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		core.Err(c, 400, "导入文件不存在或为空文件")
		return
	}
	if req.Cleanup && req.Path != "" {
		defer func() { _ = os.Remove(sourcePath) }()
	}

	if req.Engine == "mysql" {
		if err := m.mysqlEnsureTargetDB(req.Database, req.CreateDB); err != nil {
			core.Err(c, 400, err.Error())
			return
		}
		cfg := getMysql(m.db)
		script := mysqlImportScript(sourcePath, cfg.Host, cfg.Port, cfg.User, cfg.Password, req.Database)
		ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Minute)
		defer cancel()
		if out, code, runErr := execx.RunShellContext(ctx, "dbmgr:import", script); runErr != nil {
			core.Err(c, 500, fmt.Sprintf("导入失败(exit %d): %s", code, tailOf(out)))
			return
		}
		core.OK(c, gin.H{"ok": true, "database": req.Database})
		return
	}

	if err := m.pgEnsureTargetDB(req.Database, req.CreateDB); err != nil {
		core.Err(c, 400, err.Error())
		return
	}
	cfg := getPg(m.db)
	script := postgresImportScript(sourcePath, cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.SSLMode, req.Database)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Minute)
	defer cancel()
	if out, code, runErr := execx.RunShellContext(ctx, "dbmgr:import", script); runErr != nil {
		core.Err(c, 500, fmt.Sprintf("导入失败(exit %d): %s", code, tailOf(out)))
		return
	}
	core.OK(c, gin.H{"ok": true, "database": req.Database})
}

func (m *Module) mysqlEnsureTargetDB(database string, createDB bool) error {
	d, err := mysqlDB(getMysql(m.db))
	if err != nil {
		return err
	}
	defer d.Close()
	var cnt int
	if err := d.QueryRow("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = ?", database).Scan(&cnt); err != nil {
		return fmt.Errorf("查询目标数据库失败: %w", err)
	}
	if cnt > 0 {
		return nil
	}
	if !createDB {
		return fmt.Errorf("目标数据库「%s」不存在，可勾选「目标库不存在时自动创建」", database)
	}
	id, err := mysqlIdent(database)
	if err != nil {
		return err
	}
	if _, err := d.Exec("CREATE DATABASE " + id + " CHARACTER SET utf8mb4"); err != nil {
		return fmt.Errorf("自动创建目标数据库失败: %w", err)
	}
	return nil
}

func (m *Module) pgEnsureTargetDB(database string, createDB bool) error {
	cfg := getPg(m.db)
	base := fmt.Sprintf("export PGPASSWORD=%s\nexport PGSSLMODE=%s\npsql -X -h %s -p %d -U %s -d postgres ",
		shQuote(cfg.Password), shQuote(cfg.SSLMode), shQuote(cfg.Host), cfg.Port, shQuote(cfg.User))
	query := shQuote(fmt.Sprintf("SELECT 1 FROM pg_database WHERE datname = '%s'", sqlStr(database)))
	out, code, err := execx.RunShell("dbmgr:pg-check-db", 30*time.Second, base+"-tAc "+query)
	if err != nil {
		return fmt.Errorf("检查目标数据库失败(exit %d): %s", code, tailOf(out))
	}
	found := false
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "1" {
			found = true
			break
		}
	}
	if found {
		return nil
	}
	if !createDB {
		return fmt.Errorf("目标数据库「%s」不存在，可勾选「目标库不存在时自动创建」", database)
	}
	ident, err := pgIdent(database)
	if err != nil {
		return err
	}
	out, code, err = execx.RunShell("dbmgr:pg-create-db", 60*time.Second, base+"-c "+shQuote("CREATE DATABASE "+ident))
	if err != nil {
		return fmt.Errorf("自动创建目标数据库失败(exit %d): %s", code, tailOf(out))
	}
	return nil
}
