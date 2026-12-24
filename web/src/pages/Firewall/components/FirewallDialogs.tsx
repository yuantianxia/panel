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
      {/* 添加本机端口规则 */}
      <Dialog
        open={model.addOpen}
        onOpenChange={model.setAddOpen}
        title="添加端口规则"
        width={640}
        okText="确定"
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
            <FormField label="协议">
              <Segmented options={protocolOptions} value={model.form.protocol} onChange={(value) => model.updateForm('protocol', value)} />
            </FormField>
            <FormField label="策略">
              <Segmented options={actionOptions} value={model.form.action} onChange={(value) => model.updateForm('action', value)} />
            </FormField>
          </div>

          <FormField label="端口" required error={model.errors.ports} help="支持逗号分隔与范围，例如 80,443,8000-8080">
            <Input
              value={model.form.ports}
              onChange={(value) => model.updateForm('ports', value)}
              placeholder="如 80 或 80,443,9000-9010"
              error={!!model.errors.ports}
            />
          </FormField>

          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="来源" error={model.errors.source}>
              <SelectField
                ariaLabel="来源类型"
                options={sourceModeOptions}
                value={model.form.sourceMode}
                onChange={(value) => model.updateForm('sourceMode', Array.isArray(value) ? '' : value)}
              />
            </FormField>
            <FormField label="方向">
              <SelectField
                ariaLabel="流量方向"
                options={directionOptions}
                value={model.form.direction}
                onChange={(value) => model.updateForm('direction', Array.isArray(value) ? '' : value)}
              />
            </FormField>
          </div>

          {model.form.sourceMode === 'custom' ? (
            <FormField label="指定 IP / 网段" required error={model.errors.source}>
              <Input
                value={model.form.source}
                onChange={(value) => model.updateForm('source', value)}
                placeholder="如 10.0.0.1 或 192.168.1.0/24"
                error={!!model.errors.source}
              />
            </FormField>
          ) : null}

          <FormField label="备注">
            <Input value={model.form.remark} onChange={(value) => model.updateForm('remark', value)} placeholder="用途说明，可留空" />
          </FormField>

          <p className="text-xs leading-5 text-muted">
            默认配置下系统防火墙不接管 Docker 暴露端口；firewalld 重载时未持久化的临时 iptables 规则会被清空。
          </p>
        </div>
      </Dialog>

      {/* 添加云侧入站规则 */}
      <Dialog
        open={model.sgDlgOpen}
        onOpenChange={model.setSgDlgOpen}
        title="添加云侧入站规则"
        width={580}
        okText="保存并生效"
        confirmLoading={model.sgSaving}
        onOk={() => void model.submitSGAdd()}
      >
        <div className="flex flex-col gap-3.5">
          <Alert tone="neutral">
            直接在云侧安全组添加入站放行（accept）规则并立即生效，无需登录云厂商控制台。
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

          {model.cloudSG && model.cloudSG.groups.length > 1 ? (
            <FormField label="目标安全组" required>
              <SelectField
                ariaLabel="目标安全组"
                options={model.cloudSG.groups.map((g) => ({ value: g.id, label: g.name || g.id }))}
                value={model.sgForm.group_id}
                onChange={(value) => model.setSgForm((f) => ({ ...f, group_id: String(value) }))}
              />
            </FormField>
          ) : null}

          <FormField label="协议" required>
            <Segmented
              options={cloudProtocolOptions}
              value={model.sgForm.protocol}
              onChange={(value) => model.setSgForm((f) => ({ ...f, protocol: value }))}
            />
          </FormField>

          {model.sgForm.protocol !== 'all' && model.sgForm.protocol !== 'icmp' ? (
            <FormField label="端口" required help="单个端口如 80，或范围如 8000-8080；腾讯云轻量支持逗号多端口">
              <Input
                value={model.sgForm.port}
                onChange={(value) => model.setSgForm((f) => ({ ...f, port: value }))}
                placeholder="如 443 或 8000-8080"
              />
            </FormField>
          ) : null}

          {model.cloudSG?.provider !== 'aliyun' && model.sgForm.protocol !== 'icmp' ? (
            <FormField label="来源" help="留空表示所有 IP（0.0.0.0/0）">
              <Input
                value={model.sgForm.source}
                onChange={(value) => model.setSgForm((f) => ({ ...f, source: value }))}
                placeholder="如 10.0.0.1 或 192.168.1.0/24"
              />
            </FormField>
          ) : null}

          <FormField label="备注">
            <Input
              value={model.sgForm.remark}
              onChange={(value) => model.setSgForm((f) => ({ ...f, remark: value }))}
              placeholder="规则说明，可留空"
            />
          </FormField>
        </div>
      </Dialog>

      {/* 导入规则 JSON */}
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
              支持直接导入「导出规则」生成的 JSON 文件，或手动粘贴数组。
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
            placeholder='[{"protocol":"tcp","ports":"80,443","source":"","action":"accept","direction":"in","remark":"web"}]'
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
