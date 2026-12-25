package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.DockerContainer
import cn.clupanel.panel.data.DockerImage
import cn.clupanel.panel.data.DockerOverview
import cn.clupanel.panel.data.DockerStatus
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.DockerApi
import cn.clupanel.panel.data.api.DockerComposeDeployResult
import cn.clupanel.panel.data.api.DockerComposeFile
import cn.clupanel.panel.data.api.DockerComposeProject
import cn.clupanel.panel.data.api.DockerComposeUpgradeResult
import cn.clupanel.panel.data.api.DockerContainerDetail
import cn.clupanel.panel.data.api.DockerListResult
import cn.clupanel.panel.data.api.DockerMount
import cn.clupanel.panel.data.api.DockerNetworkInfo
import cn.clupanel.panel.data.api.DockerNetworkMember
import cn.clupanel.panel.data.api.DockerReverseProxyPreview
import cn.clupanel.panel.data.api.DockerReverseProxyResult
import cn.clupanel.panel.data.api.DockerSearchItem
import cn.clupanel.panel.data.api.DockerUpgradeHistoryItem
import cn.clupanel.panel.data.api.DockerVolumeDetail
import cn.clupanel.panel.data.api.DockerVolumeInfo
import cn.clupanel.panel.data.clientFor
import kotlinx.serialization.json.JsonObject

open class DockerRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun overview(server: ServerInfo): DockerOverview = DockerApi.overview(clientFactory(server))

    open suspend fun containers(server: ServerInfo): List<DockerContainer> = DockerApi.containers(clientFactory(server))

    open suspend fun containerAction(server: ServerInfo, name: String, action: String, force: Boolean = false) =
        DockerApi.containerAction(clientFactory(server), name, action, force)

    open suspend fun logs(server: ServerInfo, name: String, tail: Int = 200): String =
        DockerApi.logs(clientFactory(server), name, tail)

    open suspend fun images(server: ServerInfo): List<DockerImage> = DockerApi.images(clientFactory(server))

    open suspend fun pull(server: ServerInfo, image: String): Pair<Boolean, String> = DockerApi.pull(clientFactory(server), image)

    open suspend fun prune(server: ServerInfo): String = DockerApi.prune(clientFactory(server))

    // ---- 运行状态 / 搜索 ----

    open suspend fun status(server: ServerInfo): DockerStatus = DockerApi.status(clientFactory(server))

    open suspend fun search(server: ServerInfo, term: String): List<DockerSearchItem> =
        DockerApi.search(clientFactory(server), term)

    // ---- 容器详情 / 统计 / 挂载 / 反代 ----

    open suspend fun containerDetail(server: ServerInfo, name: String): DockerContainerDetail =
        DockerApi.containerDetail(clientFactory(server), name)

    open suspend fun containerStats(server: ServerInfo, name: String): JsonObject =
        DockerApi.containerStats(clientFactory(server), name)

    open suspend fun containerMounts(server: ServerInfo, name: String): List<DockerMount> =
        DockerApi.containerMounts(clientFactory(server), name)

    open suspend fun reverseProxyPreview(server: ServerInfo, name: String): DockerReverseProxyPreview =
        DockerApi.reverseProxyPreview(clientFactory(server), name)

    open suspend fun reverseProxy(server: ServerInfo, name: String, domain: String, port: Int?): DockerReverseProxyResult =
        DockerApi.reverseProxy(clientFactory(server), name, domain, port)

    // ---- 网络 ----

    open suspend fun networks(server: ServerInfo): DockerListResult<DockerNetworkInfo> =
        DockerApi.networks(clientFactory(server))

    open suspend fun createNetwork(server: ServerInfo, name: String, driver: String = "bridge") =
        DockerApi.createNetwork(clientFactory(server), name, driver)

    open suspend fun deleteNetwork(server: ServerInfo, name: String) =
        DockerApi.deleteNetwork(clientFactory(server), name)

    open suspend fun networkMembers(server: ServerInfo, name: String): List<DockerNetworkMember> =
        DockerApi.networkMembers(clientFactory(server), name)

    // ---- 存储卷 ----

    open suspend fun volumes(server: ServerInfo): DockerListResult<DockerVolumeInfo> =
        DockerApi.volumes(clientFactory(server))

    open suspend fun volumeDetail(server: ServerInfo, name: String): DockerVolumeDetail =
        DockerApi.volumeDetail(clientFactory(server), name)

    open suspend fun deleteVolume(server: ServerInfo, name: String) =
        DockerApi.deleteVolume(clientFactory(server), name)

    // ---- Compose 编排 ----

    open suspend fun composeProjects(server: ServerInfo): List<DockerComposeProject> =
        DockerApi.composeProjects(clientFactory(server))

    open suspend fun composeGet(server: ServerInfo, name: String): DockerComposeFile =
        DockerApi.composeGet(clientFactory(server), name)

    open suspend fun composeSave(server: ServerInfo, name: String, content: String) =
        DockerApi.composeSave(clientFactory(server), name, content)

    open suspend fun composeUpgrade(server: ServerInfo, name: String): DockerComposeUpgradeResult =
        DockerApi.composeUpgrade(clientFactory(server), name)

    open suspend fun composeHistory(server: ServerInfo, name: String): List<DockerUpgradeHistoryItem> =
        DockerApi.composeHistory(clientFactory(server), name)

    open suspend fun composeDeploy(
        server: ServerInfo,
        name: String,
        content: String,
        cpuLimit: String = "",
        memLimit: String = "",
    ): DockerComposeDeployResult =
        DockerApi.composeDeploy(clientFactory(server), name, content, cpuLimit, memLimit)
}
