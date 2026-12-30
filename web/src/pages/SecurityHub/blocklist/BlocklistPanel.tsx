import { useMemo, useState } from 'react'
import { Ban, CalendarClock, Copy, Globe, Layers, Network, RefreshCw, Search, ShieldAlert, Timer, Trash2 } from 'lucide-react'
import {
  Alert, Button, CardPager, DataTable, Dialog, FormField, Input, Segmented, SelectField, StatCard, StatusPill, TextAreaField, useCardPager,
  type DataTableColumn
} from '../../../components/kit'
import { toast } from '../../../feedback'
import { fmtTime } from '../../../utils'
import { copyText } from '../../Firewall/firewall-utils'
import { BlocklistAnalysis } from './BlocklistAnalysis'
import { blockBackendLabel, blockSourceLabel, formatDurationCompact, type BlockEntry } from './blocklist-utils'
import { DURATION_OPTIONS, type BlocklistModel } from './useBlocklistModel'

const PAGE_SIZE = 15

const familyOptions = [
  { label: '全部地址族', value: '' },
  { label: 'IPv4', value: 'ipv4' },
  { label: 'IPv6', value: 'ipv6' }
]

const statusOptions = [
  { label: '全部状态', value: '' },
  { label: '生效中', value: 'active' },
  { label: '定时待生效', value: 'pending' },
  { label: '限时封禁中', value: 'expiring' }
]

const v4ScopeOptions = [
  { label: '单个 IP（/32）', value: '32' },
  { label: '/28 地址段（16 个）', value: '28' },
  { label: '/24 地址段（256 个）', value: '24' }
]

const v6ScopeOptions = [
  { label: '单个 IP（/128）', value: '128' },
  { label: '/64 地址段', value: '64' },
  { label: '/32 地址段', value: '32' }
]

function isRowPending(row: BlockEntry, nowMs: number): boolean {
  if (row.start_at && Date.parse(row.start_at) > nowMs) return true
  return !row.backend
}

function isRowExpiring(row: BlockEntry): boolean {
  return Boolean(row.expires_at && row.backend)
}

export function BlocklistPanel({ model }: { model: BlocklistModel }) {
  const { canWrite } = model
  const filtered = useMemo(() => {
    const q = model.search.trim().toLowerCase()
    return model.items.filter((row) => {
      if (model.familyFilter && row.family !== model.familyFilter) return false
      const pending = isRowPending(row, model.nowServerMs)
      if (model.statusFilter === 'pending' && !pending) return false
      if (model.statusFilter === 'active' && (pending || !isRowExpiring(row))) return false
      if (model.statusFilter === 'expiring' && (pending || !isRowExpiring(row))) return false
      if (!q) return true
      return row.address.toLowerCase().includes(q) || (row.remark || '').toLowerCase().includes(q) || (row.backend || '').toLowerCase().includes(q)
    })
  }, [model.items, model.search, model.familyFilter, model.statusFilter, model.nowServerMs])

  const pager = useCardPager(filtered.length, PAGE_SIZE)
  const filterKey = `${model.search}|${model.familyFilter}|${model.statusFilter}`
  const [lastFilterKey, setLastFilterKey] = useState(filterKey)
  if (lastFilterKey !== filterKey) {
    setLastFilterKey(filterKey)
    pager.change(1)
  }

  const pendingCount = model.items.filter((r) => isRowPending(r, model.nowServerMs)).length
  const expiringCount = model.items.filter((r) => isRowExpiring(r)).length
  const activeCount = model.items.length - pendingCount
  const backends = Array.from(new Set(model.items.filter((r) => r.backend).map((r) => blockBackendLabel(r.backend))))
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
      width: 235,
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
            aria-label={`复制 ${row.address}`}
            title="复制地址"
            onClick={() => void copyText(row.address).then((ok) => ok ? toast.success('已复制地址') : toast.warning('复制失败'))}
          />
        </div>
      )
    },
    {
      key: 'status',
      header: '状态 / 来源',
      width: 132,
      cell: (row) => {
        const pending = isRowPending(row, model.nowServerMs)
        return (
          <div className="flex flex-col items-start gap-1">
            <StatusPill label={pending ? '定时待生效' : '生效中'} tone={pending ? 'info' : 'ok'} />
            <span className="text-[11px] text-muted">来源：{blockSourceLabel(row.source)}</span>
          </div>
        )
      }
    },
    {
      key: 'schedule',
      header: '生效 / 自动解封',
      width: 215,
      cell: (row) => {
        const pending = isRowPending(row, model.nowServerMs)
        return (
          <div className="flex flex-col gap-0.5 text-xs">
            {row.start_at && pending ? (
              <span className="text-foreground">开始：<span className="font-mono">{fmtTime(row.start_at)}</span></span>
            ) : null}
            {row.expires_at ? (
              <>
                <span className="font-medium text-warning">剩余 {formatDurationCompact(Date.parse(row.expires_at) - model.nowServerMs)} 解封</span>
                <span className="font-mono text-[11px] text-muted">截止 {fmtTime(row.expires_at)}</span>
              </>
            ) : (
              <span className="text-muted">永久封禁（手动解除）</span>
            )}
          </div>
        )
      }
    },
    {
      key: 'backend',
      header: '生效引擎',
      width: 104,
      cell: (row) => row.backend
        ? <StatusPill label={blockBackendLabel(row.backend)} tone={row.backend === 'nftables' || row.backend === 'iptables' ? 'info' : 'neutral'} />
        : <StatusPill label="待下发" tone="neutral" />
    },
    {
      key: 'remark',
      header: '备注',
      width: 150,
      cell: (row) => <span title={row.remark || undefined} className="block max-w-[240px] truncate text-xs text-muted">{row.remark || '-'}</span>
    },
    ...(canWrite ? [{
      key: 'actions',
      header: '操作',
      width: 195,
      align: 'end' as const,
      cell: (row: BlockEntry) => (
        <div className="flex flex-wrap justify-end gap-1.5">
          <Button type="ghost" size="sm" icon={CalendarClock} className="whitespace-nowrap" onClick={() => model.openScheduleEdit(row)}>定时/期限</Button>
          <Button type="danger-ghost" size="sm" className="whitespace-nowrap" onClick={() => void model.unblock(row)}>
            {row.backend ? '解除封禁' : '取消计划'}
          </Button>
        </div>
      )
    }] : [])
  ]

  const subViewBar = (
    <div className="flex flex-wrap items-center gap-2">
      <Segmented
        options={[{ label: '黑名单列表', value: 'list' }, { label: '日志与流量封禁', value: 'analysis' }]}
        value={model.subView}
        onChange={model.changeSubView}
      />
    </div>
  )

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <div className="grid gap-3.5 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard title="黑名单记录" value={model.items.length} hint={`生效 ${activeCount} 条 · 定时待生效 ${pendingCount} 条`} icon={Ban} tone={model.items.length > 0 ? 'danger' : 'default'} />
        <StatCard title="限时封禁中" value={expiringCount} hint="到期自动解封，无需人工干预" icon={Timer} tone={expiringCount > 0 ? 'warning' : 'default'} />
        <StatCard title="IPv4 / IPv6 封禁" value={`${model.items.filter((r) => r.family === 'ipv4').length} / ${model.items.filter((r) => r.family === 'ipv6').length}`} hint="支持单 IP、/28、/24、/64、/32 粒度" icon={Globe} />
        <StatCard
          title="生效后端"
          value={backends.length ? backends.join(' + ') : '-'}
          hint={nativeCount ? `${nativeCount} 条走原生 nftables/iptables（input+forward 双链）` : '原生 nftables/iptables 优先，重启自动恢复'}
          icon={Layers}
        />
      </div>

      {model.subView === 'analysis' ? (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-surface px-4 py-3 shadow-[var(--card-shadow)]">
            {subViewBar}
            <div className="flex flex-wrap items-center gap-2">
              {canWrite ? <Button size="sm" type="danger" icon={Ban} onClick={model.openBlock}>手动拉黑 IP / 网段</Button> : null}
            </div>
          </div>
          <BlocklistAnalysis model={model} />
        </>
      ) : (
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
                支持定时生效、定时/限时自动解封与网段粒度封禁；调度内置于黑名单模块（15 秒精度），不占用「计划任务」
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" type="text" icon={RefreshCw} loading={model.loading} aria-label="刷新黑名单" onClick={() => void model.load()} />
            {canWrite ? (
              <>
                <Button size="sm" icon={RefreshCw} loading={model.syncing} onClick={() => void model.sync()}>同步/迁移封禁规则</Button>
                <Button size="sm" type="danger" icon={Ban} onClick={model.openBlock}>拉黑 IP / 网段</Button>
              </>
            ) : null}
          </div>
        </div>

        <div className="flex flex-col gap-3 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            {subViewBar}
            <div className="flex flex-wrap items-center gap-2 text-xs text-muted">
              <Network className="size-3.5" />
              三层防火墙 + Nginx 应用层双层拦截
            </div>
          </div>
          <Alert tone="info" title="双层生效与定时调度保护">
            三层封禁优先写入面板原生 nftables 表（input + forward 双链、优先级早于 Docker/ufw，重启自动恢复）；
            {l7?.supported
              ? `同时自动同步 ${l7.entries} 条生效中的 deny 规则到 Nginx（${l7.path || 'conf.d'}），按还原后的真实访客 IP 返回 403。`
              : '本机未检测到可自动接入的 Nginx，仅三层防火墙生效。'}
            定时待生效条目到点才会下发；限时条目到期后三层与 Nginx 规则一并自动清除（面板停机期间到期的条目会在重启后立即补清）。
            系统会自动保护当前登录来源 IP
            {model.clientIp ? <>（<span className="font-mono font-medium">{model.clientIp}</span>）</> : null}
            、环回地址与 /0 全网段。
          </Alert>
          {l7?.error ? <Alert tone="warn" title="Nginx 应用层拦截同步异常">{l7.error}（三层防火墙封禁不受影响）</Alert> : null}

          <div className="flex flex-wrap items-center justify-between gap-2.5">
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative w-56 sm:w-64">
                <Search className="pointer-events-none absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted" />
                <Input value={model.search} onChange={model.setSearch} placeholder="搜索 IP / 网段 / 备注…" className="pl-8" />
              </div>
              <Segmented options={familyOptions} value={model.familyFilter} onChange={model.setFamilyFilter} />
              <Segmented options={statusOptions} value={model.statusFilter} onChange={model.setStatusFilter} />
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
            emptyDescription={model.items.length ? '尝试调整搜索关键字或状态筛选。' : '点击右上角「拉黑 IP / 网段」，支持单 IP、网段粒度、定时生效与自动解封。'}
            aria-label="IP 访问黑名单"
          />

          <CardPager pager={pager} label={`共 ${filtered.length} 条记录 · 第 ${pager.page} / ${pager.totalPages} 页`} />
        </div>
      </section>
      )}

      <Dialog
        open={model.blockOpen}
        onOpenChange={model.setBlockOpen}
        title="拉黑 IP / 网段（支持定时与自动解封）"
        width={700}
        okText={model.preview.valid.length
          ? `${model.startMode === 'later' ? '定时拉黑' : '立即拉黑'} ${model.preview.valid.length} 个目标`
          : '确认封禁'}
        okDisabled={!model.preview.valid.length || model.preview.errors.length > 0}
        confirmLoading={model.saving}
        onOk={() => void model.submitBlock()}
      >
        <div className="flex flex-col gap-4">
          <Alert tone="warn" title="封禁后阻断全部端口">
            生效期间会同时阻断该来源对网站、面板、SSH 等所有服务的访问。
            {model.clientIp ? <> 当前登录 IP 为 <span className="font-mono font-semibold">{model.clientIp}</span>，包含该 IP 的网段也会被自动拦截保护。</> : null}
          </Alert>

          <FormField label="IPv4 / IPv6 地址或 CIDR" required help="每行一个，或用空格、逗号分隔；单次最多 100 个。下方粒度仅作用于未写 / 前缀的裸 IP">
            <TextAreaField
              value={model.inputText}
              onChange={model.setInputText}
              rows={5}
              className="font-mono text-xs"
              placeholder={'203.0.113.45\n2001:db8::dead\n192.0.2.0/24, 2408:8000::/32'}
            />
          </FormField>

          <div className="grid gap-3 sm:grid-cols-2">
            <FormField label="IPv4 封禁粒度" help="如 203.0.113.45 选 /28 时封 203.0.113.32/28">
              <SelectField value={model.v4Scope} onChange={(v) => model.setV4Scope(String(v))} options={v4ScopeOptions} />
            </FormField>
            <FormField label="IPv6 封禁粒度" help="如 2001:db8::1234 选 /64 时封 2001:db8::/64">
              <SelectField value={model.v6Scope} onChange={(v) => model.setV6Scope(String(v))} options={v6ScopeOptions} />
            </FormField>
          </div>

          {model.inputText.trim() ? (
            <div className="flex flex-col gap-2 rounded-xl border border-separator bg-surface-secondary/50 p-3 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium text-foreground">按粒度换算后实时校验：</span>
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
                </ul>
              ) : null}
            </div>
          ) : null}

          <div className="grid gap-3 sm:grid-cols-2">
            <FormField label="开始生效时间" help="定时生效由黑名单自身调度执行，到点自动下发规则">
              <div className="flex flex-col gap-2">
                <Segmented
                  options={[{ label: '立即生效', value: 'now' }, { label: '定时生效', value: 'later' }]}
                  value={model.startMode}
                  onChange={(v) => model.setStartMode(v === 'later' ? 'later' : 'now')}
                />
                {model.startMode === 'later' ? (
                  <Input type="datetime-local" value={model.startAtLocal} onChange={model.setStartAtLocal} aria-label="定时生效开始时间" />
                ) : null}
              </div>
            </FormField>
            <FormField label="封禁时长 / 自动解封" help="限时封禁到期后自动从三层防火墙与 Nginx 中移除">
              <div className="flex flex-col gap-2">
                <SelectField value={model.durationChoice} onChange={(v) => model.setDurationChoice(String(v))} options={DURATION_OPTIONS} />
                {model.durationChoice === 'custom' ? (
                  <Input type="datetime-local" value={model.expiresAtLocal} onChange={model.setExpiresAtLocal} aria-label="指定自动解封时间" />
                ) : null}
              </div>
            </FormField>
          </div>

          <FormField label="备注（可选）">
            <Input value={model.remark} onChange={model.setRemark} placeholder="如：恶意扫描源 / CC 攻击 IP" maxLength={120} />
          </FormField>
        </div>
      </Dialog>

      <Dialog
        open={Boolean(model.editingRow)}
        onOpenChange={(open) => { if (!open) model.setEditingRow(null) }}
        title={model.editingRow ? `调整定时与期限 · ${model.editingRow.address}` : '调整定时与期限'}
        width={560}
        okText="保存封禁计划"
        confirmLoading={model.editSaving}
        onOk={() => void model.submitScheduleEdit()}
      >
        <div className="flex flex-col gap-4">
          <p className="text-xs text-muted">
            若把已生效的封禁改为未来时间生效，会立即从三层防火墙与 Nginx 撤下，到设定时间再自动下发；改为永久则清除自动解封时间。
          </p>
          <FormField label="开始生效时间">
            <div className="flex flex-col gap-2">
              <Segmented
                options={[{ label: '立即生效', value: 'now' }, { label: '定时生效', value: 'later' }]}
                value={model.editStartMode}
                onChange={(v) => model.setEditStartMode(v === 'later' ? 'later' : 'now')}
              />
              {model.editStartMode === 'later' ? (
                <Input type="datetime-local" value={model.editStartAtLocal} onChange={model.setEditStartAtLocal} aria-label="编辑定时生效时间" />
              ) : null}
            </div>
          </FormField>
          <FormField label="封禁时长 / 自动解封">
            <div className="flex flex-col gap-2">
              <SelectField value={model.editDurationChoice} onChange={(v) => model.setEditDurationChoice(String(v))} options={DURATION_OPTIONS} />
              {model.editDurationChoice === 'custom' ? (
                <Input type="datetime-local" value={model.editExpiresAtLocal} onChange={model.setEditExpiresAtLocal} aria-label="编辑自动解封时间" />
              ) : null}
            </div>
          </FormField>
          <FormField label="备注">
            <Input value={model.editRemark} onChange={model.setEditRemark} maxLength={120} />
          </FormField>
        </div>
      </Dialog>
    </div>
  )
}
