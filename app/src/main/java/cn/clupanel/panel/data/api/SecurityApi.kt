package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject

@Serializable
private data class FwAddReq(
    val protocol: String,
    val ports: String,
    val action: String,
    val direction: String = "in",
    val source: String = "",
    val remark: String = "",
)

@Serializable
private data class FwAntiScanReq(val enabled: Boolean)

@Serializable
private data class CertUploadReq(val cert_pem: String, val key_pem: String)

@Serializable
private data class CertIssueReq(val domains: List<String>, val email: String, val challenge: String)

object SecurityApi {
    suspend fun fwStatus(c: PanelClient): FirewallStatus =
        c.request<FirewallStatus>("GET", "/api/firewall/status") ?: FirewallStatus()

    suspend fun fwRules(c: PanelClient): List<FirewallRule> =
        c.request<List<FirewallRule>>("GET", "/api/firewall/rules") ?: emptyList()

    suspend fun fwAddRule(c: PanelClient, protocol: String, ports: String, action: String, source: String, remark: String): FirewallRule? {
        val body = Http.json.encodeToString(FwAddReq(protocol, ports, action, "in", source, remark))
        return c.request<FirewallRule>("POST", "/api/firewall/rule", body)
    }

    suspend fun fwDeleteRule(c: PanelClient, id: Long) {
        c.request<Unit>("DELETE", "/api/firewall/rule/$id")
    }

    suspend fun fwSync(c: PanelClient) {
        c.request<Unit>("POST", "/api/firewall/sync", "{}")
    }

    suspend fun fwAntiScan(c: PanelClient, enabled: Boolean) {
        c.request<Unit>("POST", "/api/firewall/anti-scan", Http.json.encodeToString(FwAntiScanReq(enabled)))
    }

    suspend fun certs(c: PanelClient): List<CertInfo> = c.request<List<CertInfo>>("GET", "/api/certs") ?: emptyList()

    suspend fun certDelete(c: PanelClient, domain: String) {
        c.request<Unit>("DELETE", "/api/certs/${encodePathSegment(domain)}")
    }

    suspend fun certUpload(c: PanelClient, certPem: String, keyPem: String) {
        c.request<Unit>("POST", "/api/certs/upload", Http.json.encodeToString(CertUploadReq(certPem, keyPem)))
    }

    /** 证书签发：POST /api/certs/issue 同步执行，成功返回 {"domain":..., "dir":...}（宽松取 primitive 字段）。 */
    suspend fun certIssue(c: PanelClient, domains: List<String>, email: String, challenge: String = "http01"): Map<String, String> {
        val body = Http.json.encodeToString(CertIssueReq(domains, email, challenge))
        val obj = c.request<JsonObject>("POST", "/api/certs/issue", body)
        return jsonObjToMap(obj)
    }

    /** 证书续期：POST /api/certs/:domain/renew（无 body 参数），成功返回 {domain, dir}。 */
    suspend fun certRenew(c: PanelClient, domain: String): CertIssueResult =
        c.request<CertIssueResult>("POST", "/api/certs/${encodePathSegment(domain)}/renew", "{}")
            ?: CertIssueResult(domain = domain)
}
