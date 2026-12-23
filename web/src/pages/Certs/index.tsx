import { CheckCircle2, Gauge, Mail, RefreshCw, Stamp, UploadCloud, XCircle } from 'lucide-react'
import { Switch } from '@heroui/react/switch'
import { Checkbox } from '@heroui/react/checkbox'
import { Alert, Button, DataTable, Dialog, Drawer, FormField, Input, Panel, PasswordInput, RadioGroup, SelectField, StatusPill, TextAreaField, Tooltip, type DataTableColumn } from '../../components/kit'
import { issuePhase, renewBadge, sourceLabel, useCertsModel, type CertRow, type PreflightDomain } from './useCertsModel'

// portPill 预检端口状态徽标：可用 / 被 Web 引擎占用（挑战直通不停站或签发时自动让位）/ 被未知进程占用。
function portPill(model: ReturnType<typeof useCertsModel>, port: '80' | '443') {
  const info = model.pf?.ports?.[port]
  if (!info) return <StatusPill label={`${port} 未知`} tone="neutral" />
  if (info.free) return <StatusPill label={`${port} 可用`} tone="ok" />
  if (info.yieldable) {
    if (info.file_challenge) return <StatusPill label={`${port} 占用（${info.engine_label || 'Web 服务'}，挑战直通不停站）`} tone="ok" />
    return <StatusPill label={`${port} 占用（${info.engine_label || 'Web 服务'}，签发时自动让位）`} tone="warn" />
  }
  return <StatusPill label={`${port} 被其他进程占用`} tone="danger" />
}

// domainPill 预检单域名/IP 结论徽标与告警文案。
function domainPill(d: PreflightDomain) {
  const label = d.is_ip ? (d.private ? '内网 IP' : '公网 IP') : d.resolves ? (d.resolves_to_server ? '解析正确' : '解析不一致') : '未解析'
  const tone: 'ok' | 'warn' | 'danger' = d.private || (!d.resolves && !d.is_ip) || (d.resolves && !d.resolves_to_server && !d.is_ip) ? 'danger' : d.is_ip || d.resolves_to_server ? 'ok' : 'warn'
  return (
    <div key={d.domain} className="flex flex-col gap-0.5">
      <div className="flex items-center gap-2">
        <span className="font-mono text-xs">{d.domain}</span>
        <StatusPill label={label} tone={tone} />
      </div>
      {d.warning ? <p className="text-xs text-muted">{d.warning}</p> : null}
    </div>
  )
}

export default function CertsPage() {
  const model = useCertsModel()
  const columns: DataTableColumn<CertRow>[] = [
    { key: 'domain', header: '主域名', width: 170, cell: (row) => <b className="font-mono">{row.domain}</b> },
    { key: 'domains', header: '包含域名', width: 250, cell: (row) => <div className="truncate font-mono" title={(row.domains || []).join(', ')}>{(row.domains || []).join(', ')}</div> },
    { key: 'expiry', header: '到期时间', width: 130, cell: (row) => <span className="font-mono">{row.not_after?.slice(0, 10)}</span> },
    { key: 'days', header: '剩余', width: 100, cell: (row) => <StatusPill label={`${row.days_left} 天`} tone={row.days_left < 15 ? 'danger' : row.days_left < 30 ? 'warn' : 'ok'} /> },
    { key: 'source', header: '来源', width: 90, cell: (row) => <StatusPill label={sourceLabel(row.source)} tone={row.source === 'upload' ? 'neutral' : 'info'} /> },
    {
      key: 'renew', header: '自动续期', width: 110, cell: (row) => {
        const badge = renewBadge(row)
        if (!badge) return <span className="text-xs text-muted">—</span>
        const pill = <StatusPill label={badge.label} tone={badge.tone} />
        return badge.tip ? <Tooltip title={badge.tip}>{pill}</Tooltip> : pill
      }
    },
    {
      key: 'actions', header: '操作', width: 250, align: 'end', cell: (row) => (
        <div className="flex justify-end items-center gap-1">
          {/* 四按钮同为 HeroButton 同规格；下载经 Dialog 选格式，避开表格行内 DropdownMenu
              的样式覆盖与溢出问题；续期仅对 ACME 证书开放（上传证书无法续签） */}
          <Button type="text" size="sm" onClick={() => void model.openDeploy(row)}>部署</Button>
          <Button type="text" size="sm" onClick={() => model.openDownloadDlg(row)}>下载</Button>
          {row.source === 'acme' ? (
            <Button type="text" size="sm" loading={model.renewDomain === row.domain} disabled={!!model.renewDomain && model.renewDomain !== row.domain} onClick={() => void model.doRenew(row)}>续期</Button>
          ) : null}
          <Button type="danger-ghost" size="sm" onClick={() => void model.del(row)}>删除</Button>
        </div>
      )
    }
  ]

  return (
    <main className="flex min-w-0 flex-col gap-4">
      <Panel
        title="证书列表"
        description="ACME 证书到期自动续期并同步站点与 CDN，异常自动重试与告警"
        icon={Stamp}
        flush
        actions={<div className="flex flex-wrap items-center gap-2">
          <StatusPill label={`${model.certs.length} 张证书`} tone="neutral" />
          <StatusPill label={`${model.expiringCount} 张即将到期`} tone={model.expiringCount ? 'warn' : 'ok'} />
          <Button size="sm" onClick={() => model.setUpDlg(true)}>上传证书</Button>
          <Button size="sm" type="primary" onClick={model.openIssue}>申请证书</Button>
          <Button size="sm" icon={RefreshCw} onClick={() => void model.load()}>刷新</Button>
        </div>}
      >
        <DataTable columns={columns} rows={model.certs} rowKey={(row) => row.domain} loading={model.loading} emptyTitle="还没有托管证书" emptyDescription="上传已有证书，或通过 Let's Encrypt 自动签发。" ariaLabel="证书列表" />
      </Panel>

      {/* 付费证书购买渠道：仅展示联系邮箱，面板内下单/兑换码等能力代码保留但不再挂载 */}
      <Panel title="付费证书" icon={Mail}>
        <p className="text-sm text-muted">购买商业 SSL 证书（DV / OV / EV）请联系邮箱：<a href="mailto:ssl@hanyuxin.cn" className="font-mono text-accent hover:underline">ssl@hanyuxin.cn</a></p>
      </Panel>

      <Drawer
        open={model.issueDlg}
        title="申请免费证书（ACME）"
        width={720}
        busy={model.issuing}
        onOpenChange={model.setIssueDialogOpen}
        footer={<><Button type="text" disabled={model.issuing} onClick={() => model.setIssueDialogOpen(false)}>取消</Button><Button type="primary" loading={model.issuing} onClick={() => void model.doIssue()}>开始签发（最长 3 分钟）</Button></>}
      >
        <Panel title="基本信息" dense>
          <FormField label="证书 CA" help={model.curCA?.doc}>
            <SelectField options={model.options.ca} value={model.issue.ca} onChange={(value) => model.updateIssue('ca', String(value))} />
          </FormField>
          {model.issue.ca === 'custom' ? (
            <>
              <FormField label="ACME 目录 URL" help="自建/私有 ACME 服务（step-ca、certify 等）的 directory 地址；服务使用私有 TLS 证书时自动跳过校验；测试环境开关对该目录无效。点「保存」记住当前全部配置（邮箱、EAB、网关令牌），签发成功后也会自动保存。">
                <div className="flex items-center gap-2">
                  <Input value={model.issue.ca_dir} onChange={(value) => model.updateIssue('ca_dir', value)} className="font-mono text-xs" placeholder="https://acme.example.com/directory" />
                  <Button size="sm" type="text" onClick={model.saveCustomDir}>保存</Button>
                </div>
              </FormField>
              {!!model.customDirs.length ? (
                <FormField label="已保存的自定义配置" help="点击整条填入（目录、邮箱、EAB、网关令牌），填完即可直接申请；删除仅移除本地记忆，不影响已签发证书的自动续期。">
                  <div className="flex flex-wrap gap-1.5">
                    {model.customDirs.map((item) => (
                      <span key={item.dir} className="flex items-center gap-1.5 rounded-md bg-surface-tertiary px-1.5 py-0.5 font-mono text-xs">
                        <button type="button" className="max-w-72 truncate" title={`填入 ${item.dir} 的全部配置`} onClick={() => model.applyCustomDir(item)}>{item.dir}</button>
                        {item.eab_kid || item.eab_hmac ? <span className="text-muted">EAB</span> : null}
                        {item.google_relay_token ? <span className="text-muted">令牌</span> : null}
                        <button type="button" className="text-muted hover:text-danger" title="删除这条记忆" onClick={() => model.removeCustomDir(item.dir)}>×</button>
                      </span>
                    ))}
                  </div>
                </FormField>
              ) : null}
            </>
          ) : null}
          <FormField label="域名 / IP">
            <Input value={model.issue.domains} onChange={(value) => model.updateIssue('domains', value)} placeholder="example.com, www.example.com 或公网 IP（如 1.2.3.4）" className="font-mono text-xs" />
          </FormField>
          {model.isIPCert ? <Alert tone="warn">检测到 IP 地址：IP 证书仅 Let's Encrypt 支持，强制使用 shortlived 短有效期（约 6 天，自动续期）；仅支持 HTTP-01（80 端口）或 TLS-ALPN-01（443 端口），不支持 DNS 验证。签发期间对应端口必须对外可达（被面板 Web 服务器占用时走挑战直通或自动让位，不停站）。</Alert> : null}
          <FormField label="邮箱"><Input value={model.issue.email} onChange={(value) => model.updateIssue('email', value)} placeholder="用于 ACME 账户注册" /></FormField>
        </Panel>

        <Panel
          title="环境检测"
          icon={Gauge}
          dense
          actions={<Button size="sm" type="text" loading={model.pfLoading} icon={RefreshCw} onClick={() => void model.runPreflight()}>重新检测</Button>}
        >
          <div className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2">
              {portPill(model, '80')}
              {portPill(model, '443')}
              <span className="text-xs text-muted">检测本机端口占用与公网出口</span>
            </div>
            {!!model.pf?.public_ips?.length ? (
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-xs text-muted">本机公网 IP：</span>
                {model.pf.public_ips.map((ip) => <span key={ip} className="rounded-md bg-surface-tertiary px-1.5 py-0.5 font-mono text-xs">{ip}</span>)}
                <Button size="sm" type="text" icon={UploadCloud} onClick={model.fillPublicIP}>填入 IPv4</Button>
              </div>
            ) : null}
            {!!model.pf?.domains?.length ? <div className="flex flex-col gap-1.5">{model.pf.domains.map(domainPill)}</div> : null}
            {!model.pf?.domains?.length ? <p className="text-xs text-muted">填写域名/IP 后点「重新检测」：校验解析是否指向本机、端口是否可验证（DNS-01 不依赖解析与端口）。</p> : null}
          </div>
        </Panel>

        {model.curCA?.eab || model.needsGoogleRelayToken ? <Panel title={`EAB 外部账户绑定${model.requiresEAB ? '（必填）' : '（可选）'}`} dense>
          <FormField label="EAB KeyID"><Input value={model.issue.eab_kid} onChange={(value) => model.updateIssue('eab_kid', value)} className="font-mono text-xs" placeholder={model.requiresEAB ? '必填' : '可选'} /></FormField>
          <FormField label="EAB HMAC Key"><PasswordInput value={model.issue.eab_hmac} onChange={(value) => model.updateIssue('eab_hmac', value)} className="font-mono text-xs" placeholder={model.requiresEAB ? '必填（base64url 字符串）' : '可选'} /></FormField>
        </Panel> : null}

        {model.needsGoogleRelayToken ? <Panel title="Google ACME 网关" dense>
          <FormField label="网关令牌" help="填写 Cloudflare Worker 的 RELAY_TOKEN，并在上方填写 Google EAB KeyID 与 HMAC Key。三项是不同凭据；网关令牌加密保存，用于后续自动续期。">
            <PasswordInput value={model.issue.google_relay_token} onChange={(value) => model.updateIssue('google_relay_token', value)} className="font-mono text-xs" placeholder="Worker RELAY_TOKEN" />
          </FormField>
        </Panel> : null}

        <Panel title="校验方式" dense>
          <FormField label="挑战类型" help="HTTP-01 需 80 端口可达；TLS-ALPN-01 需 443 端口可达；泛域名必须使用 DNS-01。">
            <RadioGroup label="挑战类型" button options={model.challengeOptions} value={model.issue.challenge} onChange={(value) => model.updateIssue('challenge', value)} />
          </FormField>
          {model.issue.challenge === 'dns01' ? <>
            <FormField label="凭据来源" help="引用「域名解析」模块已配置的账户：签发与自动续期均运行时读取账户当前凭据，账户更换密钥后无需在证书侧重新配置。">
              <RadioGroup label="凭据来源" button options={[{ label: '域名解析账户', value: 'account' }, { label: '手动填写', value: 'manual' }]} value={model.issue.dns_mode} onChange={(value) => model.updateIssue('dns_mode', value)} />
            </FormField>
            {model.issue.dns_mode === 'account' ? <>
              {!model.dnsAccounts.length ? <Alert tone="warn">还没有域名解析账户：请到「域名解析 → 解析账户」添加（如华为云 DNS），或将凭据来源切换为手动填写。</Alert> : null}
              <FormField label="DNS 账户">
                <SelectField filterable options={model.options.dnsAccounts} value={model.issue.dns_account_id} onChange={(value) => model.updateIssue('dns_account_id', String(value))} placeholder="选择域名解析账户" />
              </FormField>
            </> : <>
              <FormField label="DNS 服务商"><SelectField filterable options={model.options.dns} value={model.issue.dns_provider} onChange={(value) => model.updateIssue('dns_provider', String(value))} /></FormField>
              {model.curDnsFields.map((field) => <FormField key={field.key} label={field.required || field.label.includes('可选') ? field.label : `${field.label}（可选）`}>
                {field.textarea ? <TextAreaField value={model.issue.dns_fields[field.key] || ''} onChange={(value) => model.updateDNSField(field.key, value)} rows={4} className="font-mono text-xs" placeholder={field.placeholder} /> : field.secret ? <PasswordInput value={model.issue.dns_fields[field.key] || ''} onChange={(value) => model.updateDNSField(field.key, value)} placeholder={field.placeholder} /> : <Input value={model.issue.dns_fields[field.key] || ''} onChange={(value) => model.updateDNSField(field.key, value)} placeholder={field.placeholder} />}
              </FormField>)}
            </>}
          </> : null}
          <FormField label="测试环境" help={model.curCA?.has_staging ? 'staging 速率限制宽松，验证流程可用后再切正式' : '该 CA 无公开测试环境'}>
            <Switch isSelected={model.issue.staging} isDisabled={!model.curCA?.has_staging} onChange={(value) => model.updateIssue('staging', value)} aria-label="测试环境"><Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control></Switch.Content></Switch>
          </FormField>
        </Panel>

        {model.issuing ? (
          <Alert tone="neutral">
            {issuePhase(model.issueElapsed, model.isDnsChallenge)}
            <span className="ml-1 font-mono text-xs text-muted">{model.issueElapsed}s</span>
          </Alert>
        ) : null}
      </Drawer>

      <Dialog open={model.deployDlg} title={`部署 ${model.deployRow?.domain || ''} 到网站`} width={640} confirmLoading={model.deploying} okText="部署并启用 HTTPS" onOpenChange={model.setDeployDlg} onOk={() => void model.doDeploy()}>
        {!!model.deployRow?.bound_sites?.length ? (
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <div className="min-w-0 flex-1">
              <Alert tone="info">该证书已绑定 {model.deployRow.bound_sites.length} 个站点（{model.deployRow.bound_sites.join('、')}），续期后自动生效。站点 HTTPS 异常时可一键同步重部署。</Alert>
            </div>
            <Button size="sm" loading={model.redeploying} onClick={() => void model.doRedeploy()}>同步重部署</Button>
          </div>
        ) : null}
        {!!model.sites.length ? (
          <FormField label="目标网站" help="仅列出证书域名可覆盖的站点（精确或泛域名匹配）；默认全选，可按需取消。部署逐站校验并返回结果。">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs text-muted">已选 {model.deploySites.length}/{model.sites.length}</span>
              <span className="flex items-center gap-2 text-xs text-muted">
                <button type="button" className="underline decoration-dotted" onClick={() => model.setAllDeploySites(true)}>全选</button>
                <button type="button" className="underline decoration-dotted" onClick={() => model.setAllDeploySites(false)}>清空</button>
              </span>
            </div>
            <div className="mt-1.5 flex flex-col gap-1.5">
              {model.sites.map((site) => {
                const id = String(site.id)
                return (
                  <Checkbox key={id} isSelected={model.deploySites.includes(id)} onChange={() => model.toggleDeploySite(id)} aria-label={site.name}>
                    <Checkbox.Content>
                      <Checkbox.Control><Checkbox.Indicator /></Checkbox.Control>
                      <span className="text-sm">{site.name}</span>
                      {site.domains ? <span className="ml-1 font-mono text-xs text-muted">{site.domains}</span> : null}
                    </Checkbox.Content>
                  </Checkbox>
                )
              })}
            </div>
          </FormField>
        ) : (
          <Alert tone="warn">没有域名匹配的站点：站点需绑定证书的域名（或其子域名，泛域名证书覆盖单层子域名）。可先到「网站管理」修改站点域名后重试。</Alert>
        )}
        <FormField label="强制 HTTPS" help="开启后站点 80 端口访问自动 301 跳转到 HTTPS。">
          <Switch isSelected={model.deployForceHTTPS} onChange={(value) => model.setDeployForceHTTPS(value)} aria-label="强制 HTTPS"><Switch.Content><Switch.Control><Switch.Thumb /></Switch.Control>{model.deployForceHTTPS ? '开启' : '关闭'}</Switch.Content></Switch>
        </FormField>
        {!!model.deployResults?.length ? (
          <FormField label="部署结果">
            <div className="flex flex-col gap-1">
              {model.deployResults.map((r) => (
                <div key={r.site_id} className="flex items-start gap-1.5 text-xs">
                  {r.ok ? <CheckCircle2 className="mt-0.5 size-3.5 shrink-0 text-accent" /> : <XCircle className="mt-0.5 size-3.5 shrink-0 text-danger" />}
                  <span className="font-medium">{r.site}</span>
                  {r.error ? <span className="text-muted">{r.error}</span> : null}
                </div>
              ))}
            </div>
          </FormField>
        ) : null}
      </Dialog>

      <Dialog open={model.upDlg} title="上传证书" width={720} showCancel confirmLoading={model.uploading} okText="上传" onOpenChange={model.setUpDlg} onOk={() => void model.doUpload()}>
        <Alert tone="neutral">上传后将校验证书与私钥是否配对；fullchain 与私钥需同时提供。</Alert>
        <FormField label="证书 PEM"><TextAreaField value={model.up.cert} onChange={(cert) => model.setUp((current) => ({ ...current, cert }))} rows={7} className="font-mono text-xs" placeholder="-----BEGIN CERTIFICATE-----（fullchain）" /></FormField>
        <FormField label="私钥 PEM"><TextAreaField value={model.up.key} onChange={(key) => model.setUp((current) => ({ ...current, key }))} rows={5} className="font-mono text-xs" placeholder="-----BEGIN PRIVATE KEY-----" /></FormField>
      </Dialog>

      <Dialog
        open={model.downDlg}
        title={`下载证书（${model.downRow?.domain || ''}）`}
        width={560}
        showCancel
        confirmLoading={model.downBusy}
        okText="下载"
        onOpenChange={model.setDownDlg}
        onOk={() => void model.doDownload()}
      >
        <Alert tone="neutral">后端自动转换格式：Tomcat 用 PFX/JKS，IIS 用 PFX，Apache 打包 crt+key，Nginx/其他打包含 pem+crt+key，CER 用于 Windows 信任库，ZIP 打包整体迁移；根证书可单独下载用于客户端信任。Tomcat/JKS/PFX 密码留空使用默认密码 clupanel。</Alert>
        <FormField label="导出格式">
          <SelectField
            value={model.downFormat}
            onChange={(value) => model.setDownFormat(String(value))}
            options={[
              { value: 'zip', label: 'ZIP 打包（证书 + 私钥 + 说明，推荐迁移用）' },
              { value: 'pfx', label: 'Tomcat（PFX 格式）' },
              { value: 'jks', label: 'Tomcat（JKS 格式）' },
              { value: 'apache', label: 'Apache（crt + key）' },
              { value: 'nginx', label: 'Nginx（pem + crt + key，适用大部分场景）' },
              { value: 'iis', label: 'IIS（PFX）' },
              { value: 'other', label: '其他（pem + crt + key）' },
              { value: 'root', label: '根证书下载（crt）' },
              { value: 'pem', label: '证书链 PEM（fullchain.pem）' },
              { value: 'key', label: '私钥 KEY（privkey.pem）' },
              { value: 'crt', label: '单证书 CER（DER，Windows 信任库）' }
            ]}
          />
        </FormField>
        {['pfx', 'iis', 'jks'].includes(model.downFormat) ? (
          <FormField label="导出密码" help="导入 Tomcat/IIS 时需要输入此密码；留空使用默认密码 clupanel。">
            <PasswordInput value={model.downPass} onChange={model.setDownPass} autoComplete="new-password" placeholder="留空则使用默认密码" />
          </FormField>
        ) : null}
      </Dialog>
    </main>
  )
}
