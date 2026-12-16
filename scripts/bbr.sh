#!/bin/bash
# TCP BBR 拥塞控制一键开启：内核加载 tcp_bbr + fq 队列，持久化到 /etc/sysctl.d/（幂等）。
# 高延迟/丢包链路上可显著提升吞吐；内核不支持（<4.9）时明确报错不做任何修改。
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 前置检查 ----
[[ $(id -u) == 0 ]] || fail '需要 root'
for t in modprobe sysctl flock tee; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

# ---- 2. 并发防护 ----
exec 9>/run/lock/hanyuxin-bbr.lock
flock -n 9 || fail '其他安装任务正在执行'

# ---- 3. 幂等短路 ----
current=$(sysctl -n net.ipv4.tcp_congestion_control 2>/dev/null || echo '')
if [[ $current == bbr ]]; then
  echo '==> BBR 已启用，跳过'
  exit 0
fi

# ---- 4. 内核支持检查 ----
modprobe tcp_bbr || fail 'tcp_bbr 模块加载失败（内核 < 4.9 或已编译为不可用）'
avail=$(sysctl -n net.ipv4.tcp_available_congestion_control 2>/dev/null || echo '')
[[ $avail == *bbr* ]] || fail "内核可用拥塞控制不含 bbr（当前: $avail）"

# ---- 5. 写入并生效 ----
tee /etc/sysctl.d/99-hanyuxin-bbr.conf >/dev/null <<'CONF'
net.core.default_qdisc = fq
net.ipv4.tcp_congestion_control = bbr
CONF
sysctl --system >/dev/null 2>&1 || sysctl -p /etc/sysctl.d/99-hanyuxin-bbr.conf >/dev/null

# ---- 6. 验证 ----
now=$(sysctl -n net.ipv4.tcp_congestion_control)
[[ $now == bbr ]] || fail "启用失败（当前: $now）"
echo "==> 完成: BBR + fq 已启用并持久化（/etc/sysctl.d/99-hanyuxin-bbr.conf）"
echo "    验证: sysctl net.ipv4.tcp_congestion_control"
