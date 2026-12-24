import { Switch as HeroSwitch } from '@heroui/react/switch'
import { Settings } from 'lucide-react'
import {
  Button, FormField, Input, NumberField, Panel, PasswordInput, RadioGroup, SelectField, StatusPill
} from '../../../components/kit'
import { fmtTime } from '../../../utils'
import { freqOptions, weekdayOptions, type SecurityModel } from '../useSecurityModel'

export function SettingsPanel({ model }: { model: SecurityModel }) {
  if (model.auth.role !== 'admin') return null

  const presetOptions = Array.from(
    new Map([
      ['custom', { label: '自定义', value: 'custom' }],
      ...model.presets
        .filter((preset: any) => preset?.key)
        .map((preset: any) => [String(preset.key), { label: preset.name, value: String(preset.key) }] as const)
    ]).values()
  )

  return (
    <Panel
      title="扫描设置"
      description="配置 AI 大模型（OpenAI 兼容协议）与定时自动盘点节奏"
      icon={Settings}
      footer={
        <div className="flex items-center justify-end">
          <Button type="primary" loading={model.savingCfg} onClick={() => void model.saveCfg()}>保存设置</Button>
        </div>
      }
    >
      <div className="grid gap-4 lg:grid-cols-2">
        <Panel title="AI 大模型" dense>
          <div className="flex flex-col gap-4">
            <FormField label="启用 AI 分析">
              <div className="flex items-center gap-3">
                <HeroSwitch
                  isSelected={model.aiForm.enabled}
                  onChange={(value) => model.updateAiForm('enabled', value)}
                  aria-label="启用 AI 分析"
                >
                  <HeroSwitch.Content>
                    <HeroSwitch.Control>
                      <HeroSwitch.Thumb />
                    </HeroSwitch.Control>
                  </HeroSwitch.Content>
                </HeroSwitch>
                <span className="text-xs text-muted">关闭时仅做 OSV 确定性 CVE 匹配</span>
              </div>
            </FormField>

            <FormField label="厂商预置">
              <SelectField
                className="w-64"
                ariaLabel="厂商预置"
                options={presetOptions}
                value={model.aiForm.preset}
                onChange={(value) => model.applyPreset(Array.isArray(value) ? 'custom' : value)}
              />
            </FormField>

            <FormField label="接口地址（Base URL）">
              <Input
                value={model.aiForm.base_url}
                onChange={(value) => model.updateAiForm('base_url', value)}
                placeholder="https://api.deepseek.com"
              />
            </FormField>

            <FormField label="API Key">
              <PasswordInput
                value={model.aiForm.api_key}
                onChange={(value) => model.updateAiForm('api_key', value)}
                placeholder={model.aiMasked ? `已保存：${model.aiMasked}（留空不变更）` : 'sk-...'}
                autoComplete="new-password"
              />
            </FormField>

            <FormField label="模型名称">
              <Input
                value={model.aiForm.model}
                onChange={(value) => model.updateAiForm('model', value)}
                placeholder="deepseek-chat"
              />
            </FormField>

            <FormField label="请求超时（秒）" help="思维链模型对长输入响应较慢，建议 300-600 秒">
              <NumberField
                value={model.aiForm.timeout_sec}
                onChange={(value) => model.updateAiForm('timeout_sec', value)}
                min={10}
                max={900}
              />
            </FormField>

            <div className="flex flex-wrap items-center gap-2">
              <Button size="sm" loading={model.testingAI} onClick={() => void model.testAI()}>测试 AI 连接</Button>
              <Button size="sm" loading={model.testingOSV} onClick={() => void model.testOSV()}>测试 CVE 数据源</Button>
            </div>

            {model.aiTestResult ? (
              <div className="flex items-center gap-2 text-xs">
                <StatusPill label={model.aiTestResult.ok ? 'AI 正常' : 'AI 失败'} tone={model.aiTestResult.ok ? 'ok' : 'danger'} />
                <span className="text-muted">{model.aiTestResult.message}</span>
              </div>
            ) : null}
            {model.osvTestResult ? (
              <div className="flex items-center gap-2 text-xs">
                <StatusPill label={model.osvTestResult.ok ? 'OSV 正常' : 'OSV 失败'} tone={model.osvTestResult.ok ? 'ok' : 'danger'} />
                <span className="text-muted">{model.osvTestResult.message}</span>
              </div>
            ) : null}
          </div>
        </Panel>

        <Panel title="定时自动扫描" dense>
          <div className="flex flex-col gap-4">
            <FormField label="启用定时扫描">
              <div className="flex items-center gap-3">
                <HeroSwitch
                  isSelected={model.autoForm.enabled}
                  onChange={(value) => model.updateAutoForm('enabled', value)}
                  aria-label="定时自动扫描"
                >
                  <HeroSwitch.Content>
                    <HeroSwitch.Control>
                      <HeroSwitch.Thumb />
                    </HeroSwitch.Control>
                  </HeroSwitch.Content>
                </HeroSwitch>
                {model.autoForm.last_auto ? (
                  <span className="text-xs text-muted">上次自动扫描 {fmtTime(model.autoForm.last_auto)}</span>
                ) : null}
              </div>
            </FormField>

            <FormField label="执行频率">
              <div className="flex flex-wrap items-center gap-2">
                <RadioGroup
                  options={freqOptions}
                  value={model.autoForm.freq}
                  onChange={(value) => model.updateAutoForm('freq', value)}
                  label="扫描频率"
                />
                {model.autoForm.freq === 'weekly' ? (
                  <SelectField
                    className="w-32"
                    ariaLabel="选择星期"
                    options={weekdayOptions}
                    value={String(model.autoForm.weekday)}
                    onChange={(value) => model.updateAutoForm('weekday', Number(Array.isArray(value) ? 0 : value))}
                  />
                ) : null}
              </div>
            </FormField>

            <FormField label="扫描时间（0-23 点）" help="建议避开业务高峰，例如凌晨 3 点">
              <NumberField
                value={model.autoForm.hour}
                onChange={(value) => model.updateAutoForm('hour', value)}
                min={0}
                max={23}
              />
            </FormField>
          </div>
        </Panel>
      </div>
    </Panel>
  )
}
