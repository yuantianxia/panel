import { Cpu, Database, MemoryStick, Monitor, Package, RefreshCw, Smartphone, TrendingUp } from 'lucide-react'
import { AppBindDialog } from '../../components/AppBindDialog'
import { Alert, Button, DataTable, Dialog, FormField, Input, PageHeader, Panel, Progress, SelectField, StatCard, StatusPill, type DataTableColumn } from '../../components/kit'
import { EChart, lineChartOption, networkChartOption } from '../../components/kit/EChart'
import { themeStore } from '../../app/stores/theme'
import { useStore } from '../../app/stores/react'
import { fmtBytes, fmtDuration, fmtTime } from '../../utils'
import { useDashboardModel, TRAFFIC_PROVIDERS, type DiskRow, type ProcessRow, type TrafficPackage } from './useDashboardModel'

const fix = (value?: number) => value == null ? '-' : value.toFixed(1)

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

  // ---- 流量包详情卡片 ----
  const trafficPct = (pkg: TrafficPackage) => pkg.total > 0 ? Math.min(100, Math.round((pkg.used / pkg.total) * 100)) : 0
  const trafficColor = (pkg: TrafficPackage) => {
    const pct = trafficPct(pkg)
    return pct > 90 ? 'danger' : pct > 75 ? 'warning' : 'accent'
  }
  const trafficPeriod = (pkg: TrafficPackage) => {
    const start = pkg.start_time ? new Date(pkg.start_time) : null
    const end = pkg.end_time ? new Date(pkg.end_time) : null
    const fmt = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
    if (!start || !end || isNaN(start.getTime()) || isNaN(end.getTime())) return ''
    return `${fmt(start)} ~ ${fmt(end)}`
  }
  const trafficStatus = (pkg: TrafficPackage) => pkg.status === 'NETWORK_NORMAL' ? { tone: 'ok' as const, text: '正常' } : pkg.status ? { tone: 'warn' as const, text: pkg.status } : null
  const trafficProviderMeta = TRAFFIC_PROVIDERS.find((p) => p.value === model.trafficForm.provider)

  return (
    <main className="flex min-w-0 flex-col gap-4">
      <PageHeader title="仪表盘" description="实时资源指标、运行概览与健康状态" actions={<div className="flex flex-wrap items-center gap-2"><SelectField ariaLabel="监控对象" className="w-[240px]" options={monitorOptions} value={model.nodeSel} onChange={(value) => model.setNodeSel(String(value))} /><Button size="sm" icon={Smartphone} onClick={() => model.setBindDlg(true)}>绑定 APP</Button></div>} />
      <Panel dense>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3"><StatusPill label={model.health.text} tone={model.health.tone} /><span className="text-xs text-muted">{model.remote ? '远程节点 · Agent 每 15 秒上报一次' : '本机（面板所在服务器）· 每 3 秒采样'}{!model.remote && model.host.uptime ? ` · 已运行 ${fmtDuration(model.host.uptime)}` : ''}{model.remote && model.current.time ? ` · 最近上报 ${fmtTime(model.current.time)}` : ''}</span></div>
        </div>
        <div className="mt-3 flex flex-wrap gap-2">
          <StatusPill label={`CPU ${fix(model.current.cpu)}%`} tone={model.pctTone(model.current.cpu)} />
          <StatusPill label={`内存 ${fix(model.current.mem_pct)}%`} tone={model.pctTone(model.current.mem_pct)} />
          <StatusPill label={`负载 ${model.current.load1 != null ? model.current.load1.toFixed(2) : '-'}`} tone={model.loadTone} />
          {!model.remote && model.diskMax != null ? <StatusPill label={`磁盘 ${model.diskMax}%`} tone={model.pctTone(model.diskMax)} /> : null}
        </div>
        {model.remote ? <p className="mt-3 text-xs text-muted">远程节点仅采集基础指标；磁盘与进程请用「节点管理」或终端。</p> : null}
      </Panel>

      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard title="CPU 使用率" value={model.loaded ? `${fix(model.current.cpu)}%` : '—'} icon={Cpu} tone={(model.current.cpu || 0) > 85 ? 'danger' : 'default'} hint="实时占用 · 阈值 85% 告警" />
        <StatCard title="内存" value={fmtBytes(model.current.mem_used)} icon={MemoryStick} tone={(model.current.mem_pct || 0) > 85 ? 'danger' : 'default'} hint={`共 ${fmtBytes(model.current.mem_total)} · 使用率 ${fix(model.current.mem_pct)}%`} />
        <StatCard title="1 分钟负载" value={model.current.load1 != null ? model.current.load1.toFixed(2) : '-'} icon={TrendingUp} tone={model.loadTone === 'ok' ? 'default' : model.loadTone === 'warn' ? 'warning' : 'danger'} hint={`网络 ↓ ${fmtBytes(model.current.recv)}/s · ↑ ${fmtBytes(model.current.sent)}/s`} />
        <StatCard title="系统环境" value={[model.host.platform, model.host.platform_version].filter(Boolean).join(' ') || '-'} icon={Monitor} hint={model.remote ? `远程节点 · ${model.host.hostname || '-'}` : `${model.host.hostname || '本机'}${model.host.kernel_version ? ` · 内核 ${model.host.kernel_version} (${model.host.kernel_arch})` : ''}`} />
      </div>

      <div className="grid min-w-0 gap-4 xl:grid-cols-2">
        <Panel title="CPU / 内存走势" description="实时曲线 · 百分比" icon={Cpu}><EChart label="CPU 与内存走势" option={cpuOption} /></Panel>
        <Panel title="网络流量" description="下载 / 上传 每秒速率" icon={TrendingUp}><EChart label="网络流量走势" option={netOption} /></Panel>
      </div>

      {/* 云功能卡片：仅当监控对象受支持（本机识别为三家云厂，或已手动配置凭据）时显示 */}
      {model.traffic?.supported ? (
      <Panel title="流量包详情" description={model.traffic?.provider_label || '轻量服务器套餐流量包用量（腾讯云 / 阿里云 / 华为云）'} icon={Package}
        actions={<div className="flex items-center gap-2"><Button size="sm" type="text" icon={RefreshCw} onClick={() => void model.refreshTraffic()} aria-label="刷新流量包">刷新</Button><Button size="sm" onClick={() => void model.openTrafficDlg()}>配置</Button></div>}>
        {!model.traffic || !model.traffic.configured ? (
          <Alert tone="neutral">未配置流量包查询：点击右上角「配置」，填写监控对象所在云账号的 AccessKey/SecretKey（当前仅支持腾讯云轻量、阿里云轻量、华为云 Flexus L）。</Alert>
        ) : model.traffic.error ? (
          <Alert tone="warn"><span className="whitespace-pre-wrap">{model.traffic.error}</span></Alert>
        ) : (
          <div className="flex flex-col gap-3">
            {model.traffic.region || model.traffic.instance_id ? <p className="text-xs text-muted">{model.traffic.provider_label} · {model.traffic.region || '-'} · {model.traffic.instance_id || '-'} · 更新于 {fmtTime(model.traffic.checked_at)}</p> : null}
            {model.traffic.packages.map((pkg, idx) => {
              const st = trafficStatus(pkg)
              return (
                <div key={`${pkg.name}-${idx}`} className="flex min-w-0 flex-col gap-1.5">
                  <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1">
                    <div className="flex min-w-0 items-center gap-2"><span className="truncate text-sm font-medium text-foreground">{pkg.name || '流量包'}</span>{st ? <StatusPill label={st.text} tone={st.tone} /> : null}</div>
                    <span className="font-mono text-xs text-muted">已用 {fmtBytes(pkg.used)} / 总量 {fmtBytes(pkg.total)}</span>
                  </div>
                  <Progress value={trafficPct(pkg)} color={trafficColor(pkg)} />
                  <div className="flex flex-wrap items-center justify-between gap-x-3 text-xs text-muted">
                    <span>剩余 {fmtBytes(pkg.remaining)}{pkg.overflow > 0 ? ` · 超额 ${fmtBytes(pkg.overflow)}` : ''}</span>
                    {trafficPeriod(pkg) ? <span>{trafficPeriod(pkg)}</span> : null}
                  </div>
                </div>
              )
            })}
            {model.traffic.packages.length === 0 ? <Alert tone="neutral">云账号下未查询到流量包数据（实例可能为按流量计费或无套餐流量包）。</Alert> : null}
          </div>
        )}
      </Panel>
      ) : null}

      {!model.remote ? <div className="grid min-w-0 gap-4 xl:grid-cols-2">
        <Panel title="磁盘" description={model.diskDesc} icon={Database} flush><DataTable columns={diskColumns} rows={model.disks} rowKey={(row) => row.mount} emptyTitle="未检测到磁盘信息" ariaLabel="磁盘用量" /></Panel>
        <Panel title="CPU 占用 Top 进程" description="按当前占用排序" icon={Cpu} flush><DataTable columns={processColumns} rows={model.procs} rowKey={(row) => String(row.pid)} emptyTitle="暂无进程数据" ariaLabel="Top 进程" /></Panel>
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
    </main>
  )
}
