#!/bin/bash
# Swap 一键创建/扩容：写入 /swapfile 并持久化到 /etc/fstab（幂等，已有足够 swap 时跳过）。
# 仅针对 4GB 以下小内存机器补足 swap；扩容会先关闭并重建 /swapfile（swap 数据不涉及业务数据）。
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
SIZE_GB=${PANEL_PARAM_SWAP_GB:-4}
[[ $SIZE_GB =~ ^[1-9][0-9]*$ ]] && [ "$SIZE_GB" -le 32 ] || fail '参数 swap_gb 无效（1-32）'
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in fallocate mkswap swapon chmod awk; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

# ---- 3. 并发防护 ----
exec 9>/run/lock/hanyuxin-swap.lock
flock -n 9 || fail '其他安装任务正在执行'

# ---- 4. 现状检查 ----
current_kb=$(awk '/^SwapTotal:/ {print $2}' /proc/meminfo)
current_gb=$(( current_kb / 1024 / 1024 ))
want_kb=$(( SIZE_GB * 1024 * 1024 ))
if [ "$current_kb" -ge "$want_kb" ]; then
  echo "==> 已有 swap ${current_gb}G >= 目标 ${SIZE_GB}G，跳过"
  exit 0
fi
echo "==> 当前 swap ${current_kb}KB，目标 ${SIZE_GB}G，开始创建 /swapfile"

# ---- 5. 磁盘空间检查（至少需要 1.1 倍空间） ----
need_kb=$(( want_kb + want_kb / 10 ))
root_avail_kb=$(df -Pk --output=avail / | awk 'NR==2')
[ "$root_avail_kb" -gt "$need_kb" ] || fail "根分区剩余空间不足（需约 $((need_kb/1024/1024))G，仅 $((root_avail_kb/1024/1024))G）"

# ---- 6. 创建 swapfile ----
swapoff /swapfile 2>/dev/null || true
rm -f /swapfile
if fallocate -l "${SIZE_GB}G" /swapfile 2>/dev/null; then
  :
else
  echo '==> fallocate 不适用，改用 dd（较慢）'
  dd if=/dev/zero of=/swapfile bs=1M count=$(( SIZE_GB * 1024 )) status=progress
fi
chmod 0600 /swapfile
mkswap /swapfile
swapon /swapfile

# ---- 7. 持久化 fstab（带标记，幂等） ----
if ! grep -q '^# hanyuxin-swap$' /etc/fstab 2>/dev/null; then
  cp /etc/fstab /etc/fstab.hanyuxin-swap.bak
  printf '# hanyuxin-swap\n/swapfile none swap sw 0 0\n' >> /etc/fstab
fi
swapon --show
echo "==> 完成: swap ${SIZE_GB}G 已启用并写入 fstab（原 fstab 备份为 /etc/fstab.hanyuxin-swap.bak）"
echo "    移除方法: swapoff /swapfile && 删除 fstab 中 hanyuxin-swap 标记段 && rm /swapfile"
