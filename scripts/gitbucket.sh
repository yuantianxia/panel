#!/bin/bash
# GitBucket 4.48.0：基于 JVM 的轻量 Git 平台（war 包，java -jar 直跑，systemd 托管）。
# 下载走加速镜像轮试、官方 GitHub 直链兜底，按官方固定 SHA256 强校验；幂等可重复执行。
# 前置：需要已安装 Java 17+（可先在商店安装 java-env 应用并选 17+，本脚本不自动装 JVM）。
set -euo pipefail
umask 077

GB_VERSION='4.48.0'
GB_SHA256='bbd08775a5a19d51a4358f481fb16eceecb992b2b0c83bfac414e54717310359'
GB_SIZE=71578194
# 下载源：加速镜像在前（国内可达性优先），官方直链兜底；镜像前缀拼在完整 GitHub URL 前。
GB_DL_MIRRORS='https://ghfast.top/ https://ghproxy.net/ https://mirror.ghproxy.com/ https://gh.llkk.cc/'
GB_URL_PATH='https://github.com/gitbucket/gitbucket/releases/download/4.48.0/gitbucket.war'
# 下载预算（面板执行引擎对整个脚本限时 30 分钟，scripts.go:466）：镜像全挂住不动时，5 个来源
# 的轮试会把官方兜底挤掉、并被掐在半路。两道闸：
# GB_DL_MAX_TIME 单来源单次尝试上限；--retry-max-time 同值，把「重试窗口」也钉在同一个额度内
#   —— 实测 --retry 对超时同样生效（--max-time 3 --retry 2 跑满 12s），不加这个窗口单来源会被放大到 3×，
#   加了之后挂住的来源约 MAX_TIME 就放手，瞬时失败（503 等）仍照常重试。
# GB_DL_BUDGET 下载阶段预算（1080s = 18 分钟）：镜像阶段只准用到 BUDGET-MAX_TIME（780s），
#   跑满就 break 改走官方直连。阈值只在两次轮试之间判，所以镜像阶段最坏是 3 个镜像各 300s = 900s，
#   加官方兜底 300s，下载总计最坏约 1200s = 20 分钟，面板那 30 分钟里仍留 10 分钟给安装 + 首启验证。
#   （老写法 --max-time 900 --retry 2 × 5 个来源最坏 4500s，官方那一次永远等不到就被掐。）
GB_DL_MAX_TIME=300
GB_DL_BUDGET=1080

GB_ROOT=/opt/gitbucket
GB_USER=gitbucket
GB_GROUP=gitbucket
GB_DATA=/opt/gitbucket/data
GB_WAR=/opt/gitbucket/gitbucket.war
GB_UNIT=/etc/systemd/system/gitbucket.service
GB_MARK=/var/lib/hanyuxin-gitbucket.installed

gb_fail() { printf '错误: %s\n' "$*" >&2; return 1; }

gb_arch_ok() {
  case $(uname -m) in
    x86_64|amd64|aarch64|arm64) return 0 ;;
    *) return 1 ;;
  esac
}

gb_port_ok() { [[ $1 =~ ^[1-9][0-9]{0,4}$ && $1 -ge 1024 && $1 -le 65535 ]]; }

gb_mem_ok() { [[ $1 =~ ^[1-9][0-9]{0,4}[MmGg]$ ]]; }

gb_port_free() {
  command -v ss >/dev/null || return 0
  ! ss -tlnH "sport = :$1" 2>/dev/null | grep -q .
}

gb_open_firewall() {
  local p=$1
  if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q '^Status: active'; then
    ufw allow "$p/tcp" >/dev/null 2>&1 || true
    echo "==> 已在 ufw 放行 $p/tcp"
  elif command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --permanent --add-port="$p/tcp" >/dev/null 2>&1 || true
    firewall-cmd --add-port="$p/tcp" >/dev/null 2>&1 || true
    firewall-cmd --reload >/dev/null 2>&1 || true
    echo "==> 已在 firewalld 放行 $p/tcp"
  else
    echo '==> 未检测到生效的 ufw/firewalld，跳过本机放行；云服务器请自行在安全组放行对应 TCP 端口'
  fi
}

# 单来源尝试：下载并按官方固定 SHA256 强校验，成功返回 0
gb_try_source() {
  local url=$1
  echo "==> 尝试下载: $url"
  if curl --proto '=https' --proto-redir '=https' -fsSL --retry 2 \
      --connect-timeout 20 --max-time "$GB_DL_MAX_TIME" --retry-max-time "$GB_DL_MAX_TIME" \
      --max-filesize 268435456 -o "$WORK/gitbucket.war" "$url" 2>/dev/null; then
    if printf '%s  %s\n' "$GB_SHA256" "$WORK/gitbucket.war" | sha256sum -c --status 2>/dev/null; then
      echo '  来源 SHA256 校验通过'
      return 0
    fi
    echo '  来源 SHA256 校验不匹配，丢弃并尝试下一来源'
  else
    echo '  来源下载失败，尝试下一来源'
  fi
  rm -f -- "$WORK/gitbucket.war"
  return 1
}

gb_download() {
  local prefix start elapsed budget
  start=$SECONDS
  # 镜像阶段预算 = 总预算 − 官方兜底预留（单来源最坏耗时）：镜像跑满就停，保证官方直连一定还能轮到
  budget=$(( GB_DL_BUDGET - GB_DL_MAX_TIME ))
  for prefix in $GB_DL_MIRRORS; do
    elapsed=$(( SECONDS - start ))
    if [[ $elapsed -ge $budget ]]; then
      echo "==> 镜像轮试已耗时 ${elapsed}s，达镜像预算 ${budget}s，跳过剩余镜像，改用官方直连兜底"
      break
    fi
    gb_try_source "${prefix}${GB_URL_PATH}" && return 0
  done
  # 官方直连兜底：镜像全部不可用（或被镜像预算截断）时的最后一条路，不受镜像预算约束
  gb_try_source "$GB_URL_PATH" && return 0
  gb_fail '全部下载来源失败（镜像与官方直链均不可达或校验不通过）'
  return 1
}

gb_user_ready() {
  id -u "$GB_USER" >/dev/null 2>&1
}

gb_make_user() {
  gb_user_ready && return 0
  useradd --system --user-group --home-dir "$GB_ROOT" --shell /usr/sbin/nologin "$GB_USER" 2>/dev/null \
    || groupadd --system "$GB_GROUP" 2>/dev/null || true
  gb_user_ready || useradd --system --gid "$GB_GROUP" --home-dir "$GB_ROOT" --shell /usr/sbin/nologin "$GB_USER" \
    || { gb_fail "创建专用系统用户 $GB_USER 失败"; return 1; }
}

gb_write_unit() {
  cat > "$WORK/gitbucket.service" <<UNIT
[Unit]
Description=GitBucket Git Platform
After=network.target

[Service]
Type=simple
User=$GB_USER
Group=$GB_GROUP
Environment=GITBUCKET_HOME=$GB_DATA
Environment=GITBUCKET_PORT=$GB_PORT
ExecStart=$GB_JAVA_BIN -Xms128M -Xmx$GB_XMX -Djava.awt.headless=true -jar $GB_WAR
Restart=on-failure
RestartSec=5
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
UNIT
}

gb_verify_service() {
  systemctl is-active --quiet gitbucket || return 1
  curl --noproxy '*' -fsS --max-time 10 -o /dev/null "http://127.0.0.1:$GB_PORT/" || return 1
}

gb_info_file() {
  [[ -n ${PANEL_INFO_FILE:-} ]] || return 0
  [[ ! -L $PANEL_INFO_FILE ]] || { gb_fail '凭据通道异常（符号链接），拒绝写入'; return 1; }
  printf '%s\n' "{\"URL\":\"http://127.0.0.1:${GB_PORT}\",\"USER\":\"root\",\"PASS\":\"root\",\"PORTS\":\"${GB_PORT}\"}" > "$PANEL_INFO_FILE"
  chmod 0600 -- "$PANEL_INFO_FILE"
}

gb_main() {
  # ---- 1. 参数读取与校验（最前） ----
  GB_PORT=${PANEL_PARAM_PORT:-8080}
  GB_XMX=${PANEL_PARAM_JAVA_XMX:-768m}
  gb_port_ok "$GB_PORT" || { gb_fail 'port 必须为 1024-65535 的整数（服务以非 root 用户运行，1023 及以下无法绑定）'; return 1; }
  gb_mem_ok "$GB_XMX" || { gb_fail 'java_xmx 格式无效（须为正整数加 m/g 单位，如 512m / 1g / 2048M）；java_xmx 不能为 0，也不能以 0 开头'; return 1; }

  # ---- 2. 工具/环境检查 ----
  [[ $(id -u) == 0 ]] || { gb_fail '需要 root（面板安装任务以 root 执行）'; return 1; }
  gb_arch_ok || { gb_fail '不支持的 CPU 架构（仅支持 x86_64/aarch64）'; return 1; }
  for tool in curl sha256sum flock systemctl useradd; do
    command -v "$tool" >/dev/null || { gb_fail "缺少工具 $tool（请预先安装）"; return 1; }
  done
  # 不自动装 JVM：缺 java 就友好报错，提示先装商店的 java-env 应用
  GB_JAVA_BIN=$(command -v java || true)
  [[ -n $GB_JAVA_BIN ]] || {
    gb_fail '未检测到 Java 运行环境。GitBucket 4.48.0 需 Java 17+，请先在软件商店安装「java-env」应用（选择 Java 17 及以上版本）后再安装，本脚本不自动安装 JVM'
    return 1
  }
  "$GB_JAVA_BIN" -version >/dev/null 2>&1 || { gb_fail "Java 运行验证失败（$GB_JAVA_BIN）"; return 1; }
  # GitBucket 4.48.0 需要 Java 17+（war 内 class 文件 major 61，Java 8/11 会启动即 UnsupportedClassVersionError）
  GB_JAVA_VER=$("$GB_JAVA_BIN" -version 2>&1 | head -1 | sed -E 's/.*version "([0-9]+).*/\1/')
  [[ $GB_JAVA_VER =~ ^[0-9]+$ && $GB_JAVA_VER -ge 17 ]] || { gb_fail "Java 主版本过低（当前 $GB_JAVA_VER，需 17+）。请先在软件商店通过「java-env」安装 Java 17 及以上版本，或用 java-env-manage 切换默认版本"; return 1; }

  # ---- 3. 并发防护 + 临时目录 ----
  exec 9>/run/lock/hanyuxin-gitbucket.lock
  flock -n 9 || { gb_fail '其他 GitBucket 安装任务正在执行'; return 1; }
  WORK=$(mktemp -d /tmp/hanyuxin-gitbucket.XXXXXX)
  trap 'rm -rf -- "$WORK"' EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM

  echo "==> 实例: ${PANEL_APP_NAME:-unknown} | GitBucket $GB_VERSION | 端口 $GB_PORT | JVM 堆上限 $GB_XMX | java: $GB_JAVA_BIN"

  # ---- 4. 幂等短路：已装则只同步配置差异并确保服务在线 ----
  if [[ -f $GB_MARK && -f $GB_WAR ]]; then
    echo '==> GitBucket 已安装过，按当前参数同步 systemd 配置'
    gb_write_unit
    if [[ -f $GB_UNIT ]] && cmp -s -- "$WORK/gitbucket.service" "$GB_UNIT"; then
      echo '==> systemd 配置无变化，跳过重载'
    else
      install -m 0644 -- "$WORK/gitbucket.service" "$GB_UNIT"
      systemctl daemon-reload
      systemctl enable gitbucket >/dev/null 2>&1 || true
      systemctl restart gitbucket >/dev/null 2>&1 || true
      echo '==> systemd 配置已更新并重启服务'
    fi
    systemctl is-active --quiet gitbucket || systemctl start gitbucket >/dev/null 2>&1 || true
    local i
    for i in $(seq 1 20); do
      gb_verify_service && break
      sleep 2
    done
    gb_verify_service || { gb_fail 'GitBucket 已安装但服务未就绪，请查看面板脚本日志与 systemctl status gitbucket 排查'; return 1; }
    gb_info_file
    echo "==> 完成: GitBucket 服务运行中，访问 http://<服务器IP>:$GB_PORT （管理员初始账号见商店「登录信息」，首次登录后请立即修改密码）"
    return 0
  fi

  # ---- 5. 安装前边界检查 ----
  gb_port_free "$GB_PORT" || { gb_fail "端口 $GB_PORT 已被其他进程监听，请更换端口或先停用占用进程"; return 1; }
  [[ ! -L $GB_ROOT ]] || { gb_fail "$GB_ROOT 已存在且为软链接，拒绝安装"; return 1; }
  if [[ -d $GB_ROOT ]] && [[ -n $(ls -A -- "$GB_ROOT" 2>/dev/null) ]]; then
    gb_fail "$GB_ROOT 已存在且非空（可能是历史安装残留），请先清理后再安装"; return 1
  fi

  # ---- 6. 下载（镜像轮试 + 固定 SHA256 强校验） ----
  gb_download
  [[ $(stat -c %s -- "$WORK/gitbucket.war") == "$GB_SIZE" ]] || { gb_fail '下载文件大小与官方发布不一致，中止'; return 1; }

  # ---- 7. 安装：专用非 root 用户 + 独立目录 + systemd 托管 ----
  echo "==> 安装到 $GB_ROOT 并创建专用系统用户 $GB_USER"
  install -d -m 0755 -o root -g root -- "$GB_ROOT"
  gb_make_user
  install -d -m 0750 -o "$GB_USER" -g "$GB_GROUP" -- "$GB_DATA"
  install -o "$GB_USER" -g "$GB_GROUP" -m 0644 -- "$WORK/gitbucket.war" "$GB_WAR"
  gb_write_unit
  install -m 0644 -- "$WORK/gitbucket.service" "$GB_UNIT"
  systemctl daemon-reload
  systemctl enable --now gitbucket >/dev/null 2>&1 || { gb_fail 'gitbucket 服务启动失败，请查看 journalctl -u gitbucket'; return 1; }

  gb_open_firewall "$GB_PORT"

  # ---- 8. 验证服务（失败则回滚本次落地物，避免重装撞「目录已存在且非空」） ----
  echo '==> 验证服务（首次启动需初始化数据库，稍作等待）'
  local i
  for i in $(seq 1 60); do
    gb_verify_service && break
    sleep 2
  done
  if ! gb_verify_service; then
    systemctl disable --now gitbucket >/dev/null 2>&1 || true
    rm -f -- "$GB_UNIT" "$GB_WAR"
    systemctl daemon-reload
    rm -rf -- "$GB_DATA"
    rmdir -- "$GB_ROOT" 2>/dev/null || true
    gb_fail '服务或本机 HTTP 验证失败，已回滚本次安装。排查: journalctl -u gitbucket（安装期日志）与面板脚本日志；如残留目录无法自动清理，手动执行: rm -rf -- '"$GB_ROOT $GB_UNIT $GB_MARK"
    return 1
  fi

  printf 'version=%s\n' "$GB_VERSION" > "$GB_MARK"
  gb_info_file
  echo "==> 完成: GitBucket $GB_VERSION 已安装并启动，访问 http://<服务器IP>:$GB_PORT"
  echo '==> 管理员初始账号已写入商店「登录信息」（初始账号 root，密码以登录信息为准），首次登录后请立即修改密码'
  echo "==> 提示: 仓库数据存于 $GB_DATA；卸载本应用不会删除服务与数据，如需彻底清理: systemctl disable --now gitbucket && rm -rf -- $GB_ROOT $GB_UNIT $GB_MARK && systemctl daemon-reload && userdel $GB_USER"
}

if [[ ${BASH_SOURCE[0]} == "$0" ]]; then gb_main "$@"; fi
