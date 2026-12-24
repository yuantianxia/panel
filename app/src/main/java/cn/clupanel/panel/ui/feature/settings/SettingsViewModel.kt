package cn.clupanel.panel.ui.feature.settings

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.data.BrandInfo
import cn.clupanel.panel.data.PanelInfo
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.SettingRepo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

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
)

class SettingsViewModel(
    private val server: ServerInfo,
    private val repo: SettingRepo = SettingRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(SettingsUiState())
    val ui: StateFlow<SettingsUiState> = _ui.asStateFlow()

    init {
        loadPanelAndBrand()
        loadMcpStatus()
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

    // ---- 品牌名称（②-1：失败保留输入） ----

    fun onBrandNameChange(v: String) {
        _ui.update { it.copy(brandName = v, brandErr = null) }
    }

    fun saveBrandName() {
        if (_ui.value.brandBusy) return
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
                    // 失败保留当前输入不清空，仅卡片内报错
                    _ui.update { it.copy(brandBusy = false, brandErr = r.message) }
                } else {
                    _ui.update { it.copy(brandBusy = false) }
                }
            }
        }
    }

    // ---- 修改密码（②-3：≥8 位本地校验 + 卡内 ErrorBanner） ----

    fun onOldPwdChange(v: String) = _ui.update { it.copy(oldPwd = v, pwdErr = null) }
    fun onNewPwdChange(v: String) = _ui.update { it.copy(newPwd = v, pwdErr = null) }
    fun onConfirmPwdChange(v: String) = _ui.update { it.copy(confirmPwd = v, pwdErr = null) }

    fun changePassword() {
        val s = _ui.value
        if (s.pwdBusy) return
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

    // ---- MCP / 开放 API Token（②-2 / ②-5 / ②-6） ----

    fun loadMcpStatus() {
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
        toast("Token 已复制到剪贴板", NoticeKind.Success)
    }

    fun requestTokenReset() {
        if (_ui.value.tokenBusy) return
        _ui.update { it.copy(confirmTokenReset = true) }
    }

    fun dismissTokenReset() {
        if (_ui.value.tokenBusy) return
        _ui.update { it.copy(confirmTokenReset = false) }
    }

    fun confirmTokenReset() {
        if (_ui.value.tokenBusy) return
        _ui.update { it.copy(confirmTokenReset = false) }
        generateToken()
    }

    private fun generateToken() {
        if (_ui.value.tokenBusy) return
        _ui.update { it.copy(tokenBusy = true, mcpActionErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.mcpTokenGenerate(server) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            tokenBusy = false,
                            tokenEnabled = true,
                            tokenValue = r.value,
                            tokenShown = false, // ②-5：生成后默认遮蔽，绝不常驻明文
                            mcpActionErr = null,
                        )
                    }
                    toast("Token 已生成，默认已隐藏，可点击眼睛图标查看", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(tokenBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(mcpActionErr = r.message) }
                }
            }
        }
    }

    fun requestTokenDisable() {
        if (_ui.value.tokenBusy || !_ui.value.tokenEnabled) return
        _ui.update { it.copy(confirmTokenDisable = true) }
    }

    fun dismissTokenDisable() {
        if (_ui.value.tokenBusy) return
        _ui.update { it.copy(confirmTokenDisable = false) }
    }

    fun confirmTokenDisable() {
        if (_ui.value.tokenBusy) return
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
                    toast("已禁用开放 API Token", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(tokenBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(mcpActionErr = r.message) }
                }
            }
        }
    }
}
