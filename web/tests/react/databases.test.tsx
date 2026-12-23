import { act, renderHook, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { apiMock, confirmBoxMock } = vi.hoisted(() => ({
  apiMock: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  confirmBoxMock: vi.fn()
}))
vi.mock('../../src/api', () => ({ default: apiMock }))
vi.mock('../../src/feedback', () => ({
  toast: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), info: vi.fn() },
  confirmBox: confirmBoxMock
}))

import { useDatabasesModel } from '../../src/pages/Databases/useDatabasesModel'
import { collationOptions, genPassword, grantScopeDbName, identError, parseBackupTask, passwordError } from '../../src/pages/Databases/utils'
import type { RawCronTask } from '../../src/pages/Databases/types'

function mockBaseApi(overrides: Record<string, unknown> = {}) {
  apiMock.get.mockImplementation(async (url: string, cfg?: { params?: { engine?: string } }) => {
    if (url in overrides) return overrides[url]
    switch (url) {
      case '/dbmgr/config': return { mysql: { host: '127.0.0.1', port: 3306, user: 'root', password: 'secret' } }
      case '/dbmgr/overview': return cfg?.params?.engine === 'pg' ? { engine: 'pg', listening: false, connected: false, addr: '127.0.0.1:5432' } : { engine: 'mysql', listening: true, connected: true, addr: '127.0.0.1:3306', version: '8.0' }
      case '/dbmgr/mysql/databases': return [{ name: 'app', charset: 'utf8mb4', collation: 'utf8mb4_general_ci', size_bytes: 2048, tables: 5 }]
      case '/dbmgr/mysql/users': return [{ user: 'root', host: 'localhost', system: true, current: true }, { user: 'app', host: '%', system: false, current: false }]
      case '/dbmgr/backup/list': return []
      case '/tasks': return [{ id: 1, name: '备份MySQL_app', type: 'backup_db', spec: '0 3 * * *', params: '{"engine":"mysql","database":"app","keep":7}', enabled: true }, { id: 2, name: '其他任务', type: 'shell', spec: '0 1 * * *', params: '' }] as RawCronTask[]
      default: return []
    }
  })
}

beforeEach(() => {
  apiMock.get.mockReset()
  apiMock.post.mockReset().mockResolvedValue({})
  apiMock.put.mockReset().mockResolvedValue({})
  apiMock.delete.mockReset().mockResolvedValue({})
  confirmBoxMock.mockReset().mockResolvedValue('confirm')
})

describe('Databases utils', () => {
  it('validates identifiers and passwords, generates safe passwords', () => {
    expect(identError('app_db')).toBe('')
    expect(identError('1bad')).toBe('')
    expect(identError('bad name')).not.toBe('')
    expect(identError('')).not.toBe('')
    expect(passwordError('123')).not.toBe('')
    expect(passwordError('abcd ef')).not.toBe('')
    expect(passwordError('StrongPass#123')).toBe('')
    const pwd = genPassword(20)
    expect(pwd).toHaveLength(20)
    expect(/[A-Za-z]/.test(pwd[0])).toBe(true)
  })

  it('maps charsets and parses backup tasks and scopes', () => {
    expect(collationOptions('utf8mb4').map((o) => o.value)).toContain('utf8mb4_0900_ai_ci')
    expect(collationOptions('gbk')).toEqual([{ value: 'gbk_general_ci', label: 'gbk_general_ci' }])
    expect(grantScopeDbName('*.*')).toBe('*')
    expect(grantScopeDbName('`app`.*')).toBe('`app`')
    expect(parseBackupTask({ id: 3, name: 'x', type: 'shell', spec: '* * * * *', params: '' } as RawCronTask)).toBeNull()
    const parsed = parseBackupTask({ id: 4, name: 'x', type: 'backup_db', spec: '0 3 * * *', params: '{"engine":"pg","database":"pgdb","keep":3}', enabled: true } as RawCronTask)
    expect(parsed).toMatchObject({ engine: 'pg', database: 'pgdb', keep: 3 })
    expect(parseBackupTask({ id: 5, name: 'bad', type: 'backup_db', spec: '* * * * *', params: '{' } as RawCronTask)).toBeNull()
  })
})

describe('useDatabasesModel', () => {
  it('loads overview, databases, users and filters backup tasks', async () => {
    mockBaseApi()
    const { result } = renderHook(() => useDatabasesModel())
    await waitFor(() => expect(result.current.mysqlData.dbs).toHaveLength(1))
    expect(result.current.overview.mysql?.connected).toBe(true)
    expect(result.current.mysql.password).toBe('secret')
    expect(result.current.schedules).toHaveLength(1)
    expect(result.current.schedules[0]).toMatchObject({ id: 1, engine: 'mysql', database: 'app', keep: 7 })
  })

  it('marks overview error when overview request fails without clearing data wrongly', async () => {
    mockBaseApi()
    apiMock.get.mockImplementation(async (url: string, cfg?: { params?: { engine?: string } }) => {
      if (url === '/dbmgr/overview' && cfg?.params?.engine === 'mysql') throw { response: { data: { msg: 'Access denied for user' } } }
      if (url === '/dbmgr/config') return { mysql: {} }
      return []
    })
    const { result } = renderHook(() => useDatabasesModel())
    await waitFor(() => expect(result.current.overview.mysql?.connected).toBe(false))
    expect(result.current.overview.mysql?.error).toBe('Access denied for user')
    expect(result.current.mysqlData.dbs).toEqual([])
  })

  it('creates users with preset grants and protects user deletion confirmation', async () => {
    mockBaseApi()
    const { result } = renderHook(() => useDatabasesModel())
    await waitFor(() => expect(result.current.mysqlData.dbs).toHaveLength(1))
    await act(async () => {
      await result.current.createUser('mysql', { name: 'report', host: '%', password: 'Passw0rd!', db: 'app', preset: 'readonly', superuser: false, createdb: false })
    })
    expect(apiMock.post).toHaveBeenCalledWith('/dbmgr/mysql/users', { name: 'report', host: '%', password: 'Passw0rd!', db: 'app', preset: 'readonly' })

    confirmBoxMock.mockRejectedValueOnce('cancel')
    await act(async () => { await result.current.dropUser('mysql', 'report', '%') })
    expect(apiMock.delete).not.toHaveBeenCalled()

    await act(async () => { await result.current.dropUser('mysql', 'report', '%') })
    expect(apiMock.delete).toHaveBeenCalledWith('/dbmgr/mysql/users/report/%25')
  })

  it('changes tab and syncs engine query when page route exists', async () => {
    mockBaseApi()
    const { result } = renderHook(() => useDatabasesModel())
    await waitFor(() => expect(result.current.overview.mysql).toBeDefined())
    act(() => result.current.changeTab('backup'))
    expect(result.current.tab).toBe('backup')
    expect(result.current.activeOverview).toBeUndefined()
    act(() => result.current.changeTab('pg'))
    expect(result.current.tab).toBe('pg')
    expect(result.current.activeEngine).toBe('pg')
  })
})
