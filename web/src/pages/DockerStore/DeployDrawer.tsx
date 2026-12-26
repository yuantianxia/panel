import { useState } from 'react'
import { ChevronDown, Settings } from 'lucide-react'
import { Button, Drawer, DrawerFooter, FormField, Input, PasswordInput, Progress, SelectField } from '../../components/kit'
import {
  cpuSelectOptions, genPass, isAutoPassKey, isSecretKey, memSelectOptions, networkModeOptions, restartOptions,
  type DockerStoreModel
} from './useDockerStoreModel'
import { WorkspacePanel } from './bits'

/** 部署抽屉（安装选项）：基本信息 / 资源限制 / 高级选项折叠 / 模板参数。 */
export default function DeployDrawer({ model }: { model: DockerStoreModel }) {
  const [showAdv, setShowAdv] = useState(false)
  const params: any[] = model.cur?.params || []
  const progress = model.installProgress

  return (
    <Drawer
      open={model.dlg}
      busy={model.deploying}
      title={`部署 ${model.cur?.name || ''}`}
      width={760}
      onOpenChange={model.changeInstallOpen}
      footer={
        <DrawerFooter onClose={() => model.changeInstallOpen(false)}>
          <Button type="primary" loading={model.deploying} onClick={() => void model.deploy()}>
            {progress?.status === 'failed' ? '重试部署' : model.deploying ? '正在部署' : '部署'}
          </Button>
        </DrawerFooter>
      }
    >
      <div className="flex min-w-0 flex-col gap-4">
        {progress ? (
          <WorkspacePanel title="部署进度" dense>
            <div className="flex min-w-0 flex-col gap-2" role="status" aria-live="polite">
              <div className="flex items-start justify-between gap-3 text-sm">
                <span className={`min-w-0 whitespace-pre-wrap break-words ${progress.status === 'failed' ? 'text-danger' : 'text-foreground'}`}>
                  {progress.stage}
                </span>
                <span className="shrink-0 font-mono text-muted">{progress.progress}%</span>
              </div>
              <Progress value={progress.progress} color={progress.status === 'failed' ? 'danger' : progress.status === 'succeeded' ? 'success' : 'accent'} />
              {progress.status === 'running' ? (
                <p className="text-xs text-muted">拉取镜像期间可能停留较久；加速源拉取失败会自动回退官方直连。失败时自动清理或恢复原数据。</p>
              ) : null}
            </div>
          </WorkspacePanel>
        ) : null}

        <fieldset disabled={model.deploying} className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0 disabled:opacity-60">
          <WorkspacePanel title="基本信息" dense>
            <div className="flex min-w-0 flex-col gap-3">
              <FormField label="实例名称" help="3-40 位小写字母、数字或短横线，同时作为容器编排项目名">
                <Input value={model.instName} onChange={model.setInstName} placeholder="如 my-redis" />
              </FormField>
              <FormField
                label="镜像源"
                help="部署时改写镜像走所选代理拉取；若加速源拉取失败会自动回退官方直连重试"
              >
                <SelectField
                  value={model.instMirror}
                  options={model.mirrorOptions}
                  ariaLabel="镜像源"
                  onChange={(value) => model.setInstMirror(String(value))}
                />
              </FormField>
              <label className="flex items-start gap-2 text-sm">
                <input
                  type="checkbox"
                  className="mt-1"
                  checked={model.instOpenFw}
                  aria-label="在防火墙放行该应用的端口"
                  onChange={(event) => model.setInstOpenFw(event.target.checked)}
                />
                部署成功后自动在防火墙放行映射端口（默认不放行；云服务器还需在安全组放行）
              </label>
            </div>
          </WorkspacePanel>

          <WorkspacePanel title="资源限制（可选）" description="对应用内每个容器生效（compose mem_limit/cpus）；留空不限制" dense>
            <div className="grid gap-3 sm:grid-cols-2">
              <FormField label="CPU 限额">
                <SelectField
                  value={model.instCpu}
                  options={cpuSelectOptions}
                  placeholder="不限"
                  ariaLabel="CPU 限额"
                  onChange={(value) => model.setInstCpu(String(value))}
                />
              </FormField>
              <FormField label="内存限额">
                <SelectField
                  value={model.instMem}
                  options={memSelectOptions}
                  placeholder="不限"
                  ariaLabel="内存限额"
                  onChange={(value) => model.setInstMem(String(value))}
                />
              </FormField>
            </div>
          </WorkspacePanel>

          <section className="overflow-hidden rounded-2xl border border-separator bg-surface">
            <button
              type="button"
              aria-expanded={showAdv}
              onClick={() => setShowAdv((current) => !current)}
              className="flex w-full items-center gap-3 px-4 py-3 text-left transition-colors hover:bg-surface-secondary/40"
            >
              <span className="grid size-9 shrink-0 place-items-center rounded-xl bg-surface-tertiary text-muted"><Settings className="size-4" /></span>
              <span className="min-w-0 flex-1"><span className="block text-sm font-semibold text-foreground">高级选项</span><span className="mt-0.5 block text-xs text-muted">容器重启策略与网络模式</span></span>
              <ChevronDown className={`size-4 text-muted transition-transform ${showAdv ? 'rotate-180' : ''}`} />
            </button>
            {showAdv ? (
              <div className="flex min-w-0 flex-col gap-4 border-t border-separator bg-surface-secondary/20 p-4">
                <div className="grid gap-4 sm:grid-cols-2">
                  <FormField label="重启策略">
                    <SelectField
                      value={model.instRestart}
                      options={restartOptions}
                      placeholder="模板默认"
                      ariaLabel="重启策略"
                      onChange={(value) => model.setInstRestart(String(value))}
                    />
                  </FormField>
                  <FormField label="网络模式">
                    <SelectField
                      value={model.instNetwork}
                      options={networkModeOptions}
                      placeholder="bridge（默认）"
                      ariaLabel="网络模式"
                      onChange={(value) => model.setInstNetwork(String(value))}
                    />
                  </FormField>
                </div>
                <p className="text-xs text-muted">
                  host 模式下端口映射会被忽略（容器直接监听宿主端口）；其余按模板默认。
                </p>
              </div>
            ) : null}
          </section>

          {params.length ? (
            <WorkspacePanel title="参数" dense>
              <div className="flex min-w-0 flex-col gap-3">
                {params.map((p) => (
                  <FormField key={p.key} label={p.label} required={!!p.required}>
                    {(p.options || []).length ? (
                      <SelectField
                        value={model.instParams[p.key] ?? ''}
                        options={p.options.map((o: any) => ({ label: o.label || String(o.value), value: String(o.value) }))}
                        onChange={(value) => model.setParam(p.key, String(value))}
                        ariaLabel={p.label || p.key}
                      />
                    ) : isSecretKey(p.key) ? (
                      <PasswordInput
                        value={model.instParams[p.key] ?? ''}
                        onChange={(value) => model.setParam(p.key, value)}
                        placeholder={p.def || (p.required ? '必填，请填写' : '')}
                      />
                    ) : (
                      <Input
                        value={model.instParams[p.key] ?? ''}
                        onChange={(value) => model.setParam(p.key, value)}
                        placeholder={p.def || (p.required ? '必填，请填写' : '')}
                      />
                    )}
                    {isAutoPassKey(p.key) ? (
                      <div className="flex items-center gap-2">
                        <Button type="text" size="sm" onClick={() => model.setParam(p.key, genPass())}>随机生成</Button>
                        {p.required ? <span className="text-xs text-muted">（必填，已自动生成，可修改）</span> : null}
                      </div>
                    ) : null}
                  </FormField>
                ))}
              </div>
            </WorkspacePanel>
          ) : null}
        </fieldset>
      </div>
    </Drawer>
  )
}
