package website

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cnb.cool/hanyuxin/panel/internal/execx"
	"cnb.cool/hanyuxin/panel/internal/websrv"
	"gorm.io/gorm"
)

// nginxLifecycleMu 从读取站点开始覆盖整个生命周期，而不是仅锁写文件。
// 引擎 -t/reload 会读取所有站点，故采用比单站点锁更强的全局串行化；
// 跨 Module 的容器反代入口也必须使用它。不能阻止面板外的配置编辑/服务操作。
// 锁本体在 internal/websrv 与证书发布（cert 模块）共享——证书落盘后的
// reload 不再绕过站点编辑的候选配置校验窗口。
var nginxLifecycleMu = websrv.LifecycleMu()

// siteRuntime 仅注入 I/O 边界；测试用临时目录和模拟命令，不调用真实 nginx。
// running 为 nginx 服务状态探测（websrv Engine.Active 默认实现），测试注入替身。
// antimapDir 反测绘全局资产根目录（生产为空 = 固定路径 /etc/nginx/conf.d、
// /etc/nginx/snippets、/var/www/antimap 等；测试锚定临时目录）。
type siteRuntime struct {
	dir        string
	run        func(args ...string) error
	write      func(path string, data []byte, mode os.FileMode) error
	running    func() (running, known bool)
	antimapDir string
}

func (m *Module) siteRuntime() siteRuntime {
	r := siteRuntime{dir: confDir, run: runSiteNginx, write: atomicConfigWrite, running: defaultNginxRunning}
	if m.runtime != nil {
		if m.runtime.dir != "" {
			r.dir = m.runtime.dir
		}
		if m.runtime.run != nil {
			r.run = m.runtime.run
		}
		if m.runtime.write != nil {
			r.write = m.runtime.write
		}
		if m.runtime.running != nil {
			r.running = m.runtime.running
		}
	}
	return r
}

func defaultNginxRunning() (running, known bool) {
	e, err := websrv.Resolve(websrv.Nginx)
	if err != nil {
		return false, false
	}
	return e.Active()
}

func runSiteNginx(args ...string) error {
	out, code, err := execx.Run("website", 30*time.Second, "nginx", args...)
	if err != nil || code != 0 {
		return fmt.Errorf("nginx %s 失败(exit %d): %s (%v)", strings.Join(args, " "), code, strings.TrimSpace(out), err)
	}
	return nil
}

// atomicConfigWrite 先在同目录暂存、关闭并同步，成功后才替换目标；
// 暂存名不匹配 *.conf，不会被 nginx 加载。写入失败不截断旧配置。
// 父目录缺失时自动创建（caddy conf.d 等非发行版预置目录，2026-12-13 实测
// CreateTemp 因目录缺失把整次保存拖进回滚）。
func atomicConfigWrite(path string, data []byte, mode os.FileMode) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".site-stage-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	defer f.Close()
	if err = f.Chmod(mode); err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

type configSnapshot struct {
	path   string
	data   []byte
	mode   os.FileMode
	exists bool
}

func snapshotConfig(path string) (configSnapshot, error) {
	s := configSnapshot{path: path, mode: 0o644}
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	// 不悄悄替换软链接或特殊文件；无法可靠恢复的对象在改动前拒绝。
	if !st.Mode().IsRegular() {
		return s, fmt.Errorf("配置不是普通文件: %s", path)
	}
	s.data, err = os.ReadFile(path)
	s.mode, s.exists = st.Mode().Perm(), true
	return s, err
}

func removeConfig(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// applySiteConfig 的调用方必须持有 nginxLifecycleMu，并且在锁内读取站点。
// content=nil 表示删除；否则先用实际引擎上下文检查候选，再按 Enabled
// 写入启用/停用形态，reload 成功后才提交 DB。disabled 候选仅在 -t 期间
// 临时占用启用名，绝不以启用态 reload（普通 -t 不会检查 .off）。
// 这是同步失败补偿，不是跨进程崩溃的分布式事务；补偿失败明确返回待核验错误。
func (m *Module) applySiteConfig(s *Site, content *string, persist func(*gorm.DB) error) error {
	// CLOUD-14：导入站点首次经面板操作时原子接管原配置——原文件移出 conf 目录
	//（备份保留、引擎不再加载），避免与面板 conf 的重复 server 块，此后停用/
	// 删除/编辑行为与面板站点一致。rename 失败时中止本次操作，原站保持不变。
	// 接管后 SourceFile 指向备份（含 .imported-backup- 标记，不再重复接管）。
	// P0-4：接管不提前写库——saveSite 场景 source_file 随 persist 事务原子
	// 提交，persist=nil（备份恢复）场景在全部成功后补记；任一步失败由 rollback
	// 把原文件移回原位，补偿失败必须返回留存位置与待核对状态。
	var takeover struct {
		original, backup string
		snap             configSnapshot // 接管前原文件内容：rename 回补失败时兜底重写
		taken            bool
	}
	if s.SourceFile != "" && !strings.Contains(filepath.Base(s.SourceFile), ".imported-backup-") {
		if _, err := os.Stat(s.SourceFile); err == nil {
			snap, err := snapshotConfig(s.SourceFile)
			if err != nil {
				return fmt.Errorf("接管原配置前读取失败（%s）: %v——已中止本次操作，原站保持不变", s.SourceFile, err)
			}
			backup := s.SourceFile + ".imported-backup-" + time.Now().Format("20060102150405")
			if err := os.Rename(s.SourceFile, backup); err != nil {
				return fmt.Errorf("接管原配置失败（%s → %s）: %v——已中止本次操作，原站保持不变", s.SourceFile, backup, err)
			}
			takeover = struct {
				original, backup string
				snap             configSnapshot
				taken            bool
			}{s.SourceFile, backup, snap, true}
			s.SourceFile = backup
			slog.Info("导入站点已接管原配置（原文件备份保留）", "site", s.Name, "backup", backup)
		}
	}
	e := engineOf(s)
	r := m.engineRunner(e)
	var active string
	if e.Family == websrv.FamilyNginx {
		// nginx 家族经 siteRuntime 注入目录（测试临时目录）；扩展名按引擎
		active = filepath.Join(r.dir, "clupanel_"+s.Name+e.SiteConfExt)
	} else {
		active = confPath(s, true)
	}
	inactive := active + ".off"
	var snapshots []configSnapshot
	if err := func() error {
		paths := []string{active, inactive}
		if e.Family == websrv.FamilyNginx {
			paths = append(paths, filepath.Join(r.dir, logFormatFile))
		}
		for _, path := range paths {
			snapshot, err := snapshotConfig(path)
			if err != nil {
				return err
			}
			snapshots = append(snapshots, snapshot)
		}
		return nil
	}(); err != nil {
		return err
	}
	formatIdx := len(snapshots) - 1 // nginx 家族才有；caddy/apache 无日志格式文件
	changed := make(map[string]bool)
	reloadAttempted := false
	rollback := func(cause error) error {
		var restoreErr error
		// 逆序恢复：与写入顺序对称（logformat 最先写、active 最后写）。
		for i := len(snapshots) - 1; i >= 0; i-- {
			snapshot := snapshots[i]
			if !changed[snapshot.path] {
				continue
			}
			var err error
			if snapshot.exists {
				err = r.write(snapshot.path, snapshot.data, snapshot.mode)
			} else {
				err = removeConfig(snapshot.path)
			}
			restoreErr = errors.Join(restoreErr, err)
		}
		if takeover.taken {
			// 接管补偿：原文件移回原位（接管发生在快照前，补偿在快照恢复后）。
			if err := os.Rename(takeover.backup, takeover.original); err != nil {
				// rename 失败（占用等）：用接管前快照重写原路径，成功则清理备份。
				if werr := r.write(takeover.original, takeover.snap.data, takeover.snap.mode); werr == nil {
					_ = os.Remove(takeover.backup)
				} else {
					restoreErr = errors.Join(restoreErr, fmt.Errorf("原配置未移回原位（%s），留存于 %s: %v", takeover.original, takeover.backup, err))
				}
			}
		}
		if restoreErr == nil && reloadAttempted {
			// reload 即使报告失败也可能已经发送信号；恢复旧文件后再次加载旧态。
			if running, known := r.running(); known && !running {
				// 引擎未运行：无运行态可恢复——文件已回到旧态，启动后自动
				// 加载旧配置。跳过补偿 reload（必败且报难懂的 invalid PID），
				// 不升级为"补偿失败需人工核验"。
				slog.Warn("补偿恢复时引擎未运行，跳过 reload（启动后自动加载旧配置）", "engine", e.Name)
			} else if err := r.check(); err != nil {
				restoreErr = err
			} else {
				restoreErr = r.signal()
			}
		}
		if restoreErr != nil {
			return errors.Join(cause, fmt.Errorf("补偿失败，数据库保持旧态，磁盘/运行态需人工核验: %w", restoreErr))
		}
		return fmt.Errorf("操作失败，已恢复原配置且未提交数据库: %w", cause)
	}
	write := func(path string, data []byte) error {
		changed[path] = true // 包含写入后才报错的 I/O，仍需补偿
		return r.write(path, data, 0o644)
	}
	remove := func(path string) error {
		changed[path] = true
		return removeConfig(path)
	}
	if content != nil {
		if e.Family == websrv.FamilyNginx && !snapshots[formatIdx].exists {
			if err := write(snapshots[formatIdx].path, []byte(logFormatContent)); err != nil {
				return rollback(err)
			}
		}
		if err := write(active, []byte(*content)); err != nil {
			return rollback(err)
		}
		if err := r.check(); err != nil {
			return rollback(err)
		}
		if s.Enabled {
			if err := remove(inactive); err != nil {
				return rollback(err)
			}
		} else {
			if err := write(inactive, []byte(*content)); err != nil {
				return rollback(err)
			}
			if err := remove(active); err != nil {
				return rollback(err)
			}
		}
	} else {
		if err := remove(active); err != nil {
			return rollback(err)
		}
		if err := remove(inactive); err != nil {
			return rollback(err)
		}
	}
	// 删除/停用时还要检查最终的 include 集合，而非只检查临时启用候选。
	if content == nil || !s.Enabled {
		if err := r.check(); err != nil {
			return rollback(err)
		}
	}
	// reload 前置探测：引擎明确未运行时跳过 reload——reload 信号必败
	//（nginx 未运行时报 invalid PID ""），此前会把整个站点操作拖进
	// "补偿失败需人工核验"。配置文件已落盘且校验通过，引擎启动后自动加载，
	// 数据库正常提交。状态未知（容器/非 systemd）或运行中 → 执行 reload。
	if running, known := r.running(); known && !running {
		slog.Warn("引擎未运行，站点配置已写入（启动后生效），跳过 reload", "engine", e.Name, "site", s.Name)
	} else {
		reloadAttempted = true
		if err := r.signal(); err != nil {
			return rollback(err)
		}
	}
	if persist != nil {
		if err := siteTransaction(m.db, persist); err != nil {
			return rollback(fmt.Errorf("保存站点失败: %w", err))
		}
	}
	if takeover.taken {
		// source_file 落库放在全部成功之后：saveSite 场景 persist 的
		// Select("*") 已随事务写入同值（此处幂等补记）；备份恢复场景
		// persist=nil 由此落库。失败仅报待核对——配置已生效，回滚磁盘
		// 反而制造更大不一致。
		if err := m.db.Model(s).Update("source_file", s.SourceFile).Error; err != nil {
			return fmt.Errorf("站点操作已生效，但 source_file 落库失败（原配置留存于 %s）: %v——待核对", takeover.backup, err)
		}
	}
	return nil
}

// siteTransaction 显式事务固定在同一 SQLite 连接上：COMMIT 失败（例如延迟
// 外键约束）时 SQLite 仍在事务中，不能依赖已被 database/sql 标记 done 的
// sql.Tx.Rollback；必须真正执行 ROLLBACK 才能保证补偿看到旧数据库。
func siteTransaction(db *gorm.DB, fn func(*gorm.DB) error) error {
	return db.Connection(func(conn *gorm.DB) (err error) {
		tx := conn.Session(&gorm.Session{SkipDefaultTransaction: true})
		if err = tx.Exec("BEGIN").Error; err != nil {
			return err
		}
		committed := false
		defer func() {
			if !committed {
				err = errors.Join(err, tx.Exec("ROLLBACK").Error)
			}
		}()
		if err = fn(tx); err != nil {
			return err
		}
		err = tx.Exec("COMMIT").Error
		committed = err == nil
		return err
	})
}

func (m *Module) saveSite(s *Site, create bool) error {
	content := genConf(s)
	return m.applySiteConfig(s, &content, func(tx *gorm.DB) error {
		if create {
			return tx.Create(s).Error
		}
		// Updates 而不是 Save：记录消失时不得 fallback INSERT 复活已删除站点。
		res := tx.Model(&Site{}).Where("id = ?", s.ID).Select("*").Updates(s)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return fmt.Errorf("站点记录已不存在")
		}
		return nil
	})
}
