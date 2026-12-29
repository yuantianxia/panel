import { useMemo, useState } from 'react'
import { Cloud, Copy, Plus, RefreshCw, Search, Trash2 } from 'lucide-react'
import {
  Alert, Button, CardPager, DataTable, Input, Segmented, SelectField, StatusPill, useCardPager,
  type DataTableColumn
} from '../../../components/kit'
import { toast } from '../../../feedback'
import { copyText, ipFamilyOf } from '../firewall-utils'
import type { CloudSGRule, FirewallModel } from '../useFirewallModel'

const SG_PAGE_SIZE = 15

const sgActionFilterOptions = [
  { label: '全部策略', value: '' },
  { label: '放行', value: 'accept' },
  { label: '阻止', value: 'drop' }
]

const sgProtoFilterOptions = [
  { label: '全部协议', value: '__all__' },
  { label: 'TCP', value: 'tcp' },
  { label: 'UDP', value: 'udp' },
  { label: 'TCP+UDP', value: 'tcp+udp' },
  { label: 'ICMP', value: 'icmp' },
  { label: 'ALL', value: 'all' }
]

function handleCopy(value: string, label: string) {
  void copyText(value).then((ok) => ok ? toast.success(`已复制${label}`) : toast.warning('复制失败，请手动复制'))
}

export function CloudSGPanel({ model }: { model: FirewallModel }) {
  const { cloudSG, canWrite } = model
  const groups = useMemo(() => cloudSG?.groups || [], [cloudSG?.groups])
  const activeGroup = useMemo(
    () => groups.find((g) => g.id === model.sgActiveGroupId) || groups[0] || null,
    [groups, model.sgActiveGroupId]
  )

  const filtered = useMemo(() => {
    const base = activeGroup?.rules || []
    const q = model.sgSearch.trim().toLowerCase()
    return base.filter((row) => {
      const normalizedAction = row.action === 'drop' ? 'drop' : 'accept'
      if (model.sgActionFilter && normalizedAction !== model.sgActionFilter) return false
      if (model.sgProtoFilter && row.protocol.toLowerCase() !== model.sgProtoFilter) return false
      if (!q) return true
      return (
        (row.port || '').toLowerCase().includes(q) ||
        (row.source || '').toLowerCase().includes(q) ||
        (row.description || '').toLowerCase().includes(q) ||
        (row.protocol || '').toLowerCase().includes(q) ||
        (row.ethertype || '').toLowerCase().includes(q)
      )
    })
  }, [activeGroup, model.sgSearch, model.sgActionFilter, model.sgProtoFilter])

  const pager = useCardPager(filtered.length, SG_PAGE_SIZE)
  const filterKey = `${activeGroup?.id || ''}|${model.sgSearch}|${model.sgActionFilter}|${model.sgProtoFilter}`
  const [lastFilterKey, setLastFilterKey] = useState(filterKey)
  if (lastFilterKey !== filterKey) {
    setLastFilterKey(filterKey)
    pager.change(1)
  }

  if (!cloudSG?.supported) {
    return (
      <section className="rounded-2xl bg-surface p-5 shadow-[var(--card-shadow)]">
        <Alert tone="neutral" title="当前实例未关联可托管的云安全组">
          {cloudSG?.error || '未识别到受支持的云厂商，也未配置云账号凭据。支持腾讯云轻量、阿里云轻量与华为云 Flexus；配置凭据后此处将直接列出云侧入站规则。'}
        </Alert>
      </section>
    )
  }

  const pageRows = pager.slice(filtered)
  const pageRefs = pageRows.map((row) => row.ref)
  const selectedInPage = pageRefs.filter((ref) => model.sgSelectedSet.has(ref)).length
  const allPageSelected = pageRefs.length > 0 && selectedInPage === pageRefs.length
  const somePageSelected = selectedInPage > 0 && !allPageSelected

  const columns: DataTableColumn<CloudSGRule>[] = [
    ...(canWrite ? [{
      key: 'select',
      width: 40,
      header: (
        <input
          type="checkbox"
          aria-label="全选当前页云侧规则"
          className="size-3.5 accent-[var(--accent)]"
          checked={allPageSelected}
          ref={(el) => { if (el) el.indeterminate = somePageSelected }}
          onChange={(e) => model.setSGPageSelected(pageRefs, e.target.checked)}
        />
      ),
      cell: (row: CloudSGRule) => (
        <input
          type="checkbox"
          aria-label={`选择规则 ${row.protocol} ${row.port}`}
          className="size-3.5 accent-[var(--accent)]"
          checked={model.sgSelectedSet.has(row.ref)}
          onChange={() => model.toggleSGSelect(row.ref)}
        />
      )
    }] : []),
    {
      key: 'protocol',
      header: '协议',
      width: 120,
      cell: (row) => (
        <div className="flex items-center gap-1.5">
          <span className="font-mono text-xs font-semibold uppercase text-foreground">{row.protocol || 'ALL'}</span>
          {row.ethertype ? (
            <span className="rounded bg-surface-secondary px-1.5 py-0.5 font-mono text-[10px] text-muted">{row.ethertype}</span>
          ) : null}
        </div>
      )
    },
    {
      key: 'port',
      header: '端口',
      width: 120,
      cell: (row) => <span className="font-mono text-sm font-semibold text-foreground">{row.port || 'ALL'}</span>
    },
    {
      key: 'source',
      header: '来源',
      width: 200,
      cell: (row) => {
        const src = row.source || '所有 IP'
        const fam = ipFamilyOf(row.source || (row.ethertype === 'IPv6' ? '::' : ''))
        return (
          <div className="flex flex-wrap items-center gap-1.5">
            {fam ? <span className="rounded bg-surface-secondary px-1.5 py-0.5 font-mono text-[10px] text-muted">{fam === 'ipv6' ? 'IPv6' : 'IPv4'}</span> : null}
            <span className="font-mono text-xs text-foreground">{src}</span>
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
      width: 80,
      cell: (row) => (
        <StatusPill label={row.action === 'drop' ? '阻止' : '放行'} tone={row.action === 'drop' ? 'danger' : 'ok'} />
      )
    },
    {
      key: 'description',
      header: '备注',
      width: 140,
      cell: (row) => <span title={row.description || undefined} className="block max-w-[240px] truncate text-xs text-muted">{row.description || '-'}</span>
    },
    ...(canWrite ? [{
      key: 'actions',
      header: '操作',
      width: 84,
      align: 'end' as const,
      cell: (row: CloudSGRule) => (
        <Button type="danger-ghost" size="sm" onClick={() => void model.delSGRule(row)}>删除</Button>
      )
    }] : [])
  ]

  return (
    <section className="flex min-w-0 flex-col rounded-2xl bg-surface shadow-[var(--card-shadow)]">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-separator px-4 py-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-accent-soft text-accent">
            <Cloud className="size-4" />
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-sm font-semibold text-foreground">云侧安全组规则</h2>
              {cloudSG.provider_label ? <StatusPill label={cloudSG.provider_label} tone="info" /> : null}
              {activeGroup ? <span className="font-mono text-xs text-muted">{activeGroup.name || activeGroup.id}</span> : null}
              {!canWrite ? <StatusPill label="只读" tone="neutral" /> : null}
            </div>
            <p className="mt-0.5 text-xs text-muted">
              支持 IPv4 / IPv6 来源与 TCP+UDP 双协议同时创建，直接调用云厂商 API 生效
              {cloudSG.provider === 'aliyun' ? ' · 阿里云轻量来源固定 IPv4 全网段' : ''}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" icon={RefreshCw} loading={model.sgLoading} onClick={() => void model.loadCloudSG(true)}>
            强制刷新
          </Button>
          {canWrite && cloudSG.configured && !cloudSG.error ? (
            <Button size="sm" type="primary" icon={Plus} onClick={model.openSGAdd}>
              添加入站规则
            </Button>
          ) : null}
        </div>
      </div>

      {!cloudSG.configured ? (
        <div className="p-4">
          <Alert tone="neutral" title="尚未配置云凭据">
            {cloudSG.error || '请先到「仪表盘 → 流量包详情 → 配置」填写本服务器所在云账号的 AccessKey / SecretKey，即可在此直接查看与管理入站安全组规则。'}
          </Alert>
        </div>
      ) : cloudSG.error ? (
        <div className="p-4">
          <Alert tone="warn" title="云侧安全组读取失败">
            <span className="whitespace-pre-wrap">{cloudSG.error}</span>
          </Alert>
        </div>
      ) : (
        <div className="flex flex-col gap-3 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <div className="flex flex-wrap items-center gap-2">
              {groups.length > 1 ? (
                <SelectField
                  className="w-48"
                  ariaLabel="选择安全组"
                  options={groups.map((g) => ({ value: g.id, label: `${g.name || g.id} (${g.rules.length})` }))}
                  value={activeGroup?.id || ''}
                  onChange={(v) => {
                    model.setSgActiveGroupId(String(v))
                    model.clearSGSelection()
                  }}
                />
              ) : null}
              <div className="relative w-56 sm:w-64">
                <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted" />
                <Input
                  value={model.sgSearch}
                  onChange={model.setSgSearch}
                  placeholder="搜索端口 / 来源 / 备注…"
                  className="pl-8"
                />
              </div>
              <Segmented
                options={sgActionFilterOptions}
                value={model.sgActionFilter}
                onChange={model.setSgActionFilter}
              />
              <SelectField
                className="w-32"
                ariaLabel="协议筛选"
                placeholder="全部协议"
                options={sgProtoFilterOptions}
                value={model.sgProtoFilter || '__all__'}
                onChange={(v) => {
                  const next = Array.isArray(v) ? '' : v
                  model.setSgProtoFilter(next === '__all__' ? '' : next)
                }}
              />
            </div>
            <span className="text-xs text-muted">
              显示 {filtered.length} / {activeGroup?.rules.length || 0} 条
            </span>
          </div>

          {canWrite && model.sgSelectedRefs.length > 0 ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-separator bg-surface-secondary/70 px-3 py-2 text-xs">
              <span className="font-medium text-foreground">已选择 {model.sgSelectedRefs.length} 条云侧规则</span>
              <div className="flex items-center gap-2">
                <Button size="sm" type="text" onClick={model.clearSGSelection}>取消选择</Button>
                <Button size="sm" type="danger" icon={Trash2} loading={model.batchDeletingSG} onClick={() => void model.batchDelSGRules()}>
                  批量删除 ({model.sgSelectedRefs.length})
                </Button>
              </div>
            </div>
          ) : null}

          <DataTable
            columns={columns}
            rows={pageRows}
            rowKey={(row) => row.ref}
            loading={model.sgLoading}
            emptyTitle={activeGroup?.rules.length ? '没有匹配的规则' : '该安全组暂无入站规则'}
            emptyDescription={activeGroup?.rules.length ? '尝试清空搜索词或调整协议/策略筛选。' : '点击「添加入站规则」放行所需端口。'}
            ariaLabel={`云侧安全组规则 ${activeGroup?.name || ''}`}
          />

          <CardPager pager={pager} label={`共 ${filtered.length} 条规则 · 第 ${pager.page} / ${pager.totalPages} 页`} />
        </div>
      )}
    </section>
  )
}
