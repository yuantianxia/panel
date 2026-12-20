#!/bin/bash
# DevBBS 论坛（面板定制款）：Docker 一键部署（React 18 + Go/Gin + MySQL，单端口页面+API+RSS）。
# 与官方 devbbs 应用的差异：支持品牌参数（站点名/品牌图标/品牌主色），安装时通过环境变量
# 自动初始化站点设置，装完直接登录使用，无需 /install 安装向导；品牌后续也可在论坛后台改。
# 镜像 docker.cnb.cool/hanyuxin/bbs（CNB 制品库，国内直连），仅支持 x86_64。
# 数据库双模式：bundled=内置 MySQL 8.4 容器（可发布 127.0.0.1 端口给面板「数据库」托管）
# external=外接 MySQL（面板数据库管理托管的实例直接填 127.0.0.1 即可，库不存在自动创建）。
# 首次启动后论坛会把数据库配置落盘到数据目录 data/config.json 且优先级高于环境变量，
# 因此检测到数据库参数变化时会移除该文件并按新参数重建容器，走自动初始化/自愈路径。
# 动作：install 安装或按新参数重建 / upgrade 按当前配置拉新镜像重建 /
#       start|stop|restart 启停 / uninstall 删容器与网络（purge_data=1 才删数据）。
# 幂等可重复执行；卸载应用不删容器，残留与清理方式见文末与 catalog 说明。
set -euo pipefail
umask 077

REGISTRY='docker.cnb.cool/hanyuxin/bbs'
DEFAULT_SITE_NAME='开发者社区'
MYSQL_IMAGE_CANDIDATES='mysql:8.4 docker.m.daocloud.io/library/mysql:8.4 docker.1ms.run/library/mysql:8.4'

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---------- 1. 参数读取与校验（最前） ----------
ACTION=${PANEL_PARAM_ACTION:-install}
PORT=${PANEL_PARAM_PORT:-}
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
BRAND_ICON_PARAM=${PANEL_PARAM_BRAND_ICON:-}
BRAND_COLOR_PARAM=${PANEL_PARAM_BRAND_COLOR:-}
MYSQL_PORT_PARAM=${PANEL_PARAM_MYSQL_PORT:-}
PURGE_DATA=${PANEL_PARAM_PURGE_DATA:-0}

valid_port() { [[ $1 =~ ^[0-9]+$ ]] && [ "$1" -ge 1 ] && [ "$1" -le 65535 ]; }
no_newline() { case $1 in *$'\n'*|*$'\r'*) return 1 ;; esac; return 0; }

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

# ---------- 2. 工具/环境检查 ----------
for t in docker curl sha256sum flock python3; do
  command -v "$t" >/dev/null || fail "缺少工具 $t（请预先安装）"
done
docker info >/dev/null 2>&1 || fail 'Docker 守护进程不可用（未安装或未运行；面板应用商店可安装 Docker 环境）'
[[ $(uname -m) == x86_64 ]] || fail "官方镜像仅提供 amd64 架构，当前主机 $(uname -m) 不支持"
[ "$(id -u)" = 0 ] || fail '需要 root（面板安装任务以 root 执行）'

# ---------- 3. 并发防护 + 路径常量 ----------
NAME=${PANEL_APP_NAME:-}
[[ $NAME =~ ^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$ ]] || fail '实例名非法（PANEL_APP_NAME 缺失或格式不对）'
exec 9>/run/lock/hanyuxin-devbbs-custom.lock
flock -n 9 || fail '其他 DevBBS 定制款安装/管理任务正在执行'
DIR="/opt/hanyuxin-devbbs-custom/$NAME"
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

write_info() { # $1=url $2=user $3=pass $4=ports（空值键不写）
  [ -n "${PANEL_INFO_FILE:-}" ] || return 0
  DEVBBS_INFO_URL=$1 DEVBBS_INFO_USER=$2 DEVBBS_INFO_PASS=$3 DEVBBS_INFO_PORTS=$4 \
  python3 - "$PANEL_INFO_FILE" <<'PY'
import json, os, stat, sys
dst = sys.argv[1]
info = {}
for key, var in (('URL', 'DEVBBS_INFO_URL'), ('USER', 'DEVBBS_INFO_USER'),
                 ('PASS', 'DEVBBS_INFO_PASS'), ('PORTS', 'DEVBBS_INFO_PORTS')):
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
  local a=(docker run -d --name "$APP_C" --restart unless-stopped)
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
  docker pull "$REGISTRY:$IMAGE_TAG" >/dev/null 2>&1 \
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
  docker pull "$REGISTRY:$IMAGE_TAG" >/dev/null 2>&1 \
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

case $ACTION in
  install)   do_install ;;
  upgrade)   do_upgrade ;;
  start)     do_start ;;
  stop)      do_stop ;;
  restart)   do_restart ;;
  uninstall) do_uninstall ;;
esac
