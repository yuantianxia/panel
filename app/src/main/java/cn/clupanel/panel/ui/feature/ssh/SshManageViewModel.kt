package cn.clupanel.panel.ui.feature.ssh

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.ApiException
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.SshHost
import cn.clupanel.panel.data.api.SshHostFingerprint
import cn.clupanel.panel.data.api.SshKeyPair
import cn.clupanel.panel.data.api.SshConfigInfo
import cn.clupanel.panel.data.api.SshLocalStatus
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.SshOpsRepo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class SshHostFormState(
    val open: Boolean = false,
    val editingId: Long? = null,
    val name: String = "",
    val host: String = "",
    val port: String = "22",
    val username: String = "",
    val authType: String = "password",
    val password: String = "",
    val privateKey: String = "",
    val passphrase: String = "",
    val hasSavedPassword: Boolean = false,
    val hasSavedKey: Boolean = false,
    val error: String? = null,
) {
    val isEdit: Boolean get() = editingId != null
}

data class SshPasswordFormState(
    val open: Boolean = false,
    val username: String = "",
    val newPassword: String = "",
    val confirmPassword: String = "",
    val error: String? = null,
)

data class SshManageUiState(
    val checkingRole: Boolean = true,
    val role: String = "",
    val forbidden: Boolean = false,
    val tab: Int = 0,
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val status: SshLocalStatus? = null,
    val localError: String? = null,
    val configInfo: SshConfigInfo? = null,
    val configInfoLoading: Boolean = false,
    val configInfoError: String? = null,
    val hosts: List<SshHost> = emptyList(),
    val hostsLoaded: Boolean = false,
    val hostsError: String? = null,
    val query: String = "",
    val pwdAuthBusy: Boolean = false,
    val keyType: String = "ed25519",
    val keyComment: String = "",
    val keygenBusy: Boolean = false,
    val generatedKey: SshKeyPair? = null,
    val keygenError: String? = null,
    val deployPassphrase: String = "",
    val enableKeyBusy: Boolean = false,
    val deployError: String? = null,
    val keyDeployed: Boolean = false,
    val hostForm: SshHostFormState = SshHostFormState(),
    val hostBusy: Boolean = false,
    val reorderBusy: Boolean = false,
    val pwdForm: SshPasswordFormState = SshPasswordFormState(),
    val confirmPasswordChange: Boolean = false,
    val passwordBusy: Boolean = false,
    val fpHost: SshHost? = null,
    val fpInfo: SshHostFingerprint? = null,
    val fpLoading: Boolean = false,
    val fpBusy: Boolean = false,
    val fpError: String? = null,
)

class SshManageViewModel(
    private val server: ServerInfo,
    private val repo: SshOpsRepo = SshOpsRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(SshManageUiState())
    val ui: StateFlow<SshManageUiState> = _ui.asStateFlow()

    @Volatile private var loadingData = false
    @Volatile private var loadingRole = false

    private val localUserRegex = Regex("""^[a-z_][a-z0-9_-]{0,31}(\$)?$""")
    private val keyCommentRegex = Regex("""^[A-Za-z0-9@._-]{0,64}$""")

    init {
        checkRoleAndLoad()
    }

    /** 先探测角色；viewer 直接禁用且不发任何模块接口请求。 */
    private fun checkRoleAndLoad() {
        if (loadingRole) return
        loadingRole = true
        viewModelScope.launch {
            _ui.update { it.copy(checkingRole = true) }
            when (val me = safeCall { authRepo.me(server) }) {
                is ApiResult.Success -> {
                    val role = me.value.role
                    loadingRole = false
                    _ui.update {
                        it.copy(
                            role = role,
                            checkingRole = false,
                            forbidden = role == "viewer",
                            loading = role != "viewer",
                        )
                    }
                    if (role != "viewer") loadData(pull = false)
                }
                is ApiResult.Failure -> {
                    loadingRole = false
                    if (me.isUnauthorized) {
                        _ui.update { it.copy(checkingRole = false, loading = false, refreshing = false) }
                    } else {
                        // 角色接口异常时视为角色未知：尝试拉取业务数据，遇 403 再降级为权限提示
                        _ui.update { it.copy(checkingRole = false) }
                        loadData(pull = false)
                    }
                }
            }
        }
    }

    fun recheckRole() {
        if (_ui.value.role == "viewer") return
        checkRoleAndLoad()
    }

    fun refresh() {
        val s = _ui.value
        if (s.role == "viewer") {
            _ui.update { it.copy(refreshing = false) }
            return
        }
        if (s.forbidden) {
            recheckRole()
            return
        }
        loadData(pull = true)
    }

    fun setTab(index: Int) {
        _ui.update { it.copy(tab = index) }
    }

    fun setQuery(q: String) {
        _ui.update { it.copy(query = q) }
    }

    private fun isForbiddenFailure(r: ApiResult.Failure): Boolean =
        (r.cause as? ApiException)?.bizCode == 403 || r.message.contains("无权")

    private fun handleForbidden(r: ApiResult.Failure): Boolean {
        if (isForbiddenFailure(r)) {
            _ui.update { st ->
                st.copy(
                    forbidden = true,
                    loading = false,
                    refreshing = false,
                    hostForm = SshHostFormState(),
                    pwdForm = SshPasswordFormState(),
                    confirmPasswordChange = false,
                    generatedKey = null,
                    deployPassphrase = "",
                    fpHost = null,
                    fpInfo = null,
                )
            }
            return true
        }
        return false
    }

    private fun loadData(pull: Boolean) {
        if (loadingData) return
        loadingData = true
        _ui.update {
            it.copy(
                loading = !pull && !it.hostsLoaded,
                refreshing = pull || it.refreshing,
                hostsError = if (pull || !it.hostsLoaded) null else it.hostsError,
                localError = if (pull || it.status == null) null else it.localError,
            )
        }
        viewModelScope.launch {
            try {
                val hostsResult = safeCall { repo.hosts(server) }
                val statusResult = safeCall { repo.localStatus(server) }
                var nextHosts = _ui.value.hosts
                var hostsErr: String? = _ui.value.hostsError
                var hostsLoaded = _ui.value.hostsLoaded
                when (hostsResult) {
                    is ApiResult.Success -> {
                        nextHosts = hostsResult.value
                        hostsErr = null
                        hostsLoaded = true
                    }
                    is ApiResult.Failure -> {
                        if (handleForbidden(hostsResult)) return@launch
                        if (!hostsResult.isUnauthorized) hostsErr = hostsResult.message
                    }
                }

                var nextStatus = _ui.value.status
                var localErr: String? = _ui.value.localError
                when (statusResult) {
                    is ApiResult.Success -> {
                        nextStatus = statusResult.value
                        localErr = null
                    }
                    is ApiResult.Failure -> {
                        if (handleForbidden(statusResult)) return@launch
                        if (!statusResult.isUnauthorized) {
                            localErr = statusResult.message
                            if ((statusResult.cause as? ApiException)?.bizCode == 400) nextStatus = null
                        }
                    }
                }

                _ui.update {
                    it.copy(
                        hosts = nextHosts,
                        hostsLoaded = hostsLoaded,
                        hostsError = hostsErr,
                        status = nextStatus,
                        localError = localErr,
                        loading = false,
                        refreshing = false,
                    )
                }
                if (nextStatus != null) refreshConfigInfo()
            } finally {
                loadingData = false
                _ui.update { it.copy(loading = false, refreshing = false) }
            }
        }
    }

    private fun reloadHosts() {
        viewModelScope.launch {
            when (val r = safeCall { repo.hosts(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(hosts = r.value, hostsLoaded = true, hostsError = null) }
                is ApiResult.Failure -> {
                    if (handleForbidden(r)) return@launch
                    if (!r.isUnauthorized) _ui.update { it.copy(hostsError = r.message) }
                }
            }
        }
    }

    private fun reloadLocalStatus() {
        viewModelScope.launch {
            when (val r = safeCall { repo.localStatus(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(status = r.value, localError = null) }
                is ApiResult.Failure -> {
                    if (handleForbidden(r)) return@launch
                    if (!r.isUnauthorized) _ui.update { it.copy(localError = r.message) }
                }
            }
        }
        refreshConfigInfo()
    }

    fun refreshConfigInfo() {
        if (_ui.value.configInfoLoading || _ui.value.role == "viewer" || _ui.value.forbidden) return
        _ui.update { it.copy(configInfoLoading = true, configInfoError = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.configInfo(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(configInfo = r.value, configInfoLoading = false, configInfoError = null) }
                is ApiResult.Failure -> {
                    if (handleForbidden(r)) return@launch
                    _ui.update { it.copy(configInfoLoading = false, configInfoError = if (r.isUnauthorized) it.configInfoError else r.message) }
                }
            }
        }
    }

    fun copied(message: String = "已复制到剪贴板") {
        toast(message, NoticeKind.Success)
    }

    // ---- 密码登录开关 ----

    fun setPasswordAuth(enable: Boolean) {
        if (_ui.value.pwdAuthBusy || _ui.value.status == null) return
        _ui.update { it.copy(pwdAuthBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.setPasswordAuth(server, enable) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(pwdAuthBusy = false) }
                    toast(if (enable) "已开启 SSH 密码登录" else "已关闭 SSH 密码登录", NoticeKind.Success)
                    reloadLocalStatus()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(pwdAuthBusy = false) }
                    if (handleForbidden(r)) return@launch
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            }
        }
    }

    // ---- 密钥生成与部署 ----

    fun setKeyType(type: String) {
        if (type != "ed25519" && type != "rsa") return
        _ui.update { it.copy(keyType = type) }
    }

    fun setKeyComment(v: String) {
        _ui.update { it.copy(keyComment = v, keygenError = null) }
    }

    fun setDeployPassphrase(v: String) {
        _ui.update { it.copy(deployPassphrase = v, deployError = null) }
    }

    fun generateKey() {
        val st = _ui.value
        if (st.keygenBusy || st.enableKeyBusy) return
        val comment = st.keyComment.trim()
        if (!keyCommentRegex.matches(comment)) {
            _ui.update { it.copy(keygenError = "备注仅允许字母数字与 @ . _ -（最长 64 位）") }
            return
        }
        _ui.update { it.copy(keygenBusy = true, keygenError = null, deployError = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.keygen(server, st.keyType, comment) }) {
                is ApiResult.Success -> {
                    if (r.value.private_key.isBlank()) {
                        _ui.update { it.copy(keygenBusy = false, keygenError = "未返回有效私钥，请重试") }
                    } else {
                        _ui.update {
                            it.copy(
                                keygenBusy = false,
                                generatedKey = r.value,
                                keygenError = null,
                                deployPassphrase = "",
                                deployError = null,
                                keyDeployed = false,
                            )
                        }
                        toast("密钥对已生成，请立即保存私钥", NoticeKind.Success)
                    }
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(keygenBusy = false, keygenError = if (r.isUnauthorized) null else r.message) }
                    if (!r.isUnauthorized && !handleForbidden(r)) toast(r.message, NoticeKind.Error)
                }
            }
        }
    }

    fun clearGeneratedKey() {
        if (_ui.value.enableKeyBusy) return
        _ui.update { it.copy(generatedKey = null, deployPassphrase = "", deployError = null, keyDeployed = false) }
    }

    fun deployGeneratedKey() {
        val st = _ui.value
        val key = st.generatedKey ?: return
        if (key.private_key.isBlank() || st.enableKeyBusy) return
        _ui.update { it.copy(enableKeyBusy = true, deployError = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.enableKey(server, key.private_key, st.deployPassphrase) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(enableKeyBusy = false, deployPassphrase = "", deployError = null, keyDeployed = true) }
                    toast("公钥已部署，密钥登录已启用；请确认密钥可正常登录后再考虑关闭密码登录", NoticeKind.Success)
                    reloadLocalStatus()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(enableKeyBusy = false, deployError = if (r.isUnauthorized) null else r.message) }
                    if (!r.isUnauthorized && !handleForbidden(r)) toast(r.message, NoticeKind.Error)
                }
            }
        }
    }

    // ---- 本机密码修改 ----

    fun openPasswordDialog() {
        if (_ui.value.passwordBusy) return
        val defaultUser = _ui.value.status?.current_user?.takeIf { it.isNotBlank() }
            ?: _ui.value.configInfo?.username?.takeIf { it.isNotBlank() }
            ?: "root"
        _ui.update { it.copy(pwdForm = SshPasswordFormState(open = true, username = defaultUser), confirmPasswordChange = false) }
    }

    fun updatePasswordForm(transform: (SshPasswordFormState) -> SshPasswordFormState) {
        _ui.update { it.copy(pwdForm = transform(it.pwdForm).copy(error = null)) }
    }

    fun closePasswordDialog() {
        if (_ui.value.passwordBusy) return
        _ui.update { it.copy(pwdForm = SshPasswordFormState(), confirmPasswordChange = false) }
    }

    fun requestPasswordChange() {
        if (_ui.value.passwordBusy) return
        val f = _ui.value.pwdForm
        val err = when {
            !localUserRegex.matches(f.username.trim()) -> "用户名仅允许小写字母、数字、下划线、短横线（1-32 位）"
            f.newPassword.length !in 6..128 -> "新密码长度需为 6-128 位"
            f.newPassword.any { it == '\r' || it == '\n' || it.code < 0x20 } -> "密码不能包含换行或控制字符"
            f.newPassword != f.confirmPassword -> "两次输入的新密码不一致"
            else -> null
        }
        if (err != null) {
            _ui.update { it.copy(pwdForm = it.pwdForm.copy(error = err)) }
            return
        }
        _ui.update { it.copy(pwdForm = it.pwdForm.copy(error = null), confirmPasswordChange = true) }
    }

    fun cancelPasswordConfirm() {
        if (_ui.value.passwordBusy) return
        _ui.update { it.copy(confirmPasswordChange = false) }
    }

    fun confirmPasswordChange() {
        val st = _ui.value
        if (st.passwordBusy || !st.pwdForm.open) return
        val username = st.pwdForm.username.trim()
        val password = st.pwdForm.newPassword
        _ui.update { it.copy(passwordBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.changePassword(server, username, password) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(passwordBusy = false, confirmPasswordChange = false, pwdForm = SshPasswordFormState()) }
                    toast("本机用户 $username 的登录密码已修改", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(
                            passwordBusy = false,
                            confirmPasswordChange = false,
                            pwdForm = if (r.isUnauthorized) it.pwdForm else it.pwdForm.copy(error = r.message),
                        )
                    }
                    if (!r.isUnauthorized) handleForbidden(r)
                }
            }
        }
    }

    // ---- 主机收藏 CRUD 与排序 ----

    fun openAddHost() {
        if (_ui.value.hostBusy) return
        _ui.update { it.copy(hostForm = SshHostFormState(open = true)) }
    }

    fun openEditHost(h: SshHost) {
        if (_ui.value.hostBusy) return
        _ui.update {
            it.copy(
                hostForm = SshHostFormState(
                    open = true,
                    editingId = h.id,
                    name = h.name,
                    host = h.host,
                    port = h.port.toString(),
                    username = h.username,
                    authType = if (h.auth_type == "key") "key" else "password",
                    hasSavedPassword = h.has_password,
                    hasSavedKey = h.has_key,
                ),
            )
        }
    }

    fun updateHostForm(transform: (SshHostFormState) -> SshHostFormState) {
        _ui.update { it.copy(hostForm = transform(it.hostForm).copy(error = null)) }
    }

    fun closeHostDialog() {
        if (_ui.value.hostBusy) return
        _ui.update { it.copy(hostForm = SshHostFormState()) }
    }

    fun submitHost() {
        val st = _ui.value
        if (st.hostBusy || !st.hostForm.open) return
        val f = st.hostForm
        val port = f.port.trim().toIntOrNull()
        val err = when {
            f.host.trim().isEmpty() -> "请填写主机 IP 或域名"
            port == null || port !in 1..65535 -> "端口需为 1-65535 的整数"
            f.username.trim().isEmpty() -> "请填写用户名"
            f.authType == "password" && f.password.isEmpty() && (!f.isEdit || !f.hasSavedPassword) -> "请填写登录密码"
            f.authType == "key" && f.privateKey.trim().isEmpty() && (!f.isEdit || !f.hasSavedKey) -> "请填写私钥内容"
            else -> null
        }
        if (err != null || port == null) {
            _ui.update { it.copy(hostForm = it.hostForm.copy(error = err ?: "端口无效")) }
            return
        }
        _ui.update { it.copy(hostBusy = true, hostForm = it.hostForm.copy(error = null)) }
        viewModelScope.launch {
            val result = safeCall {
                if (f.editingId == null) {
                    repo.createHost(server, f.name.trim(), f.host.trim(), port, f.username.trim(), f.authType, f.password, f.privateKey, f.passphrase)
                } else {
                    repo.updateHost(server, f.editingId, f.name.trim(), f.host.trim(), port, f.username.trim(), f.authType, f.password, f.privateKey, f.passphrase)
                }
            }
            when (result) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(hostBusy = false, hostForm = SshHostFormState()) }
                    toast(if (f.isEdit) "主机已保存" else "主机已添加", NoticeKind.Success)
                    reloadHosts()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(hostBusy = false, hostForm = if (result.isUnauthorized) it.hostForm else it.hostForm.copy(error = result.message)) }
                    if (!result.isUnauthorized) handleForbidden(result)
                }
            }
        }
    }

    fun deleteHost(id: Long) {
        if (_ui.value.hostBusy) return
        _ui.update { it.copy(hostBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.deleteHost(server, id) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(hostBusy = false) }
                    toast("主机收藏已删除", NoticeKind.Success)
                    reloadHosts()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(hostBusy = false) }
                    if (handleForbidden(r)) return@launch
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            }
        }
    }

    fun moveHost(id: Long, offset: Int) {
        val st = _ui.value
        if (st.reorderBusy || st.query.isNotBlank()) return
        val list = st.hosts.toMutableList()
        val idx = list.indexOfFirst { it.id == id }
        val target = idx + offset
        if (idx < 0 || target !in list.indices) return
        val item = list.removeAt(idx)
        list.add(target, item)
        _ui.update { it.copy(hosts = list, reorderBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.reorderHosts(server, list.map { h -> h.id }) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(reorderBusy = false) }
                    toast("排序已保存", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(reorderBusy = false, hosts = st.hosts) }
                    if (handleForbidden(r)) return@launch
                    if (!r.isUnauthorized) toast("排序失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    // ---- 指纹查询 / 重置 ----

    fun openFingerprint(h: SshHost) {
        _ui.update { it.copy(fpHost = h, fpInfo = null, fpError = null, fpLoading = false, fpBusy = false) }
        loadFingerprint()
    }

    fun loadFingerprint() {
        val h = _ui.value.fpHost ?: return
        if (_ui.value.fpLoading) return
        _ui.update { it.copy(fpLoading = true, fpError = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.hostFingerprint(server, h.id) }) {
                is ApiResult.Success -> _ui.update { it.copy(fpInfo = r.value, fpLoading = false) }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(fpLoading = false, fpError = if (r.isUnauthorized) null else r.message) }
                    if (!r.isUnauthorized) handleForbidden(r)
                }
            }
        }
    }

    fun closeFingerprint() {
        if (_ui.value.fpBusy) return
        _ui.update { it.copy(fpHost = null, fpInfo = null, fpError = null, fpLoading = false) }
    }

    fun resetFingerprint() {
        val h = _ui.value.fpHost ?: return
        if (_ui.value.fpBusy) return
        _ui.update { it.copy(fpBusy = true, fpError = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.resetHostFingerprint(server, h.id) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(fpBusy = false, fpInfo = it.fpInfo?.copy(fingerprint = "") ?: SshHostFingerprint(h.host, h.port, "")) }
                    toast("已重置指纹信任，下次连接时将重新记录", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(fpBusy = false, fpError = if (r.isUnauthorized) null else r.message) }
                    if (!r.isUnauthorized && !handleForbidden(r)) toast(r.message, NoticeKind.Error)
                }
            }
        }
    }

    override fun onCleared() {
        _ui.value = _ui.value.copy(
            generatedKey = null,
            deployPassphrase = "",
            hostForm = SshHostFormState(),
            pwdForm = SshPasswordFormState(),
        )
        super.onCleared()
    }
}
