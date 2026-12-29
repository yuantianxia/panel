import { Switch } from '@heroui/react/switch'
import { Download, LockKeyhole, Plus, RefreshCw, Shield, ShieldCheck, Trash2 } from 'lucide-react'
import { Button, StatusPill } from '../../../components/kit'
import type { FirewallModel } from '../useFirewallModel'

export function FirewallOverview({ model }: { model: FirewallModel }) {
  const { fw, canWrite } = model

  const protectedPortsText = (() => {
    const parts: string[] = []
    if (fw.ssh_ports && fw.ssh_ports.length > 0) parts.push(`SSH ${fw.ssh_ports.join(',')}`)
    if (fw.panel_port) parts.push(`面板 ${fw.panel_port}`)
    return parts.join(' · ')
  })()

  const dualCount = model.rules.filter((r) => r.protocol === 'tcp+udp').length
  const acceptCount = model.rules.filter((r) => r.action === 'accept').length
  const denyCount = model.rules.length - acceptCount

  return (
    <section className="flex min-w-0 flex-col gap-3 rounded-2xl bg-surface p-4 shadow-[var(--card-shadow)]">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-accent-soft text-accent">
            <Shield className="size-5" />
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-sm font-semibold text-foreground">本机系统防火墙</h2>
              <StatusPill label={model.toolLabel} tone={model.statusTone} />
            </div>
            <p className="mt-0.5 text-xs leading-5 text-muted">
              {fw.tool !== 'none'
                ? `${model.backendNote} · 已托管 ${model.rules.length} 条端口规则（放行 ${acceptCount} / 阻止 ${denyCount}${dualCount ? ` / 双协议 ${dualCount}` : ''}）`
                : fw.native_active
                  ? `本机 ${fw.native_tool} 有原生规则生效（如 Docker 等写入），端口规则托管需安装 ufw / firewalld`
                  : model.directOpen
                    ? '本机无拦截规则，端口层面直接放行；如需放行端口请先安装系统防火墙'
                    : fw.message || '未检测到 ufw 或 firewalld'}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {fw.tool !== 'none' ? (
            <>
              {canWrite ? (
                <Switch
                  isSelected={fw.enabled}
                  isDisabled={model.switching || model.uninstalling}
                  onChange={(value) => void model.switchFw(value)}
                  aria-label="启用系统防火墙"
                >
                  <Switch.Content>
                    <Switch.Control>
                      <Switch.Thumb />
                    </Switch.Control>
                  </Switch.Content>
                </Switch>
              ) : null}
              {canWrite && fw.enabled && !model.uninstalling ? (
                <Button size="sm" type="primary" icon={Plus} onClick={model.openAdd}>快速添加端口</Button>
              ) : null}
              {canWrite ? (
                <Button
                  size="sm"
                  type="danger-ghost"
                  icon={Trash2}
                  loading={model.uninstalling}
                  disabled={model.switching || model.installing}
                  onClick={() => void model.uninstallFw()}
                >
                  {model.uninstalling ? '卸载中…' : '卸载防火墙'}
                </Button>
              ) : null}
            </>
          ) : canWrite ? (
            <Button size="sm" type="primary" icon={Download} loading={model.installing} onClick={() => void model.installFw()}>
              一键安装防火墙
            </Button>
          ) : null}
          <Button size="sm" type="text" icon={RefreshCw} loading={model.loading} ariaLabel="刷新本机状态" title="刷新状态" onClick={() => void model.load(false)} />
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-separator pt-3 text-xs text-muted">
        <div className="flex flex-wrap items-center gap-2">
          {protectedPortsText ? (
            <span className="inline-flex items-center gap-1 rounded-md bg-surface-secondary px-2 py-0.5 font-mono text-[11px] text-foreground">
              <LockKeyhole className="size-3 text-accent" />
              防自锁：{protectedPortsText}
            </span>
          ) : null}
          {fw.tool !== 'none' ? (
            <button
              type="button"
              disabled={model.antiScanning || !canWrite}
              onClick={() => void model.toggleAntiScan()}
              className="inline-flex cursor-pointer items-center gap-1 rounded-md bg-surface-secondary px-2 py-0.5 text-[11px] text-foreground transition hover:text-accent disabled:cursor-default disabled:opacity-70"
            >
              <ShieldCheck className={`size-3 ${fw.anti_scan ? 'text-success' : 'text-muted'}`} />
              {model.antiScanning ? '切换防扫描…' : fw.anti_scan ? '端口防扫描：已开启' : '端口防扫描：已关闭'}
            </button>
          ) : (
            <span>支持自动安装 ufw（Debian/Ubuntu）或 firewalld（RHEL 系）</span>
          )}
        </div>
        <span className="text-[11px]">IPv4 / IPv6 来源与 TCP+UDP 双协议自动成对下发</span>
      </div>
    </section>
  )
}
