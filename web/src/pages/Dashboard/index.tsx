import { Activity, ArrowDown, ArrowUp, Cpu, Gauge, HardDrive, MemoryStick, Monitor, Package, RefreshCw, Server, Smartphone, TrendingUp } from 'lucide-react'
import { useState, type ComponentType, type ReactNode } from 'react'
import { AppBindDialog } from '../../components/AppBindDialog'
import { WindowsBindDialog } from '../../components/WindowsBindDialog'
import { Alert, Button, DataTable, Dialog, FormField, Input, Panel, SelectField, StatusPill, type DataTableColumn } from '../../components/kit'
import { EChart, lineChartOption, networkChartOption } from '../../components/kit/EChart'
import { themeStore } from '../../app/stores/theme'
import { useStore } from '../../app/stores/react'
import { fmtBytes, fmtDuration, fmtTime } from '../../utils'
import { useDashboardModel, TRAFFIC_PROVIDERS, type DiskRow, type ProcessRow, type TrafficPackage } from './useDashboardModel'

const fix = (value?: number) => value == null ? '-' : value.toFixed(1)

type MetricTone = 'default' | 'accent' | 'success' | 'warning' | 'danger'

function DashboardMetric({ title, value, hint, icon: Icon, tone = 'default', progress }: {
  title: ReactNode
  value: ReactNode
  hint?: ReactNode
  icon: ComponentType<{ className?: string }>
  tone?: MetricTone
  progress?: number
}) {
  const valueClass = tone === 'danger' ? 'text-danger' : tone === 'warning' ? 'text-warning' : tone === 'success' ? 'text-success' : 'text-foreground'
  const barClass = tone === 'danger' ? 'bg-danger' : tone === 'warning' ? 'bg-warning' : tone === 'success' ? 'bg-success' : 'bg-accent'
  return (
    <div className="group relative overflow-hidden rounded-2xl border border-border bg-surface p-4 shadow-[var(--card-shadow)] transition duration-200 hover:-translate-y-0.5 hover:border-accent hover:shadow-lg">
      <div className="relative flex items-center justify-between gap-3">
        <span className="grid size-9 place-items-center rounded-xl bg-surface-secondary text-accent"><Icon className="size-4" /></span>
        <span className="text-[11px] font-medium text-muted">{title}</span>
      </div>
      <p className={'relative mt-4 truncate text-[26px] font-semibold tracking-tight tabular-nums ' + valueClass}>{value}</p>
      <p className="relative mt-1 truncate text-xs text-muted" title={typeof hint === 'string' ? hint : undefined}>{hint}</p>
      <div className="relative mt-3 h-1 overflow-hidden rounded-full bg-surface-tertiary">
        {progress == null ? <div className="h-full w-1/3 rounded-full bg-border" /> : <div className={'h-full rounded-full ' + barClass} style={{ width: Math.min(100, Math.max(0, progress)) + '%' }} />}
      </div>
      <div className="pointer-events-none absolute -bottom-10 -right-8 size-28 rounded-full bg-accent-soft opacity-40 transition-transform duration-300 group-hover:scale-125" />
    </div>
  )
}

function TrafficPackageCard({ pkg, checkedAtMs }: { pkg: TrafficPackage; checkedAtMs?: number }) {
  const exactPct = pkg.total > 0 ? Math.min(100, Math.max(0, (pkg.used / pkg.total) * 100)) : 0
  const pctText = pkg.total > 0 ? (exactPct < 1 ? exactPct.toFixed(2) : exactPct < 10 ? exactPct.toFixed(1) : String(Math.round(exactPct))) + '%' : '—'
  const remainPctText = pkg.total > 0 ? Math.max(0, 100 - exactPct).toFixed(1) + '%' : null
  const tone = pkg.overflow > 0 || exactPct > 90 ? 'danger' : exactPct > 75 ? 'warning' : 'accent'
  const ringStroke = tone === 'danger' ? 'var(--danger)' : tone === 'warning' ? 'var(--warning)' : 'var(--accent)'
  const valueClass = tone === 'danger' ? 'text-danger' : tone === 'warning' ? 'text-warning' : 'text-foreground'
  const status = pkg.overflow > 0 ? { tone: 'danger' as const, text: '已超额' }
    : pkg.status === 'NETWORK_NORMAL' || !pkg.status ? { tone: 'ok' as const, text: '正常' }
      : { tone: 'warn' as const, text: pkg.status }

  const fmtDate = (raw?: string) => {
    if (!raw) return ''
    const d = new Date(raw)
    if (isNaN(d.getTime())) return ''
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  }
  const startText = fmtDate(pkg.start_time)
  const endText = fmtDate(pkg.end_time)
  let daysLeft: { label: string; tone: 'ok' | 'warn' | 'danger' } | null = null
  if (pkg.end_time && checkedAtMs) {
    const endMs = new Date(pkg.end_time).getTime()
    if (!isNaN(endMs)) {
      const diff = endMs - checkedAtMs
      daysLeft = diff <= 0 ? { label: '已到期', tone: 'danger' } : { label: `剩余 ${Math.ceil(diff / 86400000)} 天`, tone: diff <= 7 * 86400000 ? 'warn' : 'ok' }
    }
  }

  const radius = 34
  const circumference = 2 * Math.PI * radius

  return (
    <div className="flex min-w-0 flex-col gap-4 rounded-2xl border border-border bg-surface-secondary/50 p-4 sm:flex-row sm:items-center sm:justify-between sm:gap-6 sm:p-5">
      <div className="flex min-w-0 items-center gap-4">
        <div className="relative size-20 shrink-0">
          <svg viewBox="0 0 80 80" className="size-20 -rotate-90">
            <circle cx="40" cy="40" r={radius} fill="none" stroke="var(--border)" strokeWidth="8" />
            <circle cx="40" cy="40" r={radius} fill="none" stroke={ringStroke} strokeWidth="8" strokeLinecap="round"
              strokeDasharray={circumference} strokeDashoffset={circumference * (1 - exactPct / 100)} />
          </svg>
          <div className="absolute inset-0 flex flex-col items-center justify-center">
            <span className="font-mono text-[13px] font-semibold tabular-nums text-foreground">{pctText}</span>
            <span className="text-[10px] text-muted">已用</span>
          </div>
        </div>
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="truncate text-base font-semibold text-foreground">{pkg.name || '流量包'}</span>
            <StatusPill label={status.text} tone={status.tone} />
            {daysLeft ? <StatusPill label={daysLeft.label} tone={daysLeft.tone} /> : null}
          </div>
          <p className="mt-2 text-xs text-muted">
            已用 <span className="font-mono font-medium text-foreground">{fmtBytes(pkg.used)}</span>
            <span className="mx-1.5 text-muted/60">/</span>
            总量 <span className="font-mono font-medium text-foreground">{fmtBytes(pkg.total)}</span>
          </p>
          {startText && endText ? <p className="mt-1 font-mono text-[11px] text-muted">{startText} ~ {endText}</p> : null}
        </div>
      </div>
      <div className="flex shrink-0 items-center gap-8 border-t border-separator pt-3 sm:border-l sm:border-t-0 sm:pl-8 sm:pt-0">
        <div>
          <p className="text-xs text-muted">{pkg.overflow > 0 ? '超额流量' : '剩余可用'}</p>
          <p className={'mt-1 font-mono text-2xl font-semibold tabular-nums ' + valueClass}>{fmtBytes(pkg.overflow > 0 ? pkg.overflow : pkg.remaining)}</p>
          {pkg.overflow > 0 ? <p className="mt-0.5 text-xs text-danger">套餐已用尽，可能产生额外计费</p>
            : remainPctText ? <p className="mt-0.5 text-xs text-muted">可用占比 {remainPctText}</p> : null}
        </div>
      </div>
    </div>
  )
}

export default function DashboardPage() {
  const model = useDashboardModel()
  useStore(themeStore)
  const cpuOption = lineChartOption(model.history, ['CPU %', '内存 %'], ['cpu', 'mem_pct'])
  const netOption = networkChartOption(model.history)
  const diskColumns: DataTableColumn<DiskRow>[] = [
    { key: 'mount', header: '挂载点', width: 110, cell: (row) => row.mount },
    { key: 'usage', header: '用量', width: 150, cell: (row) => <div className="flex items-center gap-2"><div className="h-1.5 min-w-16 flex-1 overflow-hidden rounded-full bg-surface-tertiary"><div className={`h-full rounded-full ${row.used_pct > 90 ? 'bg-danger' : row.used_pct > 75 ? 'bg-warning' : 'bg-accent'}`} style={{ width: `${Math.min(100, Math.round(row.used_pct))}%` }} /></div><span className="font-mono text-xs">{Math.min(100, Math.round(row.used_pct))}%</span></div> },
    { key: 'size', header: '已用 / 总量', width: 150, cell: (row) => <span className="font-mono">{fmtBytes(row.used)} / {fmtBytes(row.total)}</span> }
  ]
  const processColumns: DataTableColumn<ProcessRow>[] = [
    { key: 'pid', header: 'PID', width: 90, cell: (row) => <span className="font-mono">{row.pid}</span> },
    { key: 'name', header: '进程', width: 180, cell: (row) => row.name },
    { key: 'cpu', header: 'CPU%', width: 100, align: 'end', cell: (row) => <span className={`font-mono ${row.cpu > 60 ? 'text-danger' : ''}`}>{row.cpu.toFixed(1)}</span> },
    { key: 'mem', header: '内存%', width: 100, align: 'end', cell: (row) => <span className="font-mono">{row.mem_pct.toFixed(1)}</span> }
  ]
  const monitorOptions = [{ value: 'local', label: '本机（面板所在服务器）' }, ...model.remoteNodes.map((node) => ({ value: String(node.node.id), label: `${node.node.name}${node.online ? '' : '（离线）'}` }))]

  const [trafficDetailOpen, setTrafficDetailOpen] = useState(false)
  const trafficProviderMeta = TRAFFIC_PROVIDERS.find((p) => p.value === model.trafficForm.provider)
  const trafficCheckedMs = model.traffic?.checked_at ? (model.traffic.checked_at < 1e12 ? model.traffic.checked_at * 1000 : model.traffic.checked_at) : undefined
  const trafficCheckedAt = trafficCheckedMs ? fmtTime(trafficCheckedMs) : ''
  const trafficSupported = Boolean(model.traffic?.supported)
  const trafficHero = (() => {
    const t = model.traffic
    if (!t?.configured || t.error || !t.packages?.length) return null
    const pkg = t.packages[0]
    const exact = pkg.total > 0 ? Math.min(100, Math.max(0, (pkg.used / pkg.total) * 100)) : 0
    const pctText = pkg.total > 0 ? (exact < 1 ? exact.toFixed(2) : exact < 10 ? exact.toFixed(1) : String(Math.round(exact))) + '%' : '—'
    const tone: MetricTone = pkg.overflow > 0 || exact > 90 ? 'danger' : exact > 75 ? 'warning' : 'accent'
    let expire = ''
    if (pkg.end_time && trafficCheckedMs) {
      const endMs = new Date(pkg.end_time).getTime()
      if (!isNaN(endMs)) {
        const diff = endMs - trafficCheckedMs
        expire = diff <= 0 ? '已到期' : `剩余 ${Math.ceil(diff / 86400000)} 天`
      }
    }
    const statusPill = pkg.overflow > 0 ? { label: '已超额', tone: 'danger' as const }
      : expire === '已到期' ? { label: '已到期', tone: 'danger' as const }
        : expire ? { label: expire, tone: exact > 75 ? 'warn' as const : 'ok' as const } : null
    return { pkg, exact, pctText, tone, statusPill }
  })()
  const healthSurface = {
    ok: 'border-success/25 bg-success-soft',
    warn: 'border-warning/30 bg-warning-soft',
    danger: 'border-danger/30 bg-danger-soft',
    neutral: 'border-border bg-surface-secondary'
  } as const
  const healthIcon = {
    ok: 'bg-success text-white',
    warn: 'bg-warning text-white',
    danger: 'bg-danger text-white',
    neutral: 'bg-surface-tertiary text-muted'
  } as const

  return (
    <main className="flex min-w-0 flex-col gap-5 pb-6">
      <section className="relative overflow-hidden rounded-[24px] border border-border bg-surface shadow-[var(--card-shadow)]">
        <div className="pointer-events-none absolute -right-16 -top-24 size-72 rounded-full bg-accent/10 blur-3xl" />
        <div className="relative flex flex-wrap items-start justify-between gap-4 border-b border-separator px-5 py-4 xl:px-6">
          <div className="min-w-0">
            <div className="mb-2 flex items-center gap-2 text-[11px] font-medium uppercase tracking-[0.18em] text-accent"><span className="size-1.5 rounded-full bg-accent" />系统总览</div>
            <h1 className="text-2xl font-semibold tracking-tight text-foreground">仪表盘</h1>
            <p className="mt-1 text-sm text-muted">实时掌握服务器资源、网络活动和运行健康度</p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <SelectField ariaLabel="监控对象" className="w-[240px]" options={monitorOptions} value={model.nodeSel} onChange={(value) => model.setNodeSel(String(value))} />
            <Button size="sm" icon={Smartphone} onClick={() => model.setBindDlg(true)}>绑定 APP</Button>
            <Button size="sm" icon={Monitor} onClick={() => model.setWinBindDlg(true)}>绑定 Windows</Button>
          </div>
        </div>
        <div className={'relative grid items-stretch gap-3 px-5 py-3 xl:px-6 ' + (trafficSupported ? 'xl:grid-cols-2 2xl:grid-cols-[minmax(0,1fr)_minmax(0,1.15fr)_minmax(420px,.85fr)]' : 'xl:grid-cols-[minmax(0,1.2fr)_minmax(420px,.8fr)]')}>
          <div className={'flex flex-col justify-center rounded-2xl border p-4 ' + healthSurface[model.health.tone]}>
            <div className="flex items-start gap-3">
              <span className={'grid size-10 shrink-0 place-items-center rounded-xl shadow-sm ' + healthIcon[model.health.tone]}><Activity className="size-5" /></span>
              <div className="min-w-0">
                <p className="text-xs font-medium text-muted">系统健康度</p>
                <div className="mt-1 flex flex-wrap items-center gap-2"><h2 className="text-lg font-semibold text-foreground">{model.health.text}</h2><StatusPill label={model.remote ? '远程节点' : '本机'} tone={model.remote ? 'info' : 'ok'} /></div>
                <p className="mt-1 text-xs leading-5 text-muted">{model.remote ? 'Agent 每 15 秒上报一次基础指标' : '本机每 3 秒采样一次资源指标'}{!model.remote && model.host.uptime ? ' · 已运行 ' + fmtDuration(model.host.uptime) : ''}{model.remote && model.current.time ? ' · 最近上报 ' + fmtTime(model.current.time) : ''}</p>
              </div>
            </div>
          </div>
          {trafficSupported ? (
            <div className={'flex min-w-0 flex-col justify-between rounded-2xl border p-4 ' + (trafficHero?.tone === 'danger' ? 'border-danger/30 bg-danger-soft' : trafficHero?.tone === 'warning' ? 'border-warning/30 bg-warning-soft' : 'border-accent/25 bg-accent-soft')}>
              <div className="flex items-center justify-between gap-2">
                <p className="truncate text-xs font-medium text-muted">流量包{model.traffic?.provider_label ? ` · ${model.traffic.provider_label}` : ''}</p>
                <div className="flex shrink-0 items-center gap-1">
                  <Button size="sm" type="text" icon={RefreshCw} loading={model.trafficLoading} onClick={() => void model.refreshTraffic(true)} ariaLabel="刷新流量包" title="刷新流量包" />
                  <Button size="sm" type="text" onClick={() => setTrafficDetailOpen(true)}>详情</Button>
                </div>
              </div>
              <div className="mt-2 flex items-center gap-3">
                <span className={'grid size-10 shrink-0 place-items-center rounded-xl shadow-sm ' + (trafficHero?.tone === 'danger' ? 'bg-danger text-white' : trafficHero?.tone === 'warning' ? 'bg-warning text-white' : 'bg-accent text-white')}><Package className="size-5" /></span>
                {trafficHero ? (
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
                      <span className="font-mono text-xl font-semibold tracking-tight tabular-nums text-foreground">{fmtBytes(trafficHero.pkg.remaining)}</span>
                      <span className="text-xs text-muted">剩余可用</span>
                      {trafficHero.statusPill ? <StatusPill label={trafficHero.statusPill.label} tone={trafficHero.statusPill.tone} /> : null}
                    </div>
                    <p className="mt-0.5 truncate text-xs text-muted" title={trafficHero.pkg.name}>已用 {trafficHero.pctText}（{fmtBytes(trafficHero.pkg.used)} / {fmtBytes(trafficHero.pkg.total)}）{model.traffic!.packages.length > 1 ? ` · 共 ${model.traffic!.packages.length} 个包` : ''}</p>
                  </div>
                ) : !model.traffic || model.trafficLoading ? (
                  <div className="min-w-0 flex-1"><p className="text-sm font-medium text-foreground">正在查询流量包…</p><p className="mt-1 text-xs text-muted">向云厂商获取套餐用量</p></div>
                ) : !model.traffic.configured ? (
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-medium text-foreground">未配置云凭据</p>
                    <p className="mt-0.5 truncate text-xs text-muted">填写 AccessKey/SecretKey 查看套餐流量</p>
                  </div>
                ) : (
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-medium text-foreground">{model.traffic.error ? '流量包查询失败' : '暂无流量包数据'}</p>
                    <p className="mt-0.5 truncate text-xs text-muted" title={model.traffic.error || ''}>{model.traffic.error || '实例可能为按流量计费或无套餐包'}</p>
                  </div>
                )}
                {model.traffic && !trafficHero ? <Button size="sm" onClick={() => void model.openTrafficDlg()}>配置</Button> : null}
              </div>
              <div className="mt-2.5 h-1 overflow-hidden rounded-full bg-surface">
                <div className={'h-full rounded-full ' + (trafficHero?.tone === 'danger' ? 'bg-danger' : trafficHero?.tone === 'warning' ? 'bg-warning' : 'bg-accent')} style={{ width: `${trafficHero ? Math.max(trafficHero.pkg.used > 0 ? 1 : 0, trafficHero.exact) : 0}%` }} />
              </div>
            </div>
          ) : null}
          <div className={'grid grid-cols-2 gap-2 sm:grid-cols-4 ' + (trafficSupported ? 'xl:col-span-2 2xl:col-span-1' : '')}>
            <div className="flex flex-col justify-center rounded-2xl border border-border bg-surface-secondary px-3 py-2.5"><p className="text-[11px] text-muted">CPU</p><p className="mt-1 font-mono text-lg font-semibold tabular-nums">{fix(model.current.cpu)}%</p></div>
            <div className="flex flex-col justify-center rounded-2xl border border-border bg-surface-secondary px-3 py-2.5"><p className="text-[11px] text-muted">内存</p><p className="mt-1 font-mono text-lg font-semibold tabular-nums">{fix(model.current.mem_pct)}%</p></div>
            <div className="flex flex-col justify-center rounded-2xl border border-border bg-surface-secondary px-3 py-2.5"><p className="text-[11px] text-muted">负载</p><p className="mt-1 font-mono text-lg font-semibold tabular-nums">{model.current.load1 != null ? model.current.load1.toFixed(2) : '—'}</p></div>
            <div className="flex flex-col justify-center rounded-2xl border border-border bg-surface-secondary px-3 py-2.5"><p className="text-[11px] text-muted">磁盘</p><p className="mt-1 font-mono text-lg font-semibold tabular-nums">{!model.remote && model.diskMax != null ? model.diskMax + '%' : '—'}</p></div>
          </div>
        </div>
        {model.remote ? <div className="relative border-t border-separator px-5 py-2.5 text-xs text-muted xl:px-6">远程节点仅采集基础指标；磁盘与进程请用「节点管理」或终端。</div> : null}
      </section>

      <div className="grid gap-2.5 sm:grid-cols-2 xl:grid-cols-4">
        <DashboardMetric title="CPU 使用率" value={model.loaded ? fix(model.current.cpu) + '%' : '—'} hint="实时占用 · 阈值 85% 告警" icon={Cpu} tone={(model.current.cpu || 0) > 85 ? 'danger' : 'accent'} progress={model.current.cpu} />
        <DashboardMetric title="内存使用" value={fmtBytes(model.current.mem_used)} hint={'总量 ' + fmtBytes(model.current.mem_total) + ' · 使用率 ' + fix(model.current.mem_pct) + '%'} icon={MemoryStick} tone={(model.current.mem_pct || 0) > 85 ? 'danger' : 'success'} progress={model.current.mem_pct} />
        <DashboardMetric title="1 分钟负载" value={model.current.load1 != null ? model.current.load1.toFixed(2) : '—'} hint={'网络 ↓ ' + fmtBytes(model.current.recv) + '/s · ↑ ' + fmtBytes(model.current.sent) + '/s'} icon={Gauge} tone={model.loadTone === 'ok' ? 'accent' : model.loadTone === 'warn' ? 'warning' : 'danger'} />
        <DashboardMetric title="系统环境" value={[model.host.platform, model.host.platform_version].filter(Boolean).join(' ') || '—'} hint={model.remote ? '远程节点 · ' + (model.host.hostname || '—') : (model.host.hostname || '本机') + (model.host.kernel_version ? ' · 内核 ' + model.host.kernel_version + (model.host.kernel_arch ? ' (' + model.host.kernel_arch + ')' : '') : '')} icon={Server} />
      </div>

      <div className="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1.35fr)_minmax(360px,.65fr)]">
        <Panel title="资源趋势" description="CPU 与内存 · 最近 120 个采样点" icon={Activity} actions={<div className="flex items-center gap-1.5 text-[11px] text-muted"><span className="size-2 rounded-full bg-accent" />CPU <span className="ml-1 size-2 rounded-full bg-success" />内存</div>}><EChart height={248} label="CPU 与内存走势" option={cpuOption} /></Panel>
        <Panel title="网络活动" description="下载 / 上传 · 每秒速率" icon={TrendingUp} actions={<StatusPill label="实时" tone="info" />}>
          <EChart height={205} label="网络流量走势" option={netOption} />
          <div className="grid grid-cols-2 gap-2 border-t border-separator pt-3">
            <div className="rounded-xl bg-surface-secondary px-3 py-2.5"><div className="flex items-center gap-1.5 text-xs text-muted"><ArrowDown className="size-3.5 text-accent" />下载</div><p className="mt-1 font-mono text-sm font-semibold">{fmtBytes(model.current.recv)}/s</p></div>
            <div className="rounded-xl bg-surface-secondary px-3 py-2.5"><div className="flex items-center gap-1.5 text-xs text-muted"><ArrowUp className="size-3.5 text-warning" />上传</div><p className="mt-1 font-mono text-sm font-semibold">{fmtBytes(model.current.sent)}/s</p></div>
          </div>
        </Panel>
      </div>
      <Dialog open={trafficDetailOpen} onOpenChange={setTrafficDetailOpen} title="流量包详情" width={980} showFooter={false}>
        <div className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs text-muted">{model.traffic?.provider_label || '轻量服务器套餐流量包用量（腾讯云 / 阿里云 / 华为云）'}</span>
            <div className="flex items-center gap-2">
              <Button size="sm" type="text" icon={RefreshCw} loading={model.trafficLoading} onClick={() => void model.refreshTraffic(true)}>刷新</Button>
              <Button size="sm" onClick={() => void model.openTrafficDlg()}>配置</Button>
            </div>
          </div>
          {!model.traffic ? (
            <div className="rounded-2xl border border-dashed border-border bg-surface-secondary/40 px-4 py-6 text-center text-xs text-muted">{model.trafficLoading ? '正在查询流量包用量…' : '暂无流量包数据'}</div>
          ) : !model.traffic.configured ? (
            <Alert tone="neutral">未配置流量包查询：点击「配置」，填写监控对象所在云账号的 AccessKey/SecretKey（当前仅支持腾讯云轻量、阿里云轻量、华为云 Flexus L）。</Alert>
          ) : model.traffic.error ? (
            <Alert tone="warn"><span className="whitespace-pre-wrap">{model.traffic.error}</span></Alert>
          ) : (
            <div className="flex min-w-0 flex-col gap-3">
              <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-xl bg-surface-secondary/70 px-3.5 py-2 text-xs">
                <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1.5 text-muted">
                  {model.traffic.region ? <span className="inline-flex items-center gap-1.5">地域<span className="rounded-md bg-surface px-1.5 py-0.5 font-mono text-[11px] text-foreground">{model.traffic.region}</span></span> : null}
                  {model.traffic.instance_id ? <span className="inline-flex min-w-0 items-center gap-1.5">实例<span className="max-w-[220px] truncate rounded-md bg-surface px-1.5 py-0.5 font-mono text-[11px] text-foreground sm:max-w-[320px]" title={model.traffic.instance_id}>{model.traffic.instance_id}</span></span> : null}
                </div>
                {trafficCheckedAt ? <span className="shrink-0 font-mono text-[11px] text-muted">更新于 {trafficCheckedAt}</span> : null}
              </div>
              <div className={'grid min-w-0 gap-3 ' + (model.traffic.packages.length > 1 ? 'xl:grid-cols-2' : '')}>
                {model.traffic.packages.map((pkg, idx) => <TrafficPackageCard key={`${pkg.name}-${idx}`} pkg={pkg} checkedAtMs={trafficCheckedMs} />)}
              </div>
              {model.traffic.packages.length === 0 ? <Alert tone="neutral">云账号下未查询到流量包数据（实例可能为按流量计费或无套餐流量包）。</Alert> : null}
            </div>
          )}
        </div>
      </Dialog>

      {!model.remote ? <div className="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,.9fr)_minmax(0,1.1fr)]">
        <Panel title="存储空间" description={model.diskDesc} icon={HardDrive} actions={model.diskMax != null ? <StatusPill label={'最高 ' + model.diskMax + '%'} tone={model.pctTone(model.diskMax)} /> : null} flush><DataTable columns={diskColumns} rows={model.disks} rowKey={(row) => row.mount} emptyTitle="未检测到磁盘信息" ariaLabel="磁盘用量" /></Panel>
        <Panel title="高占用进程" description="按当前 CPU 占用排序" icon={Cpu} actions={<StatusPill label={model.procs.length + ' 个进程'} tone="neutral" />} flush><DataTable columns={processColumns} rows={model.procs} rowKey={(row) => String(row.pid)} emptyTitle="暂无进程数据" ariaLabel="Top 进程" /></Panel>
      </div> : null}

      <Dialog open={model.trafficDlg} onOpenChange={model.setTrafficDlg} title="流量包查询配置" width={520} okText="保存" confirmLoading={model.trafficSaving} onOk={() => void model.saveTraffic()}>
        {/* 包一层 form：密码字段须在表单内（Chromium 密码表单规范），回车等价于保存；
            密码表单还须有（可隐藏的）用户名字段，否则控制台告警 */}
        <form className="flex flex-col gap-3" onSubmit={(e) => { e.preventDefault(); void model.saveTraffic() }}>
          <input type="text" name="trafficAccount" autoComplete="username" hidden aria-hidden="true" tabIndex={-1} />
          <Alert tone="neutral">填写监控对象（{model.nodeSel === 'local' ? '本机' : '远程节点'}）所在云账号的 API 凭据，仅用于查询轻量服务器流量包。凭据加密存储，不会明文回显。</Alert>
          <FormField label="云服务商" required>
            <SelectField ariaLabel="云服务商" options={TRAFFIC_PROVIDERS.map((p) => ({ value: p.value, label: p.label }))} value={model.trafficForm.provider} onChange={(value) => model.setTrafficForm((f) => ({ ...f, provider: String(value) }))} />
          </FormField>
          <div className="grid gap-3 sm:grid-cols-2">
            <FormField label="AccessKey" required help={model.traffic?.configured ? '已保存过凭据，留空沿用旧值' : '云厂商 API 访问密钥 AK'}>
              <Input value={model.trafficForm.access_key} onChange={(value) => model.setTrafficForm((f) => ({ ...f, access_key: value }))} placeholder="AccessKey" autoComplete="off" />
            </FormField>
            <FormField label="SecretKey" required help="云厂商 API 访问密钥 SK；留空沿用旧值">
              <Input type="password" value={model.trafficForm.secret_key} onChange={(value) => model.setTrafficForm((f) => ({ ...f, secret_key: value }))} placeholder="SecretKey" autoComplete="new-password" />
            </FormField>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <FormField label="地域 ID" help={trafficProviderMeta?.regionHelp}>
              <Input value={model.trafficForm.region} onChange={(value) => model.setTrafficForm((f) => ({ ...f, region: value }))} placeholder="如 cn-hangzhou" />
            </FormField>
            <FormField label="实例 ID" help={trafficProviderMeta?.instanceHelp}>
              <Input value={model.trafficForm.instance_id} onChange={(value) => model.setTrafficForm((f) => ({ ...f, instance_id: value }))} />
            </FormField>
          </div>
          {model.nodeSel === 'local' ? <div><Button size="sm" type="text" loading={model.trafficDetecting} onClick={() => void model.detectTraffic()}>自动探测（本机元数据）</Button></div> : <Alert tone="neutral">远程节点无法自动探测：请手动填写服务商、地域与实例 ID。</Alert>}
        </form>
      </Dialog>

      <AppBindDialog open={model.bindDlg} onOpenChange={model.setBindDlg} />
      <WindowsBindDialog open={model.winBindDlg} onOpenChange={model.setWinBindDlg} />
    </main>
  )
}
