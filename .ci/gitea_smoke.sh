#!/usr/bin/env bash
# 只使用临时目录和命令桩，不访问宿主机 systemd、监听端口或下载源。
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/gitea.sh
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
trap 'echo "Gitea smoke failed at line $LINENO" >&2' ERR
GITEA_UNIT_DIR="$work/units"
GITEA_CONF="$work/app.ini"
dropin="$GITEA_UNIT_DIR/gitea.service.d/20-clupanel-bind.conf"
mkdir -p "$GITEA_UNIT_DIR"
HTTP_PORT=3000 SSH_PORT=222 floor_limit=1024
http_pid='' ssh_pid='' manager_pid=45 active=1 http_ok=1 supported=1
restarts=0 failed=0

gitea_port_floor() { printf '%s' "$floor_limit"; }
systemctl() {
  case "$*" in
    'show -p MainPID gitea.service') echo "MainPID=$manager_pid" ;;
    'show -p NRestarts gitea.service') echo "NRestarts=$restarts" ;;
    'is-failed --quiet gitea.service') [[ $failed == 1 ]] ;;
    'show -p AmbientCapabilities gitea.service')
      if [[ $supported == 1 && -f $dropin ]]; then echo 'AmbientCapabilities=cap_net_bind_service'; fi ;;
    'is-active --quiet gitea.service') [[ $active == 1 ]] ;;
    'daemon-reload') echo reload >> "$work/reloads" ;;
    *) echo "unexpected systemctl $*" >&2; return 2 ;;
  esac
}
ss() {
  local query=$3
  if [[ -n $http_pid && $query == *":$HTTP_PORT"* ]]; then
    echo "LISTEN 0 4096 *:$HTTP_PORT *:* users:((\"gitea\",pid=$http_pid,fd=3))"
  fi
  if [[ -n $ssh_pid && $query == *":$SSH_LISTEN_PORT"* ]]; then
    echo "LISTEN 0 4096 *:$SSH_LISTEN_PORT *:* users:((\"git\",pid=$ssh_pid,fd=4))"
  fi
}
curl() { [[ $http_ok == 1 && $* == *"http://127.0.0.1:$HTTP_PORT/"* ]]; }
expect_failure() {
  local message=$1
  shift
  if ( "$@" ) > "$work/error" 2>&1; then echo "unexpected success: $*" >&2; exit 1; fi
  grep -qF "$message" "$work/error"
}

# set -e 下空端口不能误退，222 需要权限，重复执行不能要求重启。
gitea_prepare_ports
gitea_check_ports
gitea_sync_bind_capability
[[ $GITEA_BIND_CHANGED == 1 ]]
grep -Fxq 'AmbientCapabilities=CAP_NET_BIND_SERVICE' "$dropin"
gitea_sync_bind_capability
[[ $GITEA_BIND_CHANGED == 0 ]]
supported=0
expect_failure '1024' gitea_sync_bind_capability
supported=1

# 特权端口以实际监听端口和内核阈值为准。自定义的 drop-in 必须保留。
other="$GITEA_UNIT_DIR/gitea.service.d/90-local.conf"
printf 'untouched\n' > "$other"
printf '[server]\nSSH_LISTEN_PORT = 2222\n' > "$GITEA_CONF"
gitea_prepare_ports
gitea_sync_bind_capability
[[ $GITEA_BIND_CHANGED == 1 && ! -e $dropin && $(cat "$other") == untouched ]]
HTTP_PORT=80
gitea_sync_bind_capability
[[ -f $dropin ]]
floor_limit=0
gitea_sync_bind_capability
[[ ! -e $dropin ]]
floor_limit=1024 HTTP_PORT=1024
gitea_sync_bind_capability
[[ ! -e $dropin ]]
echo custom > "$dropin"
expect_failure '拒绝覆盖' gitea_sync_bind_capability
[[ $(cat "$dropin") == custom ]]

HTTP_PORT=3000
printf '[server]\nSSH_LISTEN_PORT = 3000\n' > "$GITEA_CONF"
expect_failure '不能相同' gitea_prepare_ports
printf '[server]\nSSH_LISTEN_PORT = %s\n' '%(SSH_PORT)s' > "$GITEA_CONF"
gitea_prepare_ports
[[ $SSH_LISTEN_PORT == 222 ]]
http_pid=451
expect_failure 'HTTP 端口' gitea_check_ports
http_pid=45 ssh_pid=451
expect_failure 'SSH 端口' gitea_check_ports
if gitea_verify_service; then exit 1; fi
ssh_pid=45 http_pid=451
if gitea_verify_service; then exit 1; fi
http_pid=45
gitea_check_ports
gitea_verify_service
active=0
if gitea_verify_service; then exit 1; fi
active=1 http_ok=0
if gitea_verify_service; then exit 1; fi
[[ $GITEA_REASON == *HTTP* ]]

# 只推进测试时钟。覆盖真实慢盘首次建库 5 分钟以上、崩溃循环、永久卡住和 HTTP 失败。
scenario=slow
sleep() {
  SECONDS=$((SECONDS + 20))
  case $scenario in
    slow) if (( SECONDS >= 330 )); then http_pid=45 ssh_pid=45; fi ;;
    crash) restarts=$((restarts + 1)) ;;
  esac
}
http_pid='' ssh_pid='' http_ok=1 SECONDS=0
gitea_wait_ready > "$work/slow.log"
(( SECONDS >= 330 && SECONDS < 600 ))
grep -q '初始化数据库' "$work/slow.log"
scenario=crash http_pid='' ssh_pid='' SECONDS=0
if gitea_wait_ready > /dev/null; then exit 1; fi
[[ $GITEA_REASON == *重启* && $SECONDS -lt 70 ]]
scenario=stuck SECONDS=0
if gitea_wait_ready > /dev/null; then exit 1; fi
(( SECONDS >= 600 && SECONDS < 630 ))
scenario=http http_pid=45 ssh_pid=45 http_ok=0 SECONDS=0
if gitea_wait_ready > /dev/null; then exit 1; fi
[[ $GITEA_REASON == *HTTP* && $SECONDS -lt 70 ]]
failed=1 active=0 SECONDS=0
if gitea_wait_ready > /dev/null; then exit 1; fi
(( SECONDS < 20 ))
echo 'Gitea smoke passed'
