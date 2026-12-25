package cn.clupanel.panel.ui.feature.docker

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.DockerContainer
import cn.clupanel.panel.data.DockerImage
import cn.clupanel.panel.data.DockerOverview
import cn.clupanel.panel.data.DockerStatus
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.DockerComposeProject
import cn.clupanel.panel.data.api.DockerComposeUpgradeResult
import cn.clupanel.panel.data.api.DockerContainerDetail
import cn.clupanel.panel.data.api.DockerMount
import cn.clupanel.panel.data.api.DockerNetworkInfo
import cn.clupanel.panel.data.api.DockerNetworkMember
import cn.clupanel.panel.data.api.DockerReverseProxyResult
import cn.clupanel.panel.data.api.DockerSearchItem
import cn.clupanel.panel.data.api.DockerUpgradeHistoryItem
import cn.clupanel.panel.data.api.DockerVolumeDetail
import cn.clupanel.panel.data.api.DockerVolumeInfo
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.DockerRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject

// 与后端 appstore.go nameRe 严格一致：3-40 位小写字母/数字/短横线，首尾为字母数字
val DOCKER_NAME_RE = Regex("^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$")
private val CPU_LIMIT_RE = Regex("^(0\\.[1-9]|[1-9](\\.\\d)?|1[0-5](\\.\\d)?|16)$")
private val MEM_LIMIT_RE = Regex("^(64m|128m|256m|512m|1g|2g|4g)$")
private val DOMAIN_RE = Regex(
    "^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$",
    RegexOption.IGNORE_CASE,
)

const val DOCKER_DEFAULT_COMPOSE_YAML = """services:
  app:
    image: nginx:alpine
    ports:
      - "8080:80"
    restart: unless-stopped
"""

data class DockerUiState(
    val role: String = "",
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

    // Docker Hub 搜索
    val hubQuery: String = "",
    val hubSearching: Boolean = false,
    val hubSearched: Boolean = false,
    val hubResults: List<DockerSearchItem> = emptyList(),
    val hubErr: String? = null,
    val hubPulling: Set<String> = emptySet(),

    // 容器详情弹窗
    val detailTarget: String? = null,
    val detail: DockerContainerDetail? = null,
    val detailLoading: Boolean = false,
    val detailErr: String? = null,
    val detailMounts: List<DockerMount> = emptyList(),
    val detailMountsErr: String? = null,
    val detailStats: JsonObject? = null,
    val detailStatsLoading: Boolean = false,

    // 一键反代弹窗
    val proxyTarget: String? = null,
    val proxyPorts: List<Int> = emptyList(),
    val proxyUpstream: String = "",
    val proxyDomain: String = "",
    val proxyPort: Int? = null,
    val proxyLoading: Boolean = false,
    val proxyBusy: Boolean = false,
    val proxyErr: String? = null,
    val proxyResult: DockerReverseProxyResult? = null,

    // Compose 编排 Tab（index=1）
    val dockerStatus: DockerStatus? = null,
    val composeProjects: List<DockerComposeProject> = emptyList(),
    val composeListErr: String? = null,

    val composeTarget: String? = null,
    val composeContent: String = "",
    val composeLoading: Boolean = false,
    val composeSaving: Boolean = false,
    val composeErr: String? = null,
    val confirmComposeSave: Boolean = false,

    val showDeploy: Boolean = false,
    val deployName: String = "",
    val deployContent: String = DOCKER_DEFAULT_COMPOSE_YAML,
    val deployCpu: String = "",
    val deployMem: String = "",
    val deployBusy: Boolean = false,
    val deployErr: String? = null,

    val upgradeConfirmTarget: String? = null,
    val upgradeBusyName: String? = null,
    val upgradeResultTitle: String = "",
    val upgradeResult: DockerComposeUpgradeResult? = null,

    val historyTarget: String? = null,
    val historyItems: List<DockerUpgradeHistoryItem> = emptyList(),
    val historyLoading: Boolean = false,
    val historyErr: String? = null,

    // 网络 Tab（index=2）
    val networks: List<DockerNetworkInfo> = emptyList(),
    val networksUnavailable: Boolean = false,
    val networkBusy: Set<String> = emptySet(),
    val deleteNetworkTarget: DockerNetworkInfo? = null,
    val showNetworkCreate: Boolean = false,
    val networkName: String = "",
    val networkDriver: String = "bridge",
    val networkCreateBusy: Boolean = false,
    val networkCreateErr: String? = null,

    val networkMembersTarget: String? = null,
    val networkMembers: List<DockerNetworkMember> = emptyList(),
    val networkMembersLoading: Boolean = false,
    val networkMembersErr: String? = null,

    // 存储卷 Tab（index=3）
    val volumes: List<DockerVolumeInfo> = emptyList(),
    val volumesUnavailable: Boolean = false,
    val volumeBusy: Set<String> = emptySet(),
    val deleteVolumeTarget: String? = null,

    val volumeDetailTarget: String? = null,
    val volumeDetail: DockerVolumeDetail? = null,
    val volumeDetailLoading: Boolean = false,
    val volumeDetailErr: String? = null,
) {
    val isViewer: Boolean get() = role == "viewer"

    companion object {
        const val TAB_CONTAINERS = 0
        const val TAB_COMPOSE = 1
        const val TAB_NETWORKS = 2
        const val TAB_VOLUMES = 3
        const val TAB_IMAGES = 4
    }
}

class DockerViewModel(
    private val server: ServerInfo,
    private val repo: DockerRepo = DockerRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {

    private val _uiState = MutableStateFlow(DockerUiState())
    val uiState: StateFlow<DockerUiState> = _uiState.asStateFlow()

    private var listJob: Job? = null
    private var overviewJob: Job? = null
    private var logJob: Job? = null
    private var detailJob: Job? = null
    private var proxyPreviewJob: Job? = null
    private var composeJob: Job? = null
    private var membersJob: Job? = null
    private var volumeDetailJob: Job? = null
    private var historyJob: Job? = null
    private var hubSearchJob: Job? = null

    init {
        loadRole()
        loadOverview()
        loadTabList(0, clearOld = true)
    }

    private fun loadRole() {
        viewModelScope.launch {
            when (val r = safeCall { authRepo.me(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(role = r.value.role) }
                is ApiResult.Failure -> Unit // 401 由 safeCall 统一处理，其余失败不阻断页面
            }
        }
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
                        networks = emptyList(),
                        volumes = emptyList(),
                    )
                }
                return@launch
            }
            val tabErr = loadTabData(tab)
            if (!tabErr.isNullOrBlank()) firstErr = firstErr ?: tabErr
            _uiState.update { it.copy(refreshing = false, listLoading = false, err = firstErr) }
        }
    }

    fun reloadCurrentTab() {
        loadTabList(_uiState.value.tab, clearOld = false)
    }

    fun selectTab(index: Int) {
        if (index !in 0..4 || index == _uiState.value.tab) return
        listJob?.cancel()
        _uiState.update {
            it.copy(
                tab = index,
                listLoading = true,
                err = null,
                query = "",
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
                    err = null,
                    containers = if (tab == 0 && clearOld) emptyList() else it.containers,
                    composeProjects = if (tab == 1 && clearOld) emptyList() else it.composeProjects,
                    networks = if (tab == 2 && clearOld) emptyList() else it.networks,
                    volumes = if (tab == 3 && clearOld) emptyList() else it.volumes,
                    images = if (tab == 4 && clearOld) emptyList() else it.images,
                )
            }
            val err = loadTabData(tab)
            if (_uiState.value.tab == tab) {
                _uiState.update { it.copy(listLoading = false, err = err) }
            }
        }
    }

    /** 拉取指定 Tab 数据（不直接改 listLoading），返回非未授权错误文案。 */
    private suspend fun loadTabData(tab: Int): String? {
        return when (tab) {
            DockerUiState.TAB_CONTAINERS -> {
                when (val r = safeCall { repo.containers(server) }) {
                    is ApiResult.Success -> {
                        if (_uiState.value.tab == tab) _uiState.update { it.copy(containers = r.value) }
                        null
                    }
                    is ApiResult.Failure -> if (r.isUnauthorized) null else r.message
                }
            }
            DockerUiState.TAB_COMPOSE -> {
                if (_uiState.value.isViewer) return null
                when (val st = safeCall { repo.status(server) }) {
                    is ApiResult.Success -> _uiState.update { it.copy(dockerStatus = st.value) }
                    is ApiResult.Failure -> Unit
                }
                when (val r = safeCall { repo.composeProjects(server) }) {
                    is ApiResult.Success -> {
                        if (_uiState.value.tab == tab) {
                            _uiState.update { it.copy(composeProjects = r.value, composeListErr = null) }
                        }
                        null
                    }
                    is ApiResult.Failure -> if (r.isUnauthorized) null else r.message
                }
            }
            DockerUiState.TAB_NETWORKS -> {
                when (val r = safeCall { repo.networks(server) }) {
                    is ApiResult.Success -> {
                        if (_uiState.value.tab == tab) {
                            _uiState.update {
                                it.copy(networks = r.value.items, networksUnavailable = r.value.dockerUnavailable)
                            }
                        }
                        null
                    }
                    is ApiResult.Failure -> if (r.isUnauthorized) null else r.message
                }
            }
            DockerUiState.TAB_VOLUMES -> {
                when (val r = safeCall { repo.volumes(server) }) {
                    is ApiResult.Success -> {
                        if (_uiState.value.tab == tab) {
                            _uiState.update {
                                it.copy(volumes = r.value.items, volumesUnavailable = r.value.dockerUnavailable)
                            }
                        }
                        null
                    }
                    is ApiResult.Failure -> if (r.isUnauthorized) null else r.message
                }
            }
            else -> {
                when (val r = safeCall { repo.images(server) }) {
                    is ApiResult.Success -> {
                        if (_uiState.value.tab == tab) _uiState.update { it.copy(images = r.value) }
                        null
                    }
                    is ApiResult.Failure -> if (r.isUnauthorized) null else r.message
                }
            }
        }
    }

    private fun refreshCurrentList() {
        viewModelScope.launch {
            val tab = _uiState.value.tab
            loadTabData(tab)
        }
    }

    fun setQuery(q: String) {
        _uiState.update { it.copy(query = q) }
    }

    fun cleanName(raw: String): String = raw.removePrefix("/")

    fun containerAct(c: DockerContainer, action: String, force: Boolean = false) {
        if (_uiState.value.isViewer) return
        val name = cleanName(c.name)
        if (name.isBlank()) return
        if (_uiState.value.containerBusy.containsKey(name)) return
        _uiState.update { it.copy(containerBusy = it.containerBusy + (name to action)) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.containerAction(server, name, action, force) }) {
                    is ApiResult.Success -> {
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
                refreshCurrentList()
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

    // ---- 容器详情 / 挂载 / 统计 ----

    fun openDetail(c: DockerContainer) {
        val name = cleanName(c.name)
        detailJob?.cancel()
        _uiState.update {
            it.copy(
                detailTarget = name,
                detail = null,
                detailLoading = true,
                detailErr = null,
                detailMounts = emptyList(),
                detailMountsErr = null,
                detailStats = null,
                detailStatsLoading = false,
            )
        }
        detailJob = viewModelScope.launch {
            when (val r = safeCall { repo.containerDetail(server, name) }) {
                is ApiResult.Success -> if (_uiState.value.detailTarget == name) {
                    _uiState.update { it.copy(detail = r.value, detailLoading = false) }
                    loadMountsAndStats(name, r.value.status.equals("running", ignoreCase = true))
                }
                is ApiResult.Failure -> if (_uiState.value.detailTarget == name) {
                    _uiState.update {
                        it.copy(
                            detailLoading = false,
                            detailErr = if (r.isUnauthorized) null else r.message,
                        )
                    }
                }
            }
        }
    }

    private suspend fun loadMountsAndStats(name: String, running: Boolean) {
        when (val m = safeCall { repo.containerMounts(server, name) }) {
            is ApiResult.Success -> if (_uiState.value.detailTarget == name) {
                _uiState.update { it.copy(detailMounts = m.value, detailMountsErr = null) }
            }
            is ApiResult.Failure -> if (!m.isUnauthorized && _uiState.value.detailTarget == name) {
                _uiState.update { it.copy(detailMountsErr = m.message) }
            }
        }
        if (running) loadStatsOnly(name)
    }

    private suspend fun loadStatsOnly(name: String) {
        _uiState.update { it.copy(detailStatsLoading = true) }
        when (val s = safeCall { repo.containerStats(server, name) }) {
            is ApiResult.Success -> if (_uiState.value.detailTarget == name) {
                _uiState.update { it.copy(detailStats = s.value, detailStatsLoading = false) }
            }
            is ApiResult.Failure -> if (_uiState.value.detailTarget == name) {
                _uiState.update { it.copy(detailStatsLoading = false) }
            }
        }
    }

    fun reloadStats() {
        val name = _uiState.value.detailTarget ?: return
        viewModelScope.launch { loadStatsOnly(name) }
    }

    fun closeDetail() {
        detailJob?.cancel()
        detailJob = null
        _uiState.update {
            it.copy(detailTarget = null, detail = null, detailErr = null, detailLoading = false, detailStatsLoading = false)
        }
    }

    // ---- 一键反向代理 ----

    fun openReverseProxy(containerName: String) {
        if (_uiState.value.isViewer) return
        val name = containerName.removePrefix("/")
        detailJob?.cancel()
        proxyPreviewJob?.cancel()
        _uiState.update {
            it.copy(
                detailTarget = null,
                proxyTarget = name,
                proxyPorts = emptyList(),
                proxyUpstream = "",
                proxyDomain = "",
                proxyPort = null,
                proxyLoading = true,
                proxyBusy = false,
                proxyErr = null,
                proxyResult = null,
            )
        }
        proxyPreviewJob = viewModelScope.launch {
            when (val r = safeCall { repo.reverseProxyPreview(server, name) }) {
                is ApiResult.Success -> if (_uiState.value.proxyTarget == name) {
                    _uiState.update {
                        it.copy(
                            proxyLoading = false,
                            proxyPorts = r.value.ports,
                            proxyUpstream = r.value.upstream,
                            proxyPort = r.value.ports.firstOrNull(),
                        )
                    }
                }
                is ApiResult.Failure -> if (_uiState.value.proxyTarget == name) {
                    _uiState.update {
                        it.copy(
                            proxyLoading = false,
                            proxyErr = if (r.isUnauthorized) null else r.message,
                        )
                    }
                }
            }
        }
    }

    fun setProxyDomain(v: String) {
        _uiState.update { it.copy(proxyDomain = v, proxyErr = null) }
    }

    fun selectProxyPort(port: Int?) {
        _uiState.update { it.copy(proxyPort = port) }
    }

    fun retryProxyPreview() {
        val name = _uiState.value.proxyTarget ?: return
        proxyPreviewJob?.cancel()
        _uiState.update { it.copy(proxyLoading = true, proxyErr = null) }
        proxyPreviewJob = viewModelScope.launch {
            when (val r = safeCall { repo.reverseProxyPreview(server, name) }) {
                is ApiResult.Success -> _uiState.update {
                    it.copy(proxyLoading = false, proxyPorts = r.value.ports, proxyUpstream = r.value.upstream, proxyPort = r.value.ports.firstOrNull())
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(proxyLoading = false, proxyErr = if (r.isUnauthorized) it.proxyErr else r.message)
                }
            }
        }
    }

    fun closeReverseProxy() {
        if (_uiState.value.proxyBusy) return
        proxyPreviewJob?.cancel()
        _uiState.update { it.copy(proxyTarget = null, proxyResult = null, proxyErr = null) }
    }

    fun submitReverseProxy() {
        val s = _uiState.value
        val target = s.proxyTarget ?: return
        if (s.proxyBusy || s.proxyLoading) return
        val domain = s.proxyDomain.trim().lowercase()
        if (domain.isBlank() || !domain.contains('.') || !DOMAIN_RE.matches(domain)) {
            _uiState.update { it.copy(proxyErr = "请输入有效域名（如 app.example.com，仅含字母数字、点与短横线）") }
            return
        }
        if (s.proxyPorts.isEmpty() && s.proxyPort == null) {
            _uiState.update { it.copy(proxyErr = "容器未发布可反代的端口") }
            return
        }
        _uiState.update { it.copy(proxyBusy = true, proxyErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.reverseProxy(server, target, domain, s.proxyPort) }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(proxyBusy = false, proxyResult = r.value) }
                    toast("反代站点 ${r.value.site} 创建成功", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(proxyBusy = false, proxyErr = if (r.isUnauthorized) it.proxyErr else r.message)
                    }
                }
            }
        }
    }

    // ---- 镜像拉取 / 清理 / Hub 搜索 ----

    fun openPull(prefill: String = "") {
        if (_uiState.value.isViewer) return
        _uiState.update { it.copy(showPull = true, pullImage = prefill, pullErr = null) }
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
                        if (_uiState.value.tab == DockerUiState.TAB_IMAGES) refreshCurrentList()
                    } else {
                        _uiState.update {
                            it.copy(pullBusy = false, pullErr = out.ifBlank { "镜像拉取失败（无输出信息）" })
                        }
                    }
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(pullBusy = false, pullErr = if (r.isUnauthorized) it.pullErr else r.message)
                    }
                }
            }
        }
    }

    fun setHubQuery(v: String) {
        _uiState.update { it.copy(hubQuery = v) }
    }

    fun searchHub() {
        val term = _uiState.value.hubQuery.trim()
        if (term.isBlank()) {
            _uiState.update { it.copy(hubErr = "请输入搜索关键词") }
            return
        }
        hubSearchJob?.cancel()
        _uiState.update { it.copy(hubSearching = true, hubErr = null) }
        hubSearchJob = viewModelScope.launch {
            when (val r = safeCall { repo.search(server, term) }) {
                is ApiResult.Success -> _uiState.update {
                    it.copy(hubSearching = false, hubSearched = true, hubResults = r.value, hubErr = null)
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(
                        hubSearching = false,
                        hubSearched = true,
                        hubErr = if (r.isUnauthorized) it.hubErr else r.message,
                    )
                }
            }
        }
    }

    fun pullFromHub(imageName: String) {
        if (_uiState.value.isViewer || imageName in _uiState.value.hubPulling) return
        _uiState.update { it.copy(hubPulling = it.hubPulling + imageName) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.pull(server, imageName) }) {
                    is ApiResult.Success -> {
                        if (r.value.first) {
                            toast("镜像 $imageName 拉取成功", NoticeKind.Success)
                        } else {
                            toast(r.value.second.ifBlank { "镜像 $imageName 拉取失败" }, NoticeKind.Error)
                        }
                    }
                    is ApiResult.Failure -> if (!r.isUnauthorized) {
                        toast(r.message, NoticeKind.Error)
                    }
                }
            } finally {
                _uiState.update { it.copy(hubPulling = it.hubPulling - imageName) }
                if (_uiState.value.tab == DockerUiState.TAB_IMAGES) refreshCurrentList()
            }
        }
    }

    fun dismissPruneResult() {
        _uiState.update { it.copy(pruneResult = null) }
    }

    fun prune() {
        if (_uiState.value.pruneBusy || _uiState.value.isViewer) return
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
                        toast("未使用镜像清理完成", NoticeKind.Success)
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
                if (_uiState.value.tab == DockerUiState.TAB_IMAGES) refreshCurrentList()
            }
        }
    }

    // ---- Compose 编排 ----

    fun openComposeEditor(project: String) {
        if (_uiState.value.isViewer || project.isBlank()) return
        composeJob?.cancel()
        _uiState.update {
            it.copy(
                composeTarget = project,
                composeContent = "",
                composeLoading = true,
                composeSaving = false,
                composeErr = null,
                confirmComposeSave = false,
            )
        }
        composeJob = viewModelScope.launch {
            when (val r = safeCall { repo.composeGet(server, project) }) {
                is ApiResult.Success -> if (_uiState.value.composeTarget == project) {
                    _uiState.update { it.copy(composeContent = r.value.content, composeLoading = false) }
                }
                is ApiResult.Failure -> if (_uiState.value.composeTarget == project) {
                    val msg = if (r.isUnauthorized) null else {
                        r.message + if (r.message.contains("不存在") || r.message.contains("404")) {
                            "\n提示：仅支持通过面板软件商店安装或在本页「部署新 Compose 栈」创建的实例。"
                        } else ""
                    }
                    _uiState.update { it.copy(composeLoading = false, composeErr = msg) }
                }
            }
        }
    }

    fun setComposeContent(v: String) {
        _uiState.update { it.copy(composeContent = v, composeErr = null) }
    }

    fun retryComposeGet() {
        val target = _uiState.value.composeTarget ?: return
        openComposeEditor(target)
    }

    fun closeComposeEditor() {
        val s = _uiState.value
        if (s.composeSaving) return
        composeJob?.cancel()
        _uiState.update { it.copy(composeTarget = null, composeErr = null, confirmComposeSave = false) }
    }

    fun requestComposeSave() {
        val s = _uiState.value
        if (s.composeSaving || s.composeLoading) return
        if (s.composeContent.isBlank()) {
            _uiState.update { it.copy(composeErr = "编排内容不能为空") }
            return
        }
        if (!s.composeContent.contains("services:")) {
            _uiState.update { it.copy(composeErr = "YAML 需包含 services: 段") }
            return
        }
        _uiState.update { it.copy(confirmComposeSave = true) }
    }

    fun cancelComposeSave() {
        _uiState.update { it.copy(confirmComposeSave = false) }
    }

    fun confirmComposeSaveNow() {
        val s = _uiState.value
        val target = s.composeTarget ?: return
        if (s.composeSaving) return
        _uiState.update { it.copy(confirmComposeSave = false, composeSaving = true, composeErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.composeSave(server, target, s.composeContent) }) {
                is ApiResult.Success -> {
                    _uiState.update {
                        it.copy(composeSaving = false, composeTarget = null, composeContent = "")
                    }
                    toast("编排已保存并执行 up -d", NoticeKind.Success)
                    refreshCurrentList()
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(
                            composeSaving = false,
                            composeErr = if (r.isUnauthorized) it.composeErr else r.message,
                        )
                    }
                }
            }
        }
    }

    fun openDeploy() {
        if (_uiState.value.isViewer) return
        _uiState.update {
            it.copy(
                showDeploy = true,
                deployName = "",
                deployContent = DOCKER_DEFAULT_COMPOSE_YAML,
                deployCpu = "",
                deployMem = "",
                deployBusy = false,
                deployErr = null,
            )
        }
    }

    fun closeDeploy() {
        if (_uiState.value.deployBusy) return
        _uiState.update { it.copy(showDeploy = false, deployErr = null) }
    }

    fun setDeployName(v: String) = _uiState.update { it.copy(deployName = v, deployErr = null) }
    fun setDeployContent(v: String) = _uiState.update { it.copy(deployContent = v, deployErr = null) }
    fun setDeployCpu(v: String) = _uiState.update { it.copy(deployCpu = v, deployErr = null) }
    fun setDeployMem(v: String) = _uiState.update { it.copy(deployMem = v, deployErr = null) }

    fun confirmDeploy() {
        val s = _uiState.value
        if (s.deployBusy) return
        val name = s.deployName.trim()
        if (!DOCKER_NAME_RE.matches(name)) {
            _uiState.update { it.copy(deployErr = "实例名须为 3-40 位小写字母、数字或短横线（-），且首尾为字母或数字") }
            return
        }
        if (!s.deployContent.contains("services:")) {
            _uiState.update { it.copy(deployErr = "YAML 内容需包含 services: 段") }
            return
        }
        val cpu = s.deployCpu.trim()
        val mem = s.deployMem.trim()
        if (cpu.isNotEmpty() && !CPU_LIMIT_RE.matches(cpu)) {
            _uiState.update { it.copy(deployErr = "CPU 限额须为 0.1~16（如 0.5、1、2），或留空") }
            return
        }
        if (mem.isNotEmpty() && !MEM_LIMIT_RE.matches(mem)) {
            _uiState.update { it.copy(deployErr = "内存限额须为 64m/128m/256m/512m/1g/2g/4g 之一，或留空") }
            return
        }
        _uiState.update { it.copy(deployBusy = true, deployErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.composeDeploy(server, name, s.deployContent, cpu, mem) }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(showDeploy = false, deployBusy = false, deployName = "") }
                    toast("Compose 栈 ${r.value.appName} 部署成功（${r.value.status.ifBlank { "容器已启动" }}）", NoticeKind.Success)
                    loadTabList(DockerUiState.TAB_COMPOSE, clearOld = false)
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(deployBusy = false, deployErr = if (r.isUnauthorized) it.deployErr else r.message)
                    }
                }
            }
        }
    }

    fun requestUpgrade(name: String) {
        if (_uiState.value.isViewer || _uiState.value.upgradeBusyName != null) return
        _uiState.update { it.copy(upgradeConfirmTarget = name) }
    }

    fun cancelUpgrade() {
        if (_uiState.value.upgradeBusyName != null) return
        _uiState.update { it.copy(upgradeConfirmTarget = null) }
    }

    fun confirmUpgrade() {
        val name = _uiState.value.upgradeConfirmTarget ?: return
        if (_uiState.value.upgradeBusyName != null) return
        _uiState.update { it.copy(upgradeConfirmTarget = null, upgradeBusyName = name) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.composeUpgrade(server, name) }) {
                    is ApiResult.Success -> {
                        _uiState.update {
                            it.copy(upgradeResultTitle = name, upgradeResult = r.value)
                        }
                    }
                    is ApiResult.Failure -> if (!r.isUnauthorized) {
                        _uiState.update {
                            it.copy(
                                upgradeResultTitle = name,
                                upgradeResult = DockerComposeUpgradeResult(false, false, "", r.message),
                            )
                        }
                    }
                }
            } finally {
                _uiState.update { it.copy(upgradeBusyName = null) }
                refreshCurrentList()
            }
        }
    }

    fun dismissUpgradeResult() {
        _uiState.update { it.copy(upgradeResult = null) }
    }

    fun openHistory(name: String) {
        historyJob?.cancel()
        _uiState.update {
            it.copy(historyTarget = name, historyItems = emptyList(), historyLoading = true, historyErr = null)
        }
        historyJob = viewModelScope.launch {
            when (val r = safeCall { repo.composeHistory(server, name) }) {
                is ApiResult.Success -> if (_uiState.value.historyTarget == name) {
                    _uiState.update { it.copy(historyItems = r.value, historyLoading = false) }
                }
                is ApiResult.Failure -> if (_uiState.value.historyTarget == name) {
                    _uiState.update {
                        it.copy(historyLoading = false, historyErr = if (r.isUnauthorized) null else r.message)
                    }
                }
            }
        }
    }

    fun closeHistory() {
        historyJob?.cancel()
        _uiState.update { it.copy(historyTarget = null, historyErr = null) }
    }

    // ---- 网络 ----

    fun openNetworkCreate() {
        if (_uiState.value.isViewer) return
        _uiState.update {
            it.copy(showNetworkCreate = true, networkName = "", networkDriver = "bridge", networkCreateErr = null)
        }
    }

    fun closeNetworkCreate() {
        if (_uiState.value.networkCreateBusy) return
        _uiState.update { it.copy(showNetworkCreate = false, networkCreateErr = null) }
    }

    fun setNetworkName(v: String) = _uiState.update { it.copy(networkName = v, networkCreateErr = null) }
    fun setNetworkDriver(v: String) = _uiState.update { it.copy(networkDriver = v, networkCreateErr = null) }

    fun confirmCreateNetwork() {
        val s = _uiState.value
        if (s.networkCreateBusy) return
        val name = s.networkName.trim()
        val driver = s.networkDriver.trim().ifBlank { "bridge" }
        if (!DOCKER_NAME_RE.matches(name)) {
            _uiState.update { it.copy(networkCreateErr = "网络名须为 3-40 位小写字母、数字或短横线（-），且首尾为字母或数字") }
            return
        }
        if (!driver.all { it.isLetterOrDigit() || it == '_' || it == '-' }) {
            _uiState.update { it.copy(networkCreateErr = "驱动名非法") }
            return
        }
        _uiState.update { it.copy(networkCreateBusy = true, networkCreateErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.createNetwork(server, name, driver) }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(showNetworkCreate = false, networkCreateBusy = false) }
                    toast("网络 $name 创建成功", NoticeKind.Success)
                    refreshCurrentList()
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(
                            networkCreateBusy = false,
                            networkCreateErr = if (r.isUnauthorized) it.networkCreateErr else r.message,
                        )
                    }
                }
            }
        }
    }

    fun requestDeleteNetwork(n: DockerNetworkInfo) {
        if (_uiState.value.isViewer || n.builtin) return
        _uiState.update { it.copy(deleteNetworkTarget = n) }
    }

    fun cancelDeleteNetwork() {
        _uiState.update { it.copy(deleteNetworkTarget = null) }
    }

    fun confirmDeleteNetwork() {
        val target = _uiState.value.deleteNetworkTarget ?: return
        val name = target.name
        if (name.isBlank() || target.builtin || name in _uiState.value.networkBusy) return
        _uiState.update { it.copy(networkBusy = it.networkBusy + name) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.deleteNetwork(server, name) }) {
                    is ApiResult.Success -> toast("网络 $name 已删除", NoticeKind.Success)
                    is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            } finally {
                _uiState.update {
                    it.copy(networkBusy = it.networkBusy - name, deleteNetworkTarget = null)
                }
                if (_uiState.value.tab == DockerUiState.TAB_NETWORKS) refreshCurrentList()
            }
        }
    }

    fun openNetworkMembers(name: String) {
        membersJob?.cancel()
        _uiState.update {
            it.copy(networkMembersTarget = name, networkMembers = emptyList(), networkMembersLoading = true, networkMembersErr = null)
        }
        membersJob = viewModelScope.launch {
            when (val r = safeCall { repo.networkMembers(server, name) }) {
                is ApiResult.Success -> if (_uiState.value.networkMembersTarget == name) {
                    _uiState.update { it.copy(networkMembers = r.value, networkMembersLoading = false) }
                }
                is ApiResult.Failure -> if (_uiState.value.networkMembersTarget == name) {
                    _uiState.update {
                        it.copy(networkMembersLoading = false, networkMembersErr = if (r.isUnauthorized) null else r.message)
                    }
                }
            }
        }
    }

    fun closeNetworkMembers() {
        membersJob?.cancel()
        _uiState.update { it.copy(networkMembersTarget = null, networkMembersErr = null) }
    }

    // ---- 存储卷 ----

    fun openVolumeDetail(name: String) {
        volumeDetailJob?.cancel()
        _uiState.update {
            it.copy(volumeDetailTarget = name, volumeDetail = null, volumeDetailLoading = true, volumeDetailErr = null)
        }
        volumeDetailJob = viewModelScope.launch {
            when (val r = safeCall { repo.volumeDetail(server, name) }) {
                is ApiResult.Success -> if (_uiState.value.volumeDetailTarget == name) {
                    _uiState.update { it.copy(volumeDetail = r.value, volumeDetailLoading = false) }
                }
                is ApiResult.Failure -> if (_uiState.value.volumeDetailTarget == name) {
                    _uiState.update {
                        it.copy(volumeDetailLoading = false, volumeDetailErr = if (r.isUnauthorized) null else r.message)
                    }
                }
            }
        }
    }

    fun closeVolumeDetail() {
        volumeDetailJob?.cancel()
        _uiState.update { it.copy(volumeDetailTarget = null, volumeDetailErr = null) }
    }

    fun requestDeleteVolume(name: String) {
        if (_uiState.value.isViewer || name.isBlank()) return
        _uiState.update { it.copy(deleteVolumeTarget = name) }
    }

    fun cancelDeleteVolume() {
        _uiState.update { it.copy(deleteVolumeTarget = null) }
    }

    fun confirmDeleteVolume() {
        val name = _uiState.value.deleteVolumeTarget ?: return
        if (name in _uiState.value.volumeBusy) return
        _uiState.update { it.copy(volumeBusy = it.volumeBusy + name) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.deleteVolume(server, name) }) {
                    is ApiResult.Success -> {
                        toast("存储卷 $name 已删除", NoticeKind.Success)
                        if (_uiState.value.volumeDetailTarget == name) closeVolumeDetail()
                    }
                    is ApiResult.Failure -> if (!r.isUnauthorized) {
                        toast(r.message, NoticeKind.Error)
                        _uiState.update { it.copy(volumeDetailErr = if (it.volumeDetailTarget == name) r.message else it.volumeDetailErr) }
                    }
                }
            } finally {
                _uiState.update {
                    it.copy(volumeBusy = it.volumeBusy - name, deleteVolumeTarget = null)
                }
                if (_uiState.value.tab == DockerUiState.TAB_VOLUMES) refreshCurrentList()
            }
        }
    }
}
