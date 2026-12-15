package setting

import (
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/glebarez/go-sqlite"
	"gopkg.in/yaml.v3"

	"cnb.cool/hanyuxin/panel/internal/config"
	"cnb.cool/hanyuxin/panel/internal/core"
	"cnb.cool/hanyuxin/panel/internal/execx"
)

var panelRestoreFiles = map[string]string{"db": "panel.db", "config": "config.yaml", "certs": "certs-managed"}

var taskDirName = regexp.MustCompile(`^task-[0-9]+$`)

func validatePanelRestore(dir string, items []string, current *config.Config) error {
	if len(items) == 0 {
		return fmt.Errorf("没有可恢复的项目")
	}
	seen := map[string]bool{}
	for _, item := range items {
		name, ok := panelRestoreFiles[item]
		if !ok || seen[item] {
			return fmt.Errorf("未知或重复恢复项: %s", item)
		}
		seen[item] = true
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if err != nil {
			return fmt.Errorf("缺少恢复项 %s: %w", name, err)
		}
		if item == "certs" {
			if !info.IsDir() {
				return fmt.Errorf("证书项不是目录")
			}
			err = filepath.Walk(path, func(p string, fi os.FileInfo, e error) error {
				if e != nil {
					return e
				}
				if fi.Mode()&os.ModeSymlink != 0 {
					return fmt.Errorf("证书目录不允许链接")
				}
				if filepath.Base(p) == "fullchain.pem" {
					_, e = tls.LoadX509KeyPair(p, filepath.Join(filepath.Dir(p), "privkey.pem"))
					return e
				}
				return nil
			})
		} else {
			if !info.Mode().IsRegular() || info.Size() == 0 {
				return fmt.Errorf("恢复项 %s 不是非空普通文件", name)
			}
			if item == "db" {
				db, e := sql.Open("sqlite", path)
				if e != nil {
					return e
				}
				var result string
				err = db.QueryRow("PRAGMA quick_check").Scan(&result)
				closeErr := db.Close()
				if err == nil && result != "ok" {
					err = fmt.Errorf("SQLite 校验失败: %s", result)
				}
				if err == nil {
					err = closeErr
				}
			} else {
				var cfg config.Config
				var b []byte
				b, err = os.ReadFile(path)
				if err == nil {
					err = yaml.Unmarshal(b, &cfg)
				}
				if err == nil && cfg.Server.Listen == "" {
					err = fmt.Errorf("配置缺少 server.listen")
				}
				// Cross-directory migrations cannot be committed/rolled back by this task.
				target := cfg.DataDir
				if target == "" {
					target = "data"
				}
				a, e1 := filepath.Abs(target)
				currentDir, e2 := filepath.Abs(current.DataDir)
				if err == nil && (e1 != nil || e2 != nil || a != currentDir) {
					err = fmt.Errorf("恢复配置的 data_dir 必须与当前目录一致")
				}
			}
		}
		if err != nil {
			return fmt.Errorf("校验 %s 失败: %w", name, err)
		}
	}
	return nil
}

var errDispatchUnknown = errors.New("恢复任务交接状态待核对")

func (m *Module) launchRestore(dir string, items []string) error {
	run := m.restoreCommand
	if run == nil {
		run = execx.Run
	}
	service := ""
	for _, candidate := range []string{"clupanel"} {
		if _, code, err := run("setting:restore", 10*time.Second, "systemctl", "is-active", "--quiet", candidate); err == nil && code == 0 {
			service = candidate
			break
		}
	}
	if service == "" {
		return fmt.Errorf("安全恢复需要运行中的 systemd 面板服务；未修改在线数据")
	}
	cfg, err := filepath.Abs(m.cfg.Path)
	if err != nil || m.cfg.Path == "" {
		return fmt.Errorf("配置路径无效")
	}
	data, err := filepath.Abs(m.cfg.DataDir)
	if err != nil {
		return err
	}
	stop := "systemctl stop " + shQuote(service)
	start := "systemctl start " + shQuote(service) + " && sleep 2 && systemctl is-active --quiet " + shQuote(service)
	script := buildRestoreScript(dir, cfg, data, items, stop, start)
	if err := os.WriteFile(filepath.Join(dir, "restore.sh"), []byte(script), 0700); err != nil {
		return err
	}
	restoreMu.Lock()
	if !preparing[dir] {
		restoreMu.Unlock()
		return fmt.Errorf("任务 %s 已失去恢复锁", filepath.Base(dir))
	}
	owner := restoreOwnerFile(dir)
	if _, err = os.Stat(owner); err == nil {
		err = writeRestoreState(owner, fmt.Sprintf("handoff %d", os.Getpid()))
	}
	restoreMu.Unlock()
	if err != nil {
		return err
	}
	// A separate systemd unit, not merely setsid: stopping the panel must not kill
	// the worker along with the panel's cgroup.
	out, code, err := run("setting:restore", 15*time.Second, "systemd-run", "--quiet", "--collect", "--unit=clupanel-restore-"+filepath.Base(dir), "/bin/sh", filepath.Join(dir, "restore.sh"))
	// systemd-run 超时也可能已经启动了独立单元，HTTP 清理回调从此不得删除任务。
	restoreMu.Lock()
	defer restoreMu.Unlock()
	delete(preparing, dir)
	if err != nil || code != 0 {
		return fmt.Errorf("%w (exit %d): %s: %v", errDispatchUnknown, code, out, err)
	}
	return nil
}

func (m *Module) panelRestoreStatus(c *gin.Context) {
	id := c.Param("id")
	if !taskDirName.MatchString(id) {
		core.Err(c, 400, "任务编号无效")
		return
	}
	data, err := filepath.Abs(m.cfg.DataDir)
	if err != nil {
		core.Err(c, 500, "无法定位任务记录")
		return
	}
	dir := filepath.Join(data, "restore-tasks", id)
	phase := ""
	restoreMu.Lock()
	if owner, e := os.ReadFile(restoreOwnerFile(dir)); e == nil {
		if fields := strings.Fields(string(owner)); len(fields) != 0 {
			phase = fields[0]
		}
		if !preparing[dir] {
			// 重启后主动核对已失联的单元，无需再次提交恢复来触发。
			if err := m.reconcileRestoreLock(data, filepath.Join(data, "restore.lock")); err != nil && !errors.Is(err, errWorkerActive) {
				phase = "manual"
			}
		}
	}
	restoreMu.Unlock()
	b, err := os.ReadFile(filepath.Join(dir, "status"))
	if err != nil {
		core.Err(c, 404, "任务不存在")
		return
	}
	state := strings.TrimSpace(string(b))
	if phase == "" || phase == "cleanup" {
		if outcome, err := os.ReadFile(filepath.Join(dir, "outcome")); err == nil {
			phase = strings.TrimSpace(string(outcome))
		} else if phase == "" {
			phase = state
		}
	}
	core.OK(c, gin.H{"task": id, "status": state, "phase": phase, "manual": phase == "manual"})
}

// Adjacent staging and rename keep each replacement on its target filesystem.
// No live path is removed until all copies compare equal. Journal flags are set
// before mutation; rollback checks every step and keeps the lock on rollback failure.
func buildRestoreScript(dir, cfg, data string, items []string, stop, start string) string {
	var b strings.Builder
	q := func(p string) string { return shQuote(filepath.ToSlash(p)) }
	fmt.Fprintf(&b, "#!/bin/sh\numask 077\nexec >>%s 2>&1\n", q(filepath.Join(dir, "worker.log")))
	fmt.Fprintf(&b, "state() { printf '%%s\\n' \"$1\" > %s && mv -f -- %s %s; }\n", q(filepath.Join(dir, "status.tmp")), q(filepath.Join(dir, "status.tmp")), q(filepath.Join(dir, "status")))
	fmt.Fprintf(&b, "stop_panel() { %s; }\nstart_panel() { %s; }\n", stop, start)
	owner := restoreOwnerFile(dir)
	fmt.Fprintf(&b, "own() { test -f %s; }\n", q(owner))
	fmt.Fprintf(&b, "phase() { own && printf '%%s\\n' \"$1\" > %s && mv -f -- %s %s; }\n", q(filepath.Join(dir, "phase.tmp")), q(filepath.Join(dir, "phase.tmp")), q(owner))
	b.WriteString("own || exit 1\nstopped=0\ncommitted=0\nrollback_ok=1\noutcome=failure\n")
	targets := []string{}
	for _, it := range items {
		target := filepath.Join(data, panelRestoreFiles[it])
		if it == "config" {
			target = cfg
		}
		targets = append(targets, target)
		if it == "db" {
			targets = append(targets, target+"-wal", target+"-shm")
		}
	}
	suffix := ".restore-" + filepath.Base(dir)
	b.WriteString("finish() {\n trap - 0 1 2 15\n own || exit 1\n cleanup_ok=1\n phase cleanup || cleanup_ok=0\n if [ \"$committed\" != 1 ] && [ \"$stopped\" = 1 ]; then\n  stop_panel || rollback_ok=0\n  if [ \"$rollback_ok\" = 1 ]; then\n")
	for i := len(targets) - 1; i >= 0; i-- {
		t := targets[i]
		old := t + suffix + ".old"
		fmt.Fprintf(&b, "   if [ -e %s ]; then rm -rf -- %s || rollback_ok=0; fi\n", q(filepath.Join(dir, fmt.Sprintf("applied-%d", i))), q(t))
		fmt.Fprintf(&b, "   if [ -e %s ]; then { [ ! -e %s ] && mv -- %s %s; } || rollback_ok=0; fi\n", q(old), q(t), q(old), q(t))
	}
	b.WriteString("   if [ \"$rollback_ok\" = 1 ] && start_panel; then outcome=compensated; else rollback_ok=0; fi\n  fi\n fi\n")
	fmt.Fprintf(&b, " if [ \"$rollback_ok\" != 1 ] || [ \"$cleanup_ok\" != 1 ]; then touch %s; state failure; exit 1; fi\n", q(filepath.Join(dir, "manual")))
	b.WriteString(" if [ \"$committed\" = 1 ]; then outcome=success; fi\n")
	for _, t := range targets {
		fmt.Fprintf(&b, "  rm -rf -- %s %s || exit 1\n", q(t+suffix+".new"), q(t+suffix+".old"))
	}
	fmt.Fprintf(&b, " rm -rf -- %s %s || exit 1\n printf '%%s\\n' \"$outcome\" > %s || exit 1\n", q(filepath.Join(dir, "check")), q(filepath.Join(dir, "restore.zip")), q(filepath.Join(dir, "outcome")))
	b.WriteString(" if [ \"$committed\" = 1 ]; then state success || exit 1; else state failure || exit 1; fi\n")
	fmt.Fprintf(&b, " rm -- %s && rmdir -- %s || exit 1\n}\ntrap finish 0\ntrap 'exit 1' 1 2 15\nsleep 2\nphase running && state running || exit 1\n", q(owner), q(filepath.Dir(owner)))
	for _, it := range items {
		t := filepath.Join(data, panelRestoreFiles[it])
		if it == "config" {
			t = cfg
		}
		src := filepath.Join(dir, "check", panelRestoreFiles[it])
		staged := t + suffix + ".new"
		fmt.Fprintf(&b, "cp -a -- %s %s || exit 1\ndiff -r -- %s %s || exit 1\n", q(src), q(staged), q(src), q(staged))
	}
	// Mark stopped before calling stop: a failed stop may still have stopped the service.
	fmt.Fprintf(&b, "own && touch %s || exit 1\nstopped=1\nstop_panel || exit 1\n", q(filepath.Join(dir, "stopping")))
	for i, t := range targets {
		// DATA-04：变更意图先于实际替换——rename 前写 pending-N，崩溃在 mv 与
		// applied-N 写入之间时 reconcile 凭 pending-N 识别「已开始替换」，保守
		// 保留锁与恢复材料；回滚成功时 pending-N 随任务目录一并删除。
		fmt.Fprintf(&b, "own && printf '1' > %s || exit 1\n", q(filepath.Join(dir, fmt.Sprintf("pending-%d", i))))
		fmt.Fprintf(&b, "if [ -e %s ]; then mv -- %s %s || exit 1; fi\nprintf '1' > %s || exit 1\n", q(t), q(t), q(t+suffix+".old"), q(filepath.Join(dir, fmt.Sprintf("applied-%d", i))))
		if !strings.HasSuffix(t, "-wal") && !strings.HasSuffix(t, "-shm") {
			fmt.Fprintf(&b, "mv -- %s %s || exit 1\n", q(t+suffix+".new"), q(t))
		}
	}
	b.WriteString("start_panel || exit 1\ncommitted=1\n")
	return b.String()
}
