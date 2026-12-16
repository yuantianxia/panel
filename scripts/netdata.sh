#!/bin/bash
# Netdata 一键全栈监控：官方 kickstart 安装（幂等：已装且在运行即跳过）。
# 装后访问 http://服务器IP:19999；可填 claim_token 绑定 Netdata Cloud。
# 卸载应用不删除 Netdata，彻底清理: /usr/libexec/netdata/netdata-uninstaller.sh --yes
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
CHANNEL=${PANEL_PARAM_CHANNEL:-stable}
CLAIM=${PANEL_PARAM_CLAIM_TOKEN:-}
[[ $CHANNEL == stable || $CHANNEL == nightly ]] || fail '参数 channel 仅允许 stable/nightly'
[[ $CLAIM =~ ^[A-Za-z0-9=_-]*$ ]] || fail '参数 claim_token 含非法字符'
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in curl systemctl flock; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

# ---- 3. 并发防护 ----
exec 9>/run/lock/hanyuxin-netdata.lock
flock -n 9 || fail '其他安装任务正在执行'
WORK=$(mktemp -d /tmp/hanyuxin-netdata.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

write_info() {
  [[ -n ${PANEL_INFO_FILE:-} ]] || return 0
  [[ ! -L $PANEL_INFO_FILE ]] || fail '凭据通道异常（符号链接），拒绝写入'
  printf '%s\n' '{"URL":"http://127.0.0.1:19999","USER":"","PASS":"","PORTS":"19999"}' > "$PANEL_INFO_FILE"
  chmod 0600 -- "$PANEL_INFO_FILE"
}

# ---- 4. 幂等短路 ----
if systemctl is-active --quiet netdata 2>/dev/null; then
  echo '==> Netdata 已在运行，跳过安装'
  write_info
  exit 0
fi

# ---- 5. 官方 kickstart 安装 ----
ARGS=(--non-interactive)
if [[ $CHANNEL == stable ]]; then ARGS+=(--stable-channel); else ARGS+=(--nightly-channel); fi
if [[ -n $CLAIM ]]; then ARGS+=(--claim-token "$CLAIM"); fi
echo '==> 运行官方 kickstart（get.netdata.cloud，安装约 3-10 分钟）'
curl -fsSL --connect-timeout 15 --retry 2 https://get.netdata.cloud/kickstart.sh > "$WORK/kickstart.sh"
bash "$WORK/kickstart.sh" "${ARGS[@]}"

# ---- 6. 校验 + 回显 ----
systemctl is-active --quiet netdata || fail 'netdata 服务未运行'
write_info
echo '==> 完成：访问 http://服务器IP:19999（面板已放行端口，云安全组请自行放行）'
