import { Eye } from 'lucide-react'
import { Button, DataTable, StatusPill, type DataTableColumn } from '../../../components/kit'
import { fmtTime } from '../../../utils'
import type { ScanHistoryRow, SecurityModel } from '../useSecurityModel'

const chipClass = 'rounded-md border border-border bg-surface-secondary px-1.5 py-0.5 font-mono text-[11px] text-muted'

export function HistoryPanel({ model }: { model: SecurityModel }) {
  const columns: DataTableColumn<ScanHistoryRow>[] = [
    { key: 'time', header: '扫描时间', width: 180, cell: (row) => <span className="font-mono text-xs">{fmtTime(row.started_at)}</span> },
    {
      key: 'status',
      header: '状态',
      width: 100,
      cell: (row) => (
        <StatusPill
          label={row.status === 'done' ? '完成' : row.status === 'failed' ? '失败' : '进行中'}
          tone={row.status === 'done' ? 'ok' : row.status === 'failed' ? 'danger' : 'info'}
        />
      )
    },
    { key: 'components', header: '组件', width: 84, align: 'end', cell: (row) => <span className="font-mono text-xs">{row.component_count}</span> },
    { key: 'high', header: '高危', width: 80, align: 'end', cell: (row) => <span className={`font-mono text-xs font-semibold ${row.high_count > 0 ? 'text-danger' : 'text-muted'}`}>{row.high_count}</span> },
    { key: 'med', header: '中危', width: 80, align: 'end', cell: (row) => <span className={`font-mono text-xs ${row.med_count > 0 ? 'text-warning' : 'text-muted'}`}>{row.med_count}</span> },
    { key: 'low', header: '低危', width: 80, align: 'end', cell: (row) => <span className="font-mono text-xs text-muted">{row.low_count}</span> },
    {
      key: 'source',
      header: '数据源',
      cell: (row) => (
        <div className="flex flex-wrap items-center gap-1.5">
          {row.osv_ok ? <span className={chipClass}>OSV</span>
            : row.osv_attempted ? <StatusPill label="OSV 不可用" tone="warn" />
              : <span className={chipClass}>未匹配</span>}
          {row.summary && !row.summary.startsWith('本轮共盘点') ? <span className={chipClass}>AI 报告</span> : null}
        </div>
      )
    },
    {
      key: 'actions',
      header: '操作',
      width: 110,
      align: 'end',
      cell: (row) => (
        row.status === 'done' ? (
          <Button size="sm" type="text" icon={Eye} onClick={() => model.viewHistoryScan(row)}>
            查看发现
          </Button>
        ) : <span className="text-xs text-muted">-</span>
      )
    }
  ]

  return (
    <section className="flex min-w-0 flex-col gap-3 rounded-2xl bg-surface p-4 shadow-[var(--card-shadow)]">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold text-foreground">扫描历史</h2>
          <p className="mt-0.5 text-xs text-muted">保留最近 20 次扫描记录，可点击任意已完成记录回看该次发现</p>
        </div>
      </div>

      <DataTable
        columns={columns}
        rows={model.historyRows}
        rowKey={(row, index) => String(row.id ?? row.started_at ?? index)}
        emptyTitle="暂无扫描记录"
        emptyDescription="点击上方「立即扫描」后，历史记录会保存在这里。"
        ariaLabel="扫描历史"
      />
    </section>
  )
}
