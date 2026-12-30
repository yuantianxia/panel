import { isValidIp, validateIpOrCidr } from '../../Firewall/firewall-utils'

export interface BlockEntry {
  id: number
  address: string
  family: 'ipv4' | 'ipv6' | string
  backend: string
  remark: string
  source?: string
  start_at?: string | null
  expires_at?: string | null
  created_at: string
  updated_at?: string
}

export interface NginxL7Status {
  supported: boolean
  active: boolean
  path?: string
  entries: number
  error?: string
}

export interface BlocklistResponse {
  items: BlockEntry[]
  client_ip?: string
  server_time?: string
  active_count?: number
  pending_count?: number
  expiring_count?: number
  nginx_l7?: NginxL7Status
}

export interface BlockParseResult {
  valid: string[]
  errors: string[]
}

export interface BlockPrefixOption {
  prefix: number
  label: string
  target: string
  disabled?: boolean
}

export interface BlockCandidate {
  ip: string
  family: string
  requests: number
  bytes: number
  not_found: number
  status_4xx: number
  status_5xx: number
  scanner_ua: number
  empty_ua: number
  unique_paths: number
  top_paths: string[]
  sites: string[]
  first_at?: string | null
  last_at?: string | null
  location?: string
  isp?: string
  total_hits: number
  total_bytes: number
  from_traffic?: boolean
  risk: 'high' | 'medium' | 'low' | 'normal' | string
  score: number
  reasons: string[]
  blocked: boolean
  block_id: number
  blocked_by: string
  block_pending?: boolean
  protected?: boolean
  prefixes: BlockPrefixOption[]
}

export interface BlockAutoBanConfig {
  enabled: boolean
  window_minutes: number
  max_requests: number
  max_not_found: number
  max_scanner_ua: number
  duration_minutes: number
  ipv4_prefix: number
  ipv6_prefix: number
}

export interface BlockAutoBanStatus {
  last_run_at?: string
  last_banned?: number
  total_banned?: number
  last_error?: string
  running?: boolean
}

export interface BlockCandidatesResponse {
  items: BlockCandidate[]
  total_matched?: number
  sites?: { name: string; web_server?: string }[]
  window_minutes?: number
  scanned_lines?: number
  analyzed_at?: string
  config?: BlockAutoBanConfig
}

export function clientBlockError(token: string, clientIp?: string): string {
  const formatErr = validateIpOrCidr(token)
  if (formatErr) return formatErr
  const [ipPart, prefixPart] = token.split('/')
  if (prefixPart !== undefined && Number(prefixPart) === 0) {
    return `${token}：/0 全网段会阻断所有访问，已拦截`
  }
  if (ipPart === '0.0.0.0' || ipPart === '::' || ipPart === '0:0:0:0:0:0:0:0') {
    return `${token}：不能封禁未指定地址`
  }
  if (ipPart.startsWith('127.') || ipPart.toLowerCase() === '::1') {
    return `${token}：不能封禁本机环回地址`
  }
  if (!ipPart.includes(':') && Number(ipPart.split('.')[0]) >= 224) {
    return `${token}：不能封禁组播地址段`
  }
  if (clientIp) {
    if (ipPart === clientIp) return `${token}：正是当前登录来源 IP，封禁会导致你自己断连`
    if (ipPart.includes(':') && clientIp.includes(':') && ipPart.toLowerCase() === clientIp.toLowerCase()) {
      return `${token}：正是当前登录来源 IPv6，封禁会导致你自己断连`
    }
  }
  if (!isValidIp(ipPart)) return `${token}：不是合法的 IPv4 / IPv6 地址`
  return ''
}

export function parseBlocklistInput(raw: string, clientIp?: string): BlockParseResult {
  const tokens = raw.split(/[\s,，;；]+/).map((s) => s.trim()).filter(Boolean)
  const valid: string[] = []
  const errors: string[] = []
  const seen = new Set<string>()
  for (const token of tokens) {
    if (seen.has(token)) continue
    seen.add(token)
    const err = clientBlockError(token, clientIp)
    if (err) errors.push(err)
    else valid.push(token)
  }
  if (tokens.length > 100) errors.unshift(`单次最多封禁 100 个地址/网段，当前输入了 ${tokens.length} 个`)
  return { valid, errors }
}

function ipv6ToBigInt(ip: string): bigint | null {
  if (ip.includes('.') || ip.includes('%')) return null
  const halves = ip.split('::')
  if (halves.length > 2) return null
  const left = halves[0] ? halves[0].split(':') : []
  const right = halves.length === 2 && halves[1] ? halves[1].split(':') : []
  if (left.some((g) => !/^[0-9a-fA-F]{1,4}$/.test(g)) || right.some((g) => !/^[0-9a-fA-F]{1,4}$/.test(g))) return null
  const groups: string[] = []
  if (halves.length === 2) {
    const missing = 8 - left.length - right.length
    if (missing < 1) return null
    groups.push(...left, ...Array<string>(missing).fill('0'), ...right)
  } else {
    if (left.length !== 8) return null
    groups.push(...left)
  }
  let v = 0n
  for (const g of groups) v = (v << 16n) | BigInt(parseInt(g, 16))
  return v
}

function formatIPv6BigInt(v: bigint): string {
  const groups: number[] = []
  for (let i = 7; i >= 0; i--) {
    groups.push(Number((v >> BigInt(i * 16)) & 0xffffn))
  }
  let bestStart = -1
  let bestLen = 0
  for (let i = 0; i < 8; ) {
    if (groups[i] !== 0) { i++; continue }
    let j = i
    while (j < 8 && groups[j] === 0) j++
    if (j - i > bestLen && j - i >= 2) {
      bestStart = i
      bestLen = j - i
    }
    i = j
  }
  const hex = groups.map((g) => g.toString(16))
  if (bestStart >= 0) {
    return `${hex.slice(0, bestStart).join(':')}::${hex.slice(bestStart + bestLen).join(':')}`
  }
  return hex.join(':')
}

// formatScopedIp 按地址族粒度换算单个裸 IP：/32（IPv4）、/128（IPv6）输出裸 IP，其余输出规范 CIDR。
export function formatScopedIp(rawIp: string, prefix: number): string {
  const ip = rawIp.trim()
  if (!ip || ip.includes('/') || prefix <= 0 || !isValidIp(ip)) return ip
  if (ip.includes(':')) {
    if (prefix >= 128) return ip
    const v = ipv6ToBigInt(ip)
    if (v === null) return ip
    const hostBits = BigInt(128 - prefix)
    const mask = ((1n << BigInt(prefix)) - 1n) << hostBits
    return `${formatIPv6BigInt(v & mask)}/${prefix}`
  }
  if (prefix >= 32) return ip
  const octets = ip.split('.').map(Number)
  const mask = (0xffffffff << (32 - prefix)) >>> 0
  const net = ((octets[0] << 24) | (octets[1] << 16) | (octets[2] << 8) | octets[3]) >>> 0
  const masked = net & mask
  const out = [(masked >>> 24) & 255, (masked >>> 16) & 255, (masked >>> 8) & 255, masked & 255].join('.')
  return `${out}/${prefix}`
}

export function applyScopeToInput(raw: string, v4Prefix: number, v6Prefix: number): string {
  return raw
    .split(/(\s+|,|，|;|；)/)
    .map((part) => {
      const t = part.trim()
      if (!t || part !== t || /[,，;；]/.test(part)) return part
      if (t.includes(':')) return formatScopedIp(t, v6Prefix)
      return formatScopedIp(t, v4Prefix)
    })
    .join('')
}

export function blockSourceLabel(source?: string): string {
  switch (source) {
    case 'schedule': return '定时计划'
    case 'log_auto': return '日志自动'
    default: return '手动'
  }
}

export function formatDurationCompact(ms: number): string {
  if (ms <= 0) return '即将处理'
  const totalSec = Math.floor(ms / 1000)
  const d = Math.floor(totalSec / 86400)
  const h = Math.floor((totalSec % 86400) / 3600)
  const m = Math.floor((totalSec % 3600) / 60)
  const s = totalSec % 60
  if (d > 0) return `${d}天${h}小时`
  if (h > 0) return `${h}小时${m}分`
  if (m > 0) return `${m}分${s}秒`
  return `${s}秒`
}

export function blockBackendLabel(backend: string): string {
  switch (backend) {
    case 'ufw': return 'ufw'
    case 'firewalld': return 'firewalld'
    case 'nftables': return 'nftables'
    case 'iptables': return 'iptables'
    default: return backend || '-'
  }
}
