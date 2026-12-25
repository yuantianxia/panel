package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.intOrNull

@Serializable
private data class ExecReq(val script: String, val timeout_sec: Int = 120)

@Serializable
data class NodeMetricItem(
    val id: Long = 0,
    val node_id: Long = 0,
    val time: String = "",
    val cpu: Double = 0.0,
    val mem_pct: Double = 0.0,
    val mem_used: Long = 0L,
    val mem_total: Long = 0L,
    val recv: Long = 0L,
    val sent: Long = 0L,
    val load1: Double = 0.0,
)

/** 后端 /api/nodes 返回 [{"node": {...}, "online": bool, "latest": {...}}]，同时兼容旧版扁平数组。 */
internal fun decodeNodesJsonArray(arr: JsonArray): List<NodeItem> = arr.mapNotNull { el ->
    val obj = el as? JsonObject ?: return@mapNotNull null
    val payload = (obj["node"] as? JsonObject) ?: obj
    if (!payload.containsKey("id")) return@mapNotNull null
    runCatching { Http.json.decodeFromJsonElement(NodeItem.serializer(), payload) }.getOrNull()
}.filter { it.id != 0L || it.name.isNotBlank() }

@Serializable
private data class SshInstallReq(
    val host: String,
    val port: Int = 22,
    val user: String,
    val auth_type: String,
    val password: String = "",
    val private_key: String = "",
    val passphrase: String = "",
    val name: String = "",
    val server: String,
    val agent_url: String = "",
)

object NodeApi {
    suspend fun nodes(c: PanelClient): List<NodeItem> {
        val arr = c.request<JsonArray>("GET", "/api/nodes") ?: return emptyList()
        return decodeNodesJsonArray(arr)
    }

    /** 节点脚本执行：POST /api/nodes/:id/exec 返回 {output, exit, err}。 */
    suspend fun exec(c: PanelClient, id: Long, script: String, timeoutSec: Int = 120): String {
        val t = timeoutSec.coerceIn(1, 1800)
        val d = c.request<JsonObject>("POST", "/api/nodes/$id/exec", Http.json.encodeToString(ExecReq(script, t)))
            ?: return "无响应"
        val out = (d["output"] as? JsonPrimitive)?.content.orEmpty()
        val exit = (d["exit"] as? JsonPrimitive)?.intOrNull ?: 0
        val err = (d["err"] as? JsonPrimitive)?.content.orEmpty()
        val suffix = if (exit != 0 || err.isNotBlank()) "\n[退出码 $exit]${if (err.isNotBlank()) " $err" else ""}" else ""
        return (out + suffix).trimEnd()
    }

    /** 历史指标（时间升序）：GET /api/nodes/:id/metrics?limit= */
    suspend fun metrics(c: PanelClient, id: Long, limit: Int = 240): List<NodeMetricItem> =
        c.request<List<NodeMetricItem>>("GET", "/api/nodes/$id/metrics", query = listOf("limit" to limit.toString())) ?: emptyList()

    suspend fun nodeToken(c: PanelClient): String {
        val obj = c.request<JsonObject>("GET", "/api/nodes/token")
        return (obj?.get("token") as? JsonPrimitive)?.content.orEmpty()
    }

    suspend fun regenerateToken(c: PanelClient): String {
        val obj = c.request<JsonObject>("POST", "/api/nodes/token/regenerate", "{}")
        return (obj?.get("token") as? JsonPrimitive)?.content.orEmpty()
    }

    suspend fun deleteNode(c: PanelClient, id: Long) {
        c.request<Unit>("DELETE", "/api/nodes/$id")
    }

    suspend fun sshInstall(
        c: PanelClient,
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
    ): String {
        val body = Http.json.encodeToString(
            SshInstallReq(host, port, user, authType, password, privateKey, passphrase, name, serverUrl, agentUrl),
        )
        val obj = c.request<JsonObject>("POST", "/api/nodes/ssh-install", body) ?: return "已完成接入请求"
        val nodeId = (obj["node_id"] as? JsonPrimitive)?.content.orEmpty()
        val n = (obj["name"] as? JsonPrimitive)?.content.orEmpty()
        val arch = (obj["arch"] as? JsonPrimitive)?.content.orEmpty()
        return "节点「${n.ifBlank { host }}」已接入并上线（ID $nodeId${if (arch.isNotBlank()) " · $arch" else ""}）"
    }
}
