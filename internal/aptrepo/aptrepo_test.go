package aptrepo

import (
	"os/exec"
	"strings"
	"testing"
)

func TestInstallShellIsolatesSourcesAndGuardsUnattended(t *testing.T) {
	s := Options{
		DebianMirror: "https://mirrors.aliyun.com/debian",
		UbuntuMirror: "https://mirrors.aliyun.com/ubuntu",
		ExtraLists:   []string{"/etc/apt/sources.list.d/mysql-org.list"},
		PinRelease:   "o=MySQL",
	}.InstallShell([]string{"mysql-community-server=8.4.13-1debian13"}, true)
	for _, want := range []string{
		"Dir::Etc::sourceparts=-",
		"Dir::State::Lists=",
		"unattended-upgrades.service",
		"--allow-downgrades",
		"mysql-community-server=8.4.13-1debian13",
		"Pin: release o=MySQL",
		"exit $rc",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in script:\n%s", want, s)
		}
	}
	if strings.Contains(s, "systemctl start unattended-upgrades || true") {
		t.Fatal("unguarded unattended-upgrades start")
	}
	if _, err := exec.LookPath("sh"); err == nil {
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(s)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("sh -n failed: %v %s", err, out)
		}
	}
}

func TestInstallShellRejectsInjectionTokens(t *testing.T) {
	for _, bad := range []string{"pkg; rm -rf /", "pkg=$(id)", "-o", "pkg --option=x", "a b"} {
		s := Options{}.InstallShell([]string{bad}, false)
		if !strings.Contains(s, "exit 2") || strings.Contains(s, "apt-get $CLU_OPTS") {
			t.Fatalf("accepted unsafe token %q: %s", bad, s)
		}
	}
}

func TestKeyDownloadShell(t *testing.T) {
	s := KeyDownloadShell("/usr/share/keyrings/mysql.gpg", "BCA43417C3B485DD128EC6D4B7B3B788A8D3785C",
		"https://repo.mysql.com/RPM-GPG-KEY-mysql-2025")
	if !strings.Contains(s, "gpg --batch --dearmor") || !strings.Contains(s, "BCA43417C3B485DD128EC6D4B7B3B788A8D3785C") {
		t.Fatalf("unexpected key script: %s", s)
	}
	if _, err := exec.LookPath("sh"); err == nil {
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(s)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("sh -n failed: %v %s", err, out)
		}
	}
}

func TestUpdateShellSyntax(t *testing.T) {
	cases := []Options{
		{},
		{DebianMirror: DefaultDebianMirror},
		{SkipBaseOS: true, ExtraLines: []string{"deb [signed-by=/usr/share/keyrings/mysql.gpg] https://repo.mysql.com/apt/debian trixie mysql-8.4-lts"}},
	}
	for i, o := range cases {
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(o.UpdateShell())
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("case %d UpdateShell sh -n failed: %v\n%s\n%s", i, err, out, o.UpdateShell())
		}
	}
}
