package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.encodePathSegment
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.descriptors.PrimitiveKind
import kotlinx.serialization.descriptors.PrimitiveSerialDescriptor
import kotlinx.serialization.descriptors.SerialDescriptor
import kotlinx.serialization.encodeToString
import kotlinx.serialization.encoding.Decoder
import kotlinx.serialization.encoding.Encoder
import kotlinx.serialization.json.JsonDecoder
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive

/** 兼容后端字符串 ID 与偶发数字 ID（如部分云厂商或测试替身返回纯数字 record id）。 */
object FlexStringSerializer : KSerializer<String> {
    override val descriptor: SerialDescriptor = PrimitiveSerialDescriptor("FlexString", PrimitiveKind.STRING)

    override fun deserialize(decoder: Decoder): String {
        val input = decoder as? JsonDecoder ?: return decoder.decodeString()
        return when (val el = input.decodeJsonElement()) {
            is JsonNull -> ""
            is JsonPrimitive -> el.content
            else -> el.toString()
        }
    }

    override fun serialize(encoder: Encoder, value: String) = encoder.encodeString(value)
}

@Serializable
data class DnsFieldSpec(
    val key: String = "",
    val label: String = "",
    val secret: Boolean = false,
    val required: Boolean = false,
    val placeholder: String = "",
)

@Serializable
data class DnsProvider(
    val id: String = "",
    val name: String = "",
    val sdk: String = "",
    val supported: Boolean = false,
    val doc: String = "",
    val fields: List<DnsFieldSpec> = emptyList(),
    val types: List<String> = emptyList(),
)

@Serializable
data class DnsAccount(
    val id: Long = 0,
    val name: String = "",
    val provider: String = "",
    val created_at: String = "",
    val updated_at: String = "",
)

@Serializable
data class DnsZone(
    @Serializable(with = FlexStringSerializer::class) val id: String = "",
    val name: String = "",
)

@Serializable
data class DnsRecord(
    @Serializable(with = FlexStringSerializer::class) val id: String = "",
    val name: String = "",
    val type: String = "",
    val value: String = "",
    val ttl: Int = 600,
    val line: String = "",
)

@Serializable
data class DnsLog(
    val id: Long = 0,
    val site: String = "",
    val domain: String = "",
    val provider: String = "",
    val record_type: String = "",
    val value: String = "",
    val action: String = "",
    val status: String = "",
    val message: String = "",
    val created_at: String = "",
)

@Serializable
data class DnsLogPage(
    val items: List<DnsLog> = emptyList(),
    val total: Long = 0,
    val limit: Int = 20,
    val offset: Int = 0,
)

@Serializable
data class DnsLogStats(
    val total: Long = 0,
    val success: Long = 0,
    val failed: Long = 0,
    val skipped: Long = 0,
)

@Serializable
data class DnsTestResult(
    val zones: List<String> = emptyList(),
    val count: Int = 0,
)

@Serializable
private data class AccountCreateReq(
    val name: String,
    val provider: String,
    val fields: Map<String, String>,
)

@Serializable
private data class AccountUpdateReq(
    val name: String? = null,
    val fields: Map<String, String>? = null,
)

@Serializable
private data class AccountTestPrecheckReq(
    val provider: String,
    val id: Long? = null,
    val fields: Map<String, String>? = null,
)

@Serializable
private data class RecordReq(
    val zone: String,
    val sub: String,
    val type: String,
    val value: String,
    val ttl: Int = 600,
    val priority: Int = 0,
    val weight: Int = 0,
    val port: Int = 0,
)

object DnsApi {
    suspend fun providers(c: PanelClient): List<DnsProvider> =
        c.request<List<DnsProvider>>("GET", "/api/dns/providers") ?: emptyList()

    suspend fun accounts(c: PanelClient): List<DnsAccount> =
        c.request<List<DnsAccount>>("GET", "/api/dns/accounts") ?: emptyList()

    suspend fun createAccount(c: PanelClient, name: String, provider: String, fields: Map<String, String>): DnsAccount? =
        c.request<DnsAccount>(
            "POST", "/api/dns/accounts",
            Http.json.encodeToString(AccountCreateReq(name = name, provider = provider, fields = fields)),
        )

    suspend fun updateAccount(c: PanelClient, id: Long, name: String? = null, fields: Map<String, String>? = null) {
        c.request<Unit>(
            "PUT", "/api/dns/accounts/$id",
            Http.json.encodeToString(AccountUpdateReq(name = name, fields = fields)),
        )
    }

    suspend fun deleteAccount(c: PanelClient, id: Long) {
        c.request<Unit>("DELETE", "/api/dns/accounts/$id")
    }

    suspend fun testAccountPrecheck(c: PanelClient, provider: String, id: Long? = null, fields: Map<String, String>? = null): DnsTestResult =
        c.request<DnsTestResult>(
            "POST", "/api/dns/accounts/test",
            Http.json.encodeToString(AccountTestPrecheckReq(provider = provider, id = id, fields = fields)),
        ) ?: DnsTestResult()

    suspend fun testSavedAccount(c: PanelClient, id: Long): DnsTestResult =
        c.request<DnsTestResult>("POST", "/api/dns/accounts/$id/test", "{}") ?: DnsTestResult()

    suspend fun zones(c: PanelClient, accountId: Long, refresh: Boolean = false): List<DnsZone> =
        c.request<List<DnsZone>>(
            "GET", "/api/dns/accounts/$accountId/zones",
            query = if (refresh) listOf("refresh" to "1") else emptyList(),
        ) ?: emptyList()

    suspend fun records(c: PanelClient, accountId: Long, zone: String, refresh: Boolean = false): List<DnsRecord> =
        c.request<List<DnsRecord>>(
            "GET", "/api/dns/accounts/$accountId/records",
            query = listOf("zone" to zone) + (if (refresh) listOf("refresh" to "1") else emptyList()),
        ) ?: emptyList()

    suspend fun createRecord(
        c: PanelClient,
        accountId: Long,
        zone: String,
        sub: String,
        type: String,
        value: String,
        ttl: Int = 600,
        priority: Int = 0,
        weight: Int = 0,
        port: Int = 0,
    ): DnsRecord? = c.request<DnsRecord>(
        "POST", "/api/dns/accounts/$accountId/records",
        Http.json.encodeToString(RecordReq(zone, sub, type, value, ttl, priority, weight, port)),
    )

    suspend fun updateRecord(
        c: PanelClient,
        accountId: Long,
        rid: String,
        zone: String,
        sub: String,
        type: String,
        value: String,
        ttl: Int = 600,
        priority: Int = 0,
        weight: Int = 0,
        port: Int = 0,
    ): DnsRecord? = c.request<DnsRecord>(
        "PUT", "/api/dns/accounts/$accountId/records/${encodePathSegment(rid)}",
        Http.json.encodeToString(RecordReq(zone, sub, type, value, ttl, priority, weight, port)),
    )

    suspend fun deleteRecord(c: PanelClient, accountId: Long, rid: String, zone: String) {
        c.request<Unit>(
            "DELETE", "/api/dns/accounts/$accountId/records/${encodePathSegment(rid)}",
            query = listOf("zone" to zone),
        )
    }

    suspend fun logsPage(
        c: PanelClient,
        limit: Int = 20,
        offset: Int = 0,
        status: String = "",
        action: String = "",
        keyword: String = "",
    ): DnsLogPage = c.request<DnsLogPage>(
        "GET", "/api/dns/logs/page",
        query = listOf(
            "limit" to limit.toString(),
            "offset" to offset.toString(),
            "status" to status,
            "action" to action,
            "keyword" to keyword,
        ),
    ) ?: DnsLogPage(limit = limit, offset = offset)

    suspend fun logsStats(c: PanelClient): DnsLogStats =
        c.request<DnsLogStats>("GET", "/api/dns/logs/stats") ?: DnsLogStats()
}
