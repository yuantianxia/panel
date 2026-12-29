import { Ban, Cloud, Flame, Shield, ShieldCheck } from 'lucide-react'
import { usePage } from '../../app/page'
import { PageHeader, Panel, Segmented, StatusPill } from '../../components/kit'
import { useFirewallModel } from '../Firewall/useFirewallModel'
import { FirewallOverview } from '../Firewall/components/FirewallOverview'
import { LocalRulesPanel } from '../Firewall/components/LocalRulesPanel'
import { CloudSGPanel } from '../Firewall/components/CloudSGPanel'
import { FirewallDialogs } from '../Firewall/components/FirewallDialogs'
import SecurityPage from '../Security'
import { BlocklistPanel, useBlocklistModel } from './blocklist'

type HubTab = 'firewall' | 'blocklist' | 'cloud' | 'scan'

const SECTIONS: { key: HubTab; label: string; shortLabel: string; description: string; icon: typeof Flame }[] = [
  { key: 'firewall', label: '端口防火墙', shortLabel: '端口防火墙', description: 'TCP / UDP / 双协议端口放行与拦截', icon: Flame },
  { key: 'blocklist', label: 'IP 黑名单', shortLabel: 'IP 黑名单', description: 'IPv4 / IPv6 整 IP 与网段封禁', icon: Ban },
  { key: 'cloud', label: '云安全组', shortLabel: '云安全组', description: '云平台侧入站与出站规则同步', icon: Cloud },
  { key: 'scan', label: '安全盘点', shortLabel: '安全盘点', description: '组件 CVE 匹配与风险盘点', icon: ShieldCheck }
]

function BlocklistSection() {
  const model = useBlocklistModel()
  return <BlocklistPanel model={model} />
}

export default function SecurityHubPage() {
  const { route, replaceQuery } = usePage()
  const firewallModel = useFirewallModel()
  const rawTab = route.query.tab
  const tab: HubTab = rawTab === 'blocklist' || rawTab === 'cloud' || rawTab === 'scan' ? rawTab : 'firewall'

  const changeTab = (next: string) => {
    void replaceQuery(next === 'firewall' ? {} : { tab: next })
  }

  const fw = firewallModel.fw
  const toolLabel = fw.tool && fw.tool !== 'none' ? fw.tool : (fw.native_tool || '未检测到')

  return (
    <main className="flex min-w-0 flex-col gap-4 pb-6">
      <PageHeader
        title="安全中心"
        description="统一管理本机端口防火墙、IPv4/IPv6 访问黑名单、云安全组与组件安全盘点。"
      />

      <div className="flex min-w-0 items-start gap-5">
        <aside className="sticky top-0 hidden w-60 shrink-0 flex-col gap-3 min-[901px]:flex">
          <nav aria-label="安全中心分区" className="flex flex-col gap-1 rounded-2xl bg-surface p-2 shadow-[var(--card-shadow)]">
            {SECTIONS.map((section) => {
              const Icon = section.icon
              const active = tab === section.key
              return (
                <button
                  key={section.key}
                  type="button"
                  aria-current={active ? 'true' : undefined}
                  onClick={() => changeTab(section.key)}
                  className={`flex items-start gap-2.5 rounded-xl px-2.5 py-2 text-left transition-colors ${
                    active ? 'bg-accent-soft text-accent' : 'text-foreground/80 hover:bg-surface-tertiary hover:text-foreground'
                  }`}
                >
                  <Icon className={`mt-0.5 size-4 shrink-0 ${active ? 'text-accent' : 'text-muted'}`} />
                  <span className="min-w-0 flex-1">
                    <span className={`block truncate text-[13px] leading-5 ${active ? 'font-semibold' : 'font-medium'}`}>{section.label}</span>
                    <span className={`block truncate text-xs leading-4 ${active ? 'text-accent/75' : 'text-muted'}`}>{section.description}</span>
                  </span>
                </button>
              )
            })}
          </nav>

          <Panel dense title="本机防护状态" icon={Shield}>
            <div className="flex flex-col divide-y divide-separator text-xs">
              <div className="flex items-center justify-between gap-2 py-1.5">
                <span className="text-muted">防火墙工具</span>
                <span className="font-mono font-medium text-foreground">{toolLabel}</span>
              </div>
              <div className="flex items-center justify-between gap-2 py-1.5">
                <span className="text-muted">系统防火墙</span>
                <StatusPill label={fw.tool !== 'none' && fw.enabled ? '运行中' : '未启用'} tone={fw.tool !== 'none' && fw.enabled ? 'ok' : 'warn'} />
              </div>
              <div className="flex items-center justify-between gap-2 py-1.5">
                <span className="text-muted">托管端口规则</span>
                <span className="font-mono font-medium text-foreground">{firewallModel.rules.length} 条</span>
              </div>
              <div className="flex items-center justify-between gap-2 py-1.5">
                <span className="text-muted">防扫描保护</span>
                <StatusPill label={fw.anti_scan ? '已开启' : '未开启'} tone={fw.anti_scan ? 'ok' : 'neutral'} />
              </div>
            </div>
          </Panel>
        </aside>

        <div className="flex min-w-0 flex-1 flex-col gap-4">
          <div className="min-[901px]:hidden">
            <Segmented
              options={SECTIONS.map((s) => ({ label: s.shortLabel, value: s.key }))}
              value={tab}
              onChange={changeTab}
              block
            />
          </div>

          {tab === 'firewall' ? (
            <div className="flex min-w-0 flex-col gap-4">
              <FirewallOverview model={firewallModel} />
              <LocalRulesPanel model={firewallModel} />
            </div>
          ) : null}
          {tab === 'blocklist' ? <BlocklistSection /> : null}
          {tab === 'cloud' ? <CloudSGPanel model={firewallModel} /> : null}
          {tab === 'scan' ? <SecurityPage /> : null}
        </div>
      </div>

      <FirewallDialogs model={firewallModel} />
    </main>
  )
}
