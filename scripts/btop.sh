#!/bin/bash
# btop 终端资源监视器：官方 Release .tbz（bunzip2+tar 解包，镜像轮试，幂等）。
# 面板终端里直接敲 btop 使用；主题随包安装到 /usr/local/share/btop/themes。
# 升级 = 重跑脚本并将 upgrade 参数选 1。卸载: rm -rf /usr/local/bin/btop /usr/local/share/btop
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
UPGRADE=${PANEL_PARAM_UPGRADE:-0}
[[ $UPGRADE == 0 || $UPGRADE == 1 ]] || fail '参数 upgrade 仅允许 0/1'
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in curl bunzip2 tar flock; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done
ARCH=$(uname -m)
case $ARCH in
  x86_64) RA=x86_64;;
  aarch64) RA=aarch64;;
  *) fail "不支持的架构: $ARCH";;
esac

# ---- 3. 并发防护 + 临时目录 ----
exec 9>/run/lock/hanyuxin-btop.lock
flock -n 9 || fail '其他安装任务正在执行'
WORK=$(mktemp -d /tmp/hanyuxin-btop.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---- 4. 幂等短路 ----
if command -v btop >/dev/null && [[ $UPGRADE == 0 ]]; then
  echo "==> btop 已安装（$(btop --version 2>/dev/null | head -1)），跳过（升级请将 upgrade 参数选 1）"
  exit 0
fi

# ---- 5. 下载（文件名不含版本号，直接 latest；镜像轮试 + 解包完整性校验） ----
ok=''
for prefix in "https://ghfast.top/" "https://ghproxy.net/" "https://gh.llkk.cc/" ""; do
  u="${prefix}https://github.com/aristocratos/btop/releases/latest/download/btop-${RA}-linux-musl.tbz"
  echo "==> 尝试 $u"
  rm -f -- "$WORK/btop.tbz"
  curl -fsSL --connect-timeout 8 --retry 1 --max-time 300 -o "$WORK/btop.tbz" "$u" || continue
  bunzip2 -t -- "$WORK/btop.tbz" || { echo '  bz2 完整性校验失败，换下一来源'; continue; }
  tar -xjf "$WORK/btop.tbz" -C "$WORK" || { echo '  解包失败，换下一来源'; continue; }
  [[ -x "$WORK/btop/bin/btop" ]] || { echo '  包结构异常，换下一来源'; continue; }
  ok=1; break
done
[[ -n $ok ]] || fail '所有下载来源均失败'

# ---- 6. 落位 ----
install -m 0755 "$WORK/btop/bin/btop" /usr/local/bin/btop
mkdir -p /usr/local/share/btop
rm -rf /usr/local/share/btop/themes
cp -r "$WORK/btop/share/btop/themes" /usr/local/share/btop/themes
btop --version
echo '==> 完成: 终端执行 btop 即可使用（面板「终端」页面）'
