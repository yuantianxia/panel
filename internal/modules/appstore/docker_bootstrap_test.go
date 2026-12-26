package appstore

import (
	"os/exec"
	"strings"
	"testing"
)

func TestDockerEnsureScriptOverseasUsesOfficialSourcesOnly(t *testing.T) {
	script := dockerEnsureScript(false)
	for _, forbidden := range []string{
		"mirrors.aliyun.com", "aliyuncs.com", "ghfast.top", "ghproxy", "tsinghua.edu.cn", "tuna", "huaweicloud", "ustc.edu.cn",
	} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("海外 Docker 自举脚本不得包含镜像/加速源 %q", forbidden)
		}
	}
	for _, required := range []string{
		"https://download.docker.com/linux", "https://download.docker.com/linux/static/stable",
		"https://github.com/docker/compose/releases/download/", "apt-get", "dnf", "yum", "zypper", "pacman",
		"docker-compose-plugin", "docker compose version", "-H unix:///var/run/docker.sock",
	} {
		if !strings.Contains(script, required) {
			t.Fatalf("自举脚本缺少必要内容 %q", required)
		}
	}
}

func TestDockerEnsureScriptCNHasMirrorAndOfficialFallback(t *testing.T) {
	script := dockerEnsureScript(true)
	if !strings.Contains(script, "https://mirrors.aliyun.com/docker-ce/linux") || !strings.Contains(script, "https://download.docker.com/linux") {
		t.Fatal("国内脚本应同时包含阿里云镜像与官方回退源")
	}
	if !strings.Contains(script, "https://ghfast.top/") || !strings.Contains(script, "https://github.com/docker/compose") {
		t.Fatal("国内脚本 compose 应包含加速前缀与官方回退")
	}
	if strings.Contains(script, "docker-compose-linux-amd64") {
		t.Fatal("compose 资产名必须为 x86_64/aarch64，不能硬编码 amd64")
	}
}

func TestDockerEnsureScriptShellSyntax(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("环境无 bash，跳过 bash -n")
	}
	for _, regionCN := range []bool{false, true} {
		cmd := exec.Command("bash", "-n")
		cmd.Stdin = strings.NewReader(dockerEnsureScript(regionCN))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("bash -n 失败(regionCN=%v): %v\n%s", regionCN, err, out)
		}
	}
}

func TestDockerUninstallScriptExtendedManagers(t *testing.T) {
	if s := dockerUninstallScript("zypper", false); !strings.Contains(s, "zypper --non-interactive remove -y") || strings.Contains(s, "rm -rf /var/lib/docker") {
		t.Fatalf("zypper 卸载脚本不符合预期: %s", s)
	}
	if s := dockerUninstallScript("pacman", true); !strings.Contains(s, "pacman -R --noconfirm") || !strings.Contains(s, "rm -rf /var/lib/docker /var/lib/containerd") {
		t.Fatalf("pacman 卸载脚本不符合预期: %s", s)
	}
}
