#!/bin/bash
# k3s 轻量 Kubernetes 单节点：官方 get.k3s.io 安装器（幂等：已装跳过）。
# 装后 kubeconfig 在 /etc/rancher/k3s/k3s.yaml；管理: k3s kubectl get nodes
# 卸载: /usr/local/bin/k3s-uninstall.sh
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
CHANNEL=${PANEL_PARAM_CHANNEL:-stable}
[[ $CHANNEL == stable || $CHANNEL == latest ]] || fail '参数 channel 仅允许 stable/latest'
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in curl systemctl flock; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

# ---- 3. 并发防护 + 临时目录 ----
exec 9>/run/lock/hanyuxin-k3s.lock
flock -n 9 || fail '其他安装任务正在执行'
WORK=$(mktemp -d /tmp/hanyuxin-k3s.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---- 4. 幂等短路 ----
if systemctl is-active --quiet k3s 2>/dev/null; then
  echo '==> k3s 已安装且在运行，跳过'
  exit 0
fi
if command -v k3s >/dev/null; then
  echo '==> 检测到 k3s 二进制但服务未运行，尝试启动'
  systemctl enable --now k3s >/dev/null 2>&1 || true
  systemctl is-active --quiet k3s || fail 'k3s 服务未运行，请查看 journalctl -u k3s'
  exit 0
fi

# ---- 5. 官方安装器 ----
echo "==> 运行官方安装器（get.k3s.io，通道 $CHANNEL，安装约 2-5 分钟）"
curl -fsSL --connect-timeout 15 --retry 2 https://get.k3s.io -o "$WORK/install.sh"
INSTALL_K3S_CHANNEL="$CHANNEL" bash "$WORK/install.sh"

# ---- 6. 校验 + 回显 ----
systemctl is-active --quiet k3s || fail 'k3s 服务未运行（journalctl -u k3s 排查）'
sleep 3
if command -v kubectl >/dev/null; then
  kubectl get nodes 2>/dev/null | head -2 || true
fi
if [[ -n ${PANEL_INFO_FILE:-} && ! -L $PANEL_INFO_FILE ]]; then
  printf '%s\n' '{"URL":"","USER":"","PASS":"","PORTS":"6443"}' > "$PANEL_INFO_FILE"
  chmod 0600 -- "$PANEL_INFO_FILE"
fi
echo '==> 完成: k3s 单节点集群已启动'
echo '    kubeconfig: /etc/rancher/k3s/k3s.yaml（远程接入需拷贝并改 server 地址）'
echo '    常用: k3s kubectl get nodes / k3s kubectl get pods -A'
echo '    云安全组请自行放行 6443；卸载: /usr/local/bin/k3s-uninstall.sh'
