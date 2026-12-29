import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { apiMock, feedbackMock } = vi.hoisted(() => ({
  apiMock: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  feedbackMock: { toast: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), info: vi.fn() }, confirmBox: vi.fn(), promptBox: vi.fn() }
}))
vi.mock('../../src/api', () => ({ default: apiMock }))
vi.mock('../../src/feedback', () => ({ toast: feedbackMock.toast, confirmBox: feedbackMock.confirmBox, promptBox: feedbackMock.promptBox }))

import { useFirewallModel } from '../../src/pages/Firewall/useFirewallModel'
import { useBlocklistModel } from '../../src/pages/SecurityHub/blocklist/useBlocklistModel'

beforeEach(() => {
  apiMock.get.mockReset()
  apiMock.post.mockReset()
  apiMock.delete.mockReset()
  feedbackMock.toast.success.mockReset()
  feedbackMock.toast.warning.mockReset()
  feedbackMock.confirmBox.mockReset()
  apiMock.get.mockImplementation((url: string) => {
    if (url === '/firewall/status') return Promise.resolve({ tool: 'ufw', enabled: true, anti_scan: false })
    if (url === '/firewall/rules') return Promise.resolve([])
    if (url === '/firewall/blocklist') return Promise.resolve({ items: [], client_ip: '198.51.100.20' })
    return Promise.reject(new Error('unexpected url: ' + url))
  })
  apiMock.post.mockResolvedValue({ created: 2, failed: 0, message: '已封禁 2 个目标' })
})

describe('security models', () => {
  it('useFirewallModel submitAdd posts tcp+udp protocol and cleaned ports', async () => {
    const r = renderHook(() => useFirewallModel())
    await act(async () => { await r.result.current.load() })
    act(() => {
      r.result.current.updateForm('protocol', 'tcp+udp')
      r.result.current.updateForm('ports', '443, 8443')
      r.result.current.openAdd()
    })
    act(() => {
      r.result.current.updateForm('protocol', 'tcp+udp')
      r.result.current.updateForm('ports', '443， 8443')
    })
    await act(async () => { await r.result.current.submitAdd() })
    expect(apiMock.post).toHaveBeenCalledWith('/firewall/rule', expect.objectContaining({
      protocol: 'tcp+udp',
      ports: '443,8443'
    }))
    expect(feedbackMock.toast.success).toHaveBeenCalledWith('TCP 与 UDP 规则已同时下发并生效')
  })

  it('useFirewallModel submitAdd blocks invalid IPv6 source before calling API', async () => {
    apiMock.post.mockClear()
    const r = renderHook(() => useFirewallModel())
    await act(async () => { await r.result.current.load() })
    act(() => {
      r.result.current.openAdd()
      r.result.current.updateForm('ports', '443')
      r.result.current.updateForm('sourceMode', 'custom')
      r.result.current.updateForm('source', '2001:::bad')
    })
    await act(async () => { await r.result.current.submitAdd() })
    expect(apiMock.post).not.toHaveBeenCalledWith('/firewall/rule', expect.anything())
    expect(r.result.current.errors.source).toBeTruthy()
  })

  it('useBlocklistModel submits only valid IPv4+IPv6 targets and reloads', async () => {
    const r = renderHook(() => useBlocklistModel())
    await act(async () => { await r.result.current.load() })
    act(() => {
      r.result.current.openBlock()
      r.result.current.setInputText('203.0.113.50\n2001:db8::99')
      r.result.current.setRemark('扫描源')
    })
    expect(r.result.current.preview.valid).toEqual(['203.0.113.50', '2001:db8::99'])
    expect(r.result.current.preview.errors).toHaveLength(0)

    await act(async () => { await r.result.current.submitBlock() })
    expect(apiMock.post).toHaveBeenCalledWith('/firewall/blocklist', {
      addresses: ['203.0.113.50', '2001:db8::99'],
      remark: '扫描源'
    }, { timeout: 300000 })
  })

  it('useBlocklistModel refuses to submit self-IP or /0', async () => {
    const r = renderHook(() => useBlocklistModel())
    await act(async () => { await r.result.current.load() })
    act(() => {
      r.result.current.setInputText('198.51.100.20')
    })
    expect(r.result.current.preview.errors.length).toBeGreaterThan(0)
    await act(async () => { await r.result.current.submitBlock() })
    expect(apiMock.post).not.toHaveBeenCalledWith('/firewall/blocklist', expect.anything(), expect.anything())
  })

  it('useBlocklistModel warns when nginx L7 sync fails and reloads after sync', async () => {
    apiMock.get.mockImplementation((url: string) => {
      if (url === '/firewall/blocklist') {
        return Promise.resolve({ items: [], client_ip: '198.51.100.20', nginx_l7: { supported: true, active: true, entries: 2 } })
      }
      return Promise.reject(new Error('unexpected url: ' + url))
    })
    apiMock.post.mockResolvedValueOnce({ created: 1, failed: 0, l7_error: 'nginx -t failed', message: 'Nginx 异常' })
      .mockResolvedValueOnce({ applied: 3, migrated: 1, failed: 0, message: '已同步 3 条' })
    const r = renderHook(() => useBlocklistModel())
    await act(async () => { await r.result.current.load() })
    expect(r.result.current.nginxL7?.entries).toBe(2)
    act(() => { r.result.current.setInputText('203.0.113.50') })
    await act(async () => { await r.result.current.submitBlock() })
    expect(feedbackMock.toast.warning).toHaveBeenCalledWith('Nginx 异常')
    expect(feedbackMock.toast.success).not.toHaveBeenCalled()

    apiMock.get.mockClear()
    await act(async () => { await r.result.current.sync() })
    expect(feedbackMock.toast.success).toHaveBeenCalledWith('已同步 3 条')
    expect(apiMock.get).toHaveBeenCalledWith('/firewall/blocklist')
  })
})
