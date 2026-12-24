package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString

@Serializable
private data class LoginReq(
    val username: String,
    val password: String,
    val code: String = "",
    val client: String = "app",
    val device_name: String = "",
)

@Serializable
private data class BindLoginReq(val bind_key: String, val device_name: String = "")

@Serializable
private data class QrKeyReq(val key: String)

object AuthApi {
    /** APP 登录：client=app，成功后落 token / upsert / lastHost / Http.invalidate；need_2fa 直接返回不落 token。 */
    suspend fun login(server: ServerInfo, username: String, password: String, code: String = "", deviceName: String = ""): LoginResp {
        val anon = PanelClient(server, null)
        val body = Http.json.encodeToString(LoginReq(username, password, code, device_name = deviceName))
        val resp = anon.request<LoginResp>("POST", "/api/auth/login", body) ?: throw ApiException(-1, "登录响应为空")
        if (resp.need_2fa) return resp
        if (resp.token.isNullOrBlank()) throw ApiException(-1, "登录成功但未返回会话令牌")
        ServerStore.setToken(server.host, resp.token)
        ServerStore.upsert(server.host, server.entrance, server.name)
        ServerStore.setLastHost(server.host)
        Http.invalidate(server.host)
        return resp
    }

    suspend fun bindLogin(server: ServerInfo, bindKey: String, deviceName: String = ""): LoginResp {
        val anon = PanelClient(server, null)
        val body = Http.json.encodeToString(BindLoginReq(bindKey, deviceName))
        val resp = anon.request<LoginResp>("POST", "/api/auth/bind/login", body)
            ?: throw ApiException(-1, "绑定登录响应为空")
        if (resp.token.isNullOrBlank()) throw ApiException(-1, "绑定成功但未返回会话令牌")
        ServerStore.setToken(server.host, resp.token)
        ServerStore.upsert(server.host, server.entrance, server.name)
        ServerStore.setLastHost(server.host)
        Http.invalidate(server.host)
        return resp
    }

    /** 登出：本地凭据必定清理；服务端会话注销尽力而为。 */
    suspend fun logout(c: PanelClient, host: String) {
        runCatching { c.request<Unit>("POST", "/api/auth/logout", "{}") }
        ServerStore.setToken(host, null)
        ServerStore.setLastHost(null)
        Http.invalidate(host)
    }

    suspend fun me(c: PanelClient): Me = c.request<Me>("GET", "/api/auth/me") ?: Me()

    suspend fun sessions(c: PanelClient): List<SessionItem> =
        c.request<List<SessionItem>>("GET", "/api/auth/sessions") ?: emptyList()

    suspend fun revokeSession(c: PanelClient, id: String) {
        c.request<Unit>("DELETE", "/api/auth/sessions/${encodePathSegment(id)}")
    }

    suspend fun revokeOthers(c: PanelClient) {
        c.request<Unit>("POST", "/api/auth/sessions/revoke-others", "{}")
    }

    /** 扫码第一步确认：失败直接抛 ApiException，绝不吞异常。 */
    suspend fun qrConfirm(c: PanelClient, key: String) {
        c.request<Unit>("POST", "/api/auth/qr/confirm", Http.json.encodeToString(QrKeyReq(key)))
    }

    suspend fun qrApprove(c: PanelClient, key: String) {
        c.request<Unit>("POST", "/api/auth/qr/approve", Http.json.encodeToString(QrKeyReq(key)))
    }
}
