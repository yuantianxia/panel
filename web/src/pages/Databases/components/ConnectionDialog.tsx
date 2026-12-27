import { useState } from 'react'
import { Alert, Button, Dialog, FormField, Input, NumberField, PasswordInput, SelectField } from '../../../components/kit'
import type { DBConfig, DbEngine } from '../types'
import { pgSSLModeOptions } from '../utils'

interface Props {
  open: boolean
  engine: DbEngine
  initial: DBConfig
  repairing: boolean
  onClose: () => void
  onSave: (engine: DbEngine, cfg: DBConfig) => Promise<void>
  onTest: (engine: DbEngine, cfg: DBConfig) => Promise<{ ok: boolean; latency_ms: number; version?: string }>
  onDetectLocalHost: (engine: DbEngine, cfg: DBConfig) => Promise<DBConfig>
  onRepair: () => Promise<DBConfig>
  onUninstall: (engine: DbEngine) => void
}

export function ConnectionDialog(props: Props) {
  return (
    <Dialog open={props.open} title={`${props.engine === 'mysql' ? 'MySQL / MariaDB' : 'PostgreSQL'} 连接配置`} width={620} showFooter={false} onOpenChange={(o) => { if (!o) props.onClose() }}>
      {props.open ? <ConnForm key={props.engine} {...props} /> : null}
    </Dialog>
  )
}

function ConnForm({ engine, initial, repairing, onClose, onSave, onTest, onDetectLocalHost, onRepair, onUninstall }: Props) {
  const [form, setForm] = useState<DBConfig>({ ...initial })
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [result, setResult] = useState<{ ok: boolean; text: string } | null>(null)
  const update = <K extends keyof DBConfig>(key: K, value: DBConfig[K]) => {
    setForm((c) => ({ ...c, [key]: value }))
    setResult(null)
  }

  const handleTest = async () => {
    setTesting(true)
    try {
      const res = await onTest(engine, form)
      setResult({ ok: true, text: `连接成功 · 延迟 ${res.latency_ms} ms${res.version ? ` · 版本 ${res.version}` : ''}` })
    } catch (err) {
      setResult({ ok: false, text: (err as Error).message || '连接失败' })
    } finally { setTesting(false) }
  }

  const handleDetectLocalHost = async () => {
    setTesting(true)
    try {
      const cfg = await onDetectLocalHost(engine, form)
      setForm(cfg)
      setResult({ ok: true, text: '本机内网 IP ' + cfg.host + ' 连接成功，配置尚未保存' })
    } catch (err) {
      setResult({ ok: false, text: (err as Error).message || '内网 IP 检测失败' })
    } finally { setTesting(false) }
  }

  const handleSave = async () => {
    setSaving(true)
    try {
      await onSave(engine, form)
      onClose()
    } catch { /* 全局拦截器已提示错误，保留表单供修改 */ } finally { setSaving(false) }
  }

  const handleRepair = async () => {
    try {
      const cfg = await onRepair()
      setForm(cfg)
      setResult({ ok: true, text: 'root 认证已修复，新凭据已填入并保存到面板配置' })
    } catch { /* 拦截器已提示 */ }
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="text-xs leading-5 text-muted">面板使用此账号连接并管理数据库。「测试连接」验证当前填写内容；「检测本机内网 IP」会依次尝试服务器启用的私网网卡。数据库需监听对应地址并允许该账号通过 TCP 登录。检测成功后回填表单，保存后生效。</p>
      <div className="grid gap-3 sm:grid-cols-3">
        <FormField label="主机" required><Input value={form.host} onChange={(v) => update('host', v)} placeholder="127.0.0.1" /></FormField>
        <FormField label="端口" required><NumberField value={form.port} min={1} max={65535} onChange={(v) => update('port', v)} /></FormField>
        <FormField label="用户" required><Input value={form.user} onChange={(v) => update('user', v)} /></FormField>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <FormField label="密码"><PasswordInput value={form.password} onChange={(v) => update('password', v)} placeholder="输入连接密码" /></FormField>
        {engine === 'pg' ? (
          <FormField label="SSL 模式"><SelectField value={form.ssl_mode || 'disable'} options={pgSSLModeOptions} onChange={(v) => update('ssl_mode', String(v))} /></FormField>
        ) : null}
      </div>
      {result ? <Alert tone={result.ok ? 'ok' : 'danger'} title={result.ok ? undefined : '连接失败'}>{result.text}</Alert> : null}

      <div className="rounded-xl border border-separator bg-surface-secondary/50 p-3">
        <p className="text-xs font-medium text-foreground">运维工具</p>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          {engine === 'mysql' ? <Button size="sm" loading={repairing} onClick={() => void handleRepair()}>修复 root 认证</Button> : null}
          <Button size="sm" type="danger-ghost" onClick={() => { onClose(); onUninstall(engine) }}>卸载数据库服务…</Button>
        </div>
        {engine === 'mysql' ? <p className="mt-2 text-xs leading-4 text-muted">适用 root 密码被改动或 unix_socket 免密导致面板连不上（1045 / 1698）；经本机 socket 重置 root 凭据并自动保存。</p> : null}
      </div>

      <div className="flex flex-wrap items-center justify-end gap-2 border-t border-separator pt-3">
        <Button type="text" onClick={onClose}>取消</Button>
        <Button loading={testing} onClick={() => void handleDetectLocalHost()}>检测本机内网 IP</Button>
        <Button loading={testing} onClick={() => void handleTest()}>测试连接</Button>
        <Button type="primary" loading={saving} onClick={() => void handleSave()}>保存并生效</Button>
      </div>
    </div>
  )
}
