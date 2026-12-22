import { Activity, Cloud, FileText, Globe, Plus, RefreshCw, ShieldCheck, Upload } from 'lucide-react'
import { Alert, Button, DataTable, Dialog, Drawer, EmptyState, FormField, Input, NumberField, Panel, PasswordInput, Segmented, SelectField, StatCard, StatusPill, TextAreaField, type DataTableColumn } from '../../components/kit'
import { fmtTime, CDN_CRED_GROUPS, IMPORT_PLACEHOLDER, TYPE_META, useDnsModel, type CdnCredStatus, type DNSAccount, type DNSLog, type DNSRecord, type ImportItem } from './useDnsModel'

const tabs = [{ label: '解析账户', value: 'accounts' as const }, { label: '解析记录', value: 'records' as const }, { label: '解析日志', value: 'logs' as const }]
const actionNames: Record<string, string> = { create: '新建', update: '更新', skip: '已一致', delete: '删除' }

export default function DnsPage() {
  const model = useDnsModel()
  const supportedProviderCount = model.providers.filter((provider) => provider.supported).length
  const successLogCount = model.logs.filter((row) => row.status === 'success').length
  const failureLogCount = model.logs.filter((row) => row.status !== 'success').length
  const currentAccount = model.accounts.find((account) => String(account.id) === model.recAccountId)
  const accountColumns: DataTableColumn<DNSAccount>[] = [
    { key: 'name', header: '名称', width: 160, cell: (row) => <b>{row.name}</b> },
    { key: 'provider', header: '服务商', width: 180, cell: (row) => <StatusPill label={model.providerName(row.provider)} tone="info" /> },
    { key: 'created', header: '添加时间', width: 180, cell: (row) => <span className="font-mono text-muted">{fmtTime(row.created_at)}</span> },
    { key: 'actions', header: '操作', width: 210, align: 'end', cell: (row) => <div className="flex justify-end gap-1">
      <Button type="text" size="sm" loading={model.testing === row.id} onClick={() => void model.testAccount(row)}>测试</Button>
      <Button type="text" size="sm" onClick={() => model.openEditAccount(row)}>编辑</Button>
      <Button type="danger-ghost" size="sm" onClick={() => void model.delAccount(row)}>删除</Button>
    </div> }
  ]
  const recordColumns: DataTableColumn<DNSRecord>[] = [
    { key: 'name', header: '主机记录', width: 200, cell: (row) => <b className="font-mono">{row.name}</b> },
    { key: 'type', header: '类型', width: 90, cell: (row) => <StatusPill label={row.type} tone="info" /> },
    { key: 'value', header: '记录值', width: 220, cell: (row) => <span className="font-mono">{row.value}</span> },
    { key: 'ttl', header: 'TTL', width: 90, align: 'end', cell: (row) => <span className="font-mono">{row.ttl}</span> },
    { key: 'line', header: '线路', width: 100, cell: (row) => <span className="text-muted">{row.line || '默认'}</span> },
    { key: 'actions', header: '操作', width: 150, align: 'end', cell: (row) => <div className="flex justify-end gap-1"><Button type="text" size="sm" onClick={() => model.openEditRecord(row)}>编辑</Button><Button type="danger-ghost" size="sm" onClick={() => void model.delRecord(row)}>删除</Button></div> }
  ]
  const logColumns: DataTableColumn<DNSLog>[] = [
    { key: 'time', header: '时间', width: 180, cell: (row) => <span className="font-mono text-muted">{fmtTime(row.created_at)}</span> },
    { key: 'site', header: '来源', width: 120, cell: (row) => row.site ? <StatusPill label={row.site} tone="neutral" /> : <span className="text-muted">手动</span> },
    { key: 'domain', header: '域名', width: 200, cell: (row) => <b className="font-mono">{row.domain}</b> },
    { key: 'type', header: '类型', width: 80, cell: (row) => <span className="font-mono">{row.record_type}</span> },
    { key: 'value', header: '记录值', width: 160, cell: (row) => <span className="font-mono">{row.value}</span> },
    { key: 'action', header: '动作', width: 100, cell: (row) => <StatusPill label={actionNames[row.action] || row.action} tone={row.action === 'skip' ? 'neutral' : 'info'} /> },
    { key: 'status', header: '状态', width: 100, cell: (row) => <StatusPill label={row.status === 'success' ? '成功' : '失败'} tone={row.status === 'success' ? 'ok' : 'danger'} /> },
    { key: 'message', header: '说明', width: 180, cell: (row) => <span className="text-muted">{row.message}</span> }
  ]
  const importColumns: DataTableColumn<ImportItem>[] = [
    { key: 'line', header: '行', width: 60, cell: (row) => <span className="font-mono text-muted">{row.line ?? '—'}</span> },
    { key: 'domain', header: '记录', width: 220, cell: (row) => <b className="font-mono">{row.domain || '—'}</b> },
    { key: 'type', header: '类型', width: 110, cell: (row) => <span className="font-mono">{row.type || '—'}</span> },
    { key: 'value', header: '值', width: 220, cell: (row) => <span className="font-mono">{row.value || '—'}</span> },
    { key: 'ttl', header: 'TTL', width: 80, align: 'end', cell: (row) => <span className="font-mono">{row.ttl || '—'}</span> },
    { key: 'status', header: '结果', width: 90, cell: (row) => <StatusPill label={row.status === 'success' ? '成功' : '失败'} tone={row.status === 'success' ? 'ok' : 'danger'} /> },
    { key: 'message', header: '说明', cell: (row) => <span className="text-muted">{row.message}</span> }
  ]
  const groupStatus = (id: string): CdnCredStatus => (model.cdnStatus as Record<string, CdnCredStatus>)[id] || {}

  return (
    <main className="flex min-w-0 flex-col gap-4 pb-6">
      <section className="relative overflow-hidden rounded-[24px] border border-border bg-surface shadow-[var(--card-shadow)]">
        <div className="pointer-events-none absolute -right-14 -top-24 size-64 rounded-full bg-accent/10 blur-3xl" />
        <div className="relative flex flex-wrap items-center justify-between gap-4 px-5 py-4 xl:px-6">
          <div className="flex min-w-0 items-start gap-3">
            <span className="mt-1 grid size-11 shrink-0 place-items-center rounded-2xl bg-accent-soft text-accent"><Globe className="size-5" /></span>
            <div className="min-w-0">
              <div className="mb-1.5 flex items-center gap-2 text-[10px] font-semibold uppercase tracking-[0.18em] text-accent"><span className="size-1.5 rounded-full bg-accent" />DNS 工作区</div>
              <h1 className="text-2xl font-semibold tracking-tight text-foreground">域名解析</h1>
              <p className="mt-1 text-sm text-muted">统一管理多云解析账户、DNS 记录与操作留痕</p>
            </div>
          </div>
          <div className="relative flex flex-wrap items-center gap-2">
            <StatusPill label="凭据加密存储" tone="ok" />
            <Button size="sm" icon={ShieldCheck} onClick={model.openCdnCfg}>CDN 凭据</Button>
            <Button size="sm" type="primary" icon={Plus} onClick={model.openAddAccount}>添加解析账户</Button>
          </div>
        </div>
        <div className="relative flex flex-wrap items-center justify-between gap-3 border-t border-separator bg-surface-secondary/40 px-5 py-2.5 xl:px-6">
          <Segmented options={tabs} value={model.tab} onChange={(value) => model.setTab(value as typeof model.tab)} />
          <span className="text-xs text-muted">账户凭据由服务端 AES-GCM 加密保存</span>
        </div>
      </section>

      {model.tab === 'accounts' ? <>
        <div className="grid gap-3 sm:grid-cols-3">
          <StatCard title="已接入账户" value={model.accLoading ? '…' : model.accounts.length} hint="可用于记录管理与自动解析" icon={Cloud} tone={model.accounts.length ? 'success' : 'default'} />
          <StatCard title="可用服务商" value={supportedProviderCount || '—'} hint="按服务商 API 能力动态展示" icon={Globe} />
          <StatCard title="解析操作记录" value={model.logLoading ? '…' : model.logs.length} hint="自动解析与手动操作留痕" icon={Activity} />
        </div>
        <div className="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1.55fr)_minmax(300px,.75fr)]">
          <Panel title="解析账户" description="连接云厂商 API 后，在这里验证和管理凭据" icon={Cloud} flush actions={<div className="flex items-center gap-2"><StatusPill label={`${model.accounts.length} 个账户`} tone="neutral" /><Button size="sm" icon={RefreshCw} onClick={() => void model.loadAccounts()}>刷新</Button></div>}>
            {!model.accounts.length && !model.accLoading ? <div className="p-3"><EmptyState title="还没有解析账户" description="添加云服务商 API 凭据后，即可读取主域名并管理 DNS 记录。" action={<Button size="sm" type="primary" icon={Plus} onClick={model.openAddAccount}>连接服务商</Button>} /></div> : <DataTable columns={accountColumns} rows={model.accounts} rowKey={(row) => String(row.id)} loading={model.accLoading} ariaLabel="解析账户" />}
          </Panel>
          <div className="flex min-w-0 flex-col gap-4">
            <Panel title="快速接入" description="三步开始管理解析记录" icon={ShieldCheck}>
              <div className="grid gap-3">
                {[['01', '添加服务商账户', '选择云厂商并填写 API 凭据'], ['02', '测试账户连接', '确认凭据有效并读取主域名'], ['03', '管理 DNS 记录', '新增、修改或批量导入解析记录']].map(([step, title, description]) => <div key={step} className="flex items-start gap-3"><span className="grid size-7 shrink-0 place-items-center rounded-lg bg-accent-soft font-mono text-[11px] font-semibold text-accent">{step}</span><div className="min-w-0"><p className="text-xs font-semibold text-foreground">{title}</p><p className="mt-0.5 text-xs leading-5 text-muted">{description}</p></div></div>)}
              </div>
            </Panel>
            <Panel title="服务商能力" description="接口支持状态以服务端能力为准" icon={Globe}>
              {model.providers.length ? <div className="flex max-h-56 flex-col gap-1 overflow-y-auto pr-1">{model.providers.map((provider) => <div key={provider.id} className="flex items-center justify-between gap-3 rounded-xl px-2.5 py-2 hover:bg-surface-secondary"><span className="min-w-0 truncate text-xs font-medium text-foreground">{provider.name}</span><StatusPill label={provider.supported ? '可用' : '暂不支持'} tone={provider.supported ? 'ok' : 'neutral'} /></div>)}</div> : <p className="text-xs text-muted">正在读取服务商列表…</p>}
              <div className="mt-3 flex items-start gap-2 rounded-xl border border-border bg-surface-secondary/60 p-2.5 text-xs leading-5 text-muted"><ShieldCheck className="mt-0.5 size-4 shrink-0 text-accent" /><span>账户密钥经 AES-GCM 加密存储，仅在服务端调用对应云厂商 API。</span></div>
            </Panel>
          </div>
        </div>
      </> : null}

      {model.tab === 'records' ? <>
        <div className="grid gap-3 sm:grid-cols-3">
          <StatCard title="当前账户" value={currentAccount?.name || '未选择'} hint={currentAccount ? model.providerName(currentAccount.provider) : '选择账户以读取主域名'} icon={Cloud} />
          <StatCard title="当前主域名" value={model.recZone || '—'} hint={model.zoneLoading ? '正在读取主域名' : `${model.zones.length} 个可用主域名`} icon={Globe} />
          <StatCard title="记录数量" value={model.recLoading ? '…' : model.records.length} hint={`${new Set(model.records.map((row) => row.type)).size} 种记录类型`} icon={Activity} />
        </div>
        <Panel title="选择解析范围" description="先选择账户与主域名，再执行记录操作" icon={Globe} actions={currentAccount ? <StatusPill label={model.providerName(currentAccount.provider)} tone="info" /> : null}>
          <div className="grid items-end gap-3 xl:grid-cols-[minmax(220px,.9fr)_minmax(240px,1fr)_auto]">
            <FormField label="解析账户"><SelectField filterable className="w-full" options={model.options.accounts} value={model.recAccountId} onChange={(value) => { model.setRecAccountId(String(value)); void model.loadZones(String(value)) }} placeholder="选择解析账户" /></FormField>
            <FormField label="主域名"><SelectField filterable className="w-full" options={model.options.zones} value={model.recZone} disabled={!model.recAccountId} onChange={(value) => model.setRecZone(String(value))} placeholder={model.zoneLoading ? '正在读取主域名…' : '选择主域名'} /></FormField>
            <div className="flex flex-wrap items-center gap-2 pb-0.5">
              <Button size="sm" type="primary" disabled={!model.recAccountId || !model.recZone} icon={Plus} onClick={model.openAddRecord}>添加记录</Button>
              <Button size="sm" icon={Upload} disabled={!model.recAccountId || !model.recZone} onClick={model.openImport}>批量导入</Button>
              <Button size="sm" icon={RefreshCw} disabled={!model.recAccountId || !model.recZone} onClick={() => void model.loadRecords()}>刷新</Button>
            </div>
          </div>
        </Panel>
        <Panel title="DNS 记录" description={model.recZone ? `正在管理 ${model.recZone} 的解析记录` : '选择解析范围后显示记录'} icon={Activity} flush actions={model.recZone ? <StatusPill label={`${model.records.length} 条记录`} tone="neutral" /> : null}>
          {!model.accounts.length && !model.accLoading ? <div className="p-3"><EmptyState title="先连接一个解析账户" description="添加服务商凭据后，才能读取主域名和编辑 DNS 记录。" action={<Button size="sm" type="primary" icon={Plus} onClick={model.openAddAccount}>添加账户</Button>} /></div> : <DataTable columns={recordColumns} rows={model.records} rowKey={(row) => row.id} loading={model.recLoading || model.zoneLoading} emptyTitle={model.recZone ? '暂无解析记录' : '选择主域名查看记录'} emptyDescription={model.recZone ? '可以直接添加记录，或从文本批量导入。' : '选择账户后读取主域名，再打开记录列表。'} ariaLabel="解析记录" />}
        </Panel>
        <p className="text-xs text-muted">支持记录类型：{model.curTypes.map((type) => TYPE_META[type]?.label || type).join(' / ') || '—'} · 随服务商能力动态展示；服务商侧需已添加主域名。</p>
      </> : null}

      {model.tab === 'logs' ? <>
        <div className="grid gap-3 sm:grid-cols-3">
          <StatCard title="全部操作" value={model.logLoading ? '…' : model.logs.length} hint="当前可查看的解析变更记录" icon={FileText} />
          <StatCard title="执行成功" value={model.logLoading ? '…' : successLogCount} hint="服务商已接受操作" icon={Activity} tone="success" />
          <StatCard title="执行失败" value={model.logLoading ? '…' : failureLogCount} hint="可在记录说明中查看原因" icon={ShieldCheck} tone={failureLogCount ? 'warning' : 'default'} />
        </div>
        <Panel title="解析操作日志" description="建站自动解析与手动操作留痕，失败记录附带服务商返回原因" icon={FileText} flush actions={<div className="flex items-center gap-2"><StatusPill label={`${model.logs.length} 条记录`} tone="neutral" /><Button size="sm" icon={RefreshCw} onClick={() => void model.loadLogs()}>刷新</Button><Button size="sm" type="danger-ghost" disabled={!model.logs.length} onClick={() => void model.clearLogs()}>清空日志</Button></div>}>
          <DataTable columns={logColumns} rows={model.logs} rowKey={(row, index) => `${row.created_at}-${row.domain}-${index}`} loading={model.logLoading} emptyTitle="暂无解析日志" emptyDescription="建站自动解析与手动解析操作会记录在此。" ariaLabel="解析日志" />
        </Panel>
        <div className="flex items-start gap-2 rounded-xl border border-border bg-surface-secondary/50 px-3 py-2.5 text-xs leading-5 text-muted"><Activity className="mt-0.5 size-4 shrink-0 text-accent" /><span>网站开启自动解析后，绑定域名会自动写入 A 记录并指向服务器公网 IP；每次操作结果都会保留在日志中。</span></div>
      </> : null}

      <Drawer open={model.accDlg} title={model.accForm.id ? '编辑解析账户' : '添加解析账户'} width={560} busy={model.accSaving} onOpenChange={model.setAccDlg} footer={<><Button type="text" disabled={model.accSaving} onClick={() => model.setAccDlg(false)}>取消</Button><Button type="primary" loading={model.accSaving} disabled={!model.curProvider?.supported} onClick={() => void model.saveAccount()}>保存</Button></>}>
        <Panel title="服务商" dense>
          <FormField label="DNS 服务商"><SelectField options={model.options.providers} value={model.accForm.provider} disabled={!!model.accForm.id} onChange={(value) => { model.updateAccount('provider', String(value)); model.updateAccount('fields', {}) }} /></FormField>
          {model.curProvider && !model.curProvider.supported ? <Alert tone="warn">{model.curProvider.doc}</Alert> : model.curProvider ? <p className="text-xs text-muted">官方 SDK：{model.curProvider.sdk}</p> : null}
          <FormField label="备注名"><Input value={model.accForm.name} onChange={(value) => model.updateAccount('name', value)} placeholder="如：阿里云主账号" /></FormField>
        </Panel>
        {model.curProvider?.supported ? <Panel title="API 凭据" dense>
          {model.curProvider.fields.map((field) => <FormField key={field.key} label={`${field.label}${field.required ? '' : '（可选）'}`}>
            {field.secret ? <PasswordInput value={model.accForm.fields[field.key] || ''} onChange={(value) => model.updateAccountField(field.key, value)} placeholder={field.placeholder} /> : <Input value={model.accForm.fields[field.key] || ''} onChange={(value) => model.updateAccountField(field.key, value)} placeholder={field.placeholder} />}
          </FormField>)}
          <Alert tone="neutral">凭据仅用于调用对应云厂商解析 API，AES-GCM 加密存储，不回传前端。</Alert>
        </Panel> : null}
      </Drawer>

      <Dialog open={model.recDlg} title={model.recForm.id ? '编辑记录' : '添加记录'} width={520} okText="保存" confirmLoading={model.recSaving} onOpenChange={model.setRecDlg} onOk={() => void model.saveRecord()}>
        <FormField label="主机记录" help={`完整记录名：${model.recFullName}`}><Input value={model.recForm.sub} onChange={(value) => model.updateRecord('sub', value)} className="font-mono" placeholder={model.recSubPlaceholder} /></FormField>
        <FormField label="类型"><SelectField className="w-44" options={model.options.types} value={model.recForm.type} onChange={(value) => model.updateRecord('type', String(value))} /></FormField>
        {TYPE_META[model.recForm.type]?.priority ? <FormField label="优先级" help="0-65535，数值越小越优先"><NumberField className="w-44" value={model.recForm.priority} min={0} max={65535} onChange={(value) => model.updateRecord('priority', value)} /></FormField> : null}
        {TYPE_META[model.recForm.type]?.weight ? <FormField label="权重" help="0-65535，相同优先级时的流量比重"><NumberField className="w-44" value={model.recForm.weight} min={0} max={65535} onChange={(value) => model.updateRecord('weight', value)} /></FormField> : null}
        {TYPE_META[model.recForm.type]?.port ? <FormField label="端口" help="服务提供者实际使用的 TCP/UDP 端口（1-65535）"><NumberField className="w-44" value={model.recForm.port} min={1} max={65535} onChange={(value) => model.updateRecord('port', value)} /></FormField> : null}
        <FormField label="记录值"><Input value={model.recForm.value} onChange={(value) => model.updateRecord('value', value)} className="font-mono" placeholder={model.recValueHint} /></FormField>
        <FormField label="TTL"><NumberField className="w-44" value={model.recForm.ttl} min={60} max={604800} onChange={(value) => model.updateRecord('ttl', value)} /></FormField>
      </Dialog>

      <Dialog open={model.impDlg} title="批量导入解析记录" width={680} showFooter={false} onOpenChange={model.setImpDlg}>
        <Alert tone="neutral">向 {model.recZone || '所选主域名'} 逐条创建记录，每行一条、逐行反馈结果；已存在同名同值记录会由服务商按重复处理并计入失败。</Alert>
        <FormField label="记录文本"><TextAreaField rows={10} className="font-mono text-sm" value={model.impText} onChange={model.setImpText} placeholder={IMPORT_PLACEHOLDER} /></FormField>
        <div className="flex items-center gap-2">
          <Button type="primary" loading={model.impBusy} disabled={!model.impText.trim()} onClick={() => void model.runImport()}>开始导入</Button>
          {model.impResult ? <span className="text-sm text-muted">共 {model.impResult.total} 条：成功 <b className="text-ok">{model.impResult.success}</b>，失败 <b className="text-danger">{model.impResult.failed}</b></span> : null}
        </div>
        {model.impResult?.items?.length ? <Panel title="导入明细" dense flush>
          <div className="max-h-72 overflow-auto">
            <DataTable columns={importColumns} rows={model.impResult.items} rowKey={(row, index) => `imp-${index}`} ariaLabel="导入明细" />
          </div>
        </Panel> : null}
      </Dialog>

      <Dialog open={model.cdnDlg} title="CDN 接入凭据" width={640} showFooter={false} onOpenChange={model.setCdnDlg}>
        {model.cdnStatus.server_ip ? <p className="text-xs text-muted">服务器公网 IPv4：<span className="font-mono">{model.cdnStatus.server_ip}</span>（恒枢云 / 阿里云 / 腾讯云接入时用作回源地址）</p> : null}
        {CDN_CRED_GROUPS.map((group) => {
          const st = groupStatus(group.id)
          const tone = st.configured ? st.valid ? 'ok' : 'danger' : 'neutral'
          const label = st.configured ? st.valid ? '已配置 · 有效' : '已配置 · 已失效' : '未配置'
          return (
            <Panel key={group.id} title={group.name} description={group.hint} dense actions={<StatusPill label={label} tone={tone} />}>
              {st.configured && !st.valid ? <Alert tone="warn">凭据已失效：{st.error || '校验失败，请重新填写'}</Alert> : null}
              <div className="grid gap-3">
                {group.fields.map((field) => <FormField key={field.key} label={field.label}>
                  {field.secret
                    ? <PasswordInput value={model.cdnForm[group.id]?.[field.key] || ''} onChange={(value) => model.updateCdnField(group.id, field.key, value)} placeholder={st.configured ? '已保存（不回显），重填将覆盖' : ''} autoComplete="new-password" />
                    : <Input value={model.cdnForm[group.id]?.[field.key] || ''} onChange={(value) => model.updateCdnField(group.id, field.key, value)} placeholder={st.configured ? '已保存（不回显），重填将覆盖' : ''} />}
                </FormField>)}
              </div>
              <div className="flex gap-2">
                <Button size="sm" type="primary" loading={model.cdnKeySaving === group.id} onClick={() => void model.saveCdnKey(group.id)}>保存并验证</Button>
                {st.configured ? <Button size="sm" type="danger" loading={model.cdnKeySaving === group.id} onClick={() => void model.clearCdnKey(group.id)}>清除</Button> : null}
              </div>
            </Panel>
          )
        })}
        <Alert tone="neutral">保存时即到对应云厂商校验有效性，凭据 AES-GCM 加密存储、不回传前端；用于网站创建 / 编辑时一键接入 CDN 加速。完整状态另见「系统设置 → 接入与扩展」。</Alert>
      </Dialog>
    </main>
  )
}
