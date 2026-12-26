#!/usr/bin/env bash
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
# Forgejo：自托管 Git 服务（Go 静态单二进制 + SQLite，跨发行版 systemd 托管）。
# 直连官方 code.forgejo.org（海外官方源，无第三方镜像）+ 固定 SHA256 强校验。
# 预生成四把密钥，CLI 初始化/同步管理员，密码只写 PANEL_INFO_FILE 绝不打印。
FORGEJO_VERSION='17.0.3'
FORGEJO_SHA256_AMD64='f9188d197d6ec5100165100a12ba71612e86f3dba772ad99eebc897c439fe79a'
FORGEJO_SHA256_ARM64='bafae06cda63d7aa08709bb2578f137f732f8f425f578538160639e915b996e7'
FORGEJO_DL_BASE="https://code.forgejo.org/forgejo/forgejo/releases/download/v$FORGEJO_VERSION"
ROOT=/opt/forgejo
FORGEJO_CONF_DIR=/etc/forgejo
FORGEJO_CONF=/etc/forgejo/app.ini
FORGEJO_HOME=/var/lib/forgejo
FORGEJO_USER=git
FORGEJO_GROUP=git
MARK=/var/lib/hanyuxin-forgejo.installed
UNIT_NAME='forgejo.service'
UNIT=/etc/systemd/system/forgejo.service

forgejo_ini_set() {
  local file=$1 section=$2 key=$3 value=$4 tmp
  tmp="${file}.pm-tmp.$$"
  awk -v sec="$section" -v k="$key" -v val="$value" '
    BEGIN { head = "[" sec "]"; insec = 0; found_sec = 0; done = 0 }
    {
      line = $0
      gsub(/^[ \t]+|[ \t\r]+$/, "", line)
      if (line ~ /^\[.*\]$/) {
        if (insec && !done) { print k " = " val; done = 1 }
        insec = (line == head)
        if (insec) found_sec = 1
      }
      if (insec && line !~ /^\[/ && line !~ /^[;#]/ && index(line, "=") > 0) {
        kname = substr(line, 1, index(line, "=") - 1)
        gsub(/[ \t]+$/, "", kname)
        if (kname == k) { print k " = " val; done = 1; next }
      }
      print $0
    }
    END {
      if (!done) {
        if (!found_sec) { print ""; print head }
        print k " = " val
      }
    }
  ' "$file" > "$tmp" || { rm -f -- "$tmp"; return 1; }
  cat "$tmp" > "$file"
  rm -f -- "$tmp"
}

forgejo_conf_value() {
  local section=$1 key=$2
  [ -f "$FORGEJO_CONF" ] || return 0
  awk -v sec="[$section]" -v k="$key" '
    /^[[:space:]]*\[/ { line = $0; gsub(/^[[:space:]]+|[[:space:]]+$/, "", line); insec = (line == sec); next }
    insec && $0 !~ /^[[:space:]]*[;#]/ {
      line = $0
      sub(/[[:space:]]*=.*/, "", line)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", line)
      if (line == k) {
        sub(/^[^=]*=[[:space:]]*/, ""); sub(/[[:space:]]+$/, ""); print; exit
      }
    }
  ' "$FORGEJO_CONF" 2>/dev/null || true
}

forgejo_secrets_sha() {
  local s1 s2 s3 s4
  s1=$(forgejo_conf_value security SECRET_KEY)
  s2=$(forgejo_conf_value security INTERNAL_TOKEN)
  s3=$(forgejo_conf_value oauth2 JWT_SECRET)
  s4=$(forgejo_conf_value server LFS_JWT_SECRET)
  [ -n "$s1" ] && [ -n "$s2" ] && [ -n "$s3" ] && [ -n "$s4" ] || return 1
  printf '%s\n%s\n%s\n%s\n' "$s1" "$s2" "$s3" "$s4" | sha256sum | awk '{print $1}'
}

forgejo_arch() {
  case "$(pm_arch)" in
    amd64) printf 'amd64' ;;
    arm64) printf 'arm64' ;;
    *) pm_die "不支持的 CPU 架构（仅支持 amd64/arm64，当前 $(uname -m)）" ;;
  esac
}

forgejo_init() {
  [[ ! -L $ROOT && ! -L $FORGEJO_HOME && ! -L $FORGEJO_CONF_DIR ]] || pm_die '安装目录与配置目录不得为软链接'
  mkdir -p /run/lock
  exec 9>/run/lock/hanyuxin-forgejo.lock
  flock -n 9 || pm_die '其他 Forgejo 安装任务正在执行'
  WORK=$(mktemp -d /tmp/hanyuxin-forgejo.XXXXXX)
  trap 'rm -rf -- "$WORK"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
}

forgejo_detect_ip() {
  local ip=''
  if command -v ip >/dev/null 2>&1; then
    ip=$(ip -o -4 addr show scope global 2>/dev/null | awk '{split($4,a,"/"); if (a[1] !~ /^127\./ && !f) {print a[1]; f=1}}' | head -n 1 || true)
  fi
  if [ -z "$ip" ] && command -v hostname >/dev/null 2>&1; then
    ip=$(hostname -I 2>/dev/null | tr ' ' '\n' | awk '/^[0-9.]+$/ && $0 !~ /^127\./ && !f {print; f=1}' || true)
  fi
  printf '%s' "${ip:-localhost}"
}

forgejo_port_own() {
  local p=$1 cur_web=$2 cur_ssh=$3
  systemctl is-active --quiet "$UNIT_NAME" 2>/dev/null || return 1
  [ "$p" = "$cur_web" ] || [ "$p" = "$cur_ssh" ]
}

forgejo_check_ports() {
  local ports=("$@") p
  [ "${#ports[@]}" -gt 0 ] && [ -n "${ports[0]}" ] || ports=("$WEB_PORT" "$SSH_PORT")
  for p in "${ports[@]}"; do
    [ -n "$p" ] || continue
    if pm_port_in_use "$p"; then
      pm_die "端口 $p 已被其他进程监听，请改端口或先停用占用进程"
    fi
  done
}

forgejo_user() {
  pm_ensure_tools useradd groupadd >/dev/null 2>&1 || true
  local shell_path=/bin/false
  if [ -x /usr/sbin/nologin ]; then shell_path=/usr/sbin/nologin; elif [ -x /sbin/nologin ]; then shell_path=/sbin/nologin; fi
  getent group "$FORGEJO_GROUP" >/dev/null 2>&1 || groupadd --system "$FORGEJO_GROUP" 2>/dev/null || true
  if ! id "$FORGEJO_USER" >/dev/null 2>&1; then
    useradd --system --gid "$FORGEJO_GROUP" --shell "$shell_path" --home-dir "$FORGEJO_HOME" --no-create-home "$FORGEJO_USER" 2>/dev/null \
      || useradd -r -g "$FORGEJO_GROUP" -d "$FORGEJO_HOME" -s "$shell_path" "$FORGEJO_USER" \
      || pm_die "创建系统用户 $FORGEJO_USER 失败"
  fi
  FORGEJO_GROUP=$(id -gn "$FORGEJO_USER" 2>/dev/null || printf '%s' "$FORGEJO_USER")
  install -d -m 0750 -o "$FORGEJO_USER" -g "$FORGEJO_GROUP" "$FORGEJO_HOME"
  chown "$FORGEJO_USER:$FORGEJO_GROUP" "$FORGEJO_HOME"
  echo "==> 运行用户 $FORGEJO_USER:$FORGEJO_GROUP 就绪"
}

forgejo_download() {
  local sha out="$WORK/forgejo" url="$FORGEJO_DL_BASE/forgejo-$FORGEJO_VERSION-linux-$ARCH"
  case "$ARCH" in
    amd64) sha=$FORGEJO_SHA256_AMD64 ;;
    arm64) sha=$FORGEJO_SHA256_ARM64 ;;
  esac
  echo "==> 直连 Forgejo 官方源下载: $url"
  pm_download "$url" "$out" || pm_die '官方下载失败（code.forgejo.org 不可达），请检查网络后重试'
  [ -s "$out" ] || pm_die '官方下载失败（文件为空）'
  pm_sha256_ok "$out" "$sha" || pm_die "下载物 SHA256 与官方摘要 $sha 不符，拒绝安装"
  echo "==> SHA256 校验通过: $sha"
}

forgejo_write_config() {
  install -d -m 0750 -o root -g "$FORGEJO_GROUP" "$FORGEJO_CONF_DIR"
  if [[ -f $FORGEJO_CONF ]]; then
    echo "==> 配置文件已存在，保留密钥并同步端口/域名: $FORGEJO_CONF"
    return 0
  fi
  local secret_key internal_token jwt_secret lfs_secret
  secret_key=$(pm_rand_hex 32)
  internal_token=$(pm_rand_hex 32)
  jwt_secret=$(pm_rand_hex 32)
  lfs_secret=$(pm_rand_hex 32)
  cat > "$FORGEJO_CONF" <<EOF
; 由面板脚本 forgejo 生成（$FORGEJO_VERSION）；重跑只就地改写 [server] 端口/域名相关字段
APP_NAME = Forgejo
RUN_USER = $FORGEJO_USER
RUN_MODE = prod
WORK_PATH = $FORGEJO_HOME

[server]
PROTOCOL = http
DOMAIN = $DOMAIN
HTTP_ADDR = 0.0.0.0
HTTP_PORT = $WEB_PORT
ROOT_URL = http://$DOMAIN:$WEB_PORT/
APP_DATA_PATH = $FORGEJO_HOME/data
OFFLINE_MODE = true
LFS_START_SERVER = true
LFS_JWT_SECRET = $lfs_secret
START_SSH_SERVER = true
SSH_DOMAIN = $DOMAIN
SSH_PORT = $SSH_PORT
SSH_LISTEN_PORT = $SSH_PORT
BUILTIN_SSH_SERVER_USER = $FORGEJO_USER

[database]
DB_TYPE = sqlite3
PATH = $FORGEJO_HOME/data/forgejo.db

[repository]
ROOT = $FORGEJO_HOME/data/forgejo-repositories

[security]
INSTALL_LOCK = true
SECRET_KEY = $secret_key
INTERNAL_TOKEN = $internal_token

[oauth2]
JWT_SECRET = $jwt_secret

[service]
DISABLE_REGISTRATION = true
EOF
  chown root:"$FORGEJO_GROUP" "$FORGEJO_CONF"
  chmod 0640 -- "$FORGEJO_CONF"
  echo "==> 写入独立配置: $FORGEJO_CONF（密钥已预生成，运行用户只读）"
}

forgejo_apply_params() {
  FORGEJO_CONF_OLD_SHA=$(sha256sum "$FORGEJO_CONF" | awk '{print $1}')
  local before after
  before=$(forgejo_secrets_sha) || pm_die "读取 app.ini 四把预生成密钥失败，拒绝改写配置: $FORGEJO_CONF"
  forgejo_ini_set "$FORGEJO_CONF" server DOMAIN "$DOMAIN"
  forgejo_ini_set "$FORGEJO_CONF" server HTTP_PORT "$WEB_PORT"
  forgejo_ini_set "$FORGEJO_CONF" server ROOT_URL "http://$DOMAIN:$WEB_PORT/"
  forgejo_ini_set "$FORGEJO_CONF" server SSH_DOMAIN "$DOMAIN"
  forgejo_ini_set "$FORGEJO_CONF" server SSH_PORT "$SSH_PORT"
  forgejo_ini_set "$FORGEJO_CONF" server SSH_LISTEN_PORT "$SSH_PORT"
  forgejo_ini_set "$FORGEJO_CONF" server START_SSH_SERVER 'true'
  after=$(forgejo_secrets_sha) || pm_die "改写后读取 app.ini 密钥失败: $FORGEJO_CONF"
  [ "$before" = "$after" ] || pm_die "改写配置后预生成密钥发生变化（$before -> $after），已中止"
  chown root:"$FORGEJO_GROUP" "$FORGEJO_CONF"
  chmod 0640 -- "$FORGEJO_CONF"
  FORGEJO_CONF_NEW_SHA=$(sha256sum "$FORGEJO_CONF" | awk '{print $1}')
}

forgejo_as_user() {
  if command -v runuser >/dev/null 2>&1; then
    runuser -u "$FORGEJO_USER" -- "$ROOT/forgejo" -c "$FORGEJO_CONF" -w "$FORGEJO_HOME" "$@" 9>&-
  else
    local cmd='' q
    printf -v q '%q ' "$ROOT/forgejo" -c "$FORGEJO_CONF" -w "$FORGEJO_HOME" "$@"
    cmd=$q
    su -s /bin/bash "$FORGEJO_USER" -c "$cmd" 9>&-
  fi
}

forgejo_migrate() {
  echo '==> 初始化/迁移数据库'
  forgejo_as_user migrate >/dev/null || pm_die "数据库迁移失败，请检查 app.ini 与 $FORGEJO_HOME 权限"
}

forgejo_admin_exists() {
  local list
  list=$(forgejo_as_user admin user list 2>/dev/null) || return 2
  printf '%s\n' "$list" | awk -v u="$ADMIN_USER" 'NR > 1 && ($2 == u || $1 == u) { f = 1 } END { exit !f }'
}

forgejo_create_admin() {
  local rc=0
  forgejo_admin_exists && rc=0 || rc=$?
  if [ "$rc" -eq 0 ]; then
    ADMIN_CREATED=0
    echo "==> 管理员账号 $ADMIN_USER 已存在，跳过创建"
    return 0
  fi
  [ "$rc" -eq 1 ] || pm_die '读取用户列表失败，无法判断管理员是否已存在（请检查 app.ini 与数据库权限）'
  echo "==> 创建管理员账号: $ADMIN_USER"
  forgejo_as_user admin user create --username "$ADMIN_USER" --password "$ADMIN_PASS" \
    --email "$ADMIN_USER@$DOMAIN" --admin --must-change-password=false >/dev/null 2>&1 \
    || pm_die '创建管理员失败（admin_pass 需 8-64 位，admin_user 不得为保留名）；密码未回显'
  ADMIN_CREATED=1
  echo '==> 管理员账号创建完成（凭据见面板「登录信息」）'
}

forgejo_sync_existing_admin() {
  if [ -n "$ADMIN_PASS_GIVEN" ]; then
    forgejo_as_user admin user change-password --username "$ADMIN_USER" --password "$ADMIN_PASS" \
      --must-change-password=false >/dev/null 2>&1 \
      || pm_die '重置管理员口令失败（账号不存在或口令不合规）；密码未回显'
    echo '==> 管理员口令已按本次参数同步'
  else
    echo "==> 管理员账号 $ADMIN_USER 沿用既有口令（本次未填写 admin_pass）"
  fi
}

forgejo_write_unit() {
  pm_write_unit "$UNIT_NAME" <<EOF
[Unit]
Description=Forgejo Self-Hosted Git Service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=$FORGEJO_USER
Group=$FORGEJO_GROUP
WorkingDirectory=$FORGEJO_HOME
ExecStart=$ROOT/forgejo -c $FORGEJO_CONF -w $FORGEJO_HOME web
Restart=on-failure
RestartSec=5
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF
  chmod 0644 -- "$UNIT"
  echo "==> systemd 单元已写入: $UNIT"
}

forgejo_selinux_firewall() {
  pm_selinux_port http_port_t "$WEB_PORT"
  pm_selinux_port ssh_port_t "$SSH_PORT"
  pm_open_ports "$WEB_PORT,$SSH_PORT"
  echo "==> 已检查本机防火墙/SELinux 放行（云安全组需自行放行 $WEB_PORT,$SSH_PORT）"
}

forgejo_verify_service() {
  systemctl is-active --quiet "$UNIT_NAME" || return 1
  curl --noproxy '*' -fsS --max-time 10 -o /dev/null "http://127.0.0.1:$WEB_PORT/" 2>/dev/null
}

forgejo_wait_ready() {
  local i
  for i in $(seq 1 20); do
    if forgejo_verify_service; then return 0; fi
    sleep 2
  done
  forgejo_verify_service
}

forgejo_write_info() {
  local pass=$1
  pm_emit_info "http://$DOMAIN:$WEB_PORT/" "$ADMIN_USER" "$pass" "$WEB_PORT,$SSH_PORT" 'forgejo' "$FORGEJO_HOME"
  echo "==> 管理员登录信息已写入凭据通道（用户 $ADMIN_USER）"
}

main() {
  WEB_PORT=${PANEL_PARAM_WEB_PORT:-3000}
  SSH_PORT=${PANEL_PARAM_SSH_PORT:-2222}
  DOMAIN=${PANEL_PARAM_DOMAIN:-}
  ADMIN_USER=${PANEL_PARAM_ADMIN_USER:-gitadmin}
  ADMIN_PASS=${PANEL_PARAM_ADMIN_PASS:-}
  ADMIN_PASS_GIVEN=${PANEL_PARAM_ADMIN_PASS:-}
  [[ $WEB_PORT =~ ^[1-9][0-9]{0,4}$ && $WEB_PORT -le 65535 ]] || pm_die 'web_port 必须为 1-65535 的整数'
  [[ $SSH_PORT =~ ^[1-9][0-9]{0,4}$ && $SSH_PORT -le 65535 ]] || pm_die 'ssh_port 必须为 1-65535 的整数'
  [ "$WEB_PORT" != "$SSH_PORT" ] || pm_die 'web_port 与 ssh_port 不能相同'
  if [ -n "$DOMAIN" ]; then
    [[ $DOMAIN =~ ^[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?$ && ${#DOMAIN} -le 253 ]] || pm_die 'domain 只能为合法主机名/IP（字母数字点横线），或留空自动探测'
  fi
  [[ $ADMIN_USER =~ ^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,39}$ ]] || pm_die 'admin_user 只能为 1-40 位字母数字及 _.-（不含空格）'
  case "${ADMIN_USER,,}" in
    admin|actor|api|assets|attachments|avatar|avatars|captcha|explore|favicon.ico|forgejo-actions|gitea-actions|ghost|invite|issues|login|manifest.json|metrics|milestones|notifications|org|pulls|repo|repo-avatars|report_abuse|robots.txt|sitemap.xml|ssh_info|swagger.v1.json|user|v2)
      pm_die "admin_user 不能为 Forgejo 保留名: $ADMIN_USER" ;;
  esac
  if [ -n "$ADMIN_PASS" ]; then
    [[ $ADMIN_PASS =~ ^[A-Za-z0-9_.@+*-]{8,64}$ ]] || pm_die 'admin_pass 仅允许字母/数字/_.@+*- 字符，长度 8-64'
  fi

  pm_is_root || pm_die '需要 root 权限执行'
  pm_require_os
  ARCH=$(forgejo_arch)
  pm_ensure_tools curl ca-certificates sha256sum flock ss git
  pm_has_systemd || pm_die '当前环境未运行 systemd，无法托管 forgejo.service'

  DOMAIN=${DOMAIN:-$(forgejo_detect_ip)}
  forgejo_init
  echo "==> 系统: $PM_OS_PRETTY ($PM_FAMILY) | 实例: ${PANEL_APP_NAME:-forgejo} | Forgejo $FORGEJO_VERSION | $ARCH | Web $WEB_PORT / SSH $SSH_PORT | 域 $DOMAIN"
  forgejo_user

  if [[ -f $MARK && -x $ROOT/forgejo && -f $FORGEJO_CONF ]]; then
    echo '==> Forgejo 已安装过，跳过下载安装（幂等同步参数）'
    local cur_web cur_ssh changed_ports=() p
    cur_web=$(forgejo_conf_value server HTTP_PORT)
    cur_ssh=$(forgejo_conf_value server SSH_LISTEN_PORT)
    [[ -n $cur_ssh ]] || cur_ssh=$(forgejo_conf_value server SSH_PORT)
    [[ -n $cur_web && $cur_web != "$WEB_PORT" ]] && changed_ports+=("$WEB_PORT")
    [[ -n $cur_ssh && $cur_ssh != "$SSH_PORT" ]] && changed_ports+=("$SSH_PORT")
    for p in "${changed_ports[@]}"; do
      if forgejo_port_own "$p" "$cur_web" "$cur_ssh"; then continue; fi
      forgejo_check_ports "$p"
    done
    forgejo_apply_params
    if [[ $FORGEJO_CONF_OLD_SHA != "$FORGEJO_CONF_NEW_SHA" ]]; then
      pm_restart_unit "$UNIT_NAME" || true
    fi
    forgejo_selinux_firewall
    pm_enable_now "$UNIT_NAME"
    forgejo_wait_ready || pm_die 'Forgejo 已安装但服务未就绪，请检查 systemctl status forgejo'
    if forgejo_admin_exists >/dev/null; then
      forgejo_sync_existing_admin
      forgejo_write_info "$ADMIN_PASS"
    else
      forgejo_write_info ''
    fi
    echo '==> 完成: Forgejo 服务运行中'
    return 0
  fi

  forgejo_check_ports "$WEB_PORT" "$SSH_PORT"
  forgejo_download
  mkdir -p -- "$ROOT"
  chmod 0755 -- "$ROOT"
  install -m 0755 -o root -g root -- "$WORK/forgejo" "$ROOT/forgejo"
  echo "==> 安装二进制到 $ROOT/forgejo"
  forgejo_write_config
  forgejo_migrate
  if [ -z "$ADMIN_PASS" ]; then ADMIN_PASS=$(pm_rand_hex 32); fi
  forgejo_create_admin
  forgejo_write_unit
  forgejo_selinux_firewall
  pm_enable_now "$UNIT_NAME"

  echo '==> 验证服务（等待监听）'
  forgejo_wait_ready || pm_die '服务或本机 HTTP 验证失败；排查: systemctl status forgejo 与 journalctl -u forgejo'
  printf 'version=%s web_port=%s ssh_port=%s domain=%s\n' "$FORGEJO_VERSION" "$WEB_PORT" "$SSH_PORT" "$DOMAIN" > "$MARK"
  if [ "${ADMIN_CREATED:-0}" = 1 ]; then
    forgejo_write_info "$ADMIN_PASS"
  else
    forgejo_sync_existing_admin
    forgejo_write_info "$ADMIN_PASS"
  fi
  echo "==> 完成: Forgejo $FORGEJO_VERSION 已安装并启动: http://$DOMAIN:$WEB_PORT/"
  echo "==> 提示: SSH 克隆端口 $SSH_PORT（内置 SSH 服务）；残留清理参考: systemctl disable --now forgejo && rm -rf $ROOT $FORGEJO_CONF_DIR $FORGEJO_HOME $UNIT $MARK"
}

main "$@"
