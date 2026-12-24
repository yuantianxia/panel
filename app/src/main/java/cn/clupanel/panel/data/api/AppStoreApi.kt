package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

@Serializable
private data class InstallAppReq(
    val app_key: String,
    val name: String,
    val version: String,
    val params: Map<String, String>,
)

@Serializable
private data class UninstallAppReq(val force: Boolean, val remove_data: Boolean)

object AppStoreApi {
    suspend fun templates(c: PanelClient): List<AppTemplate> =
        c.request<List<AppTemplate>>("GET", "/api/apps/templates") ?: emptyList()

    /** 已装应用列表：后端返回 [{app:{...}, status:"..."}]，保留 status 供 UI 显示运行状态。 */
    suspend fun installedApps(c: PanelClient): List<InstalledApp> =
        c.request<List<InstalledApp>>("GET", "/api/apps") ?: emptyList()

    suspend fun installApp(c: PanelClient, appKey: String, name: String, version: String, params: Map<String, String>) {
        val body = Http.json.encodeToString(InstallAppReq(appKey, name, version, params))
        c.request<Unit>("POST", "/api/apps", body)
    }

    suspend fun upgradeApp(c: PanelClient, id: Long) {
        c.request<Unit>("POST", "/api/apps/$id/upgrade", "{}")
    }

    /**
     * 卸载应用：仅当命中后端 appstore.go uninstall 的「面板依赖保护」
     * （bizCode=400 且 msg 为“面板正在使用 Nginx…强制卸载”）时抛 AppInUseException；
     * 其它业务错误原样抛 ApiException。
     */
    suspend fun uninstallApp(c: PanelClient, id: Long, force: Boolean = false, removeData: Boolean = false) {
        val body = Http.json.encodeToString(UninstallAppReq(force, removeData))
        try {
            c.request<Unit>("POST", "/api/apps/$id/uninstall", body)
        } catch (e: ApiException) {
            val msg = e.message.orEmpty()
            if (e.bizCode == 400 && msg.contains("面板正在使用 Nginx") && msg.contains("强制卸载")) {
                throw AppInUseException(msg)
            }
            throw e
        }
    }

    /** 实例动作：action ∈ start / stop / restart（后端 POST /api/apps/:id/{start,stop,restart}）。 */
    suspend fun appAction(c: PanelClient, id: Long, action: String) {
        require(action == "start" || action == "stop" || action == "restart") { "不支持的应用操作: $action" }
        c.request<Unit>("POST", "/api/apps/$id/$action", "{}")
    }

    suspend fun appLogs(c: PanelClient, id: Long): String {
        val obj = c.request<JsonObject>("GET", "/api/apps/$id/logs")
        return (obj?.get("content") as? JsonPrimitive)?.content ?: ""
    }

    /** 登录信息：rw 即 protectedRW（挂在 /api 下），完整路径 /api/apps/:id/login。 */
    suspend fun appLoginInfo(c: PanelClient, id: Long): AppLoginInfo =
        c.request<AppLoginInfo>("GET", "/api/apps/$id/login") ?: AppLoginInfo(id = id)
}
