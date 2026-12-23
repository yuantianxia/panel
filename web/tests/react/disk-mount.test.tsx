import { act, fireEvent, render, renderHook, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { apiMock, feedbackMock } = vi.hoisted(() => ({
  apiMock: { get: vi.fn(), post: vi.fn() },
  feedbackMock: { confirmBox: vi.fn(), toast: { success: vi.fn() } }
}))
vi.mock('../../src/api', () => ({ default: apiMock }))
vi.mock('../../src/feedback', () => feedbackMock)

import { DiskMountPanel } from '../../src/pages/SoftStore/DiskMountPanel'
import { useDiskMountModel, type DiskDevice } from '../../src/pages/SoftStore/useDiskMountModel'

const device: DiskDevice = { name: '/dev/vdb', parent: '', type: 'disk', size: 107374182400, model: 'Data disk', filesystem: 'ext4', uuid: 'data-uuid', major_minor: '8:16', mountpoints: [], readonly: false, system: false, persistent: false, reason: '' }
const list = (devices = [device], canManage = true) => ({ supported: true, can_manage: canManage, devices })
const deferred = <T,>() => {
  let resolve!: (value: T) => void
  const promise = new Promise<T>((done) => { resolve = done })
  return { promise, resolve }
}

beforeEach(() => {
  apiMock.get.mockReset().mockResolvedValue(list())
  apiMock.post.mockReset().mockResolvedValue({ mount_point: '/data', persistent: true, backup: '/etc/fstab.clupanel-test' })
  feedbackMock.confirmBox.mockReset().mockResolvedValue('confirm')
  feedbackMock.toast.success.mockClear()
})

describe('原生硬盘挂载模块', () => {
  it('自动检测设备，确认后携带设备身份配置挂载并刷新列表', async () => {
    apiMock.get.mockResolvedValueOnce(list()).mockResolvedValue(list([{ ...device, mountpoints: ['/data'], persistent: true, reason: '已挂载' }]))
    const { result } = renderHook(() => useDiskMountModel())
    await waitFor(() => expect(result.current.loading).toBe(false))
    expect(apiMock.get).toHaveBeenCalledWith('/apps/disks', expect.objectContaining({ silent: true }))
    act(() => { result.current.select(device) })
    await act(async () => { await result.current.mount() })
    expect(feedbackMock.confirmBox.mock.calls[0][0].content).toContain('不会格式化')
    expect(apiMock.post).toHaveBeenCalledWith('/apps/disks/mount', {
      device: '/dev/vdb', uuid: 'data-uuid', major_minor: '8:16', mount_point: '/data', persistent: true, readonly: false
    }, expect.objectContaining({ silent: true }))
    expect(result.current.selected).toBeNull()
    expect(result.current.result?.backup).toBe('/etc/fstab.clupanel-test')
    expect(result.current.devices[0].mountpoints).toEqual(['/data'])
  })

  it('重新检测后清除已经变更身份或已占用的设备', async () => {
    const { result } = renderHook(() => useDiskMountModel())
    await waitFor(() => expect(result.current.loading).toBe(false))
    act(() => { result.current.select(device) })
    apiMock.get.mockResolvedValue(list([{ ...device, uuid: 'replacement-uuid' }]))
    await act(async () => { await result.current.reload() })
    expect(result.current.selected).toBeNull()
    await act(async () => { await result.current.mount() })
    expect(apiMock.post).not.toHaveBeenCalled()
  })

  it('确认期间阻止重复提交和切换设备，取消不执行挂载', async () => {
    const confirmation = deferred<string>()
    feedbackMock.confirmBox.mockReturnValue(confirmation.promise)
    const { result } = renderHook(() => useDiskMountModel())
    await waitFor(() => expect(result.current.loading).toBe(false))
    act(() => { result.current.select(device) })
    let mounting!: Promise<void>
    act(() => { mounting = result.current.mount() })
    await act(async () => { result.current.select({ ...device, name: '/dev/vdc' }); await result.current.mount() })
    expect(result.current.selected?.name).toBe('/dev/vdb')
    expect(feedbackMock.confirmBox).toHaveBeenCalledTimes(1)
    await act(async () => { confirmation.resolve('confirm'); await mounting })
    expect(apiMock.post).toHaveBeenCalledTimes(1)
    feedbackMock.confirmBox.mockRejectedValue('cancel')
    act(() => { result.current.select(device) })
    await act(async () => { await result.current.mount() })
    expect(apiMock.post).toHaveBeenCalledTimes(1)
    expect(result.current.busy).toBe(false)
  })

  it('禁止系统盘、无文件系统、无权限和非法挂载路径', async () => {
    const { result } = renderHook(() => useDiskMountModel())
    await waitFor(() => expect(result.current.loading).toBe(false))
    act(() => { result.current.select({ ...device, system: true, reason: '系统盘' }) })
    expect(result.current.selected).toBeNull()
    act(() => { result.current.select({ ...device, filesystem: '', reason: '没有文件系统' }) })
    expect(result.current.selected).toBeNull()
    act(() => { result.current.select(device); result.current.setMountPoint('/data/../etc') })
    await act(async () => { await result.current.mount() })
    expect(result.current.error).toContain('规范的绝对')
    expect(apiMock.post).not.toHaveBeenCalled()
    apiMock.get.mockResolvedValue(list([device], false))
    await act(async () => { await result.current.reload() })
    await act(async () => { await result.current.mount() })
    expect(apiMock.post).not.toHaveBeenCalled()
  })

  it('检测或挂载失败显示错误，不伪造完成状态', async () => {
    const { result } = renderHook(() => useDiskMountModel())
    await waitFor(() => expect(result.current.loading).toBe(false))
    act(() => { result.current.select(device) })
    apiMock.post.mockRejectedValue(new Error('fstab 配置冲突'))
    await act(async () => { await result.current.mount() })
    expect(result.current.error).toBe('fstab 配置冲突')
    expect(result.current.result).toBeNull()
    expect(result.current.selected?.name).toBe(device.name)
    apiMock.get.mockRejectedValue(new Error('缺少 lsblk'))
    await act(async () => { await result.current.reload() })
    expect(result.current.error).toBe('缺少 lsblk')
    expect(result.current.devices).toEqual([])
    expect(result.current.selected).toBeNull()
  })

  it('页面离开后不提交仍在等待确认的挂载', async () => {
    const confirmation = deferred<string>()
    feedbackMock.confirmBox.mockReturnValue(confirmation.promise)
    const { result, unmount } = renderHook(() => useDiskMountModel())
    await waitFor(() => expect(result.current.loading).toBe(false))
    act(() => { result.current.select(device) })
    let mounting!: Promise<void>
    act(() => { mounting = result.current.mount() })
    unmount()
    await act(async () => { confirmation.resolve('confirm'); await mounting })
    expect(apiMock.post).not.toHaveBeenCalled()
  })

  it('界面锁定系统盘和空盘，选择数据盘后显示挂载配置与结果', async () => {
    apiMock.get.mockResolvedValue(list([
      { ...device, name: '/dev/vda', system: true, mountpoints: ['/'], reason: '系统盘' },
      device,
      { ...device, name: '/dev/vdc', filesystem: '', uuid: '', reason: '没有文件系统' }
    ]))
    render(<DiskMountPanel />)
    const choose = await screen.findByRole('button', { name: '选择 /dev/vdb' })
    await waitFor(() => expect(choose.hasAttribute('disabled')).toBe(false))
    expect(screen.getByRole('button', { name: '选择 /dev/vda' }).hasAttribute('disabled')).toBe(true)
    expect(screen.getByRole('button', { name: '选择 /dev/vdc' }).hasAttribute('disabled')).toBe(true)
    fireEvent.click(choose)
    expect(screen.getByRole('textbox', { name: '挂载目录' }).getAttribute('value')).toBe('/data')
    fireEvent.click(screen.getByRole('button', { name: '确认并挂载' }))
    await waitFor(() => expect(screen.getByText(/已挂载至/)).toBeTruthy())
    expect(apiMock.post).toHaveBeenCalledTimes(1)
  })
})
