#!/bin/bash
# Tailscale 异地组网安装：官方安装器（apt/dnf 官方仓库），装完启用 tailscaled（幂等）。
# 登录组网：安装完成后在面板「终端」执行 tailscale up（追加参数可用 up_args 传入），
# 按提示在浏览器完成授权；Tunnel 页可接管已有 tailscale 实例。
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
UP_ARGS=${PANEL_PARAM_UP_ARGS:-}
# 仅允许组网参数常用字符，杜绝 shell 注入
[[ $UP_ARGS =~ ^[A-Za-z0-9=:,./_-]*$ ]] || fail '参数 up_args 含非法字符'
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in curl systemctl flock; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

# ---- 3. 并发防护 ----
exec 9>/run/lock/hanyuxin-tailscale.lock
flock -n 9 || fail '其他安装任务正在执行'

# ---- 4. 安装（官方安装器，已装跳过） ----
if command -v tailscale >/dev/null; then
  echo '==> tailscale 已安装，跳过安装步骤'
else
  echo '==> 运行官方安装器（Tailscale apt/dnf 官方仓库）'
  curl -fsSL --connect-timeout 15 --retry 2 https://tailscale.com/install.sh | sh
fi
command -v tailscale >/dev/null || fail '安装完成后未找到 tailscale'

# ---- 5. 启动 tailscaled ----
systemctl enable --now tailscaled >/dev/null 2>&1 || true
systemctl is-active --quiet tailscaled || fail 'tailscaled 服务未运行'

# ---- 6. 输出后续步骤（登录需交互，不在安装中代做） ----
read -ra EXTRA <<< "$UP_ARGS"
echo '==> 完成。请打开面板「终端」执行: tailscale up '"${EXTRA[*]:-}"
echo '    按提示在浏览器完成授权；节点状态: tailscale status'
