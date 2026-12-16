#!/bin/bash
# Typecho 轻量博客源码部署：下载官方 Release zip 解压到指定目录（幂等）。
# 不安装 PHP / 数据库：请先用「软件商店 → 运行环境」装 PHP（≥7.4），
# 再用「数据库管理」装 MySQL/MariaDB，最后在「网站管理」创建 PHP 站点指向本目录。
# 卸载应用不删除 install_dir 与数据，彻底清理: rm -rf <install_dir>
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
DIR=${PANEL_PARAM_INSTALL_DIR:-}
VERSION=${PANEL_PARAM_TYPECHO_VERSION:-}
[[ $DIR =~ ^/[a-zA-Z0-9._/-]+$ ]] || fail '参数 install_dir 无效（需为绝对路径）'
case $DIR in
  /|/etc*|/usr*|/boot*|/proc*|/sys*|/dev*|/bin*|/sbin*|/lib*|/var/lib/clupanel*) fail 'install_dir 禁止使用系统目录';;
esac
[[ $VERSION =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail '参数 typecho_version 无效（如 1.3.0）'

# ---- 2. 工具检查 ----
[[ $(id -u) == 0 ]] || fail '需要 root'
for t in curl python3 flock; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done
if ! command -v php >/dev/null; then
  echo '警告: 未检测到 php，请先用「运行环境」安装 PHP（≥7.4）再进行网站安装向导'
fi

# ---- 3. 并发防护 + 临时目录 ----
exec 9>/run/lock/hanyuxin-typecho.lock
flock -n 9 || fail '其他安装任务正在执行'
WORK=$(mktemp -d /tmp/hanyuxin-typecho.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---- 4. 幂等短路 ----
MARKER="$DIR/.typecho-version"
if [[ -f $MARKER ]]; then
  if [[ $(cat -- "$MARKER") == "$VERSION" ]]; then
    echo "==> Typecho $VERSION 已部署于 $DIR，跳过"
    exit 0
  fi
fi

# ---- 5. 下载（镜像轮试 + 固定版本 SHA256 校验） ----
SHA="c34cd65b2f944f464bcaa8f43b10f665f1dae13158c694546b22c35ddc296668" # v1.3.0 typecho.zip
ok=''
for prefix in "https://ghfast.top/" "https://ghproxy.net/" "https://gh.llkk.cc/" ""; do
  u="${prefix}https://github.com/typecho/typecho/releases/download/v${VERSION}/typecho.zip"
  echo "==> 尝试 $u"
  rm -f -- "$WORK/typecho.zip"
  curl -fsSL --connect-timeout 8 --retry 1 --max-time 300 -o "$WORK/typecho.zip" "$u" || continue
  if [[ $VERSION == 1.3.0 ]]; then
    echo "$SHA  $WORK/typecho.zip" | sha256sum -c --status || { echo '  SHA256 不匹配，换下一来源'; continue; }
  else
    echo '  自定义版本：无固定摘要可校验，仅做 zip 完整性检查'
    python3 -c "import zipfile,sys; zipfile.ZipFile(sys.argv[1]).testzip()" "$WORK/typecho.zip" || { echo '  zip 校验失败，换下一来源'; continue; }
  fi
  ok=1; break
done
[[ -n $ok ]] || fail '所有下载来源均失败'

# ---- 6. 解压并落位 ----
mkdir -p "$WORK/src"
python3 -m zipfile -e "$WORK/typecho.zip" "$WORK/src"
SRC="$WORK/src/build"
[[ -d $SRC ]] || SRC="$WORK/src"
[[ -f $SRC/index.php ]] || fail '压缩包结构异常（未找到 index.php）'
if [[ -d $DIR && -n $(ls -A -- "$DIR" 2>/dev/null) && ! -f $MARKER ]]; then
  fail "$DIR 已存在且非空且非本脚本部署（缺版本标记），请先清理或换目录"
fi
mkdir -p "$DIR"
find "$SRC" -mindepth 1 -maxdepth 1 -exec cp -a {} "$DIR/" \;
printf '%s\n' "$VERSION" > "$MARKER"

# ---- 7. 权限（PHP-FPM 需对 uploads 可写） ----
chmod -R a+rX "$DIR"
if id www-data >/dev/null 2>&1; then
  chown -R www-data "$DIR/usr" 2>/dev/null || true
  chown www-data "$DIR/config.inc.php" 2>/dev/null || true
elif id nginx >/dev/null 2>&1; then
  chown -R nginx "$DIR/usr" 2>/dev/null || true
fi

echo "==> 完成：Typecho $VERSION 已部署到 $DIR"
echo "==> 后续步骤：① 运行环境安装 PHP；② 数据库管理装 MySQL/MariaDB 并建库"
echo "    ③ 网站管理创建 PHP 站点，根目录指向 $DIR，浏览器进入安装向导"
