package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.CertInfo
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.Site
import cn.clupanel.panel.data.api.ApplyCertResult
import cn.clupanel.panel.data.api.DeleteSiteResult
import cn.clupanel.panel.data.api.RealIpResult
import cn.clupanel.panel.data.api.SiteApi
import cn.clupanel.panel.data.api.SiteBackupCreated
import cn.clupanel.panel.data.api.SiteBackupItem
import cn.clupanel.panel.data.api.SiteCreateReq
import cn.clupanel.panel.data.api.SiteDetail
import cn.clupanel.panel.data.api.SiteRestoreResult
import cn.clupanel.panel.data.api.SiteUpdateReq
import cn.clupanel.panel.data.api.WebConfigContent
import cn.clupanel.panel.data.api.WebConfigFile
import cn.clupanel.panel.data.api.WebConfigSaveResult
import cn.clupanel.panel.data.api.WebServersResp
import cn.clupanel.panel.data.clientFor

open class SiteRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun sites(server: ServerInfo): List<Site> = SiteApi.sites(clientFactory(server))

    open suspend fun toggleSite(server: ServerInfo, id: Long) = SiteApi.toggleSite(clientFactory(server), id)

    open suspend fun siteLog(server: ServerInfo, id: Long, lines: Int = 100, type: String = "access"): String =
        SiteApi.siteLog(clientFactory(server), id, lines, type)

    open suspend fun siteDetails(server: ServerInfo): List<SiteDetail> =
        SiteApi.siteDetails(clientFactory(server))

    open suspend fun createSite(server: ServerInfo, req: SiteCreateReq): SiteDetail =
        SiteApi.createSite(clientFactory(server), req)

    open suspend fun updateSite(server: ServerInfo, id: Long, req: SiteUpdateReq): SiteDetail =
        SiteApi.updateSite(clientFactory(server), id, req)

    open suspend fun deleteSite(server: ServerInfo, id: Long, deleteFiles: Boolean): DeleteSiteResult =
        SiteApi.deleteSite(clientFactory(server), id, deleteFiles)

    open suspend fun certs(server: ServerInfo): List<CertInfo> = SiteApi.certs(clientFactory(server))

    open suspend fun applyCert(server: ServerInfo, siteId: Long, certDomain: String, forceHttps: Boolean): ApplyCertResult =
        SiteApi.applyCert(clientFactory(server), siteId, certDomain, forceHttps)

    open suspend fun createSiteBackup(server: ServerInfo, siteId: Long): SiteBackupCreated =
        SiteApi.createSiteBackup(clientFactory(server), siteId)

    open suspend fun siteBackups(server: ServerInfo): List<SiteBackupItem> =
        SiteApi.siteBackups(clientFactory(server))

    open suspend fun restoreSiteBackup(server: ServerInfo, siteId: Long, backupFile: String): SiteRestoreResult =
        SiteApi.restoreSiteBackup(clientFactory(server), siteId, backupFile)

    open suspend fun deleteSiteBackup(server: ServerInfo, file: String) =
        SiteApi.deleteSiteBackup(clientFactory(server), file)

    open suspend fun webservers(server: ServerInfo): WebServersResp = SiteApi.webservers(clientFactory(server))

    open suspend fun webserverAction(server: ServerInfo, name: String, action: String) =
        SiteApi.webserverAction(clientFactory(server), name, action)

    open suspend fun webserverConfigs(server: ServerInfo, name: String): List<WebConfigFile> =
        SiteApi.webserverConfigs(clientFactory(server), name)

    open suspend fun webserverConfig(server: ServerInfo, name: String, file: String, dir: String): WebConfigContent =
        SiteApi.webserverConfig(clientFactory(server), name, file, dir)

    open suspend fun saveWebserverConfig(
        server: ServerInfo,
        name: String,
        file: String,
        dir: String,
        content: String,
        reload: Boolean = true,
    ): WebConfigSaveResult = SiteApi.saveWebserverConfig(clientFactory(server), name, file, dir, content, reload)

    open suspend fun setAntimap(server: ServerInfo, siteId: Long, deploy: Boolean): Boolean =
        SiteApi.setAntimap(clientFactory(server), siteId, deploy)

    open suspend fun setRealIp(server: ServerInfo, siteId: Long, header: String, from: String): RealIpResult =
        SiteApi.setRealIp(clientFactory(server), siteId, header, from)
}
