package cn.clupanel.panel.ui.feature.proc

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.pct
import cn.clupanel.panel.data.ProcInfo
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServiceInfo
import cn.clupanel.panel.data.repo.ProcRepo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

// ============ ViewModel ============

data class ProcUiState(
    val tab: Int = 0,
    val sort: String = "cpu",
    val query: String = "",
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val procs: List<ProcInfo> = emptyList(),
    val procsLoaded: Boolean = false,
    val services: List<ServiceInfo> = emptyList(),
    val servicesLoaded: Boolean = false,
    val error: String? = null,
    val busyPids: Set<Int> = emptySet(),
    val busyUnits: Set<String> = emptySet(),
)

class ProcViewModel(
    private val server: ServerInfo,
    private val repo: ProcRepo = ProcRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(ProcUiState())
    val ui: StateFlow<ProcUiState> = _ui.asStateFlow()

    private var listJob: Job? = null

    init {
        loadCurrent(manual = false)
    }

    fun selectTab(index: Int) {
        if (_ui.value.tab == index) return
        _ui.update { it.copy(tab = index, error = null) }
        loadCurrent(manual = false)
    }

    fun setSort(sort: String) {
        if (_ui.value.sort == sort) return
        _ui.update { it.copy(sort = sort, error = null) }
        loadCurrent(manual = false)
    }

    fun setQuery(query: String) {
        _ui.update { it.copy(query = query) }
    }

    fun refresh() = loadCurrent(manual = true)

    private fun loadCurrent(manual: Boolean) {
        listJob?.cancel()
        val tab = _ui.value.tab
        val sort = _ui.value.sort
        listJob = viewModelScope.launch {
            _ui.update {
                it.copy(
                    loading = if (tab == 0) !it.procsLoaded else !it.servicesLoaded,
                    refreshing = manual,
                    error = null,
                )
            }
            if (tab == 0) {
                when (val r = safeCall { repo.list(server, sort) }) {
                    is ApiResult.Success -> _ui.update { it.copy(procs = r.value, procsLoaded = true, loading = false, refreshing = false) }
                    is ApiResult.Failure -> _ui.update {
                        it.copy(
                            loading = false,
                            refreshing = false,
                            error = if (r.isUnauthorized) null else r.message,
                        )
                    }
                }
            } else {
                when (val r = safeCall { repo.services(server) }) {
                    is ApiResult.Success -> _ui.update { it.copy(services = r.value, servicesLoaded = true, loading = false, refreshing = false) }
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
    }

    fun killProcess(proc: ProcInfo, force: Boolean) {
        if (_ui.value.busyPids.contains(proc.pid)) return
        _ui.update { it.copy(busyPids = it.busyPids + proc.pid) }
        viewModelScope.launch {
            when (val r = safeCall { repo.kill(server, proc.pid, force) }) {
                is ApiResult.Success -> {
                    toast(if (force) "已强制结束 ${proc.name}" else "已结束 ${proc.name}", NoticeKind.Success)
                    reloadProcsQuietly()
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            }
            _ui.update { it.copy(busyPids = it.busyPids - proc.pid) }
        }
    }

    fun serviceAction(service: ServiceInfo, action: String) {
        if (_ui.value.busyUnits.contains(service.unit)) return
        _ui.update { it.copy(busyUnits = it.busyUnits + service.unit) }
        val label = when (action) {
            "stop" -> "停止"
            "restart" -> "重启"
            else -> "启动"
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.serviceAction(server, service.unit, action) }) {
                is ApiResult.Success -> {
                    toast("已${label} ${service.unit}", NoticeKind.Success)
                    reloadServicesQuietly()
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            }
            _ui.update { it.copy(busyUnits = it.busyUnits - service.unit) }
        }
    }

    private suspend fun reloadProcsQuietly() {
        val sort = _ui.value.sort
        when (val r = safeCall { repo.list(server, sort) }) {
            is ApiResult.Success -> _ui.update { it.copy(procs = r.value, procsLoaded = true, error = null) }
            is ApiResult.Failure -> if (!r.isUnauthorized) _ui.update { it.copy(error = r.message) }
        }
    }

    private suspend fun reloadServicesQuietly() {
        when (val r = safeCall { repo.services(server) }) {
            is ApiResult.Success -> _ui.update { it.copy(services = r.value, servicesLoaded = true, error = null) }
            is ApiResult.Failure -> if (!r.isUnauthorized) _ui.update { it.copy(error = r.message) }
        }
    }
}

// ============ Screen ============

private data class KillTarget(val proc: ProcInfo, val force: Boolean)
private data class ServiceTarget(val service: ServiceInfo, val action: String)

@Composable
fun ProcScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: ProcViewModel = screenViewModel("proc-" + server.host) { ProcViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    var killTarget by remember { mutableStateOf<KillTarget?>(null) }
    var serviceTarget by remember { mutableStateOf<ServiceTarget?>(null) }

    PageScaffold(
        title = "进程管理",
        subtitle = "进程与 systemd 服务控制",
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            SegmentedTabs(
                options = listOf("进程", "服务"),
                selectedIndex = ui.tab,
                onSelect = { vm.selectTab(it) },
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp),
            )
            if (ui.tab == 0) {
                SegmentedTabs(
                    options = listOf("按 CPU", "按内存"),
                    selectedIndex = if (ui.sort == "cpu") 0 else 1,
                    onSelect = { vm.setSort(if (it == 0) "cpu" else "mem") },
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp),
                )
                SearchBar(
                    value = ui.query,
                    onValueChange = { vm.setQuery(it) },
                    placeholder = "搜索进程名称或 PID",
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp),
                )
            }

            val err = ui.error
            if (err != null && (if (ui.tab == 0) ui.procsLoaded else ui.servicesLoaded)) {
                ErrorBanner(err, modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp))
            }

            if (ui.tab == 0) {
                val filtered = ui.procs.filter {
                    ui.query.isBlank() || it.name.contains(ui.query, ignoreCase = true) || it.pid.toString() == ui.query.trim()
                }
                LazyColumn(
                    modifier = Modifier.fillMaxSize().weight(1f),
                    contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 6.dp, bottom = 20.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    when {
                        ui.loading && !ui.procsLoaded -> item("loading") { LoadingBox(Modifier.height(280.dp)) }
                        ui.error != null && !ui.procsLoaded -> item("error") {
                            ErrorView(message = ui.error ?: "加载失败", onRetry = { vm.refresh() }, modifier = Modifier.height(280.dp))
                        }
                        filtered.isEmpty() -> item("empty") {
                            EmptyView(title = if (ui.query.isBlank()) "无进程数据" else "未找到匹配「${ui.query}」的进程")
                        }
                        else -> items(filtered, key = { it.pid }) { p ->
                            val busy = ui.busyPids.contains(p.pid)
                            PanelCard {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Column(Modifier.weight(1f)) {
                                        Text(
                                            p.name,
                                            fontFamily = FontFamily.Monospace,
                                            fontWeight = FontWeight.SemiBold,
                                            fontSize = 13.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                        Spacer(Modifier.height(2.dp))
                                        Text(
                                            "PID ${p.pid} · CPU ${pct(p.cpu)} · 内存 ${pct(p.mem_pct)}",
                                            fontSize = 11.sp,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                    Spacer(Modifier.width(6.dp))
                                    ActionChip(
                                        text = "结束",
                                        onClick = { killTarget = KillTarget(p, false) },
                                        danger = true,
                                        busy = busy,
                                    )
                                    Spacer(Modifier.width(6.dp))
                                    ActionChip(
                                        text = "强杀",
                                        onClick = { killTarget = KillTarget(p, true) },
                                        danger = true,
                                        enabled = !busy,
                                    )
                                }
                            }
                        }
                    }
                }
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxSize().weight(1f),
                    contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 6.dp, bottom = 20.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    when {
                        ui.loading && !ui.servicesLoaded -> item("loading") { LoadingBox(Modifier.height(280.dp)) }
                        ui.error != null && !ui.servicesLoaded -> item("error") {
                            ErrorView(message = ui.error ?: "加载失败", onRetry = { vm.refresh() }, modifier = Modifier.height(280.dp))
                        }
                        ui.services.isEmpty() -> item("empty") { EmptyView(title = "无服务数据") }
                        else -> items(ui.services, key = { it.unit }) { s ->
                            val busy = ui.busyUnits.contains(s.unit)
                            val activeTone = when (s.active) {
                                "active" -> BadgeTone.Success
                                "failed" -> BadgeTone.Danger
                                else -> BadgeTone.Neutral
                            }
                            PanelCard {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(
                                        s.unit,
                                        fontFamily = FontFamily.Monospace,
                                        fontWeight = FontWeight.SemiBold,
                                        fontSize = 13.sp,
                                        modifier = Modifier.weight(1f),
                                    )
                                    StatusBadge(s.active.ifBlank { "-" }, activeTone)
                                    Spacer(Modifier.width(6.dp))
                                    StatusBadge(s.sub.ifBlank { "-" }, BadgeTone.Neutral)
                                }
                                if (s.description.isNotBlank()) {
                                    Spacer(Modifier.height(4.dp))
                                    Text(s.description, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                Spacer(Modifier.height(10.dp))
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    ActionChip(
                                        text = "启动",
                                        onClick = { vm.serviceAction(s, "start") },
                                        primary = s.active != "active",
                                        busy = busy,
                                    )
                                    ActionChip(
                                        text = "停止",
                                        onClick = { serviceTarget = ServiceTarget(s, "stop") },
                                        danger = true,
                                        enabled = !busy,
                                    )
                                    ActionChip(
                                        text = "重启",
                                        onClick = { serviceTarget = ServiceTarget(s, "restart") },
                                        enabled = !busy,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    killTarget?.let { target ->
        val p = target.proc
        ConfirmDialog(
            title = if (target.force) "强制结束进程" else "结束进程",
            message = if (target.force) {
                "强制（SIGKILL）结束进程「${p.name}」(PID ${p.pid})？未保存的数据可能丢失。"
            } else {
                "结束进程「${p.name}」(PID ${p.pid})？服务类进程可能被 systemd 自动拉起。"
            },
            confirmText = if (target.force) "强制结束" else "结束",
            danger = true,
            onConfirm = {
                killTarget = null
                vm.killProcess(p, target.force)
            },
            onDismiss = { killTarget = null },
        )
    }

    serviceTarget?.let { target ->
        val s = target.service
        val action = target.action
        val label = when (action) {
            "stop" -> "停止"
            "restart" -> "重启"
            else -> "启动"
        }
        ConfirmDialog(
            title = "${label}服务",
            message = "对 ${s.unit} 执行 $action？" + if (action == "stop" || action == "restart") "服务短暂中断。" else "",
            confirmText = label,
            danger = action == "stop" || action == "restart",
            onConfirm = {
                serviceTarget = null
                vm.serviceAction(s, action)
            },
            onDismiss = { serviceTarget = null },
        )
    }
}
