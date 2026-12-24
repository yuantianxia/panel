package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

object SiteApi {
    suspend fun sites(c: PanelClient): List<Site> = c.request<List<Site>>("GET", "/api/sites") ?: emptyList()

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
