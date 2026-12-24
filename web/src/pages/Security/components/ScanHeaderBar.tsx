import { Box, CircleAlert, Play, RefreshCw, Shield, TriangleAlert } from 'lucide-react'
import { Button, Progress, Segmented, StatusPill } from '../../../components/kit'
import { fmtTime } from '../../../utils'
import type { SecurityModel, SecuritySubTab } from '../useSecurityModel'

export function ScanHeaderBar({ model }: { model: SecurityModel }) {
  const scan = model.activeScan
  const subTabOptions: { label: string; value: SecuritySubTab }[] = [
    { label: `漏洞发现 (${model.filteredRows.length})`, value: 'findings' },
    { label: `扫描历史 (${model.historyRows.length})`, value: 'history' },
    ...(model.auth.role === 'admin' ? [{ label: '扫描设置', value: 'settings' as const }] : [])
  ]

  const kpiCards = [
    {
      key: 'all',
      title: '组件总数',
      value: scan ? scan.component_count ?? '-' : '-',
      hint: '系统包 / Docker / 应用 / 运行时',
      icon: Box,
      toneClass: 'text-foreground',
      active: model.subTab === 'findings' && model.sevFilter === '',
      onClick: () => { model.setSevFilter(''); model.setSubTab('findings') }
    },
    {
      key: 'high',
      title: '高危发现',
      value: scan ? scan.high_count ?? '-' : '-',
      hint: '含 Critical（CVSS ≥ 7）· 点击筛选',
      icon: TriangleAlert,
      toneClass: scan && (scan.high_count ?? 0) > 0 ? 'text-danger' : 'text-success',
      active: model.subTab === 'findings' && model.sevFilter === 'high',
      onClick: () => model.jumpToSeverity('high')
    },
    {
      key: 'medium',
      title: '中危发现',
      value: scan ? scan.med_count ?? '-' : '-',
      hint: 'CVSS 4 - 6.9 或中等影响 · 点击筛选',
      icon: CircleAlert,
      toneClass: 'text-warning',
      active: model.subTab === 'findings' && model.sevFilter === 'medium',
      onClick: () => model.jumpToSeverity('medium')
    },
    {
      key: 'low',
      title: '低危发现',
      value: scan ? scan.low_count ?? '-' : '-',
      hint: '影响有限，建议例行升级 · 点击筛选',
      icon: Shield,
      toneClass: 'text-foreground',
      active: model.subTab === 'findings' && model.sevFilter === 'low',
      onClick: () => model.jumpToSeverity('low')
    }
  ]

  return (
    <div className="flex flex-col gap-4">
      {/* 4 个可点击 KPI 卡片 */}
      <div className="grid gap-3.5 md:grid-cols-2 xl:grid-cols-4">
        {kpiCards.map((card) => {
          const Icon = card.icon
          return (
            <button
              key={card.key}
              type="button"
              onClick={card.onClick}
              className={`cursor-pointer rounded-2xl bg-surface p-3.5 text-left shadow-[var(--card-shadow)] transition hover:bg-surface-secondary/50 ${
                card.active ? 'ring-1 ring-[var(--accent)]' : ''
              }`}
            >
              <div className="flex items-center justify-between gap-2">
                <p className="text-[13px] text-muted">{card.title}</p>
                <Icon className="size-4 text-muted" />
              </div>
              <p className={`mt-1.5 text-2xl font-semibold tabular-nums ${card.toneClass}`}>{card.value}</p>
              <p className="mt-0.5 text-xs leading-4 text-muted">{card.hint}</p>
            </button>
          )
        })}
      </div>

      {/* 紧凑扫描状态控制条 + 子页签 */}
      <section className="overflow-hidden rounded-2xl bg-surface shadow-[var(--card-shadow)]">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
          <div className="flex min-w-0 flex-wrap items-center gap-2.5 text-xs text-muted">
            {model.scanning ? (
              <>
                <StatusPill label="扫描进行中" tone="info" />
                <span className="text-foreground">当前步骤：{model.scanStep || '准备中'}…</span>
              </>
            ) : scan?.finished_at ? (
              <>
                <StatusPill
                  label={scan.status === 'failed' ? '上次扫描失败' : '扫描已完成'}
                  tone={scan.status === 'failed' ? 'danger' : 'ok'}
                />
                <span className="font-mono">{fmtTime(scan.started_at)}</span>
                {scan.osv_ok ? <StatusPill label="OSV 正常" tone="neutral" /> : scan.osv_attempted ? <StatusPill label="OSV 异常" tone="warn" /> : null}
                {model.aiReady ? <StatusPill label="AI 已配置" tone="info" /> : <StatusPill label="未接入 AI" tone="neutral" />}
                {scan.status === 'failed' && scan.error ? <span className="text-danger">{scan.error}</span> : null}
              </>
            ) : (
              <span>还没有扫描记录，点击右侧「立即扫描」开始首次组件盘点</span>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-2">
            {model.auth.role !== 'viewer' ? (
              <Button type="primary" size="sm" icon={Play} loading={model.scanning} onClick={() => void model.runScan()}>
                {model.scanning ? '扫描中…' : '立即扫描'}
              </Button>
            ) : null}
            <Button size="sm" icon={RefreshCw} onClick={model.loadAll}>刷新</Button>
          </div>
        </div>

        {model.scanning ? (
          <div className="px-4 pb-3">
            <Progress value={-1} size="sm" color="accent" />
          </div>
        ) : null}

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-separator bg-surface-secondary/40 px-4 py-2">
          <Segmented
            options={subTabOptions}
            value={model.subTab}
            onChange={(value) => model.setSubTab(value)}
          />
          <span className="text-xs text-muted">
            {model.ignoredCount > 0 ? `已忽略 ${model.ignoredCount} 项 · ` : ''}按组件聚合，优先展示高危项
          </span>
        </div>
      </section>
    </div>
  )
}
