import { useEffect, useRef, useState } from 'react'
import { Archive, ArrowLeft, ArrowRight, ChevronRight, ClipboardPaste, Copy, Download, Eye, FilePlus2, FolderPlus, Grid2X2, HardDrive, List, MoreHorizontal, PanelLeft, Pencil, Recycle, RefreshCw, Scissors, Search, Trash2, Upload } from 'lucide-react'
import { Alert, Button, DataTable, Descriptions, Dialog, Drawer, EmptyState, FormField, Input, PageHeader, SelectField, StatusPill, type DataTableColumn } from '../../components/kit'
import { FileIcon } from '../../components/files/FileIcon'
import { FileTree, type FileTreeHandle } from '../../components/files/FileTree'
import { RecyclePanel } from '../../components/files/RecyclePanel'
import { VscEditor } from '../../components/files/editor/VscEditor'
import { fmtBytes, fmtTime } from '../../utils'
import { MAX_EDIT_SIZE } from './file-utils'
import { useFilesModel } from './useFilesModel'
import type { FileRow } from './file-utils'

const actionButton = 'h-8 rounded-lg px-2.5 text-xs'

export default function FilesPage() {
  const model = useFilesModel()
  const tree = useRef<FileTreeHandle>(null)
  const uploadInput = useRef<HTMLInputElement>(null)
  const [sideOpen, setSideOpen] = useState(false)
  const [binOpen, setBinOpen] = useState(false)
  const [dragging, setDragging] = useState(false)
  const [editorMax, setEditorMax] = useState(false)
  const [editorW, setEditorW] = useState(() => Number(localStorage.getItem('fx_editor_w')) || Math.round(Math.min(760, Math.max(440, window.innerWidth * 0.38))))
  const split = useRef<HTMLDivElement>(null)
  const focusedRow = model.selection.length === 1 ? model.selection[0] : null

  const getMaxEditorWidth = () => {
    const containerWidth = split.current?.clientWidth || window.innerWidth
    const resizerWidth = split.current?.querySelector<HTMLElement>('[data-editor-resizer]')?.getBoundingClientRect().width || 0
    const gap = Number.parseFloat(split.current ? getComputedStyle(split.current).columnGap : '') || 0
    return Math.max(440, Math.floor(containerWidth - 560 - resizerWidth - gap * 2))
  }

  useEffect(() => { model.bindTreeRefresh(tree.current?.refresh || null) })
  useEffect(() => {
    const resize = () => {
      if (!model.tabs.length) return
      const max = getMaxEditorWidth()
      setEditorW((current) => Math.min(max, Math.max(440, current)))
    }
    window.addEventListener('resize', resize)
    return () => window.removeEventListener('resize', resize)
  }, [model.tabs.length])

  const startResize = (event: React.PointerEvent) => {
    const startX = event.clientX
    const startW = editorW
    let latestW = editorW
    const move = (next: PointerEvent) => {
      latestW = Math.round(Math.min(getMaxEditorWidth(), Math.max(440, startW + startX - next.clientX)))
      setEditorW(latestW)
    }
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      localStorage.setItem('fx_editor_w', String(latestW))
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    event.preventDefault()
  }

  const columns: DataTableColumn<FileRow>[] = [
    { key: 'select', header: <input type="checkbox" aria-label="全选" checked={model.allSelected} ref={(element) => { if (element) element.indeterminate = model.someSelected }} onChange={model.toggleAll} />, width: 40, align: 'center', cell: (row) => <input type="checkbox" aria-label={'选择 ' + row.name} checked={model.selectedPaths.has(row.path)} onChange={() => model.toggleRow(row)} /> },
    { key: 'name', header: '名称', width: 280, isRowHeader: true, cell: (row) => <button type="button" className="flex min-w-0 items-center gap-2.5 text-left" onClick={() => { if (row.is_dir) model.openRow(row); else model.clickRow(row, false) }} onDoubleClick={() => { if (!row.is_dir) model.openRow(row) }} onContextMenu={(event) => model.openRowMenu(event, row)}><FileIcon name={row.name} isDir={row.is_dir} link={row.link} /><span className={row.is_dir ? 'truncate font-medium' : 'truncate'}>{row.name}{row.is_dir ? '/' : ''}</span>{row.link ? <span className="rounded bg-surface-secondary px-1.5 py-0.5 text-[10px] text-muted">链接</span> : null}</button> },
    { key: 'size', header: '大小', width: 112, align: 'end', cell: (row) => <span className="font-mono text-xs tabular-nums text-muted">{row.is_dir ? '—' : fmtBytes(row.size)}</span> },
    { key: 'mtime', header: '修改时间', width: 176, cell: (row) => <span className="font-mono text-xs tabular-nums text-muted">{fmtTime(row.mtime)}</span> },
    { key: 'mode', header: '权限', width: 104, cell: (row) => <span className="font-mono text-xs text-muted">{row.mode}</span> },
    { key: 'actions', header: '', width: 48, align: 'end', cell: (row) => <button type="button" aria-label={row.name + ' 更多操作'} title="更多操作" className="grid size-7 place-items-center rounded-lg text-muted hover:bg-surface-secondary hover:text-foreground" onClick={(event) => model.openRowMenu({ clientX: event.clientX, clientY: event.clientY, preventDefault: () => {} }, row)}><MoreHorizontal className="size-4" /></button> }
  ]

  const menuGroups = model.menu.row ? [
    { label: '打开', items: [...(model.menu.row.is_dir ? [{ key: 'open', label: '打开目录' }] : [{ key: 'preview', label: '预览' }, ...(!model.menu.row.link && model.menu.row.size <= MAX_EDIT_SIZE ? [{ key: 'edit', label: '编辑' }] : []), ...(!model.menu.row.link ? [{ key: 'download', label: '下载' }] : [])])] },
    { label: '整理', items: [{ key: 'copy', label: '复制' }, { key: 'cut', label: '剪切' }, { key: 'rename', label: '重命名' }, ...(model.isArchive(model.menu.row.name) ? [{ key: 'unzip', label: '解压到当前目录' }] : []), { key: 'zip', label: '压缩为 .zip' }, { key: 'targz', label: '压缩为 .tar.gz' }, { key: 'props', label: '属性与权限' }] },
    { label: '危险操作', items: [{ key: 'del', label: '移入回收站' }] }
  ] : []

  const handleDrop = (event: React.DragEvent<HTMLElement>) => {
    event.preventDefault()
    setDragging(false)
    const files = Array.from(event.dataTransfer.files)
    if (files.length) void model.uploadFiles(files)
  }

  return (
    <main className={'flex min-h-0 min-w-0 flex-1 flex-col gap-3 overflow-hidden ' + (dragging ? 'outline-2 outline-accent outline-offset-2' : '')} onDragOver={(event) => { event.preventDefault(); setDragging(true) }} onDragLeave={(event) => { if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDragging(false) }} onDrop={handleDrop}>
      <PageHeader
        title={<span className="flex items-center gap-2"><span className="grid size-8 place-items-center rounded-xl bg-accent-soft text-accent"><HardDrive className="size-4" /></span>文件管理</span>}
        description="管理服务器文件、目录与编辑任务"
        actions={<div className="flex items-center gap-1.5"><Button size="sm" className={actionButton} icon={PanelLeft} onClick={() => setSideOpen(true)}>目录树</Button><Button size="sm" className={actionButton} icon={Search} onClick={() => model.setSearchDlg(true)}>全盘搜索</Button><Button size="sm" className={actionButton} icon={Recycle} onClick={() => setBinOpen(true)}>回收站</Button><Button size="sm" type="primary" className="h-8 rounded-lg px-3 text-xs" icon={Upload} onClick={() => uploadInput.current?.click()}>上传文件</Button></div>}
      />
      <input ref={uploadInput} type="file" multiple className="hidden" onChange={(event) => { const files = Array.from(event.target.files || []); if (files.length) void model.uploadFiles(files); event.target.value = '' }} />

      <div ref={split} className="flex min-h-0 min-w-0 flex-1 items-stretch gap-3 overflow-hidden">
        <section className="flex min-h-0 min-w-[560px] flex-1 flex-col overflow-hidden rounded-2xl border border-separator bg-surface shadow-[var(--card-shadow)]">
          <div className="flex min-h-12 shrink-0 items-center gap-2 border-b border-separator px-3">
            <div className="flex shrink-0 items-center gap-0.5"><Button size="sm" className="size-8 rounded-lg p-0" icon={ArrowLeft} ariaLabel="后退" disabled={model.navIndex <= 0} onClick={model.back} /><Button size="sm" className="size-8 rounded-lg p-0" icon={ArrowRight} ariaLabel="前进" disabled={model.navIndex >= model.navHistory.length - 1} onClick={model.forward} /></div>
            <div className="mx-1 h-5 w-px shrink-0 bg-separator" />
            {model.pathEditing ? <div className="flex min-w-0 flex-1 items-center gap-1.5"><Input autoFocus aria-label="目录路径" value={model.pathInput} onChange={model.setPathInput} onKeyDown={(event) => { if (event.key === 'Enter') void model.applyPath(); if (event.key === 'Escape') model.endPathEdit() }} className="h-8 min-w-0 flex-1 font-mono text-xs" /><Button size="sm" type="primary" className={actionButton} onClick={() => void model.applyPath()}>前往</Button><Button size="sm" className={actionButton} onClick={model.endPathEdit}>取消</Button></div> : <div className="flex min-w-0 flex-1 items-center gap-0.5 overflow-hidden text-xs">{model.isRoot ? <span className="rounded-md bg-surface-secondary px-2 py-1 font-medium text-foreground">根目录</span> : <><button type="button" className="shrink-0 rounded-md px-2 py-1 text-muted hover:bg-surface-secondary hover:text-foreground" onClick={() => void model.goPath('/')}>根目录</button>{model.crumbs.map((crumb, index) => <span key={crumb.path} className="flex min-w-0 shrink items-center gap-0.5"><ChevronRight className="size-3 shrink-0 text-muted/60" /><button type="button" title={crumb.path} className={'truncate rounded-md px-1.5 py-1 ' + (index === model.crumbs.length - 1 ? 'max-w-64 bg-surface-secondary font-medium text-foreground' : 'text-muted hover:bg-surface-secondary hover:text-foreground')} onClick={() => void model.goPath(crumb.path)}>{crumb.name}</button></span>)}</>}</div>}
            {!model.pathEditing ? <Button size="sm" className="size-8 shrink-0 rounded-lg p-0" title="编辑路径" ariaLabel="编辑路径" icon={Pencil} onClick={model.startPathEdit} /> : null}
            <Button size="sm" className="size-8 shrink-0 rounded-lg p-0" title="刷新目录" ariaLabel="刷新目录" icon={RefreshCw} onClick={() => void model.reload()} />
            <div className="mx-0.5 h-5 w-px shrink-0 bg-separator" />
            <div className="flex shrink-0 items-center rounded-lg bg-surface-secondary p-0.5"><button type="button" aria-label="列表视图" title="列表视图" onClick={() => model.setView('table')} className={'grid size-7 place-items-center rounded-md ' + (model.view === 'table' ? 'bg-surface text-foreground shadow-sm' : 'text-muted hover:text-foreground')}><List className="size-3.5" /></button><button type="button" aria-label="图标视图" title="图标视图" onClick={() => model.setView('grid')} className={'grid size-7 place-items-center rounded-md ' + (model.view === 'grid' ? 'bg-surface text-foreground shadow-sm' : 'text-muted hover:text-foreground')}><Grid2X2 className="size-3.5" /></button></div>
          </div>

          <div className="flex min-h-11 shrink-0 flex-wrap items-center gap-1.5 border-b border-separator bg-surface-secondary/30 px-3 py-1.5">
            <Button size="sm" className={actionButton} icon={FolderPlus} onClick={() => void model.mkdir()}>新建文件夹</Button><Button size="sm" className={actionButton} icon={FilePlus2} onClick={() => void model.newFile()}>新建文件</Button>
            <span className="mx-0.5 h-5 w-px bg-separator" />
            <Button size="sm" className={actionButton} icon={Copy} disabled={!model.selection.length} onClick={() => model.copySel(model.selection)}>复制</Button><Button size="sm" className={actionButton} icon={Scissors} disabled={!model.selection.length} onClick={() => model.cutSel(model.selection)}>剪切</Button><Button size="sm" className={actionButton} icon={ClipboardPaste} disabled={!model.clipboard} onClick={() => void model.paste()}>粘贴</Button>
            <span className="mx-0.5 h-5 w-px bg-separator" />
            <Button size="sm" className={actionButton} icon={Archive} disabled={!model.selection.length} onClick={() => void model.compress('zip')}>压缩</Button><Button size="sm" type="danger-ghost" className={actionButton} icon={Trash2} disabled={!model.selection.length} onClick={() => void model.delSelected()}>删除</Button>
            <div className="ml-auto flex min-w-0 items-center gap-2"><Input aria-label="筛选当前目录" value={model.keyword} onChange={model.setKeyword} placeholder="筛选此目录" className="h-8 w-40" /><SelectField ariaLabel="排序方式" className="w-28" value={model.sortKey} onChange={(value) => model.sortBy(String(value) as 'name' | 'size' | 'mtime')} options={[{ value: 'name', label: '按名称' }, { value: 'size', label: '按大小' }, { value: 'mtime', label: '按时间' }]} /><Button size="sm" className={actionButton} onClick={() => model.sortBy(model.sortKey)}>{model.sortAsc ? '升序' : '降序'}</Button></div>
          </div>

          {model.selection.length || model.clipboard ? <div className="flex min-h-9 shrink-0 items-center gap-2 border-b border-separator px-3 text-[11px]">
            {model.selection.length ? <><span className="rounded-md bg-accent-soft px-2 py-1 font-medium text-accent">已选 {model.selection.length} 项</span><span className="text-muted">{fmtBytes(model.selectedSize)}</span>{focusedRow ? <><span className="text-muted">·</span><span className="min-w-0 truncate font-medium" title={focusedRow.path}>{focusedRow.name}</span>{!focusedRow.is_dir ? <><Button size="sm" className="ml-auto h-7 rounded-md px-2 text-[11px]" icon={Eye} onClick={() => void model.preview(focusedRow)}>预览</Button>{!focusedRow.link && focusedRow.size <= MAX_EDIT_SIZE ? <Button size="sm" className="h-7 rounded-md px-2 text-[11px]" icon={Pencil} onClick={() => void model.openTab(focusedRow.path)}>编辑</Button> : null}<Button size="sm" className="h-7 rounded-md px-2 text-[11px]" icon={Download} onClick={() => model.download(focusedRow)}>下载</Button></> : null}</> : null}</> : null}
            {model.clipboard ? <span className={(model.selection.length ? 'ml-2 border-l border-separator pl-2 ' : '') + 'text-accent'}>{model.clipboard.mode === 'copy' ? '复制' : '剪切'}队列 · {model.clipboard.items.length} 项</span> : null}
          </div> : null}

          {model.uploads.length ? <div className="max-h-28 shrink-0 overflow-auto border-b border-separator bg-surface-secondary/20 px-3 py-2"><div className="mb-1.5 flex items-center justify-between"><span className="text-[10px] font-semibold uppercase tracking-wide text-muted">上传任务</span><span className="text-[10px] text-muted">{model.uploads.filter((task) => task.status === 'running').length} 进行中</span></div><div className="flex flex-col gap-1.5">{model.uploads.map((task) => { const percent = task.size ? Math.min(100, Math.round(task.loaded / task.size * 100)) : task.status === 'done' ? 100 : 0; return <div key={task.id} className="flex items-center gap-2 text-[11px]"><span className="w-36 truncate">{task.name}</span><div className="h-1.5 min-w-12 flex-1 overflow-hidden rounded-full bg-surface-tertiary"><div className={'h-full transition-[width] ' + (task.status === 'error' ? 'bg-danger' : 'bg-accent')} style={{ width: percent + '%' }} /></div><StatusPill label={task.status === 'done' ? '完成' : task.status === 'error' ? task.error || '失败' : percent + '%'} tone={task.status === 'done' ? 'ok' : task.status === 'error' ? 'danger' : 'info'} /></div> })}</div></div> : null}

          <div className="flex min-h-0 flex-1 overflow-hidden">
            <div className="min-h-0 min-w-0 flex-1 overflow-auto p-2.5">
              {model.view === 'table' ? <DataTable columns={columns} rows={model.visibleItems} rowKey={(row) => row.path} loading={model.loading} emptyTitle={model.keyword ? '没有匹配文件' : '此目录为空'} emptyDescription={model.keyword ? '试试其他名称或清除筛选条件。' : '上传文件，或在这里创建一个新文件夹。'} ariaLabel="当前目录文件列表" /> : <div className="grid grid-cols-5 gap-2.5 2xl:grid-cols-6">{model.visibleItems.map((row) => <button type="button" key={row.path} title={row.path} onClick={() => { if (row.is_dir) model.openRow(row); else model.clickRow(row, false) }} onDoubleClick={() => { if (!row.is_dir) model.openRow(row) }} onContextMenu={(event) => model.openRowMenu(event, row)} className={'group flex min-w-0 flex-col items-center gap-2 rounded-xl border p-3 text-center transition-colors ' + (model.selectedPaths.has(row.path) ? 'border-accent/50 bg-accent-soft' : 'border-transparent hover:border-separator hover:bg-surface-secondary')}><FileIcon name={row.name} isDir={row.is_dir} link={row.link} size="lg" /><span className="w-full truncate text-xs font-medium">{row.name}{row.is_dir ? '/' : ''}</span><span className="text-[10px] text-muted">{row.is_dir ? '文件夹' : fmtBytes(row.size)}</span></button>)}{!model.visibleItems.length && !model.loading ? <div className="col-span-full py-10"><EmptyState title={model.keyword ? '没有匹配文件' : '此目录为空'} compact /></div> : null}</div>}
            </div>

            {focusedRow && !model.tabs.length ? <aside className="flex w-[248px] shrink-0 flex-col border-l border-separator bg-surface-secondary/20">
              <div className="border-b border-separator px-3.5 py-3"><div className="flex items-center gap-2"><FileIcon name={focusedRow.name} isDir={focusedRow.is_dir} link={focusedRow.link} size="lg" /><div className="min-w-0"><p className="truncate text-xs font-semibold" title={focusedRow.name}>{focusedRow.name}</p><p className="mt-0.5 text-[10px] text-muted">{focusedRow.is_dir ? '文件夹' : focusedRow.link ? '链接文件' : '文件'}</p></div></div></div>
              <div className="flex flex-wrap gap-1.5 border-b border-separator px-3 py-2"><Button size="sm" className="h-7 rounded-md px-2 text-[11px]" icon={focusedRow.is_dir ? HardDrive : Eye} onClick={() => focusedRow.is_dir ? model.openRow(focusedRow) : void model.preview(focusedRow)}>{focusedRow.is_dir ? '打开' : '预览'}</Button>{!focusedRow.is_dir && !focusedRow.link && focusedRow.size <= MAX_EDIT_SIZE ? <Button size="sm" className="h-7 rounded-md px-2 text-[11px]" icon={Pencil} onClick={() => void model.openTab(focusedRow.path)}>编辑</Button> : null}<button type="button" className="inline-flex h-7 items-center gap-1 rounded-md px-2 text-[11px] text-muted hover:bg-surface-secondary hover:text-foreground" onClick={(event) => model.openRowMenu({ clientX: event.currentTarget.getBoundingClientRect().right - 180, clientY: event.currentTarget.getBoundingClientRect().bottom, preventDefault: () => {} }, focusedRow)}><MoreHorizontal className="size-3.5" />更多</button></div>
              <div className="min-h-0 flex-1 overflow-auto p-3"><p className="mb-2 text-[10px] font-semibold uppercase tracking-wide text-muted">详细信息</p><dl className="flex flex-col gap-2.5 text-[11px]"><div><dt className="text-muted">位置</dt><dd className="mt-0.5 break-all font-mono leading-4" title={focusedRow.path}>{focusedRow.path}</dd></div><div className="flex justify-between gap-2"><dt className="text-muted">大小</dt><dd className="font-mono tabular-nums">{focusedRow.is_dir ? '—' : fmtBytes(focusedRow.size)}</dd></div><div className="flex justify-between gap-2"><dt className="text-muted">修改时间</dt><dd className="text-right font-mono tabular-nums">{fmtTime(focusedRow.mtime)}</dd></div><div className="flex justify-between gap-2"><dt className="text-muted">权限</dt><dd className="font-mono">{focusedRow.mode}</dd></div></dl></div>
              <div className="flex gap-1.5 border-t border-separator p-2"><Button size="sm" className="h-7 flex-1 rounded-md text-[11px]" icon={Pencil} onClick={() => void model.rename(focusedRow)}>重命名</Button><Button size="sm" className="h-7 flex-1 rounded-md text-[11px]" onClick={() => model.openProps(focusedRow)}>权限设置</Button></div>
            </aside> : null}
          </div>

          <footer className="flex h-8 shrink-0 items-center justify-between border-t border-separator bg-surface-secondary/20 px-3 text-[10px] text-muted"><span>{model.loading ? '正在读取目录…' : model.visibleItems.length + (model.keyword ? ' / ' + model.items.length : '') + ' 项'}</span><span className="truncate pl-4 font-mono" title={model.path}>{model.path}</span></footer>
        </section>

        {model.tabs.length ? <><div data-editor-resizer className="hidden h-full w-1 shrink-0 cursor-col-resize rounded-full bg-separator transition-colors hover:bg-accent lg:block" title="拖动调整编辑器宽度" onPointerDown={startResize} /><section className="hidden h-full min-w-0 shrink-0 lg:block" style={{ width: editorW }}><VscEditor tabs={model.tabs} activePath={model.activePath} saving={model.editSaving} entries={model.dirEntries} maximized={editorMax} onChange={model.changeEditor} onSave={(target) => void model.saveTab(target)} onSaveAll={() => void model.saveAll()} onClose={(target) => void model.closeTab(target)} onCloseAll={() => void model.closeAll()} onActivate={model.setActivePath} onOpen={(target) => void model.openTab(target)} onToggleMax={() => setEditorMax((current) => !current)} /></section></> : null}
      </div>

      <Drawer open={sideOpen} title="目录树" width={360} onOpenChange={setSideOpen}>
        <div className="flex items-center justify-between rounded-xl bg-surface-secondary/60 px-3 py-2.5">
          <button type="button" onClick={() => { setSideOpen(false); void model.goPath('/') }} className="min-w-0 text-left">
            <span className="block text-xs font-semibold">全部文件</span>
            <span className="mt-0.5 block truncate font-mono text-[10px] text-muted" title={model.path}>{model.path}</span>
          </button>
          <button type="button" aria-label="刷新目录树" title="刷新目录树" className="grid size-8 shrink-0 place-items-center rounded-lg text-muted hover:bg-surface hover:text-foreground" onClick={() => void tree.current?.refresh()}><RefreshCw className="size-3.5" /></button>
        </div>
        <div className="flex items-center justify-between px-1 text-[10px] font-semibold uppercase tracking-wide text-muted"><span>服务器目录</span><span className="font-mono font-normal normal-case">{model.items.length} 项</span></div>
        <FileTree ref={tree} path={model.path} onSelect={(target) => { setSideOpen(false); void model.goPath(target) }} />
        {model.clipboard ? <div className="rounded-xl border border-accent/20 bg-accent-soft px-3 py-2.5"><div className="flex items-center gap-2 text-[11px] text-accent"><ClipboardPaste className="size-3.5" /><span className="min-w-0 flex-1 truncate">{model.clipboard.mode === 'copy' ? '已复制' : '已剪切'} {model.clipboard.items.length} 项</span><button type="button" className="font-semibold hover:underline" onClick={() => void model.paste()}>粘贴</button></div></div> : null}
      </Drawer>
      <Drawer open={model.searchDlg} title="全盘搜索" width={820} onOpenChange={model.setSearchDlg}><div className="flex flex-wrap items-end gap-2"><FormField label="关键字"><Input value={model.searchQ} onChange={model.setSearchQ} placeholder="文件名" onKeyDown={(event) => { if (event.key === 'Enter') void model.runSearch() }} /></FormField><label className="flex items-center gap-2 pb-2 text-sm"><input type="checkbox" checked={model.searchDirs} onChange={(event) => model.setSearchDirs(event.target.checked)} />包含目录</label><Button type="primary" loading={model.searchLoading} onClick={() => void model.runSearch()}>搜索</Button></div>{model.searchInfo ? <p className="text-xs text-muted">扫描 {model.searchInfo.scanned} 项 · {model.searchInfo.elapsed_ms}ms{model.searchInfo.truncated ? ' · 结果已截断' : ''}</p> : null}<DataTable columns={[{ key: 'name', header: '名称', cell: (row) => <span className="font-medium">{row.name}{row.is_dir ? '/' : ''}</span> }, { key: 'path', header: '路径', cell: (row) => <span className="font-mono text-xs text-muted">{row.path}</span> }, { key: 'actions', header: '操作', align: 'end', cell: (row) => <div className="flex justify-end gap-1"><Button size="sm" type="text" onClick={() => void model.locateResult(row)}>定位</Button>{!row.is_dir ? <Button size="sm" type="text" onClick={() => { model.setSearchDlg(false); void model.openTab(row.path) }}>编辑</Button> : null}</div> }]} rows={model.searchItems} rowKey={(row) => row.path} loading={model.searchLoading} emptyTitle={model.searchQ ? '没有匹配结果' : '输入关键字开始搜索'} ariaLabel="搜索结果" /></Drawer>

      <Dialog open={model.previewDlg} title={model.previewRow?.name || '预览'} width={860} showFooter={false} onOpenChange={model.setPreviewDlg}>{model.previewLoading ? <p className="text-sm text-muted">正在加载预览…</p> : model.previewError ? <Alert tone="danger">{model.previewError}</Alert> : model.previewUrl ? <img src={model.previewUrl} alt={model.previewRow?.name || ''} className="max-h-[65vh] w-full rounded-lg bg-white object-contain" /> : <pre className="max-h-[65vh] overflow-auto rounded-lg bg-surface-secondary p-3 font-mono text-xs text-foreground">{model.previewText}</pre>}{model.previewRow && !model.previewRow.link && model.previewRow.size <= MAX_EDIT_SIZE ? <div className="flex justify-end"><Button size="sm" onClick={model.editFromPreview}>在编辑器中打开</Button></div> : null}</Dialog>

      <Dialog open={model.propDlg} title={'属性与权限 · ' + (model.propRow?.name || '')} width={560} okText="保存" confirmLoading={model.propSaving} onOpenChange={model.setPropDlg} onOk={() => void model.saveMode()}>{model.propRow ? <Descriptions columns={1} items={[{ label: '路径', value: <span className="font-mono text-xs">{model.propRow.path}</span> }, { label: '类型', value: model.propRow.is_dir ? '目录' : model.propRow.link ? '链接' : '文件' }, { label: '大小', value: fmtBytes(model.propRow.size) }, { label: '修改时间', value: fmtTime(model.propRow.mtime) }, { label: '当前权限', value: <span className="font-mono">{model.propRow.mode}</span> }]} /> : null}<FormField label="八进制权限" error={model.propError}><Input value={model.propMode} onChange={model.setPropMode} className="font-mono" placeholder="644" /></FormField></Dialog>
      <RecyclePanel open={binOpen} onOpenChange={setBinOpen} onChanged={() => void model.reload()} />

      {model.menu.open && model.menu.row ? <div className="fixed z-50 w-56 rounded-xl border border-separator bg-surface p-1 shadow-[var(--card-shadow)]" style={{ left: model.menu.x, top: model.menu.y }} onClick={(event) => event.stopPropagation()}>{menuGroups.map((group) => <div key={group.label} className="border-b border-separator py-1 last:border-0"><p className="px-2 py-1 text-[10px] uppercase tracking-wide text-muted">{group.label}</p>{group.items.map((item) => <button type="button" key={item.key} className={'block w-full rounded-lg px-2 py-1.5 text-left text-xs hover:bg-surface-secondary ' + (item.key === 'del' ? 'text-danger' : 'text-foreground')} onClick={() => model.runMenu(item.key)}>{item.label}</button>)}</div>)}</div> : null}
      {dragging ? <div className="pointer-events-none fixed inset-0 z-40 grid place-items-center bg-accent/10"><div className="rounded-2xl border border-accent bg-surface px-7 py-5 text-sm font-semibold text-accent shadow-[var(--card-shadow)]"><Upload className="mr-2 inline size-4" />释放以上传到 {model.path}</div></div> : null}
    </main>
  )
}
