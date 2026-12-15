package rtm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseNodeIndex(t *testing.T) {
	data := []byte(`[
		{"version":"v18.20.4","date":"2024-05-01","lts":"Hydrogen"},
		{"version":"v22.0.0-rc.1","date":"2024-04-20","lts":false},
		{"version":"v22.3.0","date":"2024-06-20","lts":false}
	]`)
	out := parseNodeIndex(data, "https://mirrors.aliyun.com/nodejs-release", "x64")
	if len(out) != 2 {
		t.Fatalf("应过滤 rc 版本, got %d", len(out))
	}
	if out[0].Version != "v22.3.0" || !out[1].LTS {
		t.Errorf("排序/LTS 解析错误: %+v", out)
	}
	if out[0].URL != "https://mirrors.aliyun.com/nodejs-release/v22.3.0/node-v22.3.0-linux-x64.tar.gz" {
		t.Errorf("URL 错误: %s", out[0].URL)
	}
}

func TestParseGoListing(t *testing.T) {
	html := `<a href="/golang/go1.23.4.linux-amd64.tar.gz">go1.23.4.linux-amd64.tar.gz</a>
<a href="/golang/go1.22.10.linux-amd64.tar.gz">go1.22.10.linux-amd64.tar.gz</a>
<a href="/golang/go1.23rc2.linux-amd64.tar.gz">go1.23rc2</a>`
	out := parseGoListing(html, "https://mirrors.aliyun.com/golang", "amd64")
	if len(out) != 2 || out[0].Version != "1.23.4" {
		t.Fatalf("目录解析/排序错误: %+v", out)
	}
	if out[0].URL != "https://mirrors.aliyun.com/golang/go1.23.4.linux-amd64.tar.gz" {
		t.Errorf("URL 错误: %s", out[0].URL)
	}
}

func TestJdkVerFromFile(t *testing.T) {
	v, ok := jdkVerFromFile("OpenJDK17U-jdk_x64_linux_hotspot_17.0.12_7.tar.gz")
	if !ok || v != "17.0.12+7" {
		t.Errorf("jdkVerFromFile = %q %v", v, ok)
	}
	if _, ok := jdkVerFromFile("not-a-runtime.tar.gz"); ok {
		t.Errorf("非法文件名不应解析成功")
	}
}

func TestBinsFor(t *testing.T) {
	n := binsFor("nodejs", "v20.18.1", "x64")
	if n[0].Rel != "node-v20.18.1-linux-x64/bin/node" {
		t.Errorf("node bins 错误: %+v", n)
	}
	j := binsFor("openjdk", "17.0.12+7", "x64")
	if j[0].Rel != "jdk-17.0.12+7/bin/java" {
		t.Errorf("openjdk bins 错误: %+v", j)
	}
}

func TestParseToolchainList(t *testing.T) {
	list := `v0.0.1-go1.2.2.linux-386
v0.0.1-go1.23.4.linux-amd64
v0.0.1-go1.27.3.linux-amd64
v0.0.1-go1.27.3.linux-arm64
v0.0.1-go1.27.3.darwin-amd64
v0.0.1-go1.24rc1.linux-amd64`
	out := parseToolchainList(list, "amd64")
	if len(out) != 2 {
		t.Fatalf("应保留 2 个(过滤他平台+rc), got %d", len(out))
	}
	if out[0].Version != "1.27.3" || !strings.HasSuffix(out[0].URL, "/v0.0.1-go1.27.3.linux-amd64.zip") {
		t.Errorf("解析错误: %+v", out[0])
	}
}

func TestVersionNumsGreater(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"21.0.13.1+2", "21.0.2", true},
		{"21.0.2", "21.0.13.1+2", false},
		{"21.0.2", "21.0.2", false},
		{"22.0.1", "21.9.9", true},
		{"8u402", "8.0.402", false}, // 非数字段按 0 处理，恒不大于
	}
	for _, c := range cases {
		if got := versionNumsGreater(c.a, c.b); got != c.want {
			t.Errorf("versionNumsGreater(%q,%q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestPhpValidateExtPkgs(t *testing.T) {
	// 合法：该版本命名空间内的扩展包
	if got := phpValidateExtPkgs("debian", "8.3", []string{"php8.3-redis", "php8.3-xdebug"}); len(got) != 2 {
		t.Fatalf("合法包名应通过: %v", got)
	}
	// 版本前缀不符 / 逃逸命名空间 / 基础设施包 → 整体拒绝
	if phpValidateExtPkgs("debian", "8.3", []string{"php8.4-redis"}) != nil {
		t.Fatal("他版本前缀应拒绝")
	}
	if phpValidateExtPkgs("debian", "8.3", []string{"php8.3-fpm"}) != nil {
		t.Fatal("基础设施包 fpm 应拒绝")
	}
	if phpValidateExtPkgs("debian", "8.3", []string{"curl"}) != nil {
		t.Fatal("命名空间外包名应拒绝")
	}
	if got := phpValidateExtPkgs("rocky", "", []string{"php-pecl-redis5"}); len(got) != 1 {
		t.Fatalf("RHEL pecl 包名应通过: %v", got)
	}
	if phpValidateExtPkgs("rocky", "", []string{"bash"}) != nil {
		t.Fatal("RHEL 非 php 前缀应拒绝")
	}
}

func TestPhpExtInfraSuffix(t *testing.T) {
	for _, pkg := range []string{"php8.3-fpm", "php-fpm", "php8.3-cli", "php-devel", "php8.3-common", "php8.3-readline"} {
		if !phpExtInfraSuffix(pkg) {
			t.Fatalf("%s 应判定为基础设施", pkg)
		}
	}
	for _, pkg := range []string{"php8.3-redis", "php-pecl-redis5", "php8.3-xdebug"} {
		if phpExtInfraSuffix(pkg) {
			t.Fatalf("%s 不应判定为基础设施", pkg)
		}
	}
}

func TestSortedKeys(t *testing.T) {
	got := sortedKeys(map[string]bool{"b": true, "a": true, "c": true})
	if len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Fatalf("排序错误: %v", got)
	}
}

func TestFirstIPv4Answer(t *testing.T) {
	// 2026-12-15 实测 packages.sury.org 应答：CNAME 链 + A 记录
	data := []byte(`{"Status":0,"Question":{"name":"packages.sury.org.","type":1},"Answer":[{"name":"packages.sury.org.","type":5,"TTL":3600,"data":"dualstack.t.sni.global.fastly.net."},{"name":"dualstack.t.sni.global.fastly.net.","type":1,"TTL":60,"data":"140.248.167.52"}]}`)
	if ip := firstIPv4Answer(data); ip != "140.248.167.52" {
		t.Fatalf("应跳过 CNAME 取 A 记录, got %q", ip)
	}
	if ip := firstIPv4Answer([]byte(`{"Answer":[{"type":5,"data":"x.example."}]}`)); ip != "" {
		t.Fatalf("无 A 记录应返回空, got %q", ip)
	}
	if ip := firstIPv4Answer([]byte(`not json`)); ip != "" {
		t.Fatalf("坏 JSON 应返回空, got %q", ip)
	}
}

func TestAppendHostsPin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	if err := appendHostsPin(path, "packages.sury.org", "140.248.167.52"); err != nil {
		t.Fatalf("空文件追加失败: %v", err)
	}
	if err := appendHostsPin(path, "packages.sury.org", "1.2.3.4"); err != nil {
		t.Fatalf("重复追加失败: %v", err)
	}
	data, _ := os.ReadFile(path)
	if strings.Count(string(data), "packages.sury.org") != 1 || strings.Contains(string(data), "1.2.3.4") {
		t.Fatalf("去重失败: %q", string(data))
	}
	if err := os.WriteFile(path, []byte("140.248.167.52 a.example packages.sury.org\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := appendHostsPin(path, "packages.sury.org", "5.6.7.8"); err != nil {
		t.Fatalf("别名检查失败: %v", err)
	}
	data, _ = os.ReadFile(path)
	if strings.Contains(string(data), "5.6.7.8") {
		t.Fatalf("别名行未去重: %q", string(data))
	}
	if err := os.WriteFile(path, []byte("# 140.248.167.52 packages.sury.org\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := appendHostsPin(path, "packages.sury.org", "140.248.167.52"); err != nil {
		t.Fatalf("注释行场景失败: %v", err)
	}
	data, _ = os.ReadFile(path)
	if !strings.Contains(string(data), "\n140.248.167.52 packages.sury.org") {
		t.Fatalf("注释行不应视为已钉: %q", string(data))
	}
}
