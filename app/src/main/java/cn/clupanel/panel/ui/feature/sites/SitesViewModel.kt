package cn.clupanel.panel.ui.feature.sites

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.Site
import cn.clupanel.panel.data.repo.SiteRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class SitesUiState(
    val sites: List<Site> = emptyList(),
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val err: String? = null,
    val query: String = "",
    val busyIds: Set<Long> = emptySet(),
    val logTarget: Site? = null,
    val logType: String = "access",
    val logLines: Int = 200,
    val logText: String = "",
    val logLoading: Boolean = false,
    val logErr: String? = null,
)

class SitesViewModel(
    private val server: ServerInfo,
    private val repo: SiteRepo = SiteRepo(),
) : BaseViewModel() {

    private val _uiState = MutableStateFlow(SitesUiState())
    val uiState: StateFlow<SitesUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null
    private var logJob: Job? = null

    init {
        loadSites(initial = true)
    }

    fun loadSites(initial: Boolean = false, showRefreshing: Boolean = false) {
        loadJob?.cancel()
        loadJob = viewModelScope.launch {
            _uiState.update {
                it.copy(
                    loading = initial && it.sites.isEmpty(),
                    refreshing = showRefreshing,
                )
            }
            when (val r = safeCall { repo.sites(server) }) {
                is ApiResult.Success -> _uiState.update {
                    it.copy(sites = r.value, loading = false, refreshing = false, err = null)
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(
                        loading = false,
                        refreshing = false,
                        err = if (r.isUnauthorized) it.err else r.message,
                    )
                }
            }
        }
    }

    fun refresh() {
        loadSites(showRefreshing = true)
    }

    fun setQuery(q: String) {
        _uiState.update { it.copy(query = q) }
    }

    fun toggle(site: Site) {
        if (site.system) return
        if (site.id in _uiState.value.busyIds) return
        _uiState.update { it.copy(busyIds = it.busyIds + site.id) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.toggleSite(server, site.id) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(err = null) }
                        toast(if (site.enabled) "已停用 ${site.name}" else "已启用 ${site.name}", NoticeKind.Success)
                        val listRes = safeCall { repo.sites(server) }
                        if (listRes is ApiResult.Success) {
                            _uiState.update { it.copy(sites = listRes.value, err = null) }
                        }
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                    }
                }
            } finally {
                _uiState.update { it.copy(busyIds = it.busyIds - site.id) }
            }
        }
    }

    fun openLogs(site: Site) {
        logJob?.cancel()
        _uiState.update {
            it.copy(logTarget = site, logType = "access", logText = "", logErr = null, logLoading = true)
        }
        fetchLogs()
    }

    fun closeLogs() {
        logJob?.cancel()
        logJob = null
        _uiState.update { it.copy(logTarget = null, logText = "", logErr = null, logLoading = false) }
    }

    fun selectLogType(type: String) {
        if (type != "access" && type != "error") return
        if (_uiState.value.logType == type) return
        _uiState.update { it.copy(logType = type, logText = "", logErr = null) }
        fetchLogs()
    }

    fun setLogLines(lines: Int) {
        if (lines <= 0 || lines == _uiState.value.logLines) return
        _uiState.update { it.copy(logLines = lines) }
        fetchLogs()
    }

    fun reloadLogs() {
        fetchLogs()
    }

    private fun fetchLogs() {
        val target = _uiState.value.logTarget ?: return
        val type = _uiState.value.logType
        val lines = _uiState.value.logLines
        logJob?.cancel()
        logJob = viewModelScope.launch {
            _uiState.update { it.copy(logLoading = true, logErr = null) }
            when (val r = safeCall { repo.siteLog(server, target.id, lines, type) }) {
                is ApiResult.Success -> {
                    if (_uiState.value.logTarget?.id == target.id) {
                        _uiState.update { it.copy(logText = r.value, logLoading = false, logErr = null) }
                    }
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized && _uiState.value.logTarget?.id == target.id) {
                        _uiState.update { it.copy(logLoading = false, logErr = r.message) }
                    }
                }
            }
        }
    }
}
