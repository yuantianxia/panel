import { useEffect, useRef } from 'react'
import { ArrowDown, ArrowUp, Link2, Monitor, Plus, Server, Settings, Upload, X } from 'lucide-react'
import { FilePick } from '../Setting/FilePick'
import { Alert, Button, Dialog, Drawer, EmptyState, FormField, Input, NumberField, PageHeader, Panel, PasswordInput, RadioGroup, SelectField, TextAreaField } from '../../components/kit'
import type { HostInfo, TermTab } from './term-session'
import { useTerminalModel, type HostForm } from './useTerminalModel'

type HostRow = HostInfo & { __local?: boolean }

export default function TerminalPage() {
  const model = useTerminalModel()
  useEffect(() => {
    const frame = requestAnimationFrame(() => model.sessions.current.get(model.activeId)?.fitNow())
    return () => cancelAnimationFrame(frame)
  }, [model.fullscreen, model.activeId, model.sessions])

  const activeSession = model.sessions.current.get(model.activeId)
  const activeTab = model.tabs.find((tab) => tab.id === model.activeId)

  const isHostActive = (row: HostRow) => row.__local ? activeSession?.mode === 'local' : activeSession?.hostId === row.id
  const openHost = (row: HostRow) => row.__local ? model.openLocal() : model.openHost(row)
  const mainClass = model.fullscreen
    ? 'fixed inset-0 z-50 flex min-w-0 flex-col gap-3 bg-background p-4'
    : 'flex h-[calc(100dvh-126px)] min-h-[640px] min-w-0 flex-col gap-3'

  return (
    <main className={mainClass}>
      <PageHeader title="Web 终端" description="多主机会话集中管理 · 登录态鉴权 · 操作全程审计" actions={<div className="flex gap-2"><Button size="sm" icon={Link2} onClick={model.openQuick}>快速连接</Button><Button size="sm" type="primary" icon={Plus} onClick={model.openAdd}>新增主机</Button></div>} />
      <section className={model.fullscreen ? 'grid min-h-0 min-w-0 flex-1 grid-cols-1 gap-3' : 'grid min-h-0 min-w-0 flex-1 grid-cols-[252px_minmax(0,1fr)] gap-3'}>
        {!model.fullscreen ? <aside className="flex min-h-0 flex-col overflow-hidden rounded-2xl border border-separator bg-surface shadow-[var(--card-shadow)]">
          <header className="flex items-center justify-between border-b border-separator px-3.5 py-3">
            <div className="flex min-w-0 items-center gap-2.5">
              <span className="grid size-8 shrink-0 place-items-center rounded-xl bg-accent-soft text-accent"><Server className="size-4" /></span>
              <div className="min-w-0"><h2 className="text-sm font-semibold text-foreground">连接主机</h2><p className="text-xs text-muted">{model.hosts.length} 台已收藏</p></div>
            </div>
            <Button size="sm" type="ghost" icon={Plus} ariaLabel="新增 SSH 主机" title="新增 SSH 主机" onClick={model.openAdd} />
          </header>
          <div className="min-h-0 flex-1 overflow-y-auto p-2.5">
            <HostCard row={model.hostRows[0]} active={isHostActive(model.hostRows[0])} onConnect={openHost} />
            <div className="mb-2 mt-4 flex items-center justify-between px-1.5">
              <span className="text-[11px] font-semibold uppercase tracking-[0.12em] text-muted">SSH 收藏</span>
              <span className="font-mono text-[11px] text-muted">{String(model.hosts.length).padStart(2, '0')}</span>
            </div>
            {model.hosts.length ? <div className="flex flex-col gap-1.5">{model.hosts.map((host, index) => <HostCard key={host.id} row={host} active={isHostActive(host)} index={index} count={model.hosts.length} onConnect={openHost} onMove={model.moveHost} onEdit={model.openEdit} onRemove={model.removeHost} />)}</div> : <div className="mx-1 rounded-xl border border-dashed border-separator px-3 py-3 text-xs leading-5 text-muted">收藏常用 SSH 主机，或使用顶部「快速连接」临时登录。</div>}
          </div>
          <footer className="border-t border-separator px-3.5 py-2.5 text-[11px] leading-4 text-muted">凭据由面板加密保管 · 会话单独审计</footer>
        </aside> : null}

        <section className="flex min-h-0 min-w-0 flex-col overflow-hidden rounded-2xl border border-separator bg-surface shadow-[var(--card-shadow)]">
          <header className="flex flex-wrap items-center justify-between gap-3 border-b border-separator px-3.5 py-2.5">
            <div className="flex min-w-0 items-center gap-2.5">
              <span className="grid size-8 shrink-0 place-items-center rounded-xl bg-surface-secondary text-foreground"><Monitor className="size-4" /></span>
              <div className="min-w-0"><div className="flex items-center gap-2"><h2 className="text-sm font-semibold text-foreground">终端工作区</h2><span className={activeTab?.status === 'connected' ? 'rounded-full bg-success/10 px-2 py-0.5 text-[10px] font-medium text-success' : activeTab?.status === 'connecting' ? 'rounded-full bg-warning/10 px-2 py-0.5 text-[10px] font-medium text-warning' : 'rounded-full bg-surface-secondary px-2 py-0.5 text-[10px] font-medium text-muted'}>{activeTab ? (activeTab.status === 'connected' ? '已连接' : activeTab.status === 'connecting' ? '连接中' : '已断开') : '未连接'}</span></div><p className="truncate text-xs text-muted">{activeTab ? activeTab.title + ' · ' + (activeSession?.hostLabel || 'Shell') : '从左侧选择主机，或快速连接 SSH'}</p></div>
            </div>
            <div className="flex flex-wrap items-center gap-1">
              <SelectField ariaLabel="终端配色" className="w-28" options={model.themeOptions} value={model.themeName} onChange={(value) => model.applyTheme(String(value))} />
              <span className="mx-1 h-5 w-px bg-separator" />
              <Button size="sm" type="ghost" title="复制选中内容 · Ctrl+Shift+C" onClick={model.copySelection}>复制</Button>
              <Button size="sm" type="ghost" title="粘贴 · Ctrl+Shift+V" onClick={() => void model.pasteClipboard()}>粘贴</Button>
              <Button size="sm" type="ghost" title="清屏 · Ctrl+Shift+K" onClick={model.clearTerminal}>清屏</Button>
              <span className="ml-1 flex items-center gap-1 rounded-lg border border-separator px-1">
                <Button size="sm" type="ghost" ariaLabel="减小字号" onClick={() => model.changeFont(-1)}>A−</Button>
                <span className="min-w-8 text-center font-mono text-[11px] text-muted">{model.fontSize}px</span>
                <Button size="sm" type="ghost" ariaLabel="增大字号" onClick={() => model.changeFont(1)}>A+</Button>
              </span>
              <Button size="sm" type="ghost" title="Ctrl+Shift+F" onClick={() => model.setFullscreen((current) => !current)}>{model.fullscreen ? '退出全屏' : '全屏'}</Button>
            </div>
          </header>

          <div className="flex min-h-11 shrink-0 items-end gap-1 overflow-x-auto border-b border-separator bg-surface-secondary/40 px-2 pt-1.5" role="tablist" aria-label="终端会话">
            {model.tabs.map((tab) => <div key={tab.id} role="tab" tabIndex={0} aria-selected={tab.id === model.activeId} onClick={() => model.activate(tab.id)} onKeyDown={(event) => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); model.activate(tab.id) } }} className={'flex h-9 max-w-56 shrink-0 cursor-pointer items-center gap-2 rounded-t-lg border border-b-0 px-3 text-xs font-medium transition-colors ' + (tab.id === model.activeId ? 'border-separator bg-surface text-foreground' : 'border-transparent text-muted hover:bg-surface-tertiary hover:text-foreground')}>
              <span className={'size-2 shrink-0 rounded-full ' + (tab.status === 'connected' ? 'bg-success' : tab.status === 'connecting' ? 'bg-warning' : 'bg-muted')} />
              <span className="truncate">{tab.title}</span>
              <button type="button" aria-label={'关闭 ' + tab.title} className="ml-1 grid size-5 shrink-0 place-items-center rounded hover:bg-surface-tertiary" onClick={(event) => { event.stopPropagation(); model.closeTab(tab.id) }}><X className="size-3" /></button>
            </div>)}
            {!model.tabs.length ? <span className="px-2 pb-2 text-xs text-muted">尚无打开的会话</span> : null}
          </div>

          <div className="relative min-h-[320px] flex-1 overflow-hidden" style={{ background: model.paneBg }}>
            {model.tabs.map((tab) => <TerminalPane key={tab.id} session={model.sessions.current.get(tab.id)} active={tab.id === model.activeId} background={model.paneBg} />)}
            {!model.tabs.length ? <div className="absolute inset-0 flex items-center justify-center bg-surface px-6"><EmptyState title="终端已就绪" description="选择左侧主机建立 SSH 会话，或使用顶部快速连接。面板所在服务器的本机 Shell 始终可用。" /></div> : null}
          </div>

          <div className="flex min-h-11 shrink-0 items-center gap-1.5 overflow-x-auto border-t border-separator px-3 py-1.5">
            <span className="mr-1 shrink-0 text-[11px] font-medium text-muted">快捷键</span>
            {model.keyItems.map((key) => <Button key={key.label} size="sm" type="ghost" className="shrink-0 font-mono text-xs" title={key.title} onClick={() => model.sendKey(key)}>{key.label}</Button>)}
            <span className="mx-1 h-5 w-px shrink-0 bg-separator" />
            <Button size="sm" type="ghost" icon={Settings} ariaLabel="自定义快捷键条" title="自定义快捷键条" onClick={model.openKeys} />
            <span className="ml-auto hidden shrink-0 text-[11px] text-muted xl:inline">Alt+1–9 切换会话 · 空闲 10 分钟提醒，15 分钟自动断开</span>
          </div>
        </section>
      </section>
      <Drawer open={model.dlgOpen} title={model.dlgTitle} width={680} onOpenChange={model.setDlgOpen} footer={<><Button type="text" onClick={() => model.setDlgOpen(false)}>取消</Button><Button type="primary" onClick={() => void model.dlgOk()}>{model.dlg.mode === 'quick' ? '连接' : '保存'}</Button></>}>
        <Panel title="连接信息" dense>
          <FormField label="类型"><RadioGroup label="连接类型" value={model.dlg.mode} onChange={(value) => model.updateDlg('mode', value as HostForm['mode'])} options={[{ value: 'quick', label: '临时连接（不保存）' }, { value: 'new', label: '保存为收藏' }, ...(model.dlg.mode === 'edit' ? [{ value: 'edit', label: '编辑收藏' }] : [])]} /></FormField>
          {model.dlg.mode !== 'quick' ? <FormField label="备注名"><Input value={model.dlg.name} onChange={(value) => model.updateDlg('name', value)} placeholder="如：生产 Web" /></FormField> : null}
          <FormField label="主机" required><Input value={model.dlg.host} onChange={(value) => model.updateDlg('host', value)} placeholder="IP 或域名" /></FormField>
          <FormField label="端口"><NumberField className="w-44" value={model.dlg.port} min={1} max={65535} onChange={(value) => model.updateDlg('port', value)} /></FormField>
          <FormField label="用户名" required><Input value={model.dlg.username} onChange={(value) => model.updateDlg('username', value)} placeholder="root" /></FormField>
        </Panel>
        <Panel title="认证" dense>
          <FormField label="认证方式"><RadioGroup label="认证方式" value={model.dlg.authType} onChange={(value) => model.updateDlg('authType', value as HostForm['authType'])} options={[{ value: 'password', label: '密码' }, { value: 'key', label: '私钥' }]} /></FormField>
          {model.dlg.authType === 'password' ? <FormField label="密码"><PasswordInput value={model.dlg.password} onChange={(value) => model.updateDlg('password', value)} placeholder={model.dlg.mode === 'edit' ? '留空表示不修改' : ''} /></FormField> : <>
            <FormField label="私钥" help="支持从本地选择私钥文件、粘贴 PEM 私钥、私钥链接（http(s):// 直链）或面板机路径（如 ~/.ssh/id_rsa），保存或连接时自动获取。">
              <FilePick size="sm" icon={Upload} ariaLabel="选择本地私钥文件" onSelect={model.pickKeyFile}>选择私钥文件…</FilePick>
              <TextAreaField value={model.dlg.privateKey} onChange={(value) => model.updateDlg('privateKey', value)} rows={4} className="mt-2 font-mono" placeholder="粘贴 PEM，或填私钥链接 / 面板机路径" />
            </FormField>
            <FormField label="私钥口令（可选）"><PasswordInput value={model.dlg.passphrase} onChange={(value) => model.updateDlg('passphrase', value)} /></FormField>
          </>}
          {model.dlg.mode === 'quick' ? <Alert tone="warn" title="临时连接">临时连接的凭据只在本次会话内存中使用，不落库、不保存。</Alert> : null}
        </Panel>
      </Drawer>

      <Dialog open={model.keysOpen} title="自定义快捷键条" okText="保存" onOpenChange={model.setKeysOpen} onOk={model.saveKeys}>
        <p className="text-sm text-muted">每行一个按钮，格式 <code className="font-mono">显示文本:发送内容</code>，支持 \t \e（Esc）等转义；留空发送内容则只显示不可发。</p>
        <TextAreaField value={model.keysDraft} onChange={model.setKeysDraft} rows={8} className="font-mono" />
      </Dialog>
    </main>
  )
}

function HostCard({ row, active, index, count, onConnect, onMove, onEdit, onRemove }: { row: HostRow; active: boolean; index?: number; count?: number; onConnect: (row: HostRow) => void; onMove?: (index: number, direction: number) => Promise<void>; onEdit?: (host: HostInfo) => void; onRemove?: (host: HostInfo) => Promise<void> }) {
  const HostIcon = row.__local ? Monitor : Server
  return <article className={'rounded-xl border p-2 transition-colors ' + (active ? 'border-accent/50 bg-accent-soft/60' : 'border-transparent bg-surface-secondary/50 hover:border-separator hover:bg-surface-secondary')}>
    <button type="button" className="flex w-full min-w-0 items-start gap-2.5 text-left" onClick={() => onConnect(row)}>
      <span className={'mt-0.5 grid size-8 shrink-0 place-items-center rounded-lg ' + (active ? 'bg-accent text-accent-foreground' : 'bg-surface text-muted')}><HostIcon className="size-4" /></span>
      <span className="min-w-0 flex-1"><span className="block truncate text-[13px] font-semibold text-foreground">{row.name || row.host}</span><span className="mt-0.5 block truncate font-mono text-[10px] text-muted">{row.__local ? '面板主机 · local PTY' : row.username + '@' + row.host + ':' + row.port}</span></span>
      <span className={'mt-1.5 size-2 shrink-0 rounded-full ' + (active ? 'bg-success' : 'bg-muted/50')} title={active ? '当前会话' : '未连接'} />
    </button>
    <div className="mt-2 flex items-center justify-between gap-1 pl-10">
      <span className="text-[10px] text-muted">{row.__local ? '无需 SSH 凭据' : row.auth_type === 'key' ? 'SSH 私钥' : 'SSH 密码'}</span>
      <div className="flex items-center gap-0.5">
        {!row.__local && index !== undefined && count !== undefined && onMove ? <><Button size="sm" type="ghost" className="size-6 min-w-0 px-0" icon={ArrowUp} ariaLabel={'上移 ' + (row.name || row.host)} disabled={index <= 0} onClick={() => void onMove(index, -1)} /><Button size="sm" type="ghost" className="size-6 min-w-0 px-0" icon={ArrowDown} ariaLabel={'下移 ' + (row.name || row.host)} disabled={index >= count - 1} onClick={() => void onMove(index, 1)} /></> : null}
        {!row.__local && onEdit ? <Button size="sm" type="ghost" className="h-6 px-1.5 text-[11px]" onClick={() => onEdit(row)}>编辑</Button> : null}
        {!row.__local && onRemove ? <Button size="sm" type="danger-ghost" className="h-6 px-1.5 text-[11px]" onClick={() => void onRemove(row)}>删除</Button> : null}
      </div>
    </div>
  </article>
}
function TerminalPane({ session, active, background }: { session?: TermTab; active: boolean; background: string }) {
  const element = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!session || !element.current) return
    let mounted = false
    const timer = window.setTimeout(() => {
      if (!element.current) return
      session.mount(element.current)
      mounted = session.mounted
      session.connect(session.pendingCred)
    }, 0)
    return () => { window.clearTimeout(timer); if (mounted) session.destroy() }
  }, [session])
  return <div ref={element} className="h-full w-full p-2" style={{ display: active ? 'block' : 'none', background }} />
}
