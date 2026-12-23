import { useState } from 'react'
import { Button, Dialog, FormField, Input, SelectField } from '../../../components/kit'
import type { DbEngine, PgUser } from '../types'
import { collationOptions, charsetOptions, identError } from '../utils'

interface Props {
  open: boolean
  engine: DbEngine
  roles: PgUser[]
  onClose: () => void
  onSubmit: (engine: DbEngine, input: { name: string; charset: string; collation: string; owner: string }) => Promise<void>
}

export function CreateDatabaseDialog(props: Props) {
  return (
    <Dialog
      open={props.open}
      title={`新建 ${props.engine === 'mysql' ? 'MySQL' : 'PostgreSQL'} 数据库`}
      okText="创建"
      confirmLoading={false}
      onOpenChange={(o) => { if (!o) props.onClose() }}
      showFooter={false}
    >
      {props.open ? <CreateDbForm {...props} /> : null}
    </Dialog>
  )
}

function CreateDbForm({ engine, roles, onClose, onSubmit }: Props) {
  const [name, setName] = useState('')
  const [charset, setCharset] = useState('utf8mb4')
  const [collation, setCollation] = useState('utf8mb4_general_ci')
  const [owner, setOwner] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [touched, setTouched] = useState(false)

  const nameErr = identError(name, 'db')
  const roleOptions = [{ value: '', label: '默认（连接账号）' }, ...roles.map((r) => ({ value: r.name, label: r.name }))]

  const submit = async () => {
    setTouched(true)
    if (nameErr) return
    setSubmitting(true)
    try {
      await onSubmit(engine, { name: name.trim(), charset, collation, owner })
      onClose()
    } catch { /* 拦截器已提示 */ } finally { setSubmitting(false) }
  }

  return (
    <div className="flex flex-col gap-4">
      <FormField label="数据库名" required error={touched ? nameErr : undefined} help="字母、数字、下划线、短横线或 $，以字母/数字/下划线开头">
        <Input value={name} onChange={(v) => { setName(v); setTouched(true) }} placeholder={engine === 'mysql' ? '例如 shop_prod' : '例如 app_db'} onKeyDown={(e) => { if (e.key === 'Enter') void submit() }} />
      </FormField>
      {engine === 'mysql' ? (
        <div className="grid gap-3 sm:grid-cols-2">
          <FormField label="字符集">
            <SelectField value={charset} options={charsetOptions} onChange={(v) => {
              const next = String(v)
              setCharset(next)
              setCollation(collationOptions(next)[0].value)
            }} />
          </FormField>
          <FormField label="排序规则">
            <SelectField value={collation} options={collationOptions(charset)} onChange={(v) => setCollation(String(v))} />
          </FormField>
        </div>
      ) : (
        <FormField label="属主角色" help="库内对象的默认归属角色，留空使用面板连接账号">
          <SelectField value={owner} placeholder="默认（连接账号）" options={roleOptions} onChange={(v) => setOwner(String(v))} />
        </FormField>
      )}
      <div className="flex items-center justify-end gap-2 border-t border-separator pt-3">
        <Button type="text" onClick={onClose}>取消</Button>
        <Button type="primary" loading={submitting} onClick={() => void submit()}>创建</Button>
      </div>
    </div>
  )
}
