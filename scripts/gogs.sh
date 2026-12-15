#!/bin/bash
# Gogs：轻量自托管 Git 服务（Go 单二进制，SQLite 内嵌存储），systemd 托管。
# 下载走国内加速镜像轮试、官方 GitHub 直链兜底，全部来源按固定 SHA256 强校验。
# 幂等可重复执行；app.ini 走独立路径，RUN_USER 与专用系统用户对齐（Gogs 拒绝以 root 运行）。
set -euo pipefail
umask 077

GOGS_VERSION='0.14.4'
GOGS_SHA256_AMD64='9ee864cb64688daf3b73cb1ea4b8e871ecf55b0630a50e12918de5ac19b258d0'
GOGS_SHA256_ARM64='4037dc2173ca3a3bfa69caf6390264822dc5a58fda8688911b937e90d08afbe8'
# 加速镜像在前（国内可达性优先），官方直链兜底；前缀拼在完整 GitHub URL 前。
GOGS_DL_MIRRORS='https://ghfast.top/ https://ghproxy.net/ https://mirror.ghproxy.com/ https://gh.llkk.cc/'
GOGS_USER='git'
GOGS_ROOT='/opt/gogs'
GOGS_HOME='/var/lib/gogs'
GOGS_CUSTOM='/etc/gogs'
GOGS_CONF='/etc/gogs/conf/app.ini'
GOGS_MARK='/var/lib/hanyuxin-gogs.installed'

gogs_fail() { printf '错误: %s\n' "$*" >&2; return 1; }

gogs_arch() {
  case $(uname -m) in
    x86_64|amd64) printf amd64 ;;
    aarch64|arm64) printf arm64 ;;
    *) gogs_fail '不支持的 CPU 架构（仅支持 x86_64/aarch64）'; return 1 ;;
  esac
}

gogs_tools() {
  local tool
  for tool in curl tar python3 flock systemctl install id getent md5sum sha256sum; do
    command -v "$tool" >/dev/null || { gogs_fail "缺少工具 $tool（请预先安装）"; return 1; }
  done
}

gogs_init() {
  [[ $(id -u) == 0 ]] || { gogs_fail '需要 root（面板安装任务以 root 执行）'; return 1; }
  gogs_tools
  exec 9>/run/lock/hanyuxin-gogs.lock
  flock -n 9 || { gogs_fail '其他 Gogs 安装任务正在执行'; return 1; }
  WORK=$(mktemp -d /tmp/hanyuxin-gogs.XXXXXX)
  trap 'rm -rf -- "$WORK"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
}

gogs_check_ports() {
  command -v ss >/dev/null || return 0
  if ss -tlnH "sport = :$HTTP_PORT" 2>/dev/null | grep -q .; then
    gogs_fail "HTTP 端口 $HTTP_PORT 已被其他进程监听，请先停用占用进程或换个端口再安装 Gogs"; return 1
  fi
}

gogs_open_firewall() {
  # ufw/firewall-cmd 加端口均幂等，可重复调用（首装与改参重跑都走这里）。
  # 结果记进 GOGS_FW=ufw|firewalld|none，供调用方判断要不要留痕。
  GOGS_FW=none
  if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q '^Status: active'; then
    ufw allow "$HTTP_PORT/tcp" >/dev/null 2>&1 || true
    GOGS_FW=ufw
    echo "==> 已在 ufw 放行 Gogs 端口: $HTTP_PORT/tcp"
  elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --permanent --add-port="$HTTP_PORT/tcp" >/dev/null 2>&1 || true
    firewall-cmd --add-port="$HTTP_PORT/tcp" >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
    GOGS_FW=firewalld
    echo '==> 已在 firewalld 放行 Gogs 端口'
  else
    echo "==> 未检测到生效的 ufw/firewalld，跳过本机放行；云服务器请自行在安全组放行: $HTTP_PORT"
  fi
}

# 校验文件摘要，返回三态：0 匹配 / 1 不匹配 / 2 校验器自身异常。
# 调用方必须接 rc 区分后两者——不能写成 if 判真假，否则异常会被当「不匹配」吞掉，
# 最后报成「来源不可达」，根因全丢。
gogs_sha256() {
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

gogs_download() {
  local sha prefix url ok='' url_path rc=0
  case $ARCH in
    amd64) sha=$GOGS_SHA256_AMD64 ;;
    arm64) sha=$GOGS_SHA256_ARM64 ;;
  esac
  url_path="https://github.com/gogs/gogs/releases/download/v${GOGS_VERSION}/gogs_v${GOGS_VERSION}_linux_${ARCH}.tar.gz"
  for prefix in $GOGS_DL_MIRRORS ''; do
    url="${prefix}${url_path}"
    echo "==> 尝试下载: $url"
    if curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 20 --max-time 600 \
        --max-filesize 268435456 -o "$WORK/gogs.tar.gz" "$url" 2>/dev/null; then
      rc=0; gogs_sha256 "$WORK/gogs.tar.gz" "$sha" || rc=$?
      if [[ $rc == 0 ]]; then
        ok=1
        echo '  来源 SHA256 校验通过'
        break
      elif [[ $rc == 2 ]]; then
        gogs_fail '本地 SHA256 校验器异常（不是下载来源的问题），已中止；先排查本机校验工具再重试'
        return 1
      fi
      echo '  来源 SHA256 校验不匹配，丢弃并尝试下一来源'
    else
      echo '  来源下载失败，尝试下一来源'
    fi
    rm -f -- "$WORK/gogs.tar.gz"
  done
  [[ -n $ok ]] || { gogs_fail '全部下载来源失败（镜像与官方直连均不可达或校验不通过）'; return 1; }
}

# 只解出主二进制（压缩包内的 init/systemd 模板不用），解出后核对版本号。
gogs_extract() {
  python3 - "$WORK/gogs.tar.gz" "$WORK/gogs" <<'PY'
import sys, tarfile
src, dst = sys.argv[1:]
with tarfile.open(src, 'r:gz') as tf:
    member = next(m for m in tf.getmembers() if m.name.rstrip('/') == 'gogs/gogs')
    assert member.isfile() and member.size < 128 * 1024 * 1024
    with tf.extractfile(member) as s, open(dst, 'xb') as d:
        while True:
            chunk = s.read(1024 * 1024)
            if not chunk:
                break
            d.write(chunk)
PY
  chmod 0755 -- "$WORK/gogs"
  case $("$WORK/gogs" --version 2>/dev/null) in
    "Gogs version ${GOGS_VERSION}"*) : ;;
    *) gogs_fail "解出的二进制版本不是 ${GOGS_VERSION}，拒绝安装"; return 1 ;;
  esac
}

gogs_ensure_user() {
  getent group "$GOGS_USER" >/dev/null 2>&1 || groupadd --system "$GOGS_USER" || true
  if id "$GOGS_USER" >/dev/null 2>&1; then
    echo "==> 系统用户 $GOGS_USER 已存在"
  else
    command -v useradd >/dev/null || { gogs_fail "缺少工具 useradd（请预先安装）"; return 1; }
    useradd --system --shell /usr/sbin/nologin --home-dir "$GOGS_HOME" --no-create-home "$GOGS_USER" \
      || { gogs_fail "创建系统用户 $GOGS_USER 失败"; return 1; }
    echo "==> 已创建系统用户 $GOGS_USER（Gogs 拒绝以 root 运行）"
  fi
}

gogs_write_conf() {
  local dir
  GOGS_CONF_MD5=''
  [[ -f $GOGS_CONF ]] && GOGS_CONF_MD5=$(md5sum < "$GOGS_CONF" 2>/dev/null || true)
  for dir in "$GOGS_ROOT" "$GOGS_HOME" "$GOGS_CUSTOM" "$(dirname "$GOGS_CONF")"; do
    [[ ! -L $dir ]] || { gogs_fail "$dir 不得为软链接"; return 1; }
  done
  install -d -m 0755 -o root -g root "$GOGS_ROOT" "$GOGS_CUSTOM" "$(dirname "$GOGS_CONF")"
  install -d -m 0750 -o "$GOGS_USER" -g "$GOGS_USER" "$GOGS_HOME" "$GOGS_HOME/data" \
    "$GOGS_HOME/repositories" "$GOGS_HOME/log"
  if [[ ! -f $GOGS_CONF ]]; then
    cat > "$GOGS_CONF" <<EOF
; 面板安装（hanyuxin-gogs）生成；重复安装会按参数改写本文件对应字段
RUN_USER = $GOGS_USER

[server]
DOMAIN = $DOMAIN
HTTP_PORT = $HTTP_PORT
EXTERNAL_URL = http://$DOMAIN:$HTTP_PORT/
APP_DATA_PATH = $GOGS_HOME/data
SSH_DOMAIN = $DOMAIN

[database]
TYPE = sqlite3
PATH = $GOGS_HOME/data/gogs.db

[repository]
ROOT = $GOGS_HOME/repositories

[security]
INSTALL_LOCK = true

[log]
ROOT_PATH = $GOGS_HOME/log
MODE = file
EOF
  else
    echo '==> 配置文件已存在，就地按参数更新端口/域名相关字段'
    python3 - "$GOGS_CONF" "$HTTP_PORT" "$DOMAIN" "$GOGS_USER" <<'PY'
import re, sys
path, http_port, domain, run_user = sys.argv[1:]
text = open(path, encoding='utf-8').read()

def set_key(section, key, value):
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

if re.search(r'^\s*RUN_USER\s*=', text, re.M):
    text = re.sub(r'^\s*RUN_USER\s*=.*$', 'RUN_USER = ' + run_user, text, count=1, flags=re.M)
else:
    text = 'RUN_USER = ' + run_user + '\n' + text
set_key('server', 'HTTP_PORT', http_port)
set_key('server', 'DOMAIN', domain)
set_key('server', 'EXTERNAL_URL', 'http://' + domain + ':' + http_port + '/')
set_key('server', 'SSH_DOMAIN', domain)
open(path, 'w', encoding='utf-8').write(text)
PY
  fi
  chown "$GOGS_USER:$GOGS_USER" "$GOGS_CONF"
  chmod 0640 "$GOGS_CONF"
}

gogs_verify_service() {
  systemctl is-active --quiet gogs || return 1
  curl --noproxy '*' -fsS --max-time 10 -o /dev/null "http://127.0.0.1:$HTTP_PORT/" 2>/dev/null || return 1
}

gogs_credentials() {
  [[ -n ${PANEL_INFO_FILE:-} ]] || return 0
  python3 - "$PANEL_INFO_FILE" "$DOMAIN" "$HTTP_PORT" <<'PY'
import json, os, stat, sys
dst, domain, http_port = sys.argv[1:]
try:
    s = os.lstat(dst)
    assert stat.S_ISREG(s.st_mode) and s.st_uid == os.getuid()
    assert s.st_mode & 0o077 == 0
    with open(dst, 'w') as f:
        json.dump({'URL': 'http://%s:%s/' % (domain, http_port), 'PORTS': http_port}, f, ensure_ascii=False)
except Exception:
    sys.exit('无法安全写入凭据通道')
PY
}

gogs_main() {
  HTTP_PORT=${PANEL_PARAM_HTTP_PORT:-"3001"}
  DOMAIN=${PANEL_PARAM_DOMAIN:-""}
  [[ $HTTP_PORT =~ ^[1-9][0-9]{0,4}$ && $HTTP_PORT -le 65535 ]] \
    || { gogs_fail 'http_port 必须为 1-65535 的整数'; return 1; }
  [ -n "$DOMAIN" ] || { gogs_fail '请填写参数 domain（服务器 IP 或域名，用于生成访问地址）'; return 1; }
  [[ $DOMAIN =~ ^[A-Za-z0-9._:-]+$ && ${#DOMAIN} -le 253 ]] \
    || { gogs_fail 'domain 只能是 IP 或域名（字母/数字/点/短横线）'; return 1; }

  gogs_init
  ARCH=$(gogs_arch)
  echo "==> 实例: ${PANEL_APP_NAME:-unknown} | Gogs $GOGS_VERSION | 架构 $ARCH | HTTP $HTTP_PORT | 域名 $DOMAIN"

  if [[ -f $GOGS_MARK && -x $GOGS_ROOT/gogs ]]; then
    echo '==> Gogs 已安装过，跳过安装（升级请先卸载本应用再重装）'
    # gogs_write_conf 内部会先把改写前的 md5 存进 GOGS_CONF_MD5，改完与它比即得 diff。
    gogs_write_conf
    if [[ -n $GOGS_CONF_MD5 && $GOGS_CONF_MD5 != "$(md5sum < "$GOGS_CONF" 2>/dev/null || true)" ]]; then
      # 端口预检与放行防火墙必须挂在 diff 分支里：同参二跑时新端口就是本服务自己在监听，
      # 无条件调用 check_ports 会被自己判成「已被其他进程监听」→ rc=1，幂等语义被弄坏。
      # check_ports 未设 set -e 保护，故显式 return。
      gogs_check_ports || return 1
      echo '==> 新端口占用检查通过'
      echo '==> 配置已变化，重启服务使其按新参数生效'
      systemctl restart gogs >/dev/null 2>&1 || true
      gogs_open_firewall
      # 只有真在防火墙放行过才留这条痕（GOGS_FW=none 时上面已提示「跳过本机放行」，不能再谎报已放行）
      if [ "$GOGS_FW" != none ]; then
        echo "==> 已为新端口放行防火墙（$GOGS_FW）: $HTTP_PORT/tcp"
      fi
    elif systemctl is-active --quiet gogs; then
      echo '==> 配置无变化，跳过重启'
    else
      echo '==> 配置无变化，服务未在运行，启动服务'
      systemctl start gogs >/dev/null 2>&1 || true
    fi
    echo '==> 验证服务（等待新端口监听）'
    for i in $(seq 1 20); do
      gogs_verify_service && break
      sleep 2
    done
    gogs_verify_service || {
      gogs_fail 'Gogs 已安装但服务未就绪（若刚改过端口，看 systemctl status gogs 确认重启后是否起在旧端口）'
      return 1
    }
    gogs_credentials
    echo "==> 完成: Gogs 服务运行中，访问 http://$DOMAIN:$HTTP_PORT/"
    return 0
  fi

  gogs_check_ports
  gogs_download
  echo '==> 解包并校验二进制版本'
  gogs_extract
  gogs_ensure_user
  echo "==> 安装二进制到 $GOGS_ROOT"
  gogs_write_conf
  install -m 0755 -o root -g root -- "$WORK/gogs" "$GOGS_ROOT/gogs"

  echo '==> 注册 systemd 服务（gogs，专用用户运行）'
  cat > /etc/systemd/system/gogs.service <<EOF
[Unit]
Description=Gogs
After=network.target

[Service]
Type=simple
User=$GOGS_USER
Group=$GOGS_USER
WorkingDirectory=$GOGS_HOME
Environment=USER=$GOGS_USER
Environment=HOME=$GOGS_HOME
Environment=GOGS_CUSTOM=$GOGS_CUSTOM
ExecStart=$GOGS_ROOT/gogs web --config $GOGS_CONF
Restart=on-failure
RestartSec=5
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF
  chmod 0644 /etc/systemd/system/gogs.service
  systemctl daemon-reload
  systemctl enable --now gogs >/dev/null 2>&1 || systemctl restart gogs >/dev/null 2>&1 || true

  gogs_open_firewall
  echo '==> 验证服务（等待监听）'
  local i
  for i in $(seq 1 20); do
    gogs_verify_service && break
    sleep 2
  done
  gogs_verify_service || { gogs_fail '服务或本机 HTTP 验证失败；排查: systemctl status gogs 与面板脚本日志'; return 1; }

  printf 'version=%s\n' "$GOGS_VERSION" > "$GOGS_MARK"
  gogs_credentials
  echo "==> 完成: Gogs 已安装并启动；请用浏览器访问 http://$DOMAIN:$HTTP_PORT/ 完成「初始配置」（管理员账号在第 1 个注册用户处设置）"
  echo '==> 提示: 配置在独立路径 /etc/gogs/conf/app.ini，数据在 /var/lib/gogs；HTTP 端口需在云安全组放行'
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then gogs_main "$@"; fi
