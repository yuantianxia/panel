import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import api from '../../api'
import { toast, confirmBox } from '../../feedback'
import { authStore } from '../../app/stores/auth'
import { useStore } from '../../app/stores/react'
import { buildFindingsCsv, downloadTextFile } from './security-utils'

export interface VulnFinding {
  id: number
  scan_id?: number
  component: string
  version?: string
  kind?: string
  severity: string
  cvss?: number
  cve_ids?: string
  title?: string
  note?: string
  fix?: string
  source?: string
  ecosystem?: string
  ignored?: boolean
}

export interface ScanSummary {
  id?: number
  component_count?: number
  high_count?: number
  med_count?: number
  low_count?: number
  started_at?: string
  finished_at?: string
  status?: string
  error?: string
  step?: string
  osv_attempted?: boolean
  osv_ok?: boolean
  summary?: string
}

export interface ScanHistoryRow {
  id: number
  started_at?: string
  finished_at?: string
  status: string
  component_count: number
  high_count: number
  med_count: number
  low_count: number
  osv_attempted?: boolean
  osv_ok?: boolean
  summary?: string
  error?: string
}

export interface FixJobState {
  running: boolean
  step: string
  lines: string[]
  summary: string
  total: number
  upgraded: number
  no_fix: number
  failed: number
  finished: boolean
}

export interface AiForm {
  enabled: boolean
  preset: string
  base_url: string
  api_key: string
  model: string
  timeout_sec: number
}

export interface AutoForm {
  enabled: boolean
  freq: string
  weekday: number
  hour: number
  last_auto: string
}

export interface ConnectivityResult {
  ok: boolean
  message: string
}

export type SecuritySubTab = 'findings' | 'history' | 'settings'

export const sevOptions = [
  { label: '全部', value: '' },
  { label: '高危', value: 'high' },
  { label: '中危', value: 'medium' },
  { label: '低危', value: 'low' }
]

export const sourceFilterOptions = [
  { label: '全部来源', value: '' },
  { label: 'OSV', value: 'osv' },
  { label: 'AI', value: 'ai' }
]

export const freqOptions = [
  { label: '每天', value: 'daily' },
  { label: '每周', value: 'weekly' }
]

const weekdayNames = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']
export const weekdayOptions = weekdayNames.map((name, index) => ({ label: name, value: String(index) }))

export function useSecurityModel() {
  const auth = useStore(authStore)

  const [subTab, setSubTab] = useState<SecuritySubTab>('findings')
  const [scan, setScan] = useState<ScanSummary | null>(null)
  const [viewingScan, setViewingScan] = useState<ScanHistoryRow | null>(null)
  const [aiReady, setAiReady] = useState(true)
  const [ignoredCountFromSummary, setIgnoredCountFromSummary] = useState(0)
  const [loaded, setLoaded] = useState(false)

  // Raw findings (fetched with ignored=1 so switching filters is instant and counts are always exact)
  const [allRows, setAllRows] = useState<VulnFinding[]>([])
  const [historyRows, setHistoryRows] = useState<ScanHistoryRow[]>([])
  const [loadingRows, setLoadingRows] = useState(false)

  // Filters & selection
  const [search, setSearch] = useState('')
  const [sevFilter, setSevFilter] = useState('')
  const [kindFilter, setKindFilter] = useState('')
  const [sourceFilter, setSourceFilter] = useState('')
  const [showIgnored, setShowIgnored] = useState(false)
  const [selectedIds, setSelectedIds] = useState<number[]>([])
  const [batchUpdating, setBatchUpdating] = useState(false)

  // Detail drawer
  const [detailOpen, setDetailOpen] = useState(false)
  const [detail, setDetail] = useState<VulnFinding | null>(null)

  // Scan polling
  const [scanning, setScanning] = useState(false)
  const [scanStep, setScanStep] = useState('')
  const pollTimer = useRef<number | null>(null)
  const scanGen = useRef(0)
  const mounted = useRef(true)
  const stopPoll = () => {
    if (pollTimer.current) { window.clearInterval(pollTimer.current); pollTimer.current = null }
  }

  // Fix job polling
  const [fixOpen, setFixOpen] = useState(false)
  const [fixJob, setFixJob] = useState<FixJobState>({
    running: false, step: '', lines: [], summary: '', total: 0, upgraded: 0, no_fix: 0, failed: 0, finished: false
  })
  const fixTimer = useRef<number | null>(null)
  const stopFixPoll = () => {
    if (fixTimer.current) { window.clearInterval(fixTimer.current); fixTimer.current = null }
  }

  // Admin settings
  const [presets, setPresets] = useState<any[]>([])
  const [aiMasked, setAiMasked] = useState('')
  const [aiForm, setAiForm] = useState<AiForm>({ enabled: false, preset: 'custom', base_url: '', api_key: '', model: '', timeout_sec: 120 })
  const [autoForm, setAutoForm] = useState<AutoForm>({ enabled: false, freq: 'daily', weekday: 0, hour: 3, last_auto: '' })
  const [savingCfg, setSavingCfg] = useState(false)
  const [testingAI, setTestingAI] = useState(false)
  const [testingOSV, setTestingOSV] = useState(false)
  const [aiTestResult, setAiTestResult] = useState<ConnectivityResult | null>(null)
  const [osvTestResult, setOsvTestResult] = useState<ConnectivityResult | null>(null)

  const updateAiForm = (key: keyof AiForm, value: string | number | boolean) => {
    setAiForm((current) => ({ ...current, [key]: value }))
  }
  const updateAutoForm = (key: keyof AutoForm, value: string | number | boolean) => {
    setAutoForm((current) => ({ ...current, [key]: value }))
  }

  const loadFindings = useCallback(async (scanId?: number) => {
    setLoadingRows(true)
    try {
      const d: any = await api.get('/vulnscan/findings', {
        params: { scan_id: scanId || undefined, ignored: 1 }
      })
      if (!mounted.current) return
      setAllRows(Array.isArray(d.rows) ? d.rows : [])
      setSelectedIds([])
    } finally {
      if (mounted.current) setLoadingRows(false)
    }
  }, [])

  const loadHistory = useCallback(async () => {
    try {
      const d: any = await api.get('/vulnscan/history')
      if (mounted.current) setHistoryRows(Array.isArray(d.rows) ? d.rows : [])
    } catch { /* silent */ }
  }, [])

  const viewingScanRef = useRef<ScanHistoryRow | null>(null)
  useEffect(() => {
    viewingScanRef.current = viewingScan
  }, [viewingScan])

  const pollStatusRef = useRef<(silent?: boolean) => Promise<void>>(async () => {})

  const loadSummary = useCallback(async () => {
    try {
      const d: any = await api.get('/vulnscan/summary')
      if (!mounted.current) return
      setScan(d.scan || null)
      setAiReady(!!d.ai_ready)
      setIgnoredCountFromSummary(Number(d.ignored_count || 0))
      setLoaded(true)
      if (d.scan && d.scan.status === 'running' && !pollTimer.current) {
        setScanning(true)
        setScanStep(d.scan.step || '')
        pollTimer.current = window.setInterval(() => void pollStatusRef.current(), 2000)
      }
    } catch {
      if (mounted.current) setLoaded(true)
    }
  }, [])

  const pollStatus = useCallback(async (silent = false) => {
    try {
      const d: any = await api.get('/vulnscan/status')
      if (!mounted.current) return
      if (d.status === 'running') {
        setScanning(true)
        setScanStep(d.step || '')
        return
      }
      stopPoll()
      setScanning(false)
      setScanStep('')
      if (silent) return
      if (d.status === 'failed') toast.error('扫描失败：' + (d.error || '未知原因'))
      else if (d.status === 'done') toast.success('扫描完成')
      void loadSummary()
      void loadFindings(viewingScanRef.current?.id)
      void loadHistory()
    } catch { /* keep polling */ }
  }, [loadSummary, loadFindings, loadHistory])

  useEffect(() => {
    pollStatusRef.current = pollStatus
  }, [pollStatus])

  const loadAll = useCallback(() => {
    void loadSummary()
    void loadFindings(viewingScanRef.current?.id)
    void loadHistory()
  }, [loadSummary, loadFindings, loadHistory])

  const runScan = async () => {
    try {
      await api.post('/vulnscan/run')
    } catch {
      return
    }
    if (!mounted.current) return
    setViewingScan(null)
    setScanning(true)
    setScanStep('排队中')
    if (!pollTimer.current) pollTimer.current = window.setInterval(() => void pollStatus(), 2000)
  }

  const viewHistoryScan = (row: ScanHistoryRow) => {
    setViewingScan(row)
    setSubTab('findings')
    void loadFindings(row.id)
  }

  const backToLatestScan = () => {
    setViewingScan(null)
    void loadFindings(undefined)
  }

  // Derived filtered findings & counts
  const activeScan: ScanSummary | null = viewingScan || scan

  const ignoredCount = useMemo(() => {
    if (allRows.length > 0) return allRows.filter((r) => r.ignored).length
    return ignoredCountFromSummary
  }, [allRows, ignoredCountFromSummary])

  const filteredRows = useMemo(() => {
    const q = search.trim().toLowerCase()
    return allRows.filter((row) => {
      if (!showIgnored && row.ignored) return false
      if (sevFilter && row.severity !== sevFilter) return false
      if (kindFilter && row.kind !== kindFilter) return false
      if (sourceFilter && row.source !== sourceFilter) return false
      if (!q) return true
      return (
        row.component.toLowerCase().includes(q) ||
        (row.version || '').toLowerCase().includes(q) ||
        (row.cve_ids || '').toLowerCase().includes(q) ||
        (row.title || '').toLowerCase().includes(q) ||
        (row.note || '').toLowerCase().includes(q)
      )
    })
  }, [allRows, showIgnored, sevFilter, kindFilter, sourceFilter, search])

  const availableKinds = useMemo(() => {
    const set = new Set<string>()
    for (const r of allRows) {
      if (r.kind) set.add(r.kind)
    }
    return Array.from(set)
  }, [allRows])

  const filteredFixableComponents = useMemo(() => {
    const seen = new Set<string>()
    const out: string[] = []
    for (const row of filteredRows) {
      if (row.kind === 'system_pkg' && !row.ignored && !seen.has(row.component)) {
        seen.add(row.component)
        out.push(row.component)
      }
    }
    return out
  }, [filteredRows])

  const selectedSet = useMemo(() => new Set(selectedIds), [selectedIds])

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
  const clearSelection = () => setSelectedIds([])

  const selectedFixableComponents = useMemo(() => {
    const seen = new Set<string>()
    const out: string[] = []
    for (const row of allRows) {
      if (selectedSet.has(row.id) && row.kind === 'system_pkg' && !seen.has(row.component)) {
        seen.add(row.component)
        out.push(row.component)
      }
    }
    return out
  }, [allRows, selectedSet])

  const toggleIgnore = async (row: VulnFinding) => {
    const nextIgnored = !row.ignored
    try {
      await api.post(`/vulnscan/findings/${row.id}/ignore`, { ignored: nextIgnored })
      toast.success(nextIgnored ? '已忽略' : '已恢复')
      setAllRows((cur) => cur.map((r) => (r.id === row.id ? { ...r, ignored: nextIgnored } : r)))
      setDetail((cur) => (cur && cur.id === row.id ? { ...cur, ignored: nextIgnored } : cur))
    } catch { /* interceptor handles error */ }
  }

  const batchIgnore = async (ignored: boolean) => {
    if (!selectedIds.length) return
    setBatchUpdating(true)
    try {
      await api.post('/vulnscan/findings/batch-ignore', { ids: selectedIds, ignored })
      toast.success(ignored ? `已批量忽略 ${selectedIds.length} 条` : `已批量恢复 ${selectedIds.length} 条`)
      const targetSet = new Set(selectedIds)
      setAllRows((cur) => cur.map((r) => (targetSet.has(r.id) ? { ...r, ignored } : r)))
      setSelectedIds([])
    } finally {
      setBatchUpdating(false)
    }
  }

  const openDetail = (row: VulnFinding) => {
    setDetail(row)
    setDetailOpen(true)
  }

  const exportCsv = () => {
    downloadTextFile(buildFindingsCsv(filteredRows), `clupanel-vulnscan-${Date.now()}.csv`, 'text/csv;charset=utf-8')
    toast.success(`已导出 ${filteredRows.length} 条发现（CSV）`)
  }

  const exportJson = () => {
    downloadTextFile(JSON.stringify(filteredRows, null, 2), `clupanel-vulnscan-${Date.now()}.json`, 'application/json')
    toast.success(`已导出 ${filteredRows.length} 条发现（JSON）`)
  }

  const loadCfg = useCallback(async () => {
    try {
      const d: any = await api.get('/vulnscan/config')
      if (!mounted.current) return
      setPresets(d.presets || [])
      setAiForm({
        enabled: !!d.ai?.enabled, preset: d.ai?.preset || 'custom', base_url: d.ai?.base_url || '',
        api_key: '', model: d.ai?.model || '', timeout_sec: d.ai?.timeout_sec || 120
      })
      setAiMasked(d.ai?.api_key_masked || '')
      setAutoForm({
        enabled: !!d.auto?.enabled, freq: d.auto?.freq || 'daily', weekday: d.auto?.weekday ?? 0,
        hour: d.auto?.hour ?? 3, last_auto: d.auto?.last_auto || ''
      })
    } catch { /* non-admin */ }
  }, [])

  const applyPreset = (nextPreset: string) => {
    setAiForm((current) => {
      const p = presets.find((x: any) => x.key === nextPreset)
      if (p && nextPreset !== 'custom') {
        return { ...current, preset: nextPreset, base_url: p.base_url, model: current.model || p.model }
      }
      return { ...current, preset: nextPreset }
    })
  }

  const saveCfg = async () => {
    setSavingCfg(true)
    try {
      const payload: any = { auto: { ...autoForm }, ai: { ...aiForm } }
      if (!aiForm.api_key) delete payload.ai.api_key
      await api.put('/vulnscan/config', payload)
      toast.success('设置已保存')
      void loadCfg()
      void loadSummary()
    } catch { /* handled */ } finally {
      setSavingCfg(false)
    }
  }

  const testAI = async () => {
    setTestingAI(true)
    setAiTestResult(null)
    try {
      const body: any = { preset: aiForm.preset, base_url: aiForm.base_url, model: aiForm.model }
      if (aiForm.api_key) body.api_key = aiForm.api_key
      const d: any = await api.post('/vulnscan/ai/test', body)
      const msg = `AI 连接正常（模型 ${d.model}）`
      setAiTestResult({ ok: true, message: msg })
      toast.success(msg)
    } catch (err: any) {
      setAiTestResult({ ok: false, message: err?.message || 'AI 连接失败，请检查 Base URL / Key / 额度' })
    } finally {
      setTestingAI(false)
    }
  }

  const testOSV = async () => {
    setTestingOSV(true)
    setOsvTestResult(null)
    try {
      const d: any = await api.post('/vulnscan/osv/test', {})
      const msg = `OSV 数据源连通正常（${d.latency_ms}ms）`
      setOsvTestResult({ ok: true, message: msg })
      toast.success(msg)
    } catch (err: any) {
      setOsvTestResult({ ok: false, message: err?.message || 'OSV 数据源不可达，请检查服务器外网连通性' })
    } finally {
      setTestingOSV(false)
    }
  }

  const pollFix = useCallback(async (silent = false) => {
    try {
      const d: any = await api.get('/vulnscan/fix/status')
      if (!mounted.current) return
      const finished = !d.running && (d.lines || []).length > 0
      setFixJob({
        running: !!d.running,
        step: d.step || '',
        lines: d.lines || [],
        summary: d.summary || '',
        total: d.total || 0,
        upgraded: d.upgraded || 0,
        no_fix: d.no_fix || 0,
        failed: d.failed || 0,
        finished
      })
      if (finished) {
        stopFixPoll()
        if (!silent) {
          if (d.failed > 0) toast.warning('升级部分完成，存在失败组件，详情见日志')
          else if (d.total > 0) toast.success('升级任务已完成')
        }
      }
    } catch { /* keep polling */ }
  }, [])

  const confirmFix = async (components: string[]) => {
    const targets = Array.from(new Set(components.map((c) => c.trim()).filter(Boolean)))
    if (!targets.length) {
      toast.warning('当前没有可自动升级的系统包组件')
      return
    }
    setFixOpen(false)
    const preview = targets.length <= 4
      ? `组件「${targets.join('、')}」`
      : `${targets.length} 个系统包（${targets.slice(0, 3).join('、')} 等）`
    try {
      await confirmBox({
        title: '确认一键升级',
        content: `将对${preview}执行系统包管理器（apt / dnf）自动升级，全程可能持续数分钟。内核类组件升级后需重启生效；若组件已是发行版仓库最新版本，将标记为「无修复版本」。`,
        okText: `升级 ${targets.length} 个系统包`,
        cancelText: '取消',
        danger: true
      })
    } catch (e) {
      if (e !== 'cancel') toast.error('无法打开确认弹窗: ' + ((e as any)?.message || e))
      return
    }
    try {
      await api.post('/vulnscan/fix', { components: targets })
    } catch { return }
    if (!mounted.current) return
    setFixOpen(true)
    setFixJob({ running: true, step: '启动升级任务…', lines: [], summary: '', total: targets.length, upgraded: 0, no_fix: 0, failed: 0, finished: false })
    stopFixPoll()
    fixTimer.current = window.setInterval(() => void pollFix(), 2000)
  }

  const openFixLog = async () => {
    setFixOpen(true)
    await pollFix(true)
  }

  const jumpToSeverity = (sev: string) => {
    setSevFilter((cur) => (cur === sev ? '' : sev))
    setSubTab('findings')
  }

  const jumpToSettings = () => {
    if (auth.role === 'admin') setSubTab('settings')
  }

  useEffect(() => {
    mounted.current = true
    const timer = window.setTimeout(() => {
      loadAll()
      void pollStatus(true)
      if (auth.role === 'admin') void loadCfg()
    }, 0)
    return () => {
      mounted.current = false
      // eslint-disable-next-line react-hooks/exhaustive-deps
      scanGen.current++
      window.clearTimeout(timer)
      stopPoll()
      stopFixPoll()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  return {
    auth,
    subTab,
    setSubTab,
    scan,
    viewingScan,
    activeScan,
    viewHistoryScan,
    backToLatestScan,
    aiReady,
    ignoredCount,
    loaded,
    allRows,
    filteredRows,
    historyRows,
    loadingRows,
    // filters
    search,
    setSearch,
    sevFilter,
    setSevFilter,
    kindFilter,
    setKindFilter,
    sourceFilter,
    setSourceFilter,
    availableKinds,
    showIgnored,
    setShowIgnored,
    jumpToSeverity,
    jumpToSettings,
    // selection & batch
    selectedIds,
    selectedSet,
    toggleSelect,
    setPageSelected,
    clearSelection,
    batchIgnore,
    batchUpdating,
    selectedFixableComponents,
    filteredFixableComponents,
    // detail & export
    detailOpen,
    setDetailOpen,
    detail,
    openDetail,
    toggleIgnore,
    exportCsv,
    exportJson,
    // scan lifecycle
    scanning,
    scanStep,
    runScan,
    loadAll,
    // settings
    presets,
    aiMasked,
    aiForm,
    autoForm,
    updateAiForm,
    updateAutoForm,
    applyPreset,
    saveCfg,
    savingCfg,
    testAI,
    testingAI,
    testOSV,
    testingOSV,
    aiTestResult,
    osvTestResult,
    // fix job
    fixOpen,
    setFixOpen,
    fixJob,
    confirmFix,
    openFixLog
  }
}

export type SecurityModel = ReturnType<typeof useSecurityModel>
