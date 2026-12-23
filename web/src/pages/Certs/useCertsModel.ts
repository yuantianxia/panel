import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import api from '../../api'
import { useOptionalPage } from '../../app/page'
import { confirmBox, toast } from '../../feedback'
import { safeGetItem, safeSetItem } from '../../utils/safe-storage'
import {
  caShortName,
  challengeLabel,
  clearLegacyCustomDirs,
  domainCoveredBy,
  emptyProfileDraft,
  fmtDateTime,
  isGoogleRelayDirectory,
  isIPStr,
  isWildcardDomain,
  issuePhase,
  loadLegacyCustomDirs,
  normalizeDirKey,
  parseDomains,
  renewBadge,
  requiresGoogleRelayToken,
  sourceLabel,
  type AcmeProfile,
  type AcmeProfileDraft,
  type CertCA,
  type CertDNSProvider,
  type CertRow,
  type CertSite,
  type CertTab,
  type DeployResult,
  type DnsAccountRef,
  type IssueForm,
  type LegacyCustomDir,
  type PreflightDomain,
  type PreflightPort,
  type PreflightReport,
  type ProbeResult
} from './types'

export {
  caShortName,
  challengeLabel,
  domainCoveredBy,
  fmtDateTime,
  isGoogleRelayDirectory,
  isIPStr,
  isWildcardDomain,
  issuePhase,
  normalizeDirKey,
  parseDomains,
  renewBadge,
  requiresGoogleRelayToken,
  sourceLabel
}
export type {
  AcmeProfile,
  AcmeProfileDraft,
  CertCA,
  CertDNSProvider,
  CertRow,
  CertSite,
  CertTab,
  DeployResult,
  DnsAccountRef,
  IssueForm,
  LegacyCustomDir,
  PreflightDomain,
  PreflightPort,
  PreflightReport,
  ProbeResult
}

function initialIssue(): IssueForm {
  return {
    domains: '',
    email: safeGetItem('wm_acme_email'),
    staging: false,
    ca: safeGetItem('wm_acme_ca') || 'letsencrypt',
    ca_dir: safeGetItem('wm_acme_cadir'),
    eab_kid: '',
    eab_hmac: '',
    google_relay_token: '',
    challenge: 'http01',
    dns_mode: 'account',
    dns_account_id: '',
    dns_provider: 'alidns',
    dns_fields: {}
  }
}

function parseTabQuery(raw: string | string[] | undefined): CertTab {
  const val = Array.isArray(raw) ? raw[0] : raw
  if (val === 'issue' || val === 'profiles') return val
  return 'list'
}

export function useCertsModel() {
  const page = useOptionalPage()
  const [tab, setTabState] = useState<CertTab>(() => parseTabQuery(page?.route.query.tab))
  const [certs, setCerts] = useState<CertRow[]>([])
  const [loading, setLoading] = useState(false)
  const [issuing, setIssuing] = useState(false)
  const [upDlg, setUpDlg] = useState(false)
  const [uploading, setUploading] = useState(false)
  const [issue, setIssue] = useState<IssueForm>(initialIssue)
  const [activeProfileId, setActiveProfileId] = useState<number | null>(null)
  const [profiles, setProfiles] = useState<AcmeProfile[]>([])
  const [profilesLoading, setProfilesLoading] = useState(false)
  const [legacyCustomDirs, setLegacyCustomDirs] = useState<LegacyCustomDir[]>(loadLegacyCustomDirs)
  const [migratingLegacy, setMigratingLegacy] = useState(false)
  const [dnsProviders, setDnsProviders] = useState<CertDNSProvider[]>([])
  const [dnsAccounts, setDNSAccounts] = useState<DnsAccountRef[]>([])
  const [dnsAccountProviders, setDNSAccountProviders] = useState<Array<{ id: string; name: string }>>([])
  const [cas, setCas] = useState<CertCA[]>([])
  const [pf, setPf] = useState<PreflightReport | null>(null)
  const [pfLoading, setPfLoading] = useState(false)
  const [probing, setProbing] = useState(false)
  const [probeResult, setProbeResult] = useState<ProbeResult | null>(null)
  const [probingProfileId, setProbingProfileId] = useState<number | null>(null)
  const [profileProbeMap, setProfileProbeMap] = useState<Record<number, ProbeResult>>({})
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

  // Profile editor dialog state
  const [profileDlg, setProfileDlg] = useState(false)
  const [profileEditingId, setProfileEditingId] = useState<number | null>(null)
  const [profileDraft, setProfileDraft] = useState<AcmeProfileDraft>(() => emptyProfileDraft('custom'))
  const [profileSaving, setProfileSaving] = useState(false)
  const [profileDialogProbe, setProfileDialogProbe] = useState<ProbeResult | null>(null)
  const [profileDialogProbing, setProfileDialogProbing] = useState(false)

  // Download dialog state
  const [downDlg, setDownDlg] = useState(false)
  const [downRow, setDownRow] = useState<CertRow | null>(null)
  const [downFormat, setDownFormat] = useState('zip')
  const [downPass, setDownPass] = useState('')
  const [downBusy, setDownBusy] = useState(false)

  const autoAppliedDefaultRef = useRef(false)
  const issueDirtyRef = useRef(false)

  const activeProfile = useMemo(
    () => (activeProfileId ? profiles.find((p) => p.id === activeProfileId) ?? null : null),
    [activeProfileId, profiles]
  )

  const profileSecretsApplicable = useMemo(() => {
    if (!activeProfile) return false
    if (activeProfile.ca !== issue.ca) return false
    if (activeProfile.ca === 'custom') {
      return normalizeDirKey(activeProfile.ca_dir) === normalizeDirKey(issue.ca_dir)
    }
    return true
  }, [activeProfile, issue.ca, issue.ca_dir])

  const parsedDomains = useMemo(() => parseDomains(issue.domains), [issue.domains])
  const isIPCert = useMemo(() => parsedDomains.some(isIPStr), [parsedDomains])
  const hasWildcard = useMemo(() => parsedDomains.some(isWildcardDomain), [parsedDomains])
  const expiringCount = certs.filter((cert) => (cert.days_left ?? 999) < 30).length
  const healthyAutoRenewCount = certs.filter((cert) => cert.source === 'acme' && !cert.staging && !cert.renew?.last_error).length
  const curCA = cas.find((ca) => ca.id === issue.ca)
  const needsGoogleRelayToken = requiresGoogleRelayToken(issue.ca, issue.ca_dir, issue.staging)
  const requiresEAB = curCA?.eab === 'required' || needsGoogleRelayToken || Boolean(probeResult?.ok && probeResult.external_account_required)
  const showEABSection = Boolean(curCA?.eab || needsGoogleRelayToken || issue.ca === 'custom' || probeResult?.external_account_required)
  const effectiveHasEABHmac = Boolean(issue.eab_hmac.trim() || (profileSecretsApplicable && activeProfile?.has_eab_hmac))
  const effectiveHasRelayToken = Boolean(issue.google_relay_token.trim() || (profileSecretsApplicable && activeProfile?.has_relay_token))
  const curDnsFields = dnsProviders.find((provider) => provider.id === issue.dns_provider)?.fields || []
  const isDnsChallenge = !isIPCert && issue.challenge === 'dns01'

  const readinessIssues = useMemo(() => {
    const list: string[] = []
    if (!parsedDomains.length) list.push('请填写至少一个域名或公网 IP')
    if (!issue.email.trim()) list.push('请填写用于 ACME 注册的联系邮箱')
    if (issue.ca === 'custom' && !issue.ca_dir.trim()) list.push('自定义 CA 需填写 ACME 目录 URL')
    if (needsGoogleRelayToken && !effectiveHasRelayToken) list.push('需填写 Google ACME 网关令牌')
    if (requiresEAB && (!issue.eab_kid.trim() || !effectiveHasEABHmac)) list.push('当前 CA 需填写 EAB KeyID 与 EAB HMAC Key')
    if (hasWildcard && !isDnsChallenge) list.push('泛域名证书必须使用 DNS-01 校验方式')
    if (isDnsChallenge && issue.dns_mode === 'account' && !issue.dns_account_id) list.push('请选择域名解析账户或切换为手动填写')
    if (isDnsChallenge && issue.dns_mode === 'manual' && !issue.dns_provider) list.push('请选择 DNS 服务商')
    return list
  }, [
    parsedDomains.length, issue.email, issue.ca, issue.ca_dir, issue.eab_kid,
    issue.dns_mode, issue.dns_account_id, issue.dns_provider,
    needsGoogleRelayToken, effectiveHasRelayToken, requiresEAB, effectiveHasEABHmac,
    hasWildcard, isDnsChallenge
  ])

  const loadCAs = useCallback(async () => {
    try { setCas((await api.get('/certs/cas') as CertCA[]) || []) } catch { setCas([]) }
  }, [])

  const loadDnsProviders = useCallback(async () => {
    try { setDnsProviders((await api.get('/certs/dns-providers') as CertDNSProvider[]) || []) } catch { setDnsProviders([]) }
  }, [])

  const loadDnsAccounts = useCallback(async () => {
    try { setDNSAccounts((await api.get('/dns/accounts') as DnsAccountRef[]) || []) } catch { setDNSAccounts([]) }
    try { setDNSAccountProviders((await api.get('/dns/providers') as Array<{ id: string; name: string }>) || []) } catch { setDNSAccountProviders([]) }
  }, [])

  const loadProfiles = useCallback(async () => {
    setProfilesLoading(true)
    try {
      const list = (await api.get('/certs/acme-profiles') as AcmeProfile[]) || []
      setProfiles(list)
      return list
    } catch {
      setProfiles([])
      return []
    } finally {
      setProfilesLoading(false)
    }
  }, [])

  const load = useCallback(async () => {
    setLoading(true)
    try { setCerts((await api.get('/certs') as CertRow[]) || []) } finally { setLoading(false) }
  }, [])

  const runPreflight = useCallback(async (domains?: string) => {
    setPfLoading(true)
    try {
      const list = parseDomains(domains ?? issue.domains)
      const rep = await api.post('/certs/preflight', { domains: list }) as PreflightReport
      setPf(rep || null)
    } catch {
      setPf(null)
    } finally {
      setPfLoading(false)
    }
  }, [issue.domains])

  const applyProfile = useCallback((profile: AcmeProfile, silent = false) => {
    issueDirtyRef.current = true
    setActiveProfileId(profile.id)
    setProbeResult(null)
    setIssue((current) => {
      const caMeta = cas.find((c) => c.id === profile.ca)
      const nextStaging = caMeta?.has_staging === false ? false : profile.staging
      const nextChallenge = profile.default_challenge || current.challenge
      return {
        ...current,
        ca: profile.ca,
        ca_dir: profile.ca === 'custom' ? profile.ca_dir : '',
        email: profile.email || current.email,
        eab_kid: profile.eab_kid || '',
        eab_hmac: '',
        google_relay_token: '',
        staging: nextStaging,
        challenge: nextChallenge,
        dns_mode: profile.default_challenge === 'dns01' && profile.default_dns_account_id ? 'account' : current.dns_mode,
        dns_account_id: profile.default_challenge === 'dns01' && profile.default_dns_account_id ? String(profile.default_dns_account_id) : current.dns_account_id
      }
    })
    if (!silent) toast.success(`已载入 ACME 配置「${profile.name}」`)
  }, [cas])

  const detachProfile = useCallback(() => {
    setActiveProfileId(null)
  }, [])

  const ensureIssueResources = useCallback(() => {
    if (!cas.length) void loadCAs()
    if (!dnsProviders.length) void loadDnsProviders()
    void loadDnsAccounts()
    void loadProfiles()
  }, [cas.length, dnsProviders.length, loadCAs, loadDnsProviders, loadDnsAccounts, loadProfiles])

  const setTab = useCallback((next: CertTab) => {
    setTabState(next)
    page?.replaceQuery(next === 'list' ? {} : { tab: next })
    if (next === 'issue') {
      ensureIssueResources()
      void runPreflight()
    } else if (next === 'profiles') {
      if (!cas.length) void loadCAs()
      void loadDnsAccounts()
      void loadProfiles()
    }
  }, [page, ensureIssueResources, runPreflight, cas.length, loadCAs, loadDnsAccounts, loadProfiles])

  const openIssue = useCallback(() => {
    setTab('issue')
  }, [setTab])

  const useProfileToIssue = useCallback((profile: AcmeProfile) => {
    applyProfile(profile, true)
    setTab('issue')
    toast.success(`已选用「${profile.name}」，请填写域名后签发`)
  }, [applyProfile, setTab])

  // Initial load
  useEffect(() => {
    const timer = window.setTimeout(() => {
      void load()
      void loadProfiles()
      void loadCAs()
      if (tab === 'issue') {
        void loadDnsProviders()
        void loadDnsAccounts()
        void runPreflight('')
      } else if (tab === 'profiles') {
        void loadDnsAccounts()
      }
    }, 0)
    return () => window.clearTimeout(timer)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Auto-apply default saved profile once if user hasn't edited the form yet
  useEffect(() => {
    if (autoAppliedDefaultRef.current || issueDirtyRef.current) return
    const def = profiles.find((p) => p.is_default)
    if (!def) return
    autoAppliedDefaultRef.current = true
    const timer = window.setTimeout(() => applyProfile(def, true), 0)
    return () => window.clearTimeout(timer)
  }, [profiles, applyProfile])

  // Keep IP cert constraints synchronized
  useEffect(() => {
    if (!isIPCert) return
    const timer = window.setTimeout(() => {
      setIssue((current) => {
        if (current.ca === 'letsencrypt' && current.challenge !== 'dns01') return current
        return {
          ...current,
          ca: 'letsencrypt',
          challenge: current.challenge === 'dns01' ? 'http01' : current.challenge
        }
      })
    }, 0)
    return () => window.clearTimeout(timer)
  }, [isIPCert])

  // Clear staging if CA does not support staging
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setIssue((current) => {
        const supportsStaging = cas.find((ca) => ca.id === current.ca)?.has_staging
        if (supportsStaging === false && current.staging) {
          return { ...current, staging: false }
        }
        return current
      })
    }, 0)
    return () => window.clearTimeout(timer)
  }, [issue.ca, cas])

  // Fallback CA if remembered CA id no longer exists
  useEffect(() => {
    if (!cas.length) return
    const timer = window.setTimeout(() => {
      setIssue((current) => (cas.some((ca) => ca.id === current.ca) ? current : { ...current, ca: 'letsencrypt' }))
    }, 0)
    return () => window.clearTimeout(timer)
  }, [cas])

  // Reset manual DNS fields when switching provider
  useEffect(() => {
    const timer = window.setTimeout(() => setIssue((current) => ({ ...current, dns_fields: {} })), 0)
    return () => window.clearTimeout(timer)
  }, [issue.dns_provider])

  // Elapsed timer while issuing
  const [issueElapsed, setIssueElapsed] = useState(0)
  useEffect(() => {
    if (!issuing) return
    const t0 = Date.now()
    const timer = window.setInterval(() => setIssueElapsed(Math.floor((Date.now() - t0) / 1000)), 1000)
    return () => window.clearInterval(timer)
  }, [issuing])

  const fillPublicIP = () => {
    const ip = pf?.public_ips?.find((item) => /^\d{1,3}(\.\d{1,3}){3}$/.test(item))
    if (!ip) return toast.warning('未检测到公网 IPv4，请先点击重新检测')
    issueDirtyRef.current = true
    setIssue((current) => ({ ...current, domains: ip }))
    void runPreflight(ip)
  }

  const updateIssue = <K extends keyof IssueForm>(key: K, value: IssueForm[K]) => {
    issueDirtyRef.current = true
    if (key === 'ca' || key === 'ca_dir') setProbeResult(null)
    setIssue((current) => {
      const next = { ...current, [key]: value }
      if ((key === 'ca' || key === 'ca_dir' || key === 'staging') && !requiresGoogleRelayToken(next.ca, next.ca_dir, next.staging)) {
        next.google_relay_token = ''
      }
      if (key === 'ca') {
        const caMeta = cas.find((c) => c.id === String(value))
        if (caMeta?.has_staging === false) next.staging = false
      }
      return next
    })
  }

  const updateDNSField = (key: string, value: string) => {
    issueDirtyRef.current = true
    setIssue((current) => ({ ...current, dns_fields: { ...current.dns_fields, [key]: value } }))
  }

  // ---- Probe ACME Directory ----
  const probeCurrentDirectory = async () => {
    if (issue.ca === 'custom' && !issue.ca_dir.trim()) {
      return toast.warning('请先填写 ACME 目录 URL')
    }
    setProbing(true)
    setProbeResult(null)
    try {
      const res = await api.post('/certs/acme-profiles/probe', {
        ca: issue.ca,
        ca_dir: issue.ca === 'custom' ? issue.ca_dir.trim() : '',
        staging: issue.staging
      }) as ProbeResult
      setProbeResult(res)
      if (res.ok) toast.success(`ACME 目录连通正常（${res.latency_ms}ms）`)
      else toast.error(res.error || '目录连通性测试失败')
    } finally {
      setProbing(false)
    }
  }

  const probeProfile = async (profile: AcmeProfile) => {
    setProbingProfileId(profile.id)
    try {
      const res = await api.post('/certs/acme-profiles/probe', {
        profile_id: profile.id,
        ca: profile.ca,
        ca_dir: profile.ca_dir,
        staging: profile.staging
      }) as ProbeResult
      setProfileProbeMap((prev) => ({ ...prev, [profile.id]: res }))
      if (res.ok) toast.success(`「${profile.name}」连通正常（${res.latency_ms}ms）`)
      else toast.error(res.error || `「${profile.name}」连通测试失败`)
    } finally {
      setProbingProfileId(null)
    }
  }

  const probeDialogDirectory = async () => {
    if (profileDraft.ca === 'custom' && !profileDraft.ca_dir.trim()) {
      return toast.warning('请先填写 ACME 目录 URL')
    }
    setProfileDialogProbing(true)
    setProfileDialogProbe(null)
    try {
      const res = await api.post('/certs/acme-profiles/probe', {
        ca: profileDraft.ca,
        ca_dir: profileDraft.ca === 'custom' ? profileDraft.ca_dir.trim() : '',
        staging: profileDraft.staging
      }) as ProbeResult
      setProfileDialogProbe(res)
      if (res.ok) toast.success(`目录连通正常（${res.latency_ms}ms）`)
      else toast.error(res.error || '目录连通性测试失败')
    } finally {
      setProfileDialogProbing(false)
    }
  }

  // ---- ACME Profile CRUD Dialog ----
  const openNewProfile = (defaultCA = 'custom') => {
    setProfileEditingId(null)
    setProfileDraft(emptyProfileDraft(defaultCA))
    setProfileDialogProbe(null)
    setProfileDlg(true)
  }

  const openEditProfile = (profile: AcmeProfile) => {
    setProfileEditingId(profile.id)
    setProfileDraft({
      name: profile.name,
      ca: profile.ca,
      ca_dir: profile.ca_dir || '',
      email: profile.email || '',
      eab_kid: profile.eab_kid || '',
      eab_hmac: '',
      google_relay_token: '',
      clear_eab_hmac: false,
      clear_relay_token: false,
      has_eab_hmac: profile.has_eab_hmac,
      has_relay_token: profile.has_relay_token,
      default_challenge: profile.default_challenge || '',
      default_dns_account_id: profile.default_dns_account_id ? String(profile.default_dns_account_id) : '',
      staging: profile.staging,
      is_default: profile.is_default
    })
    setProfileDialogProbe(null)
    setProfileDlg(true)
  }

  const openSaveCurrentAsProfile = () => {
    const canUpdateActive = Boolean(activeProfile && profileSecretsApplicable)
    const suggestedName = canUpdateActive && activeProfile
      ? activeProfile.name
      : issue.ca === 'custom'
        ? (() => {
            try { return `${new URL(issue.ca_dir.trim()).hostname} ACME` } catch { return '自定义 ACME 配置' }
          })()
        : `${caShortName(issue.ca, cas)} 配置`

    setProfileEditingId(canUpdateActive && activeProfile ? activeProfile.id : null)
    setProfileDraft({
      name: suggestedName,
      ca: issue.ca,
      ca_dir: issue.ca === 'custom' ? issue.ca_dir.trim() : '',
      email: issue.email.trim(),
      eab_kid: issue.eab_kid.trim(),
      eab_hmac: issue.eab_hmac.trim(),
      google_relay_token: issue.google_relay_token.trim(),
      clear_eab_hmac: false,
      clear_relay_token: false,
      has_eab_hmac: Boolean(canUpdateActive && activeProfile?.has_eab_hmac),
      has_relay_token: Boolean(canUpdateActive && activeProfile?.has_relay_token),
      default_challenge: issue.challenge,
      default_dns_account_id: issue.challenge === 'dns01' && issue.dns_mode === 'account' ? issue.dns_account_id : '',
      staging: issue.staging,
      is_default: Boolean(canUpdateActive ? activeProfile?.is_default : profiles.length === 0)
    })
    setProfileDialogProbe(null)
    setProfileDlg(true)
  }

  const updateProfileDraft = <K extends keyof AcmeProfileDraft>(key: K, value: AcmeProfileDraft[K]) => {
    if (key === 'ca' || key === 'ca_dir') setProfileDialogProbe(null)
    setProfileDraft((prev) => {
      const next = { ...prev, [key]: value }
      if (key === 'ca') {
        const caMeta = cas.find((c) => c.id === String(value))
        if (caMeta?.has_staging === false) next.staging = false
      }
      if (key === 'eab_hmac' && String(value).trim()) next.clear_eab_hmac = false
      if (key === 'google_relay_token' && String(value).trim()) next.clear_relay_token = false
      return next
    })
  }

  const submitProfile = async () => {
    if (!profileDraft.name.trim()) return toast.warning('请填写配置名称')
    if (profileDraft.ca === 'custom' && !profileDraft.ca_dir.trim()) return toast.warning('请填写 ACME 目录 URL')
    setProfileSaving(true)
    try {
      const payload = {
        name: profileDraft.name.trim(),
        ca: profileDraft.ca,
        ca_dir: profileDraft.ca === 'custom' ? profileDraft.ca_dir.trim() : '',
        email: profileDraft.email.trim(),
        eab_kid: profileDraft.eab_kid.trim(),
        eab_hmac: profileDraft.eab_hmac.trim(),
        google_relay_token: profileDraft.google_relay_token.trim(),
        clear_eab_hmac: profileDraft.clear_eab_hmac,
        clear_relay_token: profileDraft.clear_relay_token,
        default_challenge: profileDraft.default_challenge,
        default_dns_account_id: profileDraft.default_challenge === 'dns01' && profileDraft.default_dns_account_id
          ? Number(profileDraft.default_dns_account_id)
          : 0,
        staging: profileDraft.staging,
        is_default: profileDraft.is_default
      }
      let saved: AcmeProfile
      if (profileEditingId) {
        saved = await api.put(`/certs/acme-profiles/${profileEditingId}`, payload) as AcmeProfile
        toast.success(`已更新 ACME 配置「${saved.name}」`)
      } else {
        saved = await api.post('/certs/acme-profiles', payload) as AcmeProfile
        toast.success(`已加密保存 ACME 配置「${saved.name}」`)
      }
      setProfileDlg(false)
      await loadProfiles()
      if (tab === 'issue') {
        applyProfile(saved, true)
      }
    } finally {
      setProfileSaving(false)
    }
  }

  const toggleDefaultProfile = async (profile: AcmeProfile) => {
    const target = !profile.is_default
    await api.post(`/certs/acme-profiles/${profile.id}/default`, { is_default: target })
    toast.success(target ? `已将「${profile.name}」设为默认配置` : `已取消「${profile.name}」的默认状态`)
    await loadProfiles()
  }

  const deleteProfile = async (profile: AcmeProfile) => {
    try {
      await confirmBox({
        title: '删除 ACME 配置',
        content: `确认删除配置「${profile.name}」？此操作不会影响已签发证书的自动续期。`,
        okText: '删除',
        cancelText: '取消',
        danger: true
      })
    } catch { return }
    await api.delete(`/certs/acme-profiles/${profile.id}`)
    if (activeProfileId === profile.id) setActiveProfileId(null)
    toast.success(`已删除配置「${profile.name}」`)
    await loadProfiles()
  }

  const migrateLegacyCustomDirs = async () => {
    if (!legacyCustomDirs.length) return
    setMigratingLegacy(true)
    try {
      let okCount = 0
      for (const item of legacyCustomDirs) {
        let hostLabel = '自定义 ACME'
        try { hostLabel = new URL(item.dir).hostname } catch { /* fallback */ }
        const name = isGoogleRelayDirectory(item.dir) ? 'Google ACME 中继（迁移）' : `${hostLabel}（迁移）`
        try {
          await api.post('/certs/acme-profiles', {
            name,
            ca: 'custom',
            ca_dir: item.dir,
            email: item.email || '',
            eab_kid: item.eab_kid || '',
            eab_hmac: item.eab_hmac || '',
            google_relay_token: item.google_relay_token || ''
          })
          okCount++
        } catch {
          // continue importing remaining items
        }
      }
      if (okCount > 0) {
        clearLegacyCustomDirs()
        setLegacyCustomDirs([])
        await loadProfiles()
        toast.success(`已将 ${okCount} 条旧版浏览器缓存迁移至服务端加密存储`)
      } else {
        toast.error('迁移失败，请手动重新添加配置')
      }
    } finally {
      setMigratingLegacy(false)
    }
  }

  const dismissLegacyCustomDirs = () => {
    clearLegacyCustomDirs()
    setLegacyCustomDirs([])
  }

  // ---- Deploy / Renew / Issue / Upload / Delete / Download ----
  const openDeploy = async (row: CertRow) => {
    setDeployRow(row)
    setDeployResults(null)
    setDeployForceHTTPS(true)
    try {
      const raw = await api.get('/sites') as Array<{ site?: CertSite } & Partial<CertSite>>
      const all = (raw || []).map((entry) => (entry?.site ? entry.site : entry as CertSite))
      const sans = row.domains?.length ? row.domains : [row.domain]
      const matched = all.filter((site) => (site.domains || '').split(/[\s,;]+/).filter(Boolean).some((host: string) => domainCoveredBy(host, sans)))
      setSites(matched)
      setDeploySites(matched.map((site) => String(site.id)))
    } catch {
      setSites([])
      setDeploySites([])
    }
    setDeployDlg(true)
  }

  const toggleDeploySite = (id: string) => setDeploySites((current) => (current.includes(id) ? current.filter((item) => item !== id) : [...current, id]))
  const setAllDeploySites = (on: boolean) => setDeploySites(on ? sites.map((site) => String(site.id)) : [])

  const doDeploy = async () => {
    if (!deploySites.length) return toast.warning('请选择目标网站')
    setDeploying(true)
    try {
      const resp = await api.post('/sites/apply-cert', {
        site_ids: deploySites.map(Number),
        cert_domain: deployRow?.domain,
        force_https: deployForceHTTPS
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
    } finally {
      setDeploying(false)
    }
  }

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
    } finally {
      setRedeploying(false)
    }
  }

  const doRenew = async (row: CertRow) => {
    if (renewDomain) return
    try {
      await confirmBox({
        title: '立即续期',
        content: `对「${row.domain}」立即发起 ACME 续期？最长需 3 分钟，成功后自动同步已绑定站点与 CDN。`,
        okText: '续期',
        cancelText: '取消'
      })
    } catch { return }
    setRenewDomain(row.domain)
    try {
      await api.post(`/certs/${encodeURIComponent(row.domain)}/renew`, {}, { timeout: 200000 })
      toast.success('续期成功，证书已换新并自动同步站点')
      void load()
    } finally {
      setRenewDomain('')
    }
  }

  const doIssue = async () => {
    if (!parsedDomains.length || !issue.email.trim()) return toast.warning('请填写域名与邮箱')
    const customCA = issue.ca === 'custom'
    if (customCA && !issue.ca_dir.trim()) return toast.warning('自定义 CA 需填写 ACME 目录 URL')
    if (needsGoogleRelayToken && !effectiveHasRelayToken) return toast.warning('请填写 Google ACME 网关令牌')
    if (requiresEAB && (!issue.eab_kid.trim() || !effectiveHasEABHmac)) return toast.warning('当前 CA 需要填写 EAB KeyID 与 EAB HMAC Key')
    if (hasWildcard && !isDnsChallenge) return toast.warning('泛域名证书必须使用 DNS-01 验证')
    if (isDnsChallenge && issue.dns_mode === 'account' && !issue.dns_account_id) return toast.warning('请选择域名解析账户，或切换为手动填写')
    if (isDnsChallenge && issue.dns_mode === 'manual' && !issue.dns_provider) return toast.warning('DNS-01 验证需选择 DNS 服务商')

    setIssueElapsed(0)
    setIssuing(true)
    try {
      const useProfileId = profileSecretsApplicable && activeProfile ? activeProfile.id : 0
      await api.post('/certs/issue', {
        domains: parsedDomains,
        email: issue.email.trim(),
        staging: issue.staging,
        ...(useProfileId ? { profile_id: useProfileId } : {}),
        ca: issue.ca,
        eab_kid: issue.eab_kid.trim(),
        eab_hmac: issue.eab_hmac.trim(),
        ...(needsGoogleRelayToken && issue.google_relay_token.trim() ? { google_relay_token: issue.google_relay_token.trim() } : {}),
        challenge: isIPCert && issue.challenge === 'dns01' ? 'http01' : issue.challenge,
        ...(customCA ? { ca_dir: issue.ca_dir.trim() } : {}),
        ...(isDnsChallenge
          ? issue.dns_mode === 'account'
            ? { dns_account_id: Number(issue.dns_account_id) }
            : { dns_provider: issue.dns_provider, dns_fields: issue.dns_fields }
          : {})
      }, { timeout: 200000 })
      toast.success('签发成功，证书已加入列表')
      safeSetItem('wm_acme_email', issue.email.trim())
      safeSetItem('wm_acme_ca', issue.ca)
      if (customCA) safeSetItem('wm_acme_cadir', issue.ca_dir.trim())
      setTab('list')
      void load()
      void loadProfiles()
      void openDeploy({ domain: parsedDomains[0], domains: parsedDomains, days_left: 90, source: 'acme' })
    } finally {
      setIssuing(false)
    }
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
    } finally {
      setUploading(false)
    }
  }

  const del = async (row: CertRow) => {
    try {
      await confirmBox({
        title: '删除证书',
        content: `确认删除证书「${row.domain}」？引用它的站点需手动更换证书`,
        okText: '删除',
        cancelText: '取消',
        danger: true
      })
    } catch { return }
    await api.delete(`/certs/${row.domain}`)
    void load()
  }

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

  const options = useMemo(() => {
    const providerNames = new Map(dnsAccountProviders.map((provider) => [provider.id, provider.name]))
    return {
      ca: cas.map((ca) => ({ value: ca.id, label: ca.name })),
      dns: dnsProviders.map((provider) => ({ value: provider.id, label: provider.name })),
      dnsAccounts: dnsAccounts.map((account) => ({
        value: String(account.id),
        label: `${account.name}（${providerNames.get(account.provider) || account.provider}）`
      })),
      sites: sites.map((site) => ({
        value: String(site.id),
        label: site.domains ? `${site.name}（${site.domains}）` : `${site.name}`
      }))
    }
  }, [cas, dnsProviders, sites, dnsAccounts, dnsAccountProviders])

  return {
    tab, setTab,
    certs, loading, expiringCount, healthyAutoRenewCount,
    cas, issue, curCA, curDnsFields, parsedDomains, isIPCert, hasWildcard, isDnsChallenge,
    needsGoogleRelayToken, requiresEAB, showEABSection,
    effectiveHasEABHmac, effectiveHasRelayToken, readinessIssues,
    activeProfile, activeProfileId, profileSecretsApplicable,
    profiles, profilesLoading, loadProfiles, applyProfile, detachProfile, useProfileToIssue,
    toggleDefaultProfile, deleteProfile,
    legacyCustomDirs, migratingLegacy, migrateLegacyCustomDirs, dismissLegacyCustomDirs,
    probing, probeResult, probeCurrentDirectory,
    probingProfileId, profileProbeMap, probeProfile,
    profileDlg, setProfileDlg, profileEditingId, profileDraft, profileSaving,
    profileDialogProbe, profileDialogProbing, probeDialogDirectory,
    openNewProfile, openEditProfile, openSaveCurrentAsProfile, updateProfileDraft, submitProfile,
    options, dnsAccounts, loadDnsAccounts,
    issuing, issueElapsed, openIssue, updateIssue, updateDNSField, doIssue,
    pf, pfLoading, runPreflight, fillPublicIP,
    upDlg, setUpDlg, uploading, up, setUp, doUpload,
    deployDlg, setDeployDlg, deployRow, sites, deploySites, deployForceHTTPS, setDeployForceHTTPS,
    deploying, deployResults, redeploying, openDeploy, toggleDeploySite, setAllDeploySites, doDeploy, doRedeploy,
    doRenew, renewDomain, load, del,
    downDlg, setDownDlg, downRow, downFormat, setDownFormat, downPass, setDownPass, downBusy,
    openDownloadDlg, doDownload
  }
}

export type CertsModel = ReturnType<typeof useCertsModel>
