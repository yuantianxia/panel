import { Alert, CodeBlock, Dialog, Progress, StatusPill } from '../../../components/kit'
import type { SecurityModel } from '../useSecurityModel'

export function FixJobDialog({ model }: { model: SecurityModel }) {
  const { fixJob } = model
  const processed = fixJob.upgraded + fixJob.no_fix + fixJob.failed
  const pct = fixJob.total > 0
    ? Math.min(100, Math.round((processed / fixJob.total) * 100))
    : (fixJob.running ? -1 : 100)

  return (
    <Dialog
      open={model.fixOpen}
      onOpenChange={model.setFixOpen}
      title="漏洞组件升级任务"
      width={680}
      showFooter={!fixJob.running && fixJob.finished}
      okText="重新扫描验证"
      cancelText="关闭"
      onOk={() => { model.setFixOpen(false); void model.runScan() }}
      onCancel={() => model.setFixOpen(false)}
    >
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            {fixJob.running ? <StatusPill label="升级进行中" tone="info" /> : fixJob.finished ? <StatusPill label="已完成" tone={fixJob.failed > 0 ? 'warn' : 'ok'} /> : null}
            {fixJob.step ? <span className="text-xs text-muted">{fixJob.step}</span> : null}
          </div>
          <div className="flex flex-wrap items-center gap-1.5 font-mono text-xs">
            <StatusPill label={`已升级 ${fixJob.upgraded}/${fixJob.total}`} tone={fixJob.upgraded > 0 ? 'ok' : 'neutral'} />
            {fixJob.no_fix > 0 ? <StatusPill label={`无修复版本 ${fixJob.no_fix}`} tone="neutral" /> : null}
            {fixJob.failed > 0 ? <StatusPill label={`失败 ${fixJob.failed}`} tone="danger" /> : null}
          </div>
        </div>

        {fixJob.running ? (
          <Progress value={pct > 0 ? pct : -1} size="sm" color="accent" />
        ) : null}

        <CodeBlock code={fixJob.lines.length ? fixJob.lines.join('\n') : '等待日志输出…'} language="upgrade.log" />

        {fixJob.summary ? (
          <Alert tone={fixJob.failed > 0 ? 'warn' : 'ok'} title="结果摘要">
            {fixJob.summary}
          </Alert>
        ) : null}
      </div>
    </Dialog>
  )
}
