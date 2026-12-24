import { Globe, Pencil, Plus, RefreshCw, ShieldCheck, Trash2, Zap } from 'lucide-react'
import { Button, Input, StatusPill } from '../../../components/kit'
import type { DnsModel } from '../useDnsModel'

export function AccountsSidebar({ model }: { model: DnsModel }) {
  const query = model.sidebarQuery.trim().toLowerCase()

  const matchesAccount = (accountId: number, name: string, providerId: string) => {
    if (!query) return true
    return name.toLowerCase().includes(query)
      || model.providerName(providerId).toLowerCase().includes(query)
      || model.shortProviderName(providerId).toLowerCase().includes(query)
      || (String(accountId) === model.activeAccountId && model.zones.some((z) => z.name.toLowerCase().includes(query)))
  }
  const active = model.accounts.find((a) => String(a.id) === model.activeAccountId)
  const activeNameMatches = !query || (active ? active.name.toLowerCase().includes(query) || model.providerName(active.provider).toLowerCase().includes(query) : false)
  const visibleAccounts = model.accounts.filter((a) => matchesAccount(a.id, a.name, a.provider))
  const visibleZones = !query || activeNameMatches ? model.zones : model.zones.filter((z) => z.name.toLowerCase().includes(query))

  const activeAccount = model.currentAccount

  return (
    <aside className="flex w-full shrink-0 flex-col overflow-hidden rounded-2xl bg-surface shadow-[var(--card-shadow)] lg:w-[300px] xl:w-[316px]">
      <div className="flex items-center justify-between border-b border-separator px-3.5 py-2.5">
        <div className="flex items-center gap-2">
          <span className="text-sm font-semibold text-foreground">解析账户与域名</span>
          <StatusPill label={String(model.accounts.length)} tone="neutral" />
        </div>
        <Button type="text" size="sm" icon={Plus} ariaLabel="添加解析账户" title="添加解析账户" onClick={model.openAddAccount} />
      </div>

      <div className="p-3">
        <Input
          value={model.sidebarQuery}
          onChange={model.setSidebarQuery}
          placeholder="搜索账户、服务商或主域名"
          aria-label="搜索账户或主域名"
          className="text-sm"
        />
      </div>

      <div className="max-h-[540px] min-h-[180px] overflow-y-auto px-2 pb-2 lg:max-h-[calc(100vh-330px)]">
        {!model.accounts.length && !model.accLoading ? (
          <div className="px-2 py-3 text-center">
            <p className="text-xs text-muted">尚未接入解析账户</p>
            <Button size="sm" type="primary" icon={Plus} className="mt-2" onClick={model.openAddAccount}>添加账户</Button>
          </div>
        ) : visibleAccounts.length === 0 ? (
          <p className="px-3 py-6 text-center text-xs text-muted">没有匹配的账户或主域名</p>
        ) : (
          <ul className="flex flex-col gap-1">
            {visibleAccounts.map((account) => {
              const selected = String(account.id) === model.activeAccountId
              return (
                <li key={account.id} className={`rounded-xl transition-colors ${selected ? 'bg-accent-soft/60 ring-1 ring-accent/20' : 'hover:bg-surface-secondary'}`}>
                  <div className="flex items-center gap-1 px-2 py-1.5">
                    <button
                      type="button"
                      className="min-w-0 flex-1 rounded-lg px-1 py-0.5 text-left"
                      onClick={() => void model.selectAccount(String(account.id))}
                      aria-pressed={selected}
                    >
                      <span className={`block truncate text-[13px] font-medium ${selected ? 'text-accent' : 'text-foreground'}`}>{account.name}</span>
                      <span className="mt-0.5 flex items-center gap-1.5 text-[11px] text-muted">
                        <span className="rounded bg-surface-tertiary px-1.5 py-px text-[10px] font-medium text-foreground/80">{model.shortProviderName(account.provider)}</span>
                        {selected && activeAccount ? <span>当前选中</span> : null}
                      </span>
                    </button>
                    <div className="flex shrink-0 items-center">
                      <Button
                        type="text" size="sm" icon={Zap}
                        ariaLabel={`测试连接 ${account.name}`} title="测试连接（回源并刷新主域名缓存）"
                        loading={model.testingId === account.id}
                        onClick={() => void model.testAccount(account)}
                      />
                      <Button
                        type="text" size="sm" icon={Pencil}
                        ariaLabel={`编辑账户 ${account.name}`} title="编辑凭据"
                        onClick={() => model.openEditAccount(account)}
                      />
                      <Button
                        type="danger-ghost" size="sm" icon={Trash2}
                        ariaLabel={`删除账户 ${account.name}`} title="删除账户"
                        onClick={() => void model.delAccount(account)}
                      />
                    </div>
                  </div>

                  {selected ? (
                    <div className="border-t border-separator/70 px-2.5 pb-2 pt-2">
                      <div className="mb-1.5 flex items-center justify-between px-1 text-[11px] text-muted">
                        <span>主域名 {model.zones.length ? `（${model.zones.length}）` : ''}</span>
                        <Button
                          type="text" size="sm" icon={RefreshCw}
                          ariaLabel="刷新主域名列表" title="从服务商强制刷新主域名"
                          disabled={model.zoneLoading}
                          onClick={() => void model.refreshZones()}
                        />
                      </div>
                      {model.zoneLoading && !model.zones.length ? (
                        <div className="space-y-1.5 px-1 py-1" aria-label="正在读取主域名">
                          {[0, 1, 2].map((n) => <div key={n} className="h-7 animate-pulse rounded-lg bg-surface-tertiary/80" />)}
                        </div>
                      ) : visibleZones.length ? (
                        <ul className="ml-1.5 flex flex-col gap-0.5 border-l border-separator pl-2">
                          {visibleZones.map((zone) => {
                            const zoneActive = zone.name === model.activeZone
                            return (
                              <li key={zone.id || zone.name}>
                                <button
                                  type="button"
                                  onClick={() => void model.selectZone(zone.name)}
                                  title={zone.name}
                                  className={`flex w-full items-center gap-2 rounded-lg px-2 py-1.5 text-left text-xs transition-colors ${
                                    zoneActive ? 'bg-accent-soft font-medium text-accent ring-1 ring-accent/25' : 'text-foreground hover:bg-surface-secondary'
                                  }`}
                                >
                                  <Globe className={`size-3.5 shrink-0 ${zoneActive ? 'text-accent' : 'text-muted'}`} />
                                  <span className="truncate font-mono">{zone.name}</span>
                                </button>
                              </li>
                            )
                          })}
                        </ul>
                      ) : query ? (
                        <p className="px-1 py-1.5 text-xs text-muted">无匹配的主域名</p>
                      ) : (
                        <div className="rounded-lg border border-dashed border-separator px-2.5 py-2 text-xs text-muted">
                          <p>暂未读取到主域名</p>
                          <div className="mt-2 flex flex-wrap gap-1.5">
                            <Button size="sm" type="text" icon={RefreshCw} onClick={() => void model.refreshZones()}>重试读取</Button>
                            <Button size="sm" type="text" icon={Zap} loading={model.testingId === activeAccount?.id} onClick={() => activeAccount && void model.testAccount(activeAccount)}>测试连接</Button>
                          </div>
                        </div>
                      )}
                    </div>
                  ) : null}
                </li>
              )
            })}
          </ul>
        )}
      </div>

      <div className="mt-auto flex items-center gap-1.5 border-t border-separator bg-surface-secondary/40 px-3.5 py-2 text-[11px] text-muted">
        <ShieldCheck className="size-3.5 shrink-0 text-accent" />
        <span>凭据经 AES-GCM 加密存储，不回传前端</span>
      </div>
    </aside>
  )
}
