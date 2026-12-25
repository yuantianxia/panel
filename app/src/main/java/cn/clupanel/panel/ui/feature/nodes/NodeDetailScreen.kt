package cn.clupanel.panel.ui.feature.nodes

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Cloud
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.PlayCircle
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.RestartAlt
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Storage
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.isNodeOnline
import cn.clupanel.panel.core.util.pct
import cn.clupanel.panel.data.DashboardSummary
import cn.clupanel.panel.data.NodeItem
import cn.clupanel.panel.data.api.NodeMetricItem
import cn.clupanel.panel.ui.components.TrendChart
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.DashboardRepo
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.NodeRepo
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.MetricBar
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.components.StatusDot
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.net.SocketTimeoutException
import java.util.Locale

// ============ ViewModel ============

data class NodeDetailUiState(
    val loadingNode: Boolean = true,
    val refreshing: Boolean = false,
    val node: NodeItem? = null,
    val nodeError: String? = null,
    val summary: DashboardSummary? = null,
    val metrics: List<NodeMetricItem> = emptyList(),
    val script: String = "",
    val busy: Boolean = false,
    val lastCommand: String? = null,
    val output: String? = null,
    val error: String? = null,
    val history: List<String> = emptyList(),
    val role: String = "",
    val deleting: Boolean = false,
)

class NodeDetailViewModel(
    private val server: ServerInfo,
    private val nodeId: Long,
    private val fallbackName: String,
    private val repo: NodeRepo = NodeRepo(),
    private val dashRepo: DashboardRepo = DashboardRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(NodeDetailUiState())
    val ui: StateFlow<NodeDetailUiState> = _ui.asStateFlow()

    private var loadJob: Job? = null
    private var execJob: Job? = null

    init {
        refresh(manual = false)
        viewModelScope.launch {
            when (val r = safeCall { AuthRepo().me(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(role = r.value.role) }
                is ApiResult.Failure -> Unit
            }
        }
    }

    fun deleteNode(onDone: () -> Unit) {
        if (_ui.value.deleting) return
        _ui.update { it.copy(deleting = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.deleteNode(server, nodeId) }) {
                is ApiResult.Success -> onDone()
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) _ui.update { it.copy(deleting = false, error = r.message) } else _ui.update { it.copy(deleting = false) }
                }
            }
        }
    }

    fun nodeLabel(): String {
        val n = _ui.value.node
        return n?.name?.ifBlank { n.hostname }?.ifBlank { null } ?: fallbackName.ifBlank { "节点 $nodeId" }
    }

    fun refresh() = refresh(manual = true)

    private fun refresh(manual: Boolean) {
        loadJob?.cancel()
        loadJob = viewModelScope.launch {
            _ui.update { it.copy(loadingNode = it.node == null, refreshing = manual && it.node != null) }
            when (val r = safeCall { repo.nodes(server) }) {
                is ApiResult.Success -> {
                    val found = r.value.firstOrNull { it.id == nodeId }
                    _ui.update { it.copy(node = found ?: it.node, loadingNode = false, refreshing = false, nodeError = null) }
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(
                            loadingNode = false,
                            refreshing = false,
                            nodeError = if (r.isUnauthorized) null else r.message,
                        )
                    }
                }
            }
            // 远程节点监控概览：失败或 current 为空时静默隐藏，不弹错
            when (val s = safeCall { dashRepo.summary(server, nodeId = nodeId) }) {
                is ApiResult.Success -> {
                    if (s.value.current != null) {
                        _ui.update { it.copy(summary = s.value) }
                    } else {
                        _ui.update { it.copy(summary = null) }
                    }
                }
                is ApiResult.Failure -> _ui.update { it.copy(summary = null) }
            }
            when (val m = safeCall { repo.metrics(server, nodeId, limit = 240) }) {
                is ApiResult.Success -> _ui.update { it.copy(metrics = m.value) }
                is ApiResult.Failure -> Unit
            }
        }
    }

    fun onScriptChange(value: String) {
        _ui.update { it.copy(script = value) }
    }

    fun execute(rawCommand: String) {
        val cmd = rawCommand.trim()
        if (cmd.isEmpty() || _ui.value.busy) return
        execJob?.cancel()
        _ui.update { it.copy(busy = true, error = null, lastCommand = cmd) }
        execJob = viewModelScope.launch {
            when (val r = safeCall { repo.exec(server, nodeId, cmd) }) {
                is ApiResult.Success -> {
                    _ui.update { s ->
                        s.copy(
                            busy = false,
                            output = r.value.ifBlank { "（无输出）" },
                            error = null,
                            history = (listOf(cmd) + s.history.filter { it != cmd }).take(8),
                        )
                    }
                }
                is ApiResult.Failure -> {
                    if (r.isUnauthorized) {
                        _ui.update { it.copy(busy = false) }
                        return@launch
                    }
                    val timeout = r.cause is SocketTimeoutException || r.cause?.cause is SocketTimeoutException
                    val msg = if (timeout) "执行超时，请稍后刷新确认节点状态" else r.message
                    _ui.update { it.copy(busy = false, error = msg) }
                }
            }
        }
    }
}

// ============ Screen ============

private data class QuickCmd(val title: String, val icon: ImageVector, val script: String, val danger: Boolean = false)

private data class PendingNodeCmd(
    val title: String,
    val script: String,
    val message: String,
    val confirmText: String,
    val danger: Boolean,
)

@Composable
fun NodeDetailScreen(server: ServerInfo, nodeId: Long, nodeName: String, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: NodeDetailViewModel = screenViewModel("node-detail-$nodeId-" + server.host) { NodeDetailViewModel(server, nodeId, nodeName) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    var pending by remember { mutableStateOf<PendingNodeCmd?>(null) }
    var confirmDeleteNode by remember { mutableStateOf(false) }

    val node = ui.node
    val label = node?.name?.ifBlank { node.hostname }?.ifBlank { null } ?: nodeName.ifBlank { "节点 $nodeId" }
    val online = node != null && isNodeOnline(node.last_seen)
    val sem = CluTheme.semantic

    val quick = remember {
        listOf(
            QuickCmd("系统信息", Icons.Outlined.Info, "uname -a && uptime && hostname"),
            QuickCmd("磁盘", Icons.Outlined.Storage, "df -h"),
            QuickCmd("内存", Icons.Outlined.Memory, "free -m"),
            QuickCmd("网络", Icons.Outlined.Language, "ip -4 addr | grep inet"),
            QuickCmd("进程 TOP", Icons.Outlined.PlayCircle, "ps aux --sort=-%cpu | head -15"),
            QuickCmd("重启设备", Icons.Outlined.RestartAlt, "reboot", danger = true),
            QuickCmd("Docker 状态", Icons.Outlined.Cloud, "docker ps 2>&1 || true"),
            QuickCmd("负载状态", Icons.Outlined.Schedule, "cat /proc/loadavg && uptime"),
        )
    }

    PageScaffold(
        title = label,
        subtitle = if (node != null) (if (online) "节点在线" else "节点离线") else "单机管理详情",
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { onNavigate(Routes.Terminal(target = "node:$nodeId")) }) {
                Icon(Icons.Outlined.Terminal, contentDescription = "节点终端")
            }
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
        },
    ) { pad ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(pad),
            contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 4.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // 顶部节点信息卡
            item("info") {
                PanelCard {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        StatusDot(color = if (online) sem.success else MaterialTheme.colorScheme.outline)
                        Spacer(Modifier.width(8.dp))
                        Text(label, fontSize = 16.sp, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
                        StatusBadge(if (online) "在线" else "离线", if (online) BadgeTone.Success else BadgeTone.Neutral)
                    }
                    Spacer(Modifier.height(10.dp))
                    InfoRow("主机名", node?.hostname?.ifBlank { "-" } ?: "-")
                    Spacer(Modifier.height(6.dp))
                    InfoRow("IP 地址", node?.ip?.ifBlank { "-" } ?: "-")
                    Spacer(Modifier.height(6.dp))
                    InfoRow("系统 / 架构", "${node?.os?.ifBlank { "-" } ?: "-"} / ${node?.arch?.ifBlank { "-" } ?: "-"}")
                    Spacer(Modifier.height(6.dp))
                    InfoRow("Agent 版本", node?.version?.ifBlank { "-" } ?: "-")
                    Spacer(Modifier.height(6.dp))
                    InfoRow("最近上报", node?.last_seen?.takeIf { it.isNotBlank() }?.let { fmtTime(it) } ?: "从未上报")
                    if (ui.nodeError != null) {
                        Spacer(Modifier.height(8.dp))
                        Text(ui.nodeError ?: "", fontSize = 11.sp, color = MaterialTheme.colorScheme.error)
                    }
                }
            }

            // 节点监控概览（后端不支持时静默隐藏）
            val cur = ui.summary?.current
            if (cur != null) {
                item("monitor") {
                    PanelCard {
                        SectionHeader(title = "节点监控概览", subtitle = "实时指标")
                        Spacer(Modifier.height(10.dp))
                        MetricBar("CPU 使用率", (cur.cpu / 100.0).toFloat(), pct(cur.cpu))
                        Spacer(Modifier.height(12.dp))
                        MetricBar("内存使用率", (cur.mem_pct / 100.0).toFloat(), pct(cur.mem_pct))
                        Spacer(Modifier.height(12.dp))
                        MetricBar(
                            "Load1",
                            (cur.load1 / 4.0).coerceIn(0.0, 1.0).toFloat(),
                            String.format(Locale.US, "%.2f", cur.load1),
                        )
                    }
                }
            }

            if (ui.metrics.size >= 2) {
                item("metrics-trend") {
                    PanelCard {
                        SectionHeader(title = "历史指标趋势", subtitle = "最近 ${ui.metrics.size} 个采样点（CPU% / 内存%）")
                        Spacer(Modifier.height(10.dp))
                        val primary = MaterialTheme.colorScheme.primary
                        TrendChart(
                            series = listOf(ui.metrics.map { it.cpu } to primary, ui.metrics.map { it.mem_pct } to sem.warning),
                            modifier = Modifier.fillMaxWidth().height(120.dp),
                            maxY = 100.0,
                        )
                    }
                }
            }

            // 快捷命令宫格
            item("quick") {
                PanelCard {
                    SectionHeader(title = "快捷命令", subtitle = "点击后需确认下发")
                    Spacer(Modifier.height(8.dp))
                    quick.chunked(4).forEach { rowItems ->
                        Row(Modifier.fillMaxWidth()) {
                            rowItems.forEach { q ->
                                Column(
                                    modifier = Modifier
                                        .weight(1f)
                                        .clickable(enabled = !ui.busy) {
                                            val targetLabel = label
                                            pending = if (q.danger) {
                                                PendingNodeCmd(
                                                    title = q.title,
                                                    script = q.script,
                                                    message = "将向节点「$targetLabel」下发 ${q.script} 命令，设备会立即重启。确认执行？",
                                                    confirmText = q.title,
                                                    danger = true,
                                                )
                                            } else {
                                                PendingNodeCmd(
                                                    title = q.title,
                                                    script = q.script,
                                                    message = "将在节点「$targetLabel」执行：\n${q.script}",
                                                    confirmText = "执行",
                                                    danger = false,
                                                )
                                            }
                                        }
                                        .padding(vertical = 8.dp),
                                    horizontalAlignment = Alignment.CenterHorizontally,
                                ) {
                                    Box(
                                        Modifier.size(38.dp).background(
                                            if (q.danger) sem.dangerSoft else MaterialTheme.colorScheme.primaryContainer,
                                            RoundedCornerShape(10.dp),
                                        ),
                                        contentAlignment = Alignment.Center,
                                    ) {
                                        Icon(
                                            q.icon,
                                            contentDescription = null,
                                            tint = if (q.danger) sem.danger else MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.size(20.dp),
                                        )
                                    }
                                    Spacer(Modifier.height(5.dp))
                                    Text(q.title, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurface, maxLines = 1)
                                }
                            }
                            repeat(4 - rowItems.size) { Spacer(Modifier.weight(1f)) }
                        }
                    }
                }
            }

            // 自由 shell 执行
            item("exec") {
                PanelCard {
                    SectionHeader(title = "远程执行", subtitle = "在节点「$label」运行 Shell")
                    Spacer(Modifier.height(10.dp))
                    LabeledField(
                        value = ui.script,
                        onValueChange = { vm.onScriptChange(it) },
                        label = "Shell 脚本",
                        placeholder = "输入要在节点执行的命令",
                        singleLine = false,
                        minLines = 3,
                        enabled = !ui.busy,
                    )
                    if (ui.history.isNotEmpty()) {
                        Spacer(Modifier.height(10.dp))
                        Text("最近执行（点击回填）", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Spacer(Modifier.height(4.dp))
                        ui.history.take(5).forEach { h ->
                            Text(
                                h,
                                fontSize = 12.sp,
                                fontFamily = FontFamily.Monospace,
                                color = MaterialTheme.colorScheme.primary,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { vm.onScriptChange(h) }
                                    .padding(vertical = 4.dp),
                            )
                        }
                    }
                    Spacer(Modifier.height(12.dp))
                    Button(
                        onClick = {
                            val cmd = ui.script.trim()
                            if (cmd.isNotEmpty()) {
                                pending = PendingNodeCmd(
                                    title = "执行脚本",
                                    script = cmd,
                                    message = "将在节点「$label」执行：\n$cmd",
                                    confirmText = "执行",
                                    danger = true,
                                )
                            }
                        },
                        enabled = ui.script.isNotBlank() && !ui.busy,
                        modifier = Modifier.fillMaxWidth().height(44.dp),
                    ) {
                        if (ui.busy) {
                            CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                            Spacer(Modifier.width(8.dp))
                            Text("执行中…", fontSize = 14.sp)
                        } else {
                            Text("执行 Shell 命令", fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
            }

            val err = ui.error
            if (err != null) {
                item("exec-err") { ErrorBanner(err) }
            }

            if (ui.role == "admin") {
                item("admin-remove") {
                    PanelCard {
                        SectionHeader(title = "节点移除", subtitle = "仅管理员可操作")
                        Spacer(Modifier.height(8.dp))
                        androidx.compose.material3.OutlinedButton(
                            onClick = { confirmDeleteNode = true },
                            enabled = !ui.deleting,
                            modifier = Modifier.fillMaxWidth(),
                            border = androidx.compose.foundation.BorderStroke(1.dp, sem.danger),
                            colors = androidx.compose.material3.ButtonDefaults.outlinedButtonColors(contentColor = sem.danger),
                        ) { Text(if (ui.deleting) "移除中…" else "从面板移除该节点", fontSize = 14.sp) }
                    }
                }
            }

            if (ui.lastCommand != null || ui.output != null || ui.busy) {
                item("output") {
                    PanelCard {
                        SectionHeader(title = "执行输出", subtitle = ui.lastCommand?.let { "$ $it" })
                        Spacer(Modifier.height(8.dp))
                        if (ui.busy && ui.output == null) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                                Spacer(Modifier.width(8.dp))
                                Text("正在等待节点返回…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        } else {
                            CodeBlock(text = ui.output.orEmpty(), modifier = Modifier.fillMaxWidth(), maxHeight = 320.dp)
                        }
                    }
                }
            }
        }
    }

    if (confirmDeleteNode) {
        ConfirmDialog(
            title = "移除节点「$label」",
            message = "将从面板删除该节点记录及历史指标数据，不会自动停止目标机上的 Agent 进程（如需停用请在目标机执行 systemctl stop clupanel-agent）。确认移除？",
            confirmText = "确认移除",
            danger = true,
            busy = ui.deleting,
            onConfirm = { confirmDeleteNode = false; vm.deleteNode(onDone = onBack) },
            onDismiss = { confirmDeleteNode = false },
        )
    }

    pending?.let { cmd ->
        ConfirmDialog(
            title = cmd.title,
            message = cmd.message,
            confirmText = cmd.confirmText,
            danger = cmd.danger,
            busy = ui.busy,
            onConfirm = {
                val script = cmd.script
                pending = null
                vm.execute(script)
            },
            onDismiss = { pending = null },
        )
    }
}
