package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.TunnelApi
import cn.clupanel.panel.data.api.TunnelCheckResult
import cn.clupanel.panel.data.api.TunnelConfig
import cn.clupanel.panel.data.api.TunnelConfigSaveResult
import cn.clupanel.panel.data.api.TunnelRestartResult
import cn.clupanel.panel.data.api.TunnelScanResult
import cn.clupanel.panel.data.clientFor

open class TunnelRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun scan(server: ServerInfo): TunnelScanResult = TunnelApi.scan(clientFactory(server))

    open suspend fun config(server: ServerInfo, id: String, file: String): TunnelConfig =
        TunnelApi.config(clientFactory(server), id, file)

    open suspend fun saveConfig(server: ServerInfo, id: String, file: String, content: String, restart: Boolean): TunnelConfigSaveResult =
        TunnelApi.saveConfig(clientFactory(server), id, file, content, restart)

    open suspend fun restart(server: ServerInfo, id: String): TunnelRestartResult =
        TunnelApi.restart(clientFactory(server), id)

    open suspend fun check(server: ServerInfo, id: String): TunnelCheckResult =
        TunnelApi.check(clientFactory(server), id)
}
