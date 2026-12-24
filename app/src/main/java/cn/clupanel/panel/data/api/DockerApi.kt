package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull

@Serializable
private data class DockerPullReq(val image: String)

private fun JsonObject?.str(key: String): String = (this?.get(key) as? JsonPrimitive)?.content.orEmpty()

object DockerApi {
    suspend fun overview(c: PanelClient): DockerOverview {
        val obj = c.request<JsonObject>("GET", "/api/apps/docker/overview") ?: return DockerOverview()
        // 后端 dockerOverview 在 Docker 已安装时不回传 installed 字段（仅未安装时回 {installed:false}），需手动补正
        val installed = (obj["installed"] as? JsonPrimitive)?.booleanOrNull ?: true
        return Http.json.decodeFromString(DockerOverview.serializer(), obj.toString()).copy(installed = installed)
    }

    suspend fun containers(c: PanelClient): List<DockerContainer> {
        val rows = c.request<List<JsonObject>>("GET", "/api/apps/docker/containers") ?: emptyList()
        return rows.map { o ->
            DockerContainer(
                id = o.str("ID"),
                name = o.str("Names"),
                image = o.str("Image"),
                state = o.str("State"),
                status = o.str("Status"),
                ports = o.str("Ports"),
            )
        }
    }

    suspend fun containerAction(c: PanelClient, name: String, action: String, force: Boolean = false) {
        val q = if (force) listOf("force" to "1") else emptyList()
        c.request<Unit>(
            "POST",
            "/api/apps/docker/containers/${encodePathSegment(name)}/${encodePathSegment(action)}",
            "{}",
            query = q,
        )
    }

    suspend fun logs(c: PanelClient, name: String, tail: Int = 200): String {
        val obj = c.request<JsonObject>(
            "GET",
            "/api/apps/docker/containers/${encodePathSegment(name)}/logs",
            query = listOf("tail" to tail.toString()),
        )
        return obj.str("logs")
    }

    suspend fun images(c: PanelClient): List<DockerImage> {
        val rows = c.request<List<JsonObject>>("GET", "/api/apps/docker/images") ?: emptyList()
        return rows.map { o ->
            DockerImage(id = o.str("ID"), repository = o.str("Repository"), tag = o.str("Tag"), size = o.str("Size"))
        }
    }

    suspend fun pull(c: PanelClient, image: String): Pair<Boolean, String> {
        val obj = c.request<JsonObject>("POST", "/api/apps/docker/pull", Http.json.encodeToString(DockerPullReq(image)))
            ?: return false to "无响应"
        val okEl = obj["ok"] as? JsonPrimitive
        val ok = okEl?.let { it.booleanOrNull ?: (it.content == "true") } ?: false
        return ok to obj.str("output")
    }

    suspend fun prune(c: PanelClient): String {
        val obj = c.request<JsonObject>("POST", "/api/apps/docker/images/prune", "{}", query = listOf("force" to "1"))
        return obj.str("output")
    }
}
