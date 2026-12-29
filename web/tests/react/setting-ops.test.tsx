import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import OpsTab from '../../src/pages/Setting/OpsTab'

afterEach(cleanup)

const baseModel = {
  isAdmin: true,
  panelName: '云枢面板',
  panelInfo: { version: '0.42.276', listen: ':27958', arch: 'amd64', os: 'linux' },
  upInfo: { current: '0.42.276', remote: '0.42.276', arch: 'amd64', has_update: false, reachable: true },
  upMode: 'online',
  setUpMode: vi.fn(),
  upChecking: false,
  upApplying: false,
  upgrading: false,
  upManualBusy: false,
  upManualFile: null,
  upManifestFile: null,
  upManualSha: '',
  setUpManualSha: vi.fn(),
  upManualVersion: '',
  setUpManualVersion: vi.fn(),
  checkUpgrade: vi.fn(),
  applyUpgrade: vi.fn(),
  applyManualUpgrade: vi.fn(),
  onUpManualFileSelect: vi.fn(),
  onUpManifestSelect: vi.fn(),
  upProgress: null,
  loadSysSrc: vi.fn(),
  applySysSrc: vi.fn(),
  restoreSysSrc: vi.fn(),
  sysSrc: { pkg: 'apt', os_id: 'debian', os_ver: '13', current: 'deb.debian.org', backup: false, targets: [] },
  sysTarget: 'aliyun',
  setSysTarget: vi.fn(),
  sysTargetOptions: [{ label: '阿里云镜像站', value: 'aliyun' }],
  sysSrcBusy: false,
  sysSrcOut: '',
  dnsInfo: { servers: ['223.5.5.5'], resolv_servers: ['10.0.0.1'], mode: 'resolv.conf', mode_label: '直接写入 /etc/resolv.conf', mode_desc: '测试说明', backup: true },
  dnsInput: '223.5.5.5',
  setDnsInput: vi.fn(),
  dnsBusy: false,
  dnsPresets: [{ label: '腾讯 DNS', value: '119.29.29.29, 182.254.116.116' }],
  loadDns: vi.fn(),
  applyDns: vi.fn(),
  restoreDns: vi.fn(),
  loadInfo: vi.fn(),
  downloadBackup: vi.fn(),
  openRestoreDlg: vi.fn(),
  doRollback: vi.fn(),
  hasRollback: false,
  rollbackBusy: false,
  restoreDlg: false,
  setRestoreDlg: vi.fn(),
  restoring: false,
  doRestore: vi.fn(),
  restoreFile: null,
  onRestoreSelect: vi.fn(),
  restoreItems: ['db'],
  toggleRestoreItem: vi.fn(),
  restoreTask: null
} as any

describe('系统运维页：系统 DNS 与手动上传升级', () => {
  it('管理员可见系统 DNS 卡片与预设按钮联动', () => {
    const model = { ...baseModel, setDnsInput: vi.fn() }
    render(<OpsTab model={model} />)
    expect(screen.getByText('系统 DNS')).toBeTruthy()
    expect(screen.getByDisplayValue('223.5.5.5')).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: '腾讯 DNS' }))
    expect(model.setDnsInput).toHaveBeenCalledWith('119.29.29.29, 182.254.116.116')
    fireEvent.click(screen.getByRole('button', { name: '恢复原始 DNS' }))
  })

  it('切换到上传构建包升级模式展示文件选择与哈希输入', () => {
    const model = { ...baseModel, upMode: 'upload', upManualFile: new File(['x'], 'clupanel-linux-amd64') }
    render(<OpsTab model={model} />)
    expect(screen.getByText('1. 面板构建二进制')).toBeTruthy()
    expect(screen.getByText('clupanel-linux-amd64（0.00 MB）')).toBeTruthy()
    expect(screen.getByLabelText('期望 SHA256')).toBeTruthy()
    const btn = screen.getByRole('button', { name: '上传并升级' }) as HTMLButtonElement
    expect(btn.disabled).toBe(false)

    const seg = screen.getByRole('button', { name: '在线升级（CNB 清单）' })
    fireEvent.click(seg)
    expect(baseModel.setUpMode).toHaveBeenCalledWith('online')
  })

  it('未选择二进制时上传按钮禁用', () => {
    render(<OpsTab model={{ ...baseModel, upMode: 'upload' }} />)
    const btn = screen.getByRole('button', { name: '上传并升级' }) as HTMLButtonElement
    expect(btn.disabled).toBe(true)
  })

  it('非管理员不展示系统 DNS 与上传模式切换', () => {
    render(<OpsTab model={{ ...baseModel, isAdmin: false }} />)
    expect(screen.queryByText('系统 DNS')).toBeNull()
    expect(screen.queryByText('上传构建包升级')).toBeNull()
    expect(screen.getByText('面板在线升级')).toBeTruthy()
  })
})
