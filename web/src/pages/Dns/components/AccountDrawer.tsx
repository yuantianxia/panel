import { ShieldCheck, Zap } from 'lucide-react'
import { Alert, Button, Drawer, FormField, Input, Panel, PasswordInput, StatusPill } from '../../../components/kit'
import { formatDuration } from '../dns-utils'
import type { DnsModel } from '../useDnsModel'

export function AccountDrawer({ model }: { model: DnsModel }) {
  const isEdit = !!model.accForm.id
  const provider = model.curProvider

  return (
    <Drawer
      open={model.accDlg}
      title={isEdit ? `编辑解析账户 · ${model.accForm.name}` : '添加解析账户'}
      width={600}
      busy={model.accSaving}
      onOpenChange={model.setAccDlg}
      footer={
        <div className="flex w-full flex-wrap items-center justify-between gap-2">
          <Button
            icon={Zap}
            loading={model.accTesting}
            disabled={!model.accForm.provider || provider?.supported === false}
            onClick={() => void model.testAccountDraft()}
          >
            测试连接
          </Button>
          <div className="flex items-center gap-2">
            <Button type="text" disabled={model.accSaving} onClick={() => model.setAccDlg(false)}>取消</Button>
            <Button
              type="primary"
              loading={model.accSaving}
              disabled={!provider?.supported}
              onClick={() => void model.saveAccount()}
            >
              保存并管理解析
            </Button>
          </div>
        </div>
      }
    >
      {isEdit ? (
        <Alert tone="info" title="留空字段保持原凭据不变">
          已保存的密钥不会回显；留空字段保持不变，只填写需要更换的凭据即可。
        </Alert>
      ) : (
        <Panel title="选择 DNS 服务商" description="选择云厂商后会自动填入默认备注名，可自由修改" dense>
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
            {model.providers.map((item) => {
              const active = item.id === model.accForm.provider
              return (
                <button
                  key={item.id}
                  type="button"
                  disabled={!item.supported}
                  onClick={() => model.selectProviderInDrawer(item.id)}
                  className={`flex min-h-[52px] flex-col items-start justify-center rounded-xl border px-3 py-2 text-left transition-colors ${
                    active
                      ? 'border-accent bg-accent-soft/70 ring-1 ring-accent/30'
                      : item.supported
                        ? 'border-border bg-surface hover:border-accent/50 hover:bg-surface-secondary'
                        : 'cursor-not-allowed border-separator bg-surface-secondary/50 opacity-50'
                  }`}
                >
                  <span className={`text-xs font-medium leading-4 ${active ? 'text-accent' : 'text-foreground'}`}>{item.name}</span>
                  <span className="mt-1 text-[10px] text-muted">{item.supported ? model.shortProviderName(item.id) : '暂不支持'}</span>
                </button>
              )
            })}
            {!model.providers.length ? <p className="col-span-full text-xs text-muted">正在读取服务商列表…</p> : null}
          </div>
        </Panel>
      )}

      {isEdit ? (
        <div className="flex items-center justify-between rounded-xl border border-border bg-surface-secondary/50 px-3.5 py-2.5">
          <span className="text-xs text-muted">服务商（不可更换）</span>
          <StatusPill label={model.providerName(model.accForm.provider)} tone="info" />
        </div>
      ) : null}

      {provider && !provider.supported ? <Alert tone="warn">{provider.doc || '该服务商暂不支持 API 解析接入'}</Alert> : null}

      {provider?.supported ? (
        <Panel title="API 凭据" description={provider.sdk ? `官方 SDK：${provider.sdk}` : undefined} dense>
          <FormField label="备注名" required>
            <Input value={model.accForm.name} onChange={(value) => model.updateAccount('name', value)} placeholder="如：华为云主账号" />
          </FormField>
          {provider.fields.map((field) => (
            <FormField key={field.key} label={`${field.label}${!field.required ? '（可选）' : ''}`}>
              {field.secret ? (
                <PasswordInput
                  value={model.accForm.fields[field.key] || ''}
                  onChange={(value) => model.updateAccountField(field.key, value)}
                  placeholder={field.placeholder || (isEdit ? '留空保持原密钥不变' : `请输入 ${field.label}`)}
                />
              ) : (
                <Input
                  value={model.accForm.fields[field.key] || ''}
                  onChange={(value) => model.updateAccountField(field.key, value)}
                  placeholder={field.placeholder || (isEdit ? '留空保持不变' : `请输入 ${field.label}`)}
                />
              )}
            </FormField>
          ))}
          {provider.types?.length ? (
            <div>
              <p className="mb-1.5 text-xs text-muted">该服务商支持的记录类型</p>
              <div className="flex flex-wrap gap-1.5">
                {provider.types.map((t) => <span key={t} className="rounded-md bg-surface-tertiary px-1.5 py-0.5 font-mono text-[11px] text-foreground/80">{t}</span>)}
              </div>
            </div>
          ) : null}
          <div className="flex items-center gap-1.5 text-xs text-muted">
            <ShieldCheck className="size-3.5 shrink-0 text-accent" />
            <span>凭据仅用于服务端调用对应云厂商解析 API，加密保存。</span>
          </div>
        </Panel>
      ) : null}

      {model.accTestResult?.status === 'success' ? (
        <Alert
          tone="ok"
          title={`连接成功 · 发现 ${model.accTestResult.count ?? model.accTestResult.zones?.length ?? 0} 个主域名（耗时 ${formatDuration(model.accTestResult.elapsedMs || 0)}）`}
        >
          {model.accTestResult.zones?.length ? (
            <div className="mt-2 flex flex-wrap gap-1.5">
              {model.accTestResult.zones.slice(0, 6).map((name) => (
                <span key={name} className="rounded-md bg-surface/80 px-2 py-0.5 font-mono text-xs">{name}</span>
              ))}
              {model.accTestResult.zones.length > 6 ? <span className="text-xs">等 {model.accTestResult.zones.length} 个域名</span> : null}
            </div>
          ) : <span>账号下暂未发现主域名</span>}
        </Alert>
      ) : null}
      {model.accTestResult?.status === 'error' ? (
        <Alert tone="danger" title="连接测试失败">{model.accTestResult.message}</Alert>
      ) : null}
    </Drawer>
  )
}
