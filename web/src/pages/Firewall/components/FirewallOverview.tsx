import { Switch } from '@heroui/react/switch'
import { Cloud, Download, LockKeyhole, RefreshCw, Shield, ShieldCheck } from 'lucide-react'
import { Button, StatusPill } from '../../../components/kit'
import { formatSyncAge } from '../firewall-utils'
import type { FirewallModel } from '../useFirewallModel'

export function FirewallOverview({ model }: { model: FirewallModel }) {
  const { fw, cloudSG } = model
  const showCloudCard = Boolean(cloudSG?.supported || fw.cloud)

  const sgRules = (cloudSG?.groups || []).flatMap((g) => g.rules || [])
  const sgAcceptCount = sgRules.filter((r) => r.action !== 'drop').length
  const sgDropCount = sgRules.filter((r) => r.action === 'drop').length

  const protectedPortsText = (() => {
    const parts: string[] = []
    if (fw.ssh_ports && fw.ssh_ports.length > 0) parts.push(`SSH ${fw.ssh_ports.join(',')}`)
    if (fw.panel_port) parts.push(`面板 ${fw.panel_port}`)
    return parts.join(' · ')
  })()

  return (
    <div className={`grid gap-4 ${showCloudCard ? 'lg:grid-cols-2' : 'grid-cols-1'}`}>
      {/* 本机系统防火墙卡片 */}
      <section className="flex min-w-0 flex-col justify-between gap-3 rounded-2xl bg-surface p-4 shadow-[var(--card-shadow)]">
        <div className="flex items-start justify-between gap-3">
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <span className="grid size-9 shrink-0 place-items-center rounded-xl bg-accent-soft text-accent">
              <Shield className="size-4" />
            </span>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-sm font-semibold text-foreground">本机系统防火墙</h2>
                <StatusPill label={model.toolLabel} tone={model.statusTone} />
              </div>
              <p className="mt-0.5 text-xs text-muted">
                {fw.tool !== 'none'
                  ? `${model.backendNote} · 已托管 ${model.rules.length} 条规则`
                  : fw.native_active
                    ? `本机 ${fw.native_tool} 有原生规则生效（如 Docker 等写入），面板暂不接管`
                    : model.directOpen
                      ? '本机无拦截规则，端口层面直接放行'
                      : fw.message || '未检测到 ufw 或 firewalld'}
              </p>
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-2">
            {fw.tool !== 'none' ? (
              <Switch
                isSelected={fw.enabled}
                isDisabled={model.switching}
                onChange={(value) => void model.switchFw(value)}
                aria-label="启用系统防火墙"
              >
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                </Switch.Content>
              </Switch>
            ) : (
              <Button size="sm" type="primary" icon={Download} loading={model.installing} onClick={() => void model.installFw()}>
                一键安装
              </Button>
            )}
            <Button size="sm" type="text" icon={RefreshCw} loading={model.loading} ariaLabel="刷新本机状态" title="刷新状态" onClick={() => void model.load(false)} />
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-separator pt-2.5 text-xs text-muted">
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
                disabled={model.antiScanning}
                onClick={() => void model.toggleAntiScan()}
                className="inline-flex cursor-pointer items-center gap-1 rounded-md bg-surface-secondary px-2 py-0.5 text-[11px] text-foreground transition hover:text-accent disabled:opacity-50"
              >
                <ShieldCheck className={`size-3 ${fw.anti_scan ? 'text-success' : 'text-muted'}`} />
                {model.antiScanning ? '切换防扫描…' : fw.anti_scan ? '防扫描：已开启' : '防扫描：已关闭'}
              </button>
            ) : (
              <span>自动适配发行版：Debian/Ubuntu 装 ufw，RHEL 装 firewalld</span>
            )}
          </div>
          {fw.tool === 'none' && fw.cloud ? (
            <span className="text-[11px] text-muted">与云安全组互不冲突</span>
          ) : null}
        </div>
      </section>

      {/* 云侧安全组状态卡片 */}
      {showCloudCard ? (
        <section className="flex min-w-0 flex-col justify-between gap-3 rounded-2xl bg-surface p-4 shadow-[var(--card-shadow)]">
          <div className="flex items-start justify-between gap-3">
            <div className="flex min-w-0 flex-1 items-center gap-3">
              <span className="grid size-9 shrink-0 place-items-center rounded-xl bg-accent-soft text-accent">
                <Cloud className="size-4" />
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <h2 className="text-sm font-semibold text-foreground">云侧安全组</h2>
                  {cloudSG?.configured && !cloudSG.error ? (
                    <StatusPill label="API 已托管" tone="ok" />
                  ) : cloudSG?.configured && cloudSG.error ? (
                    <StatusPill label="查询异常" tone="warn" />
                  ) : (
                    <StatusPill label={fw.cloud ? `已识别 ${fw.cloud}` : '未配置凭据'} tone="info" />
                  )}
                </div>
                <p
                  className="mt-0.5 truncate text-xs text-muted"
                  title={cloudSG?.configured ? `${cloudSG.provider_label || fw.cloud || '云平台'} · ${cloudSG.region || '-'} · 实例 ${cloudSG.instance_id || '-'}` : undefined}
                >
                  {cloudSG?.configured
                    ? `${cloudSG.provider_label || fw.cloud || '云平台'} · ${cloudSG.region || '-'} · 实例 ${cloudSG.instance_id || '-'}`
                    : `外网入站流量优先受 ${fw.cloud || '云平台'} 安全组管控，配置凭据后可在此直接管理`}
                </p>
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-1.5">
              <Button
                size="sm"
                type="text"
                icon={RefreshCw}
                loading={model.sgLoading}
                ariaLabel="强制刷新云侧安全组"
                title="跳过缓存强制从云端同步"
                onClick={() => void model.loadCloudSG(true)}
              >
                同步
              </Button>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-separator pt-2.5 text-xs text-muted">
            {cloudSG?.configured && !cloudSG.error ? (
              <>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="rounded-md bg-surface-secondary px-2 py-0.5 font-mono text-[11px] text-foreground">
                    共 {sgRules.length} 条入站
                  </span>
                  <span className="text-success">放行 {sgAcceptCount}</span>
                  {sgDropCount > 0 ? <span className="text-danger">阻止 {sgDropCount}</span> : null}
                  {cloudSG.groups.length > 1 ? <span>{cloudSG.groups.length} 个安全组</span> : null}
                </div>
                <span className="text-[11px]">{formatSyncAge(cloudSG.checked_at) || '实时 API'}</span>
              </>
            ) : (
              <span>凭据复用「仪表盘 → 流量包详情 → 配置」，加密存储仅管理员可改</span>
            )}
          </div>
        </section>
      ) : null}
    </div>
  )
}
