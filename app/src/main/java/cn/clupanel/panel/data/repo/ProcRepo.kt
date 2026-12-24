package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ProcInfo
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServiceInfo
import cn.clupanel.panel.data.api.ProcApi
import cn.clupanel.panel.data.clientFor

open class ProcRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun list(server: ServerInfo, sort: String = "cpu"): List<ProcInfo> =
        ProcApi.list(clientFactory(server), sort)

    open suspend fun kill(server: ServerInfo, pid: Int, force: Boolean = false) =
        ProcApi.kill(clientFactory(server), pid, force)

    open suspend fun services(server: ServerInfo): List<ServiceInfo> = ProcApi.services(clientFactory(server))

    open suspend fun serviceAction(server: ServerInfo, unit: String, action: String) =
        ProcApi.serviceAction(clientFactory(server), unit, action)
}
