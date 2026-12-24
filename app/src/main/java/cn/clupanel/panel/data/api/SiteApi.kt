package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/** 后端 /api/sites 单项包装为 {"site": {...}, "conf_exists": bool}；同时兼容旧版直接返回 Site 的格式。 */
internal fun decodeSitesJsonArray(arr: JsonArray): List<Site> = arr.mapNotNull { el ->
    val obj = el as? JsonObject ?: return@mapNotNull null
    val payload = (obj["site"] as? JsonObject) ?: obj
    if (!payload.containsKey("id") && !payload.containsKey("name")) return@mapNotNull null
    runCatching { Http.json.decodeFromJsonElement(Site.serializer(), payload) }.getOrNull()
}.filter { it.id != 0L || it.name.isNotBlank() }

object SiteApi {
    suspend fun sites(c: PanelClient): List<Site> {
        val arr = c.request<JsonArray>("GET", "/api/sites") ?: return emptyList()
        return decodeSitesJsonArray(arr)
    }

    suspend fun toggleSite(c: PanelClient, id: Long) {
        c.request<Unit>("POST", "/api/sites/$id/toggle", "{}")
    }

    /** 站点访问/错误日志：GET /api/sites/:id/log?lines=&type=access|error，返回 {path, content}。 */
    suspend fun siteLog(c: PanelClient, id: Long, lines: Int = 100, type: String = "access"): String {
        val q = listOf("lines" to lines.toString(), "type" to type)
        val obj = c.request<JsonObject>("GET", "/api/sites/$id/log", query = q)
        return (obj?.get("content") as? JsonPrimitive)?.content ?: ""
    }
}
