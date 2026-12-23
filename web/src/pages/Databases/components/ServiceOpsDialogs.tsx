import { useState } from 'react'
import { Switch } from '@heroui/react/switch'
import { Alert, Button, Dialog } from '../../../components/kit'
import type { BackupFile, DbEngine } from '../types'
import { engineLabel, fmtSize } from '../utils'

export function UninstallDialog({ open, engine, busy, onClose, onConfirm }: {
  open: boolean
  engine: DbEngine
  busy: boolean
  onClose: () => void
  onConfirm: (engine: DbEngine, removeData: boolean) => Promise<void>
}) {
  return (
    <Dialog open={open} title={`卸载 ${engineLabel(engine)} 服务`} width={520} showFooter={false} onOpenChange={(o) => { if (!o && !busy) onClose() }}>
      {open ? <UninstallBody engine={engine} busy={busy} onClose={onClose} onConfirm={onConfirm} /> : null}
    </Dialog>
  )
}

function UninstallBody({ engine, busy, onClose, onConfirm }: { engine: DbEngine; busy: boolean; onClose: () => void; onConfirm: (engine: DbEngine, removeData: boolean) => Promise<void> }) {
  const [removeData, setRemoveData] = useState(false)
  return (
    <div className="flex flex-col gap-4">
      <Alert tone="danger" title="高危操作">卸载会停止并移除 {engineLabel(engine)} 软件包，面板对应的数据库管理功能将不可用。</Alert>
      <Switch isSelected={removeData} onChange={setRemoveData}>
        <Switch.Content>
          <Switch.Control><Switch.Thumb /></Switch.Control>
          <span>同时删除全部数据目录（不可恢复）</span>
        </Switch.Content>
      </Switch>
      <p className="text-xs text-muted">{removeData ? '已勾选删除数据目录：所有库文件、配置文件和日志将被永久清除。' : '默认保留数据目录（/var/lib 下），后续重装可尝试恢复。'}</p>
      <div className="flex items-center justify-end gap-2 border-t border-separator pt-3">
        <Button type="text" disabled={busy} onClick={onClose}>取消</Button>
        <Button type="danger" loading={busy} onClick={async () => { await onConfirm(engine, removeData); onClose() }}>确认卸载</Button>
      </div>
    </div>
  )
}

export function RestoreDialog({ target, onClose, onConfirm }: {
  target: BackupFile | null
  onClose: () => void
  onConfirm: (row: BackupFile) => Promise<void>
}) {
  return (
    <Dialog open={!!target} title="恢复数据库备份" width={560} showFooter={false} onOpenChange={(o) => { if (!o) onClose() }}>
      {target ? <RestoreBody target={target} onClose={onClose} onConfirm={onConfirm} /> : null}
    </Dialog>
  )
}

function RestoreBody({ target, onClose, onConfirm }: { target: BackupFile; onClose: () => void; onConfirm: (row: BackupFile) => Promise<void> }) {
  const [confirmed, setConfirmed] = useState(false)
  const [loading, setLoading] = useState(false)
  const isMysql = target.engine === 'mysql'

  return (
    <div className="flex flex-col gap-4">
      <div className="rounded-xl border border-separator bg-surface-secondary/50 p-3 text-xs leading-5">
        <p>备份文件：<span className="font-mono font-semibold">{target.file}</span></p>
        <p>目标引擎：<b>{engineLabel(target.engine)}</b>　目标数据库：<span className="font-mono font-semibold">{target.database}</span>　大小：<span className="font-mono">{fmtSize(target.size)}</span></p>
      </div>
      {isMysql ? (
        <Alert tone="warn" title="覆盖式恢复">MySQL 备份按 dump 脚本执行，会覆盖同名表的数据与结构。建议在业务低峰期执行，恢复期间相关表可能被锁定。</Alert>
      ) : (
        <Alert tone="warn" title="事务导入恢复">PostgreSQL 将在单事务中导入 SQL：不会自动清空现有库，若存在同名对象或约束冲突会整体失败并回滚。若原库已被删除，将先自动重建空库再导入。</Alert>
      )}
      <Switch isSelected={confirmed} onChange={setConfirmed}>
        <Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control>我已确认备份内容与恢复风险，继续执行</Switch.Content>
      </Switch>
      <div className="flex items-center justify-end gap-2 border-t border-separator pt-3">
        <Button type="text" disabled={loading} onClick={onClose}>取消</Button>
        <Button type="danger" loading={loading} disabled={!confirmed} onClick={async () => {
          setLoading(true)
          try { await onConfirm(target); onClose() } catch { /* 拦截器已提示 */ } finally { setLoading(false) }
        }}>开始恢复</Button>
      </div>
    </div>
  )
}
