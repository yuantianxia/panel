import test from 'node:test'
import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { join } from 'node:path'
import { tmpdir } from 'node:os'

const root = fileURLToPath(new URL('..', import.meta.url))
const bash = process.platform === 'win32' ? 'C:/Program Files/Git/bin/bash.exe' : 'bash'
const posix = (value) => value.replaceAll('\\', '/').replace(/^([A-Za-z]):/, (_, drive) => '/' + drive.toLowerCase())
const readText = (path) => readFileSync(join(root, path), 'utf8').replaceAll('\r\n', '\n')

test('installer embeds the standalone loopback repair script atomically', () => {
  const installer = readText('scripts/install.sh')
  const marker = "<<'FIX_SCRIPT'\n"
  const start = installer.indexOf(marker)
  const end = installer.indexOf('\nFIX_SCRIPT', start + marker.length)
  assert.ok(start >= 0 && end > start, 'installer is missing the loopback helper')
  assert.equal(installer.slice(start + marker.length, end) + '\n', readText('scripts/fix-loopback.sh'))
  assert.ok(installer.includes('LOOPBACK_FIX_TMP="${LOOPBACK_FIX}.tmp.$$"'))
  assert.ok(installer.includes('cat > "$LOOPBACK_FIX_TMP"'))
  assert.ok(installer.includes('mv -f "$LOOPBACK_FIX_TMP" "$LOOPBACK_FIX"'))
  assert.match(installer, /if \[\[ ! -s "\$LOOPBACK_FIX_TMP" \]\] \|\| ! \/bin\/sh -n "\$LOOPBACK_FIX_TMP"; then/)
  assert.match(installer, /die "回环修复脚本写入失败或语法无效"/)
  assert.ok(!installer.includes('cat > "$LOOPBACK_FIX" <<'), 'helper must never be truncated in place')
})

test('loopback unit uses explicit shell and DB units never hard-require it', () => {
  const installer = readText('scripts/install.sh')
  const marker = "clupanel-loopback.service <<'UNIT'\n"
  const start = installer.indexOf(marker)
  const end = installer.indexOf('\nUNIT', start + marker.length)
  assert.ok(start >= 0 && end > start, 'installer is missing the loopback systemd unit')
  const unit = installer.slice(start + marker.length, end)
  assert.equal(unit + '\n', readText('deploy/clupanel-loopback.service'))
  assert.ok(unit.includes('ExecStart=/bin/sh /usr/local/sbin/clupanel-fix-loopback'))
  assert.ok(!unit.includes('Before=mysql'), 'DB units must not be ordered before a repair unit they do not require')
  assert.equal(existsSync(join(root, 'deploy/database-loopback.conf')), false)
  assert.ok(!installer.includes('<<\'DB_UNIT\''), 'installer must not create DB loopback drop-ins')
  assert.ok(installer.includes('rm -f "$dropin"'))
  assert.ok(installer.includes('postgresql@ mysql mariadb mysqld'))
})

test('loopback helper and installer shell parse cleanly', () => {
  for (const path of ['scripts/fix-loopback.sh', 'scripts/install.sh', 'scripts/uninstall.sh']) {
    const result = spawnSync(bash, ['-n', join(root, path)], { encoding: 'utf8' })
    assert.equal(result.status, 0, path + '\n' + result.stderr)
  }
})

test('repair adds missing loopback addresses, stays idempotent and tolerates IPv6 failure', () => {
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
      '  "-6 address add ::1/128 dev lo") if [ "$FAIL_V6" = "1" ]; then exit 2; fi; printf "1: lo inet6 ::1/128 scope host\\n" >> "$STATE6"; exit 0 ;;',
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
      FAIL_V6: '1',
      TRACE: trace, STATE4: state4, STATE6: state6
    }
    const first = spawnSync(bash, ['-c', 'PATH="$MOCK_BIN:$PATH"; export PATH; bash "$SCRIPT"'], { env, encoding: 'utf8' })
    assert.equal(first.status, 0, first.stderr)
    assert.match(first.stdout, /127\.0\.0\.1/)
    env.FAIL_V6 = '0'
    for (let n = 0; n < 2; n += 1) {
      const result = spawnSync(bash, ['-c', 'PATH="$MOCK_BIN:$PATH"; export PATH; bash "$SCRIPT"'], { env, encoding: 'utf8' })
      assert.equal(result.status, 0, result.stderr)
    }
    assert.equal(readFileSync(state4, 'utf8').trim().split('\n').length, 1)
    assert.equal(readFileSync(state6, 'utf8').trim().split('\n').length, 1)
    const calls = readFileSync(trace, 'utf8')
    assert.equal(calls.split('\n').filter((line) => line === '-4 address add 127.0.0.1/8 dev lo').length, 1)
    assert.equal(calls.split('\n').filter((line) => line === '-6 address add ::1/128 dev lo').length, 2)
  } finally { rmSync(dir, { recursive: true, force: true }) }
})

test('panel service uses weak dependency and uninstall removes helper and legacy drop-ins', () => {
  const service = readText('deploy/clupanel.service')
  const installer = readText('scripts/install.sh')
  const uninstall = readText('scripts/uninstall.sh')
  for (const text of [service, installer]) {
    assert.ok(!/^Requires=clupanel-loopback\.service$/m.test(text))
    assert.ok(text.includes('Wants=clupanel-loopback.service'))
    assert.ok(text.includes('ExecStartPre=-/bin/sh /usr/local/sbin/clupanel-fix-loopback'))
  }
  assert.ok(uninstall.includes('clupanel-loopback.service'))
  assert.ok(uninstall.includes('/usr/local/sbin/clupanel-fix-loopback'))
  assert.ok(uninstall.includes('20-clupanel-loopback.conf'))
  assert.ok(!uninstall.includes('ip address del'))
})
