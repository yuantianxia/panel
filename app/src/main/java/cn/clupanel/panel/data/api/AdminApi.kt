package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

@Serializable
private data class UserCreateReq(val username: String, val password: String, val role: String)

@Serializable
private data class NotifyTestReq(val channel: String)

object AdminApi {
    suspend fun alertRules(c: PanelClient): List<AlertRule> =
        c.request<List<AlertRule>>("GET", "/api/alerts/rules") ?: emptyList()

    suspend fun alertRuleToggle(c: PanelClient, id: Long) {
        c.request<Unit>("POST", "/api/alerts/rules/$id/toggle", "{}")
    }

    /** 告警规则创建：AlertRule 字段与后端 AlertRule JSON tag 完全一致（含 node_id / enabled）。 */
    suspend fun alertRuleCreate(c: PanelClient, rule: AlertRule): AlertRule? =
        c.request<AlertRule>("POST", "/api/alerts/rules", Http.json.encodeToString(rule.copy(id = 0)))

    /** 告警规则更新：PUT 传全字段（含 enabled / node_id，修复旧代码漏传 enabled 导致禁用规则被打开的问题）。 */
    suspend fun alertRuleUpdate(c: PanelClient, id: Long, rule: AlertRule): AlertRule? =
        c.request<AlertRule>("PUT", "/api/alerts/rules/$id", Http.json.encodeToString(rule.copy(id = id)))

    suspend fun alertRuleDelete(c: PanelClient, id: Long) {
        c.request<Unit>("DELETE", "/api/alerts/rules/$id")
    }

    suspend fun alertEvents(c: PanelClient, page: Int = 1, size: Int = 20): AlertEventsPage =
        c.request<AlertEventsPage>(
            "GET", "/api/alerts/events",
            query = listOf("page" to page.toString(), "size" to size.toString()),
        ) ?: AlertEventsPage()

    suspend fun users(c: PanelClient): List<UserItem> = c.request<List<UserItem>>("GET", "/api/users") ?: emptyList()

    suspend fun userCreate(c: PanelClient, username: String, password: String, role: String): UserItem? =
        c.request<UserItem>("POST", "/api/users", Http.json.encodeToString(UserCreateReq(username, password, role)))

    suspend fun userUpdate(c: PanelClient, id: Long, role: String? = null, password: String? = null, disabled: Boolean? = null): UserItem? {
        val body = Http.json.encodeToString(buildJsonObject {
            role?.let { put("role", it) }
            password?.takeIf { it.isNotBlank() }?.let { put("password", it) }
            disabled?.let { put("disabled", it) }
        })
        return c.request<UserItem>("PUT", "/api/users/$id", body)
    }

    suspend fun userDelete(c: PanelClient, id: Long) {
        c.request<Unit>("DELETE", "/api/users/$id")
    }

    /** 操作审计：后端过滤参数为 method / q（路径或内容模糊匹配）/ username。 */
    suspend fun auditOps(c: PanelClient, page: Int = 1, size: Int = 20, method: String = "", path: String = "", username: String = ""): AuditOpsPage =
        c.request<AuditOpsPage>("GET", "/api/audit/list", query = buildList {
            add("page" to page.toString()); add("size" to size.toString())
            if (method.isNotBlank()) add("method" to method)
            if (path.isNotBlank()) add("q" to path)
            if (username.isNotBlank()) add("username" to username)
        }) ?: AuditOpsPage()

    /** 终端审计：后端用户名参数名为 user（不是 username）。 */
    suspend fun auditTty(c: PanelClient, page: Int = 1, size: Int = 20, username: String = ""): AuditTtyPage =
        c.request<AuditTtyPage>("GET", "/api/terminal-logs", query = buildList {
            add("page" to page.toString()); add("size" to size.toString())
            if (username.isNotBlank()) add("user" to username)
        }) ?: AuditTtyPage()

    /** 通知配置：后端 getConfig 返回 {email: EmailConfig, webhook: WebhookConfig}，与 NotifyConfigAll 对齐。 */
    suspend fun notifyConfig(c: PanelClient): NotifyConfigAll =
        c.request<NotifyConfigAll>("GET", "/api/notify/config") ?: NotifyConfigAll()

    suspend fun emailSave(c: PanelClient, e: NotifyEmailCfg, toList: List<String>) {
        c.request<Unit>("POST", "/api/notify/email", Http.json.encodeToString(e.copy(to = toList)))
    }

    suspend fun webhookSave(c: PanelClient, w: NotifyWebhookCfg) {
        c.request<Unit>("POST", "/api/notify/webhook", Http.json.encodeToString(w))
    }

    suspend fun notifyTest(c: PanelClient, channel: String) {
        c.request<Unit>("POST", "/api/notify/test", Http.json.encodeToString(NotifyTestReq(channel)))
    }

    suspend fun s3Config(c: PanelClient): S3Cfg = c.request<S3Cfg>("GET", "/api/s3/config") ?: S3Cfg()

    suspend fun s3Save(c: PanelClient, s3: S3Cfg) {
        c.request<Unit>("POST", "/api/s3/config", Http.json.encodeToString(s3))
    }

    suspend fun s3Test(c: PanelClient) {
        c.request<Unit>("POST", "/api/s3/test", "{}")
    }
}
