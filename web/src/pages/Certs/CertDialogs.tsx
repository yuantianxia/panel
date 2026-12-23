import { CheckCircle2, XCircle } from 'lucide-react'
import { Checkbox } from '@heroui/react/checkbox'
import { Switch } from '@heroui/react/switch'
import { Alert, Button, Dialog, FormField, PasswordInput, SelectField, TextAreaField } from '../../components/kit'
import type { CertsModel } from './useCertsModel'

export function CertDialogs({ model }: { model: CertsModel }) {
  return (
    <>
      <Dialog
        open={model.deployDlg}
        title={`部署 ${model.deployRow?.domain || ''} 到网站`}
        width={640}
        confirmLoading={model.deploying}
        okText="部署并启用 HTTPS"
        onOpenChange={model.setDeployDlg}
        onOk={() => void model.doDeploy()}
      >
        {model.deployRow?.bound_sites?.length ? (
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <div className="min-w-0 flex-1">
              <Alert tone="info">
                该证书已绑定 {model.deployRow.bound_sites.length} 个站点（{model.deployRow.bound_sites.join('、')}），续期后自动生效。站点 HTTPS 异常时可一键同步重部署。
              </Alert>
            </div>
            <Button size="sm" loading={model.redeploying} onClick={() => void model.doRedeploy()}>同步重部署</Button>
          </div>
        ) : null}

        {model.sites.length ? (
          <FormField label="目标网站" help="仅列出证书域名可覆盖的站点（精确或泛域名匹配）；默认全选，可按需取消。部署逐站校验并返回结果。">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs text-muted">已选 {model.deploySites.length}/{model.sites.length}</span>
              <span className="flex items-center gap-2 text-xs text-muted">
                <button type="button" className="underline decoration-dotted" onClick={() => model.setAllDeploySites(true)}>全选</button>
                <button type="button" className="underline decoration-dotted" onClick={() => model.setAllDeploySites(false)}>清空</button>
              </span>
            </div>
            <div className="mt-1.5 flex flex-col gap-1.5">
              {model.sites.map((site) => {
                const id = String(site.id)
                return (
                  <Checkbox key={id} isSelected={model.deploySites.includes(id)} onChange={() => model.toggleDeploySite(id)} aria-label={site.name}>
                    <Checkbox.Content>
                      <Checkbox.Control><Checkbox.Indicator /></Checkbox.Control>
                      <span className="text-sm">{site.name}</span>
                      {site.domains ? <span className="ml-1 font-mono text-xs text-muted">{site.domains}</span> : null}
                    </Checkbox.Content>
                  </Checkbox>
                )
              })}
            </div>
          </FormField>
        ) : (
          <Alert tone="warn">
            没有域名匹配的站点：站点需绑定证书的域名（或其子域名，泛域名证书覆盖单层子域名）。可先到「网站管理」修改站点域名后重试。
          </Alert>
        )}

        <FormField label="强制 HTTPS" help="开启后站点 80 端口访问自动 301 跳转到 HTTPS。">
          <Switch isSelected={model.deployForceHTTPS} onChange={(value) => model.setDeployForceHTTPS(value)} aria-label="强制 HTTPS">
            <Switch.Content>
              <Switch.Control><Switch.Thumb /></Switch.Control>
              {model.deployForceHTTPS ? '开启' : '关闭'}
            </Switch.Content>
          </Switch>
        </FormField>

        {model.deployResults?.length ? (
          <FormField label="部署结果">
            <div className="flex flex-col gap-1">
              {model.deployResults.map((r) => (
                <div key={r.site_id} className="flex items-start gap-1.5 text-xs">
                  {r.ok ? <CheckCircle2 className="mt-0.5 size-3.5 shrink-0 text-accent" /> : <XCircle className="mt-0.5 size-3.5 shrink-0 text-danger" />}
                  <span className="font-medium">{r.site}</span>
                  {r.error ? <span className="text-muted">{r.error}</span> : null}
                </div>
              ))}
            </div>
          </FormField>
        ) : null}
      </Dialog>

      <Dialog
        open={model.upDlg}
        title="上传证书"
        width={720}
        showCancel
        confirmLoading={model.uploading}
        okText="上传"
        onOpenChange={model.setUpDlg}
        onOk={() => void model.doUpload()}
      >
        <Alert tone="neutral">上传后将校验证书与私钥是否配对；fullchain 与私钥需同时提供。</Alert>
        <FormField label="证书 PEM">
          <TextAreaField
            value={model.up.cert}
            onChange={(cert) => model.setUp((current) => ({ ...current, cert }))}
            rows={7}
            className="font-mono text-xs"
            placeholder="-----BEGIN CERTIFICATE-----（fullchain）"
          />
        </FormField>
        <FormField label="私钥 PEM">
          <TextAreaField
            value={model.up.key}
            onChange={(key) => model.setUp((current) => ({ ...current, key }))}
            rows={5}
            className="font-mono text-xs"
            placeholder="-----BEGIN PRIVATE KEY-----"
          />
        </FormField>
      </Dialog>

      <Dialog
        open={model.downDlg}
        title={`下载证书（${model.downRow?.domain || ''}）`}
        width={560}
        showCancel
        confirmLoading={model.downBusy}
        okText="下载"
        onOpenChange={model.setDownDlg}
        onOk={() => void model.doDownload()}
      >
        <Alert tone="neutral">
          后端自动转换格式：Tomcat 用 PFX/JKS，IIS 用 PFX，Apache 打包 crt+key，Nginx/其他打包含 pem+crt+key，CER 用于 Windows 信任库，ZIP 打包整体迁移；根证书可单独下载用于客户端信任。Tomcat/JKS/PFX 密码留空使用默认密码 clupanel。
        </Alert>
        <FormField label="导出格式">
          <SelectField
            value={model.downFormat}
            onChange={(value) => model.setDownFormat(String(value))}
            options={[
              { value: 'zip', label: 'ZIP 打包（证书 + 私钥 + 说明，推荐迁移用）' },
              { value: 'pfx', label: 'Tomcat（PFX 格式）' },
              { value: 'jks', label: 'Tomcat（JKS 格式）' },
              { value: 'apache', label: 'Apache（crt + key）' },
              { value: 'nginx', label: 'Nginx（pem + crt + key，适用大部分场景）' },
              { value: 'iis', label: 'IIS（PFX）' },
              { value: 'other', label: '其他（pem + crt + key）' },
              { value: 'root', label: '根证书下载（crt）' },
              { value: 'pem', label: '证书链 PEM（fullchain.pem）' },
              { value: 'key', label: '私钥 KEY（privkey.pem）' },
              { value: 'crt', label: '单证书 CER（DER，Windows 信任库）' }
            ]}
          />
        </FormField>
        {['pfx', 'iis', 'jks'].includes(model.downFormat) ? (
          <FormField label="导出密码" help="导入 Tomcat/IIS 时需要输入此密码；留空使用默认密码 clupanel。">
            <PasswordInput value={model.downPass} onChange={model.setDownPass} autoComplete="new-password" placeholder="留空则使用默认密码" />
          </FormField>
        ) : null}
      </Dialog>
    </>
  )
}
