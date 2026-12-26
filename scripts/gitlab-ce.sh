#!/usr/bin/env bash
# GitLab CE 社区版：按发行版多级策略安装。
#   策略 A：Debian/Ubuntu 受支持代号 → packages.gitlab.com 官方 apt 源（国内可 TUNA 镜像优先）
#   策略 B：EL 8/9/10（RHEL/Rocky/Alma/CentOS 等）→ packages.gitlab.com 官方 yum 源
#   策略 C：其余系统（Arch/openSUSE/openEuler/Anolis/Fedora 等）或原生安装失败 → Docker 官方镜像 + systemd 托管
# 海外严格只走官方源。凭据仅写面板受限通道，日志不打印密码。
set -euo pipefail
umask 077
# BEGIN COMMON LIB (managed by tools/render; do not edit)
# =====================================================================
# CluPanel Store Common Library (lib/common.sh)
# 内嵌于每个 scripts/*.sh（由 tools/render.mjs 写入 # BEGIN/END COMMON LIB 块）。
# 仅定义函数与只读工具变量，顶层不执行任何命令、不改写业务位置参数。
# 禁止在本文件出现字面量 PANEL_PARAM_ + 大写参数名（门禁按正则统计参数引用）。
# =====================================================================

pm_die() { printf '错误: %s\n' "$*" >&2; exit 1; }
pm_warn() { printf '警告: %s\n' "$*" >&2; }
pm_info() { printf '==> %s\n' "$*"; }

pm_is_root() { [ "$(id -u)" = 0 ]; }

pm_arch() {
  case "$(uname -m)" in
    x86_64|amd64) printf 'amd64' ;;
    aarch64|arm64) printf 'arm64' ;;
    armv7l|armv7|armhf) printf 'arm' ;;
    i386|i686) printf '386' ;;
    *) uname -m ;;
  esac
}

pm_vendor_arch() {
  case "$(pm_arch)" in
    amd64) printf 'x86_64' ;;
    arm64) printf 'aarch64' ;;
    arm) printf 'armv7' ;;
    386) printf 'i386' ;;
    *) uname -m ;;
  esac
}

pm_libc() {
  if ldd /bin/sh 2>&1 | grep -qi musl || [ -e /lib/ld-musl-x86_64.so.1 ] || [ -e /lib/ld-musl-aarch64.so.1 ]; then
    printf 'musl'
  else
    printf 'glibc'
  fi
}

# 出口地域：cn（中国大陆，可用镜像加速）/ intl（海外或探测失败，一律官方源）。
# 判据与面板 detectRegion 一致；可用环境变量 PM_REGION=cn|intl 强制指定。
pm_region() {
  if [ -n "${PM_REGION:-}" ]; then printf '%s' "$PM_REGION"; return 0; fi
  if [ -n "${_PM_REGION_MEMO:-}" ]; then printf '%s' "$_PM_REGION_MEMO"; return 0; fi
  local cache=/tmp/.pm-region-0 cc=''
  [ "$(id -u)" != 0 ] && cache=/tmp/.pm-region-$(id -u)
  if [ -r "$cache" ] && [ -n "$(find "$cache" -mmin -60 2>/dev/null)" ]; then
    cc=$(cat "$cache" 2>/dev/null | tr -d ' \r\n' || true)
  fi
  if [ -z "$cc" ] && command -v curl >/dev/null 2>&1; then
    cc=$(curl -fsSL --connect-timeout 3 --max-time 4 'http://ip-api.com/json/?fields=countryCode' 2>/dev/null \
      | sed -n 's/.*"countryCode"[[:space:]]*:[[:space:]]*"\([A-Za-z]\{2\}\)".*/\1/p' | head -n 1 || true)
    if [ -z "$cc" ]; then
      cc=$(curl -fsSL --connect-timeout 3 --max-time 4 'https://ipwho.is/' 2>/dev/null \
        | sed -n 's/.*"country_code"[[:space:]]*:[[:space:]]*"\([A-Za-z]\{2\}\)".*/\1/p' | head -n 1 || true)
    fi
    if [ -n "$cc" ]; then
      case "$cc" in [cC][nN]) cc=cn ;; *) cc=intl ;; esac
      printf '%s\n' "$cc" > "$cache" 2>/dev/null || true
      chmod 0644 "$cache" 2>/dev/null || true
    fi
  fi
  case "$cc" in cn|CN) cc=cn ;; *) cc=intl ;; esac
  _PM_REGION_MEMO=$cc
  printf '%s' "$cc"
}

# 镜像列表选择：海外严格只输出官方源参数；国内输出镜像参数（调用方可在其后追加官方兜底）
pm_source_list() {
  if [ "$(pm_region)" = cn ]; then printf '%s\n' "$1"; else printf '%s\n' "$2"; fi
}

# 读取 /etc/os-release 并归一化为 PM_* 全局变量（不污染 ID/VERSION 等业务常用变量）
pm_detect_os() {
  local ID='' ID_LIKE='' VERSION='' VERSION_ID='' VERSION_CODENAME='' UBUNTU_CODENAME='' PRETTY_NAME='' NAME=''
  local osrel=${PM_OS_RELEASE_FILE:-/etc/os-release}
  if [ -r "$osrel" ]; then
    # shellcheck disable=SC1091
    . "$osrel"
  fi
  PM_OS_ID=$(printf '%s' "${ID:-unknown}" | tr 'A-Z' 'a-z')
  PM_OS_ID_LIKE=$(printf '%s' "${ID_LIKE:-}" | tr 'A-Z' 'a-z')
  PM_OS_VER=${VERSION_ID:-}
  PM_OS_MAJOR=${PM_OS_VER%%.*}
  PM_CODENAME=${UBUNTU_CODENAME:-$VERSION_CODENAME}
  PM_OS_PRETTY=${PRETTY_NAME:-$PM_OS_ID $PM_OS_VER}
  local all=" $PM_OS_ID $PM_OS_ID_LIKE "

  case "$PM_OS_ID" in
    debian|ubuntu|linuxmint|deepin|uos|kali|pop|elementary|raspbian|zorin|parrot|mx|pureos|antix) PM_FAMILY='debian' ;;
    rhel|centos|rocky|almalinux|alma|fedora|ol|oracle|virtuozzo|scientific|amzn|centos_stream|openeuler|euleros|hce|anolis|alinux|opencloudos|tencentos|kylin|neokylin|uos-server|ctyunos|bisheng|velinux) PM_FAMILY='rhel' ;;
    opensuse|opensuse-leap|opensuse-tumbleweed|sles|sled|suse) PM_FAMILY='suse' ;;
    arch|manjaro|endeavouros|garuda|cachyos|artix|arcolinux) PM_FAMILY='arch' ;;
    alpine) PM_FAMILY='alpine' ;;
    *)
      case "$all" in
        *" debian "*|*" ubuntu "*) PM_FAMILY='debian' ;;
        *" rhel "*|*" fedora "*|*" centos "*) PM_FAMILY='rhel' ;;
        *" suse "*|*" opensuse "*) PM_FAMILY='suse' ;;
        *" arch "*) PM_FAMILY='arch' ;;
        *) PM_FAMILY='unknown' ;;
      esac
      ;;
  esac

  # openEuler / 欧拉系 / 龙蜥 / 麒麟 / 腾讯系：使用 dnf/yum（RPM），单独标记生态便于日志与源处理
  case "$PM_OS_ID" in
    openeuler|euleros|hce|anolis|alinux|opencloudos|tencentos|kylin|neokylin|uos-server|ctyunos|bisheng|velinux)
      PM_IS_EULER_RPM=1 ;;
    *)
      case "$all" in *" openeuler "*|*" anolis "*) PM_IS_EULER_RPM=1 ;; *) PM_IS_EULER_RPM=0 ;; esac ;;
  esac

  if command -v apt-get >/dev/null 2>&1; then PM_PM='apt'
  elif command -v dnf >/dev/null 2>&1; then PM_PM='dnf'
  elif command -v yum >/dev/null 2>&1; then PM_PM='yum'
  elif command -v zypper >/dev/null 2>&1; then PM_PM='zypper'
  elif command -v pacman >/dev/null 2>&1; then PM_PM='pacman'
  elif command -v apk >/dev/null 2>&1; then PM_PM='apk'
  else PM_PM='none'; fi

  # Debian 家族 apt 代号归一（衍生发行版取自身 codename，若为空回退 debian 稳定代号映射）
  PM_APT_DISTRO="$PM_OS_ID"
  PM_APT_CODENAME="$PM_CODENAME"
  case "$PM_OS_ID" in
    ubuntu) PM_APT_DISTRO='ubuntu' ;;
    debian) PM_APT_DISTRO='debian' ;;
    linuxmint|pop|elementary|zorin|deepin) PM_APT_DISTRO='ubuntu' ;;
    kali|parrot|raspbian) PM_APT_DISTRO='debian' ;;
  esac
  if [ -z "$PM_APT_CODENAME" ] && [ "$PM_FAMILY" = debian ]; then
    case "$PM_OS_MAJOR" in
      11) PM_APT_CODENAME='bullseye' ;;
      12) PM_APT_CODENAME='bookworm' ;;
      13) PM_APT_CODENAME='trixie' ;;
      *) PM_APT_CODENAME='bookworm' ;;
    esac
  fi
  if [ "$PM_APT_DISTRO" = ubuntu ] && [ "$PM_FAMILY" = debian ] && [ "$PM_OS_ID" != ubuntu ]; then
    # Linux Mint 21/22 等默认 VERSION_CODENAME 是自身代号；Ubuntu 系仓库需 ubuntu 代号
    case "$PM_CODENAME" in
      jammy|noble|oracular|plucky|questing|focal|mantic|lunar) PM_APT_CODENAME="$PM_CODENAME" ;;
      vanessa|vera|victoria|virginia|xia|xena|zora) PM_APT_CODENAME='jammy' ;;
      *) PM_APT_CODENAME='noble' ;;
    esac
  fi

  # RHEL EL 主版本映射（仅用于外部 el 仓库； Fedora 用版本号本身）
  PM_EL_VER="$PM_OS_MAJOR"
  case "$PM_OS_ID" in
    amzn) PM_EL_VER='7' ;;
  esac
}

pm_require_os() { [ -z "${PM_PM:-}" ] && pm_detect_os; return 0; }

pm_has() { command -v "$1" >/dev/null 2>&1; }

# ---------------- 包管理器抽象 ----------------

pm_pkg_update() {
  pm_require_os
  case "$PM_PM" in
    apt) DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 update -y ;;
    dnf) dnf -y makecache --refresh >/dev/null 2>&1 || dnf -y makecache ;;
    yum) yum -y makecache >/dev/null 2>&1 || true ;;
    zypper) zypper --non-interactive --gpg-auto-import-keys ref >/dev/null 2>&1 || zypper --non-interactive ref ;;
    pacman) pacman -Sy --noconfirm ;;
    apk) apk update ;;
    *) return 1 ;;
  esac
}

pm_pkg_installed() {
  pm_require_os
  local p=$1
  case "$PM_PM" in
    apt) dpkg-query -W -f='${Status}' "$p" 2>/dev/null | grep -qx 'install ok installed' ;;
    dnf|yum) rpm -q "$p" >/dev/null 2>&1 ;;
    zypper) rpm -q "$p" >/dev/null 2>&1 ;;
    pacman) pacman -Q "$p" >/dev/null 2>&1 ;;
    apk) apk info -e "$p" >/dev/null 2>&1 ;;
    *) return 1 ;;
  esac
}

pm_pkg_install() {
  [ "$#" -gt 0 ] || return 0
  pm_require_os
  pm_info "安装系统包: $*"
  case "$PM_PM" in
    apt)
      DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install -y "$@"
      ;;
    dnf) dnf -y --setopt=install_weak_deps=False install "$@" ;;
    yum) yum -y install "$@" ;;
    zypper) zypper --non-interactive --gpg-auto-import-keys install --auto-agree-with-licenses "$@" ;;
    pacman) pacman -Sy --noconfirm --needed "$@" ;;
    apk) apk add --no-cache "$@" ;;
    *) pm_die "未识别的包管理器（系统 $PM_OS_PRETTY），请手动安装: $*" ;;
  esac
}

pm_pkg_install_retry() {
  [ "$#" -gt 0 ] || return 0
  if pm_pkg_install "$@"; then return 0; fi
  pm_warn '首次安装失败，刷新软件包索引后重试'
  pm_pkg_update || true
  pm_pkg_install "$@"
}

pm_pkg_remove() {
  [ "$#" -gt 0 ] || return 0
  pm_require_os
  case "$PM_PM" in
    apt) DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 purge -y "$@" ;;
    dnf) dnf -y remove "$@" ;;
    yum) yum -y remove "$@" ;;
    zypper) zypper --non-interactive remove -y "$@" ;;
    pacman) pacman -R --noconfirm "$@" ;;
    apk) apk del "$@" ;;
  esac
}

# 通用工具/包名 → 当前发行版包名映射（可多个包名，空格分隔）
pm_map_pkg() {
  pm_require_os
  local name=$1
  case "$name" in
    curl) printf 'curl' ;;
    wget) printf 'wget' ;;
    ca-certificates) printf 'ca-certificates' ;;
    python3) printf 'python3' ;;
    python) printf 'python3' ;;
    tar) printf 'tar' ;;
    xz) [ "$PM_PM" = apt ] && printf 'xz-utils' || printf 'xz' ;;
    bzip2) printf 'bzip2' ;;
    gzip) printf 'gzip' ;;
    unzip) printf 'unzip' ;;
    zip) printf 'zip' ;;
    flock) printf 'util-linux' ;;
    sha256sum|coreutils) printf 'coreutils' ;;
    ss) if [ "$PM_PM" = apt ] || [ "$PM_PM" = zypper ] || [ "$PM_PM" = pacman ]; then printf 'iproute2'; else printf 'iproute'; fi ;;
    ip) if [ "$PM_PM" = apt ] || [ "$PM_PM" = zypper ] || [ "$PM_PM" = pacman ]; then printf 'iproute2'; else printf 'iproute'; fi ;;
    lsof) printf 'lsof' ;;
    openssl) printf 'openssl' ;;
    procps|ps|free) if [ "$PM_PM" = apt ]; then printf 'procps'; else printf 'procps-ng'; fi ;;
    diff) printf 'diffutils' ;;
    awk) if [ "$PM_PM" = apt ]; then printf 'gawk'; else printf 'gawk'; fi ;;
    sed) printf 'sed' ;;
    grep) printf 'grep' ;;
    find) printf 'findutils' ;;
    which) if [ "$PM_PM" = apt ] || [ "$PM_PM" = dnf ] || [ "$PM_PM" = yum ] || [ "$PM_PM" = zypper ]; then printf 'which'; else printf 'which'; fi ;;
    useradd) case "$PM_PM" in apt) printf 'passwd' ;; dnf|yum) printf 'shadow-utils' ;; *) printf 'shadow' ;; esac ;;
    groupadd) case "$PM_PM" in apt) printf 'passwd' ;; dnf|yum) printf 'shadow-utils' ;; *) printf 'shadow' ;; esac ;;
    modprobe) printf 'kmod' ;;
    mkfs.ext4) printf 'e2fsprogs' ;;
    mkfs.xfs) printf 'xfsprogs' ;;
    mkfs.btrfs|btrfs) printf 'btrfs-progs' ;;
    parted|partprobe) printf 'parted' ;;
    lsblk|wipefs) printf 'util-linux' ;;
    git) printf 'git' ;;
    jq) printf 'jq' ;;
    iptables) printf 'iptables' ;;
    nft|nftables) printf 'nftables' ;;
    conntrack) [ "$PM_PM" = apt ] && printf 'conntrack' || printf 'conntrack-tools' ;;
    socat) printf 'socat' ;;
    sqlite3) [ "$PM_PM" = apt ] && printf 'sqlite3' || printf 'sqlite' ;;
    openssl-devel) if [ "$PM_PM" = apt ]; then printf 'libssl-dev'; else printf 'openssl-devel'; fi ;;
    build_tools)
      case "$PM_PM" in
        apt) printf 'build-essential' ;;
        dnf|yum) printf 'gcc gcc-c++ make' ;;
        zypper) printf 'gcc gcc-c++ make' ;;
        pacman) printf 'base-devel' ;;
        *) printf 'build-base' ;;
      esac ;;
    semanage)
      if [ "$PM_PM" = dnf ]; then printf 'policycoreutils-python-utils'; elif [ "$PM_PM" = yum ]; then
        if [ "${PM_OS_MAJOR:-8}" -lt 8 ] 2>/dev/null; then printf 'policycoreutils-python'; else printf 'policycoreutils-python-utils'; fi
      elif [ "$PM_PM" = apt ]; then printf 'policycoreutils'; else printf 'policycoreutils'; fi ;;
    *) printf '%s' "$name" ;;
  esac
}

# pm_ensure_tools <通用命令名...>：命令不存在时自动映射包名并安装
pm_ensure_tools() {
  local t='' pkgs='' m=''
  pm_require_os
  [ "$PM_PM" != none ] || pm_die '未找到可用包管理器（apt/dnf/yum/zypper/pacman）'
  for t in "$@"; do
    case "$t" in
      ca-certificates|build_tools) m=$(pm_map_pkg "$t") ;;
      *)
        if pm_has "$t"; then continue; fi
        m=$(pm_map_pkg "$t") ;;
    esac
    for m in $m; do
      pm_pkg_installed "$m" 2>/dev/null || pkgs="$pkgs $m"
    done
  done
  if [ -n "$pkgs" ]; then
    # shellcheck disable=SC2086
    pm_pkg_install_retry $pkgs || pm_die "依赖软件包安装失败:$pkgs"
  fi
}

# ---------------- 服务托管（systemd 优先，OpenRC 兜底） ----------------

pm_has_systemd() { pm_has systemctl && [ -d /run/systemd/system ]; }

pm_write_unit() {
  local unit=$1
  case "$unit" in *.service) ;; *) unit="$unit.service" ;; esac
  if pm_has_systemd; then
    cat > "/etc/systemd/system/$unit"
    systemctl daemon-reload
  else
    pm_warn "非 systemd 环境，无法写入 systemd 单元 $unit"
    return 1
  fi
}

pm_enable_now() {
  local unit=$1
  case "$unit" in *.service) ;; *) unit="$unit.service" ;; esac
  if pm_has_systemd; then
    systemctl enable --now "$unit" >/dev/null 2>&1 || systemctl start "$unit"
  elif pm_has rc-update && pm_has rc-service; then
    rc-update add "${unit%.service}" default >/dev/null 2>&1 || true
    rc-service "${unit%.service}" start >/dev/null 2>&1 || true
  fi
}

pm_restart_unit() {
  local unit=$1
  case "$unit" in *.service) ;; *) unit="$unit.service" ;; esac
  if pm_has_systemd; then
    systemctl restart "$unit"
  elif pm_has rc-service; then
    rc-service "${unit%.service}" restart
  fi
}

pm_stop_unit() {
  local unit=$1
  case "$unit" in *.service) ;; *) unit="$unit.service" ;; esac
  if pm_has_systemd; then
    systemctl stop "$unit"
  elif pm_has rc-service; then
    rc-service "${unit%.service}" stop >/dev/null 2>&1 || true
  fi
}

pm_unit_active() {
  local unit=$1
  case "$unit" in *.service) ;; *) unit="$unit.service" ;; esac
  if pm_has_systemd; then systemctl is-active --quiet "$unit"
  elif pm_has rc-service; then rc-service "${unit%.service}" status >/dev/null 2>&1
  else return 1; fi
}

# ---------------- 防火墙与 SELinux ----------------

# 仅向已处于活动状态的防火墙放行端口（不主动启用防火墙，避免误伤面板连接）
pm_open_ports() {
  local list=${1:-} p port
  [ -n "$list" ] || return 0
  list=$(printf '%s' "$list" | tr ',' ' ')
  local ufw_active=0 fw_active=0 changed=0
  if pm_has ufw && ufw status 2>/dev/null | head -1 | grep -q 'active'; then ufw_active=1; fi
  if pm_has firewall-cmd && firewall-cmd --state >/dev/null 2>&1; then fw_active=1; fi
  for port in $list; do
    [[ "$port" =~ ^[0-9]+$ ]] && [ "$port" -ge 1 ] && [ "$port" -le 65535 ] || continue
    if [ "$ufw_active" = 1 ]; then ufw allow "${port}/tcp" >/dev/null 2>&1 || true; fi
    if [ "$fw_active" = 1 ]; then firewall-cmd --permanent --add-port="${port}/tcp" >/dev/null 2>&1 || true; changed=1; fi
  done
  if [ "$fw_active" = 1 ] && [ "$changed" = 1 ]; then firewall-cmd --reload >/dev/null 2>&1 || true; fi
  return 0
}

pm_open_ports_udp() {
  local list=${1:-} port
  [ -n "$list" ] || return 0
  list=$(printf '%s' "$list" | tr ',' ' ')
  local ufw_active=0 fw_active=0 changed=0
  if pm_has ufw && ufw status 2>/dev/null | head -1 | grep -q 'active'; then ufw_active=1; fi
  if pm_has firewall-cmd && firewall-cmd --state >/dev/null 2>&1; then fw_active=1; fi
  for port in $list; do
    [[ "$port" =~ ^[0-9]+$ ]] && [ "$port" -ge 1 ] && [ "$port" -le 65535 ] || continue
    if [ "$ufw_active" = 1 ]; then ufw allow "${port}/udp" >/dev/null 2>&1 || true; fi
    if [ "$fw_active" = 1 ]; then firewall-cmd --permanent --add-port="${port}/udp" >/dev/null 2>&1 || true; changed=1; fi
  done
  if [ "$fw_active" = 1 ] && [ "$changed" = 1 ]; then firewall-cmd --reload >/dev/null 2>&1 || true; fi
  return 0
}

pm_selinux_enforcing() {
  if pm_has getenforce; then [ "$(getenforce 2>/dev/null)" = 'Enforcing' ]; return $?; fi
  [ -r /sys/fs/selinux/enforce ] && [ "$(cat /sys/fs/selinux/enforce 2>/dev/null)" = 1 ]
}

# 为 SELinux Enforcing 系统放行非标准服务端口类型（如 http_port_t / ssh_port_t）
pm_selinux_port() {
  local type=$1 port=$2
  pm_selinux_enforcing || return 0
  if ! pm_has semanage; then
    pm_ensure_tools semanage >/dev/null 2>&1 || pm_warn '无法安装 semanage，SELinux 端口策略未配置'
    pm_has semanage || return 0
  fi
  if semanage port -l 2>/dev/null | awk -v t="$type" -v p="$port" '$1==t && $2 ~ /tcp/ {n=split($0,a,","); for(i=1;i<=n;i++) if(a[i]+0==p) f=1} END{exit !f}'; then
    return 0
  fi
  semanage port -a -t "$type" -p tcp "$port" >/dev/null 2>&1 || semanage port -m -t "$type" -p tcp "$port" >/dev/null 2>&1 || \
    pm_warn "SELinux 放行端口 $port ($type) 失败"
}

# ---------------- 用户与目录 ----------------

pm_ensure_sysuser() {
  local user=$1 home=$2 shell_path=''
  pm_ensure_tools useradd groupadd >/dev/null 2>&1 || true
  if [ -x /usr/sbin/nologin ]; then shell_path=/usr/sbin/nologin; elif [ -x /sbin/nologin ]; then shell_path=/sbin/nologin; else shell_path=/bin/false; fi
  if id "$user" >/dev/null 2>&1; then
    usermod -d "$home" "$user" >/dev/null 2>&1 || true
  else
    useradd --system --home-dir "$home" --create-home --shell "$shell_path" "$user" || \
      useradd -r -m -d "$home" -s "$shell_path" "$user"
  fi
  mkdir -p -- "$home"
}

# ---------------- 下载与校验 ----------------

pm_download() {
  local url=$1 dest=$2
  if pm_has curl; then
    curl -fL --proto '=https' --proto-redir '=https' --connect-timeout 10 --retry 2 --retry-delay 2 --max-time 1800 -o "$dest" "$url"
  elif pm_has wget; then
    wget -t 2 -T 15 -O "$dest" "$url"
  else
    pm_ensure_tools curl || return 1
    curl -fL --connect-timeout 10 --retry 2 --max-time 1800 -o "$dest" "$url"
  fi
}

# GitHub 加速前缀轮试 + 官方直连兜底；拒绝空文件与 HTML 网页
pm_github_dl() {
  local url=$1 dest=$2 prefix='' prefixes=''
  # 海外直连 GitHub 官方，绝不走第三方加速代理；国内才用加速前缀兜底官方
  if [ "$(pm_region)" = cn ]; then prefixes='https://ghfast.top/ https://ghproxy.net/ https://gh.llkk.cc/ '; fi
  for prefix in $prefixes ''; do
    rm -f -- "$dest"
    echo "==> 下载 $prefix$url" >&2
    if pm_download "$prefix$url" "$dest" && pm_not_html "$dest"; then
      return 0
    fi
  done
  rm -f -- "$dest"
  return 1
}

pm_not_html() {
  local f=$1
  [ -s "$f" ] || return 1
  local head_bytes
  head_bytes=$(head -c 256 "$f" 2>/dev/null | tr 'A-Z' 'a-z' || true)
  case "$head_bytes" in *'<!doctype html'*|*'<html'*) return 1 ;; esac
  return 0
}

pm_sha256_ok() {
  local f=$1 want=$2
  pm_ensure_tools sha256sum >/dev/null 2>&1 || true
  printf '%s  %s\n' "$want" "$f" | sha256sum -c --status -
}

pm_sha256_file() {
  sha256sum "$1" | awk '{print $1}'
}

# 从 sidecar（如 sha256 文本 / .sha256）解析指定文件名的 64 位 hex 摘要
pm_parse_sidecar_sha() {
  local file=$1 fname=$2
  awk -v fn="$fname" 'NF>=2 { g=$1; sub(/^\*/,"",g); sub(/^[[:space:]]+/,"",g); if (length(g)==64 && g ~ /^[0-9a-fA-F]+$/ && $NF==fn) {print tolower(g); found=1; exit} } NF==1 && length($1)==64 && $1 ~ /^[0-9a-fA-F]+$/ {last=tolower($1)} END{if(!found && last!="") print last}' "$file"
}

# ---------------- 随机值与 JSON 回显 ----------------

pm_rand_hex() {
  local n=${1:-16}
  if pm_has openssl; then openssl rand -hex "$n"; else od -An -N "$n" -tx1 /dev/urandom | tr -d ' \n' | head -c "$((n * 2))"; fi
  printf '\n'
}

pm_rand_token() { pm_rand_hex "${1:-24}" | tr -d '\n' | cut -c1-32; }

pm_json_escape() {
  local s=$1
  s=${s//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//$'\n'/\\n}
  s=${s//$'\r'/\\r}
  s=${s//$'\t'/\\t}
  printf '"%s"' "$s"
}

# 写面板凭据通道（$PANEL_INFO_FILE，JSON 键 URL/USER/PASS/PORTS/UNIT/DIR）
pm_emit_info() {
  local url=${1:-} user=${2:-} pass=${3:-} ports=${4:-} unit=${5:-} dir=${6:-}
  [ -n "${PANEL_INFO_FILE:-}" ] || return 0
  [ ! -L "$PANEL_INFO_FILE" ] || pm_die '凭据通道文件为符号链接，拒绝写入'
  if pm_has python3; then
    INFO_URL="$url" INFO_USER="$user" INFO_PASS="$pass" INFO_PORTS="$ports" INFO_UNIT="$unit" INFO_DIR="$dir" \
      python3 - "$PANEL_INFO_FILE" <<'PYEOF'
import json, os, sys
payload = {k: os.environ.get('INFO_' + k, '') for k in ('URL', 'USER', 'PASS', 'PORTS', 'UNIT', 'DIR')}
with open(sys.argv[1], 'w', encoding='utf-8') as f:
    json.dump(payload, f, ensure_ascii=False)
PYEOF
  else
    {
      printf '{'
      local first=1 k v
      for k in URL USER PASS PORTS UNIT DIR; do
        case $k in
          URL) v=$url ;; USER) v=$user ;; PASS) v=$pass ;; PORTS) v=$ports ;; UNIT) v=$unit ;; DIR) v=$dir ;;
        esac
        [ "$first" = 1 ] || printf ','
        first=0
        printf '"%s":%s' "$k" "$(pm_json_escape "$v")"
      done
      printf '}\n'
    } > "$PANEL_INFO_FILE"
  fi
  chmod 0600 -- "$PANEL_INFO_FILE" 2>/dev/null || true
}

# ---------------- 端口检测 ----------------

pm_port_in_use() {
  local port=$1
  if pm_has ss && ss -tlnH "sport = :$port" 2>/dev/null | grep -q .; then return 0; fi
  if pm_has ss && ss -ulnh 2>/dev/null | awk -v p=":$port" '$4 ~ p"$" {found=1} END{exit !found}'; then return 0; fi
  if ! pm_has ss; then
    local hex
    hex=$(printf '%04X' "$port")
    awk -v h=":$hex" 'NR>1 {split($2,a,":"); if(toupper($2) ~ h"$" && $4=="0A") f=1} END{exit !f}' /proc/net/tcp /proc/net/tcp6 2>/dev/null
    return $?
  fi
  return 1
}

# ---------------- Docker 与跨架构支持 ----------------

pm_docker_ready() {
  pm_has docker && docker info >/dev/null 2>&1
}

# 跨发行版自动安装 Docker（包管理器优先 → 官方静态二进制 + 自写 systemd unit 兜底）
pm_ensure_docker() {
  pm_ensure_tools curl ca-certificates tar flock sha256sum >/dev/null 2>&1 || true
  if pm_docker_ready && docker compose version >/dev/null 2>&1; then return 0; fi

  pm_detect_os
  if ! pm_docker_ready; then
    pm_info "自动安装 Docker（系统: $PM_OS_PRETTY，包管理器: $PM_PM）"
    case "$PM_PM" in
      apt)
        pm_ensure_tools curl ca-certificates gnupg >/dev/null 2>&1 || true
        pm_pkg_update || true
        local d_repo_os=$PM_APT_DISTRO
        [ "$d_repo_os" = ubuntu ] || d_repo_os=debian
        local docker_ok='' base
        for base in $(pm_source_list 'https://mirrors.aliyun.com/docker-ce/linux' 'https://download.docker.com/linux') https://download.docker.com/linux; do
          install -d -m 0755 /etc/apt/keyrings
          if curl -fsSL --connect-timeout 10 "$base/$d_repo_os/gpg" | gpg --dearmor --yes -o /etc/apt/keyrings/docker.gpg 2>/dev/null; then
            chmod 0644 /etc/apt/keyrings/docker.gpg
            echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] $base/$d_repo_os $PM_APT_CODENAME stable" > /etc/apt/sources.list.d/docker.list
            if apt-get -o DPkg::Lock::Timeout=600 update -y >/dev/null 2>&1; then docker_ok=1; break; fi
          fi
        done
        if [ -n "$docker_ok" ]; then
          pm_pkg_install_retry docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin || docker_ok=''
        fi
        if [ -z "$docker_ok" ]; then
          rm -f /etc/apt/sources.list.d/docker.list
          pm_pkg_update || true
          pm_pkg_install_retry docker.io docker-compose-v2 || pm_pkg_install_retry docker.io docker-compose || true
        fi
        ;;
      dnf|yum)
        local yum_mgr=$PM_PM repo_ok=''
        if [ "$PM_IS_EULER_RPM" != 1 ]; then
          pm_pkg_install_retry curl ca-certificates gnupg2 >/dev/null 2>&1 || true
          if curl -fsSL --connect-timeout 10 https://download.docker.com/linux/centos/docker-ce.repo -o /etc/yum.repos.d/docker-ce.repo || \
             { [ "$(pm_region)" = cn ] && curl -fsSL --connect-timeout 10 https://mirrors.aliyun.com/docker-ce/linux/centos/docker-ce.repo -o /etc/yum.repos.d/docker-ce.repo; }; then
            # centos 系仓库 releasever 对 rocky/almalinux 可用；fedora 使用官方 fedora repo
            if [ "$PM_OS_ID" = fedora ]; then
              curl -fsSL --connect-timeout 10 https://download.docker.com/linux/fedora/docker-ce.repo -o /etc/yum.repos.d/docker-ce.repo || true
            fi
            if $yum_mgr -y makecache >/dev/null 2>&1; then repo_ok=1; fi
          fi
          if [ -n "$repo_ok" ]; then
            $yum_mgr -y install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin && repo_ok=installed || repo_ok=''
          fi
        fi
        if [ "$repo_ok" != installed ]; then
          rm -f /etc/yum.repos.d/docker-ce.repo
          $yum_mgr -y install docker docker-compose >/dev/null 2>&1 || \
          $yum_mgr -y install docker-engine docker-compose >/dev/null 2>&1 || \
          $yum_mgr -y install docker moby-engine >/dev/null 2>&1 || \
          $yum_mgr -y install moby-engine docker-compose-plugin >/dev/null 2>&1 || true
        fi
        ;;
      zypper)
        pm_pkg_install_retry docker docker-compose || pm_pkg_install_retry docker moby-engine || true
        ;;
      pacman)
        pm_pkg_install_retry docker docker-compose || true
        ;;
    esac
  fi

  # 静态二进制兜底（全 glibc 发行版通用，含 openEuler/Anolis/Arch/openSUSE 等包管理器安装失败场景）
  if ! pm_has docker || ! docker compose version >/dev/null 2>&1; then
    pm_info '使用 Docker 官方静态二进制兜底安装'
    local st_arch st_ver='26.1.4' st_base st_url compose_ver='v2.27.1' compose_dir
    case "$(pm_arch)" in
      amd64) st_arch='x86_64' ;;
      arm64) st_arch='aarch64' ;;
      arm) st_arch='armhf' ;;
      *) st_arch=$(uname -m) ;;
    esac
    local work
    work=$(mktemp -d /tmp/pm-docker-static.XXXXXX) || pm_die 'mktemp 失败'
    st_base="https://download.docker.com/linux/static/stable/$st_arch"
    if curl -fsSL --connect-timeout 15 --retry 2 --max-time 900 -o "$work/docker.tgz" "$st_base/docker-$st_ver.tgz"; then
      tar -xzf "$work/docker.tgz" -C "$work"
      cp -f "$work"/docker/* /usr/local/bin/ 2>/dev/null || true
      chmod 0755 /usr/local/bin/docker* /usr/local/bin/containerd* /usr/local/bin/runc /usr/local/bin/ctr 2>/dev/null || true
      compose_dir=/usr/local/lib/docker/cli-plugins
      install -d -m 0755 "$compose_dir"
      local c_arch c_base c_prefix c_ok=''
      c_arch=$(pm_vendor_arch)
      c_base="https://github.com/docker/compose/releases/download/$compose_ver/docker-compose-linux-$c_arch"
      for c_prefix in $(pm_source_list 'https://ghfast.top/' '') ''; do
        rm -f "$compose_dir/docker-compose"
        if curl -fsSL --connect-timeout 15 --retry 2 --max-time 600 -o "$compose_dir/docker-compose" "$c_prefix$c_base"; then
          if [ "$(pm_region)" = intl ] && curl -fsSL --connect-timeout 10 --max-time 60 -o "$work/compose.sha256" "$c_base.sha256" 2>/dev/null; then
            c_ok=$(awk '{print $1}' "$work/compose.sha256" | head -n 1)
            if [ -n "$c_ok" ] && [ "$c_ok" = "$(sha256sum "$compose_dir/docker-compose" | awk '{print $1}')" ]; then
              chmod 0755 "$compose_dir/docker-compose" && c_ok=1 && break
            fi
            rm -f "$compose_dir/docker-compose"
            continue
          fi
          chmod 0755 "$compose_dir/docker-compose" && c_ok=1 && break
        fi
      done
      [ "$c_ok" = 1 ] || rm -f "$compose_dir/docker-compose"
    fi
    if [ ! -f /etc/systemd/system/containerd.service ] && pm_has_systemd; then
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
    if [ ! -f /etc/systemd/system/docker.service ] && pm_has_systemd; then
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
StartLimitBurst=3
StartLimitInterval=60s
LimitNOFILE=infinity
LimitNPROC=infinity
LimitCORE=infinity
Delegate=yes
KillMode=process

[Install]
WantedBy=multi-user.target
UNITEOF
    fi
    if pm_has_systemd; then
      systemctl daemon-reload || true
      systemctl enable --now containerd.service docker.service >/dev/null 2>&1 || true
    fi
    rm -rf "$work"
  fi

  if pm_has_systemd; then
    systemctl enable docker >/dev/null 2>&1 || true
    systemctl start docker >/dev/null 2>&1 || systemctl restart docker >/dev/null 2>&1 || true
  fi
  local i
  for i in $(seq 1 30); do
    if pm_docker_ready; then break; fi
    sleep 2
  done
  pm_docker_ready || pm_die "Docker 守护进程未能启动（系统 $PM_OS_PRETTY），请检查 systemctl status docker"
  if ! docker compose version >/dev/null 2>&1; then
    pm_warn 'docker compose 插件不可用，尝试安装 docker-compose-plugin'
    pm_pkg_install_retry docker-compose-plugin || pm_pkg_install_retry docker-compose-plugin || true
  fi
  docker compose version >/dev/null 2>&1 || pm_die 'Docker 已运行但 docker compose 插件不可用'
}

# 非 amd64 主机运行 amd64 二进制/镜像：配置 qemu-user-static + binfmt_misc（F 标志）
pm_ensure_binfmt_amd64() {
  [ "$(pm_arch)" = amd64 ] && return 0
  pm_require_os
  local qemu_bin=''
  if pm_has qemu-x86_64-static; then qemu_bin=$(command -v qemu-x86_64-static)
  else
    pm_ensure_tools curl tar >/dev/null 2>&1 || true
    case "$PM_PM" in
      apt) pm_pkg_install_retry qemu-user-static binfmt-support >/dev/null 2>&1 || true ;;
      dnf) pm_pkg_install_retry qemu-user-static >/dev/null 2>&1 || true ;;
      yum) pm_pkg_install_retry qemu-user-static >/dev/null 2>&1 || true ;;
      zypper) pm_pkg_install_retry qemu-linux-user >/dev/null 2>&1 || true ;;
      pacman) pm_pkg_install_retry qemu-user-static >/dev/null 2>&1 || true ;;
    esac
    pm_has qemu-x86_64-static && qemu_bin=$(command -v qemu-x86_64-static)
  fi
  if [ -z "$qemu_bin" ] || [ ! -x "$qemu_bin" ]; then
    # 从官方 Alpine/Debian 静态 qemu 包兜底下载过于复杂；明确报错引导
    pm_warn '未找到 qemu-x86_64-static（binfmt 注册可能失败）'
    return 0
  fi
  if [ ! -d /proc/sys/fs/binfmt_misc ]; then mkdir -p /proc/sys/fs/binfmt_misc; fi
  if [ ! -e /proc/sys/fs/binfmt_misc/register ]; then
    mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc 2>/dev/null || true
  fi
  if [ -e /proc/sys/fs/binfmt_misc/qemu-x86_64 ]; then
    printf -- '-1\n' > /proc/sys/fs/binfmt_misc/qemu-x86_64 2>/dev/null || true
  fi
  # 写入标准 x86_64 magic/mask，使用 F（fix binary）持久打开解释器
  local entry=':qemu-x86_64:M::\x7fELF\x02\x01\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x02\x00\x3e\x00:\xff\xff\xff\xff\xff\xff\xff\x00\xff\xff\xff\xff\xff\xff\xff\xfe\xff\xff\xff:'"$qemu_bin"':CF'
  printf '%s\n' "$entry" > /proc/sys/fs/binfmt_misc/register 2>/dev/null || \
    pm_warn '注册 qemu-x86_64 binfmt 失败（容器/二进制跨架构运行可能不可用）'
  return 0
}

# 确保存在 JDK 17+（供需要 Java 的服务脚本使用）；优先系统 java >=17，否则安装 Temurin 21 JDK 到 /opt/jdk-auto/jdk-21（不污染 /opt/java/jdk-* 列表）。
# 结果路径输出到全局变量 PM_JAVA_BIN（不修改系统默认 java 软链）。
pm_ensure_java17() {
  PM_JAVA_BIN=''
  if pm_has java; then
    local vstr vmajor
    vstr=$(java -version 2>&1 | head -1 | sed -n 's/.*version "\([^"]*\)".*/\1/p' || true)
    vmajor=${vstr%%.*}
    if [ "$vmajor" = 1 ]; then vmajor=$(printf '%s' "$vstr" | cut -d. -f2); fi
    if [[ "$vmajor" =~ ^[0-9]+$ ]] && [ "$vmajor" -ge 17 ]; then
      PM_JAVA_BIN=$(command -v java)
      return 0
    fi
  fi
  local managed=/opt/jdk-auto/jdk-21
  if [ -x "$managed/bin/java" ] && "$managed/bin/java" -version >/dev/null 2>&1; then
    PM_JAVA_BIN="$managed/bin/java"
    return 0
  fi
  pm_info '未检测到 Java 17+，自动安装 Temurin 21 JDK（独立目录 /opt/jdk-auto/jdk-21，不改系统默认 java）'
  pm_ensure_tools curl python3 tar gzip sha256sum flock || return 1
  local vendor api_json parsed name sum link
  case "$(pm_arch)" in
    amd64) vendor=x64 ;;
    arm64) vendor=aarch64 ;;
    *) pm_warn "自动安装 JDK 暂不支持架构 $(pm_arch)，请手动安装 Java 17+"; return 1 ;;
  esac
  local work
  work=$(mktemp -d /tmp/pm-jdk.XXXXXX) || return 1
  # latest/21/ga 资产接口已 404，使用 feature_releases/21/ga（取 release_name 最新一条）
  api_json=$(curl -fsSL --connect-timeout 15 --max-time 60 \
    "https://api.adoptium.net/v3/assets/feature_releases/21/ga?architecture=$vendor&image_type=jdk&os=linux&page_size=10" || true)
  if [ -n "$api_json" ]; then
    parsed=$(printf '%s' "$api_json" | python3 -c '
import json, re, sys
def key(s):
    return [int(x) for x in re.findall(r"\d+", s)][:8]
try:
    d = json.load(sys.stdin)
    best = None
    for item in d:
        for b in item.get("binaries", []):
            if b.get("architecture") not in (None, "'"$vendor"'") or b.get("os", "linux") != "linux":
                continue
            if b.get("heap_size", "normal") != "normal":
                continue
            p = b.get("package", {})
            if p.get("name", "").endswith(".tar.gz") and p.get("checksum"):
                cand = (key(item.get("release_name", "")), p["name"], p["checksum"], p.get("link", ""))
                if best is None or cand[0] > best[0]:
                    best = cand
    if best:
        print(best[1], best[2], best[3])
except Exception:
    sys.exit(1)
' 2>/dev/null || true)
    read -r name sum link <<< "$parsed"
  fi
  if [ -z "${name:-}" ] || [ -z "${sum:-}" ]; then
    pm_warn '无法获取 Temurin 21 JDK 版本清单与校验值'
    rm -rf "$work"
    return 1
  fi
  local ok='' urls='' url
  if [ "$(pm_region)" = cn ]; then
    urls="https://mirrors.tuna.tsinghua.edu.cn/Adoptium/21/jdk/$vendor/linux/$name"
  fi
  # 官方源（海外首选/唯一；国内镜像失败后的兜底）使用 Adoptium 官方 GitHub Release 直链
  urls="${urls:+$urls }$link"
  for url in $urls; do
    [ -n "$url" ] || continue
    pm_info "下载 JDK: $url"
    if pm_download "$url" "$work/jdk.tar.gz" && pm_sha256_ok "$work/jdk.tar.gz" "$sum"; then
      ok=1; break
    fi
  done
  if [ -z "$ok" ]; then
    rm -rf "$work"
    pm_warn 'Temurin JDK 下载或 SHA256 校验失败'
    return 1
  fi
  mkdir -p -- /opt/jdk-auto
  rm -rf "${managed:?}.tmp"
  mkdir -p -- "$managed.tmp"
  if ! tar -xzf "$work/jdk.tar.gz" -C "$managed.tmp" --strip-components=1; then
    rm -rf "$work" "$managed.tmp"
    return 1
  fi
  rm -rf "${managed:?}"
  mv "$managed.tmp" "$managed"
  rm -rf "$work"
  [ -x "$managed/bin/java" ] && "$managed/bin/java" -version >/dev/null 2>&1 || return 1
  PM_JAVA_BIN="$managed/bin/java"
  return 0
}
# END COMMON LIB

GLCE_VERSION='19.6.3-ce.0'
GLCE_KEY_URL='https://packages.gitlab.com/gpg.key'
GLCE_KEY_FPR='F6403F6544A38863DAA0B6E03F01618A51312F3F'
GLCE_KEYRING='/usr/share/keyrings/hanyuxin-gitlab-ce.asc'
GLCE_LIST='/etc/apt/sources.list.d/hanyuxin-gitlab-ce.list'
GLCE_YUM_REPO='/etc/yum.repos.d/gitlab_gitlab-ce.repo'
GLCE_RB='/etc/gitlab/gitlab.rb'
GLCE_PASSFILE='/etc/gitlab/initial_root_password'
GLCE_MARK='/var/lib/hanyuxin-gitlab-ce.installed'
GLCE_CONTAINER_DIR='/srv/gitlab'
GLCE_CONTAINER_UNIT='gitlab-ce-container.service'
GLCE_NATIVE_UNIT='gitlab-runsvdir.service'
GLCE_IMAGE='gitlab/gitlab-ce:latest'
WORK=''

glce_validate_external_url() {
  EXTERNAL_URL=${PANEL_PARAM_EXTERNAL_URL:-}
  if [[ -z $EXTERNAL_URL ]]; then
    local ip=''
    if command -v hostname >/dev/null 2>&1; then
      ip=$(hostname -I 2>/dev/null | awk '{print $1}' || true)
    fi
    [[ -n $ip ]] || ip='127.0.0.1'
    EXTERNAL_URL="http://$ip"
    pm_info "external_url 未填写，默认使用: $EXTERNAL_URL"
  fi
  [[ $EXTERNAL_URL =~ ^https?://([A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?|\[[0-9A-Fa-f:]+\])(:[0-9]{1,5})?(/[A-Za-z0-9._~/-]*)?$ ]] \
    || pm_die "参数 external_url 无效（须以 http:// 或 https:// 开头，形如 http://gitlab.example.com 或 http://1.2.3.4:8080，不含空格引号；当前: $EXTERNAL_URL）"

  local url_port
  url_port=$(glce_url_port_from "$EXTERNAL_URL")
  [[ $url_port =~ ^[0-9]+$ && $url_port -ge 1 && $url_port -le 65535 ]] || pm_die 'external_url 端口号超出范围（1-65535）'
  GLCE_WEB_PORT=$url_port
}

# 从 URL 解析端口（http 默认 80，https 默认 443）
glce_url_port_from() {
  local u=$1 rest scheme
  scheme=${u%%://*}
  rest=${u#*://}
  if [[ $rest == \[* ]]; then
    rest=${rest#*\]}
    if [[ $rest == :* ]]; then rest=${rest%%/*}; printf '%s' "${rest#:}"; return; fi
  elif [[ $rest == *:* ]]; then
    local hp=${rest%%/*}
    printf '%s' "${hp##*:}"
    return
  fi
  if [[ $scheme == https ]]; then printf '443'; else printf '80'; fi
}

glce_url_host() {
  local rest=${EXTERNAL_URL#*://}
  rest=${rest%%/*}
  printf '%s' "$rest"
}

glce_check_resources() {
  local mem disk
  mem=$(awk '/^MemTotal:/ {printf "%d", $2/1024}' /proc/meminfo 2>/dev/null || echo 0)
  if (( mem < 3800 )); then
    pm_warn "当前内存 ${mem}MB，GitLab CE 官方建议 ≥4GB；内存偏小可能很慢或被 OOM（建议加 swap）"
  fi
  disk=$(df -Pm / 2>/dev/null | awk 'NR==2 {print $4}' || echo 0)
  if (( disk > 0 && disk < 4096 )); then
    pm_die "根分区剩余空间仅 ${disk}MB，GitLab CE 至少需要约 4GB，请清理磁盘或扩容后再安装"
  fi
  if (( disk > 0 && disk < 10240 )); then
    pm_warn "根分区剩余 ${disk}MB，建议可用空间 ≥10GB"
  fi
}

glce_check_port_free() {
  if pm_port_in_use "$GLCE_WEB_PORT"; then
    pm_die "端口 $GLCE_WEB_PORT 已被其他进程监听。请先停用占用进程（如已有 nginx/apache），或换一个 external_url 端口"
  fi
}

glce_native_installed() {
  if pm_require_os && [[ $PM_PM == apt ]]; then
    pm_pkg_installed gitlab-ce && return 0
  fi
  if command -v rpm >/dev/null 2>&1; then
    rpm -q gitlab-ce >/dev/null 2>&1 && return 0
  fi
  return 1
}

# ---- 官方源签名密钥与指纹校验 ----

glce_verify_key() {
  python3 - "$1" "$GLCE_KEY_FPR" <<'PY'
import base64, hashlib, sys
path, expected = sys.argv[1], sys.argv[2].upper()
lines = open(path, 'r', encoding='ascii', errors='replace').read().split('\n')
body = [l for l in lines if l and not l.startswith('-----') and not l.startswith('=') and ':' not in l]
try:
    data = base64.b64decode(''.join(body))
except Exception:
    raise SystemExit('密钥文件不是有效的 OpenPGP 公钥')
i = 0
while i < len(data):
    hdr = data[i]
    if hdr & 0x80 != 0x80:
        raise SystemExit('密钥文件不是有效的 OpenPGP 公钥')
    if hdr & 0x40:
        tag, lt = (hdr >> 2) & 0x3f, data[i + 1]
        if lt < 192:
            ln, i = lt, i + 2
        elif lt < 224:
            ln, i = ((lt - 192) << 8) + data[i + 2] + 192, i + 3
        elif lt == 255:
            ln, i = int.from_bytes(data[i + 2:i + 6], 'big'), i + 6
        else:
            raise SystemExit('不支持的密钥包格式')
    else:
        tag, lt = (hdr >> 2) & 0x0f, hdr & 3
        if lt == 0:
            ln, i = data[i + 1], i + 2
        elif lt == 1:
            ln, i = int.from_bytes(data[i + 1:i + 3], 'big'), i + 3
        elif lt == 2:
            ln, i = int.from_bytes(data[i + 1:i + 5], 'big'), i + 5
        else:
            raise SystemExit('不支持的密钥包格式')
    pkt = data[i:i + ln]
    if tag in (6, 14):
        fpr = hashlib.sha1(b'\x99' + len(pkt).to_bytes(2, 'big') + pkt).hexdigest().upper()
        if fpr == expected:
            print('==> 签名密钥指纹匹配:', expected)
            raise SystemExit(0)
    i += ln
raise SystemExit('GitLab 仓库签名密钥指纹不匹配（期望 %s）' % expected)
PY
}

glce_write_keyring() {
  local tmp="$WORK/gitlab.gpg.key"
  pm_ensure_tools curl ca-certificates python3 || return 1
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 --connect-timeout 10 --max-time 60 \
    --max-filesize 65536 -o "$tmp" "$GLCE_KEY_URL" || { pm_warn '无法获取 GitLab 官方仓库签名密钥'; return 1; }
  glce_verify_key "$tmp" || return 1
  install -d -m 0755 /usr/share/keyrings || return 1
  install -m 0644 -- "$tmp" "$GLCE_KEYRING" || return 1
}

# ---- 策略 A：apt 原生包 ----

glce_apt_supported() {
  [[ $PM_PM == apt ]] || return 1
  case $PM_APT_DISTRO in ubuntu|debian) ;; *) return 1 ;; esac
  case $PM_APT_CODENAME in focal|jammy|noble|bullseye|bookworm|trixie) return 0 ;; esac
  return 1
}

glce_try_apt() (
  set -euo pipefail
  local distro=$PM_APT_DISTRO suite=$PM_APT_CODENAME
  local bases=''
  # 海外严格只走官方 packages.gitlab.com；国内 TUNA 镜像优先并回退官方
  if [[ $(pm_region) == cn ]]; then
    bases='https://mirrors.tuna.tsinghua.edu.cn/gitlab-ce'
  fi
  bases="$bases https://packages.gitlab.com/gitlab/gitlab-ce"
  bases=${bases# }

  glce_write_keyring || return 1
  pm_ensure_tools python3 curl || return 1

  local base ok='' log="$WORK/apt-update.log"
  for base in $bases; do
    printf 'deb [signed-by=%s] %s/%s %s main\n' "$GLCE_KEYRING" "$base" "$distro" "$suite" > "$GLCE_LIST"
    chmod 0644 "$GLCE_LIST"
    pm_info "刷新 apt 索引（源: $base/$distro）"
    : > "$log"
    DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 update -o Acquire::Retries=2 >"$log" 2>&1 || true
    if ! grep -Eiq "(NO_PUBKEY|is not signed|signatures? (couldn)'?t be verified|GPG error)" "$log"; then
      ok=1
      break
    fi
    pm_warn "源 $base 签名校验失败，尝试下一来源"
  done
  if [[ -z $ok ]]; then
    rm -f -- "$GLCE_LIST"
    tail -n 15 "$log" 2>/dev/null | grep -viE 'passw|password' >&2 || true
    pm_warn 'GitLab apt 源索引/签名校验未通过'
    return 1
  fi

  local pkg='gitlab-ce' ver
  ver=$(apt-cache madison gitlab-ce 2>/dev/null | grep -F "$GLCE_VERSION" | head -n 1 | awk -F'|' '{gsub(/ /,"",$2); print $2}' || true)
  [[ -n $ver ]] && pkg="gitlab-ce=$ver"
  pm_info "安装 $pkg（EXTERNAL_URL=$EXTERNAL_URL，约需 5-15 分钟）"
  if ! EXTERNAL_URL="$EXTERNAL_URL" DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=600 install -y \
      -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold "$pkg" >"$WORK/apt-install.log" 2>&1; then
    tail -n 30 "$WORK/apt-install.log" 2>/dev/null | grep -viE 'passw|password' >&2 || true
    if glce_native_installed; then
      pm_die 'apt 返回失败但 gitlab-ce 已处于已安装状态，请先修复 dpkg（dpkg --configure -a）后重试'
    fi
    return 1
  fi
  glce_native_installed || { pm_warn 'apt 返回成功但未检测到 gitlab-ce'; return 1; }
)

# ---- 策略 B：RPM 原生包 ----

glce_rpm_supported() {
  case $PM_PM in dnf|yum) ;; *) return 1 ;; esac
  [[ ${PM_IS_EULER_RPM:-0} != 1 ]] || return 1
  case $PM_OS_ID in
    rhel|centos|centos_stream|rocky|almalinux|alma|ol|oracle|virtuozzo|scientific) ;;
    *) return 1 ;;
  esac
  case $PM_EL_VER in 8|9|10) ;; *) return 1 ;; esac
  case $(pm_arch) in amd64|arm64) ;; *) return 1 ;; esac
  return 0
}

glce_try_rpm() (
  set -euo pipefail
  pm_ensure_tools curl ca-certificates || return 1
  local base="https://packages.gitlab.com/gitlab/gitlab-ce/yum/el/$PM_EL_VER/"
  cat > "$GLCE_YUM_REPO" <<EOF
[gitlab_gitlab-ce]
name=gitlab_gitlab-ce
baseurl=$base
enabled=1
gpgcheck=1
repo_gpgcheck=0
gpgkey=$GLCE_KEY_URL
EOF
  chmod 0644 "$GLCE_YUM_REPO"

  local mgr=$PM_PM pkg="gitlab-ce-$GLCE_VERSION"
  if ! "$mgr" -y makecache --refresh >"$WORK/yum-makecache.log" 2>&1; then
    "$mgr" -y makecache >/dev/null 2>&1 || true
  fi
  if ! "$mgr" -q list --showduplicates gitlab-ce 2>/dev/null | grep -F "$GLCE_VERSION" >/dev/null; then
    pkg='gitlab-ce'
  fi
  pm_info "通过 $mgr 安装 $pkg（仓库: $base）"
  if ! EXTERNAL_URL="$EXTERNAL_URL" "$mgr" -y install "$pkg" >"$WORK/rpm-install.log" 2>&1; then
    tail -n 30 "$WORK/rpm-install.log" 2>/dev/null | grep -viE 'passw|password' >&2 || true
    if glce_native_installed; then
      pm_die '原生 RPM 安装报错但 gitlab-ce 已安装，请检查 rpm 状态后重试'
    fi
    return 1
  fi
  glce_native_installed || { pm_warn 'RPM 安装返回成功但未检测到 gitlab-ce'; return 1; }
)

# ---- 原生安装后的配置与服务 ----

glce_set_external_url() {
  local rb=$1 changed
  changed=$(python3 - "$rb" "$EXTERNAL_URL" <<'PY'
import os, re, sys
path, url = sys.argv[1:]
line = 'external_url "%s"' % url
pattern = re.compile(r'(?m)^[ \t]*external_url[ \t]+(.*)$')
if not os.path.exists(path):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, 'w') as f:
        f.write('# Managed by CluPanel gitlab-ce script\n' + line + '\n')
    os.chmod(path, 0o600)
    print('1')
    raise SystemExit(0)
with open(path) as f:
    text = f.read()
m = pattern.search(text)
if m and m.group(1).strip().strip('"').strip("'") == url:
    print('0')
    raise SystemExit(0)
new = pattern.sub(line, text, count=1) if m else (
    (text if text.endswith('\n') or not text else text + '\n') + line + '\n')
if new != text:
    with open(path, 'w') as f:
        f.write(new)
print('1')
PY
  ) || return 1
  if [[ $changed == 1 ]]; then
    return 0
  fi
  return 1
}

glce_read_password() {
  local pf=$1
  [[ -r $pf ]] || return 0
  sed -n 's/^Password:[[:space:]]*//p' "$pf" 2>/dev/null | head -n 1 || true
}

glce_finish_native() {
  pm_info 'GitLab CE 原生包已安装，配置 external_url 并检查服务'
  local rb_changed=0
  if glce_set_external_url "$GLCE_RB"; then rb_changed=1; fi

  gitlab-ctl start >/dev/null 2>&1 || true
  if [[ $rb_changed == 1 ]]; then
    pm_info '执行 gitlab-ctl reconfigure（约 3-8 分钟）'
    gitlab-ctl reconfigure || pm_die 'gitlab-ctl reconfigure 失败，请查看 /var/log/gitlab'
  fi
  if pm_has_systemd; then systemctl enable gitlab-runsvdir.service >/dev/null 2>&1 || true; fi
  gitlab-ctl status >/dev/null 2>&1 || gitlab-ctl start >/dev/null 2>&1 || true

  pm_open_ports "$GLCE_WEB_PORT"
  if [[ $GLCE_WEB_PORT != 443 ]] && [[ $EXTERNAL_URL == https://* ]]; then
    pm_open_ports 443 || true
  fi
  pm_selinux_port http_port_t "$GLCE_WEB_PORT" || true

  local pass='' i
  for i in $(seq 1 12); do
    pass=$(glce_read_password "$GLCE_PASSFILE")
    [[ -n $pass ]] && break
    sleep 5
  done
  pm_emit_info "$EXTERNAL_URL" 'root' "$pass" "$GLCE_WEB_PORT" "$GLCE_NATIVE_UNIT" '/var/opt/gitlab'
  printf 'mode=native\nversion=%s\nexternal_url=%s\n' "$GLCE_VERSION" "$EXTERNAL_URL" > "$GLCE_MARK"
  [[ -n $pass ]] || pm_warn "暂未读到初始密码文件 $GLCE_PASSFILE（可能已登录清理），可用 gitlab-rake 重置 root 密码"
  pm_info "完成: GitLab CE 已就绪，访问 $EXTERNAL_URL（初始账号 root）"
}

# ---- 策略 C：Docker 官方镜像 + systemd 托管 ----

glce_try_docker() {
  pm_require_os
  case $(pm_arch) in
    amd64|arm64) ;;
    *) pm_die "Docker 模式暂不支持当前架构 $(uname -m)（官方镜像仅支持 amd64/arm64）" ;;
  esac

  pm_info "使用 Docker 官方镜像兜底部署 GitLab CE（$GLCE_IMAGE）"
  pm_ensure_docker
  local docker_bin
  docker_bin=$(command -v docker) || pm_die '未找到 docker 可执行文件'

  if ! docker container inspect gitlab-ce >/dev/null 2>&1 && pm_port_in_use "$GLCE_WEB_PORT"; then
    pm_die "宿主机端口 $GLCE_WEB_PORT 已被占用，无法映射 GitLab 容器端口"
  fi

  pm_open_ports "$GLCE_WEB_PORT"
  pm_selinux_port http_port_t "$GLCE_WEB_PORT" || true

  local selinux_z=''
  if pm_selinux_enforcing; then selinux_z=':Z'; fi
  local omni_cfg
  omni_cfg="external_url '$EXTERNAL_URL'; nginx['listen_port'] = 80; nginx['listen_https'] = false"

  pm_info '拉取 GitLab 官方 Docker 镜像'
  docker pull "$GLCE_IMAGE" || pm_die '拉取 gitlab/gitlab-ce 镜像失败（请检查 Docker Hub 网络连通性）'

  mkdir -p "$GLCE_CONTAINER_DIR/config" "$GLCE_CONTAINER_DIR/logs" "$GLCE_CONTAINER_DIR/data"

  local unit_new unit_file="/etc/systemd/system/$GLCE_CONTAINER_UNIT"
  unit_new=$(cat <<EOF
[Unit]
Description=GitLab CE (Docker official image)
After=network-online.target docker.service
Wants=network-online.target
Requires=docker.service

[Service]
Type=simple
Restart=always
RestartSec=10
TimeoutStartSec=600
TimeoutStopSec=120
ExecStartPre=-$docker_bin rm -f gitlab-ce
ExecStart=$docker_bin run --name gitlab-ce --shm-size=256m -p $GLCE_WEB_PORT:80 -e "GITLAB_OMNIBUS_CONFIG=$omni_cfg" -v $GLCE_CONTAINER_DIR/config:/etc/gitlab$selinux_z -v $GLCE_CONTAINER_DIR/logs:/var/log/gitlab$selinux_z -v $GLCE_CONTAINER_DIR/data:/var/opt/gitlab$selinux_z $GLCE_IMAGE
ExecStop=-$docker_bin stop gitlab-ce
ExecStopPost=-$docker_bin rm -f gitlab-ce

[Install]
WantedBy=multi-user.target
EOF
)

  local need_restart=0
  if ! pm_has_systemd; then
    pm_die 'Docker 托管模式需要 systemd 运行环境（未检测到 /run/systemd/system）'
  fi
  if [[ ! -f $unit_file ]] || [[ $(cat "$unit_file") != "$unit_new" ]]; then
    need_restart=1
  fi
  printf '%s\n' "$unit_new" | pm_write_unit "$GLCE_CONTAINER_UNIT"

  pm_enable_now "$GLCE_CONTAINER_UNIT"
  if [[ $need_restart == 1 ]] || ! pm_unit_active "$GLCE_CONTAINER_UNIT"; then
    pm_restart_unit "$GLCE_CONTAINER_UNIT" || pm_die "启动 $GLCE_CONTAINER_UNIT 失败"
  fi

  local passfile="$GLCE_CONTAINER_DIR/config/initial_root_password"
  local pass='' http_ok='' i
  pm_info '等待 GitLab 容器初始化与 HTTP 就绪（首次启动可能需要 3-10 分钟）'
  for i in $(seq 1 40); do
    if curl --noproxy '*' -k -fsS --max-time 8 -o /dev/null "http://127.0.0.1:$GLCE_WEB_PORT/users/sign_in" 2>/dev/null \
       || curl --noproxy '*' -k -fsS --max-time 8 -o /dev/null "http://127.0.0.1:$GLCE_WEB_PORT/" 2>/dev/null; then
      http_ok=1
    fi
    pass=$(glce_read_password "$passfile")
    if [[ -n $http_ok && -n $pass ]]; then break; fi
    if [[ -z $(docker ps -q --filter name=^gitlab-ce$ 2>/dev/null || true) ]]; then
      pm_die "GitLab 容器已退出，请用 journalctl -u $GLCE_CONTAINER_UNIT 查看日志"
    fi
    sleep 10
  done

  [[ -n $http_ok ]] || pm_warn '本机 HTTP 探测暂未通过（GitLab 可能仍在后台编译配置，稍后浏览器访问确认）'
  pm_emit_info "$EXTERNAL_URL" 'root' "$pass" "$GLCE_WEB_PORT" "$GLCE_CONTAINER_UNIT" "$GLCE_CONTAINER_DIR"
  printf 'mode=docker\nversion=%s\nexternal_url=%s\n' "$GLCE_VERSION" "$EXTERNAL_URL" > "$GLCE_MARK"
  [[ -n $pass ]] || pm_warn "尚未读到初始密码文件，稍后用 root 查看 $passfile（初始密码 24 小时后自动清理）"
  pm_info "完成: GitLab CE 容器已交由 $GLCE_CONTAINER_UNIT 托管，访问 $EXTERNAL_URL（初始账号 root）"
  pm_warn '为避免占用宿主机 22 端口，GitLab 容器未映射 SSH 端口（HTTPS 克隆/推送不受影响）'
}

main() {
  glce_validate_external_url
  [ "$(id -u)" = 0 ] || pm_die '需要 root 权限执行'
  pm_require_os

  pm_ensure_tools ss curl ca-certificates python3 flock
  mkdir -p /run/lock 2>/dev/null || true
  exec 9>/run/lock/hanyuxin-gitlab-ce.lock
  flock -n 9 || pm_die '其他 GitLab CE 安装任务正在执行'
  WORK=$(mktemp -d /tmp/hanyuxin-gitlab-ce.XXXXXX) || pm_die '创建临时目录失败'
  trap 'rm -rf -- "$WORK"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM

  pm_info "实例: ${PANEL_APP_NAME:-gitlab-ce} | 系统: $PM_OS_PRETTY ($PM_PM) | external_url=$EXTERNAL_URL"

  if glce_native_installed; then
    pm_info '检测到已安装原生 gitlab-ce，走原生配置流程（不重复安装）'
    glce_finish_native
    return 0
  fi

  glce_check_resources
  glce_check_port_free

  if glce_apt_supported; then
    if glce_try_apt; then
      glce_finish_native
      return 0
    fi
    pm_warn 'apt 原生安装失败，切换 Docker 官方镜像兜底方案'
  elif glce_rpm_supported; then
    if glce_try_rpm; then
      glce_finish_native
      return 0
    fi
    pm_warn 'RPM 原生安装失败，切换 Docker 官方镜像兜底方案'
  else
    pm_info "当前发行版（$PM_OS_ID ${PM_OS_VER} / 代号 ${PM_APT_CODENAME:-无}）不在 GitLab 官方原生包矩阵内，使用 Docker 方案"
  fi

  glce_try_docker
}

main "$@"
