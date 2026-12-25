package cn.clupanel.panel.ui.feature.dashboard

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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ArrowDownward
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.Cloud
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Extension
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.Security
import androidx.compose.material.icons.outlined.Storage
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.fmtUptime
import cn.clupanel.panel.core.util.humanRate
import cn.clupanel.panel.core.util.humanSize
import cn.clupanel.panel.core.util.pct
import cn.clupanel.panel.core.util.shortHost
import cn.clupanel.panel.data.DashboardSummary
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.TrafficResult
import cn.clupanel.panel.data.repo.DashboardRepo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.MetricBar
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.components.StatusDot
import cn.clupanel.panel.ui.components.TrendChart
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.util.Locale

// ============ ViewModel ============

data class DashboardUiState(
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val summary: DashboardSummary? = null,
    val traffic: TrafficResult? = null,
    val error: String? = null,
)

class DashboardViewModel(
    private val server: ServerInfo,
    private val repo: DashboardRepo = DashboardRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(DashboardUiState())
    val ui: StateFlow<DashboardUiState> = _ui.asStateFlow()

    private var pollingJob: Job? = null
    @Volatile private var inFlight = false

    init {
        onForeground()
    }

    fun onForeground() {
        if (pollingJob?.isActive == true) return
        pollingJob = viewModelScope.launch {
            while (isActive) {
                refreshInternal(manual = false)
                delay(3_000L)
            }
        }
    }

    fun onBackground() {
        pollingJob?.cancel()
        pollingJob = null
    }

    /** 手动下拉刷新：置 refreshing 显示进度，静默轮询不触碰 refreshing 防闪烁。 */
    fun refresh() {
        viewModelScope.launch {
            if (_ui.value.refreshing) return@launch
            refreshInternal(manual = true)
        }
    }

    private suspend fun refreshInternal(manual: Boolean) {
        if (inFlight) return
        inFlight = true
        _ui.update { it.copy(refreshing = it.refreshing || manual, loading = it.summary == null) }
        try {
            when (val r = safeCall { repo.summary(server) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(summary = r.value, loading = false, refreshing = false, error = null) }
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized && _ui.value.summary == null) {
                        _ui.update { it.copy(error = r.message) }
                    }
                }
            }
            // 云流量包与监控同节奏拉取；失败不弹错，仅在卡片内记录 error 或保留旧数据
            when (val t = safeCall { repo.traffic(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(traffic = t.value) }
                is ApiResult.Failure -> {
                    if (!t.isUnauthorized) {
                        _ui.update { s -> s.copy(traffic = s.traffic?.copy(error = t.message)) }
                    }
                }
            }
        } finally {
            inFlight = false
            _ui.update { it.copy(loading = false, refreshing = false) }
        }
    }

    override fun onCleared() {
        pollingJob?.cancel()
        super.onCleared()
    }
}

// ============ Screen ============

private data class QuickEntry(val label: String, val icon: ImageVector, val route: Routes)

@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
fun DashboardScreen(server: ServerInfo, onNavigate: (Routes) -> Unit) {
    val vm: DashboardViewModel = screenViewModel("dashboard-" + server.host) { DashboardViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val lifecycleOwner = LocalLifecycleOwner.current

    DisposableEffect(lifecycleOwner, vm) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_RESUME -> vm.onForeground()
                Lifecycle.Event.ON_PAUSE -> vm.onBackground()
                else -> Unit
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        if (lifecycleOwner.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) {
            vm.onForeground()
        }
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
            vm.onBackground()
        }
    }

    PageScaffold(
        title = "云枢面板",
        onBack = null,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { onNavigate(Routes.FunctionSearch) }) {
                Icon(Icons.Outlined.Search, contentDescription = "功能搜索")
            }
            IconButton(onClick = { onNavigate(Routes.Alerts) }) {
                Icon(Icons.Outlined.Notifications, contentDescription = "告警")
            }
        },
    ) { pad ->
        val summary = ui.summary
        when {
            summary == null && ui.loading -> {
                Column(Modifier.fillMaxSize().padding(pad)) {
                    LoadingBox(text = "正在加载主机监控…")
                }
            }
            summary == null -> {
                Column(
                    Modifier.fillMaxSize().padding(pad).verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.Center,
                ) {
                    ErrorView(
                        message = ui.error ?: "暂无监控数据",
                        onRetry = { vm.refresh() },
                        modifier = Modifier.height(360.dp),
                    )
                }
            }
            else -> {
                LazyColumn(
                    modifier = Modifier.fillMaxSize().padding(pad),
                    contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 4.dp, bottom = 24.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    // 首卡：主机信息与在线状态
                    item("host") {
                        val host = summary.host
                        PanelCard {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Box(
                                    Modifier.size(40.dp).background(MaterialTheme.colorScheme.primaryContainer, RoundedCornerShape(11.dp)),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Icon(Icons.Outlined.Dns, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
                                }
                                Spacer(Modifier.width(10.dp))
                                Column(Modifier.weight(1f)) {
                                    Text(
                                        host?.hostname?.ifBlank { server.name.ifBlank { "本机服务器" } } ?: server.name.ifBlank { "本机服务器" },
                                        fontSize = 17.sp,
                                        fontWeight = FontWeight.Bold,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text(shortHost(server.host), fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                StatusBadge("在线", BadgeTone.Success)
                            }
                            Spacer(Modifier.height(12.dp))
                            val osText = listOfNotNull(host?.os, host?.platform, host?.platform_version)
                                .filter { it.isNotBlank() }.joinToString(" ")
                            InfoRow("系统", osText.ifBlank { "-" })
                            Spacer(Modifier.height(6.dp))
                            InfoRow("架构", host?.kernel_arch?.ifBlank { "-" } ?: "-")
                            Spacer(Modifier.height(6.dp))
                            InfoRow("运行时长", fmtUptime(host?.uptime ?: 0L))
                        }
                    }

                    // 快捷宫格 4x2 + 更多运维
                    item("quick") {
                        PanelCard {
                            SectionHeader(
                                title = "常用功能",
                                trailing = {
                                    ActionChip("全部", onClick = { onNavigate(Routes.FunctionSearch) })
                                },
                            )
                            Spacer(Modifier.height(10.dp))
                            val quick = listOf(
                                QuickEntry("网站", Icons.Outlined.Language, Routes.Sites),
                                QuickEntry("数据库", Icons.Outlined.Storage, Routes.Databases),
                                QuickEntry("商店", Icons.Outlined.Extension, Routes.AppStore),
                                QuickEntry("Docker", Icons.Outlined.Cloud, Routes.Docker),
                                QuickEntry("终端", Icons.Outlined.Terminal, Routes.Terminal()),
                                QuickEntry("计划任务", Icons.Outlined.Schedule, Routes.Cron),
                                QuickEntry("进程", Icons.Outlined.Memory, Routes.Proc),
                                QuickEntry("防火墙", Icons.Outlined.Security, Routes.Firewall),
                            )
                            quick.chunked(4).forEach { rowItems ->
                                Row(Modifier.fillMaxWidth().padding(vertical = 4.dp)) {
                                    rowItems.forEach { entry ->
                                        QuickTile(
                                            entry = entry,
                                            onClick = { onNavigate(entry.route) },
                                            modifier = Modifier.weight(1f),
                                        )
                                    }
                                }
                            }
                            HorizontalDivider(Modifier.padding(vertical = 8.dp), color = MaterialTheme.colorScheme.outlineVariant)
                            Text("更多运维", fontSize = 12.sp, fontWeight = FontWeight.Medium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            Spacer(Modifier.height(8.dp))
                            androidx.compose.foundation.layout.FlowRow(
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                                verticalArrangement = Arrangement.spacedBy(6.dp),
                                modifier = Modifier.fillMaxWidth(),
                            ) {
                                ActionChip("SSL证书", onClick = { onNavigate(Routes.Certs) })
                                ActionChip("域名解析", onClick = { onNavigate(Routes.Dns) })
                                ActionChip("SSH管理", onClick = { onNavigate(Routes.SshManage) })
                                ActionChip("安全盘点", onClick = { onNavigate(Routes.VulnScan) })
                                ActionChip("多机管理", onClick = { onNavigate(Routes.MultiDevice) })
                                ActionChip("隧道穿透", onClick = { onNavigate(Routes.Tunnel) })
                                ActionChip("MC开服", onClick = { onNavigate(Routes.McServer) })
                                ActionChip("告警规则", onClick = { onNavigate(Routes.Alerts) })
                            }
                        }
                    }

                    // 核心监控
                    item("metrics") {
                        val cur = summary.current
                        val cpu = cur?.cpu ?: 0.0
                        val memPct = cur?.mem_pct ?: 0.0
                        val memUsed = if ((cur?.mem_used ?: 0L) > 0L) cur!!.mem_used else summary.mem_used
                        val memTotal = if ((cur?.mem_total ?: 0L) > 0L) cur!!.mem_total else summary.mem_total
                        val load1 = cur?.load1 ?: 0.0
                        PanelCard {
                            SectionHeader(title = "核心监控", subtitle = "每 3 秒自动刷新")
                            Spacer(Modifier.height(12.dp))
                            MetricBar("CPU 使用率", (cpu / 100.0).toFloat(), pct(cpu))
                            Spacer(Modifier.height(14.dp))
                            MetricBar("内存使用率", (memPct / 100.0).toFloat(), pct(memPct), "${humanSize(memUsed)} / ${humanSize(memTotal)}")
                            Spacer(Modifier.height(14.dp))
                            MetricBar(
                                "Load1 系统负载",
                                (load1 / 4.0).coerceIn(0.0, 1.0).toFloat(),
                                String.format(Locale.US, "%.2f", load1),
                                "1 分钟平均负载",
                            )
                        }
                    }

                    // 趋势卡：CPU + 内存双折线（最近 60 点）
                    item("trend") {
                        val recent = summary.history.takeLast(60)
                        val primary = MaterialTheme.colorScheme.primary
                        val teal = MaterialTheme.colorScheme.tertiary
                        PanelCard {
                            SectionHeader(title = "运行趋势", subtitle = "最近 ${recent.size} 个采样点")
                            Spacer(Modifier.height(8.dp))
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                LegendDot("CPU", primary)
                                Spacer(Modifier.width(14.dp))
                                LegendDot("内存", teal)
                            }
                            Spacer(Modifier.height(8.dp))
                            TrendChart(
                                series = listOf(recent.map { it.cpu } to primary, recent.map { it.mem_pct } to teal),
                                modifier = Modifier.fillMaxWidth().height(150.dp),
                                maxY = 100.0,
                            )
                            if (recent.size < 2) {
                                Text("采样数据积累中…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }

                    // 网络实时速率
                    item("net") {
                        val cur = summary.current
                        PanelCard {
                            SectionHeader(title = "网络实时速率")
                            Spacer(Modifier.height(10.dp))
                            Row(Modifier.fillMaxWidth()) {
                                Column(Modifier.weight(1f)) {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Icon(Icons.Outlined.ArrowDownward, contentDescription = null, tint = CluTheme.semantic.success, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text("下行", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                    Spacer(Modifier.height(4.dp))
                                    Text(humanRate(cur?.recv ?: 0L), fontSize = 20.sp, fontWeight = FontWeight.Bold)
                                }
                                Column(Modifier.weight(1f)) {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Icon(Icons.Outlined.ArrowUpward, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(16.dp))
                                        Spacer(Modifier.width(4.dp))
                                        Text("上行", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                    Spacer(Modifier.height(4.dp))
                                    Text(humanRate(cur?.sent ?: 0L), fontSize = 20.sp, fontWeight = FontWeight.Bold)
                                }
                            }
                        }
                    }

                    // 云流量包（网页端对齐）：仅 supported 且有套餐时显示
                    val traffic = ui.traffic
                    if (traffic != null && traffic.supported && traffic.packages.isNotEmpty()) {
                        item("traffic") {
                            PanelCard {
                                SectionHeader(
                                    title = "云流量包",
                                    trailing = {
                                        StatusBadge(traffic.provider_label.ifBlank { traffic.provider.ifBlank { "云厂商" } }, BadgeTone.Info)
                                    },
                                )
                                Spacer(Modifier.height(10.dp))
                                traffic.packages.forEachIndexed { idx, pkg ->
                                    if (idx > 0) HorizontalDivider(Modifier.padding(vertical = 10.dp), color = MaterialTheme.colorScheme.outlineVariant)
                                    Text(pkg.name.ifBlank { "流量套餐 ${idx + 1}" }, fontSize = 14.sp, fontWeight = FontWeight.Medium)
                                    Spacer(Modifier.height(4.dp))
                                    val usageText = if (pkg.total > 0) {
                                        "${humanSize(pkg.used.toLong())} / ${humanSize(pkg.total.toLong())}"
                                    } else {
                                        "已用 ${humanSize(pkg.used.toLong())}"
                                    }
                                    Text(usageText, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    Spacer(Modifier.height(6.dp))
                                    val remainRatio = if (pkg.total > 0) (pkg.remaining / pkg.total).toFloat().coerceIn(0f, 1f) else 0f
                                    LinearProgressIndicator(
                                        progress = { remainRatio },
                                        modifier = Modifier.fillMaxWidth().height(5.dp),
                                        color = CluTheme.semantic.success,
                                        trackColor = MaterialTheme.colorScheme.surfaceVariant,
                                    )
                                    Spacer(Modifier.height(4.dp))
                                    Row(Modifier.fillMaxWidth()) {
                                        Text("剩余 ${humanSize(pkg.remaining.toLong())}", fontSize = 11.sp, color = CluTheme.semantic.success, modifier = Modifier.weight(1f))
                                        Text("有效期至 ${fmtTime(pkg.end_time, "yyyy-MM-dd")}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                    if (pkg.overflow > 0) {
                                        Spacer(Modifier.height(4.dp))
                                        Text("已超额 ${humanSize(pkg.overflow.toLong())}，超出部分可能产生额外费用", fontSize = 12.sp, color = MaterialTheme.colorScheme.error)
                                    }
                                }
                                if (traffic.error.isNotBlank()) {
                                    Spacer(Modifier.height(8.dp))
                                    Text(traffic.error, fontSize = 11.sp, color = CluTheme.semantic.warning)
                                }
                            }
                        }
                    }

                    // 磁盘挂载列表
                    item("disks") {
                        PanelCard {
                            SectionHeader(title = "磁盘挂载", subtitle = "${summary.disks.size} 个挂载点")
                            Spacer(Modifier.height(10.dp))
                            if (summary.disks.isEmpty()) {
                                Text("暂无磁盘数据", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            } else {
                                summary.disks.forEachIndexed { idx, disk ->
                                    if (idx > 0) Spacer(Modifier.height(12.dp))
                                    MetricBar(
                                        label = disk.mount.ifBlank { "-" },
                                        ratio = (disk.used_pct / 100.0).toFloat(),
                                        valueText = pct(disk.used_pct),
                                        subText = "${humanSize(disk.used)} / ${humanSize(disk.total)} · ${disk.fs.ifBlank { "未知文件系统" }}",
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun QuickTile(entry: QuickEntry, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Column(
        modifier = modifier.clickable(onClick = onClick).padding(vertical = 6.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            Modifier.size(42.dp).background(MaterialTheme.colorScheme.primaryContainer, RoundedCornerShape(12.dp)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(entry.icon, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(22.dp))
        }
        Spacer(Modifier.height(6.dp))
        Text(entry.label, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurface, maxLines = 1)
    }
}

@Composable
private fun LegendDot(label: String, color: Color) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        StatusDot(color = color, size = 8.dp)
        Spacer(Modifier.width(5.dp))
        Text(label, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
