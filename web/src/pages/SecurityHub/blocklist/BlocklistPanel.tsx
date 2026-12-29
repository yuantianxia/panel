import { useMemo, useState } from 'react'
import { Ban, Copy, Globe, Layers, Network, RefreshCw, Search, ShieldAlert, Trash2 } from 'lucide-react'
import {
  Alert, Button, CardPager, DataTable, Dialog, FormField, Input, Segmented, StatCard, StatusPill, TextAreaField, useCardPager,
  type DataTableColumn
} from '../../../components/kit'
import { toast } from '../../../feedback'
import { fmtTime } from '../../../utils'
import { copyText } from '../../Firewall/firewall-utils'
import { blockBackendLabel, type BlockEntry } from './blocklist-utils'
import type { BlocklistModel } from './useBlocklistModel'

const PAGE_SIZE = 15

const familyOptions = [
  { label: '全部地址族', value: '' },
  { label: 'IPv4', value: 'ipv4' },
  { label: 'IPv6', value: 'ipv6' }
]

export function BlocklistPanel({ model }: { model: BlocklistModel }) {
  const { canWrite } = model
  const filtered = useMemo(() => {
    const q = model.search.trim().toLowerCase()
    return model.items.filter((row) => {
      if (model.familyFilter && row.family !== model.familyFilter) return false
      if (!q) return true
      return row.address.toLowerCase().includes(q) || (row.remark || '').toLowerCase().includes(q) || (row.backend || '').toLowerCase().includes(q)
    })
  }, [model.items, model.search, model.familyFilter])

  const pager = useCardPager(filtered.length, PAGE_SIZE)
  const filterKey = `${model.search}|${model.familyFilter}`
  const [lastFilterKey, setLastFilterKey] = useState(filterKey)
  if (lastFilterKey !== filterKey) {
    setLastFilterKey(filterKey)
    pager.change(1)
  }

  const v4Count = model.items.filter((r) => r.family === 'ipv4').length
  const v6Count = model.items.filter((r) => r.family === 'ipv6').length
  const backends = Array.from(new Set(model.items.map((r) => blockBackendLabel(r.backend))))
  const nativeCount = model.items.filter((r) => r.backend === 'nftables' || r.backend === 'iptables').length
  const l7 = model.nginxL7

  const pageRows = pager.slice(filtered)
  const pageIds = pageRows.map((r) => r.id)
  const selectedInPage = pageIds.filter((id) => model.selectedSet.has(id)).length
  const allPageSelected = pageIds.length > 0 && selectedInPage === pageIds.length
  const somePageSelected = selectedInPage > 0 && !allPageSelected

  const columns: DataTableColumn<BlockEntry>[] = [
    ...(canWrite ? [{
      key: 'select',
      width: 40,
      header: (
        <input
          type="checkbox"
          aria-label="全选当前页封禁记录"
          className="size-3.5 accent-[var(--accent)]"
          checked={allPageSelected}
          ref={(el) => { if (el) el.indeterminate = somePageSelected }}
          onChange={(e) => model.setPageSelected(pageIds, e.target.checked)}
        />
      ),
      cell: (row: BlockEntry) => (
        <input
          type="checkbox"
          aria-label={`选择封禁 ${row.address}`}
          className="size-3.5 accent-[var(--accent)]"
          checked={model.selectedSet.has(row.id)}
          onChange={() => model.toggleSelect(row.id)}
        />
      )
    }] : []),
    {
      key: 'address',
      header: '封禁 IP / 网段',
      width: 260,
      cell: (row) => (
        <div className="flex flex-wrap items-center gap-2">
          <span className={`rounded px-1.5 py-0.5 font-mono text-[10px] font-semibold ${row.family === 'ipv6' ? 'bg-accent-soft text-accent' : 'bg-surface-secondary text-foreground ring-1 ring-border'}`}>
            {row.family === 'ipv6' ? 'IPv6' : 'IPv4'}
          </span>
          <span className="font-mono text-sm font-medium text-foreground">{row.address}</span>
          <Button
            type="text"
            size="sm"
            icon={Copy}
            ariaLabel={`复制 ${row.address}`}
            title="复制地址"
            onClick={() => void copyText(row.address).then((ok) => ok ? toast.success('已复制地址') : toast.warning('复制失败'))}
          />
        </div>
      )
    },
    {
      key: 'backend',
      header: '生效引擎',
      width: 104,
      cell: (row) => <StatusPill label={blockBackendLabel(row.backend)} tone={row.backend === 'nftables' || row.backend === 'iptables' ? 'info' : 'neutral'} />
    },
    {
      key: 'remark',
      header: '备注',
      width: 160,
      cell: (row) => <span title={row.remark || undefined} className="block max-w-[260px] truncate text-xs text-muted">{row.remark || '-'}</span>
    },
    {
      key: 'created_at',
      header: '封禁时间',
      width: 168,
      cell: (row) => <span className="font-mono text-xs text-muted">{fmtTime(row.created_at)}</span>
    },
    ...(canWrite ? [{
      key: 'actions',
      header: '操作',
      width: 116,
      align: 'end' as const,
      cell: (row: BlockEntry) => <Button type="danger-ghost" size="sm" className="whitespace-nowrap" onClick={() => void model.unblock(row)}>解除封禁</Button>
    }] : [])
  ]

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <div className="grid gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard title="已封禁目标" value={model.items.length} hint="单个 IP 或整个 CIDR 网段" icon={Ban} tone={model.items.length > 0 ? 'danger' : 'default'} />
        <StatCard title="IPv4 封禁" value={v4Count} hint="IPv4 地址与 /8-/32 网段" icon={Network} />
        <StatCard title="IPv6 封禁" value={v6Count} hint="原生支持 IPv6 地址与网段" icon={Globe} />
        <StatCard
          title="生效后端"
          value={backends.length ? backends.join(' + ') : '-'}
          hint={nativeCount ? `${nativeCount} 条走原生 nftables/iptables（input+forward 双链）` : '原生 nftables/iptables 优先，重启自动恢复'}
          icon={Layers}
        />
      </div>

      <section className="flex min-w-0 flex-col rounded-2xl bg-surface shadow-[var(--card-shadow)]">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-separator px-4 py-3">
          <div className="flex min-w-0 items-center gap-2.5">
            <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-danger-soft text-danger">
              <Ban className="size-4" />
            </span>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-sm font-semibold text-foreground">IP 访问黑名单</h2>
                <StatusPill label={`${model.items.length} 条`} tone="neutral" />
                {l7 ? (
                  <StatusPill
                    label={l7.error ? 'Nginx 拦截异常' : l7.active ? `Nginx 拦截 ${l7.entries} 条` : l7.supported ? 'Nginx 拦截未启用' : '未检测到 Nginx'}
                    tone={l7.error ? 'danger' : l7.active ? 'ok' : 'neutral'}
                  />
                ) : null}
                {!canWrite ? <StatusPill label="只读" tone="neutral" /> : null}
              </div>
              <p className="mt-0.5 text-xs text-muted">
                三层防火墙 + Nginx 应用层双层拦截：同时阻断直连端口、Docker 映射容器端口以及反代站点的 HTTP 访问
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" type="text" icon={RefreshCw} loading={model.loading} ariaLabel="刷新黑名单" onClick={() => void model.load()} />
            {canWrite ? (
              <>
                <Button size="sm" icon={RefreshCw} loading={model.syncing} onClick={() => void model.sync()}>同步/迁移封禁规则</Button>
                <Button size="sm" type="danger" icon={Ban} onClick={model.openBlock}>拉黑 IP / 网段</Button>
              </>
            ) : null}
          </div>
        </div>

        <div className="flex flex-col gap-3 p-4">
          <Alert tone="info" title="双层生效机制与防自锁保护">
            三层封禁优先写入面板原生 nftables 表（input + forward 双链、优先级早于 Docker/ufw，ufw 重载或重启后自动恢复并自动迁移历史 ufw/firewalld 记录）；
            {l7?.supported
              ? `同时自动同步 ${l7.entries} 条 deny 规则到 Nginx（${l7.path || 'conf.d'}），按 Nginx 还原后的真实访客 IP 直接返回 403，解决 Cloudflare/CDN 回源或本机反代时三层防火墙看不到真实 IP 的问题。`
              : '本机未检测到可自动接入的 Nginx（或 conf.d 未在 http 块引入），仅三层防火墙生效。'}
            系统会自动拦截当前登录来源 IP
            {model.clientIp ? <>（<span className="font-mono font-medium">{model.clientIp}</span>）</> : null}
            、环回地址与 /0 全网段。若业务经过 CDN，请勿把 CDN 节点出口 IP 本身拉黑。
          </Alert>
          {l7?.error ? <Alert tone="warn" title="Nginx 应用层拦截同步异常">{l7.error}（三层防火墙封禁不受影响）</Alert> : null}

          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative w-56 sm:w-64">
                <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted" />
                <Input value={model.search} onChange={model.setSearch} placeholder="搜索 IP / 网段 / 备注…" className="pl-8" />
              </div>
              <Segmented options={familyOptions} value={model.familyFilter} onChange={model.setFamilyFilter} />
            </div>
            <span className="text-xs text-muted">显示 {filtered.length} / {model.items.length} 条</span>
          </div>

          {canWrite && model.selectedIds.length > 0 ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-separator bg-surface-secondary/70 px-3 py-2 text-xs">
              <span className="font-medium text-foreground">已选择 {model.selectedIds.length} 个封禁目标</span>
              <div className="flex items-center gap-2">
                <Button size="sm" type="text" onClick={() => model.setPageSelected(Array.from(model.selectedSet), false)}>取消选择</Button>
                <Button size="sm" type="danger" icon={Trash2} loading={model.batchDeleting} onClick={() => void model.batchUnblock()}>
                  批量解除 ({model.selectedIds.length})
                </Button>
              </div>
            </div>
          ) : null}

          <DataTable
            columns={columns}
            rows={pageRows}
            rowKey={(row) => String(row.id)}
            loading={model.loading}
            emptyTitle={model.items.length ? '没有匹配的封禁记录' : '黑名单为空'}
            emptyDescription={model.items.length ? '尝试调整搜索关键字或地址族筛选。' : '点击右上角「拉黑 IP / 网段」，支持同时粘贴多个 IPv4 与 IPv6 地址。'}
            ariaLabel="IP 访问黑名单"
          />

          <CardPager pager={pager} label={`共 ${filtered.length} 条记录 · 第 ${pager.page} / ${pager.totalPages} 页`} />
        </div>
      </section>

      <Dialog
        open={model.blockOpen}
        onOpenChange={model.setBlockOpen}
        title="拉黑 IP / 网段（IPv4 & IPv6）"
        width={680}
        okText={model.preview.valid.length ? `立即拉黑 ${model.preview.valid.length} 个目标` : '立即拉黑'}
        okDisabled={!model.preview.valid.length || model.preview.errors.length > 0}
        confirmLoading={model.saving}
        onOk={() => void model.submitBlock()}
      >
        <div className="flex flex-col gap-4">
          <Alert tone="warn" title="封禁后立即生效且阻断全部端口">
            封禁会同时阻断该来源对网站、面板、SSH 等所有服务的访问。
            {model.clientIp ? <> 当前登录 IP 为 <span className="font-mono font-semibold">{model.clientIp}</span>，系统已禁止将其所在网段拉黑。</> : null}
          </Alert>

          <FormField label="IPv4 / IPv6 地址或 CIDR" required help="每行一个，或用空格、逗号分隔；支持单个 IPv4/IPv6 与网段（如 192.0.2.0/24、2001:db8::/32），单次最多 100 个">
            <TextAreaField
              value={model.inputText}
              onChange={model.setInputText}
              rows={6}
              className="font-mono text-xs"
              placeholder={'203.0.113.45\n2001:db8::dead\n192.0.2.0/24, 2408:8000::/32'}
            />
          </FormField>

          {model.inputText.trim() ? (
            <div className="flex flex-col gap-2 rounded-xl border border-separator bg-surface-secondary/50 p-3 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium text-foreground">实时校验：</span>
                <StatusPill label={`有效 ${model.preview.valid.length} 个`} tone={model.preview.valid.length ? 'ok' : 'neutral'} />
                {model.preview.errors.length > 0 ? (
                  <StatusPill label={`异常 ${model.preview.errors.length} 个`} tone="danger" />
                ) : null}
              </div>
              {model.preview.valid.length > 0 ? (
                <div className="flex flex-wrap gap-1.5">
                  {model.preview.valid.slice(0, 12).map((addr) => (
                    <span key={addr} className="rounded bg-surface px-1.5 py-0.5 font-mono text-[11px] text-foreground ring-1 ring-border">{addr}</span>
                  ))}
                  {model.preview.valid.length > 12 ? <span className="text-muted">等 {model.preview.valid.length} 个</span> : null}
                </div>
              ) : null}
              {model.preview.errors.length > 0 ? (
                <ul className="flex flex-col gap-1 text-danger">
                  {model.preview.errors.slice(0, 6).map((err, i) => (
                    <li key={i} className="flex items-start gap-1.5">
                      <ShieldAlert className="mt-0.5 size-3.5 shrink-0" />
                      <span>{err}</span>
                    </li>
                  ))}
                  {model.preview.errors.length > 6 ? <li>另有 {model.preview.errors.length - 6} 条异常未展开</li> : null}
                </ul>
              ) : null}
            </div>
          ) : null}

          <FormField label="备注（可选）">
            <Input value={model.remark} onChange={model.setRemark} placeholder="如：恶意扫描源 / CC 攻击 IP" maxLength={120} />
          </FormField>
        </div>
      </Dialog>
    </div>
  )
}
