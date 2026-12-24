package cn.clupanel.panel.ui.feature.admin

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.data.AuditItem
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.TermLogItem
import cn.clupanel.panel.data.repo.AdminRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class AuditUiState(
    val tab: Int = 0, // 0 = 操作审计, 1 = 终端命令
    val draftMethod: String = "",
    val draftPath: String = "",
    val draftUser: String = "",
    // ④-1：严格类型化状态，杜绝 List<Any> 与强转
    val opsItems: List<AuditItem> = emptyList(),
    val opsTotal: Long = 0L,
    val ttyItems: List<TermLogItem> = emptyList(),
    val ttyTotal: Long = 0L,
    val currentPage: Int = 1,
    val pageSize: Int = 20,
    val loading: Boolean = true,
    val error: String? = null,
)

class AuditViewModel(
    private val server: ServerInfo,
    private val repo: AdminRepo = AdminRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(AuditUiState())
    val ui: StateFlow<AuditUiState> = _ui.asStateFlow()

    private var currentPage = 1
    private var appliedMethod = ""
    private var appliedPath = ""
    private var appliedUser = ""
    private var loadJob: Job? = null
    private var requestSeq = 0L

    init {
        load()
    }

    fun onDraftMethodChange(v: String) = _ui.update { it.copy(draftMethod = v) }
    fun onDraftPathChange(v: String) = _ui.update { it.copy(draftPath = v) }
    fun onDraftUserChange(v: String) = _ui.update { it.copy(draftUser = v) }

    /** ④-3：只有点击查询（或搜索键）才把草稿拷贝为已提交筛选条件；④-2：仅触发一次 load()。 */
    fun search() {
        val s = _ui.value
        appliedMethod = s.draftMethod.trim()
        appliedPath = s.draftPath.trim()
        appliedUser = s.draftUser.trim()
        load(resetPage = true)
    }

    fun selectTab(tab: Int) {
        if (_ui.value.tab == tab) return
        currentPage = 1
        _ui.update { it.copy(tab = tab, currentPage = 1, error = null) }
        load()
    }

    fun prevPage() {
        val s = _ui.value
        if (s.loading || currentPage <= 1) return
        currentPage -= 1
        load()
    }

    fun nextPage() {
        val s = _ui.value
        val total = if (s.tab == 0) s.opsTotal else s.ttyTotal
        if (s.loading || currentPage * s.pageSize >= total) return
        currentPage += 1
        load()
    }

    fun load(resetPage: Boolean = false) {
        loadJob?.cancel()
        if (resetPage) currentPage = 1
        val seq = ++requestSeq
        val page = currentPage
        val size = _ui.value.pageSize
        val tab = _ui.value.tab
        val method = appliedMethod
        val path = appliedPath
        val username = appliedUser
        _ui.update { it.copy(loading = true, error = null, currentPage = page) }
        loadJob = viewModelScope.launch {
            try {
                if (tab == 0) {
                    when (val r = safeCall { repo.auditOps(server, page = page, size = size, method = method, path = path, username = username) }) {
                        is ApiResult.Success -> if (seq == requestSeq) {
                            _ui.update { s -> s.copy(opsItems = r.value.items, opsTotal = r.value.total) }
                        }
                        is ApiResult.Failure -> if (seq == requestSeq && !r.isUnauthorized) {
                            _ui.update { s -> s.copy(error = r.message) }
                        }
                    }
                } else {
                    when (val r = safeCall { repo.auditTty(server, page = page, size = size, username = username) }) {
                        is ApiResult.Success -> if (seq == requestSeq) {
                            _ui.update { s -> s.copy(ttyItems = r.value.items, ttyTotal = r.value.total) }
                        }
                        is ApiResult.Failure -> if (seq == requestSeq && !r.isUnauthorized) {
                            _ui.update { s -> s.copy(error = r.message) }
                        }
                    }
                }
            } finally {
                if (seq == requestSeq) {
                    _ui.update { it.copy(loading = false) }
                }
            }
        }
    }
}
