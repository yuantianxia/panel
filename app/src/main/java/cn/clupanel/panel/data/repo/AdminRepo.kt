package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.AlertEventsPage
import cn.clupanel.panel.data.AlertRule
import cn.clupanel.panel.data.AuditOpsPage
import cn.clupanel.panel.data.AuditTtyPage
import cn.clupanel.panel.data.NotifyConfigAll
import cn.clupanel.panel.data.NotifyEmailCfg
import cn.clupanel.panel.data.NotifyWebhookCfg
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.S3Cfg
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.UserItem
import cn.clupanel.panel.data.api.AdminApi
import cn.clupanel.panel.data.clientFor

open class AdminRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun alertRules(server: ServerInfo): List<AlertRule> = AdminApi.alertRules(clientFactory(server))

    open suspend fun alertRuleToggle(server: ServerInfo, id: Long) = AdminApi.alertRuleToggle(clientFactory(server), id)

    open suspend fun alertRuleCreate(server: ServerInfo, rule: AlertRule): AlertRule? =
        AdminApi.alertRuleCreate(clientFactory(server), rule)

    open suspend fun alertRuleUpdate(server: ServerInfo, id: Long, rule: AlertRule): AlertRule? =
        AdminApi.alertRuleUpdate(clientFactory(server), id, rule)

    open suspend fun alertRuleDelete(server: ServerInfo, id: Long) = AdminApi.alertRuleDelete(clientFactory(server), id)

    open suspend fun alertEvents(server: ServerInfo, page: Int = 1, size: Int = 20): AlertEventsPage =
        AdminApi.alertEvents(clientFactory(server), page, size)

    open suspend fun users(server: ServerInfo): List<UserItem> = AdminApi.users(clientFactory(server))

    open suspend fun userCreate(server: ServerInfo, username: String, password: String, role: String): UserItem? =
        AdminApi.userCreate(clientFactory(server), username, password, role)

    open suspend fun userUpdate(server: ServerInfo, id: Long, role: String? = null, password: String? = null, disabled: Boolean? = null): UserItem? =
        AdminApi.userUpdate(clientFactory(server), id, role, password, disabled)

    open suspend fun userDelete(server: ServerInfo, id: Long) = AdminApi.userDelete(clientFactory(server), id)

    open suspend fun auditOps(server: ServerInfo, page: Int = 1, size: Int = 20, method: String = "", path: String = "", username: String = ""): AuditOpsPage =
        AdminApi.auditOps(clientFactory(server), page, size, method, path, username)

    open suspend fun auditTty(server: ServerInfo, page: Int = 1, size: Int = 20, username: String = ""): AuditTtyPage =
        AdminApi.auditTty(clientFactory(server), page, size, username)

    open suspend fun notifyConfig(server: ServerInfo): NotifyConfigAll = AdminApi.notifyConfig(clientFactory(server))

    open suspend fun emailSave(server: ServerInfo, e: NotifyEmailCfg, toList: List<String>) =
        AdminApi.emailSave(clientFactory(server), e, toList)

    open suspend fun webhookSave(server: ServerInfo, w: NotifyWebhookCfg) = AdminApi.webhookSave(clientFactory(server), w)

    open suspend fun notifyTest(server: ServerInfo, channel: String) = AdminApi.notifyTest(clientFactory(server), channel)

    open suspend fun s3Config(server: ServerInfo): S3Cfg = AdminApi.s3Config(clientFactory(server))

    open suspend fun s3Save(server: ServerInfo, s3: S3Cfg) = AdminApi.s3Save(clientFactory(server), s3)

    open suspend fun s3Test(server: ServerInfo) = AdminApi.s3Test(clientFactory(server))
}
