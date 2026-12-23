import { useCallback, useEffect, useState } from 'react'
import { Switch } from '@heroui/react/switch'
import { Alert, Button, Dialog, FormField, Input, PasswordInput, RadioGroup, SelectField, StatusPill, type SelectOption } from '../../../components/kit'
import type { CreateUserInput, GrantInput } from '../useDatabasesModel'
import type { DbEngine, GrantScope, PrivPreset, UserRef } from '../types'
import { genPassword, grantScopeDbName, identError, passwordError, presetLabel, presetOptions } from '../utils'

const hostOptions = [
  { label: '任意 (%)', value: '%' },
  { label: '本机 127.0.0.1', value: '127.0.0.1' },
  { label: '本机 localhost', value: 'localhost' }
]

function presetHelp(value: PrivPreset): string {
  return presetOptions.find((p) => p.value === value)?.help || ''
}

function Footer({ loading, okText, onCancel, onOk }: { loading: boolean; okText: string; onCancel: () => void; onOk: () => void }) {
  return (
    <div className="flex items-center justify-end gap-2 border-t border-separator pt-3">
      <Button type="text" onClick={onCancel}>取消</Button>
      <Button type="primary" loading={loading} onClick={onOk}>{okText}</Button>
    </div>
  )
}

// ---- 创建用户 ----

export function UserCreateDialog(props: {
  open: boolean
  engine: DbEngine
  databases: string[]
  onClose: () => void
  onSubmit: (engine: DbEngine, input: CreateUserInput) => Promise<void>
}) {
  return (
    <Dialog open={props.open} title={props.engine === 'mysql' ? '新建数据库用户' : '新建数据库角色（用户）'} width={600} showFooter={false} onOpenChange={(o) => { if (!o) props.onClose() }}>
      {props.open ? <UserCreateForm {...props} /> : null}
    </Dialog>
  )
}

function UserCreateForm({ engine, databases, onClose, onSubmit }: Parameters<typeof UserCreateDialog>[0]) {
  const [name, setName] = useState('')
  const [host, setHost] = useState('%')
  const [password, setPassword] = useState('')
  const [grantDb, setGrantDb] = useState('')
  const [preset, setPreset] = useState<PrivPreset>('all')
  const [superuser, setSuperuser] = useState(false)
  const [createdb, setCreatedb] = useState(false)
  const [touched, setTouched] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const nameErr = identError(name, 'user')
  const pwdErr = passwordError(password)
  const hostErr = engine === 'mysql' && !host.trim() ? '请填写允许访问的主机' : ''
  const dbOptions: SelectOption[] = [{ value: '', label: '暂不授权（稍后在列表中授权）' }, ...databases.map((d) => ({ value: d, label: d }))]

  const submit = async () => {
    setTouched(true)
    if (nameErr || pwdErr || hostErr) return
    setSubmitting(true)
    try {
      await onSubmit(engine, { name: name.trim(), host: host.trim() || '%', password, db: grantDb, preset, superuser, createdb })
      onClose()
    } catch { /* 拦截器已提示 */ } finally { setSubmitting(false) }
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="grid gap-3 sm:grid-cols-2">
        <FormField label="用户名" required error={touched ? nameErr : undefined}>
          <Input value={name} onChange={setName} placeholder="例如 app_rw" />
        </FormField>
        {engine === 'mysql' ? (
          <FormField label="允许访问的主机" required error={touched ? hostErr : undefined}>
            <Input value={host} onChange={setHost} placeholder="%" />
          </FormField>
        ) : null}
      </div>
      {engine === 'mysql' ? (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="mr-1 text-xs text-muted">快捷选择：</span>
          {hostOptions.map((opt) => <Button key={opt.value} size="sm" type={host === opt.value ? 'primary' : 'default'} onClick={() => setHost(opt.value)}>{opt.label}</Button>)}
        </div>
      ) : null}
      <FormField label="登录密码" required error={touched ? pwdErr : undefined} help="至少 6 位，建议 12 位以上混合字符">
        <div className="flex items-center gap-2">
          <div className="min-w-0 flex-1"><PasswordInput value={password} onChange={setPassword} placeholder="输入密码或点击右侧随机生成" /></div>
          <Button onClick={() => setPassword(genPassword(16))}>随机生成</Button>
        </div>
      </FormField>

      {engine === 'pg' ? (
        <div className="flex flex-col gap-3 rounded-xl border border-separator p-3">
          <Switch isSelected={createdb} onChange={setCreatedb}><Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control>允许创建数据库（CREATEDB）</Switch.Content></Switch>
          <Switch isSelected={superuser} onChange={setSuperuser}><Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control><span>超级用户（SUPERUSER）<span className="ml-1 text-xs text-danger">慎用</span></span></Switch.Content></Switch>
        </div>
      ) : null}

      <div className="rounded-xl border border-separator p-3">
        <p className="mb-3 text-xs font-medium text-foreground">初始数据库授权（可选）</p>
        <div className="grid gap-3 sm:grid-cols-2">
          <FormField label="授权到数据库">
            <SelectField value={grantDb} placeholder="暂不授权（稍后在列表中授权）" options={dbOptions} onChange={(v) => setGrantDb(String(v))} />
          </FormField>
          {grantDb ? (
            <FormField label="权限级别" help={presetHelp(preset)}>
              <SelectField value={preset} options={presetOptions.map((p) => ({ value: p.value, label: p.label }))} onChange={(v) => setPreset(v as PrivPreset)} />
            </FormField>
          ) : null}
        </div>
      </div>

      <Footer loading={submitting} okText="创建用户" onCancel={onClose} onOk={() => void submit()} />
    </div>
  )
}

// ---- 修改密码 ----

export function PasswordDialog(props: {
  target: UserRef | null
  isCurrent: boolean
  onClose: () => void
  onSubmit: (target: UserRef, password: string) => Promise<void>
}) {
  return (
    <Dialog open={!!props.target} title={`修改密码 · ${props.target?.label || ''}`} width={480} showFooter={false} onOpenChange={(o) => { if (!o) props.onClose() }}>
      {props.target ? <PasswordForm target={props.target} isCurrent={props.isCurrent} onClose={props.onClose} onSubmit={props.onSubmit} /> : null}
    </Dialog>
  )
}

function PasswordForm({ target, isCurrent, onClose, onSubmit }: Parameters<typeof PasswordDialog>[0] & { target: UserRef }) {
  const [password, setPassword] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const err = passwordError(password)

  const submit = async () => {
    if (err) return
    setSubmitting(true)
    try {
      await onSubmit(target, password)
      onClose()
    } catch { /* 拦截器已提示 */ } finally { setSubmitting(false) }
  }

  return (
    <div className="flex flex-col gap-4">
      <FormField label="新密码" required error={password ? err : undefined} help="至少 6 位，建议 12 位以上混合字符">
        <div className="flex items-center gap-2">
          <div className="min-w-0 flex-1"><PasswordInput value={password} onChange={setPassword} placeholder="输入新密码" onKeyDown={(e) => { if (e.key === 'Enter') void submit() }} /></div>
          <Button onClick={() => setPassword(genPassword(16))}>随机生成</Button>
        </div>
      </FormField>
      {isCurrent ? <Alert tone="info">该账号是面板当前连接数据库使用的凭据，修改成功后新密码会自动同步到面板连接配置。</Alert> : null}
      <Footer loading={submitting} okText="确认修改" onCancel={onClose} onOk={() => void submit()} />
    </div>
  )
}

// ---- 授权管理 ----

export interface UserOption {
  label: string
  user: string
  host: string
}

export function GrantDialog(props: {
  open: boolean
  engine: DbEngine
  initial: { user: string; host: string; db: string; lockedUser: boolean } | null
  users: UserOption[]
  databases: string[]
  onClose: () => void
  onFetchGrants: (user: string, host: string) => Promise<{ grants: string[]; scopes: GrantScope[] }>
  onRevoke: (input: { user: string; host: string; db: string }) => Promise<void>
  onSubmit: (engine: DbEngine, input: GrantInput) => Promise<void>
}) {
  return (
    <Dialog open={props.open} title={props.engine === 'mysql' ? '数据库权限授权' : '角色数据库权限授权'} width={680} showFooter={false} onOpenChange={(o) => { if (!o) props.onClose() }}>
      {props.open && props.initial ? <GrantForm key={`${props.engine}:${props.initial.user}:${props.initial.host}:${props.initial.db}`} {...props} initial={props.initial} /> : null}
    </Dialog>
  )
}

function GrantForm({ engine, initial, users, databases, onClose, onFetchGrants, onRevoke, onSubmit }: Omit<Parameters<typeof GrantDialog>[0], 'open' | 'initial'> & { initial: NonNullable<Parameters<typeof GrantDialog>[0]['initial']> }) {
  const [selectedUserKey, setSelectedUserKey] = useState(() => {
    if (!initial.user) return ''
    return engine === 'mysql' ? `${initial.user}|${initial.host || '%'}` : initial.user
  })
  const [db, setDb] = useState(initial.db || (engine === 'mysql' ? '*' : databases[0] || ''))
  const [preset, setPreset] = useState<PrivPreset>('all')
  const [submitting, setSubmitting] = useState(false)
  const [touched, setTouched] = useState(false)
  const [grantsLoading, setGrantsLoading] = useState(false)
  const [scopes, setScopes] = useState<GrantScope[]>([])
  const [rawGrants, setRawGrants] = useState<string[]>([])
  const [showRaw, setShowRaw] = useState(false)
  const [revokingScope, setRevokingScope] = useState<string | null>(null)

  const currentUser = users.find((u) => engine === 'mysql' ? `${u.user}|${u.host}` === selectedUserKey : u.user === selectedUserKey)
  const user = currentUser?.user || ''
  const host = engine === 'mysql' ? (currentUser?.host || '%') : ''

  const reloadGrants = useCallback(async () => {
    if (engine !== 'mysql' || !user) { setScopes([]); setRawGrants([]); return }
    setGrantsLoading(true)
    try {
      const res = await onFetchGrants(user, host)
      setScopes(res.scopes || [])
      setRawGrants(res.grants || [])
    } catch {
      setScopes([]); setRawGrants([])
    } finally { setGrantsLoading(false) }
  }, [engine, user, host, onFetchGrants])

  useEffect(() => {
    const timer = window.setTimeout(() => { void reloadGrants() }, 0)
    return () => window.clearTimeout(timer)
  }, [reloadGrants])

  const userOptions: SelectOption[] = users.map((u) => ({ value: engine === 'mysql' ? `${u.user}|${u.host}` : u.user, label: u.label }))
  if (initial.lockedUser && initial.user && !userOptions.some((o) => o.value === selectedUserKey)) {
    userOptions.push({ value: selectedUserKey, label: engine === 'mysql' ? `${initial.user}@${initial.host}` : initial.user })
  }
  const dbOptions: SelectOption[] = engine === 'mysql'
    ? [{ value: '*', label: '*（全部数据库 / 全局权限）' }, ...databases.map((d) => ({ value: d, label: d }))]
    : databases.map((d) => ({ value: d, label: d }))

  const dbErr = !db ? '请选择要授权的数据库' : ''
  const userErr = !user ? '请选择要授权的用户' : ''

  const handleGrant = async () => {
    setTouched(true)
    if (userErr || dbErr) return
    setSubmitting(true)
    try {
      await onSubmit(engine, { user, host: host || '%', db, preset })
      await reloadGrants()
    } catch { /* 拦截器已提示 */ } finally { setSubmitting(false) }
  }

  const handleRevoke = async (scope: string) => {
    setRevokingScope(scope)
    try {
      await onRevoke({ user, host: host || '%', db: grantScopeDbName(scope) })
      await reloadGrants()
    } catch { /* 拦截器已提示 */ } finally { setRevokingScope(null) }
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="grid gap-3 sm:grid-cols-2">
        <FormField label="目标用户" required error={touched ? userErr : undefined}>
          <SelectField value={selectedUserKey} options={userOptions} disabled={initial.lockedUser} placeholder="选择已有用户" onChange={(v) => setSelectedUserKey(String(v))} />
        </FormField>
        <FormField label="目标数据库" required error={touched ? dbErr : undefined}>
          <SelectField value={db} options={dbOptions} onChange={(v) => setDb(String(v))} />
        </FormField>
      </div>

      <FormField label="权限模板" required>
        <div className="flex flex-col gap-2">
          <RadioGroup label="权限模板" options={presetOptions.map((p) => ({ value: p.value, label: p.label }))} value={preset} onChange={(v) => setPreset(v as PrivPreset)} />
          <p className="text-xs leading-5 text-muted">{presetHelp(preset)}</p>
          {engine === 'pg' && preset !== 'all' ? <p className="text-xs leading-5 text-muted">切换到此模板会重置该角色在此库 public schema 的表/序列授权，确保旧写权限被收回；库内对象变更即时生效。</p> : null}
        </div>
      </FormField>

      {engine === 'mysql' && user ? (
        <div className="rounded-xl border border-separator bg-surface-secondary/40 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-xs font-medium text-foreground">当前已有授权（{user}@{host}）</p>
            <Button size="sm" type="text" onClick={() => setShowRaw((v) => !v)}>{showRaw ? '收起原始语句' : '查看 SHOW GRANTS'}</Button>
          </div>
          {grantsLoading ? <p className="mt-2 text-xs text-muted">正在加载权限…</p> : null}
          {!grantsLoading && scopes.length === 0 ? <p className="mt-2 text-xs text-muted">暂无显式授权记录</p> : null}
          <div className="mt-2 flex flex-col gap-1.5">
            {scopes.map((s) => (
              <div key={s.scope} className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-surface px-2.5 py-1.5">
                <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                  <span className="font-mono text-xs font-semibold">{s.scope}</span>
                  {s.privileges.map((p) => <StatusPill key={p} label={p} tone={p === 'ALL PRIVILEGES' ? 'info' : 'neutral'} />)}
                </div>
                {!(s.privileges.length === 1 && s.privileges[0] === 'USAGE') ? (
                  <Button size="sm" type="text" loading={revokingScope === s.scope} onClick={() => void handleRevoke(s.scope)}>收回</Button>
                ) : null}
              </div>
            ))}
          </div>
          {showRaw && rawGrants.length > 0 ? <pre className="mt-2 max-h-32 overflow-auto rounded-lg bg-surface p-2.5 font-mono text-[11px] leading-4 text-muted">{rawGrants.join('\n')}</pre> : null}
        </div>
      ) : null}

      <div className="flex items-center justify-between gap-2 border-t border-separator pt-3">
        <span className="text-xs text-muted">当前将授予：<b>{presetLabel(preset)}</b> {db ? `→ ${db}` : ''}</span>
        <div className="flex items-center gap-2">
          <Button type="text" onClick={onClose}>关闭</Button>
          <Button type="primary" loading={submitting} onClick={() => void handleGrant()}>确认授权</Button>
        </div>
      </div>
    </div>
  )
}
