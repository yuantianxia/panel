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
# Gitea：自托管 Git 服务（Go 静态单二进制 + SQLite，跨发行版 systemd 托管）。
# 海外直连 GitHub 官方源（pm_github_dl），国内自动走加速前缀兜底官方；固定 SHA256 强校验。
# 幂等可重复执行；专用用户 git 运行（Gitea 拒绝 root 运行）。
GITEA_VERSION='28.4.0'
GITEA_SHA256_AMD64='0b60b8efd1c7d948d927ef29e849d7263eb000c3cb2ae5d4303e3ecbdeaaa237'
GITEA_SHA256_ARM64='b33a221b9d970a262fc71bbb6e993ad5c4549ed597f078c04ea2112900280a0c'
GITEA_USER='git'
GITEA_GROUP='git'
GITEA_ROOT='/opt/gitea'
GITEA_HOME='/var/lib/gitea'
GITEA_CONF_DIR='/etc/gitea'
GITEA_CONF='/etc/gitea/app.ini'
GITEA_MARK='/var/lib/hanyuxin-gitea.installed'
GITEA_INITIAL_FILE='/root/.clupanel-gitea-initial'
GITEA_UNIT_NAME='gitea.service'
GITEA_UNIT_DIR='/etc/systemd/system'

# 修改 ini 中指定 section 的单个 key（section 传 "" 表示顶层），其余行原样保留
gitea_ini_set() {
  local file=$1 section=$2 key=$3 value=$4 tmp
  tmp="${file}.pm-tmp.$$"
  awk -v sec="$section" -v k="$key" -v val="$value" '
    BEGIN { head = "[" sec "]"; insec = (sec == ""); found_sec = (sec == ""); done = 0 }
    {
      line = $0
      gsub(/^[ \t]+|[ \t\r]+$/, "", line)
      if (line ~ /^\[.*\]$/) {
        if (insec && !done) { print k " = " val; done = 1 }
        insec = (sec != "" && line == head)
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
        if (!found_sec) print ""
        if (!found_sec) print head
        print k " = " val
      }
    }
  ' "$file" > "$tmp" || { rm -f -- "$tmp"; return 1; }
  cat "$tmp" > "$file"
  rm -f -- "$tmp"
}

gitea_ini_get() {
  local file=$1 section=$2 key=$3
  [ -f "$file" ] || return 0
  awk -v sec="[$section]" -v k="$key" '
    /^[ \t]*\[/ { line = $0; gsub(/^[ \t]+|[ \t\r]+$/, "", line); insec = (line == sec); next }
    insec && $0 !~ /^[ \t]*[;#]/ && index($0, "=") > 0 {
      kname = substr($0, 1, index($0, "=") - 1)
      gsub(/^[ \t]+|[ \t\r]+$/, "", kname)
      if (kname == k) {
        v = substr($0, index($0, "=") + 1)
        gsub(/^[ \t]+|[ \t\r]+$/, "", v)
        print v; exit
      }
    }
  ' "$file" 2>/dev/null || true
}

gitea_arch() {
  case "$(pm_arch)" in
    amd64) printf 'amd64' ;;
    arm64) printf 'arm64' ;;
    *) pm_die "不支持的 CPU 架构（仅支持 amd64/arm64，当前 $(uname -m)）" ;;
  esac
}

gitea_lock_and_tmp() {
  mkdir -p /run/lock
  exec 9>/run/lock/hanyuxin-gitea.lock
  flock -n 9 || pm_die '其他 Gitea 安装任务正在执行'
  WORK=$(mktemp -d /tmp/hanyuxin-gitea.XXXXXX)
  trap 'rm -rf -- "$WORK"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
}

gitea_detect_ip() {
  local ip=''
  if command -v ip >/dev/null 2>&1; then
    ip=$(ip -o -4 addr show scope global 2>/dev/null | awk '{split($4,a,"/"); if (a[1] !~ /^127\./ && !f) {print a[1]; f=1}}' | head -n 1 || true)
  fi
  if [ -z "$ip" ] && command -v hostname >/dev/null 2>&1; then
    ip=$(hostname -I 2>/dev/null | tr ' ' '\n' | awk '/^[0-9.]+$/ && $0 !~ /^127\./ && !f {print; f=1}' || true)
  fi
  printf '%s' "${ip:-localhost}"
}

gitea_prepare_ports() {
  # 反向代理环境可能分别设置对外展示端口和实际监听端口。
  SSH_LISTEN_PORT=$(gitea_ini_get "$GITEA_CONF" server SSH_LISTEN_PORT)
  case "$SSH_LISTEN_PORT" in ''|'%(SSH_PORT)s') SSH_LISTEN_PORT=$SSH_PORT ;; esac
  [[ $SSH_LISTEN_PORT =~ ^[1-9][0-9]{0,4}$ && $SSH_LISTEN_PORT -le 65535 ]] || pm_die '请检查 app.ini 中的 SSH_LISTEN_PORT'
  [ "$HTTP_PORT" != "$SSH_LISTEN_PORT" ] || pm_die 'HTTP 和内置 SSH 的监听端口不能相同'
}

gitea_main_pid() {
  systemctl show -p MainPID "$GITEA_UNIT_NAME" 2>/dev/null | sed -n 's/^MainPID=\([1-9][0-9]*\)$/\1/p' || true
}

gitea_check_ports() {
  local pid p listener listeners kind
  pid=$(gitea_main_pid)
  for p in "$HTTP_PORT" "$SSH_LISTEN_PORT"; do
    kind=HTTP
    if [ "$p" = "$SSH_LISTEN_PORT" ]; then kind=SSH; fi
    # 重跑时只放过本服务实际持有的 TCP 监听，不能按旧配置推断端口归属。
    listeners=$(ss -H -ltnp "sport = :$p") || pm_die '无法检查 TCP 端口，请检查 ss 命令'
    while IFS= read -r listener; do
      [ -n "$listener" ] || continue
      if [ -n "$pid" ] && [[ $listener == *"pid=$pid,"* ]]; then continue; fi
      pm_die "$kind 端口 $p 已被其他进程监听，请更换端口后再安装 Gitea"
    done <<< "$listeners"
  done
}

gitea_port_floor() {
  local floor=''
  if [[ -r /proc/sys/net/ipv4/ip_unprivileged_port_start ]]; then
    read -r floor < /proc/sys/net/ipv4/ip_unprivileged_port_start || true
  fi
  [[ $floor =~ ^[0-9]+$ ]] || floor=1024
  printf '%s' "$floor"
}

# 仅为确需监听特权端口的 gitea.service 授权。保留原 unit 和其他 drop-in，
# 改回普通端口时只撤销本脚本写入的文件，避免给二进制或全系统永久放权。
gitea_sync_bind_capability() {
  local dir="$GITEA_UNIT_DIR/$GITEA_UNIT_NAME.d" file floor caps tmp
  local content=$'# Managed by CluPanel Gitea\n[Service]\nAmbientCapabilities=CAP_NET_BIND_SERVICE'
  file="$dir/20-clupanel-bind.conf"
  floor=$(gitea_port_floor)
  GITEA_BIND_CHANGED=0
  [[ ! -L $dir && ! -L $file ]] || pm_die "Gitea 端口权限配置不得为软链接，检查 $file"
  if [[ -e $file ]] && { [[ ! -f $file ]] || [[ $(cat "$file") != "$content" ]]; }; then
    pm_die "检测到自定义配置，拒绝覆盖 $file"
  fi
  if (( HTTP_PORT < floor || SSH_LISTEN_PORT < floor )); then
    if [[ ! -f $file ]]; then
      if [[ ! -d $dir ]]; then install -d -m 0755 "$dir"; fi
      tmp=$(mktemp "$dir/.clupanel-bind.XXXXXX")
      printf '%s\n' "$content" > "$tmp"
      chmod 0644 "$tmp"
      mv -f -- "$tmp" "$file"
      GITEA_BIND_CHANGED=1
    fi
    systemctl daemon-reload
    caps=$(systemctl show -p AmbientCapabilities "$GITEA_UNIT_NAME" 2>/dev/null || true)
    [[ ${caps,,} == *cap_net_bind_service* ]] || pm_die "systemd 未能授予 Gitea 低端口监听权限，请将 HTTP 和内置 SSH 端口均设为 $floor 或更高"
    pm_info '已为 Gitea 服务启用低端口监听权限'
  elif [[ -f $file ]]; then
    rm -f -- "$file"
    systemctl daemon-reload
    GITEA_BIND_CHANGED=1
    pm_info '已撤销 Gitea 服务的低端口监听权限'
  fi
}

gitea_download() {
  local sha url="$GITEA_URL"
  case "$ARCH" in
    amd64) sha=$GITEA_SHA256_AMD64 ;;
    arm64) sha=$GITEA_SHA256_ARM64 ;;
  esac
  pm_info "下载 Gitea $GITEA_VERSION ($ARCH): $url"
  if pm_github_dl "$url" "$WORK/gitea.xz" && pm_sha256_ok "$WORK/gitea.xz" "$sha"; then
    echo '==> 来源 SHA256 校验通过'
    return 0
  fi
  rm -f -- "$WORK/gitea.xz"
  pm_warn '加速/首选来源下载或 SHA256 校验未通过，回退 GitHub 官方直链'
  pm_download "$url" "$WORK/gitea.xz" || pm_die 'Gitea 官方下载失败（GitHub 不可达）'
  pm_sha256_ok "$WORK/gitea.xz" "$sha" || pm_die "Gitea 下载物 SHA256 与固定摘要 $sha 不符，拒绝安装"
  echo '==> 官方直链 SHA256 校验通过'
}

gitea_extract() {
  xz -dc -- "$WORK/gitea.xz" > "$WORK/gitea" || pm_die 'xz 解压失败（下载物损坏）'
  chmod 0755 -- "$WORK/gitea"
  case $("$WORK/gitea" --version 2>/dev/null || true) in
    "gitea version ${GITEA_VERSION}"*) : ;;
    *) pm_die "解出的二进制版本不是 ${GITEA_VERSION}，拒绝安装" ;;
  esac
}

gitea_ensure_user() {
  pm_ensure_tools useradd groupadd >/dev/null 2>&1 || true
  local shell_path=/bin/false
  if [ -x /usr/sbin/nologin ]; then shell_path=/usr/sbin/nologin; elif [ -x /sbin/nologin ]; then shell_path=/sbin/nologin; fi
  getent group "$GITEA_GROUP" >/dev/null 2>&1 || groupadd --system "$GITEA_GROUP" 2>/dev/null || true
  if ! id "$GITEA_USER" >/dev/null 2>&1; then
    useradd --system --gid "$GITEA_GROUP" --shell "$shell_path" --home-dir "$GITEA_HOME" --no-create-home "$GITEA_USER" 2>/dev/null \
      || useradd -r -g "$GITEA_GROUP" -d "$GITEA_HOME" -s "$shell_path" "$GITEA_USER" \
      || pm_die "创建系统用户 $GITEA_USER 失败"
  fi
  GITEA_GROUP=$(id -gn "$GITEA_USER" 2>/dev/null || printf '%s' "$GITEA_USER")
  echo "==> 运行用户 $GITEA_USER:$GITEA_GROUP 就绪（Gitea 拒绝以 root 运行）"
}

gitea_write_conf() {
  local dir next="$WORK/app.ini"
  GITEA_CONF_CHANGED=0
  for dir in "$GITEA_ROOT" "$GITEA_HOME" "$GITEA_CONF_DIR"; do
    [[ ! -L $dir ]] || pm_die "$dir 不得为软链接"
  done
  install -d -m 0755 -o root -g root "$GITEA_ROOT"
  install -d -m 0750 -o "$GITEA_USER" -g "$GITEA_GROUP" "$GITEA_HOME" "$GITEA_HOME/custom" \
    "$GITEA_HOME/data" "$GITEA_HOME/log" "$GITEA_CONF_DIR"
  install -d -m 0700 -o "$GITEA_USER" -g "$GITEA_GROUP" "$GITEA_HOME/.ssh"
  if [[ ! -f $GITEA_CONF ]]; then
    cat > "$next" <<EOF
; 面板安装生成；重复安装会按参数改写 RUN_USER 与 [server] 端口/域名相关字段
APP_NAME = Gitea: Git with a cup of tea
RUN_USER = $GITEA_USER
RUN_MODE = prod

[server]
HTTP_ADDR = 0.0.0.0
HTTP_PORT = $HTTP_PORT
DOMAIN = $DOMAIN
ROOT_URL = http://$DOMAIN:$HTTP_PORT/
SSH_DOMAIN = $DOMAIN
SSH_PORT = $SSH_PORT
START_SSH_SERVER = true
APP_DATA_PATH = $GITEA_HOME/data
OFFLINE_MODE = true

[database]
DB_TYPE = sqlite3
PATH = $GITEA_HOME/data/gitea.db

[repository]
ROOT = $GITEA_HOME/data/gitea-repositories

[security]
INSTALL_LOCK = true

[log]
ROOT_PATH = $GITEA_HOME/log
EOF
  else
    # 在安装任务的私有目录中改写，避免运行中的服务读到被截断的配置。
    cp -- "$GITEA_CONF" "$next"
    gitea_ini_set "$next" '' RUN_USER "$GITEA_USER"
    if [[ $(gitea_ini_get "$next" server DOMAIN) != "$DOMAIN" || $(gitea_ini_get "$next" server HTTP_PORT) != "$HTTP_PORT" ]]; then
      gitea_ini_set "$next" server ROOT_URL "http://$DOMAIN:$HTTP_PORT/"
    fi
    if [[ $(gitea_ini_get "$next" server DOMAIN) != "$DOMAIN" ]]; then
      gitea_ini_set "$next" server DOMAIN "$DOMAIN"
      gitea_ini_set "$next" server SSH_DOMAIN "$DOMAIN"
    fi
    gitea_ini_set "$next" server HTTP_PORT "$HTTP_PORT"
    gitea_ini_set "$next" server SSH_PORT "$SSH_PORT"
    gitea_ini_set "$next" server START_SSH_SERVER 'true'
    if [[ $(pm_sha256_file "$next") == "$(pm_sha256_file "$GITEA_CONF")" ]]; then return 0; fi
  fi
  local staged
  staged=$(mktemp "$GITEA_CONF_DIR/.app.ini.XXXXXX")
  install -m 0600 -o "$GITEA_USER" -g "$GITEA_GROUP" -- "$next" "$staged"
  mv -fT -- "$staged" "$GITEA_CONF"
  GITEA_CONF_CHANGED=1
}

gitea_write_unit() {
  pm_write_unit "$GITEA_UNIT_NAME" <<EOF
[Unit]
Description=Gitea (Git with a cup of tea)
After=network.target

[Service]
Type=simple
User=$GITEA_USER
Group=$GITEA_GROUP
WorkingDirectory=$GITEA_HOME
Environment=GITEA_WORK_DIR=$GITEA_HOME
Environment=USER=$GITEA_USER
Environment=HOME=$GITEA_HOME
ExecStart=$GITEA_ROOT/gitea web --config $GITEA_CONF
Restart=on-failure
RestartSec=5
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF
  if [ -f "$GITEA_UNIT_DIR/$GITEA_UNIT_NAME" ]; then
    chmod 0644 "$GITEA_UNIT_DIR/$GITEA_UNIT_NAME"
  fi
}

gitea_selinux_firewall() {
  pm_selinux_port http_port_t "$HTTP_PORT"
  pm_selinux_port ssh_port_t "$SSH_LISTEN_PORT"
  pm_open_ports "$HTTP_PORT,$SSH_LISTEN_PORT"
  echo "==> 已检查本机防火墙/SELinux 放行（云安全组仍需自行放行 $HTTP_PORT,$SSH_LISTEN_PORT）"
}

gitea_verify_service() {
  local pid listeners row http=0 ssh=0
  GITEA_INITIALIZING=0
  GITEA_REASON='systemd 服务未运行'
  systemctl is-active --quiet "$GITEA_UNIT_NAME" || return 1
  pid=$(gitea_main_pid)
  [ -n "$pid" ] || return 1
  GITEA_REASON='无法读取 TCP 监听状态'
  listeners=$(ss -H -ltnp "( sport = :$HTTP_PORT or sport = :$SSH_LISTEN_PORT )") || return 1
  if [[ -z $listeners ]]; then
    GITEA_INITIALIZING=1
    GITEA_REASON='进程运行中但仍未监听，请检查数据库初始化进度'
    return 1
  fi
  while IFS= read -r row; do
    [[ $row == *"pid=$pid,"* ]] || continue
    if [[ $row == *":$SSH_LISTEN_PORT "* ]]; then ssh=1; fi
    if [[ $row == *":$HTTP_PORT "* ]]; then http=1; fi
  done <<< "$listeners"
  GITEA_REASON='内置 SSH 尚未监听，请检查端口占用和低端口权限'
  (( ssh )) || return 1
  GITEA_REASON='HTTP 尚未监听'
  (( http )) || return 1
  GITEA_REASON='本机 HTTP 请求失败'
  curl --noproxy '*' -fsS --max-time 5 -o /dev/null "http://127.0.0.1:$HTTP_PORT/" 2>/dev/null || return 1
  GITEA_REASON='验证时服务进程已退出或发生重启'
  [[ $(gitea_main_pid) == "$pid" ]]
}

gitea_restart_count() {
  systemctl show -p NRestarts "$GITEA_UNIT_NAME" 2>/dev/null | sed -n 's/^NRestarts=\([0-9]*\)$/\1/p' || true
}

gitea_wait_ready() {
  # 在慢盘上 SQLite 首次建表可能超过 5 分钟。只给运行中、尚未监听的进程
  # 延长等待，端口不全或 HTTP 请求失败仍按短超时处理，崩溃循环提前终止。
  local start=$SECONDS next_report=30 unhealthy_since=$SECONDS elapsed baseline restarts
  baseline=$(gitea_restart_count)
  while true; do
    if gitea_verify_service; then return 0; fi
    restarts=$(gitea_restart_count)
    if systemctl is-failed --quiet "$GITEA_UNIT_NAME" || (( restarts - baseline >= 2 )); then
      GITEA_REASON='服务启动失败或反复重启，请检查监听端口、权限及数据库日志'
      return 1
    fi
    elapsed=$((SECONDS - start))
    if (( elapsed >= 600 )); then return 1; fi
    if (( GITEA_INITIALIZING )); then
      unhealthy_since=$SECONDS
      if (( elapsed >= next_report )); then
        pm_info "等待 Gitea 就绪，首次初始化数据库可能需要数分钟（已等待 ${elapsed} 秒）"
        next_report=$((elapsed + 30))
      fi
    elif (( SECONDS - unhealthy_since >= 40 )); then
      return 1
    fi
    sleep 2
  done
}

# CLI 和只读查询都以服务用户运行，不能让数据库文件变成 root 所有。
gitea_as_user() (
  cd "$GITEA_HOME" || exit 1
  local -a cmd=(env "HOME=$GITEA_HOME" "USER=$GITEA_USER" "GITEA_WORK_DIR=$GITEA_HOME" "$@")
  if pm_has runuser; then
    runuser -u "$GITEA_USER" -- "${cmd[@]}" 9>&-
  else
    local quoted
    printf -v quoted '%q ' "${cmd[@]}"
    su -s /bin/bash "$GITEA_USER" -c "$quoted" 9>&-
  fi
)

gitea_cli() {
  gitea_as_user "$GITEA_ROOT/gitea" --config "$GITEA_CONF" "$@"
}

# 只读面板生成的 SQLite 库，不读密码散列。查库失败绝不能当成空库。
gitea_account_state() {
  local db="$GITEA_HOME/data/gitea.db"
  [[ ! -L $db ]] || return 1
  if [[ ! -s $db ]]; then printf 'new\n'; return; fi
  gitea_as_user python3 -I - "$db" <<'PYEOF'
import sqlite3, sys
from pathlib import Path
db = sqlite3.connect(Path(sys.argv[1]).as_uri() + '?mode=ro', uri=True, timeout=15)
if not db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='user'").fetchone():
    print('new')
elif not db.execute('SELECT 1 FROM user LIMIT 1').fetchone():
    print('occupied' if db.execute('SELECT 1 FROM repository LIMIT 1').fetchone() else 'empty')
else:
    admin = db.execute("""SELECT id, created_unix, name, must_change_password FROM user
        WHERE is_admin=1 AND is_active=1 ORDER BY name='gitadmin' DESC, id LIMIT 1""").fetchone()
    if admin and admin[2] == 'gitadmin' and admin[3]:
        print('initial:%d:%d' % admin[:2])
    else:
        print('admin:' + admin[2] if admin else 'occupied')
PYEOF
}

gitea_prepare_admin() {
  set +x
  GITEA_LOGIN_USER='' GITEA_LOGIN_PASS=''
  local state line tmp pattern="^generated random password is '(.{36})'$"
  local -a saved=()
  if [[ $(gitea_ini_get "$GITEA_CONF" database DB_TYPE) != sqlite3 ||
        $(gitea_ini_get "$GITEA_CONF" database PATH) != "$GITEA_HOME/data/gitea.db" ]]; then
    pm_info '已配置自定义数据库，保留原有用户和口令'
    return 0
  fi
  state=$(gitea_account_state) || pm_die '读取 Gitea 用户状态失败，请检查数据库及其权限'
  # 旧版空实例可能已在公网监听。先停服再复查，避免与首个注册用户竞争。
  if [[ $state == new || $state == empty ]] && pm_unit_active "$GITEA_UNIT_NAME"; then
    pm_stop_unit "$GITEA_UNIT_NAME" || pm_die '无法暂停空实例，已取消管理员初始化'
    state=$(gitea_account_state) || pm_die '停服后复查 Gitea 用户状态失败'
  fi
  if [[ $state == new ]]; then
    pm_info '首次初始化 Gitea 数据库，慢盘可能需要数分钟'
    gitea_cli migrate >"$WORK/migrate.log" 2>&1 || pm_die 'Gitea 初始化数据库失败，请检查 app.ini、磁盘空间和数据目录权限'
    state=$(gitea_account_state) || pm_die '初始化后读取 Gitea 用户状态失败'
  fi
  case "$state" in
    empty)
      [[ ! -L $GITEA_INITIAL_FILE && ( ! -e $GITEA_INITIAL_FILE || -f $GITEA_INITIAL_FILE ) ]] || pm_die 'Gitea 初始凭据文件路径异常'
      tmp=$(mktemp "$GITEA_INITIAL_FILE.XXXXXX") || pm_die '无法创建 Gitea 私有凭据文件'
      # 由 CLI 内部生成密码，既不放进 argv，也不把 CLI 输出写到普通日志。
      if ! gitea_cli admin user create --username gitadmin --email gitadmin@example.invalid --admin \
          --random-password --random-password-length 36 --must-change-password=true >"$tmp" 2>&1; then
        rm -f -- "$tmp"
        pm_die 'Gitea 创建管理员失败，未输出凭据，请检查用户策略和数据库权限'
      fi
      while IFS= read -r line; do
        if [[ $line =~ $pattern ]]; then GITEA_LOGIN_PASS=${BASH_REMATCH[1]}; break; fi
      done < "$tmp"
      state=$(gitea_account_state) || pm_die "无法核实新管理员，请检查私有文件 $tmp"
      [[ $state =~ ^initial:[0-9]+:[0-9]+$ && -n $GITEA_LOGIN_PASS ]] || pm_die "无法确认管理员及初始凭据，请检查私有文件 $tmp"
      GITEA_LOGIN_USER=gitadmin
      printf '%s\n' "$GITEA_LOGIN_USER" "$GITEA_LOGIN_PASS" "${state#initial:}" > "$tmp"
      mv -fT -- "$tmp" "$GITEA_INITIAL_FILE"
      pm_info '已创建首个管理员，首次登录必须修改密码'
      ;;
    initial:*)
      # 面板升级会覆盖登录信息。仅回传同一账号尚未改密的初始凭据。
      GITEA_LOGIN_USER=gitadmin
      if [[ -f $GITEA_INITIAL_FILE && ! -L $GITEA_INITIAL_FILE && $(stat -c '%u:%a' "$GITEA_INITIAL_FILE") == "$EUID:600" ]]; then
        mapfile -t saved < "$GITEA_INITIAL_FILE"
        if [[ ${#saved[@]} == 3 && ${saved[0]} == gitadmin && ${#saved[1]} == 36 && ${saved[2]} == "${state#initial:}" ]]; then
          GITEA_LOGIN_PASS=${saved[1]}
        fi
      fi
      ;;
    admin:*) GITEA_LOGIN_USER=${state#admin:} ;;
    occupied) pm_info '已有用户或仓库，不自动添加管理员' ;;
    *) pm_die 'Gitea 用户状态异常，已取消管理员初始化' ;;
  esac
  if [[ -z $GITEA_LOGIN_PASS ]]; then pm_info '请使用已有账号登录，脚本不会重置或回显自设密码'; fi
}

gitea_emit_info() {
  pm_emit_info "http://$DOMAIN:$HTTP_PORT/" "$GITEA_LOGIN_USER" "$GITEA_LOGIN_PASS" "$HTTP_PORT,$SSH_LISTEN_PORT" 'gitea' "$GITEA_HOME"
  if [[ -n $GITEA_LOGIN_PASS ]]; then
    if [[ -n ${PANEL_INFO_FILE:-} ]]; then pm_info '初始账号和密码见软件商店「登录信息」'
    else pm_info "初始账号和密码见 $GITEA_INITIAL_FILE（仅 root 可读）"; fi
  fi
  echo "==> 访问地址: http://$DOMAIN:$HTTP_PORT/"
}

main() {
  # 参数校验最前（仅 bash 内建，负向用例在任何安装/下载前失败）
  HTTP_PORT=${PANEL_PARAM_HTTP_PORT:-3000}
  SSH_PORT=${PANEL_PARAM_SSH_PORT:-222}
  DOMAIN=${PANEL_PARAM_DOMAIN:-}
  [[ $HTTP_PORT =~ ^[1-9][0-9]{0,4}$ && $HTTP_PORT -le 65535 ]] || pm_die 'http_port 必须为 1-65535 的整数'
  [[ $SSH_PORT =~ ^[1-9][0-9]{0,4}$ && $SSH_PORT -le 65535 ]] || pm_die 'ssh_port 必须为 1-65535 的整数'
  [ "$HTTP_PORT" != "$SSH_PORT" ] || pm_die 'http_port 与 ssh_port 不能相同'
  if [ -n "$DOMAIN" ]; then
    [[ $DOMAIN =~ ^[A-Za-z0-9._:-]+$ && ${#DOMAIN} -le 253 ]] || pm_die 'domain 只能是 IP 或域名（字母/数字/点/短横线），或留空自动探测'
  fi

  pm_is_root || pm_die '需要 root 权限执行（面板安装任务以 root 运行）'
  pm_require_os
  ARCH=$(gitea_arch)
  pm_ensure_tools curl ca-certificates xz gzip tar sha256sum flock ss git python3 useradd groupadd >/dev/null
  pm_has_systemd || pm_die '当前环境未运行 systemd，无法托管 gitea.service'

  gitea_lock_and_tmp
  [[ ! -L $GITEA_CONF && ! -L $GITEA_CONF_DIR ]] || pm_die 'Gitea 配置不得为软链接'
  if [[ -z $DOMAIN && -f $GITEA_CONF ]]; then
    DOMAIN=$(gitea_ini_get "$GITEA_CONF" server DOMAIN)
    [[ -z $DOMAIN || ( $DOMAIN =~ ^[A-Za-z0-9._:-]+$ && ${#DOMAIN} -le 253 ) ]] || pm_die '请指定有效的服务器 IP 或域名'
  fi
  DOMAIN=${DOMAIN:-$(gitea_detect_ip)}
  gitea_prepare_ports
  gitea_check_ports
  echo "==> 系统: $PM_OS_PRETTY ($PM_FAMILY) | 实例: ${PANEL_APP_NAME:-gitea} | Gitea $GITEA_VERSION | $ARCH | HTTP $HTTP_PORT / SSH $SSH_PORT | 域 $DOMAIN"
  GITEA_URL="https://github.com/go-gitea/gitea/releases/download/v${GITEA_VERSION}/gitea-${GITEA_VERSION}-linux-${ARCH}.xz"

  gitea_ensure_user
  local fresh=0
  if [[ -f $GITEA_MARK && -x $GITEA_ROOT/gitea && -f $GITEA_UNIT_DIR/$GITEA_UNIT_NAME ]]; then
    echo '==> Gitea 已安装过，按当前参数同步配置（幂等）'
  else
    fresh=1
    gitea_download
    echo '==> 解包并校验二进制版本'
    gitea_extract
  fi
  gitea_write_conf
  if (( fresh )); then
    install -m 0755 -o root -g root -- "$WORK/gitea" "$GITEA_ROOT/gitea"
    echo "==> 安装二进制到 $GITEA_ROOT/gitea"
    gitea_write_unit
  fi

  gitea_sync_bind_capability
  gitea_prepare_admin
  gitea_selinux_firewall
  if (( fresh || GITEA_CONF_CHANGED || GITEA_BIND_CHANGED )); then
    systemctl enable "$GITEA_UNIT_NAME" >/dev/null
    pm_restart_unit "$GITEA_UNIT_NAME" || pm_die 'Gitea 启动失败，请检查 journalctl -u gitea'
  else
    pm_enable_now "$GITEA_UNIT_NAME" || pm_die 'Gitea 启动失败，请检查 journalctl -u gitea'
  fi

  echo '==> 验证 Gitea 进程、内置 SSH 和 HTTP 服务'
  gitea_wait_ready || pm_die "Gitea 未就绪：$GITEA_REASON。请检查 journalctl -u gitea -n 40"
  if (( fresh )); then printf 'version=%s\n' "$GITEA_VERSION" > "$GITEA_MARK"; fi
  gitea_emit_info
  echo "==> 完成: Gitea $GITEA_VERSION 已安装并启动（SQLite 数据在 $GITEA_HOME，配置 $GITEA_CONF）"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then main "$@"; fi
