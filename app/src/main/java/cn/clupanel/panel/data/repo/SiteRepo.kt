package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.Site
import cn.clupanel.panel.data.api.SiteApi
import cn.clupanel.panel.data.clientFor

open class SiteRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun sites(server: ServerInfo): List<Site> = SiteApi.sites(clientFactory(server))

    open suspend fun toggleSite(server: ServerInfo, id: Long) = SiteApi.toggleSite(clientFactory(server), id)

    open suspend fun siteLog(server: ServerInfo, id: Long, lines: Int = 100, type: String = "access"): String =
        SiteApi.siteLog(clientFactory(server), id, lines, type)
}
