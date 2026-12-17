import { Crosshair, FileText, RefreshCw, Upload } from 'lucide-react'
import { Alert, Button, DataTable, Dialog, Drawer, FormField, Input, NumberField, PageHeader, Panel, PasswordInput, Segmented, SelectField, StatusPill, TextAreaField, type DataTableColumn } from '../../components/kit'
import { fmtTime, CDN_CRED_GROUPS, IMPORT_PLACEHOLDER, TYPE_META, useDnsModel, type CdnCredStatus, type DNSAccount, type DNSLog, type DNSRecord, type ImportItem } from './useDnsModel'

const tabs = [{ label: '解析账户', value: 'accounts' as const }, { label: '解析记录', value: 'records' as const }, { label: '解析日志', value: 'logs' as const }]
const actionNames: Record<string, string> = { create: '新建', update: '更新', skip: '已一致', delete: '删除' }

export default function DnsPage() {
  const model = useDnsModel()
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
    <main className="flex min-w-0 flex-col gap-4">
      <PageHeader title="域名解析" description="多云服务商解析账户与解析记录管理" actions={<Segmented options={tabs} value={model.tab} onChange={(value) => model.setTab(value as typeof model.tab)} />} />

      {model.tab === 'accounts' ? <>
        <Panel title="云服务商解析账户" description="托管 DNS API 凭据（AES-GCM 加密落库），供手动解析与建站自动解析使用" icon={Crosshair} flush actions={<div className="flex flex-wrap gap-2"><Button size="sm" onClick={model.openCdnCfg}>CDN 配置</Button><Button size="sm" type="primary" onClick={model.openAddAccount}>添加账户</Button><Button size="sm" icon={RefreshCw} onClick={() => void model.loadAccounts()}>刷新</Button></div>}>
          <DataTable columns={accountColumns} rows={model.accounts} rowKey={(row) => String(row.id)} loading={model.accLoading} emptyTitle="还没有解析账户" emptyDescription="添加一个云服务商账户后即可管理解析记录、建站自动解析。" ariaLabel="解析账户" />
        </Panel>
        <p className="text-xs text-muted">阿里云 / 腾讯云 DNSPod / 华为云 / 百度云 / 火山引擎 / 京东云 / Azure / AWS Route 53 / Cloudflare，均走官方 SDK。</p>
      </> : null}

      {model.tab === 'records' ? <>
        <Panel title="解析记录管理" description="按账户与主域名查看 / 新增 / 修改 / 删除解析记录" icon={Crosshair} flush actions={<div className="flex flex-wrap items-center gap-2">
          <SelectField filterable className="w-[220px]" options={model.options.accounts} value={model.recAccountId} onChange={(value) => { model.setRecAccountId(String(value)); void model.loadZones(String(value)) }} placeholder="选择解析账户" />
          <SelectField filterable className="w-[220px]" options={model.options.zones} value={model.recZone} disabled={!model.recAccountId} onChange={(value) => model.setRecZone(String(value))} placeholder="选择主域名" />
          <Button size="sm" type="primary" disabled={!model.recAccountId || !model.recZone} onClick={model.openAddRecord}>添加记录</Button>
          <Button size="sm" icon={Upload} disabled={!model.recAccountId || !model.recZone} onClick={model.openImport}>批量导入</Button>
          <Button size="sm" icon={RefreshCw} disabled={!model.recAccountId || !model.recZone} onClick={() => void model.loadRecords()}>刷新</Button>
        </div>}>
          <DataTable columns={recordColumns} rows={model.records} rowKey={(row) => row.id} loading={model.recLoading || model.zoneLoading} emptyTitle="暂无解析记录" emptyDescription="选择账户与主域名后查看记录，或直接添加。" ariaLabel="解析记录" />
        </Panel>
        <p className="text-xs text-muted">支持 {model.curTypes.map((type) => TYPE_META[type]?.label || type).join(' / ')}（随服务商能力动态展示）；服务商侧需已添加主域名。</p>
      </> : null}

      {model.tab === 'logs' ? <>
        <Panel title="解析操作日志" description="建站自动解析与手动操作留痕，失败自动记录原因" icon={FileText} flush actions={<div className="flex gap-2"><Button size="sm" icon={RefreshCw} onClick={() => void model.loadLogs()}>刷新</Button><Button size="sm" type="danger-ghost" disabled={!model.logs.length} onClick={() => void model.clearLogs()}>清空日志</Button></div>}>
          <DataTable columns={logColumns} rows={model.logs} rowKey={(row, index) => `${row.created_at}-${row.domain}-${index}`} loading={model.logLoading} emptyTitle="暂无解析日志" emptyDescription="建站自动解析与手动解析操作会记录在此。" ariaLabel="解析日志" />
        </Panel>
        <p className="text-xs text-muted">建站时开启「自动解析」后，绑定域名会自动写入 A 记录指向服务器公网 IP。</p>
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
