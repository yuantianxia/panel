export type DbEngine = 'mysql' | 'pg'
export type PageTab = DbEngine | 'backup'
export type EngineSubTab = 'databases' | 'users'
export type PrivPreset = 'all' | 'readwrite' | 'readonly'

export interface DBConfig {
  host: string
  port: number
  user: string
  password: string
  ssl_mode?: string
}

export interface EngineOverview {
  engine: DbEngine
  listening: boolean
  connected: boolean
  addr: string
  failure?: 'timeout' | 'network' | 'auth' | 'other'
  local_installed?: boolean
  service_state?: string
  version?: string
  error?: string
  uptime_seconds?: number
  max_connections?: number
  active_connections?: number
  total_size?: number
}

export interface MysqlDBInfo {
  name: string
  charset: string
  collation: string
  size_bytes: number
  tables: number
}

export interface MysqlUser {
  user: string
  host: string
  system?: boolean
  current?: boolean
}

export interface PgDBInfo {
  name: string
  owner: string
  encoding: string
  size_bytes: number
  connections: number
}

export interface PgUser {
  name: string
  superuser?: boolean
  createdb?: boolean
  createrole?: boolean
  system?: boolean
  current?: boolean
}

export interface GrantScope {
  scope: string
  privileges: string[]
}

export interface BackupFile {
  file: string
  engine: string
  database: string
  task_id?: number
  size: number
  time: string
}

export interface ExportResult {
  file: string
  dir: string
  size: number
  time: string
}

export interface RawCronTask {
  id: number
  name: string
  type: string
  spec: string
  command?: string
  params?: string
  enabled?: boolean
  next_run?: string
  last_run_at?: string
  last_status?: string
  timeout_sec?: number
  concurrent?: boolean
  notify_fail?: number
}

export interface ScheduleItem {
  raw: RawCronTask
  id: number
  name: string
  spec: string
  enabled: boolean
  next_run?: string
  last_status?: string
  engine: DbEngine
  database: string
  keep: number
}

export interface UserRef {
  engine: DbEngine
  name: string
  host?: string
  label: string
}
