import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import api from '../../api'
import { confirmBox, toast } from '../../feedback'
import { authStore } from '../../app/stores/auth'
import { useStore } from '../../app/stores/react'
import { getProtectedReason, normalizeProtocolInput, parseImportRulesJson, protocolLabel, validateIpOrCidr, validatePortSpec } from './firewall-utils'

export interface FirewallRule {
  id: number
  protocol: string
  ports: string
  source: string
  action: string
  direction: string
  remark: string
  auto?: boolean
}

export interface FirewallStatus {
  tool: string
  enabled: boolean
  anti_scan: boolean
  message?: string
  native_tool?: string
  native_active?: boolean
  direct_open?: boolean
  cloud?: string
  panel_port?: number
  ssh_ports?: number[]
}

export interface FirewallForm {
  protocol: string
  ports: string
  sourceMode: string
  source: string
  action: string
  direction: string
  remark: string
}

export const protocolOptions = [
  { label: 'TCP', value: 'tcp' },
  { label: 'UDP', value: 'udp' },
  { label: 'TCP + UDP', value: 'tcp+udp' }
]
export const actionOptions = [
  { label: '放行', value: 'accept' },
  { label: '阻止', value: 'deny' }
]
export const sourceModeOptions = [
  { label: '所有 IP', value: 'all' },
  { label: '指定 IP / 网段', value: 'custom' }
]
export const directionOptions = [
  { label: '入站（默认）', value: 'in' },
  { label: '出站', value: 'out' }
]

export interface CloudSGRule {
  ref: string
  protocol: string
  port: string
  source: string
  action: string
  ethertype?: string
  description: string
}
export interface CloudSGGroup { id: string; name: string; rules: CloudSGRule[] }
export interface CloudSGResult {
  supported: boolean
  configured: boolean
  provider?: string
  provider_label?: string
  region?: string
  instance_id?: string
  groups: CloudSGGroup[]
  checked_at: number
  error?: string
}
export interface CloudSGForm { group_id: string; protocol: string; port: string; source: string; remark: string }

export const cloudProtocolOptions = [
  { label: 'TCP', value: 'tcp' },
  { label: 'UDP', value: 'udp' },
  { label: 'TCP+UDP', value: 'tcp+udp' },
  { label: 'ICMP', value: 'icmp' },
  { label: '全部', value: 'all' }
]

const emptyForm = (): FirewallForm => ({
  protocol: 'tcp', ports: '', sourceMode: 'all', source: '', action: 'accept', direction: 'in', remark: ''
})

export function useFirewallModel() {
  const auth = useStore(authStore)
  const canWrite = auth.role === 'admin' || auth.role === 'operator'
  const [fw, setFw] = useState<FirewallStatus>({ tool: 'none', enabled: false, anti_scan: false, message: '' })
  const [rules, setRules] = useState<FirewallRule[]>([])
  const [loading, setLoading] = useState(false)
  const [installing, setInstalling] = useState(false)
  const [uninstalling, setUninstalling] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [switching, setSwitching] = useState(false)
  const [antiScanning, setAntiScanning] = useState(false)

  // Local rules filters & selection
  const [localSearch, setLocalSearch] = useState('')
  const [localActionFilter, setLocalActionFilter] = useState('')
  const [localProtoFilter, setLocalProtoFilter] = useState('')
  const [localSelectedIds, setLocalSelectedIds] = useState<number[]>([])
  const [batchDeletingLocal, setBatchDeletingLocal] = useState(false)

  // Dialogs
  const [addOpen, setAddOpen] = useState(false)
  const [addingLocal, setAddingLocal] = useState(false)
  const [importOpen, setImportOpen] = useState(false)
  const [importing, setImporting] = useState(false)
  const [importText, setImportText] = useState('')
  const [form, setForm] = useState<FirewallForm>(emptyForm)
  const [errors, setErrors] = useState({ ports: '', source: '' })

  // Cloud SG state, filters & selection
  const [cloudSG, setCloudSG] = useState<CloudSGResult | null>(null)
  const [sgLoading, setSgLoading] = useState(false)
  const [sgSaving, setSgSaving] = useState(false)
  const [sgDlgOpen, setSgDlgOpen] = useState(false)
  const [sgForm, setSgForm] = useState<CloudSGForm>({ group_id: '', protocol: 'tcp', port: '', source: '', remark: '' })
  const [sgSourceMode, setSgSourceMode] = useState<'all_v4' | 'all_v6' | 'custom'>('all_v4')
  const [sgActiveGroupId, setSgActiveGroupId] = useState('')
  const [sgSearch, setSgSearch] = useState('')
  const [sgActionFilter, setSgActionFilter] = useState('')
  const [sgProtoFilter, setSgProtoFilter] = useState('')
  const [sgSelectedRefs, setSgSelectedRefs] = useState<string[]>([])
  const [batchDeletingSG, setBatchDeletingSG] = useState(false)

  const loadSeq = useRef(0)
  const sgSeq = useRef(0)

  const loadCloudSG = useCallback(async (forceRefresh = false) => {
    const seq = ++sgSeq.current
    setSgLoading(true)
    try {
      const query = forceRefresh ? '/firewall/cloud-sg?node=0&refresh=1' : '/firewall/cloud-sg?node=0'
      const raw = await api.get(query) as unknown as CloudSGResult
      if (seq !== sgSeq.current) return
      const res = raw
        ? { ...raw, groups: (raw.groups || []).map((g) => ({ ...g, rules: g.rules || [] })) }
        : raw
      setCloudSG(res)
      setSgSelectedRefs([])
      const groups = res?.groups || []
      setSgActiveGroupId((cur) => (groups.some((g) => g.id === cur) ? cur : (groups[0]?.id || '')))
      if (forceRefresh && !res?.error) {
        toast.success('云侧安全组规则已刷新')
      }
    } catch {
      if (seq === sgSeq.current) setCloudSG(null)
    } finally {
      if (seq === sgSeq.current) setSgLoading(false)
    }
  }, [])

  const load = useCallback(async (forceCloudRefresh = false) => {
    const seq = ++loadSeq.current
    setLoading(true)
    const sgPromise = loadCloudSG(forceCloudRefresh)
    try {
      const [status, ruleRows] = await Promise.all([
        api.get('/firewall/status') as Promise<FirewallStatus>,
        api.get('/firewall/rules') as Promise<FirewallRule[]>
      ])
      if (seq !== loadSeq.current) return
      setFw({
        tool: status.tool,
        enabled: !!status.enabled,
        anti_scan: !!status.anti_scan,
        message: status.message || '',
        native_tool: status.native_tool || '',
        native_active: !!status.native_active,
        direct_open: !!status.direct_open,
        cloud: status.cloud || '',
        panel_port: status.panel_port,
        ssh_ports: Array.isArray(status.ssh_ports) ? status.ssh_ports : []
      })
      setRules(Array.isArray(ruleRows) ? ruleRows : [])
      setLocalSelectedIds([])
    } finally {
      if (seq === loadSeq.current) setLoading(false)
    }
    await sgPromise
  }, [loadCloudSG])

  useEffect(() => {
    const timer = window.setTimeout(() => void load(false), 0)
    return () => window.clearTimeout(timer)
  }, [load])

  const localSelectedSet = useMemo(() => new Set(localSelectedIds), [localSelectedIds])
  const sgSelectedSet = useMemo(() => new Set(sgSelectedRefs), [sgSelectedRefs])

  const toggleLocalSelect = (id: number) => {
    setLocalSelectedIds((cur) => cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id])
  }
  const setLocalPageSelected = (ids: number[], checked: boolean) => {
    setLocalSelectedIds((cur) => {
      const next = new Set(cur)
      ids.forEach((id) => { if (checked) next.add(id); else next.delete(id) })
      return Array.from(next)
    })
  }
  const clearLocalSelection = () => setLocalSelectedIds([])

  const toggleSGSelect = (ref: string) => {
    setSgSelectedRefs((cur) => cur.includes(ref) ? cur.filter((x) => x !== ref) : [...cur, ref])
  }
  const setSGPageSelected = (refs: string[], checked: boolean) => {
    setSgSelectedRefs((cur) => {
      const next = new Set(cur)
      refs.forEach((r) => { if (checked) next.add(r); else next.delete(r) })
      return Array.from(next)
    })
  }
  const clearSGSelection = () => setSgSelectedRefs([])

  const updateForm = (key: keyof FirewallForm, value: string) => {
    setForm((current) => ({ ...current, [key]: value }))
  }

  const openAdd = () => {
    setForm(emptyForm())
    setErrors({ ports: '', source: '' })
    setAddOpen(true)
  }

  const submitAdd = async () => {
    const proto = normalizeProtocolInput(form.protocol)
    const portsError = validatePortSpec(form.ports)
    const sourceError = form.sourceMode === 'custom' ? (form.source.trim() ? validateIpOrCidr(form.source) : '请填写来源 IPv4 / IPv6 或 CIDR') : ''
    setErrors({ ports: portsError, source: sourceError })
    if (!proto) {
      toast.warning('请选择协议')
      return
    }
    if (portsError || sourceError) {
      toast.warning(portsError || sourceError)
      return
    }
    setAddingLocal(true)
    try {
      await api.post('/firewall/rule', {
        protocol: proto,
        ports: form.ports.replace(/\s+/g, '').replace(/，/g, ','),
        source: form.sourceMode === 'custom' ? form.source.trim() : '',
        action: form.action,
        direction: form.direction,
        remark: form.remark.trim()
      })
      toast.success(proto === 'tcp+udp' ? 'TCP 与 UDP 规则已同时下发并生效' : '规则已添加并生效')
      setAddOpen(false)
      void load(false)
    } finally {
      setAddingLocal(false)
    }
  }

  const delRule = async (row: FirewallRule) => {
    const protectedHit = getProtectedReason(row, fw.panel_port, fw.ssh_ports)
    try {
      await confirmBox({
        title: protectedHit ? '高风险：删除关键端口规则' : '删除规则',
        content: protectedHit
          ? `该规则涉及关键访问端口（${protectedHit}）。删除后可能导致 SSH 或面板失联，确认继续删除「${row.protocol.toUpperCase()} ${row.ports}」？`
          : `确认删除规则「${row.protocol.toUpperCase()} ${row.ports}」？`,
        okText: '删除',
        cancelText: '取消',
        danger: true
      })
    } catch {
      return
    }
    await api.delete('/firewall/rule/' + row.id)
    toast.success('已删除')
    void load(false)
  }

  const batchDelLocalRules = async () => {
    if (!localSelectedIds.length) return
    const selectedRows = rules.filter((r) => localSelectedSet.has(r.id))
    const protectedHits = selectedRows
      .map((r) => getProtectedReason(r, fw.panel_port, fw.ssh_ports))
      .filter(Boolean)
    try {
      await confirmBox({
        title: protectedHits.length ? '高风险：批量删除含关键端口规则' : '批量删除规则',
        content: protectedHits.length
          ? `选中规则中包含关键端口（${Array.from(new Set(protectedHits)).join('、')}），删除后可能失去远程访问！确认删除选中的 ${localSelectedIds.length} 条规则？`
          : `确认批量删除选中的 ${localSelectedIds.length} 条本机防火墙规则？`,
        okText: `删除 ${localSelectedIds.length} 条`,
        cancelText: '取消',
        danger: true
      })
    } catch {
      return
    }
    setBatchDeletingLocal(true)
    try {
      const r: any = await api.post('/firewall/rules/batch-delete', { ids: localSelectedIds }, { timeout: 300000 })
      toast.success(r?.message || '批量删除完成')
      setLocalSelectedIds([])
      void load(false)
    } finally {
      setBatchDeletingLocal(false)
    }
  }

  const importPreview = useMemo(() => parseImportRulesJson(importText), [importText])

  const doImport = async () => {
    if (!importPreview.valid.length) {
      toast.warning(importPreview.errors[0] || '请先粘贴或选择包含有效规则的 JSON 文件')
      return
    }
    setImporting(true)
    try {
      const r: any = await api.post('/firewall/rules/import', { rules: importPreview.valid }, { timeout: 300000 })
      toast.success(r?.message || '导入完成')
      setImportOpen(false)
      setImportText('')
      void load(false)
    } finally {
      setImporting(false)
    }
  }

  const exportRules = () => {
    const blob = new Blob([JSON.stringify(rules.map((row) => ({
      protocol: row.protocol, ports: row.ports, source: row.source, action: row.action, direction: row.direction, remark: row.remark
    })), null, 2)], { type: 'application/json' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = 'clupanel-firewall-rules.json'
    a.click()
    URL.revokeObjectURL(a.href)
  }

  const syncRules = async () => {
    try {
      await confirmBox({
        title: '同步规则',
        content: '将面板托管的全部规则重新下发到防火墙（防自锁端口自动保留），继续？',
        okText: '同步',
        cancelText: '取消'
      })
    } catch {
      return
    }
    setSyncing(true)
    try {
      const r: any = await api.post('/firewall/sync', {}, { timeout: 600000 })
      toast.success(r?.message || '同步完成')
      void load(false)
    } finally {
      setSyncing(false)
    }
  }

  const toggleAntiScan = async () => {
    if (antiScanning) return
    const enable = !fw.anti_scan
    setAntiScanning(true)
    try {
      const r: any = await api.post('/firewall/anti-scan', { enabled: enable }, { timeout: 300000 })
      toast.success(r?.message || (enable ? '防扫描已开启' : '防扫描已关闭'))
    } finally {
      setAntiScanning(false)
      void load(false)
    }
  }

  const switchFw = async (value: boolean) => {
    if (switching) return
    setSwitching(true)
    setFw((cur) => ({ ...cur, enabled: value }))
    try {
      const r: any = await api.post('/firewall/switch', { enabled: value }, { timeout: 180000 })
      toast.success(r?.message || (value ? '防火墙已启用' : '防火墙已关闭'))
    } finally {
      setSwitching(false)
      void load(false)
    }
  }

  const installFw = async () => {
    setInstalling(true)
    try {
      const r: any = await api.post('/firewall/install', {}, { timeout: 620000 })
      toast.success(r?.message || '安装完成')
      await load(false)
    } finally {
      setInstalling(false)
    }
  }

  const uninstallFw = async () => {
    if (uninstalling || fw.tool === 'none') return
    const name = fw.tool === 'ufw' ? 'ufw' : 'firewalld'
    try {
      await confirmBox({
        title: `卸载系统防火墙 ${name}`,
        content: `将先关闭 ${name} 再卸载软件包（ufw 配置一并清除），当前基于它的端口放行与拦截规则全部失效，本机端口层面将直接放行（云服务器仍受云安全组保护）。面板保留已保存的端口规则记录，重装后可全量同步；原通过 ${name} 生效的 IP 封禁会自动迁移到 nftables/iptables。确认继续卸载？`,
        okText: '确认卸载',
        cancelText: '取消',
        danger: true
      })
    } catch {
      return
    }
    setUninstalling(true)
    try {
      const r: any = await api.post('/firewall/uninstall', {}, { timeout: 620000 })
      toast.success(r?.message || '防火墙已卸载')
      await load(false)
    } finally {
      setUninstalling(false)
    }
  }

  // ---- Cloud SG actions ----

  const openSGAdd = () => {
    const groups = cloudSG?.groups || []
    setSgSourceMode('all_v4')
    setSgForm((f) => ({
      ...f,
      group_id: sgActiveGroupId || f.group_id || (groups[0]?.id || ''),
      port: '',
      source: '',
      remark: ''
    }))
    setSgDlgOpen(true)
  }

  const changeSGSourceMode = (mode: 'all_v4' | 'all_v6' | 'custom') => {
    setSgSourceMode(mode)
    setSgForm((f) => ({
      ...f,
      source: mode === 'all_v4' ? '' : mode === 'all_v6' ? '::/0' : (f.source === '' || f.source === '::/0' || f.source === '0.0.0.0/0' ? '' : f.source)
    }))
  }

  const submitSGAdd = async () => {
    if (sgForm.protocol !== 'all' && sgForm.protocol !== 'icmp') {
      const portErr = validatePortSpec(sgForm.port)
      if (portErr) {
        toast.warning(portErr)
        return
      }
    }
    const cleanSource = sgForm.source.trim()
    if (cleanSource) {
      const srcErr = validateIpOrCidr(cleanSource)
      if (srcErr) {
        toast.warning(srcErr)
        return
      }
    }
    setSgSaving(true)
    try {
      const r: any = await api.post('/firewall/cloud-sg/rule', {
        node: 0,
        group_id: sgForm.group_id,
        protocol: sgForm.protocol,
        port: sgForm.port.replace(/\s+/g, '').replace(/，/g, ','),
        source: cleanSource,
        description: sgForm.remark.trim()
      })
      if (r?.failed > 0) toast.warning(r.message || '部分云侧规则创建失败')
      else toast.success(r?.message || '云侧规则已添加并生效')
      setSgDlgOpen(false)
      void loadCloudSG(true)
    } finally {
      setSgSaving(false)
    }
  }

  const delSGRule = async (row: CloudSGRule) => {
    try {
      await confirmBox({
        title: '删除云侧规则',
        content: `确认删除安全组规则「${row.protocol.toUpperCase()} ${row.port || 'ALL'}（来源 ${row.source || '所有 IP'}）」？`,
        okText: '删除',
        cancelText: '取消',
        danger: true
      })
    } catch {
      return
    }
    await api.post('/firewall/cloud-sg/rule/delete', { node: 0, ref: row.ref })
    toast.success('云侧规则已删除')
    void loadCloudSG(true)
  }

  const batchDelSGRules = async () => {
    if (!sgSelectedRefs.length) return
    try {
      await confirmBox({
        title: '批量删除云侧规则',
        content: `确认从云侧安全组删除选中的 ${sgSelectedRefs.length} 条规则？操作将立即生效。`,
        okText: `删除 ${sgSelectedRefs.length} 条`,
        cancelText: '取消',
        danger: true
      })
    } catch {
      return
    }
    setBatchDeletingSG(true)
    try {
      const r: any = await api.post('/firewall/cloud-sg/rules/batch-delete', { node: 0, refs: sgSelectedRefs }, { timeout: 120000 })
      toast.success(r?.message || '批量删除完成')
      setSgSelectedRefs([])
      void loadCloudSG(true)
    } finally {
      setBatchDeletingSG(false)
    }
  }

  const onCloud = fw.tool === 'none' && !!fw.cloud
  const directOpen = fw.tool === 'none' && fw.direct_open === true
  const toolLabel = (() => {
    if (fw.tool !== 'none') {
      if (fw.tool === 'firewalld') return fw.enabled ? 'firewalld 运行中' : 'firewalld 未运行'
      return fw.enabled ? 'ufw 已启用' : 'ufw 未启用'
    }
    if (directOpen) return onCloud ? '端口直通 · 云安全组管控' : '端口直通 · 未安装防火墙'
    return onCloud ? `${fw.cloud}未装系统防火墙` : '未检测到防火墙'
  })()

  const statusTone: 'info' | 'ok' | 'warn' | 'danger' | 'neutral' = (() => {
    if (fw.tool !== 'none') return fw.enabled ? 'ok' : 'warn'
    if (directOpen) return onCloud ? 'ok' : 'neutral'
    return onCloud ? 'warn' : 'danger'
  })()

  const backendNote = fw.tool === 'ufw'
    ? 'ufw（Debian/Ubuntu）'
    : fw.tool === 'firewalld'
      ? 'firewalld（RHEL）'
      : fw.message || ''

  return {
    canWrite,
    protocolLabel,
    fw,
    rules,
    loading,
    installing,
    uninstalling,
    syncing,
    switching,
    antiScanning,
    toolLabel,
    statusTone,
    directOpen,
    onCloud,
    backendNote,
    // local filter/selection
    localSearch,
    setLocalSearch,
    localActionFilter,
    setLocalActionFilter,
    localProtoFilter,
    setLocalProtoFilter,
    localSelectedIds,
    localSelectedSet,
    toggleLocalSelect,
    setLocalPageSelected,
    clearLocalSelection,
    batchDelLocalRules,
    batchDeletingLocal,
    // dialogs
    addOpen,
    setAddOpen,
    addingLocal,
    form,
    errors,
    updateForm,
    importOpen,
    setImportOpen,
    importing,
    importText,
    setImportText,
    importPreview,
    openAdd,
    submitAdd,
    delRule,
    doImport,
    exportRules,
    syncRules,
    toggleAntiScan,
    switchFw,
    installFw,
    uninstallFw,
    load,
    // cloud SG
    cloudSG,
    sgLoading,
    loadCloudSG,
    sgSaving,
    sgDlgOpen,
    setSgDlgOpen,
    sgForm,
    setSgForm,
    sgSourceMode,
    changeSGSourceMode,
    sgActiveGroupId,
    setSgActiveGroupId,
    sgSearch,
    setSgSearch,
    sgActionFilter,
    setSgActionFilter,
    sgProtoFilter,
    setSgProtoFilter,
    sgSelectedRefs,
    sgSelectedSet,
    toggleSGSelect,
    setSGPageSelected,
    clearSGSelection,
    batchDelSGRules,
    batchDeletingSG,
    openSGAdd,
    submitSGAdd,
    delSGRule
  }
}

export type FirewallModel = ReturnType<typeof useFirewallModel>
