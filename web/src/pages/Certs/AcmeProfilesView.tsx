import { Bookmark, Copy, KeyRound, Pencil, Plus, RefreshCw, Send, ShieldCheck, Star, Trash2, Wifi } from 'lucide-react'
import { Checkbox } from '@heroui/react/checkbox'
import { Switch } from '@heroui/react/switch'
import { Alert, Button, Dialog, EmptyState, FormField, Input, Panel, PasswordInput, SelectField, StatusPill } from '../../components/kit'
import { toast } from '../../feedback'
import {
  caShortName,
  challengeLabel,
  fmtDateTime,
  requiresGoogleRelayToken,
  type AcmeProfile,
  type CertsModel
} from './useCertsModel'

const CHALLENGE_OPTIONS = [
  { value: '', label: '不限（由申请页决定）' },
  { value: 'http01', label: 'HTTP-01（80 端口）' },
  { value: 'tlsalpn01', label: 'TLS-ALPN-01（443 端口）' },
  { value: 'dns01', label: 'DNS-01（解析记录）' }
]

export function AcmeProfilesView({ model }: { model: CertsModel }) {
  const copyText = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      toast.success('已复制目录 URL')
    } catch {
      toast.warning('复制失败，请手动选中复制')
    }
  }

  return (
    <div className="flex min-w-0 flex-col gap-4">
      {model.legacyCustomDirs.length ? (
        <Alert tone="info">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>
              检测到 {model.legacyCustomDirs.length} 条旧版浏览器本地缓存（localStorage）的自定义 ACME 目录，可一键迁移至服务端 AES-GCM 加密数据库。
            </span>
            <div className="flex items-center gap-2">
              <Button size="sm" type="primary" loading={model.migratingLegacy} onClick={() => void model.migrateLegacyCustomDirs()}>
                一键迁移 ({model.legacyCustomDirs.length})
              </Button>
              <Button size="sm" type="text" onClick={model.dismissLegacyCustomDirs}>清除旧缓存</Button>
            </div>
          </div>
        </Alert>
      ) : null}

      <Panel
        title="已保存的 ACME 配置"
        description="支持保存自定义 ACME 目录与各公共 CA 账号（EAB / 网关令牌经服务端 AES-GCM 加密存储，不向浏览器回传明文）"
        icon={Bookmark}
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <StatusPill label={`${model.profiles.length} 个配置`} tone="neutral" />
            <Button size="sm" icon={RefreshCw} loading={model.profilesLoading} onClick={() => void model.loadProfiles()}>刷新</Button>
            <Button size="sm" type="primary" icon={Plus} onClick={() => model.openNewProfile('custom')}>新建 ACME 配置</Button>
          </div>
        }
      >
        {!model.profiles.length && !model.profilesLoading ? (
          <EmptyState
            title="还没有保存的 ACME 配置"
            description="把常用的自定义 ACME 目录（step-ca / Google 网关等）或需要 EAB 的 CA 账号保存下来，后续申请证书可一键复用。"
            action={<Button size="sm" type="primary" icon={Plus} onClick={() => model.openNewProfile('custom')}>新建自定义 ACME 配置</Button>}
          />
        ) : (
          <div className="grid gap-3 md:grid-cols-2">
            {model.profiles.map((prof: AcmeProfile) => {
              const probe = model.profileProbeMap[prof.id]
              const isProbing = model.probingProfileId === prof.id
              return (
                <article
                  key={prof.id}
                  className={`flex min-w-0 flex-col gap-3 rounded-2xl border p-4 transition-colors ${
                    prof.is_default ? 'border-accent/50 bg-accent-soft/20' : 'border-border bg-surface-secondary/40'
                  }`}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="truncate text-sm font-semibold text-foreground">{prof.name}</h3>
                        {prof.is_default ? <StatusPill label="默认配置" tone="info" /> : null}
                        <StatusPill label={caShortName(prof.ca, model.cas)} tone="neutral" />
                      </div>
                      {prof.ca === 'custom' && prof.ca_dir ? (
                        <div className="mt-1.5 flex items-center gap-1.5">
                          <code className="max-w-full truncate rounded bg-surface-tertiary px-1.5 py-0.5 font-mono text-[11px] text-muted" title={prof.ca_dir}>
                            {prof.ca_dir}
                          </code>
                          <button
                            type="button"
                            className="shrink-0 text-muted hover:text-foreground"
                            title="复制目录 URL"
                            onClick={() => void copyText(prof.ca_dir)}
                          >
                            <Copy className="size-3.5" />
                          </button>
                        </div>
                      ) : null}
                    </div>
                  </div>

                  <div className="grid gap-x-4 gap-y-1.5 text-xs sm:grid-cols-2">
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-muted">联系邮箱</span>
                      <span className="truncate font-mono text-foreground">{prof.email || '—'}</span>
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-muted">偏好校验</span>
                      <span className="text-foreground">{challengeLabel(prof.default_challenge)}</span>
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-muted">EAB 凭据</span>
                      <span className="flex items-center gap-1">
                        {prof.eab_kid ? <StatusPill label="KeyID" tone="neutral" /> : null}
                        {prof.has_eab_hmac ? <StatusPill label="HMAC 已加密" tone="ok" /> : !prof.eab_kid ? <span className="text-muted">未配置</span> : null}
                      </span>
                    </div>
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-muted">网关 / 环境</span>
                      <span className="flex items-center gap-1">
                        {prof.has_relay_token ? <StatusPill label="网关令牌已加密" tone="ok" /> : null}
                        <StatusPill label={prof.staging ? '测试环境' : '正式环境'} tone={prof.staging ? 'warn' : 'neutral'} />
                      </span>
                    </div>
                  </div>

                  {probe ? (
                    <div className={`flex flex-wrap items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs ${
                      probe.ok ? 'bg-[var(--ui-ok-soft)]' : 'bg-[var(--ui-danger-soft)]'
                    }`}>
                      <StatusPill label={probe.ok ? `连通正常 · ${probe.latency_ms}ms` : '连接失败'} tone={probe.ok ? 'ok' : 'danger'} />
                      {probe.ok && probe.external_account_required ? <StatusPill label="服务端要求 EAB" tone="warn" /> : null}
                      {!probe.ok && probe.error ? <span className="truncate text-muted">{probe.error}</span> : null}
                    </div>
                  ) : null}

                  <div className="mt-auto flex flex-wrap items-center justify-between gap-2 border-t border-separator pt-2.5">
                    <span className="font-mono text-[11px] text-muted">
                      {prof.last_used_at ? `最近使用 ${fmtDateTime(prof.last_used_at)}` : `更新于 ${fmtDateTime(prof.updated_at)}`}
                    </span>
                    <div className="flex flex-wrap items-center gap-1">
                      <Button size="sm" type="primary" icon={Send} onClick={() => model.useProfileToIssue(prof)}>去签发</Button>
                      <Button size="sm" type="text" icon={Wifi} loading={isProbing} onClick={() => void model.probeProfile(prof)}>测通</Button>
                      <Button size="sm" type="text" icon={Star} onClick={() => void model.toggleDefaultProfile(prof)}>
                        {prof.is_default ? '取消默认' : '设默认'}
                      </Button>
                      <Button size="sm" type="text" icon={Pencil} onClick={() => model.openEditProfile(prof)}>编辑</Button>
                      <Button size="sm" type="danger-ghost" icon={Trash2} onClick={() => void model.deleteProfile(prof)}>删除</Button>
                    </div>
                  </div>
                </article>
              )
            })}
          </div>
        )}
      </Panel>
    </div>
  )
}

export function AcmeProfileDialog({ model }: { model: CertsModel }) {
  const draft = model.profileDraft
  const editing = model.profileEditingId !== null
  const draftCA = model.cas.find((c) => c.id === draft.ca)
  const needsRelay = requiresGoogleRelayToken(draft.ca, draft.ca_dir, draft.staging)
  const showEAB = Boolean(draftCA?.eab || draft.ca === 'custom' || needsRelay)

  return (
    <Dialog
      open={model.profileDlg}
      title={editing ? '编辑 ACME 配置' : '保存 ACME 配置'}
      width={680}
      showCancel
      confirmLoading={model.profileSaving}
      okText={editing ? '保存修改' : '加密保存'}
      onOpenChange={model.setProfileDlg}
      onOk={() => void model.submitProfile()}
    >
      <div className="flex flex-col gap-3">
        <Alert tone="neutral">
          敏感凭据（EAB HMAC Key 与 Google 网关令牌）将由面板后端 AES-GCM 加密后持久化到数据库，后续签发时在服务端解密使用，不回传明文。
        </Alert>

        <div className="grid gap-3 sm:grid-cols-2">
          <FormField label="配置名称" required>
            <Input
              value={draft.name}
              onChange={(value) => model.updateProfileDraft('name', value)}
              className="w-full"
              placeholder="例如：Google 中继生产 / 内网 step-ca"
            />
          </FormField>

          <FormField label="证书 CA" required>
            <SelectField
              options={model.options.ca}
              value={draft.ca}
              onChange={(value) => model.updateProfileDraft('ca', String(value))}
            />
          </FormField>
        </div>

        {draft.ca === 'custom' ? (
          <div className="flex flex-col gap-2">
            <FormField label="自定义 ACME 目录 URL" required>
              <div className="flex items-center gap-2">
                <div className="min-w-0 flex-1">
                  <Input
                    value={draft.ca_dir}
                    onChange={(value) => model.updateProfileDraft('ca_dir', value)}
                    className="w-full font-mono text-xs"
                    placeholder="https://acme.example.com/directory"
                  />
                </div>
                <Button size="sm" icon={Wifi} loading={model.profileDialogProbing} onClick={() => void model.probeDialogDirectory()}>
                  测试连通
                </Button>
              </div>
            </FormField>
            {model.profileDialogProbe ? (
              <div className={`flex flex-wrap items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs ${
                model.profileDialogProbe.ok ? 'bg-[var(--ui-ok-soft)]' : 'bg-[var(--ui-danger-soft)]'
              }`}>
                <StatusPill
                  label={model.profileDialogProbe.ok ? `连通正常 · ${model.profileDialogProbe.latency_ms}ms` : '连接失败'}
                  tone={model.profileDialogProbe.ok ? 'ok' : 'danger'}
                />
                {model.profileDialogProbe.ok && model.profileDialogProbe.external_account_required ? (
                  <StatusPill label="需要 EAB" tone="warn" />
                ) : null}
                {!model.profileDialogProbe.ok && model.profileDialogProbe.error ? (
                  <span className="text-muted">{model.profileDialogProbe.error}</span>
                ) : null}
              </div>
            ) : null}
          </div>
        ) : null}

        <FormField label="默认联系邮箱">
          <Input
            value={draft.email}
            onChange={(value) => model.updateProfileDraft('email', value)}
            className="w-full"
            placeholder="admin@example.com"
          />
        </FormField>

        {showEAB ? (
          <div className="flex flex-col gap-2.5 rounded-xl border border-border bg-surface-secondary/40 p-3">
            <div className="flex items-center justify-between gap-2">
              <span className="flex items-center gap-1.5 text-xs font-semibold text-foreground">
                <KeyRound className="size-3.5 text-accent" />
                EAB 外部账户凭据
              </span>
              {editing && draft.has_eab_hmac && !draft.clear_eab_hmac ? (
                <StatusPill label="已加密保存 HMAC" tone="ok" />
              ) : null}
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <FormField label="EAB KeyID">
                <Input
                  value={draft.eab_kid}
                  onChange={(value) => model.updateProfileDraft('eab_kid', value)}
                  className="w-full font-mono text-xs"
                  placeholder="可选或按 CA 要求填写"
                />
              </FormField>
              <FormField label="EAB HMAC Key">
                <PasswordInput
                  value={draft.eab_hmac}
                  onChange={(value) => model.updateProfileDraft('eab_hmac', value)}
                  className="font-mono text-xs"
                  placeholder={editing && draft.has_eab_hmac ? '留空保留已保存密文，输入新值则覆盖' : 'base64url 字符串'}
                />
              </FormField>
            </div>
            {editing && draft.has_eab_hmac ? (
              <Checkbox
                isSelected={draft.clear_eab_hmac}
                onChange={(checked) => model.updateProfileDraft('clear_eab_hmac', checked)}
              >
                <Checkbox.Content>
                  <Checkbox.Control><Checkbox.Indicator /></Checkbox.Control>
                  <span className="text-xs text-muted">保存时清空已托管的 EAB HMAC Key</span>
                </Checkbox.Content>
              </Checkbox>
            ) : null}
          </div>
        ) : null}

        {needsRelay ? (
          <div className="flex flex-col gap-2.5 rounded-xl border border-border bg-surface-secondary/40 p-3">
            <div className="flex items-center justify-between gap-2">
              <span className="flex items-center gap-1.5 text-xs font-semibold text-foreground">
                <ShieldCheck className="size-3.5 text-accent" />
                Google ACME 网关令牌
              </span>
              {editing && draft.has_relay_token && !draft.clear_relay_token ? (
                <StatusPill label="已加密保存令牌" tone="ok" />
              ) : null}
            </div>
            <FormField label="Worker RELAY_TOKEN">
              <PasswordInput
                value={draft.google_relay_token}
                onChange={(value) => model.updateProfileDraft('google_relay_token', value)}
                className="font-mono text-xs"
                placeholder={editing && draft.has_relay_token ? '留空保留已保存密文，输入新值则覆盖' : '输入 RELAY_TOKEN'}
              />
            </FormField>
            {editing && draft.has_relay_token ? (
              <Checkbox
                isSelected={draft.clear_relay_token}
                onChange={(checked) => model.updateProfileDraft('clear_relay_token', checked)}
              >
                <Checkbox.Content>
                  <Checkbox.Control><Checkbox.Indicator /></Checkbox.Control>
                  <span className="text-xs text-muted">保存时清空已托管的网关令牌</span>
                </Checkbox.Content>
              </Checkbox>
            ) : null}
          </div>
        ) : null}

        <div className="grid gap-3 sm:grid-cols-2">
          <FormField label="偏好校验方式">
            <SelectField
              options={CHALLENGE_OPTIONS}
              value={draft.default_challenge}
              onChange={(value) => model.updateProfileDraft('default_challenge', String(value))}
            />
          </FormField>

          {draft.default_challenge === 'dns01' ? (
            <FormField label="偏好 DNS 解析账户">
              <SelectField
                filterable
                options={[{ value: '', label: '不指定' }, ...model.options.dnsAccounts]}
                value={draft.default_dns_account_id}
                onChange={(value) => model.updateProfileDraft('default_dns_account_id', String(value))}
                placeholder="可选"
              />
            </FormField>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-6 rounded-xl bg-surface-secondary/50 px-3 py-2.5">
          <Switch
            isSelected={draft.is_default}
            onChange={(value) => model.updateProfileDraft('is_default', value)}
            aria-label="设为默认配置"
          >
            <Switch.Content>
              <Switch.Control><Switch.Thumb /></Switch.Control>
              <span className="text-sm text-foreground">设为默认配置（打开申请页自动载入）</span>
            </Switch.Content>
          </Switch>

          {draftCA?.has_staging ? (
            <Switch
              isSelected={draft.staging}
              onChange={(value) => model.updateProfileDraft('staging', value)}
              aria-label="默认测试环境"
            >
              <Switch.Content>
                <Switch.Control><Switch.Thumb /></Switch.Control>
                <span className="text-sm text-foreground">默认使用测试环境</span>
              </Switch.Content>
            </Switch>
          ) : null}
        </div>
      </div>
    </Dialog>
  )
}
