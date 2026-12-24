package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.NodeItem
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.NodeApi
import cn.clupanel.panel.data.clientFor

open class NodeRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun nodes(server: ServerInfo): List<NodeItem> = NodeApi.nodes(clientFactory(server))

    open suspend fun exec(server: ServerInfo, id: Long, script: String): String =
        NodeApi.exec(clientFactory(server), id, script)
}
