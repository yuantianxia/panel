import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const { apiMock, feedbackMock } = vi.hoisted(() => ({
  apiMock: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  feedbackMock: {
    toast: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), info: vi.fn() },
    confirmBox: vi.fn(),
    promptBox: vi.fn()
  }
}))
vi.mock('../../src/api', () => ({ default: apiMock }))
vi.mock('../../src/feedback', () => feedbackMock)

import { useDnsModel } from '../../src/pages/Dns/useDnsModel'

const flush = () => act(async () => { await vi.advanceTimersByTimeAsync(0) })

const providers = [
  { id: 'huaweicloud', name: '华为云解析 DNS', supported: true, fields: [], types: ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'NS', 'SRV', 'CAA'] },
  { id: 'route53', name: 'AWS Route 53', supported: true, fields: [], types: ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'NS', 'SRV', 'CAA', 'PTR', 'HTTPS', 'SVCB'] }
]
const accounts = [
  { id: 1, name: '华为云', provider: 'huaweicloud' },
  { id: 2, name: 'AWS', provider: 'route53' }
]

const defaultGet = (url: string) => {
  if (url === '/dns/providers') return providers
  if (url === '/dns/accounts') return accounts
  if (url === '/dns/logs') return []
  if (url.includes('/zones')) return [{ id: 'example.com', name: 'example.com' }]
  return []
}

beforeEach(() => {
  vi.useFakeTimers()
  apiMock.get.mockReset().mockImplementation(defaultGet)
  apiMock.post.mockReset().mockResolvedValue({})
  apiMock.put.mockReset().mockResolvedValue({})
  apiMock.delete.mockReset().mockResolvedValue({})
  Object.values(feedbackMock.toast).forEach((fn) => fn.mockReset())
  feedbackMock.confirmBox.mockReset().mockResolvedValue({})
})

afterEach(() => {
  vi.useRealTimers()
})

const setup = async (accountId = '1') => {
  const { result } = renderHook(() => useDnsModel())
  await flush()
  act(() => { result.current.setRecAccountId(accountId) })
  await act(async () => { await result.current.loadZones(accountId) })
  act(() => { result.current.setRecZone('example.com') })
  return result
}

describe('记录类型随服务商能力动态过滤', () => {
  it('华为云不出现 PTR，Route 53 含 HTTPS/SVCB', async () => {
    const result = await setup('1')
    const hw = result.current.options.types.map((option) => option.value)
    expect(hw).toContain('SRV')
    expect(hw).not.toContain('PTR')
    expect(hw).not.toContain('HTTPS')

    act(() => { result.current.setRecAccountId('2') })
    await act(async () => { await result.current.loadZones('2') })
    const aws = result.current.options.types.map((option) => option.value)
    expect(aws).toContain('PTR')
    expect(aws).toContain('HTTPS')
    expect(aws).toContain('SVCB')
  })

  it('无 types 字段的服务商回退基础类型', async () => {
    apiMock.get.mockImplementation((url: string) => {
      if (url === '/dns/providers') return [{ id: 'legacy', name: '旧服务商', supported: true, fields: [] }]
      if (url === '/dns/accounts') return [{ id: 9, name: '旧账户', provider: 'legacy' }]
      return []
    })
    const { result } = renderHook(() => useDnsModel())
    await flush()
    act(() => { result.current.setRecAccountId('9') })
    expect(result.current.options.types.map((option) => option.value)).toEqual(['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'NS'])
  })
})

describe('编辑回填：规范值拆分 MX/SRV 附加字段', () => {
  it('MX "10 mail.mx.example.com" 拆出优先级与域名', async () => {
    const result = await setup()
    act(() => { result.current.openEditRecord({ id: 'r1', name: 'mail.example.com', type: 'MX', value: '10 mx1.example.com', ttl: 600 }) })
    expect(result.current.recForm.sub).toBe('mail')
    expect(result.current.recForm.priority).toBe(10)
    expect(result.current.recForm.value).toBe('mx1.example.com')
  })

  it('SRV "10 60 5060 sip.example.com" 拆出三元组与目标', async () => {
    const result = await setup()
    act(() => { result.current.openEditRecord({ id: 'r2', name: '_sip._tcp.example.com', type: 'SRV', value: '10 60 5060 sip.example.com', ttl: 600 }) })
    expect(result.current.recForm.sub).toBe('_sip._tcp')
    expect(result.current.recForm.priority).toBe(10)
    expect(result.current.recForm.weight).toBe(60)
    expect(result.current.recForm.port).toBe(5060)
    expect(result.current.recForm.value).toBe('sip.example.com')
  })

  it('根域名 MX 无前缀时优先级回退 10', async () => {
    const result = await setup()
    act(() => { result.current.openEditRecord({ id: 'r3', name: 'example.com', type: 'MX', value: 'mx.example.com', ttl: 600 }) })
    expect(result.current.recForm.sub).toBe('@')
    expect(result.current.recForm.priority).toBe(10)
    expect(result.current.recForm.value).toBe('mx.example.com')
  })
})

describe('保存与批量导入', () => {
  it('保存记录携带 zone/sub/type/value/ttl 与附加字段', async () => {
    const result = await setup()
    act(() => { result.current.openAddRecord() })
    act(() => { result.current.updateRecord('type', 'SRV') })
    act(() => { result.current.updateRecord('sub', '_sip._tcp') })
    act(() => { result.current.updateRecord('value', 'sip.example.com') })
    act(() => { result.current.updateRecord('priority', 10) })
    act(() => { result.current.updateRecord('weight', 60) })
    act(() => { result.current.updateRecord('port', 5060) })
    await act(async () => { await result.current.saveRecord() })
    expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts/1/records',
      { zone: 'example.com', sub: '_sip._tcp', type: 'SRV', value: 'sip.example.com', ttl: 600, priority: 10, weight: 60, port: 5060 },
      { timeout: 60000 })
  })

  it('批量导入按打开时捕获的上下文发送 zone/text 并回填结果', async () => {
    const result = await setup()
    const importResult = { total: 2, success: 1, failed: 1, items: [{ line: 1, status: 'success', domain: 'www.example.com' }, { line: 2, status: 'failed', message: 'boom' }] }
    apiMock.post.mockResolvedValueOnce(importResult)
    act(() => { result.current.openImport() })
    act(() => { result.current.setImpText('www A 1.2.3.4\nboom line') })
    await act(async () => { await result.current.runImport() })
    expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts/1/records/import', { zone: 'example.com', text: 'www A 1.2.3.4\nboom line' }, { timeout: 120000 })
    expect(result.current.impResult).toEqual(importResult)
  })

  it('空文本不给导入', async () => {
    const result = await setup()
    act(() => { result.current.openImport() })
    await act(async () => { await result.current.runImport() })
    expect(apiMock.post).not.toHaveBeenCalled()
    expect(feedbackMock.toast.warning).toHaveBeenCalled()
  })
})
