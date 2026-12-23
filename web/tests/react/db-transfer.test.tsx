import { act, fireEvent, render, renderHook, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const { apiMock, pageMock } = vi.hoisted(() => ({
  apiMock: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  pageMock: { navigate: vi.fn(), replaceQuery: vi.fn(), route: { path: '/databases', query: {} as Record<string, string>, params: {} } }
}))
vi.mock('../../src/api', () => ({ default: apiMock }))
vi.mock('../../src/app/page', () => ({ useOptionalPage: () => pageMock }))
vi.mock('../../src/feedback', () => ({
  toast: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), info: vi.fn() },
  confirmBox: vi.fn()
}))

import { useDatabasesModel } from '../../src/pages/Databases/useDatabasesModel'
import { DEFAULT_EXPORT_DIR, exportDownloadUrl, exportFolderHref, normalizeExportDir, sqlFileNameError, stageUploadName } from '../../src/pages/Databases/utils'
import { ExportDialog } from '../../src/pages/Databases/components/ExportDialog'
import { ImportDialog } from '../../src/pages/Databases/components/ImportDialog'

beforeEach(() => {
  localStorage.clear()
  apiMock.get.mockReset().mockImplementation(async (url: string) => {
    if (url === '/dbmgr/config') return { mysql: { host: '127.0.0.1', port: 3306, user: 'root', password: 'pw' } }
    if (url === '/dbmgr/overview') return { engine: 'mysql', listening: true, connected: true, addr: '127.0.0.1:3306' }
    if (url === '/dbmgr/export/list') return { dir: DEFAULT_EXPORT_DIR, files: [] }
    return []
  })
  apiMock.post.mockReset().mockResolvedValue({ ok: true })
  pageMock.navigate.mockReset()
  window.open = vi.fn()
})

describe('transfer utils', () => {
  it('builds folder jump and download URLs with encoded paths', () => {
    expect(normalizeExportDir('  /var/backups/clupanel/  ')).toBe('/var/backups/clupanel')
    expect(normalizeExportDir('')).toBe(DEFAULT_EXPORT_DIR)
    expect(exportFolderHref('/var/backups/my dir')).toBe('/files?path=%2Fvar%2Fbackups%2Fmy%20dir')
    expect(exportDownloadUrl('/var/backups/clupanel', 'db-mysql-a-20260101-010101.sql.gz')).toBe('/api/dbmgr/export/download?dir=%2Fvar%2Fbackups%2Fclupanel&file=db-mysql-a-20260101-010101.sql.gz')
  })

  it('validates sql file names and builds safe staged upload names', () => {
    expect(sqlFileNameError('dump.sql')).toBe('')
    expect(sqlFileNameError('DUMP.SQL.GZ')).toBe('')
    expect(sqlFileNameError('dump.tar.gz')).not.toBe('')
    expect(sqlFileNameError('')).not.toBe('')
    const staged = stageUploadName('abc123', '我的 dump 01.sql.gz')
    expect(staged).toMatch(/^abc123-.*\.sql\.gz$/)
    expect(staged).not.toContain(' ')
  })
})

describe('useDatabasesModel transfer actions', () => {
  it('runExport posts export, refreshes list and openExportFolder navigates to Files', async () => {
    const res = { file: 'db-mysql-app-20261223-120000.sql.gz', dir: DEFAULT_EXPORT_DIR, size: 2048, time: '2026-12-23 12:00:00' }
    apiMock.post.mockResolvedValueOnce(res)
    const { result } = renderHook(() => useDatabasesModel())
    await waitFor(() => expect(result.current.overview.mysql).toBeDefined())

    let got: typeof res | undefined
    await act(async () => { got = await result.current.runExport({ engine: 'mysql', database: 'app', dir: DEFAULT_EXPORT_DIR }) })
    expect(got).toEqual(res)
    expect(apiMock.post).toHaveBeenCalledWith('/dbmgr/export', { engine: 'mysql', database: 'app', dir: DEFAULT_EXPORT_DIR }, expect.objectContaining({ timeout: expect.any(Number) }))
    expect(localStorage.getItem('clupanel.db.exportDir')).toBe(DEFAULT_EXPORT_DIR)

    act(() => result.current.openExportFolder(DEFAULT_EXPORT_DIR))
    expect(pageMock.navigate).toHaveBeenCalledWith(`/files?path=${encodeURIComponent(DEFAULT_EXPORT_DIR)}`)
  })

  it('runImport uploads a small local sql file to /tmp and imports with cleanup', async () => {
    const { result } = renderHook(() => useDatabasesModel())
    await waitFor(() => expect(result.current.overview.mysql).toBeDefined())
    const file = new File(['CREATE TABLE t(id int);'], 'init.sql', { type: 'application/sql' })
    await act(async () => {
      await result.current.runImport({ engine: 'mysql', database: 'target_db', file, createDb: true })
    })
    const uploadCall = apiMock.post.mock.calls.find((c) => c[0] === '/files/upload')
    expect(uploadCall).toBeTruthy()
    expect(uploadCall?.[1]).toBeInstanceOf(FormData)
    const importCall = apiMock.post.mock.calls.find((c) => c[0] === '/dbmgr/import')
    expect(importCall?.[1]).toMatchObject({ engine: 'mysql', database: 'target_db', create_db: true, force: true, cleanup: true })
    expect(String((importCall?.[1] as { path?: string }).path || '')).toMatch(/^\/tmp\/[0-9a-f]{32}-init\.sql$/)
  })
})

describe('ExportDialog / ImportDialog', () => {
  it('ExportDialog shows folder shortcut link after export succeeds', async () => {
    const onOpenFolder = vi.fn()
    const onSubmit = vi.fn().mockResolvedValue({ file: 'db-mysql-app-20261223-120000.sql.gz', dir: DEFAULT_EXPORT_DIR, size: 100, time: '2026-12-23 12:00:00' })
    render(<ExportDialog target={{ engine: 'mysql', database: 'app' }} mysqlDbs={['app']} pgDbs={[]} defaultDir={DEFAULT_EXPORT_DIR} onClose={() => {}} onSubmit={onSubmit} onDownload={() => {}} onOpenFolder={onOpenFolder} />)

    fireEvent.click(await screen.findByRole('button', { name: /开始导出/ }))
    const jumpBtn = await screen.findByRole('button', { name: /打开所在文件夹/ })
    expect(screen.getAllByText(new RegExp(DEFAULT_EXPORT_DIR.replace(/\//g, '\\/'))).length).toBeGreaterThan(0)
    fireEvent.click(jumpBtn)
    expect(onOpenFolder).toHaveBeenCalledWith(DEFAULT_EXPORT_DIR)
    expect(onSubmit).toHaveBeenCalledWith({ engine: 'mysql', database: 'app', dir: DEFAULT_EXPORT_DIR })
  })

  it('ImportDialog blocks submit until risk confirmation switch is checked', async () => {
    const onSubmit = vi.fn().mockResolvedValue(undefined)
    const { container } = render(<ImportDialog target={{ engine: 'mysql', database: 'app' }} databases={['app']} backups={[]} onClose={() => {}} onSubmit={onSubmit} />)
    expect(container).toBeTruthy()

    const fileInput = await screen.findByLabelText('选择 SQL 文件')
    fireEvent.change(fileInput, { target: { files: [new File(['select 1;'], 'a.sql')] } })
    const submitBtn = screen.getByRole('button', { name: /开始导入/ })
    expect(submitBtn.hasAttribute('disabled') || (submitBtn as HTMLButtonElement).disabled).toBe(true)

    const switches = document.body.querySelectorAll('input[type="checkbox"]')
    expect(switches.length).toBeGreaterThanOrEqual(2)
    ;(switches[1] as HTMLInputElement).click()
    await waitFor(() => expect((submitBtn as HTMLButtonElement).disabled).toBe(false))
    fireEvent.click(submitBtn)
    await waitFor(() => expect(onSubmit).toHaveBeenCalled())
    expect(onSubmit.mock.calls[0][0]).toMatchObject({ engine: 'mysql', database: 'app', createDb: true })
  })
})
