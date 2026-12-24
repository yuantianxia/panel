package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull

@Serializable
private data class PasswordChangeReq(val old: String, val new: String)

@Serializable
private data class McpGenReq(val mode: String = "full", val scopes: List<String> = emptyList(), val readonly: Boolean = false)

@Serializable
private data class BrandNameReq(val name: String)

@Serializable
private data class TwoFAEnableReq(val secret: String, val code: String)

@Serializable
private data class TwoFADisableReq(val password: String)

object SettingApi {
    /** 修改密码：后端 Go 结构体字段 Old/New（无 tag），JSON 键 old/new 大小写不敏感匹配。 */
    suspend fun changePassword(c: PanelClient, oldPassword: String, newPassword: String) {
        c.request<Unit>("POST", "/api/setting/password", Http.json.encodeToString(PasswordChangeReq(oldPassword, newPassword)))
    }

    suspend fun mcpTokenStatus(c: PanelClient): McpTokenState {
        val obj = c.request<JsonObject>("GET", "/api/mcp/token") ?: return McpTokenState()
        val enEl = obj["enabled"] as? JsonPrimitive
        val enabled = enEl?.let { it.booleanOrNull ?: (it.content == "true") } ?: false
        val token = (obj["token"] as? JsonPrimitive)?.content.orEmpty()
        return McpTokenState(enabled, token)
    }

    suspend fun mcpTokenGenerate(c: PanelClient): String {
        val obj = c.request<JsonObject>("POST", "/api/mcp/token", Http.json.encodeToString(McpGenReq()))
        return (obj?.get("token") as? JsonPrimitive)?.content.orEmpty()
    }

    suspend fun mcpTokenDisable(c: PanelClient) {
        c.request<Unit>("DELETE", "/api/mcp/token")
    }

    suspend fun panelInfo(c: PanelClient): PanelInfo =
        c.request<PanelInfo>("GET", "/api/setting/info") ?: PanelInfo()

    suspend fun brandInfo(c: PanelClient): BrandInfo =
        c.request<BrandInfo>("GET", "/api/setting/brand") ?: BrandInfo()

    suspend fun setBrandName(c: PanelClient, name: String): BrandInfo? =
        c.request<BrandInfo>("POST", "/api/setting/name", Http.json.encodeToString(BrandNameReq(name)))

    suspend fun appConfig(c: PanelClient): AppCfg =
        c.request<AppCfg>("GET", "/api/setting/app-config") ?: AppCfg()

    suspend fun twoFAStatus(c: PanelClient): TwoFAStatus =
        c.request<TwoFAStatus>("GET", "/api/setting/2fa/status") ?: TwoFAStatus()

    suspend fun twoFASetup(c: PanelClient): TwoFASetup =
        c.request<TwoFASetup>("POST", "/api/setting/2fa/setup", "{}") ?: TwoFASetup()

    suspend fun twoFAEnable(c: PanelClient, secret: String, code: String) {
        c.request<Unit>("POST", "/api/setting/2fa/enable", Http.json.encodeToString(TwoFAEnableReq(secret, code)))
    }

    suspend fun twoFADisable(c: PanelClient, password: String) {
        c.request<Unit>("POST", "/api/setting/2fa/disable", Http.json.encodeToString(TwoFADisableReq(password)))
    }

    /** 终端主机收藏：后端 term.RegisterHosts 挂载在 /term/hosts（与旧代码一致，已核实）。 */
    suspend fun termHosts(c: PanelClient): List<TermHost> =
        c.request<List<TermHost>>("GET", "/api/term/hosts") ?: emptyList()

    suspend fun checkUpdate(c: PanelClient, currentVersion: String = BuildVersion.CURRENT): UpdateInfo =
        c.request<UpdateInfo>(
            "GET", "/api/app/check-update",
            query = listOf("platform" to "android", "v" to currentVersion),
        ) ?: UpdateInfo()
}
