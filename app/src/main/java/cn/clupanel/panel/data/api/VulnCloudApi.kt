package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.PanelClient
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encodeToString
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonDecoder
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull

// ---- 安全盘点（漏洞扫描）模型 ----

@Serializable
data class VulnScan(
    val id: Long = 0,
    val started_at: String = "",
    val finished_at: String? = null,
    val status: String = "", // running | done | failed
    val step: String = "",
    val component_count: Int = 0,
    val high_count: Int = 0,
    val med_count: Int = 0,
    val low_count: Int = 0,
    val osv_ok: Boolean = false,
    val osv_attempted: Boolean = false,
    val summary: String = "",
    val error: String = "",
)

@Serializable
data class VulnSummaryResp(
    val scan: VulnScan? = null,
    val ai_ready: Boolean = false,
    val ignored_count: Int = 0,
)

@Serializable
data class VulnStatusResp(
    val status: String = "none", // none | running | done | failed
    val step: String = "",
    val scan_id: Long = 0,
    val error: String = "",
    val started_at: String = "",
)

/** 后端 cve_ids 为逗号分隔字符串；宽松兼容字符串或数组，避免异常输出崩溃。 */
object CveIdsSerializer : KSerializer<String> {
    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor("CveIds", PrimitiveKind.STRING)

    override fun serialize(encoder: Encoder, value: String) = encoder.encodeString(value)

    override fun deserialize(decoder: Decoder): String {
        val jd = decoder as? JsonDecoder ?: return decoder.decodeString()
        return when (val el = jd.decodeJsonElement()) {
            is JsonArray -> el.mapNotNull { (it as? JsonPrimitive)?.contentOrNull }
                .filter { it.isNotBlank() }
                .joinToString(", ")
            is JsonPrimitive -> el.contentOrNull.orEmpty()
            else -> ""
        }
    }
}

@Serializable
data class VulnFinding(
    val id: Long = 0,
    val scan_id: Long = 0,
    val component: String = "",
    val kind: String = "",
    val version: String = "",
    val ecosystem: String = "",
    @Serializable(with = CveIdsSerializer::class)
    val cve_ids: String = "",
    val severity: String = "", // high | medium | low
    val cvss: Double = 0.0,
    val title: String = "",
    val source: String = "", // osv | ai
    val note: String = "",
    val fix: String = "",
    val ignored: Boolean = false,
    val created_at: String = "",
)

@Serializable
data class VulnFindingsResp(
    val scan_id: Long = 0,
    val rows: List<VulnFinding> = emptyList(),
)

@Serializable
data class VulnHistoryResp(
    val rows: List<VulnScan> = emptyList(),
)

@Serializable
data class VulnRunResp(val scan_id: Long = 0)

@Serializable
data class VulnIgnoreResp(val ignored: Boolean = false)

@Serializable
private data class VulnIgnoreReq(val ignored: Boolean)

// ---- 云安全组模型 ----
// 后端源码 internal/modules/firewall/cloud_sg.go 中 port / id / ref 均为 string，node 为 uint。

@Serializable
data class CloudSgRule(
    val ref: String = "",
    val protocol: String = "",
    val port: String = "",
    val source: String = "",
    val action: String = "",
    val ethertype: String = "",
    val description: String = "",
)

@Serializable
data class CloudSgGroup(
    val id: String = "",
    val name: String = "",
    val rules: List<CloudSgRule> = emptyList(),
)

@Serializable
data class CloudSgResult(
    val supported: Boolean = false,
    val configured: Boolean = false,
    val provider: String = "",
    val provider_label: String = "",
    val region: String = "",
    val instance_id: String = "",
    val groups: List<CloudSgGroup> = emptyList(),
    val checked_at: Long = 0,
    val error: String = "",
)

@Serializable
private data class CloudSgCreateReq(
    val node: Long,
    val group_id: String,
    val protocol: String,
    val port: String,
    val source: String,
    val description: String,
)

@Serializable
private data class CloudSgDeleteReq(val node: Long, val ref: String)

private fun nodeLong(node: String): Long = node.trim().toLongOrNull()?.coerceAtLeast(0L) ?: 0L

object VulnCloudApi {
    // ---- 漏洞扫描 ----

    suspend fun vulnSummary(c: PanelClient): VulnSummaryResp =
        c.request<VulnSummaryResp>("GET", "/api/vulnscan/summary") ?: VulnSummaryResp()

    suspend fun vulnStatus(c: PanelClient): VulnStatusResp =
        c.request<VulnStatusResp>("GET", "/api/vulnscan/status") ?: VulnStatusResp()

    suspend fun vulnFindings(
        c: PanelClient,
        scanId: Long? = null,
        severity: String? = null,
        ignored: Boolean = false,
    ): VulnFindingsResp {
        val q = mutableListOf<Pair<String, String>>()
        if (scanId != null && scanId > 0) q.add("scan_id" to scanId.toString())
        if (!severity.isNullOrBlank()) q.add("severity" to severity)
        if (ignored) q.add("ignored" to "1")
        return c.request<VulnFindingsResp>("GET", "/api/vulnscan/findings", query = q) ?: VulnFindingsResp()
    }

    suspend fun vulnHistory(c: PanelClient): List<VulnScan> =
        c.request<VulnHistoryResp>("GET", "/api/vulnscan/history")?.rows ?: emptyList()

    suspend fun vulnRun(c: PanelClient): VulnRunResp =
        c.request<VulnRunResp>("POST", "/api/vulnscan/run", "{}") ?: VulnRunResp()

    suspend fun vulnIgnore(c: PanelClient, id: Long, ignored: Boolean): Boolean =
        c.request<VulnIgnoreResp>(
            "POST",
            "/api/vulnscan/findings/$id/ignore",
            Http.json.encodeToString(VulnIgnoreReq(ignored)),
        )?.ignored ?: ignored

    // ---- 云安全组 ----

    suspend fun cloudSgList(c: PanelClient, node: String = "", refresh: Boolean = false): CloudSgResult {
        val q = mutableListOf("node" to node.trim())
        if (refresh) q.add("refresh" to "1")
        return c.request<CloudSgResult>("GET", "/api/firewall/cloud-sg", query = q) ?: CloudSgResult()
    }

    suspend fun cloudSgCreateRule(
        c: PanelClient,
        node: String,
        groupId: String,
        protocol: String,
        port: String,
        source: String,
        description: String,
    ) {
        val body = Http.json.encodeToString(
            CloudSgCreateReq(
                node = nodeLong(node),
                group_id = groupId,
                protocol = protocol,
                port = port,
                source = source,
                description = description,
            ),
        )
        c.request<CloudSgCreateAck>("POST", "/api/firewall/cloud-sg/rule", body)
    }

    suspend fun cloudSgDeleteRule(c: PanelClient, node: String, ref: String) {
        val body = Http.json.encodeToString(CloudSgDeleteReq(node = nodeLong(node), ref = ref))
        c.request<CloudSgDeleteAck>("POST", "/api/firewall/cloud-sg/rule/delete", body)
    }
}

@Serializable
private data class CloudSgCreateAck(val created: Boolean = false)

@Serializable
private data class CloudSgDeleteAck(val deleted: Boolean = false)
