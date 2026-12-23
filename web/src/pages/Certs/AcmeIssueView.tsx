import {
  Bookmark,
  CheckCircle2,
  Gauge,
  Globe,
  KeyRound,
  Layers,
  Loader2,
  Plus,
  RefreshCw,
  Save,
  Server,
  ShieldCheck,
  Sparkles,
  Star,
  UploadCloud,
  Wifi
} from 'lucide-react'
import { Alert, Button, FormField, Input, Panel, PasswordInput, Segmented, SelectField, StatusPill, TextAreaField } from '../../components/kit'
import {
  caShortName,
  challengeLabel,
  isIPStr,
  isWildcardDomain,
  issuePhase,
  type CertCA,
  type CertsModel,
  type PreflightDomain
} from './useCertsModel'

const CA_META: Record<string, { short: string; tagline: string; tags: string[] }> = {
  letsencrypt: { short: "Let's Encrypt", tagline: '最通用，支持 IP 短效证书与测试环境', tags: ['免费', '支持 IP'] },
  zerossl: { short: 'ZeroSSL', tagline: '90 天 DV 证书，EAB 可选提升配额', tags: ['EAB 可选'] },
  google: { short: 'Google Trust Services', tagline: '经网关转发，需 GCP EAB 与网关令牌', tags: ['需 EAB', '网关转发'] },
  sslcom: { short: 'SSL.com', tagline: '免费 90 天 DV，首次注册发送 EAB', tags: ['EAB 可选'] },
  litessl: { short: 'LiteSSL', tagline: '亚数 TrustAsia 免费 DV，支持多域名', tags: ['需 EAB'] },
  custom: { short: '自定义 ACME 目录', tagline: 'step-ca / Pebble / 私有网关等任意目录', tags: ['私有目录'] }
}

function portStatusBadge(model: CertsModel, port: '80' | '443') {
  const info = model.pf?.ports?.[port]
  if (!info) return <StatusPill label={`${port} 未知`} tone="neutral" />
  if (info.free) return <StatusPill label={`${port} 端口可用`} tone="ok" />
  if (info.yieldable) {
    if (info.file_challenge) {
      return <StatusPill label={`${port} 挑战直通（${info.engine_label || 'Web'}，不停站）`} tone="ok" />
    }
    return <StatusPill label={`${port} 自动让位（${info.engine_label || 'Web'}）`} tone="warn" />
  }
  return <StatusPill label={`${port} 被其他进程占用`} tone="danger" />
}

function preflightDomainItem(d: PreflightDomain) {
  const label = d.is_ip
    ? (d.private ? '内网 IP' : '公网 IP')
    : d.resolves
      ? (d.resolves_to_server ? '解析一致' : '解析不指向本机')
      : '未解析'
  const tone: 'ok' | 'warn' | 'danger' =
    d.private || (!d.resolves && !d.is_ip) || (d.resolves && !d.resolves_to_server && !d.is_ip)
      ? 'danger'
      : d.is_ip || d.resolves_to_server
        ? 'ok'
        : 'warn'

  return (
    <div key={d.domain} className="rounded-xl border border-separator bg-surface-secondary/60 px-2.5 py-2">
      <div className="flex items-center justify-between gap-2">
        <span className="truncate font-mono text-xs font-medium text-foreground" title={d.domain}>{d.domain}</span>
        <StatusPill label={label} tone={tone} />
      </div>
      {d.warning ? <p className="mt-1 text-xs leading-relaxed text-muted">{d.warning}</p> : null}
    </div>
  )
}

function caDisplayCards(cas: CertCA[]) {
  if (cas.length) return cas
  return [
    { id: 'letsencrypt', name: "Let's Encrypt", eab: '', has_staging: true },
    { id: 'zerossl', name: 'ZeroSSL', eab: 'optional', has_staging: false },
    { id: 'google', name: 'Google Trust Services', eab: 'required', has_staging: true },
    { id: 'sslcom', name: 'SSL.com（免费 90 天 DV）', eab: 'optional', has_staging: false },
    { id: 'litessl', name: 'LiteSSL（亚数 TrustAsia 免费 DV）', eab: 'required', has_staging: false },
    { id: 'custom', name: '自定义 ACME 目录', eab: 'optional', has_staging: false }
  ]
}

export function AcmeIssueView({ model }: { model: CertsModel }) {
  const caList = caDisplayCards(model.cas)
  const port80 = model.pf?.ports?.['80']
  const port443 = model.pf?.ports?.['443']

  const challengeCards = [
    {
      value: 'http01',
      title: 'HTTP-01',
      subtitle: '通过 80 端口验证文件',
      hint: port80?.free
        ? '80 空闲可用'
        : port80?.file_challenge
          ? '挑战直通不停站'
          : port80?.yieldable
            ? '签发时自动让位'
            : '需 80 端口可达',
      tone: (port80?.free || port80?.file_challenge ? 'ok' : port80?.yieldable ? 'warn' : 'neutral') as 'ok' | 'warn' | 'neutral',
      disabled: false
    },
    {
      value: 'tlsalpn01',
      title: 'TLS-ALPN-01',
      subtitle: '通过 443 端口握手验证',
      hint: port443?.free ? '443 空闲可用' : port443?.yieldable ? '签发时自动让位' : '需 443 端口可达',
      tone: (port443?.free ? 'ok' : port443?.yieldable ? 'warn' : 'neutral') as 'ok' | 'warn' | 'neutral',
      disabled: false
    },
    {
      value: 'dns01',
      title: 'DNS-01',
      subtitle: '通过 TXT 解析记录验证',
      hint: model.isIPCert ? 'IP 证书不支持' : model.hasWildcard ? '泛域名必选' : '支持泛域名与无 80/443 环境',
      tone: (model.isIPCert ? 'neutral' : model.hasWildcard ? 'info' : 'neutral') as 'ok' | 'warn' | 'neutral' | 'info',
      disabled: model.isIPCert
    }
  ]

  const selectedDnsAccount = model.dnsAccounts.find((a) => String(a.id) === model.issue.dns_account_id)

  return (
    <div className="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1.55fr)_minmax(340px,0.85fr)]">
      {/* Left main configuration column */}
      <div className="flex min-w-0 flex-col gap-4">
        {model.legacyCustomDirs.length ? (
          <Alert tone="info">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span>
                检测到浏览器本地有 {model.legacyCustomDirs.length} 条旧版自定义 ACME 缓存，建议迁移至服务端 AES-GCM 加密配置库（跨设备同步且不暴露明文密钥）。
              </span>
              <div className="flex items-center gap-2">
                <Button size="sm" type="primary" loading={model.migratingLegacy} onClick={() => void model.migrateLegacyCustomDirs()}>一键迁移到服务端</Button>
                <Button size="sm" type="text" onClick={model.dismissLegacyCustomDirs}>忽略</Button>
              </div>
            </div>
          </Alert>
        ) : null}

        {/* Saved ACME Profiles Quick Strip */}
        <Panel
          title="已保存的 ACME 配置"
          description="一键载入服务端加密托管的 CA 目录、邮箱、EAB 与网关令牌，无需每次重复填写"
          icon={Bookmark}
          actions={
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" icon={Save} onClick={model.openSaveCurrentAsProfile}>
                {model.activeProfile && model.profileSecretsApplicable ? '更新当前配置' : '保存当前配置'}
              </Button>
              <Button size="sm" type="text" onClick={() => model.setTab('profiles')}>管理全部 ({model.profiles.length})</Button>
            </div>
          }
        >
          {model.profiles.length ? (
            <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
              {model.profiles.map((prof) => {
                const selected = model.activeProfileId === prof.id
                return (
                  <button
                    key={prof.id}
                    type="button"
                    onClick={() => model.applyProfile(prof)}
                    className={`group flex min-w-0 flex-col items-start gap-1.5 rounded-xl border p-3 text-left transition-all ${
                      selected
                        ? 'border-accent bg-accent-soft/50 ring-1 ring-accent/30'
                        : 'border-border bg-surface-secondary/50 hover:border-accent/50 hover:bg-surface-secondary'
                    }`}
                  >
                    <div className="flex w-full items-center justify-between gap-2">
                      <span className="flex min-w-0 items-center gap-1.5 text-sm font-medium text-foreground">
                        {prof.is_default ? <Star className="size-3.5 shrink-0 fill-amber-400 text-amber-500" /> : null}
                        <span className="truncate">{prof.name}</span>
                      </span>
                      {selected ? <CheckCircle2 className="size-4 shrink-0 text-accent" /> : null}
                    </div>
                    <div className="w-full truncate font-mono text-[11px] text-muted" title={prof.ca === 'custom' ? prof.ca_dir : caShortName(prof.ca, model.cas)}>
                      {prof.ca === 'custom' ? prof.ca_dir : caShortName(prof.ca, model.cas)}
                    </div>
                    <div className="flex flex-wrap items-center gap-1">
                      <span className="rounded bg-surface-tertiary px-1.5 py-0.5 text-[11px] text-muted">{CA_META[prof.ca]?.short || prof.ca}</span>
                      {prof.has_eab_hmac || prof.eab_kid ? <span className="rounded bg-accent-soft px-1.5 py-0.5 text-[11px] text-accent">EAB</span> : null}
                      {prof.has_relay_token ? <span className="rounded bg-accent-soft px-1.5 py-0.5 text-[11px] text-accent">网关令牌</span> : null}
                      {prof.staging ? <span className="rounded bg-surface-tertiary px-1.5 py-0.5 text-[11px] text-muted">测试</span> : null}
                    </div>
                  </button>
                )
              })}
              <button
                type="button"
                onClick={() => model.openNewProfile('custom')}
                className="flex min-h-[86px] flex-col items-center justify-center gap-1 rounded-xl border border-dashed border-border bg-surface-secondary/20 p-3 text-xs text-muted transition-colors hover:border-accent/60 hover:bg-surface-secondary/60 hover:text-foreground"
              >
                <Plus className="size-4" />
                <span>新建 ACME / 自定义目录配置</span>
              </button>
            </div>
          ) : (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-dashed border-border bg-surface-secondary/30 px-4 py-3">
              <div className="min-w-0 text-xs text-muted">
                还没有保存的 ACME 配置。填写自定义 ACME 目录、Google 网关或 ZeroSSL/LiteSSL EAB 凭据后，可点右上角「保存当前配置」加密存档，下次一键选用。
              </div>
              <Button size="sm" icon={Plus} onClick={() => model.openNewProfile('custom')}>新建配置</Button>
            </div>
          )}

          {model.activeProfile ? (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl bg-surface-secondary/70 px-3 py-2 text-xs">
              <div className="flex flex-wrap items-center gap-2 text-muted">
                <span>当前载入：</span>
                <strong className="font-medium text-foreground">{model.activeProfile.name}</strong>
                {model.profileSecretsApplicable ? (
                  <StatusPill label="已关联服务端加密凭据" tone="ok" />
                ) : (
                  <StatusPill label="已修改 CA/目录，不再复用该配置密文" tone="warn" />
                )}
              </div>
              <button type="button" className="text-muted underline decoration-dotted hover:text-foreground" onClick={model.detachProfile}>
                脱离配置手动填写
              </button>
            </div>
          ) : null}
        </Panel>

        {/* Step 1: CA & Account Credentials */}
        <Panel title="1. 选择证书颁发机构（CA）与账户" icon={Server}>
          <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {caList.map((ca) => {
              const meta = CA_META[ca.id] || { short: ca.name, tagline: ca.doc || '', tags: [] }
              const active = model.issue.ca === ca.id
              const disabled = model.isIPCert && ca.id !== 'letsencrypt'
              return (
                <button
                  key={ca.id}
                  type="button"
                  disabled={disabled}
                  onClick={() => model.updateIssue('ca', ca.id)}
                  className={`flex min-w-0 flex-col items-start gap-1.5 rounded-xl border p-3 text-left transition-all ${
                    active
                      ? 'border-accent bg-accent-soft/50 ring-1 ring-accent/30'
                      : disabled
                        ? 'cursor-not-allowed border-border/60 bg-surface-secondary/30 opacity-50'
                        : 'border-border bg-surface hover:border-accent/50 hover:bg-surface-secondary/60'
                  }`}
                >
                  <div className="flex w-full items-center justify-between gap-2">
                    <span className="truncate text-sm font-semibold text-foreground">{meta.short}</span>
                    {active ? <CheckCircle2 className="size-4 shrink-0 text-accent" /> : null}
                  </div>
                  <p className="line-clamp-2 text-xs leading-4 text-muted">{meta.tagline}</p>
                  <div className="mt-auto flex flex-wrap gap-1 pt-1">
                    {meta.tags.map((tag) => (
                      <span key={tag} className="rounded bg-surface-tertiary px-1.5 py-0.5 text-[11px] text-muted">{tag}</span>
                    ))}
                    {ca.has_staging ? <span className="rounded bg-surface-tertiary px-1.5 py-0.5 text-[11px] text-muted">支持测试</span> : null}
                  </div>
                </button>
              )
            })}
          </div>

          {model.curCA?.doc ? (
            <p className="rounded-xl bg-surface-secondary/70 px-3 py-2 text-xs leading-relaxed text-muted">
              {model.curCA.doc}
            </p>
          ) : null}

          {model.issue.ca === 'custom' ? (
            <div className="flex flex-col gap-2.5 rounded-xl border border-border bg-surface-secondary/40 p-3">
              <FormField
                label="自定义 ACME 目录 URL"
                required
                help="支持私有/自建 ACME（step-ca、Pebble、certify 等）或 Google 中继网关；自签 TLS 证书目录自动放行。"
              >
                <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
                  <div className="min-w-0 flex-1">
                    <Input
                      value={model.issue.ca_dir}
                      onChange={(value) => model.updateIssue('ca_dir', value)}
                      className="w-full font-mono text-xs"
                      placeholder="https://acme.example.com/directory"
                    />
                  </div>
                  <div className="flex shrink-0 items-center gap-1.5">
                    <Button size="sm" icon={Wifi} loading={model.probing} onClick={() => void model.probeCurrentDirectory()}>
                      测试连通
                    </Button>
                    <Button size="sm" icon={Save} onClick={model.openSaveCurrentAsProfile}>
                      保存配置
                    </Button>
                  </div>
                </div>
              </FormField>

              {model.probeResult ? (
                <div className={`flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 text-xs ${
                  model.probeResult.ok
                    ? 'border-[var(--ui-ok)]/30 bg-[var(--ui-ok-soft)] text-foreground'
                    : 'border-[var(--ui-danger)]/30 bg-[var(--ui-danger-soft)] text-foreground'
                }`}>
                  <div className="flex flex-wrap items-center gap-2">
                    <StatusPill label={model.probeResult.ok ? `连通正常 · ${model.probeResult.latency_ms}ms` : '连接失败'} tone={model.probeResult.ok ? 'ok' : 'danger'} />
                    {model.probeResult.ok ? (
                      <>
                        {model.probeResult.external_account_required ? <StatusPill label="需要 EAB" tone="warn" /> : <StatusPill label="EAB 可选" tone="neutral" />}
                        {model.probeResult.is_google_relay ? <StatusPill label="已识别 Google 中继网关" tone="info" /> : null}
                      </>
                    ) : (
                      <span className="text-muted">{model.probeResult.error}</span>
                    )}
                  </div>
                  {model.probeResult.website ? (
                    <span className="truncate font-mono text-[11px] text-muted">{model.probeResult.website}</span>
                  ) : null}
                </div>
              ) : null}
            </div>
          ) : null}

          <div className="grid gap-3 sm:grid-cols-2">
            <FormField label="ACME 联系邮箱" required help="用于 CA 账户注册与证书到期通知">
              <Input
                value={model.issue.email}
                onChange={(value) => model.updateIssue('email', value)}
                className="w-full"
                placeholder="admin@example.com"
              />
            </FormField>

            <FormField
              label="签发环境"
              help={model.curCA?.has_staging ? '测试环境配额宽松但证书不受浏览器信任，验证流程通过后切回正式环境' : '当前 CA 仅提供正式环境'}
            >
              <Segmented
                block
                options={[
                  { label: '正式环境', value: 'prod' },
                  { label: '测试环境 (Staging)', value: 'staging', disabled: !model.curCA?.has_staging }
                ]}
                value={model.issue.staging ? 'staging' : 'prod'}
                onChange={(value) => model.updateIssue('staging', value === 'staging')}
              />
            </FormField>
          </div>

          {model.showEABSection ? (
            <div className="flex flex-col gap-3 rounded-xl border border-border bg-surface-secondary/40 p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <KeyRound className="size-4 text-accent" />
                  <span className="text-sm font-medium text-foreground">EAB 外部账户绑定</span>
                  <StatusPill label={model.requiresEAB ? '必填' : '可选'} tone={model.requiresEAB ? 'warn' : 'neutral'} />
                </div>
                {model.profileSecretsApplicable && model.activeProfile?.has_eab_hmac ? (
                  <StatusPill label="服务端已加密托管 HMAC，留空沿用" tone="ok" />
                ) : null}
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                <FormField label="EAB KeyID" required={model.requiresEAB}>
                  <Input
                    value={model.issue.eab_kid}
                    onChange={(value) => model.updateIssue('eab_kid', value)}
                    className="w-full font-mono text-xs"
                    placeholder={model.requiresEAB ? '输入 KeyID' : '可选'}
                  />
                </FormField>
                <FormField label="EAB HMAC Key" required={model.requiresEAB && !(model.profileSecretsApplicable && model.activeProfile?.has_eab_hmac)}>
                  <PasswordInput
                    value={model.issue.eab_hmac}
                    onChange={(value) => model.updateIssue('eab_hmac', value)}
                    className="font-mono text-xs"
                    placeholder={
                      model.profileSecretsApplicable && model.activeProfile?.has_eab_hmac
                        ? '留空将沿用服务端已加密保存的 HMAC Key'
                        : model.requiresEAB
                          ? 'base64url 密钥字符串'
                          : '可选'
                    }
                  />
                </FormField>
              </div>
            </div>
          ) : null}

          {model.needsGoogleRelayToken ? (
            <div className="flex flex-col gap-3 rounded-xl border border-border bg-surface-secondary/40 p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <ShieldCheck className="size-4 text-accent" />
                  <span className="text-sm font-medium text-foreground">Google ACME 网关令牌</span>
                  <StatusPill label="必填" tone="warn" />
                </div>
                {model.profileSecretsApplicable && model.activeProfile?.has_relay_token ? (
                  <StatusPill label="服务端已加密托管令牌，留空沿用" tone="ok" />
                ) : null}
              </div>
              <FormField
                label="Worker RELAY_TOKEN"
                required={!(model.profileSecretsApplicable && model.activeProfile?.has_relay_token)}
                help="用于转发 Google ACME 请求；与上方 EAB 凭据相互独立，签发后加密保存供后续自动续期。"
              >
                <PasswordInput
                  value={model.issue.google_relay_token}
                  onChange={(value) => model.updateIssue('google_relay_token', value)}
                  className="font-mono text-xs"
                  placeholder={
                    model.profileSecretsApplicable && model.activeProfile?.has_relay_token
                      ? '留空将沿用服务端已加密保存的网关令牌'
                      : '输入 Cloudflare Worker 的 RELAY_TOKEN'
                  }
                />
              </FormField>
            </div>
          ) : null}
        </Panel>

        {/* Step 2: Domains / IP */}
        <Panel
          title="2. 证书覆盖域名或公网 IP"
          icon={Globe}
          actions={
            <div className="flex flex-wrap items-center gap-1.5">
              {model.pf?.public_ips?.length ? (
                <Button size="sm" type="text" icon={UploadCloud} onClick={model.fillPublicIP}>填入本机 IPv4</Button>
              ) : null}
              <Button size="sm" type="text" icon={RefreshCw} loading={model.pfLoading} onClick={() => void model.runPreflight()}>
                预检解析
              </Button>
            </div>
          }
        >
          <FormField
            label="域名 / IP 列表"
            required
            help="多个域名可用逗号、空格或换行分隔，首个域名将作为主域名（CN）。支持泛域名如 *.example.com。"
          >
            <TextAreaField
              value={model.issue.domains}
              onChange={(value) => model.updateIssue('domains', value)}
              rows={2}
              className="font-mono text-xs"
              placeholder="example.com, www.example.com 或 *.example.com 或公网 IP（如 1.2.3.4）"
            />
          </FormField>

          {model.parsedDomains.length ? (
            <div className="flex flex-wrap items-center gap-1.5">
              {model.parsedDomains.map((dom, idx) => {
                const ip = isIPStr(dom)
                const wild = isWildcardDomain(dom)
                return (
                  <span
                    key={dom}
                    className="inline-flex items-center gap-1.5 rounded-lg border border-border bg-surface-secondary px-2 py-1 font-mono text-xs text-foreground"
                  >
                    <span>{dom}</span>
                    <span className="rounded bg-surface-tertiary px-1 py-0.5 font-sans text-[10px] text-muted">
                      {ip ? 'IP' : wild ? '泛域名' : idx === 0 ? '主域名' : 'SAN'}
                    </span>
                  </span>
                )
              })}
            </div>
          ) : null}

          {model.isIPCert ? (
            <Alert tone="warn">
              检测到 IP 地址：IP 证书仅 Let&apos;s Encrypt 支持（已自动切换），强制签发约 6 天短效证书并自动续期；仅支持 HTTP-01（80）或 TLS-ALPN-01（443）验证。
            </Alert>
          ) : null}

          {model.hasWildcard && !model.isDnsChallenge && !model.isIPCert ? (
            <Alert tone="warn">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span>检测到泛域名（*.xxx），ACME 协议要求泛域名证书必须使用 DNS-01 解析验证。</span>
                <Button size="sm" onClick={() => model.updateIssue('challenge', 'dns01')}>切换为 DNS-01</Button>
              </div>
            </Alert>
          ) : null}
        </Panel>

        {/* Step 3: Challenge Verification */}
        <Panel title="3. 域名所有权校验方式" icon={Layers}>
          <div className="grid gap-2.5 sm:grid-cols-3">
            {challengeCards.map((card) => {
              const active = model.issue.challenge === card.value
              return (
                <button
                  key={card.value}
                  type="button"
                  disabled={card.disabled}
                  onClick={() => model.updateIssue('challenge', card.value)}
                  className={`flex flex-col items-start gap-1.5 rounded-xl border p-3 text-left transition-all ${
                    active
                      ? 'border-accent bg-accent-soft/50 ring-1 ring-accent/30'
                      : card.disabled
                        ? 'cursor-not-allowed border-border/60 bg-surface-secondary/30 opacity-50'
                        : 'border-border bg-surface hover:border-accent/50 hover:bg-surface-secondary/60'
                  }`}
                >
                  <div className="flex w-full items-center justify-between gap-2">
                    <span className="font-mono text-sm font-semibold text-foreground">{card.title}</span>
                    {active ? <CheckCircle2 className="size-4 shrink-0 text-accent" /> : null}
                  </div>
                  <span className="text-xs text-muted">{card.subtitle}</span>
                  <div className="pt-0.5">
                    <StatusPill label={card.hint} tone={card.tone} />
                  </div>
                </button>
              )
            })}
          </div>

          {model.issue.challenge === 'dns01' && !model.isIPCert ? (
            <div className="flex flex-col gap-3 rounded-xl border border-border bg-surface-secondary/40 p-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <Segmented
                  options={[
                    { label: '域名解析账户（推荐）', value: 'account' },
                    { label: '手动填写凭据', value: 'manual' }
                  ]}
                  value={model.issue.dns_mode}
                  onChange={(value) => model.updateIssue('dns_mode', value)}
                />
                {model.issue.dns_mode === 'account' ? (
                  <Button size="sm" type="text" icon={RefreshCw} onClick={() => void model.loadDnsAccounts()}>刷新账户</Button>
                ) : null}
              </div>

              {model.issue.dns_mode === 'account' ? (
                <>
                  {!model.dnsAccounts.length ? (
                    <Alert tone="warn">
                      尚未添加域名解析账户：可前往「域名解析 → 解析账户」添加并加密托管凭据，或切换为右侧「手动填写凭据」。
                    </Alert>
                  ) : null}
                  <FormField
                    label="选择 DNS 解析账户"
                    required
                    help="引用制托管：签发与到期自动续期均实时读取该账户凭据，密钥轮换无需重新配置证书。"
                  >
                    <SelectField
                      filterable
                      options={model.options.dnsAccounts}
                      value={model.issue.dns_account_id}
                      onChange={(value) => model.updateIssue('dns_account_id', String(value))}
                      placeholder="请选择域名解析账户"
                    />
                  </FormField>
                </>
              ) : (
                <>
                  <FormField label="DNS 服务商" required>
                    <SelectField
                      filterable
                      options={model.options.dns}
                      value={model.issue.dns_provider}
                      onChange={(value) => model.updateIssue('dns_provider', String(value))}
                    />
                  </FormField>
                  {model.curDnsFields.length ? (
                    <div className="grid gap-3 sm:grid-cols-2">
                      {model.curDnsFields.map((field) => (
                        <div key={field.key} className={field.textarea ? 'sm:col-span-2' : ''}>
                          <FormField
                            label={field.required || field.label.includes('可选') ? field.label : `${field.label}（可选）`}
                            required={field.required}
                          >
                            {field.textarea ? (
                              <TextAreaField
                                value={model.issue.dns_fields[field.key] || ''}
                                onChange={(value) => model.updateDNSField(field.key, value)}
                                rows={4}
                                className="font-mono text-xs"
                                placeholder={field.placeholder}
                              />
                            ) : field.secret ? (
                              <PasswordInput
                                value={model.issue.dns_fields[field.key] || ''}
                                onChange={(value) => model.updateDNSField(field.key, value)}
                                placeholder={field.placeholder}
                              />
                            ) : (
                              <Input
                                value={model.issue.dns_fields[field.key] || ''}
                                onChange={(value) => model.updateDNSField(field.key, value)}
                                className="w-full"
                                placeholder={field.placeholder}
                              />
                            )}
                          </FormField>
                        </div>
                      ))}
                    </div>
                  ) : null}
                </>
              )}
            </div>
          ) : null}
        </Panel>
      </div>

      {/* Right sticky sidebar: Preflight + Readiness Summary + Execute */}
      <div className="flex min-w-0 flex-col gap-4 xl:sticky xl:top-4">
        <Panel
          title="本机环境预检"
          icon={Gauge}
          actions={
            <Button size="sm" type="text" loading={model.pfLoading} icon={RefreshCw} onClick={() => void model.runPreflight()}>
              重新检测
            </Button>
          }
        >
          <div className="flex flex-col gap-2.5">
            <div className="flex flex-wrap gap-1.5">
              {portStatusBadge(model, '80')}
              {portStatusBadge(model, '443')}
            </div>

            {model.pf?.public_ips?.length ? (
              <div className="flex flex-wrap items-center gap-1.5 rounded-xl bg-surface-secondary/70 px-2.5 py-2">
                <span className="text-xs text-muted">公网出口：</span>
                {model.pf.public_ips.map((ip) => (
                  <button
                    key={ip}
                    type="button"
                    title="点击填入证书目标"
                    onClick={() => model.updateIssue('domains', ip)}
                    className="rounded-md bg-surface px-1.5 py-0.5 font-mono text-xs text-foreground ring-1 ring-border transition-colors hover:ring-accent"
                  >
                    {ip}
                  </button>
                ))}
              </div>
            ) : null}

            {model.pf?.domains?.length ? (
              <div className="flex flex-col gap-1.5">
                {model.pf.domains.map(preflightDomainItem)}
              </div>
            ) : (
              <p className="text-xs leading-relaxed text-muted">
                填入域名或 IP 后点击「重新检测」，自动核查解析记录是否指向本机、80/443 端口是否可验证（DNS-01 不依赖端口与解析）。
              </p>
            )}
          </div>
        </Panel>

        <Panel title="签发总览与执行" icon={Sparkles}>
          <dl className="flex flex-col gap-2 text-xs">
            <div className="flex items-start justify-between gap-3 border-b border-separator pb-2">
              <dt className="shrink-0 text-muted">配置来源</dt>
              <dd className="min-w-0 truncate text-right font-medium text-foreground">
                {model.activeProfile && model.profileSecretsApplicable ? model.activeProfile.name : '手动填写'}
              </dd>
            </div>
            <div className="flex items-start justify-between gap-3 border-b border-separator pb-2">
              <dt className="shrink-0 text-muted">颁发机构</dt>
              <dd className="min-w-0 text-right">
                <div className="font-medium text-foreground">{CA_META[model.issue.ca]?.short || caShortName(model.issue.ca, model.cas)}</div>
                {model.issue.ca === 'custom' && model.issue.ca_dir.trim() ? (
                  <div className="max-w-[220px] truncate font-mono text-[11px] text-muted" title={model.issue.ca_dir.trim()}>
                    {model.issue.ca_dir.trim()}
                  </div>
                ) : null}
              </dd>
            </div>
            <div className="flex items-start justify-between gap-3 border-b border-separator pb-2">
              <dt className="shrink-0 text-muted">目标覆盖</dt>
              <dd className="min-w-0 text-right font-mono text-foreground">
                {model.parsedDomains.length
                  ? `${model.parsedDomains[0]}${model.parsedDomains.length > 1 ? ` +${model.parsedDomains.length - 1}` : ''}`
                  : <span className="font-sans text-muted">待填写</span>}
              </dd>
            </div>
            <div className="flex items-start justify-between gap-3 border-b border-separator pb-2">
              <dt className="shrink-0 text-muted">校验方式</dt>
              <dd className="min-w-0 text-right font-medium text-foreground">
                <div>{challengeLabel(model.isIPCert && model.issue.challenge === 'dns01' ? 'http01' : model.issue.challenge)}</div>
                {model.isDnsChallenge && model.issue.dns_mode === 'account' && selectedDnsAccount ? (
                  <div className="text-[11px] font-normal text-muted">账户：{selectedDnsAccount.name}</div>
                ) : null}
              </dd>
            </div>
            <div className="flex items-center justify-between gap-3 border-b border-separator pb-2">
              <dt className="shrink-0 text-muted">签发环境</dt>
              <dd>
                <StatusPill label={model.issue.staging ? '测试环境 (Staging)' : '正式环境'} tone={model.issue.staging ? 'warn' : 'ok'} />
              </dd>
            </div>
            {model.showEABSection || model.needsGoogleRelayToken ? (
              <div className="flex items-center justify-between gap-3 pb-1">
                <dt className="shrink-0 text-muted">凭据状态</dt>
                <dd className="flex flex-wrap justify-end gap-1">
                  {model.showEABSection ? (
                    <StatusPill
                      label={model.issue.eab_kid.trim() && model.effectiveHasEABHmac ? 'EAB 就绪' : model.requiresEAB ? '缺少 EAB' : '未填 EAB'}
                      tone={model.issue.eab_kid.trim() && model.effectiveHasEABHmac ? 'ok' : model.requiresEAB ? 'danger' : 'neutral'}
                    />
                  ) : null}
                  {model.needsGoogleRelayToken ? (
                    <StatusPill
                      label={model.effectiveHasRelayToken ? '网关令牌就绪' : '缺少网关令牌'}
                      tone={model.effectiveHasRelayToken ? 'ok' : 'danger'}
                    />
                  ) : null}
                </dd>
              </div>
            ) : null}
          </dl>

          {model.readinessIssues.length ? (
            <div className="rounded-xl border border-border bg-surface-secondary/70 p-3">
              <div className="mb-1.5 text-xs font-medium text-foreground">开始签发前还需完善：</div>
              <ul className="flex flex-col gap-1 text-xs text-muted">
                {model.readinessIssues.map((msg) => (
                  <li key={msg} className="flex items-start gap-1.5">
                    <span className="mt-1.5 size-1.5 shrink-0 rounded-full bg-[var(--ui-warn)]" />
                    <span>{msg}</span>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}

          {model.issuing ? (
            <div className="flex items-start gap-2.5 rounded-xl border border-accent/30 bg-accent-soft/60 p-3 text-xs text-foreground">
              <Loader2 className="mt-0.5 size-4 shrink-0 animate-spin text-accent" />
              <div className="min-w-0 flex-1">
                <div className="font-medium">{issuePhase(model.issueElapsed, model.isDnsChallenge)}</div>
                <div className="mt-0.5 font-mono text-[11px] text-muted">已耗时 {model.issueElapsed}s · 最长 180s，请勿刷新页面</div>
              </div>
            </div>
          ) : null}

          <div className="flex flex-col gap-2 pt-1">
            <Button
              type="primary"
              className="w-full"
              loading={model.issuing}
              disabled={model.issuing}
              onClick={() => void model.doIssue()}
            >
              开始签发证书（最长 3 分钟）
            </Button>
            <Button
              className="w-full"
              icon={Save}
              disabled={model.issuing}
              onClick={model.openSaveCurrentAsProfile}
            >
              {model.activeProfile && model.profileSecretsApplicable ? '更新已保存的 ACME 配置' : '将当前参数保存为 ACME 配置'}
            </Button>
          </div>
        </Panel>
      </div>
    </div>
  )
}
