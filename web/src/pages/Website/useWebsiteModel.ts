import { useEffect, useRef, useState } from 'react'
import api from '../../api'
import { usePage } from '../../app/page'
import { authStore } from '../../app/stores/auth'
import { useStore } from '../../app/stores/react'
import { confirmBox, toast } from '../../feedback'

export interface Site {
  id: number; name: string; type: 'static' | 'php' | 'proxy'; sub_type?: string; domains: string; root: string; php_socket?: string; upstream?: string
  locations?: string; ssl_cert?: string; ssl_key?: string; force_https?: boolean; dns_account_id?: number; access_mode?: string; enabled?: boolean; conf_exists?: boolean
  real_ip_header?: string; real_ip_from?: string; web_server?: string
}
export interface SiteForm {
  id: number; name: string; type: Site['type']; sub_type: string; domains: string; root: string; php_socket: string; upstream: string
  extra: Array<{ prefix: string; target: string }>; ssl_cert: string; force_https: boolean; dns_account_id: number; access_mode: string; web_server: string
}
export interface CDNConfig { provider: string; package_id: number | null; sold_package_id: number | null; origin_addr: string; origin_protocol: string; force_https: boolean; coverage: string; instance_id: string; plan_id: string; dns_account_id: number }

// CDN 厂商选项（与后端 providerList 对应）；cred = 凭据组（阿里云 ESA/CDN 共用 AccessKey）
export const CDN_PROVIDERS = [
  { id: 'hscdn', name: '恒枢云 SCDN', cred: 'hscdn' },
  { id: 'aliyun_esa', name: '阿里云 ESA', cred: 'aliyun' },
  { id: 'aliyun_cdn', name: '阿里云 CDN', cred: 'aliyun' },
  { id: 'tencent_eo', name: '腾讯云 EdgeOne', cred: 'tencent' },
] as const
export const CDN_PROVIDER_OPTIONS = CDN_PROVIDERS.map((p) => ({ value: p.id, label: p.name }))
export const CDN_COVERAGE_OPTIONS = [
  { value: 'global', label: '全球' },
  { value: 'cn', label: '中国大陆' },
  { value: 'except_cn', label: '全球（不含中国大陆）' },
]
export const cdnProviderName = (id: string): string => CDN_PROVIDERS.find((p) => p.id === id)?.name || id || '恒枢云 SCDN'
// 厂商 → 凭据组状态（GET /cdn/status 返回按凭据组分块：hscdn/aliyun/tencent）
export const cdnCredOf = (id: string): string => CDN_PROVIDERS.find((p) => p.id === id)?.cred || 'hscdn'
export function cdnCredValid(status: any, provider: string): boolean {
  const st = status?.[cdnCredOf(provider)] || (cdnCredOf(provider) === 'hscdn' ? status : {})
  return !!st.valid
}
export interface AccessRow { domain: string; dns: string; cdn: string; ok: boolean; msg: string }
export interface CertResult { ok: boolean; text: string }
export interface AntimapSiteRow { id: number; name: string; type: string; antimap: boolean; web_server?: string }
export interface EngineRow { name: string; label: string; family: string; unit: string; installed: boolean; version: string; conf_dir: string; conf_dir_ok: boolean; log_dir: string; running: boolean; running_known: boolean }
export interface InstallOptionsPayload {
  region: string; ip?: string
  engines: Record<string, { mirror: boolean; source: string }>
}
export interface EngineVersionsPayload { versions: string[]; source: string; mirror: boolean }

// 版本号标注：nginx 偶数次版本线=稳定线/奇数=主线；tengine 3.1.x=长期维护/3.2+=主线
export function versionNote(engine: string, v: string): string {
  const minor = Number(v.split('.')[1])
  if (Number.isNaN(minor)) return ''
  if (engine === 'nginx') return minor % 2 === 0 ? '稳定线' : '主线'
  if (engine === 'tengine') return minor >= 2 ? '主线' : '长期维护'
  return ''
}

// pollIssueTask 按任务号轮询签发后台状态直到终态（3.4）：success 返回
// {dir, domains}；failed 抛错（不重复发起签发，按结果对账）；页面切换提前中止。
async function pollIssueTask(task: string, alive?: () => boolean): Promise<{ dir: string; domains?: string[] }> {
  const deadline = Date.now() + 600000
  while (Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, 5000))
    if (alive && !alive()) throw new Error('页面已切换，签发仍在后台继续执行')
    const st: any = await api.get(`/certs/issue/status/${task}`)
    if (st?.status === 'success') return { dir: st.dir, domains: st.domains || [] }
    if (st?.status === 'failed') throw new Error(st.err || '签发失败')
  }
  throw new Error('签发任务超时仍在后台执行，稍后可在「SSL 证书」页确认结果后到站点编辑绑定')
}

// 引擎展示名与派生状态（/sites/webservers 行 → 状态条 / 徽标 / 校验提示文案）
export function engineLabelOf(name?: string): string {
  return ({ nginx: 'Nginx', openresty: 'OpenResty', tengine: 'Tengine', caddy: 'Caddy', apache: 'Apache' } as Record<string, string>)[name || 'nginx'] || name || 'Nginx'
}
export function engineStatusLabel(e?: EngineRow | null): string {
  if (!e || !e.installed) return `${engineLabelOf(e?.name)} 未安装`
  return `${engineLabelOf(e.name)} ${e.running ? '运行中' : '已停止'}`
}
export function engineTone(e?: EngineRow | null): 'ok' | 'warn' | 'danger' {
  if (!e || !e.installed) return 'danger'
  return e.running ? 'ok' : 'warn'
}
export function engineCheckHint(name?: string): string {
  return ({ nginx: 'nginx -t', openresty: 'nginx -t', tengine: 'nginx -t', caddy: 'caddy validate', apache: 'apachectl configtest' } as Record<string, string>)[name || 'nginx'] || '配置校验'
}

// 安装弹窗的地域提示：region 为后端探测的服务器出口位置（cn/intl/unknown）
export function installRegionText(payload: InstallOptionsPayload | null): string {
  if (!payload) return '正在检测服务器位置…'
  if (payload.region === 'cn') return `已检测服务器出口 IP ${payload.ip || ''} 位于中国大陆，自动模式使用镜像站（中科大）`
  if (payload.region === 'intl') return '已检测服务器位于海外，自动模式使用官方源'
  return '未能检测服务器位置，自动模式使用官方源'
}

// 请求头（CDN 真实 IP）预设：覆盖主流 CDN 透传头，其余走「自定义…」
export const realIPPresets = ['X-Forwarded-For', 'X-Real-IP', 'CF-Connecting-IP', 'True-Client-IP']
export const REALIP_CUSTOM = '__custom__'

const AUTO_CERT = '__auto__'
const emptyForm = (): SiteForm => ({ id: 0, name: '', type: 'static', sub_type: '', domains: '', root: '', php_socket: '', upstream: '', extra: [], ssl_cert: '', force_https: false, dns_account_id: 0, access_mode: 'direct', web_server: 'nginx' })
const emptyCDN = (): CDNConfig => ({ provider: 'hscdn', package_id: null, sold_package_id: null, origin_addr: '', origin_protocol: 'follow', force_https: true, coverage: 'global', instance_id: '', plan_id: '', dns_account_id: 0 })
const actionNames: Record<string, string> = { create: '新建', update: '已更新', skip: '无变更', delete: '已删除', failed: '失败' }

export function siteCategory(site: Site): string {
  if (site.type === 'proxy') return 'proxy'
  if (site.type === 'php') return 'php'
  if (site.type === 'static') return 'html'
  return site.sub_type || 'other'
}
export function siteTypeLabel(site: Site): string {
  if (site.sub_type) return ({ java: 'Java', node: 'Node', go: 'Go', python: 'Python', dotnet: '.Net', other: '其他' } as Record<string, string>)[site.sub_type] || site.sub_type
  return ({ static: 'HTML', php: 'PHP', proxy: '反代' } as Record<string, string>)[site.type] || site.type
}
export function certDomains(value: string): string[] {
  const output: string[] = []
  for (const domain of value.toLowerCase().split(/[ ,;\n]+/)) {
    const trimmed = domain.trim()
    if (!trimmed || !trimmed.includes('.') || /^\d{1,3}(\.\d{1,3}){3}$/.test(trimmed) || trimmed.includes(':')) continue
    if (!output.includes(trimmed)) output.push(trimmed)
  }
  return output
}
export function buildAccessRows(kind: 'direct' | 'cdn', result: any): AccessRow[] {
  if (kind === 'direct') return (result || []).map((item: any) => ({ domain: item.domain, dns: item.status === 'success' ? `A → ${item.value}（${actionNames[item.action] || item.action}）` : `失败：${item.message || '未知错误'}`, cdn: '—', ok: item.status === 'success', msg: '' }))
  const rows: AccessRow[] = []
  for (const item of result?.items || []) {
    const dns = (result?.dns || []).find((entry: any) => entry.domain === item.domain && entry.action !== 'delete') || (result?.dns || []).find((entry: any) => entry.domain === item.domain)
    const cdn = item.action === 'failed' ? `开通失败：${item.error}` : item.action === 'created' ? `已开通 → ${item.cname}` : item.action === 'exists' ? '已开通（此前已建）' : '—'
    const verify = item.verify ? `；解析验证：${item.verify}` : ''
    const dnsText = (!dns ? '未执行（未选 DNS 账户，需手动配置 CNAME）' : dns.status === 'success' ? `CNAME → ${dns.value}（${actionNames[dns.action] || dns.action}）` : `失败：${dns.message || '未知错误'}`) + verify
    rows.push({ domain: item.domain, dns: dnsText, cdn, ok: item.action !== 'failed' && (!dns || dns.status === 'success'), msg: (item.warnings || []).join('；') })
  }
  return rows
}
function phpSocketOf(runtime: any): string {
  if (runtime.binary === 'php-fpm') return '/run/php-fpm/www.sock'
  return runtime.binary ? `/run/php/${runtime.binary}.sock` : `/run/php/php${runtime.version}-fpm.sock`
}

export function useWebsiteModel() {
  const page = usePage()
  const auth = useStore(authStore)
  const [engines, setEngines] = useState<EngineRow[]>([])
  const [defaultEngine, setDefaultEngine] = useState('nginx')
  const [engDlg, setEngDlg] = useState(false)
  const [sites, setSites] = useState<Site[]>([])
  const [seg, setSeg] = useState('all')
  const [subFilter, setSubFilter] = useState('')
  const [certs, setCerts] = useState<Array<{ domain: string }>>([])
  const [dnsAccounts, setDNSAccounts] = useState<Array<{ id: number; name: string; provider: string }>>([])
  const [dnsProviders, setDNSProviders] = useState<Array<{ id: string; name: string }>>([])
  const [phpRt, setPhpRt] = useState<any[]>([])
  const [cdnStatus, setCDNStatus] = useState<any>({})
  const [cdnMap, setCDNMap] = useState<Record<number, any[]>>({})
  const [cdnCfg, setCDNCfg] = useState<CDNConfig>(emptyCDN)
  const [certEmail, setCertEmail] = useState(() => localStorage.getItem('wm_acme_email') || '')
  const [loading, setLoading] = useState(false)
  const [dlg, setDlg] = useState(false)
  const [saving, setSaving] = useState(false)
  const [form, setForm] = useState<SiteForm>(emptyForm)
  const [acting, setActing] = useState('') // `${engine}/${action}`：per-engine 操作 loading
  const [instDlg, setInstDlg] = useState(false)
  const [instEngine, setInstEngine] = useState('')
  const [instOpts, setInstOpts] = useState<InstallOptionsPayload | null>(null)
  const [instVersions, setInstVersions] = useState<EngineVersionsPayload | null>(null)
  const [instVersion, setInstVersion] = useState('')
  const [instSource, setInstSource] = useState('auto')
  const [instBusy, setInstBusy] = useState(false)
  const [importing, setImporting] = useState(false)
  const [arDlg, setArDlg] = useState(false)
  const [arRows, setArRows] = useState<AccessRow[]>([])
  const [arCert, setArCert] = useState<CertResult | null>(null)
  const editorSequence = useRef(0)
  const [logDlg, setLogDlg] = useState(false)
  const [logSite, setLogSite] = useState('')
  const [logSiteId, setLogSiteId] = useState(0)
  const [logType, setLogType] = useState('access')
  const [logEngine, setLogEngine] = useState('nginx')
  const [logContent, setLogContent] = useState('')
  const [logLoading, setLogLoading] = useState(false)
  const logSequence = useRef(0)
  const [confDlg, setConfDlg] = useState(false)
  const [confEngine, setConfEngine] = useState('nginx') // 配置弹窗当前浏览的引擎
  const [confList, setConfList] = useState<any[]>([])
  const [confLoading, setConfLoading] = useState(false)
  const [confEditDlg, setConfEditDlg] = useState(false)
  const [confEditFile, setConfEditFile] = useState<any>({})
  const [confContent, setConfContent] = useState('')
  const [confSaving, setConfSaving] = useState(false)
  const confSequence = useRef(0)
  const [cdnDlg, setCdnDlg] = useState(false)
  const [cdnSite, setCdnSite] = useState<Site | null>(null)
  const [cdnBindings, setCdnBindings] = useState<any[]>([])
  const [cdnSyncAccount, setCdnSyncAccount] = useState('')
  const [cdnApplying, setCDNApplying] = useState(false)
  const [cdnRefreshing, setCDNRefreshing] = useState(false)
  const cdnSequence = useRef(0)
  const [cdnOptions, setCdnOptions] = useState<{ instances?: any[]; plans?: any[] }>({})
  const [cdnOptionsLoading, setCdnOptionsLoading] = useState(false)
  const [bakDlg, setBakDlg] = useState(false)
  const [bakSite, setBakSite] = useState<Site | null>(null)
  const [siteBackups, setSiteBackups] = useState<any[]>([])
  const [bakLoading, setBakLoading] = useState(false)
  const [bakCreating, setBakCreating] = useState(false)
  const [uploadBakFile, setUploadBakFile] = useState<File | null>(null)
  const backupSequence = useRef(0)
  const [trafficDlg, setTrafficDlg] = useState(false)
  const [trafficSite, setTrafficSite] = useState('')
  const [trafficDays, setTrafficDays] = useState(7)
  const [trafficSummary, setTrafficSummary] = useState<any>({ enabled: true, today: {}, total: {}, days: [], series: [] })
  const [trafficIPs4, setTrafficIPs4] = useState<any[]>([])
  const [trafficTotal4, setTrafficTotal4] = useState(0)
  const [trafficPage4, setTrafficPage4] = useState(1)
  const [trafficIPs6, setTrafficIPs6] = useState<any[]>([])
  const [trafficTotal6, setTrafficTotal6] = useState(0)
  const [trafficPage6, setTrafficPage6] = useState(1)
  const [trafficIPLoading, setTrafficIPLoading] = useState(false)
  const [trafficExporting, setTrafficExporting] = useState('')
  const [trafficSort, setTrafficSort] = useState('hits')
  const [trafficQ, setTrafficQ] = useState('')
  const [trafficRefreshing, setTrafficRefreshing] = useState(false)
  const trafficSequence = useRef(0)
  // 默认页面模板（新建站点占位页自定义：index.html / 404.html，空 = 内置默认）
  const [tplDlg, setTplDlg] = useState(false)
  const [tplIndexHTML, setTplIndexHTML] = useState('')
  const [tpl404HTML, setTpl404HTML] = useState('')
  const [tplSaving, setTplSaving] = useState(false)
  // 反测绘与蜜罐（404 归一 + 慢速陷阱 + canary 令牌 + 自动封禁）
  const [antimapDlg, setAntimapDlg] = useState(false)
  const [antimapInstalled, setAntimapInstalled] = useState(false)
  const [antimapSites, setAntimapSites] = useState<AntimapSiteRow[]>([])
  const [antimapLoading, setAntimapLoading] = useState(false)
  const [antimapActing, setAntimapActing] = useState('') // 'deploy-<id>' | 'remove-<id>' | 'uninstall'
  // 请求头（CDN 真实 IP，每站点独立配置）：hdrHeader ''=不启用 | 预设 | REALIP_CUSTOM
  const [hdrDlg, setHdrDlg] = useState(false)
  const [hdrSite, setHdrSite] = useState<Site | null>(null)
  const [hdrHeader, setHdrHeader] = useState('')
  const [hdrCustom, setHdrCustom] = useState('')
  const [hdrFrom, setHdrFrom] = useState('')
  const [hdrSaving, setHdrSaving] = useState(false)

  const typeFilter = subFilter || seg
  const engineOf = (name?: string) => engines.find((engine) => engine.name === (name || 'nginx'))
  const logDirOf = (name?: string) => engineOf(name)?.log_dir || '/var/log/nginx'
  const filteredSites = typeFilter === 'all' ? sites : sites.filter((site) => siteCategory(site) === typeFilter)
  const catCounts = sites.reduce<Record<string, number>>((counts, site) => { const category = siteCategory(site); counts[category] = (counts[category] || 0) + 1; return counts }, { all: sites.length })
  const cdnTotal = Object.values(cdnMap).reduce((total, list) => total + (Array.isArray(list) ? list.length : 0), 0)
  const phpOptions = phpRt.map((runtime) => ({ value: phpSocketOf(runtime), version: String(runtime.version || '') })).sort((left, right) => {
    const a = left.version.split('.').map(Number); const b = right.version.split('.').map(Number)
    return (b[0] || 0) - (a[0] || 0) || (b[1] || 0) - (a[1] || 0)
  })
  // 每份购买记录一项，不做 package_id 合并：同一套餐存在多份购买记录时上游要求
  // 明确选择其中一份（2026-12-10 报障）。按到期合并展示会让用户误以为上游只有
  // 一份套餐。过滤已过期的记录。
  const cdnPackages: any[] = (cdnStatus.packages || []).filter((item: any) => item?.package_id && !(item.expires_at && new Date(item.expires_at) <= new Date()))
  // 下拉 value 用记录唯一 id（SelectField 的 key/id 不允许重复，两份三网BGP 的
  // package_id 相同会冲突）。上游文档（/docs/api/，2026-12-01 版）：创建/修改均支持
  // package_id（基础套餐）+ sold_package_id（本次购买记录）双字段消歧，同款多份
  // 必须明确选择；仅传产品 package_id 且候选不唯一时报「多份购买记录」。
  const pkgOptionValue = (item: any) => String(item.id ?? item.package_id)
  // 回显优先按已选购买记录（sold_package_id）精确匹配，回退按产品 id 匹配第一条
  const cdnPackageValue = cdnCfg.package_id == null ? '' : pkgOptionValue(
    (cdnCfg.sold_package_id && cdnPackages.find((item: any) => Number(item.id) === cdnCfg.sold_package_id)) ||
    cdnPackages.find((item: any) => item.package_id === cdnCfg.package_id) ||
    { package_id: cdnCfg.package_id }
  )
  const setCDNPackage = (recordValue: string) => {
    const record = cdnPackages.find((item: any) => pkgOptionValue(item) === recordValue)
    setCDNCfg((current: CDNConfig) => ({
      ...current,
      package_id: record ? Number(record.package_id) : recordValue ? Number(recordValue) : null,
      sold_package_id: record && record.id != null ? Number(record.id) : null
    }))
  }

  const loadCdnMap = async () => {
    try { const list = await api.get('/cdn/bindings') as any[]; const map: Record<number, any[]> = {}; for (const binding of list || []) (map[binding.site_id] = map[binding.site_id] || []).push(binding); setCDNMap(map) } catch { setCDNMap({}) }
  }
  const loadCdnStatus = async () => { try { setCDNStatus(await api.get('/cdn/status')) } catch { setCDNStatus({}) } }
  // zone 型厂商（ESA/EdgeOne）接入时需要套餐/实例列表
  const loadCdnOptions = async (provider: string) => {
    if (provider !== 'aliyun_esa' && provider !== 'tencent_eo') { setCdnOptions({}); return }
    setCdnOptionsLoading(true)
    try { setCdnOptions((await api.get('/cdn/options', { params: { provider } }) as any) || {}) } catch { setCdnOptions({}) } finally { setCdnOptionsLoading(false) }
  }
  const setCDNProvider = (provider: string) => { setCDNCfg((current: CDNConfig) => ({ ...current, provider })); void loadCdnOptions(provider) }
  const load = async () => {
    setLoading(true)
    try {
      try {
        const ws = await api.get('/sites/webservers') as { engines?: EngineRow[]; default?: string }
        setEngines(ws.engines || [])
        setDefaultEngine(ws.default || 'nginx')
      } catch { setEngines([]) }
      const raw = await api.get('/sites') as any[]
      setSites((raw || []).map((entry) => entry?.site ? { ...entry.site, conf_exists: entry.conf_exists } : entry))
      try { setCerts((await api.get('/certs') as Array<{ domain: string }>) || []) } catch { setCerts([]) }
      try { const runtimes = await api.get('/runtimes') as any[]; setPhpRt(runtimes.find((runtime) => runtime.key === 'php')?.installed || []) } catch { setPhpRt([]) }
      try { setDNSAccounts((await api.get('/dns/accounts') as typeof dnsAccounts) || []) } catch { setDNSAccounts([]) }
      try { setDNSProviders((await api.get('/dns/providers') as typeof dnsProviders) || []) } catch { setDNSProviders([]) }
      void loadCdnMap()
      void loadCdnStatus()
    } finally { setLoading(false) }
  }
  useEffect(() => { const timer = window.setTimeout(() => void load(), 0); return () => window.clearTimeout(timer)
    // 站点数据只在挂载时加载，操作后由显式 refresh/load 更新。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  const beginEditor = () => { editorSequence.current++; setSaving(false); setArDlg(false); setArRows([]); setArCert(null) }
  const updateForm = <K extends keyof SiteForm>(key: K, value: SiteForm[K]) => setForm((current) => ({ ...current, [key]: value }))
  const updateExtra = (index: number, key: 'prefix' | 'target', value: string) => setForm((current) => ({ ...current, extra: current.extra.map((item, itemIndex) => itemIndex === index ? { ...item, [key]: value } : item) }))
  const openCreate = (category = 'all') => {
    beginEditor()
    const next = { ...emptyForm(), access_mode: dnsAccounts.length ? 'direct' : 'none', php_socket: phpOptions[0]?.value || '', web_server: engines.find((engine) => engine.installed)?.name || defaultEngine }
    if (category === 'html') next.type = 'static'
    else if (category === 'php') next.type = 'php'
    else if (category === 'proxy') next.type = 'proxy'
    else if (category !== 'all') { next.type = 'proxy'; next.sub_type = category }
    setForm(next)
    setCDNCfg(emptyCDN())
    void loadCdnStatus()
    setDlg(true)
  }
  const openEdit = (site: Site) => {
    beginEditor()
    let extra: Array<{ prefix: string; target: string }> = []
    try { extra = site.locations ? JSON.parse(site.locations) : [] } catch { extra = [] }
    const ssl = site.ssl_cert ? site.ssl_cert.replace(/.*certs-managed\//, '').replace(/\/fullchain\.pem$/, '') : ''
    setForm({ ...emptyForm(), id: site.id, name: site.name, type: site.type, sub_type: site.sub_type || '', domains: site.domains, root: site.root, php_socket: site.php_socket || '', upstream: site.upstream || '', extra, ssl_cert: ssl, force_https: !!site.force_https, dns_account_id: site.dns_account_id || 0, access_mode: site.access_mode || ((cdnMap[site.id] || []).length ? 'cdn' : site.dns_account_id ? 'direct' : 'none'), web_server: site.web_server || 'nginx' })
    setCDNCfg(emptyCDN())
    setDlg(true)
  }
  const payload = () => {
    const locations = form.extra.filter((location) => location.prefix && location.target)
    const certDomain = form.ssl_cert === AUTO_CERT ? '' : form.ssl_cert
    return {
      name: form.name, type: form.type, sub_type: form.type === 'proxy' ? form.sub_type : '', domains: form.domains, root: form.root,
      php_socket: form.php_socket, upstream: form.upstream, locations: JSON.stringify(locations),
      ssl_cert: certDomain ? `/opt/clupanel/data/certs-managed/${certDomain}/fullchain.pem` : '', ssl_key: certDomain ? `/opt/clupanel/data/certs-managed/${certDomain}/privkey.pem` : '',
      force_https: form.force_https, dns_account_id: form.access_mode === 'none' ? 0 : form.dns_account_id || 0, access_mode: form.access_mode,
      // 引擎只在创建时提交（编辑接口不改动引擎归属）
      ...(form.id ? {} : { web_server: form.web_server || 'nginx' })
    }
  }
  const cdnPayload = (config: CDNConfig) => ({ provider: config.provider || 'hscdn', package_id: config.package_id || 0, sold_package_id: config.sold_package_id || 0, origin_addr: config.origin_addr.trim(), origin_protocol: config.origin_protocol, force_https: config.force_https, coverage: config.coverage || 'global', instance_id: config.instance_id?.trim() || '', plan_id: config.plan_id?.trim() || '', dns_account_id: config.dns_account_id || 0 })
  const save = async () => {
    if (saving) return
    const sequence = editorSequence.current
    const current = () => sequence === editorSequence.current
    const snapshot = { id: form.id, body: payload(), autoCert: form.ssl_cert === AUTO_CERT, domains: certDomains(form.domains), email: certEmail.trim(), dnsAccountId: form.dns_account_id, cdn: cdnPayload({ ...cdnCfg, dns_account_id: form.dns_account_id || 0 }), hasCdn: !!(cdnMap[form.id] || []).length }
    const mode = snapshot.body.access_mode
    if (mode === 'direct' && !snapshot.dnsAccountId) return toast.warning('直接接入需要选择 DNS 账户，或改选其他接入方式')
    if (snapshot.autoCert && !snapshot.dnsAccountId) return toast.warning('自动申请证书需要 DNS 账户（DNS-01 验证）：请在「域名接入」处选择')
    if (mode === 'cdn' && !cdnCredValid(cdnStatus, cdnCfg.provider)) return toast.warning(`${cdnProviderName(cdnCfg.provider)} 凭据未配置或已失效：请到「系统设置 → 接入与扩展」配置后再选择 CDN 加速`)
    setSaving(true)
    setArCert(null)
    setArRows([])
    let accessRows: AccessRow[] = []
    let certResult: CertResult | null = null
    const warn = (message: string) => { if (current()) toast.warning(message) }
    try {
      let siteId = snapshot.id
      if (siteId) await api.put(`/sites/${siteId}`, snapshot.body)
      else siteId = ((await api.post('/sites', snapshot.body)) as { id: number }).id
      if (current()) { setDlg(false); toast.success(`已保存并重载 ${engineLabelOf(form.web_server)}`); void load() }
      if (mode === 'direct') {
        try { accessRows = buildAccessRows('direct', await api.post('/dns/resolve-site', { site_id: siteId, dns_account_id: snapshot.dnsAccountId })) } catch (error) { warn(`站点已保存，但解析执行失败：${(error as Error).message}。可在站点行「CDN」弹窗或「域名解析」页重试`) }
      } else if (mode === 'cdn') {
        try { accessRows = buildAccessRows('cdn', await api.post(`/cdn/sites/${siteId}`, snapshot.cdn)) } catch (error) { warn(`站点已保存，但 CDN 接入失败：${(error as Error).message}。可在站点行「CDN」弹窗重试`) }
      }
      if (snapshot.autoCert) {
        if (!snapshot.domains.length) certResult = { ok: false, text: '证书自动签发跳过：站点没有可签发的域名（纯 IP 不支持 DNS 验证）' }
        else {
          let issued: any = null
          try {
            issued = await api.post('/certs/issue-account', { domains: snapshot.domains, email: snapshot.email, dns_account_id: snapshot.dnsAccountId }, { timeout: 360000 })
            if (current() && snapshot.email) localStorage.setItem('wm_acme_email', snapshot.email)
          } catch (error) { certResult = { ok: false, text: `证书自动签发失败：${(error as Error).message}。站点仍可 HTTP 访问；可在「SSL 证书」页重试签发后到站点编辑绑定` } }
          // 3.4：页面等待超时后签发转后台任务（响应带 task）——按任务号续查
          // 状态直到终态（不重复发起签发）；任务不存在（面板重启）则提示人工确认。
          if (issued?.task && !issued?.dir) {
            try {
              issued = await pollIssueTask(String(issued.task), current)
            } catch (error) {
              certResult = { ok: false, text: `证书签发仍在后台执行：${(error as Error).message}。站点仍可 HTTP 访问；可在「SSL 证书」页确认签发结果后到站点编辑绑定` }
            }
          }
          if (issued?.dir) {
            try {
              // WEB-15：绑定证书前重取站点当前配置——签发进行期间用户可能再次保存并
              // 更新了域名/目录/上游；重放签发前的旧快照会把这些更新覆盖回旧值。
              const list = await api.get('/sites') as Array<any>
              const entry = (list || []).find((item) => ((item?.site?.id ?? item?.id)) === siteId)
              const base = entry?.site || entry
              if (!base) throw new Error('站点已被删除')
              // 3.4：签发完成时核对域名覆盖范围——签发期间用户修改域名导致证书
              // 与站点不再匹配时中止自动绑定（不覆盖并发编辑），提示手动绑定。
              const siteDomains = String(base.domains || '').split(',').map((s: string) => s.trim().toLowerCase()).filter(Boolean)
              const issueDomains: string[] = issued.domains || snapshot.domains
              const covered = issueDomains.every((d: string) => siteDomains.some((s: string) => s === d.toLowerCase() || (s.startsWith('*.') && d.toLowerCase().endsWith(s.slice(1)))))
              if (!covered) throw new Error('站点域名在签发期间已被修改，证书与站点不再匹配——请到站点编辑手动绑定对应证书')
              await api.put(`/sites/${siteId}`, {
                name: base.name, type: base.type, sub_type: base.sub_type || '', domains: base.domains, root: base.root,
                php_socket: base.php_socket || '', upstream: base.upstream || '', locations: base.locations || '[]',
                ssl_cert: `${issued.dir}/fullchain.pem`, ssl_key: `${issued.dir}/privkey.pem`,
                force_https: !!base.force_https, dns_account_id: base.dns_account_id || 0, access_mode: base.access_mode || ''
              })
              certResult = { ok: true, text: `已为 ${snapshot.domains.join('、')} 自动签发 Let's Encrypt 证书（DNS 验证 · 自动续期）并绑定站点` }
            } catch (error) { certResult = { ok: false, text: `证书已签发成功，但绑定站点失败：${(error as Error).message}。证书已存于「SSL 证书」页，到站点编辑的 SSL 证书下拉选择后保存即可` } }
          }
        }
      }
      const certInUse = snapshot.autoCert ? !!certResult?.ok : !!snapshot.body.ssl_cert
      if (certInUse && (mode === 'cdn' || snapshot.hasCdn)) {
        try {
          const result = await api.post(`/cdn/sites/${siteId}/push-cert`, {}, { timeout: 180000 }) as { items?: Array<{ ok?: boolean; domain: string }> }
          const failed = (result?.items || []).filter((item) => item.ok === false)
          if (failed.length) { const message = `CDN 边缘证书推送失败 ${failed.length} 个（${failed.map((item) => item.domain).join('、')}），可在站点行「CDN」弹窗重试`; if (certResult) certResult.text += '；' + message; else warn(message) }
        } catch (error) { const message = `CDN 边缘证书推送失败：${(error as Error).message}（可在站点行「CDN」弹窗重试）`; if (certResult) certResult.text += '；' + message; else warn(message) }
      }
      if (current()) { setArRows(accessRows); setArCert(certResult); if (accessRows.length || certResult) setArDlg(true); void loadCdnMap() }
    } finally { if (current()) setSaving(false) }
  }

  const toggle = async (site: Site) => { await api.post(`/sites/${site.id}/toggle`); void load() }
  const del = async (site: Site) => {
    const root = String(site.root || '').replace(/\/+$/, '')
    const engineName = engineLabelOf(site.web_server)
    const filesInBase = (site.type === 'static' || site.type === 'php') && root.startsWith('/www/wwwroot/') && root.length > '/www/wwwroot/'.length
    const message = filesInBase ? `确认删除站点「${site.name}」？（将删除网站文件 ${root}、移除 ${engineName} 配置，并自动清理 DNS 解析记录与恒枢云 CDN 站点，不可恢复）` : `确认删除站点「${site.name}」？（移除 ${engineName} 配置，自动清理 DNS 解析记录与恒枢云 CDN 站点；根目录不在 /www/wwwroot 下，网站文件保持不动）`
    try { await confirmBox({ title: '删除站点', content: message, okText: '删除', cancelText: '取消', danger: true }) } catch { return }
    const result = await api.delete(`/sites/${site.id}`, { params: filesInBase ? { files: 1 } : {} }) as { warn?: string; cdn_errors?: string[] }
    const warnings = [...(result?.warn ? [result.warn] : []), ...(result?.cdn_errors?.length ? ['恒枢云 CDN 清理：' + result.cdn_errors.join('；')] : [])]
    if (warnings.length) toast.warning(warnings.join('；'))
    void load(); void loadCdnMap()
  }
  const fetchLog = async (siteId: number, type: string) => {
    const sequence = ++logSequence.current
    setLogLoading(true)
    try {
      const result = await api.get(`/sites/${siteId}/log`, { params: { type, lines: 300 } }) as { content: string }
      if (sequence === logSequence.current) setLogContent(result.content)
    } catch { if (sequence === logSequence.current) setLogDlg(false) } finally { if (sequence === logSequence.current) setLogLoading(false) }
  }
  const viewLog = (site: Site, type: string) => {
    setLogSiteId(site.id); setLogSite(site.name); setLogType(type); setLogEngine(site.web_server || 'nginx'); setLogContent('加载中…'); setLogDlg(true)
    void fetchLog(site.id, type)
  }
  // 弹窗内刷新：按当前记录的站点/类型重新拉取（弹窗开着点击，不重置状态）
  const refreshLog = () => { setLogContent('加载中…'); void fetchLog(logSiteId, logType) }
  // 日志导出下载：走后端流式接口（window.open 触发浏览器下载，会话 Cookie 自动携带）
  const downloadLog = () => { if (logSiteId) window.open(`/api/sites/${logSiteId}/log/download?type=${logType}`) }
  const openRoot = (site: Site) => void page.navigate('/files?path=' + encodeURIComponent(String(site.root || '')))
  const isActing = (name: string, action: string) => acting === `${name}/${action}`
  // 安装弹窗：打开即并行拉取地域/选源信息与该引擎可安装版本清单（后端 10 分钟缓存）
  const instEngineMeta = instOpts?.engines?.[instEngine] || null
  const openInstall = async (name: string) => {
    setInstEngine(name); setInstDlg(true); setInstOpts(null); setInstVersions(null); setInstVersion(''); setInstSource('auto')
    try {
      const [opts, vers] = await Promise.all([
        api.get('/sites/webservers/install-options') as Promise<InstallOptionsPayload>,
        api.get(`/sites/webservers/${name}/versions`).catch(() => null) as Promise<EngineVersionsPayload | null>,
      ])
      setInstOpts(opts)
      setInstVersions(vers)
      // tengine「最新版」无仓库兜底语义，直接预选清单中最高的版本号
      if (name === 'tengine' && vers?.versions?.length) setInstVersion(vers.versions[0])
    } catch { setInstOpts(null); setInstVersions(null) }
  }
  const confirmInstall = async () => {
    if (!instOpts || instBusy) return
    setInstBusy(true)
    try {
      await api.post(`/sites/webservers/${instEngine}/install`, { version: instVersion, source: instSource }, { timeout: 600000 })
      toast.success(`${engineLabelOf(instEngine)} 安装完成`)
      setInstDlg(false)
      void load()
    } finally { setInstBusy(false) }
  }
  const engineDo = async (name: string, action: string) => {
    const label = engineLabelOf(name)
    if (action === 'stop') { try { await confirmBox({ title: '停止确认', content: `停止 ${label} 后由其托管的网站将无法访问，继续？`, okText: '停止', cancelText: '取消', danger: true }) } catch { return } }
    else if (action === 'restart') { try { await confirmBox({ title: '重启确认', content: `重启 ${label} 期间网站会短暂中断，继续？`, okText: '重启', cancelText: '取消' }) } catch { return } }
    else if (action === 'activate') { try { await confirmBox({ title: '切换确认', content: `切换到 ${label} 前会自动停止占用 80/443 端口的其他引擎，确认切换？`, okText: '切换', cancelText: '取消' }) } catch { return } }
    setActing(`${name}/${action}`)
    try { await api.post(`/sites/webservers/${name}/action`, { action }, { timeout: 120000 }); toast.success(`${label} ${({ start: '已启动', stop: '已停止', restart: '已重启', reload: '已重载', activate: '已切换' } as Record<string, string>)[action] || '操作完成'}`); void load() } finally { setActing('') }
  }
  const uninstallEngine = async (name: string) => {
    const label = engineLabelOf(name)
    const how = name === 'tengine' ? '将删除 Tengine 程序目录（/usr/local/tengine）与源码目录，并停用其 systemd 服务' : '将从系统卸载（包管理器 purge，并清理面板添加的软件源）'
    try { await confirmBox({ title: `卸载 ${label}`, content: `${how}，网站文件与证书保留。仍有站点托管在该引擎时会被拒绝，需先删除或迁移站点。继续？`, okText: '卸载', cancelText: '取消', danger: true }) } catch { return }
    setActing(`${name}/uninstall`)
    try { await api.post(`/sites/webservers/${name}/uninstall`, {}, { timeout: 600000 }); toast.success(`${label} 已卸载`); void load() } finally { setActing('') }
  }
  const importScan = async (engine = 'nginx') => {
    try { await confirmBox({ title: '同步系统站点', content: '扫描系统 Nginx 家族配置目录（conf.d / sites-enabled），把已有站点导入面板管理（面板自建配置跳过，仅 nginx / openresty / tengine 支持）。继续？', okText: '继续', cancelText: '取消' }) } catch { return }
    setImporting(true)
    try { const result = await api.post('/sites/import', { engine }, { timeout: 120000 }) as { imported?: number; exists?: number }; toast.success(`导入 ${result?.imported ?? 0} 个站点，已存在 ${result?.exists ?? 0} 个`); void load() } finally { setImporting(false) }
  }
  const loadConfigs = async (engine = confEngine) => { setConfLoading(true); try { setConfList(await api.get(`/sites/webservers/${engine}/configs`) as any[]) } catch { setConfList([]) } finally { setConfLoading(false) } }
  const openConfigs = (engine = 'nginx') => { setConfEngine(engine); setConfDlg(true); void loadConfigs(engine) }
  const editConf = async (row: any) => {
    const sequence = ++confSequence.current
    const result = await api.get(`/sites/webservers/${confEngine}/config`, { params: { file: row.file, dir: row.dir } }) as { content: string }
    if (sequence !== confSequence.current) return
    setConfEditFile(row); setConfContent(result.content); setConfEditDlg(true)
  }
  const saveConf = async () => { setConfSaving(true); try { await api.post(`/sites/webservers/${confEngine}/config/save`, { file: confEditFile.file, dir: confEditFile.dir, content: confContent, reload: true }, { timeout: 120000 }); toast.success('已保存并重载'); setConfEditDlg(false); void loadConfigs(confEngine) } finally { setConfSaving(false) } }

  const loadSiteCdnBindings = async (site = cdnSite) => {
    if (!site?.id) return
    const sequence = ++cdnSequence.current
    try { const result = await api.get(`/cdn/sites/${site.id}`) as any[]; if (sequence === cdnSequence.current) setCdnBindings(result) } catch { if (sequence === cdnSequence.current) setCdnBindings([]) }
  }
  const openCdn = (site: Site) => {
    setCdnSite(site); setCdnDlg(true); setCdnSyncAccount('')
    const provider = (cdnMap[site.id] || [])[0]?.provider || cdnCfg.provider || 'hscdn'
    setCDNCfg((current: CDNConfig) => ({ ...current, provider }))
    void loadCdnOptions(provider)
    void loadSiteCdnBindings(site)
    if (!cdnCredValid(cdnStatus, provider)) void loadCdnStatus()
  }
  const applyCdnCfg = async () => { if (!cdnSite?.id) return; setCDNApplying(true); try { const result = await api.post(`/cdn/sites/${cdnSite.id}`, cdnPayload(cdnCfg)); setArRows(buildAccessRows('cdn', result)); setArDlg(true); void loadSiteCdnBindings(); void loadCdnMap() } finally { setCDNApplying(false) } }
  const syncCname = async () => { if (!cdnSite || !cdnSyncAccount) return toast.warning('请先选择 DNS 账户'); const result = await api.post(`/cdn/sites/${cdnSite.id}/cname`, { dns_account_id: Number(cdnSyncAccount) }) as { failed?: number; synced?: number }; if (result.failed) toast.warning(`已同步 ${result.synced ?? 0} 个域名，其中失败 ${result.failed} 个（明细见「域名解析 → 解析日志」）`); else toast.success(`已同步 ${result.synced ?? 0} 个域名的 CNAME 解析`) }
  const refreshCdnCache = async () => { if (!cdnSite) return; setCDNRefreshing(true); try { const result = await api.post(`/cdn/sites/${cdnSite.id}/refresh`, {}) as { count?: number }; toast.success(`已提交 ${result?.count ?? 0} 条 URL 刷新请求`) } finally { setCDNRefreshing(false) } }
  const destroyCdn = async () => {
    if (!cdnSite) return
    const provider = (cdnBindings[0]?.provider || cdnCfg.provider || 'hscdn')
    const zoned = provider === 'aliyun_esa' || provider === 'tencent_eo'
    const content = zoned
      ? `将删除 ${cdnProviderName(provider)} 侧该站点的加速记录并清除绑定（不可撤销）；厂商侧站点（zone）保留以便复用。删除后请自行把域名解析改回 A 记录指向服务器 IP，否则域名无法访问。`
      : '将删除厂商侧的 CDN 站点并清除绑定记录（不可撤销）。删除后请自行把域名解析改回 A 记录指向服务器 IP，否则域名无法访问。'
    try { await confirmBox({ title: '删除 CDN 站点', content, okText: '删除', cancelText: '取消', danger: true }) } catch { return }
    const result = await api.delete(`/cdn/sites/${cdnSite.id}`) as { errors?: string[] }
    if (result?.errors?.length) toast.warning('部分删除失败：' + result.errors.join('；')); else toast.success('已删除 CDN 站点')
    void loadSiteCdnBindings(); void loadCdnMap()
  }
  const goCdnSetting = () => { setDlg(false); setCdnDlg(false); void page.navigate('/setting?tab=integrations') }

  const loadSiteBackups = async (site = bakSite) => {
    if (!site) return
    const sequence = ++backupSequence.current
    setBakLoading(true)
    try { const result = await api.get('/sites/backups') as any[]; if (sequence === backupSequence.current) setSiteBackups(result) } catch { if (sequence === backupSequence.current) setSiteBackups([]) } finally { if (sequence === backupSequence.current) setBakLoading(false) }
  }
  const openSiteBackup = (site: Site) => { setBakSite(site); setBakDlg(true); setUploadBakFile(null); void loadSiteBackups(site) }
  const createSiteBackup = async () => { if (!bakSite) return; setBakCreating(true); try { const result = await api.post(`/sites/${bakSite.id}/backup`, {}, { timeout: 1800000 }) as { file?: string }; toast.success('备份完成：' + (result?.file || '')); void loadSiteBackups() } finally { setBakCreating(false) } }
  const downloadSiteBackup = (row: any) => window.open('/api/sites/backups/download?file=' + encodeURIComponent(row.file))
  const restoreSiteBackup = async (row: any) => { if (!bakSite) return; try { await confirmBox({ title: '恢复确认', content: `将用备份「${row.file}」覆盖站点数据并自动留存当前数据，继续？`, okText: '恢复', cancelText: '取消', danger: true }) } catch { return }; const formData = new FormData(); formData.append('id', String(bakSite.id)); formData.append('file', row.file); const result = await api.post('/sites/backups/restore', formData, { timeout: 1800000, headers: { 'Content-Type': 'multipart/form-data' } }) as { message?: string }; toast.success(result?.message || '恢复完成'); void loadSiteBackups() }
  const deleteSiteBackup = async (row: any) => { try { await confirmBox({ title: '删除', content: `删除备份「${row.file}」？`, okText: '删除', cancelText: '取消', danger: true }) } catch { return }; await api.delete('/sites/backups', { params: { file: row.file } }); void loadSiteBackups() }
  const uploadRestore = async () => {
    if (!uploadBakFile || !bakSite) return
    try { await confirmBox({ title: '上传恢复', content: '上传的备份将覆盖站点数据并自动留存当前数据，继续？', okText: '恢复', cancelText: '取消', danger: true }) } catch { return }
    const formData = new FormData(); formData.append('id', String(bakSite.id)); formData.append('file', uploadBakFile)
    const result = await api.post('/sites/backups/restore', formData, { timeout: 1800000, headers: { 'Content-Type': 'multipart/form-data' } }) as { message?: string }
    toast.success(result?.message || '恢复完成'); setUploadBakFile(null); void loadSiteBackups()
  }

  const loadTrafficSummary = async (siteName = trafficSite, days = trafficDays) => {
    const sequence = ++trafficSequence.current
    try { const result = await api.get('/traffic/summary', { params: { site: siteName, days } }) as any; if (sequence === trafficSequence.current) setTrafficSummary(result) } catch { /* 静默 */ }
  }
  const openPlaceholderTpl = async () => {
    setTplDlg(true); setTplIndexHTML(''); setTpl404HTML('')
    try {
      const result = await api.get('/sites/placeholder') as { index_html?: string; notfound_html?: string }
      setTplIndexHTML(result.index_html || ''); setTpl404HTML(result.notfound_html || '')
    } catch { /* 拦截器已提示，弹窗保持空态可编辑 */ }
  }
  const savePlaceholderTpl = async () => {
    setTplSaving(true)
    try { await api.post('/sites/placeholder', { index_html: tplIndexHTML, notfound_html: tpl404HTML }); toast.success('默认页面模板已保存'); setTplDlg(false) } finally { setTplSaving(false) }
  }
  const resetPlaceholderTpl = () => { setTplIndexHTML(''); setTpl404HTML('') }

  const loadAntimapStatus = async () => {
    setAntimapLoading(true)
    try {
      const result = await api.get('/sites/antimap/status') as { installed?: boolean; sites?: AntimapSiteRow[] }
      setAntimapInstalled(!!result.installed); setAntimapSites(result.sites || [])
    } catch { setAntimapInstalled(false); setAntimapSites([]) } finally { setAntimapLoading(false) }
  }
  const openAntimap = () => { setAntimapDlg(true); void loadAntimapStatus() }
  // 部署幂等：重复部署按同一内容重写 conf（后端 saveSite 全链路 -t+reload）
  const antimapDeploy = async (row: AntimapSiteRow) => {
    setAntimapActing('deploy-' + row.id)
    try {
      await api.post(`/sites/${row.id}/antimap/deploy`, {}, { timeout: 120000 })
      toast.success(`站点「${row.name}」反测绘规则已部署`)
      await loadAntimapStatus(); void load()
    } finally { setAntimapActing('') }
  }
  const antimapRemove = async (row: AntimapSiteRow) => {
    try { await confirmBox({ title: '移除反测绘规则', content: `确认移除站点「${row.name}」的反测绘与蜜罐规则？站点将失去 404 归一、慢速陷阱与自动封禁防护。`, okText: '移除', cancelText: '取消', danger: true }) } catch { return }
    setAntimapActing('remove-' + row.id)
    try {
      await api.post(`/sites/${row.id}/antimap/remove`, {}, { timeout: 120000 })
      toast.success(`站点「${row.name}」反测绘规则已移除`)
      await loadAntimapStatus(); void load()
    } finally { setAntimapActing('') }
  }
  const antimapUninstall = async () => {
    try { await confirmBox({ title: '全局卸载反测绘规则', content: '将从所有站点移除反测绘规则，并删除全局配置、封禁名单与蜜罐资产（不可恢复）。继续？', okText: '卸载', cancelText: '取消', danger: true }) } catch { return }
    setAntimapActing('uninstall')
    try {
      await api.post('/sites/antimap/uninstall', {}, { timeout: 180000 })
      toast.success('反测绘规则已全局卸载')
      await loadAntimapStatus(); void load()
    } finally { setAntimapActing('') }
  }

  // ---- 请求头（CDN 真实 IP，每站点独立配置，保存走 /sites/:id/realip 全链路重建 conf）----
  const openHeaders = (site: Site) => {
    setHdrSite(site)
    const header = site.real_ip_header || ''
    if (header && !realIPPresets.includes(header)) { setHdrHeader(REALIP_CUSTOM); setHdrCustom(header) }
    else { setHdrHeader(header); setHdrCustom('') }
    setHdrFrom((site.real_ip_from || '').split(' ').filter(Boolean).join('\n'))
    setHdrDlg(true)
  }
  const saveHeaders = async () => {
    if (!hdrSite || hdrSaving) return
    const header = hdrHeader === REALIP_CUSTOM ? hdrCustom.trim() : hdrHeader
    if (hdrHeader === REALIP_CUSTOM && !header) return toast.warning('请填写自定义请求头名称')
    if (header && !/^[A-Za-z][A-Za-z0-9_-]*$/.test(header)) return toast.warning('请求头名称非法（字母开头，仅字母/数字/中划线/下划线）')
    setHdrSaving(true)
    try {
      await api.post(`/sites/${hdrSite.id}/realip`, { header, from: hdrFrom })
      const engineName = engineLabelOf(hdrSite.web_server)
      toast.success(header ? `请求头配置已保存并重载 ${engineName}` : `请求头功能已关闭并重载 ${engineName}`)
      setHdrDlg(false); void load()
    } finally { setHdrSaving(false) }
  }

  const TRAFFIC_PAGE_SIZE = 10
  const loadTrafficIPFamily = async (family: 'ipv4' | 'ipv6', pageNumber: number, query = trafficQ, days = trafficDays, sort = trafficSort, siteName = trafficSite) => {
    try {
      const result = await api.get('/traffic/ips', { params: { site: siteName, page: pageNumber, size: TRAFFIC_PAGE_SIZE, sort, q: query, days, family } }) as { items?: any[]; total?: number }
      if (family === 'ipv4') { setTrafficIPs4(result.items || []); setTrafficTotal4(result.total || 0); setTrafficPage4(pageNumber) }
      else { setTrafficIPs6(result.items || []); setTrafficTotal6(result.total || 0); setTrafficPage6(pageNumber) }
    } catch { /* 静默 */ }
  }
  const reloadTrafficIPs = async (page4 = trafficPage4, page6 = trafficPage6, query = trafficQ, days = trafficDays, sort = trafficSort) => {
    setTrafficIPLoading(true)
    try { await Promise.all([loadTrafficIPFamily('ipv4', page4, query, days, sort), loadTrafficIPFamily('ipv6', page6, query, days, sort)]) } finally { setTrafficIPLoading(false) }
  }
  const changeTrafficDays = (days: number) => { setTrafficDays(days); void loadTrafficSummary(trafficSite, days); void reloadTrafficIPs(1, 1, trafficQ, days) }
  const changeTrafficSort = (sort: string) => { setTrafficSort(sort); void reloadTrafficIPs(1, 1, trafficQ, trafficDays, sort) }
  const searchTrafficIPs = () => { void reloadTrafficIPs(1, 1) }
  const openTraffic = (site: Site) => {
    setTrafficSite(site.name); setTrafficQ(''); setTrafficDlg(true)
    void loadTrafficSummary(site.name, trafficDays)
    setTrafficIPLoading(true)
    void Promise.all([loadTrafficIPFamily('ipv4', 1, '', trafficDays, trafficSort, site.name), loadTrafficIPFamily('ipv6', 1, '', trafficDays, trafficSort, site.name)]).finally(() => setTrafficIPLoading(false))
  }
  const refreshTraffic = () => { void loadTrafficSummary(); void reloadTrafficIPs() }
  const runRefresh = async () => { setTrafficRefreshing(true); try { await api.post('/traffic/refresh', {}); await loadTrafficSummary(); await reloadTrafficIPs() } finally { setTrafficRefreshing(false) } }
  const toggleTraffic = async (enabled: boolean) => { try { await api.post('/traffic/enabled', { enabled }); setTrafficSummary((current: any) => ({ ...current, enabled })); toast.success(enabled ? '流量统计已开启' : '流量统计已停用') } catch { /* 拦截器已提示 */ } }
  const exportTrafficIPs = async (family: 'ipv4' | 'ipv6') => {
    if (trafficExporting) return
    setTrafficExporting(family)
    try {
      const blob = await api.get('/traffic/ips/export', { params: { site: trafficSite, days: trafficDays, family, sort: trafficSort, q: trafficQ }, responseType: 'blob', timeout: 120000 }) as unknown as Blob
      const url = URL.createObjectURL(blob)
      const anchor = document.createElement('a')
      anchor.href = url
      anchor.download = `traffic-${trafficSite}-${family}-${trafficDays}d.csv`
      anchor.click()
      URL.revokeObjectURL(url)
      toast.success(`已导出 ${family.toUpperCase()} 访问 IP`)
    } catch { /* 拦截器已提示 */ } finally { setTrafficExporting('') }
  }

  return {
    auth, sites, filteredSites, seg, setSeg, subFilter, setSubFilter, catCounts, cdnTotal, certs, dnsAccounts, dnsProviders, phpOptions, cdnStatus, cdnMap, cdnCfg, setCDNCfg, cdnPackages, certEmail, setCertEmail,
    loading, load, dlg, setDlg, saving, form, updateForm, updateExtra, openCreate, openEdit, save, toggle, del, viewLog, refreshLog, downloadLog, logDlg, setLogDlg, logSite, logType, logContent, logLoading, logEngine, logDirOf, openRoot,
    acting, importing, engineDo, isActing, uninstallEngine, engines, defaultEngine, engineOf, engDlg, setEngDlg, importScan, confDlg, setConfDlg, confEngine, confList, confLoading, confEditDlg, setConfEditDlg, confEditFile, confContent, setConfContent, confSaving, openConfigs, editConf, saveConf,
    instDlg, setInstDlg, instEngine, instOpts, instEngineMeta, instVersions, instVersion, setInstVersion, instSource, setInstSource, instBusy, openInstall, confirmInstall,
    arDlg, setArDlg, arRows, arCert, cdnDlg, setCdnDlg, cdnSite, cdnBindings, cdnSyncAccount, setCdnSyncAccount, cdnApplying, cdnRefreshing, openCdn, applyCdnCfg, syncCname, refreshCdnCache, destroyCdn, goCdnSetting,
    cdnOptions, cdnOptionsLoading, setCDNProvider,
    bakDlg, setBakDlg, bakSite, siteBackups, bakLoading, bakCreating, uploadBakFile, setUploadBakFile, openSiteBackup, createSiteBackup, downloadSiteBackup, restoreSiteBackup, deleteSiteBackup, uploadRestore,
    trafficDlg, setTrafficDlg, trafficSite, trafficDays, trafficSummary, trafficIPs4, trafficTotal4, trafficPage4, trafficIPs6, trafficTotal6, trafficPage6, trafficIPLoading, trafficExporting, trafficSort, trafficQ, setTrafficQ, trafficRefreshing, openTraffic, loadTrafficSummary, loadTrafficIPFamily, reloadTrafficIPs, changeTrafficDays, changeTrafficSort, searchTrafficIPs, exportTrafficIPs, refreshTraffic, runRefresh, toggleTraffic,
    tplDlg, setTplDlg, tplIndexHTML, setTplIndexHTML, tpl404HTML, setTpl404HTML, tplSaving, openPlaceholderTpl, savePlaceholderTpl, resetPlaceholderTpl,
    antimapDlg, setAntimapDlg, antimapInstalled, antimapSites, antimapLoading, antimapActing, openAntimap, antimapDeploy, antimapRemove, antimapUninstall, loadAntimapStatus,
    hdrDlg, setHdrDlg, hdrSite, hdrHeader, setHdrHeader, hdrCustom, setHdrCustom, hdrFrom, setHdrFrom, hdrSaving, openHeaders, saveHeaders,
    dnsProviderName: (id: string) => dnsProviders.find((provider) => provider.id === id)?.name || id,
    pkgLabel: (item: any) => `${item.package_name}（${item.traffic_remain_gb == null ? '' : Number(item.traffic_remain_gb) < 0 ? '流量不限' : `剩 ${item.traffic_remain_gb}GB`}${item.expires_at ? `，至 ${String(item.expires_at).slice(0, 10)}` : ''}${item.id ? `，#${item.id}` : ''}）`,
    pkgOptionValue, cdnPackageValue, setCDNPackage
  }
}
