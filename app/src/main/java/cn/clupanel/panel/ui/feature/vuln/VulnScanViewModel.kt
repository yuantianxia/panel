package cn.clupanel.panel.ui.feature.vuln

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.ApiException
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.VulnFinding
import cn.clupanel.panel.data.api.VulnScan
import cn.clupanel.panel.data.api.VulnStatusResp
import cn.clupanel.panel.data.api.VulnSummaryResp
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.VulnCloudRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class VulnScanUiState(
    val role: String = "",
    val summary: VulnSummaryResp? = null,
    val status: VulnStatusResp? = null,
    val findings: List<VulnFinding> = emptyList(),
    val history: List<VulnScan> = emptyList(),
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val hasLoaded: Boolean = false,
    val error: String? = null,
    val tab: Int = 0, // 0 漏洞列表 / 1 扫描历史
    val severityTab: Int = 0, // 0 全部 / 1 高危 / 2 中危 / 3 低危
    val showIgnored: Boolean = false,
    val query: String = "",
    val selectedScanId: Long? = null,
    val findingsScanId: Long = 0,
    val findingsLoading: Boolean = false,
    val runBusy: Boolean = false,
    val ignoringIds: Set<Long> = emptySet(),
    val detail: VulnFinding? = null,
) {
    val canWrite: Boolean get() = role == "admin" || role == "operator"
    val isRunning: Boolean get() = status?.status == "running"
}

class VulnScanViewModel(
    private val server: ServerInfo,
    private val repo: VulnCloudRepo = VulnCloudRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(VulnScanUiState())
    val ui: StateFlow<VulnScanUiState> = _ui.asStateFlow()

    private var pollJob: Job? = null

    init {
        load()
        loadRole()
    }

    private fun severityParam(tab: Int): String? = when (tab) {
        1 -> "high"
        2 -> "medium"
        3 -> "low"
        else -> null
    }

    private fun loadRole() {
        viewModelScope.launch {
            val r = safeCall { authRepo.me(server) }
            if (r is ApiResult.Success) {
                _ui.update { it.copy(role = r.value.role) }
            }
        }
    }

    fun load(pull: Boolean = false) {
        _ui.update {
            it.copy(
                loading = !pull && !it.hasLoaded,
                refreshing = pull,
                error = if (pull || !it.hasLoaded) null else it.error,
            )
        }
        viewModelScope.launch {
            reloadCore(pull)
        }
    }

    fun refresh() = load(pull = true)

    private suspend fun reloadCore(pull: Boolean = false) {
        var err: String? = null
        val summary = when (val r = safeCall { repo.vulnSummary(server) }) {
            is ApiResult.Success -> r.value
            is ApiResult.Failure -> {
                if (!r.isUnauthorized) err = r.message
                _ui.value.summary
            }
        }
        val status = when (val r = safeCall { repo.vulnStatus(server) }) {
            is ApiResult.Success -> r.value
            is ApiResult.Failure -> {
                if (!r.isUnauthorized && err == null) err = r.message
                _ui.value.status
            }
        }
        val history = when (val r = safeCall { repo.vulnHistory(server) }) {
            is ApiResult.Success -> r.value
            is ApiResult.Failure -> {
                if (!r.isUnauthorized && err == null) err = r.message
                _ui.value.history
            }
        }
        _ui.update {
            it.copy(
                summary = summary,
                status = status,
                history = history,
                error = err,
            )
        }
        reloadFindingsInner()
        _ui.update {
            it.copy(loading = false, refreshing = false, hasLoaded = true, error = err)
        }
        if (status?.status == "running") ensurePolling()
    }

    private suspend fun reloadFindingsInner() {
        val s = _ui.value
        val reqScanId = s.selectedScanId
        val sev = severityParam(s.severityTab)
        val showIg = s.showIgnored
        _ui.update { it.copy(findingsLoading = true) }
        when (val r = safeCall { repo.vulnFindings(server, reqScanId, sev, showIg) }) {
            is ApiResult.Success -> _ui.update { st ->
                // 若期间筛选已切换，丢弃过期结果避免闪烁错数据
                if (st.selectedScanId == reqScanId && severityParam(st.severityTab) == sev && st.showIgnored == showIg) {
                    st.copy(findings = r.value, findingsScanId = r.value.firstOrNull()?.scan_id ?: (reqScanId ?: 0L), findingsLoading = false)
                } else st
            }
            is ApiResult.Failure -> {
                _ui.update { it.copy(findingsLoading = false) }
                if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
            }
        }
    }

    fun reloadFindings() {
        viewModelScope.launch { reloadFindingsInner() }
    }

    fun setTab(tab: Int) = _ui.update { it.copy(tab = tab) }

    fun setSeverityTab(tab: Int) {
        if (_ui.value.severityTab == tab) return
        _ui.update { it.copy(severityTab = tab) }
        reloadFindings()
    }

    fun setShowIgnored(show: Boolean) {
        if (_ui.value.showIgnored == show) return
        _ui.update { it.copy(showIgnored = show) }
        reloadFindings()
    }

    fun setQuery(q: String) = _ui.update { it.copy(query = q) }

    fun setDetail(f: VulnFinding?) = _ui.update { it.copy(detail = f) }

    fun viewHistoryScan(scan: VulnScan) {
        if (scan.status != "done" || scan.id <= 0) return
        _ui.update { it.copy(selectedScanId = scan.id, tab = 0) }
        reloadFindings()
    }

    fun clearSelectedScan() {
        if (_ui.value.selectedScanId == null) return
        _ui.update { it.copy(selectedScanId = null) }
        reloadFindings()
    }

    fun startScan() {
        val st = _ui.value
        if (!st.canWrite || st.runBusy || st.isRunning) return
        _ui.update { it.copy(runBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.vulnRun(server) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(runBusy = false, selectedScanId = null) }
                    toast("已发起漏洞扫描，正在后台盘点组件", NoticeKind.Success)
                    refreshStatusNow()
                    reloadCoreQuietly()
                    ensurePolling()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(runBusy = false) }
                    if (!r.isUnauthorized) {
                        val is409 = (r.cause as? ApiException)?.bizCode == 409 || r.message.contains("进行中")
                        if (is409) {
                            toast("已有扫描任务进行中，正在为你跟踪进度", NoticeKind.Info)
                            refreshStatusNow()
                            ensurePolling()
                        } else {
                            toast(r.message, NoticeKind.Error)
                        }
                    }
                }
            }
        }
    }

    private suspend fun refreshStatusNow() {
        val r = safeCall { repo.vulnStatus(server) }
        if (r is ApiResult.Success) _ui.update { it.copy(status = r.value) }
    }

    private suspend fun reloadCoreQuietly() {
        val sum = safeCall { repo.vulnSummary(server) }
        val hist = safeCall { repo.vulnHistory(server) }
        _ui.update { st ->
            st.copy(
                summary = (sum as? ApiResult.Success)?.value ?: st.summary,
                history = (hist as? ApiResult.Success)?.value ?: st.history,
            )
        }
    }

    private fun ensurePolling() {
        if (pollJob?.isActive == true) return
        pollJob = viewModelScope.launch {
            while (true) {
                delay(3000)
                val r = safeCall { repo.vulnStatus(server) }
                if (r is ApiResult.Success) {
                    val st = r.value
                    _ui.update { it.copy(status = st) }
                    if (st.status != "running") {
                        reloadCoreQuietly()
                        reloadFindingsInner()
                        if (st.status == "done") {
                            toast("漏洞扫描已完成", NoticeKind.Success)
                        } else if (st.status == "failed") {
                            toast("漏洞扫描失败：${st.error.ifBlank { "请查看详情" }}", NoticeKind.Error)
                        }
                        break
                    }
                }
            }
        }
    }

    fun toggleIgnore(finding: VulnFinding) {
        if (!_ui.value.canWrite || _ui.value.ignoringIds.contains(finding.id)) return
        val target = !finding.ignored
        _ui.update { it.copy(ignoringIds = it.ignoringIds + finding.id) }
        viewModelScope.launch {
            when (val r = safeCall { repo.vulnIgnore(server, finding.id, target) }) {
                is ApiResult.Success -> {
                    toast(if (target) "已忽略该漏洞" else "已恢复该漏洞", NoticeKind.Success)
                    val sum = safeCall { repo.vulnSummary(server) }
                    if (sum is ApiResult.Success) _ui.update { it.copy(summary = sum.value) }
                    _ui.update { st ->
                        st.copy(detail = st.detail?.let { d -> if (d.id == finding.id) d.copy(ignored = target) else d })
                    }
                    reloadFindingsInner()
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            }
            _ui.update { it.copy(ignoringIds = it.ignoringIds - finding.id) }
        }
    }
}
