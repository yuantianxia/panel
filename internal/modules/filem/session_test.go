package filem

// 3.5 回归：分片上传会话锁的引用计数借还——校验失败不污染锁表、循环借还
// 后表归零、并发借还互斥正确、清理对进行中会话让步。

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func uploadSessionsLen() int {
	n := 0
	uploadSessions.Range(func(_, _ any) bool { n++; return true })
	return n
}

func TestUploadSessionLockNotPollutedByBadRequests(t *testing.T) {
	r, _, base := fileRouter(t, false)
	target := filepath.Join(base, "up.bin")
	// 100 个不能通过校验的合并请求：锁表不得增长（旧实现 0→100 永不回收）。
	for i := 0; i < 100; i++ {
		w := fileJSON(r, "upload-finish", map[string]any{"path": target, "upload_id": fmt.Sprintf("bad%02d", i), "total": 4})
		if fileCode(w) != 400 {
			t.Fatalf("非法请求应 400，got %d", fileCode(w))
		}
	}
	if n := uploadSessionsLen(); n != 0 {
		t.Fatalf("校验失败请求泄漏会话锁：%d 条", n)
	}
}

func TestUploadSessionLockRecycledAfterFinish(t *testing.T) {
	r, _, base := fileRouter(t, false)
	target := filepath.Join(base, "up.bin")
	// 成功与失败合并各若干次：引用计数归零后锁条目必须回收。
	id := "aabbccdd00112233445566778899aabb"
	for i := 0; i < 50; i++ {
		// 失败合并（分片缺失）：borrow → 校验失败释放
		fileJSON(r, "upload-finish", map[string]any{"path": target, "upload_id": id, "total": 3})
	}
	// 成功路径单独构造分片（filem_test.go 同款：分片长度与总长度/总摘要一致）。
	all := []byte("session recycle test data!")
	putFile(t, target, all)
	chunks := [][]byte{all[:7], all[7:14], all[14:21], all[21:]}
	for i, data := range chunks {
		d := digest(data)
		req := httptest.NewRequest(http.MethodPost, "/api/files/upload-chunk?path="+url.QueryEscape(target)+"&upload_id="+id+"&index="+fmt.Sprint(i)+"&sha256="+d, bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer files-test")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if fileCode(w) != 200 {
			t.Fatalf("分片 %d 上传失败: %s", i, w.Body.String())
		}
	}
	if w := fileJSON(r, "upload-finish", map[string]any{"path": target, "upload_id": id, "total": 4, "size": len(all), "sha256": digest(all)}); fileCode(w) != 200 {
		t.Fatalf("合并失败: %s", w.Body.String())
	}
	// 等待异步（无异步路径，直接断言）：表应回收为空。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if uploadSessionsLen() == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("合并完成后锁条目未回收：%d 条", uploadSessionsLen())
}

func TestUploadSessionBorrowReleaseRace(t *testing.T) {
	id := "ffeeddccbbaa00998877665544332211"
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := borrowUploadSession(id)
			s.mu.Lock()
			s.mu.Unlock()
			releaseUploadSession(id, s)
		}()
	}
	wg.Wait()
	if n := uploadSessionsLen(); n != 0 {
		t.Fatalf("并发借还后锁条目未归零：%d 条", n)
	}
}

func TestCleanExpiredChunksSkipsActiveSession(t *testing.T) {
	_, m, _ := fileRouter(t, false)
	// 过期目录 + 活跃会话占用其锁。
	id := "1122334455667788aabbccddeeff0099"
	cdir := filepath.Join(m.dataDir, "chunks", id)
	putFile(t, filepath.Join(cdir, "000000.part"), []byte("x"))
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(cdir, old, old); err != nil {
		t.Fatal(err)
	}
	s := borrowUploadSession(id)
	s.mu.Lock()
	m.CleanExpiredChunks()
	if _, err := os.Stat(cdir); err != nil {
		t.Fatal("进行中会话的目录被清理")
	}
	s.mu.Unlock()
	releaseUploadSession(id, s)
	m.CleanExpiredChunks()
	if _, err := os.Stat(cdir); err == nil {
		t.Fatal("会话空闲后目录应被清理")
	}
}