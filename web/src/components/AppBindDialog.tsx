import { useEffect, useRef, useState } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import { Copy, RefreshCw } from 'lucide-react'
import api from '../api'
import { confirmBox, toast } from '../feedback'
import { Alert, Button, CodeBlock, Descriptions, Dialog, StatusPill } from './kit'

interface BindStatus {
  enabled?: boolean
  bound?: boolean
  expired?: boolean
  device_name?: string
  bound_at?: string
  expires_at?: string
}
interface BindInfo { host: string; entrance: string }

export function AppBindDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const [status, setStatus] = useState<BindStatus>({ enabled: false, bound: false })
  const [bindInfo, setBindInfo] = useState<BindInfo | null>(null)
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
    try { const data = await api.get('/auth/bind/status') as BindStatus; if (mounted.current) setStatus(data) } catch { /* 保持当前状态 */ }
  }
  const loadBindInfo = async () => {
    try { const data = await api.get('/auth/app-bind') as BindInfo; if (mounted.current) setBindInfo(data) } catch { /* 保持当前状态 */ }
  }

  useEffect(() => {
    if (!open) return
    const startTimer = window.setTimeout(() => {
      void load()
      void loadBindInfo()
    }, 0)
    let stopped = false
    const timer = window.setInterval(() => {
      void api.get('/auth/bind/status').then((data) => {
        if (stopped || !mounted.current) return
        const next = data as BindStatus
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

  const qrText = bindInfo && keyFull ? `clupanel://bind?v=1&host=${encodeURIComponent(bindInfo.host)}&entrance=${encodeURIComponent(bindInfo.entrance)}&key=${keyFull}&name=${encodeURIComponent(bindInfo.host)}` : ''
  const phase = !status.enabled ? 'idle' : status.expired ? 'expired' : status.bound ? (rebinding ? 'rebind' : 'bound') : (rebinding ? 'rebind' : 'pending')
  const phaseLabel = ({
    idle: '未生成密钥',
    expired: '密钥已过期',
    pending: '等待扫码绑定',
    rebind: '等待重新绑定',
    bound: '已绑定'
  } as Record<string, string>)[phase]
  const phaseTone = phase === 'bound' ? 'ok' : phase === 'idle' ? 'neutral' : phase === 'expired' ? 'danger' : 'warn'

  const copyKey = async () => {
    if (!keyFull) return
    try {
      await navigator.clipboard.writeText(keyFull)
      toast.success('已复制 APP 绑定密钥')
    } catch {
      toast.error('复制失败，请点击「显示」后手动复制')
    }
  }

  const generate = async () => {
    setBusy(true)
    try {
      const data = await api.post('/auth/bind/generate') as { key: string }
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
      await api.post('/auth/bind/unbind')
      setKeyFull('')
      setRevealed(false)
      setRebinding(false)
      await load()
    } finally { if (mounted.current) setBusy(false) }
  }

  const confirmUnbind = async () => {
    try { await confirmBox({ title: '取消 APP 绑定', content: '将解绑当前手机 APP 并吊销其会话（不影响 Windows 客户端），确定？', okText: '解绑', cancelText: '取消', danger: true }) } catch { return }
    await unbind()
  }

  const keyMask = keyFull ? `${keyFull.slice(0, 8)}••••••••` : '—'

  return (
    <Dialog open={open} title="绑定移动 APP" width={460} showFooter={false} onOpenChange={onOpenChange}>
      <div className="flex flex-col gap-4">
        <div className="flex items-center justify-between">
          <StatusPill label={phaseLabel} tone={phaseTone} />
          <Button size="sm" icon={RefreshCw} loading={busy} onClick={() => void load()}>刷新状态</Button>
        </div>

        {!status.enabled ? (
          <>
            <Alert tone="neutral">生成移动 APP 绑定密钥后，打开手机 APP 扫一扫或手动录入密钥即可免密登录。此通道与 Windows 绑定相互独立，不会互相顶替。</Alert>
            <Button type="primary" loading={busy} onClick={() => void generate()}>生成 APP 绑定密钥</Button>
          </>
        ) : null}

        {status.enabled && status.expired ? (
          <>
            <Alert tone="warn">当前 APP 绑定密钥已超过 90 天有效期，请重新生成密钥后再用手机 APP 扫码绑定。</Alert>
            <Button type="primary" loading={busy} onClick={() => void startRebind()}>重新生成绑定密钥</Button>
          </>
        ) : null}

        {status.enabled && !status.expired && !status.bound ? (
          <>
            <div className="grid min-h-56 place-items-center self-center rounded-lg border border-separator bg-white p-3">
              {qrText ? <QRCodeSVG value={qrText} size={200} level="M" /> : <span className="px-4 text-center text-xs text-muted">密钥仅生成时展示一次，请点击下方重新生成以获取二维码</span>}
            </div>
            {rebinding ? <Alert tone="warn">已生成新密钥并吊销旧手机会话——请用手机 APP 重新扫码完成绑定。</Alert> : null}
            <p className="text-xs leading-6 text-muted">打开云枢面板手机 APP → 扫一扫扫描上方二维码，即可自动绑定并免密登录（30 天滑动续期）。</p>
            {!keyFull ? (
              <Button size="sm" loading={busy} onClick={async () => {
                try { await confirmBox({ title: '重新生成 APP 绑定密钥', content: '旧密钥将作废，已绑定手机（如有）的会话会被吊销，确定？', okText: '重新生成' }) } catch { return }
                await generate()
              }}>重新生成绑定密钥</Button>
            ) : null}
          </>
        ) : null}

        {status.enabled && !status.expired && status.bound ? (
          <>
            <Alert tone="ok" title="移动 APP 已绑定">手机 APP 已绑定本面板，打开 APP 即可免密使用</Alert>
            <Descriptions
              items={[
                { label: '已绑定设备', value: status.device_name || '移动 APP' },
                { label: '绑定时间', value: status.bound_at || '—' },
                ...(status.expires_at ? [{ label: '密钥有效期至', value: status.expires_at }] : [])
              ]}
            />
            <div className="flex justify-end gap-2">
              <Button type="danger" loading={busy} onClick={() => void confirmUnbind()}>取消绑定</Button>
              <Button loading={busy} onClick={() => void startRebind()}>重新绑定手机</Button>
            </div>
            <p className="text-xs text-muted">重新绑定会生成新密钥并吊销旧手机会话，不影响 Windows 客户端绑定。</p>
          </>
        ) : null}

        {status.enabled && !status.expired ? (
          <div className="flex flex-col gap-2 border-t border-separator pt-3">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs text-muted">APP 绑定密钥</span>
              <div className="flex items-center gap-1.5">
                <code className="font-mono text-xs">{keyMask}</code>
                {keyFull ? <Button type="text" size="sm" icon={Copy} onClick={() => void copyKey()}>复制</Button> : null}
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
