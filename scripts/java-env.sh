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

# 安装 Adoptium Temurin JDK 到 /opt/java/jdk-<major>（多大版本共存），可跨发行版设为默认。
# 每个来源都必须通过下载、SHA256 强校验、安全解包与 java/javac 运行验证后才原子落盘。

# BEGIN SHARED JAVA SAFETY
java_fail() { printf '错误: %s\n' "$*" >&2; return 1; }
java_major_ok() {
  [[ ${1:-} =~ ^[1-9][0-9]{0,2}$ ]] || return 1
  local n=$((10#$1))
  [ "$n" -ge 8 ] && [ "$n" -le 99 ]
}
java_arch() {
  case "$(pm_arch)" in
    amd64) printf 'x64' ;;
    arm64) printf 'aarch64' ;;
    *) java_fail "不支持的架构: $(pm_arch)" ;;
  esac
}
java_init() {
  pm_is_root || { java_fail '需要 root'; return 1; }
  ROOT=${PM_JAVA_ROOT:-/opt/java}
  BIN_DIR=${PM_JAVA_BIN_DIR:-/usr/local/bin}
  PROFILE=${PM_PROFILE_FILE:-/etc/profile.d/java-env.sh}
  LEGACY_PROFILE="$(dirname -- "$PROFILE")/hanyuxin-java.sh"
  MARK_DIR=${PM_MARK_DIR:-/var/lib}
  case "$ROOT" in /*) ;; *) java_fail '安装根目录必须为绝对路径'; return 1 ;; esac
  [ "$ROOT" != / ] || { java_fail '安装根目录无效'; return 1; }
  case "$BIN_DIR" in /*) ;; *) java_fail '命令软链目录必须为绝对路径'; return 1 ;; esac
  VENDOR=$(java_arch) || return 1
  pm_require_os
  if [[ "${PM_PM:-none}" != none ]]; then
    pm_ensure_tools python3 curl tar gzip sha256sum || return 1
  else
    local req_t
    for req_t in python3 tar sha256sum; do pm_has "$req_t" || { java_fail "缺少 $req_t 且无包管理器可安装"; return 1; }; done
    if ! pm_has curl && ! pm_has wget; then java_fail "缺少 curl/wget 且无包管理器可安装"; return 1; fi
  fi
  mkdir -p -- "$ROOT" "$BIN_DIR" || return 1
  [[ ! -L "$ROOT" ]] || { java_fail '安装根目录不得为软链接'; return 1; }
  if command -v flock >/dev/null 2>&1; then
    local lock_file=${PM_JAVA_LOCK_FILE:-/run/lock/clupanel-java.lock}
    mkdir -p -- "$(dirname -- "$lock_file")" 2>/dev/null || true
    if ! (exec 9>"$lock_file") 2>/dev/null; then lock_file="$ROOT/.clupanel-java.lock"; fi
    exec 9>"$lock_file" || { java_fail '无法创建 Java 操作锁文件'; return 1; }
    flock -n 9 || { java_fail '其他 Java 安装/管理任务正在执行'; return 1; }
  fi
  WORK=$(mktemp -d "$ROOT/.tmp.XXXXXX") || return 1
  trap 'rm -rf -- "${WORK:-}"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
}
java_owned() {
  local dir=${1:-} major
  major=${dir##*/jdk-}
  java_major_ok "$major" || return 1
  [ "$dir" = "$ROOT/jdk-$major" ] && [ -d "$dir" ] && [ ! -L "$dir" ] || return 1
  [ -f "$dir/.panel-managed" ] || [ -f "$MARK_DIR/hanyuxin-java-$major.installed" ]
}
java_validate() {
  local dir=$1 major=$2 output compiler
  [[ -x "$dir/bin/java" && -x "$dir/bin/javac" ]] || return 1
  output=$("$dir/bin/java" -XshowSettings:properties -version 2>&1) || return 1
  compiler=$("$dir/bin/javac" -version 2>&1) || return 1
  JAVA_CHECK_OUTPUT="$output" JAVA_CHECK_COMPILER="$compiler" python3 - "$major" "$VENDOR" <<'PY'
import os, re, sys
try:
    text = os.environ['JAVA_CHECK_OUTPUT']
    version = re.search(r'^\s*java.version\s*=\s*(\S+)', text, re.M)[1]
    arch = re.search(r'^\s*os.arch\s*=\s*(\S+)', text, re.M)[1]
    major = lambda v: v.split('.')[1] if v.startswith('1.') else re.match(r'\d+', v)[0]
    assert major(version) == sys.argv[1]
    assert arch in ({'amd64', 'x86_64'} if sys.argv[2] == 'x64' else {'aarch64', 'arm64'})
    assert major(re.search(r'javac\s+(\S+)', os.environ['JAVA_CHECK_COMPILER'])[1]) == sys.argv[1]
except Exception:
    sys.exit(1)
PY
}
java_list() {
  local d major
  for d in "$ROOT"/jdk-*; do
    major=${d##*/jdk-}
    java_major_ok "$major" || continue
    java_owned "$d" && printf '%s\n' "$major"
  done
  return 0
}
java_current() {
  local link major_part
  if [[ -L "$BIN_DIR/java" ]]; then
    link=$(readlink -- "$BIN_DIR/java") || return 0
    case "$link" in
      "$ROOT"/jdk-*/bin/java)
        major_part=${link#"$ROOT"/jdk-}
        major_part=${major_part%/bin/java}
        if java_major_ok "$major_part"; then printf '%s' "$major_part"; fi
        ;;
    esac
  fi
}
java_alt_bin() {
  if command -v update-alternatives >/dev/null 2>&1; then printf 'update-alternatives';
  elif command -v alternatives >/dev/null 2>&1; then printf 'alternatives'; fi
}
java_alt_apply() {
  local major=$1 alt prio cmd src bin_dir
  alt=$(java_alt_bin)
  [ -n "$alt" ] || return 1
  bin_dir=${PM_USR_BIN_DIR:-/usr/bin}
  prio=$((1000 + 10#$major))
  src="$ROOT/jdk-$major/bin"
  "$alt" --install "$bin_dir/java" java "$src/java" "$prio" || return 1
  "$alt" --set java "$src/java" || return 1
  for cmd in javac jar keytool jshell; do
    if [ -x "$src/$cmd" ]; then
      "$alt" --install "$bin_dir/$cmd" "$cmd" "$src/$cmd" "$prio" >/dev/null 2>&1 || true
      "$alt" --set "$cmd" "$src/$cmd" >/dev/null 2>&1 || true
    fi
  done
  return 0
}
java_alt_remove() {
  local major=$1 alt cmd
  alt=$(java_alt_bin)
  [ -n "$alt" ] || return 0
  "$alt" --remove java "$ROOT/jdk-$major/bin/java" >/dev/null 2>&1 || true
  for cmd in javac jar keytool jshell; do
    "$alt" --remove "$cmd" "$ROOT/jdk-$major/bin/$cmd" >/dev/null 2>&1 || true
  done
}
# 事务化更新 /usr/local/bin 受管软链与 /etc/profile.d 配置；失败自动回滚旧链接与旧 profile。
java_switch() {
  local major=${1:-} target=''
  if [[ -n "$major" ]]; then
    target="$ROOT/jdk-$major"
    java_owned "$target" && java_validate "$target" "$major" || { java_fail '新默认 JDK 验证失败'; return 1; }
    if java_alt_bin | grep -q .; then
      java_alt_apply "$major" || pm_warn 'alternatives 注册失败，改用 /usr/local/bin 软链与 profile.d'
    fi
  fi
  python3 - "$ROOT" "$BIN_DIR" "$PROFILE" "$LEGACY_PROFILE" "${target:--}" <<'PY'
import os, re, sys
from pathlib import Path
root, bindir, profile, legacy_profile, target = sys.argv[1:]
if target == '-': target = ''
commands = ('java', 'javac', 'jar', 'keytool', 'jshell')
p = Path(profile)
lp = Path(legacy_profile)
header = '# Managed by CluPanel java-env; do not edit\n'
def profile_text(home):
    return 'export JAVA_HOME="%s"\nexport PATH="$JAVA_HOME/bin:$PATH"\n' % home
def managed_profile(data):
    if data is None: return False
    try: text = data.decode()
    except Exception: return False
    return text.startswith(header) or ('export JAVA_HOME="' + root + '/jdk-') in text
old_links = {}
old_profile = p.read_bytes() if p.is_file() and not p.is_symlink() else None
old_legacy = lp.read_bytes() if lp.is_file() and not lp.is_symlink() else None
try:
    if os.path.lexists(p):
        assert p.is_symlink() is False and old_profile is not None, 'profile 路径异常: ' + str(p)
        if target:
            assert managed_profile(old_profile), 'profile 非面板管理文件，拒绝覆盖: ' + str(p)
    for cmd in commands:
        path = Path(bindir, cmd)
        old_links[cmd] = os.readlink(path) if path.is_symlink() else None
        if os.path.lexists(path):
            if path.is_symlink():
                pass
            else:
                assert False, '外部命令不属于面板（非软链接），拒绝覆盖: ' + str(path)
except Exception as e:
    sys.exit('默认环境归属校验失败: %s' % e)
def atomic_link(path, dest):
    tmp = path.with_name('.' + path.name + '.panel-' + str(os.getpid()))
    try:
        if os.path.lexists(tmp): tmp.unlink()
        os.symlink(dest, tmp)
        os.replace(tmp, path)
    finally:
        if os.path.lexists(tmp): tmp.unlink()
def write_profile(path, text):
    tmp = path.with_name(path.name + '.panel-' + str(os.getpid()))
    try:
        tmp.write_text(text)
        tmp.chmod(0o644)
        os.replace(tmp, path)
    finally:
        if tmp.exists(): tmp.unlink()
try:
    for cmd in commands:
        path = Path(bindir, cmd)
        if target:
            dest = Path(target, 'bin', cmd)
            if os.access(dest, os.X_OK):
                atomic_link(path, str(dest))
            elif path.is_symlink():
                path.unlink()
        elif path.is_symlink() and os.readlink(path).startswith(root + '/jdk-'):
            path.unlink()
    if target:
        write_profile(p, header + profile_text(target))
    elif p.exists():
        p.unlink()
    if os.path.lexists(lp) and lp.is_file() and not lp.is_symlink() and managed_profile(old_legacy):
        lp.unlink()
except Exception:
    for cmd, dest in old_links.items():
        path = Path(bindir, cmd)
        if dest is not None: atomic_link(path, dest)
        elif path.is_symlink(): path.unlink()
    if old_profile is not None: p.write_bytes(old_profile)
    elif p.exists(): p.unlink()
    if old_legacy is not None: lp.write_bytes(old_legacy)
    raise
PY
  if [[ -n "$target" ]]; then
    export JAVA_HOME="$target"
    export PATH="$target/bin:$PATH"
  else
    unset JAVA_HOME || true
  fi
  hash -r 2>/dev/null || true
  if [[ -n "$target" ]]; then
    PATH="$BIN_DIR:$PATH" java -version >/dev/null 2>&1 || { java_fail '切换后 java -version 验证失败'; return 1; }
  fi
}
# END SHARED JAVA SAFETY

# Adoptium 官方 feature_releases 资产元数据接口（latest/... 接口已下线返回 404）。
# 同时拿到 package.name、package.checksum 与官方 GitHub Release link。
java_adoptium_meta() {
  local major=$1 arch=$2 os_kind=$3 api_url raw_json
  api_url="https://api.adoptium.net/v3/assets/feature_releases/${major}/ga?architecture=${arch}&image_type=jdk&os=${os_kind}&page_size=20"
  raw_json="$WORK/assets-${os_kind}.json"
  rm -f -- "$raw_json"
  if pm_has curl; then
    curl -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 15 --max-time 60 -o "$raw_json" "$api_url" || return 1
  else
    pm_download "$api_url" "$raw_json" || return 1
  fi
  python3 - "$raw_json" "$arch" "$os_kind" "$WORK" <<'PY'
import json, re, sys
src, arch, os_kind, work = sys.argv[1:]
def vkey(s):
    s = re.sub(r'^[^0-9]*', '', str(s or ''))
    nums = [int(x) for x in re.findall(r'\d+', s)][:8]
    return nums + [0] * (8 - len(nums))
try:
    with open(src, encoding='utf-8') as f:
        data = json.load(f)
    if not isinstance(data, list):
        sys.exit(1)
    best = None
    for item in data:
        if not isinstance(item, dict):
            continue
        for b in item.get('binaries', []) or []:
            if not isinstance(b, dict):
                continue
            if b.get('architecture') != arch or b.get('os') != os_kind:
                continue
            if b.get('heap_size', 'normal') != 'normal':
                continue
            pkg = b.get('package') or {}
            name = pkg.get('name') or ''
            chk = (pkg.get('checksum') or '').lower()
            link = pkg.get('link') or ''
            if not name.endswith('.tar.gz') or not re.fullmatch(r'[0-9a-f]{64}', chk):
                continue
            cand = (vkey(item.get('release_name') or name), name, chk, link, item.get('release_name') or '')
            if best is None or cand[0] > best[0]:
                best = cand
    if not best:
        sys.exit(1)
    for fn, val in (('pkg-name', best[1]), ('checksum', best[2]), ('pkg-link', best[3]), ('release-name', best[4])):
        with open(work + '/' + fn, 'w', encoding='utf-8') as f:
            f.write(val + '\n')
except SystemExit:
    raise
except Exception:
    sys.exit(1)
PY
}

# 国内专属兜底：Adoptium API 不可达时解析华为云 OpenJDK 目录页并下载官方发布的 .sha256 校验文件。
java_huawei_fallback() {
  local base='https://mirrors.huaweicloud.com/openjdk/' ver file url
  pm_download "$base" "$WORK/huawei-index.html" || return 1
  ver=$(python3 - "$WORK/huawei-index.html" "$MAJOR" <<'PY'
import re, sys
try:
    html = open(sys.argv[1], encoding='utf-8', errors='replace').read()
    names = re.findall(r'href="(' + sys.argv[2] + r'(?:[u.+_-][0-9a-zA-Z.+_-]+)?)/"', html)
except Exception:
    sys.exit(1)
if not names: sys.exit(1)
def k(v): return [int(x) if x.isdigit() else 0 for x in re.findall(r'\d+', v)][:6]
print(sorted(set(names), key=k)[-1])
PY
  ) || return 1
  url="${base}${ver}/"
  pm_download "$url" "$WORK/huawei-dir.html" || return 1
  file=$(python3 - "$WORK/huawei-dir.html" "$VENDOR" <<'PY'
import re, sys
try:
    html = open(sys.argv[1], encoding='utf-8', errors='replace').read()
    names = re.findall(r'openjdk-[0-9a-zA-Z._-]+_linux-' + sys.argv[2] + r'_bin\.tar\.gz', html)
except Exception:
    sys.exit(1)
if not names: sys.exit(1)
print(sorted(set(names))[-1])
PY
  ) || return 1
  pm_download "${url}${file}.sha256" "$WORK/huawei.sha256" || return 1
  local sum
  sum=$(awk '{for(i=1;i<=NF;i++) if ($i ~ /^[0-9a-fA-F]{64}$/) {print tolower($i); exit}}' "$WORK/huawei.sha256")
  [[ "$sum" =~ ^[0-9a-f]{64}$ ]] || { pm_warn '华为云校验文件格式异常'; return 1; }
  printf '%s\n' "${url}${file}" > "$WORK/fallback-url"
  printf '%s\n' "$sum" > "$WORK/fallback-sum"
  return 0
}

# 安全解包：拒绝路径穿越、绝对路径、危险软链与异常体积，只保留单一顶层目录结构。
java_extract() {
  local out_dir=$1
  rm -rf -- "$out_dir"
  python3 - "$WORK/jdk.tar.gz" "$out_dir" <<'PY'
import os, shutil, sys, tarfile
from pathlib import Path, PurePosixPath
try:
    archive, dest = sys.argv[1:]
    root = Path(dest)
    root.mkdir()
    with tarfile.open(archive, 'r:gz') as tf:
        members = tf.getmembers()
        assert 0 < len(members) < 100000 and sum(m.size for m in members) < 4 * 1024**3
        paths, links, tops = set(), set(), set()
        for m in members:
            p = PurePosixPath(m.name)
            assert not p.is_absolute() and '..' not in p.parts and '\\' not in m.name
            assert p.parts and ':' not in m.name and str(p) not in paths
            paths.add(str(p)); tops.add(p.parts[0])
            assert m.isdir() or m.isfile() or m.issym()
            if m.issym(): links.add(str(p))
        assert len(tops) == 1
        top = next(iter(tops))
        for m in members:
            p = PurePosixPath(m.name)
            assert all(str(parent) not in links for parent in p.parents)
            if m.issym():
                link = PurePosixPath(m.linkname)
                assert not link.is_absolute() and '\\' not in m.linkname and ':' not in m.linkname
                resolved = os.path.normpath(str(p.parent / link)).replace('\\', '/')
                assert resolved.startswith(top + '/') and '/..' not in resolved
        for m in members:
            out = root / m.name
            out.parent.mkdir(parents=True, exist_ok=True)
            if m.isdir(): out.mkdir(exist_ok=True)
            elif m.isfile():
                with tf.extractfile(m) as src, open(out, 'xb') as dst: shutil.copyfileobj(src, dst)
                out.chmod(m.mode & 0o755)
        for m in members:
            if m.issym(): os.symlink(m.linkname, root / m.name)
        home = root / top
        assert (home / 'bin/java').is_file() and (home / 'bin/javac').is_file()
        print(home.as_posix())
except Exception as e:
    sys.exit('归档不安全或布局无效: %s' % e)
PY
}

java_dl_url() {
  local url=$1 dest=$2
  case "$url" in
    https://*) ;;
    *) pm_warn "拒绝非 HTTPS 下载地址: $url"; return 1 ;;
  esac
  rm -f -- "$dest"
  pm_info "下载 JDK: $url"
  case "$url" in
    *github.com/*) pm_github_dl "$url" "$dest" ;;
    *) pm_download "$url" "$dest" ;;
  esac
}

# 下载 → SHA256 校验 → 安全解包 → java/javac 版本与架构验证，全部通过才写入 VERIFIED_HOME。
# SHA256 不符或校验器异常一律拒绝解压安装。
java_try_url_sum() {
  local url=$1 sum=$2 label=$3 home extract_dir
  [[ "$sum" =~ ^[0-9a-fA-F]{64}$ ]] || { pm_warn "[$label] 缺少合法 SHA256 摘要，拒绝安装"; return 1; }
  sum=${sum,,}
  java_dl_url "$url" "$WORK/jdk.tar.gz" || return 1
  if ! pm_sha256_ok "$WORK/jdk.tar.gz" "$sum"; then
    rm -f -- "$WORK/jdk.tar.gz"
    pm_warn "[$label] SHA256 校验失败，拒绝解压该来源文件"
    return 1
  fi
  extract_dir="$WORK/unpack-${label}-$$"
  if ! home=$(java_extract "$extract_dir"); then
    rm -rf -- "$extract_dir"
    pm_warn "[$label] 归档解包失败"
    return 1
  fi
  if ! java_validate "$home" "$MAJOR"; then
    rm -rf -- "$extract_dir"
    pm_warn "[$label] JDK 运行验证失败（版本/架构不匹配或无法执行）"
    return 1
  fi
  VERIFIED_HOME=$home
  SOURCE_USED=$label
  return 0
}

main() {
  MAJOR=${PANEL_PARAM_JAVA_MAJOR-21}
  local set_default=${PANEL_PARAM_SET_DEFAULT-1}
  java_major_ok "$MAJOR" || { java_fail 'Java 大版本无效（8-99 整数）'; return 1; }
  [[ "$set_default" == 0 || "$set_default" == 1 ]] || { java_fail 'set_default 仅支持 0/1'; return 1; }
  MAJOR=$((10#$MAJOR))
  java_init || return 1
  local target="$ROOT/jdk-$MAJOR" previous='' verified=''
  case "$target" in "$ROOT"/jdk-*) ;; *) pm_die '目标安装路径异常' ;; esac
  if [[ -e "$target" || -L "$target" ]]; then
    java_owned "$target" || { java_fail '目标目录不属于面板托管，拒绝替换'; return 1; }
  fi
  if java_owned "$target" && java_validate "$target" "$MAJOR"; then
    SOURCE_USED=existing
    verified=1
  else
    VERIFIED_HOME=''
    SOURCE_USED=''
    local api_os_list='linux' os_kind name sum link region url urls=''
    if [[ "$(pm_libc)" == musl ]]; then api_os_list='alpine-linux linux'; fi
    local meta_ok=''
    for os_kind in $api_os_list; do
      if java_adoptium_meta "$MAJOR" "$VENDOR" "$os_kind"; then
        meta_ok=1
        META_OS_KIND=$os_kind
        break
      fi
    done
    region=$(pm_region)
    if [[ -n "$meta_ok" ]]; then
      name=$(cat "$WORK/pkg-name")
      sum=$(cat "$WORK/checksum")
      link=$(cat "$WORK/pkg-link")
      # 海外严格只用 Adoptium 官方 Release 地址；国内先 TUNA 镜像再回退官方 link。
      if [[ "$region" == cn ]]; then
        urls="https://mirrors.tuna.tsinghua.edu.cn/Adoptium/${MAJOR}/jdk/${VENDOR}/linux/${name} $link"
      else
        urls="$link"
      fi
      local idx=0 u
      for u in $urls; do
        idx=$((idx + 1))
        if java_try_url_sum "$u" "$sum" "adoptium-${idx}"; then verified=1; break; fi
      done
    else
      pm_warn 'Adoptium 官方版本元数据接口不可达，尝试兜底来源'
      if [[ "$region" == cn ]]; then
        if java_huawei_fallback; then
          url=$(cat "$WORK/fallback-url")
          sum=$(cat "$WORK/fallback-sum")
          java_try_url_sum "$url" "$sum" huawei && verified=1
        fi
      fi
    fi
    if [[ -z "$verified" ]]; then
      java_fail "所有下载/校验来源失败，Java $MAJOR 未安装（旧目录保持不变）"
      return 1
    fi
    # set_default=0 时绝不触碰系统默认：若目标恰为现有默认则拒绝覆盖。
    if [[ "$set_default" == 0 && "$(java_current)" == "$MAJOR" ]]; then
      java_fail '目标是现有默认版本；set_default=0 下拒绝替换'
      return 1
    fi
    printf 'protocol=1\n' > "$VERIFIED_HOME/.panel-managed"
    chmod 0755 "$ROOT"
    # VERIFIED_HOME 位于 $ROOT 下临时目录（同一文件系统），mv 为原子替换；旧目录先备份可回滚。
    if [[ -d "$target" ]]; then
      previous="$WORK/previous-jdk"
      mv -- "$target" "$previous" || { java_fail '备份旧 JDK 目录失败'; return 1; }
    fi
    if ! mv -- "$VERIFIED_HOME" "$target"; then
      [[ -z "$previous" ]] || mv -- "$previous" "$target"
      java_fail '写入正式安装目录失败，已恢复原目录'
      return 1
    fi
    if ! java_validate "$target" "$MAJOR"; then
      rm -rf -- "$target"
      [[ -z "$previous" ]] || mv -- "$previous" "$target"
      java_fail '正式路径运行验证失败，已恢复旧目录'
      return 1
    fi
  fi

  if [[ "$set_default" == 1 ]]; then
    if ! java_switch "$MAJOR"; then
      if [[ -n "$previous" ]]; then rm -rf -- "$target"; mv -- "$previous" "$target"; fi
      java_fail '切换系统默认 Java 失败'
      return 1
    fi
  fi
  mkdir -p -- "$MARK_DIR" 2>/dev/null || true
  printf 'major=%s source=%s\n' "$MAJOR" "$SOURCE_USED" > "$MARK_DIR/hanyuxin-java-$MAJOR.installed" 2>/dev/null || true
  JAVA_HOME="$target" "$target/bin/java" -version 2>&1 | head -n 2 || true
  printf '完成: Java %s，来源 %s，目录 %s，设默认=%s\n' "$MAJOR" "$SOURCE_USED" "$target" "$set_default"
  pm_emit_info "" "" "" "" "" "$target"
}

main "$@"
