#!/bin/bash
# Headscale 自建 Tailscale 控制服务器：官方 Release 单二进制 + 官方示例配置（幂等）。
# 客户端接入: tailscale up --login-server=<server_url> ；管理: headscale nodes list
# 卸载应用不删除服务与数据，彻底清理:
#   systemctl disable --now headscale && rm -rf /etc/headscale /var/lib/headscale \
#     /usr/local/bin/headscale /etc/systemd/system/headscale.service /var/lib/hanyuxin-headscale.installed \
#     && systemctl daemon-reload
set -euo pipefail
umask 077

fail() { printf '错误: %s\n' "$*" >&2; exit 1; }

# ---- 1. 参数读取与校验 ----
VER=0.29.8
SRV_URL=${PANEL_PARAM_SERVER_URL:-}
PORT=${PANEL_PARAM_PORT:-8080}
[[ $SRV_URL =~ ^https?://[A-Za-z0-9.:_/-]+$ ]] || fail '参数 server_url 无效（如 http://vpn.example.com 或 http://1.2.3.4:8080）'
[[ $PORT =~ ^[1-9][0-9]{0,4}$ ]] && [ "$PORT" -le 65535 ] || fail '参数 port 无效（1-65535）'
[[ $(id -u) == 0 ]] || fail '需要 root'

# ---- 2. 工具检查 ----
for t in curl flock systemctl diff; do
  command -v "$t" >/dev/null || fail "缺少 $t"
done
ARCH=$(uname -m)
case $ARCH in
  x86_64) RA=amd64;;
  aarch64) RA=arm64;;
  *) fail "不支持的架构: $ARCH";;
esac

# ---- 3. 并发防护 + 临时目录 ----
exec 9>/run/lock/hanyuxin-headscale.lock
flock -n 9 || fail '其他安装任务正在执行'
WORK=$(mktemp -d /tmp/hanyuxin-headscale.XXXXXX)
trap 'rm -rf -- "$WORK"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# ---- 4. 幂等：已装则按参数就地改写配置（server_url/port），有变化才重启 ----
CONF=/etc/headscale/config.yaml
if [[ -f /var/lib/hanyuxin-headscale.installed && -x /usr/local/bin/headscale ]]; then
  echo '==> 已安装，按本次参数改写配置'
  [[ -f $CONF ]] || fail '已安装但缺少配置文件，请先手工清理后重装'
  sed -i -e "s|^server_url: .*|server_url: ${SRV_URL}|" -e "s|^listen_addr: .*|listen_addr: 0.0.0.0:${PORT}|" -- "$CONF"
  systemctl restart headscale
  systemctl is-active --quiet headscale || fail 'headscale 服务重启后未运行'
  echo '==> 完成'
  exit 0
fi

# ---- 5. 下载（镜像轮试 + 二进制版本强校验） ----
ok=''
for prefix in "https://ghfast.top/" "https://ghproxy.net/" "https://gh.llkk.cc/" ""; do
  u="${prefix}https://github.com/juanfont/headscale/releases/download/v${VER}/headscale_${VER}_linux_${RA}"
  echo "==> 尝试 $u"
  rm -f -- "$WORK/headscale"
  curl -fsSL --connect-timeout 8 --retry 1 --max-time 300 -o "$WORK/headscale" "$u" || continue
  chmod 0755 "$WORK/headscale"
  "$WORK/headscale" version 2>/dev/null | grep -q "$VER" || { echo '  版本校验失败，换下一来源'; continue; }
  ok=1; break
done
[[ -n $ok ]] || fail '所有下载来源均失败'

# ---- 6. 官方示例配置（多来源兜底），按参数改写 server_url 与监听端口 ----
conf_ok=''
for u in \
  "https://raw.githubusercontent.com/juanfont/headscale/v${VER}/config-example.yaml" \
  "https://ghfast.top/https://github.com/juanfont/headscale/raw/v${VER}/config-example.yaml" \
  "https://ghproxy.net/https://github.com/juanfont/headscale/raw/v${VER}/config-example.yaml" \
  "https://gh.llkk.cc/https://github.com/juanfont/headscale/raw/v${VER}/config-example.yaml"; do
  echo "==> 配置来源 $u"
  curl -fsSL --connect-timeout 8 --retry 1 --max-time 60 -o "$WORK/config.yaml" "$u" || continue
  grep -q '^server_url:' "$WORK/config.yaml" && grep -q '^listen_addr:' "$WORK/config.yaml" && { conf_ok=1; break; }
done
[[ -n $conf_ok ]] || fail '示例配置下载失败'
sed -i -e "s|^server_url: .*|server_url: ${SRV_URL}|" -e "s|^listen_addr: .*|listen_addr: 0.0.0.0:${PORT}|" -- "$WORK/config.yaml"

# ---- 7. 安装 + systemd 托管 ----
mkdir -p /etc/headscale /var/lib/headscale /usr/local/bin
install -m 0755 "$WORK/headscale" /usr/local/bin/headscale
install -m 0600 "$WORK/config.yaml" "$CONF"
cat > /etc/systemd/system/headscale.service <<UNIT
[Unit]
Description=Headscale - Tailscale control server
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/headscale serve --config /etc/headscale/config.yaml
Restart=always
RestartSec=5
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable --now headscale >/dev/null 2>&1 || true
systemctl is-active --quiet headscale || fail 'headscale 服务未运行'
: > /var/lib/hanyuxin-headscale.installed

# ---- 8. 回显 ----
if [[ -n ${PANEL_INFO_FILE:-} && ! -L $PANEL_INFO_FILE ]]; then
  printf '%s\n' "{\"URL\":\"${SRV_URL}\",\"USER\":\"\",\"PASS\":\"\",\"PORTS\":\"${PORT}\"}" > "$PANEL_INFO_FILE"
  chmod 0600 -- "$PANEL_INFO_FILE"
fi
echo "==> 完成：headscale $VER 服务已启动（$SRV_URL）"
echo '    客户端接入: tailscale up --login-server='"$SRV_URL"
echo '    管理命令: headscale nodes list / headscale users list'
echo '    云安全组请自行放行 '"$PORT"'（UDP 3478 STUN 为可选加速端口）'
