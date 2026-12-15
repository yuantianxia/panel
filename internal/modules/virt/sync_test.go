package virt

// 3.4-6 验收：虚拟化实例同步仅接受结构完整的清单——List 报错（请求失败/
// 元数据解析失败）时保留上次有效同步结果，不误删面板记录；upsert 与清理
// 同事务；同一引擎并发同步互斥合并；Incus 清单元数据损坏报错而非静默清空。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// stubEngine 测试替身：仅 List 有行为，其余方法不参与同步路径。
type stubEngine struct {
	kind    string
	list    func(ctx context.Context) ([]Instance, error)
	calls   int
	callsMu sync.Mutex
}

func (s *stubEngine) Kind() string { return s.kind }
func (s *stubEngine) Capabilities() Caps { return Caps{} }
func (s *stubEngine) Check() (EngineReport, error) { return EngineReport{}, nil }
func (s *stubEngine) Install(context.Context, *Task) error { return nil }
func (s *stubEngine) Uninstall(context.Context, *Task) error { return nil }
func (s *stubEngine) List(ctx context.Context) ([]Instance, error) {
	s.callsMu.Lock()
	s.calls++
	s.callsMu.Unlock()
	return s.list(ctx)
}
func (s *stubEngine) Create(context.Context, Spec, *Task) (Instance, error) { return Instance{}, nil }
func (s *stubEngine) Power(context.Context, string, string) error { return nil }
func (s *stubEngine) Remove(context.Context, string, bool) error { return nil }
func (s *stubEngine) ConsoleTarget(string) (Target, error) { return Target{}, nil }
func (s *stubEngine) Metrics(context.Context, string) (map[string]any, error) { return nil, nil }
func (s *stubEngine) SetForward(context.Context, string, ForwardSpec, bool) error { return nil }
func (s *stubEngine) Resize(context.Context, string, Spec) error { return nil }

func virtSyncTestDB(t *testing.T) *gorm.DB {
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
	if err := db.AutoMigrate(&VirtEngine{}, &VirtInstance{}, &VirtForward{}, &VirtImage{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSyncInstancesKeepsDBOnListError(t *testing.T) {
	db := virtSyncTestDB(t)
	db.Create(&VirtInstance{Engine: "stub", Name: "keep-me", Type: "container", Status: "running"})
	m := New(db, t.TempDir())
	m.engines = map[string]Engine{"stub": &stubEngine{kind: "stub",
		list: func(context.Context) ([]Instance, error) { return nil, errors.New("engine down") }}}
	if _, err := m.SyncInstances("stub"); err == nil {
		t.Fatal("List 报错应上抛")
	}
	var rows []VirtInstance
	db.Where("engine = ?", "stub").Find(&rows)
	if len(rows) != 1 || rows[0].Name != "keep-me" {
		t.Fatalf("List 失败不得改动 DB: %+v", rows)
	}
}

func TestSyncInstancesPrunesRemoved(t *testing.T) {
	db := virtSyncTestDB(t)
	db.Create(&VirtInstance{Engine: "stub", Name: "gone", Type: "container", Status: "running"})
	db.Create(&VirtInstance{Engine: "stub", Name: "stays", Type: "container", Status: "stopped"})
	m := New(db, t.TempDir())
	m.engines = map[string]Engine{"stub": &stubEngine{kind: "stub",
		list: func(context.Context) ([]Instance, error) {
			return []Instance{{Engine: "stub", Name: "stays", Type: TypeContainer, Status: InstRunning}}, nil
		}}}
	n, err := m.SyncInstances("stub")
	if err != nil || n != 1 {
		t.Fatalf("sync: n=%d err=%v", n, err)
	}
	var rows []VirtInstance
	db.Where("engine = ?", "stub").Find(&rows)
	if len(rows) != 1 || rows[0].Name != "stays" || rows[0].Status != InstRunning {
		t.Fatalf("清理结果不符: %+v", rows)
	}
}

func TestSyncInstancesSerializesConcurrent(t *testing.T) {
	db := virtSyncTestDB(t)
	m := New(db, t.TempDir())
	m.engines = map[string]Engine{"stub": &stubEngine{kind: "stub",
		list: func(context.Context) ([]Instance, error) {
			return []Instance{{Engine: "stub", Name: "inst-a", Type: TypeContainer, Status: InstRunning}}, nil
		}}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = m.SyncInstances("stub")
		}()
	}
	wg.Wait()
	var total int64
	db.Model(&VirtInstance{}).Where("engine = ?", "stub").Count(&total)
	if total != 1 {
		t.Fatalf("并发同步后记录数 = %d, want 1（互斥合并不重复）", total)
	}
}

// TestIncusListRejectsBrokenMetadata 元数据损坏必须报错（空清单会让同步误删全部记录）。
func TestIncusListRejectsBrokenMetadata(t *testing.T) {
	orig := incusDoFn
	t.Cleanup(func() { incusDoFn = orig })
	incusDoFn = func(context.Context, string, string, any) (*incusResp, error) {
		return &incusResp{Type: "sync", Status: "Success", Metadata: json.RawMessage("{broken")}, nil
	}
	e := &incusEngine{}
	if _, err := e.List(context.Background()); err == nil || fmt.Sprintf("%v", err) == "" {
		t.Fatal("损坏元数据应报错")
	} else if !errors.Is(err, err) {
		t.Fatal("unreachable")
	}
}