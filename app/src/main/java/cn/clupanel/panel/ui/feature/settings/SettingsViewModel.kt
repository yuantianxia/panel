package cn.clupanel.panel.ui.feature.settings

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.data.ApiException
import cn.clupanel.panel.data.AppCfg
import cn.clupanel.panel.data.BrandInfo
import cn.clupanel.panel.data.PanelInfo
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.TlsStatusInfo
import cn.clupanel.panel.data.api.UpgradeCheckResp
import cn.clupanel.panel.data.api.UpgradeProgressInfo
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.SettingRepo
import java.util.Locale
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

data class SettingsUiState(
    val panelInfo: PanelInfo? = null,
    val brand: BrandInfo? = null,
    val infoErr: String? = null,
    val brandName: String = "",
    val brandBusy: Boolean = false,
    val brandErr: String? = null,
    val oldPwd: String = "",
    val newPwd: String = "",
    val confirmPwd: String = "",
    val pwdBusy: Boolean = false,
    val pwdErr: String? = null,
    val mcpLoading: Boolean = true,
    val mcpLoaded: Boolean = false,
    val mcpLoadErr: String? = null,
    val mcpActionErr: String? = null,
    val tokenEnabled: Boolean = false,
    val tokenValue: String = "",
    val tokenShown: Boolean = false,
    val tokenBusy: Boolean = false,
    val confirmTokenReset: Boolean = false,
    val confirmTokenDisable: Boolean = false,
    // ---- 当前登录用户与角色 ----
    val meUsername: String = "",
    val meRole: String = "",
    val roleLoaded: Boolean = false,
    // ---- 修改用户名 ----
    val usernameDialogOpen: Boolean = false,
    val usernameInput: String = "",
    val usernameBusy: Boolean = false,
    val usernameErr: String? = null,
    // ---- TLS / HTTPS ----
    val tlsLoading: Boolean = false,
    val tlsStatus: TlsStatusInfo? = null,
    val tlsLoadErr: String? = null,
    val tlsMode: String = "builtin",
    val tlsExtraIps: String = "",
    val tlsExtraDns: String = "",
    val tlsCaCert: String = "",
    val tlsCaKey: String = "",
    val tlsAcmeDomain: String = "",
    val tlsAcmeEmail: String = "",
    val tlsCertPem: String = "",
    val tlsKeyPem: String = "",
    val tlsBusy: Boolean = false,
    val tlsErr: String? = null,
    val confirmTlsApply: Boolean = false,
    val tlsRestarting: Boolean = false,
    val tlsRestartSeconds: Int = 0,
    val tlsRestartTimedOut: Boolean = false,
    // ---- 面板在线自升级 ----
    val upgradeCheckBusy: Boolean = false,
    val upgradeCheck: UpgradeCheckResp? = null,
    val upgradeErr: String? = null,
    val confirmUpgradeApply: Boolean = false,
    val upgradePolling: Boolean = false,
    val upgradeProgress: UpgradeProgressInfo? = null,
    val upgradeRestarting: Boolean = false,
    val upgradeRestartSeconds: Int = 0,
    val upgradeRestartTimedOut: Boolean = false,
    // ---- 面板数据备份 / 恢复 / 回滚 ----
    val backupBusy: Boolean = false,
    val backupErr: String? = null,
    val restoreItemDb: Boolean = true,
    val restoreItemConfig: Boolean = true,
    val restoreItemCerts: Boolean = true,
    val confirmRestoreUri: String? = null,
    val restoreFileName: String = "",
    val restoreFileSize: Long = -1L,
    val restoreBusy: Boolean = false,
    val restoreErr: String? = null,
    val restoreTask: String = "",
    val restoreStatus: String = "",
    val restorePhase: String = "",
    val restoreManual: Boolean = false,
    val restorePolling: Boolean = false,
    val restoreConnLost: Boolean = false,
    val confirmRollback: Boolean = false,
    val rollbackBusy: Boolean = false,
    // ---- 会话自动踢出策略（仅 admin） ----
    val sessionPolicyLoading: Boolean = false,
    val sessionOfflineMinutes: String = "0",
    val sessionNotLoginMinutes: String = "0",
    val sessionPolicyBusy: Boolean = false,
    val sessionPolicyErr: String? = null,
    // ---- 开放 API Token（仅 admin，与 MCP Token 独立） ----
    val apiTokenLoading: Boolean = false,
    val apiTokenLoaded: Boolean = false,
    val apiTokenLoadErr: String? = null,
    val apiTokenEnabled: Boolean = false,
    val apiTokenMode: String = "full",
    val apiTokenScopes: List<String> = emptyList(),
    val apiTokenReadonly: Boolean = false,
    val apiTokenScopesKnown: List<String> = SettingsViewModel.DEFAULT_API_SCOPES,
    val apiTokenPlain: String = "",
    val apiTokenHashed: Boolean = false,
    val apiTokenShown: Boolean = false,
    val apiTokenBusy: Boolean = false,
    val apiTokenErr: String? = null,
    val confirmApiTokenRegen: Boolean = false,
    val confirmApiTokenDisable: Boolean = false,
    // ---- APP 分发与自更新源 ----
    val appConfigLoading: Boolean = false,
    val appConfigLoaded: Boolean = false,
    val appPublicUrl: String = "",
    val appApkUrl: String = "",
    val appLatestVersion: String = "",
    val appReleaseNotes: String = "",
    val appSha256: String = "",
    val appConfigBusy: Boolean = false,
    val appConfigErr: String? = null,
)

class SettingsViewModel(
    private val server: ServerInfo,
    private val repo: SettingRepo = SettingRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {

    companion object {
        val DEFAULT_API_SCOPES = listOf(
            "status", "sites", "runtimes", "nodes", "certs", "firewall", "dbmgr", "apps",
            "tasks", "files", "term", "proc", "notify", "alerts", "audit", "s3", "dns",
            "setting", "auth", "mcp", "vulnscan",
        )
        val TLS_MODES = listOf("builtin", "ca", "acme", "upload")
        val USERNAME_RE = Regex("^[A-Za-z0-9_-]{3,64}$")
        /** 后端 main.go 全局 MaxBytesReader 上限为 64MiB（panel-restore 未豁免），预留 multipart 开销限制文件 63MiB。 */
        const val MAX_RESTORE_BYTES = 63L * 1024L * 1024L
    }

    private val _ui = MutableStateFlow(SettingsUiState())
    val ui: StateFlow<SettingsUiState> = _ui.asStateFlow()

    private var tlsRestartJob: Job? = null
    private var upgradePollJob: Job? = null
    private var upgradeRestartJob: Job? = null
    private var restoreStatusJob: Job? = null

    init {
        loadPanelAndBrand()
        loadTlsStatus()
        loadAppConfig()
        loadCurrentUser()
    }

    private fun isAdmin(): Boolean = _ui.value.meRole == "admin"
    private fun isViewer(): Boolean = _ui.value.meRole == "viewer"

    fun loadCurrentUser() {
        viewModelScope.launch {
            when (val r = safeCall { authRepo.me(server) }) {
                is ApiResult.Success -> {
                    val role = r.value.role
                    _ui.update { it.copy(meUsername = r.value.username, meRole = role, roleLoaded = true) }
                    loadMcpStatus() // 内部按角色判断：非 admin 直接置为非加载态并跳过受限请求
                    if (role == "admin") {
                        loadSessionPolicy()
                        loadApiToken()
                    }
                    if (role != "viewer") checkRunningUpgrade()
                }
                is ApiResult.Failure -> {
                    // 角色读取失败不重复弹错（401 已由 safeCall 统一处理），角色门禁保持保守
                    if (!r.isUnauthorized) {
                        _ui.update { it.copy(roleLoaded = false) }
                        loadMcpStatus()
                    }
                }
            }
        }
    }

    fun refreshAll() {
        loadPanelAndBrand()
        loadTlsStatus()
        loadAppConfig()
        if (_ui.value.meRole != "viewer") loadMcpStatus()
        if (isAdmin()) {
            loadSessionPolicy()
            loadApiToken()
        }
        if (_ui.value.restoreTask.isNotBlank()) refreshRestoreStatus()
    }

    fun loadPanelAndBrand() {
        _ui.update { it.copy(infoErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.panelInfo(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(panelInfo = r.value) }
                is ApiResult.Failure -> if (!r.isUnauthorized) _ui.update { it.copy(infoErr = r.message) }
            }
            when (val r = safeCall { repo.brandInfo(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(brand = r.value, brandName = r.value.name) }
                is ApiResult.Failure -> if (!r.isUnauthorized) _ui.update { it.copy(infoErr = r.message) }
            }
        }
    }

    // ---- 品牌名称（失败保留输入） ----

    fun onBrandNameChange(v: String) {
        _ui.update { it.copy(brandName = v, brandErr = null) }
    }

    fun saveBrandName() {
        if (_ui.value.brandBusy || isViewer()) return
        val input = _ui.value.brandName
        _ui.update { it.copy(brandBusy = true, brandErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.setBrandName(server, input.trim()) }) {
                is ApiResult.Success -> {
                    _ui.update { s ->
                        val returned = r.value?.name?.trim()
                        s.copy(
                            brandBusy = false,
                            brandErr = null,
                            brand = r.value ?: s.brand,
                            brandName = if (!returned.isNullOrEmpty()) returned else s.brandName,
                        )
                    }
                    toast("已保存品牌名称", NoticeKind.Success)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { it.copy(brandBusy = false, brandErr = r.message) }
                } else {
                    _ui.update { it.copy(brandBusy = false) }
                }
            }
        }
    }

    // ---- 修改密码（≥8 位本地校验 + 卡内 ErrorBanner） ----

    fun onOldPwdChange(v: String) = _ui.update { it.copy(oldPwd = v, pwdErr = null) }
    fun onNewPwdChange(v: String) = _ui.update { it.copy(newPwd = v, pwdErr = null) }
    fun onConfirmPwdChange(v: String) = _ui.update { it.copy(confirmPwd = v, pwdErr = null) }

    fun changePassword() {
        val s = _ui.value
        if (s.pwdBusy || isViewer()) return
        val err = when {
            s.oldPwd.isBlank() -> "请填写当前密码"
            Validators.passwordLengthError(s.newPwd) != null -> Validators.passwordLengthError(s.newPwd)
            s.newPwd != s.confirmPwd -> "两次输入的新密码不一致"
            else -> null
        }
        if (err != null) {
            _ui.update { it.copy(pwdErr = err) }
            return
        }
        _ui.update { it.copy(pwdBusy = true, pwdErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.changePassword(server, s.oldPwd, s.newPwd) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(pwdBusy = false, oldPwd = "", newPwd = "", confirmPwd = "", pwdErr = null) }
                    toast("密码已修改", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(pwdBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(pwdErr = r.message) }
                }
            }
        }
    }

    // ---- MCP Token（/api/mcp/token，AI 工具接入，与开放 API Token 独立） ----

    fun loadMcpStatus() {
        if (_ui.value.roleLoaded && _ui.value.meRole != "admin") {
            _ui.update { it.copy(mcpLoading = false, mcpLoaded = false, mcpLoadErr = null) }
            return
        }
        _ui.update { it.copy(mcpLoading = true, mcpLoadErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.mcpTokenStatus(server) }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(
                        mcpLoading = false,
                        mcpLoaded = true,
                        mcpLoadErr = null,
                        tokenEnabled = r.value.enabled,
                        tokenValue = r.value.token,
                        tokenShown = false,
                    )
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(
                        mcpLoading = false,
                        mcpLoaded = false,
                        mcpLoadErr = if (r.isUnauthorized) null else r.message,
                    )
                }
            }
        }
    }

    fun toggleTokenShown() {
        if (_ui.value.tokenValue.isBlank()) return
        _ui.update { it.copy(tokenShown = !it.tokenShown) }
    }

    fun onTokenCopied() {
        toast("MCP Token 已复制到剪贴板", NoticeKind.Success)
    }

    fun requestTokenReset() {
        if (_ui.value.tokenBusy || isViewer()) return
        _ui.update { it.copy(confirmTokenReset = true) }
    }

    fun dismissTokenReset() {
        if (_ui.value.tokenBusy) return
        _ui.update { it.copy(confirmTokenReset = false) }
    }

    fun confirmTokenReset() {
        if (_ui.value.tokenBusy || isViewer()) return
        _ui.update { it.copy(confirmTokenReset = false) }
        generateToken()
    }

    private fun generateToken() {
        if (_ui.value.tokenBusy || isViewer()) return
        _ui.update { it.copy(tokenBusy = true, mcpActionErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.mcpTokenGenerate(server) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            tokenBusy = false,
                            tokenEnabled = true,
                            tokenValue = r.value,
                            tokenShown = false,
                            mcpActionErr = null,
                        )
                    }
                    toast("MCP Token 已生成，默认已隐藏，可点击眼睛图标查看", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(tokenBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(mcpActionErr = r.message) }
                }
            }
        }
    }

    fun requestTokenDisable() {
        if (_ui.value.tokenBusy || !_ui.value.tokenEnabled || isViewer()) return
        _ui.update { it.copy(confirmTokenDisable = true) }
    }

    fun dismissTokenDisable() {
        if (_ui.value.tokenBusy) return
        _ui.update { it.copy(confirmTokenDisable = false) }
    }

    fun confirmTokenDisable() {
        if (_ui.value.tokenBusy || isViewer()) return
        _ui.update { it.copy(confirmTokenDisable = false) }
        _ui.update { it.copy(tokenBusy = true, mcpActionErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.mcpTokenDisable(server) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            tokenBusy = false,
                            tokenEnabled = false,
                            tokenValue = "",
                            tokenShown = false,
                            mcpActionErr = null,
                        )
                    }
                    toast("已禁用 MCP Token", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(tokenBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(mcpActionErr = r.message) }
                }
            }
        }
    }

    // ---- 修改当前用户名（当前用户自己的 token，后端允许非 viewer） ----

    fun openUsernameDialog() {
        if (isViewer() || _ui.value.usernameBusy) return
        _ui.update { it.copy(usernameDialogOpen = true, usernameInput = it.meUsername, usernameErr = null) }
    }

    fun dismissUsernameDialog() {
        if (_ui.value.usernameBusy) return
        _ui.update { it.copy(usernameDialogOpen = false, usernameErr = null) }
    }

    fun onUsernameInput(v: String) = _ui.update { it.copy(usernameInput = v, usernameErr = null) }

    fun submitUsernameChange() {
        val s = _ui.value
        if (s.usernameBusy || isViewer()) return
        val name = s.usernameInput.trim()
        if (!USERNAME_RE.matches(name)) {
            _ui.update { it.copy(usernameErr = "用户名须为 3~64 位字母、数字、下划线或短横线") }
            return
        }
        _ui.update { it.copy(usernameBusy = true, usernameErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.changeUsername(server, name) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(usernameBusy = false, usernameDialogOpen = false, meUsername = r.value, usernameErr = null) }
                    toast("用户名已修改为 $name", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(usernameBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(usernameErr = r.message) }
                }
            }
        }
    }

    // ---- 面板 HTTPS / TLS ----

    fun loadTlsStatus() {
        _ui.update { it.copy(tlsLoading = true, tlsLoadErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.tlsStatus(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(tlsLoading = false, tlsStatus = r.value, tlsLoadErr = null) }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { it.copy(tlsLoading = false, tlsLoadErr = r.message) }
                } else {
                    _ui.update { it.copy(tlsLoading = false) }
                }
            }
        }
    }

    fun selectTlsMode(mode: String) {
        if (mode !in TLS_MODES || _ui.value.tlsBusy || _ui.value.tlsRestarting) return
        _ui.update { it.copy(tlsMode = mode, tlsErr = null) }
    }

    fun onTlsExtraIpsChange(v: String) = _ui.update { it.copy(tlsExtraIps = v, tlsErr = null) }
    fun onTlsExtraDnsChange(v: String) = _ui.update { it.copy(tlsExtraDns = v, tlsErr = null) }
    fun onTlsCaCertChange(v: String) = _ui.update { it.copy(tlsCaCert = v, tlsErr = null) }
    fun onTlsCaKeyChange(v: String) = _ui.update { it.copy(tlsCaKey = v, tlsErr = null) }
    fun onTlsAcmeDomainChange(v: String) = _ui.update { it.copy(tlsAcmeDomain = v, tlsErr = null) }
    fun onTlsAcmeEmailChange(v: String) = _ui.update { it.copy(tlsAcmeEmail = v, tlsErr = null) }
    fun onTlsCertPemChange(v: String) = _ui.update { it.copy(tlsCertPem = v, tlsErr = null) }
    fun onTlsKeyPemChange(v: String) = _ui.update { it.copy(tlsKeyPem = v, tlsErr = null) }

    private fun csvList(s: String): List<String> =
        s.split(',', '，', '\n', ' ', ';').map { it.trim() }.filter { it.isNotEmpty() }.distinct()

    fun requestTlsApply() {
        val s = _ui.value
        if (s.tlsBusy || s.tlsRestarting || isViewer()) return
        val err = when (s.tlsMode) {
            "ca" -> when {
                s.tlsCaCert.isBlank() != s.tlsCaKey.isBlank() -> "自定义 CA 模式下，CA 证书 PEM 与 CA 私钥 PEM 需同时填写（或全部留空复用已保存 CA）"
                s.tlsCaCert.isBlank() && s.tlsStatus?.has_ca != true -> "当前服务器未保存自定义 CA，请填写 CA 证书与 CA 私钥 PEM"
                else -> null
            }
            "acme" -> if (s.tlsAcmeDomain.isBlank()) "请填写要签发的域名或公网 IP" else null
            "upload" -> if (s.tlsCertPem.isBlank() || s.tlsKeyPem.isBlank()) "请同时提供证书（PEM）与私钥（PEM）" else null
            else -> null
        }
        if (err != null) {
            _ui.update { it.copy(tlsErr = err) }
            return
        }
        _ui.update { it.copy(confirmTlsApply = true, tlsErr = null) }
    }

    fun dismissTlsApply() {
        if (_ui.value.tlsBusy) return
        _ui.update { it.copy(confirmTlsApply = false) }
    }

    fun confirmTlsApply() {
        val s = _ui.value
        if (s.tlsBusy || s.tlsRestarting || isViewer()) return
        _ui.update { it.copy(confirmTlsApply = false, tlsBusy = true, tlsErr = null, tlsRestartTimedOut = false) }
        viewModelScope.launch {
            when (val r = safeCall {
                repo.tlsApply(
                    server = server,
                    mode = s.tlsMode,
                    caCert = s.tlsCaCert.trim(),
                    caKey = s.tlsCaKey.trim(),
                    certPem = s.tlsCertPem.trim(),
                    keyPem = s.tlsKeyPem.trim(),
                    extraIps = csvList(s.tlsExtraIps),
                    extraDns = csvList(s.tlsExtraDns),
                    acmeDomain = s.tlsAcmeDomain.trim(),
                    acmeEmail = s.tlsAcmeEmail.trim(),
                )
            }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(tlsBusy = false) }
                    toast("HTTPS 配置已提交，面板服务即将重启", NoticeKind.Success)
                    startTlsRestartWait()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(tlsBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(tlsErr = r.message) }
                }
            }
        }
    }

    private suspend fun probeOnce(): PanelInfo? {
        val r = safeCall { repo.probePanelInfo(server) }
        return (r as? ApiResult.Success)?.value
    }

    private fun startTlsRestartWait() {
        tlsRestartJob?.cancel()
        _ui.update { it.copy(tlsRestarting = true, tlsRestartSeconds = 0, tlsRestartTimedOut = false) }
        tlsRestartJob = viewModelScope.launch {
            val startAt = System.currentTimeMillis()
            val deadline = startAt + 60_000L
            while (System.currentTimeMillis() < deadline) {
                delay(3_000)
                val elapsed = ((System.currentTimeMillis() - startAt) / 1000L).toInt()
                _ui.update { it.copy(tlsRestartSeconds = elapsed) }
                val info = probeOnce()
                if (info != null) {
                    _ui.update { it.copy(tlsRestarting = false, tlsRestartSeconds = 0, tlsRestartTimedOut = false, panelInfo = info) }
                    toast("面板已重启并恢复连接", NoticeKind.Success)
                    loadPanelAndBrand()
                    loadTlsStatus()
                    return@launch
                }
            }
            _ui.update { it.copy(tlsRestarting = false, tlsRestartTimedOut = true) }
            toast("未在 60 秒内自动恢复连接：如更换了证书域名或入口，请手动检查面板地址连接", NoticeKind.Info)
        }
    }

    fun refreshTlsStatusManual() {
        tlsRestartJob?.cancel()
        _ui.update { it.copy(tlsRestarting = false, tlsRestartTimedOut = false) }
        loadPanelAndBrand()
        loadTlsStatus()
    }

    // ---- 面板在线自升级 ----

    private fun checkRunningUpgrade() {
        viewModelScope.launch {
            when (val r = safeCall { repo.upgradeProgress(server) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(upgradeProgress = r.value) }
                    if (r.value.running && !_ui.value.upgradePolling) {
                        _ui.update { it.copy(upgradePolling = true) }
                        startUpgradeProgressPolling()
                    }
                }
                is ApiResult.Failure -> Unit
            }
        }
    }

    fun checkUpgrade() {
        if (_ui.value.upgradeCheckBusy || _ui.value.upgradePolling || isViewer()) return
        _ui.update { it.copy(upgradeCheckBusy = true, upgradeErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.upgradeCheck(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(upgradeCheckBusy = false, upgradeCheck = r.value, upgradeErr = null) }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(upgradeCheckBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(upgradeErr = r.message) }
                }
            }
        }
    }

    fun requestUpgradeApply() {
        val s = _ui.value
        if (s.upgradePolling || s.upgradeRestarting || s.upgradeCheckBusy || isViewer()) return
        val c = s.upgradeCheck ?: run {
            _ui.update { it.copy(upgradeErr = "请先点击「检查面板更新」获取升级包信息") }
            return
        }
        val urls = c.urls.map { it.trim() }.filter { it.isNotEmpty() }
            .ifEmpty { listOfNotNull(c.binary_url.trim().takeIf { it.isNotEmpty() }) }
        val err = when {
            urls.isEmpty() -> "升级清单未提供下载地址，无法升级"
            c.sha256.isBlank() -> "缺少 SHA256 校验和，已拒绝升级（请在升级清单中提供 sha256）"
            urls.any { !it.startsWith("https://", ignoreCase = true) } -> "升级包下载地址必须全部以 https:// 开头"
            else -> null
        }
        if (err != null) {
            _ui.update { it.copy(upgradeErr = err) }
            toast(err, NoticeKind.Error)
            return
        }
        _ui.update { it.copy(confirmUpgradeApply = true, upgradeErr = null) }
    }

    fun dismissUpgradeApply() {
        if (_ui.value.upgradePolling) return
        _ui.update { it.copy(confirmUpgradeApply = false) }
    }

    fun confirmUpgradeApply() {
        val s = _ui.value
        val c = s.upgradeCheck
        if (c == null || s.upgradePolling || isViewer()) return
        val urls = c.urls.map { it.trim() }.filter { it.isNotEmpty() }
            .ifEmpty { listOf(c.binary_url.trim()).filter { it.isNotEmpty() } }
        if (c.sha256.isBlank() || urls.isEmpty() || urls.any { !it.startsWith("https://", ignoreCase = true) }) {
            _ui.update { it.copy(confirmUpgradeApply = false, upgradeErr = "升级参数校验失败：需非空 sha256 且全部 urls 为 https:// 地址") }
            return
        }
        _ui.update { it.copy(confirmUpgradeApply = false) }
        viewModelScope.launch {
            when (val r = safeCall { repo.upgradeApply(server, urls, c.sha256.trim(), c.encoding, c.binary_url.trim().ifEmpty { urls.first() }) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            upgradePolling = true,
                            upgradeErr = null,
                            upgradeRestartTimedOut = false,
                            upgradeProgress = UpgradeProgressInfo(running = true, stage = "download", percent = 0),
                        )
                    }
                    toast("面板升级已受理：正在下载升级包", NoticeKind.Success)
                    startUpgradeProgressPolling()
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) {
                        _ui.update { it.copy(upgradeErr = r.message) }
                        toast(r.message, NoticeKind.Error)
                    }
                }
            }
        }
    }

    private fun startUpgradeProgressPolling() {
        upgradePollJob?.cancel()
        upgradePollJob = viewModelScope.launch {
            val deadline = System.currentTimeMillis() + 10 * 60_000L
            var failCount = 0
            while (System.currentTimeMillis() < deadline) {
                when (val r = safeCall { repo.upgradeProgress(server) }) {
                    is ApiResult.Success -> {
                        failCount = 0
                        val p = r.value
                        _ui.update { it.copy(upgradeProgress = p) }
                        if (p.stage == "error" || (p.err.isNotBlank() && !p.running && p.stage != "restart" && p.stage != "done")) {
                            _ui.update { it.copy(upgradePolling = false, upgradeErr = p.err.ifBlank { p.message.ifBlank { "升级失败" } }) }
                            toast(p.err.ifBlank { "面板升级失败" }, NoticeKind.Error)
                            return@launch
                        }
                        // 后端替换二进制完成后 finish("restart", ...) 将 running 置 false、stage="restart"（部分版本为 done）
                        if (p.stage == "done" || (!p.running && p.stage == "restart")) {
                            _ui.update { it.copy(upgradePolling = false) }
                            startUpgradeRestartWait()
                            return@launch
                        }
                    }
                    is ApiResult.Failure -> {
                        if (r.isUnauthorized) {
                            _ui.update { it.copy(upgradePolling = false) }
                            return@launch
                        }
                        failCount++
                        // 连续多次失败且已进入替换/重启阶段：视为面板重启断连，转入恢复探活
                        if (failCount >= 4) {
                            _ui.update { it.copy(upgradePolling = false) }
                            startUpgradeRestartWait()
                            return@launch
                        }
                    }
                }
                delay(2_000)
            }
            _ui.update { it.copy(upgradePolling = false) }
            toast("升级进度跟踪超时，请稍后手动刷新面板信息确认版本", NoticeKind.Info)
        }
    }

    private fun startUpgradeRestartWait() {
        upgradeRestartJob?.cancel()
        _ui.update { it.copy(upgradeRestarting = true, upgradeRestartSeconds = 0, upgradeRestartTimedOut = false) }
        upgradeRestartJob = viewModelScope.launch {
            val startAt = System.currentTimeMillis()
            val deadline = startAt + 90_000L
            // 先等面板开始停止（后端 restart 后 sleep 800ms 再执行重启）
            delay(2_000)
            while (System.currentTimeMillis() < deadline) {
                val elapsed = ((System.currentTimeMillis() - startAt) / 1000L).toInt()
                _ui.update { it.copy(upgradeRestartSeconds = elapsed) }
                val info = probeOnce()
                if (info != null && elapsed >= 5) {
                    _ui.update {
                        val doneProg = it.upgradeProgress?.copy(running = false, stage = "done", percent = 100, message = "升级完成")
                        it.copy(
                            upgradeRestarting = false,
                            upgradeRestartTimedOut = false,
                            upgradeProgress = doneProg,
                            panelInfo = info,
                        )
                    }
                    toast("面板升级完成并已恢复连接（当前 ${info.version}）", NoticeKind.Success)
                    loadPanelAndBrand()
                    loadTlsStatus()
                    return@launch
                }
                delay(3_000)
            }
            _ui.update { it.copy(upgradeRestarting = false, upgradeRestartTimedOut = true) }
            toast("面板尚未在原地址恢复连接，请稍后手动刷新状态", NoticeKind.Info)
        }
    }

    fun refreshAfterUpgradeRestart() {
        upgradeRestartJob?.cancel()
        _ui.update { it.copy(upgradeRestarting = false, upgradeRestartTimedOut = false) }
        loadPanelAndBrand()
    }

    // ---- 面板数据备份 / 恢复 / 回滚（仅 admin） ----

    fun saveBackupToUri(context: Context, uri: Uri) {
        if (_ui.value.backupBusy || !isAdmin()) return
        val appCtx = context.applicationContext
        _ui.update { it.copy(backupBusy = true, backupErr = null) }
        viewModelScope.launch {
            when (val r = safeCall {
                val out = appCtx.contentResolver.openOutputStream(uri, "w")
                    ?: throw ApiException(-1, "无法打开所选导出文件")
                out.use { repo.panelBackup(server, it) }
            }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(backupBusy = false) }
                    val mb = String.format(Locale.US, "%.2f", r.value / (1024.0 * 1024.0))
                    toast("面板备份已导出（${mb} MB）", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(backupBusy = false) }
                    if (!r.isUnauthorized) {
                        _ui.update { it.copy(backupErr = r.message) }
                        toast(r.message, NoticeKind.Error)
                    }
                }
            }
        }
    }

    fun toggleRestoreItem(item: String) {
        if (_ui.value.restoreBusy) return
        _ui.update {
            when (item) {
                "db" -> it.copy(restoreItemDb = !it.restoreItemDb)
                "config" -> it.copy(restoreItemConfig = !it.restoreItemConfig)
                "certs" -> it.copy(restoreItemCerts = !it.restoreItemCerts)
                else -> it
            }
        }
    }

    fun onRestoreFilePicked(context: Context, uri: Uri) {
        if (!isAdmin() || _ui.value.restoreBusy) return
        val appCtx = context.applicationContext
        viewModelScope.launch {
            val info = withContext(Dispatchers.IO) {
                runCatching {
                    var name = "panel-backup.zip"
                    var size = -1L
                    appCtx.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { c ->
                        if (c.moveToFirst()) {
                            val ni = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                            val si = c.getColumnIndex(OpenableColumns.SIZE)
                            if (ni >= 0 && !c.isNull(ni)) name = c.getString(ni)
                            if (si >= 0 && !c.isNull(si)) size = c.getLong(si)
                        }
                    }
                    name to size
                }.getOrElse { "panel-backup.zip" to -1L }
            }
            if (info.second > MAX_RESTORE_BYTES) {
                _ui.update { it.copy(restoreErr = "备份包大小超过 63MB 安全上限（后端单次请求体上限 64MiB，需预留 multipart 开销），请精简后重试") }
                toast("备份包超过 63MB 安全上传上限", NoticeKind.Error)
                return@launch
            }
            _ui.update {
                it.copy(
                    confirmRestoreUri = uri.toString(),
                    restoreFileName = info.first,
                    restoreFileSize = info.second,
                    restoreErr = null,
                )
            }
        }
    }

    fun dismissRestoreConfirm() {
        if (_ui.value.restoreBusy) return
        _ui.update { it.copy(confirmRestoreUri = null) }
    }

    fun selectedRestoreItems(): List<String> {
        val s = _ui.value
        return buildList {
            if (s.restoreItemDb) add("db")
            if (s.restoreItemConfig) add("config")
            if (s.restoreItemCerts) add("certs")
        }
    }

    fun confirmRestore(context: Context) {
        if (!isAdmin() || _ui.value.restoreBusy) return
        val s = _ui.value
        val uriStr = s.confirmRestoreUri ?: return
        val items = selectedRestoreItems()
        if (items.isEmpty()) {
            _ui.update { it.copy(confirmRestoreUri = null, restoreErr = "请至少勾选一个恢复项（数据库/配置/证书）") }
            return
        }
        val appCtx = context.applicationContext
        val uri = Uri.parse(uriStr)
        val fileName = s.restoreFileName.ifBlank { "panel-backup.zip" }
        val fileSize = s.restoreFileSize
        _ui.update { it.copy(confirmRestoreUri = null, restoreBusy = true, restoreErr = null) }
        viewModelScope.launch {
            when (val r = safeCall {
                repo.panelRestore(
                    server = server,
                    fileName = fileName,
                    size = fileSize,
                    opener = { appCtx.contentResolver.openInputStream(uri) ?: throw ApiException(-1, "无法读取所选备份文件") },
                    items = items,
                )
            }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(restoreBusy = false) }
                    val taskId = r.value.task
                    toast(r.value.message.ifBlank { "恢复任务已受理，面板即将停止并重启" }, NoticeKind.Success)
                    if (taskId.isNotBlank()) startRestoreStatusPolling(taskId)
                    loadTlsStatus()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(restoreBusy = false) }
                    if (!r.isUnauthorized) {
                        _ui.update { it.copy(restoreErr = r.message) }
                        toast(r.message, NoticeKind.Error)
                    }
                }
            }
        }
    }

    fun requestRollback() {
        val s = _ui.value
        if (!isAdmin() || s.rollbackBusy || s.restoreBusy || s.restorePolling) return
        val st = s.tlsStatus
        if (st != null && !st.rollback_available && st.rollback_points.isEmpty()) {
            _ui.update { it.copy(restoreErr = "当前没有可用的自动回滚点") }
            return
        }
        _ui.update { it.copy(confirmRollback = true) }
    }

    fun dismissRollback() {
        if (_ui.value.rollbackBusy) return
        _ui.update { it.copy(confirmRollback = false) }
    }

    fun confirmRollback() {
        if (!isAdmin() || _ui.value.rollbackBusy) return
        _ui.update { it.copy(confirmRollback = false, rollbackBusy = true, restoreErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.panelRestoreRollback(server) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(rollbackBusy = false) }
                    toast(r.value.message.ifBlank { "回滚已受理，面板即将重启" }, NoticeKind.Success)
                    if (r.value.task.isNotBlank()) startRestoreStatusPolling(r.value.task)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(rollbackBusy = false) }
                    if (!r.isUnauthorized) {
                        _ui.update { it.copy(restoreErr = r.message) }
                        toast(r.message, NoticeKind.Error)
                    }
                }
            }
        }
    }

    private fun startRestoreStatusPolling(task: String) {
        restoreStatusJob?.cancel()
        _ui.update {
            it.copy(
                restoreTask = task,
                restoreStatus = "accepted",
                restorePhase = "",
                restoreManual = false,
                restorePolling = true,
                restoreConnLost = false,
                restoreErr = null,
            )
        }
        restoreStatusJob = viewModelScope.launch {
            val deadline = System.currentTimeMillis() + 5 * 60_000L
            var failCount = 0
            while (System.currentTimeMillis() < deadline) {
                delay(3_000)
                when (val r = safeCall { repo.panelRestoreStatus(server, task) }) {
                    is ApiResult.Success -> {
                        failCount = 0
                        val st = r.value
                        _ui.update {
                            it.copy(
                                restoreStatus = st.status,
                                restorePhase = st.phase,
                                restoreManual = st.manual,
                                restoreConnLost = false,
                            )
                        }
                        when {
                            st.status == "success" || st.phase == "success" -> {
                                _ui.update { it.copy(restorePolling = false) }
                                toast("数据恢复已完成，面板已重新上线", NoticeKind.Success)
                                loadPanelAndBrand()
                                loadTlsStatus()
                                return@launch
                            }
                            st.status == "failure" || st.manual -> {
                                val msg = "恢复任务结束但未成功（status=${st.status.ifBlank { "-" }}，phase=${st.phase.ifBlank { "-" }}），请检查服务器恢复日志或使用回滚点"
                                _ui.update { it.copy(restorePolling = false, restoreErr = msg) }
                                return@launch
                            }
                        }
                    }
                    is ApiResult.Failure -> {
                        if (r.isUnauthorized) {
                            _ui.update { it.copy(restorePolling = false) }
                            return@launch
                        }
                        failCount++
                        // 面板停止/重启期间请求失败属预期现象：标记连接中断并继续轮询
                        if (failCount >= 2) _ui.update { it.copy(restoreConnLost = true) }
                    }
                }
            }
            _ui.update { it.copy(restorePolling = false) }
        }
    }

    fun refreshRestoreStatus() {
        val task = _ui.value.restoreTask
        if (task.isBlank()) return
        viewModelScope.launch {
            when (val r = safeCall { repo.panelRestoreStatus(server, task) }) {
                is ApiResult.Success -> {
                    val st = r.value
                    val terminal = st.status == "success" || st.phase == "success" || st.status == "failure" || st.manual
                    _ui.update {
                        it.copy(
                            restoreStatus = st.status,
                            restorePhase = st.phase,
                            restoreManual = st.manual,
                            restoreConnLost = false,
                            restorePolling = if (terminal) false else it.restorePolling,
                        )
                    }
                    if (!terminal && !_ui.value.restorePolling) startRestoreStatusPolling(task)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) {
                    _ui.update { it.copy(restoreConnLost = true) }
                }
            }
        }
    }

    // ---- 会话自动踢出策略（仅 admin） ----

    fun loadSessionPolicy() {
        if (_ui.value.sessionPolicyLoading || !isAdmin()) return
        _ui.update { it.copy(sessionPolicyLoading = true, sessionPolicyErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.sessionPolicy(server) }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(
                        sessionPolicyLoading = false,
                        sessionOfflineMinutes = r.value.offline_minutes.toString(),
                        sessionNotLoginMinutes = r.value.not_login_minutes.toString(),
                    )
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(sessionPolicyLoading = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(sessionPolicyErr = r.message) }
                }
            }
        }
    }

    fun onSessionOfflineChange(v: String) =
        _ui.update { it.copy(sessionOfflineMinutes = v.filter { c -> c.isDigit() }.take(5), sessionPolicyErr = null) }

    fun onSessionNotLoginChange(v: String) =
        _ui.update { it.copy(sessionNotLoginMinutes = v.filter { c -> c.isDigit() }.take(5), sessionPolicyErr = null) }

    fun saveSessionPolicy() {
        val s = _ui.value
        if (s.sessionPolicyBusy || !isAdmin()) return
        val off = s.sessionOfflineMinutes.trim().toIntOrNull()
        val nl = s.sessionNotLoginMinutes.trim().toIntOrNull()
        if (off == null || nl == null || !(off == 0 || off in 10..2880) || !(nl == 0 || nl in 10..2880)) {
            _ui.update { it.copy(sessionPolicyErr = "两个字段均须为 0（不启用）或 10~2880 范围内的整数分钟") }
            return
        }
        _ui.update { it.copy(sessionPolicyBusy = true, sessionPolicyErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.setSessionPolicy(server, off, nl) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            sessionPolicyBusy = false,
                            sessionOfflineMinutes = r.value.offline_minutes.toString(),
                            sessionNotLoginMinutes = r.value.not_login_minutes.toString(),
                        )
                    }
                    toast("会话自动踢出策略已保存", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(sessionPolicyBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(sessionPolicyErr = r.message) }
                }
            }
        }
    }

    // ---- 开放 API Token（仅 admin，/api/setting/api-token） ----

    fun loadApiToken() {
        if (!isAdmin()) return
        _ui.update { it.copy(apiTokenLoading = true, apiTokenLoadErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.apiTokenStatus(server) }) {
                is ApiResult.Success -> {
                    val v = r.value
                    _ui.update {
                        it.copy(
                            apiTokenLoading = false,
                            apiTokenLoaded = true,
                            apiTokenLoadErr = null,
                            apiTokenEnabled = v.enabled,
                            apiTokenMode = if (v.mode == "custom") "custom" else "full",
                            apiTokenScopes = v.scopes,
                            apiTokenReadonly = v.readonly,
                            apiTokenScopesKnown = v.scopes_known.ifEmpty { DEFAULT_API_SCOPES },
                            apiTokenPlain = v.token,
                            apiTokenHashed = v.hashed,
                            apiTokenShown = false,
                        )
                    }
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(apiTokenLoading = false, apiTokenLoaded = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(apiTokenLoadErr = r.message) }
                }
            }
        }
    }

    fun onApiTokenModeChange(mode: String) {
        if (mode != "full" && mode != "custom") return
        _ui.update { it.copy(apiTokenMode = mode, apiTokenErr = null) }
    }

    fun toggleApiTokenScope(scope: String) {
        _ui.update {
            val cur = it.apiTokenScopes
            it.copy(apiTokenScopes = if (scope in cur) cur - scope else cur + scope, apiTokenErr = null)
        }
    }

    fun onApiTokenReadonlyChange(v: Boolean) = _ui.update { it.copy(apiTokenReadonly = v) }

    fun requestApiTokenGenerate() {
        if (!isAdmin() || _ui.value.apiTokenBusy) return
        if (_ui.value.apiTokenEnabled) _ui.update { it.copy(confirmApiTokenRegen = true) }
        else performApiTokenGenerate()
    }

    fun dismissApiTokenRegen() {
        if (_ui.value.apiTokenBusy) return
        _ui.update { it.copy(confirmApiTokenRegen = false) }
    }

    fun confirmApiTokenRegen() {
        if (!isAdmin() || _ui.value.apiTokenBusy) return
        _ui.update { it.copy(confirmApiTokenRegen = false) }
        performApiTokenGenerate()
    }

    private fun performApiTokenGenerate() {
        val s = _ui.value
        if (!isAdmin() || s.apiTokenBusy) return
        _ui.update { it.copy(apiTokenBusy = true, apiTokenErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.apiTokenGenerate(server, s.apiTokenMode, s.apiTokenScopes, s.apiTokenReadonly) }) {
                is ApiResult.Success -> {
                    val v = r.value
                    _ui.update {
                        it.copy(
                            apiTokenBusy = false,
                            apiTokenLoaded = true,
                            apiTokenEnabled = true,
                            apiTokenMode = if (v.mode == "custom") "custom" else s.apiTokenMode,
                            apiTokenScopes = if (v.mode == "custom") v.scopes else it.apiTokenScopes,
                            apiTokenReadonly = v.readonly,
                            apiTokenScopesKnown = v.scopes_known.ifEmpty { it.apiTokenScopesKnown },
                            apiTokenPlain = v.token,
                            apiTokenHashed = v.hashed,
                            apiTokenShown = v.token.isNotBlank(), // 新生成的明文本次直接展示并提示保存
                            apiTokenErr = null,
                        )
                    }
                    toast("开放 API Token 已生成！请立即复制保存（服务端仅保存哈希，无法再次查看明文）", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(apiTokenBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(apiTokenErr = r.message) }
                }
            }
        }
    }

    fun saveApiTokenPerm() {
        val s = _ui.value
        if (!isAdmin() || s.apiTokenBusy || !s.apiTokenEnabled) return
        _ui.update { it.copy(apiTokenBusy = true, apiTokenErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.apiTokenUpdatePerm(server, s.apiTokenMode, s.apiTokenScopes, s.apiTokenReadonly) }) {
                is ApiResult.Success -> {
                    val v = r.value
                    _ui.update {
                        it.copy(
                            apiTokenBusy = false,
                            apiTokenEnabled = v.enabled,
                            apiTokenMode = if (v.mode == "custom") "custom" else "full",
                            apiTokenScopes = v.scopes,
                            apiTokenReadonly = v.readonly,
                            // 哈希存储的 Token 在 PUT 响应中 token 为空，保留内存中已有的明文不误清空
                            apiTokenPlain = v.token.ifBlank { it.apiTokenPlain },
                            apiTokenHashed = v.hashed || (v.token.isBlank() && it.apiTokenPlain.isBlank()),
                            apiTokenErr = null,
                        )
                    }
                    toast("开放 API Token 权限已更新（Token 值未改变）", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(apiTokenBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(apiTokenErr = r.message) }
                }
            }
        }
    }

    fun requestApiTokenDisable() {
        if (!isAdmin() || _ui.value.apiTokenBusy || !_ui.value.apiTokenEnabled) return
        _ui.update { it.copy(confirmApiTokenDisable = true) }
    }

    fun dismissApiTokenDisable() {
        if (_ui.value.apiTokenBusy) return
        _ui.update { it.copy(confirmApiTokenDisable = false) }
    }

    fun confirmApiTokenDisable() {
        if (!isAdmin() || _ui.value.apiTokenBusy || !_ui.value.apiTokenEnabled) return
        _ui.update { it.copy(confirmApiTokenDisable = false, apiTokenBusy = true, apiTokenErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.apiTokenDisable(server) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            apiTokenBusy = false,
                            apiTokenEnabled = false,
                            apiTokenPlain = "",
                            apiTokenHashed = false,
                            apiTokenShown = false,
                        )
                    }
                    toast("已禁用开放 API Token", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(apiTokenBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(apiTokenErr = r.message) }
                }
            }
        }
    }

    fun toggleApiTokenShown() {
        if (_ui.value.apiTokenPlain.isBlank()) return
        _ui.update { it.copy(apiTokenShown = !it.apiTokenShown) }
    }

    fun onApiTokenCopied() {
        toast("开放 API Token 已复制到剪贴板", NoticeKind.Success)
    }

    // ---- APP 分发与自更新源 ----

    fun loadAppConfig() {
        _ui.update { it.copy(appConfigLoading = true, appConfigErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.appConfig(server) }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(
                        appConfigLoading = false,
                        appConfigLoaded = true,
                        appPublicUrl = r.value.public_url,
                        appApkUrl = r.value.apk_url,
                        appLatestVersion = r.value.latest_version,
                        appReleaseNotes = r.value.release_notes,
                        appSha256 = r.value.sha256,
                        appConfigErr = null,
                    )
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(appConfigLoading = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(appConfigErr = r.message) }
                }
            }
        }
    }

    fun onAppPublicUrlChange(v: String) = _ui.update { it.copy(appPublicUrl = v, appConfigErr = null) }
    fun onAppApkUrlChange(v: String) = _ui.update { it.copy(appApkUrl = v, appConfigErr = null) }
    fun onAppLatestVersionChange(v: String) = _ui.update { it.copy(appLatestVersion = v, appConfigErr = null) }
    fun onAppReleaseNotesChange(v: String) = _ui.update { it.copy(appReleaseNotes = v, appConfigErr = null) }
    fun onAppSha256Change(v: String) = _ui.update { it.copy(appSha256 = v, appConfigErr = null) }

    fun saveAppConfig() {
        val s = _ui.value
        if (s.appConfigBusy || !isAdmin()) return
        val pub = s.appPublicUrl.trim()
        val apk = s.appApkUrl.trim()
        val urlOk = { u: String -> u.isEmpty() || u.startsWith("http://", ignoreCase = true) || u.startsWith("https://", ignoreCase = true) }
        if (!urlOk(pub) || !urlOk(apk)) {
            _ui.update { it.copy(appConfigErr = "对外地址与 APK 下载地址非空时必须以 http:// 或 https:// 开头") }
            return
        }
        _ui.update { it.copy(appConfigBusy = true, appConfigErr = null) }
        viewModelScope.launch {
            val cfg = AppCfg(
                public_url = pub,
                apk_url = apk,
                latest_version = s.appLatestVersion.trim(),
                release_notes = s.appReleaseNotes,
                sha256 = s.appSha256.trim(),
            )
            when (val r = safeCall { repo.setAppConfig(server, cfg) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            appConfigBusy = false,
                            appPublicUrl = pub,
                            appApkUrl = apk,
                            appLatestVersion = cfg.latest_version,
                            appSha256 = cfg.sha256,
                            appConfigErr = null,
                        )
                    }
                    toast("APP 分发配置已保存", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(appConfigBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(appConfigErr = r.message) }
                }
            }
        }
    }
}
