package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.LoginResp
import cn.clupanel.panel.data.Me
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.SessionItem
import cn.clupanel.panel.data.api.AuthApi
import cn.clupanel.panel.data.clientFor

open class AuthRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun login(server: ServerInfo, username: String, password: String, code: String = "", deviceName: String = ""): LoginResp =
        AuthApi.login(server, username, password, code, deviceName)

    open suspend fun bindLogin(server: ServerInfo, bindKey: String, deviceName: String = ""): LoginResp =
        AuthApi.bindLogin(server, bindKey, deviceName)

    open suspend fun logout(server: ServerInfo) = AuthApi.logout(clientFactory(server), server.host)

    open suspend fun me(server: ServerInfo): Me = AuthApi.me(clientFactory(server))

    open suspend fun sessions(server: ServerInfo): List<SessionItem> = AuthApi.sessions(clientFactory(server))

    open suspend fun revokeSession(server: ServerInfo, id: String) = AuthApi.revokeSession(clientFactory(server), id)

    open suspend fun revokeOthers(server: ServerInfo) = AuthApi.revokeOthers(clientFactory(server))

    open suspend fun qrConfirm(server: ServerInfo, key: String) = AuthApi.qrConfirm(clientFactory(server), key)

    open suspend fun qrApprove(server: ServerInfo, key: String) = AuthApi.qrApprove(clientFactory(server), key)
}
