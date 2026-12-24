import { useMemo, useState } from 'react'
import { ArrowLeft, ChevronDown, Download, EyeOff, RotateCcw, Search, Wrench } from 'lucide-react'
import {
  Alert, Button, CardPager, DataTable, DropdownMenu, Input, Segmented, SelectField, StatusPill, useCardPager,
  type DataTableColumn
} from '../../../components/kit'
import { fmtTime } from '../../../utils'
import { cveCount, cveList, kindLabel, openCve, sevLabel, sevTone } from '../security-utils'
import { sevOptions, sourceFilterOptions, type SecurityModel, type VulnFinding } from '../useSecurityModel'

const FINDINGS_PAGE_SIZE = 15
const cveChip = 'cursor-pointer rounded-md border border-border bg-surface-secondary px-1.5 py-0.5 font-mono text-[11px] hover:text-accent'

export function FindingsPanel({ model }: { model: SecurityModel }) {
  const kindOptions = useMemo(() => [
    { label: '全部类型', value: '__all__' },
    ...model.availableKinds.map((k) => ({ label: kindLabel(k), value: k }))
  ], [model.availableKinds])

  const sourceSelectOptions = useMemo(
    () => sourceFilterOptions.map((opt) => ({ ...opt, value: opt.value || '__all__' })),
    []
  )

  const pager = useCardPager(model.filteredRows.length, FINDINGS_PAGE_SIZE)
  const filterKey = `${model.viewingScan?.id || 'latest'}|${model.search}|${model.sevFilter}|${model.kindFilter}|${model.sourceFilter}|${model.showIgnored}`
  const [lastFilterKey, setLastFilterKey] = useState(filterKey)
  if (lastFilterKey !== filterKey) {
    setLastFilterKey(filterKey)
    pager.change(1)
  }

  const pageRows = pager.slice(model.filteredRows)
  const pageIds = pageRows.map((row) => row.id)
  const selectedInPage = pageIds.filter((id) => model.selectedSet.has(id)).length
  const allPageSelected = pageIds.length > 0 && selectedInPage === pageIds.length
  const somePageSelected = selectedInPage > 0 && !allPageSelected

  const canWrite = model.auth.role !== 'viewer'
  const isAdmin = model.auth.role === 'admin'
  const fixTargets = model.filteredFixableComponents

  const columns: DataTableColumn<VulnFinding>[] = [
    ...(canWrite ? [{
      key: 'select',
      width: 44,
      header: (
        <input
          type="checkbox"
          aria-label="全选当前页漏洞发现"
          className="size-3.5 accent-[var(--accent)]"
          checked={allPageSelected}
          ref={(el) => { if (el) el.indeterminate = somePageSelected }}
          onChange={(e) => model.setPageSelected(pageIds, e.target.checked)}
        />
      ),
      cell: (row: VulnFinding) => (
        <input
          type="checkbox"
          aria-label={`选择组件 ${row.component}`}
          className="size-3.5 accent-[var(--accent)]"
          checked={model.selectedSet.has(row.id)}
          onChange={() => model.toggleSelect(row.id)}
        />
      )
    } satisfies DataTableColumn<VulnFinding>] : []),
    {
      key: 'component',
      header: '组件',
      width: 220,
      cell: (row) => (
        <div className="min-w-0">
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => model.openDetail(row)}
              className="cursor-pointer truncate text-left font-semibold text-foreground hover:text-accent"
              title={row.component}
            >
              {row.component}
            </button>
            {row.ignored ? <StatusPill label="已忽略" tone="neutral" /> : null}
          </div>
          <div className="mt-1 flex flex-wrap items-center gap-1.5">
            {row.kind ? <span className="rounded bg-surface-secondary px-1.5 py-0.5 text-[10px] text-muted">{kindLabel(row.kind)}</span> : null}
            <span className="truncate font-mono text-[11px] text-muted" title={row.version}>{row.version || '-'}</span>
          </div>
        </div>
      )
    },
    {
      key: 'severity',
      header: '严重度',
      width: 108,
      cell: (row) => (
        <div>
          <StatusPill label={sevLabel(row.severity)} tone={sevTone(row.severity)} />
          {row.cvss ? <div className="mt-1 font-mono text-[11px] text-muted">CVSS {row.cvss}</div> : null}
        </div>
      )
    },
    {
      key: 'cve',
      header: 'CVE',
      width: 220,
      cell: (row) => {
        const list = cveList(row.cve_ids, 2)
        const total = cveCount(row.cve_ids)
        return (
          <div className="flex flex-wrap items-center gap-1">
            {list.map((cve) => (
              <button key={cve} type="button" className={cveChip} onClick={() => openCve(cve)}>{cve}</button>
            ))}
            {total > 2 ? (
              <button type="button" className="cursor-pointer text-[11px] text-accent hover:underline" onClick={() => model.openDetail(row)}>
                +{total - 2}
              </button>
            ) : null}
            {total === 0 ? <span className="text-xs text-muted">-</span> : null}
          </div>
        )
      }
    },
    {
      key: 'title',
      header: '概述',
      cell: (row) => (
        <div className="min-w-0">
          <div className="line-clamp-2 text-xs text-foreground">{row.title || '-'}</div>
          {row.note ? <div className="mt-0.5 line-clamp-1 text-[11px] text-muted">{row.note}</div> : null}
        </div>
      )
    },
    {
      key: 'source',
      header: '来源',
      width: 78,
      cell: (row) => (
        <span className="rounded-md border border-border bg-surface-secondary px-1.5 py-0.5 font-mono text-[11px] text-muted">
          {row.source === 'osv' ? 'OSV' : 'AI'}
        </span>
      )
    },
    {
      key: 'actions',
      header: '操作',
      width: isAdmin ? 176 : 124,
      align: 'end',
      cell: (row) => (
        <div className="flex items-center justify-end gap-0.5">
          <Button type="text" size="sm" onClick={() => model.openDetail(row)}>详情</Button>
          {canWrite ? (
            <Button type="text" size="sm" onClick={() => void model.toggleIgnore(row)}>
              {row.ignored ? '恢复' : '忽略'}
            </Button>
          ) : null}
          {isAdmin && row.kind === 'system_pkg' && !model.viewingScan ? (
            <Button type="danger-ghost" size="sm" onClick={() => void model.confirmFix([row.component])}>升级</Button>
          ) : null}
        </div>
      )
    }
  ]

  return (
    <section className="flex min-w-0 flex-col gap-3 rounded-2xl bg-surface p-4 shadow-[var(--card-shadow)]">
      {/* 历史扫描回看提示条 */}
      {model.viewingScan ? (
        <Alert tone="info" title={`正在查看历史扫描 #${model.viewingScan.id}（${fmtTime(model.viewingScan.started_at)}）`}>
          <div className="mt-1.5 flex flex-wrap items-center justify-between gap-2">
            <span>历史快照仅支持查阅与导出；如需执行系统包一键升级，请先返回最新一次扫描。</span>
            <Button size="sm" icon={ArrowLeft} onClick={model.backToLatestScan}>返回最新扫描</Button>
          </div>
        </Alert>
      ) : null}

      {/* 工具栏 */}
      <div className="flex flex-wrap items-center justify-between gap-2.5">
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative w-56 sm:w-64">
            <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted" />
            <Input
              value={model.search}
              onChange={model.setSearch}
              placeholder="搜索组件 / CVE / 概述…"
              className="pl-8"
            />
          </div>
          <Segmented options={sevOptions} value={model.sevFilter} onChange={model.setSevFilter} />
          {kindOptions.length > 2 ? (
            <SelectField
              className="w-36"
              ariaLabel="组件类型筛选"
              placeholder="全部类型"
              options={kindOptions}
              value={model.kindFilter || '__all__'}
              onChange={(v) => {
                const next = Array.isArray(v) ? '' : v
                model.setKindFilter(next === '__all__' ? '' : next)
              }}
            />
          ) : null}
          <SelectField
            className="w-32"
            ariaLabel="数据来源筛选"
            placeholder="全部来源"
            options={sourceSelectOptions}
            value={model.sourceFilter || '__all__'}
            onChange={(v) => {
              const next = Array.isArray(v) ? '' : v
              model.setSourceFilter(next === '__all__' ? '' : next)
            }}
          />
          <label className="flex cursor-pointer items-center gap-1.5 text-xs text-muted select-none">
            <input
              type="checkbox"
              className="size-3.5 accent-[var(--accent)]"
              checked={model.showIgnored}
              onChange={(e) => model.setShowIgnored(e.target.checked)}
            />
            显示已忽略{model.ignoredCount > 0 ? ` (${model.ignoredCount})` : ''}
          </label>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {model.filteredRows.length > 0 ? (
            <DropdownMenu
              trigger={<><Download className="size-3.5" />导出<ChevronDown className="size-3" /></>}
              triggerClassName="button button--sm button--secondary inline-flex items-center gap-1.5 whitespace-nowrap"
              items={[
                { id: 'csv', label: '导出当前筛选为 CSV' },
                { id: 'json', label: '导出当前筛选为 JSON' }
              ]}
              onAction={(id) => {
                if (id === 'csv') model.exportCsv()
                if (id === 'json') model.exportJson()
              }}
            />
          ) : null}
          {isAdmin ? <Button size="sm" onClick={() => void model.openFixLog()}>升级日志</Button> : null}
          {isAdmin && !model.viewingScan && fixTargets.length > 0 ? (
            <Button
              type="danger"
              size="sm"
              icon={Wrench}
              loading={model.fixJob.running}
              onClick={() => void model.confirmFix(fixTargets)}
            >
              一键升级修复（{fixTargets.length}）
            </Button>
          ) : null}
        </div>
      </div>

      {/* 批量操作条 */}
      {canWrite && model.selectedIds.length > 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-separator bg-surface-secondary/70 px-3 py-2 text-xs">
          <span className="font-medium text-foreground">已选择 {model.selectedIds.length} 项漏洞发现</span>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" type="text" onClick={model.clearSelection}>取消选择</Button>
            <Button size="sm" icon={EyeOff} loading={model.batchUpdating} onClick={() => void model.batchIgnore(true)}>
              批量忽略
            </Button>
            <Button size="sm" icon={RotateCcw} loading={model.batchUpdating} onClick={() => void model.batchIgnore(false)}>
              批量恢复
            </Button>
            {isAdmin && !model.viewingScan && model.selectedFixableComponents.length > 0 ? (
              <Button
                size="sm"
                type="danger"
                icon={Wrench}
                onClick={() => void model.confirmFix(model.selectedFixableComponents)}
              >
                升级选中系统包 ({model.selectedFixableComponents.length})
              </Button>
            ) : null}
          </div>
        </div>
      ) : null}

      <DataTable
        columns={columns}
        rows={pageRows}
        rowKey={(row) => String(row.id)}
        loading={model.loadingRows}
        emptyTitle={model.allRows.length ? '没有匹配的漏洞发现' : '暂无漏洞发现'}
        emptyDescription={
          model.allRows.length
            ? '尝试调整搜索关键词、严重度筛选，或勾选「显示已忽略」。'
            : '扫描完成后，存在已知漏洞的组件会按严重度排序展示在这里。'
        }
        ariaLabel="漏洞发现"
      />

      <CardPager pager={pager} label={`共 ${model.filteredRows.length} 项发现 · 第 ${pager.page} / ${pager.totalPages} 页`} />
    </section>
  )
}
