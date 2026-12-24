package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString

@Serializable
private data class CronCreateReq(
    val name: String,
    val type: String = "shell",
    val spec: String,
    val command: String,
)

object CronApi {
    suspend fun list(c: PanelClient): List<Task> = c.request<List<Task>>("GET", "/api/tasks") ?: emptyList()

    suspend fun toggle(c: PanelClient, id: Long) {
        c.request<Unit>("POST", "/api/tasks/$id/toggle", "{}")
    }

    suspend fun run(c: PanelClient, id: Long) {
        c.request<Unit>("POST", "/api/tasks/$id/run", "{}")
    }

    suspend fun delete(c: PanelClient, id: Long) {
        c.request<Unit>("DELETE", "/api/tasks/$id")
    }

    suspend fun create(c: PanelClient, name: String, spec: String, command: String): Task? =
        c.request<Task>("POST", "/api/tasks", Http.json.encodeToString(CronCreateReq(name = name, spec = spec, command = command)))

    suspend fun logs(c: PanelClient, id: Long, page: Int = 1, size: Int = 20): PageResp<TaskLog> =
        c.request<PageResp<TaskLog>>(
            "GET", "/api/tasks/$id/logs",
            query = listOf("page" to page.toString(), "size" to size.toString()),
        ) ?: PageResp()

    suspend fun logDetail(c: PanelClient, logId: Long): TaskLog? =
        c.request<TaskLog>("GET", "/api/task-logs/$logId")
}
