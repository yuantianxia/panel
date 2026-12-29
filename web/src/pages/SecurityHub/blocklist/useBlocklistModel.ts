import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import api from '../../../api'
import { authStore } from '../../../app/stores/auth'
import { useStore } from '../../../app/stores/react'
import { confirmBox, toast } from '../../../feedback'
import { parseBlocklistInput, type BlockEntry, type BlocklistResponse, type NginxL7Status } from './blocklist-utils'

export function useBlocklistModel() {
  const auth = useStore(authStore)
  const canWrite = auth.role === 'admin' || auth.role === 'operator'

  const [items, setItems] = useState<BlockEntry[]>([])
  const [clientIp, setClientIp] = useState('')
  const [nginxL7, setNginxL7] = useState<NginxL7Status | null>(null)
  const [loading, setLoading] = useState(false)
  const [search, setSearch] = useState('')
  const [familyFilter, setFamilyFilter] = useState('')
  const [selectedIds, setSelectedIds] = useState<number[]>([])
  const [blockOpen, setBlockOpen] = useState(false)
  const [inputText, setInputText] = useState('')
  const [remark, setRemark] = useState('')
  const [saving, setSaving] = useState(false)
  const [batchDeleting, setBatchDeleting] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const seqRef = useRef(0)

  const load = useCallback(async () => {
    const seq = ++seqRef.current
    setLoading(true)
    try {
      const res = (await api.get('/firewall/blocklist')) as unknown as BlocklistResponse
      if (seq !== seqRef.current) return
      setItems(Array.isArray(res?.items) ? res.items : [])
      setClientIp(res?.client_ip || '')
      setNginxL7(res?.nginx_l7 || null)
      setSelectedIds([])
    } finally {
      if (seq === seqRef.current) setLoading(false)
    }
  }, [])

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0)
    return () => window.clearTimeout(timer)
  }, [load])

  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds])
  const preview = useMemo(() => parseBlocklistInput(inputText, clientIp), [inputText, clientIp])

  const toggleSelect = (id: number) => {
    setSelectedIds((cur) => cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id])
  }

  const setPageSelected = (ids: number[], checked: boolean) => {
    setSelectedIds((cur) => {
      const next = new Set(cur)
      ids.forEach((id) => { if (checked) next.add(id); else next.delete(id) })
      return Array.from(next)
    })
  }

  const openBlock = () => {
    setInputText('')
    setRemark('')
    setBlockOpen(true)
  }

  const submitBlock = async () => {
    if (!preview.valid.length) {
      toast.warning(preview.errors[0] || '请填写要拉黑的 IPv4 / IPv6 地址或网段')
      return
    }
    if (preview.errors.length) {
      toast.warning('存在无效或受保护的地址，请先修正后再提交：' + preview.errors[0])
      return
    }
    setSaving(true)
    try {
      const r: any = await api.post('/firewall/blocklist', {
        addresses: preview.valid,
        remark: remark.trim()
      }, { timeout: 300000 })
      if (r?.failed > 0 || r?.l7_error) toast.warning(r.message || '部分 IP 封禁未完全生效')
      else toast.success(r?.message || 'IP 封禁已生效')
      setBlockOpen(false)
      void load()
    } finally {
      setSaving(false)
    }
  }

  const unblock = async (row: BlockEntry) => {
    try {
      await confirmBox({
        title: '解除 IP 封禁',
        content: `确认解除对「${row.address}」的全部访问封禁？解除后该地址将可重新访问本机。`,
        okText: '解除封禁',
        cancelText: '取消'
      })
    } catch {
      return
    }
    const r: any = await api.delete('/firewall/blocklist/' + row.id)
    if (r?.l7_error) toast.warning(r.message || `Nginx 层规则同步异常：${r.l7_error}`)
    else toast.success(`已解除 ${row.address} 的封禁`)
    void load()
  }

  const batchUnblock = async () => {
    if (!selectedIds.length) return
    try {
      await confirmBox({
        title: '批量解除封禁',
        content: `确认解除选中的 ${selectedIds.length} 个 IP / 网段的访问封禁？`,
        okText: `解除 ${selectedIds.length} 个`,
        cancelText: '取消',
        danger: true
      })
    } catch {
      return
    }
    setBatchDeleting(true)
    try {
      const r: any = await api.post('/firewall/blocklist/batch-delete', { ids: selectedIds }, { timeout: 300000 })
      if (r?.failed > 0 || r?.l7_error) toast.warning(r?.message || '部分封禁解除未完全生效')
      else toast.success(r?.message || '批量解除完成')
      setSelectedIds([])
      void load()
    } finally {
      setBatchDeleting(false)
    }
  }

  const sync = async () => {
    setSyncing(true)
    try {
      const r: any = await api.post('/firewall/blocklist/sync', {}, { timeout: 120000 })
      if (r?.failed > 0 || r?.l7_error) toast.warning(r?.message || '部分封禁同步失败')
      else toast.success(r?.message || '已同步封禁状态')
      void load()
    } finally {
      setSyncing(false)
    }
  }

  return {
    canWrite,
    items,
    clientIp,
    nginxL7,
    loading,
    search,
    setSearch,
    familyFilter,
    setFamilyFilter,
    selectedIds,
    selectedSet,
    toggleSelect,
    setPageSelected,
    blockOpen,
    setBlockOpen,
    inputText,
    setInputText,
    remark,
    setRemark,
    preview,
    saving,
    openBlock,
    submitBlock,
    unblock,
    batchUnblock,
    batchDeleting,
    sync,
    syncing,
    load
  }
}

export type BlocklistModel = ReturnType<typeof useBlocklistModel>
