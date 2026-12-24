import { act, renderHook, waitFor } from '@testing-library/react'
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

import { REC_TYPES, useDnsModel, type DNSRecord } from '../../src/pages/Dns/useDnsModel'
import { validateRecordForm } from '../../src/pages/Dns/dns-utils'

const providers = [
  { id: 'huaweicloud', name: '华为云解析 DNS', supported: true, fields: [{ key: 'access_key', label: 'AccessKey', required: true }, { key: 'secret_key', label: 'SecretKey', secret: true, required: true }], types: ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'NS', 'SRV', 'CAA'] },
  { id: 'route53', name: 'AWS Route 53', supported: true, fields: [{ key: 'access_key', label: 'AK', required: true }, { key: 'secret_key', label: 'SK', secret: true, required: true }], types: ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'NS', 'SRV', 'CAA', 'PTR', 'HTTPS', 'SVCB'] },
  { id: 'aliyun', name: '阿里云解析 DNS', supported: true, fields: [{ key: 'access_key', label: 'AK', required: true }, { key: 'secret_key', label: 'SK', secret: true, required: true }], types: ['A', 'CNAME', 'TXT', 'REDIRECT_URL'] }
]

const baseAccounts = [
  { id: 1, name: '华为云主账号', provider: 'huaweicloud' },
  { id: 2, name: 'AWS 账户', provider: 'route53' }
]

const zoneFixtures: Record<string, Array<{ id: string; name: string }>> = {
  '1': [{ id: 'z1', name: 'example.com' }, { id: 'z2', name: 'foo.cn' }],
  '2': [{ id: 'z3', name: 'aws-site.net' }],
  '3': [{ id: 'z4', name: 'new-domain.com' }]
}

const recordFixtures: Record<string, DNSRecord[]> = {
  '1:example.com': [
    { id: 'r1', name: 'www.example.com', type: 'A', value: '1.2.3.4', ttl: 600 },
    { id: 'r2', name: 'example.com', type: 'MX', value: '10 mail.example.com', ttl: 300 }
  ],
  '1:foo.cn': [{ id: 'r3', name: 'a.foo.cn', type: 'A', value: '5.6.7.8', ttl: 120 }],
  '2:aws-site.net': [{ id: 'r4', name: 'www.aws-site.net', type: 'A', value: '9.9.9.9', ttl: 60 }],
  '3:new-domain.com': [{ id: 'r5', name: 'www.new-domain.com', type: 'A', value: '8.8.8.8', ttl: 600 }]
}

let currentAccounts = structuredClone(baseAccounts)
let customGet: ((url: string, config?: { params?: Record<string, unknown> }) => unknown | undefined) | null = null

const clone = <T,>(value: T): T => structuredClone(value)

function defaultGet(url: string, config?: { params?: Record<string, unknown> }): unknown {
  if (customGet) {
    const custom = customGet(url, config)
    if (custom !== undefined) return custom
  }
  if (url === '/dns/providers') return clone(providers)
  if (url === '/dns/accounts') return clone(currentAccounts)
  if (url === '/cdn/status') return { server_ip: '203.0.113.10' }
  if (url === '/dns/logs/stats') return { total: 3, success: 2, failed: 1, skipped: 0 }
  if (url === '/dns/logs/page') {
    const params = config?.params || {}
    const items = [{ id: 11, domain: 'www.example.com', record_type: 'A', value: '1.2.3.4', action: 'create', status: 'success', created_at: '2026-12-01T10:00:00Z' }]
    return { items, total: 3, limit: params.limit ?? 50, offset: params.offset ?? 0 }
  }
  const zonesMatch = url.match(/^\/dns\/accounts\/(\d+)\/zones$/)
  if (zonesMatch) return clone(zoneFixtures[zonesMatch[1]] || [])
  const recordsMatch = url.match(/^\/dns\/accounts\/(\d+)\/records$/)
  if (recordsMatch) {
    const key = `${recordsMatch[1]}:${String(config?.params?.zone || '')}`
    return clone(recordFixtures[key] || [])
  }
  return []
}

const getCalls = (urlPart: string) => apiMock.get.mock.calls.filter((call) => String(call[0]).includes(urlPart))
const recordGetCalls = (accountId: string, zone: string) =>
  apiMock.get.mock.calls.filter((call) => call[0] === `/dns/accounts/${accountId}/records` && call[1]?.params?.zone === zone)

beforeEach(() => {
  currentAccounts = clone(baseAccounts)
  customGet = null
  apiMock.get.mockReset().mockImplementation(async (url: string, config?: { params?: Record<string, unknown> }) => defaultGet(url, config))
  apiMock.post.mockReset().mockImplementation(async (url: string, body?: { zone?: string; sub?: string; type?: string; value?: string; ttl?: number }) => {
    if (url.endsWith('/test') || url === '/dns/accounts/test') return { count: 2, zones: ['example.com', 'foo.cn'] }
    if (url.endsWith('/records/import')) return { total: 1, success: 1, failed: 0, skipped: 0, items: [{ line: 1, status: 'success', action: 'create' }] }
    if (url.endsWith('/records/batch')) return { total: 1, success: 1, failed: 0, items: [] }
    if (url.endsWith('/records')) {
      return { id: `gen-${Date.now()}`, name: `${body?.sub || 'www'}.${body?.zone}`, type: body?.type || 'A', value: body?.value || '', ttl: body?.ttl || 600 }
    }
    if (url === '/dns/accounts') return { id: 3 }
    return {}
  })
  apiMock.put.mockReset().mockImplementation(async (url: string, body?: Record<string, unknown>) => ({
    id: url.split('/').pop(), name: `${body?.sub}.${body?.zone}`, type: body?.type, value: body?.value, ttl: body?.ttl
  }))
  apiMock.delete.mockReset().mockImplementation(async (url: string) => {
    const match = String(url).match(/^\/dns\/accounts\/(\d+)$/)
    if (match) currentAccounts = currentAccounts.filter((a) => String(a.id) !== match[1])
    return {}
  })
  Object.values(feedbackMock.toast).forEach((fn) => fn.mockReset())
  feedbackMock.confirmBox.mockReset().mockResolvedValue('confirm')
})

afterEach(() => {
  vi.clearAllTimers()
})

async function setupReady() {
  const hook = renderHook(() => useDnsModel())
  await waitFor(() => expect(hook.result.current.records.length).toBe(2))
  expect(hook.result.current.activeAccountId).toBe('1')
  expect(hook.result.current.activeZone).toBe('example.com')
  return hook.result
}

function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => { resolve = res; reject = rej })
  return { promise, resolve, reject }
}

describe('首屏工作台加载与日志懒加载', () => {
  it('初始自动加载首个账户 zones、自动选首 zone 加载记录，且不请求任何日志接口', async () => {
    const result = await setupReady()
    expect(result.current.tab).toBe('records')
    expect(result.current.zones.map((z) => z.name)).toEqual(['example.com', 'foo.cn'])
    expect(result.current.records.map((r) => r.id)).toEqual(['r1', 'r2'])
    expect(getCalls('/dns/providers')).toHaveLength(1)
    expect(apiMock.get.mock.calls.filter((c) => c[0] === '/dns/accounts')).toHaveLength(1)
    expect(getCalls('/zones')).toHaveLength(1)
    expect(recordGetCalls('1', 'example.com')).toHaveLength(1)
    expect(apiMock.get.mock.calls.some((c) => String(c[0]).startsWith('/dns/logs'))).toBe(false)
  })

  it('账户无 zones 时展示空态而不崩溃；无账户时不请求 zones', async () => {
    customGet = (url) => {
      if (url === '/dns/accounts') return []
      if (url.includes('/zones')) throw new Error('should not fetch zones')
      return undefined
    }
    const { result } = renderHook(() => useDnsModel())
    await waitFor(() => expect(apiMock.get.mock.calls.some((c) => c[0] === '/dns/accounts')).toBe(true))
    expect(result.current.accounts).toEqual([])
    expect(result.current.activeAccountId).toBe('')
    expect(getCalls('/zones')).toHaveLength(0)
  })
})

describe('缓存命中、分页前数据一致性与 WEB-13 迟到响应防串台', () => {
  it('切换 zone 与切回已缓存 zone 命中缓存不重复请求，切回账户也复用 zones 缓存', async () => {
    const result = await setupReady()
    await act(async () => { await result.current.selectZone('foo.cn') })
    expect(result.current.records.map((r) => r.id)).toEqual(['r3'])
    await act(async () => { await result.current.selectZone('example.com') })
    expect(result.current.records.map((r) => r.id)).toEqual(['r1', 'r2'])
    expect(recordGetCalls('1', 'foo.cn')).toHaveLength(1)
    expect(recordGetCalls('1', 'example.com')).toHaveLength(1)

    await act(async () => { await result.current.selectAccount('2') })
    await waitFor(() => expect(result.current.records[0]?.id).toBe('r4'))
    await act(async () => { await result.current.selectAccount('1') })
    expect(result.current.activeZone).toBe('example.com')
    expect(getCalls('/dns/accounts/1/zones')).toHaveLength(1)
    expect(getCalls('/dns/accounts/2/zones')).toHaveLength(1)
  })

  it('手动刷新记录传 refresh=1 且刷新期间保留现有行；迟到响应不回填新上下文', async () => {
    const result = await setupReady()
    const refreshDeferred = deferred<DNSRecord[]>()
    customGet = (url, config) => {
      if (url === '/dns/accounts/1/records' && config?.params?.refresh === 1) return refreshDeferred.promise
      return undefined
    }
    let refreshPromise!: Promise<unknown>
    act(() => { refreshPromise = result.current.refreshRecords() })
    await waitFor(() => expect(recordGetCalls('1', 'example.com').some((c) => c[1]?.params?.refresh === 1)).toBe(true))
    // 加载期间保留原有记录不清空
    expect(result.current.records.map((r) => r.id)).toEqual(['r1', 'r2'])

    // 切到 foo.cn 再切回 example.com，迟到的刷新结果若代次落后不得覆盖
    await act(async () => { await result.current.selectZone('foo.cn') })
    await act(async () => { await result.current.selectZone('example.com') })
    await act(async () => {
      refreshDeferred.resolve([{ id: 'stale', name: 'stale.example.com', type: 'A', value: '0.0.0.0', ttl: 60 }])
      await refreshPromise
    })
    expect(result.current.activeZone).toBe('example.com')
    expect(result.current.records.map((r) => r.id)).toEqual(['r1', 'r2'])
  })

  it('迟到的旧账户 zones 响应不会覆盖新选中账户的 zones', async () => {
    const result = await setupReady()
    const slowZones = deferred<Array<{ id: string; name: string }>>()
    customGet = (url) => url === '/dns/accounts/2/zones' ? slowZones.promise : undefined

    let pending: Promise<unknown>
    act(() => { pending = result.current.selectAccount('2') })
    await waitFor(() => expect(getCalls('/dns/accounts/2/zones')).toHaveLength(1))
    // 在账户 2 zones 尚未返回时切回账户 1（命中缓存立即渲染）
    await act(async () => { await result.current.selectAccount('1') })
    expect(result.current.activeAccountId).toBe('1')
    await act(async () => {
      slowZones.resolve([{ id: 'evil', name: 'late.example.net' }])
      await pending
    })
    expect(result.current.activeAccountId).toBe('1')
    expect(result.current.zones.map((z) => z.name)).toEqual(['example.com', 'foo.cn'])
  })

  it('测试连接返回的 zones 直接写入缓存，选中该账户时省去二次 zones 请求', async () => {
    const result = await setupReady()
    const freshZones = [{ id: 'z1', name: 'example.com' }, { id: 'z9', name: 'extra.org' }]
    apiMock.post.mockResolvedValueOnce({ count: 2, zones: freshZones.map((z) => z.name) })
    await act(async () => { await result.current.testAccount(currentAccounts[0]) })
    expect(result.current.zones.map((z) => z.name)).toEqual(['example.com', 'extra.org'])
    await act(async () => { await result.current.selectAccount('1') })
    expect(getCalls('/dns/accounts/1/zones')).toHaveLength(1)
  })
})

describe('账户编辑、预保存测试与保存后直达解析', () => {
  it('编辑账户全空凭据只提交 name，非空凭据 trim 后合并提交', async () => {
    const result = await setupReady()
    act(() => result.current.openEditAccount(currentAccounts[0]))
    act(() => result.current.updateAccount('name', '华为云改名'))
    await act(async () => { await result.current.saveAccount() })
    expect(apiMock.put).toHaveBeenLastCalledWith('/dns/accounts/1', { name: '华为云改名' })

    act(() => result.current.openEditAccount(currentAccounts[0]))
    act(() => result.current.updateAccountField('secret_key', '  new-secret  '))
    act(() => result.current.updateAccountField('access_key', '   '))
    await act(async () => { await result.current.saveAccount() })
    expect(apiMock.put).toHaveBeenLastCalledWith('/dns/accounts/1', { name: '华为云主账号', fields: { secret_key: 'new-secret' } })
  })

  it('抽屉预保存测试在编辑态带 id（可留空凭据），非空字段放入 fields，并展示成功/失败横幅', async () => {
    const result = await setupReady()
    act(() => result.current.openEditAccount(currentAccounts[0]))
    await act(async () => { await result.current.testAccountDraft() })
    expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts/test', { provider: 'huaweicloud', id: 1 }, { timeout: 60000 })
    expect(result.current.accTestResult?.status).toBe('success')
    expect(result.current.accTestResult?.count).toBe(2)

    act(() => result.current.updateAccountField('secret_key', ' rotated '))
    await act(async () => { await result.current.testAccountDraft() })
    expect(apiMock.post).toHaveBeenLastCalledWith('/dns/accounts/test', { provider: 'huaweicloud', id: 1, fields: { secret_key: 'rotated' } }, { timeout: 60000 })

    apiMock.post.mockRejectedValueOnce(new Error('Signature mismatch'))
    await act(async () => { await result.current.testAccountDraft() })
    expect(result.current.accTestResult).toMatchObject({ status: 'error', message: 'Signature mismatch' })
  })

  it('保存新账户后关闭抽屉、刷新列表、切回记录工作台并自动选中新账户首 zone', async () => {
    const result = await setupReady()
    act(() => result.current.openAddAccount())
    act(() => result.current.selectProviderInDrawer('huaweicloud'))
    expect(result.current.accForm.name).toBe('华为云解析 DNS')
    act(() => result.current.updateAccountField('access_key', 'ak'))
    act(() => result.current.updateAccountField('secret_key', 'sk'))

    currentAccounts = [...baseAccounts, { id: 3, name: '华为云解析 DNS', provider: 'huaweicloud' }]
    await act(async () => { await result.current.saveAccount() })

    expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts', { name: '华为云解析 DNS', provider: 'huaweicloud', fields: { access_key: 'ak', secret_key: 'sk' } })
    expect(result.current.accDlg).toBe(false)
    expect(result.current.tab).toBe('records')
    expect(result.current.activeAccountId).toBe('3')
    await waitFor(() => expect(result.current.activeZone).toBe('new-domain.com'))
    await waitFor(() => expect(result.current.records[0]?.id).toBe('r5'))
  })

  it('删除当前选中账户清理其缓存并平滑切到剩余第一个账户', async () => {
    const result = await setupReady()
    await act(async () => { await result.current.delAccount(currentAccounts[0]) })
    expect(apiMock.delete).toHaveBeenCalledWith('/dns/accounts/1')
    await waitFor(() => expect(result.current.activeAccountId).toBe('2'))
    await waitFor(() => expect(result.current.activeZone).toBe('aws-site.net'))
  })
})

describe('记录类型随服务商能力过滤与表单回填/预校验', () => {
  it('华为云不出现 PTR，Route53 含 HTTPS/SVCB；无 types 回退基础类型', async () => {
    const result = await setupReady()
    expect(result.current.curTypes).toContain('SRV')
    expect(result.current.curTypes).not.toContain('PTR')
    expect(result.current.curTypes).not.toContain('HTTPS')

    await act(async () => { await result.current.selectAccount('2') })
    expect(result.current.curTypes).toContain('PTR')
    expect(result.current.curTypes).toContain('HTTPS')
    expect(result.current.curTypes).toContain('SVCB')

    customGet = (url) => {
      if (url === '/dns/providers') return [{ id: 'legacy', name: '旧服务商', supported: true, fields: [] }]
      if (url === '/dns/accounts') return [{ id: 9, name: '旧账户', provider: 'legacy' }]
      return undefined
    }
    const legacy = renderHook(() => useDnsModel())
    await waitFor(() => expect(legacy.result.current.activeAccountId).toBe('9'))
    expect(legacy.result.current.curTypes).toEqual(REC_TYPES)
  })

  it('编辑回填 MX/SRV 拆分附加字段、CAA 保持规范原串，切换类型设合理默认', async () => {
    const result = await setupReady()
    act(() => result.current.openEditRecord({ id: 'm1', name: 'mail.example.com', type: 'MX', value: '10 mx1.example.com', ttl: 600 }))
    expect(result.current.recForm).toMatchObject({ sub: 'mail', priority: 10, value: 'mx1.example.com' })

    act(() => result.current.openEditRecord({ id: 'm2', name: 'example.com', type: 'MX', value: 'mx.example.com', ttl: 600 }))
    expect(result.current.recForm).toMatchObject({ sub: '@', priority: 10, value: 'mx.example.com' })

    act(() => result.current.openEditRecord({ id: 's1', name: '_sip._tcp.example.com', type: 'SRV', value: '10 60 5060 sip.example.com', ttl: 600 }))
    expect(result.current.recForm).toMatchObject({ sub: '_sip._tcp', priority: 10, weight: 60, port: 5060, value: 'sip.example.com' })

    act(() => result.current.openEditRecord({ id: 'c1', name: 'example.com', type: 'CAA', value: '0 issue "letsencrypt.org"', ttl: 600 }))
    expect(result.current.recForm.value).toBe('0 issue "letsencrypt.org"')

    act(() => result.current.openAddRecord())
    act(() => result.current.updateRecord('type', 'SRV'))
    expect(result.current.recForm.priority).toBe(10)
    expect(result.current.recForm.weight).toBe(5)
    expect(result.current.recForm.port).toBeGreaterThan(0)
    expect(result.current.recDialogTypes).toContain('SRV')
  })

  it('格式预校验拦截不合法 A/AAAA/CNAME/URL/SRV，A 记录可按需填入服务器公网 IP', async () => {
    const result = await setupReady()
    act(() => result.current.openAddRecord())
    act(() => { result.current.updateRecord('sub', 'bad'); result.current.updateRecord('value', '999.1.1.1') })
    await act(async () => { await result.current.saveRecord() })
    expect(apiMock.post.mock.calls.some((c) => String(c[0]).endsWith('/records'))).toBe(false)
    expect(feedbackMock.toast.warning).toHaveBeenCalled()

    expect(validateRecordForm({ sub: '@', type: 'AAAA', value: '12345', ttl: 600, priority: 0, weight: 0, port: 0 })).toBeTruthy()
    expect(validateRecordForm({ sub: '@', type: 'AAAA', value: '2001:db8::1', ttl: 600, priority: 0, weight: 0, port: 0 })).toBeNull()
    expect(validateRecordForm({ sub: '@', type: 'CNAME', value: 'not a domain', ttl: 600, priority: 0, weight: 0, port: 0 })).toBeTruthy()
    expect(validateRecordForm({ sub: '@', type: 'REDIRECT_URL', value: 'example.com', ttl: 600, priority: 0, weight: 0, port: 0 })).toBeTruthy()
    expect(validateRecordForm({ sub: '@', type: 'REDIRECT_URL', value: 'https://example.com', ttl: 600, priority: 0, weight: 0, port: 0 })).toBeNull()

    await act(async () => { await result.current.fillServerIp() })
    expect(apiMock.get).toHaveBeenCalledWith('/cdn/status', { silent: true })
    expect(result.current.recForm.value).toBe('203.0.113.10')
  })
})

describe('记录增删改本地更新与上下文快照', () => {
  it('新增记录用返回对象本地追加且不重拉 records、不请求日志；编辑本地替换；删除本地移除并编码 rid', async () => {
    const result = await setupReady()
    const initialRecordGets = recordGetCalls('1', 'example.com').length

    act(() => result.current.openAddRecord())
    act(() => { result.current.updateRecord('sub', 'api'); result.current.updateRecord('value', '7.7.7.7') })
    apiMock.post.mockResolvedValueOnce({ id: 'r-new', name: 'api.example.com', type: 'A', value: '7.7.7.7', ttl: 600 })
    await act(async () => { await result.current.saveRecord() })

    expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts/1/records', {
      zone: 'example.com', sub: 'api', type: 'A', value: '7.7.7.7', ttl: 600, priority: 0, weight: 0, port: 0
    }, { timeout: 60000 })
    expect(result.current.records.map((r) => r.id)).toContain('r-new')
    expect(recordGetCalls('1', 'example.com')).toHaveLength(initialRecordGets)
    expect(apiMock.get.mock.calls.some((c) => String(c[0]).startsWith('/dns/logs'))).toBe(false)

    act(() => result.current.openEditRecord({ id: 'r1', name: 'www.example.com', type: 'A', value: '1.2.3.4', ttl: 600 }))
    act(() => result.current.updateRecord('value', '1.2.3.99'))
    apiMock.put.mockResolvedValueOnce({ id: 'r1', name: 'www.example.com', type: 'A', value: '1.2.3.99', ttl: 600 })
    await act(async () => { await result.current.saveRecord() })
    expect(result.current.records.find((r) => r.id === 'r1')?.value).toBe('1.2.3.99')
    expect(recordGetCalls('1', 'example.com')).toHaveLength(initialRecordGets)

    await act(async () => { await result.current.delRecord({ id: 'rec/id+1', name: 'del.example.com', type: 'A', value: '1.1.1.1', ttl: 600 }) })
    expect(apiMock.delete).toHaveBeenCalledWith('/dns/accounts/1/records/rec%2Fid%2B1', { params: { zone: 'example.com' }, timeout: 60000 })
    expect(result.current.records.some((r) => r.id === 'rec/id+1')).toBe(false)
    expect(recordGetCalls('1', 'example.com')).toHaveLength(initialRecordGets)
  })

  it('弹框与确认期间切换账户/zone，写请求仍发到打开时的目标快照', async () => {
    const result = await setupReady()
    // 1. 添加记录弹框打开后切换账户到 2
    act(() => result.current.openAddRecord())
    act(() => { result.current.updateRecord('sub', 'api'); result.current.updateRecord('value', '7.7.7.7') })
    await act(async () => { await result.current.selectAccount('2') })
    await waitFor(() => expect(result.current.activeZone).toBe('aws-site.net'))
    await act(async () => { await result.current.saveRecord() })
    expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts/1/records', expect.objectContaining({ zone: 'example.com' }), expect.any(Object))

    // 2. 删除确认期间切换 zone 到 foo.cn
    await act(async () => { await result.current.selectAccount('1') })
    const confirmDeferred = deferred<string>()
    feedbackMock.confirmBox.mockReturnValueOnce(confirmDeferred.promise)
    const targetRow = result.current.records[0]
    let deletePromise!: Promise<void>
    act(() => { deletePromise = result.current.delRecord(targetRow) })
    await act(async () => { await result.current.selectZone('foo.cn') })
    await act(async () => { confirmDeferred.resolve('confirm'); await deletePromise })
    expect(apiMock.delete).toHaveBeenCalledWith(`/dns/accounts/1/records/${encodeURIComponent(targetRow.id)}`, { params: { zone: 'example.com' }, timeout: 60000 })
    expect(result.current.activeZone).toBe('foo.cn')
    expect(result.current.records.map((r) => r.id)).toEqual(['r3'])
  })
})

describe('批量删除与批量改 TTL（本地更新 + 部分失败）', () => {
  it('批量删除按返回成功项本地移除，失败项保留并 toast.warning 汇总', async () => {
    const result = await setupReady()
    act(() => { result.current.toggleSelect('r1'); result.current.toggleSelect('r2') })
    expect(result.current.selectedIds).toEqual(['r1', 'r2'])
    apiMock.post.mockResolvedValueOnce({
      total: 2, success: 1, failed: 1,
      items: [{ id: 'r1', status: 'success' }, { id: 'r2', status: 'failed', message: '云厂商限流' }]
    })
    await act(async () => { await result.current.batchDelete() })
    expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts/1/records/batch', {
      zone: 'example.com', action: 'delete', items: [{ id: 'r1' }, { id: 'r2' }]
    }, expect.objectContaining({ timeout: expect.any(Number) }))
    expect(result.current.records.map((r) => r.id)).toEqual(['r2'])
    expect(result.current.selectedIds).toEqual(['r2'])
    expect(feedbackMock.toast.warning).toHaveBeenCalledWith(expect.stringContaining('失败 1'))
  })

  it('批量改 TTL 传相对 sub 与记录信息并本地更新成功项 TTL', async () => {
    const result = await setupReady()
    act(() => result.current.toggleSelect('r1'))
    act(() => result.current.openBatchTtl())
    expect(result.current.batchTtlDlg).toBe(true)
    apiMock.post.mockResolvedValueOnce({ total: 1, success: 1, failed: 0, items: [{ id: 'r1', status: 'success' }] })
    await act(async () => { await result.current.applyBatchTtl(1800) })
    expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts/1/records/batch', {
      zone: 'example.com', action: 'set_ttl', ttl: 1800,
      items: [{ id: 'r1', sub: 'www', type: 'A', value: '1.2.3.4' }]
    }, expect.objectContaining({ timeout: expect.any(Number) }))
    expect(result.current.records.find((r) => r.id === 'r1')?.ttl).toBe(1800)
    expect(result.current.batchTtlDlg).toBe(false)
    expect(recordGetCalls('1', 'example.com')).toHaveLength(1)
  })

  it('批量删除在 confirmBox 期间切换 zone 仍按快照目标提交', async () => {
    const result = await setupReady()
    act(() => result.current.toggleSelect('r1'))
    const confirmDeferred = deferred<string>()
    feedbackMock.confirmBox.mockReturnValueOnce(confirmDeferred.promise)
    let pending!: Promise<void>
    act(() => { pending = result.current.batchDelete() })
    await act(async () => { await result.current.selectZone('foo.cn') })
    apiMock.post.mockResolvedValueOnce({ total: 1, success: 1, failed: 0, items: [{ id: 'r1', status: 'success' }] })
    await act(async () => { confirmDeferred.resolve('confirm'); await pending })
    expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts/1/records/batch', {
      zone: 'example.com', action: 'delete', items: [{ id: 'r1' }]
    }, expect.any(Object))
    expect(result.current.records.map((r) => r.id)).toEqual(['r3'])
  })
})

describe('批量导入：预检 → upsert 执行 → 失败原行重试与快照上下文', () => {
  const importText = 'www A 1.2.3.4\nbad line\nmail A 2.2.2.2'

  it('dry_run 预检后 upsert 执行参数正确，失败重试只取失败行原文，且目标 zone 锁定为打开时快照', async () => {
    const result = await setupReady()
    act(() => result.current.openImport())
    act(() => result.current.setImpText(importText))

    const preview = { total: 3, valid: 2, success: 0, failed: 1, skipped: 0, items: [{ line: 1, status: 'valid' }, { line: 2, status: 'failed', message: 'bad' }, { line: 3, status: 'valid' }] }
    const executed = {
      total: 3, success: 1, failed: 2, skipped: 0,
      items: [
        { line: 1, status: 'success', action: 'create' },
        { line: 2, status: 'failed', message: 'boom' },
        { line: 3, status: 'failed', message: 'dup' }
      ]
    }
    const retried = { total: 2, success: 2, failed: 0, skipped: 0, items: [{ line: 2, status: 'success', action: 'update' }, { line: 3, status: 'success', action: 'create' }] }
    apiMock.post.mockResolvedValueOnce(preview).mockResolvedValueOnce(executed).mockResolvedValueOnce(retried)

    await act(async () => { await result.current.precheckImport() })
    expect(apiMock.post).toHaveBeenNthCalledWith(1, '/dns/accounts/1/records/import', { zone: 'example.com', text: importText, mode: 'upsert', dry_run: true }, { timeout: 30000 })
    expect(result.current.impPreview?.valid).toBe(2)

    // 弹窗期间后台切到另一个 zone
    await act(async () => { await result.current.selectZone('foo.cn') })
    await act(async () => { await result.current.runImport() })
    expect(apiMock.post).toHaveBeenNthCalledWith(2, '/dns/accounts/1/records/import', { zone: 'example.com', text: importText, mode: 'upsert' }, { timeout: 300000 })
    expect(result.current.impResult?.failed).toBe(2)

    await act(async () => { await result.current.retryFailedImport() })
    expect(apiMock.post).toHaveBeenNthCalledWith(3, '/dns/accounts/1/records/import', { zone: 'example.com', text: 'bad line\nmail A 2.2.2.2', mode: 'upsert' }, { timeout: 300000 })
    expect(result.current.impResult?.failed).toBe(0)
  })

  it('未预检直接 runImport 会自动先 dry_run 再执行；全格式错误则不执行；空文本直接拦截', async () => {
    const result = await setupReady()
    act(() => result.current.openImport())
    await act(async () => { await result.current.runImport() })
    expect(apiMock.post).not.toHaveBeenCalledWith(expect.stringContaining('/import'), expect.anything(), expect.anything())
    expect(feedbackMock.toast.warning).toHaveBeenCalled()

    act(() => result.current.setImpText(importText))
    const preview = { total: 3, valid: 2, success: 0, failed: 1, skipped: 0, items: [] }
    const executed = { total: 3, success: 2, failed: 1, skipped: 0, items: [] }
    apiMock.post.mockReset()
    apiMock.post.mockResolvedValueOnce(preview).mockResolvedValueOnce(executed)
    await act(async () => { await result.current.runImport() })
    expect(apiMock.post).toHaveBeenCalledTimes(2)
    expect(apiMock.post.mock.calls[0][1]).toMatchObject({ dry_run: true, mode: 'upsert' })
    expect(apiMock.post.mock.calls[1][1]).not.toHaveProperty('dry_run')

    apiMock.post.mockReset()
    apiMock.post.mockResolvedValueOnce({ total: 1, valid: 0, success: 0, failed: 1, skipped: 0, items: [] })
    act(() => result.current.setImpText('only-bad-line'))
    await act(async () => { await result.current.runImport() })
    expect(apiMock.post).toHaveBeenCalledTimes(1) // 仅预检，不执行导入
    expect(result.current.impPreview?.failed).toBe(1)
  })
})

describe('操作日志懒加载、服务端筛选分页与清空', () => {
  it('切到日志 tab 才拉 stats/page，统计来自 stats 而非当前页长度，筛选与翻页参数正确', async () => {
    customGet = (url) => {
      if (url === '/dns/logs/stats') return { total: 120, success: 100, failed: 15, skipped: 5 }
      return undefined
    }
    const result = await setupReady()
    expect(getCalls('/dns/logs')).toHaveLength(0)

    act(() => result.current.setTab('logs'))
    await waitFor(() => expect(result.current.logStats.total).toBe(120))
    expect(getCalls('/dns/logs/page')).toHaveLength(1)
    expect(getCalls('/dns/logs/stats')).toHaveLength(1)
    expect(apiMock.get.mock.calls.find((c) => c[0] === '/dns/logs/page')?.[1]).toEqual({ params: { limit: 50, offset: 0 } })
    expect(result.current.logStats).toEqual({ total: 120, success: 100, failed: 15, skipped: 5 })
    expect(result.current.logTotal).toBe(3)

    act(() => result.current.changeLogPage(2))
    await waitFor(() => expect(apiMock.get.mock.calls.some((c) => c[0] === '/dns/logs/page' && c[1]?.params?.offset === 50)).toBe(true))

    act(() => result.current.setLogStatus('failed'))
    await waitFor(() => expect(apiMock.get.mock.calls.some((c) => c[0] === '/dns/logs/page' && c[1]?.params?.status === 'failed' && c[1]?.params?.offset === 0)).toBe(true))

    act(() => result.current.setLogAction('update'))
    await waitFor(() => expect(apiMock.get.mock.calls.some((c) => c[0] === '/dns/logs/page' && c[1]?.params?.action === 'update')).toBe(true))

    act(() => result.current.setLogKeyword('  timeout  '))
    await waitFor(() => expect(apiMock.get.mock.calls.some((c) => c[0] === '/dns/logs/page' && c[1]?.params?.keyword === 'timeout')).toBe(true), { timeout: 2000 })
  })

  it('清空日志走 confirmBox 后 DELETE 并重拉 stats 与当前页；日志打开时记录变更触发重拉', async () => {
    const result = await setupReady()
    act(() => result.current.setTab('logs'))
    await waitFor(() => expect(getCalls('/dns/logs/page')).toHaveLength(1))

    await act(async () => { await result.current.clearLogs() })
    expect(apiMock.delete).toHaveBeenCalledWith('/dns/logs')
    expect(getCalls('/dns/logs/page').length).toBeGreaterThanOrEqual(2)

    const before = getCalls('/dns/logs/page').length
    act(() => result.current.openAddRecord())
    act(() => { result.current.updateRecord('sub', 'log'); result.current.updateRecord('value', '6.6.6.6') })
    await act(async () => { await result.current.saveRecord() })
    await waitFor(() => expect(getCalls('/dns/logs/page').length).toBeGreaterThan(before))
  })
})
