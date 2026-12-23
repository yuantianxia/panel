import { safeGetItem, safeSetItem } from '../../utils/safe-storage'

export type CertTab = 'list' | 'issue' | 'profiles'

export interface CertRow {
  domain: string
  domains?: string[]
  not_after?: string
  days_left: number
  source: string
  ca?: string
  challenge?: string
  staging?: boolean
  panel_tls?: boolean
  auto_renew?: boolean
  issued_at?: string
  renew?: { last_attempt?: string; last_success?: string; last_error?: string }
  bound_sites?: string[]
}

export interface CertCA {
  id: string
  name: string
  doc?: string
  eab?: string
  has_staging?: boolean
}

export interface CertDNSProvider {
  id: string
  name: string
  fields: Array<{
    key: string
    label: string
    required?: boolean
    secret?: boolean
    textarea?: boolean
    placeholder?: string
  }>
}

export interface DnsAccountRef {
  id: number
  name: string
  provider: string
}

export interface CertSite {
  id: number
  name: string
  domains: string
}

export interface PreflightPort {
  free: boolean
  engine_label?: string
  yieldable?: boolean
  file_challenge?: boolean
}

export interface PreflightDomain {
  domain: string
  is_ip?: boolean
  private?: boolean
  resolves?: boolean
  resolved_addrs?: string[]
  resolves_to_server?: boolean
  warning?: string
}

export interface PreflightReport {
  public_ips?: string[]
  ports?: Record<string, PreflightPort>
  domains?: PreflightDomain[]
}

export interface DeployResult {
  site_id: number
  site: string
  ok: boolean
  error?: string
}

export interface AcmeProfile {
  id: number
  name: string
  ca: string
  ca_dir: string
  email: string
  eab_kid: string
  has_eab_hmac: boolean
  has_relay_token: boolean
  default_challenge: string
  default_dns_account_id: number
  staging: boolean
  is_default: boolean
  last_used_at?: string
  created_at: string
  updated_at: string
}

export interface AcmeProfileDraft {
  name: string
  ca: string
  ca_dir: string
  email: string
  eab_kid: string
  eab_hmac: string
  google_relay_token: string
  clear_eab_hmac: boolean
  clear_relay_token: boolean
  has_eab_hmac: boolean
  has_relay_token: boolean
  default_challenge: string
  default_dns_account_id: string
  staging: boolean
  is_default: boolean
}

export interface ProbeResult {
  ok: boolean
  directory: string
  latency_ms: number
  external_account_required?: boolean
  website?: string
  terms_of_service?: string
  is_google_relay?: boolean
  error?: string
}

export interface IssueForm {
  domains: string
  email: string
  staging: boolean
  ca: string
  ca_dir: string
  eab_kid: string
  eab_hmac: string
  google_relay_token: string
  challenge: string
  dns_mode: string
  dns_account_id: string
  dns_provider: string
  dns_fields: Record<string, string>
}

export interface LegacyCustomDir {
  dir: string
  email?: string
  eab_kid?: string
  eab_hmac?: string
  google_relay_token?: string
}

const LEGACY_CUSTOM_DIRS_KEY = 'wm_acme_custom_dirs'

export function isGoogleRelayDirectory(raw: string): boolean {
  try {
    const url = new URL(raw.trim())
    const path = url.pathname.length > 1 && url.pathname.endsWith('/') ? url.pathname.slice(0, -1) : url.pathname
    return url.protocol === 'https:' && url.hostname.toLowerCase() === 'acme.hanyuxin.cv' &&
      !url.port && !url.username && !url.password && !url.search && !url.hash &&
      (path === '/google' || path === '/acme/google/directory')
  } catch {
    return false
  }
}

export function normalizeDirKey(raw: string): string {
  const text = raw.trim()
  if (!text) return ''
  try {
    const url = new URL(text)
    url.protocol = url.protocol.toLowerCase()
    url.hostname = url.hostname.toLowerCase()
    if (isGoogleRelayDirectory(url.toString())) return 'https://acme.hanyuxin.cv/google'
    if (url.pathname.length > 1 && url.pathname.endsWith('/')) url.pathname = url.pathname.slice(0, -1)
    return url.toString()
  } catch {
    return text.toLowerCase()
  }
}

export function requiresGoogleRelayToken(ca: string, caDir: string, staging: boolean): boolean {
  if (ca === 'google') return !staging
  return ca === 'custom' && isGoogleRelayDirectory(caDir)
}

export function loadLegacyCustomDirs(): LegacyCustomDir[] {
  try {
    const arr = JSON.parse(safeGetItem(LEGACY_CUSTOM_DIRS_KEY, '[]'))
    if (!Array.isArray(arr)) return []
    const seen = new Map<string, LegacyCustomDir>()
    for (const item of arr as Array<string | Record<string, unknown>>) {
      const dir = typeof item === 'string' ? item.trim() : typeof item?.dir === 'string' ? item.dir.trim() : ''
      if (!dir) continue
      const obj = typeof item === 'object' && item !== null ? item : {}
      const entry: LegacyCustomDir = {
        dir,
        email: typeof obj.email === 'string' ? obj.email : undefined,
        eab_kid: typeof obj.eab_kid === 'string' ? obj.eab_kid : undefined,
        eab_hmac: typeof obj.eab_hmac === 'string' ? obj.eab_hmac : undefined,
        google_relay_token: typeof obj.google_relay_token === 'string' ? obj.google_relay_token : undefined
      }
      const key = normalizeDirKey(dir)
      seen.delete(key)
      seen.set(key, entry)
    }
    return [...seen.values()]
  } catch {
    return []
  }
}

export function clearLegacyCustomDirs(): void {
  safeSetItem(LEGACY_CUSTOM_DIRS_KEY, '[]')
}

export function isIPStr(value: string): boolean {
  const text = value.trim()
  if (!text) return false
  const match = text.match(/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/)
  if (match) return match.slice(1).every((part) => Number(part) <= 255)
  return text.includes(':') && /^[0-9a-fA-F:]+$/.test(text) && text.length >= 2
}

export function isWildcardDomain(value: string): boolean {
  return value.trim().startsWith('*.')
}

export function parseDomains(raw: string): string[] {
  const seen = new Set<string>()
  const out: string[] = []
  for (const part of raw.split(/[,;\s]+/)) {
    const item = part.trim().toLowerCase()
    if (!item || seen.has(item)) continue
    seen.add(item)
    out.push(item)
  }
  return out
}

export function sourceLabel(source: string): string {
  return ({ upload: '上传', acme: 'ACME', xinssl: '付费' } as Record<string, string>)[source] || source
}

export function caShortName(caId: string, cas?: CertCA[]): string {
  const found = cas?.find((item) => item.id === caId)
  if (found) return found.name
  const fallback: Record<string, string> = {
    letsencrypt: "Let's Encrypt",
    zerossl: 'ZeroSSL',
    google: 'Google Trust Services',
    sslcom: 'SSL.com',
    litessl: 'LiteSSL',
    custom: '自定义 ACME 目录'
  }
  return fallback[caId] || caId
}

export function challengeLabel(ch: string): string {
  const map: Record<string, string> = {
    http01: 'HTTP-01（80 端口）',
    tlsalpn01: 'TLS-ALPN-01（443 端口）',
    dns01: 'DNS-01（解析记录）'
  }
  return map[ch] || '不限'
}

export function fmtDateTime(iso?: string): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso.slice(0, 16).replace('T', ' ')
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}`
}

export function renewBadge(row: Pick<CertRow, 'source' | 'staging' | 'auto_renew' | 'renew'>): { label: string; tone: 'ok' | 'warn' | 'danger'; tip?: string } | null {
  if (row.source !== 'acme') return null
  if (row.staging) return { label: 'staging', tone: 'warn', tip: '测试环境签发，不受浏览器信任；建议切回正式环境重签' }
  const err = row.renew?.last_error
  if (err) return { label: '续期异常', tone: 'danger', tip: `最近一次自动续期失败：${err}` }
  return { label: '自动续期', tone: 'ok', tip: '到期前自动续期，续期后自动同步站点与 CDN' }
}

export function domainCoveredBy(host: string, sans: string[]): boolean {
  const h = host.trim().toLowerCase()
  if (!h) return false
  return sans.some((san) => {
    const s = san.trim().toLowerCase()
    if (!s) return false
    if (s === h) return true
    if (s.startsWith('*.') && !h.startsWith('*.')) {
      const suffix = s.slice(1)
      const rest = h.endsWith(suffix) ? h.slice(0, -suffix.length) : ''
      return rest !== '' && !rest.includes('.')
    }
    return false
  })
}

export function issuePhase(sec: number, dns: boolean): string {
  if (sec < 10) return '正在提交 ACME 订单…'
  if (dns) return sec < 60 ? '已下发 DNS 验证记录，等待记录生效…' : '等待 DNS 记录生效并完成验证（可能需要数分钟）…'
  if (sec < 45) return '等待域名/IP 验证…'
  if (sec < 120) return '验证通过，等待 CA 签发证书…'
  return '仍在等待 CA 签发（最长 3 分钟），请勿关闭…'
}

export function emptyProfileDraft(ca = 'custom'): AcmeProfileDraft {
  return {
    name: '',
    ca,
    ca_dir: '',
    email: safeGetItem('wm_acme_email'),
    eab_kid: '',
    eab_hmac: '',
    google_relay_token: '',
    clear_eab_hmac: false,
    clear_relay_token: false,
    has_eab_hmac: false,
    has_relay_token: false,
    default_challenge: '',
    default_dns_account_id: '',
    staging: false,
    is_default: false
  }
}
