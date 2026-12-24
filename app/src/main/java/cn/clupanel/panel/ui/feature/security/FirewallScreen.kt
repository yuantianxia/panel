package cn.clupanel.panel.ui.feature.security

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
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
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.FirewallRule
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes

@Composable
fun FirewallScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: FirewallViewModel = screenViewModel(key = "fw-${server.host}") { FirewallViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    var addOpen by remember { mutableStateOf(false) }
    var syncConfirm by remember { mutableStateOf(false) }
    var deleteTarget by remember { mutableStateOf<FirewallRule?>(null) }

    PageScaffold(
        title = "防火墙",
        subtitle = "端口规则与防端口扫描",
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
            // 状态卡
            PanelCard(modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                val s = ui.status
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(
                            "防火墙（${s?.tool?.ifBlank { "检测中" } ?: "系统"}）",
                            fontSize = 15.sp,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Spacer(Modifier.size(4.dp))
                        Text(
                            if (s?.enabled == true) "系统防火墙已启用（状态只读）" else "系统防火墙未启用（状态只读）",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    StatusBadge(
                        text = if (s?.enabled == true) "已启用" else "未启用",
                        tone = if (s?.enabled == true) BadgeTone.Success else BadgeTone.Neutral,
                    )
                }
                Spacer(Modifier.size(8.dp))
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text("防端口扫描", fontSize = 14.sp, fontWeight = FontWeight.Medium)
                        Text("自动拦截高频端口扫描来源 IP", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    if (ui.antiScanBusy) {
                        CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                        Spacer(Modifier.width(8.dp))
                    }
                    Switch(
                        checked = s?.anti_scan == true,
                        enabled = !ui.antiScanBusy,
                        onCheckedChange = { vm.setAntiScan(it) },
                    )
                }
                if (!s?.message.isNullOrBlank()) {
                    Spacer(Modifier.size(6.dp))
                    Text(s?.message.orEmpty(), fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                ActionChip(text = "添加规则", primary = true, onClick = {
                    vm.openAdd()
                    addOpen = true
                }, enabled = !ui.busy)
                ActionChip(text = "同步到系统", onClick = { syncConfirm = true }, enabled = !ui.busy)
            }

            if (ui.error != null && ui.hasLoaded) {
                ErrorBanner(ui.error!!, Modifier.padding(horizontal = 16.dp, vertical = 4.dp))
            }

            when {
                ui.loading -> LoadingBox(Modifier.weight(1f))
                ui.rules.isEmpty() && ui.error != null -> ErrorView(ui.error!!, onRetry = { vm.load() }, modifier = Modifier.weight(1f))
                ui.rules.isEmpty() -> LazyColumn(Modifier.weight(1f).fillMaxWidth()) {
                    item { EmptyView(title = "暂无防火墙规则", subtitle = "点击上方「添加规则」创建端口放行或拒绝规则") }
                }
                else -> LazyColumn(
                    modifier = Modifier.weight(1f).fillMaxWidth(),
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    items(ui.rules, key = { it.id }) { r ->
                        RuleCard(r, busy = ui.busy, onDelete = { deleteTarget = r })
                    }
                }
            }
        }
    }

    if (addOpen) {
        val f = ui.addForm
        FormDialog(
            title = "添加防火墙规则",
            onDismiss = { addOpen = false },
            onConfirm = { vm.submitAdd { addOpen = false } },
            confirmText = "添加",
            busy = ui.busy,
            errorText = f.error,
        ) {
            Text("协议", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            SegmentedTabs(
                options = listOf("TCP", "UDP"),
                selectedIndex = if (f.protocol == "udp") 1 else 0,
                onSelect = { idx -> vm.updateAddForm { it.copy(protocol = if (idx == 1) "udp" else "tcp") } },
            )
            LabeledField(
                value = f.ports,
                onValueChange = { v -> vm.updateAddForm { it.copy(ports = v) } },
                label = "端口",
                placeholder = "如 80,443 或 8000-9000",
                supportingText = "支持数字、逗号分隔与区间，范围 1~65535",
            )
            Text("动作", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            SegmentedTabs(
                options = listOf("放行 (accept)", "拒绝 (deny)"),
                selectedIndex = if (f.action == "deny") 1 else 0,
                onSelect = { idx -> vm.updateAddForm { it.copy(action = if (idx == 1) "deny" else "accept") } },
            )
            LabeledField(
                value = f.source,
                onValueChange = { v -> vm.updateAddForm { it.copy(source = v) } },
                label = "来源 IP / CIDR（可空）",
                placeholder = "留空表示全部来源",
            )
            LabeledField(
                value = f.remark,
                onValueChange = { v -> vm.updateAddForm { it.copy(remark = v) } },
                label = "备注（可空）",
            )
        }
    }

    if (syncConfirm) {
        ConfirmDialog(
            title = "同步到系统防火墙？",
            message = "将把面板内规则同步应用到系统防火墙（${ui.status?.tool ?: "系统工具"}），同步后以系统实际生效规则为准。规则误配可能导致 SSH 或网站端口不可达，请先核对规则再执行。",
            confirmText = "同步",
            danger = true,
            busy = ui.busy,
            onConfirm = { vm.sync { syncConfirm = false } },
            onDismiss = { syncConfirm = false },
        )
    }

    deleteTarget?.let { r ->
        ConfirmDialog(
            title = "删除规则？",
            message = "将删除 ${r.protocol.uppercase()} ${r.ports}${if (r.auto) "（自动预置规则）" else ""}。删除面板规则后，需执行「同步到系统」才会应用到系统防火墙。",
            confirmText = "删除",
            danger = true,
            busy = ui.busy,
            onConfirm = { vm.deleteRule(r.id) { deleteTarget = null } },
            onDismiss = { deleteTarget = null },
        )
    }
}

@Composable
private fun RuleCard(r: FirewallRule, busy: Boolean, onDelete: () -> Unit) {
    val actionLower = r.action.lowercase()
    val allow = actionLower in setOf("allow", "accept")
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    StatusBadge(text = r.protocol.uppercase().ifBlank { "-" }, tone = BadgeTone.Info)
                    Text(r.ports, fontSize = 15.sp, fontWeight = FontWeight.Bold)
                    StatusBadge(
                        text = r.action.uppercase().ifBlank { "-" },
                        tone = if (allow) BadgeTone.Success else BadgeTone.Danger,
                    )
                    if (r.auto) StatusBadge(text = "自动规则", tone = BadgeTone.Neutral)
                }
                Spacer(Modifier.size(4.dp))
                Text(
                    "来源：${r.source.ifBlank { "全部" }}  ·  方向：${if (r.direction.lowercase() == "out") "出站" else "入站"}",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                if (r.remark.isNotBlank()) {
                    Text("备注：${r.remark}", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            Spacer(Modifier.width(8.dp))
            ActionChip(text = "删除", danger = true, enabled = !busy, onClick = onDelete)
        }
    }
}
