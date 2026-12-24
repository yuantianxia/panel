import { Cloud, LockKeyhole, Plus, ShieldCheck } from 'lucide-react'
import { Button, Segmented, StatusPill } from '../../components/kit'
import { useDnsModel } from './useDnsModel'
import { AccountsSidebar } from './components/AccountsSidebar'
import { AccountDrawer } from './components/AccountDrawer'
import { RecordsPanel } from './components/RecordsPanel'
import { BatchTtlDialog, ImportRecordsDialog, RecordFormDialog } from './components/RecordDialogs'
import { LogsView } from './components/LogsView'
import { CdnCredentialsDialog } from './components/CdnCredentialsDialog'

export default function DnsPage() {
  const model = useDnsModel()
  const supportedProviderCount = model.providers.filter((p) => p.supported).length

  return (
    <main className="flex min-w-0 flex-col gap-4 pb-6">
      <section className="overflow-hidden rounded-2xl bg-surface shadow-[var(--card-shadow)]">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5 sm:px-5">
          <div className="flex min-w-0 items-center gap-3">
            <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent-soft text-accent"><Cloud className="size-5" /></span>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2.5">
                <h1 className="text-lg font-semibold tracking-tight text-foreground">域名解析</h1>
                <div className="flex items-center gap-2 text-xs text-muted">
                  <StatusPill label={`${model.accounts.length} 个账户`} tone="neutral" />
                  {supportedProviderCount ? <StatusPill label={`${supportedProviderCount} 家服务商`} tone="info" /> : null}
                </div>
              </div>
              <p className="mt-0.5 flex items-center gap-1.5 text-xs text-muted">
                <LockKeyhole className="size-3 text-accent" />
                左栏直接切换账户与主域名 · 凭据加密存储，由服务端调用云厂商 API
              </p>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button size="sm" icon={ShieldCheck} onClick={model.openCdnCfg}>CDN 凭据</Button>
            <Button size="sm" type="primary" icon={Plus} onClick={model.openAddAccount}>添加账户</Button>
          </div>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-separator bg-surface-secondary/40 px-4 py-2 sm:px-5">
          <Segmented
            options={[{ label: '记录工作台', value: 'records' as const }, { label: '操作日志', value: 'logs' as const }]}
            value={model.tab}
            onChange={(value) => model.setTab(value)}
          />
          <span className="text-xs text-muted">支持华为云、阿里云、腾讯云、Cloudflare 等多云 DNS</span>
        </div>
      </section>

      {model.tab === 'records' ? (
        <div className="flex min-w-0 flex-col items-start gap-4 lg:flex-row">
          <AccountsSidebar model={model} />
          <div className="min-w-0 w-full flex-1">
            <RecordsPanel model={model} />
          </div>
        </div>
      ) : <LogsView model={model} />}

      <AccountDrawer model={model} />
      <RecordFormDialog model={model} />
      <BatchTtlDialog model={model} />
      <ImportRecordsDialog model={model} />
      <CdnCredentialsDialog model={model} />
    </main>
  )
}
