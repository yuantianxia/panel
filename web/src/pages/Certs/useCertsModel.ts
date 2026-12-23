import { useEffect, useMemo, useState } from 'react'
import api from '../../api'
import { confirmBox, toast } from '../../feedback'
import { safeGetItem, safeSetItem } from '../../utils/safe-storage'

export interface CertRow {
  domain: string
  domains?: string[]
  not_after?: string
  days_left: number
  source: string
  ca?: string
  challenge?: string
  staging?: boolean
  panel_tls?: boolean
  auto_renew?: boolean
  issued_at?: string
  renew?: { last_attempt?: string; last_success?: string; last_error?: string }
  bound_sites?: string[]
}
export interface CertCA { id: string; name: string; doc?: string; eab?: string; has_staging?: boolean }
export interface CertDNSProvider { id: string; name: string; fields: Array<{ key: string; label: string; required?: boolean; secret?: boolean; textarea?: boolean; placeholder?: string }> }
export interface DnsAccountRef { id: number; name: string; provider: string }
export interface CertSite { id: number; name: string; domains: string }
export interface PreflightPort { free: boolean; engine_label?: string; yieldable?: boolean; file_challenge?: boolean }
export interface PreflightDomain { domain: string; is_ip?: boolean; private?: boolean; resolves?: boolean; resolved_addrs?: string[]; resolves_to_server?: boolean; warning?: string }
export interface PreflightReport { public_ips?: string[]; ports?: Record<string, PreflightPort>; domains?: PreflightDomain[] }
export interface DeployResult { site_id: number; site: string; ok: boolean; error?: string }
export interface IssueForm {
  domains: string
  email: string
  staging: boolean
  ca: string
  ca_dir: string // ca=custom 时的 ACME 目录 URL
  eab_kid: string
  eab_hmac: string
  google_relay_token: string
  challenge: string
  dns_mode: string // account（引用「域名解析」账户）| manual（手填凭据）
  dns_account_id: string
  dns_provider: string
  dns_fields: Record<string, string>
}

// ---- 自定义 ACME 目录记忆（WEB-06 口径：safe-storage 失败退内存 Map，不引入持久化框架）----
// wm_acme_custom_dirs：整条配置（目录 URL + 邮箱 + EAB + 网关令牌）收录为可复用列表
//（去重按目录 URL、上限 10 条，可手动删除），点击条目整条回填后可直接申请；
// wm_acme_email / wm_acme_ca / wm_acme_cadir：记住上次签发用的邮箱、CA 与目录 URL，重开抽屉免重填。
const CUSTOM_DIRS_KEY = 'wm_acme_custom_dirs'
const MAX_CUSTOM_DIRS = 10

// SavedCustomDir 一条已保存的自定义目录完整配置；旧版仅存 URL 字符串，加载时兼容为只含目录的条目
export interface SavedCustomDir {
  dir: string
  email?: string
  eab_kid?: string
  eab_hmac?: string
  google_relay_token?: string
}

// normalizeDirKey 目录去重口径：协议/主机忽略大小写、去掉末尾斜杠等书写差异；
// Google 中继的两个等价路径（/google 与 /acme/google/directory）归并到同一键，
// 避免同一 directory 因粘贴写法不同被存成两条
function normalizeDirKey(raw: string): string {
  const text = raw.trim()
  try {
    const url = new URL(text)
    url.protocol = url.protocol.toLowerCase()
    url.hostname = url.hostname.toLowerCase()
    if (isGoogleRelayDirectory(url.toString())) return 'https://acme.hanyuxin.cv/google'
    if (url.pathname.length > 1 && url.pathname.endsWith('/')) url.pathname = url.pathname.slice(0, -1)
    return url.toString()
  } catch { return text.toLowerCase() }
}

function loadCustomDirs(): SavedCustomDir[] {
  try {
    const arr = JSON.parse(safeGetItem(CUSTOM_DIRS_KEY, '[]'))
    if (!Array.isArray(arr)) return []
    // 按归一化目录去重，保留最后一次出现（最新保存的完整配置），修复历史重复条目
    const seen = new Map<string, SavedCustomDir>()
    for (const item of arr as any[]) {
      const dir = typeof item === 'string' ? item.trim() : typeof item?.dir === 'string' ? item.dir.trim() : ''
      if (!dir) continue
      const entry: SavedCustomDir = {
        dir,
        email: typeof item?.email === 'string' ? item.email : undefined,
        eab_kid: typeof item?.eab_kid === 'string' ? item.eab_kid : undefined,
        eab_hmac: typeof item?.eab_hmac === 'string' ? item.eab_hmac : undefined,
        google_relay_token: typeof item?.google_relay_token === 'string' ? item.google_relay_token : undefined
      }
      const key = normalizeDirKey(dir)
      seen.delete(key)
      seen.set(key, entry)
    }
    return [...seen.values()]
  } catch { return [] }
}

function initialIssue(): IssueForm {
  return {
    domains: '', email: safeGetItem('wm_acme_email'), staging: true,
    ca: safeGetItem('wm_acme_ca') || 'letsencrypt', ca_dir: safeGetItem('wm_acme_cadir'),
    eab_kid: '', eab_hmac: '', google_relay_token: '',
    challenge: 'http01', dns_mode: 'account', dns_account_id: '', dns_provider: 'alidns', dns_fields: {}
  }
}

function isGoogleRelayDirectory(raw: string): boolean {
  try {
    const url = new URL(raw.trim())
    const path = url.pathname.length > 1 && url.pathname.endsWith('/') ? url.pathname.slice(0, -1) : url.pathname
    return url.protocol === 'https:' && url.hostname.toLowerCase() === 'acme.hanyuxin.cv' &&
      !url.port && !url.username && !url.password && !url.search && !url.hash &&
      (path === '/google' || path === '/acme/google/directory')
  } catch { return false }
}

function requiresGoogleRelayToken(issue: IssueForm): boolean {
  if (issue.ca === 'google') return !issue.staging
  return issue.ca === 'custom' && isGoogleRelayDirectory(issue.ca_dir)
}

export function isIPStr(value: string): boolean {
  const text = value.trim()
  if (!text) return false
  const match = text.match(/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/)
  if (match) return match.slice(1).every((part) => Number(part) <= 255)
  return text.includes(':') && /^[0-9a-fA-F:]+$/.test(text) && text.length >= 2
}

export function sourceLabel(source: string): string {
  return ({ upload: '上传', acme: 'ACME', xinssl: '付费' } as Record<string, string>)[source] || source
}

// renewBadge 证书行"自动续期"列的状态徽标：null 显示 "—"。
// staging 优先级最高（测试环境证书不受信任）；其次续期异常；再是自动续期中。
export function renewBadge(row: Pick<CertRow, 'source' | 'staging' | 'auto_renew' | 'renew'>): { label: string; tone: 'ok' | 'warn' | 'danger'; tip?: string } | null {
  if (row.source !== 'acme') return null
  if (row.staging) return { label: 'staging', tone: 'warn', tip: '测试环境签发，不受浏览器信任；建议切回正式环境重签' }
  const err = row.renew?.last_error
  if (err) return { label: '续期异常', tone: 'danger', tip: `最近一次自动续期失败：${err}` }
  return { label: '自动续期', tone: 'ok', tip: '到期前自动续期，续期后自动同步站点与 CDN' }
}

// domainCoveredBy 站点域名是否被证书 SAN 覆盖（与后端 website.domainCovered 同口径）：
// 精确相等（大小写不敏感，IP 同口径）；证书泛域名 *.suffix 仅单层覆盖 foo.suffix
// （多级子域与裸域不受泛域名证书信任）；站点泛域名仅相等命中。
export function domainCoveredBy(host: string, sans: string[]): boolean {
  const h = host.trim().toLowerCase()
  if (!h) return false
  return sans.some((san) => {
    const s = san.trim().toLowerCase()
    if (!s) return false
    if (s === h) return true
    if (s.startsWith('*.') && !h.startsWith('*.')) {
      const suffix = s.slice(1) // ".example.com"
      const rest = h.endsWith(suffix) ? h.slice(0, -suffix.length) : ''
      return rest !== '' && !rest.includes('.')
    }
    return false
  })
}

// issuePhase 签发进行中的阶段提示文案（按已耗时秒数推进）。
export function issuePhase(sec: number, dns: boolean): string {
  if (sec < 10) return '正在提交 ACME 订单…'
  if (dns) return sec < 60 ? '已下发 DNS 验证记录，等待记录生效…' : '等待 DNS 记录生效并完成验证（可能需要数分钟）…'
  if (sec < 45) return '等待域名/IP 验证…'
  if (sec < 120) return '验证通过，等待 CA 签发证书…'
  return '仍在等待 CA 签发（最长 3 分钟），请勿关闭…'
}

export function useCertsModel() {
  const [certs, setCerts] = useState<CertRow[]>([])
  const [loading, setLoading] = useState(false)
  const [issueDlg, setIssueDlg] = useState(false)
  const [issuing, setIssuing] = useState(false)
  const [upDlg, setUpDlg] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [issue, setIssue] = useState<IssueForm>(initialIssue)
  const [customDirs, setCustomDirs] = useState<SavedCustomDir[]>(loadCustomDirs)
  const [dnsProviders, setDnsProviders] = useState<CertDNSProvider[]>([])
  const [dnsAccounts, setDNSAccounts] = useState<DnsAccountRef[]>([])
  const [dnsAccountProviders, setDNSAccountProviders] = useState<Array<{ id: string; name: string }>>([])
  const [cas, setCas] = useState<CertCA[]>([])
  const [pf, setPf] = useState<PreflightReport | null>(null)
  const [pfLoading, setPfLoading] = useState(false)
  const [deployDlg, setDeployDlg] = useState(false)
  const [deployRow, setDeployRow] = useState<CertRow | null>(null)
  const [sites, setSites] = useState<CertSite[]>([])
  const [deploySites, setDeploySites] = useState<string[]>([])
  const [deployForceHTTPS, setDeployForceHTTPS] = useState(true)
  const [deploying, setDeploying] = useState(false)
  const [deployResults, setDeployResults] = useState<DeployResult[] | null>(null)
  const [redeploying, setRedeploying] = useState(false)
  const [renewDomain, setRenewDomain] = useState('')
  const [up, setUp] = useState({ cert: '', key: '' })

  const expiringCount = certs.filter((cert) => (cert.days_left ?? 999) < 30).length
  const curCA = cas.find((ca) => ca.id === issue.ca)
  const needsGoogleRelayToken = requiresGoogleRelayToken(issue)
  const requiresEAB = curCA?.eab === 'required' || needsGoogleRelayToken
  const curDnsFields = dnsProviders.find((provider) => provider.id === issue.dns_provider)?.fields || []
  const isIPCert = issue.domains.split(/[,;\s]+/).filter(Boolean).some(isIPStr)
  const isDnsChallenge = !isIPCert && issue.challenge === 'dns01'
  const challengeOptions = [
    { label: 'HTTP-01', value: 'http01' },
    { label: 'TLS-ALPN-01', value: 'tlsalpn01' },
    { label: 'DNS-01', value: 'dns01', disabled: isIPCert }
  ]

  const loadCAs = async () => {
    // || []：接口 code=0 但 data 可能为 null（空库 gorm nil slice），直接 set 会引发渲染期 .filter/.map 崩溃
    try { setCas((await api.get('/certs/cas') as CertCA[]) || []) } catch { setCas([]) }
  }
  const loadDnsProviders = async () => {
    try { setDnsProviders((await api.get('/certs/dns-providers') as CertDNSProvider[]) || []) } catch { setDnsProviders([]) }
  }
  const loadDnsAccounts = async () => {
    // || []：接口 code=0 但 data 可能为 null（空库 gorm nil slice），直接 set 会引发渲染期 .filter/.map 崩溃
    try { setDNSAccounts((await api.get('/dns/accounts') as DnsAccountRef[]) || []) } catch { setDNSAccounts([]) }
    try { setDNSAccountProviders((await api.get('/dns/providers') as Array<{ id: string; name: string }>) || []) } catch { setDNSAccountProviders([]) }
  }
  // dnsProviderName 已内联进下方 options useMemo（依赖警告修复），此处不再单独定义。
  const load = async () => {
    setLoading(true)
    try { setCerts((await api.get('/certs') as CertRow[]) || []) } finally { setLoading(false) }
  }

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0)
    return () => window.clearTimeout(timer)
  }, [])

  useEffect(() => {
    if (!isIPCert) return
    const timer = window.setTimeout(() => setIssue((current) => ({ ...current, ca: 'letsencrypt', challenge: current.challenge === 'dns01' ? 'http01' : current.challenge })), 0)
    return () => window.clearTimeout(timer)
  }, [isIPCert])

  useEffect(() => {
    const timer = window.setTimeout(() => setIssue((current) => ({ ...current, dns_fields: {}, staging: cas.find((ca) => ca.id === current.ca)?.has_staging === false ? false : current.staging })), 0)
    return () => window.clearTimeout(timer)
  }, [issue.ca, cas])

  // 记忆的 CA id 在 CA 清单里已不存在（下架/改名）时回退默认，避免下拉显示裸 id
  useEffect(() => {
    if (!cas.length) return
    const timer = window.setTimeout(() => setIssue((current) => (cas.some((ca) => ca.id === current.ca) ? current : { ...current, ca: 'letsencrypt' })), 0)
    return () => window.clearTimeout(timer)
  }, [cas])

  useEffect(() => {
    const timer = window.setTimeout(() => setIssue((current) => ({ ...current, dns_fields: {} })), 0)
    return () => window.clearTimeout(timer)
  }, [issue.dns_provider])

  // 签发进行中：每秒推进已耗时（阶段提示按秒数切换）
  const [issueElapsed, setIssueElapsed] = useState(0)
  useEffect(() => {
    if (!issuing) return
    const t0 = Date.now()
    const timer = window.setInterval(() => setIssueElapsed(Math.floor((Date.now() - t0) / 1000)), 1000)
    return () => window.clearInterval(timer)
  }, [issuing])

  // runPreflight 环境预检：公网 IP、80/443 端口占用、域名解析/内网 IP 校验。
  // domains 缺省取当前输入框内容。
  const runPreflight = async (domains?: string) => {
    setPfLoading(true)
    try {
      const list = (domains ?? issue.domains).split(/[,;\s]+/).filter(Boolean)
      const rep = await api.post('/certs/preflight', { domains: list }) as PreflightReport
      setPf(rep || null)
    } catch { setPf(null) } finally { setPfLoading(false) }
  }

  // fillPublicIP 把预检出的第一个 IPv4 填进域名/IP 输入框（IP 证书快速入口）。
  const fillPublicIP = () => {
    const ip = pf?.public_ips?.find((item) => /^\d{1,3}(\.\d{1,3}){3}$/.test(item))
    if (!ip) return
    setIssue((current) => ({ ...current, domains: ip }))
  }

  const openIssue = () => {
    if (!dnsProviders.length) void loadDnsProviders()
    if (!cas.length) void loadCAs()
    void loadDnsAccounts() // 每次打开抽屉刷新：域名解析页可能刚添加过账户
    setIssue((current) => ({ ...current, google_relay_token: '' }))
    setIssueDlg(true)
    void runPreflight()
  }
  const setIssueDialogOpen = (open: boolean) => {
    setIssueDlg(open)
    if (!open) setIssue((current) => ({ ...current, google_relay_token: '' }))
  }
  const updateIssue = <K extends keyof IssueForm>(key: K, value: IssueForm[K]) => setIssue((current) => {
    const next = { ...current, [key]: value }
    if ((key === 'ca' || key === 'ca_dir' || key === 'staging') && !requiresGoogleRelayToken(next)) {
      next.google_relay_token = ''
    }
    return next
  })
  const updateDNSField = (key: string, value: string) => setIssue((current) => ({ ...current, dns_fields: { ...current.dns_fields, [key]: value } }))

  // rememberCustomDir 把一条完整配置收录进本地记忆（按归一化目录去重、上限 10 条）
  const rememberCustomDir = (entry: SavedCustomDir) => setCustomDirs((current) => {
    const key = normalizeDirKey(entry.dir)
    const next = [...current.filter((item) => normalizeDirKey(item.dir) !== key), entry].slice(-MAX_CUSTOM_DIRS)
    safeSetItem(CUSTOM_DIRS_KEY, JSON.stringify(next))
    return next
  })

  // saveCustomDir 手动保存当前填写的自定义目录全部配置（目录/邮箱/EAB/网关令牌），无需等签发成功
  const saveCustomDir = () => {
    const dir = issue.ca_dir.trim()
    if (!dir) return toast.warning('请先填写 ACME 目录 URL')
    rememberCustomDir({
      dir,
      email: issue.email.trim() || undefined,
      eab_kid: issue.eab_kid.trim() || undefined,
      eab_hmac: issue.eab_hmac.trim() || undefined,
      google_relay_token: issue.google_relay_token.trim() || undefined
    })
    safeSetItem('wm_acme_cadir', dir)
    toast.success('已保存该目录的全部配置（含邮箱、EAB 与网关令牌）')
  }

  // applyCustomDir 点击已保存条目：整条替换式填入（目录/邮箱/EAB/网关令牌），填完可直接申请。
  // 凭据严格按条目替换：条目里没存的 EAB/令牌一律清空，避免在多条配置间切换时串用上一条的凭据
  //（邮箱是全局身份要素，条目未存时保留当前值）。
  const applyCustomDir = (entry: SavedCustomDir) => setIssue((current) => ({
    ...current,
    ca: 'custom',
    ca_dir: entry.dir,
    email: entry.email || current.email,
    eab_kid: entry.eab_kid || '',
    eab_hmac: entry.eab_hmac || '',
    google_relay_token: isGoogleRelayDirectory(entry.dir) ? (entry.google_relay_token || '') : ''
  }))

  // removeCustomDir 删除一条已保存的自定义目录（仅本地列表，不影响已签发证书的续期）
  const removeCustomDir = (dir: string) => setCustomDirs((current) => {
    const next = current.filter((item) => item.dir !== dir)
    safeSetItem(CUSTOM_DIRS_KEY, JSON.stringify(next))
    return next
  })

  const openDeploy = async (row: CertRow) => {
    setDeployRow(row)
    setDeployResults(null)
    setDeployForceHTTPS(true)
    try {
      // /sites 返回 [{site, conf_exists}] 包装结构（同 Website 页解包口径）；不解包
      // name/domains/id 全为 undefined——部署下拉显示 "undefined (undefined)" 且
      // 选中值 site_id 传成 NaN
      const raw = await api.get('/sites') as Array<any>
      const all = (raw || []).map((entry) => (entry?.site ? entry.site : entry))
      // 只列出证书 SAN（domains，含主域兜底）覆盖的站点；全部预选——批量部署一次铺到位
      const sans = row.domains?.length ? row.domains : [row.domain]
      const matched = all.filter((site) => (site.domains || '').split(/[\s,;]+/).filter(Boolean).some((host: string) => domainCoveredBy(host, sans)))
      setSites(matched)
      setDeploySites(matched.map((site) => String(site.id)))
    } catch { setSites([]); setDeploySites([]) }
    setDeployDlg(true)
  }

  const toggleDeploySite = (id: string) => setDeploySites((current) => (current.includes(id) ? current.filter((item) => item !== id) : [...current, id]))
  const setAllDeploySites = (on: boolean) => setDeploySites(on ? sites.map((site) => String(site.id)) : [])

  // doDeploy 批量部署：一次请求把证书铺到全部选中站点（后端逐站校验覆盖并返回结果）
  const doDeploy = async () => {
    if (!deploySites.length) return toast.warning('请选择目标网站')
    setDeploying(true)
    try {
      const resp = await api.post('/sites/apply-cert', {
        site_ids: deploySites.map(Number), cert_domain: deployRow?.domain, force_https: deployForceHTTPS
      }) as { results?: DeployResult[] }
      const results = resp.results || []
      setDeployResults(results)
      const okCount = results.filter((r) => r.ok).length
      if (results.length && okCount === results.length) {
        toast.success(`已部署到 ${okCount} 个站点并启用 HTTPS`)
        setDeployDlg(false)
      } else if (okCount > 0) {
        toast.warning(`部署完成：${okCount}/${results.length} 个站点成功，其余见详情`)
      } else {
        toast.error('部署失败：所选站点域名均未被该证书覆盖')
      }
      void load()
    } finally { setDeploying(false) }
  }

  // doRedeploy 同步重部署：把该证书重新铺到所有已绑定站点（重新生成配置 + reload + CDN 推送）
  const doRedeploy = async () => {
    if (!deployRow) return
    setRedeploying(true)
    try {
      const resp = await api.post('/sites/redeploy-cert', { cert_domain: deployRow.domain }) as { results?: DeployResult[] }
      const results = resp.results || []
      setDeployResults(results)
      const okCount = results.filter((r) => r.ok).length
      if (results.length && okCount === results.length) toast.success(`已同步重部署 ${okCount} 个站点`)
      else toast.warning(`重部署完成：${okCount}/${results.length} 个站点成功，其余见详情`)
      void load()
    } finally { setRedeploying(false) }
  }

  // doRenew 立即续期：复用签发元数据与凭据引用，最长 3 分钟；成功后站点/CDN 自动同步
  const doRenew = async (row: CertRow) => {
    if (renewDomain) return
    try {
      await confirmBox({ title: '立即续期', content: `对「${row.domain}」立即发起 ACME 续期？最长需 3 分钟，成功后自动同步已绑定站点与 CDN。`, okText: '续期', cancelText: '取消' })
    } catch { return }
    setRenewDomain(row.domain)
    try {
      await api.post(`/certs/${encodeURIComponent(row.domain)}/renew`, {}, { timeout: 200000 })
      toast.success('续期成功，证书已换新并自动同步站点')
      void load()
    } finally { setRenewDomain('') }
  }

  const doIssue = async () => {
    if (!issue.domains || !issue.email) return toast.warning('请填写域名与邮箱')
    // 自定义 CA：目录 URL 必填（服务端也有预检校验）
    const customCA = issue.ca === 'custom'
    if (customCA && !issue.ca_dir.trim()) return toast.warning('自定义 CA 需填写 ACME 目录 URL')
    const needsRelayToken = requiresGoogleRelayToken(issue)
    if (needsRelayToken && !issue.google_relay_token.trim()) return toast.warning('请填写 Google ACME 网关令牌')
    const needsEAB = curCA?.eab === 'required' || needsRelayToken
    if (needsEAB && (!issue.eab_kid.trim() || !issue.eab_hmac.trim())) return toast.warning('Google ACME 需要填写 EAB KeyID 与 EAB HMAC Key')
    // WEB-11：DNS-01 必须把凭据来源送到接口（账户引用或手填凭据二选一），
    // 其他挑战类型不发送无关 DNS 秘密；IP 证书不支持 DNS-01。
    const dnsChallenge = !isIPCert && issue.challenge === 'dns01'
    if (dnsChallenge && issue.dns_mode === 'account' && !issue.dns_account_id) return toast.warning('请选择域名解析账户，或将凭据来源切换为手动填写')
    if (dnsChallenge && issue.dns_mode === 'manual' && !issue.dns_provider) return toast.warning('DNS-01 验证需选择 DNS 服务商')
    setIssuing(true)
    try {
      await api.post('/certs/issue', {
        domains: issue.domains.split(/[,;\s]+/).filter(Boolean), email: issue.email, staging: issue.staging,
        ca: issue.ca, eab_kid: issue.eab_kid || '', eab_hmac: issue.eab_hmac || '',
        ...(needsRelayToken ? { google_relay_token: issue.google_relay_token.trim() } : {}),
        challenge: isIPCert && issue.challenge === 'dns01' ? 'http01' : issue.challenge,
        ...(customCA ? { ca_dir: issue.ca_dir.trim() } : {}),
        ...(dnsChallenge
          ? issue.dns_mode === 'account'
            ? { dns_account_id: Number(issue.dns_account_id) } // 引用制：凭据后端运行时读取，不发明文
            : { dns_provider: issue.dns_provider, dns_fields: issue.dns_fields }
          : {})
      }, { timeout: 200000 })
      toast.success('签发成功，证书已加入列表')
      // 记住本次签发要素：邮箱/CA 恒久记忆；custom 目录把全部配置（含 EAB 与网关令牌）整条收录
      safeSetItem('wm_acme_email', issue.email)
      safeSetItem('wm_acme_ca', issue.ca)
      if (customCA) {
        const dir = issue.ca_dir.trim()
        safeSetItem('wm_acme_cadir', dir)
        rememberCustomDir({
          dir,
          email: issue.email.trim() || undefined,
          eab_kid: issue.eab_kid.trim() || undefined,
          eab_hmac: issue.eab_hmac.trim() || undefined,
          google_relay_token: issue.google_relay_token.trim() || undefined
        })
      }
      setIssueDialogOpen(false)
      void load()
      // 签发后直接进入部署弹窗（匹配站点已全选，一键铺开）；无匹配站点时弹窗会给出引导
      void openDeploy({ domain: issue.domains.split(/[,;\s]+/).filter(Boolean)[0], domains: issue.domains.split(/[,;\s]+/).filter(Boolean), days_left: 90, source: 'acme' })
    } finally { setIssuing(false) }
  }

  const doUpload = async () => {
    if (!up.cert || !up.key) return toast.warning('请填写证书与私钥')
    setUploading(true)
    try {
      await api.post('/certs/upload', { cert_pem: up.cert, key_pem: up.key })
      toast.success('已上传')
      setUpDlg(false)
      setUp({ cert: '', key: '' })
      void load()
    } finally { setUploading(false) }
  }

  const del = async (row: CertRow) => {
    try {
      await confirmBox({ title: '删除证书', content: `确认删除证书「${row.domain}」？引用它的站点需手动更换证书`, okText: '删除', cancelText: '取消', danger: true })
    } catch { return }
    await api.delete(`/certs/${row.domain}`)
    void load()
  }

  const options = useMemo(() => {
    const providerNames = new Map(dnsAccountProviders.map((provider) => [provider.id, provider.name]))
    return {
    ca: cas.map((ca) => ({ value: ca.id, label: ca.name })),
    dns: dnsProviders.map((provider) => ({ value: provider.id, label: provider.name })),
    dnsAccounts: dnsAccounts.map((account) => ({ value: String(account.id), label: `${account.name}（${providerNames.get(account.provider) || account.provider}）` })),
    sites: sites.map((site) => ({ value: String(site.id), label: site.domains ? `${site.name}（${site.domains}）` : `${site.name}` }))
    }
  }, [cas, dnsProviders, sites, dnsAccounts, dnsAccountProviders])


  // ---- 证书多格式下载 ----
  // 用 Button+Dialog 而非 DropdownMenu：操作列按钮同为 HeroButton 同规格，视觉完全统一；
  // 格式选择/PFX 密码在对话框完成，避免表格行内下拉菜单的样式覆盖与溢出问题。
  const [downDlg, setDownDlg] = useState(false)
  const [downRow, setDownRow] = useState<CertRow | null>(null)
  const [downFormat, setDownFormat] = useState('zip')
  const [downPass, setDownPass] = useState('')
  const [downBusy, setDownBusy] = useState(false)

  const openDownloadDlg = (row: CertRow) => {
    setDownRow(row)
    setDownFormat('zip')
    setDownPass('')
    setDownDlg(true)
  }

  const doDownload = async () => {
    if (!downRow) return
    setDownBusy(true)
    try {
      // iis 与 Tomcat pfx 同为 PKCS#12，后端单一入口
      const fmt = downFormat === 'iis' ? 'pfx' : downFormat
      const blob = await api.post(`/certs/${encodeURIComponent(downRow.domain)}/download`, { format: fmt, password: downPass }, { responseType: 'blob' }) as Blob
      const extMap: Record<string, string> = {
        pem: 'pem', key: 'key.pem', crt: 'cer',
        pfx: 'pfx', iis: 'pfx', jks: 'jks',
        zip: 'zip', apache: 'zip', nginx: 'zip', other: 'zip', root: 'crt'
      }
      const ext = extMap[downFormat] || downFormat
      const a = document.createElement('a')
      a.href = URL.createObjectURL(blob)
      a.download = `${downRow.domain.replace(/\*/g, '_')}.${ext}`
      a.click()
      URL.revokeObjectURL(a.href)
      toast.success(`已下载 ${a.download}`)
      setDownDlg(false)
    } catch (error) {
      toast.error((error as Error).message || '下载失败')
    } finally {
      setDownBusy(false)
    }
  }

  return {
    certs, loading, expiringCount, issue, curCA, curDnsFields, isIPCert, isDnsChallenge, challengeOptions, options, needsGoogleRelayToken, requiresEAB,
    customDirs, saveCustomDir, applyCustomDir, removeCustomDir,
    dnsAccounts, issueDlg, issuing, issueElapsed, upDlg, uploading, up,
    pf, pfLoading, runPreflight, fillPublicIP,
    deployDlg, deployRow, sites, deploySites, deployForceHTTPS, setDeployForceHTTPS, deploying, deployResults, redeploying,
    load, openIssue, updateIssue, updateDNSField, setIssueDialogOpen, setUpDlg, setUp,
    openDeploy, toggleDeploySite, setAllDeploySites, setDeployDlg, doDeploy, doRedeploy, doRenew, renewDomain,
    doIssue, doUpload, del,
    downDlg, setDownDlg, downRow, downFormat, setDownFormat, downPass, setDownPass, downBusy,
    openDownloadDlg, doDownload
  }
}
