package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.VirtApi
import cn.clupanel.panel.data.api.VirtCheckResult
import cn.clupanel.panel.data.api.VirtForward
import cn.clupanel.panel.data.api.VirtInstance
import cn.clupanel.panel.data.api.VirtPowerResult
import cn.clupanel.panel.data.api.VirtTask
import cn.clupanel.panel.data.clientFor

open class VirtRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    private fun client(server: ServerInfo): PanelClient = clientFactory(server)

    open suspend fun check(server: ServerInfo): VirtCheckResult = VirtApi.check(client(server))

    open suspend fun instances(server: ServerInfo, engine: String? = null): List<VirtInstance> =
        VirtApi.instances(client(server), engine)

    open suspend fun sync(server: ServerInfo): Int = VirtApi.sync(client(server))

    open suspend fun power(server: ServerInfo, id: Long, action: String): VirtPowerResult =
        VirtApi.power(client(server), id, action)

    open suspend fun resize(server: ServerInfo, id: Long, vcpu: Int, memoryMb: Int): String =
        VirtApi.resize(client(server), id, vcpu, memoryMb)

    open suspend fun ejectIso(server: ServerInfo, id: Long) = VirtApi.ejectIso(client(server), id)

    open suspend fun deleteInstance(server: ServerInfo, id: Long, engine: String, deleteDisks: Boolean) =
        VirtApi.deleteInstance(client(server), id, engine, deleteDisks)

    open suspend fun forwards(server: ServerInfo, id: Long): List<VirtForward> =
        VirtApi.forwards(client(server), id)

    open suspend fun addForward(server: ServerInfo, id: Long, listenPort: Int, targetPort: Int, protocol: String) =
        VirtApi.addForward(client(server), id, listenPort, targetPort, protocol)

    open suspend fun deleteForward(server: ServerInfo, id: Long, listenPort: Int, protocol: String) =
        VirtApi.deleteForward(client(server), id, listenPort, protocol)

    open suspend fun tasks(server: ServerInfo): List<VirtTask> = VirtApi.tasks(client(server))

    open suspend fun cancelTask(server: ServerInfo, taskId: String) = VirtApi.cancelTask(client(server), taskId)
}
