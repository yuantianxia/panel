package cn.clupanel.panel.ui.feature.virt

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.VirtCheckResult
import cn.clupanel.panel.data.api.VirtForward
import cn.clupanel.panel.data.api.VirtInstance
import cn.clupanel.panel.data.api.VirtTask
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.VirtRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

data class VirtUiState(
    val check: VirtCheckResult? = null,
    val instances: List<VirtInstance> = emptyList(),
    val tasks: List<VirtTask> = emptyList(),
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val err: String? = null,
    val role: String = "",
    val tab: Int = 0,
    val engineFilter: String = "",
    val query: String = "",
    val busyIds: Set<String> = emptySet(),
    val syncBusy: Boolean = false,

    val resizeTarget: VirtInstance? = null,
    val resizeVcpu: String = "",
    val resizeMem: String = "",
    val resizeBusy: Boolean = false,
    val resizeErr: String? = null,

    val deleteTarget: VirtInstance? = null,
    val deleteDisks: Boolean = false,
    val deleteBusy: Boolean = false,
    val deleteErr: String? = null,

    val forwardTarget: VirtInstance? = null,
    val forwards: List<VirtForward> = emptyList(),
    val forwardsLoading: Boolean = false,
    val forwardListen: String = "",
    val forwardTargetPort: String = "",
    val forwardProto: String = "tcp",
    val forwardBusy: Boolean = false,
    val forwardErr: String? = null,
) {
    val canWrite: Boolean get() = role == "admin" || role == "operator"
    val isAdmin: Boolean get() = role == "admin"
    val activeTaskCount: Int get() = tasks.count { it.status == "running" || it.status == "cancelling" }

    val filteredInstances: List<VirtInstance>
        get() {
            val q = query.trim().lowercase()
            return instances.filter { inst ->
                (engineFilter.isBlank() || inst.engine == engineFilter) &&
                    (q.isEmpty() || inst.name.lowercase().contains(q) ||
                        inst.os.lowercase().contains(q) ||
                        inst.engine.contains(q) ||
                        inst.ips.any { ip -> ip.lowercase().contains(q) })
            }
        }
}

class VirtViewModel(
    private val server: ServerInfo,
    private val repo: VirtRepo = VirtRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {

    private val _uiState = MutableStateFlow(VirtUiState())
    val uiState: StateFlow<VirtUiState> = _uiState.asStateFlow()

    private var pollJob: Job? = null
    private var forwardsJob: Job? = null
    private var foreground: Boolean = true

    init {
        viewModelScope.launch {
            when (val r = safeCall { authRepo.me(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(role = r.value.role) }
                is ApiResult.Failure -> if (!r.isUnauthorized) Unit
            }
        }
        refresh()
        loadTasksInternal(silent = true)
    }

    // ---- 页面生命周期与自动轮询 ----

    fun onResume() {
        foreground = true
        // 回到前台立即拉一次任务（可能由 Web 端发起），有活动任务时启动 3s 轮询
        viewModelScope.launch {
            loadTasksInternal(silent = true)
            ensurePolling()
        }
    }

    fun onPause() {
        foreground = false
        pollJob?.cancel()
        pollJob = null
    }

    override fun onCleared() {
        pollJob?.cancel()
        pollJob = null
        super.onCleared()
    }

    private fun hasActiveTask(): Boolean =
        _uiState.value.tasks.any { it.status == "running" || it.status == "cancelling" }

    private fun ensurePolling() {
        if (!foreground || !hasActiveTask()) return
        if (pollJob?.isActive == true) return
        pollJob = viewModelScope.launch {
            while (isActive && foreground) {
                delay(3_000L)
                if (!foreground) break
                fetchInstancesSilent()
                val keepGoing = fetchTasksSilent()
                if (!keepGoing) break
            }
        }
    }

    private suspend fun fetchTasksSilent(): Boolean {
        return when (val r = safeCall { repo.tasks(server) }) {
            is ApiResult.Success -> {
                _uiState.update { it.copy(tasks = r.value) }
                r.value.any { t -> t.status == "running" || t.status == "cancelling" }
            }
            is ApiResult.Failure -> hasActiveTask()
        }
    }

    private suspend fun fetchInstancesSilent(): Boolean {
        return when (val r = safeCall { repo.instances(server) }) {
            is ApiResult.Success -> {
                _uiState.update { it.copy(instances = r.value) }
                true
            }
            is ApiResult.Failure -> false
        }
    }

    private suspend fun fetchCheckSilent() {
        when (val r = safeCall { repo.check(server) }) {
            is ApiResult.Success -> _uiState.update { it.copy(check = r.value) }
            is ApiResult.Failure -> Unit
        }
    }

    fun refresh() {
        viewModelScope.launch {
            if (_uiState.value.refreshing) return@launch
            val hadData = _uiState.value.check != null || _uiState.value.instances.isNotEmpty()
            _uiState.update { it.copy(refreshing = hadData, loading = !hadData) }
            var firstErr: String? = null
            when (val r = safeCall { repo.check(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(check = r.value) }
                is ApiResult.Failure -> if (!r.isUnauthorized) firstErr = r.message
            }
            when (val r = safeCall { repo.instances(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(instances = r.value) }
                is ApiResult.Failure -> if (!r.isUnauthorized) firstErr = firstErr ?: r.message
            }
            when (val r = safeCall { repo.tasks(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(tasks = r.value) }
                is ApiResult.Failure -> if (!r.isUnauthorized) firstErr = firstErr ?: r.message
            }
            _uiState.update {
                it.copy(loading = false, refreshing = false, err = firstErr)
            }
            ensurePolling()
        }
    }

    private fun refreshAfterWrite() {
        viewModelScope.launch {
            fetchInstancesSilent()
            loadTasksInternal(silent = true)
            fetchCheckSilent()
            ensurePolling()
        }
    }

    private fun loadTasksInternal(silent: Boolean = true) {
        viewModelScope.launch {
            when (val r = safeCall { repo.tasks(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(tasks = r.value) }
                is ApiResult.Failure -> if (!silent && !r.isUnauthorized) toast(r.message, NoticeKind.Error)
            }
        }
    }

    fun refreshTasksManual() = loadTasksInternal(silent = false)

    // ---- 筛选与 Tab ----

    fun selectTab(index: Int) {
        if (index !in 0..1 || index == _uiState.value.tab) return
        _uiState.update { it.copy(tab = index) }
        if (index == 1) loadTasksInternal(silent = true)
    }

    fun setEngineFilter(engine: String) {
        if (_uiState.value.engineFilter == engine) return
        _uiState.update { it.copy(engineFilter = engine) }
    }

    fun setQuery(q: String) = _uiState.update { it.copy(query = q) }

    private fun instKey(inst: VirtInstance): String = "inst:${inst.engine}:${inst.id}"

    private fun isBusy(key: String): Boolean = key in _uiState.value.busyIds

    private fun markBusy(key: String, add: Boolean) {
        _uiState.update {
            it.copy(busyIds = if (add) it.busyIds + key else it.busyIds - key)
        }
    }

    // ---- 同步与电源 ----

    fun syncInstances() {
        if (_uiState.value.syncBusy || !_uiState.value.canWrite) return
        viewModelScope.launch {
            _uiState.update { it.copy(syncBusy = true) }
            try {
                when (val r = safeCall { repo.sync(server) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(err = null) }
                        toast("同步完成，共同步 ${r.value} 个实例", NoticeKind.Success)
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                    }
                }
            } finally {
                _uiState.update { it.copy(syncBusy = false) }
                refreshAfterWrite()
            }
        }
    }

    fun power(inst: VirtInstance, action: String) {
        val key = instKey(inst)
        if (!_uiState.value.canWrite || isBusy(key)) return
        markBusy(key, true)
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.power(server, inst.id, action) }) {
                    is ApiResult.Success -> {
                        val warn = r.value.warn?.takeIf { it.isNotBlank() }
                        if (warn != null) {
                            toast(warn, NoticeKind.Info)
                        } else {
                            val msg = when (action) {
                                "start" -> "实例 ${inst.name} 已启动"
                                "stop" -> "实例 ${inst.name} 已停止"
                                "restart" -> "实例 ${inst.name} 重启指令已发送"
                                "force-stop" -> "实例 ${inst.name} 已强制停止"
                                else -> "操作完成"
                            }
                            toast(msg, NoticeKind.Success)
                        }
                    }
                    is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            } finally {
                markBusy(key, false)
                refreshAfterWrite()
            }
        }
    }

    fun ejectIso(inst: VirtInstance) {
        val key = instKey(inst)
        if (!_uiState.value.canWrite || isBusy(key)) return
        markBusy(key, true)
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.ejectIso(server, inst.id) }) {
                    is ApiResult.Success -> toast("已弹出 ${inst.name} 光驱中的 ISO", NoticeKind.Success)
                    is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            } finally {
                markBusy(key, false)
                refreshAfterWrite()
            }
        }
    }

    // ---- 规格调整 ----

    fun openResize(inst: VirtInstance) {
        if (!_uiState.value.canWrite) return
        _uiState.update {
            it.copy(
                resizeTarget = inst,
                resizeVcpu = inst.vcpu.toString(),
                resizeMem = inst.memory_mb.toString(),
                resizeErr = null,
                resizeBusy = false,
            )
        }
    }

    fun closeResize() {
        if (_uiState.value.resizeBusy) return
        _uiState.update { it.copy(resizeTarget = null, resizeErr = null) }
    }

    fun onResizeVcpuChange(v: String) = _uiState.update { it.copy(resizeVcpu = v, resizeErr = null) }
    fun onResizeMemChange(v: String) = _uiState.update { it.copy(resizeMem = v, resizeErr = null) }

    fun confirmResize() {
        val s = _uiState.value
        val target = s.resizeTarget ?: return
        if (s.resizeBusy || !s.canWrite) return
        val vcpu = s.resizeVcpu.trim().toIntOrNull()
        if (vcpu == null || vcpu < 1) {
            _uiState.update { it.copy(resizeErr = "CPU 核数需为不小于 1 的整数") }
            return
        }
        val mem = s.resizeMem.trim().toIntOrNull()
        if (mem == null || mem < 128) {
            _uiState.update { it.copy(resizeErr = "内存需为不小于 128 的整数（MB）") }
            return
        }
        val max = s.check?.max_instance
        if (max != null && max.cpu > 0 && vcpu > max.cpu) {
            _uiState.update { it.copy(resizeErr = "CPU 核数超过单台上限（${max.cpu} 核）") }
            return
        }
        _uiState.update { it.copy(resizeBusy = true, resizeErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.resize(server, target.id, vcpu, mem) }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(resizeBusy = false, resizeTarget = null) }
                    toast(r.value, NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(resizeBusy = false, resizeErr = if (r.isUnauthorized) it.resizeErr else r.message)
                    }
                }
            }
            refreshAfterWrite()
        }
    }

    // ---- 删除实例 ----

    fun openDelete(inst: VirtInstance) {
        if (!_uiState.value.isAdmin) return
        _uiState.update {
            it.copy(
                deleteTarget = inst,
                // 非 KVM 根盘必然连带删除，后端要求 disks=1
                deleteDisks = inst.engine != "kvm",
                deleteErr = null,
                deleteBusy = false,
            )
        }
    }

    fun closeDelete() {
        if (_uiState.value.deleteBusy) return
        _uiState.update { it.copy(deleteTarget = null, deleteErr = null) }
    }

    fun onDeleteDisksChange(checked: Boolean) {
        val t = _uiState.value.deleteTarget ?: return
        if (t.engine != "kvm") return
        _uiState.update { it.copy(deleteDisks = checked) }
    }

    fun confirmDelete() {
        val s = _uiState.value
        val target = s.deleteTarget ?: return
        if (s.deleteBusy || !s.isAdmin) return
        _uiState.update { it.copy(deleteBusy = true, deleteErr = null) }
        viewModelScope.launch {
            when (val r = safeCall {
                repo.deleteInstance(server, target.id, target.engine, s.deleteDisks)
            }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(deleteBusy = false, deleteTarget = null) }
                    toast("实例 ${target.name} 已删除", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(deleteBusy = false, deleteErr = if (r.isUnauthorized) it.deleteErr else r.message)
                    }
                }
            }
            refreshAfterWrite()
        }
    }

    // ---- Incus 端口转发 ----

    fun openForwards(inst: VirtInstance) {
        if (inst.engine != "incus") return
        forwardsJob?.cancel()
        _uiState.update {
            it.copy(
                forwardTarget = inst,
                forwards = emptyList(),
                forwardsLoading = true,
                forwardListen = "",
                forwardTargetPort = "",
                forwardProto = "tcp",
                forwardErr = null,
            )
        }
        loadForwards(inst.id)
    }

    fun closeForwards() {
        if (_uiState.value.forwardBusy) return
        forwardsJob?.cancel()
        _uiState.update { it.copy(forwardTarget = null, forwardErr = null) }
    }

    private fun loadForwards(id: Long) {
        forwardsJob?.cancel()
        forwardsJob = viewModelScope.launch {
            _uiState.update { it.copy(forwardsLoading = true) }
            when (val r = safeCall { repo.forwards(server, id) }) {
                is ApiResult.Success -> {
                    if (_uiState.value.forwardTarget?.id == id) {
                        _uiState.update { it.copy(forwards = r.value, forwardsLoading = false) }
                    }
                }
                is ApiResult.Failure -> {
                    if (_uiState.value.forwardTarget?.id == id) {
                        _uiState.update {
                            it.copy(
                                forwardsLoading = false,
                                forwardErr = if (r.isUnauthorized) it.forwardErr else r.message,
                            )
                        }
                    }
                }
            }
        }
    }

    fun onForwardListenChange(v: String) = _uiState.update { it.copy(forwardListen = v, forwardErr = null) }
    fun onForwardTargetPortChange(v: String) = _uiState.update { it.copy(forwardTargetPort = v, forwardErr = null) }
    fun onForwardProtoChange(v: String) {
        if (v != "tcp" && v != "udp") return
        _uiState.update { it.copy(forwardProto = v, forwardErr = null) }
    }

    fun addForward() {
        val s = _uiState.value
        val target = s.forwardTarget ?: return
        if (s.forwardBusy || !s.canWrite) return
        val listen = s.forwardListen.trim().toIntOrNull()
        if (listen == null || listen !in 1024..65535) {
            _uiState.update { it.copy(forwardErr = "宿主机监听端口需为 1024-65535 的整数") }
            return
        }
        val port = s.forwardTargetPort.trim().toIntOrNull()
        if (port == null || port !in 1..65535) {
            _uiState.update { it.copy(forwardErr = "实例目标端口需为 1-65535 的整数") }
            return
        }
        _uiState.update { it.copy(forwardBusy = true, forwardErr = null) }
        viewModelScope.launch {
            when (val r = safeCall {
                repo.addForward(server, target.id, listen, port, s.forwardProto)
            }) {
                is ApiResult.Success -> {
                    _uiState.update {
                        it.copy(forwardBusy = false, forwardListen = "", forwardTargetPort = "", forwardErr = null)
                    }
                    toast("端口转发 $listen -> $port 已添加", NoticeKind.Success)
                    loadForwards(target.id)
                }
                is ApiResult.Failure -> {
                    _uiState.update {
                        it.copy(forwardBusy = false, forwardErr = if (r.isUnauthorized) it.forwardErr else r.message)
                    }
                }
            }
        }
    }

    fun deleteForward(listenPort: Int, protocol: String) {
        val s = _uiState.value
        val target = s.forwardTarget ?: return
        val key = "fwd:${target.id}:$listenPort:$protocol"
        if (s.forwardBusy || !s.canWrite || isBusy(key)) return
        markBusy(key, true)
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.deleteForward(server, target.id, listenPort, protocol) }) {
                    is ApiResult.Success -> {
                        toast("已删除端口转发 $listenPort", NoticeKind.Success)
                        loadForwards(target.id)
                    }
                    is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            } finally {
                markBusy(key, false)
            }
        }
    }

    // ---- 任务取消 ----

    fun cancelTask(taskId: String) {
        val key = "task:$taskId"
        if (!_uiState.value.canWrite || isBusy(key)) return
        markBusy(key, true)
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.cancelTask(server, taskId) }) {
                    is ApiResult.Success -> toast("已发送任务取消请求", NoticeKind.Success)
                    is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            } finally {
                markBusy(key, false)
                loadTasksInternal(silent = true)
                ensurePolling()
            }
        }
    }

    fun isTaskBusy(taskId: String): Boolean = isBusy("task:$taskId")
}
