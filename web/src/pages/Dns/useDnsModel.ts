import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import api from '../../api'
import { confirmBox, toast } from '../../feedback'
import {
  CAA_EXAMPLE, CDN_CRED_GROUPS, REC_TYPES, RECORDS_CACHE_TTL, TYPE_META, ZONES_CACHE_TTL,
  extractErrorMessage, formatDuration, fullRecordName, nonEmptyFields, shortProviderName, splitRecordValue, subFromName,
  validateRecordForm
} from './dns-utils'
import type {
  AccountForm, AccountTestBanner, BatchResult, CDNStatus, ContextSnapshot, DNSAccount, DNSLog, DNSProvider, DNSRecord,
  DNSZone, DnsTab, ImportItem, ImportMode, ImportResult, LogStats, RecordFormValues
} from './dns-utils'

export * from './dns-utils'

const LOG_PAGE_SIZE = 50
const emptyAccount = (): AccountForm => ({ id: 0, name: '', provider: 'aliyun', fields: {} })
const emptyRecord = (type = 'A'): RecordFormValues => ({ id: '', sub: '', type, value: '', ttl: 600, priority: 10, weight: 5, port: 5060 })

interface CachedList<T> { items: T[]; at: number }
interface BatchSnapshot extends ContextSnapshot { rows: DNSRecord[] }
interface ImportSource { ctx: ContextSnapshot; mode: ImportMode; text: string }

function normalizeZones(raw: unknown): DNSZone[] {
  if (!Array.isArray(raw)) return []
  return raw.map((item) => {
    if (typeof item === 'string') return { id: item, name: item }
    const obj = item as { id?: string; name?: string }
    const name = obj.name || obj.id || ''
    return { id: obj.id || name, name }
  }).filter((zone) => zone.name)
}

function isCompleteRecord(value: unknown): value is DNSRecord {
  if (!value || typeof value !== 'object') return false
  const row = value as Partial<DNSRecord>
  return row.id != null && String(row.id) !== '' && !!row.name && !!row.type && typeof row.value === 'string'
}

export function useDnsModel() {
  const [tab, setTabState] = useState<DnsTab>('records')
  const [providers, setProviders] = useState<DNSProvider[]>([])
  const [accounts, setAccounts] = useState<DNSAccount[]>([])
  const [accLoading, setAccLoading] = useState(false)
  const [sidebarQuery, setSidebarQuery] = useState('')

  const [activeAccountId, setActiveAccountIdState] = useState('')
  const [activeZone, setActiveZoneState] = useState('')
  const [zones, setZonesState] = useState<DNSZone[]>([])
  const [zoneLoading, setZoneLoading] = useState(false)
  const [records, setRecordsState] = useState<DNSRecord[]>([])
  const [recLoading, setRecLoading] = useState(false)

  const [recordSearch, setRecordSearchState] = useState('')
  const [typeFilter, setTypeFilterState] = useState('')
  const [pageSize, setPageSizeState] = useState(25)
  const [selectedIds, setSelectedIds] = useState<string[]>([])

  const [testingId, setTestingId] = useState<number | null>(null)
  const [accDlg, setAccDlg] = useState(false)
  const [accSaving, setAccSaving] = useState(false)
  const [accTesting, setAccTesting] = useState(false)
  const [accForm, setAccForm] = useState<AccountForm>(emptyAccount)
  const [accTestResult, setAccTestResult] = useState<AccountTestBanner | null>(null)

  const [recDlg, setRecDlg] = useState(false)
  const [recSaving, setRecSaving] = useState(false)
  const [recForm, setRecForm] = useState<RecordFormValues>(() => emptyRecord())
  const [recTarget, setRecTarget] = useState<ContextSnapshot | null>(null)

  const [selectedBatchCount, setSelectedBatchCount] = useState(0)
  const [batchTtlDlg, setBatchTtlDlg] = useState(false)
  const [batchTtl, setBatchTtl] = useState(600)
  const [batchBusy, setBatchBusy] = useState(false)

  const [impDlg, setImpDlg] = useState(false)
  const [impText, setImpTextState] = useState('')
  const [impMode, setImpModeState] = useState<ImportMode>('upsert')
  const [impStage, setImpStage] = useState<'precheck' | 'import' | null>(null)
  const [impPreview, setImpPreview] = useState<ImportResult | null>(null)
  const [impResult, setImpResult] = useState<ImportResult | null>(null)
  const [impOnlyFailed, setImpOnlyFailed] = useState(false)
  const [impTarget, setImpTarget] = useState<ContextSnapshot | null>(null)

  const [logStats, setLogStats] = useState<LogStats>({ total: 0, success: 0, failed: 0, skipped: 0 })
  const [logs, setLogs] = useState<DNSLog[]>([])
  const [logTotal, setLogTotal] = useState(0)
  const [logLoading, setLogLoading] = useState(false)
  const [logPage, setLogPage] = useState(1)
  const [logStatus, setLogStatusState] = useState('')
  const [logAction, setLogActionState] = useState('')
  const [logKeyword, setLogKeywordState] = useState('')
  const [debouncedLogKeyword, setDebouncedLogKeyword] = useState('')

  const [cdnDlg, setCdnDlg] = useState(false)
  const [cdnStatus, setCdnStatus] = useState<CDNStatus>({})
  const [cdnForm, setCdnForm] = useState<Record<string, Record<string, string>>>({})
  const [cdnKeySaving, setCdnKeySaving] = useState('')
  const [ipFilling, setIpFilling] = useState(false)

  // ---- 缓存与并发控制：全部放在 hook 实例内，避免跨测试/跨账户泄漏 ----
  const zonesCache = useRef(new Map<string, CachedList<DNSZone>>())
  const recordsCache = useRef(new Map<string, CachedList<DNSRecord>>())
  const zonesInflight = useRef(new Map<string, Promise<DNSZone[]>>())
  const recordsInflight = useRef(new Map<string, Promise<DNSRecord[]>>())
  const zonesKeyGen = useRef(new Map<string, number>())
  const recordsKeyGen = useRef(new Map<string, number>())

  const activeAccountIdRef = useRef('')
  const activeZoneRef = useRef('')
  const tabRef = useRef<DnsTab>('records')
  const recordsRef = useRef<DNSRecord[]>([])
  const zonesRef = useRef<DNSZone[]>([])
  const impCtxRef = useRef<ContextSnapshot | null>(null)
  const impTextRef = useRef('')
  const impModeRef = useRef<ImportMode>('upsert')
  const impBusyRef = useRef(false)
  const lastImportRef = useRef<ImportSource | null>(null)
  const recCtxRef = useRef<ContextSnapshot | null>(null)
  const batchCtxRef = useRef<BatchSnapshot | null>(null)
  const logsLoadedRef = useRef(false)
  const logsSeqRef = useRef(0)
  const logFilterRef = useRef({ page: 1, status: '', action: '', keyword: '' })
  const bootedRef = useRef(false)

  const recordCacheKey = (accountId: string, zone: string) => `${accountId}:${zone}`

  const commitRecords = (items: DNSRecord[]) => {
    recordsRef.current = items
    setRecordsState(items)
  }
  const commitZones = (items: DNSZone[]) => {
    zonesRef.current = items
    setZonesState(items)
  }

  const bumpRecordKeyGen = (accountId: string, zone: string) => {
    const key = recordCacheKey(accountId, zone)
    recordsKeyGen.current.set(key, (recordsKeyGen.current.get(key) || 0) + 1)
  }

  /** 本地更新记录缓存与当前可见列表（不触发全量拉取） */
  const applyLocalRecords = (accountId: string, zone: string, mutate: (items: DNSRecord[]) => DNSRecord[]) => {
    const key = recordCacheKey(accountId, zone)
    const cached = recordsCache.current.get(key)
    if (cached) recordsCache.current.set(key, { ...cached, items: mutate(cached.items) })
    if (activeAccountIdRef.current === accountId && activeZoneRef.current === zone) {
      const next = mutate(recordsRef.current)
      commitRecords(next)
      if (!cached) recordsCache.current.set(key, { items: next, at: Date.now() })
    }
  }

  const clearAccountCache = (accountId: string) => {
    zonesCache.current.delete(accountId)
    zonesKeyGen.current.set(accountId, (zonesKeyGen.current.get(accountId) || 0) + 1)
    const prefix = `${accountId}:`
    for (const key of recordsCache.current.keys()) {
      if (key.startsWith(prefix)) {
        recordsCache.current.delete(key)
        recordsKeyGen.current.set(key, (recordsKeyGen.current.get(key) || 0) + 1)
      }
    }
  }

  const providerName = useCallback((id: string) => providers.find((provider) => provider.id === id)?.name || id, [providers])
  const typesForAccount = useCallback((accountId: string) => {
    const providerId = accounts.find((account) => String(account.id) === String(accountId))?.provider || ''
    const types = providers.find((provider) => provider.id === providerId)?.types
    return types?.length ? types : REC_TYPES
  }, [accounts, providers])

  const curTypes = useMemo(() => typesForAccount(activeAccountId), [typesForAccount, activeAccountId])
  const recDialogTypes = useMemo(() => {
    const types = typesForAccount(recTarget?.accountId || activeAccountId)
    return recForm.type && !types.includes(recForm.type) ? [...types, recForm.type] : types
  }, [typesForAccount, recTarget, activeAccountId, recForm.type])
  const currentAccount = useMemo(() => accounts.find((account) => String(account.id) === activeAccountId), [accounts, activeAccountId])
  const recProvider = useMemo(() => {
    const providerId = currentAccount?.provider
    return providers.find((provider) => provider.id === providerId)
  }, [currentAccount, providers])
  const curProvider = useMemo(() => providers.find((provider) => provider.id === accForm.provider), [providers, accForm.provider])

  const recFullName = useMemo(() => fullRecordName(recForm.sub, recTarget?.zone || activeZone), [recForm.sub, recTarget, activeZone])
  const recValueHint = TYPE_META[recForm.type]?.hint || '记录值'
  const recSubPlaceholder = TYPE_META[recForm.type]?.sub || '留空或 @ 表示根域名；如 www、api'

  // ---- 主域名与记录加载（缓存 + in-flight 去重 + 代次/上下文双重防串台） ----
  const loadRecords = async (options?: { accountId?: string; zone?: string; force?: boolean; silent?: boolean }): Promise<DNSRecord[]> => {
    const accountId = String(options?.accountId ?? activeAccountIdRef.current)
    const zone = options?.zone ?? activeZoneRef.current
    const force = !!options?.force
    const silent = !!options?.silent
    if (!accountId || !zone) return []
    const key = recordCacheKey(accountId, zone)
    const isCurrent = () => activeAccountIdRef.current === accountId && activeZoneRef.current === zone

    if (!force) {
      const cached = recordsCache.current.get(key)
      if (cached && Date.now() - cached.at < RECORDS_CACHE_TTL) {
        if (isCurrent()) {
          commitRecords(cached.items)
          setRecLoading(false)
        }
        return cached.items
      }
      const pending = recordsInflight.current.get(key)
      if (pending) {
        const items = await pending
        if (isCurrent()) commitRecords(items)
        return items
      }
    }

    const gen = (recordsKeyGen.current.get(key) || 0) + 1
    recordsKeyGen.current.set(key, gen)
    if (isCurrent() && !silent) setRecLoading(true)

    const params: Record<string, string | number> = { zone }
    if (force) params.refresh = 1
    const holder: { request?: Promise<DNSRecord[]> } = {}
    const request = (async () => {
      try {
        const data = (await api.get(`/dns/accounts/${accountId}/records`, { params, timeout: 60000 }) || []) as DNSRecord[]
        const items = Array.isArray(data) ? data : []
        if (recordsKeyGen.current.get(key) === gen) {
          recordsCache.current.set(key, { items, at: Date.now() })
          if (isCurrent()) commitRecords(items)
        }
        return items
      } catch {
        if (recordsKeyGen.current.get(key) === gen && isCurrent() && recordsRef.current.length === 0) {
          commitRecords([])
        }
        return []
      } finally {
        if (recordsInflight.current.get(key) === holder.request) recordsInflight.current.delete(key)
        if (recordsKeyGen.current.get(key) === gen && isCurrent()) setRecLoading(false)
      }
    })()
    holder.request = request
    recordsInflight.current.set(key, request)
    return request
  }

  const selectZone = async (zoneName: string, options?: { force?: boolean }): Promise<DNSRecord[]> => {
    const accountId = activeAccountIdRef.current
    if (!accountId || !zoneName) return []
    // 显式切换域名即作废旧代次请求，防止离开又切回缓存命中后旧 force 请求迟到回填
    bumpRecordKeyGen(accountId, zoneName)
    activeZoneRef.current = zoneName
    setActiveZoneState(zoneName)
    setSelectedIds([])
    if (options?.force || !recordsCache.current.has(recordCacheKey(accountId, zoneName))) {
      commitRecords([])
    }
    return loadRecords({ accountId, zone: zoneName, force: options?.force })
  }

  const loadZones = async (accountIdArg?: string, options?: { force?: boolean; selectFirst?: boolean }): Promise<DNSZone[]> => {
    const accountId = String(accountIdArg || activeAccountIdRef.current)
    if (!accountId) return []
    const force = !!options?.force
    const applyToView = async (items: DNSZone[]) => {
      if (activeAccountIdRef.current !== accountId) return
      commitZones(items)
      const currentZone = activeZoneRef.current
      const nextZone = !options?.selectFirst && currentZone && items.some((z) => z.name === currentZone)
        ? currentZone
        : items[0]?.name || ''
      if (!nextZone) {
        activeZoneRef.current = ''
        setActiveZoneState('')
        setSelectedIds([])
        commitRecords([])
      } else if (nextZone !== activeZoneRef.current || options?.selectFirst) {
        await selectZone(nextZone)
      }
    }

    if (!force) {
      const cached = zonesCache.current.get(accountId)
      if (cached && Date.now() - cached.at < ZONES_CACHE_TTL) {
        await applyToView(cached.items)
        return cached.items
      }
      const pending = zonesInflight.current.get(accountId)
      if (pending) {
        const items = await pending
        await applyToView(items)
        return items
      }
    }

    const gen = (zonesKeyGen.current.get(accountId) || 0) + 1
    zonesKeyGen.current.set(accountId, gen)
    if (activeAccountIdRef.current === accountId && zonesRef.current.length === 0) setZoneLoading(true)
    const config: { timeout: number; params?: { refresh: number } } = { timeout: 60000 }
    if (force) config.params = { refresh: 1 }

    const holder: { request?: Promise<DNSZone[]> } = {}
    const request = (async () => {
      try {
        const items = normalizeZones(await api.get(`/dns/accounts/${accountId}/zones`, config))
        if (zonesKeyGen.current.get(accountId) === gen) {
          zonesCache.current.set(accountId, { items, at: Date.now() })
          await applyToView(items)
        }
        return items
      } catch {
        if (zonesKeyGen.current.get(accountId) === gen && activeAccountIdRef.current === accountId && zonesRef.current.length === 0) {
          commitZones([])
        }
        return []
      } finally {
        if (zonesInflight.current.get(accountId) === holder.request) zonesInflight.current.delete(accountId)
        if (activeAccountIdRef.current === accountId) setZoneLoading(false)
      }
    })()
    holder.request = request
    zonesInflight.current.set(accountId, request)
    return request
  }

  const clearAccountSelection = () => {
    activeAccountIdRef.current = ''
    activeZoneRef.current = ''
    setActiveAccountIdState('')
    setActiveZoneState('')
    setSelectedIds([])
    commitZones([])
    commitRecords([])
    setZoneLoading(false)
    setRecLoading(false)
  }

  const selectAccount = async (accountIdArg: string | number, options?: { force?: boolean; selectFirst?: boolean }): Promise<DNSZone[]> => {
    const accountId = String(accountIdArg || '')
    if (!accountId) { clearAccountSelection(); return [] }
    const changed = activeAccountIdRef.current !== accountId
    if (changed) {
      activeAccountIdRef.current = accountId
      activeZoneRef.current = ''
      setActiveAccountIdState(accountId)
      setActiveZoneState('')
      setSelectedIds([])
      commitRecords([])
      commitZones([])
    }
    if (options?.force) {
      clearAccountCache(accountId)
      return loadZones(accountId, { force: true, selectFirst: options.selectFirst })
    }
    const cached = zonesCache.current.get(accountId)
    if (cached) {
      commitZones(cached.items)
      const currentZone = activeZoneRef.current
      const nextZone = !options?.selectFirst && currentZone && cached.items.some((z) => z.name === currentZone)
        ? currentZone
        : cached.items[0]?.name || ''
      if (!nextZone) {
        activeZoneRef.current = ''
        setActiveZoneState('')
        commitRecords([])
      } else {
        await selectZone(nextZone)
      }
      if (Date.now() - cached.at >= ZONES_CACHE_TTL) {
        void loadZones(accountId, { force: true })
      }
      return cached.items
    }
    commitZones([])
    return loadZones(accountId, { selectFirst: options?.selectFirst })
  }

  const refreshZones = () => loadZones(activeAccountIdRef.current, { force: true })
  const refreshRecords = () => loadRecords({ force: true })

  const loadAccounts = async (): Promise<DNSAccount[]> => {
    setAccLoading(true)
    try {
      const list = (await api.get('/dns/accounts') || []) as DNSAccount[]
      setAccounts(list)
      return list
    } catch {
      return []
    } finally {
      setAccLoading(false)
    }
  }
  const loadProviders = async () => {
    try {
      const list = (await api.get('/dns/providers') || []) as DNSProvider[]
      setProviders(list)
    } catch {
      setProviders([])
    }
  }

  // ---- Tab ----
  const setTab = (next: DnsTab) => {
    tabRef.current = next
    setTabState(next)
  }

  // ---- 账户抽屉与连接测试 ----
  const openAddAccount = () => {
    const defaultProvider = providers.find((p) => p.id === 'aliyun' && p.supported) || providers.find((p) => p.supported) || providers[0]
    const firstSupported = defaultProvider?.id || 'aliyun'
    setAccForm({ id: 0, name: defaultProvider?.name || '', provider: firstSupported, fields: {} })
    setAccTestResult(null)
    setAccDlg(true)
  }

  const openEditAccount = (row: DNSAccount) => {
    setAccForm({ id: row.id, name: row.name, provider: row.provider, fields: {} })
    setAccTestResult(null)
    setAccDlg(true)
  }

  const updateAccount = <K extends keyof AccountForm>(key: K, value: AccountForm[K]) => {
    setAccForm((current) => ({ ...current, [key]: value }))
    setAccTestResult(null)
  }

  const selectProviderInDrawer = (providerId: string) => {
    const provider = providers.find((p) => p.id === providerId)
    setAccForm((current) => ({
      ...current,
      provider: providerId,
      name: !current.name || providers.some((p) => p.name === current.name) ? (provider?.name || current.name) : current.name,
      fields: {}
    }))
    setAccTestResult(null)
  }

  const updateAccountField = (key: string, value: string) => {
    setAccForm((current) => ({ ...current, fields: { ...current.fields, [key]: value } }))
    setAccTestResult(null)
  }

  const applyTestZonesCache = (accountId: string, names: string[]) => {
    const items = names.map((name) => ({ id: name, name }))
    zonesKeyGen.current.set(accountId, (zonesKeyGen.current.get(accountId) || 0) + 1)
    zonesCache.current.set(accountId, { items, at: Date.now() })
    zonesInflight.current.delete(accountId)
    if (activeAccountIdRef.current === accountId) {
      commitZones(items)
      if (!activeZoneRef.current || !items.some((z) => z.name === activeZoneRef.current)) {
        if (items[0]) void selectZone(items[0].name)
      }
    }
    return items
  }

  const testAccount = async (row: DNSAccount) => {
    if (testingId != null) return
    setTestingId(row.id)
    const start = performance.now()
    try {
      const result = await api.post(`/dns/accounts/${row.id}/test`, {}, { timeout: 60000 }) as { count?: number; zones?: string[] }
      const zones = Array.isArray(result?.zones) ? result.zones : []
      const count = result?.count ?? zones.length
      if (zones.length) applyTestZonesCache(String(row.id), zones)
      toast.success(`连接成功（${formatDuration(performance.now() - start)}），发现 ${count} 个主域名`)
      return result
    } catch {
      // 拦截器已提示错误
      return null
    } finally {
      setTestingId(null)
    }
  }

  const testAccountDraft = async () => {
    if (!accForm.name.trim() && !accForm.id) { /* 名称不影响连接测试，允许仅测凭据 */ }
    if (!accForm.provider) return toast.warning('请选择服务商')
    const fields = nonEmptyFields(accForm.fields)
    if (!accForm.id) {
      const missing = (curProvider?.fields || []).find((f) => f.required && !fields[f.key])
      if (missing) {
        toast.warning(`请填写 ${missing.label}`)
        return
      }
    }
    setAccTesting(true)
    setAccTestResult(null)
    const start = performance.now()
    try {
      const body: Record<string, unknown> = { provider: accForm.provider }
      if (accForm.id) body.id = accForm.id
      if (Object.keys(fields).length) body.fields = fields
      const result = await api.post('/dns/accounts/test', body, { timeout: 60000 }) as { count?: number; zones?: string[] }
      const zones = Array.isArray(result?.zones) ? result.zones : []
      const count = result?.count ?? zones.length
      const elapsedMs = Math.max(1, Math.round(performance.now() - start))
      setAccTestResult({ status: 'success', count, zones, elapsedMs })
      if (accForm.id && zones.length) applyTestZonesCache(String(accForm.id), zones)
    } catch (error) {
      setAccTestResult({ status: 'error', message: extractErrorMessage(error, '连接测试失败，请检查凭据与网络') })
    } finally {
      setAccTesting(false)
    }
  }

  const saveAccount = async (): Promise<boolean> => {
    const name = accForm.name.trim()
    if (!name) { toast.warning('请填写备注名'); return false }
    if (!accForm.provider || curProvider?.supported === false) { toast.warning('该服务商暂不支持接入'); return false }
    const fields = nonEmptyFields(accForm.fields)
    if (!accForm.id) {
      const missing = (curProvider?.fields || []).find((f) => f.required && !fields[f.key])
      if (missing) { toast.warning(`请填写 ${missing.label}`); return false }
    }
    const isEdit = !!accForm.id
    setAccSaving(true)
    try {
      let savedId = isEdit ? String(accForm.id) : ''
      if (isEdit) {
        const body: { name: string; fields?: Record<string, string> } = { name }
        if (Object.keys(fields).length) body.fields = fields
        await api.put(`/dns/accounts/${accForm.id}`, body)
      } else {
        const created = await api.post('/dns/accounts', { name, provider: accForm.provider, fields }) as { id?: number | string }
        if (created?.id != null && created.id !== '') savedId = String(created.id)
      }
      setAccDlg(false)
      toast.success(isEdit ? '账户已保存' : '账户已添加，正在加载解析')
      tabRef.current = 'records'
      setTabState('records')
      const list = await loadAccounts()
      if (!savedId) {
        const matched = [...list].reverse().find((a) => a.name === name) || list[list.length - 1]
        if (matched) savedId = String(matched.id)
      }
      if (savedId) {
        // 凭据可能变更：清掉旧缓存，强制拉最新 zones 并选中首 zone
        await selectAccount(savedId, { force: true, selectFirst: true })
      }
      return true
    } catch {
      return false
    } finally {
      setAccSaving(false)
    }
  }

  const delAccount = async (row: DNSAccount) => {
    const targetId = String(row.id) // 确认前捕获
    try {
      await confirmBox({ title: '删除解析账户', content: `确认删除账户「${row.name}」？（不影响云厂商侧已有解析记录）`, danger: true })
    } catch { return }
    try {
      await api.delete(`/dns/accounts/${targetId}`)
    } catch { return }
    clearAccountCache(targetId)
    toast.success('账户已删除')
    const list = (await loadAccounts()).filter((a) => String(a.id) !== targetId)
    if (activeAccountIdRef.current === targetId) {
      if (list.length) await selectAccount(String(list[0].id), { force: true, selectFirst: true })
      else clearAccountSelection()
    }
  }

  // ---- 记录新增 / 编辑 / 删除（快照上下文防串台 + 本地更新） ----
  const openAddRecord = () => {
    const ctx = { accountId: activeAccountIdRef.current, zone: activeZoneRef.current }
    if (!ctx.accountId || !ctx.zone) { toast.warning('请先选择主域名'); return }
    recCtxRef.current = ctx
    setRecTarget(ctx)
    const types = typesForAccount(ctx.accountId)
    setRecForm(emptyRecord(types[0] || 'A'))
    setRecDlg(true)
  }

  const openEditRecord = (row: DNSRecord) => {
    const zone = activeZoneRef.current
    const ctx = { accountId: activeAccountIdRef.current, zone }
    recCtxRef.current = ctx
    setRecTarget(ctx)
    const sub = subFromName(row.name, zone)
    const extra = splitRecordValue(row.type, row.value)
    setRecForm({
      id: row.id,
      sub,
      type: row.type,
      value: extra.value,
      ttl: row.ttl || 600,
      priority: extra.priority,
      weight: extra.weight,
      port: extra.port
    })
    setRecDlg(true)
  }

  const updateRecord = <K extends keyof RecordFormValues>(key: K, value: RecordFormValues[K]) => {
    setRecForm((current) => {
      const next = { ...current, [key]: value }
      if (key === 'type') {
        const t = String(value)
        next.priority = current.type === t ? current.priority : 10
        next.weight = current.type === t ? current.weight : 5
        if (t === 'SRV' && current.port <= 0) next.port = 5060
        if (t === 'MX' && (!current.priority || current.type !== 'MX')) next.priority = 10
      }
      return next
    })
  }

  const fillServerIp = async () => {
    setIpFilling(true)
    try {
      const status = await api.get('/cdn/status', { silent: true }) as CDNStatus
      if (status?.server_ip) updateRecord('value', status.server_ip)
    } catch { /* 静默失败，不打扰用户 */ } finally {
      setIpFilling(false)
    }
  }

  const saveRecord = async (): Promise<boolean> => {
    const ctx = recCtxRef.current // 弹框打开时捕获的目标快照
    if (!ctx) { toast.warning('弹框上下文丢失，请重新打开'); return false }
    const error = validateRecordForm(recForm)
    if (error) { toast.warning(error); return false }
    const editingId = recForm.id
    setRecSaving(true)
    try {
      const isSrv = recForm.type === 'SRV'
      const isMx = recForm.type === 'MX'
      const body = {
        zone: ctx.zone,
        sub: recForm.sub.trim(),
        type: recForm.type,
        value: recForm.value.trim(),
        ttl: recForm.ttl,
        priority: isSrv || isMx ? recForm.priority : 0,
        weight: isSrv ? recForm.weight : 0,
        port: isSrv ? recForm.port : 0
      }
      const saved = editingId
        ? await api.put(`/dns/accounts/${ctx.accountId}/records/${encodeURIComponent(editingId)}`, body, { timeout: 60000 })
        : await api.post(`/dns/accounts/${ctx.accountId}/records`, body, { timeout: 60000 })

      if (isCompleteRecord(saved)) {
        const savedRow = { ...saved, id: String(saved.id) }
        applyLocalRecords(ctx.accountId, ctx.zone, (items) => {
          if (editingId) {
            let found = false
            const next = items.map((item) => {
              if (item.id !== editingId) return item
              found = true
              return savedRow
            })
            return found ? next : [...next, savedRow]
          }
          return items.some((item) => item.id === savedRow.id) ? items : [...items, savedRow]
        })
      } else {
        // 后端未返回完整对象时兜底静默刷新（不闪空表格）
        bumpRecordKeyGen(ctx.accountId, ctx.zone)
        void loadRecords({ accountId: ctx.accountId, zone: ctx.zone, force: true, silent: true })
      }
      toast.success(editingId ? '记录已更新' : '记录已创建')
      setRecDlg(false)
      notifyLogsChanged()
      return true
    } catch {
      return false
    } finally {
      setRecSaving(false)
    }
  }

  const delRecord = async (row: DNSRecord) => {
    const accountId = activeAccountIdRef.current // 确认前捕获上下文快照
    const zone = activeZoneRef.current
    const recordId = row.id
    try {
      await confirmBox({ title: '删除解析记录', content: `确认删除 ${zone} 下的记录 ${row.name}（${row.type} → ${row.value}）？`, danger: true })
    } catch { return }
    try {
      await api.delete(`/dns/accounts/${accountId}/records/${encodeURIComponent(recordId)}`, { params: { zone }, timeout: 60000 })
    } catch { return }
    applyLocalRecords(accountId, zone, (items) => items.filter((item) => item.id !== recordId))
    setSelectedIds((current) => current.filter((id) => id !== recordId))
    toast.success('记录已删除')
    notifyLogsChanged()
  }

  // ---- 选择与批量操作 ----
  const toggleSelect = (id: string) => {
    setSelectedIds((current) => current.includes(id) ? current.filter((item) => item !== id) : [...current, id])
  }
  const setPageSelected = (pageIds: string[], checked: boolean) => {
    setSelectedIds((current) => {
      const rest = current.filter((id) => !pageIds.includes(id))
      return checked ? [...rest, ...pageIds.filter((id) => !rest.includes(id))] : rest
    })
  }
  const clearSelection = () => setSelectedIds([])

  const openBatchTtl = () => {
    const accountId = activeAccountIdRef.current
    const zone = activeZoneRef.current
    const rows = recordsRef.current.filter((row) => selectedIds.includes(row.id))
    if (!rows.length) { toast.warning('请先勾选记录'); return }
    batchCtxRef.current = { accountId, zone, rows }
    setSelectedBatchCount(rows.length)
    setBatchTtl(600)
    setBatchTtlDlg(true)
  }

  const applyBatchSuccessIds = (result: BatchResult, fallbackIds: string[]) => {
    const items = Array.isArray(result.items) ? result.items : []
    if (items.length) return items.filter((item) => item.status === 'success').map((item) => String(item.id))
    return result.failed === 0 ? fallbackIds : fallbackIds.slice(0, result.success)
  }

  const applyBatchTtl = async (ttlOverride?: number): Promise<boolean> => {
    const snap = batchCtxRef.current
    if (!snap || !snap.rows.length) return false
    const ttl = ttlOverride ?? batchTtl
    if (!Number.isFinite(ttl) || ttl < 1 || ttl > 604800) { toast.warning('TTL 需在 1 - 604800 秒之间'); return false }
    setBatchBusy(true)
    try {
      const result = await api.post(`/dns/accounts/${snap.accountId}/records/batch`, {
        zone: snap.zone,
        action: 'set_ttl',
        ttl,
        items: snap.rows.map((r) => ({ id: r.id, sub: subFromName(r.name, snap.zone), type: r.type, value: r.value }))
      }, { timeout: 120000 }) as BatchResult
      const okIds = new Set(applyBatchSuccessIds(result, snap.rows.map((r) => r.id)))
      applyLocalRecords(snap.accountId, snap.zone, (items) => items.map((item) => okIds.has(item.id) ? { ...item, ttl } : item))
      setSelectedIds((current) => current.filter((id) => !okIds.has(id)))
      setBatchTtlDlg(false)
      if (result.failed > 0) {
        const firstMsg = (result.items || []).find((item) => item.status === 'failed' && item.message)?.message
        toast.warning(`批量修改 TTL 完成：成功 ${result.success} 条，失败 ${result.failed} 条${firstMsg ? `（${firstMsg}）` : ''}`)
      } else {
        toast.success(`已将 ${result.success} 条记录 TTL 修改为 ${ttl} 秒`)
      }
      notifyLogsChanged()
      return result.failed === 0
    } catch {
      return false
    } finally {
      setBatchBusy(false)
    }
  }

  const batchDelete = async () => {
    // 在 confirmBox 之前捕获目标账户、zone、选中记录快照
    const accountId = activeAccountIdRef.current
    const zone = activeZoneRef.current
    const rows = recordsRef.current.filter((row) => selectedIds.includes(row.id))
    if (!rows.length) { toast.warning('请先勾选记录'); return }
    try {
      await confirmBox({ title: '批量删除解析记录', content: `确认删除主域名 ${zone} 下选中的 ${rows.length} 条解析记录？此操作不可恢复。`, danger: true })
    } catch { return }
    setBatchBusy(true)
    try {
      const result = await api.post(`/dns/accounts/${accountId}/records/batch`, {
        zone,
        action: 'delete',
        items: rows.map((r) => ({ id: r.id }))
      }, { timeout: 120000 }) as BatchResult
      const okIds = new Set(applyBatchSuccessIds(result, rows.map((r) => r.id)))
      applyLocalRecords(accountId, zone, (items) => items.filter((item) => !okIds.has(item.id)))
      setSelectedIds((current) => current.filter((id) => !okIds.has(id)))
      if (result.failed > 0) {
        const firstMsg = (result.items || []).find((item) => item.status === 'failed' && item.message)?.message
        toast.warning(`批量删除完成：成功 ${result.success} 条，失败 ${result.failed} 条${firstMsg ? `（${firstMsg}）` : ''}`)
      } else {
        toast.success(`已删除 ${result.success} 条记录`)
      }
      notifyLogsChanged()
    } catch { /* 拦截器已提示 */ } finally {
      setBatchBusy(false)
    }
  }

  // ---- 批量导入：预检 → 执行 → 失败重试 ----
  const setImpText = (value: string) => {
    impTextRef.current = value
    setImpTextState(value)
    setImpPreview(null)
    setImpResult(null)
  }
  const setImpMode = (mode: ImportMode) => {
    impModeRef.current = mode
    setImpModeState(mode)
    setImpPreview(null)
    setImpResult(null)
  }

  const openImport = () => {
    const ctx = { accountId: activeAccountIdRef.current, zone: activeZoneRef.current }
    if (!ctx.accountId || !ctx.zone) { toast.warning('请先选择主域名'); return }
    impCtxRef.current = ctx
    setImpTarget(ctx)
    impTextRef.current = ''
    setImpTextState('')
    impModeRef.current = 'upsert'
    setImpModeState('upsert')
    setImpPreview(null)
    setImpResult(null)
    setImpOnlyFailed(false)
    setImpDlg(true)
  }

  const normalizeImportResult = (raw: Partial<ImportResult> | undefined): ImportResult => ({
    total: raw?.total ?? 0,
    valid: raw?.valid,
    success: raw?.success ?? 0,
    failed: raw?.failed ?? 0,
    skipped: raw?.skipped ?? 0,
    items: Array.isArray(raw?.items) ? raw!.items! : []
  })

  const refreshAfterImport = (ctx: ContextSnapshot) => {
    bumpRecordKeyGen(ctx.accountId, ctx.zone)
    if (activeAccountIdRef.current === ctx.accountId && activeZoneRef.current === ctx.zone) {
      // 保留当前表格行，后台静默拉取合并后的完整列表
      void loadRecords({ accountId: ctx.accountId, zone: ctx.zone, force: true, silent: true })
    } else {
      recordsCache.current.delete(recordCacheKey(ctx.accountId, ctx.zone))
    }
    notifyLogsChanged()
  }

  const precheckImport = async (): Promise<ImportResult | null> => {
    const ctx = impCtxRef.current
    if (!ctx) { toast.warning('弹框上下文丢失，请重新打开'); return null }
    const text = impTextRef.current
    if (!text.trim()) { toast.warning('请粘贴要导入的记录'); return null }
    if (impBusyRef.current) return null
    impBusyRef.current = true
    setImpStage('precheck')
    try {
      const raw = await api.post(`/dns/accounts/${ctx.accountId}/records/import`, {
        zone: ctx.zone,
        text,
        mode: impModeRef.current,
        dry_run: true
      }, { timeout: 30000 })
      const result = normalizeImportResult(raw as Partial<ImportResult>)
      setImpPreview(result)
      setImpResult(null)
      return result
    } catch {
      return null
    } finally {
      impBusyRef.current = false
      setImpStage(null)
    }
  }

  const executeImportText = async (ctx: ContextSnapshot, mode: ImportMode, text: string): Promise<ImportResult | null> => {
    try {
      const raw = await api.post(`/dns/accounts/${ctx.accountId}/records/import`, {
        zone: ctx.zone,
        text,
        mode
      }, { timeout: 300000 })
      const result = normalizeImportResult(raw as Partial<ImportResult>)
      setImpResult(result)
      setImpPreview(null)
      setImpOnlyFailed(false)
      refreshAfterImport(ctx)
      const items = result.items
      const created = items.filter((i) => i.action === 'create').length
      const updated = items.filter((i) => i.action === 'update').length
      const detail = created || updated ? `（新建 ${created} / 更新 ${updated}）` : ''
      if (result.failed > 0) toast.warning(`导入完成：成功 ${result.success} 条${detail}，跳过 ${result.skipped}，失败 ${result.failed} 条`)
      else toast.success(`导入完成：成功 ${result.success} 条${detail}${result.skipped ? `，跳过 ${result.skipped} 条` : ''}`)
      return result
    } catch {
      return null
    }
  }

  const runImport = async (): Promise<ImportResult | null> => {
    const ctx = impCtxRef.current
    if (!ctx) { toast.warning('弹框上下文丢失，请重新打开'); return null }
    const text = impTextRef.current
    if (!text.trim()) { toast.warning('请粘贴要导入的记录'); return null }
    if (impBusyRef.current) return null
    impBusyRef.current = true
    try {
      let preview = impPreview
      if (!preview) {
        setImpStage('precheck')
        try {
          const raw = await api.post(`/dns/accounts/${ctx.accountId}/records/import`, {
            zone: ctx.zone, text, mode: impModeRef.current, dry_run: true
          }, { timeout: 30000 })
          preview = normalizeImportResult(raw as Partial<ImportResult>)
          setImpPreview(preview)
        } catch {
          return null
        }
      }
      const validCount = typeof preview.valid === 'number'
        ? preview.valid
        : preview.items.filter((item: ImportItem) => item.status === 'valid').length
      if (validCount <= 0) {
        toast.warning(`预检发现 ${preview.failed || preview.total} 行无法解析，请先修正文本`)
        return null
      }
      setImpStage('import')
      lastImportRef.current = { ctx, mode: impModeRef.current, text }
      return await executeImportText(ctx, impModeRef.current, text)
    } finally {
      impBusyRef.current = false
      setImpStage(null)
    }
  }

  const retryFailedImport = async (): Promise<ImportResult | null> => {
    const ctx = impCtxRef.current
    const previous = impResult
    if (!ctx || !previous || previous.failed <= 0) return null
    if (impBusyRef.current) return null
    const source = lastImportRef.current || { ctx, mode: impModeRef.current, text: impTextRef.current }
    const lines = source.text.split('\n')
    const retryLines: string[] = []
    for (const item of previous.items.filter((i) => i.status === 'failed')) {
      if (item.line != null && item.line >= 1 && item.line <= lines.length && lines[item.line - 1].trim()) {
        retryLines.push(lines[item.line - 1])
      } else if (item.domain && item.type && item.value) {
        const sub = subFromName(item.domain, ctx.zone)
        retryLines.push(`${sub} ${item.type} ${item.value}${item.ttl ? ` ${item.ttl}` : ''}`)
      }
    }
    if (!retryLines.length) {
      toast.warning('未能定位失败行原文，请手动修正文本后重新导入')
      return null
    }
    const retryText = retryLines.join('\n')
    impTextRef.current = retryText
    setImpTextState(retryText)
    lastImportRef.current = { ctx: source.ctx, mode: source.mode, text: retryText }
    impBusyRef.current = true
    setImpStage('import')
    try {
      return await executeImportText(source.ctx, source.mode, retryText)
    } finally {
      impBusyRef.current = false
      setImpStage(null)
    }
  }

  // ---- 操作日志（懒加载 + 服务端筛选分页） ----
  const fetchLogsPage = useCallback(async (page: number, status: string, action: string, keyword: string) => {
    const seq = ++logsSeqRef.current
    setLogLoading(true)
    const params: Record<string, string | number> = { limit: LOG_PAGE_SIZE, offset: (page - 1) * LOG_PAGE_SIZE }
    if (status) params.status = status
    if (action) params.action = action
    if (keyword) params.keyword = keyword
    try {
      const [statsRaw, pageRaw] = await Promise.all([
        api.get('/dns/logs/stats'),
        api.get('/dns/logs/page', { params })
      ])
      if (seq !== logsSeqRef.current) return
      const stats = (statsRaw || {}) as Partial<LogStats>
      setLogStats({ total: stats.total ?? 0, success: stats.success ?? 0, failed: stats.failed ?? 0, skipped: stats.skipped ?? 0 })
      const pageData = (pageRaw || {}) as { items?: DNSLog[]; total?: number }
      const items = Array.isArray(pageData.items) ? pageData.items : []
      const total = pageData.total ?? items.length
      setLogs(items)
      setLogTotal(total)
    } catch {
      if (seq === logsSeqRef.current) { setLogs([]); setLogTotal(0) }
    } finally {
      if (seq === logsSeqRef.current) setLogLoading(false)
    }
  }, [])

  const loadLogs = () => {
    const f = logFilterRef.current
    logsLoadedRef.current = true
    return runLogsQuery(f.page, f.status, f.action, f.keyword)
  }

  const changeLogPage = (page: number) => {
    logFilterRef.current = { ...logFilterRef.current, page }
    setLogPage(page)
  }
  const setLogStatus = (status: string) => {
    logFilterRef.current = { ...logFilterRef.current, status, page: 1 }
    setLogStatusState(status)
    setLogPage(1)
  }
  const setLogAction = (action: string) => {
    logFilterRef.current = { ...logFilterRef.current, action, page: 1 }
    setLogActionState(action)
    setLogPage(1)
  }
  const setLogKeyword = (keyword: string) => {
    setLogKeywordState(keyword)
  }

  const lastLogQueryRef = useRef<string | null>(null)

  const runLogsQuery = useCallback((page: number, status: string, action: string, keyword: string) => {
    lastLogQueryRef.current = JSON.stringify([page, status, action, keyword])
    return fetchLogsPage(page, status, action, keyword)
  }, [fetchLogsPage])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      const keyword = logKeyword.trim()
      logFilterRef.current = { ...logFilterRef.current, keyword, page: 1 }
      setDebouncedLogKeyword(keyword)
      setLogPage(1)
    }, 300)
    return () => window.clearTimeout(timer)
  }, [logKeyword])

  // 懒加载 + 查询去重：首次进入日志 tab 拉一次，之后仅在筛选/页码变化时拉取
  useEffect(() => {
    if (tab !== 'logs') return
    const queryKey = JSON.stringify([logPage, logStatus, logAction, debouncedLogKeyword])
    if (lastLogQueryRef.current === queryKey) return
    lastLogQueryRef.current = queryKey
    logsLoadedRef.current = true
    void fetchLogsPage(logPage, logStatus, logAction, debouncedLogKeyword)
  }, [tab, logPage, logStatus, logAction, debouncedLogKeyword, fetchLogsPage])

  function notifyLogsChanged() {
    if (tabRef.current === 'logs' && logsLoadedRef.current) {
      const f = logFilterRef.current
      void runLogsQuery(f.page, f.status, f.action, f.keyword)
    }
  }

  const clearLogs = async () => {
    try { await confirmBox({ title: '清空解析日志', content: '确认清空全部 DNS 解析操作日志？此操作不可恢复。', danger: true }) } catch { return }
    try {
      await api.delete('/dns/logs')
    } catch { return }
    const f = logFilterRef.current
    logFilterRef.current = { ...f, page: 1 }
    setLogPage(1)
    await runLogsQuery(1, f.status, f.action, f.keyword)
    toast.success('日志已清空')
  }

  // ---- CDN 凭据 ----
  const loadCdnStatus = async (silent = false) => {
    try {
      const status = await api.get('/cdn/status', silent ? { silent: true } : undefined) as CDNStatus
      setCdnStatus(status || {})
      return status
    } catch {
      if (!silent) setCdnStatus({})
      return null
    }
  }
  const openCdnCfg = () => { setCdnDlg(true); void loadCdnStatus() }
  const updateCdnField = (group: string, key: string, value: string) => setCdnForm((current) => ({ ...current, [group]: { ...current[group], [key]: value } }))
  const saveCdnKey = async (group: string) => {
    const fields = cdnForm[group] || {}
    for (const f of CDN_CRED_GROUPS.find((g) => g.id === group)?.fields || []) {
      if (!String(fields[f.key] || '').trim()) return toast.warning(`请填写 ${f.label}`)
    }
    setCdnKeySaving(group)
    try {
      await api.post('/cdn/key', { provider: group, ...fields })
      toast.success('凭据已保存并验证通过')
      setCdnForm((current) => ({ ...current, [group]: {} }))
      void loadCdnStatus()
    } catch { /* 拦截器已提示 */ } finally { setCdnKeySaving('') }
  }
  const clearCdnKey = async (group: string) => {
    const name = CDN_CRED_GROUPS.find((g) => g.id === group)?.name || group
    try { await confirmBox({ title: '清除凭据', content: `清除 ${name} 的 CDN 凭据？已开通的厂商侧资源不受影响，但面板将无法继续联动管理，继续？`, danger: true }) } catch { return }
    setCdnKeySaving(group)
    try {
      await api.delete('/cdn/key', { params: { provider: group } })
      toast.success('已清除凭据')
      void loadCdnStatus()
    } catch { /* 拦截器已提示 */ } finally { setCdnKeySaving('') }
  }

  // ---- 首屏：加载 providers + accounts，自动选首账户 → 首 zone → 记录（不碰日志接口） ----
  useEffect(() => {
    if (bootedRef.current) return
    bootedRef.current = true
    void Promise.all([loadProviders(), loadAccounts()]).then(([, list]) => {
      if (list.length && !activeAccountIdRef.current) void selectAccount(String(list[0].id))
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const setRecordSearch = (value: string) => setRecordSearchState(value)
  const setTypeFilter = (value: string) => setTypeFilterState(value)
  const setPageSize = (value: number) => setPageSizeState(value)

  const options = useMemo(() => ({
    providers: providers.map((provider) => ({ value: provider.id, label: provider.name + (provider.supported ? '' : '（暂不支持）'), disabled: !provider.supported })),
    accounts: accounts.map((account) => ({ value: String(account.id), label: `${account.name}（${providerName(account.provider)}）` })),
    zones: zones.map((zone) => ({ value: zone.name, label: zone.name })),
    types: curTypes.map((type) => ({ value: type, label: TYPE_META[type]?.label || type }))
  }), [providers, accounts, zones, curTypes, providerName])

  return {
    // 基础与 tab
    tab, setTab, providers, providerName, shortProviderName: (id: string) => shortProviderName(id, providers), accounts, accLoading, loadAccounts,
    options, curTypes,
    // 左栏
    sidebarQuery, setSidebarQuery, activeAccountId, activeZone, currentAccount, zones, zoneLoading, zoneListLoading: zoneLoading && zones.length === 0,
    selectAccount, selectZone, refreshZones, testAccount, testingId, delAccount,
    // 记录列表与批量
    records, recLoading, loadRecords, refreshRecords, recProvider, recTarget,
    recordSearch, setRecordSearch, typeFilter, setTypeFilter, pageSize, setPageSize,
    selectedIds, selectedSet: new Set(selectedIds), toggleSelect, setPageSelected, clearSelection,
    selectedBatchCount, batchTtlDlg, setBatchTtlDlg, batchTtl, setBatchTtl, batchBusy, openBatchTtl, applyBatchTtl, batchDelete,
    // 账户抽屉
    accDlg, setAccDlg, accSaving, accTesting, accForm, accTestResult, curProvider,
    openAddAccount, openEditAccount, updateAccount, updateAccountField, selectProviderInDrawer, saveAccount, testAccountDraft,
    // 记录弹框
    recDlg, setRecDlg, recSaving, recForm, recFullName, recValueHint, recSubPlaceholder, recDialogTypes,
    openAddRecord, openEditRecord, updateRecord, saveRecord, delRecord, fillServerIp, ipFilling,
    // 导入弹框
    impDlg, setImpDlg, impText, setImpText, impMode, setImpMode, impBusy: impStage !== null, impStage,
    impPreview, impResult, impOnlyFailed, setImpOnlyFailed, impTarget, CAA_EXAMPLE,
    openImport, precheckImport, runImport, retryFailedImport,
    // 日志
    logs, logTotal, logStats, logLoading, logPage, logPageSize: LOG_PAGE_SIZE, logStatus, logAction, logKeyword,
    changeLogPage, setLogStatus, setLogAction, setLogKeyword, loadLogs, clearLogs,
    // CDN 凭据
    cdnDlg, setCdnDlg, cdnStatus, cdnForm, updateCdnField, cdnKeySaving, openCdnCfg, saveCdnKey, clearCdnKey
  }
}

export type DnsModel = ReturnType<typeof useDnsModel>
