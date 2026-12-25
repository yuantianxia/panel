package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.AppCfg
import cn.clupanel.panel.data.BrandInfo
import cn.clupanel.panel.data.BuildVersion
import cn.clupanel.panel.data.McpTokenState
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.PanelInfo
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.TermHost
import cn.clupanel.panel.data.TwoFASetup
import cn.clupanel.panel.data.TwoFAStatus
import cn.clupanel.panel.data.UpdateInfo
import cn.clupanel.panel.data.api.ApiTokenInfo
import cn.clupanel.panel.data.api.PanelRestoreResp
import cn.clupanel.panel.data.api.PanelRestoreStatusInfo
import cn.clupanel.panel.data.api.SessionPolicyInfo
import cn.clupanel.panel.data.api.SettingApi
import cn.clupanel.panel.data.api.TlsApplyResp
import cn.clupanel.panel.data.api.TlsStatusInfo
import cn.clupanel.panel.data.api.UpgradeApplyResp
import cn.clupanel.panel.data.api.UpgradeCheckResp
import cn.clupanel.panel.data.api.UpgradeProgressInfo
import cn.clupanel.panel.data.clientFor
import java.io.InputStream
import java.io.OutputStream

open class SettingRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun changePassword(server: ServerInfo, oldPassword: String, newPassword: String) =
        SettingApi.changePassword(clientFactory(server), oldPassword, newPassword)

    open suspend fun mcpTokenStatus(server: ServerInfo): McpTokenState = SettingApi.mcpTokenStatus(clientFactory(server))

    open suspend fun mcpTokenGenerate(server: ServerInfo): String = SettingApi.mcpTokenGenerate(clientFactory(server))

    open suspend fun mcpTokenDisable(server: ServerInfo) = SettingApi.mcpTokenDisable(clientFactory(server))

    open suspend fun panelInfo(server: ServerInfo): PanelInfo = SettingApi.panelInfo(clientFactory(server))

    open suspend fun brandInfo(server: ServerInfo): BrandInfo = SettingApi.brandInfo(clientFactory(server))

    open suspend fun setBrandName(server: ServerInfo, name: String): BrandInfo? =
        SettingApi.setBrandName(clientFactory(server), name)

    open suspend fun appConfig(server: ServerInfo): AppCfg = SettingApi.appConfig(clientFactory(server))

    open suspend fun twoFAStatus(server: ServerInfo): TwoFAStatus = SettingApi.twoFAStatus(clientFactory(server))

    open suspend fun twoFASetup(server: ServerInfo): TwoFASetup = SettingApi.twoFASetup(clientFactory(server))

    open suspend fun twoFAEnable(server: ServerInfo, secret: String, code: String) =
        SettingApi.twoFAEnable(clientFactory(server), secret, code)

    open suspend fun twoFADisable(server: ServerInfo, password: String) =
        SettingApi.twoFADisable(clientFactory(server), password)

    open suspend fun termHosts(server: ServerInfo): List<TermHost> = SettingApi.termHosts(clientFactory(server))

    open suspend fun checkUpdate(server: ServerInfo, currentVersion: String = BuildVersion.CURRENT): UpdateInfo =
        SettingApi.checkUpdate(clientFactory(server), currentVersion)

    // ---- 面板 HTTPS / TLS ----

    open suspend fun tlsStatus(server: ServerInfo): TlsStatusInfo = SettingApi.tlsStatus(clientFactory(server))

    open suspend fun tlsApply(
        server: ServerInfo,
        mode: String,
        caCert: String = "",
        caKey: String = "",
        certPem: String = "",
        keyPem: String = "",
        extraIps: List<String> = emptyList(),
        extraDns: List<String> = emptyList(),
        acmeDomain: String = "",
        acmeEmail: String = "",
    ): TlsApplyResp = SettingApi.tlsApply(clientFactory(server), mode, caCert, caKey, certPem, keyPem, extraIps, extraDns, acmeDomain, acmeEmail)

    // ---- 面板在线自升级 ----

    open suspend fun upgradeCheck(server: ServerInfo): UpgradeCheckResp = SettingApi.upgradeCheck(clientFactory(server))

    open suspend fun upgradeApply(
        server: ServerInfo,
        urls: List<String>,
        sha256: String,
        encoding: String,
        binaryUrl: String = urls.firstOrNull().orEmpty(),
    ): UpgradeApplyResp = SettingApi.upgradeApply(clientFactory(server), urls, sha256, encoding, binaryUrl)

    open suspend fun upgradeProgress(server: ServerInfo): UpgradeProgressInfo = SettingApi.upgradeProgress(clientFactory(server))

    open suspend fun probePanelInfo(server: ServerInfo): PanelInfo? = SettingApi.probePanelInfo(server)

    // ---- 面板数据备份 / 恢复 / 回滚 ----

    open suspend fun panelBackup(server: ServerInfo, out: OutputStream): Long =
        SettingApi.panelBackupTo(clientFactory(server), server, out)

    open suspend fun panelRestore(
        server: ServerInfo,
        fileName: String,
        size: Long,
        opener: () -> InputStream,
        items: List<String>,
    ): PanelRestoreResp = SettingApi.panelRestore(clientFactory(server), fileName, size, opener, items)

    open suspend fun panelRestoreStatus(server: ServerInfo, task: String): PanelRestoreStatusInfo =
        SettingApi.panelRestoreStatus(clientFactory(server), task)

    open suspend fun panelRestoreRollback(server: ServerInfo): PanelRestoreResp =
        SettingApi.panelRestoreRollback(clientFactory(server))

    // ---- 修改当前用户名 ----

    open suspend fun changeUsername(server: ServerInfo, username: String): String =
        SettingApi.changeUsername(clientFactory(server), username)

    // ---- 会话自动踢出策略 ----

    open suspend fun sessionPolicy(server: ServerInfo): SessionPolicyInfo =
        SettingApi.sessionPolicy(clientFactory(server))

    open suspend fun setSessionPolicy(server: ServerInfo, offlineMinutes: Int, notLoginMinutes: Int): SessionPolicyInfo =
        SettingApi.setSessionPolicy(clientFactory(server), offlineMinutes, notLoginMinutes)

    // ---- 开放 API Token（与 MCP Token 独立） ----

    open suspend fun apiTokenStatus(server: ServerInfo): ApiTokenInfo =
        SettingApi.apiTokenStatus(clientFactory(server))

    open suspend fun apiTokenGenerate(server: ServerInfo, mode: String, scopes: List<String>, readonly: Boolean): ApiTokenInfo =
        SettingApi.apiTokenGenerate(clientFactory(server), mode, scopes, readonly)

    open suspend fun apiTokenUpdatePerm(server: ServerInfo, mode: String, scopes: List<String>, readonly: Boolean): ApiTokenInfo =
        SettingApi.apiTokenUpdatePerm(clientFactory(server), mode, scopes, readonly)

    open suspend fun apiTokenDisable(server: ServerInfo) = SettingApi.apiTokenDisable(clientFactory(server))

    // ---- APP 分发配置写入 ----

    open suspend fun setAppConfig(server: ServerInfo, cfg: AppCfg) = SettingApi.setAppConfig(clientFactory(server), cfg)
}
