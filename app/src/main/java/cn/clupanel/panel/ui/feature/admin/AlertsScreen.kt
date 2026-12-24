package cn.clupanel.panel.ui.feature.admin

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.shortHost
import cn.clupanel.panel.data.AlertEvent
import cn.clupanel.panel.data.AlertRule
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes

private val METRIC_KEYS = listOf("cpu", "mem", "disk", "load1")
private val METRIC_SHORT = listOf("CPU", "内存", "磁盘", "负载")

@Composable
fun AlertsScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: AlertsViewModel = screenViewModel(key = "alerts-" + server.host) { AlertsViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    PageScaffold(
        title = "告警策略",
        subtitle = shortHost(server.host),
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.onPullRefresh() },
        actions = {
            IconButton(onClick = { onNavigate(Routes.Notify) }) {
                Icon(Icons.Outlined.Notifications, contentDescription = "通知渠道配置", tint = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            SegmentedTabs(
                options = listOf("告警规则", "触发历史"),
                selectedIndex = ui.tab,
                onSelect = { vm.selectTab(it) },
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
            )
            if (ui.tab == 0) {
                RulesTab(ui = ui, vm = vm)
            } else {
                EventsTab(ui = ui, vm = vm)
            }
        }
    }

    if (ui.form.open) {
        val f = ui.form
        val canSubmit = !f.busy &&
            f.name.isNotBlank() &&
            f.threshold.isNotBlank() &&
            f.durationMin.isNotBlank() &&
            f.cooldownMin.isNotBlank()
        FormDialog(
            title = if (f.editingId != null) "编辑告警规则" else "新建告警规则",
            onDismiss = { vm.closeForm() },
            onConfirm = { vm.submitForm() },
            confirmText = if (f.editingId != null) "保存" else "创建",
            confirmEnabled = canSubmit,
            busy = f.busy,
            errorText = f.dialogErr,
        ) {
            LabeledField(
                value = f.name,
                onValueChange = { vm.onFormName(it) },
                label = "规则名称",
                enabled = !f.busy,
                placeholder = "如：CPU 持续过高",
            )
            Text("监控指标", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            SegmentedTabs(
                options = METRIC_SHORT,
                selectedIndex = METRIC_KEYS.indexOf(f.metric).coerceAtLeast(0),
                onSelect = { idx -> vm.onFormMetric(METRIC_KEYS[idx]) },
            )
            Text("比较条件与阈值", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(
                    selected = f.op == ">",
                    onClick = { vm.onFormOp(">") },
                    label = { Text("大于 (>)") },
                )
                FilterChip(
                    selected = f.op == "<",
                    onClick = { vm.onFormOp("<") },
                    label = { Text("小于 (<)") },
                )
            }
            LabeledField(
                value = f.threshold,
                onValueChange = { vm.onFormThreshold(it) },
                label = if (f.metric in listOf("cpu", "mem", "disk")) "阈值（0~100 %）" else "阈值",
                keyboardType = KeyboardType.Decimal,
                enabled = !f.busy,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                LabeledField(
                    value = f.durationMin,
                    onValueChange = { vm.onFormDuration(it) },
                    label = "持续(分钟)",
                    modifier = Modifier.weight(1f),
                    keyboardType = KeyboardType.Number,
                    enabled = !f.busy,
                )
                LabeledField(
                    value = f.cooldownMin,
                    onValueChange = { vm.onFormCooldown(it) },
                    label = "冷却(分钟)",
                    modifier = Modifier.weight(1f),
                    keyboardType = KeyboardType.Number,
                    enabled = !f.busy,
                )
            }
        }
    }

    ui.deleteTarget?.let { r ->
        ConfirmDialog(
            title = "删除告警规则",
            message = "确认删除规则「${r.name}」？删除后不再触发该告警，历史触发记录保留。",
            confirmText = if (ui.deleteBusy) "删除中…" else "删除",
            danger = true,
            busy = ui.deleteBusy,
            onConfirm = { vm.confirmDelete() },
            onDismiss = { vm.dismissDelete() },
        )
    }
}

@Composable
private fun RulesTab(ui: AlertsUiState, vm: AlertsViewModel) {
    Column(Modifier.fillMaxSize()) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                "阈值规则由服务端周期评估",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.weight(1f),
            )
            ActionChip(text = "新建规则", primary = true, onClick = { vm.openCreate() })
        }
        ui.rulesErr?.let {
            Box(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                ErrorBanner(it)
            }
        }
        val rules = ui.rules
        when {
            rules == null && ui.rulesLoading -> {
                Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(modifier = Modifier.size(28.dp), strokeWidth = 2.5.dp)
                }
            }
            rules == null -> {
                EmptyView(
                    title = "加载失败",
                    subtitle = ui.rulesErr ?: "无法获取告警规则",
                    actionText = "重试",
                    onAction = { vm.loadRules() },
                )
            }
            rules.isEmpty() -> {
                EmptyView(
                    title = "还没有告警规则",
                    subtitle = "新建规则后当指标越限时会触发告警",
                    actionText = "新建规则",
                    onAction = { vm.openCreate() },
                )
            }
            else -> LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                items(rules, key = { it.id }) { r ->
                    RuleCard(
                        r = r,
                        toggleBusy = r.id in ui.toggleBusyIds,
                        onToggle = { vm.toggleRule(r) },
                        onEdit = { vm.openEdit(r) },
                        onDelete = { vm.requestDelete(r) },
                    )
                }
            }
        }
    }
}

@Composable
private fun RuleCard(r: AlertRule, toggleBusy: Boolean, onToggle: () -> Unit, onEdit: () -> Unit, onDelete: () -> Unit) {
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(r.name, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(3.dp))
                Text(
                    "${metricLabel(r.metric)} ${r.op} ${formatThreshold(r.threshold)}${if (r.metric in listOf("cpu", "mem", "disk")) "%" else ""}",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.primary,
                    fontWeight = FontWeight.Medium,
                )
                Text(
                    "持续 ${r.duration_min} 分钟 · 冷却 ${r.cooldown_min} 分钟",
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                if (!r.last_fired_at.isNullOrBlank()) {
                    Text("上次触发：${fmtTime(r.last_fired_at)}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            Switch(checked = r.enabled, onCheckedChange = { onToggle() }, enabled = !toggleBusy)
        }
        Spacer(Modifier.height(8.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            ActionChip(text = "编辑", onClick = onEdit)
            ActionChip(text = "删除", danger = true, onClick = onDelete)
        }
    }
}

@Composable
private fun EventsTab(ui: AlertsUiState, vm: AlertsViewModel) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    "共 ${ui.eventTotal} 条触发记录",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(1f),
                )
                ActionChip(text = "刷新", enabled = !ui.eventsInitialLoading, onClick = { vm.retryEvents() })
            }
        }
        ui.eventsErr?.let {
            item { ErrorBanner(it) }
        }
        items(ui.events, key = { it.id }) { e ->
            EventCard(e)
        }
        item {
            when {
                ui.eventsInitialLoading && ui.events.isEmpty() -> {
                    Box(Modifier.fillMaxWidth().padding(vertical = 24.dp), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(modifier = Modifier.size(26.dp), strokeWidth = 2.dp)
                    }
                }
                ui.events.isEmpty() && ui.eventsErr == null -> {
                    EmptyView(title = "暂无触发历史", subtitle = "规则触发告警后会记录在这里")
                }
                ui.events.isNotEmpty() && ui.events.size < ui.eventTotal -> {
                    Column(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        ActionChip(
                            text = if (ui.eventsLoadingMore) "加载中…" else "加载更多",
                            busy = ui.eventsLoadingMore,
                            enabled = !ui.eventsLoadingMore,
                            onClick = { vm.loadMoreEvents() },
                        )
                    }
                }
                ui.events.isNotEmpty() -> {
                    Text(
                        "已加载全部",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth().padding(vertical = 8.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun EventCard(e: AlertEvent) {
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                e.rule_name.ifBlank { "未命名规则" },
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.weight(1f),
            )
            StatusBadge(metricLabel(e.metric), BadgeTone.Warning)
        }
        if (e.value.isNotBlank()) {
            Spacer(Modifier.height(4.dp))
            Text("触发值：${e.value}", fontSize = 12.sp, color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Medium)
        }
        if (e.message.isNotBlank()) {
            Spacer(Modifier.height(4.dp))
            Text(e.message, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface)
        }
        Spacer(Modifier.height(6.dp))
        Text(fmtTime(e.created_at, "yyyy-MM-dd HH:mm:ss"), fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
