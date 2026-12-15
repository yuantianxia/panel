#!/bin/bash
# Gitea：自托管 Git 服务（Go 单二进制），systemd 托管、SQLite 内嵌存储。
# 下载走国内加速镜像轮试、官方 GitHub 直链兜底，全部来源按固定 SHA256 强校验。
# 幂等可重复执行（已装跳过并确保服务在跑）；Gitea 拒绝以 root 运行，必须用专用系统用户。
set -euo pipefail
umask 077

GITEA_VERSION='28.4.0'
GITEA_SHA256_AMD64='0b60b8efd1c7d948d927ef29e849d7263eb000c3cb2ae5d4303e3ecbdeaaa237'
GITEA_SHA256_ARM64='b33a221b9d970a262fc71bbb6e993ad5c4549ed597f078c04ea2112900280a0c'
# 加速镜像在前（国内可达性优先），官方直链兜底；前缀拼在完整 GitHub URL 前。
GITEA_DL_MIRRORS='https://ghfast.top/ https://ghproxy.net/ https://mirror.ghproxy.com/ https://gh.llkk.cc/'
GITEA_USER='git'
GITEA_ROOT='/opt/gitea'
GITEA_HOME='/var/lib/gitea'
GITEA_CONF='/etc/gitea/app.ini'
GITEA_MARK='/var/lib/hanyuxin-gitea.installed'

gitea_fail() { printf '错误: %s\n' "$*" >&2; return 1; }

gitea_arch() {
  case $(uname -m) in
    x86_64|amd64) printf amd64 ;;
    aarch64|arm64) printf arm64 ;;
    *) gitea_fail '不支持的 CPU 架构（仅支持 x86_64/aarch64）'; return 1 ;;
  esac
}

gitea_tools() {
  local tool
  for tool in curl python3 flock systemctl install id getent md5sum sha256sum; do
    command -v "$tool" >/dev/null || { gitea_fail "缺少工具 $tool（请预先安装）"; return 1; }
  done
}

gitea_init() {
  [[ $(id -u) == 0 ]] || { gitea_fail '需要 root（面板安装任务以 root 执行）'; return 1; }
  gitea_tools
  exec 9>/run/lock/hanyuxin-gitea.lock
  flock -n 9 || { gitea_fail '其他 Gitea 安装任务正在执行'; return 1; }
  WORK=$(mktemp -d /tmp/hanyuxin-gitea.XXXXXX)
  trap 'rm -rf -- "$WORK"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
}

gitea_check_ports() {
  command -v ss >/dev/null || return 0
  if ss -tlnH "sport = :$HTTP_PORT" 2>/dev/null | grep -q .; then
    gitea_fail "HTTP 端口 $HTTP_PORT 已被其他进程监听，请先停用占用进程或换个端口再安装 Gitea"; return 1
  fi
  if ss -tlnH "sport = :$SSH_PORT" 2>/dev/null | grep -q .; then
    echo "==> 提示: SSH 端口 $SSH_PORT 已被占用（系统 sshd 通常占 22）；Gitea 用内置 SSH 服务时会起不来，请换个未占用的 ssh_port"
  fi
}

gitea_open_firewall() {
  # ufw/firewall-cmd 加端口均幂等，可重复调用（首装与改参重跑都走这里）。
  # 结果记进 GITEA_FW=ufw|firewalld|none，供调用方判断要不要留痕。
  local p
  GITEA_FW=none
  if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q '^Status: active'; then
    for p in "$HTTP_PORT" "$SSH_PORT"; do ufw allow "$p/tcp" >/dev/null 2>&1 || true; done
    GITEA_FW=ufw
    echo "==> 已在 ufw 放行 Gitea 端口: $HTTP_PORT/tcp $SSH_PORT/tcp"
  elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    for p in "$HTTP_PORT" "$SSH_PORT"; do
      firewall-cmd --permanent --add-port="$p/tcp" >/dev/null 2>&1 || true
      firewall-cmd --add-port="$p/tcp" >/dev/null 2>&1 || true
    done
    firewall-cmd --reload >/dev/null 2>&1 || true
    GITEA_FW=firewalld
    echo '==> 已在 firewalld 放行 Gitea 端口'
  else
    echo "==> 未检测到生效的 ufw/firewalld，跳过本机放行；云服务器请自行在安全组放行: $HTTP_PORT,$SSH_PORT"
  fi
}

# 校验文件摘要，返回三态：0 匹配 / 1 不匹配 / 2 校验器自身异常。
# 调用方必须接 rc 区分后两者——不能写成 if 判真假，否则异常会被当「不匹配」吞掉，
# 最后报成「来源不可达」，根因全丢。
gitea_sha256() {
  local got='' rc=0
  command -v sha256sum >/dev/null || { echo "==> 校验器异常: 本机缺少 sha256sum（coreutils），无法校验下载文件" >&2; return 2; }
  got=$(sha256sum -- "$1" 2>/dev/null) || rc=$?
  [[ $rc == 0 ]] || { echo "==> 校验器异常: sha256sum 执行失败（rc=$rc）: $1" >&2; return 2; }
  got=${got%%$'\n'*}; got=${got%% *}
  [[ ${#got} == 64 ]] || { echo "==> 校验器异常: sha256sum 未返回有效摘要（输出: $got）" >&2; return 2; }
  [[ $got == "$2" ]] && return 0
  echo "  摘要不符: 期望 $2，实际 $got"
  return 1
}

gitea_download() {
  local sha prefix url ok='' url_path rc=0
  case $ARCH in
    amd64) sha=$GITEA_SHA256_AMD64 ;;
    arm64) sha=$GITEA_SHA256_ARM64 ;;
  esac
  url_path="https://github.com/go-gitea/gitea/releases/download/v${GITEA_VERSION}/gitea-${GITEA_VERSION}-linux-${ARCH}.xz"
  for prefix in $GITEA_DL_MIRRORS ''; do
    url="${prefix}${url_path}"
    echo "==> 尝试下载: $url"
    if curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 20 --max-time 600 \
        --max-filesize 268435456 -o "$WORK/gitea.xz" "$url" 2>/dev/null; then
      rc=0; gitea_sha256 "$WORK/gitea.xz" "$sha" || rc=$?
      if [[ $rc == 0 ]]; then
        ok=1
        echo '  来源 SHA256 校验通过'
        break
      elif [[ $rc == 2 ]]; then
        gitea_fail '本地 SHA256 校验器异常（不是下载来源的问题），已中止；先排查本机校验工具再重试'
        return 1
      fi
      echo '  来源 SHA256 校验不匹配，丢弃并尝试下一来源'
    else
      echo '  来源下载失败，尝试下一来源'
    fi
    rm -f -- "$WORK/gitea.xz"
  done
  [[ -n $ok ]] || { gitea_fail '全部下载来源失败（镜像与官方直连均不可达或校验不通过）'; return 1; }
}

# 用 python3 的 lzma 解压（最小化系统可能没有 xz 命令），解出后原样核对版本号。
gitea_extract() {
  python3 - "$WORK/gitea.xz" "$WORK/gitea" <<'PY'
import lzma, shutil, sys
src, dst = sys.argv[1:]
with lzma.open(src) as s, open(dst, 'xb') as d:
    shutil.copyfileobj(s, d)
PY
  chmod 0755 -- "$WORK/gitea"
  case $("$WORK/gitea" --version 2>/dev/null) in
    "gitea version ${GITEA_VERSION}"*) : ;;
    *) gitea_fail "解出的二进制版本不是 ${GITEA_VERSION}，拒绝安装"; return 1 ;;
  esac
}

gitea_ensure_user() {
  getent group "$GITEA_USER" >/dev/null 2>&1 || groupadd --system "$GITEA_USER" || true
  if id "$GITEA_USER" >/dev/null 2>&1; then
    echo "==> 系统用户 $GITEA_USER 已存在"
  else
    command -v useradd >/dev/null || { gitea_fail "缺少工具 useradd（请预先安装）"; return 1; }
    useradd --system --shell /usr/sbin/nologin --home-dir "$GITEA_HOME" --no-create-home "$GITEA_USER" \
      || { gitea_fail "创建系统用户 $GITEA_USER 失败"; return 1; }
    echo "==> 已创建系统用户 $GITEA_USER（Gitea 拒绝以 root 运行）"
  fi
}

gitea_write_conf() {
  local dir
  GITEA_CONF_MD5=''
  [[ -f $GITEA_CONF ]] && GITEA_CONF_MD5=$(md5sum < "$GITEA_CONF" 2>/dev/null || true)
  for dir in "$GITEA_ROOT" "$GITEA_HOME" "$(dirname "$GITEA_CONF")"; do
    [[ ! -L $dir ]] || { gitea_fail "$dir 不得为软链接"; return 1; }
  done
  install -d -m 0755 -o root -g root "$GITEA_ROOT"
  install -d -m 0750 -o "$GITEA_USER" -g "$GITEA_USER" "$GITEA_HOME" "$GITEA_HOME/custom" \
    "$GITEA_HOME/data" "$GITEA_HOME/log" "$(dirname "$GITEA_CONF")"
  if [[ ! -f $GITEA_CONF ]]; then
    cat > "$GITEA_CONF" <<EOF
; 面板安装（hanyuxin-gitea）生成；重复安装会按参数改写本文件对应字段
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
    echo '==> 配置文件已存在，就地按参数更新端口/域名相关字段'
    python3 - "$GITEA_CONF" "$HTTP_PORT" "$SSH_PORT" "$DOMAIN" "$GITEA_USER" <<'PY'
import re, sys
path, http_port, ssh_port, domain, run_user = sys.argv[1:]
text = open(path, encoding='utf-8').read()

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

# 顶层（无 section 头）的 RUN_USER
if re.search(r'^\s*RUN_USER\s*=', text, re.M):
    text = re.sub(r'^\s*RUN_USER\s*=.*$', 'RUN_USER = ' + run_user, text, count=1, flags=re.M)
else:
    text = 'RUN_USER = ' + run_user + '\n' + text
set_key('server', 'HTTP_PORT', http_port)
set_key('server', 'DOMAIN', domain)
set_key('server', 'SSH_DOMAIN', domain)
set_key('server', 'SSH_PORT', ssh_port)
set_key('server', 'ROOT_URL', 'http://' + domain + ':' + http_port + '/')
set_key('server', 'START_SSH_SERVER', 'true')
open(path, 'w', encoding='utf-8').write(text)
PY
  fi
  chown "$GITEA_USER:$GITEA_USER" "$GITEA_CONF"
  chmod 0640 "$GITEA_CONF"
}

gitea_verify_service() {
  systemctl is-active --quiet gitea || return 1
  curl --noproxy '*' -fsS --max-time 10 -o /dev/null "http://127.0.0.1:$HTTP_PORT/" 2>/dev/null || return 1
}

gitea_credentials() {
  [[ -n ${PANEL_INFO_FILE:-} ]] || return 0
  python3 - "$PANEL_INFO_FILE" "$DOMAIN" "$HTTP_PORT" "$SSH_PORT" <<'PY'
import json, os, stat, sys
dst, domain, http_port, ssh_port = sys.argv[1:]
try:
    s = os.lstat(dst)
    assert stat.S_ISREG(s.st_mode) and s.st_uid == os.getuid()
    assert s.st_mode & 0o077 == 0
    with open(dst, 'w') as f:
        json.dump({'URL': 'http://%s:%s/' % (domain, http_port),
                   'PORTS': '%s,%s' % (http_port, ssh_port)}, f, ensure_ascii=False)
except Exception:
    sys.exit('无法安全写入凭据通道')
PY
}

gitea_main() {
  HTTP_PORT=${PANEL_PARAM_HTTP_PORT:-"3000"}
  SSH_PORT=${PANEL_PARAM_SSH_PORT:-"222"}
  DOMAIN=${PANEL_PARAM_DOMAIN:-""}
  [[ $HTTP_PORT =~ ^[1-9][0-9]{0,4}$ && $HTTP_PORT -le 65535 ]] \
    || { gitea_fail 'http_port 必须为 1-65535 的整数'; return 1; }
  [[ $SSH_PORT =~ ^[1-9][0-9]{0,4}$ && $SSH_PORT -le 65535 ]] \
    || { gitea_fail 'ssh_port 必须为 1-65535 的整数'; return 1; }
  [ "$HTTP_PORT" != "$SSH_PORT" ] || { gitea_fail 'http_port 与 ssh_port 不能相同'; return 1; }
  [ -n "$DOMAIN" ] || { gitea_fail '请填写参数 domain（服务器 IP 或域名，用于生成访问地址）'; return 1; }
  [[ $DOMAIN =~ ^[A-Za-z0-9._:-]+$ && ${#DOMAIN} -le 253 ]] \
    || { gitea_fail 'domain 只能是 IP 或域名（字母/数字/点/短横线）'; return 1; }

  gitea_init
  ARCH=$(gitea_arch)
  echo "==> 实例: ${PANEL_APP_NAME:-unknown} | Gitea $GITEA_VERSION | 架构 $ARCH | HTTP $HTTP_PORT / SSH $SSH_PORT | 域名 $DOMAIN"

  if [[ -f $GITEA_MARK && -x $GITEA_ROOT/gitea ]]; then
    echo '==> Gitea 已安装过，跳过安装（升级请先卸载本应用再重装）'
    # gitea_write_conf 内部会先把改写前的 md5 存进 GITEA_CONF_MD5，改完与它比即得 diff。
    gitea_write_conf
    if [[ -n $GITEA_CONF_MD5 && $GITEA_CONF_MD5 != "$(md5sum < "$GITEA_CONF" 2>/dev/null || true)" ]]; then
      # 端口预检与放行防火墙必须挂在 diff 分支里：同参二跑时新端口就是本服务自己在监听，
      # 无条件调用 check_ports 会被自己判成「已被其他进程监听」→ rc=1，幂等语义被弄坏。
      # check_ports 未设 set -e 保护，故显式 return。
      gitea_check_ports || return 1
      echo '==> 新端口占用检查通过'
      echo '==> 配置已变化，重启服务使其按新参数生效'
      systemctl restart gitea >/dev/null 2>&1 || true
      gitea_open_firewall
      # 只有真在防火墙放行过才留这条痕（GITEA_FW=none 时上面已提示「跳过本机放行」，不能再谎报已放行）
      if [ "$GITEA_FW" != none ]; then
        echo "==> 已为新端口放行防火墙（$GITEA_FW）: $HTTP_PORT/tcp $SSH_PORT/tcp"
      fi
    elif systemctl is-active --quiet gitea; then
      echo '==> 配置无变化，跳过重启'
    else
      echo '==> 配置无变化，服务未在运行，启动服务'
      systemctl start gitea >/dev/null 2>&1 || true
    fi
    echo '==> 验证服务（等待新端口监听）'
    for i in $(seq 1 20); do
      gitea_verify_service && break
      sleep 2
    done
    gitea_verify_service || {
      gitea_fail 'Gitea 已安装但服务未就绪（若刚改过端口，看 systemctl status gitea 确认重启后是否起在旧端口）'
      return 1
    }
    gitea_credentials
    echo "==> 完成: Gitea 服务运行中，访问 http://$DOMAIN:$HTTP_PORT/"
    return 0
  fi

  gitea_check_ports
  gitea_download
  echo '==> 解包并校验二进制版本'
  gitea_extract
  gitea_ensure_user
  echo "==> 安装二进制到 $GITEA_ROOT"
  gitea_write_conf
  install -m 0755 -o root -g root -- "$WORK/gitea" "$GITEA_ROOT/gitea"

  echo '==> 注册 systemd 服务（gitea，专用用户运行）'
  cat > /etc/systemd/system/gitea.service <<EOF
[Unit]
Description=Gitea (Git with a cup of tea)
After=network.target

[Service]
Type=simple
User=$GITEA_USER
Group=$GITEA_USER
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
  chmod 0644 /etc/systemd/system/gitea.service
  systemctl daemon-reload
  systemctl enable --now gitea >/dev/null 2>&1 || systemctl restart gitea >/dev/null 2>&1 || true

  gitea_open_firewall
  echo '==> 验证服务（等待监听）'
  local i
  for i in $(seq 1 20); do
    gitea_verify_service && break
    sleep 2
  done
  gitea_verify_service || { gitea_fail '服务或本机 HTTP 验证失败；排查: systemctl status gitea 与面板脚本日志'; return 1; }

  printf 'version=%s\n' "$GITEA_VERSION" > "$GITEA_MARK"
  gitea_credentials
  echo "==> 完成: Gitea 已安装并启动；请用浏览器访问 http://$DOMAIN:$HTTP_PORT/ 完成「初始配置」（管理员账号在第 1 个注册用户处设置）"
  echo "==> 提示: SSH 克隆走内置 SSH 端口 $SSH_PORT；HTTP/SSH 端口需在云安全组放行"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then gitea_main "$@"; fi
