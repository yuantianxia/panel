import { useMemo, useState } from 'react'
import { Switch } from '@heroui/react/switch'
import { Activity, Ban, RefreshCw, ScanSearch, ShieldCheck } from 'lucide-react'
import {
  Alert, Button, CardPager, DataTable, FormField, Input, NumberField, Panel, SelectField, StatusPill, useCardPager,
  type DataTableColumn
} from '../../../components/kit'
import { fmtBytes, fmtTime } from '../../../utils'
import { DURATION_OPTIONS } from './useBlocklistModel'
import type { BlockCandidate } from './blocklist-utils'
import type { BlocklistModel } from './useBlocklistModel'

const AUTO_DURATION_OPTIONS = [
  { label: '永久封禁', value: '0' },
  { label: '封禁 30 分钟', value: '30' },
  { label: '封禁 1 小时', value: '60' },
  { label: '封禁 6 小时', value: '360' },
  { label: '封禁 24 小时', value: '1440' },
  { label: '封禁 3 天', value: '4320' },
  { label: '封禁 7 天', value: '10080' }
]

const V4_PREFIX_OPTIONS = [
  { label: '单个 IP（/32）', value: '32' },
  { label: '/28 地址段（16 个 IP）', value: '28' },
  { label: '/24 地址段（256 个 IP）', value: '24' }
]

const V6_PREFIX_OPTIONS = [
  { label: '单个 IP（/128）', value: '128' },
  { label: '/64 地址段', value: '64' },
  { label: '/32 地址段', value: '32' }
]

const riskMeta: Record<string, { label: string; tone: 'danger' | 'warn' | 'info' | 'neutral' }> = {
  high: { label: '高风险', tone: 'danger' },
  medium: { label: '中风险', tone: 'warn' },
  low: { label: '低关注', tone: 'info' },
  normal: { label: '正常', tone: 'neutral' }
}

export function BlocklistAnalysis({ model }: { model: BlocklistModel }) {
  const { canWrite, autoBanCfg } = model
  const [lastQueryKey, setLastQueryKey] = useState('')
  const filtered = useMemo(() => {
    const q = model.candSearch.trim().toLowerCase()
    if (!q) return model.candidates
    return model.candidates.filter((row) =>
      row.ip.toLowerCase().includes(q) ||
      (row.location || '').toLowerCase().includes(q) ||
      (row.reasons || []).join(' ').toLowerCase().includes(q) ||
      (row.sites || []).join(' ').toLowerCase().includes(q)
    )
  }, [model.candidates, model.candSearch])

  const pager = useCardPager(filtered.length, 15)
  const qKey = model.candSearch
  if (lastQueryKey !== qKey) {
    setLastQueryKey(qKey)
    pager.change(1)
  }

  const pageRows = pager.slice(filtered)
  const pageSelectableIps = pageRows.filter((r) => !r.protected && r.prefixes.some((p) => !p.disabled)).map((r) => r.ip)
  const selInPage = pageSelectableIps.filter((ip) => model.selectedCandSet.has(ip)).length
  const allSelected = pageSelectableIps.length > 0 && selInPage === pageSelectableIps.length

  const columns: DataTableColumn<BlockCandidate>[] = [
    ...(canWrite ? [{
      key: 'select',
      width: 38,
      header: (
        <input
          type="checkbox"
          aria-label="全选当前页候选 IP"
          className="size-3.5 accent-[var(--accent)]"
          checked={allSelected}
          onChange={(e) => model.setCandidatesSelected(pageSelectableIps, e.target.checked)}
        />
      ),
      cell: (row: BlockCandidate) => {
        const disabled = Boolean(row.protected) || !row.prefixes.some((p) => !p.disabled)
        return (
          <input
            type="checkbox"
            aria-label={`选择候选 ${row.ip}`}
            className="size-3.5 accent-[var(--accent)]"
            disabled={disabled}
            checked={model.selectedCandSet.has(row.ip)}
            onChange={() => model.toggleCandidate(row.ip)}
          />
        )
      }
    }] : []),
    {
      key: 'ip',
      header: '来源 IP / 归属地',
      width: 210,
      cell: (row) => (
        <div className="flex flex-col gap-0.5">
          <div className="flex items-center gap-1.5">
            <span className={`rounded px-1 py-0.5 font-mono text-[10px] font-semibold ${row.family === 'ipv6' ? 'bg-accent-soft text-accent' : 'bg-surface-secondary text-foreground ring-1 ring-border'}`}>
              {row.family === 'ipv6' ? 'IPv6' : 'IPv4'}
            </span>
            <span className="font-mono text-xs font-medium text-foreground">{row.ip}</span>
          </div>
          <span className="text-[11px] text-muted">{row.location || '归属地未知'}{row.isp ? ` · ${row.isp}` : ''}</span>
          <span className="truncate text-[11px] text-muted" title={(row.sites || []).join(', ')}>站点：{(row.sites || []).slice(0, 2).join(', ') || '-'}{(row.sites || []).length > 2 ? ` 等 ${row.sites.length} 站` : ''}</span>
        </div>
      )
    },
    {
      key: 'window_stats',
      header: `窗口访问（近 ${model.candWindow} 分钟）`,
      width: 175,
      cell: (row) => (
        <div className="flex flex-col gap-0.5 text-xs">
          <span className="font-mono font-medium text-foreground">{row.requests} 次 · {fmtBytes(row.bytes)}</span>
          <span className="text-[11px] text-muted">404: {row.not_found} · 4xx: {row.status_4xx} · 扫描UA: {row.scanner_ua}</span>
          <span className="text-[11px] text-muted">独立路径 {row.unique_paths} · 最近 {fmtTime(row.last_at)}</span>
        </div>
      )
    },
    {
      key: 'total_traffic',
      header: '累计流量（历史统计）',
      width: 130,
      cell: (row) => row.total_hits > 0 || row.total_bytes > 0
        ? <div className="flex flex-col text-xs">
            <span className="font-mono text-foreground">{row.total_hits} PV</span>
            <span className="text-[11px] text-muted">{fmtBytes(row.total_bytes)}</span>
          </div>
        : <span className="text-xs text-muted">暂无累计</span>
    },
    {
      key: 'risk',
      header: '风险研判',
      width: 220,
      cell: (row) => {
        const meta = riskMeta[row.risk] || riskMeta.normal
        return (
          <div className="flex flex-col gap-1">
            <div className="flex items-center gap-1.5">
              <StatusPill label={`${meta.label} · ${row.score}`} tone={meta.tone} />
            </div>
            {(row.reasons || []).length > 0 ? (
              <span className="text-[11px] leading-4 text-muted">{row.reasons.slice(0, 3).join('；')}</span>
            ) : null}
            {(row.top_paths || []).length > 0 ? (
              <span className="truncate font-mono text-[10px] text-muted" title={row.top_paths.join('  ')}>{row.top_paths.slice(0, 2).join('  ')}</span>
            ) : null}
          </div>
        )
      }
    },
    {
      key: 'prefix',
      header: '封禁粒度',
      width: 196,
      cell: (row) => (
        <SelectField
          ariaLabel={`选择 ${row.ip} 的封禁粒度`}
          value={String(model.candPrefixMap[row.ip] ?? row.prefixes[0]?.prefix ?? (row.family === 'ipv6' ? 128 : 32))}
          options={row.prefixes.map((p) => ({ label: p.label, value: String(p.prefix), disabled: p.disabled }))}
          onChange={(v) => model.setCandPrefix(row.ip, Number(v))}
          disabled={!canWrite}
        />
      )
    },
    {
      key: 'status',
      header: '状态 / 操作',
      width: 165,
      align: 'end',
      cell: (row) => {
        if (row.protected) return <StatusPill label="当前登录 IP" tone="warn" />
        if (row.blocked) {
          return (
            <div className="flex flex-col items-end gap-1">
              <StatusPill label={row.block_pending ? '已排期封禁' : '已封禁'} tone={row.block_pending ? 'info' : 'ok'} />
              <span className="max-w-[150px] truncate font-mono text-[10px] text-muted" title={row.blocked_by}>规则：{row.blocked_by}</span>
              {canWrite ? (
                <Button type="text" size="sm" onClick={() => void model.unblockCandidateBlock(row)}>解除该规则</Button>
              ) : null}
            </div>
          )
        }
        return canWrite ? (
          <Button type="danger-ghost" size="sm" icon={Ban} loading={model.candBanning} onClick={() => void model.banCandidate(row)}>
            封禁所选粒度
          </Button>
        ) : <span className="text-xs text-muted">未封禁</span>
      }
    }
  ]

  const siteOptions = [{ label: '全部网站', value: 'all' }, ...model.candSites.map((s) => ({ label: s.name, value: s.name }))]

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <Panel
        title="自动封禁策略（黑名单专属调度）"
        description="按网站访问日志中的频率、404 探测与扫描器 UA 自动识别恶意 IP 并限时封禁；独立于「计划任务」，到期由黑名单自身调度自动解封。"
        icon={ShieldCheck}
        actions={canWrite && autoBanCfg ? (
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" type="primary" loading={model.autoBanSaving} onClick={() => void model.saveAutoBan()}>保存策略</Button>
            <Button size="sm" icon={ScanSearch} loading={model.autoBanScanning} onClick={() => void model.runAutoBanNow()}>立即按策略扫描一次</Button>
          </div>
        ) : undefined}
      >
        {!autoBanCfg ? (
          <div className="py-2 text-xs text-muted">策略加载中…</div>
        ) : (
          <>
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-separator bg-surface-secondary/50 px-3.5 py-2.5">
              <div className="flex items-center gap-3">
                <Switch
                  isSelected={autoBanCfg.enabled}
                  onChange={(v) => model.updateAutoBan('enabled', v)}
                  isDisabled={!canWrite}
                  aria-label="启用自动封禁"
                >
                  <Switch.Content>
                    <Switch.Control><Switch.Thumb /></Switch.Control>
                    <span className="text-sm font-medium text-foreground">开启自动封禁</span>
                  </Switch.Content>
                </Switch>
                <span className="text-xs text-muted">每 1 分钟自动评估一次访问日志，命中下方任一非零阈值即封禁</span>
              </div>
              <div className="flex flex-wrap items-center gap-3 text-xs text-muted">
                <span>上次扫描：{autoBanStatusText(model.autoBanStatus?.last_run_at)}</span>
                {model.autoBanStatus ? <span>累计自动封禁 {model.autoBanStatus.total_banned || 0} 次</span> : null}
                {model.autoBanStatus?.last_error ? <span className="text-danger">异常：{model.autoBanStatus.last_error}</span> : null}
              </div>
            </div>

            <div className="grid gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
              <FormField label="统计时间窗口" help="统计最近多少分钟的访问日志">
                <SelectField
                  value={String(autoBanCfg.window_minutes)}
                  options={[{ label: '5 分钟', value: '5' }, { label: '10 分钟', value: '10' }, { label: '15 分钟', value: '15' }, { label: '30 分钟', value: '30' }, { label: '60 分钟', value: '60' }]}
                  onChange={(v) => model.updateAutoBan('window_minutes', Number(v))}
                  disabled={!canWrite}
                />
              </FormField>
              <FormField label="最大请求次数" help="窗口内请求超过该值封禁；0 = 关闭此规则">
                <NumberField min={0} max={1000000} value={autoBanCfg.max_requests} onChange={(v) => model.updateAutoBan('max_requests', v)} disabled={!canWrite} />
              </FormField>
              <FormField label="最大 404 次数" help="窗口内 404 超过该值视为扫描探测；0 = 关闭">
                <NumberField min={0} max={1000000} value={autoBanCfg.max_not_found} onChange={(v) => model.updateAutoBan('max_not_found', v)} disabled={!canWrite} />
              </FormField>
              <FormField label="扫描器 UA 阈值" help="sqlmap/nikto/nmap 等特征 UA 次数；0 = 关闭">
                <NumberField min={0} max={100000} value={autoBanCfg.max_scanner_ua} onChange={(v) => model.updateAutoBan('max_scanner_ua', v)} disabled={!canWrite} />
              </FormField>
              <FormField label="自动封禁时长" help="到期后黑名单调度器自动解封，重启不丢计划">
                <SelectField
                  value={String(autoBanCfg.duration_minutes)}
                  options={AUTO_DURATION_OPTIONS}
                  onChange={(v) => model.updateAutoBan('duration_minutes', Number(v))}
                  disabled={!canWrite}
                />
              </FormField>
              <FormField label="IPv4 自动封禁粒度">
                <SelectField
                  value={String(autoBanCfg.ipv4_prefix)}
                  options={V4_PREFIX_OPTIONS}
                  onChange={(v) => model.updateAutoBan('ipv4_prefix', Number(v))}
                  disabled={!canWrite}
                />
              </FormField>
              <FormField label="IPv6 自动封禁粒度">
                <SelectField
                  value={String(autoBanCfg.ipv6_prefix)}
                  options={V6_PREFIX_OPTIONS}
                  onChange={(v) => model.updateAutoBan('ipv6_prefix', Number(v))}
                  disabled={!canWrite}
                />
              </FormField>
            </div>

            <Alert tone="info" title="防自锁与已有规则保护">
              自动策略不会封禁环回/内网/保留地址、服务器本机网卡 IP 或当前登录 IP，也不会把包含当前登录 IP 的网段作为目标；
              已存在的人工永久封禁不会被自动策略改写为限时。若开启自动策略，建议先用「立即按策略扫描一次」观察命中情况（立即扫描无需开启上方开关）。
            </Alert>
          </>
        )}
      </Panel>

      <Panel
        title="网站日志与流量 IP 分析"
        description="实时解析各站点访问日志并叠加历史流量统计，挑选可疑 IP 手动封禁；支持单 IP 或 /28、/24、/64、/32 网段粒度。"
        icon={Activity}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" icon={RefreshCw} loading={model.candLoading} onClick={() => void model.loadCandidates()}>重新分析</Button>
          </div>
        }
      >
        <div className="flex flex-wrap items-end gap-3">
          <div className="w-36">
            <FormField label="统计窗口">
              <SelectField
                value={model.candWindow}
                options={[{ label: '近 5 分钟', value: '5' }, { label: '近 15 分钟', value: '15' }, { label: '近 30 分钟', value: '30' }, { label: '近 1 小时', value: '60' }, { label: '近 6 小时', value: '360' }, { label: '近 24 小时', value: '1440' }]}
                onChange={(v) => { const val = String(v); model.setCandWindow(val); void model.loadCandidates({ window: val }) }}
              />
            </FormField>
          </div>
          <div className="w-44">
            <FormField label="网站">
              <SelectField
                value={model.candSite}
                options={siteOptions}
                onChange={(v) => { const val = String(v); model.setCandSite(val); void model.loadCandidates({ site: val }) }}
              />
            </FormField>
          </div>
          <div className="w-32">
            <FormField label="地址族">
              <SelectField
                value={model.candFamily}
                options={[{ label: '全部', value: '' }, { label: 'IPv4', value: 'ipv4' }, { label: 'IPv6', value: 'ipv6' }]}
                onChange={(v) => { const val = String(v); model.setCandFamily(val); void model.loadCandidates({ family: val }) }}
              />
            </FormField>
          </div>
          <div className="w-40">
            <FormField label="排序">
              <SelectField
                value={model.candSort}
                options={[{ label: '按风险分', value: 'risk' }, { label: '按窗口请求数', value: 'requests' }, { label: '按 404 次数', value: 'not_found' }, { label: '按累计 PV', value: 'hits' }, { label: '按最近活跃', value: 'last_at' }]}
                onChange={(v) => { const val = String(v); model.setCandSort(val); void model.loadCandidates({ sort: val }) }}
              />
            </FormField>
          </div>
          <div className="pb-2">
            <Switch
              isSelected={model.candOnlyUnblocked}
              onChange={(v) => { model.setCandOnlyUnblocked(v); void model.loadCandidates({ onlyUnblocked: v }) }}
            >
              <Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control>仅看未封禁</Switch.Content>
            </Switch>
          </div>
          <div className="ml-auto w-full sm:w-56">
            <Input value={model.candSearch} onChange={model.setCandSearch} placeholder="过滤 IP / 归属地 / 原因…" />
          </div>
        </div>

        {model.candMeta ? (
          <p className="text-xs text-muted">
            扫描了 {model.candMeta.scannedLines} 行有效窗口日志，命中 {model.candMeta.totalMatched} 个公网 IP（最多展示前 300 个）
            {model.candMeta.analyzedAt ? ` · 分析时间 ${fmtTime(model.candMeta.analyzedAt)}` : ''}。内网、环回与私网地址已自动过滤。
          </p>
        ) : null}

        {canWrite && model.selectedCandIps.length > 0 ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-separator bg-surface-secondary/70 px-3.5 py-2.5 text-xs">
            <span className="font-medium text-foreground">已选择 {model.selectedCandIps.length} 个候选 IP（按各行所选粒度封禁）</span>
            <div className="flex flex-wrap items-center gap-2">
              <SelectField
                ariaLabel="批量封禁时长"
                className="w-48"
                value={model.candDuration}
                options={DURATION_OPTIONS.filter((o) => o.value !== 'custom')}
                onChange={(v) => model.setCandDuration(String(v))}
              />
              <Button size="sm" type="text" onClick={() => model.setCandidatesSelected(model.selectedCandIps, false)}>清空选择</Button>
              <Button size="sm" type="danger" icon={Ban} loading={model.candBanning} onClick={() => void model.batchBanCandidates()}>
                批量封禁 ({model.selectedCandIps.length})
              </Button>
            </div>
          </div>
        ) : null}

        <DataTable
          columns={columns}
          rows={pageRows}
          rowKey={(row) => row.ip}
          loading={model.candLoading}
          emptyTitle="时间窗口内未发现可疑访问 IP"
          emptyDescription="可尝试放大统计时间窗口，或在上方调整自动封禁策略阈值。"
          ariaLabel="网站日志候选 IP 列表"
        />

        <CardPager pager={pager} label={`共 ${filtered.length} 个 IP · 第 ${pager.page} / ${pager.totalPages} 页`} />
      </Panel>
    </div>
  )
}

function autoBanStatusText(raw?: string) {
  if (!raw) return '尚未执行'
  const t = Date.parse(raw)
  return Number.isNaN(t) ? raw : fmtTime(t)
}
