import type { DbEngine, PrivPreset, RawCronTask, ScheduleItem } from './types'

const IDENT_RE = /^[A-Za-z0-9_][A-Za-z0-9_$-]{0,62}$/

export function fmtSize(size?: number): string {
  const n = Number(size || 0)
  if (n >= 1073741824) return `${(n / 1073741824).toFixed(2)} GB`
  if (n >= 1048576) return `${(n / 1048576).toFixed(1)} MB`
  if (n >= 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${n} B`
}

export function fmtUptime(seconds?: number): string {
  const s = Number(seconds || 0)
  if (s <= 0) return '—'
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (d > 0) return `${d} 天 ${h} 小时`
  if (h > 0) return `${h} 小时 ${m} 分`
  return `${Math.max(m, 1)} 分钟`
}

export function fmtTime(value?: string): string {
  if (!value) return '—'
  const t = new Date(value)
  if (Number.isNaN(t.getTime())) return String(value)
  return t.toLocaleString('zh-CN', { hour12: false })
}

export function identError(name: string, kind: 'db' | 'user' = 'db'): string {
  if (!name.trim()) return kind === 'db' ? '请输入数据库名' : '请输入用户名'
  if (!IDENT_RE.test(name)) return '仅支持字母、数字、下划线、短横线、$（字母/数字/下划线开头，≤63 字符）'
  return ''
}

export function passwordError(pwd: string): string {
  if (pwd.length < 6) return '密码至少 6 位（建议 12 位以上）'
  if (/\s/.test(pwd)) return '密码不能包含空白字符'
  return ''
}

export function genPassword(length = 16): string {
  const letters = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz'
  const alphabet = letters + '23456789'
  const extra = '!@#%*+-_='
  const all = alphabet + extra
  const bytes = new Uint32Array(length)
  crypto.getRandomValues(bytes)
  const chars = Array.from(bytes, (n, i) => (i === 0 ? letters[n % letters.length] : all[n % all.length]))
  return chars.join('')
}

export const charsetOptions = [
  { value: 'utf8mb4', label: 'utf8mb4（推荐，完整 UTF-8）' },
  { value: 'utf8mb3', label: 'utf8mb3（旧版 3 字节 UTF-8）' },
  { value: 'gbk', label: 'gbk（中文国标）' },
  { value: 'gb18030', label: 'gb18030' },
  { value: 'latin1', label: 'latin1' }
]

const collationMap: Record<string, Array<{ value: string; label: string }>> = {
  utf8mb4: [
    { value: 'utf8mb4_general_ci', label: 'utf8mb4_general_ci（通用，速度快）' },
    { value: 'utf8mb4_unicode_ci', label: 'utf8mb4_unicode_ci（Unicode 排序更准）' },
    { value: 'utf8mb4_0900_ai_ci', label: 'utf8mb4_0900_ai_ci（MySQL 8.0 默认）' },
    { value: 'utf8mb4_bin', label: 'utf8mb4_bin（区分大小写）' }
  ],
  utf8mb3: [
    { value: 'utf8_general_ci', label: 'utf8_general_ci' },
    { value: 'utf8_unicode_ci', label: 'utf8_unicode_ci' },
    { value: 'utf8_bin', label: 'utf8_bin' }
  ]
}

export function collationOptions(charset: string): Array<{ value: string; label: string }> {
  return collationMap[charset] || [{ value: `${charset}_general_ci`, label: `${charset}_general_ci` }]
}

export const presetOptions: Array<{ value: PrivPreset; label: string; help: string }> = [
  { value: 'all', label: '全部权限', help: '拥有该库全部操作权限（不含超级管理员全局权限）' },
  { value: 'readwrite', label: '读写权限', help: '可增删改查数据与常规表结构变更，适合业务应用账号' },
  { value: 'readonly', label: '只读权限', help: '仅允许查询（SELECT / SHOW VIEW），适合报表与排查账号' }
]

export function presetLabel(preset?: string): string {
  return presetOptions.find((p) => p.value === preset)?.label || '自定义权限'
}

export const pgSSLModeOptions = [
  { value: 'disable', label: 'disable（本机连接默认，不启用 SSL）' },
  { value: 'prefer', label: 'prefer（优先尝试 SSL）' },
  { value: 'require', label: 'require（强制 SSL 加密）' },
  { value: 'verify-full', label: 'verify-full（校验 SSL 与证书域名）' }
]

export const schedulePresets = [
  { label: '每天 03:00', value: '0 3 * * *' },
  { label: '每天 04:30', value: '30 4 * * *' },
  { label: '每 6 小时', value: '0 */6 * * *' },
  { label: '每 12 小时', value: '0 */12 * * *' },
  { label: '每周日 03:00', value: '0 3 * * 0' }
]

export function specLabel(spec: string): string {
  return schedulePresets.find((p) => p.value === spec)?.label || spec
}

export function parseBackupTask(task: RawCronTask): ScheduleItem | null {
  if (task.type !== 'backup_db') return null
  let parsed: { engine?: string; database?: string; keep?: number } = {}
  try {
    parsed = task.params ? (JSON.parse(task.params) as typeof parsed) : {}
  } catch {
    return null
  }
  if (!parsed.database || (parsed.engine !== 'mysql' && parsed.engine !== 'pg')) return null
  return {
    raw: task,
    id: task.id,
    name: task.name,
    spec: task.spec,
    enabled: !!task.enabled,
    next_run: task.next_run,
    last_status: task.last_status,
    engine: parsed.engine as DbEngine,
    database: parsed.database,
    keep: Number(parsed.keep || 0)
  }
}

export function defaultScheduleName(engine: DbEngine, database: string): string {
  return `备份${engine === 'mysql' ? 'MySQL' : 'PG'}_${database}`
}

export function grantScopeDbName(scope: string): string {
  if (scope === '*.*' || scope === '*') return '*'
  return scope.replace(/\.\*$/, '').replace(/\.$/, '')
}

export function isBuiltinPgUser(name: string): boolean {
  return name === 'postgres' || name.startsWith('pg_')
}

export function engineLabel(engine: string): string {
  return engine === 'pg' ? 'PostgreSQL' : 'MySQL'
}

export const DEFAULT_EXPORT_DIR = '/var/backups/clupanel'
export const EXPORT_STORAGE_KEY = 'clupanel.db.exportDir'

export function normalizeExportDir(raw: string): string {
  return raw.trim().replace(/\/+$/, '') || DEFAULT_EXPORT_DIR
}

export function exportFolderHref(dir: string): string {
  return `/files?path=${encodeURIComponent(normalizeExportDir(dir))}`
}

export function exportDownloadUrl(dir: string, file: string): string {
  return `/api/dbmgr/export/download?dir=${encodeURIComponent(normalizeExportDir(dir))}&file=${encodeURIComponent(file)}`
}

export function sqlFileNameError(name: string): string {
  const n = name.trim()
  if (!n) return '请选择 SQL 文件'
  const lower = n.toLowerCase()
  if (!lower.endsWith('.sql') && !lower.endsWith('.sql.gz')) return '仅支持 .sql 或 .sql.gz 文件'
  return ''
}

export function stageUploadName(uploadId: string, originalName: string): string {
  const base = originalName.split(/[\/]/).pop() || 'import.sql'
  const clean = base.replace(/[^A-Za-z0-9._-]/g, '_')
  return `${uploadId}-${clean}`.slice(-180)
}
