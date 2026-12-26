package appstore

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	goruntime "runtime"

	"cnb.cool/hanyuxin/panel/internal/aptrepo"
	"cnb.cool/hanyuxin/panel/internal/execx"
)

// compose/native 与 script 之外的应用形态全部依赖 Docker + Compose 插件。
// 自动安装策略与脚本仓库公共库 pm_ensure_docker 对齐：
// 出口地域为国内才走镜像加速，海外或探测失败一律只走官方源；
// 包管理器支持 apt / dnf / yum / zypper / pacman，失败后回退官方静态二进制 + systemd unit。

const (
	dockerStaticVersion = "26.1.4"
	dockerComposeVer    = "v2.27.1"
)

var outboundRegionCache struct {
	sync.Mutex
	cn      bool
	checked time.Time
	valid   bool
}

// outboundRegionCN 探测服务器公网出口是否在中国大陆（与 website.detectRegion 判据一致）。
// 探测失败返回 false（官方源安全默认）。
func outboundRegionCN() bool {
	outboundRegionCache.Lock()
	defer outboundRegionCache.Unlock()
	if outboundRegionCache.valid && time.Since(outboundRegionCache.checked) < 30*time.Minute {
		return outboundRegionCache.cn
	}
	cn, ok := probeOutboundCN()
	if ok {
		outboundRegionCache.cn = cn
		outboundRegionCache.checked = time.Now()
		outboundRegionCache.valid = true
	}
	return cn
}

func probeOutboundCN() (cn bool, ok bool) {
	client := &http.Client{Timeout: 3 * time.Second}
	if resp, err := client.Get("http://ip-api.com/json/?fields=countryCode"); err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			var v struct {
				CountryCode string `json:"countryCode"`
			}
			if json.NewDecoder(resp.Body).Decode(&v) == nil && v.CountryCode != "" {
				return strings.EqualFold(strings.TrimSpace(v.CountryCode), "cn"), true
			}
		}
	}
	if resp, err := client.Get("https://ipwho.is/"); err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			var w struct {
				Success     bool   `json:"success"`
				CountryCode string `json:"country_code"`
			}
			if json.NewDecoder(resp.Body).Decode(&w) == nil && w.Success && w.CountryCode != "" {
				return strings.EqualFold(strings.TrimSpace(w.CountryCode), "cn"), true
			}
		}
	}
	return false, false
}

func dockerDaemonReady() bool {
	if goruntime.GOOS != "linux" {
		return false
	}
	script := `command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 && docker compose version >/dev/null 2>&1`
	_, _, err := execx.RunShell("appstore:docker-ready", 30*time.Second, script)
	return err == nil
}

// ensureDockerInstalled 确保 docker 守护进程与 compose 插件就绪；返回安装阶段合并输出供排错。
func ensureDockerInstalled() (string, error) {
	script := dockerEnsureScript(outboundRegionCN())
	out, code, err := execx.RunShell("appstore:ensure-docker", 30*time.Minute, script)
	if err != nil {
		return out, fmt.Errorf("Docker 安装失败(exit %d): %s", code, tailOut(out))
	}
	return out, nil
}

func ensureDockerForCompose() error {
	if dockerDaemonReady() {
		return nil
	}
	_, err := ensureDockerInstalled()
	return err
}

// dockerAptBaseOptions 按地域选择隔离 apt 的基础源：国内阿里云加速，海外官方 debian/ubuntu 源。
func dockerAptBaseOptions(regionCN bool) aptrepo.Options {
	if regionCN {
		return pkgBaseOptions("auto")
	}
	return pkgBaseOptions("off")
}

// dockerEnsureScript 生成跨发行版 Docker + Compose 自举 shell（纯函数，便于单测审查海外源与分支）。
func dockerEnsureScript(regionCN bool) string {
	var b strings.Builder
	b.WriteString(`set -u
docker_ready() { command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; }
if docker_ready; then exit 0; fi
if command -v systemctl >/dev/null 2>&1; then systemctl enable --now docker.service >/dev/null 2>&1 || true; fi
for i in 1 2 3 4 5; do if docker_ready; then exit 0; fi; sleep 1; done
`)

	// apt 系：docker-ce 官方仓库（国内阿里云镜像优先、官方回退；海外只走官方）+ 隔离 sourcelist 验证
	candidates := []string{"https://download.docker.com/linux"}
	if regionCN {
		candidates = append([]string{"https://mirrors.aliyun.com/docker-ce/linux"}, candidates...)
	}
	b.WriteString(`
if command -v apt-get >/dev/null 2>&1; then
  echo "==> 配置 Docker apt 仓库" >&2
  (
    set -e
    APT_OS=$(. /etc/os-release 2>/dev/null && echo "${ID:-debian}")
    APT_LIKE=$(. /etc/os-release 2>/dev/null && echo "${ID_LIKE:-}")
    APT_UBU_CN=$(. /etc/os-release 2>/dev/null && echo "${UBUNTU_CODENAME:-}")
    APT_CN=$(. /etc/os-release 2>/dev/null && echo "${VERSION_CODENAME:-}")
    APT_MAJOR=$(. /etc/os-release 2>/dev/null && echo "${VERSION_ID:-12}" | cut -d. -f1)
    APT_REPO=debian
    case "$APT_OS" in
      ubuntu) APT_REPO=ubuntu; [ -n "$APT_CN" ] || APT_CN="$APT_UBU_CN" ;;
      debian) APT_REPO=debian ;;
      *) case " $APT_LIKE " in *" ubuntu "*) APT_REPO=ubuntu; [ -n "$APT_UBU_CN" ] && APT_CN="$APT_UBU_CN" ;; esac ;;
    esac
    if [ "$APT_REPO" = ubuntu ] && [ -n "$APT_UBU_CN" ]; then APT_CN="$APT_UBU_CN"; fi
    if [ -z "$APT_CN" ]; then
      case "$APT_REPO:$APT_MAJOR" in
        ubuntu:22) APT_CN=jammy ;; ubuntu:24) APT_CN=noble ;; ubuntu:25) APT_CN=plucky ;;
        debian:11) APT_CN=bullseye ;; debian:13) APT_CN=trixie ;; *) APT_CN=bookworm ;;
      esac
    fi
    baseOptInstall() {
      DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 update -y >/dev/null 2>&1 || true
      DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install -y "$@"
    }
`)
	b.WriteString("    candidates=('" + strings.Join(candidates, "' '") + "')\n")

	preInstall := dockerAptBaseOptions(regionCN).InstallShell([]string{"curl", "ca-certificates", "gnupg"}, false)
	b.WriteString("    ( " + preInstall + " ) || baseOptInstall curl ca-certificates gnupg\n")

	b.WriteString(`    install -d -m 0755 /etc/apt/keyrings
    dockerList=/etc/apt/sources.list.d/docker.list
    repo_ok=
    for base in "${candidates[@]}"; do
      APT_SUB="$APT_REPO"
      if curl -fsSL --connect-timeout 10 --max-time 60 "$base/$APT_SUB/gpg" | gpg --batch --dearmor --yes -o /etc/apt/keyrings/docker.gpg.tmp 2>/dev/null && [ -s /etc/apt/keyrings/docker.gpg.tmp ]; then
        mv /etc/apt/keyrings/docker.gpg.tmp /etc/apt/keyrings/docker.gpg && chmod 0644 /etc/apt/keyrings/docker.gpg
        echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] $base/$APT_SUB $APT_CN stable" > "$dockerList"
        if ( ` + aptrepo.Options{ExtraLists: []string{"/etc/apt/sources.list.d/docker.list"}, SkipBaseOS: true}.UpdateShell() + ` ); then
          repo_ok=1
          break
        fi
      fi
    done
    rm -f /etc/apt/keyrings/docker.gpg.tmp
    if [ -n "$repo_ok" ]; then
      ( ` + dockerAptBaseOptions(regionCN).InstallShell([]string{"docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin", "docker-compose-plugin"}, false) + ` ) || \
        baseOptInstall docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin || true
    fi
    if ! command -v docker >/dev/null 2>&1; then
      rm -f "$dockerList"
      baseOptInstall docker.io docker-compose-v2 || baseOptInstall docker.io docker-compose || baseOptInstall docker.io || true
    fi
  ) || true
fi
`)

	// RHEL 系 / Euler 系（dnf/yum）
	b.WriteString(`
if command -v dnf >/dev/null 2>&1 || command -v yum >/dev/null 2>&1; then
  YM=dnf; command -v dnf >/dev/null 2>&1 || YM=yum
  if ! command -v docker >/dev/null 2>&1; then
    echo "==> 通过 $YM 安装 Docker" >&2
    OS_ID=$(. /etc/os-release 2>/dev/null && echo "${ID:-}")
    OS_VER=$(. /etc/os-release 2>/dev/null && echo "${VERSION_ID:-7}" | cut -d. -f1)
    IS_EULER=0
    case "$OS_ID" in openeuler|anolis|alinux|opencloudos|tencentos|hce|euleros|kylin|ctyunos) IS_EULER=1 ;; esac
    if [ "$IS_EULER" != 1 ] && [ "$OS_ID" != amzn ]; then
      (
        set -e
        $YM -y install curl ca-certificates >/dev/null 2>&1 || true
        repo_file=/etc/yum.repos.d/docker-ce.repo
        if [ "$OS_ID" = fedora ]; then
          curl -fsSL --connect-timeout 15 --max-time 60 https://download.docker.com/linux/fedora/docker-ce.repo -o "$repo_file"
        else
          curl -fsSL --connect-timeout 15 --max-time 60 https://download.docker.com/linux/centos/docker-ce.repo -o "$repo_file"
        fi
        $YM makecache >/dev/null 2>&1 || true
        if [ "$YM" = dnf ]; then
          $YM -y --allowerasing install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
        else
          $YM -y install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
        fi
      ) || true
    fi
    if ! command -v docker >/dev/null 2>&1; then
      rm -f /etc/yum.repos.d/docker-ce.repo
      $YM -y install docker docker-compose >/dev/null 2>&1 || \
      $YM -y install moby-engine docker-compose-plugin >/dev/null 2>&1 || \
      $YM -y install docker-engine docker-compose >/dev/null 2>&1 || \
      $YM -y install docker >/dev/null 2>&1 || true
      $YM -y install docker-compose-plugin >/dev/null 2>&1 || $YM -y install docker-compose >/dev/null 2>&1 || true
    fi
  fi
fi
`)

	// openSUSE / SLES（zypper）
	b.WriteString(`
if command -v zypper >/dev/null 2>&1 && ! command -v docker >/dev/null 2>&1; then
  echo "==> 通过 zypper 安装 Docker" >&2
  zypper --non-interactive refresh >/dev/null 2>&1 || true
  zypper --non-interactive --gpg-auto-import-keys install --auto-agree-with-licenses docker docker-compose >/dev/null 2>&1 || \
  zypper --non-interactive --gpg-auto-import-keys install --auto-agree-with-licenses docker >/dev/null 2>&1 || true
fi
`)

	// Arch / Manjaro（pacman）
	b.WriteString(`
if command -v pacman >/dev/null 2>&1 && ! command -v docker >/dev/null 2>&1; then
  echo "==> 通过 pacman 安装 Docker" >&2
  pacman -Sy --noconfirm --needed docker docker-compose >/dev/null 2>&1 || true
fi
`)

	// 官方静态二进制兜底（引擎 + compose 插件分别补齐缺失部分）
	composePrefixes := `""`
	if regionCN {
		composePrefixes = `"https://ghfast.top/" ""`
	}
	b.WriteString(`
if ! docker_ready; then
  echo "==> 检查/使用 Docker 官方静态二进制兜底" >&2
  case "$(uname -m)" in
    x86_64|amd64) st_arch=x86_64 ;;
    aarch64|arm64) st_arch=aarch64 ;;
    armv7l) st_arch=armhf ;;
    *) st_arch=$(uname -m) ;;
  esac
  st_dir=$(mktemp -d /tmp/clu-docker-static.XXXXXX) || st_dir=
  if [ -n "$st_dir" ] && { ! command -v dockerd >/dev/null 2>&1 || ! command -v docker >/dev/null 2>&1; }; then
    st_url="https://download.docker.com/linux/static/stable/$st_arch/docker-` + dockerStaticVersion + `.tgz"
    if curl -fsSL --connect-timeout 15 --retry 2 --max-time 900 -o "$st_dir/docker.tgz" "$st_url"; then
      if tar -xzf "$st_dir/docker.tgz" -C "$st_dir"; then
        cp -f "$st_dir"/docker/* /usr/local/bin/
        chmod 0755 /usr/local/bin/docker* /usr/local/bin/containerd* /usr/local/bin/runc /usr/local/bin/ctr 2>/dev/null || true
      fi
    fi
    rm -rf "$st_dir"
  elif [ -n "$st_dir" ]; then
    rm -rf "$st_dir"
  fi

  if ! docker compose version >/dev/null 2>&1; then
    c_arch=$(uname -m)
    case "$c_arch" in amd64) c_arch=x86_64 ;; arm64) c_arch=aarch64 ;; esac
    c_dir=/usr/local/lib/docker/cli-plugins
    mkdir -p "$c_dir"
    c_base="https://github.com/docker/compose/releases/download/` + dockerComposeVer + `/docker-compose-linux-$c_arch"
    for c_prefix in ` + composePrefixes + `; do
      rm -f "$c_dir/docker-compose"
      if curl -fsSL --connect-timeout 15 --retry 2 --max-time 600 -o "$c_dir/docker-compose" "$c_prefix$c_base"; then
        chmod 0755 "$c_dir/docker-compose"
        break
      fi
    done
    [ -s "$c_dir/docker-compose" ] && chmod 0755 "$c_dir/docker-compose" || rm -f "$c_dir/docker-compose"
  fi

  if command -v systemctl >/dev/null 2>&1; then
    groupadd -f docker >/dev/null 2>&1 || true
    if ! systemctl cat containerd.service >/dev/null 2>&1 && [ -x /usr/local/bin/containerd ]; then
      cat > /etc/systemd/system/containerd.service <<'UNITEOF'
[Unit]
Description=containerd container runtime
After=network.target

[Service]
Environment=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ExecStart=/usr/local/bin/containerd
Restart=always
Delegate=yes
KillMode=process
OOMScoreAdjust=-999
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
UNITEOF
    fi
    if ! systemctl cat docker.service >/dev/null 2>&1 && [ -x /usr/local/bin/dockerd ]; then
      cat > /etc/systemd/system/docker.service <<'UNITEOF'
[Unit]
Description=Docker Application Container Engine
After=network-online.target containerd.service
Wants=network-online.target containerd.service

[Service]
Type=notify
Environment=PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
ExecStart=/usr/local/bin/dockerd -H unix:///var/run/docker.sock --containerd=/run/containerd/containerd.sock
ExecReload=/bin/kill -s HUP $MAINPID
TimeoutSec=0
RestartSec=2
Restart=always
LimitNOFILE=infinity
LimitNPROC=infinity
LimitCORE=infinity
Delegate=yes
KillMode=process

[Install]
WantedBy=multi-user.target
UNITEOF
    fi
    systemctl daemon-reload >/dev/null 2>&1 || true
    systemctl enable containerd.service docker.service >/dev/null 2>&1 || true
  fi
fi

if command -v systemctl >/dev/null 2>&1; then
  systemctl enable docker.service >/dev/null 2>&1 || true
  systemctl start docker.service >/dev/null 2>&1 || true
fi
ok=
for i in $(seq 1 30); do
  if docker_ready; then ok=1; break; fi
  sleep 2
done
if [ "$ok" != 1 ]; then
  echo "Docker 守护进程或 docker compose 插件未能就绪，请检查 systemctl status docker 与 journalctl -u docker" >&2
  exit 1
fi
docker version --format '{{.Server.Version}}' 2>/dev/null || docker --version
docker compose version
`)
	return b.String()
}

// detectDockerPkgManager 卸载专用：不改动 detectPkgManager 的 apt/dnf/yum 契约以免影响 package 模板。
func detectDockerPkgManager() string {
	for _, pair := range [][2]string{
		{"/usr/bin/apt-get", "apt"},
		{"/usr/bin/dnf", "dnf"},
		{"/usr/bin/yum", "yum"},
		{"/usr/bin/zypper", "zypper"},
		{"/usr/bin/pacman", "pacman"},
	} {
		if _, err := os.Stat(pair[0]); err == nil {
			return pair[1]
		}
	}
	return ""
}
