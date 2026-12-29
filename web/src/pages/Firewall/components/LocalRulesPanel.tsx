import { useMemo, useState } from 'react'
import { ChevronDown, Copy, Download, LockKeyhole, Plus, Search, Shield, Trash2 } from 'lucide-react'
import {
  Alert, Button, CardPager, DataTable, DropdownMenu, Input, Segmented, SelectField, StatusPill, useCardPager,
  type DataTableColumn
} from '../../../components/kit'
import { toast } from '../../../feedback'
import { copyText, getProtectedReason, ipFamilyOf, protocolLabel } from '../firewall-utils'
import type { FirewallModel, FirewallRule } from '../useFirewallModel'

const LOCAL_PAGE_SIZE = 15

const localActionFilterOptions = [
  { label: '全部策略', value: '' },
  { label: '放行', value: 'accept' },
  { label: '阻止', value: 'deny' }
]

const localProtoFilterOptions = [
  { label: '全部协议', value: '__all__' },
  { label: 'TCP', value: 'tcp' },
  { label: 'UDP', value: 'udp' },
  { label: 'TCP + UDP', value: 'tcp+udp' }
]

function handleCopy(value: string, label: string) {
  void copyText(value).then((ok) => ok ? toast.success(`已复制${label}`) : toast.warning('复制失败，请手动复制'))
}

export function LocalRulesPanel({ model }: { model: FirewallModel }) {
  const { fw, canWrite } = model

  const filtered = useMemo(() => {
    const q = model.localSearch.trim().toLowerCase()
    return model.rules.filter((row) => {
      if (model.localActionFilter && row.action !== model.localActionFilter) return false
      if (model.localProtoFilter && row.protocol.toLowerCase() !== model.localProtoFilter) return false
      if (!q) return true
      return (
        row.ports.toLowerCase().includes(q) ||
        (row.source || '').toLowerCase().includes(q) ||
        (row.remark || '').toLowerCase().includes(q) ||
        protocolLabel(row.protocol).toLowerCase().includes(q)
      )
    })
  }, [model.rules, model.localSearch, model.localActionFilter, model.localProtoFilter])

  const pager = useCardPager(filtered.length, LOCAL_PAGE_SIZE)
  const filterKey = `${model.localSearch}|${model.localActionFilter}|${model.localProtoFilter}`
  const [lastFilterKey, setLastFilterKey] = useState(filterKey)
  if (lastFilterKey !== filterKey) {
    setLastFilterKey(filterKey)
    pager.change(1)
  }

  const pageRows = pager.slice(filtered)
  const pageIds = pageRows.map((row) => row.id)
  const selectedInPage = pageIds.filter((id) => model.localSelectedSet.has(id)).length
  const allPageSelected = pageIds.length > 0 && selectedInPage === pageIds.length
  const somePageSelected = selectedInPage > 0 && !allPageSelected

  const columns: DataTableColumn<FirewallRule>[] = [
    ...(canWrite ? [{
      key: 'select',
      width: 40,
      header: (
        <input
          type="checkbox"
          aria-label="全选当前页本机规则"
          className="size-3.5 accent-[var(--accent)]"
          checked={allPageSelected}
          ref={(el) => { if (el) el.indeterminate = somePageSelected }}
          onChange={(e) => model.setLocalPageSelected(pageIds, e.target.checked)}
        />
      ),
      cell: (row: FirewallRule) => (
        <input
          type="checkbox"
          aria-label={`选择规则 ${protocolLabel(row.protocol)} ${row.ports}`}
          className="size-3.5 accent-[var(--accent)]"
          checked={model.localSelectedSet.has(row.id)}
          onChange={() => model.toggleLocalSelect(row.id)}
        />
      )
    }] : []),
    {
      key: 'protocol',
      header: '协议',
      width: 104,
      cell: (row) => {
        const p = row.protocol.toLowerCase()
        if (p === 'tcp+udp') {
          return (
            <div className="flex items-center gap-1 font-mono text-[10px] font-semibold">
              <span className="rounded bg-accent-soft px-1.5 py-0.5 text-accent">TCP</span>
              <span className="rounded bg-surface-secondary px-1.5 py-0.5 text-foreground ring-1 ring-border">UDP</span>
            </div>
          )
        }
        return <span className="font-mono text-xs font-semibold uppercase text-foreground">{row.protocol}</span>
      }
    },
    {
      key: 'ports',
      header: '端口',
      width: 140,
      cell: (row) => {
        const protectedHit = getProtectedReason(row, fw.panel_port, fw.ssh_ports)
        return (
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="font-mono text-sm font-semibold text-foreground">{row.ports}</span>
            {protectedHit ? (
              <span
                title={`涉及关键端口：${protectedHit}，删除前请确认不会自锁`}
                className="inline-flex items-center gap-0.5 rounded bg-warning-soft px-1.5 py-0.5 text-[10px] font-medium text-warning"
              >
                <LockKeyhole className="size-2.5" />关键
              </span>
            ) : null}
          </div>
        )
      }
    },
    {
      key: 'source',
      header: '来源地址',
      width: 200,
      cell: (row) => {
        const fam = ipFamilyOf(row.source)
        return (
          <div className="flex flex-wrap items-center gap-1.5">
            {fam ? <span className="rounded bg-surface-secondary px-1.5 py-0.5 font-mono text-[10px] text-muted">{fam === 'ipv6' ? 'IPv6' : 'IPv4'}</span> : null}
            <span className="font-mono text-xs text-foreground">{row.source || '所有 IP（IPv4/IPv6）'}</span>
            {row.source ? (
              <Button type="text" size="sm" icon={Copy} ariaLabel={`复制来源 ${row.source}`} title="复制来源" onClick={() => handleCopy(row.source, '来源地址')} />
            ) : null}
          </div>
        )
      }
    },
    {
      key: 'action',
      header: '策略',
      width: 76,
      cell: (row) => <StatusPill label={row.action === 'accept' ? '放行' : '阻止'} tone={row.action === 'accept' ? 'ok' : 'danger'} />
    },
    {
      key: 'direction',
      header: '方向',
      width: 68,
      cell: (row) => <span className="text-xs text-muted">{row.direction === 'out' ? '出站' : '入站'}</span>
    },
    {
      key: 'remark',
      header: '备注',
      width: 130,
      cell: (row) => <span title={row.remark || undefined} className="block max-w-[220px] truncate text-xs text-muted">{row.remark || '-'}</span>
    },
    ...(canWrite ? [{
      key: 'actions',
      header: '操作',
      width: 84,
      align: 'end' as const,
      cell: (row: FirewallRule) => <Button type="danger-ghost" size="sm" onClick={() => void model.delRule(row)}>删除</Button>
    }] : [])
  ]

  return (
    <section className="flex min-w-0 flex-col rounded-2xl bg-surface shadow-[var(--card-shadow)]">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-separator px-4 py-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-accent-soft text-accent">
            <Shield className="size-4" />
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-sm font-semibold text-foreground">本机端口规则</h2>
              <StatusPill label={`${model.rules.length} 条`} tone="neutral" />
              {model.rules.some((r) => r.protocol === 'tcp+udp') ? (
                <StatusPill label={`双协议 ${model.rules.filter((r) => r.protocol === 'tcp+udp').length}`} tone="info" />
              ) : null}
              {!canWrite ? <StatusPill label="只读" tone="neutral" /> : null}
            </div>
            <p className="mt-0.5 text-xs text-muted">
              支持 IPv4 / IPv6 来源与 TCP+UDP 双协议同时放行；移除关键端口放行规则可能导致失联
            </p>
          </div>
        </div>

        {canWrite ? (
          <div className="flex flex-wrap items-center gap-2">
            <DropdownMenu
              trigger={<>更多<ChevronDown className="size-3" /></>}
              triggerClassName="button button--sm button--secondary inline-flex items-center gap-1 whitespace-nowrap"
              items={[
                { id: 'import', label: '导入规则（JSON）' },
                { id: 'export', label: '导出规则（JSON）' },
                { id: 'sync', label: '全量同步到防火墙', disabled: model.syncing },
                { id: 'anti-scan', label: fw.anti_scan ? '关闭端口防扫描' : '开启端口防扫描', disabled: model.antiScanning }
              ]}
              onAction={(action) => {
                if (action === 'import') model.setImportOpen(true)
                if (action === 'export') model.exportRules()
                if (action === 'sync') void model.syncRules()
                if (action === 'anti-scan') void model.toggleAntiScan()
              }}
            />
            {fw.tool !== 'none' ? (
              <Button size="sm" icon={Plus} type="primary" onClick={model.openAdd}>
                添加端口规则
              </Button>
            ) : (
              <Button size="sm" icon={Download} type="primary" loading={model.installing} onClick={() => void model.installFw()}>
                安装系统防火墙
              </Button>
            )}
          </div>
        ) : null}
      </div>

      <div className="flex flex-col gap-3 p-4">
        {fw.tool === 'none' ? (
          <Alert tone="warn" title="未检测到已接管的 ufw / firewalld">
            {model.directOpen ? '当前本机处于端口直通状态。' : '本机可能由 nftables/iptables 原生规则管控。'}
            如需放行 TCP/UDP 端口，可点击右上角一键安装系统防火墙；如只需封禁特定来源 IP，请直接使用左侧「IP 黑名单」（支持 nftables / iptables 原生封禁）。
          </Alert>
        ) : null}

        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative w-56 sm:w-64">
              <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted" />
              <Input
                value={model.localSearch}
                onChange={model.setLocalSearch}
                placeholder="搜索端口 / 来源 / 备注…"
                className="pl-8"
              />
            </div>
            <Segmented
              options={localActionFilterOptions}
              value={model.localActionFilter}
              onChange={model.setLocalActionFilter}
            />
            <SelectField
              className="w-36"
              ariaLabel="协议筛选"
              placeholder="全部协议"
              options={localProtoFilterOptions}
              value={model.localProtoFilter || '__all__'}
              onChange={(v) => {
                const next = Array.isArray(v) ? '' : v
                model.setLocalProtoFilter(next === '__all__' ? '' : next)
              }}
            />
          </div>
          <span className="text-xs text-muted">
            显示 {filtered.length} / {model.rules.length} 条
          </span>
        </div>

        {canWrite && model.localSelectedIds.length > 0 ? (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-separator bg-surface-secondary/70 px-3 py-2 text-xs">
            <span className="font-medium text-foreground">已选择 {model.localSelectedIds.length} 条本机规则</span>
            <div className="flex items-center gap-2">
              <Button size="sm" type="text" onClick={model.clearLocalSelection}>取消选择</Button>
              <Button size="sm" type="danger" icon={Trash2} loading={model.batchDeletingLocal} onClick={() => void model.batchDelLocalRules()}>
                批量删除 ({model.localSelectedIds.length})
              </Button>
            </div>
          </div>
        ) : null}

        <DataTable
          columns={columns}
          rows={pageRows}
          rowKey={(row) => String(row.id)}
          loading={model.loading}
          emptyTitle={model.rules.length ? '没有匹配的规则' : '暂无端口规则'}
          emptyDescription={model.rules.length ? '尝试清空搜索词或调整协议/策略筛选。' : '点击「添加端口规则」创建规则，可同时选择 TCP + UDP。'}
          ariaLabel="本机防火墙规则"
        />

        <CardPager pager={pager} label={`共 ${filtered.length} 条规则 · 第 ${pager.page} / ${pager.totalPages} 页`} />
      </div>
    </section>
  )
}
