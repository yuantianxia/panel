package main

// 3.4-1 验收：占满 8 个共享执行槽后取消第 9 个排队任务，释放槽后执行次数
// 应为 0（回传「尚未取得执行槽」对账结果），连接与心跳循环不受影响；
// 断线时排队任务全部取消。

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// wsTestPair 建立测试用 agent 连接：server 侧 conn 用于下发/回传，
// client 端 ws 供断言读取（模拟面板收帧）。
func wsTestPair(t *testing.T) (*conn, *websocket.Conn, func()) {
	t.Helper()
	upgrade := websocket.Upgrader{}
	serverWs := make(chan *websocket.Conn, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrade.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		serverWs <- ws
	}))
	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	client, _, err := dialer.Dial(url, nil)
	if err != nil {
		srv.Close()
		t.Fatal(err)
	}
	var got *websocket.Conn
	select {
	case got = <-serverWs:
	case <-time.After(5 * time.Second):
		srv.Close()
		t.Fatal("websocket 升级超时")
	}
	c := &conn{ws: got}
	return c, client, srv.Close
}

// readOut 带期限读取一帧 agent 回传。
func readOut(t *testing.T, client *websocket.Conn) msgOut {
	t.Helper()
	_ = client.SetReadDeadline(time.Now().Add(5 * time.Second))
	var out msgOut
	if err := client.ReadJSON(&out); err != nil {
		t.Fatalf("读取回传失败: %v", err)
	}
	return out
}

// drainSlots 填满全部执行槽并返回释放函数（模拟 8 个长任务占满）。
func drainSlots(t *testing.T) func() {
	t.Helper()
	for i := 0; i < cap(taskSlots); i++ {
		select {
		case taskSlots <- struct{}{}:
		default:
			t.Fatalf("执行槽被并发测试占用：%d/%d", i, cap(taskSlots))
		}
	}
	return func() {
		for len(taskSlots) > 0 {
			<-taskSlots
		}
	}
}

func TestAgentExecQueueCancelNinth(t *testing.T) {
	c, client, closeSrv := wsTestPair(t)
	defer closeSrv()
	defer func() { _ = c.ws.Close() }()
	defer client.Close()
	release := drainSlots(t)
	defer release()

	session := &sessionTasks{}
	in := msgIn{Type: "exec", ID: "t9", Script: "exit 7", TimeoutSec: 60}
	dispatchExec(c, in, session)
	// 入队即登记取消（3.4：排队任务可被取消）。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := execCancels.Load("t9"); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	fn, ok := execCancels.Load("t9")
	if !ok {
		t.Fatal("排队任务未在入队时登记取消函数")
	}
	// 面板 exec_cancel：终止排队任务。
	fn.(context.CancelFunc)()
	out := readOut(t, client)
	if out.ID != "t9" || !strings.Contains(out.Err, "尚未取得执行槽") {
		t.Fatalf("第 9 个任务应回传未执行对账结果, got %+v", out)
	}
	// 释放全部槽：被取消的任务不得占用槽执行（执行次数 0——若执行了，
	// 回传将是 Output/Exit 而非取消文案；上面断言已覆盖）。
	release()
	// 连接可用（心跳/读循环不受影响）：正常任务仍可执行。
	dispatchExec(c, msgIn{Type: "exec", ID: "t10", Script: "exit 0", TimeoutSec: 60}, session)
	out = readOut(t, client)
	if out.ID != "t10" || out.Exit != 0 {
		t.Fatalf("取消后连接应继续服务新任务, got %+v", out)
	}
}

func TestAgentSessionCancelAllClearsQueued(t *testing.T) {
	c, client, closeSrv := wsTestPair(t)
	defer closeSrv()
	defer func() { _ = c.ws.Close() }()
	defer client.Close()
	release := drainSlots(t)
	defer release()

	session := &sessionTasks{}
	in := msgIn{Type: "exec", ID: "tq", Script: "exit 7", TimeoutSec: 60}
	dispatchExec(c, in, session)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := execCancels.Load("tq"); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	// 断线清理：全部排队任务取消并回传对账结果。
	session.cancelAll()
	out := readOut(t, client)
	if out.ID != "tq" || !strings.Contains(out.Err, "尚未取得执行槽") {
		t.Fatalf("断线应取消排队任务并回传, got %+v", out)
	}
	// 登记表清空（无残留——旧实现断线后排队任务继续等槽执行）。
	if _, ok := execCancels.Load("tq"); ok {
		t.Fatal("断线清理后取消登记未移除")
	}
	release()
}