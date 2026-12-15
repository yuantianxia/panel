package paidcert

// 3.4-2 验收：上游已受理但本地订单写入失败 → 下单请求持久化（含上游订单号），
// autoSync 按唯一订单号核对补录（上游仍只有一笔订单，不重新下单）；51 个
// 待处理核对项按 50 条窗口分批两轮内全部核对。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func TestPaidOrderOrphanReconciled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var uid uint = 9
	orderCalls := 0
	m, db := newTestModule(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/open/v1/paid/orders" && r.Method == "POST":
			orderCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"order_id": "ord-fail-1", "status": "pending", "amount": "30",
			}})
		case r.URL.Path == "/api/open/v1/paid/orders/ord-fail-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"order_id": "ord-fail-1", "status": "pending", "amount": "30",
			}})
		case r.URL.Path == "/api/open/v1/paid/orders/ord-fail-1/challenge":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{}})
		default:
			t.Errorf("unexpected upstream request: %s %s", r.Method, r.URL)
		}
	})
	r := gin.New()
	r.Use(authAs(uid))
	m.Register(r)

	// 注入本地订单写入失败（仅拦 ord-fail-1：触发器模拟磁盘/约束故障）。
	if err := db.Exec(`CREATE TRIGGER force_fail BEFORE INSERT ON paid_cert_orders
		WHEN NEW.order_id = 'ord-fail-1' BEGIN SELECT RAISE(ABORT, 'injected write failure'); END`).Error; err != nil {
		t.Fatal(err)
	}

	// 兑换过资格后下单：上游受理（1 次）但本地写入失败 → 如实报错。
	code := mustGenerateCode(t, 0)
	if resp := ginJSON(t, r, "POST", "/paidcert/invite/redeem", map[string]any{"code": formatInviteCode(code)}); resp["code"] != float64(0) {
		t.Fatalf("redeem failed: %v", resp)
	}
	resp := ginJSON(t, r, "POST", "/paidcert/orders", map[string]any{
		"product_id": 1, "product_name": "DV", "audit_type": "DV",
		"domains": []string{"example.com"}, "validate": "dns", "months": 12,
	})
	if resp["code"] != float64(500) {
		t.Fatalf("want 500 orphan error, got %v", resp)
	}
	if orderCalls != 1 {
		t.Fatalf("upstream order calls = %d, want 1（禁止重复下单）", orderCalls)
	}
	msg := fmt.Sprint(resp["msg"])
	if !contains(msg, "已受理") {
		t.Fatalf("报错应说明上游已受理: %s", msg)
	}
	// 下单请求已持久化（含上游订单号，未 resolved）。
	var req PaidOrderRequest
	if err := db.Where("order_id = ? AND resolved = ?", "ord-fail-1", false).First(&req).Error; err != nil {
		t.Fatalf("下单请求未留存: %v", err)
	}

	// 解除注入后 autoSync：按订单号核对补录（上游仍只有一笔订单）。
	if err := db.Exec("DROP TRIGGER force_fail").Error; err != nil {
		t.Fatal(err)
	}
	m.autoSync()
	var orders []PaidOrder
	db.Where("order_id = ?", "ord-fail-1").Find(&orders)
	if len(orders) != 1 {
		t.Fatalf("补录后订单数 = %d, want 1", len(orders))
	}
	var resolved PaidOrderRequest
	if err := db.Where("order_id = ? AND resolved = ?", "ord-fail-1", true).First(&resolved).Error; err != nil {
		t.Fatalf("请求未标记 resolved: %v", err)
	}
	if resolved.UID != uid || resolved.ProductID != 1 {
		t.Fatalf("补录归属不符: %+v", resolved)
	}
	// 再次 autoSync：幂等，不产生重复订单（resolved 项不再核对）。
	m.autoSync()
	var total int64
	db.Model(&PaidOrder{}).Where("order_id = ?", "ord-fail-1").Count(&total)
	if total != 1 {
		t.Fatalf("重复补录: %d 条", total)
	}
}

func TestPaidOrderPendingTwoRounds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m, db := newTestModule(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && len(r.URL.Path) > len("/api/open/v1/paid/orders/") {
			id := r.URL.Path[len("/api/open/v1/paid/orders/"):]
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{
				"order_id": id, "status": "pending", "amount": "30",
			}})
			return
		}
		t.Errorf("unexpected upstream request: %s %s", r.Method, r.URL)
	})
	// 51 个待核对请求（window=50 → 两轮内全部核对）。
	for i := 1; i <= 51; i++ {
		req := PaidOrderRequest{UID: uint(i), ProductID: 1, ProductName: "DV", AuditType: "DV",
			Domains: `["example.com"]`, Months: 12, Validate: "dns", OrderID: fmt.Sprintf("ord-%d", i)}
		if err := db.Create(&req).Error; err != nil {
			t.Fatal(err)
		}
	}
	m.autoSync()
	var left int64
	db.Model(&PaidOrderRequest{}).Where("resolved = ?", false).Count(&left)
	if left != 1 {
		t.Fatalf("第一轮后剩余未核对 = %d, want 1（50/批）", left)
	}
	m.autoSync()
	db.Model(&PaidOrderRequest{}).Where("resolved = ?", false).Count(&left)
	if left != 0 {
		t.Fatalf("第二轮后剩余未核对 = %d, want 0", left)
	}
	var total int64
	db.Model(&PaidOrder{}).Count(&total)
	if total != 51 {
		t.Fatalf("补录订单总数 = %d, want 51", total)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

var _ = gorm.ErrRecordNotFound // 保持 gorm 引用（补录核对使用 First 语义）