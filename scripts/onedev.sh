#!/bin/bash
# OneDev：自托管 Git 服务（issues/PR/CI/packages；发行包自带 JVM wrapper，systemd 单元 onedev.server）。
# 上游只提供滚动 onedev-latest.tar.gz（无版本化 URL、无国内镜像）：直连 code.onedev.io，
# 并与 tar.gz 同源取 sidecar 摘要（.sha256）现取现比，不写死摘要/版本；取不到或不符一律拒装。
# 前置：需已安装 Java 17+（包内 conf/wrapper.conf: wrapper.java.version.min=17），本脚本不自动装 JVM。
# 幂等可重复执行；不预置管理员口令（首访 Web 向导创建），PANEL_INFO_FILE 只写访问地址与端口。
set -euo pipefail
umask 077

OD_URL='https://code.onedev.io/onedev/server/~sites/public/onedev-latest.tar.gz'
OD_SHA256_URL="${OD_URL}.sha256"
OD_TARBALL='onedev-latest.tar.gz'
OD_ROOT=/opt/onedev
OD_PROPS="$OD_ROOT/conf/server.properties"
OD_WRAPPER="$OD_ROOT/conf/wrapper.conf"
OD_UNIT_NAME='onedev.server.service'
OD_UNIT="/etc/systemd/system/$OD_UNIT_NAME"
OD_USER=onedev
OD_MARK=/var/lib/hanyuxin-onedev.installed
# 包内 conf/server.properties 写死的集群发现端口：单机不组集群，不暴露为参数（注释里说清），
# 但用户填的 web/ssh 端口撞上它就必然起不来，所以提前拒。
OD_CLUSTER_PORT=5710
OD_JAVA_MIN=17
OD_MEM_MIN=10
OD_MEM_MAX=90
# 单来源直连、不轮试：--max-time 是「每次尝试」的上限（1500s 覆盖 190MB 级下载），
# --retry 2 最多 3 次尝试；--retry-max-time 1200 把含重试的总时长收敛住，
# 否则最坏 3×1500=4500s 会超面板执行引擎的 30 分钟总限时（留足安装 + 首启时间）。
OD_DL_MAX_TIME=1500
OD_DL_RETRY_MAX_TIME=1200

od_fail() { printf '错误: %s\n' "$*" >&2; return 1; }

# 拉起服务的 systemctl 调用：9>&- 关掉并发锁 fd，别让服务进程继承它（否则服务活着，锁就一直被占）
od_systemctl() { systemctl "$@" 9>&-; }

od_arch_ok() {
  case $(uname -m) in
    x86_64|amd64) return 0 ;;   # 包内 boot/ 同时带 wrapper-linux-x86-64 与 wrapper-linux-arm-64，单包双架构
    aarch64|arm64) return 0 ;;
    *) return 1 ;;
  esac
}

od_port_ok() { [[ $1 =~ ^[1-9][0-9]{0,4}$ && $1 -ge 1 && $1 -le 65535 ]]; }

od_open_firewall() {
  local p
  for p in "$WEB_PORT" "$SSH_PORT"; do
    if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q '^Status: active'; then
      ufw allow "$p/tcp" >/dev/null 2>&1 || true
    elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
      firewall-cmd --permanent --add-port="$p/tcp" >/dev/null 2>&1 || true
      firewall-cmd --add-port="$p/tcp" >/dev/null 2>&1 || true
    fi
  done
  if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q '^Status: active'; then
    echo "==> 已在 ufw 放行 Web 与 SSH 端口: $WEB_PORT/tcp $SSH_PORT/tcp"
  elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --reload >/dev/null 2>&1 || true
    echo "==> 已在 firewalld 放行 Web 与 SSH 端口: $WEB_PORT/tcp $SSH_PORT/tcp"
  else
    echo "==> 未检测到生效的 ufw/firewalld，跳过本机放行；云服务器请自行在安全组放行: $WEB_PORT/tcp 与 $SSH_PORT/tcp"
  fi
}

od_port_free() {
  command -v ss >/dev/null || return 0
  ! ss -tlnH "sport = :$1" 2>/dev/null | grep -q .
}

# 端口是否正由本 unit 自己监听：服务在跑，且该端口就是当前 conf 里的 http_port / ssh_port。
# 用于已装状态下互换 web_port↔ssh_port（新端口被本服务旧配置占着，不能当成「被别人占用」拦下）。
od_port_own() {
  local p=$1 cur_web=$2 cur_ssh=$3
  [[ -n $cur_web || -n $cur_ssh ]] || return 1
  systemctl is-active --quiet "$OD_UNIT_NAME" || return 1
  [[ $p == "$cur_web" || $p == "$cur_ssh" ]]
}

# 校验文件摘要，三态：0 匹配 / 1 不匹配 / 2 校验没能完成（校验器或输入不可用，不是「摘要不符」）
od_sha256() {
  local got='' rc=0
  command -v sha256sum >/dev/null || { echo '==> 校验器异常: 本机缺少 sha256sum（coreutils），无法校验下载文件' >&2; return 2; }
  [[ -f $1 && -r $1 ]] || { echo "==> 校验未能完成: 输入文件不存在或不可读: $1" >&2; return 2; }
  got=$(sha256sum -- "$1" 2>/dev/null) || rc=$?
  [[ $rc == 0 ]] || { echo "==> 校验器异常: sha256sum 执行失败（rc=$rc）: $1" >&2; return 2; }
  got=${got%%$'\n'*}; got=${got%% *}
  [[ ${#got} == 64 ]] || { echo "==> 校验器异常: sha256sum 未返回有效摘要（输出: $got）" >&2; return 2; }
  [[ $got == "$2" ]] && return 0
  echo "  摘要不符: 期望 $2，实际 $got"
  return 1
}

# 同源 sidecar 摘要：<64位hex>  onedev-latest.tar.gz。取不到/格式不合法/文件名对不上 → 一律失败中止。
od_sidecar_digest() {
  local body digest fname
  echo "==> 取同源摘要 sidecar: $OD_SHA256_URL"
  body=$(curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --connect-timeout 20 \
      --max-time 60 --max-filesize 4096 "$OD_SHA256_URL" 2>/dev/null) \
    || { od_fail '同源摘要 sidecar 获取失败（code.onedev.io 不可达或被拒）——没有摘要就不安装，也不允许跳过校验'; return 1; }
  body=${body%%$'\n'*}
  digest=$(printf '%s' "$body" | tr -s ' \t' ' ' | cut -d' ' -f1 | tr 'A-F' 'a-f')
  fname=$(printf '%s' "$body" | tr -s ' \t' ' ' | cut -d' ' -f2 | sed 's/^\*//')
  [[ $digest =~ ^[0-9a-f]{64}$ ]] \
    || { od_fail "同源摘要 sidecar 格式不合法（首字段不是 64 位 hex 摘要）: $(printf '%s' "$body" | cut -c1-120)"; return 1; }
  # 文件名必须精确等于 $OD_TARBALL：sidecar 只给摘要不给文件名（空文件名）也不能放行，
  # 否则「空文件名 sidecar」会被当成合法采信。
  if [[ $fname != "$OD_TARBALL" ]]; then
    od_fail "同源摘要 sidecar 指向的文件不是 $OD_TARBALL（而是 ${fname:-<无文件名>}），拒绝采信"; return 1
  fi
  OD_EXPECT_SHA=$digest
  echo "==> 同源 sidecar 摘要: $OD_EXPECT_SHA"
}

od_download() {
  local out="$WORK/$OD_TARBALL" rc=0
  # 本轮无国内镜像：ghfast/ghproxy 之类前缀代理只覆盖 github.com，OneDev 不在 GitHub 发资产，
  # 因此不设镜像轮试，直连 code.onedev.io。
  echo "==> 无国内镜像，直连下载: $OD_URL"
  # --max-time 每次尝试 1500s，--retry-max-time 1200s 把含重试的总时长收敛（不超 30 分钟总限时）
  curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 --retry-max-time "$OD_DL_RETRY_MAX_TIME" \
      --connect-timeout 20 --max-time "$OD_DL_MAX_TIME" --max-filesize 536870912 -o "$out" "$OD_URL" \
    || { od_fail '下载失败（code.onedev.io 不可达），请检查网络后重试'; return 1; }
  [[ -f $out && -r $out ]] || { od_fail '下载失败（未落盘或不可读），请检查网络后重试'; return 1; }
  echo "==> 下载完成: $(stat -c %s -- "$out") 字节"
  od_sha256 "$out" "$OD_EXPECT_SHA" || rc=$?
  if [[ $rc == 0 ]]; then
    echo "==> SHA256 校验通过（与同源 sidecar 一致）: $OD_EXPECT_SHA"
    return 0
  fi
  if [[ $rc == 2 ]]; then
    od_fail '本地 SHA256 校验未能完成（不是下载来源的问题），已中止；根因见上一行'; return 1
  fi
  od_fail "下载物摘要与同源 sidecar 不一致，拒绝安装（滚动包可能刚被上游替换，重试即可）"; return 1
}

# 就地改写 conf（只动本次参数对应的键，其余原样），输出 changed/unchanged
od_apply_params() {
  python3 - "$OD_PROPS" "$OD_WRAPPER" "$WEB_PORT" "$SSH_PORT" "$MAX_MEM_PERCENT" "$OD_JAVA_BIN" <<'PY'
import re, sys
props_path, wrapper_path, web, ssh, mem, java_bin = sys.argv[1:]
wanted = {
    props_path: {'http_port': web, 'ssh_port': ssh},
    wrapper_path: {'set.default.max_memory_percent': mem, 'wrapper.java.command': java_bin},
}
changed = []
for path, kv in wanted.items():
    with open(path, encoding='utf-8') as f:
        text = f.read()
    lines = text.splitlines()
    seen = set()
    for i, line in enumerate(lines):
        m = re.match(r'^\s*([A-Za-z0-9_.-]+)\s*=', line)
        if m and m.group(1) in kv:
            key = m.group(1)
            seen.add(key)
            lines[i] = key + '=' + kv[key]
    for key, val in kv.items():
        if key not in seen:
            lines.append(key + '=' + val)
    new = '\n'.join(lines) + '\n'
    if new != text:
        with open(path, 'w', encoding='utf-8') as f:
            f.write(new)
        changed.extend(sorted(kv))
print('changed' if changed else 'unchanged')
PY
}

od_verify_service() {
  systemctl is-active --quiet "$OD_UNIT_NAME" || return 1
  # 首启要初始化内嵌数据库，探测失败是常态，别把 curl 的报错刷进面板日志
  curl --noproxy '*' -fs --max-time 10 -o /dev/null "http://127.0.0.1:$WEB_PORT/" 2>/dev/null || return 1
}

od_info_file() {
  if [[ -z ${PANEL_INFO_FILE:-} ]]; then
    echo "==> 未提供 PANEL_INFO_FILE，访问地址未回显；本机访问: http://127.0.0.1:${WEB_PORT}/"
    return 0
  fi
  [[ ! -L $PANEL_INFO_FILE ]] || { od_fail '凭据通道异常（符号链接），拒绝写入'; return 1; }
  # 不预置管理员口令（首访 Web 向导创建），所以这里只有地址与端口，不含 USER/PASS
  printf '%s\n' "{\"URL\":\"http://127.0.0.1:${WEB_PORT}/\",\"PORTS\":\"${WEB_PORT},${SSH_PORT}\"}" > "$PANEL_INFO_FILE" \
    || { od_fail '登录信息通道写入失败'; return 1; }
  chmod 0600 -- "$PANEL_INFO_FILE"
  echo '==> 访问地址与端口已写入面板「登录信息」'
}

od_java_check() {
  local ver
  OD_JAVA_BIN=$(command -v java || true)
  [[ -n $OD_JAVA_BIN ]] || {
    od_fail "未检测到 Java 运行环境。OneDev 需 Java ${OD_JAVA_MIN}+（包内 wrapper.java.version.min=${OD_JAVA_MIN}），请先在软件商店安装「java-env」应用并选择 ${OD_JAVA_MIN} 及以上版本后再安装，本脚本不自动安装 JVM"
    return 1
  }
  OD_JAVA_BIN=$(readlink -f -- "$OD_JAVA_BIN" 2>/dev/null || printf '%s' "$OD_JAVA_BIN")
  # 解析成绝对路径写进 conf/wrapper.conf（wrapper.java.command=），跟着 systemd 的 PATH 跑会飘；
  # wrapper.conf 一行一值不支持引号，路径含空白就写不进去，直接拒。
  [[ $OD_JAVA_BIN != *[[:space:]]* ]] \
    || { od_fail "java 路径含空白字符（$OD_JAVA_BIN），wrapper.conf 无法记录；请把 Java 装到无空白的路径（如商店 java-env 的 /opt/java）"; return 1; }
  "$OD_JAVA_BIN" -version >/dev/null 2>&1 || { od_fail "Java 运行验证失败（$OD_JAVA_BIN）"; return 1; }
  # 先整段捕获再解析，别把 -version 直接接管道：
  # ① 宿主有 JAVA_TOOL_OPTIONS 时首行是 `Picked up JAVA_TOOL_OPTIONS: ...`，只取首行会误判版本过低；
  # ② `set -euo pipefail` 下 `java -version | head -1` 会因 head 提前退出给 java 发 SIGPIPE(141) 而误杀。
  local java_out=''
  java_out=$("$OD_JAVA_BIN" -version 2>&1 || true)
  # 用 ${ver%%$'\n'*} 取第一条匹配，避免再管道到 head 复现 SIGPIPE
  ver=$(printf '%s\n' "$java_out" | sed -nE 's/.*version "([0-9]+).*/\1/p')
  ver=${ver%%$'\n'*}
  [[ $ver =~ ^[0-9]+$ && $ver -ge $OD_JAVA_MIN ]] || {
    od_fail "Java 主版本过低（当前 ${ver:-未知}，需 ${OD_JAVA_MIN}+）。请先在软件商店通过「java-env」安装 Java ${OD_JAVA_MIN} 及以上版本，或用 java-env-manage 切换默认版本"
    return 1
  }
  echo "==> Java 检查通过: $OD_JAVA_BIN（主版本 $ver ≥ $OD_JAVA_MIN）"
}

od_make_user() {
  id -u "$OD_USER" >/dev/null 2>&1 && return 0
  useradd --system --user-group --home-dir "$OD_ROOT" --shell /usr/sbin/nologin "$OD_USER" >/dev/null 2>&1 \
    || useradd --system --home-dir "$OD_ROOT" --shell /usr/sbin/nologin "$OD_USER" >/dev/null 2>&1 \
    || { od_fail "创建专用系统用户 $OD_USER 失败"; return 1; }
  echo "==> 已创建专用系统用户 $OD_USER（服务以非 root 运行，unit 里 User=$OD_USER）"
}

od_install_service() {
  # 用包内自带的 bin/server.sh install 装 systemd 单元（Type=notify，启动/就绪靠 wrapper 发 sd_notify：
  # 实测 --service console 会发 STATUS=Starting JVM→READY=1，所以不自写单元，直接用 vendor 单元）。
  # RUN_AS_USER 只在 install 时传给 wrapper：它据此在 unit 里写 User=<服务用户>（包内脚本默认 root）。
  echo '==> 安装 systemd 服务（包内 bin/server.sh install）'
  if ! ( cd "$OD_ROOT" && RUN_AS_USER="$OD_USER" ./bin/server.sh install ) >"$WORK/install.log" 2>&1; then
    tail -20 "$WORK/install.log" >&2 || true
    od_fail 'systemd 服务安装失败（见上）；排查: 确认 systemd 可用（/run/systemd/system）后重试'
    return 1
  fi
  [[ -f $OD_UNIT ]] || { od_fail "服务单元未生成: $OD_UNIT（安装输出见上）"; return 1; }
  # 本脚本开头 umask 077，wrapper 生成的 unit 会是 0600；与其它 4 个脚本对齐成 0644
  chmod 0644 -- "$OD_UNIT"
  systemctl daemon-reload
  od_systemctl enable "$OD_UNIT_NAME" >/dev/null 2>&1 || true
  echo "==> systemd 单元已就绪: $OD_UNIT（Unit=onedev.server，User=$OD_USER）"
}

od_installed() { [[ -f $OD_MARK && -x $OD_ROOT/bin/server.sh && -f $OD_PROPS && -f $OD_WRAPPER ]]; }

od_main() {
  # ---- 1. 参数读取与校验（最前） ----
  WEB_PORT=${PANEL_PARAM_WEB_PORT:-6610}
  SSH_PORT=${PANEL_PARAM_SSH_PORT:-6611}
  MAX_MEM_PERCENT=${PANEL_PARAM_MAX_MEMORY_PERCENT:-50}
  od_port_ok "$WEB_PORT" || { od_fail 'web_port 必须为 1-65535 的整数'; return 1; }
  od_port_ok "$SSH_PORT" || { od_fail 'ssh_port 必须为 1-65535 的整数'; return 1; }
  [[ $WEB_PORT != "$SSH_PORT" ]] || { od_fail 'web_port 与 ssh_port 不能相同'; return 1; }
  [[ $WEB_PORT != "$OD_CLUSTER_PORT" && $SSH_PORT != "$OD_CLUSTER_PORT" ]] \
    || { od_fail "端口 $OD_CLUSTER_PORT 是 OneDev 包内写死的集群端口（单机也要占用），不能分配给 web_port/ssh_port"; return 1; }
  [[ $MAX_MEM_PERCENT =~ ^[1-9][0-9]{0,2}$ ]] || { od_fail 'max_memory_percent 必须为 10-90 的整数（占物理内存百分比）'; return 1; }
  [[ $MAX_MEM_PERCENT -ge $OD_MEM_MIN && $MAX_MEM_PERCENT -le $OD_MEM_MAX ]] \
    || { od_fail "max_memory_percent 取 ${OD_MEM_MIN}-${OD_MEM_MAX} 之间（本机内存的百分比，给系统与 agent 留余量）"; return 1; }

  # ---- 2. 工具/环境检查 ----
  [[ $(id -u) == 0 ]] || { od_fail '需要 root（面板安装任务以 root 执行）'; return 1; }
  od_arch_ok || { od_fail '不支持的 CPU 架构（仅支持 x86_64/aarch64，包内 wrapper 覆盖二者）'; return 1; }
  local tool
  for tool in curl tar sha256sum flock systemctl useradd python3; do
    command -v "$tool" >/dev/null || { od_fail "缺少工具 $tool（请预先安装）"; return 1; }
  done
  [[ -d /run/systemd/system ]] || { od_fail '当前不是 systemd 运行环境（缺 /run/systemd/system），OneDev 以 systemd 服务托管，无法安装'; return 1; }

  od_java_check || return 1

  # ---- 3. 并发防护 + 临时目录 ----
  exec 9>/run/lock/hanyuxin-onedev.lock
  flock -n 9 || { od_fail '其他 OneDev 安装任务正在执行'; return 1; }
  WORK=$(mktemp -d /tmp/hanyuxin-onedev.XXXXXX)
  trap 'rm -rf -- "$WORK"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM

  echo "==> 实例: ${PANEL_APP_NAME:-unknown} | 端口 $WEB_PORT/$SSH_PORT | JVM 内存上限 ${MAX_MEM_PERCENT}% | java: $OD_JAVA_BIN"

  # ---- 4. 幂等短路：已装则只同步参数差异，不推平重装 ----
  if od_installed; then
    echo '==> OneDev 已安装过，跳过下载与解包（只按本次参数同步配置）'
    local cur_web cur_ssh changed_ports=()
    cur_web=$(sed -n 's/^ *http_port *= *//p' "$OD_PROPS" 2>/dev/null | head -1)
    cur_ssh=$(sed -n 's/^ *ssh_port *= *//p' "$OD_PROPS" 2>/dev/null | head -1)
    [[ -n $cur_web && $cur_web != "$WEB_PORT" ]] && changed_ports+=("$WEB_PORT")
    [[ -n $cur_ssh && $cur_ssh != "$SSH_PORT" ]] && changed_ports+=("$SSH_PORT")
    if [[ ${#changed_ports[@]} -gt 0 ]]; then
      # 只预检本次真正改动的端口：未改动的端口正由本服务自己监听，查了会误判成被占用。
      # 已装状态下互换 web_port↔ssh_port 时，新端口正是本服务旧配置在听的那个 —— 那也不算冲突。
      local p
      for p in "${changed_ports[@]}"; do
        if od_port_own "$p" "$cur_web" "$cur_ssh"; then
          echo "==> 端口 $p 当前由本服务（$OD_UNIT_NAME）自己监听，属端口互换/迁移，跳过占用预检（重启后释放旧监听）"
          continue
        fi
        od_port_free "$p" || {
          od_fail "端口 $p 已被其他进程监听，请更换端口或先停用占用进程（若该端口是本服务的旧端口，先 systemctl stop $OD_UNIT_NAME 再改端口）"
          return 1
        }
      done
    fi
    local apply_out=''
    apply_out=$(od_apply_params) || { od_fail '改写 /opt/onedev/conf 下的端口/内存配置失败'; return 1; }
    if [[ $apply_out == changed ]]; then
      echo '==> 配置已按本次参数更新，重启服务使其生效'
      od_systemctl restart "$OD_UNIT_NAME" >/dev/null 2>&1 || true
      od_open_firewall
    elif systemctl is-active --quiet "$OD_UNIT_NAME"; then
      echo '==> 配置无变化，跳过重启'
    else
      echo '==> 配置无变化，服务未在运行，启动服务'
      od_systemctl start "$OD_UNIT_NAME" >/dev/null 2>&1 || true
    fi
    local i
    for i in $(seq 1 60); do
      od_verify_service && break
      sleep 2
    done
    od_verify_service || { od_fail 'OneDev 已安装但服务未就绪；排查: systemctl status onedev.server.service 与 /opt/onedev/logs/console.log'; return 1; }
    # 标记文件留痕本次生效的参数（排查时能直接看出装的是哪套配置）
    local mark_ver=''
    mark_ver=$(sed -n 's/^version=\([^ ]*\).*/\1/p' "$OD_MARK" 2>/dev/null | head -1)
    printf 'version=%s web_port=%s ssh_port=%s max_memory_percent=%s\n' \
      "${mark_ver:-unknown}" "$WEB_PORT" "$SSH_PORT" "$MAX_MEM_PERCENT" > "$OD_MARK"
    od_info_file
    echo "==> 完成: OneDev 服务运行中，访问 http://<服务器IP>:$WEB_PORT （登录见面板「登录信息」）"
    return 0
  fi

  # ---- 5. 安装前边界检查 ----
  od_port_free "$WEB_PORT" || { od_fail "端口 $WEB_PORT 已被其他进程监听，请更换端口或先停用占用进程"; return 1; }
  od_port_free "$SSH_PORT" || { od_fail "端口 $SSH_PORT 已被其他进程监听，请更换端口或先停用占用进程"; return 1; }
  [[ ! -L $OD_ROOT ]] || { od_fail "$OD_ROOT 已存在且为软链接，拒绝安装"; return 1; }
  if [[ -d $OD_ROOT ]] && [[ -n $(ls -A -- "$OD_ROOT" 2>/dev/null) ]]; then
    od_fail "$OD_ROOT 已存在且非空（可能是历史安装残留），请先按 desc 里的清理命令清理后再安装"; return 1
  fi

  # ---- 6. 下载：同源 sidecar 摘要 + 强校验 ----
  od_sidecar_digest || return 1
  od_download || return 1

  # ---- 7. 解包并读包内版本（滚动包，实际版本以包内 release.properties 为准） ----
  echo "==> 解包到 $WORK 并读取包内版本"
  # 先落盘清单再查：tar tzf | grep -q 会因 grep 提前退出给 tar 发 SIGPIPE，pipefail 下必误判失败
  tar tzf "$WORK/$OD_TARBALL" > "$WORK/listing.txt" || { od_fail '压缩包无法读取（下载物损坏）'; return 1; }
  grep -qxF 'onedev-latest/bin/server.sh' "$WORK/listing.txt" \
    || { od_fail '压缩包结构不符合预期（缺 onedev-latest/bin/server.sh），拒绝安装'; return 1; }
  tar xzf "$WORK/$OD_TARBALL" -C "$WORK" || { od_fail '解包失败（磁盘空间或包损坏）'; return 1; }
  [[ -d $WORK/onedev-latest ]] || { od_fail '解包后未找到 onedev-latest/ 目录，拒绝安装'; return 1; }
  OD_VERSION=$(sed -n 's/^version=//p' "$WORK/onedev-latest/release.properties" 2>/dev/null | head -1)
  OD_VERSION=${OD_VERSION:-unknown}
  echo "==> 包内版本: $OD_VERSION（滚动 latest，随上游更新而变；摘要已与同源 sidecar 比对通过）"

  # ---- 8. 落地 /opt/onedev + 专用非 root 用户 ----
  echo "==> 安装到 $OD_ROOT"
  rmdir -- "$OD_ROOT" 2>/dev/null || true   # 空目录先摘掉，下面的 mv 才能整目录改名到位
  mv -- "$WORK/onedev-latest" "$OD_ROOT" || { od_fail "无法把解包内容移动到 $OD_ROOT"; return 1; }
  chmod 0755 -- "$OD_ROOT"
  od_make_user
  chown -R "$OD_USER:$OD_USER" "$OD_ROOT"
  # 参数先落到配置，再装服务/首启（服务启动即按新端口监听）
  od_apply_params >/dev/null

  # ---- 9. systemd 服务（包内 vendor 单元） ----
  od_install_service || return 1
  echo '==> 启动服务（首次启动要初始化内嵌数据库，约需 30-60 秒）'
  if ! od_systemctl start "$OD_UNIT_NAME" >/dev/null 2>&1; then
    tail -20 "$OD_ROOT/logs/console.log" 2>/dev/null >&2 || true
  fi

  od_open_firewall

  # ---- 10. 验证服务（失败则回滚本次落地物，避免重装撞「目录已存在且非空」） ----
  local i
  for i in $(seq 1 60); do
    od_verify_service && break
    sleep 2
  done
  if ! od_verify_service; then
    od_systemctl disable --now "$OD_UNIT_NAME" >/dev/null 2>&1 || true
    rm -f -- "$OD_UNIT"
    systemctl daemon-reload >/dev/null 2>&1 || true
    rm -rf -- "$OD_ROOT"
    od_fail "服务或本机 HTTP 验证失败，已回滚本次安装。排查: journalctl -u $OD_UNIT_NAME、$OD_ROOT/logs/console.log 与面板脚本日志；如残留清不掉，手工执行: systemctl disable --now $OD_UNIT_NAME; rm -rf -- $OD_ROOT $OD_UNIT $OD_MARK; userdel $OD_USER; systemctl daemon-reload"
    return 1
  fi

  printf 'version=%s web_port=%s ssh_port=%s max_memory_percent=%s\n' \
    "$OD_VERSION" "$WEB_PORT" "$SSH_PORT" "$MAX_MEM_PERCENT" > "$OD_MARK"
  od_info_file
  echo "==> 完成: OneDev $OD_VERSION（滚动 latest）已安装并启动: http://<服务器IP>:$WEB_PORT"
  echo "==> 首次访问请在浏览器里完成向导：创建管理员账号 + 填写 Server URL（脚本不预置口令，凭据由向导自行设置）"
  echo "==> 提示: SSH 克隆端口 $SSH_PORT；云服务器安全组需自行放行 $WEB_PORT/tcp 与 $SSH_PORT/tcp"
  echo "==> 提示: 数据（内嵌数据库与仓库）在 $OD_ROOT 内；卸载应用不会删除，彻底清理: systemctl disable --now $OD_UNIT_NAME && rm -rf -- $OD_ROOT $OD_UNIT $OD_MARK && systemctl daemon-reload && userdel $OD_USER"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then od_main "$@"; fi
