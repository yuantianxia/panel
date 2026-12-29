import type { FirewallRule } from './useFirewallModel'

export type RuleProtocol = 'tcp' | 'udp' | 'tcp+udp'

export interface PortPreset {
  label: string
  ports: string
  protocol: RuleProtocol
  remark: string
}

export const PORT_PRESETS: PortPreset[] = [
  { label: 'Web 80,443', ports: '80,443', protocol: 'tcp', remark: 'Web 常规端口' },
  { label: '443 TCP+UDP', ports: '443', protocol: 'tcp+udp', remark: 'HTTPS / QUIC（TCP+UDP）' },
  { label: 'SSH 22', ports: '22', protocol: 'tcp', remark: 'SSH 远程登录' },
  { label: 'DNS 53 TCP+UDP', ports: '53', protocol: 'tcp+udp', remark: 'DNS 解析（TCP+UDP）' },
  { label: 'MySQL 3306', ports: '3306', protocol: 'tcp', remark: 'MySQL 数据库' },
  { label: 'PostgreSQL 5432', ports: '5432', protocol: 'tcp', remark: 'PostgreSQL 数据库' },
  { label: 'Redis 6379', ports: '6379', protocol: 'tcp', remark: 'Redis 缓存' },
  { label: 'WireGuard 51820/UDP', ports: '51820', protocol: 'udp', remark: 'WireGuard VPN' }
]

export function normalizeProtocolInput(raw: string): RuleProtocol | '' {
  const p = raw.trim().toLowerCase()
  if (p === 'tcp' || p === 'udp' || p === 'tcp+udp') return p
  if (p === 'both') return 'tcp+udp'
  return ''
}

export function protocolLabel(protocol: string): string {
  const p = (protocol || '').toLowerCase()
  if (p === 'tcp+udp') return 'TCP + UDP'
  return p.toUpperCase() || 'ALL'
}

export function ipFamilyOf(source: string): 'ipv4' | 'ipv6' | '' {
  const s = (source || '').trim()
  if (!s) return ''
  return s.includes(':') ? 'ipv6' : 'ipv4'
}

function isValidIPv4(ip: string): boolean {
  const parts = ip.split('.')
  if (parts.length !== 4) return false
  return parts.every((p) => /^\d{1,3}$/.test(p) && (p === '0' || !p.startsWith('0')) && Number(p) <= 255)
}

function ipv6GroupUnits(part: string): number {
  if (!part) return 0
  const groups = part.split(':')
  let units = 0
  for (let i = 0; i < groups.length; i++) {
    const g = groups[i]
    if (g.includes('.')) {
      if (i !== groups.length - 1 || !isValidIPv4(g)) return -1
      units += 2
    } else {
      if (!/^[0-9a-fA-F]{1,4}$/.test(g)) return -1
      units += 1
    }
  }
  return units
}

export function isValidIPv6(ip: string): boolean {
  if (!ip || ip.includes('%') || ip.includes(':::')) return false
  const doubleColons = ip.match(/::/g)?.length || 0
  if (doubleColons > 1) return false
  if (ip.startsWith(':') && !ip.startsWith('::')) return false
  if (ip.endsWith(':') && !ip.endsWith('::')) return false
  if (doubleColons === 1) {
    const idx = ip.indexOf('::')
    const head = ipv6GroupUnits(ip.slice(0, idx))
    const tail = ipv6GroupUnits(ip.slice(idx + 2))
    return head >= 0 && tail >= 0 && head + tail < 8
  }
  return ipv6GroupUnits(ip) === 8
}

export function isValidIp(ip: string): boolean {
  return isValidIPv4(ip) || isValidIPv6(ip)
}

export function validateIpOrCidr(raw: string): string {
  const value = raw.trim()
  if (!value) return '请输入 IP 地址或网段'
  if (value.includes('%')) return '不支持带网卡后缀（%）的 IPv6 地址'
  const slashCount = (value.match(/\//g) || []).length
  if (slashCount > 1) return 'CIDR 只能包含一个斜杠 /'
  if (slashCount === 1) {
    const [ip, prefix] = value.split('/')
    if (!isValidIp(ip)) return `IP 地址无效：${ip || '空'}`
    if (!/^\d+$/.test(prefix)) return 'CIDR 掩码必须是整数'
    const n = Number(prefix)
    const max = ip.includes(':') ? 128 : 32
    if (n < 0 || n > max) return `${ip.includes(':') ? 'IPv6' : 'IPv4'} 掩码范围应为 0-${max}`
    return ''
  }
  if (!isValidIp(value)) return `IP 地址无效：${value}（支持 IPv4 与 IPv6）`
  return ''
}

const PORT_TOKEN_RE = /^\d+(?:-\d+)?(?:,\d+(?:-\d+)?)*$/

export function validatePortSpec(raw: string): string {
  const spec = raw.replace(/\s+/g, '').replace(/，/g, ',')
  if (!spec) return '请输入端口'
  if (!PORT_TOKEN_RE.test(spec)) return '端口格式不正确，支持逗号分隔与范围，如 80,443,8000-8080'
  for (const token of spec.split(',')) {
    const parts = token.split('-').map(Number)
    const [lo, hi = lo] = parts
    if (lo < 1 || hi > 65535 || lo > hi) return `端口或范围超出限制（1-65535）：${token}`
  }
  return ''
}

export function portSpecContains(spec: string, targetPort: number): boolean {
  if (!targetPort || targetPort <= 0) return false
  const cleaned = (spec || '').trim().toLowerCase()
  if (!cleaned) return false
  if (cleaned === 'all' || cleaned === '*') return true
  const parts = cleaned.split(/[,，]/).map((s) => s.trim()).filter(Boolean)
  for (const part of parts) {
    const range = part.split(/[-/]/).map((s) => s.trim())
    if (range.length === 1) {
      const n = Number(range[0])
      if (Number.isInteger(n) && n === targetPort) return true
    } else if (range.length === 2) {
      const a = Number(range[0])
      const b = Number(range[1])
      if (Number.isInteger(a) && Number.isInteger(b) && targetPort >= Math.min(a, b) && targetPort <= Math.max(a, b)) {
        return true
      }
    }
  }
  return false
}

export function getProtectedReason(
  rule: Pick<FirewallRule, 'protocol' | 'ports' | 'direction'>,
  panelPort?: number,
  sshPorts?: number[]
): string {
  if (rule.direction === 'out') return ''
  const proto = (rule.protocol || '').toLowerCase()
  if (proto !== 'tcp' && proto !== 'tcp+udp' && proto !== 'all') return ''
  const hits: string[] = []
  if (panelPort && portSpecContains(rule.ports, panelPort)) hits.push(`面板 ${panelPort}`)
  for (const p of sshPorts || []) {
    if (portSpecContains(rule.ports, p)) {
      hits.push(`SSH ${p}`)
      break
    }
  }
  return hits.join(' / ')
}

export interface ImportRuleDraft {
  protocol: string
  ports: string
  source: string
  action: string
  direction: string
  remark: string
}

export interface ImportParseResult {
  valid: ImportRuleDraft[]
  errors: string[]
}

export function parseImportRulesJson(raw: string): ImportParseResult {
  const text = raw.trim()
  if (!text) return { valid: [], errors: [] }
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch {
    return { valid: [], errors: ['JSON 格式不正确，请检查括号与引号'] }
  }
  if (!Array.isArray(parsed)) {
    return { valid: [], errors: ['根节点必须为 JSON 数组（[...]）'] }
  }
  if (parsed.length === 0) {
    return { valid: [], errors: ['规则数组不能为空'] }
  }
  const valid: ImportRuleDraft[] = []
  const errors: string[] = []
  parsed.forEach((item, idx) => {
    if (!item || typeof item !== 'object') {
      errors.push(`第 ${idx + 1} 项不是合法对象`)
      return
    }
    const obj = item as Record<string, unknown>
    const protocol = normalizeProtocolInput(String(obj.protocol ?? 'tcp'))
    const ports = String(obj.ports ?? '').replace(/\s+/g, '').replace(/，/g, ',')
    const source = String(obj.source ?? '').trim()
    const actionRaw = String(obj.action ?? 'accept').trim().toLowerCase()
    const action = actionRaw === 'deny' || actionRaw === 'drop' || actionRaw === 'reject' ? 'deny' : 'accept'
    const dirRaw = String(obj.direction ?? 'in').trim().toLowerCase()
    const direction = dirRaw === 'out' ? 'out' : 'in'
    const remark = String(obj.remark ?? '').trim()
    if (!protocol) {
      errors.push(`第 ${idx + 1} 条协议非法（仅支持 tcp、udp、tcp+udp）`)
      return
    }
    const portErr = validatePortSpec(ports)
    if (portErr) {
      errors.push(`第 ${idx + 1} 条${portErr}`)
      return
    }
    if (source) {
      const srcErr = validateIpOrCidr(source)
      if (srcErr) {
        errors.push(`第 ${idx + 1} 条来源非法：${srcErr}`)
        return
      }
    }
    valid.push({ protocol, ports, source, action, direction, remark })
  })
  return { valid, errors }
}

export function formatSyncAge(unixSec?: number): string {
  if (!unixSec) return ''
  const diff = Math.max(0, Math.floor(Date.now() / 1000) - unixSec)
  if (diff < 5) return '刚刚同步'
  if (diff < 60) return `${diff} 秒前同步`
  const mins = Math.floor(diff / 60)
  if (mins < 60) return `${mins} 分钟前同步`
  return `${Math.floor(mins / 60)} 小时前同步`
}

export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch { /* fallback */ }
  try {
    const el = document.createElement('textarea')
    el.value = text
    el.style.position = 'fixed'
    el.style.opacity = '0'
    document.body.appendChild(el)
    el.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(el)
    return ok
  } catch {
    return false
  }
}
