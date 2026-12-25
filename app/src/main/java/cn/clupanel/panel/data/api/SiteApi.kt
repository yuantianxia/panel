package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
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

/** 网站详情完整模型：包含 Models.kt 的 Site 未覆盖的 ssl/web_server/locations/antimap/real_ip 等字段。 */
@Serializable
data class SiteDetail(
    val id: Long = 0,
    val name: String = "",
    val web_server: String = "",
    val type: String = "",
    val root: String = "",
    val php_socket: String = "",
    val upstream: String = "",
    val locations: String = "",
    val domains: String = "",
    val ssl_cert: String = "",
    val ssl_key: String = "",
    val sub_type: String = "",
    val force_https: Boolean = false,
    val dns_account_id: Long = 0,
    val access_mode: String = "",
    val enabled: Boolean = false,
    val system: Boolean = false,
    val antimap: Boolean = false,
    val real_ip_header: String = "",
    val real_ip_from: String = "",
    val source_file: String = "",
) {
    fun toSite(): Site = Site(
        id = id, name = name, type = type, root = root, upstream = upstream,
        domains = domains, php_socket = php_socket, sub_type = sub_type,
        force_https = force_https, enabled = enabled, system = system,
    )
}

/** 与 decodeSitesJsonArray 同口径解包 {"site": {...}} 或扁平数组，输出完整详情模型。 */
internal fun decodeSiteDetailsJsonArray(arr: JsonArray): List<SiteDetail> = arr.mapNotNull { el ->
    val obj = el as? JsonObject ?: return@mapNotNull null
    val payload = (obj["site"] as? JsonObject) ?: obj
    if (!payload.containsKey("id") && !payload.containsKey("name")) return@mapNotNull null
    runCatching { Http.json.decodeFromJsonElement(SiteDetail.serializer(), payload) }.getOrNull()
}.filter { it.id != 0L || it.name.isNotBlank() }

@Serializable
data class SiteCreateReq(
    val name: String,
    val web_server: String = "",
    val type: String,
    val root: String = "",
    val php_socket: String = "",
    val upstream: String = "",
    val locations: String = "",
    val domains: String,
    val ssl_cert: String = "",
    val ssl_key: String = "",
    val sub_type: String = "",
    val force_https: Boolean = false,
    val dns_account_id: Long = 0,
    val access_mode: String = "",
    val antimap: Boolean = false,
    val real_ip_header: String = "",
    val real_ip_from: String = "",
)

/** PUT 更新白名单：type/root/php_socket/upstream/locations/domains/ssl_cert/ssl_key/force_https/dns_account_id/access_mode。
 *  注意后端会整体覆盖 Domains/SSLCert/SSLKey/DnsAccountID，调用方需回填站点原值避免被清空。 */
@Serializable
data class SiteUpdateReq(
    val type: String,
    val root: String = "",
    val php_socket: String = "",
    val upstream: String = "",
    val locations: String = "",
    val domains: String,
    val ssl_cert: String = "",
    val ssl_key: String = "",
    val force_https: Boolean = false,
    val dns_account_id: Long = 0,
    val access_mode: String = "",
)

@Serializable
data class DeleteSiteResult(
    val warn: String = "",
    val cdn_errors: List<String>? = null,
    val dns_errors: List<String>? = null,
)

@Serializable
data class ApplyCertResultItem(
    val site_id: Long = 0,
    val site: String = "",
    val ok: Boolean = false,
    val error: String = "",
)

@Serializable
data class ApplyCertResult(
    val cert: String = "",
    val results: List<ApplyCertResultItem> = emptyList(),
)

@Serializable
data class SiteBackupCreated(
    val file: String = "",
    val size: Long = 0,
    val warning: String = "",
)

@Serializable
data class SiteBackupItem(
    val file: String = "",
    val size: Long = 0,
    val time: String = "",
    val site: String = "",
)

@Serializable
data class SiteRestoreResult(
    val ok: Boolean = false,
    val message: String = "",
)

@Serializable
data class WebEngine(
    val name: String = "",
    val label: String = "",
    val family: String = "",
    val unit: String = "",
    val installed: Boolean = false,
    val version: String = "",
    val conf_dir: String = "",
    val conf_dir_ok: Boolean = false,
    val log_dir: String = "",
    val running: Boolean = false,
    val running_known: Boolean = false,
)

@Serializable
data class WebServersResp(
    val engines: List<WebEngine> = emptyList(),
    val default: String = "",
)

@Serializable
data class WebConfigFile(
    val file: String = "",
    val dir: String = "",
    val size: Long = 0,
    val time: String = "",
    val system: Boolean = false,
    val managed: Boolean = false,
)

@Serializable
data class WebConfigContent(
    val file: String = "",
    val dir: String = "",
    val engine: String = "",
    val content: String = "",
)

@Serializable
data class WebConfigSaveResult(
    val ok: Boolean = false,
    val pending_reload: Boolean = false,
)

@Serializable
data class RealIpResult(
    val real_ip_header: String = "",
    val real_ip_from: String = "",
)

@Serializable
private data class SiteActionReq(val action: String)

@Serializable
private data class ApplyCertReq(
    val site_id: Long,
    val cert_domain: String,
    val force_https: Boolean,
)

@Serializable
private data class ConfigSaveReq(
    val file: String,
    val dir: String,
    val content: String,
    val reload: Boolean,
)

@Serializable
private data class RealIpReq(val header: String, val from: String)

@Serializable
private data class AntimapResp(val antimap: Boolean = false)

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

    // ---- 站点完整模型与 CRUD ----

    suspend fun siteDetails(c: PanelClient): List<SiteDetail> {
        val arr = c.request<JsonArray>("GET", "/api/sites") ?: return emptyList()
        return decodeSiteDetailsJsonArray(arr)
    }

    suspend fun createSite(c: PanelClient, req: SiteCreateReq): SiteDetail =
        c.request<SiteDetail>("POST", "/api/sites", Http.json.encodeToString(req)) ?: SiteDetail()

    suspend fun updateSite(c: PanelClient, id: Long, req: SiteUpdateReq): SiteDetail =
        c.request<SiteDetail>("PUT", "/api/sites/$id", Http.json.encodeToString(req)) ?: SiteDetail()

    suspend fun deleteSite(c: PanelClient, id: Long, deleteFiles: Boolean): DeleteSiteResult =
        c.request<DeleteSiteResult>(
            "DELETE", "/api/sites/$id",
            query = listOf("files" to (if (deleteFiles) "1" else "0")),
        ) ?: DeleteSiteResult()

    suspend fun certs(c: PanelClient): List<CertInfo> =
        c.request<List<CertInfo>>("GET", "/api/certs") ?: emptyList()

    suspend fun applyCert(c: PanelClient, siteId: Long, certDomain: String, forceHttps: Boolean): ApplyCertResult {
        val body = Http.json.encodeToString(ApplyCertReq(siteId, certDomain, forceHttps))
        return c.request<ApplyCertResult>("POST", "/api/sites/apply-cert", body) ?: ApplyCertResult()
    }

    // ---- 站点备份与恢复 ----

    suspend fun createSiteBackup(c: PanelClient, siteId: Long): SiteBackupCreated =
        c.request<SiteBackupCreated>("POST", "/api/sites/$siteId/backup", "{}") ?: SiteBackupCreated()

    suspend fun siteBackups(c: PanelClient): List<SiteBackupItem> =
        c.request<List<SiteBackupItem>>("GET", "/api/sites/backups") ?: emptyList()

    /** 恢复已存在备份：file 以普通文本表单字段传递（后端 FormFile 失败后走 PostForm("file")）。 */
    suspend fun restoreSiteBackup(c: PanelClient, siteId: Long, backupFile: String): SiteRestoreResult {
        val body = okhttp3.MultipartBody.Builder()
            .setType(okhttp3.MultipartBody.FORM)
            .addFormDataPart("id", siteId.toString())
            .addFormDataPart("file", backupFile)
            .build()
        val raw = c.requestRaw("POST", "/api/sites/backups/restore", body)
        if (!raw.isSuccessful) {
            val msg = runCatching { Http.json.decodeFromString<Resp<Unit>>(raw.text).msg }.getOrNull()?.takeIf { it.isNotBlank() }
            if (raw.code == 401) throw UnauthorizedException(msg ?: "未登录或会话已过期")
            throw ApiException(raw.code, msg ?: "恢复失败 HTTP ${raw.code}")
        }
        val parsed = runCatching { Http.json.decodeFromString<Resp<SiteRestoreResult>>(raw.text) }
            .getOrElse { throw ApiException(-1, "恢复响应解析失败: ${it.message}") }
        if (parsed.code == 401) throw UnauthorizedException(parsed.msg ?: "未登录或会话已过期")
        if (parsed.code != 0) throw ApiException(parsed.code, parsed.msg ?: "恢复失败")
        return parsed.data ?: SiteRestoreResult()
    }

    suspend fun deleteSiteBackup(c: PanelClient, file: String) {
        c.request<Unit>("DELETE", "/api/sites/backups", query = listOf("file" to file))
    }

    // ---- Web 服务器多引擎 ----

    suspend fun webservers(c: PanelClient): WebServersResp =
        c.request<WebServersResp>("GET", "/api/sites/webservers") ?: WebServersResp()

    suspend fun webserverAction(c: PanelClient, name: String, action: String) {
        c.request<JsonObject>(
            "POST", "/api/sites/webservers/${encodePathSegment(name)}/action",
            Http.json.encodeToString(SiteActionReq(action)),
        )
    }

    suspend fun webserverConfigs(c: PanelClient, name: String): List<WebConfigFile> =
        c.request<List<WebConfigFile>>("GET", "/api/sites/webservers/${encodePathSegment(name)}/configs") ?: emptyList()

    suspend fun webserverConfig(c: PanelClient, name: String, file: String, dir: String): WebConfigContent =
        c.request<WebConfigContent>(
            "GET", "/api/sites/webservers/${encodePathSegment(name)}/config",
            query = listOf("file" to file, "dir" to dir),
        ) ?: WebConfigContent()

    suspend fun saveWebserverConfig(
        c: PanelClient,
        name: String,
        file: String,
        dir: String,
        content: String,
        reload: Boolean = true,
    ): WebConfigSaveResult {
        val body = Http.json.encodeToString(ConfigSaveReq(file, dir, content, reload))
        return c.request<WebConfigSaveResult>(
            "POST", "/api/sites/webservers/${encodePathSegment(name)}/config/save", body,
        ) ?: WebConfigSaveResult()
    }

    // ---- 反测绘与真实 IP ----

    suspend fun setAntimap(c: PanelClient, siteId: Long, deploy: Boolean): Boolean {
        val path = "/api/sites/$siteId/antimap/" + (if (deploy) "deploy" else "remove")
        val resp = c.request<AntimapResp>("POST", path, "{}")
        return resp?.antimap ?: deploy
    }

    suspend fun setRealIp(c: PanelClient, siteId: Long, header: String, from: String): RealIpResult {
        val body = Http.json.encodeToString(RealIpReq(header, from))
        return c.request<RealIpResult>("POST", "/api/sites/$siteId/realip", body) ?: RealIpResult()
    }
}
