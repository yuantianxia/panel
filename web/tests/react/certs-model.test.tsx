import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const { apiMock, feedbackMock } = vi.hoisted(() => ({
  apiMock: { get: vi.fn(), post: vi.fn(), put: vi.fn(), delete: vi.fn() },
  feedbackMock: {
    toast: { success: vi.fn(), warning: vi.fn(), error: vi.fn(), info: vi.fn() },
    confirmBox: vi.fn(),
    promptBox: vi.fn()
  }
}))
vi.mock('../../src/api', () => ({ default: apiMock }))
vi.mock('../../src/feedback', () => feedbackMock)

import { issuePhase, renewBadge, useCertsModel } from '../../src/pages/Certs/useCertsModel'

// 初始加载在 window.setTimeout(0) 中触发，需 fake timers 显式推进（同 paidcert-model.test.tsx 模式）
const flush = () => act(async () => { await vi.advanceTimersByTimeAsync(0) })

// 挂载与打开抽屉的接口默认返回
const defaultGet = (url: string) => {
  if (url === '/certs') return []
  if (url === '/certs/cas') return [{ id: 'letsencrypt', name: "Let's Encrypt", has_staging: true }]
  if (url === '/certs/dns-providers') return [{ id: 'alidns', name: '阿里云 DNS', fields: [{ key: 'api_key', label: 'API Key', required: true }] }]
  if (url === '/dns/accounts') return [{ id: 3, name: '华为云主账户', provider: 'huaweicloud' }]
  if (url === '/dns/providers') return [{ id: 'huaweicloud', name: '华为云 DNS' }]
  return []
}

beforeEach(() => {
  vi.useFakeTimers()
  apiMock.get.mockReset().mockImplementation(defaultGet)
  apiMock.post.mockReset().mockResolvedValue({})
  apiMock.put.mockReset().mockResolvedValue({})
  apiMock.delete.mockReset().mockResolvedValue({})
  Object.values(feedbackMock.toast).forEach((fn) => fn.mockReset())
  feedbackMock.confirmBox.mockReset().mockResolvedValue({})
})

afterEach(() => {
  vi.useRealTimers()
})

const openDrawer = async () => {
  const { result } = renderHook(() => useCertsModel())
  await flush()
  act(() => { result.current.openIssue() })
  await flush()
  return result
}

describe('DNS-01 凭据来源（引用「域名解析」账户 vs 手动填写）', () => {
  it('打开抽屉加载域名解析账户与服务商映射，并触发环境预检', async () => {
    const result = await openDrawer()
    expect(result.current.dnsAccounts).toEqual([{ id: 3, name: '华为云主账户', provider: 'huaweicloud' }])
    expect(result.current.options.dnsAccounts).toEqual([{ value: '3', label: '华为云主账户（华为云 DNS）' }])
    const pfCalls = apiMock.post.mock.calls.filter(([url]) => url === '/certs/preflight')
    expect(pfCalls.length).toBe(1)
  })

  it('账户模式：payload 带 dns_account_id，不发明文凭据', async () => {
    const result = await openDrawer()
    act(() => {
      result.current.updateIssue('domains', 'example.com')
      result.current.updateIssue('email', 'a@b.example.com')
      result.current.updateIssue('challenge', 'dns01')
      result.current.updateIssue('dns_account_id', '3')
    })
    await act(async () => { await result.current.doIssue() })
    const calls = apiMock.post.mock.calls.filter(([url]) => url === '/certs/issue')
    expect(calls.length).toBe(1)
    const payload = calls[0][1]
    expect(payload.dns_account_id).toBe(3)
    expect(payload.dns_provider).toBeUndefined()
    expect(payload.dns_fields).toBeUndefined()
    expect(feedbackMock.toast.success).toHaveBeenCalled()
  })

  it('手动模式：payload 带 dns_provider/dns_fields，不发 dns_account_id', async () => {
    const result = await openDrawer()
    act(() => {
      result.current.updateIssue('domains', 'example.com')
      result.current.updateIssue('email', 'a@b.example.com')
      result.current.updateIssue('challenge', 'dns01')
      result.current.updateIssue('dns_mode', 'manual')
      result.current.updateIssue('dns_provider', 'huaweicloud')
      result.current.updateDNSField('access_key', 'AK')
    })
    await act(async () => { await result.current.doIssue() })
    const payload = apiMock.post.mock.calls.filter(([url]) => url === '/certs/issue')[0][1]
    expect(payload.dns_provider).toBe('huaweicloud')
    expect(payload.dns_fields).toEqual({ access_key: 'AK' })
    expect(payload.dns_account_id).toBeUndefined()
  })

  it('账户模式未选账户被拦截（不发请求）', async () => {
    const result = await openDrawer()
    act(() => {
      result.current.updateIssue('domains', 'example.com')
      result.current.updateIssue('email', 'a@b.example.com')
      result.current.updateIssue('challenge', 'dns01')
    })
    await act(async () => { await result.current.doIssue() })
    expect(feedbackMock.toast.warning).toHaveBeenCalled()
    expect(apiMock.post.mock.calls.filter(([url]) => url === '/certs/issue').length).toBe(0)
  })

  it('非 DNS 挑战不带任何 DNS 字段（WEB-11）', async () => {
    const result = await openDrawer()
    act(() => {
      result.current.updateIssue('domains', 'example.com')
      result.current.updateIssue('email', 'a@b.example.com')
    })
    await act(async () => { await result.current.doIssue() })
    const payload = apiMock.post.mock.calls.filter(([url]) => url === '/certs/issue')[0][1]
    expect(payload.challenge).toBe('http01')
    expect(payload.dns_account_id).toBeUndefined()
    expect(payload.dns_provider).toBeUndefined()
    expect(payload.dns_fields).toBeUndefined()
  })
})

describe('环境预检（公网 IP / 端口占用 / 域名解析）', () => {
  it('runPreflight 上报当前输入的域名并保存报告', async () => {
    apiMock.post.mockImplementation((url: string) => {
      if (url === '/certs/preflight') {
        return Promise.resolve({
          public_ips: ['1.94.177.173', 'fd00::1'],
          ports: { '80': { free: false, engine_label: 'Caddy', yieldable: true } },
          domains: [{ domain: 'example.com', is_ip: false, resolves: true, resolves_to_server: true }]
        })
      }
      return Promise.resolve({})
    })
    const result = await openDrawer()
    act(() => { result.current.updateIssue('domains', 'example.com') })
    await act(async () => { await result.current.runPreflight() })
    expect(apiMock.post.mock.calls.filter(([url]) => url === '/certs/preflight').length).toBe(2) // openIssue 1 次 + 手动 1 次
    expect(result.current.pf?.public_ips).toEqual(['1.94.177.173', 'fd00::1'])
    // fillPublicIP 只取 IPv4 填入
    act(() => { result.current.fillPublicIP() })
    expect(result.current.issue.domains).toBe('1.94.177.173')
  })
})

describe('部署弹窗目标网站列表（按域名匹配命中 + 多选批量部署）', () => {
  it('解包 entry.site 后只列出证书 SAN 覆盖的站点并全部预选', async () => {
    apiMock.get.mockImplementation((url: string) => {
      // /sites 实际返回 [{site, conf_exists}] 包装结构；此前直接当站点数组用，
      // name/domains/id 全为 undefined——下拉显示 "undefined (undefined)" 且 site_id 传 NaN
      if (url === '/sites') return [
        { site: { id: 7, name: 'mc 站', domains: 'mc.example.com' }, conf_exists: true },
        { site: { id: 8, name: 'www 站', domains: 'www.example.com' }, conf_exists: true },
        { site: { id: 9, name: '别的站', domains: 'other.com' }, conf_exists: true }
      ]
      return defaultGet(url)
    })
    const { result } = renderHook(() => useCertsModel())
    await flush()
    // 证书 domains SAN 全集含 *.example.com：覆盖单层子域 mc/www.example.com，
    // 不覆盖 other.com（异域）——匹配站点全部预选（批量部署默认铺满）
    await act(async () => {
      await result.current.openDeploy({ domain: 'example.com', domains: ['example.com', '*.example.com'], days_left: 89, source: 'acme' })
    })
    expect(result.current.options.sites).toEqual([
      { value: '7', label: 'mc 站（mc.example.com）' },
      { value: '8', label: 'www 站（www.example.com）' }
    ])
    expect(result.current.deploySites).toEqual(['7', '8'])
    // 取消一个再全选
    act(() => { result.current.toggleDeploySite('7') })
    expect(result.current.deploySites).toEqual(['8'])
    act(() => { result.current.setAllDeploySites(true) })
    expect(result.current.deploySites).toEqual(['7', '8'])
    act(() => { result.current.setAllDeploySites(false) })
    expect(result.current.deploySites).toEqual([])
  })

  it('无匹配站点时列表为空（弹窗展示告警提示）', async () => {
    apiMock.get.mockImplementation((url: string) => {
      if (url === '/sites') return [{ site: { id: 9, name: '别的站', domains: 'other.com' }, conf_exists: true }]
      return defaultGet(url)
    })
    const { result } = renderHook(() => useCertsModel())
    await flush()
    await act(async () => {
      await result.current.openDeploy({ domain: 'example.com', domains: ['example.com'], days_left: 89, source: 'acme' })
    })
    expect(result.current.options.sites).toEqual([])
    expect(result.current.deploySites).toEqual([])
  })

  it('doDeploy 批量提交 site_ids 并展示逐站结果', async () => {
    apiMock.get.mockImplementation((url: string) => {
      if (url === '/sites') return [
        { site: { id: 7, name: 'mc 站', domains: 'mc.example.com' }, conf_exists: true },
        { site: { id: 8, name: 'www 站', domains: 'www.example.com' }, conf_exists: true }
      ]
      return defaultGet(url)
    })
    apiMock.post.mockImplementation((url: string) => {
      if (url === '/sites/apply-cert') {
        return Promise.resolve({ results: [{ site_id: 7, site: 'mc 站', ok: true }, { site_id: 8, site: 'www 站', ok: false, error: 'conf 写入失败' }] })
      }
      return Promise.resolve({})
    })
    const { result } = renderHook(() => useCertsModel())
    await flush()
    await act(async () => {
      await result.current.openDeploy({ domain: 'example.com', domains: ['example.com', '*.example.com'], days_left: 89, source: 'acme' })
    })
    await act(async () => { await result.current.doDeploy() })
    const call = apiMock.post.mock.calls.filter(([url]) => url === '/sites/apply-cert')[0]
    expect(call[1]).toEqual({ site_ids: [7, 8], cert_domain: 'example.com', force_https: true })
    expect(result.current.deployResults).toEqual([
      { site_id: 7, site: 'mc 站', ok: true },
      { site_id: 8, site: 'www 站', ok: false, error: 'conf 写入失败' }
    ])
    expect(feedbackMock.toast.warning).toHaveBeenCalled()
  })

  it('未选站点被拦截（不发请求）', async () => {
    apiMock.get.mockImplementation((url: string) => {
      if (url === '/sites') return [{ site: { id: 7, name: 'mc 站', domains: 'mc.example.com' }, conf_exists: true }]
      return defaultGet(url)
    })
    const { result } = renderHook(() => useCertsModel())
    await flush()
    await act(async () => {
      await result.current.openDeploy({ domain: 'example.com', domains: ['example.com'], days_left: 89, source: 'acme' })
    })
    act(() => { result.current.setAllDeploySites(false) })
    await act(async () => { await result.current.doDeploy() })
    expect(feedbackMock.toast.warning).toHaveBeenCalled()
    expect(apiMock.post.mock.calls.filter(([url]) => url === '/sites/apply-cert').length).toBe(0)
  })

  it('doRedeploy 同步重部署已绑定站点', async () => {
    apiMock.post.mockImplementation((url: string) => {
      if (url === '/sites/redeploy-cert') {
        return Promise.resolve({ results: [{ site_id: 7, site: 'mc 站', ok: true }] })
      }
      return Promise.resolve({})
    })
    const { result } = renderHook(() => useCertsModel())
    await flush()
    await act(async () => {
      await result.current.openDeploy({ domain: 'example.com', domains: ['example.com'], days_left: 89, source: 'acme', bound_sites: ['mc 站'] })
    })
    await act(async () => { await result.current.doRedeploy() })
    const call = apiMock.post.mock.calls.filter(([url]) => url === '/sites/redeploy-cert')[0]
    expect(call[1]).toEqual({ cert_domain: 'example.com' })
    expect(result.current.deployResults?.[0].ok).toBe(true)
    expect(feedbackMock.toast.success).toHaveBeenCalled()
  })
})

describe('立即续期与自动续期徽标', () => {
  it('doRenew 经确认后 POST /certs/:domain/renew', async () => {
    const { result } = renderHook(() => useCertsModel())
    await flush()
    await act(async () => { await result.current.doRenew({ domain: 'example.com', days_left: 4, source: 'acme' }) })
    expect(feedbackMock.confirmBox).toHaveBeenCalled()
    const call = apiMock.post.mock.calls.filter(([url]) => url === '/certs/example.com/renew')[0]
    expect(call).toBeTruthy()
    expect(feedbackMock.toast.success).toHaveBeenCalled()
  })

  it('renewBadge：staging > 续期异常 > 自动续期；上传证书无徽标', () => {
    expect(renewBadge({ source: 'upload' })).toBeNull()
    expect(renewBadge({ source: 'acme', staging: true })?.label).toBe('staging')
    expect(renewBadge({ source: 'acme', renew: { last_error: '验证失败' } })).toMatchObject({ label: '续期异常', tone: 'danger' })
    expect(renewBadge({ source: 'acme' })).toMatchObject({ label: '自动续期', tone: 'ok' })
  })

  it('issuePhase 按耗时切换阶段文案', () => {
    expect(issuePhase(3, false)).toContain('ACME 订单')
    expect(issuePhase(30, true)).toContain('DNS')
    expect(issuePhase(130, false)).toContain('CA 签发')
  })
})

describe('ACME 配置管理（服务端加密存储与签发复用）', () => {
  it('应用已保存的自定义 Google 中继配置后，留空密文即可携带 profile_id 签发', async () => {
    const savedProfile = {
      id: 11,
      name: 'Google 中继生产',
      ca: 'custom',
      ca_dir: 'https://acme.hanyuxin.cv/google',
      email: 'ops@example.com',
      eab_kid: 'kid-123',
      has_eab_hmac: true,
      has_relay_token: true,
      default_challenge: 'http01',
      default_dns_account_id: 0,
      staging: false,
      is_default: true
    }
    apiMock.get.mockImplementation((url: string) => {
      if (url === '/certs/acme-profiles') return [savedProfile]
      if (url === '/certs/cas') return [
        { id: 'letsencrypt', name: "Let's Encrypt", has_staging: true },
        { id: 'custom', name: '自定义 ACME 目录', eab: true }
      ]
      return defaultGet(url)
    })

    const result = await openDrawer()
    expect(result.current.activeProfileId).toBe(11)
    expect(result.current.issue.ca).toBe('custom')
    expect(result.current.issue.ca_dir).toBe('https://acme.hanyuxin.cv/google')
    expect(result.current.issue.eab_hmac).toBe('')
    expect(result.current.issue.google_relay_token).toBe('')

    act(() => { result.current.updateIssue('domains', 'app.example.com') })
    await act(async () => { await result.current.doIssue() })

    const issueCall = apiMock.post.mock.calls.find(([url]) => url === '/certs/issue')
    expect(issueCall).toBeTruthy()
    expect(issueCall?.[1]).toMatchObject({
      profile_id: 11,
      ca: 'custom',
      ca_dir: 'https://acme.hanyuxin.cv/google',
      eab_kid: 'kid-123'
    })
    expect(issueCall?.[1].eab_hmac || '').toBe('')
    expect(issueCall?.[1].google_relay_token || '').toBe('')
  })

  it('从申请表单保存为新 ACME 配置并触发目录连通测试', async () => {
    apiMock.post.mockImplementation((url: string) => {
      if (url === '/certs/acme-profiles/probe') {
        return Promise.resolve({ ok: true, latency_ms: 42, external_account_required: true })
      }
      if (url === '/certs/acme-profiles') {
        return Promise.resolve({ id: 21, name: '内网 step-ca', ca: 'custom', ca_dir: 'https://ca.internal/directory' })
      }
      return Promise.resolve({})
    })
    const result = await openDrawer()
    act(() => {
      result.current.updateIssue('ca', 'custom')
      result.current.updateIssue('ca_dir', 'https://ca.internal/directory')
      result.current.updateIssue('email', 'sec@example.com')
      result.current.updateIssue('eab_kid', 'k1')
      result.current.updateIssue('eab_hmac', 'secret-hmac')
    })
    await act(async () => { await result.current.probeCurrentDirectory() })
    expect(result.current.probeResult).toMatchObject({ ok: true, latency_ms: 42, external_account_required: true })

    act(() => { result.current.openSaveCurrentAsProfile() })
    expect(result.current.profileDlg).toBe(true)
    act(() => { result.current.updateProfileDraft('name', '内网 step-ca') })
    await act(async () => { await result.current.submitProfile() })

    const createCall = apiMock.post.mock.calls.find(([url]) => url === '/certs/acme-profiles')
    expect(createCall?.[1]).toMatchObject({
      name: '内网 step-ca',
      ca: 'custom',
      ca_dir: 'https://ca.internal/directory',
      email: 'sec@example.com',
      eab_kid: 'k1',
      eab_hmac: 'secret-hmac'
    })
  })

  it('一键迁移旧版 localStorage 自定义 ACME 目录并清空旧缓存', async () => {
    window.localStorage.setItem('wm_acme_custom_dirs', JSON.stringify([
      { dir: 'https://acme.hanyuxin.cv/google', eab_kid: 'old-kid', eab_hmac: 'old-hmac', google_relay_token: 'old-tok' }
    ]))
    const { result } = renderHook(() => useCertsModel())
    await flush()
    expect(result.current.legacyCustomDirs).toHaveLength(1)

    await act(async () => { await result.current.migrateLegacyCustomDirs() })
    const createCall = apiMock.post.mock.calls.find(([url]) => url === '/certs/acme-profiles')
    expect(createCall?.[1]).toMatchObject({
      ca: 'custom',
      ca_dir: 'https://acme.hanyuxin.cv/google',
      eab_kid: 'old-kid',
      eab_hmac: 'old-hmac',
      google_relay_token: 'old-tok'
    })
    expect(result.current.legacyCustomDirs).toHaveLength(0)
    expect(window.localStorage.getItem('wm_acme_custom_dirs')).toBe('[]')
    window.localStorage.removeItem('wm_acme_custom_dirs')
  })
})
