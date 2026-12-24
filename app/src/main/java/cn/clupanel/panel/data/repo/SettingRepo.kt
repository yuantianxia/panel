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
import cn.clupanel.panel.data.api.SettingApi
import cn.clupanel.panel.data.clientFor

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
}
