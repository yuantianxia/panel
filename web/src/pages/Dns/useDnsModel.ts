import { useEffect, useMemo, useRef, useState } from 'react'
import api from '../../api'
import { confirmBox, toast } from '../../feedback'

export type DnsTab = 'accounts' | 'records' | 'logs'
export interface DNSProviderField { key: string; label: string; required?: boolean; secret?: boolean; placeholder?: string }
export interface DNSProvider { id: string; name: string; supported: boolean; sdk?: string; doc?: string; fields: DNSProviderField[] }
export interface DNSAccount { id: number; name: string; provider: string; created_at?: string }
export interface DNSZone { id: string; name: string }
export interface DNSRecord { id: string; name: string; type: string; value: string; ttl: number; line?: string }
export interface DNSLog { created_at?: string; site?: string; domain: string; record_type: string; value: string; action: string; status: string; message?: string }
export interface CdnCredStatus { configured?: boolean; valid?: boolean; username?: string; error?: string }
export interface CDNStatus { configured?: boolean; valid?: boolean; username?: string; error?: string; server_ip?: string; hscdn?: CdnCredStatus; aliyun?: CdnCredStatus; tencent?: CdnCredStatus }
export interface CdnCredGroup { id: string; name: string; hint?: string; fields: Array<{ key: string; label: string; secret?: boolean }> }

// CDN 凭据组（与后端 credGroups 对应）：一家云账户可服务多个厂商（阿里云 ESA/CDN 共用 AK）
export const CDN_CRED_GROUPS: CdnCredGroup[] = [
  { id: 'hscdn', name: '恒枢云 SCDN', hint: '恒枢云控制台 →「API 密钥」复制（64 位十六进制）', fields: [{ key: 'key', label: 'API 密钥', secret: true }] },
  { id: 'aliyun', name: '阿里云（ESA / CDN）', hint: 'RAM 访问密钥，ESA 与 CDN 共用', fields: [{ key: 'access_key_id', label: 'AccessKey ID' }, { key: 'access_key_secret', label: 'AccessKey Secret', secret: true }] },
  { id: 'tencent', name: '腾讯云（EdgeOne）', hint: '访问管理 → 云 API 密钥', fields: [{ key: 'secret_id', label: 'SecretId' }, { key: 'secret_key', label: 'SecretKey', secret: true }] },
]

export const REC_TYPES = ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'NS']
export const fmtTime = (value?: string) => value ? String(value).replace('T', ' ').slice(0, 19) : ''
const emptyAccount = () => ({ id: 0, name: '', provider: 'aliyun', fields: {} as Record<string, string> })
const emptyRecord = () => ({ id: '', sub: '', type: 'A', value: '', ttl: 600 })

export function useDnsModel() {
  const [tab, setTab] = useState<DnsTab>('accounts')
  const [cdnDlg, setCdnDlg] = useState(false)
  const [cdnStatus, setCdnStatus] = useState<CDNStatus>({})
  const [cdnForm, setCdnForm] = useState<Record<string, Record<string, string>>>({})
  const [cdnKeySaving, setCdnKeySaving] = useState('') // '' | 凭据组 id（组级 loading）
  const [providers, setProviders] = useState<DNSProvider[]>([])
  const [accounts, setAccounts] = useState<DNSAccount[]>([])
  const [accLoading, setAccLoading] = useState(false)
  const [testing, setTesting] = useState<number | null>(null)
  const [accDlg, setAccDlg] = useState(false)
  const [accSaving, setAccSaving] = useState(false)
  const [accForm, setAccForm] = useState(emptyAccount)
  const [recAccountId, setRecAccountId] = useState('')
  const [recZone, setRecZone] = useState('')
  const [zones, setZones] = useState<DNSZone[]>([])
  const [zoneLoading, setZoneLoading] = useState(false)
  const [records, setRecords] = useState<DNSRecord[]>([])
  const [recLoading, setRecLoading] = useState(false)
  const [recDlg, setRecDlg] = useState(false)
  const [recSaving, setRecSaving] = useState(false)
  const [recForm, setRecForm] = useState(emptyRecord)
  const [logs, setLogs] = useState<DNSLog[]>([])
  const [logLoading, setLogLoading] = useState(false)

  const providerName = (id: string) => providers.find((provider) => provider.id === id)?.name || id
  const curProvider = providers.find((provider) => provider.id === accForm.provider)
  const recFullName = !recZone ? '—' : !recForm.sub.trim().replace(/\.$/, '') || recForm.sub.trim() === '@' ? recZone : `${recForm.sub.trim().replace(/\.$/, '')}.${recZone}`
  const recValueHint = ({ A: '如 1.2.3.4', AAAA: '如 2001:db8::1', CNAME: '目标域名，如 example.com', TXT: '文本内容', MX: '邮件服务器域名', NS: '域名服务器' } as Record<string, string>)[recForm.type] || '记录值'

  const loadCdnStatus = async () => {
    try { setCdnStatus(await api.get('/cdn/status') as CDNStatus) } catch { setCdnStatus({}) }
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
      void loadCdnStatus()
    } finally { setCdnKeySaving('') }
  }
  const clearCdnKey = async (group: string) => {
    const name = CDN_CRED_GROUPS.find((g) => g.id === group)?.name || group
    try { await confirmBox({ title: '清除凭据', content: `清除 ${name} 的 CDN 凭据？已开通的厂商侧资源不受影响，但面板将无法继续联动管理，继续？`, danger: true }) } catch { return }
    setCdnKeySaving(group)
    try {
      await api.delete('/cdn/key', { params: { provider: group } })
      toast.success('已清除凭据')
      void loadCdnStatus()
    } finally { setCdnKeySaving('') }
  }

  const loadProviders = async () => {
    try { setProviders(await api.get('/dns/providers') as DNSProvider[]) } catch { setProviders([]) }
  }
  const loadAccounts = async () => {
    setAccLoading(true)
    try { setAccounts(await api.get('/dns/accounts') as DNSAccount[]) } finally { setAccLoading(false) }
  }
  const openAddAccount = () => { setAccForm(emptyAccount()); setAccDlg(true) }
  const openEditAccount = (row: DNSAccount) => { setAccForm({ id: row.id, name: row.name, provider: row.provider, fields: {} }); setAccDlg(true) }
  const updateAccount = <K extends keyof ReturnType<typeof emptyAccount>>(key: K, value: ReturnType<typeof emptyAccount>[K]) => setAccForm((current) => ({ ...current, [key]: value }))
  const updateAccountField = (key: string, value: string) => setAccForm((current) => ({ ...current, fields: { ...current.fields, [key]: value } }))
  const saveAccount = async () => {
    if (!accForm.name.trim()) return toast.warning('请填写备注名')
    setAccSaving(true)
    try {
      if (accForm.id) {
        await api.put(`/dns/accounts/${accForm.id}`, { name: accForm.name, fields: accForm.fields })
        toast.success('已保存（编辑时重新填写凭据将覆盖旧值）')
      } else {
        await api.post('/dns/accounts', { name: accForm.name, provider: accForm.provider, fields: accForm.fields })
        toast.success('已添加账户')
      }
      setAccDlg(false)
      void loadAccounts()
    } finally { setAccSaving(false) }
  }
  const testAccount = async (row: DNSAccount) => {
    setTesting(row.id)
    try {
      const result = await api.post(`/dns/accounts/${row.id}/test`, {}, { timeout: 60000 }) as { count: number }
      toast.success(`连接成功，账户内 ${result.count} 个主域名`)
      setTab('records')
      setRecAccountId(String(row.id))
      await loadZones(String(row.id))
    } catch { /* 拦截器已提示 */ } finally { setTesting(null) }
  }
  const delAccount = async (row: DNSAccount) => {
    try { await confirmBox({ title: '删除账户', content: `确认删除账户「${row.name}」？（不影响云端已有解析记录）`, danger: true }) } catch { return }
    await api.delete(`/dns/accounts/${row.id}`)
    void loadAccounts()
  }

  const loadZones = async (accountId = recAccountId) => {
    setRecZone('')
    setRecords([])
    if (!accountId) return
    setZoneLoading(true)
    try { setZones(await api.get(`/dns/accounts/${accountId}/zones`, { timeout: 60000 }) as DNSZone[]) } catch { setZones([]) } finally { setZoneLoading(false) }
  }
  // WEB-13：记录请求代次 + 写操作目标快照——迟到响应不得回填新上下文，
  // 弹框/确认期间切换账户或域名也不得把写操作发送到错目标。
  const recSeq = useRef(0)
  const recDlgCtx = useRef<{ accountId: string; zone: string } | null>(null)

  const loadRecords = async () => {
    if (!recAccountId || !recZone) return
    const seq = ++recSeq.current
    const accountId = recAccountId
    const zone = recZone
    setRecLoading(true)
    try {
      const data = await api.get(`/dns/accounts/${accountId}/records`, { params: { zone }, timeout: 60000 }) as DNSRecord[]
      if (seq !== recSeq.current) return
      setRecords(data || [])
    } catch {
      if (seq === recSeq.current) setRecords([])
    } finally {
      if (seq === recSeq.current) setRecLoading(false)
    }
  }
  const openAddRecord = () => { recDlgCtx.current = { accountId: recAccountId, zone: recZone }; setRecForm(emptyRecord()); setRecDlg(true) }
  const openEditRecord = (row: DNSRecord) => {
    recDlgCtx.current = { accountId: recAccountId, zone: recZone } // WEB-13：捕获弹框目标上下文
    const suffix = new RegExp(`\\.${recZone.replace(/\./g, '\\.')}$`)
    setRecForm({ id: row.id, sub: row.name === recZone ? '@' : row.name.replace(suffix, ''), type: row.type, value: row.value, ttl: row.ttl || 600 })
    setRecDlg(true)
  }
  const updateRecord = <K extends keyof ReturnType<typeof emptyRecord>>(key: K, value: ReturnType<typeof emptyRecord>[K]) => setRecForm((current) => ({ ...current, [key]: value }))
  const saveRecord = async () => {
    if (!recForm.value.trim()) return toast.warning('请填写记录值')
    const ctx = recDlgCtx.current
    if (!ctx) return toast.warning('弹框上下文丢失，请重新打开')
    setRecSaving(true)
    try {
      const body = { zone: ctx.zone, sub: recForm.sub, type: recForm.type, value: recForm.value, ttl: recForm.ttl }
      if (recForm.id) await api.put(`/dns/accounts/${ctx.accountId}/records/${encodeURIComponent(recForm.id)}`, body, { timeout: 60000 })
      else await api.post(`/dns/accounts/${ctx.accountId}/records`, body, { timeout: 60000 })
      toast.success(recForm.id ? '已更新' : '已创建')
      setRecDlg(false)
      void loadRecords()
      void loadLogs()
    } finally { setRecSaving(false) }
  }
  const delRecord = async (row: DNSRecord) => {
    const accountId = recAccountId // WEB-13：确认前捕获目标，确认期间切换不影响本次删除
    const zone = recZone
    try { await confirmBox({ title: '删除记录', content: `确认删除记录 ${row.name}（${row.type} → ${row.value}）？`, danger: true }) } catch { return }
    await api.delete(`/dns/accounts/${accountId}/records/${encodeURIComponent(row.id)}`, { params: { zone }, timeout: 60000 })
    void loadRecords()
  }

  const loadLogs = async () => {
    setLogLoading(true)
    try { setLogs(await api.get('/dns/logs') as DNSLog[]) } catch { setLogs([]) } finally { setLogLoading(false) }
  }
  const clearLogs = async () => {
    try { await confirmBox({ title: '清空日志', content: '确认清空全部解析日志？', danger: true }) } catch { return }
    await api.delete('/dns/logs')
    void loadLogs()
  }

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void loadProviders()
      void loadAccounts()
      void loadLogs()
    }, 0)
    return () => window.clearTimeout(timer)
  }, [])

  const options = useMemo(() => ({
    providers: providers.map((provider) => ({ value: provider.id, label: provider.name + (provider.supported ? '' : '（暂不支持）'), disabled: !provider.supported })),
    accounts: accounts.map((account) => ({ value: String(account.id), label: `${account.name}（${providers.find((provider) => provider.id === account.provider)?.name || account.provider}）` })),
    zones: zones.map((zone) => ({ value: zone.name, label: zone.name })),
    types: REC_TYPES.map((type) => ({ value: type, label: type }))
  }), [providers, accounts, zones])

  return {
    tab, setTab, cdnDlg, setCdnDlg, cdnStatus, cdnForm, updateCdnField, cdnKeySaving, openCdnCfg, saveCdnKey, clearCdnKey,
    providers, providerName, accounts, accLoading, loadAccounts, testing, accDlg, setAccDlg, accSaving, accForm, curProvider,
    openAddAccount, openEditAccount, updateAccount, updateAccountField, saveAccount, testAccount, delAccount,
    recAccountId, setRecAccountId, recZone, setRecZone, zones, zoneLoading, records, recLoading, loadZones, loadRecords,
    recDlg, setRecDlg, recSaving, recForm, recFullName, recValueHint, openAddRecord, openEditRecord, updateRecord, saveRecord, delRecord,
    logs, logLoading, loadLogs, clearLogs, options
  }
}
