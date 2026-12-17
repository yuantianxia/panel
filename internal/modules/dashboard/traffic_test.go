// traffic_test.go —— 流量包查询主流程回归：configured 标志（v0.42.224 修复的
// 「保存后卡片仍显示未配置」缺陷）与 provider 分发。云 API 查询以桩替换，零外呼。
package dashboard

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func newTrafficTestModule(t *testing.T) *Module {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err := db.AutoMigrate(&TrafficCloudCfg{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	initTrafficKey(t.TempDir())
	return &Module{db: db, trafficCache: map[uint]trafficCacheEntry{}}
}

func TestFetchTrafficConfiguredFlag(t *testing.T) {
	m := newTrafficTestModule(t)

	// 未配置：configured 必须为 false
	if res := m.fetchTraffic(0); res.Configured {
		t.Fatal("无配置时 configured 不应为 true")
	}

	// 已保存华为云配置（加密落库）
	cfg := TrafficCloudCfg{
		NodeID: 0, Provider: trafficProviderHuawei,
		AccessKey: trafficEncrypt("ak-test"), SecretKey: trafficEncrypt("sk-test"),
		Region: "cn-north-4", InstanceID: "uuid-x", UpdatedAt: time.Now(),
	}
	if err := m.db.Save(&cfg).Error; err != nil {
		t.Fatalf("保存配置失败: %v", err)
	}

	// 打桩华为云查询：校验参数透传，返回固定流量包
	restore := trafficFetchers[trafficProviderHuawei]
	trafficFetchers[trafficProviderHuawei] = func(ak, sk, region, instance string) ([]TrafficPackage, error) {
		if ak != "ak-test" || sk != "sk-test" || region != "cn-north-4" || instance != "uuid-x" {
			t.Fatalf("查询参数不符: ak=%s region=%s instance=%s", ak, region, instance)
		}
		return []TrafficPackage{{Name: "流量包", Total: 100 << 30, Used: 25 << 30, Remaining: 75 << 30}}, nil
	}
	defer func() { trafficFetchers[trafficProviderHuawei] = restore }()

	res := m.fetchTraffic(0)
	if !res.Configured {
		t.Fatal("已保存配置后 configured 必须为 true（v0.42.224 回归）")
	}
	if res.Error != "" {
		t.Fatalf("打桩查询不应有错误: %s", res.Error)
	}
	if res.Provider != trafficProviderHuawei || res.ProviderLabel == "" {
		t.Fatalf("provider 标记不符: %+v", res)
	}
	if len(res.Packages) != 1 || res.Packages[0].Remaining != 75<<30 {
		t.Fatalf("流量包数据不符: %+v", res.Packages)
	}
}

func TestFetchTrafficUnknownProvider(t *testing.T) {
	m := newTrafficTestModule(t)
	if err := m.db.Save(&TrafficCloudCfg{
		NodeID: 7, Provider: "unknown",
		AccessKey: trafficEncrypt("ak"), SecretKey: trafficEncrypt("sk"),
		Region: "r", InstanceID: "i", UpdatedAt: time.Now(),
	}).Error; err != nil {
		t.Fatalf("保存配置失败: %v", err)
	}
	res := m.fetchTraffic(7)
	if !res.Configured {
		t.Fatal("unknown provider 已配置，configured 应为 true")
	}
	if res.Error == "" {
		t.Fatal("unknown provider 应返回错误")
	}
}

// TestUpsertTrafficCfgTwice 同一监控对象（本机 node=0）连续两次保存必须成功：
// Save 在 0 值主键下恒走 INSERT，第二次保存撞 node_id 唯一约束（v0.42.225 线上回归）。
func TestUpsertTrafficCfgTwice(t *testing.T) {
	m := newTrafficTestModule(t)

	if status, err := m.upsertTrafficCfg(trafficCfgSaveReq{
		Node: 0, Provider: trafficProviderHuawei, AccessKey: "ak-1", SecretKey: "sk-1",
		Region: "cn-north-4", InstanceID: "uuid-a",
	}); err != nil {
		t.Fatalf("首次保存失败: %v", err)
	} else if status != 200 {
		t.Fatalf("首次保存状态码不符: %d", status)
	}

	// 第二次保存：仅换服务商/地域，AK/SK 留空应沿用旧凭据
	if status, err := m.upsertTrafficCfg(trafficCfgSaveReq{
		Node: 0, Provider: trafficProviderTencent, Region: "ap-guangzhou", InstanceID: "lhins-b",
	}); err != nil {
		t.Fatalf("二次保存失败（UNIQUE 回归）: %v", err)
	} else if status != 200 {
		t.Fatalf("二次保存状态码不符: %d", status)
	}

	restore := trafficFetchers[trafficProviderTencent]
	trafficFetchers[trafficProviderTencent] = func(ak, sk, region, instance string) ([]TrafficPackage, error) {
		if ak != "ak-1" || sk != "sk-1" {
			t.Fatalf("二次保存应沿用旧凭据: ak=%s", ak)
		}
		if region != "ap-guangzhou" || instance != "lhins-b" {
			t.Fatalf("二次保存应更新地域/实例: region=%s instance=%s", region, instance)
		}
		return []TrafficPackage{}, nil
	}
	defer func() { trafficFetchers[trafficProviderTencent] = restore }()

	res := m.fetchTraffic(0)
	if !res.Configured || res.Error != "" {
		t.Fatalf("查询异常: configured=%v err=%s", res.Configured, res.Error)
	}
	// node=0 只允许一行，不能因重复保存产生多行
	var count int64
	m.db.Model(&TrafficCloudCfg{}).Where("node_id = ?", 0).Count(&count)
	if count != 1 {
		t.Fatalf("node=0 应只有一行，实际 %d", count)
	}
}
