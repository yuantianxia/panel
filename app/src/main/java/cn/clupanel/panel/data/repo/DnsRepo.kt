package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.DnsAccount
import cn.clupanel.panel.data.api.DnsApi
import cn.clupanel.panel.data.api.DnsLogPage
import cn.clupanel.panel.data.api.DnsLogStats
import cn.clupanel.panel.data.api.DnsProvider
import cn.clupanel.panel.data.api.DnsRecord
import cn.clupanel.panel.data.api.DnsTestResult
import cn.clupanel.panel.data.api.DnsZone
import cn.clupanel.panel.data.clientFor

open class DnsRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun providers(server: ServerInfo): List<DnsProvider> = DnsApi.providers(clientFactory(server))

    open suspend fun accounts(server: ServerInfo): List<DnsAccount> = DnsApi.accounts(clientFactory(server))

    open suspend fun createAccount(server: ServerInfo, name: String, provider: String, fields: Map<String, String>): DnsAccount? =
        DnsApi.createAccount(clientFactory(server), name, provider, fields)

    open suspend fun updateAccount(server: ServerInfo, id: Long, name: String? = null, fields: Map<String, String>? = null) =
        DnsApi.updateAccount(clientFactory(server), id, name, fields)

    open suspend fun deleteAccount(server: ServerInfo, id: Long) =
        DnsApi.deleteAccount(clientFactory(server), id)

    open suspend fun testAccountPrecheck(server: ServerInfo, provider: String, id: Long? = null, fields: Map<String, String>? = null): DnsTestResult =
        DnsApi.testAccountPrecheck(clientFactory(server), provider, id, fields)

    open suspend fun testSavedAccount(server: ServerInfo, id: Long): DnsTestResult =
        DnsApi.testSavedAccount(clientFactory(server), id)

    open suspend fun zones(server: ServerInfo, accountId: Long, refresh: Boolean = false): List<DnsZone> =
        DnsApi.zones(clientFactory(server), accountId, refresh)

    open suspend fun records(server: ServerInfo, accountId: Long, zone: String, refresh: Boolean = false): List<DnsRecord> =
        DnsApi.records(clientFactory(server), accountId, zone, refresh)

    open suspend fun createRecord(
        server: ServerInfo,
        accountId: Long,
        zone: String,
        sub: String,
        type: String,
        value: String,
        ttl: Int = 600,
        priority: Int = 0,
        weight: Int = 0,
        port: Int = 0,
    ): DnsRecord? = DnsApi.createRecord(clientFactory(server), accountId, zone, sub, type, value, ttl, priority, weight, port)

    open suspend fun updateRecord(
        server: ServerInfo,
        accountId: Long,
        rid: String,
        zone: String,
        sub: String,
        type: String,
        value: String,
        ttl: Int = 600,
        priority: Int = 0,
        weight: Int = 0,
        port: Int = 0,
    ): DnsRecord? = DnsApi.updateRecord(clientFactory(server), accountId, rid, zone, sub, type, value, ttl, priority, weight, port)

    open suspend fun deleteRecord(server: ServerInfo, accountId: Long, rid: String, zone: String) =
        DnsApi.deleteRecord(clientFactory(server), accountId, rid, zone)

    open suspend fun logsPage(
        server: ServerInfo,
        limit: Int = 20,
        offset: Int = 0,
        status: String = "",
        action: String = "",
        keyword: String = "",
    ): DnsLogPage = DnsApi.logsPage(clientFactory(server), limit, offset, status, action, keyword)

    open suspend fun logsStats(server: ServerInfo): DnsLogStats = DnsApi.logsStats(clientFactory(server))
}
