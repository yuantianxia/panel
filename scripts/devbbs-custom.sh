#!/usr/bin/env bash
# DevBBS 论坛（面板定制款）：Docker 一键部署（React 18 + Go/Gin + MySQL，单端口页面+API+RSS）。
# 与官方 devbbs 应用的差异：支持品牌参数（站点名/品牌图标/品牌主色），安装时通过环境变量
# 自动初始化站点设置，装完直接登录使用，无需 /install 安装向导；品牌后续也可在论坛后台改。
# 镜像 docker.cnb.cool/hanyuxin/bbs（CNB 源制品库原地址）。
# 支持 Debian/Ubuntu、RHEL/CentOS/Rocky/Alma/Fedora、openEuler/Anolis、openSUSE、Arch 等发行版；
# 非 amd64 主机经 qemu binfmt 运行 linux/amd64 应用镜像（内置 MySQL 保持原生架构）。
# 数据库双模式：bundled=内置 MySQL 8.4 容器（可发布 127.0.0.1 端口给面板「数据库」托管）
# external=外接 MySQL（面板数据库管理托管的实例直接填 127.0.0.1 即可，库不存在自动创建）。
# 首次启动后论坛会把数据库配置落盘到数据目录 data/config.json 且优先级高于环境变量，
# 因此检测到数据库参数变化时会移除该文件并按新参数重建容器，走自动初始化/自愈路径。
# 动作：install 安装或按新参数重建 / upgrade 按当前配置拉新镜像重建 /
#       start|stop|restart 启停 / uninstall 删容器与网络（purge_data=1 才删数据）。
# 幂等可重复执行；卸载应用不删容器，残留与清理方式见文末与 catalog 说明。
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

REGISTRY='docker.cnb.cool/hanyuxin/bbs'
DEFAULT_SITE_NAME='开发者社区'
# 内置 MySQL 候选镜像在 prepare_env 中按 pm_region 选择（海外仅用官方 mysql:8.4）
MYSQL_IMAGE_CANDIDATES='mysql:8.4'

fail() { pm_die "$@"; }

# ---------- 1. 参数读取与校验（最前） ----------
read_params() {
  ACTION=${PANEL_PARAM_ACTION:-install}
  PORT=${PANEL_PARAM_PORT:-10099}
  IMAGE_TAG=${PANEL_PARAM_IMAGE_TAG:-panel-custom}
  DB_MODE=${PANEL_PARAM_DB_MODE:-bundled}
  DB_HOST=${PANEL_PARAM_DB_HOST:-}
  DB_PORT=${PANEL_PARAM_DB_PORT:-3306}
  DB_USER=${PANEL_PARAM_DB_USER:-}
  DB_PASSWORD=${PANEL_PARAM_DB_PASSWORD:-}
  DB_NAME=${PANEL_PARAM_DB_NAME:-bbs_forum}
  ADMIN_USER_PARAM=${PANEL_PARAM_ADMIN_USERNAME:-}
  ADMIN_PASS_PARAM=${PANEL_PARAM_ADMIN_PASSWORD:-}
  SITE_NAME_PARAM=${PANEL_PARAM_SITE_NAME:-}
  BRAND_ICON_PARAM=${PANEL_PARAM_BRAND_ICON:-💬}
  BRAND_COLOR_PARAM=${PANEL_PARAM_BRAND_COLOR:-}
  MYSQL_PORT_PARAM=${PANEL_PARAM_MYSQL_PORT:-}
  PURGE_DATA=${PANEL_PARAM_PURGE_DATA:-0}
}

valid_port() { [[ $1 =~ ^[0-9]+$ ]] && [ "$1" -ge 1 ] && [ "$1" -le 65535 ]; }
no_newline() { case $1 in *$'\n'*|*$'\r'*) return 1 ;; esac; return 0; }

validate_params() {
  case $ACTION in
    install|upgrade|start|stop|restart|uninstall) : ;;
    *) fail '参数 action 无效（install/upgrade/start/stop/restart/uninstall）' ;;
  esac
  if [ "$ACTION" = install ]; then
    # 安装参数全量校验；其他动作按状态文件恢复生效配置，不依赖参数
    valid_port "$PORT" || fail '参数 port 无效（1-65535）'
    [[ $IMAGE_TAG =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$ ]] || fail '参数 image_tag 含非法字符'
    case $DB_MODE in
      bundled|external) : ;;
      *) fail '参数 db_mode 只能是 bundled 或 external' ;;
    esac
    valid_port "$DB_PORT" || fail '参数 db_port 无效（1-65535）'
    if [ "$DB_MODE" = external ]; then
      [ -n "$DB_HOST" ] || fail '外接 MySQL 需要填写参数 db_host'
      [ -n "$DB_USER" ] || fail '外接 MySQL 需要填写参数 db_user'
      [ -n "$DB_PASSWORD" ] || fail '外接 MySQL 需要填写参数 db_password'
    fi
    if [ -n "$MYSQL_PORT_PARAM" ]; then
      valid_port "$MYSQL_PORT_PARAM" || fail '参数 mysql_port 无效（1-65535 或留空）'
      if [ "$DB_MODE" = bundled ] && [ "$MYSQL_PORT_PARAM" = "$PORT" ]; then
        fail '参数 mysql_port 不能与论坛端口 port 相同'
      fi
    fi
  fi
  [ -n "$DB_NAME" ] || DB_NAME=bbs_forum
  [[ $DB_NAME =~ ^[A-Za-z0-9_-]{1,64}$ ]] || fail '参数 db_name 只能含字母/数字/下划线/短横线'
  if [ -n "$ADMIN_USER_PARAM" ]; then
    [[ $ADMIN_USER_PARAM =~ ^[A-Za-z0-9_-]{1,32}$ ]] \
      || fail '参数 admin_username 只能含字母/数字/下划线/短横线'
  fi
  if [ -n "$ADMIN_PASS_PARAM" ] && [ "${#ADMIN_PASS_PARAM}" -lt 6 ]; then
    fail '参数 admin_password 至少 6 位'
  fi
  if [ -n "$BRAND_COLOR_PARAM" ]; then
    [[ $BRAND_COLOR_PARAM =~ ^#[0-9a-fA-F]{6}$ ]] \
      || fail '参数 brand_color 格式应为 #RRGGBB（如 #7c3aed），或留空用默认蓝'
  fi
  if [ -n "$BRAND_ICON_PARAM" ] && [ "${#BRAND_ICON_PARAM}" -gt 16 ]; then
    fail '参数 brand_icon 过长（emoji 或单个字符，最长 16 字符）'
  fi
  case $PURGE_DATA in 0|1) : ;; *) fail '参数 purge_data 只能是 0 或 1' ;; esac
  for v in "$DB_HOST" "$DB_USER" "$DB_PASSWORD" "$DB_NAME" \
           "$ADMIN_USER_PARAM" "$ADMIN_PASS_PARAM" "$SITE_NAME_PARAM" \
           "$BRAND_ICON_PARAM" "$BRAND_COLOR_PARAM"; do
    no_newline "$v" || fail '参数值不能包含换行符'
  done
}

# ---------- 2. 环境/架构准备（在全部参数校验之后执行） ----------
prepare_env() {
  if [ "$ACTION" = uninstall ]; then
    return 0
  fi
  export PATH="$PATH:/usr/local/sbin:/usr/sbin:/sbin"
  pm_ensure_tools curl ca-certificates tar gzip python3 openssl sha256sum flock ip \
    || fail '基础工具安装失败'
  if [ "$ACTION" = install ] || [ "$ACTION" = upgrade ] || ! pm_docker_ready; then
    pm_ensure_docker
  fi
  pm_docker_ready || fail 'Docker 守护进程不可用（安装后仍未运行，请检查 docker 服务）'
  if [ "$(pm_region)" = cn ]; then
    MYSQL_IMAGE_CANDIDATES='mysql:8.4 docker.m.daocloud.io/library/mysql:8.4 docker.1ms.run/library/mysql:8.4'
  else
    MYSQL_IMAGE_CANDIDATES='mysql:8.4'
  fi
  if [ "$(pm_arch)" != amd64 ] && [ "$ACTION" != stop ]; then
    pm_info "当前主机架构 $(uname -m) 非 amd64，配置 qemu-x86_64 binfmt 以运行 linux/amd64 论坛镜像"
    pm_ensure_binfmt_amd64 || fail 'qemu binfmt 安装失败'
    [ -e /proc/sys/fs/binfmt_misc/qemu-x86_64 ] \
      || fail 'qemu-x86_64 binfmt_misc 未注册成功，无法在当前架构运行 amd64 论坛镜像'
  fi
}

# ---------- 3. 并发防护 + 路径常量 ----------
setup_paths() {
NAME=${PANEL_APP_NAME:-}
[[ $NAME =~ ^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$ ]] || fail '实例名非法（PANEL_APP_NAME 缺失或格式不对）'
BASE_DIR=${DEVBBS_BASE_DIR:-/opt/hanyuxin-devbbs-custom}
LOCK_FILE=${DEVBBS_LOCK_FILE:-/run/lock/hanyuxin-devbbs-custom.lock}
mkdir -p -- "$(dirname "$LOCK_FILE")" 2>/dev/null || true
exec 9>"$LOCK_FILE"
flock -n 9 || fail '其他 DevBBS 定制款安装/管理任务正在执行'
DIR="$BASE_DIR/$NAME"
STATE="$DIR/state.env"
DATA_DIR="$DIR/data"
APP_C="devbbs-custom-$NAME"
MYSQL_C="devbbs-custom-$NAME-mysql"
NET="devbbs-custom-$NAME-net"
MYSQL_VOL="devbbs-custom-$NAME-mysql-data"
WORK=$(mktemp -d /tmp/hanyuxin-devbbs-custom.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
}
# ---------- 4. 通用小工具 ----------
state_get() { # $1=键；缺失返回 1
  [ -f "$STATE" ] || return 1
  local line
  while IFS= read -r line || [ -n "$line" ]; do
    line=${line%$'\r'}
    case $line in "$1="*) printf '%s' "${line#*=}"; return 0 ;; esac
  done < "$STATE"
  return 1
}

gen_secret() { # $1=字节数 → 2 倍长度 hex
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex "$1"
  else
    od -An -N "$1" -tx1 /dev/urandom | tr -d ' \n'; printf '\n'
  fi
}

c_exists() { docker container inspect "$1" >/dev/null 2>&1; }
c_running() { docker ps --filter "name=^/$1$" | grep -qF "$1"; }

port_free() { # 全新容器绑定前的预检；重建场景交给 docker 自己报冲突
  command -v ss >/dev/null || return 0
  local hit who
  hit=$(ss -tlnpH "sport = :$1" 2>/dev/null) || hit=''
  [ -z "$hit" ] && return 0
  who=$(printf '%s\n' "$hit" | grep -oE '"[^"]+",pid=[0-9]+' | sed 's/^"//;s/",pid=/(pid=/;s/$/)/' | sort -u | tr '\n' ' ' || true)
  who=${who% }
  if [ -n "$who" ]; then
    fail "端口 $1 已被进程 $who 监听，请先停用占用进程或换个端口"
  fi
  fail "端口 $1 已被其他进程监听，请先停用占用进程或换个端口"
}

open_firewall() {
  pm_open_ports "$1"
  pm_selinux_port http_port_t "$1" || true
  echo "==> 已在活动防火墙放行 $1/tcp（若有）；云服务器请自行在安全组放行 $1/tcp"
}

pull_image() { # $@=候选镜像 → 成功输出镜像引用（进度走 stderr，避免污染命令替换）
  local img
  for img in "$@"; do
    echo "==> 尝试拉取镜像: $img" >&2
    if docker pull "$img" >/dev/null 2>&1; then
      printf '%s\n' "$img"
      return 0
    fi
    echo '    拉取失败，尝试下一来源' >&2
  done
  return 1
}

pull_bbs_image() { # 论坛镜像固定拉取 linux/amd64（arm64 主机走 qemu；MySQL 仍按原生架构拉取）
  if docker pull --platform linux/amd64 "$1" >/dev/null 2>&1; then return 0; fi
  if [ "$(pm_arch)" = amd64 ]; then docker pull "$1" >/dev/null 2>&1; else return 1; fi
}

wait_mysql() {
  local i
  echo '==> 等待 MySQL 就绪（首次初始化约需几十秒）…'
  for i in $(seq 1 60); do
    if docker exec -e MYSQL_PWD="$MYSQL_PASSWORD" "$MYSQL_C" \
         mysqladmin ping -h 127.0.0.1 --silent >/dev/null 2>&1; then
      echo '==> MySQL 已就绪'
      return 0
    fi
    sleep 2
  done
  fail "MySQL 120 秒未就绪；查看日志: docker logs $MYSQL_C"
}

wait_app() {
  local i code
  for i in $(seq 1 40); do
    code=$(curl --noproxy '*' -s -o /dev/null -w '%{http_code}' \
             --max-time 3 "http://127.0.0.1:$PORT/" 2>/dev/null || true)
    if [ -n "$code" ] && [ "$code" != "000" ]; then
      echo "==> 论坛 HTTP 已就绪（端口 $PORT）"
      return 0
    fi
    sleep 2
  done
  fail "论坛端口 $PORT 在 80 秒内未就绪；查看日志: docker logs $APP_C"
}

write_info() { # $1=url $2=user $3=pass $4=ports
  pm_emit_info "$1" "$2" "$3" "$4" "" "$DIR"
}

db_json_matches() { # 数据目录 config.json 的库配置是否与当前生效参数一致
  [ -f "$DATA_DIR/config.json" ] || return 1
  CJ_PATH="$DATA_DIR/config.json" \
  CJ_HOST="$DB_HOST_EFF" CJ_PORT="$DB_PORT" CJ_USER="$DB_USER_EFF" \
  CJ_PASS="$DB_PASSWORD_EFF" CJ_NAME="$DB_NAME" \
  python3 - <<'PY'
import json, os, sys
try:
    with open(os.environ['CJ_PATH']) as f:
        d = json.load(f)
    same = (d.get('db_host') == os.environ['CJ_HOST']
            and d.get('db_port') == os.environ['CJ_PORT']
            and d.get('db_user') == os.environ['CJ_USER']
            and d.get('db_password') == os.environ['CJ_PASS']
            and d.get('db_name') == os.environ['CJ_NAME'])
    sys.exit(0 if same else 1)
except Exception:
    sys.exit(1)
PY
}

recover_from_docker() { # 状态文件丢失但容器还在：从容器环境恢复凭据类字段
  echo '==> 状态文件缺失，尝试从现有容器恢复凭据'
  docker inspect "$APP_C" >"$WORK/app.json" 2>/dev/null || true
  docker inspect "$MYSQL_C" >"$WORK/mysql.json" 2>/dev/null || true
  RECOVERED=$(DEVBBS_WORK="$WORK" python3 - <<'PY'
import json, os
out = {}
try:
    with open(os.path.join(os.environ['DEVBBS_WORK'], 'app.json')) as f:
        c = json.load(f)[0]
    env = {}
    for e in c.get('Config', {}).get('Env') or []:
        if '=' in e:
            k, v = e.split('=', 1)
            env[k] = v
    for k in ('BBS_ADMIN_USERNAME', 'BBS_ADMIN_PASSWORD', 'BBS_SITE_NAME',
              'BBS_BRAND_ICON', 'BBS_BRAND_COLOR'):
        if env.get(k):
            out[k] = env[k]
except Exception:
    pass
try:
    with open(os.path.join(os.environ['DEVBBS_WORK'], 'mysql.json')) as f:
        c = json.load(f)[0]
    out['MYSQL_IMAGE'] = c.get('Config', {}).get('Image', '')
    for e in c.get('Config', {}).get('Env') or []:
        if e.startswith('MYSQL_ROOT_PASSWORD='):
            out['MYSQL_ROOT_PASSWORD'] = e.split('=', 1)[1]
except Exception:
    pass
for k in sorted(out):
    if out[k]:
        print('%s=%s' % (k, out[k]))
PY
) || RECOVERED=''
while IFS= read -r line; do
  [ -n "$line" ] || continue
  case $line in
    BBS_ADMIN_USERNAME=*) ADMIN_USER=${line#BBS_ADMIN_USERNAME=} ;;
    BBS_ADMIN_PASSWORD=*) ADMIN_PASS=${line#BBS_ADMIN_PASSWORD=} ;;
    BBS_SITE_NAME=*)      SITE_NAME=${line#BBS_SITE_NAME=} ;;
    BBS_BRAND_ICON=*)     BRAND_ICON=${line#BBS_BRAND_ICON=} ;;
    BBS_BRAND_COLOR=*)    BRAND_COLOR=${line#BBS_BRAND_COLOR=} ;;
    MYSQL_ROOT_PASSWORD=*) MYSQL_PASSWORD=${line#MYSQL_ROOT_PASSWORD=} ;;
    MYSQL_IMAGE=*)        MYSQL_IMAGE=${line#MYSQL_IMAGE=} ;;
  esac
done <<EOF
$RECOVERED
EOF
}

save_state() {
  local tmp="$STATE.tmp"
  {
    printf 'PORT=%s\n' "$PORT"
    printf 'IMAGE_TAG=%s\n' "$IMAGE_TAG"
    printf 'DB_MODE=%s\n' "$DB_MODE"
    printf 'DB_HOST=%s\n' "$DB_HOST_EFF"
    printf 'DB_PORT=%s\n' "$DB_PORT"
    printf 'DB_USER=%s\n' "$DB_USER_EFF"
    printf 'DB_PASSWORD=%s\n' "$DB_PASSWORD_EFF"
    printf 'DB_NAME=%s\n' "$DB_NAME"
    printf 'ADMIN_USER=%s\n' "$ADMIN_USER"
    printf 'ADMIN_PASSWORD=%s\n' "$ADMIN_PASS"
    printf 'SITE_NAME=%s\n' "$SITE_NAME"
    printf 'BRAND_ICON=%s\n' "$BRAND_ICON"
    printf 'BRAND_COLOR=%s\n' "$BRAND_COLOR"
    printf 'MYSQL_PORT=%s\n' "$MYSQL_PORT"
    printf 'MYSQL_PASSWORD=%s\n' "$MYSQL_PASSWORD"
    printf 'MYSQL_IMAGE=%s\n' "$MYSQL_IMAGE"
    printf 'CONFIG_HASH=%s\n' "$APP_HASH"
  } > "$tmp"
  chmod 600 "$tmp"
  mv -f "$tmp" "$STATE"
}

create_mysql() {
  local a=(docker run -d --name "$MYSQL_C" --restart unless-stopped
           --network "$NET"
           --env MYSQL_ROOT_PASSWORD="$MYSQL_PASSWORD"
           --env MYSQL_DATABASE="$DB_NAME"
           --volume "$MYSQL_VOL:/var/lib/mysql")
  [ -n "$MYSQL_PORT" ] && a+=(--publish "127.0.0.1:$MYSQL_PORT:3306")
  a+=("$MYSQL_IMAGE" --character-set-server=utf8mb4 --collation-server=utf8mb4_unicode_ci)
  echo "==> 创建 MySQL 容器 $MYSQL_C"
  "${a[@]}" >/dev/null
}

create_app() {
  echo "==> 创建论坛容器 $APP_C"
  local a=(docker run -d --name "$APP_C" --restart unless-stopped --platform linux/amd64)
  if [ "$DB_MODE" = bundled ]; then
    a+=(--network "$NET"
        --publish "$PORT:10099"
        --env BBS_TRUSTED_PROXIES='10.0.0.0/8,172.16.0.0/12,192.168.0.0/16')
  else
    a+=(--network host
        --env BBS_PORT="$PORT"
        --env BBS_TRUSTED_PROXIES='127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16')
  fi
  a+=(--env BBS_DB_HOST="$DB_HOST_EFF"
      --env BBS_DB_PORT="$DB_PORT"
      --env BBS_DB_USER="$DB_USER_EFF"
      --env BBS_DB_PASSWORD="$DB_PASSWORD_EFF"
      --env BBS_DB_NAME="$DB_NAME"
      --env BBS_SITE_NAME="$SITE_NAME"
      --env BBS_BRAND_ICON="$BRAND_ICON"
      --env BBS_BRAND_COLOR="$BRAND_COLOR"
      --env BBS_ADMIN_USERNAME="$ADMIN_USER"
      --env BBS_ADMIN_PASSWORD="$ADMIN_PASS"
      --env TZ=Asia/Shanghai
      --volume "$DATA_DIR:/app/data"
      --label "hanyuxin-devbbs-custom.instance=$NAME"
      "$IMAGE")
  "${a[@]}" >/dev/null
}

show_usage_hints() {
  echo "==> 完成: 论坛定制款运行中，访问 http://127.0.0.1:$PORT （公网用 服务器IP:$PORT）"
  echo "    管理员: $ADMIN_USER （密码见商店「登录信息」；管理员/品牌参数仅在首次初始化空库时生效）"
  echo '    品牌调整: 站点名/Logo 图标/主色可在论坛后台「运营后台 → 系统设置」随时修改'
  echo '    面板管理指引:'
  echo "    - 绑定域名/HTTPS: 面板「网站」新建反向代理站点，目标 http://127.0.0.1:$PORT"
  if [ "$DB_MODE" = bundled ]; then
    if [ -n "$MYSQL_PORT" ]; then
      echo "    - 数据库托管: 面板「数据库」添加 MySQL 127.0.0.1:$MYSQL_PORT （root，密码在 $STATE）"
    else
      echo "    - 内置 MySQL 未发布宿主机端口；如需面板「数据库」接管，重跑本应用填写 mysql_port"
    fi
    echo "    - 切换数据库: 数据库参数改为 external 并填写外接信息后，重跑本应用（install）"
  else
    echo "    - 切换数据库: 修改数据库参数（db_mode/db_host 等）后重跑本应用（install）"
  fi
  echo '    - 升级版本: 重跑本应用（upgrade 动作按当前配置拉取最新镜像）'
  echo '    - 卸载: uninstall 动作删容器与网络；purge_data=1 才会删除数据卷与状态目录'
}

# ---------- 5. 动作实现 ----------
do_install() {
  mkdir -p "$DIR" "$DATA_DIR"

  # 凭据类字段：状态文件优先（参数仅在首次初始化空库时生效），丢失则从容器恢复
  ADMIN_USER=${ADMIN_USER_PARAM:-admin}
  ADMIN_PASS=$ADMIN_PASS_PARAM
  SITE_NAME=${SITE_NAME_PARAM:-$DEFAULT_SITE_NAME}
  BRAND_ICON=$BRAND_ICON_PARAM
  BRAND_COLOR=$BRAND_COLOR_PARAM
  MYSQL_PASSWORD=''
  MYSQL_IMAGE=''
  if [ -f "$STATE" ]; then
    v=$(state_get ADMIN_USER || true); [ -n "$v" ] && ADMIN_USER=$v
    v=$(state_get ADMIN_PASSWORD || true); [ -n "$v" ] && ADMIN_PASS=$v
    v=$(state_get SITE_NAME || true); [ -n "$v" ] && SITE_NAME=$v
    v=$(state_get BRAND_ICON || true); [ -n "$v" ] && BRAND_ICON=$v
    v=$(state_get BRAND_COLOR || true); [ -n "$v" ] && BRAND_COLOR=$v
    v=$(state_get MYSQL_PASSWORD || true); [ -n "$v" ] && MYSQL_PASSWORD=$v
    v=$(state_get MYSQL_IMAGE || true); [ -n "$v" ] && MYSQL_IMAGE=$v
  elif c_exists "$APP_C"; then
    recover_from_docker
  fi
  if [ -z "$ADMIN_PASS" ]; then
    ADMIN_PASS=$(gen_secret 8)
    echo '==> 已自动生成管理员密码（见商店「登录信息」）'
  fi
  MYSQL_PORT=$MYSQL_PORT_PARAM

  # 生效的数据库连接（bundled 用内置容器，external 用参数原值）
  DB_HOST_EFF=$DB_HOST
  DB_USER_EFF=$DB_USER
  DB_PASSWORD_EFF=$DB_PASSWORD
  if [ "$DB_MODE" = bundled ]; then
    if [ -z "$MYSQL_PASSWORD" ]; then
      MYSQL_PASSWORD=$(gen_secret 12)
      echo '==> 已生成内置 MySQL root 密码（保存于状态文件，供面板「数据库」托管）'
    fi
    if [ -z "$MYSQL_IMAGE" ]; then
      MYSQL_IMAGE=$(pull_image $MYSQL_IMAGE_CANDIDATES) \
        || fail 'MySQL 镜像全部来源拉取失败（可为 Docker 配置镜像加速后重试）'
    fi
    DB_HOST_EFF=$MYSQL_C
    DB_USER_EFF=root
    DB_PASSWORD_EFF=$MYSQL_PASSWORD
  fi

  APP_HASH=$(printf '%s\n' 'devbbs-custom-state-v1' \
    "port=$PORT" "image=$IMAGE_TAG" "dbmode=$DB_MODE" \
    "dbhost=$DB_HOST_EFF" "dbport=$DB_PORT" "dbuser=$DB_USER_EFF" \
    "dbpass=$DB_PASSWORD_EFF" "dbname=$DB_NAME" \
    "admin=$ADMIN_USER" "adminpass=$ADMIN_PASS" "site=$SITE_NAME" \
    "brandicon=$BRAND_ICON" "brandcolor=$BRAND_COLOR" \
    | sha256sum | cut -d' ' -f1)

  # bundled：网络 + MySQL 容器（发布端口变化时原地重建，数据卷保留）
  if [ "$DB_MODE" = bundled ]; then
    docker network inspect "$NET" >/dev/null 2>&1 || docker network create "$NET" >/dev/null
    if c_exists "$MYSQL_C"; then
      v=$(state_get MYSQL_PORT || true)
      if [ "$v" != "$MYSQL_PORT" ]; then
        echo '==> MySQL 发布端口配置变化，重建 MySQL 容器（数据卷保留）'
        docker rm -f "$MYSQL_C" >/dev/null
        create_mysql
      elif ! c_running "$MYSQL_C"; then
        docker start "$MYSQL_C" >/dev/null
      fi
    else
      if docker volume inspect "$MYSQL_VOL" >/dev/null 2>&1; then
        fail "MySQL 数据卷 $MYSQL_VOL 已存在但容器与状态文件均缺失（root 密码无法恢复）。确认可丢弃该库数据后执行: docker volume rm $MYSQL_VOL，再重跑 install"
      fi
      [ -z "$MYSQL_PORT" ] || port_free "$MYSQL_PORT"
      create_mysql
    fi
    wait_mysql
  fi

  # 论坛镜像
  echo "==> 拉取论坛镜像 $REGISTRY:$IMAGE_TAG"
  pull_bbs_image "$REGISTRY:$IMAGE_TAG" \
    || fail "论坛镜像拉取失败: docker pull $REGISTRY:$IMAGE_TAG（检查网络后重试）"
  IMAGE="$REGISTRY:$IMAGE_TAG"

  # 数据库参数变化 → 移除落盘配置，让论坛按新库重新初始化/自愈
  if [ -f "$DATA_DIR/config.json" ] && ! db_json_matches; then
    rm -f "$DATA_DIR/config.json"
    echo '==> 数据库配置有变化: 已移除 data/config.json，论坛将连接新数据库'
    echo '    （新库为空时自动建表并用原管理员重新初始化；所有登录会话将失效）'
  fi

  # 论坛容器：缺失则建，配置变化则重建，否则确保运行
  if c_exists "$APP_C"; then
    if [ "$(state_get CONFIG_HASH || true)" != "$APP_HASH" ]; then
      echo '==> 配置有变化，重建论坛容器'
      docker rm -f "$APP_C" >/dev/null
      create_app
    elif ! c_running "$APP_C"; then
      docker start "$APP_C" >/dev/null
    else
      echo '==> 配置未变化且容器运行中，跳过重建'
    fi
  else
    port_free "$PORT"
    create_app
  fi

  open_firewall "$PORT"
  save_state
  wait_app
  write_info "http://127.0.0.1:$PORT" "$ADMIN_USER" "$ADMIN_PASS" "$PORT"
  show_usage_hints
}

load_state_config() { # upgrade/start 等动作从状态文件恢复全部生效配置
  [ -f "$STATE" ] || fail '尚未安装（先用 install 动作安装）'
  PORT=$(state_get PORT || true); valid_port "$PORT" || fail '状态文件损坏（PORT 缺失），请卸载后重装'
  IMAGE_TAG=$(state_get IMAGE_TAG || true); [ -n "$IMAGE_TAG" ] || fail '状态文件损坏（IMAGE_TAG 缺失）'
  DB_MODE=$(state_get DB_MODE || true); [ -n "$DB_MODE" ] || fail '状态文件损坏（DB_MODE 缺失）'
  DB_PORT=$(state_get DB_PORT || true)
  DB_NAME=$(state_get DB_NAME || true)
  ADMIN_USER=$(state_get ADMIN_USER || true)
  ADMIN_PASS=$(state_get ADMIN_PASSWORD || true)
  SITE_NAME=$(state_get SITE_NAME || true)
  BRAND_ICON=$(state_get BRAND_ICON || true)
  BRAND_COLOR=$(state_get BRAND_COLOR || true)
  MYSQL_PORT=$(state_get MYSQL_PORT || true)
  MYSQL_PASSWORD=$(state_get MYSQL_PASSWORD || true)
  MYSQL_IMAGE=$(state_get MYSQL_IMAGE || true)
  DB_HOST_EFF=$(state_get DB_HOST || true)
  DB_USER_EFF=$(state_get DB_USER || true)
  DB_PASSWORD_EFF=$(state_get DB_PASSWORD || true)
  APP_HASH=$(state_get CONFIG_HASH || true)
}

do_upgrade() {
  load_state_config
  c_exists "$APP_C" || fail "容器 $APP_C 不存在，请用 install 动作重建"
  echo "==> 拉取论坛镜像 $REGISTRY:$IMAGE_TAG"
  pull_bbs_image "$REGISTRY:$IMAGE_TAG" \
    || fail "论坛镜像拉取失败: docker pull $REGISTRY:$IMAGE_TAG"
  IMAGE="$REGISTRY:$IMAGE_TAG"
  docker rm -f "$APP_C" >/dev/null
  create_app
  save_state
  wait_app
  write_info "http://127.0.0.1:$PORT" "$ADMIN_USER" "$ADMIN_PASS" "$PORT"
  echo "==> 完成: 已按镜像 $IMAGE 重建并保持原配置与数据"
}

do_start() {
  load_state_config
  if [ "$DB_MODE" = bundled ]; then
    c_exists "$MYSQL_C" || fail "MySQL 容器 $MYSQL_C 不存在，请用 install 动作重建"
    c_running "$MYSQL_C" || docker start "$MYSQL_C" >/dev/null
    wait_mysql
  fi
  c_exists "$APP_C" || fail "论坛容器 $APP_C 不存在，请用 install 动作重建"
  c_running "$APP_C" || docker start "$APP_C" >/dev/null
  wait_app
  write_info "http://127.0.0.1:$PORT" "$ADMIN_USER" "$ADMIN_PASS" "$PORT"
  echo '==> 完成: 论坛定制款已启动'
}

do_stop() {
  local stopped=0
  if c_exists "$APP_C"; then docker stop "$APP_C" >/dev/null; stopped=1; fi
  if c_exists "$MYSQL_C"; then docker stop "$MYSQL_C" >/dev/null; stopped=1; fi
  [ "$stopped" = 1 ] || fail '未发现已安装的容器（先用 install 动作安装）'
  echo '==> 完成: 已停止（数据保留；手动 stop 后重启服务器不会自动拉起，start 动作可再启动）'
}

do_restart() {
  do_stop
  do_start
}

do_uninstall() {
  local removed=0
  if c_exists "$APP_C"; then docker rm -f "$APP_C" >/dev/null; removed=1; fi
  if c_exists "$MYSQL_C"; then docker rm -f "$MYSQL_C" >/dev/null; removed=1; fi
  if docker network inspect "$NET" >/dev/null 2>&1; then docker network rm "$NET" >/dev/null || true; fi
  [ "$removed" = 1 ] || echo '==> 未发现已安装的容器（可能已卸载）'
  if [ "$PURGE_DATA" = 1 ]; then
    docker volume rm "$MYSQL_VOL" >/dev/null 2>&1 || true
    rm -rf -- "$DIR"
    echo '==> 完成: 已卸载并删除全部数据（容器/网络/MySQL 数据卷/状态目录）'
  else
    echo '==> 完成: 已卸载容器与网络，数据保留:'
    echo "    - 论坛数据目录: $DIR"
    echo "    - MySQL 数据卷: $MYSQL_VOL"
    echo '    彻底删除: 重跑本应用，动作选 uninstall 并把 purge_data 设为 1'
  fi
}

main() {
  read_params
  validate_params
  [ "$(id -u)" = 0 ] || fail '需要 root（面板安装任务以 root 执行）'
  setup_paths
  prepare_env

  case $ACTION in
    install)   do_install ;;
    upgrade)   do_upgrade ;;
    start)     do_start ;;
    stop)      do_stop ;;
    restart)   do_restart ;;
    uninstall) do_uninstall ;;
  esac
}

main "$@"
