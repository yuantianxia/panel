import { isValidIp, validateIpOrCidr } from '../../Firewall/firewall-utils'

export interface BlockEntry {
  id: number
  address: string
  family: 'ipv4' | 'ipv6' | string
  backend: string
  remark: string
  created_at: string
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
  nginx_l7?: NginxL7Status
}

export interface BlockParseResult {
  valid: string[]
  errors: string[]
}

function clientBlockError(token: string, clientIp?: string): string {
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

export function blockBackendLabel(backend: string): string {
  switch (backend) {
    case 'ufw': return 'ufw'
    case 'firewalld': return 'firewalld'
    case 'nftables': return 'nftables'
    case 'iptables': return 'iptables'
    default: return backend || '-'
  }
}
