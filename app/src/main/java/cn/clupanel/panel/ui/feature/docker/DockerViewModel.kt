package cn.clupanel.panel.ui.feature.docker

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.DockerContainer
import cn.clupanel.panel.data.DockerImage
import cn.clupanel.panel.data.DockerOverview
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.DockerRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class DockerUiState(
    val overview: DockerOverview? = null,
    val overviewLoading: Boolean = true,
    val tab: Int = 0,
    val containers: List<DockerContainer> = emptyList(),
    val images: List<DockerImage> = emptyList(),
    val listLoading: Boolean = true,
    val refreshing: Boolean = false,
    val err: String? = null,
    val query: String = "",
    // 容器名 -> 正在执行的 action（不可变 Map，支持多容器并发且互不清除）
    val containerBusy: Map<String, String> = emptyMap(),

    val logTarget: String? = null,
    val logTail: Int = 200,
    val logText: String = "",
    val logLoading: Boolean = false,
    val logErr: String? = null,

    val showPull: Boolean = false,
    val pullImage: String = "",
    val pullBusy: Boolean = false,
    val pullErr: String? = null,

    val pruneBusy: Boolean = false,
    val pruneResult: String? = null,
)

class DockerViewModel(
    private val server: ServerInfo,
    private val repo: DockerRepo = DockerRepo(),
) : BaseViewModel() {

    private val _uiState = MutableStateFlow(DockerUiState())
    val uiState: StateFlow<DockerUiState> = _uiState.asStateFlow()

    private var listJob: Job? = null
    private var overviewJob: Job? = null
    private var logJob: Job? = null

    init {
        loadOverview()
        loadTabList(0, clearOld = true)
    }

    /** 概览只在首次、手动下拉刷新、写操作完成后拉取，切 Tab 绝不触发。 */
    private fun loadOverview() {
        overviewJob?.cancel()
        overviewJob = viewModelScope.launch {
            when (val r = safeCall { repo.overview(server) }) {
                is ApiResult.Success -> _uiState.update {
                    it.copy(
                        overview = r.value,
                        overviewLoading = false,
                        err = if (!r.value.installed) null else it.err,
                    )
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(
                        overviewLoading = false,
                        err = if (r.isUnauthorized) it.err else r.message,
                    )
                }
            }
        }
    }

    fun refresh() {
        overviewJob?.cancel()
        listJob?.cancel()
        val tab = _uiState.value.tab
        viewModelScope.launch {
            _uiState.update { it.copy(refreshing = true, listLoading = true) }
            var firstErr: String? = null
            when (val r = safeCall { repo.overview(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(overview = r.value, overviewLoading = false) }
                is ApiResult.Failure -> if (!r.isUnauthorized) firstErr = r.message
            }
            if (_uiState.value.overview?.installed == false) {
                _uiState.update {
                    it.copy(
                        refreshing = false,
                        listLoading = false,
                        err = firstErr,
                        containers = emptyList(),
                        images = emptyList(),
                    )
                }
                return@launch
            }
            if (tab == 0) {
                when (val r = safeCall { repo.containers(server) }) {
                    is ApiResult.Success -> if (_uiState.value.tab == 0) {
                        _uiState.update { it.copy(containers = r.value) }
                    }
                    is ApiResult.Failure -> if (!r.isUnauthorized) firstErr = firstErr ?: r.message
                }
            } else {
                when (val r = safeCall { repo.images(server) }) {
                    is ApiResult.Success -> if (_uiState.value.tab == 1) {
                        _uiState.update { it.copy(images = r.value) }
                    }
                    is ApiResult.Failure -> if (!r.isUnauthorized) firstErr = firstErr ?: r.message
                }
            }
            if (_uiState.value.tab == tab) {
                _uiState.update { it.copy(refreshing = false, listLoading = false, err = firstErr) }
            } else {
                _uiState.update { it.copy(refreshing = false) }
            }
        }
    }

    fun selectTab(index: Int) {
        if (index !in 0..1 || index == _uiState.value.tab) return
        _uiState.update {
            it.copy(
                tab = index,
                listLoading = true,
                err = null,
                // 切 Tab 清理目标页旧列表，加载期间只显示加载态，不串页/不展示过期数据
                containers = if (index == 0) emptyList() else it.containers,
                images = if (index == 1) emptyList() else it.images,
            )
        }
        loadTabList(index, clearOld = false)
    }

    private fun loadTabList(tab: Int, clearOld: Boolean) {
        listJob?.cancel()
        listJob = viewModelScope.launch {
            _uiState.update {
                it.copy(
                    listLoading = true,
                    containers = if (tab == 0 && clearOld) emptyList() else it.containers,
                    images = if (tab == 1 && clearOld) emptyList() else it.images,
                )
            }
            if (tab == 0) {
                when (val r = safeCall { repo.containers(server) }) {
                    is ApiResult.Success -> if (_uiState.value.tab == 0) {
                        _uiState.update { it.copy(containers = r.value, listLoading = false, err = null) }
                    }
                    is ApiResult.Failure -> if (_uiState.value.tab == 0) {
                        _uiState.update {
                            it.copy(
                                listLoading = false,
                                err = if (r.isUnauthorized) it.err else r.message,
                            )
                        }
                    }
                }
            } else {
                when (val r = safeCall { repo.images(server) }) {
                    is ApiResult.Success -> if (_uiState.value.tab == 1) {
                        _uiState.update { it.copy(images = r.value, listLoading = false, err = null) }
                    }
                    is ApiResult.Failure -> if (_uiState.value.tab == 1) {
                        _uiState.update {
                            it.copy(
                                listLoading = false,
                                err = if (r.isUnauthorized) it.err else r.message,
                            )
                        }
                    }
                }
            }
        }
    }

    private fun refreshCurrentList() {
        loadTabList(_uiState.value.tab, clearOld = false)
    }

    private fun refreshAfterWrite() {
        // 仅刷新当前 Tab 列表；overview 严格只在首次与手动刷新时拉取
        refreshCurrentList()
    }

    fun setQuery(q: String) {
        _uiState.update { it.copy(query = q) }
    }

    fun cleanName(raw: String): String = raw.removePrefix("/")

    fun containerAct(c: DockerContainer, action: String, force: Boolean = false) {
        val name = cleanName(c.name)
        if (name.isBlank()) return
        if (_uiState.value.containerBusy.containsKey(name)) return
        _uiState.update { it.copy(containerBusy = it.containerBusy + (name to action)) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.containerAction(server, name, action, force) }) {
                    is ApiResult.Success -> {
                        // 修复 store.md ⑨：act 成功后立即清空残留错误横幅
                        _uiState.update { it.copy(err = null) }
                        val msg = when (action) {
                            "start" -> "容器 $name 已启动"
                            "stop" -> "容器 $name 已停止"
                            "restart" -> "容器 $name 重启指令已发送"
                            "remove" -> "容器 $name 已删除"
                            else -> "操作完成"
                        }
                        toast(msg, NoticeKind.Success)
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) {
                            _uiState.update { it.copy(err = r.message) }
                            toast(r.message, NoticeKind.Error)
                        }
                    }
                }
            } finally {
                _uiState.update { it.copy(containerBusy = it.containerBusy - name) }
                refreshAfterWrite()
            }
        }
    }

    // ---- 容器日志 ----

    fun openLogs(c: DockerContainer) {
        val name = cleanName(c.name)
        logJob?.cancel()
        _uiState.update {
            it.copy(logTarget = name, logTail = 200, logText = "", logErr = null, logLoading = true)
        }
        fetchLogs()
    }

    fun closeLogs() {
        logJob?.cancel()
        logJob = null
        _uiState.update { it.copy(logTarget = null, logText = "", logErr = null, logLoading = false) }
    }

    fun setLogTail(tail: Int) {
        if (tail != 200 && tail != 500) return
        if (_uiState.value.logTail == tail) return
        _uiState.update { it.copy(logTail = tail, logText = "", logErr = null) }
        fetchLogs()
    }

    fun reloadLogs() = fetchLogs()

    private fun fetchLogs() {
        val name = _uiState.value.logTarget ?: return
        val tail = _uiState.value.logTail
        logJob?.cancel()
        logJob = viewModelScope.launch {
            _uiState.update { it.copy(logLoading = true, logErr = null) }
            when (val r = safeCall { repo.logs(server, name, tail) }) {
                is ApiResult.Success -> if (_uiState.value.logTarget == name) {
                    _uiState.update { it.copy(logText = r.value, logLoading = false, logErr = null) }
                }
                is ApiResult.Failure -> if (!r.isUnauthorized && _uiState.value.logTarget == name) {
                    _uiState.update { it.copy(logLoading = false, logErr = r.message) }
                }
            }
        }
    }

    // ---- 镜像拉取 / 清理 ----

    fun openPull() {
        _uiState.update { it.copy(showPull = true, pullImage = "", pullErr = null) }
    }

    fun closePull() {
        if (_uiState.value.pullBusy) return
        _uiState.update { it.copy(showPull = false, pullErr = null) }
    }

    fun setPullImage(v: String) {
        _uiState.update { it.copy(pullImage = v, pullErr = null) }
    }

    fun confirmPull() {
        val s = _uiState.value
        if (s.pullBusy) return
        val img = s.pullImage.trim()
        if (img.isEmpty()) {
            _uiState.update { it.copy(pullErr = "请填写镜像名称，例如 nginx:latest") }
            return
        }
        _uiState.update { it.copy(pullBusy = true, pullErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.pull(server, img) }) {
                is ApiResult.Success -> {
                    val (ok, out) = r.value
                    if (ok) {
                        _uiState.update {
                            it.copy(showPull = false, pullImage = "", pullErr = null, pullBusy = false, err = null)
                        }
                        toast("镜像 $img 拉取成功", NoticeKind.Success)
                        refreshAfterWrite()
                    } else {
                        // ok=false：output 通过 FormDialog 的 ErrorBanner 展示在弹窗内部
                        _uiState.update {
                            it.copy(
                                pullBusy = false,
                                pullErr = out.ifBlank { "镜像拉取失败（无输出信息）" },
                            )
                        }
                    }
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(
                            pullBusy = false,
                            pullErr = if (r.isUnauthorized) it.pullErr else r.message,
                        )
                    }
                }
            }
        }
    }

    fun dismissPruneResult() {
        _uiState.update { it.copy(pruneResult = null) }
    }

    fun prune() {
        if (_uiState.value.pruneBusy) return
        _uiState.update { it.copy(pruneBusy = true, pruneResult = null) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.prune(server) }) {
                    is ApiResult.Success -> {
                        _uiState.update {
                            it.copy(
                                pruneResult = r.value.ifBlank { "清理完成（无悬空镜像或输出为空）" },
                                err = null,
                            )
                        }
                        toast("悬空镜像清理完成", NoticeKind.Success)
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) {
                            _uiState.update { it.copy(err = r.message) }
                            toast(r.message, NoticeKind.Error)
                        }
                    }
                }
            } finally {
                _uiState.update { it.copy(pruneBusy = false) }
                refreshAfterWrite()
            }
        }
    }
}
