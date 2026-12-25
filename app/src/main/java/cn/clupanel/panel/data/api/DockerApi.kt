package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.intOrNull

@Serializable
private data class DockerPullReq(val image: String)

@Serializable
private data class NetworkCreateReq(val name: String, val driver: String)

@Serializable
private data class ReverseProxyReq(val domain: String, val port: Int = 0)

@Serializable
private data class ComposeSaveReq(val name: String, val content: String)

@Serializable
private data class ComposeDeployReq(
    val name: String,
    val content: String,
    val cpu_limit: String = "",
    val mem_limit: String = "",
)

// ---- 强类型 DTO（后端 manage.go / docker.go 字段一一对应） ----

data class DockerPortMapping(val hostIp: String, val hostPort: String, val containerPort: String)

data class DockerContainerDetail(
    val name: String,
    val id: String,
    val image: String,
    val status: String,
    val created: String,
    val startedAt: String,
    val finishedAt: String,
    val project: String,
    val ports: List<DockerPortMapping>,
    val ip: String,
    val ip6: String,
    val restartPolicy: String,
)

data class DockerMount(
    val type: String,
    val source: String,
    val destination: String,
    val volumeName: String,
)

data class DockerReverseProxyPreview(val ports: List<Int>, val upstream: String)

data class DockerReverseProxyResult(
    val ok: Boolean,
    val site: String,
    val upstream: String,
    val message: String,
)

data class DockerComposeFile(val name: String, val content: String)

data class DockerComposeUpgradeResult(
    val ok: Boolean,
    val changed: Boolean,
    val updatedAt: String,
    val output: String,
)

data class DockerUpgradeHistoryItem(val at: String, val changed: Boolean)

data class DockerComposeDeployResult(val appName: String, val status: String)

data class DockerComposeProject(val project: String, val containers: List<String>)

data class DockerNetworkInfo(
    val id: String,
    val name: String,
    val driver: String,
    val scope: String,
    val internal: String,
    val ipv6: String,
    val attachable: String,
) {
    val builtin: Boolean get() = name in BUILTIN_NETWORKS

    companion object {
        val BUILTIN_NETWORKS = setOf("bridge", "host", "none")
    }
}

data class DockerVolumeInfo(
    val name: String,
    val driver: String,
    val mountpoint: String,
    val size: String,
    val scope: String,
)

data class DockerVolumeDetail(
    val name: String,
    val driver: String,
    val mountpoint: String,
    val containers: List<String>,
)

data class DockerNetworkMember(val name: String, val ip: String)

data class DockerSearchItem(
    val name: String,
    val description: String,
    val stars: String,
    val official: Boolean,
)

/** networks / volumes 接口在 Docker 不可用时返回 {installed:false}，用 dockerUnavailable 标记区分。 */
data class DockerListResult<T>(
    val items: List<T>,
    val dockerUnavailable: Boolean = false,
)

private fun JsonObject.prim(vararg keys: String): JsonPrimitive? {
    for (k in keys) {
        this[k]?.let { if (it is JsonPrimitive) return it }
    }
    // 兼容后端 map 序列化大小写差异（如 docker network create 的 Name 无 json tag）
    val lowerKeys = keys.map { it.lowercase() }.toSet()
    for ((k, v) in this) {
        if (k.lowercase() in lowerKeys && v is JsonPrimitive) return v
    }
    return null
}

private fun JsonObject.str(vararg keys: String): String = prim(*keys)?.content.orEmpty()

private fun JsonObject.bool(vararg keys: String): Boolean {
    val p = prim(*keys) ?: return false
    return p.booleanOrNull ?: (p.content.equals("true", ignoreCase = true))
}

private fun JsonObject.dockerUnavailableFlag(): Boolean {
    val p = this["installed"] as? JsonPrimitive ?: return false
    return !(p.booleanOrNull ?: p.content.toBoolean())
}

private val composeProjectRegex = Regex("(?:^|,)com\\.docker\\.compose\\.project=([^,]*)")

/** 从 docker ps Labels 字段解析 com.docker.compose.project。 */
fun parseComposeProject(labels: String): String {
    if (labels.isBlank()) return ""
    return composeProjectRegex.find(labels)?.groupValues?.get(1)?.trim().orEmpty()
}

object DockerApi {
    private const val BASE = "/api/apps/docker"

    suspend fun overview(c: PanelClient): DockerOverview {
        val obj = c.request<JsonObject>("GET", "$BASE/overview") ?: return DockerOverview()
        // 后端 dockerOverview 在 Docker 已安装时不回传 installed 字段（仅未安装时回 {installed:false}），需手动补正
        val installed = (obj["installed"] as? JsonPrimitive)?.booleanOrNull ?: true
        return Http.json.decodeFromString(DockerOverview.serializer(), obj.toString()).copy(installed = installed)
    }

    suspend fun containers(c: PanelClient): List<DockerContainer> {
        val rows = c.request<List<JsonObject>>("GET", "$BASE/containers") ?: emptyList()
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
            "$BASE/containers/${encodePathSegment(name)}/${encodePathSegment(action)}",
            "{}",
            query = q,
        )
    }

    suspend fun logs(c: PanelClient, name: String, tail: Int = 200): String {
        val obj = c.request<JsonObject>(
            "GET",
            "$BASE/containers/${encodePathSegment(name)}/logs",
            query = listOf("tail" to tail.toString()),
        )
        return obj?.str("logs").orEmpty()
    }

    suspend fun images(c: PanelClient): List<DockerImage> {
        val rows = c.request<List<JsonObject>>("GET", "$BASE/images") ?: emptyList()
        return rows.map { o ->
            DockerImage(id = o.str("ID"), repository = o.str("Repository"), tag = o.str("Tag"), size = o.str("Size"))
        }
    }

    suspend fun pull(c: PanelClient, image: String): Pair<Boolean, String> {
        val obj = c.request<JsonObject>("POST", "$BASE/pull", Http.json.encodeToString(DockerPullReq(image)))
            ?: return false to "无响应"
        val okEl = obj["ok"] as? JsonPrimitive
        val ok = okEl?.let { it.booleanOrNull ?: (it.content == "true") } ?: false
        return ok to obj.str("output")
    }

    suspend fun prune(c: PanelClient): String {
        val obj = c.request<JsonObject>("POST", "$BASE/images/prune", "{}", query = listOf("force" to "1"))
        return obj?.str("output").orEmpty()
    }

    // ---- 运行状态 / Docker Hub 搜索 ----

    suspend fun status(c: PanelClient): DockerStatus {
        val obj = c.request<JsonObject>("GET", "$BASE/status") ?: return DockerStatus()
        return DockerStatus(
            installed = obj.bool("installed"),
            version = obj.str("version"),
            compose = obj.bool("compose"),
        )
    }

    /** 后端 dockerSearch 直接返回数组：Hub API 项含 repo_name/short_description/is_official，回退内置项含 name/description/official。 */
    suspend fun search(c: PanelClient, term: String): List<DockerSearchItem> {
        val el = c.request<JsonElement>("GET", "$BASE/search", query = listOf("term" to term)) ?: return emptyList()
        val arr = el as? JsonArray ?: return emptyList()
        return arr.mapNotNull { item ->
            val o = item as? JsonObject ?: return@mapNotNull null
            val name = o.str("name", "repo_name")
            if (name.isBlank()) return@mapNotNull null
            DockerSearchItem(
                name = name,
                description = o.str("description", "short_description"),
                stars = o.prim("star_count")?.content.orEmpty(),
                official = o.bool("official", "is_official"),
            )
        }
    }

    // ---- 容器详情 / 统计 / 挂载 / 反代 ----

    suspend fun containerDetail(c: PanelClient, name: String): DockerContainerDetail {
        val obj = c.request<JsonObject>("GET", "$BASE/containers/${encodePathSegment(name)}/detail")
            ?: return DockerContainerDetail(name, "", "", "", "", "", "", "", emptyList(), "", "", "")
        val ports = (obj["ports"] as? JsonArray)?.mapNotNull { el ->
            val p = el as? JsonObject ?: return@mapNotNull null
            DockerPortMapping(
                hostIp = p.str("host_ip"),
                hostPort = p.str("host_port"),
                containerPort = p.str("container_port"),
            )
        } ?: emptyList()
        return DockerContainerDetail(
            name = obj.str("name").ifBlank { name },
            id = obj.str("id"),
            image = obj.str("image"),
            status = obj.str("status"),
            created = obj.str("created"),
            startedAt = obj.str("started_at"),
            finishedAt = obj.str("finished_at"),
            project = obj.str("project"),
            ports = ports,
            ip = obj.str("ip"),
            ip6 = obj.str("ip6"),
            restartPolicy = obj.str("restart_policy"),
        )
    }

    suspend fun containerStats(c: PanelClient, name: String): JsonObject {
        return c.request<JsonObject>("GET", "$BASE/containers/${encodePathSegment(name)}/stats") ?: JsonObject(emptyMap())
    }

    suspend fun containerMounts(c: PanelClient, name: String): List<DockerMount> {
        val el = c.request<JsonElement>("GET", "$BASE/containers/${encodePathSegment(name)}/mounts") ?: return emptyList()
        val arr = el as? JsonArray ?: return emptyList()
        return arr.mapNotNull { item ->
            val o = item as? JsonObject ?: return@mapNotNull null
            DockerMount(
                type = o.str("type"),
                source = o.str("source"),
                destination = o.str("destination"),
                volumeName = o.str("volume_name"),
            )
        }
    }

    suspend fun reverseProxyPreview(c: PanelClient, name: String): DockerReverseProxyPreview {
        val obj = c.request<JsonObject>(
            "GET",
            "$BASE/containers/${encodePathSegment(name)}/reverse-proxy/preview",
        ) ?: return DockerReverseProxyPreview(emptyList(), "")
        val ports = (obj["ports"] as? JsonArray)?.mapNotNull { p ->
            (p as? JsonPrimitive)?.let { it.intOrNull ?: it.content.toIntOrNull() }
        } ?: emptyList()
        return DockerReverseProxyPreview(ports = ports, upstream = obj.str("upstream"))
    }

    suspend fun reverseProxy(c: PanelClient, name: String, domain: String, port: Int?): DockerReverseProxyResult {
        val obj = c.request<JsonObject>(
            "POST",
            "$BASE/containers/${encodePathSegment(name)}/reverse-proxy",
            Http.json.encodeToString(ReverseProxyReq(domain = domain, port = port ?: 0)),
        ) ?: return DockerReverseProxyResult(false, "", "", "无响应")
        return DockerReverseProxyResult(
            ok = obj.bool("ok"),
            site = obj.str("site"),
            upstream = obj.str("upstream"),
            message = obj.str("message"),
        )
    }

    // ---- 网络 ----

    suspend fun networks(c: PanelClient): DockerListResult<DockerNetworkInfo> {
        val el = c.request<JsonElement>("GET", "$BASE/networks") ?: return DockerListResult(emptyList())
        if (el is JsonArray) {
            val list = el.mapNotNull { item ->
                val o = item as? JsonObject ?: return@mapNotNull null
                DockerNetworkInfo(
                    id = o.str("ID", "id"),
                    name = o.str("Name", "name"),
                    driver = o.str("Driver", "driver"),
                    scope = o.str("Scope", "scope"),
                    internal = o.str("Internal", "internal"),
                    ipv6 = o.str("IPv6", "ipv6"),
                    attachable = o.str("Attachable", "attachable"),
                )
            }
            return DockerListResult(list)
        }
        if (el is JsonObject) {
            return DockerListResult(emptyList(), dockerUnavailable = el.dockerUnavailableFlag())
        }
        return DockerListResult(emptyList())
    }

    suspend fun createNetwork(c: PanelClient, name: String, driver: String = "bridge") {
        c.request<Unit>(
            "POST",
            "$BASE/networks",
            Http.json.encodeToString(NetworkCreateReq(name = name, driver = driver.ifBlank { "bridge" })),
        )
    }

    suspend fun deleteNetwork(c: PanelClient, name: String) {
        c.request<Unit>("DELETE", "$BASE/networks/${encodePathSegment(name)}")
    }

    suspend fun networkMembers(c: PanelClient, name: String): List<DockerNetworkMember> {
        val el = c.request<JsonElement>(
            "GET",
            "$BASE/networks/${encodePathSegment(name)}/members",
        ) ?: return emptyList()
        val arr = el as? JsonArray ?: return emptyList()
        return arr.mapNotNull { item ->
            val o = item as? JsonObject ?: return@mapNotNull null
            DockerNetworkMember(name = o.str("name"), ip = o.str("ip"))
        }
    }

    // ---- 存储卷 ----

    suspend fun volumes(c: PanelClient): DockerListResult<DockerVolumeInfo> {
        val el = c.request<JsonElement>("GET", "$BASE/volumes") ?: return DockerListResult(emptyList())
        if (el is JsonArray) {
            val list = el.mapNotNull { item ->
                val o = item as? JsonObject ?: return@mapNotNull null
                DockerVolumeInfo(
                    name = o.str("Name", "name"),
                    driver = o.str("Driver", "driver"),
                    mountpoint = o.str("Mountpoint", "mountpoint"),
                    size = o.str("Size", "size"),
                    scope = o.str("Scope", "scope"),
                )
            }
            return DockerListResult(list)
        }
        if (el is JsonObject) {
            return DockerListResult(emptyList(), dockerUnavailable = el.dockerUnavailableFlag())
        }
        return DockerListResult(emptyList())
    }

    suspend fun volumeDetail(c: PanelClient, name: String): DockerVolumeDetail {
        val obj = c.request<JsonObject>(
            "GET",
            "$BASE/volumes/${encodePathSegment(name)}/detail",
        ) ?: return DockerVolumeDetail(name, "", "", emptyList())
        val containers = (obj["containers"] as? JsonArray)?.mapNotNull {
            (it as? JsonPrimitive)?.content
        } ?: emptyList()
        return DockerVolumeDetail(
            name = obj.str("name").ifBlank { name },
            driver = obj.str("driver"),
            mountpoint = obj.str("mountpoint"),
            containers = containers,
        )
    }

    suspend fun deleteVolume(c: PanelClient, name: String) {
        c.request<Unit>("DELETE", "$BASE/volumes/${encodePathSegment(name)}")
    }

    // ---- Compose 编排（GET /compose 为 rw，仅 admin/operator） ----

    /** 从 docker ps -a 的 Labels 聚合 Compose 项目及所属容器。 */
    suspend fun composeProjects(c: PanelClient): List<DockerComposeProject> {
        val rows = c.request<List<JsonObject>>("GET", "$BASE/containers") ?: emptyList()
        val grouped = LinkedHashMap<String, MutableList<String>>()
        for (o in rows) {
            val project = parseComposeProject(o.str("Labels", "labels"))
            if (project.isBlank()) continue
            val cname = o.str("Names", "name").removePrefix("/")
            grouped.getOrPut(project) { mutableListOf() }.let { list -> if (cname !in list) list.add(cname) }
        }
        return grouped.entries.sortedBy { it.key }.map { (proj, list) -> DockerComposeProject(proj, list) }
    }

    suspend fun composeGet(c: PanelClient, name: String): DockerComposeFile {
        val obj = c.request<JsonObject>(
            "GET",
            "$BASE/compose",
            query = listOf("name" to name),
        ) ?: return DockerComposeFile(name, "")
        return DockerComposeFile(name = obj.str("name").ifBlank { name }, content = obj.str("content"))
    }

    suspend fun composeSave(c: PanelClient, name: String, content: String) {
        c.request<Unit>(
            "POST",
            "$BASE/compose",
            Http.json.encodeToString(ComposeSaveReq(name = name, content = content)),
        )
    }

    suspend fun composeUpgrade(c: PanelClient, name: String): DockerComposeUpgradeResult {
        val obj = c.request<JsonObject>(
            "POST",
            "$BASE/compose/${encodePathSegment(name)}/upgrade",
            "{}",
        ) ?: return DockerComposeUpgradeResult(false, false, "", "无响应")
        return DockerComposeUpgradeResult(
            ok = obj.bool("ok"),
            changed = obj.bool("changed"),
            updatedAt = obj.str("updated_at"),
            output = obj.str("output"),
        )
    }

    suspend fun composeHistory(c: PanelClient, name: String): List<DockerUpgradeHistoryItem> {
        val el = c.request<JsonElement>(
            "GET",
            "$BASE/compose/${encodePathSegment(name)}/history",
        ) ?: return emptyList()
        val arr = el as? JsonArray ?: return emptyList()
        return arr.mapNotNull { item ->
            val o = item as? JsonObject ?: return@mapNotNull null
            DockerUpgradeHistoryItem(at = o.str("at"), changed = o.bool("changed"))
        }
    }

    suspend fun composeDeploy(
        c: PanelClient,
        name: String,
        content: String,
        cpuLimit: String = "",
        memLimit: String = "",
    ): DockerComposeDeployResult {
        val obj = c.request<JsonObject>(
            "POST",
            "$BASE/compose-deploy",
            Http.json.encodeToString(
                ComposeDeployReq(
                    name = name,
                    content = content,
                    cpu_limit = cpuLimit.trim(),
                    mem_limit = memLimit.trim(),
                ),
            ),
        ) ?: return DockerComposeDeployResult(name, "")
        val appObj = obj["app"] as? JsonObject
        val appName = appObj?.str("name")?.takeIf { it.isNotBlank() } ?: name
        return DockerComposeDeployResult(appName = appName, status = obj.str("status"))
    }
}
