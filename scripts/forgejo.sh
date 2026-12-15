#!/bin/bash
# Forgejo：自托管 Git 服务（Go 单二进制 + SQLite，systemd 托管，装后网页登录完成初始化设置）。
# 无可用国内镜像（GitHub 前缀代理对 code.forgejo.org 无效）：直连官方 + 写死官方 SHA256 强校验。
# 幂等可重复执行；凭据只走 $PANEL_INFO_FILE，日志不含明文密码。
set -euo pipefail
umask 077

FORGEJO_VERSION='17.0.3'
FORGEJO_SHA256_AMD64='f9188d197d6ec5100165100a12ba71612e86f3dba772ad99eebc897c439fe79a'
FORGEJO_SHA256_ARM64='bafae06cda63d7aa08709bb2578f137f732f8f425f578538160639e915b996e7'
FORGEJO_DL_BASE="https://code.forgejo.org/forgejo/forgejo/releases/download/v$FORGEJO_VERSION"

forgejo_fail() { printf '错误: %s\n' "$*" >&2; return 1; }

forgejo_arch() {
  case $(uname -m) in
    x86_64|amd64) printf amd64 ;;
    aarch64|arm64) printf arm64 ;;
    *) forgejo_fail '不支持的 CPU 架构（仅支持 x86_64/aarch64）'; return 1 ;;
  esac
}

forgejo_tools() {
  local tool
  for tool in python3 curl flock systemctl runuser git useradd groupadd sha256sum md5sum; do
    command -v "$tool" >/dev/null || { forgejo_fail "缺少工具 $tool（请预先安装）"; return 1; }
  done
}

forgejo_init() {
  [[ $(id -u) == 0 ]] || { forgejo_fail '需要 root（面板安装任务以 root 执行）'; return 1; }
  ROOT=/opt/forgejo
  FORGEJO_CONF_DIR=/etc/forgejo
  FORGEJO_CONF=$FORGEJO_CONF_DIR/app.ini
  FORGEJO_HOME=/var/lib/forgejo
  FORGEJO_USER=git
  MARK=/var/lib/hanyuxin-forgejo.installed
  UNIT=/etc/systemd/system/forgejo.service
  [[ ! -L $ROOT && ! -L $FORGEJO_HOME && ! -L $FORGEJO_CONF_DIR ]] || { forgejo_fail '安装目录与配置目录不得为软链接'; return 1; }
  exec 9>/run/lock/hanyuxin-forgejo.lock
  flock -n 9 || { forgejo_fail '其他 Forgejo 安装任务正在执行'; return 1; }
  WORK=$(mktemp -d /tmp/hanyuxin-forgejo.XXXXXX)
  trap 'rm -rf -- "$WORK"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
}

forgejo_check_ports() {
  # 端口预检：无参数时校验 WEB_PORT/SSH_PORT（首装）；已装重跑只传「本次真正改动的端口」，
  # 否则未改动的端口正被本服务自己监听，会被误判成「已被其他进程监听」。
  command -v ss >/dev/null || return 0
  local ports=("$@") p
  [[ ${#ports[@]} -gt 0 ]] || ports=("$WEB_PORT" "$SSH_PORT")
  for p in "${ports[@]}"; do
    if ss -tlnH "sport = :$p" 2>/dev/null | grep -q .; then
      forgejo_fail "端口 $p 已被其他进程监听，请改端口或先停用占用进程"; return 1
    fi
  done
}

forgejo_conf_value() {
  # 读 app.ini [server] 段某键的现值（不存在则输出空）。
  awk -v key="$1" '
    /^[[:space:]]*\[/ { insec = ($0 ~ /^[[:space:]]*\[server\][[:space:]]*$/); next }
    insec && $0 ~ ("^[[:space:]]*" key "[[:space:]]*=") {
      sub(/^[^=]*=[[:space:]]*/, ""); sub(/[[:space:]]+$/, ""); print; exit
    }
  ' "$FORGEJO_CONF"
}

forgejo_changed_ports() {
  # 输出本次参数相对 app.ini 现值「发生变化的端口」（空格分隔）。
  # 已装重跑的端口预检只能查这些：未改动的端口正由本服务自己监听，查了会被误判成被占用。
  # 现值读不到（键缺失）时按「未改动」处理，宁可不预检也不能误报端口冲突。
  local cur_web cur_ssh out=''
  cur_web=$(forgejo_conf_value HTTP_PORT)
  cur_ssh=$(forgejo_conf_value SSH_LISTEN_PORT)
  if [[ -z $cur_ssh ]]; then cur_ssh=$(forgejo_conf_value SSH_PORT); fi
  if [[ -n $cur_web && $cur_web != "$WEB_PORT" ]]; then out+=" $WEB_PORT"; fi
  if [[ -n $cur_ssh && $cur_ssh != "$SSH_PORT" ]]; then out+=" $SSH_PORT"; fi
  printf '%s' "${out# }"
}

forgejo_open_firewall() {
  # ufw/firewall-cmd 加端口均幂等，可重复调用（首装与改参重跑都走这里）。
  # 结果记进 FORGEJO_FW=ufw|firewalld|none，供调用方判断要不要留痕。
  local ports="$WEB_PORT $SSH_PORT" p
  FORGEJO_FW=none
  if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q '^Status: active'; then
    for p in $ports; do ufw allow "$p/tcp" >/dev/null 2>&1 || true; done
    FORGEJO_FW=ufw
    echo '==> 已在 ufw 放行 Web 与 SSH 端口'
  elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    for p in $ports; do
      firewall-cmd --permanent --add-port="$p/tcp" >/dev/null 2>&1 || true
      firewall-cmd --add-port="$p/tcp" >/dev/null 2>&1 || true
    done
    firewall-cmd --reload >/dev/null 2>&1 || true
    FORGEJO_FW=firewalld
    echo '==> 已在 firewalld 放行 Web 与 SSH 端口'
  else
    echo "==> 未检测到生效的 ufw/firewalld，跳过本机放行；云服务器请自行在安全组放行: $WEB_PORT/tcp 与 $SSH_PORT/tcp"
  fi
}

forgejo_user() {
  # Forgejo 明确拒绝以 root 运行（日志 Fatal），必须由专用普通用户托管。
  if ! getent group "$FORGEJO_USER" >/dev/null; then groupadd --system "$FORGEJO_USER" >/dev/null; fi
  if ! id -u "$FORGEJO_USER" >/dev/null 2>&1; then
    useradd --system --gid "$FORGEJO_USER" --home-dir "$FORGEJO_HOME" --no-create-home \
      --shell /usr/sbin/nologin "$FORGEJO_USER" >/dev/null
  fi
  mkdir -p -- "$FORGEJO_HOME"
  chown "$FORGEJO_USER:$FORGEJO_USER" "$FORGEJO_HOME"
  chmod 0750 -- "$FORGEJO_HOME"
  echo "==> 运行用户 $FORGEJO_USER 就绪（专用系统用户，systemd User=$FORGEJO_USER）"
}

# 校验文件摘要，返回三态：0 匹配 / 1 不匹配 / 2 校验没能完成（校验器故障，或输入不可用——两者都不是摘要不符）。
# 调用方必须接 rc 区分后两者——不能写成 if 判真假，否则异常会被当「不匹配」吞掉，
# 最后报成「下载失败/不可达」，根因全丢。
forgejo_sha256() {
  local got='' rc=0
  command -v sha256sum >/dev/null || { echo "==> 校验器异常: 本机缺少 sha256sum（coreutils），无法校验下载文件" >&2; return 2; }
  # 输入不可读先单独判：否则 sha256sum 的 rc=1 会被当成「校验器故障」报错。
  [[ -f $1 && -r $1 ]] || { echo "==> 校验未能完成: 输入文件不存在或不可读: $1" >&2; return 2; }
  got=$(sha256sum -- "$1" 2>/dev/null) || rc=$?
  [[ $rc == 0 ]] || { echo "==> 校验器异常: sha256sum 执行失败（rc=$rc）: $1" >&2; return 2; }
  got=${got%%$'\n'*}; got=${got%% *}
  [[ ${#got} == 64 ]] || { echo "==> 校验器异常: sha256sum 未返回有效摘要（输出: $got）" >&2; return 2; }
  [[ $got == "$2" ]] && return 0
  echo "  摘要不符: 期望 $2，实际 $got"
  return 1
}

forgejo_download() {
  local sha out="$WORK/forgejo" url rc=0
  case $ARCH in
    amd64) sha=$FORGEJO_SHA256_AMD64 ;;
    arm64) sha=$FORGEJO_SHA256_ARM64 ;;
  esac
  url="$FORGEJO_DL_BASE/forgejo-$FORGEJO_VERSION-linux-$ARCH"
  # 本轮无可用国内镜像（ghfast/ghproxy.net 403、gh.llkk.cc/mirror.ghproxy.com 超时、gh-proxy.com 404），
  # 且前缀代理本就只覆盖 github.com，因此直连官方 + 写死摘要强校验。
  echo "==> 无国内镜像，直连官方下载: $url"
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 20 --max-time 1200 \
    --max-filesize 536870912 -o "$out" "$url" \
    || { forgejo_fail '官方下载失败（code.forgejo.org 不可达），请检查网络后重试'; return 1; }
  [[ -f $out && -r $out ]] || { forgejo_fail '官方下载失败（未落盘或不可读），请检查网络后重试'; return 1; }
  forgejo_sha256 "$out" "$sha" || rc=$?
  if [[ $rc == 0 ]]; then
    echo "==> SHA256 校验通过: $sha"
    return 0
  fi
  if [[ $rc == 2 ]]; then
    forgejo_fail '本地 SHA256 校验未能完成（不是下载来源的问题），已中止；根因见上一行，先排查本机校验工具再重试'; return 1
  fi
  forgejo_fail "下载物 SHA256 与官方摘要 $sha 不符，拒绝安装"; return 1
}

forgejo_rand() {
  python3 - "$1" <<'PY'
import base64, secrets, sys
kind = sys.argv[1]
if kind == 'token':
    print(secrets.token_urlsafe(32))
else:
    print(base64.urlsafe_b64encode(secrets.token_bytes(32)).decode().rstrip('='))
PY
}

forgejo_write_config() {
  mkdir -p -- "$FORGEJO_CONF_DIR"
  chown root:"$FORGEJO_USER" "$FORGEJO_CONF_DIR"
  chmod 0750 -- "$FORGEJO_CONF_DIR"   # 运行用户需可进入目录读取 app.ini
  if [[ -f $FORGEJO_CONF ]]; then
    echo "==> 配置文件已存在，保留不覆盖: $FORGEJO_CONF"
    return 0
  fi
  # 密钥由安装器预生成写入：[security] SECRET_KEY/INTERNAL_TOKEN、[oauth2] JWT_SECRET、[server] LFS_JWT_SECRET。
  # 缺任一项时 Forgejo 会在启动/CLI 时自行生成并回写 app.ini，而运行用户对 root 属主的配置无写权限。
  local secret_key internal_token jwt_secret lfs_secret
  secret_key=$(forgejo_rand secret)
  internal_token=$(forgejo_rand token)
  jwt_secret=$(forgejo_rand secret)
  lfs_secret=$(forgejo_rand secret)
  cat > "$FORGEJO_CONF" <<EOF
; 由面板脚本应用 forgejo 生成（$FORGEJO_VERSION）；重复安装会按参数改写 [server] 端口/域名相关字段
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
  chown root:"$FORGEJO_USER" "$FORGEJO_CONF"
  chmod 0640 -- "$FORGEJO_CONF"
  echo "==> 写入独立配置: $FORGEJO_CONF（密钥已预生成，运行用户只读）"
}

forgejo_secrets_md5() {
  # 四把预生成密钥（[security] SECRET_KEY/INTERNAL_TOKEN、[oauth2] JWT_SECRET、[server] LFS_JWT_SECRET）的 md5。
  # 只输出摘要，绝不回显明文：缺任一把时返回非 0，改写配置前用它做保底自检。
  python3 - "$FORGEJO_CONF" <<'PY'
import hashlib, re, sys
text = open(sys.argv[1], encoding='utf-8').read()

def get(section, key):
    m = re.search(r'^\[' + re.escape(section) + r'\]\s*$', text, re.M)
    if not m:
        return '<缺失>'
    start = m.end() + 1
    nxt = re.search(r'^\[', text[start:], re.M)
    end = start + nxt.start() if nxt else len(text)
    mm = re.search(r'^\s*' + re.escape(key) + r'\s*=(.*)$', text[start:end], re.M)
    return mm.group(1).strip() if mm else '<缺失>'

lines = [get(s, k) for s, k in (('security', 'SECRET_KEY'), ('security', 'INTERNAL_TOKEN'),
                                ('oauth2', 'JWT_SECRET'), ('server', 'LFS_JWT_SECRET'))]
if any(v in ('', '<缺失>') for v in lines):
    sys.exit(1)
print(hashlib.md5('\n'.join(lines).encode()).hexdigest())
PY
}

forgejo_apply_params() {
  # 已装重跑：把本次参数（web/ssh 端口、域名）就地写回 app.ini 的 [server] 段，
  # 其它内容原样保留，尤其四把预生成密钥——它们是既有数据（LFS/oauth2/签名）的加密根，
  # 丢失即全部令牌失效。故改写前后各取一次密钥 md5 比对，不一致立即中止且不落盘。
  # 整文件 md5 存进 FORGEJO_CONF_MD5，由调用方判断「要不要重启服务」。
  FORGEJO_CONF_MD5=''
  if [[ -f $FORGEJO_CONF ]]; then FORGEJO_CONF_MD5=$(md5sum < "$FORGEJO_CONF" 2>/dev/null || true); fi
  local before after
  before=$(forgejo_secrets_md5) || { forgejo_fail "读取 app.ini 四把预生成密钥失败，拒绝改写配置: $FORGEJO_CONF"; return 1; }
  echo '==> 配置文件已存在，按本次参数更新端口/域名相关字段（其余内容与密钥原样保留）'
  python3 - "$FORGEJO_CONF" "$WEB_PORT" "$SSH_PORT" "$DOMAIN" "$before" <<'PY' || { forgejo_fail '改写 app.ini 失败（或改写后密钥自检不通过），已中止'; return 1; }
import hashlib, os, re, sys
path, web_port, ssh_port, domain, before = sys.argv[1:]
text = open(path, encoding='utf-8').read()

def secret_digest(body):
    def get(section, key):
        m = re.search(r'^\[' + re.escape(section) + r'\]\s*$', body, re.M)
        if not m:
            return '<缺失>'
        start = m.end() + 1
        nxt = re.search(r'^\[', body[start:], re.M)
        end = start + nxt.start() if nxt else len(body)
        mm = re.search(r'^\s*' + re.escape(key) + r'\s*=(.*)$', body[start:end], re.M)
        return mm.group(1).strip() if mm else '<缺失>'
    lines = [get(s, k) for s, k in (('security', 'SECRET_KEY'), ('security', 'INTERNAL_TOKEN'),
                                   ('oauth2', 'JWT_SECRET'), ('server', 'LFS_JWT_SECRET'))]
    return hashlib.md5('\n'.join(lines).encode()).hexdigest()

def set_key(section, key, value):
    """只改指定 section 内的 key，缺 section/key 则补，其它配置原样保留。"""
    global text
    head = '[' + section + ']'
    m = re.search(r'^' + re.escape(head) + r'\s*$', text, re.M)
    if not m:
        text = text.rstrip('\n') + '\n\n' + head + '\n' + key + ' = ' + value + '\n'
        return
    start = m.end() + 1
    nxt = re.search(r'^\[', text[start:], re.M)
    end = start + nxt.start() if nxt else len(text)
    body = text[start:end]
    line = key + ' = ' + value
    if re.search(r'^\s*' + re.escape(key) + r'\s*=', body, re.M):
        body = re.sub(r'^\s*' + re.escape(key) + r'\s*=.*$', line, body, count=1, flags=re.M)
    else:
        body = line + '\n' + body
    text = text[:start] + body + text[end:]

for key, val in (('DOMAIN', domain), ('HTTP_PORT', web_port),
                 ('ROOT_URL', 'http://' + domain + ':' + web_port + '/'),
                 ('SSH_DOMAIN', domain), ('SSH_PORT', ssh_port), ('SSH_LISTEN_PORT', ssh_port),
                 ('START_SSH_SERVER', 'true')):
    set_key('server', key, val)
if secret_digest(text) != before:
    sys.exit('密钥自检不通过：改写会让四把预生成密钥变样')
tmp = path + '.hanyuxin-new'
with open(tmp, 'w', encoding='utf-8') as f:
    f.write(text)
os.replace(tmp, path)
PY
  after=$(forgejo_secrets_md5) || { forgejo_fail "改写后读取 app.ini 密钥失败，无法自检: $FORGEJO_CONF"; return 1; }
  [[ $before == "$after" ]] \
    || { forgejo_fail "改写配置后四把预生成密钥发生变化（md5 $before → $after），已中止；请检查 $FORGEJO_CONF"; return 1; }
  echo "==> 密钥自检通过: SECRET_KEY/INTERNAL_TOKEN/JWT_SECRET/LFS_JWT_SECRET 均未变（md5 $after）"
  chown root:"$FORGEJO_USER" "$FORGEJO_CONF"
  chmod 0640 -- "$FORGEJO_CONF"
}

forgejo_as_user() {
  runuser -u "$FORGEJO_USER" -- "$ROOT/forgejo" -c "$FORGEJO_CONF" -w "$FORGEJO_HOME" "$@"
}

forgejo_migrate() {
  echo '==> 初始化/迁移数据库'
  forgejo_as_user migrate >/dev/null || { forgejo_fail '数据库迁移失败，请检查 app.ini 与 /var/lib/forgejo 权限'; return 1; }
}

forgejo_admin_exists() {
  local list
  list=$(forgejo_as_user admin user list 2>/dev/null) \
    || { forgejo_fail '读取用户列表失败，无法判断管理员是否已存在（请检查 app.ini 与数据库权限）'; return 1; }
  printf '%s\n' "$list" | awk -v u="$ADMIN_USER" 'NR > 1 && $2 == u { f = 1 } END { exit !f }'
}

forgejo_create_admin() {
  if forgejo_admin_exists; then
    ADMIN_CREATED=0
    echo "==> 管理员账号 $ADMIN_USER 已存在，跳过创建"
    return 0
  fi
  echo "==> 创建管理员账号: $ADMIN_USER"
  # 密码经 argv 传给 CLI，不回显；失败信息也不含密码。
  forgejo_as_user admin user create --username "$ADMIN_USER" --password "$ADMIN_PASS" \
    --email "$ADMIN_USER@$DOMAIN" --admin --must-change-password=false >/dev/null 2>&1 \
    || { forgejo_fail '创建管理员失败（admin_pass 需 ≥8 位，admin_user 不得为保留名如 admin）；密码未回显'; return 1; }
  ADMIN_CREATED=1
  echo '==> 管理员账号创建完成（凭据见面板「登录信息」）'
}

forgejo_sync_existing_admin() {
  # 账号已存在：只有本次显式传入口令时才重置并刷新登录信息，绝不把新生成的随机口令当成真实口令写出去。
  if [ -n "$ADMIN_PASS_GIVEN" ]; then
    forgejo_as_user admin user change-password --username "$ADMIN_USER" --password "$ADMIN_PASS" \
      --must-change-password=false >/dev/null 2>&1 \
      || { forgejo_fail '重置管理员口令失败（账号不存在或口令不合规）；密码未回显'; return 1; }
    forgejo_write_info
    echo '==> 管理员口令已按本次参数同步'
  else
    echo "==> 管理员账号 $ADMIN_USER 沿用既有口令（本次未填写 admin_pass）；面板「登录信息」若已失效，重装时填写 admin_pass 即可重置"
  fi
}

forgejo_write_unit() {
  cat > "$UNIT" <<EOF
[Unit]
Description=Forgejo Self-Hosted Git Service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=$FORGEJO_USER
Group=$FORGEJO_USER
WorkingDirectory=$FORGEJO_HOME
ExecStart=$ROOT/forgejo -c $FORGEJO_CONF -w $FORGEJO_HOME web
Restart=on-failure
RestartSec=5
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF
  chmod 0644 -- "$UNIT"
  systemctl daemon-reload
  systemctl enable forgejo >/dev/null 2>&1 || true
  systemctl restart forgejo >/dev/null 2>&1 || true
  echo "==> systemd 单元已写入并启动: $UNIT"
}

forgejo_verify_service() {
  systemctl is-active --quiet forgejo || return 1
  curl --noproxy '*' -fsS --max-time 10 -o /dev/null "http://127.0.0.1:$WEB_PORT/" || return 1
}

forgejo_write_info() {
  local url="http://127.0.0.1:$WEB_PORT/"
  if [[ -n ${PANEL_INFO_FILE:-} && -f $PANEL_INFO_FILE && ! -L $PANEL_INFO_FILE ]]; then
    if python3 - "$PANEL_INFO_FILE" "$url" "$ADMIN_USER" "$ADMIN_PASS" "$WEB_PORT,$SSH_PORT" <<'PY'
import json, os, stat, sys
dst, url, user, password, ports = sys.argv[1:]
try:
    s = os.lstat(dst)
    assert stat.S_ISREG(s.st_mode) and s.st_uid == os.getuid() and s.st_mode & 0o077 == 0
    parent = os.stat(os.path.dirname(os.path.abspath(dst)))
    assert parent.st_uid == os.getuid() and parent.st_mode & 0o077 == 0
    with open(dst, 'w') as f:
        json.dump({'URL': url, 'USER': user, 'PASS': password, 'PORTS': ports}, f, ensure_ascii=False)
except Exception:
    sys.exit('凭据通道校验失败')
PY
    then
      echo '==> 管理员凭据已写入面板「登录信息」'
    else
      echo '==> 警告: 登录信息通道写入失败；管理员账号已创建，密码请重装或手工重置（forgejo admin user change-password）' >&2
    fi
  else
    echo '==> 未提供 PANEL_INFO_FILE，管理员凭据未回显（可手工重置: forgejo admin user change-password）'
  fi
}

forgejo_main() {
  WEB_PORT=${PANEL_PARAM_WEB_PORT:-3000}
  SSH_PORT=${PANEL_PARAM_SSH_PORT:-2222}
  DOMAIN=${PANEL_PARAM_DOMAIN:-}
  ADMIN_USER=${PANEL_PARAM_ADMIN_USER:-gitadmin}
  ADMIN_PASS=${PANEL_PARAM_ADMIN_PASS:-}
  ADMIN_PASS_GIVEN=${PANEL_PARAM_ADMIN_PASS:-}
  [[ $WEB_PORT =~ ^[1-9][0-9]{0,4}$ && $WEB_PORT -le 65535 ]] || { forgejo_fail 'web_port 必须为 1-65535 的整数'; return 1; }
  [[ $SSH_PORT =~ ^[1-9][0-9]{0,4}$ && $SSH_PORT -le 65535 ]] || { forgejo_fail 'ssh_port 必须为 1-65535 的整数'; return 1; }
  [[ $WEB_PORT != "$SSH_PORT" ]] || { forgejo_fail 'web_port 与 ssh_port 不能相同'; return 1; }
  [ -n "$DOMAIN" ] || { forgejo_fail '请填写参数 domain（用于生成访问地址与提交邮箱，如 git.example.com）'; return 1; }
  [[ $DOMAIN =~ ^[a-zA-Z0-9]([a-zA-Z0-9.-]*[a-zA-Z0-9])?$ && ${#DOMAIN} -le 253 ]] || { forgejo_fail 'domain 只能为合法主机名/IP（字母数字点横线）'; return 1; }
  [[ $ADMIN_USER =~ ^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,39}$ ]] || { forgejo_fail 'admin_user 只能为 1-40 位字母数字及 _.-'; return 1; }
  case "$ADMIN_USER" in
    admin|actor|api|assets|attachments|avatar|avatars|captcha|explore|favicon.ico|forgejo-actions|gitea-actions|ghost|invite|issues|login|manifest.json|metrics|milestones|notifications|org|pulls|repo|repo-avatars|report_abuse|robots.txt|sitemap.xml|ssh_info|swagger.v1.json|user|v2)
      forgejo_fail "admin_user 不能为 Forgejo 保留名: $ADMIN_USER"; return 1 ;;
  esac
  if [ -n "$ADMIN_PASS" ]; then
    [[ $ADMIN_PASS =~ ^[A-Za-z0-9_.@+*-]{8,64}$ ]] || { forgejo_fail 'admin_pass 仅允许字母/数字/_.@+*- 字符，长度 8-64'; return 1; }
  fi
  forgejo_tools
  forgejo_init
  if [ -z "$ADMIN_PASS" ]; then ADMIN_PASS=$(forgejo_rand token); fi
  ARCH=$(forgejo_arch)
  echo "==> 实例: ${PANEL_APP_NAME:-unknown} | 版本 $FORGEJO_VERSION | 架构 $ARCH | Web $WEB_PORT | SSH $SSH_PORT | 域 $DOMAIN"
  if [[ -f $MARK && -x $ROOT/forgejo && -f $FORGEJO_CONF ]]; then
    echo '==> Forgejo 已安装过，跳过安装步骤（幂等）'
    local changed_ports=()
    read -r -a changed_ports <<< "$(forgejo_changed_ports)" || true
    if [[ ${#changed_ports[@]} -gt 0 ]]; then
      forgejo_check_ports "${changed_ports[@]}" || return 1
    fi
    forgejo_apply_params || return 1
    if [[ -n $FORGEJO_CONF_MD5 && $FORGEJO_CONF_MD5 != "$(md5sum < "$FORGEJO_CONF" 2>/dev/null || true)" ]]; then
      echo '==> 配置已变化，重启服务使其按新参数生效'
      systemctl restart forgejo >/dev/null 2>&1 || true
      forgejo_open_firewall
      # 只有端口真的变了才留这条痕（只改域名时端口没变，不谎报「已为新端口放行」）
      [ "$FORGEJO_FW" == none ] || [[ ${#changed_ports[@]} -eq 0 ]] \
        || echo "==> 已为新端口放行防火墙（$FORGEJO_FW）: $WEB_PORT/tcp 与 $SSH_PORT/tcp"
    elif systemctl is-active --quiet forgejo; then
      echo '==> 配置无变化，跳过重启'
    else
      echo '==> 配置无变化，服务未在运行，启动服务'
      systemctl start forgejo >/dev/null 2>&1 || true
    fi
    echo '==> 验证服务（等待新端口监听）'
    local i
    for i in $(seq 1 20); do
      forgejo_verify_service && break
      sleep 2
    done
    forgejo_verify_service || {
      forgejo_fail 'Forgejo 已安装但服务未就绪（若刚改过端口，看 systemctl status forgejo 确认重启后是否起在旧端口）'
      return 1
    }
    forgejo_sync_existing_admin
    echo '==> 完成: 服务运行中'
    return 0
  fi
  forgejo_check_ports
  forgejo_download
  echo "==> 安装二进制到 $ROOT/forgejo"
  mkdir -p -- "$ROOT"
  chmod 0755 -- "$ROOT"   # umask 077 下建目录为 0700，运行用户无法执行二进制
  install -m 0755 -o root -g root -- "$WORK/forgejo" "$ROOT/forgejo"
  forgejo_user
  forgejo_write_config
  forgejo_migrate
  forgejo_create_admin
  forgejo_write_unit
  forgejo_open_firewall
  echo '==> 验证服务（等待监听）'
  local i
  for i in $(seq 1 20); do
    forgejo_verify_service && break
    sleep 2
  done
  forgejo_verify_service || { forgejo_fail '服务或本机 HTTP 验证失败；排查: systemctl status forgejo 与面板脚本日志'; return 1; }
  if [ "${ADMIN_CREATED:-0}" == 1 ]; then
    forgejo_write_info
  else
    forgejo_sync_existing_admin
  fi
  printf 'version=%s web_port=%s ssh_port=%s domain=%s\n' "$FORGEJO_VERSION" "$WEB_PORT" "$SSH_PORT" "$DOMAIN" > "$MARK"
  echo "==> 完成: Forgejo 已安装并启动，访问 http://<服务器IP>:$WEB_PORT/ 登录（账号见面板「登录信息」）"
  echo "==> 提示: SSH 克隆端口 $SSH_PORT（systemd 内建 SSH 服务）；云服务器安全组需自行放行 $WEB_PORT/tcp 与 $SSH_PORT/tcp"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then forgejo_main "$@"; fi
