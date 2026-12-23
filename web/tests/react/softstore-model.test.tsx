import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const { apiMock, feedbackMock } = vi.hoisted(() => ({
  apiMock: { get: vi.fn(), post: vi.fn() },
  feedbackMock: { toast: { success: vi.fn(), warning: vi.fn(), error: vi.fn() }, confirmBox: vi.fn() }
}))
vi.mock('../../src/api', () => ({ default: apiMock }))
vi.mock('../../src/feedback', () => feedbackMock)

import { useSoftStoreModel, type AppTemplate } from '../../src/pages/SoftStore/useSoftStoreModel'

const template: AppTemplate = { key: 'ddns-go-native', name: 'DDNS-GO', kind: 'native', params: [], versions: [] }
const flush = () => act(async () => {})
const advance = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms) })
const deferred = <T,>() => {
  let resolve!: (value: T) => void
  let reject!: (error: Error) => void
  const promise = new Promise<T>((done, fail) => { resolve = done; reject = fail })
  return { promise, resolve, reject }
}

beforeEach(() => {
  vi.useFakeTimers()
  apiMock.get.mockReset().mockResolvedValue([])
  apiMock.post.mockReset().mockResolvedValue({})
  feedbackMock.confirmBox.mockReset().mockResolvedValue(undefined)
  feedbackMock.toast.success.mockClear()
})

afterEach(() => { vi.useRealTimers() })

describe('软件商店安装进度', () => {
  it('硬盘挂载模块直接打开管理，不进入安装流程', async () => {
    const { result, unmount } = renderHook(() => useSoftStoreModel())
    await advance(0)
    const requests = apiMock.get.mock.calls.length
    await act(async () => { await result.current.openInstall({ key: 'disk-mount', name: '硬盘挂载', kind: 'module', params: [] }) })
    expect(result.current.storeTab).toBe('disks')
    expect(result.current.dlg).toBe(false)
    expect(apiMock.get).toHaveBeenCalledTimes(requests)
    expect(apiMock.post).not.toHaveBeenCalled()
    unmount()
  })

  it('轮询真实阶段，阻止重复提交与关闭，成功后展示公网登录地址并停止轮询', async () => {
    const install = deferred<any>()
    const login = { login_url: 'http://203.0.113.9:9876/', login_user: 'admin' }
    apiMock.post.mockReturnValue(install.promise)
    apiMock.get.mockImplementation(async (url: string) => {
      if (url.includes('/install-progress/')) return { progress: 55, stage: '解压并安装应用文件', status: 'running' }
      if (url.endsWith('/login')) return login
      return []
    })
    const { result, unmount } = renderHook(() => useSoftStoreModel())
    await advance(0)
    await act(async () => { await result.current.openInstall(template) })
    let deploying!: Promise<void>
    act(() => { deploying = result.current.deploy() })
    await flush()
    expect(apiMock.post.mock.calls[0][1].progress_id).toMatch(/^[a-f0-9]{32}$/)
    await advance(500)
    expect(result.current.installProgress?.progress).toBe(55)
    expect(result.current.installProgress?.stage).toBe('解压并安装应用文件')
    act(() => { result.current.changeInstallOpen(false) })
    await act(async () => { await result.current.deploy(); await result.current.openInstall({ ...template, key: 'other' }) })
    expect(result.current.dlg).toBe(true)
    expect(result.current.cur?.key).toBe(template.key)
    expect(apiMock.post).toHaveBeenCalledTimes(1)
    await act(async () => {
      install.resolve({ app: { id: 1, login_url: login.login_url }, status: '安装完成' })
      await deploying
    })
    expect(result.current.deploying).toBe(false)
    expect(result.current.installProgress?.progress).toBe(100)
    expect(result.current.loginDlg).toBe(true)
    expect(result.current.loginRow.login_url).toBe(login.login_url)
    const polls = apiMock.get.mock.calls.filter(([url]) => url.includes('/install-progress/')).length
    await advance(3000)
    expect(apiMock.get.mock.calls.filter(([url]) => url.includes('/install-progress/'))).toHaveLength(polls)
    unmount()
  })

  it('失败保留进度，重试使用新的任务标识并清理轮询', async () => {
    const install = deferred<any>()
    apiMock.post.mockReturnValueOnce(install.promise).mockResolvedValue({})
    apiMock.get.mockImplementation(async (url: string) => url.includes('/install-progress/')
      ? { progress: 20, stage: '下载发行包', status: 'running' } : [])
    const { result, unmount } = renderHook(() => useSoftStoreModel())
    await advance(0)
    await act(async () => { await result.current.openInstall(template) })
    let deploying!: Promise<void>
    act(() => { deploying = result.current.deploy() })
    await advance(500)
    await act(async () => { install.reject(new Error('下载失败')); await deploying })
    expect(result.current.installProgress).toEqual({ progress: 20, stage: '下载失败', status: 'failed' })
    expect(result.current.dlg).toBe(true)
    expect(result.current.deploying).toBe(false)
    await act(async () => { await result.current.deploy() })
    expect(apiMock.post.mock.calls[0][1].progress_id).not.toBe(apiMock.post.mock.calls[1][1].progress_id)
    expect(result.current.installProgress?.status).toBe('succeeded')
    unmount()
    expect(vi.getTimerCount()).toBe(0)
  })

  it('轮询短暂失败不会中断安装，卸载页面后不再轮询', async () => {
    const install = deferred<any>()
    apiMock.post.mockReturnValue(install.promise)
    apiMock.get.mockImplementation(async (url: string) => {
      if (url.includes('/install-progress/')) throw new Error('network')
      return []
    })
    const { result, unmount } = renderHook(() => useSoftStoreModel())
    await advance(0)
    await act(async () => { await result.current.openInstall(template) })
    let deploying!: Promise<void>
    act(() => { deploying = result.current.deploy() })
    await advance(500)
    expect(result.current.deploying).toBe(true)
    unmount()
    await advance(1000)
    expect(apiMock.get.mock.calls.filter(([url]) => url.includes('/install-progress/'))).toHaveLength(1)
    await act(async () => { install.resolve({}); await deploying })
    expect(vi.getTimerCount()).toBe(0)
  })
})
