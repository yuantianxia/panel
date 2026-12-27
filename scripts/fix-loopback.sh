#!/bin/sh
# Restore Linux loopback addresses required by local database TCP clients.
set -eu

if [ "$(id -u)" -ne 0 ]; then
  echo "请使用 root 运行此修复脚本" >&2
  exit 1
fi

IP_BIN=${CLUPANEL_IP_BIN:-$(command -v ip 2>/dev/null || true)}
if [ -z "$IP_BIN" ] || [ ! -x "$IP_BIN" ]; then
  echo "未找到可执行的 ip 命令，请先安装 iproute2" >&2
  exit 1
fi

if ! "$IP_BIN" link show dev lo >/dev/null 2>&1; then
  "$IP_BIN" link add name lo type loopback || {
    echo "无法创建 lo 回环接口" >&2
    exit 1
  }
fi

"$IP_BIN" link set dev lo up || {
  echo "无法启用 lo 回环接口" >&2
  exit 1
}

has_address() {
  ha_family=$1
  ha_target=$2
  ha_kind=inet
  [ "$ha_family" = 6 ] && ha_kind=inet6
  "$IP_BIN" -o "-$ha_family" address show dev lo 2>/dev/null |
    awk -v kind="$ha_kind" -v target="$ha_target" '
      $3 == kind {
        split($4, address, "/")
        if (address[1] == target) found = 1
      }
      END { exit !found }
    '
}

ensure_address() {
  ea_family=$1
  ea_address=$2
  if ! has_address "$ea_family" "${ea_address%/*}"; then
    if ! "$IP_BIN" -"$ea_family" address add "$ea_address" dev lo; then
      # Another concurrent repair may have added the address after our check.
      if ! has_address "$ea_family" "${ea_address%/*}"; then
        echo "无法为 lo 添加 $ea_address" >&2
        exit 1
      fi
    fi
  fi
  if ! has_address "$ea_family" "${ea_address%/*}"; then
    echo "lo 上仍缺少 ${ea_address%/*}" >&2
    exit 1
  fi
}

ensure_address 4 127.0.0.1/8

# IPv6 is optional (kernels booted with ipv6.disable=1 cannot add ::1).
if [ "$(cat /proc/sys/net/ipv6/conf/lo/disable_ipv6 2>/dev/null || echo 0)" = "1" ] && command -v sysctl >/dev/null 2>&1; then
  sysctl -w net.ipv6.conf.lo.disable_ipv6=0 >/dev/null 2>&1 || true
fi
if ! has_address 6 ::1; then
  "$IP_BIN" -6 address add ::1/128 dev lo >/dev/null 2>&1 || true
fi

if has_address 6 ::1; then
  echo "lo 已具备 127.0.0.1 和 ::1"
else
  echo "lo 已具备 127.0.0.1（IPv6 ::1 不可用，已跳过）"
fi
