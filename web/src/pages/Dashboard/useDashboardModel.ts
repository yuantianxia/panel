import { useCallback, useEffect, useRef, useState } from 'react'
import api from '../../api'
import { toast } from '../../feedback'
import type { NodeRow } from '../Nodes/useNodesModel'

export interface DashboardCurrent {
  cpu?: number; mem_pct?: number; mem_used?: number; mem_total?: number; recv?: number; sent?: number; load1?: number; time?: string
}
export interface DashboardHost { hostname?: string; platform?: string; platform_version?: string; kernel_version?: string; kernel_arch?: string; uptime?: number }
export interface DiskRow { mount: string; used_pct: number; used: number; total: number }
export interface ProcessRow { pid: number; name: string; cpu: number; mem_pct: number }

// ---- 流量包详情（轻量服务器：腾讯云 Lighthouse / 阿里云 SWAS / 华为云 Flexus L） ----

export interface TrafficPackage {
  name: string
  total: number
  used: number
  remaining: number
  overflow: number
  start_time: string
  end_time: string
  status: string
}
export interface TrafficResult {
  supported: boolean
  configured: boolean
  provider?: string
  provider_label?: string
  region?: string
  instance_id?: string
  packages: TrafficPackage[]
  checked_at: number
  error?: string
}
export interface TrafficCfgView {
  configured: boolean
  provider?: string
  access_mask?: string
  region?: string
  instance_id?: string
  updated_at?: string
}
export interface TrafficProviderMeta { value: string; label: string; regionHelp: string; instanceHelp: string }

export const TRAFFIC_PROVIDERS: TrafficProviderMeta[] = [
  { value: 'tencent', label: '腾讯云轻量应用服务器', regionHelp: '地域 ID，如 ap-guangzhou（本机可留空自动探测）', instanceHelp: '实例 ID，如 lhins-xxxx（轻量服务器控制台）' },
  { value: 'aliyun', label: '阿里云轻量应用服务器', regionHelp: '地域 ID，如 cn-hangzhou（本机可留空自动探测）', instanceHelp: '实例 ID（轻量应用服务器控制台）' },
  { value: 'huawei', label: '华为云 Flexus L 实例', regionHelp: '地域 ID，如 cn-north-4（本机可留空自动探测）', instanceHelp: '云主机 UUID（ECS 控制台实例详情 / 实例元数据）' }
]

// dedupeByTime 按采样时间戳去重（增量轮次竞态/整点边界重复拉取时，
// 同一采样点不重复入图）；相同 time 保留后到的（增量数据较新）。
function dedupeByTime<T>(rows: Array<[number, T]>): Array<[number, T]> {
  const seen = new Map<number, T>()
  for (const [time, row] of rows) seen.set(time, row)
  return [...seen.entries()].sort((a, b) => a[0] - b[0])
}

export function useDashboardModel() {
  const [current, setCurrent] = useState<DashboardCurrent>({})
  const [host, setHost] = useState<DashboardHost>({})
  const [disks, setDisks] = useState<DiskRow[]>([])
  const [procs, setProcs] = useState<ProcessRow[]>([])
  const [history, setHistory] = useState<Array<[number, Record<string, any>]>>([])
  const [loaded, setLoaded] = useState(false)
  const [remote, setRemote] = useState(false)
  const [nodes, setNodes] = useState<NodeRow[]>([])
  const [nodeSel, setNodeSel] = useState('local')
  const [bindDlg, setBindDlg] = useState(false)
  const [winBindDlg, setWinBindDlg] = useState(false)
  const request = useRef(0)
  const inFlight = useRef(false)
  // ---- 流量包详情状态 ----
  const [traffic, setTraffic] = useState<TrafficResult | null>(null)
  const [trafficLoading, setTrafficLoading] = useState(false)
  const [trafficDlg, setTrafficDlg] = useState(false)
  const [trafficSaving, setTrafficSaving] = useState(false)
  const [trafficDetecting, setTrafficDetecting] = useState(false)
  const [trafficForm, setTrafficForm] = useState({ provider: 'tencent', access_key: '', secret_key: '', region: '', instance_id: '' })
  // NET-OPT P1-1（D3）：增量历史——记录已有最后一条的时间戳，轮询只拉新增点
  const lastTs = useRef(0)
  const selRef = useRef(nodeSel)

  const remoteNodes = nodes.filter((node) => node.node.ip !== '127.0.0.1' && node.node.ip !== '::1')

  const refresh = useCallback(async () => {
    if (inFlight.current) return
    inFlight.current = true
    const seq = ++request.current
    // 首次进入当前选中对象（或切换节点）时全量拉取，此后只拉增量
    const full = selRef.current !== nodeSel
    selRef.current = nodeSel
    try {
      if (nodeSel === 'local') {
        const qs = !full && lastTs.current ? `?since=${lastTs.current}` : ''
        const summary = await api.get(`/dashboard/summary${qs}`) as { current?: DashboardCurrent; host?: DashboardHost; disks?: DiskRow[]; procs?: ProcessRow[]; history?: Array<{ time: number } & Record<string, any>> }
        if (seq !== request.current) return
        setCurrent(summary.current || {})
        setHost(summary.host || {})
        setDisks(summary.disks || [])
        setProcs(summary.procs || [])
        setRemote(false)
        const rows = (summary.history || []).map((row) => [row.time * 1000, row] as [number, Record<string, any>])
        // 3.2：增量可能为空（无新样本）——不推进 lastTs，避免整点边界重复拉取
        if (rows.length) lastTs.current = rows[rows.length - 1][0] / 1000
        // 增量点拼接到已有历史尾部；全量时直接替换，统一裁剪到 120 点。
        // 按 time 键去重：空增量轮次/请求竞态下同一采样不重复入图。
        setHistory((prev) => {
          const merged = full || prev.length === 0 ? rows : [...prev, ...rows]
          return dedupeByTime(merged).slice(-120)
        })
      } else {
        const qs = !full && lastTs.current ? `&since=${lastTs.current}` : ''
        const rows = await api.get(`/nodes/${nodeSel}/metrics?limit=120${qs}`) as Array<Record<string, any> & { time: string }>
        if (seq !== request.current) return
        const points = rows.map((row) => [new Date(row.time).getTime(), row] as [number, Record<string, any>])
        if (points.length) lastTs.current = points[points.length - 1][0] / 1000
        setHistory((prev) => {
          const merged = full || prev.length === 0 ? points : [...prev, ...points]
          return dedupeByTime(merged).slice(-120)
        })
        const node = nodes.find((item) => String(item.node.id) === nodeSel)
        setHost({ hostname: node?.node.name || '远程节点', platform: node?.node.os || '', platform_version: node?.node.arch || '', kernel_version: '' })
        // 3.2：增量为空时保留上一次读数，不再清空造成数值闪空
        const last = rows[rows.length - 1]
        if (last) setCurrent({ cpu: last.cpu, mem_pct: last.mem_pct, mem_used: last.mem_used, mem_total: last.mem_total, recv: last.recv, sent: last.sent, load1: last.load1, time: last.time })
        setDisks([])
        setProcs([])
        setRemote(true)
      }
      setLoaded(true)
    } finally {
      if (seq === request.current) inFlight.current = false
    }
  }, [nodeSel, nodes])

  useEffect(() => {
    let cancelled = false
    void api.get('/nodes').then((rows) => { if (!cancelled) setNodes(rows as unknown as NodeRow[]) }).catch(() => { if (!cancelled) setNodes([]) })
    return () => { cancelled = true }
  }, [])

  // ---- 流量包详情：低频拉取（60s 轮询 + 切换对象即刷），不影响 3s 指标轮询 ----
  const trafficNode = nodeSel === 'local' ? 0 : Number(nodeSel)

  const refreshTraffic = useCallback(async (force = false) => {
    if (!Number.isFinite(trafficNode)) return
    setTrafficLoading(true)
    try {
      const res = await api.get(`/dashboard/traffic?node=${trafficNode}${force ? '&force=1' : ''}`) as TrafficResult
      setTraffic(res)
    } catch {
      if (!force) setTraffic(null)
    } finally {
      setTrafficLoading(false)
    }
  }, [trafficNode])

  // 首次与切换监控对象立即拉取一次（setState 仅在响应回调中，effect 内不得同步 setState）；
  // 后续低频增量刷新走下方定时器
  useEffect(() => {
    let cancelled = false
    api.get(`/dashboard/traffic?node=${trafficNode}`).then((res) => {
      if (!cancelled) setTraffic(res as unknown as TrafficResult)
    }).catch(() => {
      if (!cancelled) setTraffic(null)
    })
    return () => { cancelled = true }
  }, [trafficNode])
  useEffect(() => {
    const timer = window.setInterval(() => void refreshTraffic(), 60000)
    return () => window.clearInterval(timer)
  }, [refreshTraffic])

  // openTrafficDlg 打开配置弹窗：先带出已保存的 provider/地域/实例（AK/SK 不回传）
  const openTrafficDlg = useCallback(async () => {
    setTrafficDlg(true)
    if (!Number.isFinite(trafficNode)) return
    try {
      const cfg = await api.get(`/dashboard/traffic/config?node=${trafficNode}`) as TrafficCfgView
      setTrafficForm((f) => ({ ...f, provider: cfg.provider || f.provider, region: cfg.region || '', instance_id: cfg.instance_id || '' }))
    } catch { /* 配置读取失败则保持表单现状 */ }
  }, [trafficNode])

  const saveTraffic = useCallback(async () => {
    setTrafficSaving(true)
    try {
      await api.post('/dashboard/traffic/config', {
        node: trafficNode,
        provider: trafficForm.provider,
        access_key: trafficForm.access_key,
        secret_key: trafficForm.secret_key,
        region: trafficForm.region,
        instance_id: trafficForm.instance_id
      })
      toast.success('流量包配置已保存')
      setTrafficDlg(false)
      setTrafficForm((f) => ({ ...f, access_key: '', secret_key: '' }))
      void refreshTraffic()
    } finally {
      setTrafficSaving(false)
    }
  }, [trafficNode, trafficForm, refreshTraffic])

  // detectTraffic 本机自动探测云厂商/地域/实例 ID（远程节点元数据不可达，后端会拒绝）
  const detectTraffic = useCallback(async () => {
    if (nodeSel !== 'local') return
    setTrafficDetecting(true)
    try {
      const res = await api.post('/dashboard/traffic/detect?node=0') as { provider?: string; provider_label?: string; region?: string; instance_id?: string }
      setTrafficForm((f) => ({ ...f, provider: res.provider || f.provider, region: res.region || f.region, instance_id: res.instance_id || f.instance_id }))
      if (res.provider) toast.success(`已识别：${res.provider_label || res.provider}`)
      else toast.warning('未能识别云环境，请手动填写')
    } finally {
      setTrafficDetecting(false)
    }
  }, [nodeSel])

  useEffect(() => {
    // NET-OPT P1-2（D4）：页面隐藏时停止轮询（不再重建定时器），恢复可见只刷新一次
    let timer = 0
    const onVisibility = () => {
      window.clearInterval(timer)
      if (!document.hidden) {
        void refresh()
        timer = window.setInterval(() => void refresh(), 3000)
      }
    }
    document.addEventListener('visibilitychange', onVisibility)
    onVisibility()
    return () => {
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', onVisibility)
    }
  }, [refresh])

  const diskMax = disks.length ? Math.round(Math.max(...disks.map((disk) => Number(disk.used_pct) || 0))) : null
  const diskDesc = disks.length ? `挂载点用量 · 共 ${disks.length} 个挂载点` : '挂载点用量'
  const pctTone = (value?: number) => {
    const number = Number(value) || 0
    return number > 85 ? 'danger' as const : number > 70 ? 'warn' as const : 'ok' as const
  }
  const loadTone = (Number(current.load1) || 0) > 2 ? 'danger' as const : (Number(current.load1) || 0) > 1 ? 'warn' as const : 'ok' as const
  const loadPenalty = (Number(current.load1) || 0) > 2 ? 90 : (Number(current.load1) || 0) > 1 ? 75 : 0
  const worst = Math.max(Number(current.cpu) || 0, Number(current.mem_pct) || 0, diskMax || 0, loadPenalty)
  const health = !loaded ? { tone: 'neutral' as const, text: '正在采集系统指标…' } : worst > 85 ? { tone: 'danger' as const, text: '资源占用告警' } : worst > 70 ? { tone: 'warn' as const, text: '资源占用偏高' } : { tone: 'ok' as const, text: '系统运行正常' }

  return { current, host, disks, procs, history, loaded, remote, remoteNodes, nodeSel, setNodeSel, bindDlg, setBindDlg, winBindDlg, setWinBindDlg, diskMax, diskDesc, pctTone, loadTone, health, refresh, traffic, trafficLoading, trafficDlg, setTrafficDlg, trafficSaving, trafficDetecting, trafficForm, setTrafficForm, openTrafficDlg, saveTraffic, detectTraffic, refreshTraffic }
}
