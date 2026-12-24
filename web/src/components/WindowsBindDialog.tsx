import { useEffect, useRef, useState } from 'react'
import { Copy, ExternalLink, RefreshCw } from 'lucide-react'
import api from '../api'
import { confirmBox, toast } from '../feedback'
import { Alert, Button, CodeBlock, Descriptions, Dialog, StatusPill } from './kit'

interface WindowsBindStatus {
  enabled?: boolean
  bound?: boolean
  expired?: boolean
  device_name?: string
  device_model?: string
  bound_at?: string
  expires_at?: string
}

interface WindowsBindInfo {
  host: string
  entrance: string
}

export function WindowsBindDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const [status, setStatus] = useState<WindowsBindStatus>({ enabled: false, bound: false })
  const [bindInfo, setBindInfo] = useState<WindowsBindInfo | null>(null)
  const [keyFull, setKeyFull] = useState('')
  const [rebinding, setRebinding] = useState(false)
  const [revealed, setRevealed] = useState(false)
  const [busy, setBusy] = useState(false)
  const mounted = useRef(true)

  useEffect(() => {
    mounted.current = true
    return () => { mounted.current = false }
  }, [])

  const load = async () => {
    try {
      const data = await api.get('/auth/windows-bind/status') as WindowsBindStatus
      if (mounted.current) setStatus(data)
    } catch { /* 保持当前状态 */ }
  }

  const loadBindInfo = async () => {
    try {
      const data = await api.get('/auth/windows-bind/info') as WindowsBindInfo
      if (mounted.current) setBindInfo(data)
    } catch { /* 保持当前状态 */ }
  }

  useEffect(() => {
    if (!open) return
    const startTimer = window.setTimeout(() => {
      void load()
      void loadBindInfo()
    }, 0)
    let stopped = false
    const timer = window.setInterval(() => {
      void api.get('/auth/windows-bind/status').then((data) => {
        if (stopped || !mounted.current) return
        const next = data as WindowsBindStatus
        setStatus(next)
        if (next.bound) {
          stopped = true
          window.clearInterval(timer)
          setRebinding(false)
        }
      }).catch(() => {})
    }, 2000)
    return () => { stopped = true; window.clearInterval(timer); window.clearTimeout(startTimer) }
  }, [open, rebinding])

  const bindLink = bindInfo && keyFull
    ? `clupanel://winbind?v=1&host=${encodeURIComponent(bindInfo.host)}&entrance=${encodeURIComponent(bindInfo.entrance)}&key=${keyFull}&name=${encodeURIComponent(bindInfo.host)}`
    : ''

  const phase = !status.enabled ? 'idle' : status.expired ? 'expired' : status.bound ? (rebinding ? 'rebind' : 'bound') : (rebinding ? 'rebind' : 'pending')
  const phaseLabel = ({
    idle: '未生成密钥',
    expired: '密钥已过期',
    pending: '等待客户端绑定',
    rebind: '等待重新绑定',
    bound: '已绑定'
  } as Record<string, string>)[phase]
  const phaseTone = phase === 'bound' ? 'ok' : phase === 'idle' ? 'neutral' : phase === 'expired' ? 'danger' : 'warn'

  const copyText = async (text: string, okMsg: string) => {
    if (!text) return
    try {
      await navigator.clipboard.writeText(text)
      toast.success(okMsg)
    } catch {
      toast.error('复制失败，请手动选中复制')
    }
  }

  const launchClient = () => {
    if (!bindLink) return
    window.location.href = bindLink
  }

  const generate = async () => {
    setBusy(true)
    try {
      const data = await api.post('/auth/windows-bind/generate') as { key: string }
      setKeyFull(data.key)
      setRevealed(true)
      await load()
      await loadBindInfo()
    } finally { if (mounted.current) setBusy(false) }
  }

  const startRebind = async () => {
    setRebinding(true)
    await generate()
  }

  const unbind = async () => {
    setBusy(true)
    try {
      await api.post('/auth/windows-bind/unbind')
      setKeyFull('')
      setRevealed(false)
      setRebinding(false)
      await load()
    } finally { if (mounted.current) setBusy(false) }
  }

  const confirmUnbind = async () => {
    try {
      await confirmBox({
        title: '取消 Windows 绑定',
        content: '将解绑当前 Windows 桌面客户端并吊销其会话（不影响手机 APP 绑定），确定？',
        okText: '解绑',
        cancelText: '取消',
        danger: true
      })
    } catch { return }
    await unbind()
  }

  const keyMask = keyFull ? `${keyFull.slice(0, 8)}••••••••` : '—'

  return (
    <Dialog open={open} title="绑定 Windows 客户端" width={520} showFooter={false} onOpenChange={onOpenChange}>
      <div className="flex flex-col gap-4">
        <div className="flex items-center justify-between">
          <StatusPill label={phaseLabel} tone={phaseTone} />
          <Button size="sm" icon={RefreshCw} loading={busy} onClick={() => void load()}>刷新状态</Button>
        </div>

        {!status.enabled ? (
          <>
            <Alert tone="neutral">
              生成 Windows 专属绑定密钥后，可在 CluPanel Windows 客户端通过「快速导入」或协议唤起一键绑定并免密登录。与手机 APP 绑定相互独立，同时使用不会互相顶替下线。
            </Alert>
            <Button type="primary" loading={busy} onClick={() => void generate()}>生成 Windows 绑定密钥</Button>
          </>
        ) : null}

        {status.enabled && status.expired ? (
          <>
            <Alert tone="warn">当前 Windows 绑定密钥已超过 90 天有效期，请重新生成后在客户端更新绑定密钥。</Alert>
            <Button type="primary" loading={busy} onClick={() => void startRebind()}>重新生成绑定密钥</Button>
          </>
        ) : null}

        {status.enabled && !status.expired && !status.bound ? (
          <>
            {rebinding ? <Alert tone="warn">已生成新的 Windows 绑定密钥并吊销旧桌面端会话，请在客户端重新导入绑定链接。</Alert> : null}
            {bindInfo ? (
              <Descriptions
                columns={1}
                items={[
                  { label: '面板地址', value: <span className="font-mono text-xs">{bindInfo.host}</span> },
                  { label: '安全入口', value: <span className="font-mono text-xs">/s/{bindInfo.entrance}</span> }
                ]}
              />
            ) : null}
            {bindLink ? (
              <div className="flex flex-col gap-2.5 rounded-xl border border-separator bg-surface-secondary/50 p-3">
                <p className="text-xs leading-5 text-muted">
                  <b>方式 1（推荐）：</b>复制下方绑定链接，打开 CluPanel Windows 客户端 →「导入绑定」或「添加服务器 → 剪贴板解析」，自动填入地址、入口与免密密钥。
                </p>
                <div className="flex flex-wrap gap-2">
                  <Button
                    size="sm"
                    type="primary"
                    icon={Copy}
                    onClick={() => void copyText(bindLink, '已复制 Windows 绑定链接，在客户端「导入绑定 / 剪贴板解析」粘贴即可')}
                  >
                    复制绑定链接
                  </Button>
                  <Button size="sm" icon={ExternalLink} onClick={launchClient}>直接唤起客户端</Button>
                </div>
                <CodeBlock code={bindLink} />
                <p className="text-[11px] text-muted">提示：「直接唤起客户端」需先在 Windows 客户端「设置」中开启 clupanel:// 协议关联。</p>
              </div>
            ) : (
              <div className="flex flex-col items-start gap-2 rounded-xl border border-dashed border-separator p-3">
                <p className="text-xs text-muted">绑定密钥仅在生成时明文展示一次（服务端只保存哈希）。如需再次获取导入链接，请重新生成密钥。</p>
                <Button size="sm" loading={busy} onClick={async () => {
                  try { await confirmBox({ title: '重新生成 Windows 绑定密钥', content: '旧密钥将作废，已绑定 Windows 客户端（如有）的会话会被吊销，确定？', okText: '重新生成' }) } catch { return }
                  await generate()
                }}>重新生成绑定密钥</Button>
              </div>
            )}
          </>
        ) : null}

        {status.enabled && !status.expired && status.bound ? (
          <>
            <Alert tone="ok" title="Windows 客户端已绑定">Windows 桌面端已绑定本面板，打开对应服务器标签即可免密自动登录</Alert>
            <Descriptions
              items={[
                { label: '已绑定设备', value: status.device_name || 'CluPanel Windows 桌面端' },
                { label: '绑定时间', value: status.bound_at || '—' },
                ...(status.expires_at ? [{ label: '密钥有效期至', value: status.expires_at }] : [])
              ]}
            />
            <div className="flex justify-end gap-2">
              <Button type="danger" loading={busy} onClick={() => void confirmUnbind()}>取消绑定</Button>
              <Button loading={busy} onClick={() => void startRebind()}>重新绑定客户端</Button>
            </div>
            <p className="text-xs text-muted">重新绑定会生成新密钥并吊销旧 Windows 客户端会话，不影响手机 APP 绑定。</p>
          </>
        ) : null}

        {status.enabled && !status.expired ? (
          <div className="flex flex-col gap-2 border-t border-separator pt-3">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs text-muted">Windows 绑定密钥（手动录入）</span>
              <div className="flex items-center gap-1.5">
                <code className="font-mono text-xs">{keyMask}</code>
                {keyFull ? <Button type="text" size="sm" icon={Copy} onClick={() => void copyText(keyFull, '已复制 Windows 绑定密钥')}>复制</Button> : null}
                {keyFull ? <Button type="text" size="sm" onClick={() => setRevealed((value) => !value)}>{revealed ? '隐藏' : '显示'}</Button> : null}
              </div>
            </div>
            {revealed && keyFull ? <CodeBlock code={keyFull} /> : null}
          </div>
        ) : null}
      </div>
    </Dialog>
  )
}
