import { useMemo, useState } from 'react'
import { Switch } from '@heroui/react/switch'
import { CalendarClock, Download, ExternalLink, HardDriveDownload, Plus, RefreshCw, RotateCcw } from 'lucide-react'
import { Button, DataTable, Input, Segmented, SelectField, StatusPill, type DataTableColumn } from '../../../components/kit'
import type { BackupFile, DbEngine, ScheduleItem } from '../types'
import { engineLabel, fmtSize, fmtTime, specLabel } from '../utils'

export function BackupCenter(props: {
  backups: BackupFile[]
  backupsLoading: boolean
  backingUpDb: string | null
  mysqlDbs: string[]
  pgDbs: string[]
  schedules: ScheduleItem[]
  schedulesLoading: boolean
  onBackup: (engine: DbEngine, database: string) => void
  onDownload: (row: BackupFile) => void
  onRestore: (row: BackupFile) => void
  onDelete: (row: BackupFile) => void
  onReloadBackups: () => void
  onNewSchedule: (preset?: { engine: DbEngine; database: string }) => void
  onEditSchedule: (row: ScheduleItem) => void
  onToggleSchedule: (row: ScheduleItem) => void
  onRunSchedule: (row: ScheduleItem) => void
  onDeleteSchedule: (row: ScheduleItem) => void
  onReloadSchedules: () => void
  onGoCron: () => void
}) {
  const [sub, setSub] = useState<'files' | 'schedules'>('files')
  const [pickKey, setPickKey] = useState('')
  const [engineFilter, setEngineFilter] = useState<'all' | DbEngine>('all')
  const [query, setQuery] = useState('')

  const options = useMemo(() => [
    ...props.mysqlDbs.map((d) => ({ value: `mysql:${d}`, label: `${d}（MySQL）` })),
    ...props.pgDbs.map((d) => ({ value: `pg:${d}`, label: `${d}（PostgreSQL）` }))
  ], [props.mysqlDbs, props.pgDbs])
  const effectiveKey = options.some((o) => o.value === pickKey) ? pickKey : (options[0]?.value || '')
  const parts = effectiveKey.split(':')
  const selectedEngine: DbEngine = parts[0] === 'pg' ? 'pg' : 'mysql'
  const selectedDb = parts.slice(1).join(':')

  const filteredBackups = useMemo(() => {
    const q = query.trim().toLowerCase()
    return props.backups.filter((b) => {
      if (engineFilter !== 'all' && b.engine !== engineFilter) return false
      if (q && !b.file.toLowerCase().includes(q) && !b.database.toLowerCase().includes(q)) return false
      return true
    })
  }, [props.backups, engineFilter, query])
  const totalBytes = useMemo(() => filteredBackups.reduce((sum, b) => sum + (b.size || 0), 0), [filteredBackups])

  const backupColumns: DataTableColumn<BackupFile>[] = [
    {
      key: 'db', header: '数据库 / 备份文件', isRowHeader: true,
      cell: (row) => (
        <div className="flex min-w-0 flex-col gap-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <span className="font-semibold text-foreground">{row.database || '—'}</span>
            <StatusPill label={engineLabel(row.engine)} tone={row.engine === 'pg' ? 'info' : 'ok'} />
            <StatusPill label={row.task_id ? `定时任务 #${row.task_id}` : '手动备份'} tone="neutral" />
          </div>
          <span className="font-mono text-xs text-muted">{row.file}</span>
        </div>
      )
    },
    { key: 'size', header: '大小', width: 120, align: 'end', cell: (row) => <span className="font-mono">{fmtSize(row.size)}</span> },
    { key: 'time', header: '备份时间', width: 180, cell: (row) => <span className="font-mono text-xs text-muted">{row.time || '—'}</span> },
    {
      key: 'actions', header: '操作', width: 250, align: 'end',
      cell: (row) => (
        <div className="flex justify-end gap-1">
          <Button size="sm" type="text" icon={Download} onClick={() => props.onDownload(row)}>下载</Button>
          <Button size="sm" type="text" icon={RotateCcw} onClick={() => props.onRestore(row)}>恢复</Button>
          <Button size="sm" type="danger-ghost" onClick={() => props.onDelete(row)}>删除</Button>
        </div>
      )
    }
  ]

  const scheduleColumns: DataTableColumn<ScheduleItem>[] = [
    {
      key: 'name', header: '计划名称 / 目标库', isRowHeader: true,
      cell: (row) => (
        <div className="flex min-w-0 flex-col gap-1">
          <span className="font-semibold text-foreground">{row.name}</span>
          <span className="text-xs text-muted">{engineLabel(row.engine)} · <span className="font-mono">{row.database}</span>{row.keep > 0 ? ` · 保留 ${row.keep} 份` : ' · 不自动清理'}</span>
        </div>
      )
    },
    {
      key: 'spec', header: '执行周期 / 下次执行', width: 250,
      cell: (row) => (
        <div className="flex flex-col gap-0.5">
          <span className="text-xs font-medium text-foreground">{specLabel(row.spec)} <span className="font-mono text-muted">({row.spec})</span></span>
          <span className="text-xs text-muted">{row.enabled ? `下次：${fmtTime(row.next_run)}` : '已停用'}</span>
        </div>
      )
    },
    {
      key: 'status', header: '上次状态', width: 120,
      cell: (row) => row.last_status
        ? <StatusPill label={row.last_status === 'success' ? '成功' : row.last_status === 'failed' ? '失败' : row.last_status === 'running' ? '运行中' : row.last_status} tone={row.last_status === 'success' ? 'ok' : row.last_status === 'running' ? 'info' : row.last_status === 'failed' ? 'danger' : 'neutral'} />
        : <span className="text-xs text-muted">尚未执行</span>
    },
    {
      key: 'enabled', header: '启用', width: 76, align: 'center',
      cell: (row) => (
        <Switch isSelected={row.enabled} onChange={() => props.onToggleSchedule(row)} aria-label={`启用定时备份 ${row.name}`}>
          <Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control></Switch.Content>
        </Switch>
      )
    },
    {
      key: 'actions', header: '操作', width: 260, align: 'end',
      cell: (row) => (
        <div className="flex justify-end gap-1">
          <Button size="sm" type="text" onClick={() => props.onRunSchedule(row)}>执行一次</Button>
          <Button size="sm" type="text" onClick={() => props.onEditSchedule(row)}>编辑</Button>
          <Button size="sm" type="danger-ghost" onClick={() => props.onDeleteSchedule(row)}>删除</Button>
        </div>
      )
    }
  ]

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Segmented options={[{ label: `备份文件 (${props.backups.length})`, value: 'files' }, { label: `定时备份计划 (${props.schedules.length})`, value: 'schedules' }]} value={sub} onChange={(v) => setSub(v as 'files' | 'schedules')} />
        {sub === 'files' ? (
          <Button size="sm" icon={RefreshCw} loading={props.backupsLoading} onClick={props.onReloadBackups}>刷新列表</Button>
        ) : (
          <div className="flex flex-wrap gap-2">
            <Button size="sm" icon={RefreshCw} loading={props.schedulesLoading} onClick={props.onReloadSchedules}>刷新</Button>
            <Button size="sm" icon={ExternalLink} onClick={props.onGoCron}>计划任务详情与日志</Button>
            <Button size="sm" type="primary" icon={Plus} onClick={() => props.onNewSchedule()}>新建定时备份</Button>
          </div>
        )}
      </div>

      {sub === 'files' ? (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-accent/20 bg-accent-soft/40 px-4 py-3">
            <div className="flex flex-wrap items-center gap-2">
              <HardDriveDownload className="size-4 text-accent" />
              <span className="mr-1 text-sm font-medium text-foreground">立即备份</span>
              <SelectField className="w-64" filterable value={effectiveKey} options={options} onChange={(v) => setPickKey(String(v))} placeholder="选择数据库" />
              <Button type="primary" size="sm" loading={!!props.backingUpDb} onClick={() => props.onBackup(selectedEngine, selectedDb)} disabled={!selectedDb}>立即备份</Button>
            </div>
            <span className="text-xs text-muted">mysqldump / pg_dump 经 gzip 压缩，存于服务器 data/backups/</span>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" type={engineFilter === 'all' ? 'primary' : 'default'} onClick={() => setEngineFilter('all')}>全部</Button>
              <Button size="sm" type={engineFilter === 'mysql' ? 'primary' : 'default'} onClick={() => setEngineFilter('mysql')}>MySQL</Button>
              <Button size="sm" type={engineFilter === 'pg' ? 'primary' : 'default'} onClick={() => setEngineFilter('pg')}>PostgreSQL</Button>
              <div className="w-56"><Input value={query} onChange={setQuery} placeholder="搜索文件名或库名…" aria-label="搜索备份" /></div>
            </div>
            <span className="text-xs text-muted">{filteredBackups.length} 个文件 · 共 {fmtSize(totalBytes)}</span>
          </div>
          <DataTable columns={backupColumns} rows={filteredBackups} rowKey={(r) => r.file} loading={props.backupsLoading} emptyTitle="暂无备份文件" emptyDescription="选择数据库点击「立即备份」，或切换到定时备份计划创建自动任务" ariaLabel="数据库备份文件" />
        </>
      ) : (
        <>
          <DataTable columns={scheduleColumns} rows={props.schedules} rowKey={(r) => String(r.id)} loading={props.schedulesLoading} emptyTitle="暂无定时备份计划" emptyDescription="创建计划后由面板内置调度器按时自动备份，无需配置系统 crontab" ariaLabel="数据库定时备份计划" />
          <div className="flex flex-wrap items-center gap-4 text-xs text-muted">
            <span className="flex items-center gap-1"><CalendarClock className="size-3.5" /> 自动清理仅作用于对应计划标记的历史备份，手动备份永不清理</span>
          </div>
        </>
      )}
    </div>
  )
}
