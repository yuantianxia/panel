package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.NodeItem
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.NodeApi
import cn.clupanel.panel.data.api.NodeMetricItem
import cn.clupanel.panel.data.clientFor

open class NodeRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun nodes(server: ServerInfo): List<NodeItem> = NodeApi.nodes(clientFactory(server))

    open suspend fun exec(server: ServerInfo, id: Long, script: String, timeoutSec: Int = 120): String =
        NodeApi.exec(clientFactory(server), id, script, timeoutSec)

    open suspend fun metrics(server: ServerInfo, id: Long, limit: Int = 240): List<NodeMetricItem> =
        NodeApi.metrics(clientFactory(server), id, limit)

    open suspend fun nodeToken(server: ServerInfo): String = NodeApi.nodeToken(clientFactory(server))

    open suspend fun regenerateToken(server: ServerInfo): String = NodeApi.regenerateToken(clientFactory(server))

    open suspend fun deleteNode(server: ServerInfo, id: Long) = NodeApi.deleteNode(clientFactory(server), id)

    open suspend fun sshInstall(
        server: ServerInfo,
        host: String,
        port: Int,
        user: String,
        authType: String,
        password: String,
        privateKey: String,
        passphrase: String,
        name: String,
        serverUrl: String,
        agentUrl: String = "",
    ): String = NodeApi.sshInstall(clientFactory(server), host, port, user, authType, password, privateKey, passphrase, name, serverUrl, agentUrl)
}
