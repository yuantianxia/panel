import { useMemo, useState } from 'react'
import { ChevronDown, ChevronUp, FileText, Sparkles } from 'lucide-react'
import { Alert, Button, StatusPill } from '../../../components/kit'
import { openCve, parseScanReport } from '../security-utils'
import type { SecurityModel } from '../useSecurityModel'

const chipClass = 'cursor-pointer rounded-md border border-border bg-surface-secondary px-1.5 py-0.5 font-mono text-[11px] hover:text-accent'

export function ReportBanner({ model }: { model: SecurityModel }) {
  const scan = model.activeScan
  const [expanded, setExpanded] = useState(false)
  const report = useMemo(() => parseScanReport(scan?.summary), [scan?.summary])

  const osvFailed = Boolean(scan?.osv_attempted && !scan.osv_ok)
  const needAiSetup = Boolean(scan && !model.aiReady)

  if (!report && !osvFailed && !needAiSetup) return null

  const hasExpandableDetails = Boolean(
    report && (report.isAiReport || report.highRiskItems.length > 0 || report.extraNotes.length > 0)
  )

  return (
    <div className="flex flex-col gap-3">
      {osvFailed ? (
        <Alert tone="warn" title="OSV 数据源本轮不可用">
          系统包的确定性 CVE 匹配未完成（多为 api.osv.dev 访问受限）。
          {model.auth.role === 'admin' ? (
            <Button type="text" size="sm" className="ml-1" onClick={model.jumpToSettings}>前往测试连通性</Button>
          ) : null}
        </Alert>
      ) : null}

      {needAiSetup ? (
        <Alert tone="info" title="尚未接入 AI 深度分析">
          接入 AI 后可补全内核、OpenSSH、Docker 镜像等 OSV 覆盖不到的风险分析，并生成中文修复建议。
          {model.auth.role === 'admin' ? (
            <Button type="text" size="sm" className="ml-1" onClick={model.jumpToSettings}>去配置</Button>
          ) : null}
        </Alert>
      ) : null}

      {report ? (
        <section className="overflow-hidden rounded-2xl bg-surface shadow-[var(--card-shadow)]">
          <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
            <div className="flex min-w-0 flex-1 items-center gap-2.5">
              <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-accent-soft text-accent">
                {report.isAiReport ? <Sparkles className="size-4" /> : <FileText className="size-4" />}
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="text-sm font-semibold text-foreground">风险分析摘要</h2>
                  <StatusPill label={report.isAiReport ? 'AI 报告' : '确定性摘要'} tone={report.isAiReport ? 'info' : 'neutral'} />
                  {report.aiWarning ? <StatusPill label="AI 已降级" tone="warn" /> : null}
                </div>
                <p className="mt-0.5 truncate text-xs text-muted" title={report.overview}>{report.overview}</p>
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-1.5">
              {report.aiWarning && model.auth.role === 'admin' ? (
                <Button size="sm" type="text" onClick={model.jumpToSettings}>检查 AI 设置</Button>
              ) : null}
              {hasExpandableDetails ? (
                <Button
                  size="sm"
                  type="text"
                  icon={expanded ? ChevronUp : ChevronDown}
                  onClick={() => setExpanded((v) => !v)}
                >
                  {expanded ? '收起详情' : report.isAiReport ? '展开完整报告' : `展开高危重点 (${report.highRiskItems.length})`}
                </Button>
              ) : null}
            </div>
          </div>

          {report.aiWarning ? (
            <div className="border-t border-separator bg-warning-soft/35 px-4 py-2 text-xs text-warning">
              {report.aiWarning}
            </div>
          ) : null}

          {expanded && hasExpandableDetails ? (
            <div className="border-t border-separator px-4 py-3.5 text-[13px] leading-relaxed">
              {report.isAiReport ? (
                <div className="whitespace-pre-wrap text-foreground">{report.rawBody}</div>
              ) : (
                <div className="flex flex-col gap-2.5">
                  {report.highRiskItems.length > 0 ? (
                    <div>
                      <p className="mb-2 text-xs font-medium text-muted">高危组件（优先升级）</p>
                      <div className="grid gap-2 md:grid-cols-2">
                        {report.highRiskItems.map((item) => (
                          <div key={`${item.component}-${item.version}`} className="flex flex-col gap-1.5 rounded-xl border border-separator bg-surface-secondary/40 px-3 py-2">
                            <div className="flex items-center justify-between gap-2">
                              <span className="truncate font-mono text-xs font-semibold text-foreground">{item.component}</span>
                              <span className="shrink-0 font-mono text-[11px] text-muted">{item.version}</span>
                            </div>
                            {item.cves.length > 0 ? (
                              <div className="flex flex-wrap items-center gap-1">
                                {item.cves.map((cve) => (
                                  <button key={cve} type="button" className={chipClass} onClick={() => openCve(cve)}>{cve}</button>
                                ))}
                                {item.totalCves > item.cves.length ? (
                                  <span className="text-[11px] text-muted">+{item.totalCves - item.cves.length}</span>
                                ) : null}
                              </div>
                            ) : null}
                          </div>
                        ))}
                      </div>
                    </div>
                  ) : null}
                  {report.extraNotes.map((line, i) => (
                    <p key={i} className="text-xs text-muted">{line}</p>
                  ))}
                </div>
              )}
            </div>
          ) : null}
        </section>
      ) : null}
    </div>
  )
}
