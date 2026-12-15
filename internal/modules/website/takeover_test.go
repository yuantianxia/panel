package website

// P0-4 回归：导入站点接管原配置的补偿链路——接管前快照、失败逆序恢复
//（含原文件移回原位）、补偿失败返回留存位置；以及站点数据恢复时 conf
// 失败回滚站点数据（Linux-only，绝对路径 tar 语义）。

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// importSiteFixture 在 newSiteFixture 基础上把站点改造成导入站：conf 目录里
// 放原配置文件，DB 记录 SourceFile 指向它。
func importSiteFixture(t *testing.T, f *siteFixture) string {
	t.Helper()
	src := filepath.Join(f.m.runtime.dir, "legacy_"+f.old.Name+".conf")
	legacy := "# legacy original config\n"
	if err := os.WriteFile(src, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.m.db.Model(&Site{}).Where("id = ?", f.old.ID).Update("source_file", src).Error; err != nil {
		t.Fatal(err)
	}
	// Update 会刷新 UpdatedAt：重读记录，保证 assertOld 的 DeepEqual 基线一致。
	if err := f.m.db.First(&f.old, f.old.ID).Error; err != nil {
		t.Fatal(err)
	}
	f.old.SourceFile = src
	return src
}

// persistRow 模拟 saveSite 的事务提交（Select("*") 含 source_file）。
func persistRow(s *Site) func(*gorm.DB) error {
	return func(tx *gorm.DB) error {
		return tx.Model(&Site{}).Where("id = ?", s.ID).Select("*").Updates(s).Error
	}
}

func dbSourceFile(t *testing.T, f *siteFixture) string {
	t.Helper()
	var row Site
	if err := f.m.db.First(&row, f.old.ID).Error; err != nil {
		t.Fatal(err)
	}
	return row.SourceFile
}

// restoreRequest 以 multipart 表单调用恢复接口（id + file 安全名）。
func (f *siteFixture) restoreRequest(suffix, pkgName string) *httptest.ResponseRecorder {
	body := &strings.Builder{}
	mw := multipart.NewWriter(body)
	_ = mw.WriteField("id", fmt.Sprintf("%d", f.old.ID))
	_ = mw.WriteField("file", pkgName)
	mw.Close()
	req := httptest.NewRequest("POST", suffix, strings.NewReader(body.String()))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func assertLegacyRestored(t *testing.T, src string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil || string(data) != "# legacy original config\n" {
		t.Fatalf("原配置未回到原位: %q, %v", data, err)
	}
	matches, err := filepath.Glob(src + ".imported-backup-*")
	if err != nil || len(matches) != 0 {
		t.Fatalf("接管备份残留: %v, %v", matches, err)
	}
}

func TestTakeoverUpdatesSourceFileOnSuccess(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled=%v", enabled), func(t *testing.T) {
			f := newSiteFixture(t, enabled)
			src := importSiteFixture(t, f)
			s := f.old
			s.Domains = "new.example"
			content := genConf(&s)
			if err := f.m.applySiteConfig(&s, &content, persistRow(&s)); err != nil {
				t.Fatalf("applySiteConfig: %v", err)
			}
			// 原文件已移走，备份存在，DB 指向备份。
			if _, err := os.Stat(src); !os.IsNotExist(err) {
				t.Fatalf("原文件未被接管: %v", err)
			}
			matches, _ := filepath.Glob(src + ".imported-backup-*")
			if len(matches) != 1 {
				t.Fatalf("接管备份缺失: %v", matches)
			}
			if got := dbSourceFile(t, f); got != matches[0] {
				t.Fatalf("DB source_file = %s, want %s", got, matches[0])
			}
		})
	}
}

func TestTakeoverRollsBackOnCheckFail(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled=%v", enabled), func(t *testing.T) {
			f := newSiteFixture(t, enabled)
			src := importSiteFixture(t, f)
			base := f.m.runtime.run
			f.m.runtime.run = func(args ...string) error {
				if len(args) > 0 && args[0] == "-t" {
					return errors.New("nginx: configuration test failed")
				}
				return base(args...)
			}
			s := f.old
			s.Domains = "new.example"
			content := genConf(&s)
			err := f.m.applySiteConfig(&s, &content, persistRow(&s))
			if err == nil || !strings.Contains(err.Error(), "已恢复原配置") {
				t.Fatalf("want 回滚成功错误, got %v", err)
			}
			assertLegacyRestored(t, src)
			if got := dbSourceFile(t, f); got != src {
				t.Fatalf("DB source_file 被改变: %s, want %s", got, src)
			}
			f.assertOld(t) // 面板 conf、运行态与 DB 全部回到旧态
		})
	}
}

func TestTakeoverRollsBackOnPersistFail(t *testing.T) {
	f := newSiteFixture(t, true)
	src := importSiteFixture(t, f)
	base := f.m.runtime.run
	f.m.runtime.run = func(args ...string) error {
		return base(args...)
	}
	s := f.old
	s.Domains = "new.example"
	content := genConf(&s)
	err := f.m.applySiteConfig(&s, &content, func(*gorm.DB) error { return errors.New("db write fail") })
	if err == nil || !strings.Contains(err.Error(), "已恢复原配置") {
		t.Fatalf("want 回滚成功错误, got %v", err)
	}
	assertLegacyRestored(t, src)
	if got := dbSourceFile(t, f); got != src {
		t.Fatalf("DB source_file 被改变: %s, want %s", got, src)
	}
	f.assertOld(t) // 补偿 reload 已把运行态拉回旧配置
}

func TestTakeoverRollbackReportsStashOnReloadFail(t *testing.T) {
	f := newSiteFixture(t, true)
	src := importSiteFixture(t, f)
	base := f.m.runtime.run
	f.m.runtime.run = func(args ...string) error {
		if len(args) > 1 && args[0] == "-s" && args[1] == "reload" {
			// reload 与补偿 reload 均失败：无法确认运行态，须升级为补偿失败。
			return errors.New("reload: signal failed")
		}
		return base(args...)
	}
	s := f.old
	s.Domains = "new.example"
	content := genConf(&s)
	err := f.m.applySiteConfig(&s, &content, persistRow(&s))
	// reload 失败可能已生效：文件与 DB 已回滚，但错误升级为补偿失败。
	if err == nil || !strings.Contains(err.Error(), "补偿失败") {
		t.Fatalf("want 补偿失败错误, got %v", err)
	}
	assertLegacyRestored(t, src)
	if got := dbSourceFile(t, f); got != src {
		t.Fatalf("DB source_file 被改变: %s, want %s", got, src)
	}
}

func TestTakeoverRecoveredAfterReloadFailThenCompensated(t *testing.T) {
	// reload 失败但补偿 reload 成功：文件与 DB 已回滚，报“已恢复原配置”。
	f := newSiteFixture(t, true)
	src := importSiteFixture(t, f)
	base := f.m.runtime.run
	reloaded := 0
	f.m.runtime.run = func(args ...string) error {
		if len(args) > 1 && args[0] == "-s" && args[1] == "reload" {
			reloaded++
			if reloaded == 1 {
				return errors.New("reload: signal failed")
			}
		}
		return base(args...)
	}
	s := f.old
	s.Domains = "new.example"
	content := genConf(&s)
	err := f.m.applySiteConfig(&s, &content, persistRow(&s))
	if err == nil || !strings.Contains(err.Error(), "已恢复原配置") {
		t.Fatalf("want 已恢复原配置错误, got %v", err)
	}
	assertLegacyRestored(t, src)
	if got := dbSourceFile(t, f); got != src {
		t.Fatalf("DB source_file 被改变: %s, want %s", got, src)
	}
	f.assertOld(t)
}

// TestSiteRestoreRollsBackDataOnConfFail 恢复备份时 conf 恢复失败 → 站点
// 数据回滚旧目录，不出现「新内容配旧配置」。tar 语义按 POSIX 绝对路径，
// 仅 Linux（CI）验证。
func TestSiteRestoreRollsBackDataOnConfFail(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("tar 绝对路径语义仅在 Linux CI 验证")
	}
	f := newSiteFixture(t, true)
	root := filepath.Join(f.m.runtime.dir, "site-root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f.m.db.Model(&Site{}).Where("id = ?", f.old.ID).Update("root", root).Error; err != nil {
		t.Fatal(err)
	}
	// 造待恢复包（POSIX 相对条目：站点数据 + conf），放备份目录用安全名。
	pkgDir := siteBackupDir(f.m.dataDir)
	if err := os.MkdirAll(pkgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeRestorePkg(filepath.Join(pkgDir, "restore-pkg.tar.gz"), root, "v2\n"); err != nil {
		t.Fatal(err)
	}
	// 注入 conf 检查失败。
	base := f.m.runtime.run
	f.m.runtime.run = func(args ...string) error {
		if len(args) > 0 && args[0] == "-t" {
			return errors.New("nginx: configuration test failed")
		}
		return base(args...)
	}
	f.router.POST("/sites/:id/restore", f.m.siteBackupRestore)
	w := f.restoreRequest(fmt.Sprintf("/sites/%d/restore", f.old.ID), "restore-pkg.tar.gz")
	if !strings.Contains(w.Body.String(), "站点数据已回滚") {
		t.Fatalf("want 站点数据回滚响应, got %d %s", w.Code, w.Body.String())
	}
	data, err := os.ReadFile(filepath.Join(root, "index.html"))
	if err != nil || string(data) != "v1\n" {
		t.Fatalf("站点数据未回滚: %q, %v", data, err)
	}
	matches, _ := filepath.Glob(root + ".restore-old-*")
	if len(matches) != 0 {
		t.Fatalf("暂存旧目录残留: %v", matches)
	}
}

// writeRestorePkg 手工写站点恢复包：条目前缀为站点根的 POSIX 相对路径 +
// etc/nginx/conf.d 下的面板 conf（触发 conf 恢复分支）。
func writeRestorePkg(dst, root, indexContent string) error {
	fh, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer fh.Close()
	gz := gzip.NewWriter(fh)
	tw := tar.NewWriter(gz)
	writeEntry := func(name, body string) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			return err
		}
		_, err := tw.Write([]byte(body))
		return err
	}
	if err := writeEntry(strings.TrimPrefix(root, "/")+"/index.html", indexContent); err != nil {
		return err
	}
	if err := writeEntry("etc/nginx/conf.d/clupanel_test-site.conf", "server {\n}\n"); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	return fh.Close()
}
