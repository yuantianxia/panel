package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okio.BufferedSink
import okio.source
import java.io.InputStream
import java.io.OutputStream
import java.util.concurrent.TimeUnit

@Serializable
private data class PasswordChangeReq(val old: String, val new: String)

@Serializable
private data class McpGenReq(val mode: String = "full", val scopes: List<String> = emptyList(), val readonly: Boolean = false)

@Serializable
private data class BrandNameReq(val name: String)

@Serializable
private data class TwoFAEnableReq(val secret: String, val code: String)

@Serializable
private data class TwoFADisableReq(val password: String)

@Serializable
private data class TlsApplyReq(
    val mode: String,
    val ca_cert: String = "",
    val ca_key: String = "",
    val cert_pem: String = "",
    val key_pem: String = "",
    val extra_ips: List<String> = emptyList(),
    val extra_dns: List<String> = emptyList(),
    val acme_domain: String = "",
    val acme_email: String = "",
)

@Serializable
private data class UpgradeApplyReq(
    val binary_url: String = "",
    val urls: List<String> = emptyList(),
    val sha256: String = "",
    val encoding: String = "",
)

@Serializable
private data class UsernameReq(val username: String)

@Serializable
private data class ApiTokenPermReq(val mode: String, val scopes: List<String>, val readonly: Boolean)

// ---- 新增设置模块 DTO（不改动 Models.kt） ----

@Serializable
data class AcmeIpInfo(val supported: Boolean = false, val reason: String = "")

@Serializable
data class AcmeManagedInfo(
    val domain: String = "",
    val not_after: String = "",
    val days_left: Int = 0,
    val auto_renew: Boolean = false,
)

@Serializable
data class TlsRollbackPoint(val id: String = "", val time: String = "")

@Serializable
data class TlsStatusInfo(
    val tls: Boolean = false,
    val listen: String = "",
    val has_cert: Boolean = false,
    val has_ca: Boolean = false,
    val ca_source: String = "",
    val acme_ip: AcmeIpInfo? = null,
    val rollback_available: Boolean = false,
    val rollback_points: List<TlsRollbackPoint> = emptyList(),
    val acme_managed: AcmeManagedInfo? = null,
    val cert_path: String = "",
    val key_path: String = "",
    val cert_source: String = "",
    val cert_subject: String = "",
    val cert_not_after: String = "",
)

@Serializable
data class TlsApplyResp(val ok: Boolean = false, val restarting: Boolean = false, val mode: String = "")

@Serializable
data class UpgradeCheckResp(
    val configured: Boolean = false,
    val reachable: Boolean = false,
    val current: String = "",
    val remote: String = "",
    val arch: String = "",
    val binary_url: String = "",
    val urls: List<String> = emptyList(),
    val sha256: String = "",
    val encoding: String = "",
    val notes: String = "",
    val has_update: Boolean = false,
    val err: String = "",
)

@Serializable
data class UpgradeApplyResp(val ok: Boolean = false, val started: Boolean = false)

@Serializable
data class UpgradeProgressInfo(
    val running: Boolean = false,
    val stage: String = "",
    val percent: Int = 0,
    val downloaded: Long = 0,
    val total: Long = 0,
    val message: String = "",
    val err: String = "",
)

@Serializable
data class PanelRestoreResp(
    val status: String = "",
    val task: String = "",
    val message: String = "",
    val rollback: String = "",
)

@Serializable
data class PanelRestoreStatusInfo(
    val task: String = "",
    val status: String = "",
    val phase: String = "",
    val manual: Boolean = false,
)

@Serializable
private data class ProfileResp(val username: String = "")

@Serializable
data class SessionPolicyInfo(val offline_minutes: Int = 0, val not_login_minutes: Int = 0)

@Serializable
data class ApiTokenInfo(
    val enabled: Boolean = false,
    val token: String = "",
    val hashed: Boolean = false,
    val mode: String = "full",
    val scopes: List<String> = emptyList(),
    val readonly: Boolean = false,
    val scopes_known: List<String> = emptyList(),
)

object SettingApi {
    /** 修改密码：后端 Go 结构体字段 Old/New（无 tag），JSON 键 old/new 大小写不敏感匹配。 */
    suspend fun changePassword(c: PanelClient, oldPassword: String, newPassword: String) {
        c.request<Unit>("POST", "/api/setting/password", Http.json.encodeToString(PasswordChangeReq(oldPassword, newPassword)))
    }

    suspend fun mcpTokenStatus(c: PanelClient): McpTokenState {
        val obj = c.request<JsonObject>("GET", "/api/mcp/token") ?: return McpTokenState()
        val enEl = obj["enabled"] as? JsonPrimitive
        val enabled = enEl?.let { it.booleanOrNull ?: (it.content == "true") } ?: false
        val token = (obj["token"] as? JsonPrimitive)?.content.orEmpty()
        return McpTokenState(enabled, token)
    }

    suspend fun mcpTokenGenerate(c: PanelClient): String {
        val obj = c.request<JsonObject>("POST", "/api/mcp/token", Http.json.encodeToString(McpGenReq()))
        return (obj?.get("token") as? JsonPrimitive)?.content.orEmpty()
    }

    suspend fun mcpTokenDisable(c: PanelClient) {
        c.request<Unit>("DELETE", "/api/mcp/token")
    }

    suspend fun panelInfo(c: PanelClient): PanelInfo =
        c.request<PanelInfo>("GET", "/api/setting/info") ?: PanelInfo()

    suspend fun brandInfo(c: PanelClient): BrandInfo =
        c.request<BrandInfo>("GET", "/api/setting/brand") ?: BrandInfo()

    suspend fun setBrandName(c: PanelClient, name: String): BrandInfo? =
        c.request<BrandInfo>("POST", "/api/setting/name", Http.json.encodeToString(BrandNameReq(name)))

    suspend fun appConfig(c: PanelClient): AppCfg =
        c.request<AppCfg>("GET", "/api/setting/app-config") ?: AppCfg()

    suspend fun twoFAStatus(c: PanelClient): TwoFAStatus =
        c.request<TwoFAStatus>("GET", "/api/setting/2fa/status") ?: TwoFAStatus()

    suspend fun twoFASetup(c: PanelClient): TwoFASetup =
        c.request<TwoFASetup>("POST", "/api/setting/2fa/setup", "{}") ?: TwoFASetup()

    suspend fun twoFAEnable(c: PanelClient, secret: String, code: String) {
        c.request<Unit>("POST", "/api/setting/2fa/enable", Http.json.encodeToString(TwoFAEnableReq(secret, code)))
    }

    suspend fun twoFADisable(c: PanelClient, password: String) {
        c.request<Unit>("POST", "/api/setting/2fa/disable", Http.json.encodeToString(TwoFADisableReq(password)))
    }

    /** 终端主机收藏：后端 term.RegisterHosts 挂载在 /term/hosts（与旧代码一致，已核实）。 */
    suspend fun termHosts(c: PanelClient): List<TermHost> =
        c.request<List<TermHost>>("GET", "/api/term/hosts") ?: emptyList()

    suspend fun checkUpdate(c: PanelClient, currentVersion: String = BuildVersion.CURRENT): UpdateInfo =
        c.request<UpdateInfo>(
            "GET", "/api/app/check-update",
            query = listOf("platform" to "android", "v" to currentVersion),
        ) ?: UpdateInfo()

    // ---- 面板 HTTPS / TLS ----

    suspend fun tlsStatus(c: PanelClient): TlsStatusInfo =
        c.request<TlsStatusInfo>("GET", "/api/setting/tls/status") ?: TlsStatusInfo()

    suspend fun tlsApply(
        c: PanelClient,
        mode: String,
        caCert: String = "",
        caKey: String = "",
        certPem: String = "",
        keyPem: String = "",
        extraIps: List<String> = emptyList(),
        extraDns: List<String> = emptyList(),
        acmeDomain: String = "",
        acmeEmail: String = "",
    ): TlsApplyResp = c.request<TlsApplyResp>(
        "POST", "/api/setting/tls/apply",
        Http.json.encodeToString(
            TlsApplyReq(
                mode = mode,
                ca_cert = caCert,
                ca_key = caKey,
                cert_pem = certPem,
                key_pem = keyPem,
                extra_ips = extraIps,
                extra_dns = extraDns,
                acme_domain = acmeDomain,
                acme_email = acmeEmail,
            ),
        ),
    ) ?: TlsApplyResp(mode = mode)

    // ---- 面板在线自升级 ----

    suspend fun upgradeCheck(c: PanelClient): UpgradeCheckResp =
        c.request<UpgradeCheckResp>("POST", "/api/setting/upgrade/check", "{}") ?: UpgradeCheckResp()

    suspend fun upgradeApply(
        c: PanelClient,
        urls: List<String>,
        sha256: String,
        encoding: String,
        binaryUrl: String = urls.firstOrNull().orEmpty(),
    ): UpgradeApplyResp {
        val cleanUrls = urls.map { it.trim() }.filter { it.isNotEmpty() }
        val effectiveBinary = binaryUrl.trim().ifEmpty { cleanUrls.firstOrNull().orEmpty() }
        if (cleanUrls.isEmpty() && effectiveBinary.isEmpty()) throw ApiException(400, "缺少升级包下载地址")
        if (sha256.isBlank()) throw ApiException(400, "缺少 SHA256 校验和，拒绝升级")
        val allUrls = cleanUrls.ifEmpty { listOf(effectiveBinary) }
        if (allUrls.any { !it.startsWith("https://", ignoreCase = true) }) {
            throw ApiException(400, "升级包下载地址必须全部以 https:// 开头")
        }
        return c.request<UpgradeApplyResp>(
            "POST", "/api/setting/upgrade/apply",
            Http.json.encodeToString(
                UpgradeApplyReq(
                    binary_url = effectiveBinary.ifEmpty { allUrls.first() },
                    urls = allUrls,
                    sha256 = sha256.trim(),
                    encoding = encoding,
                ),
            ),
        ) ?: UpgradeApplyResp()
    }

    suspend fun upgradeProgress(c: PanelClient): UpgradeProgressInfo =
        c.request<UpgradeProgressInfo>("GET", "/api/setting/upgrade/progress") ?: UpgradeProgressInfo()

    /** 面板重启等待期间的短超时探活：不抛业务异常，未就绪返回 null。 */
    suspend fun probePanelInfo(server: ServerInfo): PanelInfo? = withContext(Dispatchers.IO) {
        runCatching {
            val client = Http.clientFor(server, ServerStore.token(server.host)).newBuilder()
                .connectTimeout(3, TimeUnit.SECONDS)
                .readTimeout(4, TimeUnit.SECONDS)
                .build()
            val req = Request.Builder()
                .url(server.host.trimEnd('/') + "/api/setting/info")
                .get()
                .build()
            client.newCall(req).execute().use { r ->
                if (!r.isSuccessful) return@use null
                val text = r.body?.string().orEmpty()
                val parsed = runCatching { Http.json.decodeFromString<Resp<PanelInfo>>(text) }.getOrNull()
                if (parsed != null && parsed.code == 0) parsed.data else null
            }
        }.getOrNull()
    }

    // ---- 面板数据备份 / 恢复 / 回滚 ----

    /** 导出面板备份 zip（流式写输出流，不整包读入内存）。返回写入字节数。 */
    suspend fun panelBackupTo(c: PanelClient, server: ServerInfo, out: OutputStream): Long = withContext(Dispatchers.IO) {
        // 后端 panelBackup 不读取 body，POST JSON {} 与无 body 均可；streamRaw 不支持带 body POST，故直接走同一 TOFU OkHttpClient。
        val client = Http.clientFor(server, ServerStore.token(server.host))
        val req = Request.Builder()
            .url(server.host.trimEnd('/') + "/api/setting/panel-backup")
            .post("{}".toRequestBody("application/json; charset=utf-8".toMediaType()))
            .build()
        client.newCall(req).execute().use { r ->
            val body = r.body ?: throw ApiException(-1, "备份接口返回空响应")
            val contentType = body.contentType()?.toString().orEmpty()
            if (!r.isSuccessful || contentType.contains("json", ignoreCase = true)) {
                val text = body.string()
                val parsed = runCatching { Http.json.decodeFromString<Resp<JsonObject>>(text) }.getOrNull()
                val msg = parsed?.msg?.takeIf { it.isNotBlank() } ?: "备份导出失败 HTTP ${r.code}"
                if (r.code == 401 || parsed?.code == 401) throw UnauthorizedException(msg)
                throw ApiException(parsed?.code ?: r.code, msg)
            }
            val src = body.byteStream()
            src.use { input ->
                val buf = ByteArray(64 * 1024)
                var total = 0L
                while (true) {
                    val n = input.read(buf)
                    if (n < 0) break
                    out.write(buf, 0, n)
                    total += n
                }
                out.flush()
                total
            }
        }
    }

    /** multipart 上传备份包恢复：字段 file + 可重复 items（db/config/certs），流式读取避免 OOM。 */
    suspend fun panelRestore(
        c: PanelClient,
        fileName: String,
        size: Long,
        opener: () -> InputStream,
        items: List<String>,
    ): PanelRestoreResp {
        val fileBody = object : RequestBody() {
            override fun contentType() = "application/zip".toMediaType()
            override fun contentLength(): Long = size
            override fun writeTo(sink: BufferedSink) {
                opener().use { input -> sink.writeAll(input.source()) }
            }
        }
        val mb = MultipartBody.Builder().setType(MultipartBody.FORM)
            .addFormDataPart("file", fileName.ifBlank { "panel-backup.zip" }, fileBody)
        items.forEach { mb.addFormDataPart("items", it) }
        val raw = c.requestRaw("POST", "/api/setting/panel-restore", mb.build())
        val parsed = runCatching { Http.json.decodeFromString<Resp<PanelRestoreResp>>(raw.text) }.getOrNull()
        if (!raw.isSuccessful) {
            val msg = parsed?.msg?.takeIf { it.isNotBlank() }
                ?: if (raw.code == 413) "备份包超过后端上传大小上限（64MiB）" else "恢复请求失败 HTTP ${raw.code}"
            if (raw.code == 401 || parsed?.code == 401) throw UnauthorizedException(msg)
            throw ApiException(parsed?.code ?: raw.code, msg)
        }
        if (parsed == null) throw ApiException(-1, "恢复响应解析失败")
        if (parsed.code == 401) throw UnauthorizedException(parsed.msg ?: "未登录或会话已过期")
        if (parsed.code != 0) throw ApiException(parsed.code, parsed.msg ?: "恢复请求失败")
        return parsed.data ?: PanelRestoreResp()
    }

    suspend fun panelRestoreStatus(c: PanelClient, task: String): PanelRestoreStatusInfo {
        if (!Regex("^task-[0-9]+$").matches(task)) throw ApiException(400, "恢复任务编号无效")
        return c.request<PanelRestoreStatusInfo>("GET", "/api/setting/panel-restore/status/$task")
            ?: PanelRestoreStatusInfo(task = task)
    }

    suspend fun panelRestoreRollback(c: PanelClient): PanelRestoreResp =
        c.request<PanelRestoreResp>("POST", "/api/setting/panel-restore/rollback", "{}") ?: PanelRestoreResp()

    // ---- 修改当前用户名 ----

    suspend fun changeUsername(c: PanelClient, username: String): String =
        c.request<ProfileResp>("POST", "/api/setting/profile", Http.json.encodeToString(UsernameReq(username.trim())))
            ?.username ?: username.trim()

    // ---- 会话自动踢出策略 ----

    suspend fun sessionPolicy(c: PanelClient): SessionPolicyInfo =
        c.request<SessionPolicyInfo>("GET", "/api/auth/session-policy") ?: SessionPolicyInfo()

    suspend fun setSessionPolicy(c: PanelClient, offlineMinutes: Int, notLoginMinutes: Int): SessionPolicyInfo =
        c.request<SessionPolicyInfo>(
            "PUT", "/api/auth/session-policy",
            Http.json.encodeToString(SessionPolicyInfo(offlineMinutes, notLoginMinutes)),
        ) ?: SessionPolicyInfo(offlineMinutes, notLoginMinutes)

    // ---- 开放 API Token（与 MCP Token 独立） ----

    suspend fun apiTokenStatus(c: PanelClient): ApiTokenInfo =
        c.request<ApiTokenInfo>("GET", "/api/setting/api-token") ?: ApiTokenInfo()

    suspend fun apiTokenGenerate(c: PanelClient, mode: String, scopes: List<String>, readonly: Boolean): ApiTokenInfo =
        c.request<ApiTokenInfo>(
            "POST", "/api/setting/api-token",
            Http.json.encodeToString(ApiTokenPermReq(mode, if (mode == "custom") scopes else emptyList(), readonly)),
        ) ?: ApiTokenInfo()

    suspend fun apiTokenUpdatePerm(c: PanelClient, mode: String, scopes: List<String>, readonly: Boolean): ApiTokenInfo =
        c.request<ApiTokenInfo>(
            "PUT", "/api/setting/api-token",
            Http.json.encodeToString(ApiTokenPermReq(mode, if (mode == "custom") scopes else emptyList(), readonly)),
        ) ?: ApiTokenInfo()

    suspend fun apiTokenDisable(c: PanelClient) {
        c.request<JsonObject>("DELETE", "/api/setting/api-token")
    }

    // ---- APP 分发配置写入（admin） ----

    suspend fun setAppConfig(c: PanelClient, cfg: AppCfg) {
        c.request<JsonObject>("POST", "/api/setting/app-config", Http.json.encodeToString(AppCfg.serializer(), cfg))
    }
}
