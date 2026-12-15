package rtm

// 3.4-5 验收：默认版本切换原子化——验证目标 → 临时链接原子替换 → 事务更新
// 默认记录；数据库写失败时软链恢复原目标，各命令仍与唯一默认版本一致；
// 注入数据库写失败（触发器）后旧默认实例保持为唯一默认。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	goruntime "runtime"
)

func rtDefaultTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&RuntimeInst{}); err != nil {
		t.Fatal(err)
	}
	return db
}

// seedNodeInst 造一个 nodejs 实例与对应目录树（binsFor nodejs 的 Rel 结构）。
func seedNodeInst(t *testing.T, db *gorm.DB, base, version string, isDefault bool) RuntimeInst {
	t.Helper()
	vendor := vendorArchOf("nodejs", goruntime.GOARCH)
	rel := fmt.Sprintf("node-%s-linux-%s/bin/node", version, vendor)
	dir := filepath.Join(base, "node"+strings.TrimPrefix(version, "v"))
	target := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	inst := RuntimeInst{Lang: "nodejs", Version: version, Dir: dir, IsDefault: isDefault}
	if err := db.Create(&inst).Error; err != nil {
		t.Fatal(err)
	}
	return inst
}

func nodeLinkPath(t *testing.T) string {
	t.Helper()
	_ = vendorArchOf("nodejs", goruntime.GOARCH)
	return filepath.Join(linkBinDir, "node")
}

func TestSetDefaultSwitchesLinkAtomically(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("符号链接需要特权（os.Symlink Windows 非特权用户失败），仅 Linux CI 验证")
	}
	db := rtDefaultTestDB(t)
	base := t.TempDir()
	prevLinkDir := linkBinDir
	linkBinDir = t.TempDir()
	t.Cleanup(func() { linkBinDir = prevLinkDir })

	v20 := seedNodeInst(t, db, base, "v20.18.1", true)
	v22 := seedNodeInst(t, db, base, "v22.20.0", false)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/set-default", (&Module{db: db}).setDefault)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/set-default", strings.NewReader(fmt.Sprintf(`{"instance_id":%d}`, v22.ID))))
	if w.Code != 200 {
		t.Fatalf("setDefault 失败: %d %s", w.Code, w.Body.String())
	}
	// 链接指向 v22 目标；唯一默认 = v22。
	dest, err := os.Readlink(filepath.Join(linkBinDir, "node"))
	if err != nil {
		t.Fatalf("软链缺失: %v", err)
	}
	want := filepath.Join(v22.Dir, fmt.Sprintf("node-v22.20.0-linux-%s/bin/node", vendorArchOf("nodejs", goruntime.GOARCH)))
	if dest != want {
		t.Fatalf("软链指向 %s, want %s", dest, want)
	}
	var defaults []RuntimeInst
	db.Where("is_default = ?", true).Find(&defaults)
	if len(defaults) != 1 || defaults[0].ID != v22.ID {
		t.Fatalf("唯一默认不符: %+v", defaults)
	}
	_ = v20
}

func TestSetDefaultRestoresLinksOnDBFailure(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("符号链接需要特权（os.Symlink Windows 非特权用户失败），仅 Linux CI 验证")
	}
	db := rtDefaultTestDB(t)
	base := t.TempDir()
	prevLinkDir := linkBinDir
	linkBinDir = t.TempDir()
	t.Cleanup(func() { linkBinDir = prevLinkDir })

	v20 := seedNodeInst(t, db, base, "v20.18.1", true)
	v22 := seedNodeInst(t, db, base, "v22.20.0", false)

	// 模拟既有默认版本的命令链接（installRuntime 装包后创建）——切换失败
	// 恢复的"原目标"即此链接；restoreLinks 对原本不存在的链接正确动作是删除。
	v20Target := filepath.Join(v20.Dir, fmt.Sprintf("node-v20.18.1-linux-%s/bin/node", vendorArchOf("nodejs", goruntime.GOARCH)))
	if err := os.Symlink(v20Target, filepath.Join(linkBinDir, "node")); err != nil {
		t.Fatal(err)
	}

	// 注入数据库写失败：清默认标记（is_default→0）时 RAISE。
	if err := db.Exec(`CREATE TRIGGER fail_clear_default BEFORE UPDATE ON runtime_insts
		WHEN NEW.is_default = 0 BEGIN SELECT RAISE(ABORT, 'injected update failure'); END`).Error; err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/set-default", (&Module{db: db}).setDefault)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/set-default", strings.NewReader(fmt.Sprintf(`{"instance_id":%d}`, v22.ID))))
	if w.Code != 200 {
		t.Fatalf("want 业务错误, got HTTP %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "恢复原目标") {
		t.Fatalf("报错应说明已恢复: %s", w.Body.String())
	}
	// 软链恢复原目标（v20），各命令与唯一默认版本一致。
	dest, err := os.Readlink(filepath.Join(linkBinDir, "node"))
	if err != nil {
		t.Fatalf("软链缺失: %v", err)
	}
	want := filepath.Join(v20.Dir, fmt.Sprintf("node-v20.18.1-linux-%s/bin/node", vendorArchOf("nodejs", goruntime.GOARCH)))
	if dest != want {
		t.Fatalf("失败后软链未恢复: %s, want %s", dest, want)
	}
	var defaults []RuntimeInst
	db.Where("is_default = ?", true).Find(&defaults)
	if len(defaults) != 1 || defaults[0].ID != v20.ID {
		t.Fatalf("默认记录应保持 v20: %+v", defaults)
	}
	// 临时链接不残留。
	matches, _ := filepath.Glob(filepath.Join(linkBinDir, "*.clu-new"))
	if len(matches) != 0 {
		t.Fatalf("临时链接残留: %v", matches)
	}
}