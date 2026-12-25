package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.SshConfigInfo
import cn.clupanel.panel.data.api.SshHost
import cn.clupanel.panel.data.api.SshHostFingerprint
import cn.clupanel.panel.data.api.SshKeyPair
import cn.clupanel.panel.data.api.SshLocalStatus
import cn.clupanel.panel.data.api.SshEnableKeyResult
import cn.clupanel.panel.data.api.SshOpsApi
import cn.clupanel.panel.data.clientFor

open class SshOpsRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {

    open suspend fun hosts(server: ServerInfo): List<SshHost> = SshOpsApi.hosts(clientFactory(server))

    open suspend fun createHost(
        server: ServerInfo,
        name: String,
        host: String,
        port: Int,
        username: String,
        authType: String,
        password: String,
        privateKey: String,
        passphrase: String,
    ): SshHost? = SshOpsApi.createHost(clientFactory(server), name, host, port, username, authType, password, privateKey, passphrase)

    open suspend fun updateHost(
        server: ServerInfo,
        id: Long,
        name: String,
        host: String,
        port: Int,
        username: String,
        authType: String,
        password: String,
        privateKey: String,
        passphrase: String,
    ): SshHost? = SshOpsApi.updateHost(clientFactory(server), id, name, host, port, username, authType, password, privateKey, passphrase)

    open suspend fun deleteHost(server: ServerInfo, id: Long) = SshOpsApi.deleteHost(clientFactory(server), id)

    open suspend fun reorderHosts(server: ServerInfo, ids: List<Long>) = SshOpsApi.reorderHosts(clientFactory(server), ids)

    open suspend fun hostFingerprint(server: ServerInfo, id: Long): SshHostFingerprint =
        SshOpsApi.hostFingerprint(clientFactory(server), id)

    open suspend fun resetHostFingerprint(server: ServerInfo, id: Long) = SshOpsApi.resetHostFingerprint(clientFactory(server), id)

    open suspend fun localStatus(server: ServerInfo): SshLocalStatus = SshOpsApi.localStatus(clientFactory(server))

    open suspend fun changePassword(server: ServerInfo, username: String, newPassword: String) =
        SshOpsApi.changePassword(clientFactory(server), username, newPassword)

    open suspend fun keygen(server: ServerInfo, keyType: String, comment: String): SshKeyPair =
        SshOpsApi.keygen(clientFactory(server), keyType, comment)

    open suspend fun enableKey(server: ServerInfo, privateKey: String, passphrase: String): SshEnableKeyResult =
        SshOpsApi.enableKey(clientFactory(server), privateKey, passphrase)

    open suspend fun setPasswordAuth(server: ServerInfo, enable: Boolean) =
        SshOpsApi.setPasswordAuth(clientFactory(server), enable)

    open suspend fun configInfo(server: ServerInfo): SshConfigInfo = SshOpsApi.configInfo(clientFactory(server))
}
