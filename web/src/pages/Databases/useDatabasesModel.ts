import { useCallback, useEffect, useRef, useState } from 'react'
import type { AxiosError } from 'axios'
import api from '../../api'
import { confirmBox, toast } from '../../feedback'
import { useOptionalPage } from '../../app/page'
import type {
  BackupFile, DBConfig, DbEngine, EngineOverview, EngineSubTab, ExportResult, GrantScope, MysqlDBInfo, MysqlUser,
  PageTab, PgDBInfo, PgUser, PrivPreset, RawCronTask, ScheduleItem, UserRef
} from './types'
import {
  DEFAULT_EXPORT_DIR, EXPORT_STORAGE_KEY, defaultScheduleName, exportDownloadUrl, exportFolderHref,
  normalizeExportDir, parseBackupTask, stageUploadName
} from './utils'

const defaultMySQL: DBConfig = { host: '127.0.0.1', port: 3306, user: 'root', password: '' }
const defaultPG: DBConfig = { host: '127.0.0.1', port: 5432, user: 'postgres', password: '', ssl_mode: 'disable' }

export interface CreateUserInput {
  name: string
  host: string
  password: string
  db: string
  preset: PrivPreset
  superuser: boolean
  createdb: boolean
}

export interface GrantInput {
  user: string
  host: string
  db: string
  preset: PrivPreset
}

export interface ScheduleInput {
  id: number
  name: string
  engine: DbEngine
  database: string
  spec: string
  keep: number
}

function errMsg(err: unknown, fallback: string): string {
  const ax = err as AxiosError<{ msg?: string }>
  return ax?.response?.data?.msg || (err as Error)?.message || fallback
}

export function useDatabasesModel() {
  const page = useOptionalPage()
  const initialQuery = page?.route.query.engine
  const initialTab: PageTab = initialQuery === 'pg' || initialQuery === 'backup' ? initialQuery : 'mysql'
  const [tab, setTab] = useState<PageTab>(initialTab)
  const [subTab, setSubTab] = useState<EngineSubTab>('databases')

  const [mysql, setMySQL] = useState<DBConfig>({ ...defaultMySQL })
  const [pg, setPG] = useState<DBConfig>({ ...defaultPG })
  const mysqlRef = useRef({ mysql, pg })
  mysqlRef.current = { mysql, pg }
  const [overview, setOverview] = useState<Partial<Record<DbEngine, EngineOverview>>>({})
  const [sourcePolicy, setSourcePolicy] = useState<any>(null)
  const [mysqlData, setMySQLData] = useState<{ dbs: MysqlDBInfo[]; users: MysqlUser[] }>({ dbs: [], users: [] })
  const [pgData, setPGData] = useState<{ dbs: PgDBInfo[]; users: PgUser[] }>({ dbs: [], users: [] })
  const [dataLoading, setDataLoading] = useState<Record<DbEngine, boolean>>({ mysql: false, pg: false })
  const seqRef = useRef<Record<DbEngine, number>>({ mysql: 0, pg: 0 })

  const [installing, setInstalling] = useState<string | null>(null)
  const [repairing, setRepairing] = useState(false)
  const [connOpen, setConnOpen] = useState(false)
  const [connEngine, setConnEngine] = useState<DbEngine>('mysql')
  const [uninstallOpen, setUninstallOpen] = useState(false)
  const [uninstallEngine, setUninstallEngine] = useState<DbEngine>('mysql')

  const [dbDialogOpen, setDbDialogOpen] = useState(false)
  const [userDialogOpen, setUserDialogOpen] = useState(false)
  const [pwdTarget, setPwdTarget] = useState<UserRef | null>(null)
  const [grantTarget, setGrantTarget] = useState<{ engine: DbEngine; user: string; host: string; db: string; lockedUser: boolean } | null>(null)

  const [backups, setBackups] = useState<BackupFile[]>([])
  const [backupsLoading, setBackupsLoading] = useState(false)
  const [backingUpDb, setBackingUpDb] = useState<string | null>(null)
  const [restoreTarget, setRestoreTarget] = useState<BackupFile | null>(null)

  const [schedules, setSchedules] = useState<ScheduleItem[]>([])
  const [schedulesLoading, setSchedulesLoading] = useState(false)
  const [scheduleDialog, setScheduleDialog] = useState<{ open: boolean; editing: ScheduleItem | null; preset?: { engine: DbEngine; database: string } }>({ open: false, editing: null })

  const [exportDir, setExportDirState] = useState<string>(() => {
    try { return localStorage.getItem(EXPORT_STORAGE_KEY) || DEFAULT_EXPORT_DIR } catch { return DEFAULT_EXPORT_DIR }
  })
  const exportDirRef = useRef(exportDir)
  exportDirRef.current = exportDir
  const [exportFiles, setExportFiles] = useState<BackupFile[]>([])
  const [exportFilesLoading, setExportFilesLoading] = useState(false)
  const [exportTarget, setExportTarget] = useState<{ engine: DbEngine; database: string } | null>(null)
  const [importTarget, setImportTarget] = useState<{ engine: DbEngine; database: string; serverPath?: string; backupFile?: string } | null>(null)

  const loadConfig = useCallback(async () => {
    const cfg = await api.get('/dbmgr/config', { silent: true }) as { mysql?: Partial<DBConfig>; pg?: Partial<DBConfig> }
    const mergedMysql = { ...mysqlRef.current.mysql, ...cfg.mysql }
    const mergedPg = { ...mysqlRef.current.pg, ...cfg.pg }
    setMySQL(mergedMysql)
    setPG(mergedPg)
    return { mysql: mergedMysql, pg: mergedPg }
  }, [])

  const loadSourcePolicy = useCallback(async () => {
    try { setSourcePolicy(await api.get('/apps/source-policy', { silent: true })) }
    catch { setSourcePolicy(null) }
  }, [])

  const refreshEngine = useCallback(async (engine: DbEngine, withConfig = false) => {
    const seq = ++seqRef.current[engine]
    setDataLoading((cur) => ({ ...cur, [engine]: true }))
    try {
      if (withConfig) await loadConfig().catch(() => undefined)
      const ov = await api.get('/dbmgr/overview', { params: { engine }, silent: true }) as EngineOverview
      if (seq !== seqRef.current[engine]) return
      setOverview((cur) => ({ ...cur, [engine]: ov }))
      if (!ov.connected) return
      if (engine === 'mysql') {
        const [dbs, users] = await Promise.all([
          api.get('/dbmgr/mysql/databases', { silent: true }) as Promise<MysqlDBInfo[]>,
          api.get('/dbmgr/mysql/users', { silent: true }) as Promise<MysqlUser[]>
        ])
        if (seq !== seqRef.current[engine]) return
        setMySQLData({ dbs: dbs || [], users: users || [] })
      } else {
        const [dbs, users] = await Promise.all([
          api.get('/dbmgr/pg/databases', { silent: true }) as Promise<PgDBInfo[]>,
          api.get('/dbmgr/pg/users', { silent: true }) as Promise<PgUser[]>
        ])
        if (seq !== seqRef.current[engine]) return
        setPGData({ dbs: dbs || [], users: users || [] })
      }
    } catch (err) {
      if (seq !== seqRef.current[engine]) return
      setOverview((cur) => ({ ...cur, [engine]: { engine, listening: false, connected: false, addr: '', error: errMsg(err, '连接数据库失败') } }))
    } finally {
      if (seq === seqRef.current[engine]) setDataLoading((cur) => ({ ...cur, [engine]: false }))
    }
  }, [loadConfig])

  const loadBackups = useCallback(async () => {
    setBackupsLoading(true)
    try { setBackups((await api.get('/dbmgr/backup/list', { silent: true }) as BackupFile[]) || []) }
    catch { /* 列表加载失败由拦截器或手动刷新反馈 */ }
    finally { setBackupsLoading(false) }
  }, [])

  const loadSchedules = useCallback(async () => {
    setSchedulesLoading(true)
    try {
      const all = (await api.get('/tasks', { silent: true }) as RawCronTask[]) || []
      setSchedules(all.map(parseBackupTask).filter((x): x is ScheduleItem => x !== null))
    } catch { /* 忽略静默加载失败 */ } finally { setSchedulesLoading(false) }
  }, [])

  const loadExportFiles = useCallback(async (dir?: string) => {
    const d = normalizeExportDir(dir ?? exportDirRef.current)
    setExportFilesLoading(true)
    try {
      const res = await api.get('/dbmgr/export/list', { params: { dir: d }, silent: true }) as { files?: BackupFile[] }
      setExportFiles(res.files || [])
    } catch { setExportFiles([]) }
    finally { setExportFilesLoading(false) }
  }, [])

  const applyExportDir = useCallback((dir: string) => {
    const clean = normalizeExportDir(dir)
    setExportDirState(clean)
    try { localStorage.setItem(EXPORT_STORAGE_KEY, clean) } catch { /* 隐私模式下忽略持久化 */ }
    void loadExportFiles(clean)
  }, [loadExportFiles])

  useEffect(() => {
    const timer = window.setTimeout(() => {
      void refreshEngine('mysql', true)
      void refreshEngine('pg')
      void loadSourcePolicy()
      void loadBackups()
      void loadSchedules()
      void loadExportFiles()
    }, 0)
    return () => window.clearTimeout(timer)
  }, [refreshEngine, loadBackups, loadSchedules, loadExportFiles, loadSourcePolicy])

  const changeTab = (next: PageTab) => {
    setTab(next)
    if (page) void page.replaceQuery({ ...page.route.query, engine: next })
    if (next !== 'backup') {
      void refreshEngine(next)
      void loadConfig()
    } else {
      void loadBackups()
      void loadSchedules()
      void loadExportFiles()
      void refreshEngine('mysql')
      void refreshEngine('pg')
    }
  }

  const saveConfig = async (engine: DbEngine, cfg: DBConfig) => {
    if (engine === 'mysql') {
      await api.post('/dbmgr/mysql-config', cfg)
      setMySQL(cfg)
    } else {
      await api.post('/dbmgr/pg-config', cfg)
      setPG(cfg)
    }
    toast.success('连接配置已保存')
    await refreshEngine(engine)
  }

  const testConnection = async (engine: DbEngine, cfg: DBConfig) => {
    try {
      return await api.post('/dbmgr/test', { engine, config: cfg }, { silent: true }) as { ok: boolean; latency_ms: number; version?: string }
    } catch (err) {
      throw new Error(errMsg(err, '连接失败'))
    }
  }

  const detectLocalHost = async (engine: DbEngine, cfg: DBConfig): Promise<DBConfig> => {
    const response = await api.get('/dbmgr/local-addresses', { silent: true }) as { addresses?: string[] }
    const addresses = Array.isArray(response?.addresses) ? response.addresses : []
    if (!addresses.length) throw new Error('没有发现可用于数据库连接的本机私网地址')
    let lastError = ''
    for (const host of addresses) {
      try {
        await testConnection(engine, { ...cfg, host })
        return { ...cfg, host }
      } catch (err) {
        lastError = errMsg(err, '连接失败')
      }
    }
    throw new Error('已检测 ' + addresses.length + ' 个本机私网地址，均未通过数据库连接认证' + (lastError ? '：' + lastError : ''))
  }

  const repairMysql = async () => {
    setRepairing(true)
    try {
      const result = await api.post('/dbmgr/mysql-repair', {}) as { message?: string }
      toast.success(result?.message || 'root 认证已修复')
      const cfg = await loadConfig()
      await refreshEngine('mysql')
      return cfg.mysql
    } catch {
      await refreshEngine('mysql', true)
      return undefined
    } finally { setRepairing(false) }
  }

  const installDb = async (kind: 'mysql' | 'mariadb' | 'postgresql') => {
    setInstalling(kind)
    const engine: DbEngine = kind === 'postgresql' ? 'pg' : 'mysql'
    try {
      const result = await api.post('/dbmgr/install-' + kind, {}, { timeout: 1500000 }) as { message?: string }
      toast.success(result?.message || '安装完成')
      await loadConfig()
      await refreshEngine(engine)
      void refreshEngine('mysql')
    } catch {
      // 拦截器已提示错误；安装超时/失败也可能已部分装好软件包，立即刷新真实状态供拉起/重试
      try {
        await loadConfig()
        await refreshEngine(engine, true)
        void refreshEngine('mysql')
      } catch { /* 保持原错误提示 */ }
    } finally { setInstalling(null) }
  }

  const controlService = async (engine: DbEngine, action: 'start' | 'restart') => {
    setInstalling('service')
    try {
      const kind = engine === 'pg' ? 'postgresql' : 'mysql'
      const result = await api.post('/dbmgr/service', { engine: kind, action }, { timeout: 180000 }) as { message?: string }
      toast.success(result?.message || '服务操作完成')
      await refreshEngine(engine, true)
    } catch {
      try { await refreshEngine(engine, true) } catch { /* 忽略二次刷新失败 */ }
    } finally { setInstalling(null) }
  }

  const uninstallDb = async (engine: DbEngine, removeData: boolean) => {
    setInstalling('uninstall')
    try {
      const kind = engine === 'mysql' ? 'mysql' : 'postgresql'
      const result = await api.post('/dbmgr/uninstall', { engine: kind, remove_data: removeData }, { timeout: 920000 }) as { message?: string }
      toast.success(result?.message || '卸载完成')
      await loadConfig()
      await refreshEngine(engine)
    } catch {
      try { await refreshEngine(engine, true) } catch { /* 忽略二次刷新失败 */ }
    } finally { setInstalling(null) }
  }

  const createDb = async (engine: DbEngine, input: { name: string; charset: string; collation: string; owner: string }) => {
    if (engine === 'mysql') {
      await api.post('/dbmgr/mysql/databases', { name: input.name, charset: input.charset, collation: input.collation })
    } else {
      await api.post('/dbmgr/pg/databases', { name: input.name, owner: input.owner || undefined })
    }
    toast.success(`数据库「${input.name}」已创建`)
    await refreshEngine(engine)
  }

  const dropDb = async (engine: DbEngine, name: string) => {
    const extra = engine === 'pg' ? '（将先断开该库现有连接后删除）' : ''
    try {
      await confirmBox({ title: '删除数据库', content: `确认永久删除数据库「${name}」${extra}？库内全部数据不可恢复，建议先备份！`, okText: '永久删除', danger: true })
    } catch { return }
    await api.delete(`/dbmgr/${engine}/databases/${encodeURIComponent(name)}`)
    toast.success(`已删除数据库「${name}」`)
    await refreshEngine(engine)
  }

  const createUser = async (engine: DbEngine, input: CreateUserInput) => {
    if (engine === 'mysql') {
      await api.post('/dbmgr/mysql/users', { name: input.name, host: input.host, password: input.password, db: input.db || undefined, preset: input.preset })
    } else {
      await api.post('/dbmgr/pg/users', { name: input.name, password: input.password, superuser: input.superuser, createdb: input.createdb })
      if (input.db) await api.post('/dbmgr/pg/grant', { user: input.name, db: input.db, preset: input.preset })
    }
    toast.success(`用户「${input.name}」已创建`)
    await refreshEngine(engine)
  }

  const changePassword = async (target: UserRef, password: string) => {
    if (target.engine === 'mysql') {
      const res = await api.post('/dbmgr/mysql/users/password', { name: target.name, host: target.host || '%', password }) as { config_updated?: boolean }
      toast.success(res.config_updated ? '密码已修改，并已同步更新面板连接配置' : '密码已修改')
      if (res.config_updated) await loadConfig()
    } else {
      const res = await api.post('/dbmgr/pg/users/password', { name: target.name, password }) as { config_updated?: boolean }
      toast.success(res.config_updated ? '密码已修改，并已同步更新面板连接配置' : '密码已修改')
      if (res.config_updated) await loadConfig()
    }
  }

  const fetchMysqlGrants = useCallback(async (user: string, host: string) => {
    return await api.get('/dbmgr/mysql/grants', { params: { user, host }, silent: true }) as { grants: string[]; scopes: GrantScope[] }
  }, [])

  const submitGrant = async (engine: DbEngine, input: GrantInput) => {
    if (engine === 'mysql') {
      await api.post('/dbmgr/mysql/grant', { user: input.user, host: input.host, db: input.db, preset: input.preset })
    } else {
      await api.post('/dbmgr/pg/grant', { user: input.user, db: input.db, preset: input.preset })
    }
    toast.success('权限已授予')
    await refreshEngine(engine)
  }

  const revokeGrant = async (input: { user: string; host: string; db: string }) => {
    await api.post('/dbmgr/mysql/revoke', input)
    toast.success('已收回该范围权限')
  }

  const dropUser = async (engine: DbEngine, name: string, host = '%') => {
    const label = engine === 'mysql' ? `${name}@${host}` : name
    try {
      await confirmBox({ title: '删除用户', content: `确认删除用户「${label}」？其持有的授权将一并失效。`, okText: '删除用户', danger: true })
    } catch { return }
    if (engine === 'mysql') {
      await api.delete(`/dbmgr/mysql/users/${encodeURIComponent(name)}/${encodeURIComponent(host)}`)
    } else {
      await api.delete(`/dbmgr/pg/users/${encodeURIComponent(name)}`)
    }
    toast.success(`已删除「${label}」`)
    await refreshEngine(engine)
  }

  const runBackup = async (engine: DbEngine, database: string) => {
    if (!database) { toast.warning('请选择要备份的数据库'); return }
    setBackingUpDb(`${engine}:${database}`)
    try {
      const result = await api.post('/dbmgr/backup', { engine, database }, { timeout: 1500000 }) as { file?: string }
      toast.success('备份完成：' + (result.file || ''))
      await loadBackups()
    } finally { setBackingUpDb(null) }
  }

  const downloadBackup = (row: BackupFile) => window.open('/api/dbmgr/backup/download?file=' + encodeURIComponent(row.file))

  const deleteBackup = async (row: BackupFile) => {
    try { await confirmBox({ title: '删除备份文件', content: `确认删除备份「${row.file}」？`, okText: '删除', danger: true }) } catch { return }
    await api.delete('/dbmgr/backup', { params: { file: row.file } })
    toast.success('备份已删除')
    await loadBackups()
  }

  const confirmRestore = async (row: BackupFile) => {
    await api.post('/dbmgr/backup/restore', { file: row.file, force: true }, { timeout: 1500000 })
    toast.success('数据库恢复完成')
    await refreshEngine(row.engine === 'pg' ? 'pg' : 'mysql')
  }

  const saveSchedule = async (input: ScheduleInput) => {
    const params = JSON.stringify({ engine: input.engine, database: input.database, keep: input.keep })
    const editing = scheduleDialog.editing
    if (input.id > 0 && editing) {
      await api.put(`/tasks/${input.id}`, {
        ...editing.raw,
        name: input.name || defaultScheduleName(input.engine, input.database),
        type: 'backup_db',
        spec: input.spec,
        command: '',
        params,
        timeout_sec: editing.raw.timeout_sec ?? 0,
        concurrent: editing.raw.concurrent ?? false,
        notify_fail: editing.raw.notify_fail ?? 0
      })
      toast.success('定时备份计划已更新')
    } else {
      await api.post('/tasks', {
        name: input.name || defaultScheduleName(input.engine, input.database),
        type: 'backup_db',
        spec: input.spec,
        command: '',
        params,
        timeout_sec: 0,
        concurrent: false,
        notify_fail: 0,
        enabled: true
      })
      toast.success('定时备份计划已创建并启用')
    }
    await loadSchedules()
  }

  const toggleSchedule = async (row: ScheduleItem) => {
    await api.post(`/tasks/${row.id}/toggle`)
    await loadSchedules()
  }

  const runSchedule = async (row: ScheduleItem) => {
    await api.post(`/tasks/${row.id}/run`)
    toast.info(`已触发「${row.name}」，稍后刷新查看结果`)
    window.setTimeout(() => { void loadSchedules(); void loadBackups() }, 4000)
  }

  const removeSchedule = async (row: ScheduleItem) => {
    try { await confirmBox({ title: '删除定时备份', content: `确认删除定时任务「${row.name}」？已生成的备份文件不会被删除。`, okText: '删除', danger: true }) } catch { return }
    await api.delete(`/tasks/${row.id}`)
    toast.success('定时计划已删除')
    await loadSchedules()
  }

  const copyText = (text: string, tip = '已复制') => {
    void navigator.clipboard?.writeText(text).then(() => toast.success(tip))
  }

  const runExport = async (input: { engine: DbEngine; database: string; dir: string }): Promise<ExportResult> => {
    const dir = normalizeExportDir(input.dir)
    const res = await api.post('/dbmgr/export', { engine: input.engine, database: input.database, dir }, { timeout: 1500000 }) as ExportResult
    const result = { ...res, dir: res.dir || dir }
    applyExportDir(result.dir)
    await loadBackups()
    toast.success(`导出完成：${result.file}`)
    return result
  }

  const downloadExported = (dir: string, file: string) => {
    window.open(exportDownloadUrl(dir, file))
  }

  const openExportFolder = useCallback((dir: string) => {
    const href = exportFolderHref(dir)
    if (page) void page.navigate(href)
    else window.location.href = href
  }, [page])

  const runImport = async (input: {
    engine: DbEngine
    database: string
    file?: File | null
    backupFile?: string
    serverPath?: string
    createDb: boolean
    onProgress?: (pct: number, label: string) => void
  }) => {
    const onProgress = input.onProgress || (() => {})
    let uploadedPath: string | undefined
    if (input.file) {
      const f = input.file
      const rawId = (crypto.randomUUID?.() || `${Math.random().toString(16).slice(2)}${Math.random().toString(16).slice(2)}`).replace(/-/g, '').toLowerCase()
      const uploadId = rawId.replace(/[^0-9a-f]/g, '0').padEnd(32, '0').slice(0, 32)
      const name = stageUploadName(uploadId, f.name)
      const target = `/tmp/${name}`
      const chunkSize = 5 * 1024 * 1024
      if (f.size > chunkSize * 4096) throw new Error('上传文件超过 20GB 上限')
      if (f.size <= 32 * 1024 * 1024) {
        const form = new FormData()
        form.append('file', f, name)
        form.append('path', '/tmp')
        await api.post('/files/upload', form, {
          headers: { 'Content-Type': 'multipart/form-data' },
          timeout: 600000,
          onUploadProgress: (e) => onProgress(Math.min(80, Math.round(((e.loaded || 0) / (f.size || 1)) * 80)), '正在上传 SQL 文件…')
        })
      } else {
        const total = Math.ceil(f.size / chunkSize)
        for (let index = 0; index < total; index++) {
          const blob = f.slice(index * chunkSize, (index + 1) * chunkSize)
          await api.post(`/files/upload-chunk?path=${encodeURIComponent(target)}&upload_id=${uploadId}&index=${index}&size=${blob.size}`, blob, { headers: { 'Content-Type': 'application/octet-stream' }, timeout: 600000 })
          onProgress(Math.min(80, Math.round(((index + 1) / total) * 80)), `正在上传分片 ${index + 1}/${total}…`)
        }
        await api.post('/files/upload-finish', { path: target, upload_id: uploadId, total, size: f.size }, { timeout: 300000 })
      }
      uploadedPath = target
    }
    onProgress(88, '正在执行 SQL 导入（大型库可能耗时较长）…')
    await api.post('/dbmgr/import', {
      engine: input.engine,
      database: input.database,
      file: input.backupFile || undefined,
      path: uploadedPath || input.serverPath || undefined,
      create_db: input.createDb,
      force: true,
      cleanup: !!uploadedPath
    }, { timeout: 1800000 })
    onProgress(100, '导入完成')
    toast.success(`已导入到数据库「${input.database}」`)
    await refreshEngine(input.engine)
    await loadBackups()
  }

  const activeEngine: DbEngine = tab === 'pg' ? 'pg' : 'mysql'
  const activeOverview = tab === 'backup' ? undefined : overview[activeEngine]

  return {
    tab, changeTab, subTab, setSubTab, activeEngine, activeOverview, overview,
    mysql, pg, dataLoading,
    mysqlData, pgData, refreshEngine, saveConfig, testConnection, detectLocalHost,
    sourcePolicy, installing, installDb, controlService, uninstallDb, uninstallOpen, setUninstallOpen, openUninstall: (engine: DbEngine) => { setUninstallEngine(engine); setUninstallOpen(true) }, uninstallEngine,
    repairing, repairMysql,
    connOpen, setConnOpen, connEngine, openConnection: (engine: DbEngine) => { setConnEngine(engine); setConnOpen(true) },
    dbDialogOpen, setDbDialogOpen, createDb,
    userDialogOpen, setUserDialogOpen, createUser,
    pwdTarget, setPwdTarget, changePassword,
    grantTarget, setGrantTarget, fetchMysqlGrants, submitGrant, revokeGrant,
    dropDb, dropUser,
    backups, backupsLoading, backingUpDb, runBackup, downloadBackup, deleteBackup, restoreTarget, setRestoreTarget, confirmRestore,
    schedules, schedulesLoading, scheduleDialog, setScheduleDialog, saveSchedule, toggleSchedule, runSchedule, removeSchedule, loadBackups, loadSchedules,
    exportDir, applyExportDir, exportFiles, exportFilesLoading, loadExportFiles, exportTarget, setExportTarget, importTarget, setImportTarget,
    runExport, downloadExported, openExportFolder, runImport,
    copyText
  }
}
