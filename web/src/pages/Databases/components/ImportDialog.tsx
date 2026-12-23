import { useRef, useState } from 'react'
import { Switch } from '@heroui/react/switch'
import { FileUp, Upload } from 'lucide-react'
import { Alert, Button, Dialog, FormField, Input, RadioGroup, SelectField, StatusPill } from '../../../components/kit'
import type { BackupFile, DbEngine } from '../types'
import { engineLabel, fmtSize, identError, sqlFileNameError } from '../utils'

export interface ImportInput {
  engine: DbEngine
  database: string
  file?: File | null
  backupFile?: string
  serverPath?: string
  createDb: boolean
  onProgress?: (pct: number, label: string) => void
}

export function ImportDialog(props: {
  target: { engine: DbEngine; database: string; serverPath?: string; backupFile?: string } | null
  databases: string[]
  backups: BackupFile[]
  onClose: () => void
  onSubmit: (input: ImportInput) => Promise<void>
}) {
  return (
    <Dialog
      open={!!props.target}
      title={props.target ? `导入 SQL 到 ${engineLabel(props.target.engine)}` : '导入 SQL'}
      width={640}
      showFooter={false}
      onOpenChange={(o) => { if (!o) props.onClose() }}
    >
      {props.target ? <ImportForm key={`${props.target.engine}:${props.target.database}:${props.target.serverPath || ''}:${props.target.backupFile || ''}`} {...props} target={props.target} /> : null}
    </Dialog>
  )
}

function ImportForm({ target, databases, backups, onClose, onSubmit }: Parameters<typeof ImportDialog>[0] & { target: NonNullable<Parameters<typeof ImportDialog>[0]['target']> }) {
  const engine = target.engine
  const engineBackups = backups.filter((b) => b.engine === engine)
  const [sourceMode, setSourceMode] = useState<'local' | 'server'>(target.serverPath || target.backupFile ? 'server' : 'local')
  const [serverMode, setServerMode] = useState<'backup' | 'path'>(target.serverPath ? 'path' : 'backup')
  const [localFile, setLocalFile] = useState<File | null>(null)
  const [backupFile, setBackupFile] = useState(target.backupFile || '')
  const [serverPath, setServerPath] = useState(target.serverPath || '')
  const [database, setDatabase] = useState(target.database)
  const [createDb, setCreateDb] = useState(true)
  const [confirmed, setConfirmed] = useState(false)
  const [touched, setTouched] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [progress, setProgress] = useState<{ pct: number; label: string } | null>(null)
  const inputRef = useRef<HTMLInputElement | null>(null)

  const dbErr = identError(database.trim(), 'db')
  const localErr = !localFile
    ? '请选择要上传的 .sql 或 .sql.gz 文件'
    : sqlFileNameError(localFile.name)
  const serverErr = serverMode === 'backup'
    ? (backupFile ? '' : '请选择备份中心已有的备份文件')
    : (!serverPath.trim() ? '请输入服务器文件绝对路径' : !serverPath.trim().startsWith('/') ? '需为以 / 开头的绝对路径' : sqlFileNameError(serverPath))

  const activeErr = sourceMode === 'local' ? localErr : serverErr

  const submit = async () => {
    setTouched(true)
    if (dbErr || activeErr || !confirmed || submitting) return
    setSubmitting(true)
    setProgress({ pct: 0, label: '准备导入…' })
    try {
      await onSubmit({
        engine,
        database: database.trim(),
        file: sourceMode === 'local' ? localFile : undefined,
        backupFile: sourceMode === 'server' && serverMode === 'backup' ? backupFile : undefined,
        serverPath: sourceMode === 'server' && serverMode === 'path' ? serverPath.trim() : undefined,
        createDb,
        onProgress: (pct, label) => setProgress({ pct, label })
      })
      onClose()
    } catch { /* 拦截器已提示 */ } finally { setSubmitting(false); setProgress(null) }
  }

  const backupOptions = [
    { value: '', label: '选择备份文件…' },
    ...engineBackups.map((b) => ({ value: b.file, label: `${b.database} · ${b.time} · ${fmtSize(b.size)}` }))
  ]

  return (
    <div className="flex flex-col gap-4">
      <FormField label="SQL 来源" required>
        <RadioGroup
          label="SQL 来源"
          options={[{ value: 'local', label: '从本地上传 SQL 文件' }, { value: 'server', label: '使用服务器上的 SQL / 备份文件' }]}
          value={sourceMode}
          onChange={(v) => setSourceMode(v as 'local' | 'server')}
        />
      </FormField>

      {sourceMode === 'local' ? (
        <div>
          <input
            ref={inputRef}
            type="file"
            accept=".sql,.sql.gz,application/sql,application/gzip"
            className="hidden"
            aria-label="选择 SQL 文件"
            onChange={(e) => { const f = e.target.files?.[0] || null; setLocalFile(f); setTouched(true); e.target.value = '' }}
          />
          <button
            type="button"
            onClick={() => inputRef.current?.click()}
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => { e.preventDefault(); const f = e.dataTransfer.files?.[0] || null; setLocalFile(f); setTouched(true) }}
            className="flex w-full flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-separator bg-surface-secondary/40 px-4 py-6 text-center transition hover:border-accent hover:bg-accent-soft/30"
          >
            <FileUp className="size-6 text-accent" />
            {localFile ? (
              <>
                <span className="max-w-full truncate font-mono text-sm font-medium text-foreground">{localFile.name}</span>
                <span className="text-xs text-muted">{fmtSize(localFile.size)} · 点击可重新选择</span>
              </>
            ) : (
              <>
                <span className="text-sm font-medium text-foreground">点击选择或拖入 .sql / .sql.gz 文件</span>
                <span className="text-xs text-muted">大文件自动分片上传；上传暂存文件导入后自动清理</span>
              </>
            )}
          </button>
          {touched && localErr ? <p className="mt-1.5 text-xs text-danger">{localErr}</p> : null}
        </div>
      ) : (
        <div className="flex flex-col gap-3 rounded-xl border border-separator p-3">
          <RadioGroup
            label="服务器文件来源"
            options={[{ value: 'backup', label: '备份中心的备份文件' }, { value: 'path', label: '输入服务器绝对路径' }]}
            value={serverMode}
            onChange={(v) => setServerMode(v as 'backup' | 'path')}
          />
          {serverMode === 'backup' ? (
            <FormField label="备份文件" required error={touched ? serverErr : undefined} help="注意核对备份引擎，需与当前要导入的引擎一致">
              <SelectField value={backupFile} options={backupOptions} placeholder="选择备份文件…" onChange={(v) => { setBackupFile(String(v)); setTouched(true) }} />
            </FormField>
          ) : (
            <FormField label="服务器文件路径" required error={touched ? serverErr : undefined} help="例如 /var/backups/clupanel/db-mysql-xxx.sql.gz 或 /tmp/data.sql（支持 .sql / .sql.gz）">
              <Input value={serverPath} onChange={setServerPath} placeholder="/var/backups/clupanel/xxx.sql.gz" />
            </FormField>
          )}
        </div>
      )}

      <FormField label="导入到目标数据库" required error={touched ? dbErr : undefined} help="SQL 将直接执行到该数据库中">
        <div className="flex flex-col gap-2">
          <div className="flex items-center gap-2">
            <StatusPill label={engineLabel(engine)} tone={engine === 'pg' ? 'info' : 'ok'} />
            <Input value={database} onChange={(v) => { setDatabase(v); setTouched(true) }} placeholder="目标数据库名（已存在或自动新建）" />
          </div>
          {databases.length > 0 ? (
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="mr-1 text-xs text-muted">已有库快速填入：</span>
              {databases.slice(0, 8).map((d) => <Button key={d} size="sm" type={database === d ? 'primary' : 'default'} onClick={() => { setDatabase(d); setTouched(true) }}>{d}</Button>)}
            </div>
          ) : null}
        </div>
      </FormField>

      <div className="flex flex-col gap-3 rounded-xl border border-separator p-3">
        <Switch isSelected={createDb} onChange={setCreateDb}>
          <Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control>目标库不存在时自动创建</Switch.Content>
        </Switch>
        <Switch isSelected={confirmed} onChange={setConfirmed}>
          <Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control><span className="text-xs font-medium text-foreground">已确认风险，将 SQL 导入到目标库「{database || '—'}」</span></Switch.Content>
        </Switch>
      </div>

      <Alert tone="warn" title="导入前请注意">
        {engine === 'pg'
          ? 'PostgreSQL 在单事务中执行：若表/约束已存在或 SQL 报错，整体自动回滚，不会留下半导入数据。'
          : 'MySQL 按 SQL 文件顺序逐条执行：若中途报错已执行语句不会自动回滚，建议导入前先对目标库做一次备份/导出。'}
      </Alert>

      {progress ? (
        <div className="flex flex-col gap-1.5">
          <div className="flex justify-between text-xs text-muted"><span>{progress.label}</span><span>{progress.pct}%</span></div>
          <div className="h-2 overflow-hidden rounded-full bg-surface-secondary"><div className="h-full rounded-full bg-accent transition-all" style={{ width: `${Math.max(4, progress.pct)}%` }} /></div>
        </div>
      ) : null}

      <div className="flex items-center justify-end gap-2 border-t border-separator pt-3">
        <Button type="text" onClick={onClose}>取消</Button>
        <Button type="primary" icon={Upload} loading={submitting} disabled={!confirmed} onClick={() => void submit()}>开始导入</Button>
      </div>
    </div>
  )
}
