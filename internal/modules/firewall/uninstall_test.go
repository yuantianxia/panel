package firewall

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cnb.cool/hanyuxin/panel/internal/core"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func setupUninstallTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupBlocklistTestDB(t)
	if err := db.AutoMigrate(&core.Setting{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func callUninstall(t *testing.T, handler gin.HandlerFunc) (int, map[string]any) {
	t.Helper()
	router := gin.New()
	router.POST("/uninstall", handler)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/uninstall", nil)
	router.ServeHTTP(w, req)
	var resp struct {
		Code int            `json:"code"`
		Msg  string         `json:"msg"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("响应非 JSON: %v %s", err, w.Body.String())
	}
	return resp.Code, map[string]any{"msg": resp.Msg, "data": resp.Data}
}

func TestUninstallUfwPurgeAndMigrateBlocks(t *testing.T) {
	db := setupUninstallTestDB(t)
	core.SetSetting(db, KAntiScan, "1")
	if err := db.Create(&IPBlockEntry{Address: "192.0.2.10", Family: "ipv4", Backend: blockBackendUfw}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&IPBlockEntry{Address: "2001:db8::20", Family: "ipv6", Backend: blockBackendNft}).Error; err != nil {
		t.Fatal(err)
	}

	oldRunner := runFirewall
	t.Cleanup(func() { runFirewall = oldRunner; resetDetect(); resetNative() })
	resetDetect()
	removed := false
	var ops []string
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		joined := strings.Join(args, " ")
		switch {
		case name == "ufw" && joined == "--version":
			if removed {
				return "", 127, fmt.Errorf("not found")
			}
			return "ufw 0.36.1", 0, nil
		case name == "firewall-cmd":
			return "", 127, fmt.Errorf("not found")
		case name == "apt-get" && joined == "--version":
			return "apt 2.4", 0, nil
		case name == "nft" && joined == "list tables":
			return "table inet filter", 0, nil
		case name == "nft" && strings.HasPrefix(joined, "list table "):
			return "", 1, fmt.Errorf("no table")
		case name == "nft" && strings.HasPrefix(joined, "list set "):
			return "", 1, fmt.Errorf("no set")
		case name == "nft" && strings.HasPrefix(joined, "list chain "):
			return "", 1, fmt.Errorf("no chain")
		case name == "nft":
			ops = append(ops, "nft "+joined)
			return "", 0, nil
		case name == "ufw" && joined == "disable":
			ops = append(ops, "ufw disable")
			return "Firewall stopped", 0, nil
		case name == "sh" && strings.Contains(joined, "apt-get purge -y ufw"):
			ops = append(ops, "purge ufw")
			removed = true
			return "Removed ufw", 0, nil
		}
		return "", 0, nil
	}

	code, res := callUninstall(t, uninstall)
	if code != 0 {
		t.Fatalf("卸载失败: %v", res)
	}
	if !removed {
		t.Fatal("未执行 apt-get purge")
	}
	if len(ops) < 2 || ops[0] != "ufw disable" || ops[1] != "purge ufw" {
		t.Fatalf("应先停用再卸载，实际顺序: %v", ops[:min(3, len(ops))])
	}
	data := res["data"].(map[string]any)
	if !strings.Contains(data["message"].(string), "已卸载 ufw") {
		t.Fatalf("返回消息不符: %v", data["message"])
	}

	var e1, e2 IPBlockEntry
	db.Where("address = ?", "192.0.2.10").First(&e1)
	db.Where("address = ?", "2001:db8::20").First(&e2)
	if e1.Backend != blockBackendNft {
		t.Fatalf("ufw 封禁应迁移到 nftables，实际 backend=%q", e1.Backend)
	}
	if e2.Backend != blockBackendNft {
		t.Fatalf("原有 nftables 封禁不应变动，实际 backend=%q", e2.Backend)
	}
	if got := core.GetSetting(db, KAntiScan); got != "0" {
		t.Fatalf("卸载后防扫描设置应清零，实际 %q", got)
	}
	if data["migrated_blocks"].(float64) != 1 {
		t.Fatalf("migrated_blocks 应为 1: %v", data)
	}
}

func TestUninstallFirewalldDnfRemoveOrder(t *testing.T) {
	db := setupUninstallTestDB(t)
	oldRunner := runFirewall
	t.Cleanup(func() { runFirewall = oldRunner; resetDetect(); resetNative() })
	resetDetect()
	removed := false
	var ops []string
	runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
		joined := strings.Join(args, " ")
		switch {
		case name == "ufw":
			return "", 127, fmt.Errorf("not found")
		case name == "firewall-cmd" && joined == "--version":
			if removed {
				return "", 127, fmt.Errorf("not found")
			}
			return "firewall-cmd 1.2", 0, nil
		case name == "apt-get":
			return "", 127, fmt.Errorf("not found")
		case name == "dnf" && joined == "--version":
			return "dnf 5", 0, nil
		case name == "nft":
			return "", 1, fmt.Errorf("no nft")
		case name == "iptables" || name == "ip6tables":
			if joined == "-S" {
				return "-P INPUT ACCEPT", 0, nil
			}
			ops = append(ops, name+" "+joined)
			return "", 0, nil
		case name == "sh" && joined == "-c systemctl disable --now firewalld":
			ops = append(ops, "disable firewalld")
			return "", 0, nil
		case name == "sh" && joined == "-c dnf remove -y firewalld":
			ops = append(ops, "remove firewalld")
			removed = true
			return "", 0, nil
		}
		return "", 0, nil
	}
	_ = db.Create(&IPBlockEntry{Address: "2001:db8::1", Family: "ipv6", Backend: blockBackendFirewalld})

	code, res := callUninstall(t, uninstall)
	if code != 0 {
		t.Fatalf("firewalld 卸载失败: %v", res)
	}
	if len(ops) < 3 || ops[0] != "disable firewalld" || ops[1] != "remove firewalld" {
		t.Fatalf("firewalld 停用/卸载顺序不符: %v", ops)
	}
	var entry IPBlockEntry
	db.First(&entry)
	if entry.Backend != blockBackendIPTables {
		t.Fatalf("firewalld 封禁应迁移到 iptables 系后端，实际 %q", entry.Backend)
	}
}

func TestUninstallNoneAndFailurePaths(t *testing.T) {
	t.Run("未安装防火墙返回400", func(t *testing.T) {
		oldRunner := runFirewall
		t.Cleanup(func() { runFirewall = oldRunner; resetDetect() })
		resetDetect()
		runFirewall = func(string, time.Duration, string, ...string) (string, int, error) {
			return "", 1, fmt.Errorf("not found")
		}
		code, _ := callUninstall(t, uninstall)
		if code != 400 {
			t.Fatalf("期望 code=400，实际 %d", code)
		}
	})

	t.Run("停用失败中止且不移除包", func(t *testing.T) {
		oldRunner := runFirewall
		t.Cleanup(func() { runFirewall = oldRunner; resetDetect() })
		resetDetect()
		purged := false
		runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
			joined := strings.Join(args, " ")
			if name == "ufw" && joined == "--version" {
				return "ufw 0.36", 0, nil
			}
			if name == "apt-get" && joined == "--version" {
				return "apt", 0, nil
			}
			if name == "ufw" && joined == "disable" {
				return "ERROR: could not disable", 1, nil
			}
			if strings.Contains(joined, "apt-get purge") {
				purged = true
			}
			return "", 0, nil
		}
		code, _ := callUninstall(t, uninstall)
		if code != 500 || purged {
			t.Fatalf("停用失败应返回 500 且不移除软件包: code=%d purged=%v", code, purged)
		}
	})

	t.Run("移除软件包失败返回错误", func(t *testing.T) {
		oldRunner := runFirewall
		t.Cleanup(func() { runFirewall = oldRunner; resetDetect() })
		resetDetect()
		runFirewall = func(_ string, _ time.Duration, name string, args ...string) (string, int, error) {
			joined := strings.Join(args, " ")
			if name == "ufw" && joined == "--version" {
				return "ufw 0.36", 0, nil
			}
			if name == "apt-get" && joined == "--version" {
				return "apt", 0, nil
			}
			if name == "sh" && strings.Contains(joined, "apt-get purge") {
				return "E: dpkg locked", 100, fmt.Errorf("exit 100")
			}
			return "", 0, nil
		}
		code, res := callUninstall(t, uninstall)
		if code != 500 || !strings.Contains(res["msg"].(string), "100") {
			t.Fatalf("包移除失败应返回 exit 100 错误: code=%d msg=%v", code, res["msg"])
		}
	})
}
