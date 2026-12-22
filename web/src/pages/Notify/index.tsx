import type { ReactNode } from 'react'
import { Switch } from '@heroui/react/switch'
import { TextArea } from '@heroui/react/textarea'
import { Cloud, Mail, Save, Send, Webhook, type LucideIcon } from 'lucide-react'
import { Button, FormField, Input, PageHeader, PasswordInput, SelectField, StatusPill } from '../../components/kit'
import { hookTypes, useNotifyModel } from './useNotifyModel'

interface ServiceCardProps {
  icon: LucideIcon
  eyebrow: string
  title: string
  description: string
  enabled: boolean
  onEnabledChange: (enabled: boolean) => void
  footer: ReactNode
  children: ReactNode
  className?: string
}

function ServiceCard({ icon: Icon, eyebrow, title, description, enabled, onEnabledChange, footer, children, className = '' }: ServiceCardProps) {
  return (
    <section className={['flex min-w-0 flex-col overflow-hidden rounded-2xl border border-separator bg-surface shadow-[var(--card-shadow)]', className].filter(Boolean).join(' ')}>
      <header className="flex flex-wrap items-start justify-between gap-3 border-b border-separator px-4 py-4 sm:px-5">
        <div className="flex min-w-0 items-start gap-3">
          <span className="grid size-10 shrink-0 place-items-center rounded-xl border border-accent/10 bg-accent-soft text-accent">
            <Icon className="size-5" aria-hidden="true" />
          </span>
          <div className="min-w-0">
            <div className="mb-1 flex flex-wrap items-center gap-2">
              <span className="text-[11px] font-semibold tracking-wide text-muted">{eyebrow}</span>
              <StatusPill label={enabled ? '已启用' : '未启用'} tone={enabled ? 'ok' : 'neutral'} />
            </div>
            <h2 className="text-sm font-semibold tracking-tight text-foreground">{title}</h2>
            <p className="mt-0.5 text-xs leading-5 text-muted">{description}</p>
          </div>
        </div>
        <Switch isSelected={enabled} onChange={onEnabledChange} aria-label={(enabled ? '停用' : '启用') + title}>
          <Switch.Content>
            <Switch.Control><Switch.Thumb /></Switch.Control>
            <span className="text-xs font-medium">启用</span>
          </Switch.Content>
        </Switch>
      </header>
      <div className="flex min-w-0 flex-1 flex-col gap-4 p-4 sm:p-5">{children}</div>
      <footer className="flex flex-wrap items-center justify-between gap-3 border-t border-separator bg-surface-secondary/30 px-4 py-3 sm:px-5">
        <span className="text-[11px] text-muted">测试前会先保存当前配置</span>
        <div className="flex flex-wrap justify-end gap-2">{footer}</div>
      </footer>
    </section>
  )
}

function SectionHeading({ title, description, detail }: { title: string; description: string; detail: string }) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-2 border-b border-separator/70 pb-2">
      <div className="flex min-w-0 items-center gap-2.5">
        <span className="size-1.5 shrink-0 rounded-full bg-accent" />
        <div className="min-w-0">
          <h2 className="text-sm font-semibold text-foreground">{title}</h2>
          <p className="text-xs leading-5 text-muted">{description}</p>
        </div>
      </div>
      <span className="rounded-full border border-separator bg-surface px-2.5 py-1 text-[11px] text-muted">{detail}</span>
    </div>
  )
}

function SecureSwitch({ label, description, selected, onChange }: { label: string; description: string; selected: boolean; onChange: (value: boolean) => void }) {
  return (
    <div className="flex min-h-[58px] items-center justify-between gap-3 rounded-xl border border-separator bg-surface-secondary/35 px-3 py-2">
      <div className="min-w-0">
        <p className="text-xs font-medium text-foreground">{label}</p>
        <p className="mt-0.5 text-[11px] leading-4 text-muted">{description}</p>
      </div>
      <Switch isSelected={selected} onChange={onChange} aria-label={label}>
        <Switch.Content>
          <Switch.Control><Switch.Thumb /></Switch.Control>
        </Switch.Content>
      </Switch>
    </div>
  )
}

export default function NotifyPage() {
  const model = useNotifyModel()
  const enabledCount = Number(model.email.enabled) + Number(model.hook.enabled) + Number(model.s3.enabled)

  return (
    <main className="flex min-w-0 flex-col gap-5 pb-3">
      <PageHeader
        title="通知与备份存储"
        description="配置告警消息的送达方式，以及计划任务备份的远端存储位置。"
        actions={<StatusPill label={enabledCount + ' / 3 项服务已启用'} tone={enabledCount ? 'ok' : 'neutral'} />}
      />

      <section className="flex flex-col gap-3" aria-label="告警通道">
        <SectionHeading title="告警通道" description="用于计划任务失败、证书到期等运行通知" detail="SMTP · IM Webhook" />
        <div className="grid min-w-0 gap-4 xl:grid-cols-2">
          <ServiceCard
            icon={Mail}
            eyebrow="邮件服务"
            title="邮件通知（SMTP）"
            description="连接 SMTP 服务器，将面板告警发送到指定收件人。"
            enabled={model.email.enabled}
            onEnabledChange={(value) => model.updateEmail('enabled', value)}
            footer={<><Button size="sm" icon={Send} loading={model.busy === 'email-test'} onClick={model.testEmail}>发送测试邮件</Button><Button size="sm" type="primary" icon={Save} loading={model.busy === 'email'} onClick={model.saveEmail}>保存设置</Button></>}
          >
            <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_112px] xl:grid-cols-[minmax(0,1fr)_112px_170px]">
              <FormField label="SMTP 服务器">
                <Input value={model.email.host} onChange={(value) => model.updateEmail('host', value)} placeholder="smtp.example.com" />
              </FormField>
              <FormField label="端口">
                <Input type="number" value={String(model.email.port)} onChange={(value) => model.updateEmail('port', Number(value))} />
              </FormField>
              <SecureSwitch label="SSL / TLS" description="465 端口通常使用 SSL" selected={model.email.ssl} onChange={(value) => model.updateEmail('ssl', value)} />
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <FormField label="账号">
                <Input value={model.email.user} onChange={(value) => model.updateEmail('user', value)} autoComplete="username" />
              </FormField>
              <FormField label="密码 / 授权码">
                <PasswordInput value={model.email.pass} onChange={(value) => model.updateEmail('pass', value)} placeholder="填写邮箱密码或授权码" autoComplete="new-password" />
              </FormField>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <FormField label="发件人" help="留空时使用账号作为发件地址">
                <Input value={model.email.from} onChange={(value) => model.updateEmail('from', value)} placeholder="留空则使用账号" />
              </FormField>
              <FormField label="收件人" help="多个地址用英文逗号分隔">
                <Input value={model.email.toStr} onChange={(value) => model.updateEmail('toStr', value)} placeholder="ops@example.com, admin@example.com" />
              </FormField>
            </div>
          </ServiceCard>

          <ServiceCard
            icon={Webhook}
            eyebrow="即时消息"
            title="IM Webhook 通知"
            description="发送到钉钉、企业微信、飞书或其他兼容机器人。"
            enabled={model.hook.enabled}
            onEnabledChange={(value) => model.updateHook('enabled', value)}
            footer={<><Button size="sm" icon={Send} loading={model.busy === 'webhook-test'} onClick={model.testHook}>发送测试消息</Button><Button size="sm" type="primary" icon={Save} loading={model.busy === 'webhook'} onClick={model.saveHook}>保存设置</Button></>}
          >
            <div className="grid gap-3 sm:grid-cols-2">
              <FormField label="平台类型">
                <SelectField options={hookTypes} value={model.hook.type} onChange={(value) => model.updateHook('type', Array.isArray(value) ? '' : value)} />
              </FormField>
              {model.hook.type === 'telegram' ? (
                <FormField label="Chat ID" help="可填写个人或群组 ID">
                  <Input value={model.hook.chat_id} onChange={(value) => model.updateHook('chat_id', value)} placeholder="目标 chat_id" />
                </FormField>
              ) : null}
            </div>
            <FormField label="Webhook URL" help="粘贴对应平台提供的机器人地址">
              <TextArea
                value={model.hook.url}
                onChange={(event) => model.updateHook('url', event.target.value)}
                placeholder="https://..."
                aria-label="Webhook URL"
                rows={5}
                className="min-h-28 resize-y font-mono text-xs"
              />
            </FormField>
            <div className="flex items-start gap-2 rounded-xl border border-separator/70 bg-surface-secondary/30 px-3 py-2.5 text-xs leading-5 text-muted">
              <Webhook className="mt-0.5 size-3.5 shrink-0 text-accent" aria-hidden="true" />
              <span>选择平台后填写对应的 Webhook URL；Telegram 还需要提供 Chat ID。</span>
            </div>
          </ServiceCard>
        </div>
      </section>

      <section className="flex flex-col gap-3" aria-label="备份存储">
        <SectionHeading title="备份存储" description="将计划任务生成的备份同步到远端对象存储" detail="S3 兼容协议" />
        <ServiceCard
          icon={Cloud}
          eyebrow="远端归档"
          title="S3 兼容对象存储"
          description="配置对象存储桶，用于计划任务备份的远端副本。"
          enabled={model.s3.enabled}
          onEnabledChange={(value) => model.updateS3('enabled', value)}
          footer={<><Button size="sm" icon={Send} loading={model.busy === 's3-test'} onClick={model.testS3}>测试连通性</Button><Button size="sm" type="primary" icon={Save} loading={model.busy === 's3'} onClick={model.saveS3}>保存设置</Button></>}
        >
          <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-[minmax(0,1.25fr)_minmax(0,0.75fr)]">
            <FormField label="Endpoint">
              <Input value={model.s3.endpoint} onChange={(value) => model.updateS3('endpoint', value)} placeholder="cos.ap-guangzhou.myqcloud.com" />
            </FormField>
            <FormField label="桶名">
              <Input value={model.s3.bucket} onChange={(value) => model.updateS3('bucket', value)} placeholder="备份存储桶名称" />
            </FormField>
          </div>
          <div className="grid gap-3 md:grid-cols-2">
            <FormField label="AccessKey">
              <Input value={model.s3.access_key} onChange={(value) => model.updateS3('access_key', value)} autoComplete="username" />
            </FormField>
            <FormField label="SecretKey">
              <PasswordInput value={model.s3.secret_key} onChange={(value) => model.updateS3('secret_key', value)} autoComplete="new-password" />
            </FormField>
          </div>
          <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(220px,0.65fr)]">
            <FormField label="对象前缀" help="备份文件在桶内的目录前缀">
              <Input value={model.s3.prefix} onChange={(value) => model.updateS3('prefix', value)} placeholder="backups/" />
            </FormField>
            <SecureSwitch label="HTTPS 连接" description="加密对象存储通信" selected={model.s3.use_ssl} onChange={(value) => model.updateS3('use_ssl', value)} />
          </div>
        </ServiceCard>
      </section>
    </main>
  )
}
