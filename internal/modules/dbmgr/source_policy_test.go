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
