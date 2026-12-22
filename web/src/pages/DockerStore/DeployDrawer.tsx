import { useState } from 'react'
import { ChevronDown, Settings } from 'lucide-react'
import { Button, Drawer, DrawerFooter, FormField, Input, PasswordInput, SelectField } from '../../components/kit'
import {
  cpuSelectOptions, genPass, isSecretKey, memSelectOptions, networkModeOptions, restartOptions,
  type DockerStoreModel
} from './useDockerStoreModel'
import { WorkspacePanel } from './bits'

/** 部署抽屉（安装选项）：基本信息 / 资源限制 / 高级选项折叠 / 模板参数。 */
export default function DeployDrawer({ model }: { model: DockerStoreModel }) {
  const [showAdv, setShowAdv] = useState(false)
  const params: any[] = model.cur?.params || []

  return (
    <Drawer
      open={model.dlg}
      title={`部署 ${model.cur?.name || ''}`}
      width={760}
      onOpenChange={model.setDlg}
      footer={
        <DrawerFooter onClose={() => model.setDlg(false)}>
          <Button type="primary" loading={model.deploying} onClick={() => void model.deploy()}>
            部署（拉取镜像可能较慢）
          </Button>
        </DrawerFooter>
      }
    >
      <div className="flex min-w-0 flex-col gap-4">
        <WorkspacePanel title="基本信息" dense>
          <div className="flex min-w-0 flex-col gap-3">
            <FormField label="实例名称">
              <Input value={model.instName} onChange={model.setInstName} placeholder="如 my-redis" />
            </FormField>
            <FormField
              label="镜像源"
              help="部署时将 YAML 中的镜像改写为所选代理仓库拉取；也可在「镜像源设置」里设置全局 daemon.json 加速"
            >
              <SelectField
                value={model.instMirror}
                options={model.mirrorOptions}
                ariaLabel="镜像源"
                onChange={(value) => model.setInstMirror(String(value))}
              />
            </FormField>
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
                  {isSecretKey(p.key) ? (
                    <PasswordInput
                      value={model.instParams[p.key] ?? ''}
                      onChange={(value) => model.setParam(p.key, value)}
                      placeholder={p.def}
                    />
                  ) : (
                    <Input
                      value={model.instParams[p.key] ?? ''}
                      onChange={(value) => model.setParam(p.key, value)}
                      placeholder={p.def}
                    />
                  )}
                  {isSecretKey(p.key) ? (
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
      </div>
    </Drawer>
  )
}
