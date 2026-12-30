import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const apiMock = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() }))
const feedbackMock = vi.hoisted(() => ({
  toast: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), info: vi.fn() },
  confirmBox: vi.fn(),
  promptBox: vi.fn()
}))
vi.mock('../../src/api', () => ({ default: apiMock }))
vi.mock('../../src/feedback', () => ({ toast: feedbackMock.toast, confirmBox: feedbackMock.confirmBox, promptBox: feedbackMock.promptBox }))

import { useBlocklistModel } from '../../src/pages/SecurityHub/blocklist/useBlocklistModel'

beforeEach(() => {
  apiMock.get.mockReset()
  apiMock.post.mockReset()
  apiMock.put.mockReset()
  apiMock.delete.mockReset()
  feedbackMock.toast.success.mockReset()
  feedbackMock.toast.warning.mockReset()
  feedbackMock.confirmBox.mockReset()
  apiMock.get.mockImplementation((url: string) => {
    if (url === '/firewall/blocklist') {
      return Promise.resolve({
        items: [{ id: 7, address: '198.51.100.0/24', family: 'ipv4', backend: 'nftables', remark: '原有', source: 'manual', created_at: '2026-12-29T00:00:00Z' }],
        client_ip: '198.51.100.20'
      })
    }
    if (url === '/firewall/blocklist/autoban') {
      return Promise.resolve({
        config: { enabled: false, window_minutes: 10, max_requests: 600, max_not_found: 60, max_scanner_ua: 5, duration_minutes: 1440, ipv4_prefix: 32, ipv6_prefix: 128 },
        status: { total_banned: 0 }
      })
    }
    if (url.startsWith('/firewall/blocklist/candidates')) {
      return Promise.resolve({
        items: [{
          ip: '203.0.113.45', family: 'ipv4', requests: 900, bytes: 12345, not_found: 80, status_4xx: 80, status_5xx: 0,
          scanner_ua: 2, empty_ua: 0, unique_paths: 30, top_paths: ['/.env'], sites: ['a.example.com'],
          total_hits: 1000, total_bytes: 50000, risk: 'high', score: 80, reasons: ['请求频率高'],
          blocked: false, block_id: 0, blocked_by: '', protected: false,
          prefixes: [
            { prefix: 32, label: '单个 IP (/32)', target: '203.0.113.45' },
            { prefix: 28, label: '/28 网段', target: '203.0.113.32/28' },
            { prefix: 24, label: '/24 网段', target: '203.0.113.0/24' }
          ]
        }],
        total_matched: 1,
        sites: [{ name: 'a.example.com' }],
        scanned_lines: 500,
        analyzed_at: '2026-12-29T00:00:00Z',
        config: { enabled: false, window_minutes: 10, max_requests: 600, max_not_found: 60, max_scanner_ua: 5, duration_minutes: 1440, ipv4_prefix: 32, ipv6_prefix: 128 }
      })
    }
    return Promise.reject(new Error('unexpected url: ' + url))
  })
  apiMock.post.mockResolvedValue({ created: 1, failed: 0, message: 'ok' })
  apiMock.put.mockResolvedValue({ updated: true, message: '已更新' })
})

describe('blocklist schedule & analysis model', () => {
  it('submits scoped IPv4 /28 with scheduled start and duration while omitting defaults otherwise', async () => {
    const r = renderHook(() => useBlocklistModel())
    await act(async () => { await r.result.current.load() })

    act(() => {
      r.result.current.openBlock()
      r.result.current.setInputText('203.0.113.45')
      r.result.current.setV4Scope('28')
      r.result.current.setStartMode('later')
      r.result.current.setStartAtLocal('2099-01-01T12:00')
      r.result.current.setDurationChoice('60')
      r.result.current.setRemark('定时网段')
    })
    expect(r.result.current.preview.valid).toEqual(['203.0.113.32/28'])
    await act(async () => { await r.result.current.submitBlock() })

    const body = apiMock.post.mock.calls[0][1] as Record<string, unknown>
    expect(body.addresses).toEqual(['203.0.113.32/28'])
    expect(body.remark).toBe('定时网段')
    expect(body.duration_minutes).toBe(60)
    expect(typeof body.start_at).toBe('string')
    expect(new Date(body.start_at as string).getFullYear()).toBe(2099)
  })

  it('edits schedule of an existing entry via PUT without touching blocklist routes of cron', async () => {
    const r = renderHook(() => useBlocklistModel())
    await act(async () => { await r.result.current.load() })
    const row = r.result.current.items[0]
    act(() => {
      r.result.current.openScheduleEdit(row)
      r.result.current.setEditDurationChoice('30')
      r.result.current.setEditRemark('临时封 30 分钟')
    })
    await act(async () => { await r.result.current.submitScheduleEdit() })
    expect(apiMock.put).toHaveBeenCalledWith('/firewall/blocklist/7', expect.objectContaining({
      start_at: '',
      expires_at: '',
      duration_minutes: 30,
      remark: '临时封 30 分钟'
    }))
  })

  it('lazy-loads analysis endpoints only when switching sub view, and bans candidate by chosen prefix', async () => {
    const r = renderHook(() => useBlocklistModel())
    await act(async () => { await r.result.current.load() })
    expect(apiMock.get.mock.calls.some((c) => String(c[0]).includes('/candidates'))).toBe(false)
    expect(apiMock.get.mock.calls.some((c) => String(c[0]).includes('/autoban'))).toBe(false)

    await act(async () => { r.result.current.changeSubView('analysis') })
    await vi.waitFor(() => expect(r.result.current.candidates).toHaveLength(1))

    act(() => {
      r.result.current.setCandPrefix('203.0.113.45', 28)
      r.result.current.setCandDuration('1440')
    })
    await act(async () => { await r.result.current.banCandidate(r.result.current.candidates[0]) })
    expect(apiMock.post).toHaveBeenCalledWith('/firewall/blocklist', expect.objectContaining({
      addresses: ['203.0.113.32/28'],
      duration_minutes: 1440
    }), { timeout: 120000 })
  })

  it('saves auto-ban policy and runs manual policy scan', async () => {
    apiMock.post.mockResolvedValue({ created: 2, failed: 0, message: '新增封禁 2 个' })
    const r = renderHook(() => useBlocklistModel())
    await act(async () => { r.result.current.changeSubView('analysis') })
    await vi.waitFor(() => expect(r.result.current.autoBanCfg).not.toBeNull())

    act(() => { r.result.current.updateAutoBan('enabled', true) })
    await act(async () => { await r.result.current.saveAutoBan() })
    expect(apiMock.put).toHaveBeenCalledWith('/firewall/blocklist/autoban', expect.objectContaining({ enabled: true }))

    await act(async () => { await r.result.current.runAutoBanNow() })
    expect(apiMock.post).toHaveBeenCalledWith('/firewall/blocklist/autoban/run', expect.objectContaining({ enabled: true }), { timeout: 300000 })
  })
})
