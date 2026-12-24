import type { FirewallRule } from './useFirewallModel'

export interface PortPreset {
  label: string
  ports: string
  protocol: 'tcp' | 'udp'
  remark: string
}

export const PORT_PRESETS: PortPreset[] = [
  { label: 'SSH 22', ports: '22', protocol: 'tcp', remark: 'SSH 远程登录' },
  { label: 'HTTP 80', ports: '80', protocol: 'tcp', remark: 'HTTP 网站' },
  { label: 'HTTPS 443', ports: '443', protocol: 'tcp', remark: 'HTTPS 网站' },
  { label: 'Web 80,443', ports: '80,443', protocol: 'tcp', remark: 'Web 常规端口' },
  { label: 'MySQL 3306', ports: '3306', protocol: 'tcp', remark: 'MySQL 数据库' },
  { label: 'PostgreSQL 5432', ports: '5432', protocol: 'tcp', remark: 'PostgreSQL 数据库' },
  { label: 'Redis 6379', ports: '6379', protocol: 'tcp', remark: 'Redis 缓存' },
  { label: 'DNS 53/UDP', ports: '53', protocol: 'udp', remark: 'DNS 解析' }
]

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
  if (proto !== 'tcp' && proto !== 'all') return ''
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

const PORT_TOKEN_RE = /^\d+(?:-\d+)?(?:,\d+(?:-\d+)?)*$/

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
    const protocol = String(obj.protocol ?? 'tcp').trim().toLowerCase() || 'tcp'
    const ports = String(obj.ports ?? '').replace(/\s+/g, '')
    const source = String(obj.source ?? '').trim()
    const actionRaw = String(obj.action ?? 'accept').trim().toLowerCase()
    const action = actionRaw === 'deny' || actionRaw === 'drop' || actionRaw === 'reject' ? 'deny' : 'accept'
    const dirRaw = String(obj.direction ?? 'in').trim().toLowerCase()
    const direction = dirRaw === 'out' ? 'out' : 'in'
    const remark = String(obj.remark ?? '').trim()
    if (protocol !== 'tcp' && protocol !== 'udp') {
      errors.push(`第 ${idx + 1} 条协议非法（${protocol}，仅支持 tcp/udp）`)
      return
    }
    if (!ports || !PORT_TOKEN_RE.test(ports)) {
      errors.push(`第 ${idx + 1} 条端口格式非法（${ports || '空'}）`)
      return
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
