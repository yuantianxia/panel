#!/usr/bin/env bash
# 真 SQLite 与凭据通道，替换 Gitea CLI 和服务管理命令，不访问系统配置或网络。
set -euo pipefail
cd "$(dirname "$0")/.."
source scripts/gitea.sh
WORK=$(mktemp -d)
trap 'rm -rf -- "$WORK"' EXIT
trap 'echo "Gitea admin smoke failed at line $LINENO" >&2' ERR
GITEA_HOME="$WORK/home"
GITEA_CONF="$WORK/app.ini"
GITEA_INITIAL_FILE="$WORK/initial"
PANEL_INFO_FILE="$WORK/info.json"
HTTP_PORT=3000 SSH_LISTEN_PORT=222 DOMAIN=git.example.invalid
db="$GITEA_HOME/data/gitea.db"
mkdir -p "$GITEA_HOME/data"
printf '[database]\nDB_TYPE = sqlite3\nPATH = %s\n' "$db" > "$GITEA_CONF"
active=0 race=0 fail_create=0
fixture=0123456789abcdefghijklmnopqrstuvwxyz
sql() {
  python3 -I - "$db" "$1" <<'PYEOF'
import sqlite3, sys
with sqlite3.connect(sys.argv[1]) as db:
    db.executescript(sys.argv[2])
PYEOF
}
pm_unit_active() { [[ $active == 1 ]]; }
pm_stop_unit() {
  active=0
  echo stop >> "$WORK/actions"
  if (( race )); then sql "INSERT INTO user VALUES(2,123,'owner',1,1,0)"; fi
}
gitea_as_user() { "$@"; }
gitea_cli() {
  [[ $active == 0 ]] || return 1
  if [[ $* == migrate ]]; then
    echo migrate >> "$WORK/actions"
    sql 'CREATE TABLE user(id INTEGER,created_unix INTEGER,name TEXT,is_active INTEGER,is_admin INTEGER,must_change_password INTEGER);
         CREATE TABLE repository(id INTEGER);'
  else
    [[ $* == 'admin user create --username gitadmin '* && $* == *' --admin --random-password --random-password-length 36 --must-change-password=true' ]] || return 1
    echo create >> "$WORK/actions"
    printf "generated random password is '%s'\n" "$fixture"
    (( ! fail_create )) || return 1
    sql "INSERT INTO user VALUES(1,123,'gitadmin',1,1,1)"
  fi
}
run_install() {
  { gitea_prepare_admin; gitea_emit_info; } >> "$WORK/install.log" 2>&1
  if grep -qF "$fixture" "$WORK/install.log"; then echo 'credential in log' >&2; exit 1; fi
}
expect_refusal() {
  if ( gitea_prepare_admin ) >> "$WORK/install.log" 2>&1; then exit 1; fi
  if grep -qF "$fixture" "$WORK/install.log"; then exit 1; fi
}

# 初装，重跑，服务重启失败后重试，均只能有一个账号、同一份有效的初始密码。
run_install
[[ $(cat "$WORK/actions") == $'migrate\ncreate' ]]
[[ $(stat -c %a "$GITEA_INITIAL_FILE") == 600 && $(stat -c %a "$PANEL_INFO_FILE") == 600 ]]
python3 -I - "$PANEL_INFO_FILE" "$GITEA_HOME" <<'PYEOF'
import json, sys
with open(sys.argv[1]) as f:
    assert json.load(f) == dict(URL='http://git.example.invalid:3000/', USER='gitadmin',
        PASS='0123456789abcdefghijklmnopqrstuvwxyz', PORTS='3000,222', UNIT='gitea', DIR=sys.argv[2])
PYEOF
cp "$PANEL_INFO_FILE" "$WORK/first.json"
for active in 0 1; do
  run_install
  cmp -s "$PANEL_INFO_FILE" "$WORK/first.json"
done
[[ $(cat "$WORK/actions") == $'migrate\ncreate' ]]

# 非私有文件、同名新账号、改密后、其他管理员和仅有普通用户均不能回显旧密码。
chmod 0644 "$GITEA_INITIAL_FILE"
run_install
[[ -z $GITEA_LOGIN_PASS ]]
chmod 0600 "$GITEA_INITIAL_FILE"
sql 'UPDATE user SET created_unix=124'
run_install
[[ -z $GITEA_LOGIN_PASS ]]
sql 'UPDATE user SET created_unix=123,must_change_password=0'
run_install
[[ $GITEA_LOGIN_USER == gitadmin && -z $GITEA_LOGIN_PASS ]]
sql "UPDATE user SET name='owner'"
run_install
[[ $GITEA_LOGIN_USER == owner && -z $GITEA_LOGIN_PASS ]]
sql 'UPDATE user SET is_admin=0'
run_install
[[ -z $GITEA_LOGIN_USER && -z $GITEA_LOGIN_PASS ]]
sql 'DELETE FROM user; INSERT INTO repository VALUES(1)'
run_install
[[ $(cat "$WORK/actions") == $'migrate\ncreate' && -z $GITEA_LOGIN_PASS ]]

# 旧版空实例停服复查，期间若已有用户注册，保留该账号。
sql 'DELETE FROM repository'
race=1
run_install
[[ $(cat "$WORK/actions") == $'migrate\ncreate\nstop' && $GITEA_LOGIN_USER == owner && -z $GITEA_LOGIN_PASS ]]
sql 'DELETE FROM user'
active=1 race=0
run_install
[[ $(cat "$WORK/actions") == $'migrate\ncreate\nstop\nstop\ncreate' && $GITEA_LOGIN_PASS == "$fixture" ]]

# 拒绝符号链接，创建失败不能泄密，查询错误不能被当作空数据库。
sql 'DELETE FROM user'
mv "$GITEA_INITIAL_FILE" "$WORK/original"
ln -s "$WORK/original" "$GITEA_INITIAL_FILE"
expect_refusal
[[ -L $GITEA_INITIAL_FILE ]]
rm -- "$GITEA_INITIAL_FILE"
fail_create=1
expect_refusal
[[ ! -e $GITEA_INITIAL_FILE ]]
cp "$WORK/actions" "$WORK/pre-error"
printf 'broken sqlite database' > "$db"
expect_refusal
printf '[database]\nDB_TYPE = postgres\n' > "$GITEA_CONF"
run_install
cmp -s "$WORK/actions" "$WORK/pre-error"
[[ -z $GITEA_LOGIN_USER && -z $GITEA_LOGIN_PASS ]]
echo 'Gitea admin smoke passed'
