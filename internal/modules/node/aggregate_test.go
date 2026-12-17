package node

// 3.2 回归：同小时迟到样本重算（复测 4/50/80）、单样本桶聚合、
// metrics since 小数秒增量。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestAggregateHourlyRecomputesLateSamples(t *testing.T) {
	db := nodeTestDB(t)
	m := New(db)
	if err := db.AutoMigrate(&Node{}, &NodeMetric{}, &NodeMetricHourly{}); err != nil {
		t.Fatal(err)
	}
	node := Node{Name: "late-node", Hostname: "h", IP: "10.0.0.1"}
	if err := db.Create(&node).Error; err != nil {
		t.Fatal(err)
	}
	// 锚定到当前小时第 5 分钟起：4 个样本（+0/+1/+2/+3 分钟）恒落在同一小时。
	// 此前用 time.Now()-2min，在整点前几分钟运行时最后一个样本会跨入下一小时，
	// 聚合成 2 行导致偶发失败（v0.42.230 CI 11:59:42 复现）。
	base := time.Now().Truncate(time.Hour).Add(5 * time.Minute)
	// 文档复现：同一小时先写 CPU 20/40 聚合，迟到再写 60/80 并再次聚合。
	first := []NodeMetric{
		{NodeID: node.ID, Time: base, CPU: 20, MemPct: 50, Load1: 1},
		{NodeID: node.ID, Time: base.Add(time.Minute), CPU: 40, MemPct: 70, Load1: 2},
	}
	if err := db.Create(&first).Error; err != nil {
		t.Fatal(err)
	}
	if err := m.aggregateHourly(); err != nil {
		t.Fatal(err)
	}
	late := []NodeMetric{
		{NodeID: node.ID, Time: base.Add(2 * time.Minute), CPU: 60, MemPct: 90, Load1: 3},
		{NodeID: node.ID, Time: base.Add(3 * time.Minute), CPU: 80, MemPct: 10, Load1: 4},
	}
	if err := db.Create(&late).Error; err != nil {
		t.Fatal(err)
	}
	if err := m.aggregateHourly(); err != nil {
		t.Fatal(err)
	}
	var rows []NodeMetricHourly
	if err := db.Where("node_id = ?", node.ID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("同一小时应聚合为 1 行，实际 %d 行", len(rows))
	}
	r := rows[0]
	// 复测文档表格：样本数 4、平均 CPU 50、峰值 CPU 80。
	if r.Samples != 4 || r.AvgCPU != 50 || r.MaxCPU != 80 {
		t.Fatalf("迟到样本未收敛: samples=%d avgCPU=%v maxCPU=%v, want 4/50/80", r.Samples, r.AvgCPU, r.MaxCPU)
	}
	if r.MaxLoad1 != 4 {
		t.Fatalf("负载峰值未收敛: %v, want 4", r.MaxLoad1)
	}
}

func TestAggregateHourlySingleSampleBucket(t *testing.T) {
	db := nodeTestDB(t)
	m := New(db)
	if err := db.AutoMigrate(&Node{}, &NodeMetric{}, &NodeMetricHourly{}); err != nil {
		t.Fatal(err)
	}
	node := Node{Name: "single-node", Hostname: "h", IP: "10.0.0.1"}
	if err := db.Create(&node).Error; err != nil {
		t.Fatal(err)
	}
	// 单样本桶：不再 HAVING >=2 漏桶。
	if err := db.Create(&NodeMetric{NodeID: node.ID, Time: time.Now().Add(-time.Minute), CPU: 33, MemPct: 44, Load1: 0.5}).Error; err != nil {
		t.Fatal(err)
	}
	if err := m.aggregateHourly(); err != nil {
		t.Fatal(err)
	}
	var rows []NodeMetricHourly
	if err := db.Where("node_id = ?", node.ID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Samples != 1 || rows[0].AvgCPU != 33 {
		t.Fatalf("单样本桶应聚合: rows=%d %+v", len(rows), rows)
	}
}

func TestMetricsSinceFractionalSeconds(t *testing.T) {
	db := nodeTestDB(t)
	m := New(db)
	if err := db.AutoMigrate(&Node{}, &NodeMetric{}, &NodeMetricHourly{}); err != nil {
		t.Fatal(err)
	}
	node := Node{Name: "since-node", Hostname: "h", IP: "10.0.0.1"}
	if err := db.Create(&node).Error; err != nil {
		t.Fatal(err)
	}
	base := time.Unix(1789478400, 0) // 固定基准，避免 NOW 依赖
	rows := []NodeMetric{
		{NodeID: node.ID, Time: base, CPU: 1},
		{NodeID: node.ID, Time: base.Add(2 * time.Second), CPU: 2},
		{NodeID: node.ID, Time: base.Add(4 * time.Second), CPU: 3},
		{NodeID: node.ID, Time: base.Add(6*time.Second + 500*time.Millisecond), CPU: 4},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/nodes/:id/metrics", m.metrics)
	fetch := func(qs string) int {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/nodes/%d/metrics%s", node.ID, qs), nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var body struct {
			Code  int `json:"code"`
			Data  []struct {
				CPU float64 `json:"cpu"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return len(body.Data)
	}
	// 最后一个样本带小数秒：since=小数秒 → 只返回该样本（time > since 精确到纳秒）。
	last := rows[len(rows)-1].Time
	if got := fetch(fmt.Sprintf("?since=%.3f", float64(last.UnixMilli())/1000)); got != 0 {
		t.Fatalf("小数 since（最后样本之后）应返回 0 条增量，got %d", got)
	}
	if got := fetch(fmt.Sprintf("?since=%.3f", float64(base.Add(3*time.Second).UnixMilli())/1000)); got != 2 {
		t.Fatalf("小数 since（中间位置）应返回 2 条，got %d", got)
	}
	// 旧整数秒用法不变。
	if got := fetch(fmt.Sprintf("?since=%d", base.Add(1*time.Second).Unix())); got != 3 {
		t.Fatalf("整数 since 应返回 3 条，got %d", got)
	}
}