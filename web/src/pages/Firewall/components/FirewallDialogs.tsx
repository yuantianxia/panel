import { useRef } from 'react'
import { TextArea } from '@heroui/react/textarea'
import { Upload } from 'lucide-react'
import { Alert, Button, Dialog, FormField, Input, Segmented, SelectField, StatusPill } from '../../../components/kit'
import { PORT_PRESETS } from '../firewall-utils'
import {
  actionOptions, cloudProtocolOptions, directionOptions, protocolOptions, sourceModeOptions,
  type FirewallModel
} from '../useFirewallModel'

const presetChipClass =
  'cursor-pointer rounded-lg border border-border bg-surface-secondary px-2 py-1 font-mono text-[11px] text-foreground transition hover:border-accent hover:text-accent'

export function FirewallDialogs({ model }: { model: FirewallModel }) {
  const fileInputRef = useRef<HTMLInputElement | null>(null)

  const handleFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    if (!file) return
    const reader = new FileReader()
    reader.onload = () => {
      if (typeof reader.result === 'string') model.setImportText(reader.result)
    }
    reader.readAsText(file)
    event.target.value = ''
  }

  return (
    <>
      <Dialog
        open={model.addOpen}
        onOpenChange={model.setAddOpen}
        title="添加端口规则"
        width={660}
        okText={model.form.protocol === 'tcp+udp' ? '同时放行 TCP 与 UDP' : '保存并生效'}
        confirmLoading={model.addingLocal}
        onOk={() => void model.submitAdd()}
      >
        <div className="flex flex-col gap-4">
          <div>
            <p className="mb-1.5 text-xs font-medium text-muted">常用端口快选</p>
            <div className="flex flex-wrap gap-1.5">
              {PORT_PRESETS.map((preset) => (
                <button
                  key={preset.label}
                  type="button"
                  className={presetChipClass}
                  onClick={() => {
                    model.updateForm('protocol', preset.protocol)
                    model.updateForm('ports', preset.ports)
                    if (!model.form.remark) model.updateForm('remark', preset.remark)
                  }}
                >
                  {preset.label}
                </button>
              ))}
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="协议" required help={model.form.protocol === 'tcp+udp' ? '同时下发 TCP 与 UDP' : undefined}>
              <Segmented block options={protocolOptions} value={model.form.protocol} onChange={(value) => model.updateForm('protocol', value)} />
            </FormField>
            <FormField label="策略" required>
              <Segmented block options={actionOptions} value={model.form.action} onChange={(value) => model.updateForm('action', value)} />
            </FormField>
          </div>

          {model.form.protocol === 'tcp+udp' ? (
            <Alert tone="info" title="TCP 与 UDP 双协议规则">
              底层将自动成对下发 TCP、UDP 两组防火墙规则；列表合并为一条「TCP+UDP」记录，删除或同步时统一处理。适用于 DNS 53、QUIC 443 等双协议服务。
            </Alert>
          ) : null}

          <FormField label="端口" required error={model.errors.ports} help="支持逗号分隔与端口范围，例如 80,443,8000-8080">
            <Input
              value={model.form.ports}
              onChange={(value) => model.updateForm('ports', value)}
              placeholder="如 53 或 80,443,9000-9010"
              error={!!model.errors.ports}
            />
          </FormField>

          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="来源范围">
              <SelectField
                ariaLabel="来源类型"
                options={sourceModeOptions}
                value={model.form.sourceMode}
                onChange={(value) => model.updateForm('sourceMode', Array.isArray(value) ? '' : value)}
              />
            </FormField>
            <FormField label="流量方向">
              <SelectField
                ariaLabel="流量方向"
                options={directionOptions.map((o) => ({
                  ...o,
                  label: o.value === 'out' && model.fw.tool === 'firewalld' ? '出站（firewalld 不支持）' : o.label,
                  disabled: model.fw.tool === 'firewalld' && o.value === 'out'
                }))}
                value={model.form.direction}
                onChange={(value) => model.updateForm('direction', Array.isArray(value) ? '' : value)}
              />
            </FormField>
          </div>

          {model.form.sourceMode === 'custom' ? (
            <FormField label="来源 IPv4 / IPv6 / CIDR" required error={model.errors.source} help="支持 IPv4 或 IPv6 单地址、网段；留空类型为「所有 IP」时同时匹配 IPv4 与 IPv6（视系统配置）">
              <Input
                value={model.form.source}
                onChange={(value) => model.updateForm('source', value)}
                placeholder="如 10.0.0.1、192.168.1.0/24、2001:db8::1、2408:8000::/32"
                error={!!model.errors.source}
              />
            </FormField>
          ) : null}

          <FormField label="备注">
            <Input value={model.form.remark} onChange={(value) => model.updateForm('remark', value)} placeholder="用途说明，可留空" maxLength={120} />
          </FormField>

          <p className="text-xs leading-5 text-muted">
            防自锁端口（SSH {model.fw.ssh_ports?.join(',') || '22'}、面板 {model.fw.panel_port || '-'}）会在启用或同步时自动保留。系统防火墙默认不接管 Docker 映射端口；firewalld 重载会清理未持久化的临时 iptables 规则。
          </p>
        </div>
      </Dialog>

      <Dialog
        open={model.sgDlgOpen}
        onOpenChange={model.setSgDlgOpen}
        title="添加云侧入站规则"
        width={640}
        okText={model.sgForm.protocol === 'tcp+udp' ? '同时创建 TCP 与 UDP' : '保存并生效'}
        confirmLoading={model.sgSaving}
        onOk={() => void model.submitSGAdd()}
      >
        <div className="flex flex-col gap-4">
          <Alert tone="neutral">
            通过云厂商 API 直接添加放行规则。选择 TCP+UDP 时将依次创建 TCP、UDP 两条云侧规则。
          </Alert>

          <div>
            <p className="mb-1.5 text-xs font-medium text-muted">常用端口快选</p>
            <div className="flex flex-wrap gap-1.5">
              {PORT_PRESETS.filter((p) => !p.ports.includes(',') || model.cloudSG?.provider === 'tencent').map((preset) => (
                <button
                  key={preset.label}
                  type="button"
                  className={presetChipClass}
                  onClick={() => model.setSgForm((f) => ({
                    ...f,
                    protocol: preset.protocol,
                    port: preset.ports,
                    remark: f.remark || preset.remark
                  }))}
                >
                  {preset.label}
                </button>
              ))}
            </div>
          </div>

          {(model.cloudSG?.groups?.length || 0) > 1 ? (
            <FormField label="目标安全组" required>
              <SelectField
                ariaLabel="目标安全组"
                options={(model.cloudSG?.groups || []).map((g) => ({ value: g.id, label: g.name || g.id }))}
                value={model.sgForm.group_id}
                onChange={(value) => model.setSgForm((f) => ({ ...f, group_id: String(value) }))}
              />
            </FormField>
          ) : null}

          <FormField label="协议" required>
            <Segmented
              block
              options={cloudProtocolOptions.map((o) => ({
                ...o,
                disabled: model.cloudSG?.provider === 'aliyun' && o.value === 'all'
              }))}
              value={model.sgForm.protocol}
              onChange={(value) => model.setSgForm((f) => ({ ...f, protocol: value }))}
            />
          </FormField>

          {model.sgForm.protocol !== 'all' && model.sgForm.protocol !== 'icmp' ? (
            <FormField label="端口" required help={model.cloudSG?.provider === 'tencent' ? '支持单端口、范围与逗号多端口，如 80,443 或 8000-8080' : '支持单个端口或单个范围，如 80 或 8000-8080'}>
              <Input
                value={model.sgForm.port}
                onChange={(value) => model.setSgForm((f) => ({ ...f, port: value }))}
                placeholder="如 443 或 8000-8080"
              />
            </FormField>
          ) : null}

          {model.cloudSG?.provider === 'aliyun' ? (
            <Alert tone="neutral" title="阿里云轻量来源限制">阿里云轻量防火墙 API 来源固定为所有 IPv4（0.0.0.0/0）。</Alert>
          ) : model.sgForm.protocol !== 'icmp' ? (
            <FormField label="来源地址族 / 网段" help={model.sgSourceMode === 'custom' ? 'IPv6 地址或网段将自动按 IPv6 类型下发（腾讯云 Ipv6CidrBlock / 华为云 IPv6 ethertype）' : undefined}>
              <div className="flex flex-col gap-2.5">
                <Segmented
                  block
                  options={[
                    { label: '所有 IPv4', value: 'all_v4' },
                    { label: '所有 IPv6', value: 'all_v6' },
                    { label: '指定 IP / 网段', value: 'custom' }
                  ]}
                  value={model.sgSourceMode}
                  onChange={(v) => model.changeSGSourceMode(v)}
                />
                {model.sgSourceMode === 'custom' ? (
                  <Input
                    value={model.sgForm.source}
                    onChange={(value) => model.setSgForm((f) => ({ ...f, source: value }))}
                    placeholder="如 10.0.0.0/8 或 2001:db8::/32"
                  />
                ) : null}
              </div>
            </FormField>
          ) : null}

          <FormField label="备注">
            <Input
              value={model.sgForm.remark}
              onChange={(value) => model.setSgForm((f) => ({ ...f, remark: value }))}
              placeholder="规则说明，可留空"
              maxLength={120}
            />
          </FormField>
        </div>
      </Dialog>

      <Dialog
        open={model.importOpen}
        onOpenChange={model.setImportOpen}
        title="导入本机规则（JSON）"
        width={680}
        okText={model.importPreview.valid.length ? `导入 ${model.importPreview.valid.length} 条` : '导入'}
        confirmLoading={model.importing}
        onOk={() => void model.doImport()}
      >
        <div className="flex flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-xs text-muted">
              协议支持 tcp、udp、tcp+udp（或 both）；来源支持 IPv4 与 IPv6。
            </p>
            <div>
              <input ref={fileInputRef} type="file" accept=".json,application/json" className="hidden" onChange={handleFileChange} />
              <Button size="sm" icon={Upload} onClick={() => fileInputRef.current?.click()}>选择 JSON 文件</Button>
            </div>
          </div>

          <TextArea
            value={model.importText}
            onChange={(event) => model.setImportText(event.target.value)}
            rows={9}
            className="font-mono text-xs"
            placeholder='[{"protocol":"tcp+udp","ports":"53","source":"","action":"accept","direction":"in","remark":"DNS"}]'
          />

          {model.importText.trim() ? (
            <div className="flex flex-col gap-1.5 rounded-xl border border-separator bg-surface-secondary/50 p-3 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium text-foreground">校验预览：</span>
                <StatusPill label={`有效 ${model.importPreview.valid.length} 条`} tone={model.importPreview.valid.length > 0 ? 'ok' : 'neutral'} />
                {model.importPreview.errors.length > 0 ? (
                  <StatusPill label={`异常 ${model.importPreview.errors.length} 条`} tone="danger" />
                ) : null}
              </div>
              {model.importPreview.errors.length > 0 ? (
                <ul className="list-disc pl-4 text-danger">
                  {model.importPreview.errors.slice(0, 5).map((err, i) => <li key={i}>{err}</li>)}
                  {model.importPreview.errors.length > 5 ? <li>另有 {model.importPreview.errors.length - 5} 条错误未展开</li> : null}
                </ul>
              ) : null}
            </div>
          ) : null}
        </div>
      </Dialog>
    </>
  )
}
