package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.CertInfo
import cn.clupanel.panel.data.CertIssueResult
import cn.clupanel.panel.data.FirewallRule
import cn.clupanel.panel.data.FirewallStatus
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.SecurityApi
import cn.clupanel.panel.data.clientFor

open class SecurityRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun fwStatus(server: ServerInfo): FirewallStatus = SecurityApi.fwStatus(clientFactory(server))

    open suspend fun fwRules(server: ServerInfo): List<FirewallRule> = SecurityApi.fwRules(clientFactory(server))

    open suspend fun fwAddRule(server: ServerInfo, protocol: String, ports: String, action: String, source: String, remark: String): FirewallRule? =
        SecurityApi.fwAddRule(clientFactory(server), protocol, ports, action, source, remark)

    open suspend fun fwDeleteRule(server: ServerInfo, id: Long) = SecurityApi.fwDeleteRule(clientFactory(server), id)

    open suspend fun fwSync(server: ServerInfo) = SecurityApi.fwSync(clientFactory(server))

    open suspend fun fwAntiScan(server: ServerInfo, enabled: Boolean) = SecurityApi.fwAntiScan(clientFactory(server), enabled)

    open suspend fun certs(server: ServerInfo): List<CertInfo> = SecurityApi.certs(clientFactory(server))

    open suspend fun certDelete(server: ServerInfo, domain: String) = SecurityApi.certDelete(clientFactory(server), domain)

    open suspend fun certUpload(server: ServerInfo, certPem: String, keyPem: String) =
        SecurityApi.certUpload(clientFactory(server), certPem, keyPem)

    open suspend fun certIssue(server: ServerInfo, domains: List<String>, email: String, challenge: String = "http01"): Map<String, String> =
        SecurityApi.certIssue(clientFactory(server), domains, email, challenge)

    open suspend fun certRenew(server: ServerInfo, domain: String): CertIssueResult =
        SecurityApi.certRenew(clientFactory(server), domain)
}
