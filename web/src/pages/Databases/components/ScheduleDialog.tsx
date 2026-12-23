import { useState } from 'react'
import { Alert, Button, Dialog, FormField, Input, NumberField, RadioGroup, SelectField } from '../../../components/kit'
import type { ScheduleInput } from '../useDatabasesModel'
import type { DbEngine, ScheduleItem } from '../types'
import { defaultScheduleName, schedulePresets } from '../utils'

export function ScheduleDialog({ open, editing, preset, mysqlDbs, pgDbs, onClose, onSubmit }: {
  open: boolean
  editing: ScheduleItem | null
  preset?: { engine: DbEngine; database: string }
  mysqlDbs: string[]
  pgDbs: string[]
  onClose: () => void
  onSubmit: (input: ScheduleInput) => Promise<void>
}) {
  return (
    <Dialog open={open} title={editing ? '编辑定时备份计划' : '新建定时备份计划'} width={580} showFooter={false} onOpenChange={(o) => { if (!o) onClose() }}>
      {open ? <ScheduleForm key={editing ? `edit-${editing.id}` : 'new'} editing={editing} preset={preset} mysqlDbs={mysqlDbs} pgDbs={pgDbs} onClose={onClose} onSubmit={onSubmit} /> : null}
    </Dialog>
  )
}

function ScheduleForm({ editing, preset, mysqlDbs, pgDbs, onClose, onSubmit }: {
  editing: ScheduleItem | null
  preset?: { engine: DbEngine; database: string }
  mysqlDbs: string[]
  pgDbs: string[]
  onClose: () => void
  onSubmit: (input: ScheduleInput) => Promise<void>
}) {
  const initEngine: DbEngine = editing?.engine || preset?.engine || 'mysql'
  const [engine, setEngine] = useState<DbEngine>(initEngine)
  const [database, setDatabase] = useState(() => editing?.database || preset?.database || (initEngine === 'mysql' ? mysqlDbs[0] || '' : pgDbs[0] || ''))
  const [name, setName] = useState(() => editing?.name || defaultScheduleName(initEngine, database))
  const [nameEdited, setNameEdited] = useState(!!editing)
  const [presetValue, setPresetValue] = useState(() => schedulePresets.some((p) => p.value === (editing?.spec || '0 3 * * *')) ? (editing?.spec || '0 3 * * *') : 'custom')
  const [customSpec, setCustomSpec] = useState(() => schedulePresets.some((p) => p.value === editing?.spec) ? '' : (editing?.spec || ''))
  const [keep, setKeep] = useState(() => editing ? (editing.keep || 7) : 7)
  const [submitting, setSubmitting] = useState(false)

  const spec = presetValue === 'custom' ? customSpec.trim() : presetValue
  const specInvalid = !spec || spec.split(/\s+/).length < 5
  const dbOptions = (engine === 'mysql' ? mysqlDbs : pgDbs).map((d) => ({ value: d, label: d }))
  const finalName = nameEdited ? name : defaultScheduleName(engine, database)

  const handleEngine = (next: DbEngine) => {
    setEngine(next)
    const list = next === 'mysql' ? mysqlDbs : pgDbs
    if (!list.includes(database)) setDatabase(list[0] || '')
  }

  const submit = async () => {
    if (!database || specInvalid) return
    setSubmitting(true)
    try {
      await onSubmit({ id: editing?.id || 0, name: finalName.trim(), engine, database, spec, keep })
      onClose()
    } catch { /* 拦截器已提示 */ } finally { setSubmitting(false) }
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="grid gap-3 sm:grid-cols-2">
        <FormField label="数据库引擎" required>
          <RadioGroup label="数据库引擎" options={[{ value: 'mysql', label: 'MySQL' }, { value: 'pg', label: 'PostgreSQL' }]} value={engine} onChange={(v) => handleEngine(v as DbEngine)} />
        </FormField>
        <FormField label="备份数据库" required>
          <SelectField value={database} options={dbOptions} placeholder="选择数据库" onChange={(v) => setDatabase(String(v))} />
        </FormField>
      </div>
      {dbOptions.length === 0 ? <Alert tone="warn">当前引擎下没有可备份的业务数据库，请先创建数据库。</Alert> : null}
      <FormField label="计划名称" required>
        <Input value={finalName} onChange={(v) => { setName(v); setNameEdited(true) }} />
      </FormField>
      <FormField label="执行周期" required error={presetValue === 'custom' && specInvalid ? '请输入有效的 cron 表达式（至少 5 段）' : undefined}>
        <div className="flex flex-col gap-2">
          <RadioGroup label="执行周期" options={[...schedulePresets, { label: '自定义 cron', value: 'custom' }]} value={presetValue} onChange={setPresetValue} />
          {presetValue === 'custom' ? <Input value={customSpec} onChange={setCustomSpec} placeholder="分 时 日 月 周，例如 0 2 * * *" /> : null}
        </div>
      </FormField>
      <FormField label="保留份数" help="0 表示不自动清理；自动清理仅作用于本计划生成的备份文件，不会删除手动备份">
        <NumberField className="w-32" value={keep} min={0} max={365} onChange={setKeep} />
      </FormField>
      <div className="flex items-center justify-end gap-2 border-t border-separator pt-3">
        <Button type="text" onClick={onClose}>取消</Button>
        <Button type="primary" loading={submitting} disabled={!database || specInvalid} onClick={() => void submit()}>{editing ? '保存修改' : '创建并启用'}</Button>
      </div>
    </div>
  )
}
