package cn.clupanel.panel.ui.feature.me

import android.content.Context
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.update.AppUpdater
import cn.clupanel.panel.core.update.downloadAppUpdate
import cn.clupanel.panel.core.update.launchApkInstaller
import cn.clupanel.panel.core.util.Totp
import cn.clupanel.panel.core.util.friendlyError
import cn.clupanel.panel.data.PanelInfo
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.data.SessionItem
import cn.clupanel.panel.data.UpdateInfo
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.SettingRepo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class SessionsUiState(
    val open: Boolean = false,
    val sessions: List<SessionItem>? = null,
    val loading: Boolean = false,
    val error: String? = null,
    val busyIds: Set<String> = emptySet(),
    val revokeAllBusy: Boolean = false,
    val kickTarget: SessionItem? = null,
    val confirmKickOthers: Boolean = false,
    val successMsg: String? = null,
)

data class TwoFaUiState(
    val open: Boolean = false,
    val loading: Boolean = false,
    val enabled: Boolean? = null,
    val localSecret: String = "",
    val setupSecret: String = "",
    val setupUrl: String = "",
    val manualMode: Boolean = false,
    val manualSecret: String = "",
    val password: String = "",
    val confirmDisable: Boolean = false,
    val busy: Boolean = false,
    val error: String? = null,
    val successMsg: String? = null,
)

data class MeUiState(
    val username: String = "",
    val role: String = "",
    val panelInfo: PanelInfo? = null,
    val twoFaEnabled: Boolean? = null,
    val bioEnabled: Boolean = false,
    val updateInfo: UpdateInfo? = null,
    val checkingUpdate: Boolean = false,
    val updateDialogOpen: Boolean = false,
    val downloading: Boolean = false,
    val downloadProgress: Int = 0,
    val confirmDownloadWithoutSha: Boolean = false,
    val confirmLogout: Boolean = false,
    val sessions: SessionsUiState = SessionsUiState(),
    val twoFa: TwoFaUiState = TwoFaUiState(),
)

class MeViewModel(
    private val server: ServerInfo,
    private val authRepo: AuthRepo = AuthRepo(),
    private val settingRepo: SettingRepo = SettingRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(MeUiState(bioEnabled = ServerStore.bioEnabled()))
    val ui: StateFlow<MeUiState> = _ui.asStateFlow()

    init {
        loadAccount()
        loadTwoFaBadge()
        checkUpdate(manual = false)
    }

    fun refreshAll() {
        loadAccount()
        loadTwoFaBadge()
    }

    private fun loadAccount() {
        viewModelScope.launch {
            when (val r = safeCall { authRepo.me(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(username = r.value.username, role = r.value.role) }
                is ApiResult.Failure -> if (!r.isUnauthorized) Unit
            }
            when (val r = safeCall { settingRepo.panelInfo(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(panelInfo = r.value) }
                is ApiResult.Failure -> if (!r.isUnauthorized) Unit
            }
        }
    }

    private fun loadTwoFaBadge() {
        viewModelScope.launch {
            when (val r = safeCall { settingRepo.twoFAStatus(server) }) {
                is ApiResult.Success -> _ui.update { s ->
                    s.copy(
                        twoFaEnabled = r.value.enabled,
                        twoFa = s.twoFa.copy(enabled = r.value.enabled),
                    )
                }
                is ApiResult.Failure -> Unit
            }
        }
    }

    // ---- 生物识别锁 ----

    fun onBioChange(enabled: Boolean, deviceSupported: Boolean) {
        if (enabled && !deviceSupported) {
            toast("设备未设置锁屏密码或指纹，无法开启生物识别锁", NoticeKind.Error)
            return
        }
        ServerStore.setBioEnabled(enabled)
        _ui.update { it.copy(bioEnabled = enabled) }
        toast(if (enabled) "已开启，下次冷启动 APP 时生效" else "已关闭，下次冷启动 APP 时生效", NoticeKind.Success)
    }

    // ---- 应用自更新 ----

    fun checkUpdate(manual: Boolean = true) {
        if (_ui.value.checkingUpdate || _ui.value.downloading) return
        _ui.update { it.copy(checkingUpdate = true) }
        viewModelScope.launch {
            when (val r = safeCall { AppUpdater.checkPublic() }) {
                is ApiResult.Success -> {
                    val u = r.value
                    val has = u.has_update && u.latest.isNotBlank() && u.apk_url.isNotBlank()
                    _ui.update {
                        it.copy(
                            updateInfo = if (has) u else null,
                            checkingUpdate = false,
                            updateDialogOpen = manual && has,
                        )
                    }
                    if (manual && !has) toast("当前已是最新版本", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(checkingUpdate = false) }
                    if (manual && !r.isUnauthorized) toast("检查更新失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    fun openUpdateDialog() {
        val u = _ui.value.updateInfo
        if (u != null && u.has_update && !_ui.value.downloading) {
            _ui.update { it.copy(updateDialogOpen = true) }
        } else {
            checkUpdate(manual = true)
        }
    }

    fun dismissUpdateDialog() {
        if (_ui.value.downloading) return
        _ui.update { it.copy(updateDialogOpen = false) }
    }

    /** 点击立即更新：无 SHA256 先弹确认，有 SHA256 直接下载并强制校验。 */
    fun requestDownload(ctx: Context) {
        val u = _ui.value.updateInfo ?: return
        if (_ui.value.downloading) return
        if (u.sha256.isBlank()) {
            _ui.update { it.copy(confirmDownloadWithoutSha = true) }
        } else {
            startDownload(ctx)
        }
    }

    fun dismissNoShaConfirm() {
        _ui.update { it.copy(confirmDownloadWithoutSha = false) }
    }

    fun confirmNoShaDownload(ctx: Context) {
        _ui.update { it.copy(confirmDownloadWithoutSha = false) }
        startDownload(ctx)
    }

    private fun startDownload(ctx: Context) {
        val u = _ui.value.updateInfo ?: return
        if (_ui.value.downloading || u.apk_url.isBlank()) return
        val appCtx = ctx.applicationContext
        _ui.update { it.copy(downloading = true, downloadProgress = 0) }
        viewModelScope.launch {
            val res = downloadAppUpdate(appCtx, u.apk_url, u.sha256) { p ->
                _ui.update { s -> s.copy(downloadProgress = p) }
            }
            _ui.update { it.copy(downloading = false) }
            res.fold(
                onSuccess = { apk ->
                    try {
                        launchApkInstaller(appCtx, apk)
                        _ui.update { it.copy(updateDialogOpen = false) }
                        toast("安装包已下载，请按系统提示完成安装", NoticeKind.Success)
                    } catch (e: Exception) {
                        toast("拉起安装器失败：${friendlyError(e)}", NoticeKind.Error)
                    }
                },
                onFailure = { e ->
                    toast(friendlyError(e), NoticeKind.Error)
                },
            )
        }
    }

    // ---- 切换 / 退出 ----

    fun requestLogout() = _ui.update { it.copy(confirmLogout = true) }
    fun dismissLogout() = _ui.update { it.copy(confirmLogout = false) }

    // ---- 登录设备管理（①-1 / ①-2 / ①-3） ----

    fun openSessions() {
        _ui.update { s -> s.copy(sessions = s.sessions.copy(open = true, error = null)) }
        loadSessions()
    }

    fun closeSessions() {
        _ui.update { s ->
            if (s.sessions.revokeAllBusy) s
            else s.copy(sessions = s.sessions.copy(open = false, kickTarget = null, confirmKickOthers = false))
        }
    }

    fun loadSessions() {
        viewModelScope.launch {
            _ui.update { s -> s.copy(sessions = s.sessions.copy(loading = true, error = null)) }
            when (val r = safeCall { authRepo.sessions(server) }) {
                is ApiResult.Success -> _ui.update { s ->
                    s.copy(sessions = s.sessions.copy(sessions = r.value, loading = false, error = null))
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { s -> s.copy(sessions = s.sessions.copy(loading = false, error = r.message)) }
                }
            }
        }
    }

    fun requestKick(s: SessionItem) {
        val st = _ui.value.sessions
        if (s.current || st.revokeAllBusy || st.busyIds.isNotEmpty()) return
        _ui.update { st -> st.copy(sessions = st.sessions.copy(kickTarget = s, successMsg = null)) }
    }

    fun dismissKick() {
        _ui.update { st -> st.copy(sessions = st.sessions.copy(kickTarget = null)) }
    }

    fun confirmKick() {
        val target = _ui.value.sessions.kickTarget ?: return
        if (target.current || _ui.value.sessions.busyIds.contains(target.id) || _ui.value.sessions.revokeAllBusy) return
        _ui.update { st -> st.copy(sessions = st.sessions.copy(kickTarget = null, error = null, successMsg = null)) }
        _ui.update { st -> st.copy(sessions = st.sessions.copy(busyIds = st.sessions.busyIds + target.id)) }
        viewModelScope.launch {
            val r = safeCall { authRepo.revokeSession(server, target.id) }
            _ui.update { st -> st.copy(sessions = st.sessions.copy(busyIds = st.sessions.busyIds - target.id)) }
            when (r) {
                is ApiResult.Success -> {
                    _ui.update { st -> st.copy(sessions = st.sessions.copy(successMsg = "已下线该设备会话")) }
                    loadSessions()
                    toast("已下线该设备会话", NoticeKind.Success)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { st -> st.copy(sessions = st.sessions.copy(error = r.message)) }
                }
            }
        }
    }

    fun requestKickOthers() {
        val st = _ui.value.sessions
        if (st.revokeAllBusy || st.busyIds.isNotEmpty()) return
        _ui.update { st -> st.copy(sessions = st.sessions.copy(confirmKickOthers = true)) }
    }

    fun dismissKickOthers() {
        if (_ui.value.sessions.revokeAllBusy) return
        _ui.update { st -> st.copy(sessions = st.sessions.copy(confirmKickOthers = false)) }
    }

    fun confirmKickOthers() {
        val st = _ui.value.sessions
        if (st.revokeAllBusy || st.busyIds.isNotEmpty()) return
        _ui.update { st ->
            st.copy(sessions = st.sessions.copy(confirmKickOthers = false, revokeAllBusy = true, error = null, successMsg = null))
        }
        viewModelScope.launch {
            val r = safeCall { authRepo.revokeOthers(server) }
            _ui.update { st -> st.copy(sessions = st.sessions.copy(revokeAllBusy = false)) }
            when (r) {
                is ApiResult.Success -> {
                    _ui.update { st -> st.copy(sessions = st.sessions.copy(successMsg = "已退出除本机外的全部会话")) }
                    loadSessions()
                    toast("已退出其他全部设备", NoticeKind.Success)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { st -> st.copy(sessions = st.sessions.copy(error = r.message)) }
                }
            }
        }
    }

    // ---- 两因素验证（TOTP） ----

    fun openTwoFa() {
        _ui.update { s ->
            s.copy(
                twoFa = s.twoFa.copy(
                    open = true,
                    error = null,
                    successMsg = null,
                    password = "",
                    confirmDisable = false,
                    manualSecret = "",
                ),
            )
        }
        refreshTwoFa()
    }

    fun closeTwoFa() {
        if (_ui.value.twoFa.busy) return
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(open = false, confirmDisable = false)) }
    }

    fun refreshTwoFa() {
        if (_ui.value.twoFa.busy) return
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(loading = true, error = null)) }
        viewModelScope.launch {
            when (val r = safeCall { settingRepo.twoFAStatus(server) }) {
                is ApiResult.Success -> _ui.update { s ->
                    val en = r.value.enabled
                    s.copy(
                        twoFaEnabled = en,
                        twoFa = s.twoFa.copy(
                            loading = false,
                            enabled = en,
                            localSecret = ServerStore.totpSecret(),
                            error = null,
                        ),
                    )
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { s -> s.copy(twoFa = s.twoFa.copy(loading = false, error = r.message)) }
                }
            }
        }
    }

    /** 本机一键生成并启用：twoFASetup -> 本地算当前码 -> twoFAEnable -> 保存本地密钥。 */
    fun oneClickEnableTwoFa() {
        val st = _ui.value.twoFa
        if (st.busy || st.enabled == true) return
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(busy = true, error = null, successMsg = null)) }
        viewModelScope.launch {
            when (val r = safeCall {
                val setup = settingRepo.twoFASetup(server)
                val clean = Totp.cleanSecret(setup.secret)
                val code = Totp.code(clean) ?: throw IllegalStateException("服务端返回的密钥无效，请重试")
                settingRepo.twoFAEnable(server, clean, code)
                clean to setup.url
            }) {
                is ApiResult.Success -> {
                    val (clean, url) = r.value
                    ServerStore.setTotpSecret(clean)
                    _ui.update { s ->
                        s.copy(
                            twoFaEnabled = true,
                            twoFa = s.twoFa.copy(
                                busy = false,
                                enabled = true,
                                localSecret = clean,
                                setupSecret = clean,
                                setupUrl = url,
                                manualSecret = "",
                                manualMode = false,
                                successMsg = "已启用两因素验证，本机即验证器",
                            ),
                        )
                    }
                    toast("两因素验证已启用", NoticeKind.Success)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { s -> s.copy(twoFa = s.twoFa.copy(busy = false, error = r.message)) }
                }
            }
        }
    }

    fun setTwoFaManualMode(manual: Boolean) {
        if (_ui.value.twoFa.busy) return
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(manualMode = manual, error = null, manualSecret = if (manual) s.twoFa.manualSecret else "")) }
    }

    fun onManualSecretChange(v: String) {
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(manualSecret = v, error = null, successMsg = null)) }
    }

    fun enableManualTwoFa() {
        val st = _ui.value.twoFa
        if (st.busy || st.enabled == true) return
        val clean = Totp.cleanSecret(st.manualSecret)
        val code = Totp.code(clean)
        if (code == null) {
            _ui.update { s -> s.copy(twoFa = s.twoFa.copy(error = "密钥无效：请输入正确的 Base32 密钥（字母 A-Z 与数字 2-7）")) }
            return
        }
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(busy = true, error = null, successMsg = null)) }
        viewModelScope.launch {
            when (val r = safeCall { settingRepo.twoFAEnable(server, clean, code) }) {
                is ApiResult.Success -> {
                    ServerStore.setTotpSecret(clean)
                    _ui.update { s ->
                        s.copy(
                            twoFaEnabled = true,
                            twoFa = s.twoFa.copy(
                                busy = false,
                                enabled = true,
                                localSecret = clean,
                                setupSecret = clean,
                                setupUrl = "",
                                manualMode = false,
                                manualSecret = "",
                                successMsg = "已启用两因素验证并绑定本机密钥",
                            ),
                        )
                    }
                    toast("两因素验证已启用", NoticeKind.Success)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { s -> s.copy(twoFa = s.twoFa.copy(busy = false, error = r.message)) }
                }
            }
        }
    }

    fun onTwoFaPasswordChange(v: String) {
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(password = v, error = null)) }
    }

    fun requestDisableTwoFa() {
        val st = _ui.value.twoFa
        if (st.busy || st.password.isBlank()) return
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(confirmDisable = true)) }
    }

    fun dismissDisableTwoFa() {
        if (_ui.value.twoFa.busy) return
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(confirmDisable = false)) }
    }

    fun confirmDisableTwoFa() {
        val st = _ui.value.twoFa
        if (st.busy || st.password.isBlank()) return
        val pwd = st.password
        _ui.update { s -> s.copy(twoFa = s.twoFa.copy(confirmDisable = false, busy = true, error = null, successMsg = null)) }
        viewModelScope.launch {
            when (val r = safeCall { settingRepo.twoFADisable(server, pwd) }) {
                is ApiResult.Success -> {
                    ServerStore.setTotpSecret("")
                    _ui.update { s ->
                        s.copy(
                            twoFaEnabled = false,
                            twoFa = s.twoFa.copy(
                                busy = false,
                                enabled = false,
                                localSecret = "",
                                setupSecret = "",
                                setupUrl = "",
                                password = "",
                                successMsg = "已解除两因素验证绑定",
                            ),
                        )
                    }
                    toast("已解除两因素验证", NoticeKind.Success)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { s -> s.copy(twoFa = s.twoFa.copy(busy = false, error = r.message)) }
                }
            }
        }
    }
}
