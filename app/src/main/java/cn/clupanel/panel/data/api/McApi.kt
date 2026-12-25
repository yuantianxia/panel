package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.PanelClient
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject

@Serializable
data class McServer(
    val id: Long = 0,
    val name: String = "",
    val kind: String = "java",
    val core: String = "",
    val mc_version: String = "",
    val core_version: String = "",
    val port: Int = 25565,
    val dir: String = "",
    val jar_file: String = "",
    val java_major: Int = 0,
    val java_path: String = "",
    val min_mem: Int = 0,
    val max_mem: Int = 0,
    val jvm_opts: String = "",
    val seed: String = "",
    val offline_mode: Boolean = false,
    val auto_start: Boolean = false,
    val auto_restart: Boolean = false,
    val open_firewall: Boolean = false,
    val notes: String = "",
    val status: String = "stopped",
    val pid: Int = 0,
    val last_exit: String = "",
    val created_at: String = "",
    val updated_at: String = "",
)

@Serializable
data class McTask(
    val id: String = "",
    val server_id: Long = 0,
    val status: String = "",
    val step: String = "",
    val progress: Int = 0,
    val logs: List<String> = emptyList(),
    val err: String = "",
    val start_at: String = "",
)

@Serializable
data class McServerItem(
    val server: McServer = McServer(),
    val running: Boolean = false,
    val uptime: Long = 0,
    val pid: Int = 0,
    val task: McTask? = null,
)

@Serializable
data class McCore(
    val key: String = "",
    val name: String = "",
    val desc: String = "",
    val kind: String = "java",
    val default_port: Int = 25565,
    val min_mc: String? = null,
)

@Serializable
data class McSource(
    val id: String = "",
    val name: String = "",
)

@Serializable
data class McMeta(
    val cores: List<McCore> = emptyList(),
    val sources: List<McSource> = emptyList(),
    val root: String = "",
)

@Serializable
data class McVersion(
    val version: String = "",
    val label: String = "",
    val date: String = "",
)

@Serializable
data class McVersionsResp(
    val core: McCore? = null,
    val versions: List<McVersion> = emptyList(),
    val java: Int = 0,
)

@Serializable
data class McJava(
    val major: Int = 0,
    val version: String = "",
    val path: String = "",
    val origin: String = "",
)

@Serializable
data class McJavasResp(
    val javas: List<McJava> = emptyList(),
)

@Serializable
data class McConsoleSnapshot(
    val running: Boolean = false,
    val lines: List<String> = emptyList(),
)

@Serializable
data class McCreateResp(
    val server: McServer = McServer(),
    val task: String = "",
)

@Serializable
data class McStatusResp(
    val status: String = "",
)

@Serializable
data class McDeleteResp(
    val purged: Boolean = false,
    val msg: String? = null,
)

@Serializable
data class McFirewallResp(
    val tool: String = "",
    val ports: List<String> = emptyList(),
)

@Serializable
private data class McCreateReq(
    val name: String,
    val core: String,
    val mc_version: String,
    val core_version: String = "",
    val port: Int,
    val source: String,
    val java_major: Int,
    val min_mem: Int,
    val max_mem: Int,
    val jvm_opts: String = "",
    val seed: String = "",
    val offline_mode: Boolean,
    val eula: Boolean = true,
    val auto_restart: Boolean,
    val auto_start: Boolean,
    val open_firewall: Boolean,
    val notes: String = "",
)

@Serializable
private data class McBackupTaskReq(
    val spec: String,
    val keep: Int,
    val remote: Boolean,
)

object McApi {
    suspend fun list(c: PanelClient): List<McServerItem> =
        c.request<List<McServerItem>>("GET", "/api/mcservers") ?: emptyList()

    suspend fun meta(c: PanelClient): McMeta =
        c.request<McMeta>("GET", "/api/mcservers/meta") ?: McMeta()

    suspend fun versions(c: PanelClient, core: String, source: String = "bmclapi"): McVersionsResp =
        c.request<McVersionsResp>(
            "GET",
            "/api/mcservers/versions",
            query = listOf("core" to core, "source" to source),
        ) ?: McVersionsResp()

    suspend fun javas(c: PanelClient): List<McJava> =
        c.request<McJavasResp>("GET", "/api/mcservers/javas")?.javas ?: emptyList()

    suspend fun tasks(c: PanelClient): List<McTask> =
        c.request<List<McTask>>("GET", "/api/mcservers/tasks") ?: emptyList()

    suspend fun console(c: PanelClient, id: Long): McConsoleSnapshot =
        c.request<McConsoleSnapshot>("GET", "/api/mcservers/console/$id") ?: McConsoleSnapshot()

    suspend fun create(
        c: PanelClient,
        name: String,
        core: String,
        mcVersion: String,
        coreVersion: String,
        port: Int,
        source: String,
        javaMajor: Int,
        minMem: Int,
        maxMem: Int,
        jvmOpts: String,
        seed: String,
        offlineMode: Boolean,
        autoRestart: Boolean,
        autoStart: Boolean,
        openFirewall: Boolean,
        notes: String,
    ): McCreateResp {
        val body = McCreateReq(
            name = name,
            core = core,
            mc_version = mcVersion,
            core_version = coreVersion,
            port = port,
            source = source,
            java_major = javaMajor,
            min_mem = minMem,
            max_mem = maxMem,
            jvm_opts = jvmOpts,
            seed = seed,
            offline_mode = offlineMode,
            eula = true,
            auto_restart = autoRestart,
            auto_start = autoStart,
            open_firewall = openFirewall,
            notes = notes,
        )
        return c.request<McCreateResp>("POST", "/api/mcservers", Http.json.encodeToString(body))
            ?: McCreateResp()
    }

    suspend fun lifecycle(c: PanelClient, id: Long, action: String): String? =
        c.request<McStatusResp>("POST", "/api/mcservers/i/$id/$action", "{}")?.status

    suspend fun delete(c: PanelClient, id: Long, purge: Boolean): McDeleteResp =
        c.request<McDeleteResp>(
            "DELETE",
            "/api/mcservers/i/$id",
            query = listOf("purge" to (if (purge) "1" else "0")),
        ) ?: McDeleteResp()

    suspend fun firewall(c: PanelClient, id: Long): McFirewallResp =
        c.request<McFirewallResp>("POST", "/api/mcservers/i/$id/firewall", "{}") ?: McFirewallResp()

    suspend fun backupTask(c: PanelClient, id: Long, spec: String, keep: Int, remote: Boolean): JsonObject? {
        val body = Http.json.encodeToString(McBackupTaskReq(spec = spec, keep = keep, remote = remote))
        return c.request<JsonObject>("POST", "/api/mcservers/i/$id/backup-task", body)
    }
}
