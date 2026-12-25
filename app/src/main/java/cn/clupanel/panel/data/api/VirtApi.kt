package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString

@Serializable
data class VirtHostInfo(
    val cpu: Int = 0,
    val mem_total_gb: Double = 0.0,
    val disk_total_gb: Double = 0.0,
    val disk_free_gb: Double = 0.0,
    val os_id: String = "",
    val os_ver: String = "",
    val os_major: Int = 0,
    val os_pretty: String = "",
    val kvm_dev: Boolean = false,
    val user_ns: Boolean = false,
    val cgroup_mounted: Boolean = false,
    val subuid: Boolean = false,
)

@Serializable
data class VirtMaxSpec(
    val cpu: Int = 0,
    val mem_gb: Double = 0.0,
    val disk_gb: Double = 0.0,
)

@Serializable
data class VirtEngineReport(
    val kind: String = "",
    val name: String = "",
    val display: Boolean = true,
    val usable: Boolean = false,
    val installed: Boolean = false,
    val state: String = "",
    val version: String = "",
    val reason: String = "",
    val installed_count: Int = 0,
)

@Serializable
data class VirtCheckResult(
    val host: VirtHostInfo = VirtHostInfo(),
    val max_instance: VirtMaxSpec = VirtMaxSpec(),
    val max_tier: Int = 0,
    val installed_count: Int = 0,
    val installed: List<String> = emptyList(),
    val allocable_mem_gb: Double = 0.0,
    val reserve_gb: Double = 0.0,
    val running_vm_mem_gb: Double = 0.0,
    val engines: List<VirtEngineReport> = emptyList(),
)

/** 注意：后端 VirtInstance.ID 为 uint（数据库主键数字），非 UUID 字符串。 */
@Serializable
data class VirtInstance(
    val id: Long = 0,
    val engine: String = "",
    val engine_name: String = "",
    val type: String = "container",
    val name: String = "",
    val uuid: String = "",
    val vcpu: Int = 0,
    val memory_mb: Int = 0,
    val disk_gb: Int = 0,
    val status: String = "",
    val ips: List<String> = emptyList(),
    val os: String = "",
    val updated_at: String = "",
)

@Serializable
data class VirtForward(
    val listen_port: Int = 0,
    val target_port: Int = 0,
    val protocol: String = "tcp",
)

/** 注意：后端 Task.ID 为字符串（如 "t1"），非数字。 */
@Serializable
data class VirtTask(
    val id: String = "",
    val action: String = "",
    val target: String = "",
    val status: String = "",
    val step: String = "",
    val progress: Int = 0,
    val logs: List<String> = emptyList(),
    val err: String = "",
    val start_at: String = "",
)

@Serializable
data class VirtPowerResult(
    val status: String = "",
    val warn: String? = null,
)

@Serializable
private data class ResizeReq(val vcpu: Int, val memory_mb: Int)

@Serializable
private data class ForwardReq(val listen_port: Int, val target_port: Int, val protocol: String)

object VirtApi {
    private const val BASE = "/api/virt"

    suspend fun check(c: PanelClient): VirtCheckResult =
        c.request<VirtCheckResult>("GET", "$BASE/check") ?: VirtCheckResult()

    suspend fun instances(c: PanelClient, engine: String? = null): List<VirtInstance> {
        val q = if (!engine.isNullOrBlank()) listOf("engine" to engine) else emptyList()
        return c.request<List<VirtInstance>>("GET", "$BASE/instances", query = q) ?: emptyList()
    }

    suspend fun sync(c: PanelClient): Int {
        val obj = c.request<kotlinx.serialization.json.JsonObject>("POST", "$BASE/sync", "{}")
        return (obj?.get("count") as? kotlinx.serialization.json.JsonPrimitive)
            ?.let { runCatching { it.content.toInt() }.getOrNull() } ?: 0
    }

    suspend fun power(c: PanelClient, id: Long, action: String): VirtPowerResult {
        val act = when (action) {
            "start", "stop", "restart", "force-stop" -> action
            else -> throw IllegalArgumentException("不支持的电源操作: $action")
        }
        return c.request<VirtPowerResult>("POST", "$BASE/instances/$id/$act", "{}") ?: VirtPowerResult()
    }

    suspend fun resize(c: PanelClient, id: Long, vcpu: Int, memoryMb: Int): String {
        val obj = c.request<kotlinx.serialization.json.JsonObject>(
            "POST",
            "$BASE/instances/$id/resize",
            Http.json.encodeToString(ResizeReq(vcpu, memoryMb)),
        )
        val hint = (obj?.get("hint") as? kotlinx.serialization.json.JsonPrimitive)?.content
        return if (!hint.isNullOrBlank()) hint else "CPU/内存上限已更新，重启实例后完全生效"
    }

    suspend fun ejectIso(c: PanelClient, id: Long) {
        c.request<Unit>("POST", "$BASE/instances/$id/eject-iso", "{}")
    }

    suspend fun deleteInstance(c: PanelClient, id: Long, engine: String, deleteDisks: Boolean) {
        // 后端规则（handlers.go deleteH）：disks != "1" 且非 kvm 直接 400（LXC/Incus 根盘随实例销毁无法保留）；
        // KVM 传 disks=0 保留磁盘文件、disks=1 连盘删除。
        val diskFlag = if (engine == "kvm" && !deleteDisks) "0" else "1"
        c.request<Unit>("DELETE", "$BASE/instances/$id", query = listOf("disks" to diskFlag))
    }

    suspend fun forwards(c: PanelClient, id: Long): List<VirtForward> =
        c.request<List<VirtForward>>("GET", "$BASE/instances/$id/forwards") ?: emptyList()

    suspend fun addForward(c: PanelClient, id: Long, listenPort: Int, targetPort: Int, protocol: String) {
        c.request<Unit>(
            "POST",
            "$BASE/instances/$id/forwards",
            Http.json.encodeToString(ForwardReq(listenPort, targetPort, protocol)),
        )
    }

    suspend fun deleteForward(c: PanelClient, id: Long, listenPort: Int, protocol: String) {
        c.request<Unit>(
            "DELETE",
            "$BASE/instances/$id/forwards/$listenPort",
            query = listOf("protocol" to protocol),
        )
    }

    suspend fun tasks(c: PanelClient): List<VirtTask> =
        c.request<List<VirtTask>>("GET", "$BASE/tasks") ?: emptyList()

    suspend fun cancelTask(c: PanelClient, taskId: String) {
        c.request<Unit>("POST", "$BASE/tasks/${encodePathSegment(taskId)}/cancel", "{}")
    }
}
