import { Alert, Button, Dialog, FormField, Input, Panel, PasswordInput, StatusPill } from '../../../components/kit'
import { CDN_CRED_GROUPS, type CdnCredStatus } from '../useDnsModel'
import type { DnsModel } from '../useDnsModel'

export function CdnCredentialsDialog({ model }: { model: DnsModel }) {
  const groupStatus = (id: string): CdnCredStatus => (model.cdnStatus as Record<string, CdnCredStatus>)[id] || {}

  return (
    <Dialog open={model.cdnDlg} title="CDN 接入凭据" width={680} showFooter={false} onOpenChange={model.setCdnDlg}>
      <div className="flex flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl bg-surface-secondary/60 px-3.5 py-2 text-xs text-muted">
          <span>用于网站一键接入 CDN / ESA 加速；保存时实时向云厂商校验并加密存储。</span>
          {model.cdnStatus.server_ip ? <span>服务器公网 IPv4：<b className="font-mono text-foreground">{model.cdnStatus.server_ip}</b></span> : null}
        </div>
        {CDN_CRED_GROUPS.map((group) => {
          const st = groupStatus(group.id)
          const tone = st.configured ? st.valid ? 'ok' : 'danger' : 'neutral'
          const label = st.configured ? st.valid ? '已配置 · 有效' : '已配置 · 已失效' : '未配置'
          return (
            <Panel key={group.id} title={group.name} description={group.hint} dense actions={<StatusPill label={label} tone={tone} />}>
              {st.configured && !st.valid ? <Alert tone="warn">凭据已失效：{st.error || '校验失败，请重新填写'}</Alert> : null}
              <div className={`grid gap-3 ${group.fields.length > 1 ? 'sm:grid-cols-2' : ''}`}>
                {group.fields.map((field) => (
                  <FormField key={field.key} label={field.label}>
                    {field.secret ? (
                      <PasswordInput
                        value={model.cdnForm[group.id]?.[field.key] || ''}
                        onChange={(value) => model.updateCdnField(group.id, field.key, value)}
                        placeholder={st.configured ? '已保存（不回显），重填将覆盖' : ''}
                      />
                    ) : (
                      <Input
                        value={model.cdnForm[group.id]?.[field.key] || ''}
                        onChange={(value) => model.updateCdnField(group.id, field.key, value)}
                        placeholder={st.configured ? '已保存（不回显），重填将覆盖' : ''}
                      />
                    )}
                  </FormField>
                ))}
              </div>
              <div className="flex justify-end gap-2">
                {st.configured ? <Button size="sm" type="danger-ghost" loading={model.cdnKeySaving === group.id} onClick={() => void model.clearCdnKey(group.id)}>清除</Button> : null}
                <Button size="sm" type="primary" loading={model.cdnKeySaving === group.id} onClick={() => void model.saveCdnKey(group.id)}>保存并验证</Button>
              </div>
            </Panel>
          )
        })}
      </div>
    </Dialog>
  )
}
