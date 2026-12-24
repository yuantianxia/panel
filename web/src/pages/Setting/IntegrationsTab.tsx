import { Cloud, Link2, Monitor, Plus, RefreshCw, Smartphone, User } from 'lucide-react'
import { AppBindDialog } from '../../components/AppBindDialog'
import { WindowsBindDialog } from '../../components/WindowsBindDialog'
import {
  Alert, Button, Descriptions, EmptyState, FormField, Input, PageHeader, Panel,
  PasswordInput, SelectField, StatusPill, TextAreaField
} from '../../components/kit'
import { oauthRoleOptions, type SettingModel } from './useSettingModel'
import { CDN_CRED_GROUPS } from '../Dns/useDnsModel'

export default function IntegrationsTab({ model }: { model: SettingModel }) {
  return (
    <div className="flex min-w-0 flex-col gap-4">
      <PageHeader
        title="应用与集成"
        description="移动 APP、Windows 桌面客户端、CDN 加速与第三方登录。"
      />

      <div className="grid items-start gap-4 lg:grid-cols-2">
        <div className="flex min-w-0 flex-col gap-4">
          <Panel title="移动 APP" description="手机 APP 扫码免密绑定与自更新：对外地址用于二维码；APK 地址供 APP 检查更新与下载" icon={Smartphone}
            footer={<>
              <Button size="sm" type="primary" onClick={() => model.setBindDlg(true)}>绑定移动 APP</Button>
              <Button size="sm" type="primary" loading={model.appSaving} onClick={() => void model.saveAppConfig()}>保存 APP 配置</Button>
            </>}
          >
            <FormField label="面板对外地址">
              <Input value={model.appForm.public_url} placeholder="留空按反代头/请求头自动推导，如 https://panel.example.com" onChange={(value) => model.updateAppForm({ public_url: value })} />
            </FormField>
            <FormField label="APK 下载地址">
              <Input value={model.appForm.apk_url} placeholder="https://…/clupanel-panel.apk" onChange={(value) => model.updateAppForm({ apk_url: value })} />
            </FormField>
            <FormField label="APP 最新版本">
              <Input value={model.appForm.latest_version} placeholder="如 1.0.0（APP 启动时比对提示更新）" onChange={(value) => model.updateAppForm({ latest_version: value })} />
            </FormField>
            <FormField label="更新说明">
              <TextAreaField value={model.appForm.release_notes} rows={3} placeholder="本版更新内容" onChange={(value) => model.updateAppForm({ release_notes: value })} />
            </FormField>
          </Panel>

          <Panel
            title="Windows 桌面客户端"
            description="使用独立绑定密钥连接 CluPanel Windows 原生桌面端，支持多服务器标签免密登录、SSH 终端与 SFTP/FTP 文件管理"
            icon={Monitor}
            footer={<Button size="sm" type="primary" icon={Monitor} onClick={() => model.setWinBindDlg(true)}>绑定 Windows 客户端</Button>}
          >
            <Alert tone="neutral">
              Windows 客户端绑定与手机 APP 绑定完全独立，拥有独立的密钥、设备记录与 30 天滑动会话，两端可同时在线互不顶替。
            </Alert>
            <p className="text-xs leading-6 text-muted">
              点击「绑定 Windows 客户端」生成专属 <span className="font-mono">clupanel://winbind</span> 链接后，可在桌面端一键粘贴导入或通过协议直接唤起。
            </p>
          </Panel>
        </div>

        <Panel title="CDN 加速" description="网站创建 / 编辑时可一键接入 CDN 加速：自动创建厂商侧资源、上传绑定证书、下发 CNAME 解析。先在此保存各云厂商凭据。" icon={Cloud}
          actions={<Button size="sm" icon={RefreshCw} onClick={() => void model.loadCdnStatus()}>刷新</Button>}
        >
          <Descriptions
            items={[
              ...(model.cdnPackages.length ? [{ label: '恒枢云已购套餐', value: <span className="font-mono">{model.cdnPackages.map(model.pkgLabel).join('；')}</span> }] : []),
              ...(model.cdnStatus.server_ip ? [{ label: '服务器公网 IP', value: <span className="font-mono">{model.cdnStatus.server_ip}</span> }] : [])
            ]}
          />

          {CDN_CRED_GROUPS.map((group) => {
            const st = (model.cdnStatus[group.id] || {}) as { configured?: boolean; valid?: boolean; username?: string; error?: string }
            const tone = st.configured ? st.valid ? 'ok' : 'danger' : 'neutral'
            const label = st.configured ? st.valid ? '已配置 · 有效' : '已配置 · 已失效' : '未配置'
            return (
              <Panel key={group.id} dense title={group.name} description={group.hint} actions={<StatusPill label={label} tone={tone} />}>
                {st.configured && !st.valid ? <Alert tone="warn">凭据已失效：{st.error || '校验失败，请重新填写'}</Alert> : null}
                {st.username ? <p className="text-xs text-muted">绑定账号：<span className="font-mono">{st.username}</span></p> : null}
                <div className="grid gap-3">
                  {group.fields.map((field) => (
                    <FormField key={field.key} label={field.label}>
                      {field.secret
                        ? <PasswordInput
                          value={model.cdnForm[group.id]?.[field.key] || ''}
                          placeholder={st.configured ? '已保存（不回显），重填将覆盖' : ''}
                          autoComplete="new-password"
                          onChange={(value) => model.updateCdnField(group.id, field.key, value)}
                        />
                        : <Input
                          value={model.cdnForm[group.id]?.[field.key] || ''}
                          placeholder={st.configured ? '已保存（不回显），重填将覆盖' : ''}
                          onChange={(value) => model.updateCdnField(group.id, field.key, value)}
                        />}
                    </FormField>
                  ))}
                </div>
                <div className="flex gap-2">
                  <Button size="sm" type="primary" loading={model.cdnKeySaving === group.id} onClick={() => void model.saveCdnKey(group.id)}>保存并验证</Button>
                  {st.configured ? <Button size="sm" type="danger" loading={model.cdnKeySaving === group.id} onClick={() => void model.clearCdnKey(group.id)}>清除</Button> : null}
                </div>
              </Panel>
            )
          })}

          <Alert tone="neutral">保存时即到对应云厂商校验有效性，凭据 AES-GCM 加密存储、不回显；阿里云凭据由 ESA 与 CDN 共用。接入对应厂商需账户已开通其产品（恒枢云需已购套餐且流量未超限）。</Alert>
        </Panel>
      </div>

      <Panel
        title="第三方登录（OAuth）"
        description="自定义 OAuth/OIDC 提供商（Keycloak / Authentik / Auth0 / Okta / Casdoor 等均可），可添加多个；启用后用户可在登录页用第三方账号登录面板，首次登录需绑定面板账号，也可开启自动注册直接建号"
        icon={Link2}
        actions={<Button size="sm" icon={RefreshCw} loading={model.oauthLoading} onClick={() => void model.loadOAuth()}>刷新</Button>}
        footer={(
          <>
            <span className="flex-1 text-xs text-muted">保存立即生效；已配置的 Secret 留空则保持不变</span>
            <Button size="sm" type="primary" loading={model.oauthSaving} onClick={() => void model.saveOAuth()}>保存 OAuth 配置</Button>
          </>
        )}
      >
        <Alert tone="info">
          回调地址需与提供商控制台中所填完全一致；三端点地址可从 IdP 的 <span className="font-mono">{model.panelOrigin}/.well-known/openid-configuration</span> 发现文档复制。密钥加密存储于面板数据库。
        </Alert>

        <FormField label="全局策略" help="自动注册的账号无密码（仅可经第三方登录），可在「用户管理」重置密码。">
          <div className="flex flex-wrap items-center gap-2">
            <label className="flex min-w-0 items-center gap-2 text-[13px]">
              <input
                type="checkbox"
                checked={!!model.oauthGlobal.auto_register}
                aria-label="自动注册"
                onChange={(event) => model.updateOAuthGlobal({ auto_register: event.target.checked })}
              />
              <span>自动注册（未绑定用户首次登录自动创建账号，默认关闭）</span>
            </label>
            {model.oauthGlobal.auto_register ? (
              <SelectField
                value={String(model.oauthGlobal.auto_role)}
                options={oauthRoleOptions}
                className="w-[190px]"
                ariaLabel="自动注册默认角色"
                onChange={(value) => model.updateOAuthGlobal({ auto_role: String(value) })}
              />
            ) : null}
          </div>
        </FormField>

        {!model.oauthProvs.length ? <EmptyState compact title="暂无提供商" description="点击下方「添加提供商」开始配置。" /> : null}

        {model.oauthProvs.map((p: any, idx: number) => (
          <Panel
            key={p.id}
            dense
            title={p.label || '未命名提供商'}
            icon={Link2}
            actions={(
              <div className="flex items-center gap-2">
                <StatusPill label={p.enabled ? '启用' : '停用'} tone={p.enabled ? 'ok' : 'neutral'} />
                <input
                  type="checkbox"
                  checked={!!p.enabled}
                  aria-label={`启用 ${p.label || p.id}`}
                  onChange={(event) => model.updateOAuthProv(idx, { enabled: event.target.checked })}
                />
                <Button type="text" size="sm" onClick={() => void model.removeOAuthProv(idx)}>删除</Button>
              </div>
            )}
          >
            <div className="grid gap-3 lg:grid-cols-2">
              <FormField label="显示名称（登录页按钮）">
                <Input value={p.label} placeholder="如 公司统一登录 / Authentik" onChange={(value) => model.updateOAuthProv(idx, { label: value })} />
              </FormField>
              <FormField label="Client ID">
                <Input value={p.client_id} placeholder={p.client_id ? '' : '提供商控制台获取'} onChange={(value) => model.updateOAuthProv(idx, { client_id: value })} />
              </FormField>
            </div>
            <FormField label="Client Secret">
              <PasswordInput
                value={model.oauthSecrets[p.id] || ''}
                placeholder={p.has_secret ? '已配置，留空保持不变' : '提供商控制台获取'}
                autoComplete="new-password"
                onChange={(value) => model.updateOAuthSecret(p.id, value)}
              />
            </FormField>
            <div className="grid gap-3 lg:grid-cols-2">
              <FormField label="授权地址（Authorization URL）">
                <Input value={p.auth_url} placeholder="如 https://sso.example.com/realms/main/protocol/openid-connect/auth" onChange={(value) => model.updateOAuthProv(idx, { auth_url: value })} />
              </FormField>
              <FormField label="令牌地址（Token URL）">
                <Input value={p.token_url} placeholder="如 https://sso.example.com/.../protocol/openid-connect/token" onChange={(value) => model.updateOAuthProv(idx, { token_url: value })} />
              </FormField>
            </div>
            <div className="grid gap-3 lg:grid-cols-2">
              <FormField label="用户信息地址（UserInfo URL）">
                <Input value={p.user_info_url} placeholder="如 https://sso.example.com/.../protocol/openid-connect/userinfo" onChange={(value) => model.updateOAuthProv(idx, { user_info_url: value })} />
              </FormField>
              <FormField label="授权范围（Scope）">
                <Input value={p.scopes} placeholder="留空默认 openid profile email" onChange={(value) => model.updateOAuthProv(idx, { scopes: value })} />
              </FormField>
            </div>
            <FormField label="唯一 ID 字段 / 显示名字段">
              <div className="flex flex-wrap items-center gap-2">
                <Input value={p.sub_field} placeholder="sub（默认）" className="w-[220px]" onChange={(value) => model.updateOAuthProv(idx, { sub_field: value })} />
                <Input value={p.name_field} placeholder="preferred_username（默认）" className="w-[220px]" onChange={(value) => model.updateOAuthProv(idx, { name_field: value })} />
              </div>
            </FormField>
            <FormField label="回调地址（提供商控制台需填写此值）" help="反代后与面板对外地址不一致时，可在下方填写覆盖地址。">
              <div className="flex w-full flex-wrap gap-2">
                <Input value={model.oauthCallbackURL(p.id)} readOnly className="min-w-0 flex-1 font-mono" aria-label="回调地址" onChange={() => {}} />
                <Button size="sm" onClick={() => void model.copyText(model.oauthCallbackURL(p.id))}>复制</Button>
              </div>
            </FormField>
            <FormField label="回调地址覆盖（Base URL，可选）">
              <Input value={p.base_url} placeholder="留空使用面板对外地址，如 https://panel.example.com" onChange={(value) => model.updateOAuthProv(idx, { base_url: value })} />
            </FormField>
          </Panel>
        ))}

        <div className="flex flex-wrap items-center gap-2">
          <Button icon={Plus} disabled={model.oauthProvs.length >= 10} onClick={model.addOAuthProv}>添加提供商</Button>
        </div>

        <Panel dense title="我的第三方账号绑定" icon={User}>
          <p className="text-xs leading-6 text-muted">为当前登录账号绑定第三方身份：绑定后可在登录页直接用第三方账号登录本面板（绑定流程需在提供商处授权一次）。</p>
          <div className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2">
              {model.oauthBinds.map((b: any) => (
                <Button key={b.provider} type="text" size="sm" onClick={() => void model.oauthUnbindNow(b.provider)}>
                  解绑 {b.label}{b.username ? `（${b.username}）` : ''}
                </Button>
              ))}
              {!model.oauthBinds.length ? <span className="text-xs text-muted">当前账号尚未绑定任何第三方身份</span> : null}
            </div>
            <div className="text-xs text-muted">已绑定 {model.oauthBinds.length} 个第三方账号</div>
            <div className="flex flex-wrap items-center gap-2">
              {model.oauthEnabled.map((p) => (
                <Button
                  key={'link-' + p.id}
                  size="sm"
                  disabled={model.oauthBinds.some((b: any) => b.provider === p.id)}
                  onClick={() => model.oauthLinkNow(p.id)}
                >{model.oauthBinds.some((b: any) => b.provider === p.id) ? `${p.label} 已绑定` : `绑定 ${p.label}`}</Button>
              ))}
              {!model.oauthEnabled.length ? <span className="text-xs text-muted">暂无已启用的第三方登录</span> : null}
            </div>
          </div>
        </Panel>
      </Panel>

      <AppBindDialog open={model.bindDlg} onOpenChange={model.setBindDlg} />
      <WindowsBindDialog open={model.winBindDlg} onOpenChange={model.setWinBindDlg} />
    </div>
  )
}