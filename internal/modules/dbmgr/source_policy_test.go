package dbmgr

import (
	"os/exec"
	"reflect"
	"strings"
	"testing"

	"cnb.cool/hanyuxin/panel/internal/aptrepo"
	"cnb.cool/hanyuxin/panel/internal/region"
)

func TestDatabaseAptOptionsFollowEgressRegion(t *testing.T) {
	cn := databaseAptOptions(region.China)
	if cn.DebianMirror != aptrepo.DefaultDebianMirror || cn.UbuntuMirror != aptrepo.DefaultUbuntuMirror {
		t.Fatalf("China should use configured mirrors: %+v", cn)
	}
	for _, code := range []string{region.Abroad, region.Unknown, ""} {
		if got := databaseAptOptions(code); got.DebianMirror != "" || got.UbuntuMirror != "" {
			t.Errorf("region %q should use official apt sources, got %+v", code, got)
		}
	}
}

func TestMySQLRepoCandidatesFollowEgressRegion(t *testing.T) {
	cn := mysqlRepoInstallBases(region.China, "debian")
	wantCN := []string{
		"https://mirrors.tuna.tsinghua.edu.cn/mysql/apt/debian",
		"https://repo.mysql.com/apt/debian",
	}
	if !reflect.DeepEqual(cn, wantCN) {
		t.Fatalf("China candidates = %v, want %v", cn, wantCN)
	}
	intl := mysqlRepoInstallBases(region.Abroad, "debian")
	if !reflect.DeepEqual(intl, []string{"https://repo.mysql.com/apt/debian"}) {
		t.Fatalf("overseas candidates = %v", intl)
	}
	ubuntu := mysqlRepoInstallBases(region.China, "ubuntu")
	if !reflect.DeepEqual(ubuntu, []string{
		"https://mirrors.tuna.tsinghua.edu.cn/mysql/apt/ubuntu",
		"https://repo.mysql.com/apt/ubuntu",
	}) {
		t.Fatalf("Ubuntu candidates = %v", ubuntu)
	}
}

func TestDatabaseInstallSourceReportsDistroRepos(t *testing.T) {
	if got := databaseInstallSource(region.Result{Code: region.China}, "apt"); got != "阿里云 Debian/Ubuntu 镜像站" {
		t.Fatalf("China apt source = %q", got)
	}
	if got := databaseInstallSource(region.Result{Code: region.Abroad}, "apt"); got != "Debian/Ubuntu 官方源" {
		t.Fatalf("overseas apt source = %q", got)
	}
	if got := databaseInstallSource(region.Result{Code: region.China}, "dnf"); got != "发行版配置的软件仓库" {
		t.Fatalf("dnf source = %q", got)
	}
}

func TestPostgresStartShellStartsDebianClusters(t *testing.T) {
	apt := postgresStartShell("apt")
	for _, want := range []string{"pg_lsclusters --no-header", `systemctl enable --now "postgresql@${ver}-${cluster}"`} {
		if !strings.Contains(apt, want) {
			t.Errorf("APT start script missing %q: %s", want, apt)
		}
	}
	if !strings.Contains(apt, "未找到 PostgreSQL 集群") {
		t.Errorf("APT start script must report an absent cluster: %s", apt)
	}

	other := postgresStartShell("dnf")
	if other != "systemctl enable --now postgresql" {
		t.Fatalf("non-APT start script = %q", other)
	}

	for name, script := range map[string]string{"apt": apt, "dnf": other} {
		cmd := exec.Command("sh", "-n", "-c", script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s start script does not parse: %v\n%s", name, err, out)
		}
	}
}

func TestLoopbackAndMysqlStartShellsAreSelfContained(t *testing.T) {
	lb := loopbackRepairShell()
	if strings.Contains(lb, "clupanel-fix-loopback") {
		t.Fatalf("inline loopback repair must not depend on external helper: %s", lb)
	}
	cleanup := legacyLoopbackDropInsCleanupShell()
	for _, want := range []string{"20-clupanel-loopback.conf", "clupanel-loopback\\.service", "daemon-reload"} {
		if !strings.Contains(cleanup, want) {
			t.Errorf("drop-in cleanup script missing %q: %s", want, cleanup)
		}
	}
	start := mysqlServiceStartShell()
	for _, want := range []string{"reset-failed", "systemctl restart", "未找到可启动的数据库服务单元", "/var/log/mysql/error.log", "tail -n 20"} {
		if !strings.Contains(start, want) {
			t.Errorf("mysql start script missing %q: %s", want, start)
		}
	}
	for name, script := range map[string]string{"loopback": lb, "cleanup": cleanup, "start": start, "prep": dbPreInstallPrepShell()} {
		cmd := exec.Command("sh", "-n", "-c", script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s script does not parse: %v\n%s", name, err, out)
		}
	}
}

func TestServiceControlShellParses(t *testing.T) {
	for name, script := range map[string]string{
		"mysql-restart": serviceControlShell("restart", "mysql mariadb mysqld", false),
		"pg-start":      serviceControlShell("start", "postgresql", true),
	} {
		cmd := exec.Command("sh", "-n", "-c", script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s script does not parse: %v\n%s", name, err, out)
		}
	}
}
