#!/bin/bash
# rclone 云存储同步工具：官方 install.sh 安装（apt/dnf/yum 仓库识别，幂等）。
# 配合 restic/计划任务做异地备份: rclone config 配置远端后
#   restic -r rclone:remote:bucket backup /data
# 升级 = 重跑脚本并将 upgrade 参数选 1。
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
UPGRADE=${PANEL_PARAM_UPGRADE:-0}
[[ $UPGRADE == 0 || $UPGRADE == 1 ]] || fail '参数 upgrade 仅允许 0/1'
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in curl flock; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

# ---- 3. 并发防护 + 临时目录 ----
exec 9>/run/lock/hanyuxin-rclone.lock
flock -n 9 || fail '其他安装任务正在执行'
WORK=$(mktemp -d /tmp/hanyuxin-rclone.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---- 4. 幂等短路 ----
if command -v rclone >/dev/null; then
  cur=$(rclone version 2>/dev/null | head -1 | awk 'NR==1{print $2}') || cur=''
  if [[ $UPGRADE == 0 ]]; then
    echo "==> rclone ${cur:-已存在}，跳过（升级请将 upgrade 参数选 1）"
    exit 0
  fi
  echo "==> rclone ${cur:-已存在}，按参数执行升级到最新稳定版"
fi

# ---- 5. 官方安装脚本 ----
echo '==> 运行官方安装器（rclone.org/install.sh，自动识别包管理器与架构）'
curl -fsSL --connect-timeout 15 --retry 2 https://rclone.org/install.sh -o "$WORK/install.sh"
bash "$WORK/install.sh"

command -v rclone >/dev/null || fail '安装完成后未找到 rclone'
rclone version | head -1
echo '==> 完成。下一步: rclone config 配置远端（S3/WebDAV/网盘等），'
echo '    配合商店 restic 应用: restic -r rclone:<远端>:<桶> backup /data'
