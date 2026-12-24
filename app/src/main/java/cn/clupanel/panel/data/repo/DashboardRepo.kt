package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.DashboardSummary
import cn.clupanel.panel.data.NodeItem
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.TrafficResult
import cn.clupanel.panel.data.api.DashboardApi
import cn.clupanel.panel.data.api.NodeApi
import cn.clupanel.panel.data.clientFor

open class DashboardRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun summary(server: ServerInfo, nodeId: Long? = null): DashboardSummary =
        DashboardApi.summary(clientFactory(server), nodeId)

    open suspend fun traffic(server: ServerInfo, nodeId: Long? = null): TrafficResult =
        DashboardApi.traffic(clientFactory(server), nodeId)

    open suspend fun nodes(server: ServerInfo): List<NodeItem> = NodeApi.nodes(clientFactory(server))
}
