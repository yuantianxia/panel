#!/bin/bash
# GitLab CE：社区版代码托管平台（走 TUNA apt 源安装 + 官方 keyring 校验源签名）。
# 参数只走 PANEL_PARAM_EXTERNAL_URL；幂等可重复执行；凭据仅写 PANEL_INFO_FILE，日志不出现明文密码。
set -euo pipefail
umask 077

GLCE_VERSION='19.6.3-ce.0'
GLCE_MIRROR='https://mirrors.tuna.tsinghua.edu.cn/gitlab-ce/ubuntu'
GLCE_KEY_URL='https://packages.gitlab.com/gpg.key'
GLCE_KEY_FPR='F6403F6544A38863DAA0B6E03F01618A51312F3F'
GLCE_KEYRING='/usr/share/keyrings/hanyuxin-gitlab-ce.asc'
GLCE_LIST='/etc/apt/sources.list.d/hanyuxin-gitlab-ce.list'
GLCE_RB='/etc/gitlab/gitlab.rb'
GLCE_PASSFILE='/etc/gitlab/initial_root_password'
GLCE_MARK='/var/lib/hanyuxin-gitlab-ce.installed'
GLCE_PORTS='80,443'

glce_fail() { printf '错误: %s\n' "$*" >&2; return 1; }

# ---- 系统与环境 ----

glce_distro() {
  [[ -r /etc/os-release ]] || { glce_fail '无法读取 /etc/os-release，本应用仅支持 Ubuntu（经 apt 源安装 gitlab-ce）'; return 1; }
  OS_ID=$(. /etc/os-release && printf '%s' "${ID:-}")
  OS_CODENAME=$(. /etc/os-release && printf '%s' "${VERSION_CODENAME:-}")
  [[ $OS_ID == ubuntu ]] || { glce_fail "当前系统为 ${OS_ID:-未知}，本应用仅支持 Ubuntu（apt 源装 gitlab-ce）。Debian/CentOS 请改用官方安装方式"; return 1; }
  [[ $OS_CODENAME =~ ^[a-z]+$ ]] || { glce_fail "无法从 /etc/os-release 取到 VERSION_CODENAME（当前: ${OS_CODENAME:-空}）"; return 1; }
  echo "==> 系统: ubuntu $OS_CODENAME；apt 源: $GLCE_MIRROR/$OS_CODENAME"
}

glce_check_resources() {
  local mem disk
  mem=$(awk '/^MemTotal:/ {printf "%d", $2/1024}' /proc/meminfo 2>/dev/null || echo 0)
  if (( mem < 3800 )); then
    echo "==> 提示: 当前内存 ${mem}MB，GitLab CE 官方建议 ≥4GB；内存偏小安装会很慢或被 OOM 杀掉（可先加 swap）"
  fi
  disk=$(df -Pm / | awk 'NR==2 {print $4}' 2>/dev/null || echo 0)
  if (( disk < 4096 )); then
    glce_fail "根分区剩余空间仅 ${disk}MB。GitLab CE 安装约需 4GB（含 deb 缓存与依赖），请先清理磁盘或扩容后再安装"
    return 1
  fi
  if (( disk < 10240 )); then
    echo "==> 提示: 根分区剩余 ${disk}MB，GitLab CE 需约 4GB 安装 + 后续仓库数据增长，建议 ≥10GB"
  fi
}

# 端口占用检查：只在首次安装（未装 gitlab-ce）时做，避免误拦本机已有 GitLab
glce_check_ports() {
  command -v ss >/dev/null || return 0
  local p
  for p in $(printf '%s' "$GLCE_PORTS" | tr ',' ' '); do
    if ss -tlnH "sport = :$p" 2>/dev/null | grep -q .; then
      glce_fail "端口 $p 已被其他进程监听。GitLab CE 需要该端口（由 external_url 决定），请先停用占用进程（如已有 nginx/apache）后再安装"
      return 1
    fi
  done
}

glce_installed() {
  dpkg-query -W -f='${Status}' gitlab-ce 2>/dev/null | grep -qx 'install ok installed'
}

# ---- apt 源与签名校验 ----

glce_fetch_key() {
  local out=$1
  echo "==> 获取 GitLab 仓库签名密钥: $GLCE_KEY_URL"
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 3 --connect-timeout 10 --max-time 60 \
    --max-filesize 65536 -o "$out" "$GLCE_KEY_URL" 2>/dev/null \
    || { glce_fail '无法获取 GitLab 仓库签名密钥（packages.gitlab.com/gpg.key 不可达）'; return 1; }
}

# 解析 OpenPGP 公钥包并核对指纹（不依赖 gnupg，纯标准库）
glce_verify_key() {
  python3 - "$1" "$GLCE_KEY_FPR" <<'PY'
import base64, hashlib, sys
path, expected = sys.argv[1], sys.argv[2].upper()
lines = open(path, 'r', encoding='ascii', errors='replace').read().split('\n')
body = [l for l in lines if l and not l.startswith('-----') and not l.startswith('=') and ':' not in l]
try:
    data = base64.b64decode(''.join(body))
except Exception:
    raise SystemExit('密钥文件不是有效的 OpenPGP 公钥')
i = 0
while i < len(data):
    hdr = data[i]
    if hdr & 0x80 != 0x80:
        raise SystemExit('密钥文件不是有效的 OpenPGP 公钥')
    if hdr & 0x40:
        tag, lt = (hdr >> 2) & 0x3f, data[i + 1]
        if lt < 192:
            ln, i = lt, i + 2
        elif lt < 224:
            ln, i = ((lt - 192) << 8) + data[i + 2] + 192, i + 3
        elif lt == 255:
            ln, i = int.from_bytes(data[i + 2:i + 6], 'big'), i + 6
        else:
            raise SystemExit('不支持的密钥包格式')
    else:
        tag, lt = (hdr >> 2) & 0x0f, hdr & 3
        if lt == 0:
            ln, i = data[i + 1], i + 2
        elif lt == 1:
            ln, i = int.from_bytes(data[i + 1:i + 3], 'big'), i + 3
        elif lt == 2:
            ln, i = int.from_bytes(data[i + 1:i + 5], 'big'), i + 5
        else:
            raise SystemExit('不支持的密钥包格式')
    pkt = data[i:i + ln]
    if tag in (6, 14):
        fpr = hashlib.sha1(b'\x99' + len(pkt).to_bytes(2, 'big') + pkt).hexdigest().upper()
        if fpr == expected:
            print('==> 签名密钥指纹匹配:', expected)
            raise SystemExit(0)
    i += ln
raise SystemExit('GitLab 仓库签名密钥指纹不匹配（期望 %s），拒绝写入 keyring' % expected)
PY
}

glce_write_keyring() {
  local tmp="$WORK/gitlab.gpg.key"
  glce_fetch_key "$tmp"
  glce_verify_key "$tmp" || return 1
  install -d -m 0755 /usr/share/keyrings
  install -m 0644 -- "$tmp" "$GLCE_KEYRING"
}

glce_write_list() {
  local want
  want="deb [signed-by=$GLCE_KEYRING] $GLCE_MIRROR/$OS_CODENAME $OS_CODENAME main"
  if [[ -f $GLCE_LIST && ! -L $GLCE_LIST ]] && [ "$(cat "$GLCE_LIST")" = "$want" ]; then
    echo '==> apt 源已是目标内容，跳过写入'
  else
    printf '%s\n' "$want" > "$GLCE_LIST"
    chmod 0644 "$GLCE_LIST"
    echo "==> 已写入独立 apt 源文件: $GLCE_LIST"
  fi
}

glce_ensure_source() {
  glce_write_keyring
  glce_write_list
  echo '==> 刷新 apt 索引（gitlab 源需通过 keyring 的 InRelease 签名校验）'
  local log="$WORK/apt-update.log"
  if ! apt-get update -o Acquire::Retries=2 >"$log" 2>&1; then
    tail -n 30 "$log" >&2 || true
    if grep -Eiq "(NO_PUBKEY|is not signed|signatures? (couldn)'?t be verified|GPG error)" "$log" && grep -q gitlab "$log"; then
      glce_fail "gitlab-ce 源签名校验不通过（keyring 或源不匹配），拒绝继续安装"
    elif grep -q gitlab "$log"; then
      glce_fail 'gitlab-ce 源刷新失败（源不可达或索引损坏）'
    fi
    echo '==> 提示: 其他 apt 源刷新失败；若依赖解析失败请先修复系统 apt 源后重试'
  fi
  if ! find /var/lib/apt/lists -maxdepth 1 -name '*gitlab*InRelease' -print -quit 2>/dev/null | grep -q .; then
    glce_fail '未取到 gitlab-ce 源的 InRelease 索引，无法确认源签名校验通过（检查源可达性与 keyring）'
    return 1
  fi
  echo '==> GitLab 源 InRelease 索引已就位（签名由 apt 用 keyring 校验通过）'
}

# ---- 安装 ----

glce_install() {
  local ver pkg
  echo "==> 解析 gitlab-ce 可安装版本（优先固定 $GLCE_VERSION）"
  ver=$(apt-cache madison gitlab-ce 2>/dev/null | grep -F "$GLCE_VERSION" | head -n 1 | awk -F'|' '{gsub(/ /,"",$2); print $2}' || true)
  if [[ -n $ver ]]; then
    pkg="gitlab-ce=$ver"
  else
    pkg='gitlab-ce'
    echo '==> 提示: 源中未找到固定版本，改为安装源提供的最新版 gitlab-ce'
  fi
  echo "==> 开始安装 $pkg（含依赖与首次 reconfigure，约需 5-15 分钟，请耐心等待）"
  # EXTERNAL_URL 传给 deb 的 postinst，首次安装即写入 gitlab.rb 并只 reconfigure 一次。
  # 输出实时打屏留痕（30 分钟限时下便于判断卡在哪一步），同时存一份供失败排查。
  if ! EXTERNAL_URL="$EXTERNAL_URL" DEBIAN_FRONTEND=noninteractive apt-get install -y \
      -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold "$pkg" \
      2>&1 | tee "$WORK/apt-install.log"; then
    glce_fail 'gitlab-ce 安装失败（apt 输出见上；可查看 /var/log/gitlab 与 /var/log/apt/term.log 排查）'
    return 1
  fi
  glce_installed || { glce_fail 'apt 返回成功但 dpkg 中未见 gitlab-ce 已安装状态'; return 1; }
  echo '==> gitlab-ce 安装完成'
}

# ---- external_url 幂等写入 ----

glce_set_external_url() {
  local changed
  changed=$(python3 - "$GLCE_RB" "$EXTERNAL_URL" <<'PY'
import os, re, sys
path, url = sys.argv[1:]
line = 'external_url "%s"' % url
pattern = re.compile(r'(?m)^[ \t]*external_url[ \t]+(.*)$')
if not os.path.exists(path):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, 'w') as f:
        f.write('# 由寒语馨面板 gitlab-ce 脚本维护（external_url 由参数决定）\n' + line + '\n')
    os.chmod(path, 0o600)
    print('1')
    raise SystemExit(0)
with open(path) as f:
    text = f.read()
m = pattern.search(text)
if m and m.group(1).strip().strip('"').strip("'") == url:
    print('0')
    raise SystemExit(0)
new = pattern.sub(line, text, count=1) if m else (
    (text if text.endswith('\n') or not text else text + '\n') + line + '\n')
if new != text:
    with open(path, 'w') as f:
        f.write(new)
print('1')
PY
)
  GLCE_RB_CHANGED=0
  if [[ $changed == 1 ]]; then
    GLCE_RB_CHANGED=1
    echo "==> 已写入 $GLCE_RB: external_url \"$EXTERNAL_URL\""
  else
    echo '==> external_url 已是目标值，无需改动'
  fi
}

glce_reconfigure() {
  echo '==> 执行 gitlab-ctl reconfigure（应用配置变更，约 3-8 分钟）'
  if ! gitlab-ctl reconfigure 2>&1 | tee "$WORK/reconfigure.log"; then
    glce_fail 'gitlab-ctl reconfigure 失败（输出见上；排查: sudo gitlab-ctl reconfigure 与 /var/log/gitlab）'
    return 1
  fi
  echo '==> reconfigure 完成'
}

glce_verify() {
  gitlab-ctl status >/dev/null 2>&1 || { echo '==> 服务未全部就绪，尝试启动'; gitlab-ctl start >/dev/null 2>&1 || true; }
  local scheme host port path
  if [[ $EXTERNAL_URL =~ ^(https?)://([^/:]+)(:([0-9]+))?(/.*)?$ ]]; then
    scheme=${BASH_REMATCH[1]}
    host=${BASH_REMATCH[2]}
    port=${BASH_REMATCH[4]:-}
    path=${BASH_REMATCH[5]:-}
    if [ -z "$port" ]; then
      if [ "$scheme" = https ]; then port=443; else port=80; fi
    fi
    local hosthdr="$host"
    if [ "$port" != 80 ] && [ "$port" != 443 ]; then hosthdr="$host:$port"; fi
    local tries=8
    while (( tries > 0 )); do
      if curl --noproxy '*' -k -fsS --max-time 8 -o /dev/null \
          -H "Host: $hosthdr" \
          "$scheme://127.0.0.1:$port${path%/}/users/sign_in" 2>/dev/null; then
        echo "==> 本机 HTTP 验证通过（$scheme $host:$port）"
        return 0
      fi
      tries=$((tries - 1))
      (( tries > 0 )) && sleep 5
    done
    echo '==> 提示: 本机 HTTP 探测未通过（服务仍在启动，或 external_url 域名/Host 与预期不一致）'
  fi
  gitlab-ctl status >/dev/null 2>&1 || { glce_fail 'GitLab 服务未就绪；排查: sudo gitlab-ctl status 与 /var/log/gitlab/'; return 1; }
  echo '==> gitlab-ctl 进程检查通过；请用浏览器访问确认'
}

glce_open_firewall() {
  local ports=$GLCE_PORTS p
  if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q '^Status: active'; then
    for p in $(printf '%s' "$ports" | tr ',' ' '); do ufw allow "$p/tcp" >/dev/null 2>&1 || true; done
    echo '==> 已在 ufw 放行 HTTP/HTTPS 端口'
  elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    for p in $(printf '%s' "$ports" | tr ',' ' '); do
      firewall-cmd --permanent --add-port="$p/tcp" >/dev/null 2>&1 || true
      firewall-cmd --add-port="$p/tcp" >/dev/null 2>&1 || true
    done
    firewall-cmd --reload >/dev/null 2>&1 || true
    echo '==> 已在 firewalld 放行 HTTP/HTTPS 端口'
  else
    echo "==> 未检测到生效的 ufw/firewalld，跳过本机放行；云服务器请自行在安全组放行: $ports"
  fi
}

# 凭据只走面板受限通道：密码从 /etc/gitlab/initial_root_password 直读，不落日志
glce_write_info() {
  if [[ -z ${PANEL_INFO_FILE:-} || ! -f $PANEL_INFO_FILE || -L $PANEL_INFO_FILE ]]; then
    echo "==> 未提供受限凭据通道；初始 root 密码在 $GLCE_PASSFILE（登录后即失效/24 小时后自动清理），请自行查看"
    return 0
  fi
  if python3 - "$PANEL_INFO_FILE" "$EXTERNAL_URL" "$GLCE_PORTS" "$GLCE_PASSFILE" <<'PY'
import json, os, stat, sys
dst, url, ports, passfile = sys.argv[1:]
try:
    s = os.lstat(dst)
    assert stat.S_ISREG(s.st_mode) and s.st_uid == os.getuid() and s.st_mode & 0o077 == 0
    parent = os.stat(os.path.dirname(os.path.abspath(dst)))
    assert parent.st_uid == os.getuid() and parent.st_mode & 0o077 == 0
    password = ''
    if os.path.exists(passfile):
        with open(passfile) as f:
            for line in f:
                if line.startswith('Password:'):
                    password = line.split(':', 1)[1].strip()
                    break
    data = {'URL': url, 'USER': 'root', 'PORTS': ports}
    if password:
        data['PASS'] = password
    with open(dst, 'w') as f:
        json.dump(data, f, ensure_ascii=False)
except Exception:
    sys.exit('凭据通道校验失败')
PY
  then
    echo '==> 管理员凭据（root）已写入面板「登录信息」'
  else
    echo "==> 提示: 凭据通道写入失败；初始 root 密码在 $GLCE_PASSFILE，请自行查看"
  fi
  if [[ ! -s $GLCE_PASSFILE ]]; then
    echo '==> 提示: 未找到初始密码文件（已登录过或超 24 小时）；重置: sudo gitlab-rake "gitlab:password:reset[root]"'
  fi
}

# 由 external_url 推出需放行/检查的端口
glce_derive_ports() {
  local scheme host port path
  if [[ $EXTERNAL_URL =~ ^(https?)://([^/:]+)(:([0-9]+))?(/.*)?$ ]]; then
    scheme=${BASH_REMATCH[1]}
    port=${BASH_REMATCH[4]:-}
    if [ -z "$port" ]; then
      if [ "$scheme" = https ]; then port=443; else port=80; fi
    fi
    GLCE_PORTS="$port"
    if [ "$port" != 80 ] && [ "$port" != 443 ]; then GLCE_PORTS="$port,80,443"; fi
  else
    GLCE_PORTS='80,443'
  fi
}

glce_main() {
  EXTERNAL_URL=${PANEL_PARAM_EXTERNAL_URL:-}
  [ -n "$EXTERNAL_URL" ] || { glce_fail '请填写参数 external_url（如 http://gitlab.example.com 或 http://1.2.3.4:8080）'; return 1; }
  [[ $EXTERNAL_URL =~ ^https?://[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]{1,5})?(/[A-Za-z0-9._~/-]*)?$ ]] \
    || { glce_fail "参数 external_url 无效（须为 http(s)://主机[:端口][/路径]，不含空格引号；当前: $EXTERNAL_URL）"; return 1; }

  [[ $(id -u) == 0 ]] || { glce_fail '需要 root（面板安装任务以 root 执行）'; return 1; }
  local tool
  for tool in python3 curl flock dpkg-query apt-get apt-cache systemctl grep mktemp; do
    command -v "$tool" >/dev/null || { glce_fail "缺少工具 $tool（请预先安装）"; return 1; }
  done

  exec 9>/run/lock/hanyuxin-gitlab-ce.lock
  flock -n 9 || { glce_fail '其他 GitLab CE 安装任务正在执行'; return 1; }
  WORK=$(mktemp -d /tmp/hanyuxin-gitlab-ce.XXXXXX)
  trap 'rm -rf -- "$WORK"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM

  glce_distro
  glce_derive_ports
  echo "==> 实例: ${PANEL_APP_NAME:-unknown} | 目标版本 gitlab-ce $GLCE_VERSION | external_url=$EXTERNAL_URL"

  if glce_installed; then
    echo '==> 检测到 gitlab-ce 已安装（dpkg 状态 installed），跳过 apt 安装——幂等短路'
    if [ -f $GLCE_MARK ]; then echo "==> 安装标记: $(tr '\n' ' ' < "$GLCE_MARK")"; fi
    glce_set_external_url
    if [[ $GLCE_RB_CHANGED == 1 ]]; then
      glce_reconfigure
    else
      echo '==> 配置未变化，跳过 reconfigure'
      gitlab-ctl status >/dev/null 2>&1 || { echo '==> 服务未运行，尝试启动'; gitlab-ctl start >/dev/null 2>&1 || true; }
    fi
    glce_verify
    glce_open_firewall
    glce_write_info
    printf 'version=%s\nexternal_url=%s\n' "$GLCE_VERSION" "$EXTERNAL_URL" > "$GLCE_MARK"
    echo '==> 完成: GitLab CE 已就绪（幂等重跑未重新安装）'
    return 0
  fi

  glce_check_resources
  glce_check_ports
  glce_ensure_source
  glce_install
  glce_set_external_url
  # postinst 已在首次安装时按 EXTERNAL_URL 完成过一次 reconfigure；仅当配置确有变化才补跑
  if [[ $GLCE_RB_CHANGED == 1 ]]; then glce_reconfigure; fi
  echo '==> 校验服务状态'
  glce_verify
  glce_open_firewall
  glce_write_info
  printf 'version=%s\nexternal_url=%s\n' "$GLCE_VERSION" "$EXTERNAL_URL" > "$GLCE_MARK"
  echo "==> 完成: GitLab CE 已安装，访问 $EXTERNAL_URL（初始账号 root）"
  echo '==> 提示: 云服务器请在安全组放行 80/443；卸载本应用不会移除 GitLab（清理: apt-get purge gitlab-ce）'
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then glce_main "$@"; fi
