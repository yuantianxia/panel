package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

@Serializable
private data class ExecReq(val script: String)

object NodeApi {
    suspend fun nodes(c: PanelClient): List<NodeItem> = c.request<List<NodeItem>>("GET", "/api/nodes") ?: emptyList()

    /** 节点脚本执行：POST /api/nodes/:id/exec 返回 {output, exit, err}，此处取 output。 */
    suspend fun exec(c: PanelClient, id: Long, script: String): String {
        val d = c.request<JsonObject>("POST", "/api/nodes/$id/exec", Http.json.encodeToString(ExecReq(script)))
            ?: return "无响应"
        return (d["output"] as? JsonPrimitive)?.content ?: ""
    }
}
