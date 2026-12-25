package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.CloudSgResult
import cn.clupanel.panel.data.api.VulnCloudApi
import cn.clupanel.panel.data.api.VulnFinding
import cn.clupanel.panel.data.api.VulnScan
import cn.clupanel.panel.data.api.VulnStatusResp
import cn.clupanel.panel.data.api.VulnSummaryResp
import cn.clupanel.panel.data.clientFor

open class VulnCloudRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun vulnSummary(server: ServerInfo): VulnSummaryResp =
        VulnCloudApi.vulnSummary(clientFactory(server))

    open suspend fun vulnStatus(server: ServerInfo): VulnStatusResp =
        VulnCloudApi.vulnStatus(clientFactory(server))

    open suspend fun vulnFindings(
        server: ServerInfo,
        scanId: Long? = null,
        severity: String? = null,
        ignored: Boolean = false,
    ): List<VulnFinding> = VulnCloudApi.vulnFindings(clientFactory(server), scanId, severity, ignored).rows

    open suspend fun vulnHistory(server: ServerInfo): List<VulnScan> =
        VulnCloudApi.vulnHistory(clientFactory(server))

    open suspend fun vulnRun(server: ServerInfo): Long =
        VulnCloudApi.vulnRun(clientFactory(server)).scan_id

    open suspend fun vulnIgnore(server: ServerInfo, id: Long, ignored: Boolean): Boolean =
        VulnCloudApi.vulnIgnore(clientFactory(server), id, ignored)

    open suspend fun cloudSgList(server: ServerInfo, node: String = "", refresh: Boolean = false): CloudSgResult =
        VulnCloudApi.cloudSgList(clientFactory(server), node, refresh)

    open suspend fun cloudSgCreateRule(
        server: ServerInfo,
        node: String,
        groupId: String,
        protocol: String,
        port: String,
        source: String,
        description: String,
    ) = VulnCloudApi.cloudSgCreateRule(clientFactory(server), node, groupId, protocol, port, source, description)

    open suspend fun cloudSgDeleteRule(server: ServerInfo, node: String, ref: String) =
        VulnCloudApi.cloudSgDeleteRule(clientFactory(server), node, ref)
}
