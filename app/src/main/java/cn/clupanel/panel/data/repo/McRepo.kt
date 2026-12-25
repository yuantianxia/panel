package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.McApi
import cn.clupanel.panel.data.api.McConsoleSnapshot
import cn.clupanel.panel.data.api.McCreateResp
import cn.clupanel.panel.data.api.McDeleteResp
import cn.clupanel.panel.data.api.McFirewallResp
import cn.clupanel.panel.data.api.McJava
import cn.clupanel.panel.data.api.McMeta
import cn.clupanel.panel.data.api.McServerItem
import cn.clupanel.panel.data.api.McTask
import cn.clupanel.panel.data.api.McVersion
import cn.clupanel.panel.data.clientFor
import kotlinx.serialization.json.JsonObject

open class McRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun list(server: ServerInfo): List<McServerItem> =
        McApi.list(clientFactory(server))

    open suspend fun meta(server: ServerInfo): McMeta =
        McApi.meta(clientFactory(server))

    open suspend fun versions(server: ServerInfo, core: String, source: String = "bmclapi"): Pair<List<McVersion>, Int> {
        val r = McApi.versions(clientFactory(server), core, source)
        return r.versions to r.java
    }

    open suspend fun javas(server: ServerInfo): List<McJava> =
        McApi.javas(clientFactory(server))

    open suspend fun tasks(server: ServerInfo): List<McTask> =
        McApi.tasks(clientFactory(server))

    open suspend fun console(server: ServerInfo, id: Long): McConsoleSnapshot =
        McApi.console(clientFactory(server), id)

    open suspend fun create(
        server: ServerInfo,
        name: String,
        core: String,
        mcVersion: String,
        coreVersion: String = "",
        port: Int,
        source: String,
        javaMajor: Int,
        minMem: Int,
        maxMem: Int,
        jvmOpts: String = "",
        seed: String = "",
        offlineMode: Boolean,
        autoRestart: Boolean,
        autoStart: Boolean = false,
        openFirewall: Boolean,
        notes: String = "",
    ): McCreateResp = McApi.create(
        c = clientFactory(server),
        name = name,
        core = core,
        mcVersion = mcVersion,
        coreVersion = coreVersion,
        port = port,
        source = source,
        javaMajor = javaMajor,
        minMem = minMem,
        maxMem = maxMem,
        jvmOpts = jvmOpts,
        seed = seed,
        offlineMode = offlineMode,
        autoRestart = autoRestart,
        autoStart = autoStart,
        openFirewall = openFirewall,
        notes = notes,
    )

    open suspend fun lifecycle(server: ServerInfo, id: Long, action: String): String? =
        McApi.lifecycle(clientFactory(server), id, action)

    open suspend fun delete(server: ServerInfo, id: Long, purge: Boolean): McDeleteResp =
        McApi.delete(clientFactory(server), id, purge)

    open suspend fun firewall(server: ServerInfo, id: Long): McFirewallResp =
        McApi.firewall(clientFactory(server), id)

    open suspend fun backupTask(server: ServerInfo, id: Long, spec: String, keep: Int, remote: Boolean): JsonObject? =
        McApi.backupTask(clientFactory(server), id, spec, keep, remote)
}
