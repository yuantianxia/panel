import { useState } from 'react'
import { CheckCircle2, FileSearch, RotateCcw, Server, Sparkles, Upload } from 'lucide-react'
import { Alert, Button, DataTable, Dialog, FormField, Input, NumberField, Segmented, SelectField, StatusPill, TextAreaField, type DataTableColumn } from '../../../components/kit'
import { CAA_EXAMPLE, IMPORT_PLACEHOLDER, TYPE_META, formatTtl, type ImportItem, type ImportMode, type ImportResult } from '../dns-utils'
import type { DnsModel } from '../useDnsModel'

const TTL_PRESETS = [
  { value: 300, label: '5 分钟' },
  { value: 600, label: '10 分钟' },
  { value: 1800, label: '30 分钟' },
  { value: 3600, label: '1 小时' }
]

function chipButtonClass(active: boolean) {
  return `rounded-md px-2 py-0.5 font-mono text-xs transition-colors ${active ? 'bg-accent text-white' : 'bg-surface-tertiary text-foreground hover:bg-accent-soft hover:text-accent'}`
}

export function RecordFormDialog({ model }: { model: DnsModel }) {
  const meta = TYPE_META[model.recForm.type]
  const typeOptions = model.recDialogTypes.map((type) => ({
    value: type,
    label: TYPE_META[type] && TYPE_META[type].label !== type ? `${type}（${TYPE_META[type].label}）` : type
  }))
  const contextAccount = model.accounts.find((a) => String(a.id) === model.recTarget?.accountId)

  return (
    <Dialog
      open={model.recDlg}
      title={model.recForm.id ? '编辑解析记录' : '添加解析记录'}
      width={600}
      okText="保存"
      cancelText="取消"
      confirmLoading={model.recSaving}
      onOpenChange={model.setRecDlg}
      onOk={() => void model.saveRecord()}
    >
      <div className="flex flex-col gap-3.5">
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted">
          <span>所属账户：{contextAccount?.name || '—'} · 主域名：<b className="font-mono text-foreground">{model.recTarget?.zone}</b></span>
        </div>
        <div className="rounded-xl border border-accent/20 bg-accent-soft/50 px-3.5 py-2.5">
          <p className="text-[11px] text-muted">完整域名实时预览</p>
          <p className="mt-0.5 break-all font-mono text-sm font-semibold text-accent">{model.recFullName}</p>
        </div>

        <div className="grid gap-3 sm:grid-cols-[1fr_190px]">
          <FormField label="主机记录" help={model.recSubPlaceholder}>
            <Input value={model.recForm.sub} onChange={(value) => model.updateRecord('sub', value)} className="font-mono" placeholder="@ / www / api" />
          </FormField>
          <FormField label="记录类型">
            <SelectField options={typeOptions} value={model.recForm.type} onChange={(value) => model.updateRecord('type', String(value))} />
          </FormField>
        </div>
        <div className="flex items-center gap-1.5 -mt-1.5">
          <span className="text-xs text-muted">快捷填入：</span>
          {['@', 'www', '*'].map((preset) => (
            <button key={preset} type="button" className={chipButtonClass(model.recForm.sub === preset)} onClick={() => model.updateRecord('sub', preset)}>{preset}</button>
          ))}
          <span className="ml-1 text-[11px] text-muted">@ 表示主域名本身，* 表示泛解析</span>
        </div>

        {meta?.priority || meta?.weight || meta?.port ? (
          <div className="grid gap-3 sm:grid-cols-3">
            {meta?.priority ? (
              <FormField label={model.recForm.type === 'MX' ? '优先级（MX）' : '优先级'} help="0-65535，越小越优先">
                <NumberField value={model.recForm.priority} min={0} max={65535} onChange={(value) => model.updateRecord('priority', value)} />
              </FormField>
            ) : null}
            {meta?.weight ? (
              <FormField label="权重" help="0-65535，同优先级流量比重">
                <NumberField value={model.recForm.weight} min={0} max={65535} onChange={(value) => model.updateRecord('weight', value)} />
              </FormField>
            ) : null}
            {meta?.port ? (
              <FormField label="端口" help="1-65535，服务端口">
                <NumberField value={model.recForm.port} min={1} max={65535} onChange={(value) => model.updateRecord('port', value)} />
              </FormField>
            ) : null}
          </div>
        ) : null}

        <FormField label="记录值" help={model.recValueHint}>
          <div className="flex flex-col gap-2">
            <Input
              value={model.recForm.value}
              onChange={(value) => model.updateRecord('value', value)}
              className="font-mono"
              placeholder={model.recValueHint}
            />
            {model.recForm.type === 'A' ? (
              <div>
                <Button size="sm" type="text" icon={Server} loading={model.ipFilling} onClick={() => void model.fillServerIp()}>
                  填入服务器公网 IP
                </Button>
              </div>
            ) : null}
            {model.recForm.type === 'CAA' ? (
              <div className="flex flex-wrap gap-1.5">
                <button type="button" className={chipButtonClass(false)} onClick={() => model.updateRecord('value', CAA_EXAMPLE)}>
                  示例：{CAA_EXAMPLE}
                </button>
              </div>
            ) : null}
          </div>
        </FormField>

        <FormField label={`TTL（生存时间，当前 ${formatTtl(model.recForm.ttl)}）`} help="单位为秒，常用 600（10 分钟）">
          <div className="flex flex-wrap items-center gap-3">
            <NumberField className="w-36" value={model.recForm.ttl} min={1} max={604800} onChange={(value) => model.updateRecord('ttl', value)} />
            <div className="flex flex-wrap gap-1.5">
              {TTL_PRESETS.map((preset) => (
                <button
                  key={preset.value}
                  type="button"
                  className={chipButtonClass(model.recForm.ttl === preset.value)}
                  onClick={() => model.updateRecord('ttl', preset.value)}
                >
                  {preset.label}
                </button>
              ))}
            </div>
          </div>
        </FormField>
      </div>
    </Dialog>
  )
}

export function BatchTtlDialog({ model }: { model: DnsModel }) {
  const [localTtl, setLocalTtl] = useState(model.batchTtl)

  return (
    <Dialog
      open={model.batchTtlDlg}
      title={`批量修改 TTL（已选 ${model.selectedBatchCount} 条）`}
      width={460}
      okText={`应用到 ${model.selectedBatchCount} 条记录`}
      confirmLoading={model.batchBusy}
      onOpenChange={model.setBatchTtlDlg}
      onOk={() => void model.applyBatchTtl(localTtl)}
    >
      <div className="flex flex-col gap-3">
        <p className="text-xs text-muted">成功修改的记录会立即在本地更新，失败的记录会保留原值并汇总提示原因。</p>
        <FormField label="新的 TTL（秒）" help={`约合 ${formatTtl(localTtl)}`}>
          <NumberField value={localTtl} min={1} max={604800} onChange={(value) => { setLocalTtl(value); model.setBatchTtl(value) }} />
        </FormField>
        <div className="flex flex-wrap gap-1.5">
          {TTL_PRESETS.map((preset) => (
            <button key={preset.value} type="button" className={chipButtonClass(localTtl === preset.value)} onClick={() => { setLocalTtl(preset.value); model.setBatchTtl(preset.value) }}>
              {preset.label}（{preset.value}）
            </button>
          ))}
        </div>
      </div>
    </Dialog>
  )
}

function importMetrics(result: ImportResult) {
  const items = result.items || []
  const hasActions = items.some((item) => item.action)
  return {
    created: hasActions ? items.filter((i) => i.action === 'create' && i.status === 'success').length : 0,
    updated: hasActions ? items.filter((i) => i.action === 'update' && i.status === 'success').length : result.success,
    skipped: hasActions ? items.filter((i) => i.action === 'skip' || i.status === 'skipped').length : result.skipped,
    failed: result.failed
  }
}

export function ImportRecordsDialog({ model }: { model: DnsModel }) {
  const targetAccount = model.accounts.find((a) => String(a.id) === model.impTarget?.accountId)
  const previewValid = model.impPreview ? (typeof model.impPreview.valid === 'number' ? model.impPreview.valid : model.impPreview.items.filter((i) => i.status === 'valid').length) : 0
  const metrics = model.impResult ? importMetrics(model.impResult) : null
  const visibleItems: ImportItem[] = model.impResult
    ? (model.impOnlyFailed ? model.impResult.items.filter((i) => i.status === 'failed') : model.impResult.items).slice(0, 300)
    : []
  const previewItems: ImportItem[] = model.impPreview ? model.impPreview.items.slice(0, 300) : []
  const nonEmptyLines = model.impText.split('\n').filter((line) => line.trim() && !/^[#;]/.test(line.trim())).length

  const resultColumns: DataTableColumn<ImportItem>[] = [
    { key: 'line', header: '行号', width: 60, cell: (row) => <span className="font-mono text-xs text-muted">{row.line ?? '—'}</span> },
    {
      key: 'domain', header: '记录', width: 210,
      cell: (row) => (
        <div className="max-w-[210px]">
          <div className="truncate font-mono text-xs font-medium" title={row.domain}>{row.domain || '—'}</div>
          {row.value ? <div className="truncate font-mono text-[11px] text-muted" title={row.value}>{row.type} → {row.value}</div> : null}
        </div>
      )
    },
    {
      key: 'status', header: '结果', width: 100,
      cell: (row) => row.status === 'success'
        ? <StatusPill label={row.action === 'update' ? '已更新' : row.action === 'create' ? '已新建' : '成功'} tone="ok" />
        : row.status === 'skipped'
          ? <StatusPill label="已跳过" tone="neutral" />
          : <StatusPill label="失败" tone="danger" />
    },
    {
      key: 'message', header: '说明 / 失败原因',
      cell: (row) => <span className={`text-xs ${row.status === 'failed' ? 'font-medium text-danger' : 'text-muted'}`}>{row.message || (row.action === 'skip' ? '同名记录已一致，无需变更' : '—')}</span>
    }
  ]

  const previewColumns: DataTableColumn<ImportItem>[] = [
    { key: 'line', header: '行', width: 56, cell: (row) => <span className="font-mono text-xs text-muted">{row.line ?? '—'}</span> },
    { key: 'domain', header: '域名', width: 190, cell: (row) => <span className="block max-w-[180px] truncate font-mono text-xs" title={row.domain}>{row.domain || '—'}</span> },
    { key: 'type', header: '类型', width: 80, cell: (row) => <span className="font-mono text-xs">{row.type || '—'}</span> },
    { key: 'value', header: '记录值', width: 170, cell: (row) => <span className="block max-w-[160px] truncate font-mono text-xs" title={row.value}>{row.value || '—'}</span> },
    { key: 'ttl', header: 'TTL', width: 70, align: 'end', cell: (row) => <span className="font-mono text-xs">{row.ttl ?? '—'}</span> },
    {
      key: 'status', header: '预检结果', width: 90,
      cell: (row) => row.status === 'valid' ? <StatusPill label="可导入" tone="ok" /> : <StatusPill label="格式错误" tone="danger" />
    },
    { key: 'message', header: '原因', cell: (row) => <span className={`text-xs ${row.status !== 'valid' ? 'font-medium text-danger' : 'text-muted'}`}>{row.message || '解析通过'}</span> }
  ]

  return (
    <Dialog open={model.impDlg} title="批量导入解析记录" width={820} showFooter={false} onOpenChange={model.setImpDlg}>
      <div className="flex flex-col gap-3.5">
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-surface-secondary/50 px-3.5 py-2.5 text-xs">
          <span className="text-muted">导入目标（弹窗期间不受后台切换影响）：</span>
          <span className="font-mono font-semibold text-foreground">{targetAccount ? `${targetAccount.name} / ` : ''}{model.impTarget?.zone}</span>
        </div>

        <FormField label="导入模式">
          <div className="flex flex-col gap-2">
            <Segmented
              options={[{ label: '智能导入（同名更新，推荐）', value: 'upsert' as const }, { label: '仅新增（不覆盖）', value: 'create' as const }]}
              value={model.impMode}
              onChange={(value) => model.setImpMode(value as ImportMode)}
            />
            <p className="text-xs text-muted">
              {model.impMode === 'upsert'
                ? '同名记录更新为新值，不存在的记录自动新建；适合域名迁移或批量覆盖同步。'
                : '只新建记录，不修改同名已有记录；同名同值或冲突记录会由云厂商报错并计入失败。'}
            </p>
          </div>
        </FormField>

        <FormField label={`记录文本（共 ${model.impText ? model.impText.split('\n').length : 0} 行，有效记录 ${nonEmptyLines} 条）`}>
          <TextAreaField rows={9} className="font-mono text-xs" value={model.impText} onChange={model.setImpText} placeholder={IMPORT_PLACEHOLDER} />
        </FormField>

        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl bg-surface-secondary/50 px-3 py-2.5">
          <span className="text-xs text-muted">
            {model.impStage === 'precheck' ? '正在解析并校验文本格式（不调云 API）…' : model.impStage === 'import' ? '正在向云服务商并发提交，请稍候…' : '提示：可先预检查看格式错误，也可直接点击开始导入自动预检。'}
          </span>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm" icon={FileSearch}
              loading={model.impStage === 'precheck'}
              disabled={!model.impText.trim() || model.impBusy}
              onClick={() => void model.precheckImport()}
            >
              解析预检
            </Button>
            <Button
              size="sm" type="primary" icon={model.impPreview ? Upload : Sparkles}
              loading={model.impStage === 'import'}
              disabled={!model.impText.trim() || model.impBusy}
              onClick={() => void model.runImport()}
            >
              {model.impPreview ? `开始导入（${previewValid} 条有效）` : '开始导入（自动预检）'}
            </Button>
          </div>
        </div>

        {model.impPreview && !model.impResult ? (
          <div className="flex flex-col gap-2">
            <Alert tone={previewValid > 0 ? (model.impPreview.failed > 0 ? 'warn' : 'ok') : 'danger'} title={`预检完成：有效 ${previewValid} 条，格式错误 ${model.impPreview.failed} 条`}>
              {model.impPreview.failed > 0 ? '请先修正下方标红的格式错误行（修改文本后需重新预检），再执行导入。' : '文本格式全部通过校验，点击「开始导入」执行写入。'}
            </Alert>
            {model.impPreview.items.length ? (
              <div className="max-h-64 overflow-auto rounded-xl border border-separator">
                <DataTable columns={previewColumns} rows={previewItems} rowKey={(row, index) => `pv-${row.line ?? index}-${index}`} ariaLabel="预检明细" />
              </div>
            ) : null}
            {model.impPreview.items.length > 300 ? <p className="text-xs text-muted">明细较多，仅展示前 300 条预检结果。</p> : null}
          </div>
        ) : null}

        {model.impResult && metrics ? (
          <div className="flex flex-col gap-2.5">
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
              {[
                { label: '新建', value: metrics.created, tone: 'text-success' },
                { label: '更新', value: metrics.updated, tone: 'text-accent' },
                { label: '跳过', value: metrics.skipped, tone: 'text-muted' },
                { label: '失败', value: metrics.failed, tone: metrics.failed ? 'text-danger' : 'text-muted' }
              ].map((m) => (
                <div key={m.label} className="rounded-xl border border-separator bg-surface-secondary/40 px-3 py-2">
                  <p className="text-[11px] text-muted">{m.label}</p>
                  <p className={`text-xl font-semibold tabular-nums ${m.tone}`}>{m.value}</p>
                </div>
              ))}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Segmented
                  options={[{ label: `全部明细 (${model.impResult.items.length})`, value: 'all' }, { label: `仅看失败 (${metrics.failed})`, value: 'failed' }]}
                  value={model.impOnlyFailed ? 'failed' : 'all'}
                  onChange={(value) => model.setImpOnlyFailed(value === 'failed')}
                />
                {model.impResult.failed === 0 ? <span className="flex items-center gap-1 text-xs text-success"><CheckCircle2 className="size-3.5" />全部成功</span> : null}
              </div>
              {model.impResult.failed > 0 ? (
                <Button size="sm" type="primary" icon={RotateCcw} loading={model.impStage === 'import'} disabled={model.impBusy} onClick={() => void model.retryFailedImport()}>
                  重试失败项（{metrics.failed}）
                </Button>
              ) : null}
            </div>
            {visibleItems.length ? (
              <div className="max-h-64 overflow-auto rounded-xl border border-separator">
                <DataTable columns={resultColumns} rows={visibleItems} rowKey={(row, index) => `rs-${row.line ?? index}-${index}`} emptyTitle="没有失败项" ariaLabel="导入结果明细" />
              </div>
            ) : (
              <p className="rounded-xl border border-dashed border-separator px-3 py-3 text-xs text-muted">该筛选下暂无明细项。</p>
            )}
          </div>
        ) : null}
      </div>
    </Dialog>
  )
}
