import { describe, expect, it } from 'vitest'
import { getProtectedReason, parseImportRulesJson, portSpecContains } from '../../src/pages/Firewall/firewall-utils'
import { buildFindingsCsv, humanizeAiError, parseScanReport } from '../../src/pages/Security/security-utils'

describe('firewall-utils', () => {
  it('matches single ports, lists, ranges, and ALL', () => {
    expect(portSpecContains('22', 22)).toBe(true)
    expect(portSpecContains('80,443,8000-8080', 8040)).toBe(true)
    expect(portSpecContains('80,443', 22)).toBe(false)
    expect(portSpecContains('ALL', 8888)).toBe(true)
  })

  it('flags protected SSH and panel ports on inbound TCP rules only', () => {
    expect(getProtectedReason({ protocol: 'tcp', ports: '20-25', direction: 'in' }, 8888, [22])).toBe('SSH 22')
    expect(getProtectedReason({ protocol: 'tcp', ports: '22,8888', direction: 'in' }, 8888, [22])).toBe('面板 8888 / SSH 22')
    expect(getProtectedReason({ protocol: 'udp', ports: '22', direction: 'in' }, 8888, [22])).toBe('')
    expect(getProtectedReason({ protocol: 'tcp', ports: '22', direction: 'out' }, 8888, [22])).toBe('')
  })

  it('parses and validates JSON rule imports', () => {
    const res = parseImportRulesJson(JSON.stringify([
      { protocol: 'TCP', ports: '80, 443', source: '', action: 'accept', direction: 'in', remark: 'web' },
      { protocol: 'icmp', ports: '0', action: 'accept' },
      { protocol: 'udp', ports: 'bad-port', action: 'drop' }
    ]))
    expect(res.valid).toHaveLength(1)
    expect(res.valid[0]).toEqual({ protocol: 'tcp', ports: '80,443', source: '', action: 'accept', direction: 'in', remark: 'web' })
    expect(res.errors).toHaveLength(2)
  })
})

describe('security-utils', () => {
  it('humanizes AI 403 quota error and strips mojibake', () => {
    const msg = humanizeAiError('AI 服务错误（HTTP 403）：{"error":{"message":"该令牌点数不足\uFFFD"}}')
    expect(msg).toContain('余额或点数不足')
    expect(msg).not.toContain('\uFFFD')
  })

  it('parses deterministic summary with legacy long CVE list and AI warning', () => {
    const legacy = [
      '本轮共盘点 616 个组件，检出高危 31 / 中危 21 / 低危 1。',
      '',
      '高危组件（优先升级）：',
      '- linux-image-6.1.0 6.1.119-1 (CVE-2024-0001, CVE-2024-0002, CVE-2024-0003, CVE-2024-0004, CVE-2024-0005)',
      '- openssl 3.0.11 (CVE-2024-9999 等 8 个 CVE)',
      '',
      '（注：AI 分析未完成：AI 服务错误（HTTP 403）：{"error":{"message":"该令牌点数不足"}}）'
    ].join('\n')

    const parsed = parseScanReport(legacy)
    expect(parsed).not.toBeNull()
    expect(parsed!.isAiReport).toBe(false)
    expect(parsed!.overview).toContain('616 个组件')
    expect(parsed!.aiWarning).toContain('余额或点数不足')
    expect(parsed!.highRiskItems).toHaveLength(2)
    expect(parsed!.highRiskItems[0].cves).toEqual(['CVE-2024-0001', 'CVE-2024-0002', 'CVE-2024-0003'])
    expect(parsed!.highRiskItems[0].totalCves).toBe(5)
    expect(parsed!.highRiskItems[1].totalCves).toBe(8)
  })

  it('exports findings as UTF-8 BOM CSV with escaped commas and quotes', () => {
    const csv = buildFindingsCsv([{
      id: 1,
      component: 'openssl',
      version: '3.0.11',
      kind: 'system_pkg',
      severity: 'high',
      cvss: 8.8,
      cve_ids: 'CVE-2024-0001, CVE-2024-0002',
      title: 'Buffer "overflow", remote',
      source: 'osv',
      ignored: false
    }])
    expect(csv.startsWith('\uFEFF')).toBe(true)
    expect(csv).toContain('"CVE-2024-0001, CVE-2024-0002"')
    expect(csv).toContain('"Buffer ""overflow"", remote"')
  })
})
