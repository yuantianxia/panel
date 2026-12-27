import {
  Box, Cloud, Coins, Download, Folder, Gauge, HardDrive, History, Link2, Monitor, MoreHorizontal,
  Package, Plus, RefreshCw, Save, ScrollText, Search, Server, Settings, SquareTerminal, Store, Trash2
} from 'lucide-react'
import {
  Alert, Button, CardPager, DataTable, DropdownMenu, EmptyState, FormField, Input, PageHeader, PasswordInput,
  Segmented, StatCard, StatusPill, TextAreaField, useCardPager, type DataTableColumn, type DropdownMenuItem
} from '../../components/kit'
import { fmtTime } from '../../utils'
import {
  appKey, imgKey, presetKeys, searchKey, sourceOptions, mirrorPresets, statKey, stateLabel, stateTone,
  topoTone, useDockerStoreModel, type DockerStoreModel
} from './useDockerStoreModel'
import { Chip, TemplateAvatar, WorkspacePanel } from './bits'
import DeployDrawer from './DeployDrawer'
import ContainerDetailDrawer from './ContainerDetailDrawer'
import {
  BackupDialog, ComposeDialog, CredDialog, CredEditDialog, CustomDialog, HistoryDialog, LogDialog,
  NetDialog, NetMembersDialog, PullDialog, UpdateDialog, VolDetailDialog
} from './dialogs'

/* ================= 应用商店 ================= */
function AppsTab({ model }: { model: DockerStoreModel }) {
  // 卡片网格前端分页：一页 18 个；关键词/来源筛选变化时回第 1 页
  const tplPager = useCardPager(model.filteredTemplates.length)
  return (
    <WorkspacePanel
      title="容器模板"
      description="预设账号密码一键部署，部署时可为镜像选择加速源。"
      icon={Store}
      flush
      actions={
        <Button size="md" type="primary" icon={Plus} disabled={!model.docker.installed || !model.docker.compose} onClick={model.openCustom}>
          自定义 Compose
        </Button>
      }
    >
      {model.filteredTemplates.length ? (
        <>
          <div className="flex flex-wrap items-center justify-between gap-4 border-b border-separator bg-surface-secondary/20 px-5 py-4">
            <div className="relative min-w-[280px] flex-1">
              <Input
                value={model.keyword}
                onChange={(value) => { model.setKeyword(value); tplPager.reset() }}
                placeholder="按名称、镜像或用途搜索"
                aria-label="搜索容器模板"
                className="w-full ps-9"
              />
              <Search className="pointer-events-none absolute start-3 top-1/2 size-4 -translate-y-1/2 text-muted" />
            </div>
            <Segmented
              value={model.sourceFilter}
              onChange={(value) => { model.setSourceFilter(value as 'all' | 'builtin' | 'remote'); tplPager.reset() }}
              options={sourceOptions}
            />
            <span className="text-sm tabular-nums text-muted">显示 {model.filteredTemplates.length} 个模板</span>
          </div>
          <div className="grid gap-4 p-5 [grid-template-columns:repeat(auto-fill,minmax(320px,1fr))]">
            {tplPager.slice(model.filteredTemplates).map((t: any) => (
              <article key={t.key} className="group flex min-w-0 flex-col overflow-hidden rounded-2xl border border-separator bg-surface transition duration-200 hover:-translate-y-0.5 hover:border-accent/30 hover:shadow-[var(--card-shadow)]">
                <div className="flex min-w-0 flex-1 flex-col p-4">
                  <div className="flex min-w-0 items-start gap-3">
                    <TemplateAvatar text={t.name || '?'} />
                    <div className="min-w-0 flex-1 pt-0.5">
                      <div className="flex min-w-0 items-center gap-2">
                        <h3 className="truncate text-base font-semibold text-foreground">{t.name}</h3>
                        {t.version ? <Chip>{`v${t.version}`}</Chip> : null}
                      </div>
                      <span className="mt-1 block truncate font-mono text-xs text-muted">{t.key}</span>
                    </div>
                  </div>
                  <p className="mt-4 line-clamp-3 min-h-[3.75rem] text-[13px] leading-5 text-muted">{t.desc}</p>
                </div>
                <footer className="flex items-center justify-between gap-3 border-t border-separator bg-surface-secondary/20 px-4 py-3">
                  <StatusPill label={t.source === 'remote' ? '第三方模板' : '官方内置'} tone={t.source === 'remote' ? 'warn' : 'neutral'} />
                  <Button
                    type="primary"
                    size="md"
                    disabled={!model.docker.installed || !model.docker.compose}
                    onClick={() => model.openInstall(t)}
                  >
                    部署模板
                  </Button>
                </footer>
              </article>
            ))}
          </div>
          <div className="border-t border-separator px-5 py-4">
            <CardPager pager={tplPager} />
          </div>
        </>
      ) : (
        <EmptyState compact title="没有匹配的模板" description="试试更换关键词，或把来源筛选切回「全部」。" />
      )}
    </WorkspacePanel>
  )
}

/* ================= 总览 ================= */
function OverviewTab({ model }: { model: DockerStoreModel }) {
  const statsColumns: DataTableColumn<any>[] = [
    { key: 'Name', header: '容器', cell: (row) => <b>{row.Name}</b> },
    { key: 'CPUPerc', header: 'CPU', width: 100, align: 'end', cell: (row) => <span className="font-mono tabular-nums">{row.CPUPerc}</span> },
    { key: 'MemUsage', header: '内存', width: 170, cell: (row) => <span className="font-mono tabular-nums">{row.MemUsage} / {row.MemPerc}</span> },
    { key: 'NetIO', header: '网络 I/O', cell: (row) => <span className="font-mono tabular-nums">{row.NetIO}</span> },
    { key: 'BlockIO', header: '磁盘 I/O', cell: (row) => <span className="font-mono tabular-nums">{row.BlockIO}</span> }
  ]

  if (model.overview && model.overview.installed === false) {
    return <EmptyState compact title="Docker 未安装" description="到「应用商店」一键安装 Docker 后使用全部功能。" />
  }
  return (
    <div className="flex min-w-0 flex-col gap-4">
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <StatCard title="运行中容器" value={model.overview?.running ?? '-'} tone="success" icon={Box} />
        <StatCard title="已停止容器" value={model.overview?.stopped ?? '-'} icon={Package} />
        <StatCard title="本地镜像" value={model.overview?.images ?? '-'} icon={Coins} />
        <StatCard title="服务器版本" value={model.srvVersion} icon={Server} />
        <StatCard title="存储驱动" value={model.overview?.info?.Driver || '-'} icon={ScrollText} />
        <StatCard title="容器根目录" value={model.overview?.info?.DockerRootDir || '-'} icon={Folder} />
      </div>

      <WorkspacePanel
        title="容器资源快照"
        description="docker stats 实时采样"
        icon={Gauge}
        flush
        actions={<Button size="sm" icon={RefreshCw} loading={model.ovLoading} onClick={() => void model.loadOverview()}>刷新</Button>}
      >
        <DataTable
          ariaLabel="容器资源快照"
          columns={statsColumns}
          rows={model.statsRows}
          rowKey={statKey}
          loading={model.ovLoading}
          emptyTitle="暂无采样数据"
          emptyDescription="容器全部停止时没有实时资源占用。"
        />
      </WorkspacePanel>

      <WorkspacePanel
        title="容器拓扑"
        description="compose 依赖关系"
        icon={Store}
        actions={<span className="text-xs text-muted">共 {model.topology.length} 个编排项目</span>}
      >
        {model.topology.length ? (
          <div className="flex flex-col gap-3">
            {model.topology.map((g: any) => (
              <div key={g.app} className="overflow-hidden rounded-lg border border-separator">
                <div className="flex items-center gap-2 border-b border-separator bg-surface-secondary px-3 py-2">
                  <b className="truncate">{g.app}</b>
                  <span className="truncate font-mono text-xs text-muted">{g.app_key}</span>
                  <span className="flex-1" />
                  <StatusPill label={`${g.containers.length} 个容器`} />
                </div>
                <div className="px-3">
                  {g.containers.map((c: any) => (
                    <div key={c.name} className="flex min-w-0 items-center gap-2 border-b border-dashed border-separator py-1.5 last:border-b-0">
                      <StatusPill label={stateLabel(c.state)} tone={topoTone(c.state)} />
                      <b className="truncate font-mono text-sm tabular-nums">{c.name}</b>
                      <span className="min-w-0 flex-1 truncate font-mono text-sm text-muted tabular-nums">{c.image}</span>
                      {c.depends && c.depends.length ? (
                        <span className="text-xs text-muted">→ 依赖 {c.depends.join(', ')}</span>
                      ) : null}
                    </div>
                  ))}
                </div>
              </div>
            ))}
          </div>
        ) : (
          <EmptyState compact title="没有编排项目" description="在「应用商店」部署模板后这里会出现依赖关系。" />
        )}
      </WorkspacePanel>
    </div>
  )
}

/* ================= 容器 ================= */
function ContainersTab({ model }: { model: DockerStoreModel }) {
  const columns: DataTableColumn<any>[] = [
    {
      key: 'Names', header: '名称', cell: (row) => (
        <button
          type="button"
          className="cursor-pointer text-start font-semibold text-accent hover:underline"
          onClick={() => void model.openCtDetail(row)}
        >
          {row.Names}
        </button>
      )
    },
    { key: 'Image', header: '镜像', cell: (row) => <span className="font-mono">{row.Image}</span> },
    {
      key: 'State', header: '状态', width: 110, cell: (row) => (
        <StatusPill label={stateLabel(row.State)} tone={stateTone(row.State)} />
      )
    },
    {
      key: 'Ports', header: '端口（站点入口）', cell: (row) => (
        <span className="block truncate font-mono" title={row.Ports || '-'}>{row.Ports || '-'}</span>
      )
    },
    {
      key: 'actions', header: '操作', width: 270, align: 'end', cell: (row) => {
        const items: DropdownMenuItem[] = []
        if (row.State === 'running') {
          items.push({ id: 'term', label: <span className="flex items-center gap-2"><SquareTerminal className="size-3.5" />容器终端</span> })
        }
        items.push({ id: 'download', label: <span className="flex items-center gap-2"><Download className="size-3.5" />下载全量日志</span> })
        items.push({ id: 'remove', variant: 'danger', label: <span className="flex items-center gap-2"><Trash2 className="size-3.5" />删除容器</span> })
        return (
          <div className="flex items-center justify-end gap-1">
            <Button type="text" size="sm" onClick={() => void model.openCtDetail(row)}>详情</Button>
            {row.State !== 'running'
              ? <Button type="text" size="sm" onClick={() => void model.ctAct(row, 'start')}>启动</Button>
              : <Button type="text" size="sm" onClick={() => void model.ctAct(row, 'stop')}>停止</Button>}
            <Button type="text" size="sm" onClick={() => void model.ctAct(row, 'restart')}>重启</Button>
            <Button type="text" size="sm" onClick={() => void model.ctLogs(row)}>日志</Button>
            <DropdownMenu
              trigger={<><MoreHorizontal className="size-4" /><span className="sr-only">更多操作</span></>}
              items={items}
              onAction={(id) => model.onCtMore(id, row)}
            />
          </div>
        )
      }
    }
  ]

  return (
    <WorkspacePanel
      title="容器列表"
      description="全量容器：启停/重启/终端/日志/删除；发布端口的容器即建站类应用"
      icon={Box}
      flush
      actions={<Button size="sm" icon={RefreshCw} loading={model.ctLoading} onClick={() => void model.loadContainers()}>刷新</Button>}
    >
      {model.containers && model.containers.installed === false ? (
        <EmptyState compact title="Docker 未安装" description="先安装 Docker。" />
      ) : (
        <div className="flex min-w-0 flex-col gap-4 pt-4">
          <DataTable
            ariaLabel="容器列表"
            columns={columns}
            rows={model.ctRows}
            rowKey={(row) => String(row.Names)}
            loading={model.ctLoading}
            emptyTitle="没有容器"
            emptyDescription="先部署 Compose 应用或 docker run。"
          />
          <div className="px-4 pb-4">
            <Alert tone="neutral">
              如需域名与 HTTPS，可在「网站」模块为容器端口创建反向代理站点；也可在容器详情里直接创建。
            </Alert>
          </div>
        </div>
      )}
    </WorkspacePanel>
  )
}

/* ================= 镜像 ================= */
function ImagesTab({ model }: { model: DockerStoreModel }) {
  const imgColumns: DataTableColumn<any>[] = [
    { key: 'Repository', header: '仓库', cell: (row) => <span className="font-mono">{row.Repository}</span> },
    { key: 'Tag', header: '标签', width: 130, cell: (row) => <span className="font-mono">{row.Tag}</span> },
    { key: 'Size', header: '大小', width: 110, align: 'end', cell: (row) => <span className="font-mono tabular-nums">{row.Size}</span> },
    { key: 'CreatedSince', header: '创建于', width: 150, cell: (row) => row.CreatedSince }
  ]
  const searchColumns: DataTableColumn<any>[] = [
    {
      key: 'name', header: '镜像', cell: (row) => (
        <div className="min-w-0">
          <b className="font-mono">{row.name}</b>
          <p className="text-xs text-muted">{row.description}</p>
        </div>
      )
    },
    { key: 'star_count', header: 'Stars', width: 100, align: 'end', cell: (row) => <span className="font-mono tabular-nums">{row.star_count}</span> },
    { key: 'official', header: '官方', width: 90, cell: (row) => (row.official ? <StatusPill label="OFFICIAL" tone="ok" /> : null) },
    {
      key: 'actions', header: '操作', width: 110, align: 'end', cell: (row) => (
        <Button size="sm" type="primary" disabled={!model.docker?.installed} loading={model.pulling === row.name} onClick={() => void model.pullImage(row.name)}>
          拉取
        </Button>
      )
    }
  ]

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <WorkspacePanel
        title="本地镜像"
        description="docker images 全量镜像与清理"
        icon={Coins}
        flush
        actions={
          <>
            <Button size="sm" type="danger-ghost" icon={Trash2} disabled={!model.docker?.installed} onClick={() => void model.pruneImages()}>清理未使用</Button>
            <Button size="sm" icon={RefreshCw} loading={model.imgLoading} onClick={() => void model.loadImages()}>刷新</Button>
          </>
        }
      >
        <DataTable
          ariaLabel="本地镜像"
          columns={imgColumns}
          rows={model.imgRows}
          rowKey={imgKey}
          loading={model.imgLoading}
          emptyTitle="没有镜像"
          emptyDescription="部署应用或从下方搜索拉取。"
        />
      </WorkspacePanel>

      <WorkspacePanel title="线上镜像搜索" description="Docker Hub 搜索，一键拉取到本地" icon={Cloud}>
        <div className="flex min-w-0 flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <Input
                value={model.searchTerm}
                onChange={model.setSearchTerm}
                placeholder="如 nginx / redis / postgres"
                aria-label="搜索线上镜像"
                className="w-[280px]"
                onKeyDown={(event) => { if (event.key === 'Enter') void model.doSearch() }}
              />
              <Button size="sm" loading={model.searchLoading} onClick={() => void model.doSearch()}>搜索</Button>
            </div>
            <span className="text-xs text-muted">拉取过程会在弹窗中输出进度</span>
          </div>
          <DataTable
            ariaLabel="线上镜像搜索"
            columns={searchColumns}
            rows={model.searchRows}
            rowKey={searchKey}
            loading={model.searchLoading}
            emptyTitle="输入关键词搜索线上镜像"
          />
        </div>
      </WorkspacePanel>
    </div>
  )
}

/* ================= 编排 ================= */
function ComposeTab({ model }: { model: DockerStoreModel }) {
  const columns: DataTableColumn<any>[] = [
    { key: 'name', header: '实例名', cell: (row) => <b>{row.app.name}</b> },
    { key: 'app_key', header: '应用', width: 110, cell: (row) => <span className="font-mono">{row.app.app_key}</span> },
    {
      key: 'creds', header: '账号密码', width: 100, cell: (row) => (
        presetKeys.includes(row.app.app_key)
          ? <Button type="text" size="sm" onClick={() => void model.openCreds(row)}>查看</Button>
          : <span className="text-muted">—</span>
      )
    },
    {
      key: 'status', header: '状态', cell: (row) => (
        <span className="block truncate font-mono" title={row.status}>{row.status}</span>
      )
    },
    { key: 'created_at', header: '部署时间', width: 160, cell: (row) => <span className="font-mono tabular-nums">{fmtTime(row.app.created_at)}</span> },
    {
      key: 'actions', header: '操作', width: 250, align: 'end', cell: (row) => (
        <div className="flex items-center justify-end gap-1">
          <Button type="text" size="sm" onClick={() => void model.editCompose(row)}>编排</Button>
          <Button type="text" size="sm" loading={model.upgrading === row.app.name} disabled={!!model.upgrading && model.upgrading !== row.app.name} onClick={() => void model.checkUpdate(row)}>
            更新并重建
          </Button>
          <Button type="text" size="sm" onClick={() => void model.viewLogs(row)}>日志</Button>
          <DropdownMenu
            trigger={<><MoreHorizontal className="size-4" /><span className="sr-only">更多操作</span></>}
            items={[
              { id: 'backup', label: <span className="flex items-center gap-2"><Save className="size-3.5" />数据备份</span> },
              { id: 'history', label: <span className="flex items-center gap-2"><History className="size-3.5" />更新历史</span> },
              { id: 'uninstall', variant: 'danger', label: <span className="flex items-center gap-2"><Trash2 className="size-3.5" />卸载应用</span> }
            ]}
            onAction={(id) => model.onAppMore(id, row)}
          />
        </div>
      )
    }
  ]

  return (
    <WorkspacePanel
      title="已部署编排"
      description="Compose 实例：凭证/更新/备份/历史/编排编辑"
      icon={Monitor}
      flush
      actions={
        <>
          <Button size="sm" icon={Plus} disabled={!model.docker.installed || !model.docker.compose} onClick={model.openCustom}>
            部署自定义 Compose
          </Button>
          <Button size="sm" icon={RefreshCw} loading={model.loading} onClick={() => void model.load()}>刷新</Button>
        </>
      }
    >
      <DataTable
        ariaLabel="已部署编排"
        columns={columns}
        rows={model.apps}
        rowKey={appKey}
        loading={model.loading}
        emptyTitle="还没有编排应用"
        emptyDescription="在「应用商店」部署模板，或部署自定义 Compose。"
      />
    </WorkspacePanel>
  )
}

/* ================= 网络 ================= */
function NetworksTab({ model }: { model: DockerStoreModel }) {
  const columns: DataTableColumn<any>[] = [
    { key: 'Name', header: '名称', cell: (row) => <b className="font-mono">{row.Name}</b> },
    { key: 'Driver', header: '驱动', width: 120, cell: (row) => row.Driver },
    { key: 'Scope', header: '范围', width: 110, cell: (row) => row.Scope },
    {
      key: 'actions', header: '操作', width: 150, align: 'end', cell: (row) => (
        <div className="flex items-center justify-end gap-1">
          <Button type="text" size="sm" onClick={() => void model.openNetMembers(row.Name)}>成员</Button>
          {!['bridge', 'host', 'none'].includes(row.Name) ? (
            <span className="text-danger">
              <Button type="text" size="sm" onClick={() => void model.delNetwork(row.Name)}>删除</Button>
            </span>
          ) : null}
        </div>
      )
    }
  ]

  return (
    <WorkspacePanel
      title="Docker 网络"
      description="bridge/host/none 为内置网络不可删除"
      icon={Link2}
      flush
      actions={
        <>
          <Button size="sm" type="primary" disabled={!model.docker?.installed} onClick={() => model.setNetDlg(true)}>创建网络</Button>
          <Button size="sm" icon={RefreshCw} loading={model.netLoading} onClick={() => void model.loadNetworks()}>刷新</Button>
        </>
      }
    >
      {model.docker?.installed === false ? (
        <EmptyState compact title="Docker 未安装" description="安装 Docker 后即可管理容器网络。" />
      ) : (
        <DataTable
          ariaLabel="Docker 网络"
          columns={columns}
          rows={model.netRows}
          rowKey={(row) => String(row.Name)}
          loading={model.netLoading}
          emptyTitle="没有网络"
        />
      )}
    </WorkspacePanel>
  )
}

/* ================= 存储卷 ================= */
function VolumesTab({ model }: { model: DockerStoreModel }) {
  const columns: DataTableColumn<any>[] = [
    { key: 'Name', header: '名称', cell: (row) => <b className="font-mono">{row.Name}</b> },
    { key: 'Driver', header: '驱动', width: 110, cell: (row) => row.Driver },
    {
      key: 'actions', header: '操作', width: 130, align: 'end', cell: (row) => (
        <div className="flex items-center justify-end gap-1">
          <Button type="text" size="sm" onClick={() => void model.openVolDetail(row.Name)}>详情</Button>
          <span className="text-danger">
            <Button type="text" size="sm" onClick={() => void model.delVolume(row.Name)}>删除</Button>
          </span>
        </div>
      )
    }
  ]

  return (
    <WorkspacePanel
      title="Docker 存储卷"
      description="数据卷列表与删除（删除前确认容器未使用）"
      icon={HardDrive}
      flush
      actions={<Button size="sm" icon={RefreshCw} loading={model.volLoading} onClick={() => void model.loadVolumes()}>刷新</Button>}
    >
      {model.docker?.installed === false ? (
        <EmptyState compact title="Docker 未安装" description="安装 Docker 后即可管理存储卷。" />
      ) : (
        <DataTable
          ariaLabel="Docker 存储卷"
          columns={columns}
          rows={model.volRows}
          rowKey={(row) => String(row.Name)}
          loading={model.volLoading}
          emptyTitle="没有存储卷"
        />
      )}
    </WorkspacePanel>
  )
}

/* ================= 镜像仓库 ================= */
function RegistryTab({ model }: { model: DockerStoreModel }) {
  return (
    <WorkspacePanel
      title="镜像仓库登录"
      description="docker login 私有仓库；凭据由本机 credential store 保存，面板不落库"
      icon={Cloud}
      footer={
        <Button type="primary" disabled={!model.docker?.installed} loading={model.regLogining} onClick={() => void model.doLogin()}>登录仓库</Button>
      }
    >
      <div className="flex max-w-[760px] min-w-0 flex-col gap-3">
        <FormField label="仓库地址">
          <Input
            value={model.regForm.registry}
            onChange={(value) => model.updateRegForm({ registry: value })}
            placeholder="如 registry.cn-hangzhou.aliyuncs.com"
          />
        </FormField>
        <FormField label="用户名">
          <Input value={model.regForm.username} onChange={(value) => model.updateRegForm({ username: value })} autoComplete="username" aria-label="用户名" />
        </FormField>
        <FormField label="密码">
          <PasswordInput value={model.regForm.password} onChange={(value) => model.updateRegForm({ password: value })} autoComplete="current-password" />
        </FormField>
        <Alert tone="neutral">
          登录成功后即可从该仓库拉取私有镜像（配合「镜像」页直接输入完整镜像地址拉取）。
        </Alert>
      </div>
    </WorkspacePanel>
  )
}

/* ================= 镜像源设置 ================= */
function SettingsTab({ model }: { model: DockerStoreModel }) {
  const liveMirrors: string[] = model.mirrorInfo.live_mirrors || []
  return (
    <WorkspacePanel
      title="镜像源配置（daemon.json）"
      description="加速镜像源与私有仓库白名单"
      icon={Settings}
      footer={
        <Button type="primary" disabled={!model.docker?.installed} loading={model.mirrorSaving} onClick={() => void model.saveMirrors()}>
          保存并重启 Docker
        </Button>
      }
    >
      <div className="flex max-w-[760px] min-w-0 flex-col gap-3">
        <FormField label="加速镜像源" help="每行一个，保存后重启 Docker 生效">
          <TextAreaField
            value={model.mirrorForm.registry_mirrors}
            onChange={(value) => model.updateMirrorForm({ registry_mirrors: value })}
            rows={5}
            className="font-mono text-xs"
            placeholder="每行一个，如 https://docker.m.daocloud.io"
          />
          <div className="flex flex-col gap-1 pt-2">
            <span className="text-xs text-muted">常用源（时效性强，按可用性自行取舍）</span>
            <div className="flex flex-wrap items-center gap-1">
              {mirrorPresets.map((m) => (
                <Button key={m} size="sm" type="ghost" className="font-mono text-xs" onClick={() => model.addPreset(m)}>
                  {m}
                </Button>
              ))}
            </div>
          </div>
        </FormField>
        <FormField label="私有仓库白名单">
          <TextAreaField
            value={model.mirrorForm.insecure_registries}
            onChange={(value) => model.updateMirrorForm({ insecure_registries: value })}
            rows={3}
            className="font-mono text-xs"
            placeholder="每行一个 HTTP 私有仓库，如 192.168.1.10:5000"
          />
        </FormField>
        {liveMirrors.length ? (
          <FormField label="当前生效">
            <div className="flex flex-wrap items-center gap-1">
              {liveMirrors.map((m) => <StatusPill key={m} label={m} tone="ok" />)}
            </div>
          </FormField>
        ) : null}
        <FormField label="配置文件" help="其余配置项保持不变，修改前自动备份">
          <span className="font-mono text-sm text-foreground/70">{model.mirrorInfo.path}</span>
        </FormField>
      </div>
    </WorkspacePanel>
  )
}

const tabs = [
  { value: 'apps', hasCount: true },
  { value: 'overview', hasCount: false },
  { value: 'containers', hasCount: true },
  { value: 'images', hasCount: true },
  { value: 'compose', hasCount: true },
  { value: 'networks', hasCount: true },
  { value: 'volumes', hasCount: true },
  { value: 'registry', hasCount: false },
  { value: 'settings', hasCount: false }
] as const

const tabLabels: Record<string, string> = {
  apps: '应用商店',
  overview: '总览',
  containers: '容器',
  images: '镜像',
  compose: '编排',
  networks: '网络',
  volumes: '存储卷',
  registry: '镜像仓库',
  settings: '镜像源设置'
}

const tabIcons: Record<string, typeof Store> = {
  apps: Store, overview: Gauge, containers: Box, images: Coins, compose: Monitor,
  networks: Link2, volumes: HardDrive, registry: Cloud, settings: Settings
}

function tabCount(model: DockerStoreModel, value: string): number {
  if (value === 'apps') return model.templates.length
  if (value === 'containers') return model.ctRows.length
  if (value === 'images') return model.imgRows.length
  if (value === 'compose') return model.apps.length
  if (value === 'networks') return model.netRows.length
  if (value === 'volumes') return model.volRows.length
  return 0
}

export default function DockerStorePage() {
  const model = useDockerStoreModel()

  return (
    <main className="flex min-w-0 flex-col gap-5">
      <PageHeader
        title="Docker 容器管理"
        description="容器应用、运行状态、镜像、网络与持久化数据的统一工作区。"
      />

      {/* 引擎状态与全局动作 */}
      <section className="rounded-2xl border border-separator bg-surface px-5 py-4 shadow-[var(--card-shadow)]">
        <div className="flex flex-wrap items-center justify-between gap-5">
          <div className="flex min-w-0 flex-1 items-center gap-4">
            <span className="grid size-12 shrink-0 place-items-center rounded-2xl bg-accent-soft text-accent"><Box className="size-6" /></span>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-base font-semibold text-foreground">Docker 引擎</h2>
                <StatusPill label={model.docker.installed ? '已安装' : '未安装'} tone={model.docker.installed ? 'ok' : 'danger'} />
                <StatusPill label={model.docker.compose ? 'Compose 就绪' : 'Compose 缺失'} tone={model.docker.compose ? 'ok' : 'warn'} />
                {model.docker.installed && model.srvVersion !== '-' ? <span className="font-mono text-xs text-muted">v{model.srvVersion}</span> : null}
              </div>
              <p className="mt-1 text-[13px] leading-5 text-muted">
                {model.docker.installed
                  ? `模板 ${model.templates.length} 个 · 已部署编排 ${model.apps.length} 个`
                  : '安装 Docker 后即可部署模板、管理容器并编排服务。'}
              </p>
              {model.sourcePolicy ? <p className="mt-1 text-xs text-muted">
                自动源按服务器出口 IP 选择 · {model.sourcePolicy.label}
                {model.sourcePolicy.region?.public_ip ? ` · ${model.sourcePolicy.region.public_ip}` : ''}
                {model.sourcePolicy.region?.code === 'unknown' ? ' · 检测失败时使用官方源' : ''}
              </p> : null}
            </div>
          </div>
          <div className="flex shrink-0 items-center gap-2">
            {!model.docker.installed ? (
              <Button type="primary" size="md" icon={Download} loading={model.installing} onClick={() => void model.installDocker()}>安装 Docker</Button>
            ) : (
              <Button type="danger-ghost" size="md" loading={model.uninstalling} onClick={() => void model.uninstallDocker()}>卸载 Docker</Button>
            )}
            <Button size="md" icon={RefreshCw} loading={model.loading} onClick={() => void model.refreshCurrent()}>刷新状态</Button>
          </div>
        </div>
      </section>

      <div className="overflow-x-auto rounded-2xl border border-separator bg-surface p-2 shadow-[var(--card-shadow)]">
        <nav aria-label="Docker 管理功能" className="flex min-w-max items-center gap-1">
          {tabs.map((tab) => {
            const Icon = tabIcons[tab.value]
            const active = model.tab === tab.value
            const count = tab.hasCount ? tabCount(model, tab.value) : null
            return (
              <button
                key={tab.value}
                type="button"
                aria-current={active ? 'page' : undefined}
                onClick={() => model.onTab(tab.value)}
                className={`inline-flex h-11 items-center gap-2 rounded-xl px-3.5 text-[13px] font-medium transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent ${active ? 'bg-accent-soft text-accent shadow-sm' : 'text-muted hover:bg-surface-secondary hover:text-foreground'}`}
              >
                <Icon className="size-4 shrink-0" />
                <span>{tabLabels[tab.value]}</span>
                {count !== null ? <span className={`min-w-5 rounded-full px-1.5 py-0.5 text-center text-[11px] tabular-nums ${active ? 'bg-surface text-accent' : 'bg-surface-secondary text-muted'}`}>{count}</span> : null}
              </button>
            )
          })}
        </nav>
      </div>

      {model.tab === 'apps' ? <AppsTab model={model} /> : null}
      {model.tab === 'overview' ? <OverviewTab model={model} /> : null}
      {model.tab === 'containers' ? <ContainersTab model={model} /> : null}
      {model.tab === 'images' ? <ImagesTab model={model} /> : null}
      {model.tab === 'compose' ? <ComposeTab model={model} /> : null}
      {model.tab === 'networks' ? <NetworksTab model={model} /> : null}
      {model.tab === 'volumes' ? <VolumesTab model={model} /> : null}
      {model.tab === 'registry' ? <RegistryTab model={model} /> : null}
      {model.tab === 'settings' ? <SettingsTab model={model} /> : null}

      {/* 部署抽屉（安装选项） */}
      <DeployDrawer model={model} />

      {/* 日志弹窗 */}
      <LogDialog model={model} />

      {/* 拉取输出 */}
      <PullDialog model={model} />

      {/* 编排编辑 */}
      <ComposeDialog model={model} />

      {/* 账号密码 */}
      <CredDialog model={model} />

      {/* 修改密码 */}
      <CredEditDialog model={model} />

      {/* 数据备份 */}
      <BackupDialog model={model} />

      {/* 检查更新输出 */}
      <UpdateDialog model={model} />

      {/* 更新历史 */}
      <HistoryDialog model={model} />

      {/* 自定义 Compose */}
      <CustomDialog model={model} />

      {/* 创建网络 */}
      <NetDialog model={model} />

      {/* 容器详情抽屉 */}
      <ContainerDetailDrawer model={model} />

      {/* 网络成员 */}
      <NetMembersDialog model={model} />

      {/* 存储卷详情 */}
      <VolDetailDialog model={model} />
    </main>
  )
}
