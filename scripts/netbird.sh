#!/bin/bash
# NetBird WireGuard 组网：官方安装器（pkgs.netbird.io，apt/dnf/yum 仓库），幂等。
# setup_key 为 NetBird 管理面板创建的安装密钥；装后自动注册并常驻 netbird 服务。
# 状态: netbird status / netbird up --setup-key <key> 重新登录
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
KEY=${PANEL_PARAM_SETUP_KEY:-}
[[ $KEY =~ ^[A-Za-z0-9=_/-]+$ ]] || fail '参数 setup_key 无效（NetBird 管理面板生成的安装密钥）'
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in curl systemctl flock; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

# ---- 3. 并发防护 + 临时目录 ----
exec 9>/run/lock/hanyuxin-netbird.lock
flock -n 9 || fail '其他安装任务正在执行'
WORK=$(mktemp -d /tmp/hanyuxin-netbird.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---- 4. 安装（官方安装器，已装跳过） ----
if command -v netbird >/dev/null; then
  echo '==> netbird 已安装，跳过安装步骤'
else
  echo '==> 运行官方安装器（pkgs.netbird.io，添加 NetBird 官方仓库）'
  curl -fsSL --connect-timeout 15 --retry 2 https://pkgs.netbird.io/install.sh -o "$WORK/install.sh"
  bash "$WORK/install.sh"
fi
command -v netbird >/dev/null || fail '安装完成后未找到 netbird'

# ---- 5. 注册并启动（setup key 免浏览器授权） ----
if netbird status 2>/dev/null | grep -q 'Connected: true'; then
  echo '==> NetBird 已连接，跳过注册'
else
  echo '==> 使用安装密钥注册'
  netbird up --setup-key "$KEY"
fi
netbird status || true

echo '==> 完成。状态: netbird status；管理台: https://app.netbird.io（自建控制面请用商店 Headscale）'
