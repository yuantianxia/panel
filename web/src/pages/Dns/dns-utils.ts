// DNS 页面共享类型、常量与纯函数工具（useDnsModel.ts 会重导出以保持原有对外导出兼容）

export type DnsTab = 'records' | 'logs'

export interface DNSProviderField { key: string; label: string; required?: boolean; secret?: boolean; placeholder?: string }
export interface DNSProvider { id: string; name: string; supported: boolean; sdk?: string; doc?: string; fields: DNSProviderField[]; types?: string[] }
export interface DNSAccount { id: number; name: string; provider: string; created_at?: string; updated_at?: string }
export interface DNSZone { id: string; name: string }
export interface DNSRecord { id: string; name: string; type: string; value: string; ttl: number; line?: string }
export interface DNSLog { id?: number | string; created_at?: string; site?: string; domain: string; record_type: string; value: string; action: string; status: string; message?: string }
export interface CdnCredStatus { configured?: boolean; valid?: boolean; username?: string; error?: string }
export interface CDNStatus { configured?: boolean; valid?: boolean; username?: string; error?: string; server_ip?: string; hscdn?: CdnCredStatus; aliyun?: CdnCredStatus; tencent?: CdnCredStatus }
export interface CdnCredGroup { id: string; name: string; hint?: string; fields: Array<{ key: string; label: string; secret?: boolean }> }

export interface ImportItem { line?: number; id?: string; domain?: string; type?: string; value?: string; ttl?: number; status: string; action?: string; message?: string }
export interface ImportResult { total: number; valid?: number; success: number; failed: number; skipped: number; items: ImportItem[] }
export interface BatchItemResult { id: string; domain?: string; type?: string; value?: string; status: string; message?: string }
export interface BatchResult { total: number; success: number; failed: number; items: BatchItemResult[] }
export interface LogStats { total: number; success: number; failed: number; skipped: number }
export interface ContextSnapshot { accountId: string; zone: string }

export interface AccountForm { id: number; name: string; provider: string; fields: Record<string, string> }
export interface RecordFormValues { id: string; sub: string; type: string; value: string; ttl: number; priority: number; weight: number; port: number }
export type ImportMode = 'upsert' | 'create'

export interface AccountTestBanner {
  status: 'success' | 'error'
  count?: number
  zones?: string[]
  elapsedMs?: number
  message?: string
}

export const TYPE_META: Record<string, { label: string; hint: string; priority?: boolean; weight?: boolean; port?: boolean; sub?: string }> = {
  A: { label: 'A', hint: '服务器 IPv4 地址，如 1.2.3.4' },
  AAAA: { label: 'AAAA', hint: '服务器 IPv6 地址，如 2001:db8::1' },
  CNAME: { label: 'CNAME', hint: '目标域名，如 cdn.example.com' },
  TXT: { label: 'TXT', hint: '文本内容，如 v=spf1 ~all' },
  MX: { label: 'MX', hint: '邮件服务器域名，如 mail.example.com', priority: true },
  NS: { label: 'NS', hint: '域名服务器，如 ns1.example.com' },
  SRV: { label: 'SRV', hint: '目标域名，如 sip.example.com', priority: true, weight: true, port: true, sub: '服务定位，如 _sip._tcp' },
  CAA: { label: 'CAA', hint: '如 0 issue "letsencrypt.org"' },
  PTR: { label: 'PTR', hint: '指向的主机名，如 host.example.com' },
  REDIRECT_URL: { label: '显性URL', hint: '完整跳转地址，如 https://example.com' },
  FORWARD_URL: { label: '隐性URL', hint: '完整目标地址，如 https://example.com' },
  HTTPS: { label: 'HTTPS', hint: 'RFC 9460，如 1 example.com alpn=h2' },
  SVCB: { label: 'SVCB', hint: 'RFC 9460，如 1 example.com alpn=h2' }
}

export const CDN_CRED_GROUPS: CdnCredGroup[] = [
  { id: 'hscdn', name: '恒枢云 SCDN', hint: '恒枢云控制台 →「API 密钥」复制（64 位十六进制）', fields: [{ key: 'key', label: 'API 密钥', secret: true }] },
  { id: 'aliyun', name: '阿里云（ESA / CDN）', hint: 'RAM 访问密钥，ESA 与 CDN 共用', fields: [{ key: 'access_key_id', label: 'AccessKey ID' }, { key: 'access_key_secret', label: 'AccessKey Secret', secret: true }] },
  { id: 'tencent', name: '腾讯云（EdgeOne）', hint: '访问管理 → 云 API 密钥', fields: [{ key: 'secret_id', label: 'SecretId' }, { key: 'secret_key', label: 'SecretKey', secret: true }] }
]

export const REC_TYPES = ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'NS']

export const IMPORT_PLACEHOLDER = `每行一条，格式：名称 类型 记录值 [TTL]
www A 1.2.3.4
@ MX 10 mail.example.com
_sip._tcp SRV 10 60 5060 sip.example.com
@ CAA 0 issue "letsencrypt.org"
www 600 IN CNAME cdn.example.com
# 或 ; 开头为注释；TTL 可省略默认 600`

export const CAA_EXAMPLE = '0 issue "letsencrypt.org"'

export const fmtTime = (value?: string) => value ? String(value).replace('T', ' ').slice(0, 19) : ''

export const ZONES_CACHE_TTL = 5 * 60 * 1000
export const RECORDS_CACHE_TTL = 2 * 60 * 1000

const SHORT_PROVIDER_NAMES: Record<string, string> = {
  aliyun: '阿里云',
  tencentcloud: '腾讯云',
  huaweicloud: '华为云',
  baiducloud: '百度智能云',
  volcengine: '火山引擎',
  jdcloud: '京东云',
  azure: 'Azure',
  route53: 'AWS',
  cloudflare: 'Cloudflare'
}

export function shortProviderName(providerId: string, providers: DNSProvider[] = []): string {
  if (SHORT_PROVIDER_NAMES[providerId]) return SHORT_PROVIDER_NAMES[providerId]
  const full = providers.find((p) => p.id === providerId)?.name || providerId
  return full.replace(/解析\s*DNS|云解析|DNSPod|\s*DNS/gi, '').trim() || full
}

/** 从完整记录名提取相对主机记录（根域名为 @） */
export function subFromName(fullName: string, zone: string): string {
  const cleanZone = zone.replace(/\.$/, '').toLowerCase()
  let cleanName = (fullName || '').trim().replace(/\.$/, '')
  if (!cleanName) return '@'
  if (cleanName.toLowerCase() === cleanZone) return '@'
  const suffix = `.${cleanZone}`
  if (cleanName.toLowerCase().endsWith(suffix)) {
    cleanName = cleanName.slice(0, cleanName.length - suffix.length)
  }
  return cleanName || '@'
}

export function fullRecordName(sub: string, zone: string): string {
  const trimmed = sub.trim().replace(/\.$/, '')
  if (!trimmed || trimmed === '@') return zone || '—'
  return `${trimmed}.${zone}`
}

export function formatTtl(ttl: number): string {
  if (!Number.isFinite(ttl) || ttl <= 0) return '—'
  if (ttl % 86400 === 0) return `${ttl / 86400} 天`
  if (ttl % 3600 === 0) return `${ttl / 3600} 小时`
  if (ttl % 60 === 0) return `${ttl / 60} 分钟`
  if (ttl < 60) return `${ttl} 秒`
  return `${Math.floor(ttl / 60)} 分 ${ttl % 60} 秒`
}

export function recordTypeTone(type: string): 'ok' | 'warn' | 'danger' | 'info' | 'neutral' {
  switch (type.toUpperCase()) {
    case 'A': return 'info'
    case 'AAAA': return 'ok'
    case 'CNAME': return 'warn'
    case 'MX': return 'info'
    case 'SRV': return 'warn'
    case 'CAA': return 'ok'
    case 'TXT': return 'neutral'
    case 'NS': return 'info'
    default: return 'neutral'
  }
}

export function recordTypeLabel(type: string): string {
  return TYPE_META[type]?.label || type
}

const DOMAIN_RE = /^(\*\.)?([a-zA-Z0-9_](?:[a-zA-Z0-9_-]{0,61}[a-zA-Z0-9_])?\.)+[a-zA-Z]{2,63}\.?$/
const IPV4_RE = /^((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)$/

export function isDomainLike(value: string): boolean {
  return DOMAIN_RE.test(value.trim())
}

/** 保存前的本地格式预校验：返回错误文案或 null（不合法时不发请求） */
export function validateRecordForm(form: Pick<RecordFormValues, 'sub' | 'type' | 'value' | 'ttl' | 'priority' | 'weight' | 'port'>): string | null {
  const value = form.value.trim()
  const sub = form.sub.trim()
  if (/\s/.test(sub)) return '主机记录不能包含空格（根域名请填 @）'
  if (!value) return '请填写记录值'
  if (!Number.isFinite(form.ttl) || form.ttl < 1 || form.ttl > 604800) return 'TTL 需在 1 - 604800 秒之间'

  switch (form.type.toUpperCase()) {
    case 'A':
      if (!IPV4_RE.test(value)) return 'A 记录需填写合法的 IPv4 地址（如 1.2.3.4）'
      break
    case 'AAAA':
      if (!value.includes(':') || !/^[0-9a-fA-F:.]+$/.test(value) || value.split('::').length > 2) return 'AAAA 记录需填写合法的 IPv6 地址（如 2001:db8::1）'
      break
    case 'CNAME':
    case 'NS':
    case 'PTR':
      if (!isDomainLike(value)) return `${form.type.toUpperCase()} 记录需填写目标域名（如 target.example.com）`
      break
    case 'REDIRECT_URL':
    case 'FORWARD_URL':
      if (!/^https?:\/\/\S+$/i.test(value)) return 'URL 跳转记录需以 http:// 或 https:// 开头'
      break
    case 'MX': {
      const host = value.replace(/^\d+\s+/, '')
      if (!isDomainLike(host)) return 'MX 记录值需为邮件服务器域名（如 mail.example.com）'
      if (form.priority < 0 || form.priority > 65535) return 'MX 优先级需在 0 - 65535 之间'
      break
    }
    case 'SRV':
      if (!isDomainLike(value)) return 'SRV 目标需为域名（如 sip.example.com）'
      if (form.port < 1 || form.port > 65535) return 'SRV 端口需在 1 - 65535 之间'
      if (form.priority < 0 || form.priority > 65535 || form.weight < 0 || form.weight > 65535) return 'SRV 优先级与权重需在 0 - 65535 之间'
      break
    default:
      break
  }
  return null
}

/** 把规范化后的行（MX 已含优先级）拆成编辑表单字段；CAA 等保持规范原串 */
export function splitRecordValue(type: string, value: string): { value: string; priority: number; weight: number; port: number } {
  let priority = 10
  const weight = 5
  const port = 0
  if (type === 'MX') {
    const match = value.match(/^(\d+)\s+(.+)$/)
    priority = match ? Number(match[1]) : 10
    return { value: match ? match[2] : value, priority, weight, port }
  }
  if (type === 'SRV') {
    const parts = value.trim().split(/\s+/)
    if (parts.length === 4) {
      return { value: parts[3], priority: Number(parts[0]), weight: Number(parts[1]), port: Number(parts[2]) }
    }
  }
  return { value, priority, weight, port }
}

export function nonEmptyFields(fields: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {}
  for (const [key, value] of Object.entries(fields)) {
    const trimmed = String(value || '').trim()
    if (trimmed) out[key] = trimmed
  }
  return out
}

export function formatDuration(ms: number): string {
  return ms < 1000 ? `${Math.max(1, Math.round(ms))} ms` : `${(ms / 1000).toFixed(2)} s`
}

export function extractErrorMessage(error: unknown, fallback = '操作失败，请稍后重试'): string {
  if (error instanceof Error && error.message) return error.message
  if (typeof error === 'string' && error) return error
  return fallback
}

export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch { /* 继续尝试降级方案 */ }
  try {
    const area = document.createElement('textarea')
    area.value = text
    area.style.position = 'fixed'
    area.style.opacity = '0'
    document.body.appendChild(area)
    area.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(area)
    return ok
  } catch {
    return false
  }
}
