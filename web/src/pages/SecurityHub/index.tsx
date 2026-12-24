import { Shield } from 'lucide-react'
import { usePage } from '../../app/page'
import { Segmented } from '../../components/kit'
import FirewallPage from '../Firewall'
import SecurityPage from '../Security'

const tabs = [
  { label: '防火墙', value: 'firewall' as const },
  { label: '安全盘点', value: 'scan' as const }
]

export default function SecurityHubPage() {
  const { route, replaceQuery } = usePage()
  const tab = route.query.tab === 'scan' ? 'scan' : 'firewall'

  return (
    <main className="flex min-w-0 flex-col gap-4 pb-6">
      <section className="overflow-hidden rounded-2xl bg-surface shadow-[var(--card-shadow)]">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5 sm:px-5">
          <div className="flex min-w-0 items-center gap-3">
            <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent-soft text-accent">
              <Shield className="size-5" />
            </span>
            <div className="min-w-0">
              <h1 className="text-lg font-semibold tracking-tight text-foreground">安全中心</h1>
              <p className="mt-0.5 text-xs text-muted">
                {tab === 'firewall'
                  ? '本机系统防火墙（ufw / firewalld）与云侧安全组统一工作台'
                  : '自动盘点本机组件，OSV CVE 确定性匹配与 AI 风险评估'}
              </p>
            </div>
          </div>
          <Segmented
            options={tabs}
            value={tab}
            onChange={(value) => void replaceQuery(value === 'firewall' ? {} : { tab: value })}
          />
        </div>
      </section>

      {tab === 'firewall' ? <FirewallPage /> : <SecurityPage />}
    </main>
  )
}
