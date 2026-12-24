package cn.clupanel.panel.ui.feature.nodes

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ChevronRight
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.isNodeOnline
import cn.clupanel.panel.data.NodeItem
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.NodeRepo
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.components.StatusDot
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import java.net.SocketTimeoutException

// ============ ViewModel ============

data class BatchNodeResult(
    val nodeId: Long,
    val name: String,
    val success: Boolean,
    val text: String,
)

data class MultiDeviceUiState(
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val nodes: List<NodeItem>? = null,
    val error: String? = null,
    val batchRunning: Boolean = false,
    val batchResults: List<BatchNodeResult> = emptyList(),
)

class MultiDeviceViewModel(
    private val server: ServerInfo,
    private val repo: NodeRepo = NodeRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(MultiDeviceUiState())
    val ui: StateFlow<MultiDeviceUiState> = _ui.asStateFlow()

    private var loadJob: Job? = null
    private var batchJob: Job? = null

    init {
        load(manual = false)
    }

    fun refresh() = load(manual = true)

    private fun load(manual: Boolean) {
        if (loadJob?.isActive == true) return
        loadJob = viewModelScope.launch {
            _ui.update { it.copy(loading = it.nodes == null, refreshing = manual) }
            when (val r = safeCall { repo.nodes(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(nodes = r.value, loading = false, refreshing = false, error = null) }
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

    fun resetBatchResults() {
        if (_ui.value.batchRunning) return
        _ui.update { it.copy(batchResults = emptyList()) }
    }

    fun cancelBatch() {
        batchJob?.cancel()
        batchJob = null
        _ui.update { it.copy(batchRunning = false) }
    }

    /** 逐节点下发脚本；401 停止整批并交由 safeCall 全局处理，不吞掉继续执行。 */
    fun execBatch(targets: List<NodeItem>, script: String) {
        val cmd = script.trim()
        if (cmd.isEmpty() || targets.isEmpty() || _ui.value.batchRunning) return
        batchJob?.cancel()
        _ui.update { it.copy(batchRunning = true, batchResults = emptyList()) }
        batchJob = viewModelScope.launch {
            try {
                for (n in targets) {
                    val label = n.name.ifBlank { n.hostname.ifBlank { "节点 ${n.id}" } }
                    when (val r = safeCall { repo.exec(server, n.id, cmd) }) {
                        is ApiResult.Success -> {
                            val item = BatchNodeResult(n.id, label, true, r.value.ifBlank { "（无输出）" })
                            _ui.update { s -> s.copy(batchResults = s.batchResults + item) }
                        }
                        is ApiResult.Failure -> {
                            if (r.isUnauthorized) return@launch
                            val msg = when {
                                r.cause is SocketTimeoutException -> "执行超时：命令可能已在节点后台运行，请稍后确认"
                                else -> r.message
                            }
                            val item = BatchNodeResult(n.id, label, false, msg)
                            _ui.update { s -> s.copy(batchResults = s.batchResults + item) }
                        }
                    }
                }
                toast("批量执行完成", NoticeKind.Success)
            } finally {
                _ui.update { it.copy(batchRunning = false) }
            }
        }
    }

    override fun onCleared() {
        batchJob?.cancel()
        super.onCleared()
    }
}

// ============ Screen ============

@Composable
fun MultiDeviceScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: MultiDeviceViewModel = screenViewModel("multi-device-" + server.host) { MultiDeviceViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    var batchOpen by remember { mutableStateOf(false) }

    val list = ui.nodes.orEmpty()
    val onlineCount = list.count { isNodeOnline(it.last_seen) }
    val offlineCount = list.size - onlineCount

    PageScaffold(
        title = "多机总控",
        subtitle = "节点设备集中管控",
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
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(pad),
            contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 4.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            item("summary") {
                PanelCard {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        SummaryStat("节点总数", list.size.toString(), MaterialTheme.colorScheme.onSurface, Modifier.weight(1f))
                        SummaryStat("在线", onlineCount.toString(), CluTheme.semantic.success, Modifier.weight(1f))
                        SummaryStat("离线", offlineCount.toString(), MaterialTheme.colorScheme.onSurfaceVariant, Modifier.weight(1f))
                    }
                    Spacer(Modifier.height(6.dp))
                    Text("最近 5 分钟内有上报的节点视为在线", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }

            if (!ui.nodes.isNullOrEmpty()) {
                item("batch-entry") {
                    Button(
                        onClick = {
                            vm.resetBatchResults()
                            batchOpen = true
                        },
                        enabled = onlineCount > 0 && !ui.batchRunning,
                        modifier = Modifier.fillMaxWidth().height(44.dp),
                    ) {
                        Text("批量执行脚本（$onlineCount 台在线）", fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                    }
                }
            }

            val err = ui.error
            if (err != null && ui.nodes != null) {
                item("err-banner") { ErrorBanner(err) }
            }

            val nodes = ui.nodes
            when {
                nodes == null && ui.loading -> item("loading") { LoadingBox(Modifier.height(280.dp)) }
                nodes == null -> item("error") {
                    ErrorView(
                        message = ui.error ?: "加载节点失败",
                        onRetry = { vm.refresh() },
                        modifier = Modifier.height(280.dp),
                    )
                }
                nodes.isEmpty() -> item("empty") {
                    EmptyView(
                        title = "还没有节点设备",
                        subtitle = "在目标机器安装面板 Agent 接入后，即可在此集中管理",
                    )
                }
                else -> items(nodes, key = { it.id }) { n ->
                    NodeCard(
                        node = n,
                        onClick = { onNavigate(Routes.NodeDetail(n.id, n.name.ifBlank { n.hostname })) },
                    )
                }
            }
        }
    }

    if (batchOpen) {
        BatchExecDialog(
            ui = ui,
            onlineNodes = list.filter { isNodeOnline(it.last_seen) },
            onRun = { targets, script -> vm.execBatch(targets, script) },
            onDismiss = {
                if (!ui.batchRunning) {
                    vm.resetBatchResults()
                    batchOpen = false
                }
            },
        )
    }
}

@Composable
private fun SummaryStat(label: String, value: String, color: androidx.compose.ui.graphics.Color, modifier: Modifier = Modifier) {
    Column(modifier = modifier, horizontalAlignment = Alignment.CenterHorizontally) {
        Text(value, fontSize = 24.sp, fontWeight = FontWeight.Bold, color = color)
        Spacer(Modifier.height(2.dp))
        Text(label, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun NodeCard(node: NodeItem, onClick: () -> Unit) {
    val online = isNodeOnline(node.last_seen)
    val sem = CluTheme.semantic
    PanelCard(onClick = onClick) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            StatusDot(color = if (online) sem.success else MaterialTheme.colorScheme.outline)
            Spacer(Modifier.width(8.dp))
            Text(
                node.name.ifBlank { node.hostname.ifBlank { "节点 ${node.id}" } },
                fontSize = 15.sp,
                fontWeight = FontWeight.Bold,
                modifier = Modifier.weight(1f),
            )
            StatusBadge(if (online) "在线" else "离线", if (online) BadgeTone.Success else BadgeTone.Neutral)
            Spacer(Modifier.width(4.dp))
            Icon(Icons.Outlined.ChevronRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(20.dp))
        }
        Spacer(Modifier.height(8.dp))
        Text(
            "IP：${node.ip.ifBlank { "-" }}   系统：${node.os.ifBlank { "-" }} / ${node.arch.ifBlank { "-" }}",
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Spacer(Modifier.height(4.dp))
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text(
                "Agent：${node.version.ifBlank { "-" }} · 上报：${if (node.last_seen.isBlank()) "从未上报" else fmtTime(node.last_seen)}",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.weight(1f),
            )
            StatusBadge("管理", BadgeTone.Info)
        }
    }
}

@Composable
private fun BatchExecDialog(
    ui: MultiDeviceUiState,
    onlineNodes: List<NodeItem>,
    onRun: (List<NodeItem>, String) -> Unit,
    onDismiss: () -> Unit,
) {
    var script by remember { mutableStateOf("") }
    var selectedIds by remember(onlineNodes) { mutableStateOf(onlineNodes.map { it.id }.toSet()) }
    var localErr by remember { mutableStateOf<String?>(null) }
    var confirmRun by remember { mutableStateOf(false) }

    FormDialog(
        title = "批量执行脚本",
        onDismiss = onDismiss,
        onConfirm = {
            val targets = onlineNodes.filter { selectedIds.contains(it.id) }
            when {
                targets.isEmpty() -> localErr = "请至少勾选一台在线节点"
                script.isBlank() -> localErr = "请填写要执行的脚本"
                else -> {
                    localErr = null
                    confirmRun = true
                }
            }
        },
        confirmText = if (ui.batchRunning) "执行中…" else "执行",
        confirmEnabled = !ui.batchRunning,
        busy = ui.batchRunning,
        errorText = localErr,
    ) {
        Text("选择目标在线节点（已选 ${selectedIds.size}/${onlineNodes.size}）", fontSize = 12.sp, fontWeight = FontWeight.Medium)
        Column(Modifier.fillMaxWidth()) {
            onlineNodes.forEach { n ->
                val checked = selectedIds.contains(n.id)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(vertical = 1.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Checkbox(
                        checked = checked,
                        enabled = !ui.batchRunning,
                        onCheckedChange = { on ->
                            selectedIds = if (on) selectedIds + n.id else selectedIds - n.id
                        },
                    )
                    Spacer(Modifier.width(4.dp))
                    Text(
                        n.name.ifBlank { n.hostname.ifBlank { "节点 ${n.id}" } },
                        fontSize = 13.sp,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
        LabeledField(
            value = script,
            onValueChange = { script = it },
            label = "Shell 脚本",
            placeholder = "输入要下发到各节点的命令",
            singleLine = false,
            minLines = 3,
            enabled = !ui.batchRunning,
        )
        if (ui.batchRunning) {
            Text("正在逐节点下发执行（${ui.batchResults.size} 台已返回）…", fontSize = 12.sp, color = MaterialTheme.colorScheme.primary)
        }
        if (ui.batchResults.isNotEmpty()) {
            Text("执行结果（${ui.batchResults.size}）", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
            ui.batchResults.forEach { r ->
                PanelCard(contentPadding = 10.dp) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(r.name, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                        StatusBadge(if (r.success) "成功" else "失败", if (r.success) BadgeTone.Success else BadgeTone.Danger)
                    }
                    Spacer(Modifier.height(6.dp))
                    CodeBlock(text = r.text, maxHeight = 140.dp)
                }
            }
        }
    }

    if (confirmRun) {
        val targets = onlineNodes.filter { selectedIds.contains(it.id) }
        ConfirmDialog(
            title = "确认批量执行",
            message = "将向 ${targets.size} 台在线节点下发脚本：\n${targets.joinToString("、") { it.name.ifBlank { it.hostname } }.take(300)}\n\n脚本内容：\n${script.take(200)}",
            confirmText = "全部执行",
            danger = true,
            onConfirm = {
                confirmRun = false
                onRun(targets, script)
            },
            onDismiss = { confirmRun = false },
        )
    }
}
