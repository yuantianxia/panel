package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.PageResp
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.Task
import cn.clupanel.panel.data.TaskLog
import cn.clupanel.panel.data.api.CronApi
import cn.clupanel.panel.data.clientFor

open class CronRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun list(server: ServerInfo): List<Task> = CronApi.list(clientFactory(server))

    open suspend fun toggle(server: ServerInfo, id: Long) = CronApi.toggle(clientFactory(server), id)

    open suspend fun run(server: ServerInfo, id: Long) = CronApi.run(clientFactory(server), id)

    open suspend fun delete(server: ServerInfo, id: Long) = CronApi.delete(clientFactory(server), id)

    open suspend fun create(server: ServerInfo, name: String, spec: String, command: String): Task? =
        CronApi.create(clientFactory(server), name, spec, command)

    open suspend fun logs(server: ServerInfo, id: Long, page: Int = 1, size: Int = 20): PageResp<TaskLog> =
        CronApi.logs(clientFactory(server), id, page, size)

    open suspend fun logDetail(server: ServerInfo, logId: Long): TaskLog? =
        CronApi.logDetail(clientFactory(server), logId)
}
