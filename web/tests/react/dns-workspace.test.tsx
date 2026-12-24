import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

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

import DnsPage from '../../src/pages/Dns/index'

const providers = [
  { id: 'aliyun', name: '阿里云解析 DNS', supported: true, fields: [{ key: 'access_key', label: 'AccessKey ID', required: true }, { key: 'secret_key', label: 'AccessKey Secret', required: true, secret: true }], types: ['A', 'AAAA', 'CNAME', 'TXT', 'MX'] },
  { id: 'huaweicloud', name: '华为云解析 DNS', supported: true, fields: [{ key: 'access_key', label: 'Access Key Id', required: true }, { key: 'secret_key', label: 'Secret Access Key', required: true, secret: true }], types: ['A', 'CNAME', 'TXT'] }
]

const accounts = [{ id: 1, name: '阿里云生产账号', provider: 'aliyun' }]

const records = [
  { id: 'rec-1', name: 'www.example.com', type: 'A', value: '1.2.3.4', ttl: 600 },
  { id: 'rec-2', name: 'example.com', type: 'MX', value: '10 mail.example.com', ttl: 3600 }
]

beforeEach(() => {
  apiMock.get.mockReset().mockImplementation(async (url: string, config?: { params?: Record<string, unknown> }) => {
    if (url === '/dns/providers') return providers
    if (url === '/dns/accounts') return accounts
    if (url.endsWith('/zones')) return [{ id: 'example.com', name: 'example.com' }]
    if (url.endsWith('/records')) return records
    if (url === '/dns/logs/stats') return { total: 25, success: 20, failed: 5, skipped: 0 }
    if (url === '/dns/logs/page') return { items: [{ id: 7, domain: 'www.example.com', record_type: 'A', value: '1.2.3.4', action: 'create', status: 'success', created_at: '2026-12-01T08:00:00Z' }], total: 25, limit: 50, offset: config?.params?.offset || 0 }
    return []
  })
  apiMock.post.mockReset().mockResolvedValue({ id: 'new-1', name: 'api.example.com', type: 'A', value: '5.5.5.5', ttl: 600 })
  apiMock.put.mockReset().mockResolvedValue({})
  apiMock.delete.mockReset().mockResolvedValue({})
  Object.values(feedbackMock.toast).forEach((fn) => fn.mockReset())
  feedbackMock.confirmBox.mockReset().mockResolvedValue('confirm')
})

describe('DNS 控制台 UI 集成', () => {
  it('默认落在记录工作台并渲染左栏账户/域名树与右侧记录，日志未请求；切日志 tab 后展示服务端统计', async () => {
    render(<DnsPage />)

    expect(screen.getByRole('heading', { name: '域名解析' })).toBeTruthy()
    expect(screen.getByRole('button', { name: '记录工作台' }).getAttribute('aria-pressed')).toBe('true')

    await waitFor(() => expect(screen.getByTitle('1.2.3.4')).toBeTruthy())
    expect(screen.getAllByText('example.com').length).toBeGreaterThan(0)
    expect(screen.getByText('10 分钟')).toBeTruthy()
    expect(apiMock.get.mock.calls.some((c) => String(c[0]).startsWith('/dns/logs'))).toBe(false)

    fireEvent.click(screen.getByRole('button', { name: '操作日志' }))
    await waitFor(() => expect(apiMock.get).toHaveBeenCalledWith('/dns/logs/stats'))
    await waitFor(() => expect(screen.getByText('共 25 条 · 每页 50 条 · 第 1 / 1 页')).toBeTruthy())
    expect(screen.getByText('20')).toBeTruthy()
    expect(screen.getByText('5')).toBeTruthy()
  })

  it('添加记录弹框实时预览完整域名，非法 IPv4 拦截不请求，合法后本地追加', async () => {
    render(<DnsPage />)
    await waitFor(() => expect(screen.getByTitle('1.2.3.4')).toBeTruthy())
    const initialRecordGets = apiMock.get.mock.calls.filter((c) => c[0] === '/dns/accounts/1/records').length

    fireEvent.click(screen.getByRole('button', { name: '添加记录' }))
    await waitFor(() => expect(screen.getByText('完整域名实时预览')).toBeTruthy())

    const subInput = screen.getByPlaceholderText('@ / www / api')
    const valueInput = screen.getByPlaceholderText('服务器 IPv4 地址，如 1.2.3.4')
    fireEvent.change(subInput, { target: { value: 'api' } })
    expect(screen.getByText('api.example.com')).toBeTruthy()

    fireEvent.change(valueInput, { target: { value: 'bad-ip' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    expect(feedbackMock.toast.warning).toHaveBeenCalled()
    expect(apiMock.post).not.toHaveBeenCalled()

    fireEvent.change(valueInput, { target: { value: '5.5.5.5' } })
    fireEvent.click(screen.getByRole('button', { name: '保存' }))
    await waitFor(() => expect(apiMock.post).toHaveBeenCalledWith('/dns/accounts/1/records', expect.objectContaining({ sub: 'api', value: '5.5.5.5' }), expect.any(Object)))
    await waitFor(() => expect(screen.getByTitle('5.5.5.5')).toBeTruthy())
    expect(apiMock.get.mock.calls.filter((c) => c[0] === '/dns/accounts/1/records')).toHaveLength(initialRecordGets)
  })

  it('批量导入弹框支持预检明细与执行后 4 指标展示', async () => {
    apiMock.post.mockImplementation(async (_url: string, body?: { dry_run?: boolean }) => {
      if (body?.dry_run) {
        return { total: 2, valid: 1, success: 0, failed: 1, skipped: 0, items: [{ line: 1, domain: 'a.example.com', type: 'A', value: '1.1.1.1', ttl: 600, status: 'valid' }, { line: 2, status: 'failed', message: '类型不支持' }] }
      }
      return { total: 2, success: 1, failed: 1, skipped: 0, items: [{ line: 1, status: 'success', action: 'create' }, { line: 2, status: 'failed', message: '类型不支持' }] }
    })
    render(<DnsPage />)
    await waitFor(() => expect(screen.getByTitle('1.2.3.4')).toBeTruthy())
    fireEvent.click(screen.getByRole('button', { name: '批量导入' }))
    await waitFor(() => expect(screen.getByText(/导入目标/)).toBeTruthy())

    const textarea = screen.getByPlaceholderText(/每行一条/)
    fireEvent.change(textarea, { target: { value: 'a A 1.1.1.1\nbad' } })
    fireEvent.click(screen.getByRole('button', { name: '解析预检' }))
    await waitFor(() => expect(screen.getByText(/预检完成：有效 1 条/)).toBeTruthy())
    expect(screen.getByText('类型不支持')).toBeTruthy()

    fireEvent.click(screen.getByRole('button', { name: /开始导入/ }))
    await waitFor(() => expect(screen.getByRole('button', { name: /重试失败项/ })).toBeTruthy())
  })
})
