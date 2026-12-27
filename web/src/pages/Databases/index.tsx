import { useMemo, useState } from 'react'
import { Switch } from '@heroui/react/switch'
import { ChevronDown, Copy, Database as DatabaseIcon, Download, KeyRound, Plus, RefreshCw, Settings, ShieldCheck, TriangleAlert, Upload, UserPlus } from 'lucide-react'
import { Button, DataTable, DropdownMenu, Input, PageHeader, Panel, Segmented, StatusPill, type DataTableColumn } from '../../components/kit'
import { useOptionalPage } from '../../app/page'
import { useDatabasesModel } from './useDatabasesModel'
import type { DbEngine, MysqlDBInfo, MysqlUser, PgDBInfo, PgUser } from './types'
import { engineLabel, fmtSize, fmtUptime } from './utils'
import { ConnectionDialog } from './components/ConnectionDialog'
import { CreateDatabaseDialog } from './components/CreateDatabaseDialog'
import { GrantDialog, PasswordDialog, UserCreateDialog } from './components/UserDialogs'
import { RestoreDialog, UninstallDialog } from './components/ServiceOpsDialogs'
import { BackupCenter } from './components/BackupCenter'
import { ScheduleDialog } from './components/ScheduleDialog'
import { ExportDialog } from './components/ExportDialog'
import { ImportDialog } from './components/ImportDialog'

export default function DatabasesPage() {
  const model = useDatabasesModel()
  const page = useOptionalPage()
  const [dbQuery, setDbQuery] = useState('')
  const [userQuery, setUserQuery] = useState('')
  const [showSystemUsers, setShowSystemUsers] = useState(false)

  const engine: DbEngine = model.activeEngine
  const ov = model.activeOverview
  const loading = model.dataLoading[engine]

  const mysqlDbs = useMemo(() => model.mysqlData.dbs.map((d) => d.name), [model.mysqlData.dbs])
  const pgDbs = useMemo(() => model.pgData.dbs.map((d) => d.name), [model.pgData.dbs])
  const activeDbNames = engine === 'mysql' ? mysqlDbs : pgDbs

  const userOptions = useMemo(() => {
    if (engine === 'mysql') {
      return model.mysqlData.users.map((u) => ({
        label: `${u.user}@${u.host}${u.system ? '（内置）' : ''}`,
        user: u.user,
        host: u.host
      }))
    }
    return model.pgData.users.map((u) => ({ label: u.name, user: u.name, host: '' }))
  }, [engine, model.mysqlData.users, model.pgData.users])

  const systemCount = engine === 'mysql' ? model.mysqlData.users.filter((u) => u.system).length : model.pgData.users.filter((u) => u.system).length

  const mysqlDbRows = useMemo(() => {
    const q = dbQuery.trim().toLowerCase()
    return model.mysqlData.dbs.filter((d) => !q || d.name.toLowerCase().includes(q))
  }, [model.mysqlData.dbs, dbQuery])
  const pgDbRows = useMemo(() => {
    const q = dbQuery.trim().toLowerCase()
    return model.pgData.dbs.filter((d) => !q || d.name.toLowerCase().includes(q))
  }, [model.pgData.dbs, dbQuery])

  const mysqlUserRows = useMemo(() => {
    const q = userQuery.trim().toLowerCase()
    return model.mysqlData.users.filter((u) => {
      if (!showSystemUsers && u.system) return false
      return !q || u.user.toLowerCase().includes(q) || u.host.toLowerCase().includes(q)
    })
  }, [model.mysqlData.users, userQuery, showSystemUsers])
  const pgUserRows = useMemo(() => {
    const q = userQuery.trim().toLowerCase()
    return model.pgData.users.filter((u) => {
      if (!showSystemUsers && u.system) return false
      return !q || u.name.toLowerCase().includes(q)
    })
  }, [model.pgData.users, userQuery, showSystemUsers])

  const openGrantForDb = (db: string) => {
    model.setGrantTarget({ engine, user: '', host: '%', db, lockedUser: false })
  }

  const mysqlDbColumns: DataTableColumn<MysqlDBInfo>[] = [
    {
      key: 'name', header: '库名', isRowHeader: true,
      cell: (row) => (
        <div className="flex items-center gap-2">
          <span className="font-mono text-[13px] font-semibold text-foreground">{row.name}</span>
          <button type="button" title="复制库名" aria-label={`复制库名 ${row.name}`} className="text-muted hover:text-accent" onClick={() => model.copyText(row.name, `已复制库名 ${row.name}`)}><Copy className="size-3.5" /></button>
        </div>
      )
    },
    { key: 'charset', header: '字符集 / 排序规则', width: 240, cell: (row) => <span className="font-mono text-xs">{row.charset}<span className="text-muted"> / {row.collation}</span></span> },
    { key: 'tables', header: '表数量', width: 100, align: 'end', cell: (row) => <span className="font-mono">{row.tables}</span> },
    { key: 'size', header: '占用空间', width: 120, align: 'end', cell: (row) => <span className="font-mono">{fmtSize(row.size_bytes)}</span> },
    {
      key: 'actions', header: '操作', width: 280, align: 'end',
      cell: (row) => (
        <div className="flex justify-end gap-1">
          <Button size="sm" type="text" icon={Download} onClick={() => model.setExportTarget({ engine: 'mysql', database: row.name })}>导出</Button>
          <Button size="sm" type="text" icon={Upload} onClick={() => model.setImportTarget({ engine: 'mysql', database: row.name })}>导入</Button>
          <Button size="sm" type="text" icon={ShieldCheck} onClick={() => openGrantForDb(row.name)}>授权</Button>
          <Button size="sm" type="danger-ghost" onClick={() => void model.dropDb('mysql', row.name)}>删除</Button>
        </div>
      )
    }
  ]

  const pgDbColumns: DataTableColumn<PgDBInfo>[] = [
    {
      key: 'name', header: '库名', isRowHeader: true,
      cell: (row) => (
        <div className="flex items-center gap-2">
          <span className="font-mono text-[13px] font-semibold text-foreground">{row.name}</span>
          <button type="button" title="复制库名" aria-label={`复制库名 ${row.name}`} className="text-muted hover:text-accent" onClick={() => model.copyText(row.name, `已复制库名 ${row.name}`)}><Copy className="size-3.5" /></button>
        </div>
      )
    },
    { key: 'owner', header: '属主', width: 150, cell: (row) => <span className="font-mono text-xs">{row.owner}</span> },
    { key: 'encoding', header: '编码', width: 110, cell: (row) => <span className="font-mono text-xs">{row.encoding}</span> },
    { key: 'size', header: '占用空间', width: 120, align: 'end', cell: (row) => <span className="font-mono">{fmtSize(row.size_bytes)}</span> },
    { key: 'conn', header: '活跃连接', width: 96, align: 'end', cell: (row) => <span className="font-mono">{row.connections}</span> },
    {
      key: 'actions', header: '操作', width: 280, align: 'end',
      cell: (row) => (
        <div className="flex justify-end gap-1">
          <Button size="sm" type="text" icon={Download} onClick={() => model.setExportTarget({ engine: 'pg', database: row.name })}>导出</Button>
          <Button size="sm" type="text" icon={Upload} onClick={() => model.setImportTarget({ engine: 'pg', database: row.name })}>导入</Button>
          <Button size="sm" type="text" icon={ShieldCheck} onClick={() => openGrantForDb(row.name)}>授权</Button>
          {row.name !== 'postgres' ? <Button size="sm" type="danger-ghost" onClick={() => void model.dropDb('pg', row.name)}>删除</Button> : <span className="px-2 text-xs text-muted">系统库</span>}
        </div>
      )
    }
  ]

  const mysqlUserColumns: DataTableColumn<MysqlUser>[] = [
    {
      key: 'user', header: '用户账号', isRowHeader: true,
      cell: (row) => (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="font-mono text-[13px] font-semibold">{row.user}</span>
          {row.current ? <StatusPill label="当前连接" tone="info" /> : null}
          {row.system ? <StatusPill label="内置" tone="neutral" /> : null}
        </div>
      )
    },
    {
      key: 'host', header: '允许主机', width: 200,
      cell: (row) => <span className="font-mono text-xs">{row.host}<span className="ml-2 font-sans text-muted">{row.host === '%' ? '任意 IP' : row.host === 'localhost' ? '本机套接字' : row.host === '127.0.0.1' ? '本机 TCP' : ''}</span></span>
    },
    {
      key: 'actions', header: '操作', width: 280, align: 'end',
      cell: (row) => row.system && row.user !== 'root'
        ? <span className="text-xs text-muted">系统内置账号</span>
        : (
          <div className="flex justify-end gap-1">
            <Button size="sm" type="text" onClick={() => model.setGrantTarget({ engine: 'mysql', user: row.user, host: row.host, db: activeDbNames[0] || '*', lockedUser: true })}>权限授权</Button>
            <Button size="sm" type="text" onClick={() => model.setPwdTarget({ engine: 'mysql', name: row.user, host: row.host, label: `${row.user}@${row.host}` })}>改密</Button>
            {!row.system && !row.current ? <Button size="sm" type="danger-ghost" onClick={() => void model.dropUser('mysql', row.user, row.host)}>删除</Button> : null}
          </div>
        )
    }
  ]

  const pgUserColumns: DataTableColumn<PgUser>[] = [
    {
      key: 'name', header: '角色', isRowHeader: true,
      cell: (row) => (
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="font-mono text-[13px] font-semibold">{row.name}</span>
          {row.current ? <StatusPill label="当前连接" tone="info" /> : null}
          {row.superuser ? <StatusPill label="超级用户" tone="warn" /> : null}
          {row.createdb ? <StatusPill label="可建库" tone="neutral" /> : null}
          {row.system ? <StatusPill label="内置" tone="neutral" /> : null}
        </div>
      )
    },
    {
      key: 'actions', header: '操作', width: 280, align: 'end',
      cell: (row) => (
        <div className="flex justify-end gap-1">
          <Button size="sm" type="text" onClick={() => model.setGrantTarget({ engine: 'pg', user: row.name, host: '', db: pgDbs[0] || '', lockedUser: true })}>权限授权</Button>
          <Button size="sm" type="text" onClick={() => model.setPwdTarget({ engine: 'pg', name: row.name, label: row.name })}>改密</Button>
          {!row.system && !row.current ? <Button size="sm" type="danger-ghost" onClick={() => void model.dropUser('pg', row.name)}>删除</Button> : null}
        </div>
      )
    }
  ]

  const dbCount = engine === 'mysql' ? model.mysqlData.dbs.length : model.pgData.dbs.length
  const userCount = engine === 'mysql' ? model.mysqlData.users.length : model.pgData.users.length
  const cfgHost = (engine === 'mysql' ? model.mysql.host : model.pg.host).trim()
  const isLocalTarget = ['', '127.0.0.1', 'localhost', '::1', '[::1]', '0.0.0.0'].includes(cfgHost)

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <PageHeader
        title="数据库"
        description="库表与空间概览、用户与权限管理、SQL 导入导出（含文件夹直达）、备份恢复与定时备份"
        actions={<Segmented options={[{ label: 'MySQL', value: 'mysql' }, { label: 'PostgreSQL', value: 'pg' }, { label: '备份中心', value: 'backup' }]} value={model.tab} onChange={(v) => model.changeTab(v as 'mysql' | 'pg' | 'backup')} />}
      />

      {model.tab !== 'backup' && isLocalTarget && model.sourcePolicy ? (
        <div className="flex flex-wrap items-center gap-2 rounded-xl border border-separator bg-surface px-4 py-2.5 text-xs text-muted">
          <StatusPill label={`安装区域：${model.sourcePolicy.label}`} tone={model.sourcePolicy.region?.code === 'cn' ? 'ok' : model.sourcePolicy.region?.code === 'unknown' ? 'warn' : 'info'} />
          {model.sourcePolicy.region?.public_ip ? <span className="font-mono">服务器公网 IP {model.sourcePolicy.region.public_ip}</span> : null}
          <span>APT 在中国大陆优先使用镜像站，海外使用官方源；DNF/YUM 沿用发行版配置的仓库。</span>
        </div>
      ) : null}

      {model.tab !== 'backup' ? (
        <>
          <Panel flush>
            <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
              <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2">
                <div className="flex items-center gap-2">
                  <span className="grid size-9 place-items-center rounded-xl bg-accent-soft text-accent"><DatabaseIcon className="size-4.5" /></span>
                  <div>
                    <div className="flex items-center gap-2">
                      <h2 className="text-sm font-semibold text-foreground">{engine === 'mysql' ? 'MySQL / MariaDB' : 'PostgreSQL'}</h2>
                      {!ov ? <StatusPill label="正在探测" tone="neutral" /> : ov.connected ? <StatusPill label="已连接" tone="ok" /> : ov.failure === 'timeout' ? <StatusPill label="连接超时" tone="danger" /> : ov.listening ? <StatusPill label="连接失败" tone="danger" /> : <StatusPill label={ov.failure === 'network' ? '端口不可达' : '未运行'} tone="warn" />}
                    </div>
                    <p className="font-mono text-xs text-muted">{ov?.addr || `${(engine === 'mysql' ? model.mysql : model.pg).host}:${(engine === 'mysql' ? model.mysql : model.pg).port}`}{ov?.version ? ` · ${ov.version}` : ''}</p>
                  </div>
                </div>
                {ov?.connected ? (
                  <div className="flex flex-wrap items-center gap-x-4 gap-y-1 border-l border-separator pl-4 text-xs text-muted">
                    <span>业务库 <b className="font-mono text-foreground">{dbCount}</b></span>
                    <span>总大小 <b className="font-mono text-foreground">{fmtSize(ov.total_size)}</b></span>
                    <span>连接数 <b className="font-mono text-foreground">{ov.active_connections ?? 0}{ov.max_connections ? ` / ${ov.max_connections}` : ''}</b></span>
                    {ov.uptime_seconds ? <span className="hidden sm:inline">运行 <b className="font-mono text-foreground">{fmtUptime(ov.uptime_seconds)}</b></span> : null}
                  </div>
                ) : null}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Button size="sm" icon={Settings} onClick={() => model.openConnection(engine)}>连接配置</Button>
                <Button size="sm" icon={RefreshCw} loading={loading} onClick={() => { void model.refreshEngine(engine, true); void model.loadBackups() }}>刷新</Button>
                <DropdownMenu
                  trigger={<span className="flex items-center gap-1 text-sm">更多<ChevronDown className="size-3.5" /></span>}
                  items={[
                    ...(engine === 'mysql' ? [{ id: 'repair', label: '修复 root 认证', disabled: model.repairing }] : []),
                    { id: 'schedule', label: '定时备份计划' },
                    { id: 'uninstall', label: `卸载 ${engineLabel(engine)} 服务…`, variant: 'danger' }
                  ]}
                  onAction={(id) => {
                    if (id === 'repair') void model.repairMysql()
                    else if (id === 'schedule') model.changeTab('backup')
                    else if (id === 'uninstall') model.openUninstall(engine)
                  }}
                />
              </div>
            </div>
          </Panel>

          {!ov || (loading && !ov) ? (
            <div className="flex items-center justify-center rounded-2xl bg-surface py-16 text-sm text-muted shadow-[var(--card-shadow)]">正在连接数据库服务…</div>
          ) : ov.connected ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <Segmented options={[{ label: `数据库 (${dbCount})`, value: 'databases' }, { label: `${engine === 'mysql' ? '用户' : '角色'}与权限 (${userCount})`, value: 'users' }]} value={model.subTab} onChange={(v) => model.setSubTab(v as 'databases' | 'users')} />
                {model.subTab === 'databases' ? (
                  <div className="flex flex-wrap items-center gap-2">
                    <div className="w-56"><Input value={dbQuery} onChange={setDbQuery} placeholder="搜索数据库名…" aria-label="搜索数据库" /></div>
                    <Button size="sm" icon={Upload} onClick={() => model.setImportTarget({ engine, database: '' })}>导入 SQL</Button>
                    <Button size="sm" icon={Download} onClick={() => model.setExportTarget({ engine, database: activeDbNames[0] || '' })}>导出</Button>
                    <Button size="sm" type="primary" icon={Plus} onClick={() => model.setDbDialogOpen(true)}>新建数据库</Button>
                  </div>
                ) : (
                  <div className="flex flex-wrap items-center gap-3">
                    <Switch isSelected={showSystemUsers} onChange={setShowSystemUsers} aria-label="显示内置账号">
                      <Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control><span className="text-xs text-muted">显示内置账号{systemCount ? ` (${systemCount})` : ''}</span></Switch.Content>
                    </Switch>
                    <div className="w-52"><Input value={userQuery} onChange={setUserQuery} placeholder={engine === 'mysql' ? '搜索用户名或主机…' : '搜索角色名…'} aria-label="搜索用户" /></div>
                    <Button size="sm" type="primary" icon={UserPlus} onClick={() => model.setUserDialogOpen(true)}>{engine === 'mysql' ? '新建用户' : '新建角色'}</Button>
                  </div>
                )}
              </div>

              {model.subTab === 'databases' ? (
                engine === 'mysql'
                  ? <DataTable columns={mysqlDbColumns} rows={mysqlDbRows} rowKey={(r) => r.name} loading={loading} emptyTitle={dbQuery ? '未找到匹配的数据库' : '暂无业务数据库'} emptyDescription={dbQuery ? '尝试更换搜索关键词' : '点击右上角「新建数据库」，或通过「新建用户」为应用创建专属库与账号'} ariaLabel="MySQL 数据库列表" />
                  : <DataTable columns={pgDbColumns} rows={pgDbRows} rowKey={(r) => r.name} loading={loading} emptyTitle={dbQuery ? '未找到匹配的数据库' : '暂无业务数据库'} emptyDescription={dbQuery ? '尝试更换搜索关键词' : '点击右上角「新建数据库」创建数据库'} ariaLabel="PostgreSQL 数据库列表" />
              ) : (
                engine === 'mysql'
                  ? <DataTable columns={mysqlUserColumns} rows={mysqlUserRows} rowKey={(r) => `${r.user}@${r.host}`} loading={loading} emptyTitle={userQuery || showSystemUsers ? '未找到匹配的用户' : '暂无业务用户'} emptyDescription="点击「新建用户」创建应用账号并一步完成数据库授权；内置账号可通过开关查看" ariaLabel="MySQL 用户列表" />
                  : <DataTable columns={pgUserColumns} rows={pgUserRows} rowKey={(r) => r.name} loading={loading} emptyTitle={userQuery || showSystemUsers ? '未找到匹配的角色' : '暂无业务角色'} emptyDescription="点击「新建角色」创建应用账号" ariaLabel="PostgreSQL 角色列表" />
              )}
            </>
          ) : ov.failure === 'timeout' ? (
            <Panel flush>
              <div className="flex flex-wrap items-start gap-3 p-5">
                <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-danger-soft text-danger"><TriangleAlert className="size-5" /></span>
                <div className="min-w-0 flex-1 basis-72">
                  <h3 className="text-sm font-semibold text-foreground">连接 {ov.addr || engineLabel(engine)} 超时（不是密码问题）</h3>
                  <p className="mt-1 text-xs leading-5 text-muted">
                    TCP 连接在限定时间内未建立成功。{isLocalTarget
                      ? (ov.local_installed
                        ? '本机已安装数据库软件包，可能是服务假死、连接队列溢出或本机防火墙 DROP 了端口。可先重启数据库服务，或点击「修复安装」重新拉起并校验认证。'
                        : '本机未检测到已安装的数据库软件包。若本机防火墙 DROP 了端口，即使未安装也会表现为超时而非拒绝连接。可直接点击下方按钮一键安装，或在「修改连接配置」中连接远程数据库。')
                      : '目标地址网络不可达、防火墙 DROP 了端口，或远端数据库假死/连接数耗尽。请检查远端服务与网络后刷新重试，或在「修改连接配置」中更换连接地址。'}
                  </p>
                  {ov.error ? <pre className="mt-2 max-h-28 overflow-auto rounded-lg bg-surface-secondary p-2.5 font-mono text-xs break-all whitespace-pre-wrap text-danger">{ov.error}</pre> : null}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {isLocalTarget ? (
                    ov.local_installed ? (
                      <>
                        <Button type="primary" icon={RefreshCw} loading={model.installing === 'service'} disabled={model.installing !== null} onClick={() => void model.controlService(engine, 'restart')}>重启数据库服务</Button>
                        <Button loading={model.installing === 'mysql' || model.installing === 'postgresql'} disabled={model.installing !== null} onClick={() => void model.installDb(engine === 'pg' ? 'postgresql' : 'mysql')}>修复安装 / 拉起服务</Button>
                      </>
                    ) : engine === 'mysql' ? (
                      <>
                        <Button type="primary" loading={model.installing === 'mysql'} disabled={model.installing !== null} onClick={() => void model.installDb('mysql')}>一键安装 MySQL（推荐）</Button>
                        <Button loading={model.installing === 'mariadb'} disabled={model.installing !== null} onClick={() => void model.installDb('mariadb')}>安装 MariaDB</Button>
                      </>
                    ) : (
                      <Button type="primary" loading={model.installing === 'postgresql'} disabled={model.installing !== null} onClick={() => void model.installDb('postgresql')}>一键安装 PostgreSQL</Button>
                    )
                  ) : null}
                  <Button type={isLocalTarget ? 'default' : 'primary'} icon={RefreshCw} loading={loading} disabled={model.installing !== null} onClick={() => void model.refreshEngine(engine, true)}>刷新重试</Button>
                  <Button icon={Settings} onClick={() => model.openConnection(engine)}>修改连接配置</Button>
                </div>
              </div>
            </Panel>
          ) : ov.listening ? (
            <Panel flush>
              <div className="flex flex-wrap items-start gap-3 p-5">
                <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-danger-soft text-danger"><TriangleAlert className="size-5" /></span>
                <div className="min-w-0 flex-1 basis-72">
                  <h3 className="text-sm font-semibold text-foreground">端口在监听，但面板无法登录 {engineLabel(engine)}</h3>
                  <p className="mt-1 text-xs leading-5 text-muted">
                    {ov.failure === 'auth' || !ov.failure
                      ? '通常是密码不正确、root 未启用 TCP 密码认证，或当前账号权限不足。请检查连接配置或修复认证，无需重装数据库。'
                      : '端口可以建立 TCP 连接，但登录握手或查询未完成。请检查账号权限、认证插件或 SSL 配置，或修改连接配置后重试。'}
                  </p>
                  {ov.error ? <pre className="mt-2 max-h-28 overflow-auto rounded-lg bg-surface-secondary p-2.5 font-mono text-xs break-all whitespace-pre-wrap text-danger">{ov.error}</pre> : null}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {engine === 'mysql' ? <Button type={ov.failure === 'auth' || !ov.failure ? 'primary' : 'default'} loading={model.repairing} onClick={() => void model.repairMysql()}>一键修复 root 认证</Button> : null}
                  <Button type={engine === 'mysql' ? (ov.failure === 'auth' || !ov.failure ? 'default' : 'primary') : 'primary'} icon={KeyRound} onClick={() => model.openConnection(engine)}>修改连接配置</Button>
                </div>
              </div>
            </Panel>
          ) : (
            <Panel flush>
              <div className="flex flex-wrap items-start gap-3 p-5">
                <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-warning-soft text-warning"><DatabaseIcon className="size-5" /></span>
                <div className="min-w-0 flex-1 basis-72">
                  <h3 className="text-sm font-semibold text-foreground">{isLocalTarget ? `${engineLabel(engine)} 服务未在 ${ov.addr || '目标地址'} 监听` : `无法连接目标地址 ${ov.addr}`}</h3>
                  <p className="mt-1 text-xs leading-5 text-muted">
                    {isLocalTarget
                      ? '本机服务未安装或未启动，也可能是配置的端口不正确。可直接一键安装，或在连接配置中指定远程 / 自定义端口实例。'
                      : '连接被目标主机拒绝或端口未开放。请确认远程数据库已启动、监听地址允许外部访问且防火墙/安全组已放行端口，或检查连接配置中的主机与端口。'}
                  </p>
                  {ov.error ? <pre className="mt-2 max-h-28 overflow-auto rounded-lg bg-surface-secondary p-2.5 font-mono text-xs break-all whitespace-pre-wrap text-danger">{ov.error}</pre> : null}
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {isLocalTarget ? (
                    <>
                      {ov.local_installed ? (
                        <Button icon={RefreshCw} loading={model.installing === 'service'} disabled={model.installing !== null} onClick={() => void model.controlService(engine, 'start')}>启动数据库服务</Button>
                      ) : null}
                      {engine === 'mysql' ? (
                        <>
                          <Button type="primary" loading={model.installing === 'mysql'} disabled={model.installing !== null} onClick={() => void model.installDb('mysql')}>{ov.local_installed ? '修复安装 MySQL' : '一键安装 MySQL（推荐）'}</Button>
                          {!ov.local_installed ? <Button loading={model.installing === 'mariadb'} disabled={model.installing !== null} onClick={() => void model.installDb('mariadb')}>安装 MariaDB</Button> : null}
                        </>
                      ) : (
                        <Button type={ov.local_installed ? 'default' : 'primary'} loading={model.installing === 'postgresql'} disabled={model.installing !== null} onClick={() => void model.installDb('postgresql')}>{ov.local_installed ? '修复安装 PostgreSQL' : '一键安装 PostgreSQL'}</Button>
                      )}
                    </>
                  ) : null}
                  <Button type={isLocalTarget ? 'default' : 'primary'} icon={Settings} onClick={() => model.openConnection(engine)}>{isLocalTarget ? '连接配置（远程 / 自定义端口）' : '修改连接配置'}</Button>
                </div>
              </div>
            </Panel>
          )}
        </>
      ) : (
        <BackupCenter
          backups={model.backups}
          backupsLoading={model.backupsLoading}
          backingUpDb={model.backingUpDb}
          mysqlDbs={mysqlDbs}
          pgDbs={pgDbs}
          schedules={model.schedules}
          schedulesLoading={model.schedulesLoading}
          exportDir={model.exportDir}
          exportFiles={model.exportFiles}
          exportFilesLoading={model.exportFilesLoading}
          onApplyExportDir={model.applyExportDir}
          onReloadExportFiles={() => void model.loadExportFiles()}
          onDownloadExport={model.downloadExported}
          onOpenExportFolder={model.openExportFolder}
          onImportServerPath={(e, path) => model.setImportTarget({ engine: e, database: '', serverPath: path })}
          onOpenImport={() => model.setImportTarget({ engine, database: '' })}
          onOpenExport={() => model.setExportTarget({ engine: model.activeEngine, database: '' })}
          onBackup={(e, db) => void model.runBackup(e, db)}
          onDownload={model.downloadBackup}
          onRestore={(row) => model.setRestoreTarget(row)}
          onDelete={(row) => void model.deleteBackup(row)}
          onReloadBackups={() => void model.loadBackups()}
          onNewSchedule={(preset) => model.setScheduleDialog({ open: true, editing: null, preset })}
          onEditSchedule={(row) => model.setScheduleDialog({ open: true, editing: row })}
          onToggleSchedule={(row) => void model.toggleSchedule(row)}
          onRunSchedule={(row) => void model.runSchedule(row)}
          onDeleteSchedule={(row) => void model.removeSchedule(row)}
          onReloadSchedules={() => void model.loadSchedules()}
          onGoCron={() => { if (page) void page.navigate('/cron') }}
        />
      )}

      <ConnectionDialog
        open={model.connOpen}
        engine={model.connEngine}
        initial={model.connEngine === 'mysql' ? model.mysql : model.pg}
        repairing={model.repairing}
        onClose={() => model.setConnOpen(false)}
        onSave={model.saveConfig}
        onTest={model.testConnection}
        onDetectLocalHost={model.detectLocalHost}
        onRepair={() => model.repairMysql().then((cfg) => cfg || (model.connEngine === 'mysql' ? model.mysql : model.pg))}
        onUninstall={model.openUninstall}
      />
      <CreateDatabaseDialog open={model.dbDialogOpen} engine={engine} roles={model.pgData.users} onClose={() => model.setDbDialogOpen(false)} onSubmit={model.createDb} />
      <UserCreateDialog open={model.userDialogOpen} engine={engine} databases={activeDbNames} onClose={() => model.setUserDialogOpen(false)} onSubmit={model.createUser} />
      <PasswordDialog
        target={model.pwdTarget}
        isCurrent={!!model.pwdTarget && (model.pwdTarget.engine === 'mysql'
          ? model.mysqlData.users.some((u) => u.user === model.pwdTarget?.name && u.host === model.pwdTarget?.host && u.current)
          : model.pgData.users.some((u) => u.name === model.pwdTarget?.name && u.current))}
        onClose={() => model.setPwdTarget(null)}
        onSubmit={model.changePassword}
      />
      <GrantDialog
        open={!!model.grantTarget}
        engine={model.grantTarget?.engine || 'mysql'}
        initial={model.grantTarget ? { user: model.grantTarget.user, host: model.grantTarget.host, db: model.grantTarget.db, lockedUser: model.grantTarget.lockedUser } : null}
        users={userOptions}
        databases={activeDbNames}
        onClose={() => model.setGrantTarget(null)}
        onFetchGrants={model.fetchMysqlGrants}
        onRevoke={model.revokeGrant}
        onSubmit={model.submitGrant}
      />
      <UninstallDialog open={model.uninstallOpen} engine={model.uninstallEngine} busy={model.installing === 'uninstall'} onClose={() => model.setUninstallOpen(false)} onConfirm={model.uninstallDb} />
      <RestoreDialog target={model.restoreTarget} onClose={() => model.setRestoreTarget(null)} onConfirm={model.confirmRestore} />
      <ExportDialog
        target={model.exportTarget}
        mysqlDbs={mysqlDbs}
        pgDbs={pgDbs}
        defaultDir={model.exportDir}
        onClose={() => model.setExportTarget(null)}
        onSubmit={model.runExport}
        onDownload={model.downloadExported}
        onOpenFolder={model.openExportFolder}
      />
      <ImportDialog
        target={model.importTarget}
        databases={model.importTarget?.engine === 'pg' ? pgDbs : model.importTarget?.engine === 'mysql' ? mysqlDbs : activeDbNames}
        backups={model.backups}
        onClose={() => model.setImportTarget(null)}
        onSubmit={model.runImport}
      />
      <ScheduleDialog
        open={model.scheduleDialog.open}
        editing={model.scheduleDialog.editing}
        preset={model.scheduleDialog.preset}
        mysqlDbs={mysqlDbs}
        pgDbs={pgDbs}
        onClose={() => model.setScheduleDialog({ open: false, editing: null })}
        onSubmit={model.saveSchedule}
      />
    </div>
  )
}
