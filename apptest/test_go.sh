#!/bin/bash
# 云枢面板软件商店 开发工具 Go 系三件套 MySQL 集成冒烟测试（Gitea/Gogs/Forgejo）
# 用法: test_go.sh <gitea|gogs|forgejo>
# 说明: 2026-12-16 实机验证脚本（Debian 12 / MySQL 8）。测试账号 apptest 及各 *_test
#       库验证后已删除，如需复测先用相同语句重建；密码可用环境变量覆盖。
set -u
APP="$1"
BASE=/opt/apptest
DB_USER="${DB_USER:-apptest}"
DB_PASS="${DB_PASS:-Apptest2026!}"
DB_HOST="${DB_HOST:-127.0.0.1:3306}"
LOG=$BASE/$APP-test.log

case "$APP" in
  gitea) PORT=3999; DB_NAME=gitea_test; BIN=$BASE/gitea ;;
  gogs)  PORT=4000; DB_NAME=gogs_test;  BIN=$BASE/gogs/gogs ;;
  forgejo) PORT=4001; DB_NAME=forgejo_test; BIN=$BASE/forgejo ;;
  *) echo "未知应用 $APP"; exit 1 ;;
esac

mkdir -p $BASE/$APP-home $BASE/$APP-repo $BASE/$APP-custom/conf
chown -R apptest: $BASE
DB_PASS_KEY=PASSWD; [ "$APP" = "gogs" ] && DB_PASS_KEY=PASSWORD
DB_TYPE_KEY=DB_TYPE; [ "$APP" = "gogs" ] && DB_TYPE_KEY=TYPE
URL_KEY=ROOT_URL; [ "$APP" = "gogs" ] && URL_KEY=EXTERNAL_URL
LOG_MODE=file; [ "$APP" = "gogs" ] && LOG_MODE=console
cat > $BASE/$APP-custom/conf/app.ini <<EOF
RUN_MODE = prod
RUN_USER = apptest
[database]
$DB_TYPE_KEY = mysql
HOST = $DB_HOST
NAME = $DB_NAME
USER = $DB_USER
$DB_PASS_KEY = $DB_PASS
SSL_MODE = disable
[security]
INSTALL_LOCK = true
SECRET_KEY = smoketest-secret-key-2026
[server]
PROTOCOL = http
HTTP_ADDR = 127.0.0.1
HTTP_PORT = $PORT
$URL_KEY = http://127.0.0.1:$PORT/
DISABLE_SSH = true
OFFLINE_MODE = true
[repository]
ROOT = $BASE/$APP-repo
[log]
MODE = $LOG_MODE
LEVEL = Info
FILE_NAME = $LOG
EOF
chown -R apptest: $BASE

echo "[$APP] 启动(端口 $PORT)..."
if [ "$APP" = "gogs" ]; then
  su apptest -s /bin/bash -c "cd $BASE && $BIN web --config $BASE/$APP-custom/conf/app.ini > $BASE/$APP-stdout.log 2>&1 &"
else
  su apptest -s /bin/bash -c "cd $BASE && $BIN --config $BASE/$APP-custom/conf/app.ini web > $BASE/$APP-stdout.log 2>&1 &"
fi
sleep 12

PID=$(pgrep -u apptest -f "$APP" | head -1)
CODE=$(curl -s -o /tmp/$APP-page.html -w "%{http_code}" --max-time 8 http://127.0.0.1:$PORT/ 2>/dev/null)
echo "[$APP] HTTP状态: $CODE"
echo "[$APP] 进程RSS: $(ps -o rss= -p $PID 2>/dev/null | awk '{printf "%.0f MB", $1/1024}')"
echo "[$APP] MySQL建表数: $(mysql -u$DB_USER -h 127.0.0.1 -p"$DB_PASS" -N -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='$DB_NAME';" 2>/dev/null)"
echo "[$APP] 首页标题: $(grep -oE '<title>[^<]*</title>' /tmp/$APP-page.html 2>/dev/null | head -1)"
echo "[$APP] 日志错误行: $(grep -icE 'error|fail|fatal' $LOG $BASE/$APP-stdout.log 2>/dev/null | paste -sd,)"
echo "[$APP] stdout尾部:"; tail -3 $BASE/$APP-stdout.log 2>/dev/null | sed 's/^/  /'
pkill -u apptest -f "$APP" 2>/dev/null; sleep 1
echo "[$APP] 测试结束，进程已停止"
