package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.PanelClient
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString

@Serializable
data class TunnelInst(
    val id: String = "",
    val tool: String = "",
    val tool_name: String = "",
    val name: String = "",
    val source: String = "",
    val service: String = "",
    val restart_kind: String = "",
    val config_dir: String = "",
    val config_files: List<String> = emptyList(),
    val status: String = "",
    val manageable: Boolean = false,
    val read_only: Boolean = false,
    val note: String = "",
    val primary: Boolean = false,
)

@Serializable
data class TunnelScanResult(
    val items: List<TunnelInst> = emptyList(),
    val count: Int = 0,
    val scanned_at: Long = 0,
)

@Serializable
data class TunnelConfig(
    val file: String = "",
    val content: String = "",
    val read_only: Boolean = false,
)

@Serializable
data class TunnelConfigSaveResult(
    val ok: Boolean = false,
    val file: String = "",
    val restart: String = "",
)

@Serializable
data class TunnelRestartResult(
    val ok: Boolean = false,
    val status: String = "",
)

@Serializable
data class TunnelCheckResult(
    val ok: Boolean = false,
    val detail: String = "",
)

@Serializable
private data class TunnelConfigSaveReq(
    val id: String,
    val file: String,
    val content: String,
    val restart: Boolean,
)

@Serializable
private data class TunnelIdReq(val id: String)

object TunnelApi {
    suspend fun scan(c: PanelClient): TunnelScanResult =
        c.request<TunnelScanResult>("GET", "/api/apps/tunnel/scan") ?: TunnelScanResult()

    suspend fun config(c: PanelClient, id: String, file: String): TunnelConfig =
        c.request<TunnelConfig>(
            "GET", "/api/apps/tunnel/config",
            query = listOf("id" to id, "file" to file),
        ) ?: TunnelConfig(file = file)

    suspend fun saveConfig(c: PanelClient, id: String, file: String, content: String, restart: Boolean): TunnelConfigSaveResult =
        c.request<TunnelConfigSaveResult>(
            "POST", "/api/apps/tunnel/config",
            Http.json.encodeToString(TunnelConfigSaveReq(id = id, file = file, content = content, restart = restart)),
        ) ?: TunnelConfigSaveResult(ok = true, file = file)

    suspend fun restart(c: PanelClient, id: String): TunnelRestartResult =
        c.request<TunnelRestartResult>(
            "POST", "/api/apps/tunnel/restart",
            Http.json.encodeToString(TunnelIdReq(id)),
        ) ?: TunnelRestartResult(ok = true)

    suspend fun check(c: PanelClient, id: String): TunnelCheckResult =
        c.request<TunnelCheckResult>(
            "POST", "/api/apps/tunnel/retunnel/check",
            Http.json.encodeToString(TunnelIdReq(id)),
        ) ?: TunnelCheckResult(ok = false, detail = "无返回详情")
}
