import { useMemo, type ReactNode } from 'react'
import { Cloud, Download, ExternalLink, KeyRound, Package, RefreshCw, Search, Settings } from 'lucide-react'
import {
  Alert, Button, DataTable, Dialog, Drawer, FormField, Input, PasswordInput, Segmented, SelectField, StatusPill,
  type DataTableColumn
} from '../../components/kit'
import { fmtBytes, fmtTime } from '../../utils'
import { toast } from '../../feedback'
import { searchKey, type DockerStoreModel } from './useDockerStoreModel'
import { Chip } from './bits'
import { WorkspacePanel } from './bits'

const MS_DOCS_URL = 'https://open.1ms.run/portal/docs/api/catalog-registries'

const fmtCompact = (n?: number | null) => {
  const v = Number(n || 0)
  if (v >= 1e9) return `${(v / 1e9).toFixed(1).replace(/\.0$/, '')}B`
  if (v >= 1e6) return `${(v / 1e6).toFixed(1).replace(/\.0$/, '')}M`
  if (v >= 1e3) return `${(v / 1e3).toFixed(1).replace(/\.0$/, '')}k`
  return String(v)
}

function categoryName(v: unknown): string {
  if (v && typeof v === 'object') {
    const o = v as Record<string, unknown>
    return String(o.name || o.slug || '').trim()
  }
  return String(v || '').trim()
}

function strList(value: unknown): string[] {
  if (Array.isArray(value)) return value.map(categoryName).filter(Boolean)
  if (typeof value === 'string' && value.trim()) {
    try {
      const parsed = JSON.parse(value)
      if (Array.isArray(parsed)) return parsed.map(categoryName).filter(Boolean)
    } catch { /* 非 JSON 字符串按逗号分隔 */ }
    return value.split(',').map((s) => s.trim()).filter(Boolean)
  }
  return []
}

function repoRef(row: any): string {
  return String(row?.full_name || (row?.namespace && row.namespace !== 'library' ? `${row.namespace}/${row.name}` : row?.name) || '')
}

function mirrorHostFor(model: DockerStoreModel, source: string): string {
  const found = model.catalogRegistries.find((r: any) => r.origin === source)
  if (found?.public_mirror_host) return found.public_mirror_host
  if (!source || source === 'docker.io') return 'docker.1ms.run'
  if (source === 'ghcr.io') return 'ghcr.1ms.run'
  return ''
}

function acceleratedRef(model: DockerStoreModel, fullName: string, source: string, tag = 'latest'): string {
  const host = mirrorHostFor(model, source)
  let rest = fullName.replace(/^https?:\/\//, '').replace(/^docker\.io\//, '')
  if (!source || source === 'docker.io') {
    if (!rest.includes('/')) rest = `library/${rest}`
  } else {
    rest = rest.replace(new RegExp(`^${source.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}/`), '')
  }
  return `${host ? `${host}/` : ''}${rest}:${tag}`
}

function renderInline(text: string): ReactNode[] {
  const parts = text.split(/(`[^`]+`|\*\*[^*]+\*\*|\[[^\]]+\]\(https?:\/\/[^)\s]+\))/g)
  return parts.filter(Boolean).map((part, i) => {
    if (part.startsWith('`') && part.endsWith('`')) {
      return <code key={i} className="rounded bg-surface-secondary px-1 py-0.5 font-mono text-xs">{part.slice(1, -1)}</code>
    }
    if (part.startsWith('**') && part.endsWith('**')) return <strong key={i}>{part.slice(2, -2)}</strong>
    const link = part.match(/^\[([^\]]+)\]\((https?:\/\/[^)\s]+)\)$/)
    if (link) {
      return <a key={i} href={link[2]} target="_blank" rel="noreferrer noopener" className="text-accent underline">{link[1]}</a>
    }
    return <span key={i}>{part}</span>
  })
}

// 纯 React 节点渲染 Markdown 子集，绝不走 dangerouslySetInnerHTML，避免 README 内嵌 HTML/XSS。
function MarkdownText({ text }: { text: string }) {
  const blocks = useMemo(() => {
    const out: ReactNode[] = []
    const lines = text.replace(/\r\n/g, '\n').split('\n')
    const state = { inCode: false, code: [] as string[], list: [] as string[] }
    const flushList = (key: string) => {
      if (!state.list.length) return
      const items = state.list
      out.push(
        <ul key={key} className="my-2 list-disc space-y-1 ps-5 text-sm leading-6 text-foreground/90">
          {items.map((item, idx) => <li key={idx}>{renderInline(item)}</li>)}
        </ul>
      )
      state.list = []
    }
    lines.forEach((line, idx) => {
      if (line.trimStart().startsWith('```')) {
        flushList(`ul-before-code-${idx}`)
        if (state.inCode) {
          out.push(
            <pre key={`code-${idx}`} className="my-3 overflow-x-auto rounded-xl bg-surface-secondary p-3.5 font-mono text-xs leading-5 text-foreground">
              {state.code.join('\n')}
            </pre>
          )
          state.inCode = false
          state.code = []
        } else {
          state.inCode = true
          state.code = []
        }
        return
      }
      if (state.inCode) {
        state.code.push(line)
        return
      }
      const heading = line.match(/^(#{1,4})\s+(.+)$/)
      if (heading) {
        flushList(`ul-before-h-${idx}`)
        out.push(
          <h4 key={`h-${idx}`} className="mb-2 mt-5 text-sm font-semibold text-foreground first:mt-0">
            {renderInline(heading[2])}
          </h4>
        )
        return
      }
      const bullet = line.match(/^\s*[-*+]\s+(.+)$/)
      if (bullet) {
        state.list.push(bullet[1])
        return
      }
      flushList(`ul-${idx}`)
      if (!line.trim()) return
      out.push(<p key={`p-${idx}`} className="my-1.5 text-sm leading-6 text-foreground/90">{renderInline(line)}</p>)
    })
    flushList('ul-tail')
    if (state.inCode && state.code.length) {
      out.push(<pre key="code-tail" className="my-3 overflow-x-auto rounded-xl bg-surface-secondary p-3.5 font-mono text-xs">{state.code.join('\n')}</pre>)
    }
    return out
  }, [text])

  return <div className="min-w-0">{blocks}</div>
}

export function CatalogSearchPanel({ model }: { model: DockerStoreModel }) {
  const sourceOptions = useMemo(() => [
    { value: '', label: '全部上游源' },
    ...model.catalogRegistries.map((r: any) => ({ value: String(r.origin), label: `${r.label || r.origin} (${r.origin})` }))
  ], [model.catalogRegistries])

  const columns: DataTableColumn<any>[] = [
    {
      key: 'name', header: '镜像仓库', cell: (row) => (
        <div className="flex min-w-0 items-start gap-3 py-0.5">
          <div className="flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-lg bg-surface-secondary text-muted">
            {row.logo_url
              ? <img src={row.logo_url} alt="" loading="lazy" className="size-full object-contain" onError={(e) => { e.currentTarget.style.display = 'none' }} />
              : <Package className="size-4" />}
          </div>
          <div className="min-w-0">
            <button
              type="button"
              className="block max-w-full truncate text-left font-mono text-sm font-semibold text-foreground hover:text-accent"
              onClick={() => void model.openCatalogDetail(row)}
            >
              {repoRef(row) || row.name}
            </button>
            <p className="mt-0.5 line-clamp-1 text-xs text-muted" title={row.description}>{row.description || '—'}</p>
            {strList(row.categories).length ? (
              <div className="mt-1 flex flex-wrap gap-1">
                {strList(row.categories).slice(0, 3).map((c) => <Chip key={c}>{c}</Chip>)}
              </div>
            ) : null}
          </div>
        </div>
      )
    },
    { key: 'source', header: '上游源', width: 125, cell: (row) => <span className="font-mono text-xs">{row.source || 'docker.io'}</span> },
    { key: 'pull_count', header: '拉取量', width: 100, align: 'end', cell: (row) => <span className="font-mono tabular-nums">{fmtCompact(row.pull_count)}</span> },
    { key: 'star_count', header: 'Stars', width: 90, align: 'end', cell: (row) => <span className="font-mono tabular-nums">{fmtCompact(row.star_count)}</span> },
    { key: 'storage_size', header: '体积', width: 100, align: 'end', cell: (row) => <span className="font-mono tabular-nums">{fmtBytes(Number(row.storage_size || 0))}</span> },
    { key: 'last_updated', header: '最近更新', width: 125, cell: (row) => <span className="text-xs text-muted">{fmtTime(row.last_updated)}</span> },
    {
      key: 'actions', header: '操作', width: 170, align: 'end', cell: (row) => (
        <div className="flex items-center justify-end gap-1.5">
          <Button size="sm" type="text" onClick={() => void model.openCatalogDetail(row)}>详情</Button>
          <Button
            size="sm"
            type="primary"
            disabled={!model.docker?.installed}
            loading={model.pulling === (repoRef(row) || row.name)}
            onClick={() => void model.pullImage(repoRef(row) || row.name, undefined, row.source)}
          >
            拉取
          </Button>
        </div>
      )
    }
  ]

  const totalPages = Math.max(1, Math.ceil(model.searchTotal / 20))
  const maxAllowedPage = model.catalogMode === 'client' ? Math.min(5, totalPages) : totalPages

  return (
    <WorkspacePanel
      title="线上镜像搜索"
      description="毫秒镜像（1ms.run）公开镜像目录：支持 9 大上游源检索、README 详情、版本 Tag 与加速拉取"
      icon={Cloud}
      flush
      actions={
        <>
          {model.catalogConfigured ? (
            <StatusPill label={model.catalogMode === 'server' ? 'Server 签名' : 'Client Key'} tone="ok" />
          ) : null}
          <Button size="sm" icon={Settings} onClick={model.openCatalogCredDlg}>凭证设置</Button>
        </>
      }
    >
      <div className="flex min-w-0 flex-col gap-3 border-b border-separator bg-surface-secondary/20 p-4">
        {model.catalogCfgLoaded && !model.catalogConfigured ? (
          <Alert tone="warn">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <span>
                1ms.run 目录接口需要开放平台应用凭证（需勾选 catalog:read 权限）。支持 Server 应用（AppKey + AppSecret 自动签名）或 Client 公开应用（仅 AppKey）。
              </span>
              <div className="flex items-center gap-2">
                <a href={MS_DOCS_URL} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-1 text-xs text-accent hover:underline">
                  接口文档 <ExternalLink className="size-3" />
                </a>
                <Button size="sm" type="primary" icon={KeyRound} onClick={model.openCatalogCredDlg}>配置凭证</Button>
              </div>
            </div>
          </Alert>
        ) : null}
        <div className="flex flex-wrap items-center gap-2">
          <Input
            value={model.searchTerm}
            onChange={model.setSearchTerm}
            placeholder="关键词，如 nginx / bitnami/redis（留空显示热门）"
            aria-label="搜索线上镜像"
            className="min-w-[240px] flex-1 sm:max-w-[360px]"
            onKeyDown={(event) => { if (event.key === 'Enter' && model.catalogConfigured) void model.doSearch(1) }}
          />
          <SelectField
            value={model.searchSource}
            onChange={(v) => {
              const source = String(v || '')
              model.setSearchSource(source)
              void model.doSearch(1, { source })
            }}
            options={sourceOptions}
            placeholder="全部上游源"
            className="w-[210px]"
            ariaLabel="上游镜像源筛选"
            disabled={!model.catalogConfigured}
          />
          <SelectField
            value={model.searchSort}
            onChange={(v) => {
              const sort = String(v || 'pull_count')
              model.setSearchSort(sort)
              void model.doSearch(1, { sort })
            }}
            options={[
              { value: 'pull_count', label: '按拉取量排序' },
              { value: 'star_count', label: '按 Stars 排序' },
              { value: 'last_updated', label: '按最近更新排序' }
            ]}
            className="w-[160px]"
            ariaLabel="排序方式"
            disabled={!model.catalogConfigured}
          />
          <Button type="primary" icon={Search} loading={model.searchLoading} disabled={!model.catalogConfigured} onClick={() => void model.doSearch(1)}>
            搜索
          </Button>
          {model.catalogConfigured ? (
            <Button icon={RefreshCw} onClick={() => void model.doSearch(model.searchPage)}>刷新</Button>
          ) : null}
        </div>
      </div>
      <div className="flex min-w-0 flex-col gap-3 p-4">
        <DataTable
          ariaLabel="1ms.run 线上镜像搜索"
          columns={columns}
          rows={model.searchRows}
          rowKey={searchKey}
          loading={model.searchLoading}
          emptyTitle={model.catalogConfigured ? '没有匹配的镜像仓库' : '配置毫秒镜像凭证后即可搜索公开镜像目录'}
          emptyDescription={model.catalogConfigured ? '换个关键词或切换上游源试试。' : '点击右上角「凭证设置」填入 1ms.run 开放平台 AppKey。'}
        />
        {model.searchTotal > 0 ? (
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted">
            <span>
              共 {model.searchTotal.toLocaleString()} 个仓库 · 第 {model.searchPage}/{maxAllowedPage} 页
              {model.catalogMode === 'client' ? '（Client 应用限前 5 页）' : ''}
            </span>
            <div className="flex items-center gap-2">
              <Button size="sm" disabled={model.searchPage <= 1 || model.searchLoading} onClick={() => void model.doSearch(model.searchPage - 1)}>上一页</Button>
              <Button
                size="sm"
                disabled={model.searchPage >= maxAllowedPage || model.searchLoading}
                onClick={() => void model.doSearch(model.searchPage + 1)}
              >
                下一页
              </Button>
            </div>
          </div>
        ) : null}
      </div>
    </WorkspacePanel>
  )
}

export function CatalogDetailDrawer({ model }: { model: DockerStoreModel }) {
  const row = model.catalogDetailRow
  const detail = model.catalogDetail || row || {}
  const source = String(detail.source || row?.source || 'docker.io')
  const fullName = repoRef(detail) || repoRef(row)
  const pullCmd = fullName ? `docker pull ${acceleratedRef(model, fullName, source, 'latest')}` : ''
  const categories = strList(detail.categories)

  const tagColumns: DataTableColumn<any>[] = [
    {
      key: 'tag_name', header: 'Tag', cell: (r) => (
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-mono text-xs font-semibold">{r.tag_name}</span>
          {r.tag_status && r.tag_status !== 'active' ? <StatusPill label={String(r.tag_status)} tone="warn" /> : null}
        </div>
      )
    },
    {
      key: 'images', header: '支持架构', cell: (r) => {
        const imgs = Array.isArray(r.images) ? r.images : []
        const labels = Array.from(new Set(imgs.map((i: any) => `${i.os || ''}/${i.architecture || ''}${i.variant ? `/${i.variant}` : ''}`).filter((s: string) => s.length > 1)))
        return <span className="font-mono text-xs text-muted">{labels.slice(0, 4).join(', ') || '—'}{labels.length > 4 ? ` 等 ${labels.length} 个` : ''}</span>
      }
    },
    { key: 'full_size', header: '压缩体积', width: 105, align: 'end', cell: (r) => <span className="font-mono tabular-nums">{fmtBytes(Number(r.full_size || 0))}</span> },
    { key: 'last_updated', header: '推送时间', width: 155, cell: (r) => <span className="text-xs text-muted">{fmtTime(r.last_updated)}</span> },
    {
      key: 'actions', header: '操作', width: 90, align: 'end', cell: (r) => (
        <Button
          size="sm"
          type="primary"
          disabled={!model.docker?.installed || !!model.pulling}
          onClick={() => void model.pullImage(fullName, String(r.tag_name || 'latest'), source)}
        >
          拉取
        </Button>
      )
    }
  ]

  const tagPages = Math.max(1, Math.ceil(model.tagTotal / 20))
  const maxTagPage = model.catalogMode === 'client' ? Math.min(5, tagPages) : tagPages

  return (
    <Drawer
      open={model.catalogDetailDlg}
      title={row ? `镜像详情 · ${repoRef(row) || row.name}` : '镜像详情'}
      width={920}
      onOpenChange={model.setCatalogDetailDlg}
    >
      {row ? (
        <>
          <div className="rounded-2xl border border-separator bg-surface-secondary/20 p-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <b className="font-mono text-base">{fullName}</b>
                  <Chip>{source}</Chip>
                  {categories.map((c) => <Chip key={c}>{c}</Chip>)}
                </div>
                <p className="mt-1.5 text-sm text-muted">{detail.description || row.description || '暂无简介'}</p>
              </div>
              <Button
                type="primary"
                icon={Download}
                disabled={!model.docker?.installed || !!model.pulling}
                onClick={() => void model.pullImage(fullName, undefined, source)}
              >
                拉取 latest
              </Button>
            </div>
            <div className="mt-3 grid grid-cols-2 gap-3 text-xs sm:grid-cols-4">
              <div><span className="text-muted">拉取量：</span><b className="font-mono">{fmtCompact(detail.pull_count)}</b></div>
              <div><span className="text-muted">Stars：</span><b className="font-mono">{fmtCompact(detail.star_count)}</b></div>
              <div><span className="text-muted">代表体积：</span><b className="font-mono">{fmtBytes(Number(detail.storage_size || 0))}</b></div>
              <div><span className="text-muted">最近更新：</span><b>{fmtTime(detail.last_updated)}</b></div>
            </div>
            {pullCmd ? (
              <div className="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-xl bg-surface px-3 py-2 font-mono text-xs">
                <code className="select-all break-all">{pullCmd}</code>
                <Button size="sm" type="text" onClick={() => { void navigator.clipboard.writeText(pullCmd); toast.success('已复制拉取命令') }}>复制</Button>
              </div>
            ) : null}
          </div>

          <div>
            <Segmented
              value={model.catalogDetailTab}
              onChange={model.setCatalogDetailTab}
              options={[
                { value: 'readme', label: '详情与 README' },
                { value: 'tags', label: model.tagTotal ? `版本 Tags (${model.tagTotal})` : '版本 Tags' }
              ]}
            />
          </div>

          {model.catalogDetailTab === 'readme' ? (
            model.catalogDetailLoading
              ? <div className="py-10 text-center text-sm text-muted">正在加载镜像详情…</div>
              : detail.full_description
                ? <MarkdownText text={String(detail.full_description)} />
                : <Alert tone="neutral">该仓库未提供 README 正文，可切换到「版本 Tags」查看可用版本与多架构清单。</Alert>
          ) : (
            <div className="flex min-w-0 flex-col gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <Input
                  value={model.tagQuery}
                  onChange={model.setTagQuery}
                  placeholder="按 Tag 过滤，如 alpine / 1.27"
                  aria-label="过滤镜像 Tag"
                  className="min-w-[200px] flex-1"
                  onKeyDown={(e) => { if (e.key === 'Enter') void model.searchCatalogTags(1) }}
                />
                <Button type="primary" size="sm" icon={Search} loading={model.tagLoading} onClick={() => void model.searchCatalogTags(1)}>筛选</Button>
              </div>
              <DataTable
                ariaLabel="镜像版本 Tag 列表"
                columns={tagColumns}
                rows={model.tagRows}
                rowKey={(r, i) => `${r.tag_name ?? i}`}
                loading={model.tagLoading}
                emptyTitle="没有匹配的 Tag"
                emptyDescription="试试更短的版本号关键词，或清空筛选条件。"
              />
              {model.tagTotal > 0 ? (
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted">
                  <span>
                    共 {model.tagTotal} 个 Tag · 第 {model.tagPage}/{maxTagPage} 页
                    {model.catalogMode === 'client' ? '（Client 应用限前 5 页，可用关键词定位旧版本）' : ''}
                  </span>
                  <div className="flex items-center gap-2">
                    <Button size="sm" disabled={model.tagPage <= 1 || model.tagLoading} onClick={() => void model.searchCatalogTags(model.tagPage - 1)}>上一页</Button>
                    <Button size="sm" disabled={model.tagPage >= maxTagPage || model.tagLoading} onClick={() => void model.searchCatalogTags(model.tagPage + 1)}>下一页</Button>
                  </div>
                </div>
              ) : null}
            </div>
          )}
        </>
      ) : null}
    </Drawer>
  )
}

export function CatalogCredDialog({ model }: { model: DockerStoreModel }) {
  const form = model.catalogCredForm
  const patch = (next: Partial<typeof form>) => model.setCatalogCredForm({ ...form, ...next })

  return (
    <Dialog
      open={model.catalogCredDlg}
      title="毫秒镜像（1ms.run）目录凭证"
      width={660}
      showFooter={false}
      onOpenChange={model.setCatalogCredDlg}
    >
      <div className="flex min-w-0 flex-col gap-4">
        <Alert tone="neutral">
          <div className="flex flex-col gap-1.5 text-xs leading-5">
            <span>面板已内置毫秒镜像公开 Client AppKey，无需配置即可搜索与拉取；下方填写自有凭证可覆盖内置 Key，点击「恢复内置 Key」随时还原。</span>
            <span>前往 1ms.run 开放平台控制台「应用与 Webhook」创建应用并勾选 <code className="font-mono">catalog:read</code> Scope（需已开通 Catalog 套件）：</span>
            <span>· <b>Server 机密应用</b>：填 AppKey + AppSecret，面板后端自动完成 HMAC-SHA256 签名（推荐，不限单 IP 15 RPM）。</span>
            <span>· <b>Client 公开应用</b>：只填 AppKey 即可；受单出口 IP 15 次/分钟、最多前 5 页、单页 ≤25 条的限制（面板已自动限制单页 20 条）。</span>
            <a href={MS_DOCS_URL} target="_blank" rel="noreferrer noopener" className="inline-flex w-fit items-center gap-1 text-accent hover:underline">
              查看官方对接文档 <ExternalLink className="size-3" />
            </a>
          </div>
        </Alert>

        <FormField label="AppKey（请求头 X-Open-Key）" required help={model.catalogAppKey && model.catalogMode ? `当前已配置 ${model.catalogMode === 'server' ? 'Server' : 'Client'} 凭证` : undefined}>
          <Input
            value={form.appKey}
            onChange={(v) => patch({ appKey: v })}
            placeholder="opk_..."
            aria-label="1ms AppKey"
          />
        </FormField>

        <FormField label="AppSecret（仅 Server 机密应用填写）" help="AppSecret 使用 AES-GCM 加密后保存在面板数据库中，接口不会回显明文。">
          <PasswordInput
            value={form.appSecret}
            onChange={(v) => patch({ appSecret: v })}
            placeholder={model.catalogMode === 'server' ? '已保存 Secret，留空则保持不变' : 'Client 公开应用可留空'}
            aria-label="1ms AppSecret"
          />
        </FormField>

        {model.catalogMode === 'server' ? (
          <label className="flex items-center gap-2 text-xs text-muted">
            <input
              type="checkbox"
              checked={form.clearSecret}
              onChange={(e) => patch({ clearSecret: e.target.checked })}
            />
            清除已保存的 AppSecret（切换为 Client 免签名模式）
          </label>
        ) : null}

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-separator pt-4">
          {model.catalogConfigured ? (
            <Button type="danger-ghost" disabled={model.catalogCredSaving} onClick={() => void model.clearCatalogCred()}>恢复内置 Key</Button>
          ) : <span />}
          <div className="flex items-center gap-2">
            <Button loading={model.catalogCredTesting} onClick={() => void model.testCatalogCred()}>测试连接</Button>
            <Button type="primary" loading={model.catalogCredSaving} onClick={() => void model.saveCatalogCred()}>保存</Button>
          </div>
        </div>
      </div>
    </Dialog>
  )
}
