package setting

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"cnb.cool/hanyuxin/panel/internal/execx"
)

// 锁目录内的文件名就是任务 ID。只有持有该文件的任务才能释放锁。
// 预检与 systemd-run 调用返回之前由当前进程持有，不用服务单元状态推断。
var errWorkerActive = errors.New("正在执行，请稍候或查询任务状态")
var restoreMu sync.Mutex
var preparing = make(map[string]bool)

func writeRestoreState(path, value string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.WriteString(value + "\n"); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func restoreOwnerFile(dir string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(dir)), "restore.lock", filepath.Base(dir))
}

func unlockRestore(dir string) error {
	owner := restoreOwnerFile(dir)
	if err := os.Remove(owner); err != nil {
		return err
	}
	return os.Remove(filepath.Dir(owner))
}

func (m *Module) reserveRestore() (string, func(), error) {
	data, err := filepath.Abs(m.cfg.DataDir)
	if err != nil {
		return "", nil, err
	}
	restoreMu.Lock()
	defer restoreMu.Unlock()
	lock := filepath.Join(data, "restore.lock")
	if err := m.reconcileRestoreLock(data, lock); err != nil {
		return "", nil, fmt.Errorf("恢复被锁定，%w", err)
	}
	root := filepath.Join(data, "restore-tasks")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(root, "task-")
	if err != nil {
		return "", nil, err
	}
	// 先写完整状态和所有者，再用同卷 rename 一次性占锁。
	staged := filepath.Join(dir, "reservation")
	if err = os.Mkdir(staged, 0700); err == nil {
		err = writeRestoreState(filepath.Join(dir, "status"), "accepted")
	}
	if err == nil {
		err = writeRestoreState(filepath.Join(staged, filepath.Base(dir)), fmt.Sprintf("preflight %d", os.Getpid()))
	}
	if err == nil {
		err = os.Rename(staged, lock)
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return "", nil, err
	}
	preparing[dir] = true
	release := func() {
		restoreMu.Lock()
		defer restoreMu.Unlock()
		if !preparing[dir] {
			return
		}
		delete(preparing, dir)
		if err := unlockRestore(dir); err == nil {
			_ = os.RemoveAll(dir)
		}
	}
	return dir, release, nil
}

// systemctl 对 inactive/failed 等状态也返回非零退出码。无法确认的通信错误保守留锁。
func (m *Module) workerActive(id string) (bool, error) {
	run := m.restoreCommand
	if run == nil {
		run = execx.Run
	}
	out, code, err := run("setting:restore", 10*time.Second, "systemctl", "is-active", "clupanel-restore-"+id)
	if code == 0 && err == nil {
		return true, nil
	}
	state := strings.TrimSpace(out)
	if (code == 3 || code == 4) && (state == "inactive" || state == "failed" || state == "unknown" || (state == "" && err == nil)) {
		return false, nil
	}
	if state == "activating" || state == "deactivating" || state == "reloading" {
		return true, nil
	}
	return false, fmt.Errorf("无法确认任务 %s 的服务状态，请人工核验", id)
}

// 兼容旧版本的空锁目录。只在能唯一确定旧任务时自动接管。
func legacyRestoreOwner(data string) (string, error) {
	root := filepath.Join(data, "restore-tasks")
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	var id string
	for _, e := range entries {
		if !e.IsDir() || !taskDirName.MatchString(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, e.Name(), "status"))
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(string(b)) == "success" {
			continue
		}
		if id != "" {
			return "", errors.New("旧版恢复锁归属不明，请人工核验")
		}
		id = e.Name()
	}
	if id == "" {
		return "", errors.New("恢复锁缺少任务编号，请核验清理进度")
	}
	return id, nil
}

func (m *Module) reconcileRestoreLock(data, lock string) error {
	owners, err := os.ReadDir(lock)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	legacy := len(owners) == 0
	var id string
	if legacy {
		id, err = legacyRestoreOwner(data)
		if err != nil {
			return err
		}
	} else if len(owners) == 1 && taskDirName.MatchString(owners[0].Name()) && owners[0].Type().IsRegular() {
		id = owners[0].Name()
	} else {
		return errors.New("恢复锁内容异常，请人工核验")
	}
	dir := filepath.Join(data, "restore-tasks", id)
	if preparing[dir] {
		return fmt.Errorf("任务 %s 正在预检或等待接管", id)
	}
	if !legacy {
		raw, err := os.ReadFile(restoreOwnerFile(dir))
		if err != nil {
			return err
		}
		parts := strings.Fields(string(raw))
		if len(parts) == 2 && (parts[0] == "preflight" || parts[0] == "handoff") {
			pid, err := strconv.Atoi(parts[1])
			if err != nil || pid <= 0 {
				return errors.New("恢复锁进程信息异常，请人工核验")
			}
			// 其他面板进程仍在打包或交接，不得抢占。无法读取进程信息时保留锁。
			if pid != os.Getpid() {
				if _, err = os.Stat(fmt.Sprintf("/proc/%d", pid)); !os.IsNotExist(err) {
					return fmt.Errorf("任务 %s 的预检进程可能仍在运行，请核验", id)
				}
			}
		} else if len(parts) != 1 || (parts[0] != "running" && parts[0] != "cleanup" && parts[0] != "handoff") {
			return errors.New("恢复锁阶段异常，请人工核验")
		}
	}
	active, err := m.workerActive(id)
	if err != nil {
		return err
	}
	if active {
		return fmt.Errorf("恢复任务 %s %w", id, errWorkerActive)
	}
	b, err := os.ReadFile(filepath.Join(dir, "status"))
	if err != nil {
		return err
	}
	state := strings.TrimSpace(string(b))
	switch state {
	case "accepted", "running":
		if err := writeRestoreState(filepath.Join(dir, "status"), "interrupted"); err != nil {
			return err
		}
	case "interrupted", "failure", "success":
	default:
		return errors.New("恢复任务状态异常，请人工核验")
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, f := range files {
		if strings.HasPrefix(f.Name(), "applied-") || strings.HasPrefix(f.Name(), "pending-") || f.Name() == "manual" || f.Name() == "stopping" {
			return fmt.Errorf("任务 %s 在替换或补偿期间中断，已保留恢复材料，请人工核验", id)
		}
	}
	if legacy {
		return os.Remove(lock)
	}
	return unlockRestore(dir)
}
