#!/bin/bash
# ZeroTier 异地组网：官方安装脚本（apt/dnf/yum 官方仓库）+ 加入指定网络（幂等）。
# 安装并 join 后需到 ZeroTier Central（my.zerotier.com）授权该节点；
# 状态查看: zerotier-cli info / zerotier-cli listnetworks
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
NETWORK=${PANEL_PARAM_NETWORK_ID:-}
[[ $NETWORK =~ ^[0-9a-f]{16}$ ]] || fail '参数 network_id 无效（16 位十六进制，在 ZeroTier Central 创建后获得）'
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in curl systemctl flock; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

# ---- 3. 并发防护 + 临时目录 ----
exec 9>/run/lock/hanyuxin-zerotier.lock
flock -n 9 || fail '其他安装任务正在执行'
WORK=$(mktemp -d /tmp/hanyuxin-zerotier.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---- 4. 安装（官方脚本，已装跳过） ----
if command -v zerotier-cli >/dev/null; then
  echo '==> zerotier-one 已安装，跳过安装步骤'
else
  echo '==> 运行官方安装器（install.zerotier.com，添加 ZeroTier 官方仓库）'
  curl -fsSL --connect-timeout 15 --retry 2 https://install.zerotier.com -o "$WORK/install.sh"
  bash "$WORK/install.sh"
fi
command -v zerotier-cli >/dev/null || fail '安装完成后未找到 zerotier-cli'

# ---- 5. 启动并加入网络 ----
systemctl enable --now zerotier-one >/dev/null 2>&1 || true
systemctl is-active --quiet zerotier-one || fail 'zerotier-one 服务未运行'
if zerotier-cli listnetworks 2>/dev/null | grep -q "$NETWORK"; then
  echo "==> 已在网络 $NETWORK 中，跳过 join"
else
  zerotier-cli join "$NETWORK" >/dev/null
  echo "==> 已请求加入网络 $NETWORK"
fi

echo '==> 完成。请到 ZeroTier Central（my.zerotier.com）勾选授权本节点'
echo '    状态: zerotier-cli listnetworks（授权成功后 STATUS 为 OK 并获得虚拟网 IP）'
