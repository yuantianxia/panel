import type { VulnFinding } from './useSecurityModel'

export const kindMap: Record<string, string> = {
  system_pkg: '系统包',
  docker_image: 'Docker 镜像',
  runtime: '运行时',
  app: '应用',
  kernel: '内核',
  service: '服务',
  library: '库',
  panel: '面板'
}

export const kindLabel = (kind?: string) => (kind ? kindMap[kind] || kind : '-')

export const sevTone = (severity: string): 'ok' | 'warn' | 'danger' | 'info' | 'neutral' =>
  severity === 'high' ? 'danger' : severity === 'medium' ? 'warn' : 'neutral'

export const sevLabel = (severity: string) =>
  severity === 'high' ? '高危' : severity === 'medium' ? '中危' : '低危'

export function cveList(ids?: string, max = 50): string[] {
  return (ids || '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
    .slice(0, max)
}

export function cveCount(ids?: string): number {
  return (ids || '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean).length
}

export function openCve(cve: string) {
  window.open(`https://nvd.nist.gov/vuln/detail/${encodeURIComponent(cve)}`, '_blank', 'noopener')
}

export interface HighRiskSummaryItem {
  component: string
  version: string
  cves: string[]
  totalCves: number
}

export interface ParsedScanReport {
  isAiReport: boolean
  overview: string
  aiWarning: string
  highRiskItems: HighRiskSummaryItem[]
  extraNotes: string[]
  rawBody: string
}

export function humanizeAiError(raw: string): string {
  const cleaned = raw.replace(/\uFFFD/g, '').trim()
  const low = cleaned.toLowerCase()
  if (low.includes('点数不足') || low.includes('余额不足') || low.includes('insufficient_quota') || low.includes('http 402')) {
    return 'AI 服务余额或点数不足，本次已自动降级为 OSV 确定性匹配。请充值或更换 API Key 后重试。'
  }
  if (low.includes('http 401') || low.includes('invalid_api_key') || low.includes('unauthorized')) {
    return 'AI API Key 无效或未授权（HTTP 401），本次已降级为 OSV 确定性匹配，请在「扫描设置」核对密钥。'
  }
  if (low.includes('http 403') || low.includes('forbidden')) {
    return 'AI 接口鉴权被拒绝（HTTP 403，多为令牌额度/权限限制），本次已降级为 OSV 确定性匹配。'
  }
  if (low.includes('http 429') || low.includes('rate limit')) {
    return 'AI 接口触发限流（HTTP 429），本次已降级为 OSV 确定性匹配，建议稍后重试。'
  }
  if (low.includes('timeout') || low.includes('deadline exceeded')) {
    return 'AI 请求超时，本次已降级为 OSV 确定性匹配，可在「扫描设置」适当调大超时秒数。'
  }
  return cleaned.length > 140 ? `${cleaned.slice(0, 140)}…` : cleaned
}

const HIGH_RISK_LINE_RE = /^-\s+([^\s]+)\s+([^\s(]+)\s*(?:\(([^)]*)\))?/

export function parseScanReport(raw?: string): ParsedScanReport | null {
  if (!raw || !raw.trim()) return null
  const text = raw.replace(/\r\n/g, '\n').replace(/\uFFFD/g, '').trim()
  const isDeterministic = text.startsWith('本轮共盘点')

  if (!isDeterministic) {
    const firstLine = text.split('\n').find((l) => l.trim()) || ''
    return {
      isAiReport: true,
      overview: firstLine.length > 120 ? `${firstLine.slice(0, 120)}…` : firstLine,
      aiWarning: '',
      highRiskItems: [],
      extraNotes: [],
      rawBody: text
    }
  }

  let aiWarning = ''
  let mainText = text
  const noteMatch = text.match(/（注：AI 分析未完成：([\s\S]*)）\s*$/)
  if (noteMatch) {
    aiWarning = humanizeAiError(noteMatch[1])
    mainText = text.slice(0, noteMatch.index).trim()
  }

  const lines = mainText.split('\n').map((l) => l.trim()).filter(Boolean)
  const overview = lines[0] || ''
  const highRiskItems: HighRiskSummaryItem[] = []
  const extraNotes: string[] = []

  for (let i = 1; i < lines.length; i++) {
    const line = lines[i]
    if (line.startsWith('高危组件（优先升级）')) continue
    const m = line.match(HIGH_RISK_LINE_RE)
    if (m) {
      const cvePart = m[3] || ''
      const totalMatch = cvePart.match(/等\s*(\d+)\s*个\s*CVE/i)
      const extracted = cvePart.match(/CVE-\d{4}-\d{4,}/gi) || []
      const totalCves = totalMatch ? Number(totalMatch[1]) : extracted.length
      highRiskItems.push({
        component: m[1],
        version: m[2],
        cves: extracted.slice(0, 3),
        totalCves
      })
    } else {
      extraNotes.push(line)
    }
  }

  return {
    isAiReport: false,
    overview,
    aiWarning,
    highRiskItems,
    extraNotes,
    rawBody: mainText
  }
}

function escapeCsvCell(val: string | number | boolean | undefined): string {
  const s = String(val ?? '')
  if (s.includes('"') || s.includes(',') || s.includes('\n')) {
    return `"${s.replace(/"/g, '""')}"`
  }
  return s
}

export function buildFindingsCsv(rows: VulnFinding[]): string {
  const header = ['组件', '版本', '类型', '严重度', 'CVSS', 'CVE编号', '概述', '来源', '状态', '修复建议']
  const lines = [header.join(',')]
  for (const r of rows) {
    lines.push([
      escapeCsvCell(r.component),
      escapeCsvCell(r.version || ''),
      escapeCsvCell(kindLabel(r.kind)),
      escapeCsvCell(sevLabel(r.severity)),
      escapeCsvCell(r.cvss || ''),
      escapeCsvCell(r.cve_ids || ''),
      escapeCsvCell(r.title || ''),
      escapeCsvCell(r.source === 'osv' ? 'OSV' : 'AI'),
      escapeCsvCell(r.ignored ? '已忽略' : '待处理'),
      escapeCsvCell(r.fix || '')
    ].join(','))
  }
  return '\uFEFF' + lines.join('\n')
}

export function downloadTextFile(content: string, filename: string, mime: string) {
  const blob = new Blob([content], { type: mime })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = filename
  a.click()
  URL.revokeObjectURL(a.href)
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
