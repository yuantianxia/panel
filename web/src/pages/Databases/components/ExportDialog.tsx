import { useState } from 'react'
import { Switch } from '@heroui/react/switch'
import { Copy, Download, FolderOpen } from 'lucide-react'
import { Button, Dialog, FormField, Input, RadioGroup, SelectField, StatusPill } from '../../../components/kit'
import type { DbEngine, ExportResult } from '../types'
import { DEFAULT_EXPORT_DIR, engineLabel, fmtSize } from '../utils'

export interface ExportDialogProps {
  target: { engine: DbEngine; database: string } | null
  mysqlDbs: string[]
  pgDbs: string[]
  defaultDir: string
  onClose: () => void
  onSubmit: (input: { engine: DbEngine; database: string; dir: string }) => Promise<ExportResult>
  onDownload: (dir: string, file: string) => void
  onOpenFolder: (dir: string) => void
}

export function ExportDialog(props: ExportDialogProps) {
  return (
    <Dialog
      open={!!props.target}
      title="导出数据库"
      width={620}
      showFooter={false}
      onOpenChange={(o) => { if (!o) props.onClose() }}
    >
      {props.target ? <ExportForm key={`${props.target.engine}:${props.target.database}`} {...props} target={props.target} /> : null}
    </Dialog>
  )
}

function ExportForm({ target, mysqlDbs, pgDbs, defaultDir, onClose, onSubmit, onDownload, onOpenFolder }: ExportDialogProps & { target: NonNullable<ExportDialogProps['target']> }) {
  const [engine, setEngine] = useState<DbEngine>(target.engine)
  const databases = engine === 'pg' ? pgDbs : mysqlDbs
  const [db, setDb] = useState(target.database || databases[0] || '')
  const [dir, setDir] = useState(defaultDir || DEFAULT_EXPORT_DIR)
  const [autoDownload, setAutoDownload] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [touched, setTouched] = useState(false)
  const [result, setResult] = useState<ExportResult | null>(null)

  const dbOptions = databases.includes(db) || !db ? databases : [db, ...databases]
  const dbErr = !db ? '请选择要导出的数据库' : !/^[A-Za-z0-9_]+$/.test(db) ? '导出库名仅支持字母、数字、下划线' : ''
  const dirErr = !dir.trim()
    ? '请填写导出目录'
    : !dir.trim().startsWith('/')
      ? '请填写服务器绝对路径（以 / 开头）'
      : dir.trim() === '/' ? '不能导出到磁盘根目录' : ''

  const submit = async () => {
    setTouched(true)
    if (dbErr || dirErr) return
    setSubmitting(true)
    try {
      const res = await onSubmit({ engine, database: db, dir: dir.trim() })
      setResult(res)
      if (autoDownload) onDownload(res.dir, res.file)
    } catch { /* 拦截器已提示 */ } finally { setSubmitting(false) }
  }

  return (
    <div className="flex flex-col gap-4">
      <FormField label="数据库类型" required>
        <RadioGroup label="数据库类型" options={[{ value: 'mysql', label: 'MySQL / MariaDB' }, { value: 'pg', label: 'PostgreSQL' }]} value={engine} onChange={(v) => { const next = v as DbEngine; setEngine(next); setDb((next === 'pg' ? pgDbs : mysqlDbs)[0] || ''); setResult(null) }} />
      </FormField>

      <FormField label="数据库" required error={touched ? dbErr : undefined}>
        <div className="flex items-center gap-2">
          <StatusPill label={engineLabel(engine)} tone={engine === 'pg' ? 'info' : 'ok'} />
          <div className="min-w-0 flex-1">
            <SelectField value={db} options={dbOptions.map((d) => ({ value: d, label: d }))} placeholder="选择要导出的数据库" onChange={(v) => { setDb(String(v)); setTouched(true); setResult(null) }} />
          </div>
        </div>
      </FormField>

      <FormField
        label="导出到服务器目录"
        required
        error={touched ? dirErr : undefined}
        help={`默认 ${DEFAULT_EXPORT_DIR}（不在面板内部数据目录内，可直接跳转到文件管理查看）。导出格式为 .sql.gz。`}
      >
        <div className="flex items-center gap-2">
          <Input value={dir} onChange={(v) => { setDir(v); setTouched(true) }} placeholder={DEFAULT_EXPORT_DIR} />
          {dir !== DEFAULT_EXPORT_DIR ? <Button size="sm" type="text" onClick={() => setDir(DEFAULT_EXPORT_DIR)}>默认目录</Button> : null}
        </div>
      </FormField>

      <Switch isSelected={autoDownload} onChange={setAutoDownload}>
        <Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control><span className="text-xs text-muted">导出完成后同时下载到本地浏览器</span></Switch.Content>
      </Switch>

      {result ? (
        <div className="flex flex-col gap-3 rounded-xl border border-accent/30 bg-accent-soft/30 p-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-sm font-semibold text-foreground">导出成功：{fmtSize(result.size)}</span>
            <span className="font-mono text-xs text-muted">{result.time}</span>
          </div>
          <div className="flex items-center justify-between gap-2 rounded-lg bg-surface px-2.5 py-2">
            <span className="min-w-0 break-all font-mono text-xs text-foreground">{result.dir}/{result.file}</span>
            <button type="button" title="复制完整路径" aria-label="复制导出路径" className="shrink-0 text-muted hover:text-accent" onClick={() => void navigator.clipboard?.writeText(`${result.dir}/${result.file}`)}><Copy className="size-3.5" /></button>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button type="primary" icon={FolderOpen} onClick={() => onOpenFolder(result.dir)}>打开所在文件夹</Button>
            <Button icon={Download} onClick={() => onDownload(result.dir, result.file)}>下载到本地</Button>
          </div>
        </div>
      ) : null}

      <div className="flex items-center justify-end gap-2 border-t border-separator pt-3">
        <Button type="text" onClick={onClose}>{result ? '完成' : '取消'}</Button>
        <Button type="primary" icon={Download} loading={submitting} onClick={() => void submit()}>{result ? '重新导出' : '开始导出'}</Button>
      </div>
    </div>
  )
}
