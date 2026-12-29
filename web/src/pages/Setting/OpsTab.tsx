import type { ReactNode } from 'react'
import { Database, FileJson, Network, RefreshCw, Rocket, Save, Server, Upload } from 'lucide-react'
import {
  Alert, Button, CodeBlock, Descriptions, Dialog, FormField, Input, PageHeader, Panel, Progress,
  Segmented, SelectField, StatusPill
} from '../../components/kit'
import { FilePick } from './FilePick'
import { restoreItemOptions, type SettingModel } from './useSettingModel'

/* 升级阶段文案（与后端 upgradeProgressState 的 stage 对应） */
const UP_STAGE_LABEL: Record<string, string> = {
  upload: '上传升级包',
  download: '下载升级包',
  verify: '校验 SHA256 与架构',
  backup: '备份当前二进制',
  replace: '替换面板文件',
  restart: '重启面板',
  done: '升级完成',
  error: '升级失败'
}

const fmtMB = (n: number) => `${(n / 1048576).toFixed(1)} MB`

function UpgradeProgressBox({ progress }: { progress: any }) {
  const totalKnown = Number(progress.total) > 0
  const sizeText = totalKnown
    ? `${fmtMB(Number(progress.downloaded))} / ${fmtMB(Number(progress.total))}`
    : `${fmtMB(Number(progress.downloaded))}（大小未知）`
  const failed = progress.stage === 'error'
  return (
    <div className="flex flex-col gap-2 rounded-md border border-separator p-3">
      <div className="flex items-baseline justify-between gap-2 text-[13px]">
        <span className="font-medium">{UP_STAGE_LABEL[progress.stage] || '升级中'}</span>
        <span className="min-w-0 text-right font-mono text-xs text-muted">
          {failed ? '已中止' : progress.percent >= 0 ? `${progress.percent}% · ${sizeText}` : sizeText}
        </span>
      </div>
      <Progress
        value={progress.percent}
        color={failed ? 'danger' : progress.stage === 'restart' || progress.stage === 'done' ? 'success' : 'accent'}
      />
      {progress.message && !failed ? <p className="text-xs text-muted">{progress.message}</p> : null}
      {failed ? <Alert tone="danger">升级失败：{progress.err || '未知原因'}</Alert> : null}
    </div>
  )
}

function KvRow({ label, mono, children }: { label: string; mono?: boolean; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 border-b border-separator py-1.5 text-[13px] last:border-b-0">
      <span className="shrink-0 text-xs text-muted">{label}</span>
      <span className={`min-w-0 text-right font-medium [overflow-wrap:anywhere] ${mono ? 'font-mono text-xs' : ''}`}>{children}</span>
    </div>
  )
}

export default function OpsTab({ model }: { model: SettingModel }) {
  const sysSourcePanel = (
    <Panel title="系统软件源" description="一键把操作系统 apt/dnf 软件源换成国内镜像站并持久生效（自动备份原文件，可恢复）" icon={Database}
      actions={<Button size="sm" icon={RefreshCw} onClick={() => void model.loadSysSrc()}>刷新</Button>}
      footer={(
        <>
          <Button type="primary" size="sm" loading={model.sysSrcBusy} onClick={() => void model.applySysSrc()}>一键更换</Button>
          <Button size="sm" disabled={!model.sysSrc.backup} loading={model.sysSrcBusy} onClick={() => void model.restoreSysSrc()}>恢复原始源</Button>
        </>
      )}
    >
      <Descriptions
        items={[
          { label: '系统', value: <span className="font-mono">{model.sysSrc.os_id} {model.sysSrc.os_ver}</span> },
          { label: '包管理', value: <span className="font-mono">{model.sysSrc.pkg}</span> },
          { label: '当前源', value: <span className="font-mono">{model.sysSrc.current || '—'}</span> },
          { label: '原始备份', value: <StatusPill label={model.sysSrc.backup ? '已保存（可恢复）' : '未更换过'} tone={model.sysSrc.backup ? 'ok' : 'neutral'} /> }
        ]}
      />

      <FormField label="目标镜像站" help="改写系统源文件（sources.list / DEB822），保留 suite 与组件结构；换源后自动 apt-get update 验证。第三方源（Docker/MySQL/PHP 等 .d 仓库）不受影响。">
        <SelectField value={model.sysTarget} options={model.sysTargetOptions} ariaLabel="目标镜像站" onChange={(value) => model.setSysTarget(String(value))} />
      </FormField>

      {model.sysSrcOut ? <CodeBlock code={model.sysSrcOut} language="update 输出尾部" /> : null}
    </Panel>
  )

  const dnsPanel = model.isAdmin ? (
    <Panel title="系统 DNS" description="修改服务器系统 DNS 解析地址并持久生效（首次修改自动备份，可恢复原始 DNS）" icon={Network}
      actions={<Button size="sm" icon={RefreshCw} loading={model.dnsBusy} onClick={() => void model.loadDns()}>刷新</Button>}
      footer={(
        <>
          <Button type="primary" size="sm" loading={model.dnsBusy} onClick={() => void model.applyDns()}>应用 DNS</Button>
          <Button size="sm" disabled={!model.dnsInfo.backup} loading={model.dnsBusy} onClick={() => void model.restoreDns()}>恢复原始 DNS</Button>
        </>
      )}
    >
      <Descriptions
        items={[
          { label: '管理模式', value: <span className="font-mono text-xs">{model.dnsInfo.mode_label || '—'}</span> },
          { label: '原始备份', value: <StatusPill label={model.dnsInfo.backup ? '已保存（可恢复）' : '未修改过'} tone={model.dnsInfo.backup ? 'ok' : 'neutral'} /> },
          { label: '面板配置 DNS', value: <span className="font-mono text-xs">{(model.dnsInfo.servers || []).join(', ') || '—'}</span> },
          { label: 'resolv.conf 地址', value: <span className="font-mono text-xs">{(model.dnsInfo.resolv_servers || []).join(', ') || '—'}</span> }
        ]}
      />

      <FormField label="DNS 服务器（1~4 个，IPv4 / IPv6）" required help={model.dnsInfo.mode_desc || '用逗号或空格分隔多个地址；保存前会自动备份原始配置。'}>
        <Input value={model.dnsInput} onChange={model.setDnsInput} placeholder="例如 223.5.5.5, 119.29.29.29" className="font-mono text-xs" aria-label="DNS 服务器地址" />
      </FormField>

      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs text-muted">常用 DNS：</span>
        {model.dnsPresets.map((preset) => (
          <Button key={preset.label} size="sm" type="default" disabled={model.dnsBusy} onClick={() => model.setDnsInput(preset.value)}>{preset.label}</Button>
        ))}
      </div>
    </Panel>
  ) : null

  const onlineUpgradeBody = (
    <>
      <Descriptions
        items={[
          { label: '当前版本', value: <StatusPill label={'v' + (model.upInfo.current || '—')} tone={model.upInfo.has_update ? 'warn' : 'ok'} /> },
          { label: '升级渠道', value: <StatusPill label="CNB Release" tone="neutral" /> },
          { label: '架构', value: <span className="font-mono">{model.upInfo.arch || '-'}</span> },
          { label: '清单版本', value: <span className="font-mono">{model.upInfo.remote || '—'}</span> }
        ]}
      />

      <div className="flex flex-wrap items-center gap-2">
        {model.upInfo.has_update ? <StatusPill label="发现新版本，可升级" tone="warn" /> : null}
        {!model.upInfo.has_update && model.upInfo.reachable ? <StatusPill label="已是最新版本" tone="ok" /> : null}
        {model.upInfo.reachable === false ? <StatusPill label="清单不可达" tone="warn" /> : null}
      </div>

      {model.upInfo.notes ? <p className="text-xs text-muted">{model.upInfo.notes}</p> : null}
      {model.upInfo.err ? <p className="text-xs text-muted">清单不可达：{model.upInfo.err}（可在配置 upgrade_manifest_url 更换升级源）</p> : null}
      <Alert tone="warn">升级前自动备份当前二进制为 *.bak；SHA256 不符的包将被拒绝安装。</Alert>
    </>
  )

  const uploadUpgradeBody = (
    <>
      <Alert tone="info">从 CNB Release 页面下载面板二进制（如 clupanel-linux-amd64）与 upgrade-manifest.json。系统会先校验 SHA256 与 ELF 架构是否与当前服务器（linux/{model.upInfo.arch || '…'}）一致，通过后才备份替换并重启。</Alert>

      <Descriptions
        items={[
          { label: '当前版本', value: <StatusPill label={'v' + (model.upInfo.current || '—')} tone="neutral" /> },
          { label: '目标架构', value: <span className="font-mono">linux / {model.upInfo.arch || model.panelInfo.arch || '—'}</span> }
        ]}
      />

      <FormField label="1. 面板构建二进制" required help="选择 CNB Release 中的 clupanel-linux-amd64 / arm64（无扩展名；gzip 压缩包也可自动解压校验）。">
        <div className="flex flex-wrap items-center gap-3">
          <FilePick size="sm" icon={Upload} disabled={model.upManualBusy || model.upgrading} ariaLabel="选择面板构建二进制" onSelect={model.onUpManualFileSelect}>
            {model.upManualFile ? '重新选择二进制…' : '选择二进制文件…'}
          </FilePick>
          <span className="min-w-0 font-mono text-xs text-muted [overflow-wrap:anywhere]">
            {model.upManualFile ? `${model.upManualFile.name}（${(model.upManualFile.size / 1048576).toFixed(2)} MB）` : '尚未选择文件'}
          </span>
        </div>
      </FormField>

      <FormField label="2. 升级清单 upgrade-manifest.json（可选，推荐）" help="选择 Release 同页面的 upgrade-manifest.json 可自动带出对应架构的官方 SHA256 与版本号，无需手动复制 64 位哈希。">
        <div className="flex flex-wrap items-center gap-3">
          <FilePick accept=".json,application/json" size="sm" icon={FileJson} disabled={model.upManualBusy || model.upgrading} ariaLabel="选择升级清单" onSelect={(f) => void model.onUpManifestSelect(f)}>
            {model.upManifestFile ? '重新选择清单…' : '选择 upgrade-manifest.json…'}
          </FilePick>
          <span className="min-w-0 font-mono text-xs text-muted [overflow-wrap:anywhere]">
            {model.upManifestFile ? model.upManifestFile.name : '未选择（手动填写下方 SHA256 亦可）'}
          </span>
        </div>
      </FormField>

      <div className="grid items-start gap-3 md:grid-cols-3">
        <div className="md:col-span-2">
          <FormField label="期望 SHA256" required help="64 位十六进制；须为解压后的原始二进制哈希，不符或架构错误一律拒绝安装。">
            <Input value={model.upManualSha} onChange={model.setUpManualSha} placeholder="64 位 SHA256 哈希值" className="font-mono text-xs" aria-label="期望 SHA256" />
          </FormField>
        </div>
        <FormField label="版本标识（可选）" help="用于升级完成提示。">
          <Input value={model.upManualVersion} onChange={model.setUpManualVersion} placeholder="如 0.42.276" className="font-mono text-xs" aria-label="版本标识" />
        </FormField>
      </div>

      <Alert tone="warn">上传并替换期间请保持页面打开；面板重启后页面会自动恢复并刷新到新版本。</Alert>
    </>
  )

  const upgradePanel = (
    <Panel
      title="面板在线升级"
      description="支持从 CNB Release 在线升级，或手动上传 CNB 构建好的二进制校验哈希后升级"
      icon={Rocket}
      actions={model.isAdmin && model.upMode === 'upload' ? (
        <Button size="sm" type="primary" icon={Upload} loading={model.upManualBusy}
          disabled={!model.upManualFile || model.upgrading || model.upApplying} onClick={() => void model.applyManualUpgrade()}>
          上传并升级
        </Button>
      ) : (
        <>
          <Button size="sm" loading={model.upChecking} disabled={model.upgrading} onClick={() => void model.checkUpgrade()}>检查更新</Button>
          {model.upInfo.has_update ? <Button size="sm" type="primary" loading={model.upApplying} disabled={model.upgrading || model.upManualBusy} onClick={() => void model.applyUpgrade()}>升级到 {model.upInfo.remote}</Button> : null}
        </>
      )}
    >
      {model.isAdmin ? (
        <Segmented
          value={model.upMode}
          onChange={(value) => model.setUpMode(value)}
          options={[{ label: '在线升级（CNB 清单）', value: 'online' }, { label: '上传构建包升级', value: 'upload' }]}
        />
      ) : null}

      {model.isAdmin && model.upMode === 'upload' ? uploadUpgradeBody : onlineUpgradeBody}

      {model.upProgress ? <UpgradeProgressBox progress={model.upProgress} /> : null}
      {!model.upProgress && model.upgrading ? <Alert tone="warn">正在校验并替换二进制，面板将自动重启（约 10~30 秒不可访问），页面会在恢复后自动刷新…</Alert> : null}
    </Panel>
  )

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <PageHeader
        title="系统运维"
        description="面板运行参数、系统 DNS 与软件源、版本升级与面板数据保全。"
        actions={<StatusPill label={model.upInfo.has_update ? '有新版本' : '维护工具'} tone={model.upInfo.has_update ? 'warn' : 'neutral'} />}
      />

      <Panel dense title="面板运行参数" description="面板当前监听、入口与运行环境（只读）" icon={Server}
        actions={<Button size="sm" icon={RefreshCw} onClick={() => void model.loadInfo()}>刷新</Button>}
      >
        <div className="flex min-w-0 flex-col">
          <KvRow label="面板名称">{model.panelInfo.panel_name || model.panelName}</KvRow>
          <KvRow label="面板版本" mono>{model.panelInfo.version || '—'}</KvRow>
          <KvRow label="监听地址" mono>{model.panelInfo.listen || '—'}</KvRow>
          <KvRow label="安全入口">
            <StatusPill label={model.panelInfo.entrance_on ? '已启用' : '未启用'} tone={model.panelInfo.entrance_on ? 'ok' : 'warn'} />
          </KvRow>
          <KvRow label="传输">
            <StatusPill label={model.panelInfo.tls ? 'HTTPS' : 'HTTP'} tone={model.panelInfo.tls ? 'ok' : 'warn'} />
          </KvRow>
          <KvRow label="数据目录" mono>{model.panelInfo.data_dir || '—'}</KvRow>
          <KvRow label="Go 版本" mono>{model.panelInfo.go_version || '—'}</KvRow>
          <KvRow label="平台 / 架构" mono>{model.panelInfo.os || '—'} / {model.panelInfo.arch || '—'}</KvRow>
        </div>
      </Panel>

      {model.isAdmin ? (
        <>
          <div className="grid items-start gap-4 lg:grid-cols-2">
            {sysSourcePanel}
            {dnsPanel}
          </div>
          {upgradePanel}
        </>
      ) : (
        <div className="grid items-start gap-4 lg:grid-cols-2">
          {sysSourcePanel}
          {upgradePanel}
        </div>
      )}

      <Panel title="面板数据备份 / 恢复" description="导出：打包数据库快照、config.yaml 与托管证书；导入：上传备份包一键恢复（自动留存回滚点）" icon={Save}
        actions={(
          <>
            <Button size="sm" type="primary" onClick={() => void model.downloadBackup()}>导出备份包</Button>
            <Button size="sm" onClick={model.openRestoreDlg}>导入恢复</Button>
            {model.hasRollback ? <Button size="sm" type="danger" loading={model.rollbackBusy} onClick={() => void model.doRollback()}>回滚上次恢复前数据</Button> : null}
          </>
        )}
      >
        <p className="text-xs leading-6 text-muted">
          导出包含 panel.db（一致性快照）、config.yaml（含安全入口/TLS）与 certs-managed 目录。导入恢复支持按项勾选（数据库 / 配置 / 证书），恢复前自动把当前数据留存为回滚点，面板自动重启；恢复配置项会改变端口/入口/TLS，请留意提示。
        </p>
        {model.restoreTask ? (
          <Alert tone={model.restoreTask.phase === 'failure' ? 'danger' : model.restoreTask.phase === 'manual' ? 'warn' : 'info'}>
            恢复任务 {model.restoreTask.task} 当前状态：{model.restoreTask.phase}
            {model.restoreTask.phase === 'manual' ? ' —— 存在未确认的中间状态，请人工核对面板数据完整性后再操作' : ''}
            {model.restoreTask.phase === 'failure' ? ' —— 请查看任务日志并联系管理员处理' : ''}
            {['accepted', 'preparing', 'running'].includes(model.restoreTask.phase) ? ' —— 任务在后台执行中，面板可能重启，完成后自动更新' : ''}
          </Alert>
        ) : null}
      </Panel>

      {/* 面板备份导入恢复 */}
      <Dialog
        open={model.restoreDlg}
        title="导入备份包恢复面板"
        okText="开始恢复"
        cancelText="取消"
        confirmLoading={model.restoring}
        onOpenChange={model.setRestoreDlg}
        onOk={() => void model.doRestore()}
      >
        <div className="flex min-w-0 flex-col gap-3">
          <FormField label="备份包（zip）" required help="选择此前通过「导出备份包」下载的 zip 文件。">
            <div>
              <FilePick accept=".zip" size="sm" icon={Upload} ariaLabel="选择备份包" onSelect={model.onRestoreSelect}>
                选择备份包…
              </FilePick>
            </div>
            <div className="font-mono text-xs text-muted">
              {model.restoreFile ? `${model.restoreFile.name}（${(model.restoreFile.size / 1048576).toFixed(2)} MB）` : '尚未选择文件'}
            </div>
          </FormField>
          <FormField label="恢复项" required>
            <div className="flex flex-wrap gap-x-4 gap-y-2">
              {restoreItemOptions.map((option) => (
                <label key={option.value} className="flex min-w-0 items-center gap-2 text-[13px]">
                  <input
                    type="checkbox"
                    checked={model.restoreItems.includes(option.value)}
                    onChange={(event) => model.toggleRestoreItem(option.value, event.target.checked)}
                    aria-label={option.label}
                  />
                  <span>{option.label}</span>
                </label>
              ))}
            </div>
          </FormField>
          <Alert tone="warn">恢复会用上传的备份覆盖面板数据并自动重启（约数秒不可访问）；恢复前当前数据自动留存为回滚点，可随时回滚。恢复「配置」后端口/入口可能变化，请按提示的新地址访问。</Alert>
        </div>
      </Dialog>
    </div>
  )
}
