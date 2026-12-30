import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import api from '../../../api'
import { authStore } from '../../../app/stores/auth'
import { useStore } from '../../../app/stores/react'
import { confirmBox, toast } from '../../../feedback'
import {
  applyScopeToInput,
  parseBlocklistInput,
  type BlockAutoBanConfig,
  type BlockAutoBanStatus,
  type BlockCandidate,
  type BlockCandidatesResponse,
  type BlockEntry,
  type BlocklistResponse,
  type NginxL7Status
} from './blocklist-utils'

export const DURATION_OPTIONS = [
  { label: '永久封禁（不自动解除）', value: '0' },
  { label: '10 分钟后自动解除', value: '10' },
  { label: '30 分钟后自动解除', value: '30' },
  { label: '1 小时后自动解除', value: '60' },
  { label: '6 小时后自动解除', value: '360' },
  { label: '24 小时（1 天）后自动解除', value: '1440' },
  { label: '7 天后自动解除', value: '10080' },
  { label: '指定解封时间…', value: 'custom' }
]

function toLocalInputValue(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

function localInputToIso(local: string): string | undefined {
  if (!local) return undefined
  const d = new Date(local)
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString()
}

function defaultPrefixFor(row: BlockCandidate, cfg?: BlockAutoBanConfig | null): number {
  const preferred = row.family === 'ipv6' ? cfg?.ipv6_prefix : cfg?.ipv4_prefix
  const full = row.family === 'ipv6' ? 128 : 32
  const want = preferred && preferred > 0 ? preferred : full
  const found = row.prefixes.find((p) => p.prefix === want && !p.disabled)
  return found ? found.prefix : row.prefixes[0]?.prefix ?? full
}

export function useBlocklistModel() {
  const auth = useStore(authStore)
  const canWrite = auth.role === 'admin' || auth.role === 'operator'

  const [items, setItems] = useState<BlockEntry[]>([])
  const [clientIp, setClientIp] = useState('')
  const [nginxL7, setNginxL7] = useState<NginxL7Status | null>(null)
  const [loading, setLoading] = useState(false)
  const [search, setSearch] = useState('')
  const [familyFilter, setFamilyFilter] = useState('')
  const [statusFilter, setStatusFilter] = useState('')
  const [selectedIds, setSelectedIds] = useState<number[]>([])
  const [serverOffsetMs, setServerOffsetMs] = useState(0)
  const [nowMs, setNowMs] = useState(() => Date.now())

  const [subView, setSubView] = useState<'list' | 'analysis'>('list')

  // 手动拉黑弹窗：网段粒度、定时生效、自动解封
  const [blockOpen, setBlockOpen] = useState(false)
  const [inputText, setInputText] = useState('')
  const [remark, setRemark] = useState('')
  const [v4Scope, setV4Scope] = useState('32')
  const [v6Scope, setV6Scope] = useState('128')
  const [startMode, setStartMode] = useState<'now' | 'later'>('now')
  const [startAtLocal, setStartAtLocal] = useState('')
  const [durationChoice, setDurationChoice] = useState('0')
  const [expiresAtLocal, setExpiresAtLocal] = useState('')
  const [saving, setSaving] = useState(false)

  // 编辑单条定时/期限
  const [editingRow, setEditingRow] = useState<BlockEntry | null>(null)
  const [editStartMode, setEditStartMode] = useState<'now' | 'later'>('now')
  const [editStartAtLocal, setEditStartAtLocal] = useState('')
  const [editDurationChoice, setEditDurationChoice] = useState('0')
  const [editExpiresAtLocal, setEditExpiresAtLocal] = useState('')
  const [editRemark, setEditRemark] = useState('')
  const [editSaving, setEditSaving] = useState(false)

  // 日志与流量分析
  const [candidates, setCandidates] = useState<BlockCandidate[]>([])
  const [candSites, setCandSites] = useState<{ name: string; web_server?: string }[]>([])
  const [candLoading, setCandLoading] = useState(false)
  const [candWindow, setCandWindow] = useState('15')
  const [candSite, setCandSite] = useState('all')
  const [candSort, setCandSort] = useState('risk')
  const [candFamily, setCandFamily] = useState('')
  const [candOnlyUnblocked, setCandOnlyUnblocked] = useState(false)
  const [candSearch, setCandSearch] = useState('')
  const [candMeta, setCandMeta] = useState<{ scannedLines: number; totalMatched: number; analyzedAt: string } | null>(null)
  const [candPrefixMap, setCandPrefixMap] = useState<Record<string, number>>({})
  const [candDuration, setCandDuration] = useState('0')
  const [selectedCandIps, setSelectedCandIps] = useState<string[]>([])
  const [candBanning, setCandBanning] = useState(false)

  const [autoBanCfg, setAutoBanCfg] = useState<BlockAutoBanConfig | null>(null)
  const [autoBanStatus, setAutoBanStatus] = useState<BlockAutoBanStatus | null>(null)
  const [autoBanSaving, setAutoBanSaving] = useState(false)
  const [autoBanScanning, setAutoBanScanning] = useState(false)

  const [batchDeleting, setBatchDeleting] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const seqRef = useRef(0)
  const candSeqRef = useRef(0)
  const analysisLoadedRef = useRef(false)

  const load = useCallback(async () => {
    const seq = ++seqRef.current
    setLoading(true)
    try {
      const res = (await api.get('/firewall/blocklist')) as unknown as BlocklistResponse
      if (seq !== seqRef.current) return
      setItems(Array.isArray(res?.items) ? res.items : [])
      setClientIp(res?.client_ip || '')
      setNginxL7(res?.nginx_l7 || null)
      if (res?.server_time) {
        const t = Date.parse(res.server_time)
        if (!Number.isNaN(t)) setServerOffsetMs(t - Date.now())
      }
      setSelectedIds([])
    } finally {
      if (seq === seqRef.current) setLoading(false)
    }
  }, [])

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0)
    const clock = window.setInterval(() => setNowMs(Date.now()), 15000)
    return () => {
      window.clearTimeout(timer)
      window.clearInterval(clock)
    }
  }, [load])

  const nowServerMs = nowMs + serverOffsetMs

  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds])
  const preview = useMemo(
    () => parseBlocklistInput(applyScopeToInput(inputText, Number(v4Scope), Number(v6Scope)), clientIp),
    [inputText, clientIp, v4Scope, v6Scope]
  )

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
    setV4Scope('32')
    setV6Scope('128')
    setStartMode('now')
    setStartAtLocal('')
    setDurationChoice('0')
    setExpiresAtLocal('')
    setBlockOpen(true)
  }

  const buildScheduleFields = (mode: 'now' | 'later', startLocal: string, dur: string, expLocal: string) => {
    const body: Record<string, unknown> = {}
    if (mode === 'later' && startLocal) {
      const iso = localInputToIso(startLocal)
      if (iso) body.start_at = iso
    }
    if (dur === 'custom') {
      if (expLocal) {
        const iso = localInputToIso(expLocal)
        if (iso) body.expires_at = iso
      }
    } else {
      const mins = Number(dur)
      if (mins > 0) body.duration_minutes = mins
    }
    return body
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
    const extra = buildScheduleFields(startMode, startAtLocal, durationChoice, expiresAtLocal)
    if (startMode === 'later' && !extra.start_at) {
      toast.warning('请选择定时生效的开始时间')
      return
    }
    if (durationChoice === 'custom' && !extra.expires_at) {
      toast.warning('请选择自动解封的截止时间')
      return
    }
    setSaving(true)
    try {
      const body: Record<string, unknown> = { addresses: preview.valid, remark: remark.trim(), ...extra }
      const r: any = await api.post('/firewall/blocklist', body, { timeout: 300000 })
      if (r?.failed > 0 || r?.l7_error) toast.warning(r.message || '部分 IP 封禁未完全生效')
      else toast.success(r?.message || 'IP 封禁已生效')
      setBlockOpen(false)
      void load()
    } finally {
      setSaving(false)
    }
  }

  const openScheduleEdit = (row: BlockEntry) => {
    setEditingRow(row)
    setEditStartMode(row.start_at && Date.parse(row.start_at) > nowServerMs ? 'later' : 'now')
    setEditStartAtLocal(row.start_at ? toLocalInputValue(new Date(row.start_at)) : '')
    setEditExpiresAtLocal(row.expires_at ? toLocalInputValue(new Date(row.expires_at)) : '')
    setEditDurationChoice(row.expires_at ? 'custom' : '0')
    setEditRemark(row.remark || '')
  }

  const submitScheduleEdit = async () => {
    if (!editingRow) return
    const extra = buildScheduleFields(editStartMode, editStartAtLocal, editDurationChoice, editExpiresAtLocal)
    if (editStartMode === 'later' && !extra.start_at) {
      toast.warning('请选择定时生效的开始时间')
      return
    }
    if (editDurationChoice === 'custom' && !extra.expires_at) {
      toast.warning('请选择自动解封的截止时间')
      return
    }
    setEditSaving(true)
    try {
      const body = {
        start_at: (extra.start_at as string) || '',
        expires_at: (extra.expires_at as string) || '',
        duration_minutes: (extra.duration_minutes as number) || 0,
        remark: editRemark.trim()
      }
      const r: any = await api.put(`/firewall/blocklist/${editingRow.id}`, body)
      toast.success(r?.message || '封禁计划已更新')
      setEditingRow(null)
      void load()
      if (analysisLoadedRef.current) void loadCandidates()
    } finally {
      setEditSaving(false)
    }
  }

  const unblock = async (row: BlockEntry) => {
    try {
      await confirmBox({
        title: '解除 IP 封禁',
        content: row.backend
          ? `确认解除对「${row.address}」的全部访问封禁？解除后该地址将可重新访问本机。`
          : `确认取消「${row.address}」的定时封禁计划？取消后到期不会执行封禁。`,
        okText: row.backend ? '解除封禁' : '取消计划',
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

  // ---- 日志与流量分析 ----

  const loadCandidates = useCallback(async (override?: Partial<{ window: string; site: string; sort: string; family: string; onlyUnblocked: boolean }>) => {
    const seq = ++candSeqRef.current
    const win = override?.window ?? candWindow
    const site = override?.site ?? candSite
    const sort = override?.sort ?? candSort
    const fam = override?.family ?? candFamily
    const onlyUnb = override?.onlyUnblocked ?? candOnlyUnblocked
    setCandLoading(true)
    try {
      const qs = new URLSearchParams({ window: win, site, sort, limit: '300' })
      if (fam) qs.set('family', fam)
      if (onlyUnb) qs.set('only_unblocked', '1')
      const res = (await api.get(`/firewall/blocklist/candidates?${qs.toString()}`)) as unknown as BlockCandidatesResponse
      if (seq !== candSeqRef.current) return
      const list = Array.isArray(res?.items) ? res.items : []
      setCandidates(list)
      setCandSites(Array.isArray(res?.sites) ? res.sites : [])
      setCandMeta({ scannedLines: res?.scanned_lines || 0, totalMatched: res?.total_matched || list.length, analyzedAt: res?.analyzed_at || '' })
      setSelectedCandIps([])
      const cfg = autoBanCfg || res?.config || null
      if (!autoBanCfg && res?.config) setAutoBanCfg(res.config)
      setCandPrefixMap((prevMap) => {
        const next = { ...prevMap }
        for (const row of list) {
          if (!next[row.ip]) next[row.ip] = defaultPrefixFor(row, cfg)
        }
        return next
      })
    } catch (e: any) {
      toast.warning(e?.message || '读取网站访问日志失败')
    } finally {
      if (seq === candSeqRef.current) setCandLoading(false)
    }
  }, [candWindow, candSite, candSort, candFamily, candOnlyUnblocked, autoBanCfg])

  const loadAutoBan = useCallback(async () => {
    try {
      const res = (await api.get('/firewall/blocklist/autoban')) as unknown as { config: BlockAutoBanConfig; status: BlockAutoBanStatus }
      setAutoBanCfg(res?.config || null)
      setAutoBanStatus(res?.status || null)
    } catch (e: any) {
      toast.warning(e?.message || '读取自动封禁策略失败')
    }
  }, [])

  const changeSubView = (view: string) => {
    const next = view === 'analysis' ? 'analysis' : 'list'
    setSubView(next)
    if (next === 'analysis' && !analysisLoadedRef.current) {
      analysisLoadedRef.current = true
      void loadAutoBan()
      void loadCandidates()
    }
  }

  const setCandPrefix = (ip: string, prefix: number) => {
    setCandPrefixMap((prev) => ({ ...prev, [ip]: prefix }))
  }

  const candTargetFor = (row: BlockCandidate) => {
    const pref = candPrefixMap[row.ip] ?? defaultPrefixFor(row, autoBanCfg)
    return row.prefixes.find((p) => p.prefix === pref) || row.prefixes[0]
  }

  const durationExtra = (choice: string) => {
    const mins = Number(choice)
    return mins > 0 ? { duration_minutes: mins } : {}
  }

  const banCandidate = async (row: BlockCandidate) => {
    const opt = candTargetFor(row)
    if (!opt || opt.disabled) {
      toast.warning('所选封禁网段包含当前登录 IP，已禁止操作')
      return
    }
    const full = row.family === 'ipv6' ? 128 : 32
    if (opt.prefix < full) {
      try {
        await confirmBox({
          title: '确认封禁整个地址段',
          content: `将封禁网段「${opt.target}」（包含 ${row.ip} 在内的整个 ${opt.label} 地址段），段内所有 IP 均会被阻断。确认继续？`,
          okText: '封禁整个网段',
          cancelText: '取消'
        })
      } catch {
        return
      }
    }
    setCandBanning(true)
    try {
      const r: any = await api.post('/firewall/blocklist', {
        addresses: [opt.target],
        remark: `日志分析封禁 ${row.ip}`,
        ...durationExtra(candDuration)
      }, { timeout: 120000 })
      if (r?.failed > 0 || r?.l7_error) toast.warning(r.message || '封禁未完全生效')
      else toast.success(r?.message || `已封禁 ${opt.target}`)
      void load()
      void loadCandidates()
    } finally {
      setCandBanning(false)
    }
  }

  const selectedCandSet = useMemo(() => new Set(selectedCandIps), [selectedCandIps])

  const toggleCandidate = (ip: string) => {
    setSelectedCandIps((cur) => cur.includes(ip) ? cur.filter((x) => x !== ip) : [...cur, ip])
  }

  const setCandidatesSelected = (ips: string[], checked: boolean) => {
    setSelectedCandIps((cur) => {
      const next = new Set(cur)
      ips.forEach((ip) => { if (checked) next.add(ip); else next.delete(ip) })
      return Array.from(next)
    })
  }

  const batchBanCandidates = async () => {
    const targets: string[] = []
    let skippedProtected = 0
    for (const row of candidates) {
      if (!selectedCandSet.has(row.ip)) continue
      const opt = candTargetFor(row)
      if (!opt || opt.disabled) { skippedProtected++; continue }
      if (!targets.includes(opt.target)) targets.push(opt.target)
    }
    if (!targets.length) {
      toast.warning(skippedProtected ? '所选条目均因包含登录 IP 而不可封' : '请先勾选要封禁的 IP')
      return
    }
    const durLabel = candDuration === '0' ? '永久封禁' : `封禁 ${DURATION_OPTIONS.find((o) => o.value === candDuration)?.label || ''}`
    try {
      await confirmBox({
        title: '批量封禁所选 IP / 网段',
        content: `共选择 ${targets.length} 个封禁目标（${durLabel}）。网段封禁会同时阻断段内其他地址，确认执行？`,
        okText: `封禁 ${targets.length} 个目标`,
        cancelText: '取消'
      })
    } catch {
      return
    }
    setCandBanning(true)
    let totalCreated = 0
    const failedMsgs: string[] = []
    try {
      for (let i = 0; i < targets.length; i += 100) {
        const chunk = targets.slice(i, i + 100)
        const r: any = await api.post('/firewall/blocklist', {
          addresses: chunk,
          remark: '日志分析批量封禁',
          ...durationExtra(candDuration)
        }, { timeout: 300000 })
        totalCreated += Number(r?.created || 0)
        if (Array.isArray(r?.errors)) failedMsgs.push(...r.errors)
        if (r?.l7_error) failedMsgs.push('Nginx: ' + r.l7_error)
      }
      if (failedMsgs.length) toast.warning(`已封禁 ${totalCreated} 个，部分失败：${failedMsgs.slice(0, 3).join('；')}`)
      else toast.success(`已封禁 ${totalCreated} 个目标`)
      void load()
      void loadCandidates()
    } finally {
      setCandBanning(false)
    }
  }

  const unblockCandidateBlock = async (row: BlockCandidate) => {
    if (!row.block_id) {
      void load()
      return
    }
    try {
      await confirmBox({
        title: '解除封禁 / 取消计划',
        content: `该 IP 当前被「${row.blocked_by || row.ip}」规则覆盖。确认解除该规则？若其为网段规则，段内其他被封 IP 也会一并解封。`,
        okText: '解除规则',
        cancelText: '取消'
      })
    } catch {
      return
    }
    const r: any = await api.delete(`/firewall/blocklist/${row.block_id}`)
    if (r?.l7_error) toast.warning(r.message || '解除时 Nginx 同步异常')
    else toast.success(`已解除 ${row.blocked_by || row.ip}`)
    void load()
    void loadCandidates()
  }

  const updateAutoBan = <K extends keyof BlockAutoBanConfig>(key: K, value: BlockAutoBanConfig[K]) => {
    setAutoBanCfg((prev) => prev ? { ...prev, [key]: value } : prev)
  }

  const saveAutoBan = async () => {
    if (!autoBanCfg) return
    setAutoBanSaving(true)
    try {
      const r: any = await api.put('/firewall/blocklist/autoban', autoBanCfg)
      if (r?.config) setAutoBanCfg(r.config)
      if (r?.status) setAutoBanStatus(r.status)
      toast.success(r?.message || '自动封禁策略已保存')
    } finally {
      setAutoBanSaving(false)
    }
  }

  const runAutoBanNow = async () => {
    setAutoBanScanning(true)
    try {
      const r: any = await api.post('/firewall/blocklist/autoban/run', autoBanCfg || {}, { timeout: 300000 })
      if (r?.last_error && !r?.created) toast.warning(r.message || r.last_error)
      else toast.success(r?.message || '策略扫描完成')
      void load()
      void loadAutoBan()
      void loadCandidates()
    } finally {
      setAutoBanScanning(false)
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
    statusFilter,
    setStatusFilter,
    nowServerMs,
    selectedIds,
    selectedSet,
    toggleSelect,
    setPageSelected,
    subView,
    changeSubView,
    blockOpen,
    setBlockOpen,
    inputText,
    setInputText,
    remark,
    setRemark,
    v4Scope,
    setV4Scope,
    v6Scope,
    setV6Scope,
    startMode,
    setStartMode,
    startAtLocal,
    setStartAtLocal,
    durationChoice,
    setDurationChoice,
    expiresAtLocal,
    setExpiresAtLocal,
    preview,
    saving,
    openBlock,
    submitBlock,
    editingRow,
    setEditingRow,
    editStartMode,
    setEditStartMode,
    editStartAtLocal,
    setEditStartAtLocal,
    editDurationChoice,
    setEditDurationChoice,
    editExpiresAtLocal,
    setEditExpiresAtLocal,
    editRemark,
    setEditRemark,
    editSaving,
    openScheduleEdit,
    submitScheduleEdit,
    unblock,
    batchUnblock,
    batchDeleting,
    sync,
    syncing,
    load,
    candidates,
    candSites,
    candLoading,
    candWindow,
    setCandWindow,
    candSite,
    setCandSite,
    candSort,
    setCandSort,
    candFamily,
    setCandFamily,
    candOnlyUnblocked,
    setCandOnlyUnblocked,
    candSearch,
    setCandSearch,
    candMeta,
    candPrefixMap,
    setCandPrefix,
    candDuration,
    setCandDuration,
    selectedCandIps,
    selectedCandSet,
    toggleCandidate,
    setCandidatesSelected,
    loadCandidates,
    candTargetFor,
    banCandidate,
    batchBanCandidates,
    unblockCandidateBlock,
    candBanning,
    autoBanCfg,
    autoBanStatus,
    updateAutoBan,
    autoBanSaving,
    autoBanScanning,
    saveAutoBan,
    runAutoBanNow
  }
}

export type BlocklistModel = ReturnType<typeof useBlocklistModel>
