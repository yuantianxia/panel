package cn.clupanel.panel.ui.feature.admin

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.NotifyEmailCfg
import cn.clupanel.panel.data.NotifyWebhookCfg
import cn.clupanel.panel.data.S3Cfg
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.AdminRepo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class NotifyUiState(
    val emailLoading: Boolean = true,
    val loadedOk: Boolean = false,
    val loadErr: String? = null,
    val email: NotifyEmailCfg = NotifyEmailCfg(),
    val emailPortText: String = "465",
    val emailToText: String = "",
    val webhook: NotifyWebhookCfg = NotifyWebhookCfg(),
    val s3Loading: Boolean = true,
    val s3LoadedOk: Boolean = false,
    val s3LoadErr: String? = null,
    val s3: S3Cfg = S3Cfg(),
    val emailBusy: Boolean = false,
    val emailTestBusy: Boolean = false,
    val hookBusy: Boolean = false,
    val hookTestBusy: Boolean = false,
    val s3Busy: Boolean = false,
    val s3TestBusy: Boolean = false,
    val emailErr: String? = null,
    val hookErr: String? = null,
    val s3Err: String? = null,
)

class NotifyViewModel(
    private val server: ServerInfo,
    private val repo: AdminRepo = AdminRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(NotifyUiState())
    val ui: StateFlow<NotifyUiState> = _ui.asStateFlow()

    init {
        loadNotifyConfig()
        loadS3Config()
    }

    fun loadNotifyConfig() {
        _ui.update { it.copy(emailLoading = true, loadErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.notifyConfig(server) }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(
                        emailLoading = false,
                        loadedOk = true,
                        loadErr = null,
                        email = r.value.email,
                        emailPortText = r.value.email.port.toString(),
                        emailToText = r.value.email.to.joinToString(","),
                        webhook = r.value.webhook,
                    )
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(
                        emailLoading = false,
                        loadedOk = false, // ⑤-1：未成功加载禁止保存，杜绝空默认配置覆盖服务器
                        loadErr = if (r.isUnauthorized) "登录状态已失效，请重新登录" else r.message,
                    )
                }
            }
        }
    }

    fun loadS3Config() {
        _ui.update { it.copy(s3Loading = true, s3LoadErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.s3Config(server) }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(s3Loading = false, s3LoadedOk = true, s3LoadErr = null, s3 = r.value)
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(
                        s3Loading = false,
                        s3LoadedOk = false,
                        s3LoadErr = if (r.isUnauthorized) "登录状态已失效，请重新登录" else r.message,
                    )
                }
            }
        }
    }

    // ---- 表单编辑：全部 data class copy() 不可变更新（⑤-2） ----

    fun onEmailChange(e: NotifyEmailCfg) = _ui.update { it.copy(email = e, emailErr = null) }
    fun onEmailPortChange(v: String) = _ui.update { it.copy(emailPortText = v, emailErr = null) }
    fun onEmailToChange(v: String) = _ui.update { it.copy(emailToText = v, emailErr = null) }
    fun onWebhookChange(w: NotifyWebhookCfg) = _ui.update { it.copy(webhook = w, hookErr = null) }
    fun onS3Change(s: S3Cfg) = _ui.update { it.copy(s3 = s, s3Err = null) }

    // ---- 邮件 ----

    private fun validateEmail(): Pair<NotifyEmailCfg, List<String>>? {
        val s = _ui.value
        val port = s.emailPortText.trim().toIntOrNull()
        if (port == null || port !in 1..65535) {
            _ui.update { it.copy(emailErr = "SMTP 端口须为 1~65535 的整数，请检查输入") }
            return null
        }
        if (s.email.enabled && s.email.host.isBlank()) {
            _ui.update { it.copy(emailErr = "已开启邮件通知，请填写 SMTP 服务器地址") }
            return null
        }
        val toList = s.emailToText.split(",", "，", ";").map { it.trim() }.filter { it.isNotEmpty() }
        return s.email.copy(port = port) to toList
    }

    fun saveEmail(andTest: Boolean) {
        val s = _ui.value
        if (s.emailBusy || s.emailTestBusy) return
        if (!s.loadedOk || s.emailLoading) {
            _ui.update { it.copy(emailErr = "配置尚未加载成功，为避免覆盖服务器现有配置已禁止保存，请先重试加载") }
            return
        }
        val parsed = validateEmail() ?: return
        val (cfg, toList) = parsed
        if (andTest) _ui.update { it.copy(emailTestBusy = true, emailErr = null) }
        else _ui.update { it.copy(emailBusy = true, emailErr = null) }
        viewModelScope.launch {
            val r = safeCall {
                repo.emailSave(server, cfg, toList)
                if (andTest) repo.notifyTest(server, "email")
            }
            _ui.update { it.copy(emailBusy = false, emailTestBusy = false, email = cfg) }
            when (r) {
                is ApiResult.Success -> toast(if (andTest) "已保存并发送测试邮件，请查收" else "邮件配置已保存", NoticeKind.Success)
                is ApiResult.Failure -> if (!r.isUnauthorized) _ui.update { it.copy(emailErr = r.message) }
            }
        }
    }

    // ---- Webhook ----

    fun saveWebhook(andTest: Boolean) {
        val s = _ui.value
        if (s.hookBusy || s.hookTestBusy) return
        if (!s.loadedOk || s.emailLoading) {
            _ui.update { it.copy(hookErr = "配置尚未加载成功，为避免覆盖服务器现有配置已禁止保存，请先重试加载") }
            return
        }
        val w = s.webhook
        if (w.enabled && w.url.isBlank()) {
            _ui.update { it.copy(hookErr = if (w.type == "telegram") "已开启 Webhook，请填写 Bot Token" else "已开启 Webhook，请填写 Webhook URL") }
            return
        }
        if (w.enabled && w.type == "telegram" && w.chat_id.isNullOrBlank()) {
            _ui.update { it.copy(hookErr = "Telegram 需填写 Chat ID") }
            return
        }
        if (andTest) _ui.update { it.copy(hookTestBusy = true, hookErr = null) }
        else _ui.update { it.copy(hookBusy = true, hookErr = null) }
        viewModelScope.launch {
            val r = safeCall {
                repo.webhookSave(server, w)
                if (andTest) repo.notifyTest(server, "webhook")
            }
            _ui.update { it.copy(hookBusy = false, hookTestBusy = false, webhook = w) }
            when (r) {
                is ApiResult.Success -> toast(if (andTest) "已保存并发送测试消息" else "Webhook 配置已保存", NoticeKind.Success)
                is ApiResult.Failure -> if (!r.isUnauthorized) _ui.update { it.copy(hookErr = r.message) }
            }
        }
    }

    // ---- S3 ----

    fun saveS3(andTest: Boolean) {
        val s = _ui.value
        if (s.s3Busy || s.s3TestBusy) return
        if (!s.s3LoadedOk || s.s3Loading) {
            _ui.update { it.copy(s3Err = "S3 配置尚未加载成功，为避免覆盖服务器现有配置已禁止保存，请先重试加载") }
            return
        }
        val cfg = s.s3
        if (cfg.enabled && cfg.endpoint.isBlank()) {
            _ui.update { it.copy(s3Err = "已开启 S3，请填写 Endpoint") }
            return
        }
        if (cfg.enabled && cfg.bucket.isBlank()) {
            _ui.update { it.copy(s3Err = "已开启 S3，请填写桶名（Bucket）") }
            return
        }
        if (andTest) _ui.update { it.copy(s3TestBusy = true, s3Err = null) }
        else _ui.update { it.copy(s3Busy = true, s3Err = null) }
        viewModelScope.launch {
            val r = safeCall {
                repo.s3Save(server, cfg)
                if (andTest) repo.s3Test(server)
            }
            _ui.update { it.copy(s3Busy = false, s3TestBusy = false, s3 = cfg) }
            when (r) {
                is ApiResult.Success -> toast(if (andTest) "已保存并测试连通性成功" else "S3 配置已保存", NoticeKind.Success)
                is ApiResult.Failure -> if (!r.isUnauthorized) _ui.update { it.copy(s3Err = r.message) }
            }
        }
    }
}
