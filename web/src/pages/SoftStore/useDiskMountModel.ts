import { useCallback, useEffect, useRef, useState } from 'react'
import api from '../../api'
import { confirmBox, toast } from '../../feedback'

export interface DiskDevice {
  name: string
  parent: string
  type: string
  size: number
  model: string
  filesystem: string
  uuid: string
  major_minor: string
  mountpoints: string[]
  readonly: boolean
  system: boolean
  persistent: boolean
  reason: string
}

interface DiskList {
  supported: boolean
  can_manage: boolean
  message?: string
  devices: DiskDevice[]
}

interface MountResult {
  mount_point: string
  persistent: boolean
  backup: string
}

export function useDiskMountModel() {
  const [devices, setDevices] = useState<DiskDevice[]>([])
  const [supported, setSupported] = useState<boolean | null>(null)
  const [canManage, setCanManage] = useState(false)
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [selected, setSelected] = useState<DiskDevice | null>(null)
  const [mountPoint, setMountPoint] = useState('/data')
  const [persistent, setPersistent] = useState(true)
  const [readonly, setReadonly] = useState(false)
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<MountResult | null>(null)
  const busyRef = useRef(false)
  const activeRef = useRef(true)
  const requestRef = useRef<AbortController | null>(null)

  const reload = useCallback(async () => {
    requestRef.current?.abort()
    const controller = new AbortController()
    requestRef.current = controller
    setLoading(true)
    setError('')
    try {
      const data = await api.get<unknown, DiskList>('/apps/disks', { signal: controller.signal, silent: true })
      if (!activeRef.current || controller.signal.aborted) return
      setDevices(data.devices)
      setSupported(data.supported)
      setCanManage(data.can_manage)
      setMessage(data.message || '')
      setSelected((current) => data.can_manage ? data.devices.find((device) => device.name === current?.name && device.uuid === current.uuid && device.major_minor === current.major_minor && !device.reason) || null : null)
    } catch (error) {
      if (activeRef.current && !controller.signal.aborted) {
        setDevices([])
        setSelected(null)
        setError(error instanceof Error ? error.message : '硬盘检测失败，请重试')
      }
    } finally {
      if (activeRef.current && requestRef.current === controller) setLoading(false)
    }
  }, [])

  useEffect(() => {
    activeRef.current = true
    queueMicrotask(() => { if (activeRef.current) void reload() })
    return () => {
      activeRef.current = false
      requestRef.current?.abort()
    }
  }, [reload])

  const select = (device: DiskDevice) => {
    if (busyRef.current || device.reason || loading || !canManage) return
    setSelected(device)
    setResult(null)
    setError('')
  }

  const mount = async () => {
    if (busyRef.current || loading || !selected || selected.reason || !canManage) return
    const target = mountPoint.trim()
    if (!/^\/[a-zA-Z0-9/_.-]+$/.test(target) || target === '/' || target.endsWith('/') || target.includes('//') || target.split('/').some((part) => part === '.' || part === '..')) {
      setError('请填写规范的绝对挂载目录，例如 /data；不能使用根目录、空白或路径别名')
      return
    }
    busyRef.current = true
    setBusy(true)
    setError('')
    setResult(null)
    try {
      await confirmBox({
        title: '确认配置硬盘挂载',
        content: `将 ${selected.name}（${selected.filesystem}，UUID ${selected.uuid}）挂载至 ${target}。${persistent ? '同时备份并写入 fstab，按 UUID 开机自动挂载。' : '仅本次挂载，不修改 fstab。'}${readonly ? '以只读方式挂载。' : '以读写方式挂载。'}不会格式化硬盘或覆盖挂载目录中的文件。`,
        okText: '确认挂载'
      })
    } catch {
      busyRef.current = false
      if (activeRef.current) setBusy(false)
      return
    }
    if (!activeRef.current) { busyRef.current = false; return }
    try {
      const data = await api.post<unknown, MountResult>('/apps/disks/mount', {
        device: selected.name,
        uuid: selected.uuid,
        major_minor: selected.major_minor,
        mount_point: target,
        persistent,
        readonly
      }, { timeout: 300000, silent: true })
      if (!activeRef.current) return
      setResult(data)
      setSelected(null)
      toast.success('硬盘挂载已完成')
      await reload()
    } catch (error) {
      if (activeRef.current) setError(error instanceof Error ? error.message : '挂载失败，请重新检测设备后重试')
    } finally {
      busyRef.current = false
      if (activeRef.current) setBusy(false)
    }
  }

  return { devices, supported, canManage, message, error, loading, selected, select, mountPoint, setMountPoint,
    persistent, setPersistent, readonly, setReadonly, busy, result, reload, mount }
}
