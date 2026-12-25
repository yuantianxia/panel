package cn.clupanel.panel.ui.feature.tunnel

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.TunnelCheckResult
import cn.clupanel.panel.data.api.TunnelInst
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.TunnelRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class TunnelUiState(
    val role: String = "",
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val items: List<TunnelInst>? = null,
    val scannedAt: Long = 0,
    val error: String? = null,
    // 配置编辑器
    val configOpen: Boolean = false,
    val configInst: TunnelInst? = null,
    val configFiles: List<String> = emptyList(),
    val configFile: String = "",
    val configContent: String = "",
    val configReadOnly: Boolean = false,
    val configRestart: Boolean = false,
    val configLoading: Boolean = false,
    val configSaving: Boolean = false,
    val configError: String? = null,
    // 重启
    val restartingIds: Set<String> = emptySet(),
    // 连通性检查弹窗
    val checkOpen: Boolean = false,
    val checkTitle: String = "",
    val checkIsRetunnel: Boolean = true,
    val checkLoading: Boolean = false,
    val checkResult: TunnelCheckResult? = null,
    val checkError: String? = null,
) {
    val isViewer: Boolean get() = role == "viewer"
}

class TunnelViewModel(
    private val server: ServerInfo,
    private val repo: TunnelRepo = TunnelRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(TunnelUiState())
    val ui: StateFlow<TunnelUiState> = _ui.asStateFlow()

    private var scanJob: Job? = null
    private var configJob: Job? = null

    init {
        loadRole()
        loadScan(manual = false)
    }

    private fun loadRole() {
        viewModelScope.launch {
            when (val r = safeCall { authRepo.me(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(role = r.value.role) }
                is ApiResult.Failure -> Unit
            }
        }
    }

    fun refresh() = loadScan(manual = true)

    private fun loadScan(manual: Boolean) {
        if (_ui.value.refreshing) return
        scanJob?.cancel()
        scanJob = viewModelScope.launch {
            _ui.update {
                it.copy(
                    loading = if (manual) it.items == null else true,
                    refreshing = manual,
                    error = null,
                )
            }
            when (val r = safeCall { repo.scan(server) }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(
                        items = r.value.items,
                        scannedAt = r.value.scanned_at,
                        loading = false,
                        refreshing = false,
                        error = null,
                    )
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(
                        loading = false,
                        refreshing = false,
                        error = if (r.isUnauthorized) null else r.message,
                    )
                }
            }
        }
    }

    // ---- 配置查看与保存 ----

    fun openConfig(inst: TunnelInst) {
        configJob?.cancel()
        val firstFile = inst.config_files.firstOrNull().orEmpty()
        _ui.update {
            it.copy(
                configOpen = true,
                configInst = inst,
                configFiles = inst.config_files,
                configFile = firstFile,
                configContent = "",
                configReadOnly = inst.read_only,
                configRestart = false,
                configLoading = firstFile.isNotEmpty(),
                configSaving = false,
                configError = if (firstFile.isEmpty()) "该实例未识别到可读取的配置文件" else null,
            )
        }
        if (firstFile.isNotEmpty()) loadConfigFile(inst.id, firstFile)
    }

    fun closeConfig() {
        if (_ui.value.configSaving) return
        configJob?.cancel()
        _ui.update { it.copy(configOpen = false, configInst = null, configError = null) }
    }

    fun selectConfigFile(file: String) {
        val s = _ui.value
        val inst = s.configInst ?: return
        if (file == s.configFile || s.configLoading || s.configSaving) return
        _ui.update { it.copy(configFile = file, configLoading = true, configError = null, configContent = "") }
        loadConfigFile(inst.id, file)
    }

    private fun loadConfigFile(instId: String, file: String) {
        configJob?.cancel()
        configJob = viewModelScope.launch {
            when (val r = safeCall { repo.config(server, instId, file) }) {
                is ApiResult.Success -> _ui.update { st ->
                    if (st.configFile != file || st.configInst?.id != instId) st
                    else st.copy(
                        configContent = r.value.content,
                        configFile = r.value.file.ifBlank { file },
                        configReadOnly = st.configInst?.read_only == true || r.value.read_only,
                        configLoading = false,
                        configError = null,
                    )
                }
                is ApiResult.Failure -> _ui.update { st ->
                    if (st.configFile != file) st
                    else st.copy(
                        configLoading = false,
                        configError = if (r.isUnauthorized) null else r.message,
                    )
                }
            }
        }
    }

    fun onConfigContent(v: String) = _ui.update { it.copy(configContent = v, configError = null) }

    fun onConfigRestart(v: Boolean) = _ui.update { it.copy(configRestart = v) }

    fun saveConfig() {
        val s = _ui.value
        val inst = s.configInst ?: return
        if (s.configSaving || s.configLoading) return
        if (s.configReadOnly || inst.read_only) {
            _ui.update { it.copy(configError = "该实例配置为只读，无法保存") }
            return
        }
        if (s.configFile.isBlank()) {
            _ui.update { it.copy(configError = "未选择配置文件") }
            return
        }
        if (s.configContent.isBlank()) {
            _ui.update { it.copy(configError = "配置内容不能为空") }
            return
        }
        _ui.update { it.copy(configSaving = true, configError = null) }
        viewModelScope.launch {
            val doRestart = s.configRestart && inst.restart_kind.isNotBlank()
            when (val r = safeCall { repo.saveConfig(server, inst.id, s.configFile, s.configContent, doRestart) }) {
                is ApiResult.Success -> {
                    val msg = "配置已保存${r.value.restart}"
                    _ui.update { it.copy(configSaving = false, configError = null) }
                    toast(msg, NoticeKind.Success)
                    // 刷新实例状态（静默刷新，不影响正在编辑的内容）
                    silentRefreshStatus()
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(configSaving = false, configError = if (r.isUnauthorized) null else r.message)
                }
            }
        }
    }

    private suspend fun silentRefreshStatus() {
        when (val r = safeCall { repo.scan(server) }) {
            is ApiResult.Success -> _ui.update { it.copy(items = r.value.items, scannedAt = r.value.scanned_at) }
            is ApiResult.Failure -> Unit
        }
    }

    // ---- 重启 ----

    fun restart(inst: TunnelInst, onDone: () -> Unit = {}) {
        if (_ui.value.restartingIds.contains(inst.id) || _ui.value.isViewer) return
        _ui.update { it.copy(restartingIds = it.restartingIds + inst.id) }
        viewModelScope.launch {
            when (val r = safeCall { repo.restart(server, inst.id) }) {
                is ApiResult.Success -> {
                    toast("「${inst.name.ifBlank { inst.tool_name }}」重启指令已执行", NoticeKind.Success)
                    silentRefreshStatus()
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
            }
            _ui.update { it.copy(restartingIds = it.restartingIds - inst.id) }
            onDone()
        }
    }

    // ---- 连通性检查 ----

    fun runCheck(inst: TunnelInst) {
        val title = inst.name.ifBlank { inst.tool_name.ifBlank { inst.id } }
        val isRt = inst.tool == "retunnel-server" || inst.tool == "retunnel-client"
        _ui.update {
            it.copy(
                checkOpen = true,
                checkTitle = title,
                checkIsRetunnel = isRt,
                checkLoading = true,
                checkResult = null,
                checkError = null,
            )
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.check(server, inst.id) }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(checkLoading = false, checkResult = r.value, checkError = null)
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(checkLoading = false, checkResult = null, checkError = if (r.isUnauthorized) null else r.message)
                }
            }
        }
    }

    fun closeCheck() {
        _ui.update { it.copy(checkOpen = false, checkResult = null, checkError = null) }
    }
}
