import { useMemo, useState } from 'react'
import { Check, Copy, Globe, Layers, Plus, RefreshCw, Trash2, Upload, Zap } from 'lucide-react'
import { Button, CardPager, DataTable, EmptyState, Input, SelectField, StatusPill, useCardPager, type DataTableColumn } from '../../../components/kit'
import { toast } from '../../../feedback'
import { copyText, formatTtl, recordTypeTone, subFromName, type DNSRecord } from '../dns-utils'
import type { DnsModel } from '../useDnsModel'

function handleCopy(text: string, label: string) {
  void copyText(text).then((ok) => ok ? toast.success(`已复制${label}`) : toast.warning('复制失败，请手动选中复制'))
}

export function RecordsPanel({ model }: { model: DnsModel }) {
  const filtered = useMemo(() => {
    const q = model.recordSearch.trim().toLowerCase()
    return model.records.filter((row) => {
      if (model.typeFilter && row.type !== model.typeFilter) return false
      if (!q) return true
      const sub = subFromName(row.name, model.activeZone).toLowerCase()
      return sub.includes(q) || row.name.toLowerCase().includes(q) || row.value.toLowerCase().includes(q)
    })
  }, [model.records, model.recordSearch, model.typeFilter, model.activeZone])

  const pager = useCardPager(filtered.length, model.pageSize)
  const scopeKey = `${model.activeAccountId}:${model.activeZone}`
  const [lastScopeKey, setLastScopeKey] = useState(scopeKey)
  if (lastScopeKey !== scopeKey) {
    setLastScopeKey(scopeKey)
    pager.change(1)
  }

  const pageRows = pager.slice(filtered)
  const pageIds = pageRows.map((row) => row.id)
  const selectedInPage = pageIds.filter((id) => model.selectedSet.has(id)).length
  const allPageSelected = pageIds.length > 0 && selectedInPage === pageIds.length
  const somePageSelected = selectedInPage > 0 && !allPageSelected
  const typeCount = useMemo(() => new Set(model.records.map((row) => row.type)).size, [model.records])
  const hasLine = useMemo(() => model.records.some((row) => row.line), [model.records])

  const columns: DataTableColumn<DNSRecord>[] = [
    {
      key: 'select',
      width: 44,
      header: (
        <input
          type="checkbox"
          aria-label="全选当前页记录"
          className="size-3.5 accent-[var(--accent)]"
          checked={allPageSelected}
          ref={(el) => { if (el) el.indeterminate = somePageSelected }}
          onChange={(event) => model.setPageSelected(pageIds, event.target.checked)}
        />
      ),
      cell: (row) => (
        <input
          type="checkbox"
          aria-label={`选择记录 ${row.name}`}
          className="size-3.5 accent-[var(--accent)]"
          checked={model.selectedSet.has(row.id)}
          onChange={() => model.toggleSelect(row.id)}
        />
      )
    },
    {
      key: 'name', header: '主机记录', width: 210,
      cell: (row) => (
        <div className="max-w-[210px]">
          <p className="truncate font-mono text-sm font-semibold text-foreground" title={subFromName(row.name, model.activeZone)}>{subFromName(row.name, model.activeZone)}</p>
          <p className="truncate font-mono text-[11px] text-muted" title={row.name}>{row.name}</p>
        </div>
      )
    },
    { key: 'type', header: '类型', width: 92, cell: (row) => <StatusPill label={row.type} tone={recordTypeTone(row.type)} /> },
    {
      key: 'value', header: '记录值', width: 270,
      cell: (row) => (
        <div className="flex items-center gap-1">
          <span className="block max-w-[210px] truncate font-mono text-xs" title={row.value}>{row.value}</span>
          <Button type="text" size="sm" icon={Copy} ariaLabel={`复制记录值 ${row.value}`} title="复制记录值" onClick={() => handleCopy(row.value, '记录值')} />
        </div>
      )
    },
    { key: 'ttl', header: 'TTL', width: 110, align: 'end', cell: (row) => <span className="font-mono text-xs" title={`${row.ttl} 秒`}>{formatTtl(row.ttl)}</span> },
    ...(hasLine ? [{ key: 'line', header: '线路', width: 100, cell: (row: DNSRecord) => <span className="text-xs text-muted">{row.line || '默认'}</span> } satisfies DataTableColumn<DNSRecord>] : []),
    {
      key: 'actions', header: '操作', width: 140, align: 'end',
      cell: (row) => (
        <div className="flex items-center justify-end gap-0.5">
          <Button type="text" size="sm" onClick={() => model.openEditRecord(row)}>编辑</Button>
          <Button type="danger-ghost" size="sm" onClick={() => void model.delRecord(row)}>删除</Button>
        </div>
      )
    }
  ]

  if (!model.accounts.length && !model.accLoading) {
    return (
      <section className="rounded-2xl bg-surface p-4 shadow-[var(--card-shadow)]">
        <EmptyState
          title="先连接一个解析账户"
          description="添加云服务商 API 凭据后，即可自动读取主域名并在这里管理 DNS 记录。"
          action={<Button size="sm" type="primary" icon={Plus} onClick={model.openAddAccount}>添加解析账户</Button>}
        />
      </section>
    )
  }

  if (!model.activeAccountId || !model.activeZone) {
    const noZones = model.activeAccountId && !model.activeZone && !model.zoneLoading && model.zones.length === 0
    return (
      <section className="rounded-2xl bg-surface p-4 shadow-[var(--card-shadow)]">
        {model.accLoading || (model.zoneLoading && model.zones.length === 0) ? (
          <div className="flex items-center gap-3 rounded-xl border border-separator px-4 py-6 text-sm text-muted">
            <RefreshCw className="size-4 animate-spin text-accent" />
            <span>{model.accLoading ? '正在读取解析账户…' : '正在从云服务商读取主域名…'}</span>
          </div>
        ) : noZones ? (
          <EmptyState
            title="该账户下暂未读取到主域名"
            description="请确认域名已托管到对应云厂商解析服务，或点击测试连接校验凭据权限。"
            action={
              <div className="flex flex-wrap gap-2">
                <Button size="sm" type="text" icon={Zap} loading={model.testingId != null} onClick={() => model.currentAccount && void model.testAccount(model.currentAccount)}>测试连接</Button>
                <Button size="sm" icon={RefreshCw} onClick={() => void model.refreshZones()}>重新读取</Button>
              </div>
            }
          />
        ) : (
          <EmptyState title="请选择左侧账户或主域名" description="从左侧选择一个主域名即可查看和管理它的解析记录。" />
        )}
      </section>
    )
  }

  return (
    <section className="flex min-w-0 flex-col gap-3 rounded-2xl bg-surface shadow-[var(--card-shadow)]">
      {/* 上下文条 */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-separator px-4 py-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-accent-soft text-accent"><Globe className="size-4" /></span>
            <h2 className="font-mono text-lg font-semibold tracking-tight text-foreground">{model.activeZone}</h2>
            <Button type="text" size="sm" icon={Copy} ariaLabel="复制主域名" title="复制完整主域名" onClick={() => handleCopy(model.activeZone, '主域名')} />
            {model.recProvider ? <StatusPill label={model.recProvider.name} tone="info" /> : null}
          </div>
          <p className="mt-1 text-xs text-muted">
            所属账户：<span className="text-foreground">{model.currentAccount?.name}</span> · 共 {model.records.length} 条记录 · {typeCount} 种类型
            {model.selectedIds.length ? ` · 已选 ${model.selectedIds.length} 条` : ''}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" type="primary" icon={Plus} onClick={model.openAddRecord}>添加记录</Button>
          <Button size="sm" icon={Upload} onClick={model.openImport}>批量导入</Button>
          <Button
            size="sm" icon={RefreshCw} ariaLabel="刷新解析记录" title="强制回源刷新记录（refresh=1）"
            disabled={model.recLoading}
            onClick={() => void model.refreshRecords()}
          />
        </div>
      </div>

      {/* 工具栏 */}
      <div className="flex flex-col gap-2.5 px-4">
        <div className="grid items-end gap-2.5 sm:grid-cols-[minmax(220px,1fr)_170px]">
          <Input
            value={model.recordSearch}
            onChange={(value) => { model.setRecordSearch(value); pager.reset() }}
            placeholder="搜索主机记录、完整域名或记录值…"
            aria-label="搜索解析记录"
          />
          <SelectField
            ariaLabel="按记录类型筛选"
            options={[{ value: 'all', label: '全部类型' }, ...model.curTypes.map((type) => ({ value: type, label: type }))]}
            value={model.typeFilter || 'all'}
            onChange={(value) => { model.setTypeFilter(String(value) === 'all' ? '' : String(value)); pager.reset() }}
          />
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted">
          <span className="inline-flex items-center gap-1"><Layers className="size-3.5 text-accent" />支持类型：{model.curTypes.join(' / ')}</span>
          <span className="flex items-center gap-2">
            {(model.recordSearch || model.typeFilter) ? <span>筛选出 {filtered.length} / {model.records.length} 条</span> : null}
            <span className="inline-flex items-center gap-1">每页
              <SelectField
                ariaLabel="每页显示条数"
                className="w-20"
                options={[{ value: '25', label: '25' }, { value: '50', label: '50' }, { value: '100', label: '100' }]}
                value={String(model.pageSize)}
                onChange={(value) => { model.setPageSize(Number(value)); pager.reset() }}
              />
            </span>
          </span>
        </div>

        {model.selectedIds.length ? (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-accent/25 bg-accent-soft/60 px-3 py-2">
            <span className="text-xs font-medium text-foreground">已选择 <b className="text-accent">{model.selectedIds.length}</b> 条记录</span>
            <div className="flex flex-wrap items-center gap-1.5">
              <Button size="sm" icon={Check} onClick={model.openBatchTtl}>修改 TTL</Button>
              <Button size="sm" type="danger-ghost" icon={Trash2} loading={model.batchBusy} onClick={() => void model.batchDelete()}>批量删除</Button>
              <Button size="sm" type="text" onClick={model.clearSelection}>取消选择</Button>
            </div>
          </div>
        ) : null}
      </div>

      <div className="px-4 pb-3">
        <DataTable
          columns={columns}
          rows={pageRows}
          rowKey={(row) => row.id}
          loading={model.recLoading}
          emptyTitle={model.recordSearch || model.typeFilter ? '没有符合筛选条件的记录' : '暂无解析记录'}
          emptyDescription={model.recordSearch || model.typeFilter ? '试试调整搜索关键词或类型筛选。' : '可以直接添加记录，或点击右上角「批量导入」快速写入。'}
          ariaLabel="解析记录"
        />
      </div>
      <div className="px-4 pb-3.5">
        <CardPager pager={pager} label={`共 ${filtered.length} 条 · 第 ${pager.page} / ${pager.totalPages} 页`} />
      </div>
    </section>
  )
}
