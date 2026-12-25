package cn.clupanel.panel.ui.feature.cloudsg

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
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
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.CloudSgGroup
import cn.clupanel.panel.data.api.CloudSgRule
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.theme.CluTheme
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private fun fmtCheckedAt(ts: Long): String {
    if (ts <= 0L) return "-"
    return runCatching {
        Instant.ofEpochSecond(ts).atZone(ZoneId.systemDefault())
            .format(DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss"))
    }.getOrDefault("-")
}

@Composable
fun CloudSgScreen(server: ServerInfo, onBack: () -> Unit) {
    val vm: CloudSgViewModel = screenViewModel(key = "cloudsg-${server.host}") { CloudSgViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    var nodeInput by remember { mutableStateOf(ui.node) }
    var deleteTarget by remember { mutableStateOf<CloudSgRule?>(null) }

    PageScaffold(
        title = "云安全组",
        subtitle = "云厂商入站规则托管",
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { vm.refreshFromCloud() }, enabled = !ui.cloudBusy) {
                if (ui.cloudBusy) {
                    CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                } else {
                    Icon(Icons.Outlined.Refresh, contentDescription = "从云厂商刷新")
                }
            }
        },
    ) { pad ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(pad),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            item {
                PanelCard {
                    Text("目标节点", fontSize = 15.sp, fontWeight = FontWeight.Bold)
                    Spacer(Modifier.height(4.dp))
                    Text(
                        "默认查询本机（面板所在节点）的云侧入站规则；查看其他托管节点可输入数字节点 ID。",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(8.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        LabeledField(
                            value = nodeInput,
                            onValueChange = { nodeInput = it.filter { c -> c.isDigit() } },
                            label = "节点 ID（留空为本机）",
                            placeholder = "0 或留空为本机",
                            keyboardType = KeyboardType.Number,
                            modifier = Modifier.weight(1f),
                        )
                        Spacer(Modifier.width(8.dp))
                        ActionChip(text = "切换", onClick = { vm.switchNode(nodeInput) }, enabled = !ui.cloudBusy)
                    }
                    Spacer(Modifier.height(8.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            "当前查询：" + if (ui.node.isBlank() || ui.node == "0") "本机节点" else "节点 ${ui.node}",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.weight(1f),
                        )
                        ActionChip(
                            text = "从云厂商刷新",
                            primary = true,
                            busy = ui.cloudBusy,
                            onClick = { vm.refreshFromCloud() },
                        )
                    }
                }
            }

            if (!ui.error.isNullOrBlank()) {
                item { ErrorBanner(ui.error.orEmpty()) }
            }

            val res = ui.result
            when {
                ui.loading && res == null -> item {
                    LoadingBox(modifier = Modifier.height(220.dp), text = "正在查询云安全组…")
                }
                res != null && (!res.supported || !res.configured) -> {
                    item {
                        PanelCard {
                            Text("云安全组托管状态", fontSize = 15.sp, fontWeight = FontWeight.Bold)
                            Spacer(Modifier.height(8.dp))
                            InfoRow("云厂商是否支持托管", if (res.supported) "支持" else "未识别 / 不支持")
                            InfoRow("云凭据是否已配置", if (res.configured) "已配置" else "未配置")
                            InfoRow("地域 / 实例", "${res.region.ifBlank { "-" }} / ${res.instance_id.ifBlank { "-" }}")
                        }
                    }
                    if (!res.error.isNullOrBlank()) {
                        item { ErrorBanner(res.error) }
                    }
                    item {
                        EmptyView(
                            title = if (!res.configured) "当前未配置云安全组凭据" else "当前环境暂不支持云安全组托管",
                            subtitle = "请在 Web 端仪表盘「流量包详情 → 配置」中配置云厂商密钥（AK/SK），保存后点击此处重新检查。",
                            actionText = "重新检查",
                            onAction = { vm.refreshFromCloud() },
                        )
                    }
                }
                res != null -> {
                    item {
                        PanelCard {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Column(Modifier.weight(1f)) {
                                    Text(
                                        res.provider_label.ifBlank { "云安全组" },
                                        fontSize = 15.sp,
                                        fontWeight = FontWeight.Bold,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    Text("云侧入站规则（API 实时托管）", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                if (res.provider.isNotBlank()) {
                                    StatusBadge(res.provider.uppercase(), BadgeTone.Info)
                                }
                            }
                            Spacer(Modifier.height(8.dp))
                            InfoRow("地域 Region", res.region.ifBlank { "-" })
                            InfoRow("实例 ID", res.instance_id.ifBlank { "-" })
                            InfoRow("检查时间", fmtCheckedAt(res.checked_at))
                        }
                    }
                    if (!res.error.isNullOrBlank()) {
                        item { ErrorBanner(res.error) }
                    }
                    if (res.groups.isEmpty()) {
                        item {
                            EmptyView(
                                title = "暂无安全组或规则为空",
                                subtitle = res.error.ifBlank { "当前实例下未查询到可托管的安全组" },
                                actionText = "从云厂商刷新",
                                onAction = { vm.refreshFromCloud() },
                            )
                        }
                    } else {
                        res.groups.forEach { group ->
                            item {
                                GroupHeaderCard(
                                    group = group,
                                    canWrite = ui.canWrite,
                                    onAdd = { vm.openAdd(group) },
                                )
                            }
                            itemsIndexed(group.rules, key = { idx, r -> "${group.id}-${r.ref.hashCode()}-$idx" }) { _, rule ->
                                RuleCard(
                                    rule = rule,
                                    canWrite = ui.canWrite,
                                    busy = ui.deleteBusy,
                                    onDelete = { deleteTarget = rule },
                                )
                            }
                        }
                    }
                }
            }
        }
    }

    if (ui.addOpen) {
        val form = ui.addForm
        val isAliyun = ui.result?.provider == "aliyun"
        FormDialog(
            title = "添加规则 - ${form.group?.name.orEmpty()}",
            onDismiss = { vm.closeAdd() },
            onConfirm = { vm.submitAdd() },
            confirmText = "添加",
            busy = ui.addBusy,
            errorText = form.error,
        ) {
            Text("协议", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            SegmentedTabs(
                options = listOf("TCP", "UDP", "ICMP", "ALL"),
                selectedIndex = listOf("tcp", "udp", "icmp", "all").indexOf(form.protocol).coerceAtLeast(0),
                onSelect = { idx ->
                    val p = listOf("tcp", "udp", "icmp", "all")[idx]
                    vm.updateAddForm { it.copy(protocol = p, port = if (p == "all") "ALL" else it.port) }
                },
            )
            LabeledField(
                value = form.port,
                onValueChange = { v -> vm.updateAddForm { it.copy(port = v) } },
                label = "端口（String，如 80 或 80-90）",
                placeholder = "如 80、80-90、ALL",
                supportingText = "支持单端口、区间（80-90）、多端口（80,110）或 ALL",
            )
            LabeledField(
                value = form.source,
                onValueChange = { v -> vm.updateAddForm { it.copy(source = v) } },
                label = "来源 CIDR",
                placeholder = "0.0.0.0/0",
                supportingText = "仅允许特定来源访问建议填写如 1.2.3.4/32",
            )
            if (form.source.trim() == "0.0.0.0/0" || form.source.trim() == "::/0") {
                Text(
                    "风险提示：0.0.0.0/0 将向全网开放该端口，请确认非 SSH 等敏感管理端口，或改为指定 IP。",
                    fontSize = 11.sp,
                    color = CluTheme.semantic.warning,
                    lineHeight = 16.sp,
                )
            }
            LabeledField(
                value = form.description,
                onValueChange = { v -> vm.updateAddForm { it.copy(description = v) } },
                label = "描述备注（可空）",
                placeholder = "例如：Web HTTPS 服务",
            )
            if (isAliyun) {
                Text(
                    "阿里云轻量提示：不支持 ALL 协议（请分别添加 TCP/UDP）；ICMP 端口由后端固定处理。",
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }

    val target = deleteTarget
    if (target != null) {
        ConfirmDialog(
            title = "删除云安全组规则？",
            message = "即将删除 ${target.protocol.uppercase()} 端口 ${target.port}（来源 ${target.source.ifBlank { "-" }}）规则。删除后立即作用于云实例入站策略，若误删 SSH（22）等管理端口可能导致服务器失联，请谨慎确认。",
            confirmText = "确认删除",
            danger = true,
            busy = ui.deleteBusy,
            onConfirm = {
                if (!ui.deleteBusy) {
                    deleteTarget = null
                    vm.deleteRule(target.ref)
                }
            },
            onDismiss = { if (!ui.deleteBusy) deleteTarget = null },
        )
    }
}

@Composable
private fun GroupHeaderCard(group: CloudSgGroup, canWrite: Boolean, onAdd: () -> Unit) {
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(group.name.ifBlank { "安全组" }, fontSize = 14.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text("ID: ${group.id}", fontSize = 11.sp, fontFamily = FontFamily.Monospace, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Spacer(Modifier.width(8.dp))
            StatusBadge("${group.rules.size} 条", BadgeTone.Neutral)
            if (canWrite) {
                Spacer(Modifier.width(8.dp))
                ActionChip(text = "添加规则", primary = true, onClick = onAdd)
            }
        }
    }
}

@Composable
private fun RuleCard(rule: CloudSgRule, canWrite: Boolean, busy: Boolean, onDelete: () -> Unit) {
    val (actionText, actionTone) = when (rule.action.lowercase()) {
        "accept", "allow" -> "允许" to BadgeTone.Success
        "drop", "deny", "reject" -> "拒绝" to BadgeTone.Danger
        else -> rule.action.ifBlank { "入站" } to BadgeTone.Neutral
    }
    PanelCard(contentPadding = 12.dp) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            StatusBadge(rule.protocol.uppercase().ifBlank { "-" }, BadgeTone.Info)
            Text(rule.port, fontSize = 14.sp, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
            StatusBadge(actionText, actionTone)
            if (canWrite) {
                Spacer(Modifier.width(4.dp))
                ActionChip(text = "删除", danger = true, enabled = !busy, onClick = onDelete)
            }
        }
        Spacer(Modifier.height(6.dp))
        InfoRow("来源 CIDR", rule.source.ifBlank { "-" })
        if (rule.ethertype.isNotBlank()) {
            Spacer(Modifier.height(2.dp))
            InfoRow("地址类型", rule.ethertype)
        }
        if (rule.description.isNotBlank()) {
            Spacer(Modifier.height(4.dp))
            Text(rule.description, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 3, overflow = TextOverflow.Ellipsis)
        }
    }
}
