import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'
import { tmpdir } from 'node:os'

const root = fileURLToPath(new URL('..', import.meta.url))
const bash = process.platform === 'win32' ? 'C:/Program Files/Git/bin/bash.exe' : 'bash'
const posix = (value) => value.replaceAll('\\', '/').replace(/^([A-Za-z]):/, (_, drive) => '/' + drive.toLowerCase())
const readText = (path) => readFileSync(join(root, path), 'utf8').replaceAll('\r\n', '\n')

test('installer embeds the standalone loopback repair script byte-for-byte', () => {
  const installer = readText('scripts/install.sh')
  const marker = "<<'FIX_SCRIPT'\n"
  const start = installer.indexOf(marker)
  const end = installer.indexOf('\nFIX_SCRIPT', start + marker.length)
  assert.ok(start >= 0 && end > start, 'installer is missing the loopback helper')
  assert.equal(installer.slice(start + marker.length, end) + '\n', readText('scripts/fix-loopback.sh'))
  assert.match(installer, /if \[\[ ! -s "\$LOOPBACK_FIX" \]\] \|\| ! \/bin\/sh -n "\$LOOPBACK_FIX"; then/)
  assert.match(installer, /die "回环修复脚本写入失败或语法无效"/)
})

test('installer and deploy unit keep the same boot ordering', () => {
  const installer = readText('scripts/install.sh')
  const marker = "clupanel-loopback.service <<'UNIT'\n"
  const start = installer.indexOf(marker)
  const end = installer.indexOf('\nUNIT', start + marker.length)
  assert.ok(start >= 0 && end > start, 'installer is missing the loopback systemd unit')
  const unit = installer.slice(start + marker.length, end)
  assert.equal(unit + '\n', readText('deploy/clupanel-loopback.service'))
  assert.ok(unit.includes('After=network.target'))
  assert.ok(unit.includes('Before=') && unit.includes('postgresql.service'))
  assert.ok(unit.includes('ExecStart=/usr/local/sbin/clupanel-fix-loopback'))
  const dbDropIn = readText('deploy/database-loopback.conf')
  assert.ok(dbDropIn.includes('Requires=clupanel-loopback.service'))
  assert.ok(dbDropIn.includes('After=clupanel-loopback.service'))
  assert.ok(dbDropIn.includes('ExecStartPre=/usr/local/sbin/clupanel-fix-loopback'))
  assert.match(installer, /20-clupanel-loopback\.conf" <<'DB_UNIT'[\s\S]*?ExecStartPre=\/usr\/local\/sbin\/clupanel-fix-loopback/)
  assert.ok(installer.includes('postgresql@ mysql mariadb mysqld'))
})

test('loopback helper and installer shell parse cleanly', () => {
  for (const path of ['scripts/fix-loopback.sh', 'scripts/install.sh', 'scripts/uninstall.sh']) {
    const result = spawnSync(bash, ['-n', join(root, path)], { encoding: 'utf8' })
    assert.equal(result.status, 0, path + '\n' + result.stderr)
  }
})

test('repair adds missing IPv4 and IPv6 loopback addresses and stays idempotent', () => {
  const dir = mkdtempSync(join(tmpdir(), 'clupanel-loopback-'))
  try {
    const ipPath = join(dir, 'ip')
    const state4 = join(dir, 'ipv4')
    const state6 = join(dir, 'ipv6')
    const trace = join(dir, 'trace')
    writeFileSync(ipPath, [
      '#!/bin/sh',
      'printf "%s\\n" "$*" >> "$TRACE"',
      'case "$*" in',
      '  "link show dev lo") exit 0 ;;',
      '  "link set dev lo up") exit 0 ;;',
      '  "-o -4 address show dev lo") cat "$STATE4"; exit 0 ;;',
      '  "-o -6 address show dev lo") cat "$STATE6"; exit 0 ;;',
      '  "-4 address add 127.0.0.1/8 dev lo") printf "1: lo inet 127.0.0.1/8 scope host lo\\n" >> "$STATE4"; exit 0 ;;',
      '  "-6 address add ::1/128 dev lo") printf "1: lo inet6 ::1/128 scope host\\n" >> "$STATE6"; exit 0 ;;',
      '  *) exit 2 ;;',
      'esac',
      ''
    ].join('\n'), { mode: 0o700 })
    writeFileSync(join(dir, 'id'), '#!/bin/sh\n[ "$1" = "-u" ] && echo 0\n', { mode: 0o700 })
    writeFileSync(join(dir, 'sysctl'), [
      '#!/bin/sh',
      'if [ "$1" = "-n" ]; then echo "$SYSCTL_VALUE"; exit 0; fi',
      'if [ "$1" = "-w" ]; then echo "$*" >> "$TRACE"; exit 0; fi',
      'exit 1',
      ''
    ].join('\n'), { mode: 0o700 })
    writeFileSync(state4, '')
    writeFileSync(state6, '')
    const env = {
      ...process.env,
      MOCK_BIN: posix(dir),
      SCRIPT: posix(join(root, 'scripts/fix-loopback.sh')),
      CLUPANEL_IP_BIN: posix(ipPath),
      SYSCTL_VALUE: '0',
      TRACE: trace, STATE4: state4, STATE6: state6
    }
    for (let n = 0; n < 2; n += 1) {
      const result = spawnSync(bash, ['-c', 'PATH="$MOCK_BIN:$PATH"; export PATH; bash "$SCRIPT"'], { env, encoding: 'utf8' })
      assert.equal(result.status, 0, result.stderr)
    }
    assert.equal(readFileSync(state4, 'utf8').trim().split('\n').length, 1)
    assert.equal(readFileSync(state6, 'utf8').trim().split('\n').length, 1)
    const calls = readFileSync(trace, 'utf8')
    assert.equal(calls.split('\n').filter((line) => line === '-4 address add 127.0.0.1/8 dev lo').length, 1)
    assert.equal(calls.split('\n').filter((line) => line === '-6 address add ::1/128 dev lo').length, 1)
  } finally { rmSync(dir, { recursive: true, force: true }) }
})

test('panel service requires the repair and uninstall removes only its helper', () => {
  const service = readText('deploy/clupanel.service')
  const uninstall = readText('scripts/uninstall.sh')
  assert.ok(service.includes('Requires=clupanel-loopback.service'))
  assert.ok(service.includes('ExecStartPre=/usr/local/sbin/clupanel-fix-loopback'))
  assert.ok(uninstall.includes('clupanel-loopback.service'))
  assert.ok(uninstall.includes('/usr/local/sbin/clupanel-fix-loopback'))
  assert.ok(uninstall.includes('20-clupanel-loopback.conf'))
  assert.ok(!uninstall.includes('ip address del'))
})
