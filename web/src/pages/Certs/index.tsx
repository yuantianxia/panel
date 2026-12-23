import { AlertTriangle, BadgeCheck, Bookmark, Mail, Plus, RefreshCw, ShieldCheck, Stamp, Upload } from 'lucide-react'
import { Button, DataTable, Panel, Segmented, StatCard, StatusPill, Tooltip, type DataTableColumn } from '../../components/kit'
import { AcmeIssueView } from './AcmeIssueView'
import { AcmeProfileDialog, AcmeProfilesView } from './AcmeProfilesView'
import { CertDialogs } from './CertDialogs'
import { renewBadge, sourceLabel, useCertsModel, type CertRow, type CertTab } from './useCertsModel'

export default function CertsPage() {
  const model = useCertsModel()

  const tabs: Array<{ label: string; value: CertTab }> = [
    { label: `证书列表 (${model.certs.length})`, value: 'list' },
    { label: '申请免费证书 (ACME)', value: 'issue' },
    { label: `ACME 配置管理 (${model.profiles.length})`, value: 'profiles' }
  ]

  const columns: DataTableColumn<CertRow>[] = [
    { key: 'domain', header: '主域名', width: 170, cell: (row) => <b className="font-mono">{row.domain}</b> },
    {
      key: 'domains',
      header: '包含域名',
      width: 250,
      cell: (row) => <div className="truncate font-mono" title={(row.domains || []).join(', ')}>{(row.domains || []).join(', ')}</div>
    },
    { key: 'expiry', header: '到期时间', width: 130, cell: (row) => <span className="font-mono">{row.not_after?.slice(0, 10)}</span> },
    {
      key: 'days',
      header: '剩余',
      width: 100,
      cell: (row) => <StatusPill label={`${row.days_left} 天`} tone={row.days_left < 15 ? 'danger' : row.days_left < 30 ? 'warn' : 'ok'} />
    },
    {
      key: 'source',
      header: '来源',
      width: 90,
      cell: (row) => <StatusPill label={sourceLabel(row.source)} tone={row.source === 'upload' ? 'neutral' : 'info'} />
    },
    {
      key: 'renew',
      header: '自动续期',
      width: 110,
      cell: (row) => {
        const badge = renewBadge(row)
        if (!badge) return <span className="text-xs text-muted">—</span>
        const pill = <StatusPill label={badge.label} tone={badge.tone} />
        return badge.tip ? <Tooltip title={badge.tip}>{pill}</Tooltip> : pill
      }
    },
    {
      key: 'actions',
      header: '操作',
      width: 250,
      align: 'end',
      cell: (row) => (
        <div className="flex items-center justify-end gap-1">
          <Button type="text" size="sm" onClick={() => void model.openDeploy(row)}>部署</Button>
          <Button type="text" size="sm" onClick={() => model.openDownloadDlg(row)}>下载</Button>
          {row.source === 'acme' ? (
            <Button
              type="text"
              size="sm"
              loading={model.renewDomain === row.domain}
              disabled={!!model.renewDomain && model.renewDomain !== row.domain}
              onClick={() => void model.doRenew(row)}
            >
              续期
            </Button>
          ) : null}
          <Button type="danger-ghost" size="sm" onClick={() => void model.del(row)}>删除</Button>
        </div>
      )
    }
  ]

  return (
    <main className="flex min-w-0 flex-col gap-4 pb-6">
      <section className="relative overflow-hidden rounded-[24px] border border-border bg-surface shadow-[var(--card-shadow)]">
        <div className="pointer-events-none absolute -right-14 -top-24 size-64 rounded-full bg-accent/10 blur-3xl" />
        <div className="relative flex flex-wrap items-center justify-between gap-4 px-5 py-4 xl:px-6">
          <div className="flex min-w-0 items-start gap-3">
            <span className="mt-1 grid size-11 shrink-0 place-items-center rounded-2xl bg-accent-soft text-accent">
              <BadgeCheck className="size-5" />
            </span>
            <div className="min-w-0">
              <div className="mb-1.5 flex items-center gap-2 text-[10px] font-semibold uppercase tracking-[0.18em] text-accent">
                <span className="size-1.5 rounded-full bg-accent" />
                TLS / ACME 工作区
              </div>
              <h1 className="text-2xl font-semibold tracking-tight text-foreground">SSL 证书</h1>
              <p className="mt-1 text-sm text-muted">统一托管多 CA 免费 ACME 签发、自定义 ACME 目录配置与到期自动续期</p>
            </div>
          </div>
          <div className="relative flex flex-wrap items-center gap-2">
            <StatusPill label="到期自动续期" tone="ok" />
            <Button size="sm" icon={Upload} onClick={() => model.setUpDlg(true)}>上传证书</Button>
            {model.tab !== 'issue' ? (
              <Button size="sm" type="primary" icon={Plus} onClick={model.openIssue}>申请免费证书</Button>
            ) : (
              <Button size="sm" icon={Bookmark} onClick={() => model.setTab('profiles')}>管理 ACME 配置</Button>
            )}
          </div>
        </div>
        <div className="relative flex flex-wrap items-center justify-between gap-3 border-t border-separator bg-surface-secondary/40 px-5 py-2.5 xl:px-6">
          <Segmented options={tabs} value={model.tab} onChange={(value) => model.setTab(value)} />
          <span className="text-xs text-muted">
            {model.tab === 'issue'
              ? '支持 Let’s Encrypt / ZeroSSL / Google / SSL.com / LiteSSL 与自定义 ACME 目录'
              : model.tab === 'profiles'
                ? 'EAB HMAC 与网关令牌由面板后端 AES-GCM 加密存储'
                : '续期成功后自动同步已绑定站点与 CDN'}
          </span>
        </div>
      </section>

      {model.tab === 'list' ? (
        <>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard title="托管证书" value={model.loading ? '…' : model.certs.length} hint="包含 ACME 自动签发与手动上传" icon={Stamp} />
            <StatCard
              title="即将到期"
              value={model.loading ? '…' : model.expiringCount}
              hint="剩余不足 30 天的证书"
              icon={AlertTriangle}
              tone={model.expiringCount ? 'warning' : 'success'}
            />
            <StatCard
              title="自动续期健康"
              value={model.loading ? '…' : model.healthyAutoRenewCount}
              hint="正式环境且无异常的 ACME 证书"
              icon={ShieldCheck}
              tone={model.healthyAutoRenewCount ? 'success' : 'default'}
            />
            <StatCard
              title="已保存 ACME 配置"
              value={model.profilesLoading ? '…' : model.profiles.length}
              hint="自定义目录与多 CA 加密凭据"
              icon={Bookmark}
            />
          </div>

          <Panel
            title="证书列表"
            description="ACME 证书到期自动续期并同步站点与 CDN，异常自动重试与告警"
            icon={Stamp}
            flush
            actions={
              <div className="flex flex-wrap items-center gap-2">
                <StatusPill label={`${model.certs.length} 张证书`} tone="neutral" />
                <StatusPill label={`${model.expiringCount} 张即将到期`} tone={model.expiringCount ? 'warn' : 'ok'} />
                <Button size="sm" icon={RefreshCw} onClick={() => void model.load()}>刷新</Button>
              </div>
            }
          >
            <DataTable
              columns={columns}
              rows={model.certs}
              rowKey={(row) => row.domain}
              loading={model.loading}
              emptyTitle="还没有托管证书"
              emptyDescription="上传已有证书，或切换到「申请免费证书 (ACME)」签发。"
              ariaLabel="证书列表"
            />
          </Panel>

          <Panel title="付费证书" icon={Mail}>
            <p className="text-sm text-muted">
              购买商业 SSL 证书（DV / OV / EV）请联系邮箱：
              <a href="mailto:ssl@hanyuxin.cn" className="font-mono text-accent hover:underline">ssl@hanyuxin.cn</a>
            </p>
          </Panel>
        </>
      ) : null}

      {model.tab === 'issue' ? <AcmeIssueView model={model} /> : null}
      {model.tab === 'profiles' ? <AcmeProfilesView model={model} /> : null}

      <CertDialogs model={model} />
      <AcmeProfileDialog model={model} />
    </main>
  )
}
