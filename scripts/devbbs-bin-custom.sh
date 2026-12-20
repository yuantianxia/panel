#!/bin/bash
# DevBBS 论坛（面板定制款）：二进制一键部署（无需 Docker，systemd 托管）。
# 与官方 devbbs-bin 应用的差异：支持品牌参数（站点名/品牌图标/品牌主色），安装时通过
# 环境变量自动初始化站点设置，装完直接登录使用；品牌后续也可在论坛后台改。
# 从 CNB Release 下载官方部署包 bbs-<版本>-linux-amd64.tar.gz（内含 bbs-backend 与 static/），
# 版本需 ≥ v1.1.0-c 才支持品牌参数（更早版本会忽略品牌参数）；SHA256 用官方 .sha256 附件强校验。
# 仅支持 x86_64；数据库为外接 MySQL（必填，面板「数据库」托管的实例直接填 127.0.0.1，
# 库不存在自动创建，账号需有建库权限）。服务以系统用户 devbbs 运行，
# 单元名 devbbs-custom-<实例>，程序目录 /opt/hanyuxin-devbbs-bin-custom/<实例>（数据在其 data/ 子目录）。
# 首次启动后论坛会把数据库配置落盘到 data/config.json 且优先级高于环境变量，
# 因此检测到数据库参数变化时会移除该文件并重启服务，走自动初始化/自愈路径。
# 动作：install 安装或按新参数/新版本重建 / upgrade 按当前版本重新下载文件并重启 /
#       start|stop|restart 启停 / uninstall 删服务单元（purge_data=1 才删程序与数据目录）。
# 幂等可重复执行；日志用 journalctl -u devbbs-custom-<实例> 查看。
set -euo pipefail
umask 077

RELEASE_BASE='https://cnb.cool/hanyuxin/bbs/-/releases/download'
DEFAULT_VERSION='v1.1.0-c'
DEFAULT_SITE_NAME='开发者社区'

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---------- 1. 参数读取与校验（最前） ----------
ACTION=${PANEL_PARAM_ACTION:-install}
PORT=${PANEL_PARAM_PORT:-}
BBS_VERSION=${PANEL_PARAM_BBS_VERSION:-$DEFAULT_VERSION}
DB_HOST=${PANEL_PARAM_DB_HOST:-}
DB_PORT=${PANEL_PARAM_DB_PORT:-3306}
DB_USER=${PANEL_PARAM_DB_USER:-}
DB_PASSWORD=${PANEL_PARAM_DB_PASSWORD:-}
DB_NAME=${PANEL_PARAM_DB_NAME:-bbs_forum}
ADMIN_USER_PARAM=${PANEL_PARAM_ADMIN_USERNAME:-}
ADMIN_PASS_PARAM=${PANEL_PARAM_ADMIN_PASSWORD:-}
SITE_NAME_PARAM=${PANEL_PARAM_SITE_NAME:-}
BRAND_ICON_PARAM=${PANEL_PARAM_BRAND_ICON:-}
BRAND_COLOR_PARAM=${PANEL_PARAM_BRAND_COLOR:-}
PURGE_DATA=${PANEL_PARAM_PURGE_DATA:-0}

valid_port() { [[ $1 =~ ^[0-9]+$ ]] && [ "$1" -ge 1 ] && [ "$1" -le 65535 ]; }
no_newline() { case $1 in *$'\n'*|*$'\r'*) return 1 ;; esac; return 0; }

case $ACTION in
  install|upgrade|start|stop|restart|uninstall) : ;;
  *) fail '参数 action 无效（install/upgrade/start/stop/restart/uninstall）' ;;
esac
if [ "$ACTION" = install ]; then
  # 安装参数全量校验；其他动作按状态文件恢复生效配置，不依赖参数
  valid_port "$PORT" || fail '参数 port 无效（1024-65535；服务以非 root 用户运行，不能绑定 1024 以下端口）'
  [ "$PORT" -ge 1024 ] || fail '参数 port 不能小于 1024（服务以非 root 用户运行）'
  [[ $BBS_VERSION =~ ^v[0-9][A-Za-z0-9._-]{0,31}$ ]] \
    || fail '参数 bbs_version 格式无效（应为 v 开头的发布标签，如 v1.0.1）'
  [ -n "$DB_HOST" ] || fail '需要填写参数 db_host（面板「数据库」托管的实例填 127.0.0.1）'
  [ -n "$DB_USER" ] || fail '需要填写参数 db_user'
  [ -n "$DB_PASSWORD" ] || fail '需要填写参数 db_password'
  valid_port "$DB_PORT" || fail '参数 db_port 无效（1-65535）'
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

# ---------- 2. 工具/环境检查 ----------
for t in curl tar sha256sum flock python3 systemctl; do
  command -v "$t" >/dev/null || fail "缺少工具 $t（请预先安装）"
done
[ -d /run/systemd/system ] || fail '未检测到运行中的 systemd（本脚本用 systemd 托管服务）'
[[ $(uname -m) == x86_64 ]] || fail "官方部署包仅提供 amd64 架构，当前主机 $(uname -m) 不支持"
[ "$(id -u)" = 0 ] || fail '需要 root（面板安装任务以 root 执行）'

# ---------- 3. 并发防护 + 路径常量 ----------
NAME=${PANEL_APP_NAME:-}
[[ $NAME =~ ^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$ ]] || fail '实例名非法（PANEL_APP_NAME 缺失或格式不对）'
exec 9>/run/lock/hanyuxin-devbbs-bin-custom.lock
flock -n 9 || fail '其他 DevBBS 安装/管理任务正在执行'
DIR="/opt/hanyuxin-devbbs-bin-custom/$NAME"
STATE="$DIR/state.env"
DATA_DIR="$DIR/data"
BIN="$DIR/bbs-backend"
STATIC="$DIR/static"
ENV_FILE="$DIR/.env"
SVC="devbbs-custom-$NAME"
UNIT="/etc/systemd/system/$SVC.service"
RUN_USER=devbbs
WORK=$(mktemp -d /tmp/hanyuxin-devbbs-custom.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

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

env_get() { # $1=键 → 从 .env 读值（写侧为双引号转义格式）；缺失返回 1
  [ -f "$ENV_FILE" ] || return 1
  local line v
  while IFS= read -r line || [ -n "$line" ]; do
    line=${line%$'\r'}
    case $line in "$1=\""*)
      v=${line#"$1=\""}; v=${v%\"}
      v=${v//\\\"/\"}; v=${v//\\\\/\\}
      printf '%s' "$v"; return 0 ;;
    esac
  done < "$ENV_FILE"
  return 1
}

gen_secret() { # $1=字节数 → 2 倍长度 hex
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex "$1"
  else
    od -An -N "$1" -tx1 /dev/urandom | tr -d ' \n'; printf '\n'
  fi
}

env_quote() { printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g'; }

svc_active() { systemctl is-active --quiet "$SVC" 2>/dev/null; }

port_free() { # 全新部署绑定前的预检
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
  if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q '^Status: active'; then
    ufw allow "$1/tcp" >/dev/null 2>&1 || true
    echo "==> 已在 ufw 放行端口 $1/tcp"
  elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --permanent --add-port="$1/tcp" >/dev/null 2>&1 || true
    firewall-cmd --add-port="$1/tcp" >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
    echo "==> 已在 firewalld 放行端口 $1/tcp"
  else
    echo "==> 未检测到 ufw/firewalld，跳过本机放行；云服务器请自行在安全组放行 $1/tcp"
  fi
}

write_env_file() { # 写 systemd EnvironmentFile（值双引号包裹并转义 \ 与 "）
  local tmp="$ENV_FILE.tmp"
  {
    printf 'BBS_PORT="%s"\n' "$(env_quote "$PORT")"
    printf 'BBS_DB_HOST="%s"\n' "$(env_quote "$DB_HOST_EFF")"
    printf 'BBS_DB_PORT="%s"\n' "$(env_quote "$DB_PORT")"
    printf 'BBS_DB_USER="%s"\n' "$(env_quote "$DB_USER_EFF")"
    printf 'BBS_DB_PASSWORD="%s"\n' "$(env_quote "$DB_PASSWORD_EFF")"
    printf 'BBS_DB_NAME="%s"\n' "$(env_quote "$DB_NAME")"
    printf 'BBS_SITE_NAME="%s"\n' "$(env_quote "$SITE_NAME")"
    printf 'BBS_BRAND_ICON="%s"\n' "$(env_quote "$BRAND_ICON")"
    printf 'BBS_BRAND_COLOR="%s"\n' "$(env_quote "$BRAND_COLOR")"
    printf 'BBS_ADMIN_USERNAME="%s"\n' "$(env_quote "$ADMIN_USER")"
    printf 'BBS_ADMIN_PASSWORD="%s"\n' "$(env_quote "$ADMIN_PASS")"
    printf 'BBS_VERSION="%s"\n' "$(env_quote "$BBS_VERSION")"
    printf 'BBS_STATIC_DIR="%s"\n' "$(env_quote "$STATIC")"
    printf 'BBS_TRUSTED_PROXIES="%s"\n' "$(env_quote '127.0.0.1,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16')"
    printf 'TZ="%s"\n' 'Asia/Shanghai'
  } > "$tmp"
  chmod 600 "$tmp"
  mv -f "$tmp" "$ENV_FILE"
}

write_unit() { # 写 systemd 单元；返回 0 表示内容有变化
  local tmp="$UNIT.tmp"
  cat > "$tmp" <<UNIT
[Unit]
Description=论坛定制款 (devbbs-custom $NAME)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=$RUN_USER
Group=$RUN_USER
WorkingDirectory=$DIR
EnvironmentFile=$ENV_FILE
ExecStart=$BIN
Restart=on-failure
RestartSec=3
LimitNOFILE=65536
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=full

[Install]
WantedBy=multi-user.target
UNIT
  chmod 644 "$tmp"
  if [ -f "$UNIT" ] && cmp -s "$tmp" "$UNIT"; then
    rm -f "$tmp"
    return 1
  fi
  mv -f "$tmp" "$UNIT"
  systemctl daemon-reload
  return 0
}

write_info() { # $1=url $2=user $3=pass $4=ports（空值键不写）
  [ -n "${PANEL_INFO_FILE:-}" ] || return 0
  DBBIN_INFO_URL=$1 DBBIN_INFO_USER=$2 DBBIN_INFO_PASS=$3 DBBIN_INFO_PORTS=$4 \
  DBBIN_INFO_UNIT="$SVC" DBBIN_INFO_DIR="$DIR" \
  python3 - "$PANEL_INFO_FILE" <<'PY'
import json, os, stat, sys
dst = sys.argv[1]
info = {}
for key, var in (('URL', 'DBBIN_INFO_URL'), ('USER', 'DBBIN_INFO_USER'),
                 ('PASS', 'DBBIN_INFO_PASS'), ('PORTS', 'DBBIN_INFO_PORTS'),
                 ('UNIT', 'DBBIN_INFO_UNIT'), ('DIR', 'DBBIN_INFO_DIR')):
    val = os.environ.get(var, '')
    if val:
        info[key] = val
try:
    fd = os.open(dst, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
except FileExistsError:
    s = os.lstat(dst)
    assert stat.S_ISREG(s.st_mode) and s.st_uid == os.getuid() and s.st_mode & 0o077 == 0
    fd = os.open(dst, os.O_WRONLY | os.O_TRUNC | os.O_NOFOLLOW)
with os.fdopen(fd, 'w') as f:
    json.dump(info, f, ensure_ascii=False)
PY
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

recover_from_env() { # 状态文件丢失但 .env 还在：从中恢复生效配置
  echo '==> 状态文件缺失，尝试从 .env 恢复配置'
  local v
  v=$(env_get BBS_PORT || true); [ -n "$v" ] && PORT=$v
  v=$(env_get BBS_VERSION || true); [ -n "$v" ] && BBS_VERSION=$v
  v=$(env_get BBS_DB_HOST || true); [ -n "$v" ] && DB_HOST_EFF=$v
  v=$(env_get BBS_DB_PORT || true); [ -n "$v" ] && DB_PORT=$v
  v=$(env_get BBS_DB_USER || true); [ -n "$v" ] && DB_USER_EFF=$v
  v=$(env_get BBS_DB_PASSWORD || true); [ -n "$v" ] && DB_PASSWORD_EFF=$v
  v=$(env_get BBS_DB_NAME || true); [ -n "$v" ] && DB_NAME=$v
  v=$(env_get BBS_ADMIN_USERNAME || true); [ -n "$v" ] && ADMIN_USER=$v
  v=$(env_get BBS_ADMIN_PASSWORD || true); [ -n "$v" ] && ADMIN_PASS=$v
  v=$(env_get BBS_SITE_NAME || true); [ -n "$v" ] && SITE_NAME=$v
  v=$(env_get BBS_BRAND_ICON || true); [ -n "$v" ] && BRAND_ICON=$v
  v=$(env_get BBS_BRAND_COLOR || true); [ -n "$v" ] && BRAND_COLOR=$v
  APP_HASH=$(state_get CONFIG_HASH || true)
  valid_port "$PORT" || fail '.env 损坏（BBS_PORT 缺失）；请卸载后重装'
}

download_and_verify() { # $1=版本 → 下载+校验并解包到 $WORK/pkg
  local ver=$1 url="$RELEASE_BASE/$1/bbs-$1-linux-amd64.tar.gz" want got a
  echo "==> 下载论坛 $ver 部署包与官方 .sha256 校验文件"
  curl -fsSL --retry 2 --max-time 60 -o "$WORK/pkg.sha256" "$url.sha256" \
    || fail "官方校验文件下载失败: $url.sha256（确认该版本已发布 Release，定制款需 v1.1.0-c 及以上）"
  want=$(read -r a _ < "$WORK/pkg.sha256"; printf '%s' "$a")
  [[ $want =~ ^[0-9a-fA-F]{64}$ ]] || fail '官方 .sha256 文件格式异常（不是 64 位十六进制摘要）'
  curl -fSL --retry 2 --max-time 600 -o "$WORK/pkg.tar.gz" "$url" \
    || fail "部署包下载失败: $url（检查网络/版本号后重试）"
  got=$(sha256sum "$WORK/pkg.tar.gz" | cut -d' ' -f1)
  [ "$got" = "$want" ] || fail "部署包 SHA256 校验失败: 期望 $want，实得 $got"
  mkdir -p "$WORK/pkg"
  tar -xzf "$WORK/pkg.tar.gz" -C "$WORK/pkg"
  [ -f "$WORK/pkg/bbs-backend" ] && [ -d "$WORK/pkg/static" ] \
    || fail '部署包内容异常（缺少 bbs-backend 或 static/）'
}

replace_files() { # 把解包产物安装到程序目录（root 属主，服务用户可读）
  echo '==> 安装程序文件'
  install -m 0755 "$WORK/pkg/bbs-backend" "$BIN.new"
  mv -f "$BIN.new" "$BIN"
  rm -rf "$STATIC.new"
  cp -r "$WORK/pkg/static" "$STATIC.new"
  rm -rf "$STATIC"
  mv "$STATIC.new" "$STATIC"
  chmod -R a+rX "$STATIC"
}

save_state() {
  local tmp="$STATE.tmp"
  {
    printf 'PORT=%s\n' "$PORT"
    printf 'VERSION=%s\n' "$BBS_VERSION"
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
    printf 'CONFIG_HASH=%s\n' "$APP_HASH"
  } > "$tmp"
  chmod 600 "$tmp"
  mv -f "$tmp" "$STATE"
}

ensure_user() {
  if ! id -u "$RUN_USER" >/dev/null 2>&1; then
    echo "==> 创建系统用户 $RUN_USER"
    useradd --system --no-create-home --home-dir /nonexistent \
      --shell /usr/sbin/nologin "$RUN_USER" \
      || fail "系统用户 $RUN_USER 创建失败"
  fi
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
  fail "论坛端口 $PORT 在 80 秒内未就绪；查看日志: journalctl -u $SVC -n 50 --no-pager"
}

show_usage_hints() {
  echo "==> 完成: 论坛定制款运行中，访问 http://127.0.0.1:$PORT （公网用 服务器IP:$PORT）"
  echo "    管理员: $ADMIN_USER （密码见商店「登录信息」；管理员/品牌参数仅在首次初始化空库时生效）"
  echo '    品牌调整: 站点名/Logo 图标/主色可在论坛后台「运营后台 → 系统设置」随时修改'
  echo '    面板管理指引:'
  echo "    - 绑定域名/HTTPS: 面板「网站」新建反向代理站点，目标 http://127.0.0.1:$PORT"
  echo "    - 数据库托管: 论坛使用外接 MySQL($DB_HOST_EFF:$DB_PORT/$DB_NAME)，可在面板「数据库」添加托管"
  echo '    - 切换数据库/改端口: 修改对应参数后重跑本应用（install）'
  echo "    - 升级版本: 把 bbs_version 参数改成新版本标签后重跑本应用（install）"
  echo "    - 日志: journalctl -u $SVC -f；启停: 面板「服务」或 systemctl $SVC"
  echo '    - 卸载: uninstall 动作删服务单元；purge_data=1 才删除程序与数据目录'
}

# ---------- 5. 动作实现 ----------
do_install() {
  mkdir -p "$DIR" "$DATA_DIR"
  # umask 077 会把目录建成 0700；服务用户需要沿途 x 权限才能 chdir 到 WorkingDirectory
  chmod 0755 "$(dirname "$DIR")" "$DIR"
  ensure_user

  # 状态文件优先恢复凭据类字段（参数仅在首次初始化空库时生效）；状态丢了则从 .env 恢复
  ADMIN_USER=${ADMIN_USER_PARAM:-admin}
  ADMIN_PASS=$ADMIN_PASS_PARAM
  SITE_NAME=${SITE_NAME_PARAM:-$DEFAULT_SITE_NAME}
  BRAND_ICON=$BRAND_ICON_PARAM
  BRAND_COLOR=$BRAND_COLOR_PARAM
  DB_HOST_EFF=$DB_HOST
  DB_USER_EFF=$DB_USER
  DB_PASSWORD_EFF=$DB_PASSWORD
  if [ ! -f "$STATE" ] && [ -f "$ENV_FILE" ] && [ -f "$UNIT" ]; then
    recover_from_env
  elif [ -f "$STATE" ]; then
    v=$(state_get ADMIN_USER || true); [ -n "$v" ] && ADMIN_USER=$v
    v=$(state_get ADMIN_PASSWORD || true); [ -n "$v" ] && ADMIN_PASS=$v
    v=$(state_get SITE_NAME || true); [ -n "$v" ] && SITE_NAME=$v
    v=$(state_get BRAND_ICON || true); [ -n "$v" ] && BRAND_ICON=$v
    v=$(state_get BRAND_COLOR || true); [ -n "$v" ] && BRAND_COLOR=$v
  fi
  if [ -z "$ADMIN_PASS" ]; then
    ADMIN_PASS=$(gen_secret 8)
    echo '==> 已自动生成管理员密码（见商店「登录信息」）'
  fi

  APP_HASH=$(printf '%s\n' 'devbbs-bin-custom-state-v1' \
    "port=$PORT" "version=$BBS_VERSION" \
    "dbhost=$DB_HOST_EFF" "dbport=$DB_PORT" "dbuser=$DB_USER_EFF" \
    "dbpass=$DB_PASSWORD_EFF" "dbname=$DB_NAME" \
    "admin=$ADMIN_USER" "adminpass=$ADMIN_PASS" "site=$SITE_NAME" \
    "brandicon=$BRAND_ICON" "brandcolor=$BRAND_COLOR" \
    | sha256sum | cut -d' ' -f1)

  # 版本变化或程序文件缺失时重新下载替换（root 属主替换前先停服务避免 ETXTBSY）
  local need_restart=0 fresh=1
  if [ -f "$UNIT" ]; then
    fresh=0
    if svc_active && { [ ! -x "$BIN" ] || [ "$BBS_VERSION" != "$(state_get VERSION || true)" ]; }; then
      systemctl stop "$SVC" >/dev/null
    fi
  else
    port_free "$PORT"
  fi
  if [ ! -x "$BIN" ] || [ "$BBS_VERSION" != "$(state_get VERSION || true)" ]; then
    download_and_verify "$BBS_VERSION"
    replace_files
    need_restart=1
  fi
  chown -R "$RUN_USER:$RUN_USER" "$DATA_DIR"

  write_env_file
  local unit_changed=0
  write_unit && unit_changed=1

  # 数据库参数变化 → 移除落盘配置，让论坛按新库重新初始化/自愈
  if [ -f "$DATA_DIR/config.json" ] && ! db_json_matches; then
    rm -f "$DATA_DIR/config.json"
    chown "$RUN_USER:$RUN_USER" "$DATA_DIR" 2>/dev/null || true
    echo '==> 数据库配置有变化: 已移除 data/config.json，论坛将连接新数据库'
    echo '    （新库为空时自动建表并用原管理员重新初始化；所有登录会话将失效）'
    need_restart=1
  fi

  systemctl enable "$SVC" >/dev/null 2>&1 || true
  if [ "$fresh" = 1 ]; then
    echo "==> 启动服务 $SVC"
    systemctl start "$SVC"
  elif [ "$need_restart" = 1 ] || [ "$unit_changed" = 1 ]; then
    echo '==> 配置有变化，重启服务'
    systemctl restart "$SVC"
  elif ! svc_active; then
    echo '==> 服务未运行，启动服务'
    systemctl start "$SVC"
  else
    echo '==> 配置未变化且服务运行中，跳过重启'
  fi

  open_firewall "$PORT"
  save_state
  wait_app
  write_info "http://127.0.0.1:$PORT" "$ADMIN_USER" "$ADMIN_PASS" "$PORT"
  show_usage_hints
}

load_state_config() { # upgrade/start 等动作从状态文件恢复全部生效配置
  if [ -f "$STATE" ]; then
    PORT=$(state_get PORT || true); valid_port "$PORT" || fail '状态文件损坏（PORT 缺失），请卸载后重装'
    BBS_VERSION=$(state_get VERSION || true); [ -n "$BBS_VERSION" ] || fail '状态文件损坏（VERSION 缺失）'
    DB_HOST_EFF=$(state_get DB_HOST || true)
    DB_PORT=$(state_get DB_PORT || true)
    DB_USER_EFF=$(state_get DB_USER || true)
    DB_PASSWORD_EFF=$(state_get DB_PASSWORD || true)
    DB_NAME=$(state_get DB_NAME || true)
    ADMIN_USER=$(state_get ADMIN_USER || true)
    ADMIN_PASS=$(state_get ADMIN_PASSWORD || true)
    SITE_NAME=$(state_get SITE_NAME || true)
    BRAND_ICON=$(state_get BRAND_ICON || true)
    BRAND_COLOR=$(state_get BRAND_COLOR || true)
    APP_HASH=$(state_get CONFIG_HASH || true)
    return 0
  fi
  if [ -f "$ENV_FILE" ] && [ -f "$UNIT" ]; then
    recover_from_env
    return 0
  fi
  fail '尚未安装（先用 install 动作安装）'
}

do_upgrade() {
  load_state_config
  [ -f "$UNIT" ] || fail "服务 $SVC 不存在，请用 install 动作重建"
  download_and_verify "$BBS_VERSION"
  if svc_active; then systemctl stop "$SVC" >/dev/null; fi
  replace_files
  write_env_file
  write_unit || true
  if [ -f "$DATA_DIR/config.json" ] && ! db_json_matches; then
    rm -f "$DATA_DIR/config.json"
    chown "$RUN_USER:$RUN_USER" "$DATA_DIR" 2>/dev/null || true
    echo '==> 数据库配置有变化: 已移除 data/config.json'
  fi
  echo '==> 重启服务'
  systemctl start "$SVC"
  save_state
  wait_app
  write_info "http://127.0.0.1:$PORT" "$ADMIN_USER" "$ADMIN_PASS" "$PORT"
  echo "==> 完成: 已按版本 $BBS_VERSION 重装程序文件并保持原配置与数据"
}

do_start() {
  load_state_config
  [ -f "$UNIT" ] || fail "服务 $SVC 不存在，请用 install 动作重建"
  systemctl start "$SVC"
  wait_app
  write_info "http://127.0.0.1:$PORT" "$ADMIN_USER" "$ADMIN_PASS" "$PORT"
  echo '==> 完成: 论坛定制款已启动'
}

do_stop() {
  if [ ! -f "$UNIT" ]; then
    fail "未发现已安装的服务 $SVC（先用 install 动作安装）"
  fi
  systemctl stop "$SVC"
  echo '==> 完成: 已停止（数据保留；重启服务器后 systemd 会按单元配置自动拉起）'
}

do_restart() {
  do_stop
  do_start
}

do_uninstall() {
  local removed=0
  if [ -f "$UNIT" ]; then
    systemctl disable --now "$SVC" >/dev/null 2>&1 || true
    rm -f "$UNIT"
    systemctl daemon-reload
    removed=1
  fi
  [ "$removed" = 1 ] || echo '==> 未发现已安装的服务（可能已卸载）'
  if [ "$PURGE_DATA" = 1 ]; then
    rm -rf -- "$DIR"
    echo '==> 完成: 已卸载并删除程序与数据目录 /opt/hanyuxin-devbbs-bin-custom/'"$NAME"
    echo '    （共享系统用户 devbbs 保留，其他实例可能仍在使用）'
  else
    echo '==> 完成: 已卸载服务单元，数据保留:'
    echo "    - 程序与数据目录: $DIR"
    echo '    彻底删除: 重跑本应用，动作选 uninstall 并把 purge_data 设为 1'
  fi
}

case $ACTION in
  install)   do_install ;;
  upgrade)   do_upgrade ;;
  start)     do_start ;;
  stop)      do_stop ;;
  restart)   do_restart ;;
  uninstall) do_uninstall ;;
esac
