package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.DockerContainer
import cn.clupanel.panel.data.DockerImage
import cn.clupanel.panel.data.DockerOverview
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.DockerApi
import cn.clupanel.panel.data.clientFor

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
}
