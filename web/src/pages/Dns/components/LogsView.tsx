import { CheckCircle2, CircleSlash, FileText, RefreshCw, Trash2, XCircle } from 'lucide-react'
import { Button, CardPager, DataTable, FormField, Input, Panel, SelectField, StatusPill, type CardPagerState, type DataTableColumn } from '../../../components/kit'
import { fmtTime, type DNSLog } from '../useDnsModel'
import type { DnsModel } from '../useDnsModel'

const actionNames: Record<string, string> = { create: '新建', update: '更新', delete: '删除', skip: '跳过' }

export function LogsView({ model }: { model: DnsModel }) {
  const totalPages = Math.max(1, Math.ceil(model.logTotal / model.logPageSize))
  const pager: CardPagerState = {
    page: model.logPage,
    totalPages,
    pageSize: model.logPageSize,
    total: model.logTotal,
    reset: () => model.changeLogPage(1),
    change: (next) => model.changeLogPage(Math.max(1, Math.min(totalPages, next))),
    slice: (items) => items.slice(0)
  }

  const tiles = [
    { key: 'all', label: '全部操作', value: model.logStats.total, icon: FileText, active: !model.logStatus, valueClass: 'text-foreground' },
    { key: 'success', label: '成功', value: model.logStats.success, icon: CheckCircle2, active: model.logStatus === 'success', valueClass: 'text-success' },
    { key: 'failed', label: '失败', value: model.logStats.failed, icon: XCircle, active: model.logStatus === 'failed', valueClass: model.logStats.failed ? 'text-danger' : 'text-foreground' },
    { key: 'skipped', label: '跳过', value: model.logStats.skipped, icon: CircleSlash, active: model.logStatus === 'skipped', valueClass: 'text-warning' }
  ]

  const columns: DataTableColumn<DNSLog>[] = [
    { key: 'time', header: '时间', width: 170, cell: (row) => <span className="whitespace-nowrap font-mono text-xs text-muted">{fmtTime(row.created_at)}</span> },
    { key: 'site', header: '来源', width: 110, cell: (row) => row.site ? <StatusPill label={row.site} tone="neutral" /> : <span className="text-xs text-muted">手动/系统</span> },
    { key: 'domain', header: '域名', width: 190, cell: (row) => <span className="block max-w-[190px] truncate font-mono text-xs font-medium" title={row.domain}>{row.domain}</span> },
    { key: 'type', header: '类型', width: 76, cell: (row) => <span className="font-mono text-xs">{row.record_type || '—'}</span> },
    { key: 'value', header: '记录值', width: 170, cell: (row) => <span className="block max-w-[170px] truncate font-mono text-xs text-muted" title={row.value}>{row.value || '—'}</span> },
    {
      key: 'action', header: '动作', width: 88,
      cell: (row) => <StatusPill label={actionNames[row.action] || row.action || '—'} tone={row.action === 'delete' ? 'warn' : row.action === 'skip' ? 'neutral' : 'info'} />
    },
    {
      key: 'status', header: '状态', width: 88,
      cell: (row) => row.status === 'success'
        ? <StatusPill label="成功" tone="ok" />
        : row.status === 'skipped'
          ? <StatusPill label="跳过" tone="neutral" />
          : <StatusPill label="失败" tone="danger" />
    },
    { key: 'message', header: '说明', cell: (row) => <span className={`text-xs ${row.status !== 'success' && row.message ? 'text-danger' : 'text-muted'}`}>{row.message || '—'}</span> }
  ]

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <div className="grid grid-cols-2 gap-3 xl:grid-cols-4">
        {tiles.map((tile) => {
          const Icon = tile.icon
          return (
            <button
              key={tile.key}
              type="button"
              onClick={() => model.setLogStatus(tile.key === 'all' ? '' : tile.key)}
              aria-pressed={tile.active}
              className={`flex items-center justify-between rounded-2xl border bg-surface px-4 py-3 text-left shadow-[var(--card-shadow)] transition-colors ${
                tile.active ? 'border-accent/50 ring-1 ring-accent/20' : 'border-transparent hover:border-border'
              }`}
            >
              <div>
                <p className="text-xs text-muted">{tile.label}</p>
                <p className={`mt-1 text-2xl font-semibold tabular-nums ${tile.valueClass}`}>{tile.value}</p>
              </div>
              <span className={`grid size-9 place-items-center rounded-xl ${tile.active ? 'bg-accent-soft text-accent' : 'bg-surface-tertiary text-muted'}`}>
                <Icon className="size-4" />
              </span>
            </button>
          )
        })}
      </div>

      <Panel
        title="解析操作日志"
        description="手动变更与网站自动解析留痕，筛选与分页均在服务端执行"
        icon={FileText}
        flush
        actions={
          <div className="flex items-center gap-1.5">
            <Button size="sm" icon={RefreshCw} loading={model.logLoading} onClick={() => void model.loadLogs()}>刷新</Button>
            <Button size="sm" type="danger-ghost" icon={Trash2} disabled={!model.logStats.total} onClick={() => void model.clearLogs()}>清空日志</Button>
          </div>
        }
      >
        <div className="grid items-end gap-3 border-b border-separator px-3.5 py-3 sm:grid-cols-2 xl:grid-cols-[170px_170px_minmax(220px,1fr)]">
          <FormField label="状态">
            <SelectField
              ariaLabel="日志状态筛选"
              options={[{ value: 'all', label: '全部状态' }, { value: 'success', label: '成功' }, { value: 'failed', label: '失败' }, { value: 'skipped', label: '跳过' }]}
              value={model.logStatus || 'all'}
              onChange={(value) => model.setLogStatus(String(value) === 'all' ? '' : String(value))}
            />
          </FormField>
          <FormField label="动作">
            <SelectField
              ariaLabel="日志动作筛选"
              options={[{ value: 'all', label: '全部动作' }, { value: 'create', label: '新建' }, { value: 'update', label: '更新' }, { value: 'delete', label: '删除' }, { value: 'skip', label: '跳过' }]}
              value={model.logAction || 'all'}
              onChange={(value) => model.setLogAction(String(value) === 'all' ? '' : String(value))}
            />
          </FormField>
          <FormField label="关键词">
            <Input value={model.logKeyword} onChange={model.setLogKeyword} placeholder="搜索域名、记录值或失败原因（300ms 防抖）" aria-label="日志关键词搜索" />
          </FormField>
        </div>

        <div className="px-3.5 pt-3.5">
          <DataTable columns={columns} rows={model.logs} rowKey={(row, index) => String(row.id ?? `${row.created_at}-${row.domain}-${index}`)} loading={model.logLoading} emptyTitle="暂无解析日志" emptyDescription="解析记录变更与建站自动解析操作会记录在这里。" ariaLabel="解析日志" />
        </div>
        <div className="px-3.5 pb-3.5">
          <CardPager pager={pager} label={`共 ${model.logTotal} 条 · 每页 ${model.logPageSize} 条 · 第 ${model.logPage} / ${totalPages} 页`} />
        </div>
      </Panel>
    </div>
  )
}
