import { Copy, Wrench } from 'lucide-react'
import { Button, Descriptions, Drawer, EmptyState, Panel, StatusPill } from '../../../components/kit'
import { toast } from '../../../feedback'
import { copyText, cveCount, cveList, kindLabel, openCve, sevLabel, sevTone } from '../security-utils'
import type { SecurityModel } from '../useSecurityModel'

const chipClass = 'cursor-pointer rounded-md border border-border bg-surface-secondary px-1.5 py-0.5 font-mono text-xs hover:text-accent'

export function FindingDetailDrawer({ model }: { model: SecurityModel }) {
  const detail = model.detail
  const canWrite = model.auth.role !== 'viewer'
  const isAdmin = model.auth.role === 'admin'
  const cves = cveList(detail?.cve_ids, 100)

  const handleCopyCves = () => {
    if (!cves.length) return
    void copyText(cves.join(', ')).then((ok) =>
      ok ? toast.success(`已复制 ${cves.length} 个 CVE 编号`) : toast.warning('复制失败，请手动复制')
    )
  }

  return (
    <Drawer
      open={model.detailOpen}
      title={detail?.component || '漏洞详情'}
      width={560}
      onOpenChange={model.setDetailOpen}
      footer={
        <>
          <Button onClick={() => model.setDetailOpen(false)}>关闭</Button>
          {canWrite && detail ? (
            <Button onClick={() => { void model.toggleIgnore(detail); model.setDetailOpen(false) }}>
              {detail.ignored ? '恢复该条' : '忽略该条'}
            </Button>
          ) : null}
          {isAdmin && detail && detail.kind === 'system_pkg' && !model.viewingScan ? (
            <Button
              type="danger"
              icon={Wrench}
              onClick={() => {
                model.setDetailOpen(false)
                void model.confirmFix([detail.component])
              }}
            >
              升级该组件
            </Button>
          ) : null}
        </>
      }
    >
      {detail ? (
        <div className="flex flex-col gap-4">
          <Descriptions items={[
            { label: '组件', value: <b>{detail.component}</b> },
            { label: '版本', value: <span className="font-mono">{detail.version || '-'}</span> },
            { label: '类型', value: kindLabel(detail.kind) },
            { label: '来源', value: detail.source === 'osv' ? 'OSV 数据库（确定性匹配）' : 'AI 分析（仅供参考）' },
            {
              label: '严重度',
              value: (
                <span className="flex items-center gap-2">
                  <StatusPill label={sevLabel(detail.severity)} tone={sevTone(detail.severity)} />
                  {detail.cvss ? <span className="font-mono">CVSS {detail.cvss}</span> : null}
                </span>
              )
            },
            { label: '生态', value: detail.ecosystem ? <span className="font-mono">{detail.ecosystem}</span> : '-' }
          ]} />

          <Panel title="概述" dense>
            <div className="text-sm leading-relaxed">{detail.title || '-'}</div>
          </Panel>

          <Panel
            title={`关联 CVE${cves.length ? ` (${cveCount(detail.cve_ids)})` : ''}`}
            dense
            actions={cves.length ? <Button size="sm" type="text" icon={Copy} onClick={handleCopyCves}>复制全部</Button> : null}
          >
            <div className="flex flex-wrap items-center gap-1.5">
              {cves.map((cve) => (
                <button key={cve} type="button" className={chipClass} onClick={() => openCve(cve)}>{cve}</button>
              ))}
              {!cves.length ? <span className="text-xs text-muted">无关联 CVE</span> : null}
            </div>
            {cves.length ? <p className="mt-2 text-xs text-muted">点击任意 CVE 编号可在 NVD 查看完整详情。</p> : null}
          </Panel>

          <Panel title="利用条件 / 暴露面" dense>
            <div className="text-sm leading-relaxed text-muted">{detail.note || '-'}</div>
          </Panel>

          <Panel title="修复建议" dense>
            <div className="whitespace-pre-wrap text-sm leading-relaxed">{detail.fix || '建议将该组件升级到官方已修复的版本。'}</div>
          </Panel>
        </div>
      ) : <EmptyState title="暂无详情" />}
    </Drawer>
  )
}
