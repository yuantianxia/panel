// Package dbbackup 统一手动与计划任务的数据库备份发布、解析和保留策略。
package dbbackup

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/execx"
)

const stampFormat = "20060102-150405"

var (
	publishMu  sync.Mutex
	databaseRE = regexp.MustCompile("^[A-Za-z0-9_]+$")
	fileRE     = regexp.MustCompile("^db-(mysql|pg)-([A-Za-z0-9_]+)-([0-9]{8}-[0-9]{6})(?:-task([1-9][0-9]*))?(?:-([1-9][0-9]*))?\\.sql\\.gz$")
)

// TaskID=0 表示手动或历史归属未知，只允许自动清理显式标记了同一任务的包。
type Request struct {
	Engine, Database string
	TaskID           uint
	Keep             int
}

func (r Request) Validate() error {
	if r.Engine != "mysql" && r.Engine != "pg" {
		return fmt.Errorf("engine 需为 mysql 或 pg")
	}
	if !databaseRE.MatchString(r.Database) {
		return fmt.Errorf("数据库名非法")
	}
	return nil
}

type File struct {
	Engine, Database, Name string
	TaskID                 uint
	stamp                  string
	seq                    uint64
	Size                   int64
}

func Parse(name string) (File, bool) {
	m := fileRE.FindStringSubmatch(name)
	if m == nil {
		return File{}, false
	}
	if _, err := time.Parse(stampFormat, m[3]); err != nil {
		return File{}, false
	}
	f := File{Engine: m[1], Database: m[2], Name: name, stamp: m[3]}
	if m[4] != "" {
		id, err := strconv.ParseUint(m[4], 10, strconv.IntSize)
		if err != nil {
			return File{}, false
		}
		f.TaskID = uint(id)
	}
	if m[5] != "" {
		seq, err := strconv.ParseUint(m[5], 10, 64)
		if err != nil {
			return File{}, false
		}
		f.seq = seq
	}
	return f, true
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }

func mysqlDumpScript(host string, port int, user, password, database, tmp string, includeCreateDB bool) string {
	dbArg := quote(database)
	if includeCreateDB {
		dbArg = "--databases " + dbArg
	}
	return "set -o pipefail\nexport MYSQL_PWD=" + quote(password) + "\n" +
		"GTID_OPT=\"\"\nif mysqldump --help 2>/dev/null | grep -q -- \"--set-gtid-purged\"; then GTID_OPT=\"--set-gtid-purged=OFF\"; fi\n" +
		"TSPACE_OPT=\"\"\nif mysqldump --help 2>/dev/null | grep -q -- \"--no-tablespaces\"; then TSPACE_OPT=\"--no-tablespaces\"; fi\n" +
		fmt.Sprintf("mysqldump -h %s -P %d -u %s --single-transaction --routines $GTID_OPT $TSPACE_OPT %s | gzip > %s",
			quote(host), port, quote(user), dbArg, quote(tmp))
}

// CreateExport 导出单库内容（不含 CREATE DATABASE / USE），便于跨库名导入或恢复到新库。
func CreateExport(ctx context.Context, db *gorm.DB, dir string, req Request) (File, error) {
	return publish(ctx, dir, req, time.Now(), func(ctx context.Context, tmp string) error {
		var cfg struct {
			Host, User, Password string
			Port                 int
			SSLMode              string `json:"ssl_mode"`
		}
		key := core.KMysqlCfg
		if req.Engine == "pg" {
			key = core.KPgCfg
		}
		if raw := core.GetSetting(db, key); raw != "" {
			if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
				return fmt.Errorf("数据库配置无效: %w", err)
			}
		}
		if cfg.Host == "" {
			cfg.Host = "127.0.0.1"
		}
		var script string
		if req.Engine == "mysql" {
			if cfg.Port == 0 {
				cfg.Port = 3306
			}
			if cfg.User == "" {
				cfg.User = "root"
			}
			script = mysqlDumpScript(cfg.Host, cfg.Port, cfg.User, cfg.Password, req.Database, tmp, false)
		} else {
			if cfg.Port == 0 {
				cfg.Port = 5432
			}
			if cfg.SSLMode == "" {
				cfg.SSLMode = "disable"
			}
			script = fmt.Sprintf("set -o pipefail\nexport PGPASSWORD=%s\nexport PGSSLMODE=%s\npg_dump -h %s -p %d -U %s -d %s | gzip > %s",
				quote(cfg.Password), quote(cfg.SSLMode), quote(cfg.Host), cfg.Port, quote(cfg.User), quote(req.Database), quote(tmp))
		}
		out, code, err := execx.RunShellContext(ctx, "db:export", script)
		if err != nil {
			if len(out) > 600 {
				out = out[len(out)-600:]
			}
			return fmt.Errorf("导出失败(exit %d): %w %s", code, err, strings.TrimSpace(out))
		}
		return nil
	})
}

func Create(ctx context.Context, db *gorm.DB, dir string, req Request) (File, error) {
	return publish(ctx, dir, req, time.Now(), func(ctx context.Context, tmp string) error {
		var cfg struct {
			Host, User, Password string
			Port                 int
			SSLMode              string `json:"ssl_mode"`
		}
		key := core.KMysqlCfg
		if req.Engine == "pg" {
			key = core.KPgCfg
		}
		if raw := core.GetSetting(db, key); raw != "" {
			if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
				return fmt.Errorf("数据库配置无效: %w", err)
			}
		}
		if cfg.Host == "" {
			cfg.Host = "127.0.0.1"
		}
		var script string
		if req.Engine == "mysql" {
			if cfg.Port == 0 {
				cfg.Port = 3306
			}
			if cfg.User == "" {
				cfg.User = "root"
			}
			script = mysqlDumpScript(cfg.Host, cfg.Port, cfg.User, cfg.Password, req.Database, tmp, true)
		} else {
			if cfg.Port == 0 {
				cfg.Port = 5432
			}
			if cfg.SSLMode == "" {
				cfg.SSLMode = "disable"
			}
			script = fmt.Sprintf("set -o pipefail\nexport PGPASSWORD=%s\nexport PGSSLMODE=%s\npg_dump -h %s -p %d -U %s -d %s | gzip > %s",
				quote(cfg.Password), quote(cfg.SSLMode), quote(cfg.Host), cfg.Port, quote(cfg.User), quote(req.Database), quote(tmp))
		}
		out, code, err := execx.RunShellContext(ctx, "db:backup", script)
		if err != nil {
			if len(out) > 600 {
				out = out[len(out)-600:]
			}
			return fmt.Errorf("备份失败(exit %d): %w %s", code, err, strings.TrimSpace(out))
		}
		return nil
	})
}

// 只在 gzip 完整读到 EOF、临时文件同步完毕后发布。同卷硬链接原子建名且不会覆盖旧包。
func publish(ctx context.Context, dir string, req Request, now time.Time, dump func(context.Context, string) error) (File, error) {
	if err := req.Validate(); err != nil {
		return File{}, err
	}
	if err := ctx.Err(); err != nil {
		return File{}, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return File{}, err
	}
	tmp, err := os.CreateTemp(dir, ".db-backup-*")
	if err != nil {
		return File{}, err
	}
	defer os.Remove(tmp.Name())
	if err = tmp.Close(); err != nil {
		return File{}, err
	}
	if err = dump(ctx, tmp.Name()); err != nil {
		return File{}, err
	}
	size, err := verify(ctx, tmp.Name())
	if err != nil {
		return File{}, fmt.Errorf("校验备份失败，未发布: %w", err)
	}
	// 仅发布与清理串行，慢速导出、校验可并行。
	publishMu.Lock()
	defer publishMu.Unlock()
	prefix := fmt.Sprintf("db-%s-%s-%s", req.Engine, req.Database, now.Format(stampFormat))
	if req.TaskID != 0 {
		prefix += fmt.Sprintf("-task%d", req.TaskID)
	}
	for n := 0; ; n++ {
		if err = ctx.Err(); err != nil {
			return File{}, err
		}
		name := prefix
		if n > 0 {
			name += fmt.Sprintf("-%d", n)
		}
		name += ".sql.gz"
		if err = os.Link(tmp.Name(), filepath.Join(dir, name)); os.IsExist(err) {
			continue
		}
		if err != nil {
			return File{}, fmt.Errorf("无法无覆盖发布备份: %w", err)
		}
		f, _ := Parse(name)
		f.Size = size
		if req.TaskID > 0 && req.Keep > 0 {
			if err = prune(dir, req, name); err != nil {
				return f, fmt.Errorf("已发布 %s，清理旧备份失败: %w", name, err)
			}
		}
		return f, nil
	}
}

func verify(ctx context.Context, path string) (int64, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	buf := make([]byte, 64<<10)
	var total int64
	for {
		if err = ctx.Err(); err != nil {
			return 0, err
		}
		n, readErr := gz.Read(buf)
		total += int64(n)
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return 0, readErr
		}
	}
	if total == 0 {
		return 0, fmt.Errorf("数据库导出内容为空")
	}
	if err = f.Sync(); err != nil {
		return 0, err
	}
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return info.Size(), f.Close()
}

func prune(dir string, req Request, published string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var files []File
	for _, e := range entries {
		f, ok := Parse(e.Name())
		if ok && e.Type().IsRegular() && f.TaskID == req.TaskID && f.Engine == req.Engine && f.Database == req.Database {
			files = append(files, f)
		}
	}
	sort.Slice(files, func(i, j int) bool {
		// 同秒多次轮换可能复用空出的序号，始终保留刚发布的一份。
		if files[i].Name == published || files[j].Name == published {
			return files[i].Name == published && i != j
		}
		if files[i].stamp != files[j].stamp {
			return files[i].stamp > files[j].stamp
		}
		return files[i].seq > files[j].seq
	})
	for i := req.Keep; i < len(files); i++ {
		if err := os.Remove(filepath.Join(dir, files[i].Name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
