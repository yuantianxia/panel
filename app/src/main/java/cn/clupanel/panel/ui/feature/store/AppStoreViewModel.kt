package cn.clupanel.panel.ui.feature.store

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.data.ApiException
import cn.clupanel.panel.data.AppLoginInfo
import cn.clupanel.panel.data.AppTemplate
import cn.clupanel.panel.data.InstalledApp
import cn.clupanel.panel.data.AppInUseException
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.AppStoreRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class AppStoreUiState(
    val tab: Int = 0,
    val templates: List<AppTemplate> = emptyList(),
    val installed: List<InstalledApp> = emptyList(),
    val loadingTemplates: Boolean = true,
    val loadingInstalled: Boolean = true,
    val refreshing: Boolean = false,
    val err: String? = null,
    val query: String = "",
    // 修复 store.md ③：不可变 Set 替代单槽 busyId，多行并发操作互不覆盖、互不清除
    val busyIds: Set<Long> = emptySet(),

    val installTarget: AppTemplate? = null,
    val installName: String = "",
    val installVersion: String = "",
    val installParams: Map<String, String> = emptyMap(),
    val installBusy: Boolean = false,
    val installErr: String? = null,

    val uninstallTarget: InstalledApp? = null,
    val uninstallRemoveData: Boolean = false,
    // 修复 store.md ①：仅 AppInUseException 才设置 strongUninstallTarget 进入二段式强卸
    val strongUninstallTarget: InstalledApp? = null,
    val strongUninstallReason: String = "",
    val strongRemoveData: Boolean = false,

    val pendingActionApp: InstalledApp? = null,
    val pendingAction: String = "",

    val logsTarget: InstalledApp? = null,
    val appLogText: String = "",
    val appLogLoading: Boolean = false,
    val appLogErr: String? = null,

    val loginTarget: InstalledApp? = null,
    val loginInfo: AppLoginInfo? = null,
    val loginLoading: Boolean = false,
    val loginErr: String? = null,
)

class AppStoreViewModel(
    private val server: ServerInfo,
    private val repo: AppStoreRepo = AppStoreRepo(),
) : BaseViewModel() {

    private val _uiState = MutableStateFlow(AppStoreUiState())
    val uiState: StateFlow<AppStoreUiState> = _uiState.asStateFlow()

    private var templatesJob: Job? = null
    private var installedJob: Job? = null
    private var refreshJob: Job? = null
    private var logJob: Job? = null
    private var loginJob: Job? = null

    init {
        loadTemplates()
        loadInstalled()
    }

    fun loadTemplates() {
        templatesJob?.cancel()
        templatesJob = viewModelScope.launch {
            _uiState.update { it.copy(loadingTemplates = it.templates.isEmpty()) }
            when (val r = safeCall { repo.templates(server) }) {
                is ApiResult.Success -> _uiState.update {
                    it.copy(templates = r.value, loadingTemplates = false, err = null)
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(
                        loadingTemplates = false,
                        err = if (r.isUnauthorized) it.err else r.message,
                    )
                }
            }
        }
    }

    fun loadInstalled() {
        installedJob?.cancel()
        installedJob = viewModelScope.launch {
            _uiState.update { it.copy(loadingInstalled = it.installed.isEmpty()) }
            refreshInstalledInternal()
        }
    }

    private suspend fun refreshInstalledInternal() {
        when (val r = safeCall { repo.installedApps(server) }) {
            is ApiResult.Success -> _uiState.update {
                it.copy(installed = r.value, loadingInstalled = false, err = null)
            }
            is ApiResult.Failure -> _uiState.update {
                it.copy(
                    loadingInstalled = false,
                    err = if (r.isUnauthorized) it.err else r.message,
                )
            }
        }
    }

    fun refresh() {
        refreshJob?.cancel()
        refreshJob = viewModelScope.launch {
            _uiState.update { it.copy(refreshing = true) }
            var firstErr: String? = null
            when (val r = safeCall { repo.templates(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(templates = r.value, loadingTemplates = false) }
                is ApiResult.Failure -> if (!r.isUnauthorized) firstErr = r.message
            }
            when (val r = safeCall { repo.installedApps(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(installed = r.value, loadingInstalled = false) }
                is ApiResult.Failure -> if (!r.isUnauthorized) firstErr = firstErr ?: r.message
            }
            _uiState.update { it.copy(refreshing = false, err = firstErr) }
        }
    }

    fun selectTab(index: Int) {
        if (index !in 0..1 || index == _uiState.value.tab) return
        _uiState.update { it.copy(tab = index, err = null) }
        if (index == 1) loadInstalled()
    }

    fun setQuery(q: String) {
        _uiState.update { it.copy(query = q) }
    }

    private fun beginRow(id: Long): Boolean {
        if (id in _uiState.value.busyIds) return false
        _uiState.update { it.copy(busyIds = it.busyIds + id) }
        return true
    }

    private fun endRow(id: Long) {
        _uiState.update { it.copy(busyIds = it.busyIds - id) }
    }

    // ---- 安装（修复 ②⑤④） ----

    fun openInstall(tpl: AppTemplate) {
        val cleaned = tpl.key.lowercase().replace(Regex("[^a-z0-9-]+"), "-").trim('-')
        val defName = if (Validators.isValidInstanceName(cleaned)) cleaned else ""
        _uiState.update {
            it.copy(
                installTarget = tpl,
                installName = defName,
                installVersion = tpl.default_version,
                installParams = tpl.params.associate { p -> p.key to p.def },
                installBusy = false,
                installErr = null,
            )
        }
    }

    fun closeInstall() {
        if (_uiState.value.installBusy) return
        _uiState.update { it.copy(installTarget = null, installErr = null) }
    }

    fun setInstallName(v: String) = _uiState.update { it.copy(installName = v, installErr = null) }
    fun setInstallVersion(v: String) = _uiState.update { it.copy(installVersion = v, installErr = null) }

    fun setInstallParam(key: String, value: String) {
        _uiState.update { it.copy(installParams = it.installParams + (key to value), installErr = null) }
    }

    fun confirmInstall() {
        val s = _uiState.value
        val tpl = s.installTarget ?: return
        if (s.installBusy) return

        val finalName = s.installName.trim()
        // 修复 store.md ⑤：与后端 nameRe 完全一致的本地校验（不盲目 lowercase 绕过首尾/长度检查）
        Validators.instanceNameError(finalName)?.let { msg ->
            _uiState.update { it.copy(installErr = msg) }
            return
        }
        val missing = tpl.params.firstOrNull { p -> p.required && s.installParams[p.key].orEmpty().isBlank() }
        if (missing != null) {
            _uiState.update { it.copy(installErr = "请填写必填参数：${missing.label.ifBlank { missing.key }}") }
            return
        }
        val version = s.installVersion.trim()
        val params = s.installParams

        _uiState.update { it.copy(installBusy = true, installErr = null) }
        viewModelScope.launch {
            // 所有写路径经 safeCall（内部统一处理 401 会话失效，store.md ④）
            when (val r = safeCall { repo.installApp(server, tpl.key, finalName, version, params) }) {
                is ApiResult.Success -> {
                    _uiState.update {
                        it.copy(
                            installBusy = false,
                            installTarget = null,
                            installErr = null,
                            tab = 1,
                            err = null,
                        )
                    }
                    toast("安装任务已提交，可在「已安装」查看状态", NoticeKind.Success)
                    // 安装后无需重拉模板列表，只刷新已安装
                    refreshInstalledInternal()
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(
                            installBusy = false,
                            installErr = if (r.isUnauthorized) it.installErr else r.message,
                        )
                    }
                }
            }
        }
    }

    // ---- 升级 / 启停 / 卸载 ----

    fun upgrade(item: InstalledApp) {
        val id = item.app.id
        if (!beginRow(id)) return
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.upgradeApp(server, id) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(err = null) }
                        toast("升级任务已启动", NoticeKind.Success)
                        refreshInstalledInternal()
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) {
                            _uiState.update { it.copy(err = r.message) }
                            toast(r.message, NoticeKind.Error)
                        }
                    }
                }
            } finally {
                endRow(id)
            }
        }
    }

    fun requestAppAction(item: InstalledApp, action: String) {
        if (action == "start") {
            performAppAction(item, "start")
        } else {
            _uiState.update { it.copy(pendingActionApp = item, pendingAction = action) }
        }
    }

    fun cancelPendingAction() {
        val app = _uiState.value.pendingActionApp
        if (app != null && app.app.id in _uiState.value.busyIds) return
        _uiState.update { it.copy(pendingActionApp = null, pendingAction = "") }
    }

    fun confirmPendingAction() {
        val s = _uiState.value
        val app = s.pendingActionApp ?: return
        val action = s.pendingAction
        if (app.app.id in s.busyIds) return
        _uiState.update { it.copy(pendingActionApp = null, pendingAction = "") }
        performAppAction(app, action)
    }

    private fun performAppAction(item: InstalledApp, action: String) {
        val id = item.app.id
        if (!beginRow(id)) return
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.appAction(server, id, action) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(err = null) }
                        val label = when (action) {
                            "start" -> "已执行启动"
                            "stop" -> "已执行停止"
                            else -> "已发送重启指令"
                        }
                        toast("${item.app.name.ifBlank { item.app.app_key }} $label", NoticeKind.Success)
                        refreshInstalledInternal()
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) {
                            _uiState.update { it.copy(err = r.message) }
                            toast(r.message, NoticeKind.Error)
                        }
                    }
                }
            } finally {
                endRow(id)
            }
        }
    }

    fun openUninstall(item: InstalledApp) {
        _uiState.update { it.copy(uninstallTarget = item, uninstallRemoveData = false) }
    }

    fun closeUninstall() {
        val t = _uiState.value.uninstallTarget
        if (t != null && t.app.id in _uiState.value.busyIds) return
        _uiState.update { it.copy(uninstallTarget = null) }
    }

    fun setUninstallRemoveData(v: Boolean) {
        _uiState.update { it.copy(uninstallRemoveData = v) }
    }

    fun confirmUninstall() {
        val s = _uiState.value
        val target = s.uninstallTarget ?: return
        val id = target.app.id
        if (id in s.busyIds) return
        val removeData = s.uninstallRemoveData
        _uiState.update { it.copy(uninstallTarget = null, busyIds = it.busyIds + id) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.uninstallApp(server, id, force = false, removeData = removeData) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(err = null) }
                        toast("卸载任务已提交", NoticeKind.Success)
                        refreshInstalledInternal()
                    }
                    is ApiResult.Failure -> {
                        val cause = r.cause
                        when {
                            r.isUnauthorized -> Unit
                            // 修复 store.md ①：仅依赖保护专用异常触发二段式强卸确认
                            cause is AppInUseException -> {
                                _uiState.update {
                                    it.copy(
                                        strongUninstallTarget = target,
                                        strongUninstallReason = cause.message.orEmpty().ifBlank { r.message },
                                        strongRemoveData = removeData,
                                    )
                                }
                            }
                            // 普通 ApiException 一律只报错，绝不弹强卸框
                            else -> {
                                _uiState.update { it.copy(err = r.message) }
                                toast(r.message, NoticeKind.Error)
                            }
                        }
                    }
                }
            } finally {
                endRow(id)
            }
        }
    }

    fun dismissStrongUninstall() {
        val t = _uiState.value.strongUninstallTarget
        if (t != null && t.app.id in _uiState.value.busyIds) return
        _uiState.update { it.copy(strongUninstallTarget = null, strongUninstallReason = "") }
    }

    fun confirmStrongUninstall() {
        val s = _uiState.value
        val target = s.strongUninstallTarget ?: return
        val id = target.app.id
        if (id in s.busyIds) return
        val removeData = s.strongRemoveData
        _uiState.update {
            it.copy(strongUninstallTarget = null, strongUninstallReason = "", busyIds = it.busyIds + id)
        }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.uninstallApp(server, id, force = true, removeData = removeData) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(err = null) }
                        toast("强制卸载任务已提交", NoticeKind.Success)
                        refreshInstalledInternal()
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) {
                            _uiState.update { it.copy(err = r.message) }
                            toast(r.message, NoticeKind.Error)
                        }
                    }
                }
            } finally {
                endRow(id)
            }
        }
    }

    // ---- 应用日志 ----

    fun openAppLogs(item: InstalledApp) {
        logJob?.cancel()
        _uiState.update {
            it.copy(logsTarget = item, appLogText = "", appLogErr = null, appLogLoading = true)
        }
        fetchAppLogs()
    }

    fun closeAppLogs() {
        logJob?.cancel()
        logJob = null
        _uiState.update { it.copy(logsTarget = null, appLogText = "", appLogErr = null, appLogLoading = false) }
    }

    fun reloadAppLogs() = fetchAppLogs()

    private fun fetchAppLogs() {
        val target = _uiState.value.logsTarget ?: return
        val id = target.app.id
        logJob?.cancel()
        logJob = viewModelScope.launch {
            _uiState.update { it.copy(appLogLoading = true, appLogErr = null) }
            when (val r = safeCall { repo.appLogs(server, id) }) {
                is ApiResult.Success -> if (_uiState.value.logsTarget?.app?.id == id) {
                    _uiState.update { it.copy(appLogText = r.value, appLogLoading = false, appLogErr = null) }
                }
                is ApiResult.Failure -> if (!r.isUnauthorized && _uiState.value.logsTarget?.app?.id == id) {
                    _uiState.update { it.copy(appLogLoading = false, appLogErr = r.message) }
                }
            }
        }
    }

    // ---- 登录信息 ----

    fun openLoginInfo(item: InstalledApp) {
        val id = item.app.id
        loginJob?.cancel()
        _uiState.update {
            it.copy(loginTarget = item, loginInfo = null, loginErr = null, loginLoading = true)
        }
        loginJob = viewModelScope.launch {
            when (val r = safeCall { repo.appLoginInfo(server, id) }) {
                is ApiResult.Success -> if (_uiState.value.loginTarget?.app?.id == id) {
                    _uiState.update { it.copy(loginInfo = r.value, loginLoading = false, loginErr = null) }
                }
                is ApiResult.Failure -> if (_uiState.value.loginTarget?.app?.id == id) {
                    val apiErr = r.cause as? ApiException
                    val msg = when {
                        r.isUnauthorized -> r.message
                        apiErr?.bizCode == 403 -> "无权限获取登录信息（${r.message}）。\n该接口需要 operator 或 admin 权限，请使用具备权限的账号重新登录面板后再试。"
                        else -> r.message
                    }
                    if (!r.isUnauthorized) {
                        _uiState.update { it.copy(loginLoading = false, loginErr = msg, loginInfo = null) }
                    } else {
                        _uiState.update { it.copy(loginLoading = false, loginErr = msg) }
                    }
                }
            }
        }
    }

    fun retryLoginInfo() {
        val t = _uiState.value.loginTarget ?: return
        openLoginInfo(t)
    }

    fun closeLoginInfo() {
        loginJob?.cancel()
        loginJob = null
        // 敏感凭据弹窗关闭即清空 state，不残留在内存流中
        _uiState.update {
            it.copy(loginTarget = null, loginInfo = null, loginErr = null, loginLoading = false)
        }
    }
}
