package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString

@Serializable
private data class KillReq(val pid: Int, val force: Boolean)

@Serializable
private data class ServiceActionReq(val name: String, val action: String)

object ProcApi {
    suspend fun list(c: PanelClient, sort: String = "cpu"): List<ProcInfo> =
        c.request<List<ProcInfo>>("GET", "/api/proc/list", query = listOf("sort" to sort)) ?: emptyList()

    suspend fun kill(c: PanelClient, pid: Int, force: Boolean = false) {
        c.request<Unit>("POST", "/api/proc/kill", Http.json.encodeToString(KillReq(pid, force)))
    }

    suspend fun services(c: PanelClient): List<ServiceInfo> =
        c.request<List<ServiceInfo>>("GET", "/api/proc/services") ?: emptyList()

    suspend fun serviceAction(c: PanelClient, unit: String, action: String) {
        c.request<Unit>("POST", "/api/proc/service", Http.json.encodeToString(ServiceActionReq(unit, action)))
    }
}
