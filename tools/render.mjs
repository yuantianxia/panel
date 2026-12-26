#!/usr/bin/env node
// 将 lib/common.sh 内嵌到每个 scripts/*.sh 的公共库标记块，并同步 catalog.json 的 script_sha256。
// 用法：
//   node tools/render.mjs          # 渲染 + 同步 sha256（不改版本号）
//   node tools/render.mjs --bump   # 同步 sha256，并对脚本字节发生变化的条目递增 version
//   node tools/render.mjs --check  # 只检查不同步则退出码 1（不写文件）
import fs from 'node:fs'
import path from 'node:path'
import crypto from 'node:crypto'
import { fileURLToPath } from 'node:url'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..')
const LIB = fs.readFileSync(path.join(ROOT, 'lib', 'common.sh'), 'utf8').replace(/\r\n/g, '\n').trimEnd()
const BEGIN = '# BEGIN COMMON LIB (managed by tools/render; do not edit)'
const END = '# END COMMON LIB'
const args = new Set(process.argv.slice(2))
const checkOnly = args.has('--check')
const bump = args.has('--bump')

const sha256 = (buf) => crypto.createHash('sha256').update(buf).digest('hex')
const block = `${BEGIN}\n${LIB}\n${END}`

function embed(source) {
  const s = source.replace(/\r\n/g, '\n')
  const re = /# BEGIN COMMON LIB[^\n]*\n[\s\S]*?# END COMMON LIB/
  if (re.test(s)) return s.replace(re, () => block)
  const lines = s.split('\n')
  let idx = lines.findIndex((l) => /^umask\s+/.test(l.trim()))
  if (idx < 0) idx = lines.findIndex((l) => l.includes('set -euo pipefail'))
  if (idx < 0) idx = 0
  lines.splice(idx + 1, 0, block)
  return lines.join('\n')
}

const scriptsDir = path.join(ROOT, 'scripts')
const names = fs.readdirSync(scriptsDir).filter((f) => f.endsWith('.sh')).sort()
const catalogPath = path.join(ROOT, 'catalog.json')
const catalogRaw = fs.readFileSync(catalogPath, 'utf8').replace(/\r\n/g, '\n')
const catalog = JSON.parse(catalogRaw)
const scriptApps = new Map(catalog.apps.filter((a) => a.kind === 'script').map((a) => [a.key, a]))

const errors = []
let changed = 0
for (const name of names) {
  const key = name.slice(0, -3)
  if (!scriptApps.has(key)) errors.push(`scripts/${name} 未在 catalog.json 登记`)
}
for (const [key] of scriptApps) {
  if (!names.includes(`${key}.sh`)) errors.push(`catalog 脚本应用 ${key} 缺少 scripts/${key}.sh`)
}
if (errors.length) {
  for (const e of errors) console.error(e)
  process.exit(1)
}

for (const name of names) {
  const key = name.slice(0, -3)
  const file = path.join(scriptsDir, name)
  const rendered = embed(fs.readFileSync(file, 'utf8'))
  const buf = Buffer.from(rendered, 'utf8')
  const digest = sha256(buf)
  if (rendered !== fs.readFileSync(file, 'utf8').replace(/\r\n/g, '\n')) {
    changed++
    if (!checkOnly) fs.writeFileSync(file, buf)
  }
  const app = scriptApps.get(key)
  if (app.script_sha256 !== digest) {
    if (bump && app.script_sha256) app.version = bumpVersion(app.version)
    app.script_sha256 = digest
    changed++
  }
  app.script = `https://cnb.cool/hanyuxin/panel/-/git/raw/jiaoben/scripts/${key}.sh`
}

function bumpVersion(v) {
  const m = String(v || '').match(/^(\d+)\.(\d+)\.(\d+)$/)
  if (!m) return '2.0.0'
  return `${m[1]}.${Number(m[2]) + 1}.0`
}

const outJson = JSON.stringify(catalog, null, 2) + '\n'
if (checkOnly) {
  if (changed > 0 || outJson !== catalogRaw) {
    console.error(`渲染产物与当前文件不同步（${changed} 处）；请先运行 node tools/render.mjs`)
    process.exit(1)
  }
  console.log(`公共库内嵌与 script_sha256 一致（${names.length} 个脚本）`)
} else {
  if (outJson !== catalogRaw) fs.writeFileSync(catalogPath, outJson)
  console.log(`已渲染 ${names.length} 个脚本，同步 script_sha256 与 catalog.json`)
}
