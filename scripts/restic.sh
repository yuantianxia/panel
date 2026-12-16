#!/bin/bash
# restic 文件级加密备份工具：官方 Release .bz2 单二进制，镜像轮试下载 + 版本校验（幂等）。
# 用法: restic backup /path -r /backup/repo ；仓库初始化: restic init -r /backup/repo
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
VER=${PANEL_PARAM_RESTIC_VERSION:-0.20.0}
DEST=${PANEL_PARAM_INSTALL_PATH:-/usr/local/bin}
[[ $VER =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail '参数 restic_version 无效（如 0.20.0）'
[[ $DEST =~ ^/[a-zA-Z0-9._/-]+$ ]] || fail '参数 install_path 无效'
case $DEST in /|/etc|/etc/*|/boot*|/proc*|/sys*|/dev*|/bin|/bin/*|/sbin) fail 'install_path 禁止系统关键目录';; esac
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in curl bunzip2 flock; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done

ARCH=$(uname -m)
case $ARCH in
  x86_64) RA=amd64;;
  aarch64) RA=arm64;;
  *) fail "不支持的架构: $ARCH";;
esac

# ---- 3. 并发防护 + 临时目录 ----
exec 9>/run/lock/hanyuxin-restic.lock
flock -n 9 || fail '其他安装任务正在执行'
WORK=$(mktemp -d /tmp/hanyuxin-restic.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---- 4. 幂等短路 ----
if command -v restic >/dev/null; then
  cur=$(restic version 2>/dev/null | awk 'NR==1{print $2}') || cur=''
  if [[ $cur == "$VER" ]]; then
    echo "==> 已安装 restic $VER，跳过"
    exit 0
  fi
  echo "==> 已安装 restic ${cur:-未知}，升级到 $VER"
fi

# ---- 5. 下载（镜像轮试 + 二进制版本强校验） ----
ok=''
for prefix in "https://ghfast.top/" "https://ghproxy.net/" "https://gh.llkk.cc/" ""; do
  u="${prefix}https://github.com/restic/restic/releases/download/v${VER}/restic_${VER}_linux_${RA}.bz2"
  echo "==> 尝试 $u"
  rm -f -- "$WORK/restic.bz2"
  curl -fsSL --connect-timeout 8 --retry 1 --max-time 600 -o "$WORK/restic.bz2" "$u" || continue
  bunzip2 -t -- "$WORK/restic.bz2" || { echo '  bz2 完整性校验失败，换下一来源'; continue; }
  bunzip2 -c -- "$WORK/restic.bz2" > "$WORK/restic"
  chmod 0755 "$WORK/restic"
  "$WORK/restic" version 2>/dev/null | grep -q "restic $VER" || { echo '  版本校验失败，换下一来源'; continue; }
  ok=1; break
done
[[ -n $ok ]] || fail '所有下载来源均失败'

# ---- 6. 落位 ----
mkdir -p -- "$DEST"
install -m 0755 "$WORK/restic" "$DEST/restic"
"$DEST/restic" version
echo "==> 完成: $DEST/restic（用法: restic init -r /backup/repo && restic backup /data -r /backup/repo）"
