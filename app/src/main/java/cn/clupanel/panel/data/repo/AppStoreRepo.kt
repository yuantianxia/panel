package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.AppLoginInfo
import cn.clupanel.panel.data.AppTemplate
import cn.clupanel.panel.data.InstalledApp
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.AppStoreApi
import cn.clupanel.panel.data.clientFor

open class AppStoreRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun templates(server: ServerInfo): List<AppTemplate> = AppStoreApi.templates(clientFactory(server))

    open suspend fun installedApps(server: ServerInfo): List<InstalledApp> = AppStoreApi.installedApps(clientFactory(server))

    open suspend fun installApp(server: ServerInfo, appKey: String, name: String, version: String, params: Map<String, String>) =
        AppStoreApi.installApp(clientFactory(server), appKey, name, version, params)

    open suspend fun upgradeApp(server: ServerInfo, id: Long) = AppStoreApi.upgradeApp(clientFactory(server), id)

    open suspend fun uninstallApp(server: ServerInfo, id: Long, force: Boolean = false, removeData: Boolean = false) =
        AppStoreApi.uninstallApp(clientFactory(server), id, force, removeData)

    open suspend fun appAction(server: ServerInfo, id: Long, action: String) =
        AppStoreApi.appAction(clientFactory(server), id, action)

    open suspend fun appLogs(server: ServerInfo, id: Long): String = AppStoreApi.appLogs(clientFactory(server), id)

    open suspend fun appLoginInfo(server: ServerInfo, id: Long): AppLoginInfo =
        AppStoreApi.appLoginInfo(clientFactory(server), id)
}
