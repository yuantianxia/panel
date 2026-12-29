import { act, renderHook } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { apiMock, feedbackMock } = vi.hoisted(() => ({
  apiMock: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  feedbackMock: { toast: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), info: vi.fn() }, confirmBox: vi.fn(), promptBox: vi.fn() }
}))
vi.mock('../../src/api', () => ({ default: apiMock }))
vi.mock('../../src/feedback', () => ({ toast: feedbackMock.toast, confirmBox: feedbackMock.confirmBox, promptBox: feedbackMock.promptBox }))

import { useFirewallModel, type FirewallStatus } from '../../src/pages/Firewall/useFirewallModel'


// load 经 useEffect 的 setTimeout(0) 宏任务触发；显式 await 首次加载，
// 不依赖定时器时序（timer 触发的那次由竞态保护幂等覆盖）
const boot = async () => {
  const r = renderHook(() => useFirewallModel())
  await act(async () => { await r.result.current.load() })
  return r
}

// /firewall/status 与 /firewall/rules 按路径分派（load 里 Promise.all 并发请求）
const setup = (fw: FirewallStatus, rules: unknown[] = []) => {
  apiMock.get.mockImplementation((url: string) => {
    if (url === '/firewall/status') return Promise.resolve(fw)
    if (url === '/firewall/rules') return Promise.resolve(rules)
    return Promise.reject(new Error('unexpected url: ' + url))
  })
}

beforeEach(() => {
  apiMock.get.mockReset()
  apiMock.post.mockReset()
  apiMock.put.mockReset()
  apiMock.delete.mockReset()
  feedbackMock.confirmBox.mockReset()
  feedbackMock.toast.success.mockReset()
})

describe('useFirewallModel（云服务器防火墙状态）', () => {
  it('云服务器 tool=none：回填 cloud/native，标签区分表述且降级为 warn', async () => {
    setup({ tool: 'none', enabled: false, anti_scan: false, cloud: '华为云', native_tool: 'nftables', native_active: true, message: '未检测到 ufw 或 firewalld（可在防火墙页一键安装；云服务器的安全组在云控制台管理）' })
    const { result } = await boot()
    expect(result.current.fw.cloud).toBe('华为云')
    expect(result.current.fw.native_active).toBe(true)
    expect(result.current.toolLabel).toBe('华为云未装系统防火墙')
    expect(result.current.statusTone).toBe('warn')
    expect(result.current.backendNote).toContain('安全组')
  })

  it('非云环境 tool=none：保持"未检测到防火墙"与 danger', async () => {
    setup({ tool: 'none', enabled: false, anti_scan: false, message: '未检测到 ufw 或 firewalld' })
    const { result } = await boot()
    expect(result.current.fw.cloud).toBe('')
    expect(result.current.toolLabel).toBe('未检测到防火墙')
    expect(result.current.statusTone).toBe('danger')
    expect(result.current.fw.native_active).toBe(false)
  })

  it('ufw 已启用：标签与 tone 正常', async () => {
    setup({ tool: 'ufw', enabled: true, anti_scan: false })
    const { result } = await boot()
    expect(result.current.toolLabel).toBe('ufw 已启用')
    expect(result.current.statusTone).toBe('ok')
    expect(result.current.backendNote).toBe('ufw（Debian/Ubuntu）')
  })

  it('firewalld 未运行：warn 且后端备注 firewalld', async () => {
    setup({ tool: 'firewalld', enabled: false, anti_scan: false })
    const { result } = await boot()
    expect(result.current.toolLabel).toBe('firewalld 未运行')
    expect(result.current.statusTone).toBe('warn')
    expect(result.current.backendNote).toBe('firewalld（RHEL）')
  })

  it('status 新字段缺失时安全兜底（旧后端兼容）', async () => {
    setup({ tool: 'none', enabled: false, anti_scan: false } as FirewallStatus)
    const { result } = await boot()
    expect(result.current.fw.cloud).toBe('')
    expect(result.current.fw.native_tool).toBe('')
    expect(result.current.toolLabel).toBe('未检测到防火墙')
  })

  it('云服务器端口直通：绿色正常态，不再红色警示', async () => {
    setup({ tool: 'none', enabled: false, anti_scan: false, cloud: '华为云', direct_open: true })
    const { result } = await boot()
    expect(result.current.directOpen).toBe(true)
    expect(result.current.toolLabel).toBe('端口直通 · 云安全组管控')
    expect(result.current.statusTone).toBe('ok')
  })

  it('非云环境端口直通：中性正常态', async () => {
    setup({ tool: 'none', enabled: false, anti_scan: false, direct_open: true })
    const { result } = await boot()
    expect(result.current.toolLabel).toBe('端口直通 · 未安装防火墙')
    expect(result.current.statusTone).toBe('neutral')
  })
})
describe('useFirewallModel（卸载系统防火墙）', () => {
  it('确认后调用 /firewall/uninstall 并刷新为未安装状态', async () => {
    let tool = 'ufw'
    apiMock.get.mockImplementation((url: string) => {
      if (url === '/firewall/status') return Promise.resolve({ tool, enabled: tool === 'ufw', anti_scan: false })
      if (url === '/firewall/rules') return Promise.resolve([])
      return Promise.resolve({ supported: false, groups: [] })
    })
    feedbackMock.confirmBox.mockResolvedValueOnce(true)
    apiMock.post.mockImplementation(async (url: string) => {
      if (url === '/firewall/uninstall') tool = 'none'
      return { message: '已卸载 ufw' }
    })
    const { result } = await boot()
    expect(result.current.fw.tool).toBe('ufw')
    await act(async () => { await result.current.uninstallFw() })
    expect(feedbackMock.confirmBox).toHaveBeenCalledWith(expect.objectContaining({ danger: true }))
    expect(apiMock.post).toHaveBeenCalledWith('/firewall/uninstall', {}, { timeout: 620000 })
    expect(feedbackMock.toast.success).toHaveBeenCalledWith('已卸载 ufw')
    expect(result.current.fw.tool).toBe('none')
    expect(result.current.uninstalling).toBe(false)
  })

  it('取消确认时不发起卸载请求', async () => {
    setup({ tool: 'firewalld', enabled: true, anti_scan: false })
    feedbackMock.confirmBox.mockRejectedValueOnce(new Error('cancel'))
    const { result } = await boot()
    await act(async () => { await result.current.uninstallFw() })
    expect(apiMock.post).not.toHaveBeenCalledWith('/firewall/uninstall', expect.anything(), expect.anything())
    expect(result.current.uninstalling).toBe(false)
  })
})

describe('FirewallOverview（卸载防火墙按钮）', () => {
  it('已安装防火墙时对有写权限用户显示卸载按钮，只读用户不显示', async () => {
    const { render, screen, fireEvent, cleanup } = await import('@testing-library/react')
    const { FirewallOverview } = await import('../../src/pages/Firewall/components/FirewallOverview')
    setup({ tool: 'ufw', enabled: true, anti_scan: false })
    const { result } = await boot()
    const uninstallSpy = vi.fn()
    const model = { ...result.current, canWrite: true, uninstallFw: uninstallSpy }
    render(<FirewallOverview model={model} />)
    const btn = screen.getByRole('button', { name: /卸载防火墙/ })
    fireEvent.click(btn)
    expect(uninstallSpy).toHaveBeenCalledTimes(1)
    cleanup()

    render(<FirewallOverview model={{ ...model, canWrite: false }} />)
    expect(screen.queryByRole('button', { name: /卸载防火墙/ })).toBeNull()
  })
})
