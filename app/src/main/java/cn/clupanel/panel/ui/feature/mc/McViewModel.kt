package cn.clupanel.panel.ui.feature.mc

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.core.util.friendlyError
import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.data.api.McJava
import cn.clupanel.panel.data.api.McMeta
import cn.clupanel.panel.data.api.McServer
import cn.clupanel.panel.data.api.McServerItem
import cn.clupanel.panel.data.api.McTask
import cn.clupanel.panel.data.api.McVersion
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.McRepo
import java.lang.ref.WeakReference
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener

data class McCreateForm(
    val name: String = "",
    val core: String = "paper",
    val source: String = "bmclapi",
    val mcVersion: String = "",
    val port: String = "25565",
    val minMem: String = "1024",
    val maxMem: String = "2048",
    val javaMajor: String = "0",
    val seed: String = "",
    val jvmOpts: String = "",
    val notes: String = "",
    val offlineMode: Boolean = false,
    val eula: Boolean = false,
    val autoRestart: Boolean = true,
    val autoStart: Boolean = false,
    val openFirewall: Boolean = true,
)

data class McConsoleState(
    val open: Boolean = false,
    val serverId: Long = 0,
    val serverName: String = "",
    val canWs: Boolean = false,
    val canWrite: Boolean = false,
    val loadingSnapshot: Boolean = false,
    val running: Boolean = false,
    val lines: List<String> = emptyList(),
    val wsConnected: Boolean = false,
    val wsConnecting: Boolean = false,
    val statusText: String = "",
    val error: String? = null,
    val input: String = "",
    val confirmStopCmd: Boolean = false,
)

data class McUiState(
    val tab: Int = 0,
    val role: String = "",
    val roleLoaded: Boolean = false,
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: String? = null,
    val tasksError: String? = null,
    val servers: List<McServerItem> = emptyList(),
    val tasks: List<McTask> = emptyList(),
    val busyIds: Set<Long> = emptySet(),
    val meta: McMeta = McMeta(),
    val metaLoading: Boolean = false,
    val metaError: String? = null,
    val javas: List<McJava> = emptyList(),
    val versions: List<McVersion> = emptyList(),
    val versionsLoading: Boolean = false,
    val versionsError: String? = null,
    val versionQuery: String = "",
    val createOpen: Boolean = false,
    val createBusy: Boolean = false,
    val createForm: McCreateForm = McCreateForm(),
    val dialogErr: String? = null,
    val restartTarget: McServerItem? = null,
    val firewallBusyIds: Set<Long> = emptySet(),
    val backupTarget: McServer? = null,
    val backupSpec: String = "0 4 * * *",
    val backupKeep: String = "7",
    val backupRemote: Boolean = false,
    val backupBusy: Boolean = false,
    val backupErr: String? = null,
    val deleteTarget: McServer? = null,
    val deletePurge: Boolean = false,
    val deleteBusy: Boolean = false,
    val deleteErr: String? = null,
    val console: McConsoleState = McConsoleState(),
) {
    val canWrite: Boolean get() = roleLoaded && role != "viewer"
}

class McViewModel(
    private val server: ServerInfo,
    private val repo: McRepo = McRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(McUiState())
    val ui: StateFlow<McUiState> = _ui.asStateFlow()

    private var pollJob: Job? = null
    private var fetching = false
    private var versionsJob: Job? = null
    private var versionsGen = 0L

    @Volatile private var webSocket: WebSocket? = null
    @Volatile private var wsClient: OkHttpClient? = null
    private var wsGen = 0L
    private var consoleSnapshotJob: Job? = null
    @Volatile private var cleared = false

    init {
        loadRole()
        refreshAll(manual = true)
        loadMeta(silent = true)
    }

    fun loadRole() {
        viewModelScope.launch {
            when (val r = safeCall { authRepo.me(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(role = r.value.role, roleLoaded = true) }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) _ui.update { it.copy(roleLoaded = true) }
                }
            }
        }
    }

    fun selectTab(index: Int) = _ui.update { it.copy(tab = index) }

    fun refreshAll(manual: Boolean = false) {
        viewModelScope.launch { refreshData(manual = manual) }
    }

    private suspend fun refreshData(manual: Boolean = false): Boolean {
        if (fetching) return false
        fetching = true
        if (manual) _ui.update { it.copy(refreshing = true) }
        var ok = false
        try {
            var listOk = false
            when (val r = safeCall { repo.list(server) }) {
                is ApiResult.Success -> {
                    listOk = true
                    _ui.update { it.copy(servers = r.value, error = null) }
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) {
                        if (manual) _ui.update { it.copy(error = r.message) }
                        else if (_ui.value.servers.isEmpty()) _ui.update { it.copy(error = r.message) }
                    }
                }
            }
            when (val r = safeCall { repo.tasks(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(tasks = r.value, tasksError = null) }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) _ui.update { it.copy(tasksError = r.message) }
                }
            }
            ok = listOk
        } finally {
            fetching = false
            if (manual) _ui.update { it.copy(refreshing = false) }
            _ui.update { it.copy(loading = false) }
            syncPolling()
        }
        return ok
    }

    private fun hasActiveTasks(): Boolean {
        val st = _ui.value
        return st.servers.any { it.task != null || it.server.status == "installing" } ||
            st.tasks.any { it.status == "running" }
    }

    private fun syncPolling() {
        if (!hasActiveTasks()) {
            pollJob?.cancel()
            pollJob = null
            return
        }
        if (pollJob?.isActive == true) return
        pollJob = viewModelScope.launch {
            while (isActive && hasActiveTasks()) {
                delay(3000)
                if (!isActive || !hasActiveTasks()) break
                refreshData(manual = false)
            }
        }
    }

    // ---- 创建表单 / 元数据 ----

    fun loadMeta(silent: Boolean = false) {
        if (_ui.value.metaLoading) return
        viewModelScope.launch {
            _ui.update { it.copy(metaLoading = true, metaError = null) }
            when (val r = safeCall { repo.meta(server) }) {
                is ApiResult.Success -> {
                    _ui.update { st ->
                        val defCore = st.createForm.core
                        val chosen = r.value.cores.firstOrNull { it.key == defCore }
                            ?: r.value.cores.firstOrNull { it.key == "paper" }
                            ?: r.value.cores.firstOrNull()
                        val form = st.createForm.copy(
                            core = chosen?.key ?: st.createForm.core,
                            port = if (chosen != null && chosen.key != defCore) {
                                chosen.default_port.toString()
                            } else st.createForm.port,
                        )
                        st.copy(meta = r.value, metaLoading = false, metaError = null, createForm = form)
                    }
                    if (_ui.value.createOpen) {
                        val f = _ui.value.createForm
                        if (f.mcVersion.isBlank() && _ui.value.versions.isEmpty()) {
                            loadVersions(f.core, f.source)
                        }
                    }
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) {
                        _ui.update { it.copy(metaLoading = false, metaError = r.message) }
                        if (!silent) toast(r.message, NoticeKind.Error)
                    }
                }
            }
        }
    }

    fun openCreate() {
        if (!_ui.value.canWrite) return
        val defaultCore = _ui.value.meta.cores.firstOrNull { it.key == "paper" }?.key
            ?: _ui.value.meta.cores.firstOrNull()?.key
            ?: "paper"
        val defaultPort = _ui.value.meta.cores.firstOrNull { it.key == defaultCore }?.default_port ?: 25565
        _ui.update {
            it.copy(
                createOpen = true,
                createBusy = false,
                dialogErr = null,
                versions = emptyList(),
                versionQuery = "",
                versionsError = null,
                createForm = McCreateForm(core = defaultCore, port = defaultPort.toString()),
            )
        }
        if (_ui.value.meta.cores.isEmpty()) loadMeta() else loadVersions(defaultCore, "bmclapi")
        loadJavas()
    }

    private fun loadJavas() {
        viewModelScope.launch {
            when (val r = safeCall { repo.javas(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(javas = r.value) }
                is ApiResult.Failure -> Unit // Java 列表失败不阻塞创建，0 表示自动安装/推荐
            }
        }
    }

    fun closeCreate() {
        if (_ui.value.createBusy) return
        _ui.update { it.copy(createOpen = false, dialogErr = null) }
    }

    fun updateCreateForm(transform: (McCreateForm) -> McCreateForm) {
        _ui.update { it.copy(createForm = transform(it.createForm), dialogErr = null) }
    }

    fun selectCore(coreKey: String) {
        val c = _ui.value.meta.cores.firstOrNull { it.key == coreKey }
        updateCreateForm {
            it.copy(
                core = coreKey,
                port = (c?.default_port ?: 25565).toString(),
                mcVersion = "",
            )
        }
        loadVersions(coreKey, _ui.value.createForm.source)
    }

    fun selectSource(sourceId: String) {
        if (_ui.value.createForm.source == sourceId) return
        updateCreateForm { it.copy(source = sourceId, mcVersion = "") }
        loadVersions(_ui.value.createForm.core, sourceId)
    }

    fun retryVersions() = loadVersions(_ui.value.createForm.core, _ui.value.createForm.source)

    fun onVersionQueryChange(q: String) = _ui.update { it.copy(versionQuery = q) }

    fun loadVersions(core: String, source: String) {
        if (core.isBlank()) return
        val gen = ++versionsGen
        versionsJob?.cancel()
        versionsJob = viewModelScope.launch {
            _ui.update { it.copy(versionsLoading = true, versionsError = null) }
            when (val r = safeCall { repo.versions(server, core, source) }) {
                is ApiResult.Success -> {
                    if (gen != versionsGen || cleared) return@launch
                    val (vers, _) = r.value
                    _ui.update { st ->
                        val keep = st.createForm.mcVersion.takeIf { cur -> vers.any { it.version == cur } }
                        val nextVer = keep ?: vers.firstOrNull()?.version.orEmpty()
                        st.copy(
                            versions = vers,
                            versionsLoading = false,
                            versionsError = null,
                            createForm = st.createForm.copy(mcVersion = nextVer),
                        )
                    }
                }
                is ApiResult.Failure -> {
                    if (gen != versionsGen || cleared) return@launch
                    _ui.update { st ->
                        st.copy(
                            versions = emptyList(),
                            versionsLoading = false,
                            versionsError = if (r.isUnauthorized) null else r.message,
                        )
                    }
                }
            }
        }
    }

    fun submitCreate() {
        val st = _ui.value
        if (st.createBusy || !st.canWrite) return
        val f = st.createForm
        val err = validateCreate(f)
        if (err != null) {
            _ui.update { it.copy(dialogErr = err) }
            return
        }
        val port = f.port.trim().toInt()!!
        val minMem = f.minMem.trim().toInt()!!
        val maxMem = f.maxMem.trim().toInt()!!
        val javaMajor = f.javaMajor.trim().toIntOrNull() ?: 0
        _ui.update { it.copy(createBusy = true, dialogErr = null) }
        viewModelScope.launch {
            when (val r = safeCall {
                repo.create(
                    server = server,
                    name = f.name.trim(),
                    core = f.core,
                    mcVersion = f.mcVersion.trim(),
                    port = port,
                    source = f.source,
                    javaMajor = javaMajor,
                    minMem = minMem,
                    maxMem = maxMem,
                    jvmOpts = f.jvmOpts.trim(),
                    seed = f.seed.trim(),
                    offlineMode = f.offlineMode,
                    autoRestart = f.autoRestart,
                    autoStart = f.autoStart,
                    openFirewall = f.openFirewall,
                    notes = f.notes.trim(),
                )
            }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(createOpen = false, createBusy = false, tab = 1, dialogErr = null) }
                    toast("已开始下载安装", NoticeKind.Success)
                    refreshData(manual = false)
                    syncPolling()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(createBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(dialogErr = r.message) }
                }
            }
        }
    }

    private fun validateCreate(f: McCreateForm): String? {
        val name = f.name.trim()
        if (!Regex("^[a-z0-9][a-z0-9-]{1,31}$").matches(name)) {
            return "实例名需为 2-32 位小写字母/数字/短横线，且以字母或数字开头"
        }
        if (f.core.isBlank()) return "请选择服务端核心"
        if (f.mcVersion.isBlank()) return "请选择或填写游戏版本"
        val port = f.port.trim().toIntOrNull()
        if (port == null || port !in 1024..65535) return "端口需为 1024-65535 之间的整数"
        val minMem = f.minMem.trim().toIntOrNull()
        if (minMem == null || minMem < 256) return "最低内存需为不小于 256 的整数（单位 MB）"
        val maxMem = f.maxMem.trim().toIntOrNull()
        if (maxMem == null || maxMem < minMem) return "最高内存需为不小于最低内存的整数（单位 MB）"
        val javaMajor = f.javaMajor.trim().toIntOrNull()
        if (javaMajor == null || javaMajor < 0) return "Java 主版本需为不小于 0 的整数（0 表示自动）"
        if (!f.eula) return "请先阅读并勾选同意 Minecraft EULA"
        return null
    }

    // ---- 实例操作 ----

    fun requestRestart(item: McServerItem) {
        _ui.update { it.copy(restartTarget = item) }
    }

    fun dismissRestart() {
        _ui.update { it.copy(restartTarget = null) }
    }

    fun confirmRestart() {
        val target = _ui.value.restartTarget ?: return
        _ui.update { it.copy(restartTarget = null) }
        lifecycle(target.server.id, "restart")
    }

    fun lifecycle(id: Long, action: String) {
        if (!_ui.value.canWrite || id in _ui.value.busyIds) return
        _ui.update { it.copy(busyIds = it.busyIds + id) }
        viewModelScope.launch {
            when (val r = safeCall { repo.lifecycle(server, id, action) }) {
                is ApiResult.Success -> {
                    val msg = when (action) {
                        "start" -> "启动指令已下发"
                        "stop" -> "已发送停止指令"
                        else -> "重启完成"
                    }
                    toast(msg, NoticeKind.Success)
                    delay(800)
                    refreshData(manual = false)
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            }
            _ui.update { it.copy(busyIds = it.busyIds - id) }
            refreshData(manual = false)
        }
    }

    fun openFirewall(id: Long) {
        if (!_ui.value.canWrite || id in _ui.value.firewallBusyIds || id in _ui.value.busyIds) return
        _ui.update { it.copy(firewallBusyIds = it.firewallBusyIds + id) }
        viewModelScope.launch {
            when (val r = safeCall { repo.firewall(server, id) }) {
                is ApiResult.Success -> {
                    val msg = "已通过 ${r.value.tool} 放行端口 ${r.value.ports.joinToString(", ")}（云服务器请同步放行安全组）"
                    toast(msg, NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            }
            _ui.update { it.copy(firewallBusyIds = it.firewallBusyIds - id) }
            refreshData(manual = false)
        }
    }

    // ---- 定时备份 ----

    fun openBackup(s: McServer) {
        if (!_ui.value.canWrite) return
        _ui.update {
            it.copy(
                backupTarget = s,
                backupSpec = "0 4 * * *",
                backupKeep = "7",
                backupRemote = false,
                backupBusy = false,
                backupErr = null,
            )
        }
    }

    fun onBackupSpecChange(v: String) = _ui.update { it.copy(backupSpec = v, backupErr = null) }
    fun onBackupKeepChange(v: String) = _ui.update { it.copy(backupKeep = v, backupErr = null) }
    fun onBackupRemoteChange(v: Boolean) = _ui.update { it.copy(backupRemote = v) }

    fun closeBackup() {
        if (_ui.value.backupBusy) return
        _ui.update { it.copy(backupTarget = null, backupErr = null) }
    }

    fun submitBackup() {
        val st = _ui.value
        val target = st.backupTarget ?: return
        if (st.backupBusy) return
        val spec = st.backupSpec.trim()
        Validators.cronSpecError(spec)?.let { e ->
            _ui.update { it.copy(backupErr = e) }
            return
        }
        val keep = st.backupKeep.trim().toIntOrNull()
        if (keep == null || keep <= 0) {
            _ui.update { it.copy(backupErr = "保留份数需为正整数") }
            return
        }
        _ui.update { it.copy(backupBusy = true, backupErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.backupTask(server, target.id, spec, keep, st.backupRemote) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(backupTarget = null, backupBusy = false) }
                    toast("备份任务已创建，可在「计划任务」中查看管理", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(backupBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(backupErr = r.message) }
                }
            }
        }
    }

    // ---- 删除 ----

    fun openDelete(s: McServer) {
        if (!_ui.value.canWrite) return
        _ui.update {
            it.copy(
                deleteTarget = s,
                deletePurge = false,
                deleteBusy = false,
                deleteErr = null,
            )
        }
    }

    fun onDeletePurgeChange(v: Boolean) = _ui.update { it.copy(deletePurge = v) }

    fun closeDelete() {
        if (_ui.value.deleteBusy) return
        _ui.update { it.copy(deleteTarget = null, deleteErr = null) }
    }

    fun submitDelete() {
        val st = _ui.value
        val target = st.deleteTarget ?: return
        if (st.deleteBusy) return
        _ui.update { it.copy(deleteBusy = true, deleteErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.delete(server, target.id, st.deletePurge) }) {
                is ApiResult.Success -> {
                    if (r.value.msg.isNullOrBlank()) {
                        _ui.update { it.copy(deleteTarget = null, deleteBusy = false) }
                        toast(if (st.deletePurge) "已删除服务器并清理目录" else "已删除实例记录（目录已保留）", NoticeKind.Success)
                    } else {
                        _ui.update { it.copy(deleteTarget = null, deleteBusy = false) }
                        toast(r.value.msg!!, NoticeKind.Error)
                    }
                    refreshData(manual = false)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(deleteBusy = false) }
                    if (!r.isUnauthorized) _ui.update { it.copy(deleteErr = r.message) }
                }
            }
        }
    }

    // ---- 控制台 ----

    fun openConsole(item: McServerItem) {
        closeWs()
        consoleSnapshotJob?.cancel()
        val canWs = _ui.value.role == "admin" || _ui.value.role == "operator"
        _ui.update {
            it.copy(
                console = McConsoleState(
                    open = true,
                    serverId = item.server.id,
                    serverName = item.server.name,
                    canWs = canWs,
                    canWrite = it.canWrite,
                    running = item.running,
                    statusText = if (canWs) "正在连接实时通道…" else "只读模式（HTTP 快照）",
                ),
            )
        }
        refreshConsoleSnapshot(autoConnect = canWs)
    }

    fun closeConsole() {
        closeWs()
        consoleSnapshotJob?.cancel()
        consoleSnapshotJob = null
        _ui.update { it.copy(console = McConsoleState(open = false)) }
    }

    fun refreshConsoleSnapshot(autoConnect: Boolean = false) {
        val c = _ui.value.console
        if (!c.open || c.serverId == 0L) return
        val sid = c.serverId
        consoleSnapshotJob?.cancel()
        consoleSnapshotJob = viewModelScope.launch {
            _ui.update { if (it.console.serverId == sid) it.copy(console = it.console.copy(loadingSnapshot = true)) else it }
            when (val r = safeCall { repo.console(server, sid) }) {
                is ApiResult.Success -> {
                    _ui.update { st ->
                        if (!st.console.open || st.console.serverId != sid) st
                        else {
                            val lines = if (st.console.wsConnected) st.console.lines
                            else r.value.lines.takeLast(MAX_CONSOLE_LINES)
                            st.copy(
                                console = st.console.copy(
                                    loadingSnapshot = false,
                                    running = r.value.running,
                                    lines = lines,
                                    error = null,
                                ),
                            )
                        }
                    }
                    if (autoConnect && _ui.value.console.canWs && !_ui.value.console.wsConnected) {
                        connectConsoleWs()
                    }
                }
                is ApiResult.Failure -> {
                    _ui.update { st ->
                        if (!st.console.open || st.console.serverId != sid) st
                        else st.copy(
                            console = st.console.copy(
                                loadingSnapshot = false,
                                error = if (r.isUnauthorized) st.console.error else r.message,
                            ),
                        )
                    }
                    if (autoConnect && _ui.value.console.canWs && !_ui.value.console.wsConnected) {
                        connectConsoleWs()
                    }
                }
            }
        }
    }

    fun reconnectConsoleWs() {
        if (!_ui.value.console.canWs || !_ui.value.console.open) return
        connectConsoleWs()
    }

    private fun connectConsoleWs() {
        val c = _ui.value.console
        if (!c.open || !c.canWs || cleared) return
        closeWs()
        val gen = wsGen
        val sid = c.serverId

        _ui.update {
            it.copy(console = it.console.copy(wsConnecting = true, wsConnected = false, statusText = "连接中…"))
        }

        val token = ServerStore.token(server.host)
        val httpUrl = server.host.trimEnd('/').toHttpUrl().newBuilder()
            .encodedPath("/api/ws/mc/$sid")
            .build()
        val client = Http.clientFor(server, token).newBuilder()
            .pingInterval(30, TimeUnit.SECONDS)
            .readTimeout(0, TimeUnit.SECONDS)
            .build()
        wsClient = client

        val reqBuilder = Request.Builder().url(httpUrl)
        if (!token.isNullOrBlank()) reqBuilder.header("Authorization", "Bearer $token")
        if (server.entrance.isNotBlank()) reqBuilder.header("Cookie", "wm_entrance=${server.entrance}")

        webSocket = client.newWebSocket(reqBuilder.build(), McWsListener(WeakReference(this), gen, sid))
    }

    private fun closeWs() {
        wsGen++
        val old = webSocket
        webSocket = null
        if (old != null) runCatching { old.close(1000, "bye") }
        wsClient = null
    }

    private fun isCurrentWs(gen: Long, sid: Long): Boolean {
        val c = _ui.value.console
        return !cleared && c.open && gen == wsGen && c.serverId == sid
    }

    private fun onWsOpen(ws: WebSocket, gen: Long, sid: Long) {
        if (!isCurrentWs(gen, sid)) {
            ws.close(1000, null)
            return
        }
        webSocket = ws
        _ui.update { st ->
            if (!st.console.open || st.console.serverId != sid) st
            // 服务端 onOpen 后立即回放完整历史，清空快照避免重复追加
            else st.copy(
                console = st.console.copy(
                    wsConnected = true,
                    wsConnecting = false,
                    lines = emptyList(),
                    statusText = "已连接",
                ),
            )
        }
    }

    private fun onWsText(text: String, gen: Long, sid: Long) {
        if (!isCurrentWs(gen, sid)) return
        val obj = runCatching { Http.json.parseToJsonElement(text) as? JsonObject }.getOrNull()
        if (obj == null) {
            appendConsoleLines(listOf(text.trimEnd('\r', '\n')))
            return
        }
        val type = (obj["type"] as? JsonPrimitive)?.content
        val data = (obj["data"] as? JsonPrimitive)?.content ?: obj["data"]?.toString().orEmpty()
        when (type) {
            "log" -> if (data.isNotEmpty()) appendConsoleLines(data.split('\n'))
            "status" -> _ui.update { st ->
                st.copy(console = st.console.copy(statusText = data, running = data.startsWith("运行中")))
            }
            "exit" -> {
                if (data.isNotBlank()) appendConsoleLines(listOf("[面板] $data"))
                markWsDisconnected("已断开：${data.ifBlank { "连接关闭" }}")
            }
            else -> if (data.isNotBlank()) appendConsoleLines(listOf(data))
        }
    }

    private fun appendConsoleLines(newLines: List<String>) {
        if (newLines.isEmpty()) return
        _ui.update { st ->
            val merged = (st.console.lines + newLines).takeLast(MAX_CONSOLE_LINES)
            st.copy(console = st.console.copy(lines = merged))
        }
    }

    private fun markWsDisconnected(status: String) {
        _ui.update {
            it.copy(console = it.console.copy(wsConnected = false, wsConnecting = false, statusText = status))
        }
    }

    fun onConsoleInputChange(v: String) = _ui.update { it.copy(console = it.console.copy(input = v)) }

    fun sendConsoleCommand(cmdOverride: String? = null) {
        val st = _ui.value.console
        if (!st.open || !st.canWrite) return
        val cmd = (cmdOverride ?: st.input).trimEnd('\r', '\n').trim()
        if (cmd.isEmpty()) return
        if (!st.wsConnected || webSocket == null) {
            toast("实时通道未连接，无法发送命令（可先点击重连）", NoticeKind.Error)
            return
        }
        if (cmdOverride == null && cmd.equals("stop", ignoreCase = true)) {
            _ui.update { it.copy(console = it.console.copy(confirmStopCmd = true)) }
            return
        }
        sendRawCommand(cmd)
    }

    fun confirmSendStop() {
        _ui.update { it.copy(console = it.console.copy(confirmStopCmd = false)) }
        sendRawCommand("stop")
    }

    fun dismissSendStop() {
        _ui.update { it.copy(console = it.console.copy(confirmStopCmd = false)) }
    }

    private fun sendRawCommand(cmd: String) {
        val ws = webSocket
        if (ws == null || !_ui.value.console.wsConnected) {
            toast("实时通道未连接，发送失败", NoticeKind.Error)
            return
        }
        val frame = buildJsonObject {
            put("type", JsonPrimitive("input"))
            put("data", JsonPrimitive(cmd))
        }.toString()
        val ok = ws.send(frame)
        if (ok) {
            _ui.update { st -> st.copy(console = st.console.copy(input = "")) }
        } else {
            markWsDisconnected("发送失败，连接已断开")
            toast("发送失败，实时通道可能已断开，请重连", NoticeKind.Error)
        }
    }

    override fun onCleared() {
        cleared = true
        closeWs()
        pollJob?.cancel()
        pollJob = null
        versionsJob?.cancel()
        consoleSnapshotJob?.cancel()
        super.onCleared()
    }

    private class McWsListener(
        private val ref: WeakReference<McViewModel>,
        private val gen: Long,
        private val sid: Long,
    ) : WebSocketListener() {
        override fun onOpen(webSocket: WebSocket, response: Response) {
            ref.get()?.onWsOpen(webSocket, gen, sid)
        }

        override fun onMessage(webSocket: WebSocket, text: String) {
            ref.get()?.onWsText(text, gen, sid)
        }

        override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
            val vm = ref.get() ?: return
            if (!vm.isCurrentWs(gen, sid)) return
            if (vm.webSocket === webSocket) vm.webSocket = null
            val code = response?.code
            val detail = if (code != null) "（HTTP $code）" else ""
            vm.markWsDisconnected("连接失败：${friendlyError(t)}$detail")
        }

        override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
            val vm = ref.get() ?: return
            if (!vm.isCurrentWs(gen, sid)) return
            if (vm.webSocket === webSocket) vm.webSocket = null
            vm.markWsDisconnected("连接已断开")
        }
    }

    companion object {
        private const val MAX_CONSOLE_LINES = 500
    }
}

/** 与后端 RecommendJava 对齐的本地推荐（仅用于表单提示展示）。 */
fun recommendMcJava(core: String, mcVersion: String): Int {
    if (core == "bds") return 0
    val m = Regex("""(\d+)\.(\d+)(?:\.(\d+))?""").find(mcVersion) ?: return 21
    val n0 = m.groupValues[1].toIntOrNull() ?: 1
    val n1 = m.groupValues[2].toIntOrNull() ?: 0
    val n2 = m.groupValues[3].toIntOrNull() ?: 0
    if (n0 > 1) return 21
    if (n1 > 20 || (n1 == 20 && n2 >= 5)) return 21
    if (n1 >= 17) return 17
    if (n1 >= 13) return 11
    return 8
}
