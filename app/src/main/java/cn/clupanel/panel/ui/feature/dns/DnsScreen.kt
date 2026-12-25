@file:OptIn(ExperimentalMaterial3Api::class)

package cn.clupanel.panel.ui.feature.dns

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.DnsAccount
import cn.clupanel.panel.data.api.DnsLog
import cn.clupanel.panel.data.api.DnsRecord
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme

@Composable
fun DnsScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: DnsViewModel = screenViewModel("dns-" + server.host) { DnsViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    var manageOpen by remember { mutableStateOf(false) }
    var detailRecord by remember { mutableStateOf<DnsRecord?>(null) }
    var deleteRecordTarget by remember { mutableStateOf<DnsRecord?>(null) }
    var deleteAccountTarget by remember { mutableStateOf<DnsAccount?>(null) }

    PageScaffold(
        title = "域名解析",
        subtitle = "多云 DNS 记录与解析留痕",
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
                options = listOf("解析记录", "解析日志"),
                selectedIndex = ui.tab,
                onSelect = { vm.selectTab(it) },
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 6.dp),
            )
            if (ui.tab == 0) {
                RecordsTab(
                    ui = ui,
                    vm = vm,
                    onManageAccounts = { manageOpen = true },
                    onOpenDetail = { detailRecord = it },
                )
            } else {
                LogsTab(ui = ui, vm = vm)
            }
        }
    }

    // ---- 添加 / 编辑账户弹窗 ----
    if (ui.accountDialogOpen) {
        AccountFormDialog(ui = ui, vm = vm)
    }

    // ---- 账户管理弹窗 ----
    if (manageOpen) {
        AlertDialog(
            onDismissRequest = { if (!ui.accountDeleteBusy) manageOpen = false },
            title = { Text("解析账户管理", fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    if (ui.accounts.isEmpty()) {
                        Text("暂无解析账户", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    ui.accounts.forEach { acc ->
                        Surface(
                            shape = RoundedCornerShape(10.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f),
                        ) {
                            Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                                Text(acc.name.ifBlank { acc.provider }, fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
                                Text(
                                    providerDisplayName(ui, acc.provider),
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                    ActionChip(text = "编辑", onClick = {
                                        manageOpen = false
                                        vm.openEditAccount(acc)
                                    }, enabled = !ui.accountDeleteBusy)
                                    ActionChip(
                                        text = "测试",
                                        onClick = { vm.testSavedAccount(acc) },
                                        busy = ui.savedTestAccountId == acc.id,
                                        enabled = ui.savedTestAccountId == null,
                                    )
                                    ActionChip(
                                        text = "删除",
                                        onClick = { deleteAccountTarget = acc },
                                        danger = true,
                                        enabled = !ui.accountDeleteBusy,
                                    )
                                }
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { if (!ui.accountDeleteBusy) manageOpen = false }, enabled = !ui.accountDeleteBusy) {
                    Text("关闭")
                }
            },
        )
    }

    deleteAccountTarget?.let { target ->
        ConfirmDialog(
            title = "删除解析账户",
            message = "确定删除账户「${target.name}」吗？\n仅从面板移除凭据，不会删除云服务商上的解析记录。",
            confirmText = "删除",
            danger = true,
            busy = ui.accountDeleteBusy,
            onConfirm = {
                vm.deleteAccount(target) {
                    deleteAccountTarget = null
                    manageOpen = false
                }
            },
            onDismiss = { if (!ui.accountDeleteBusy) deleteAccountTarget = null },
        )
    }

    // ---- 记录详情弹窗 ----
    detailRecord?.let { rec ->
        AlertDialog(
            onDismissRequest = { detailRecord = null },
            title = { Text("解析记录详情", fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                SelectionContainer {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            StatusBadge(rec.type, BadgeTone.Info)
                            if (rec.line.isNotBlank()) {
                                Spacer(Modifier.width(8.dp))
                                StatusBadge(rec.line, BadgeTone.Neutral)
                            }
                        }
                        InfoRow("完整域名", rec.name)
                        Text("记录值", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.6f),
                        ) {
                            Text(
                                rec.value,
                                modifier = Modifier.fillMaxWidth().padding(10.dp),
                                fontSize = 13.sp,
                                fontFamily = FontFamily.Monospace,
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                        }
                        InfoRow("TTL", "${rec.ttl} 秒")
                        if (rec.line.isNotBlank()) InfoRow("解析线路", rec.line)
                        InfoRow("记录 ID", rec.id.ifBlank { "-" })
                    }
                }
            },
            confirmButton = {
                Row(horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    if (!ui.isViewer) {
                        TextButton(onClick = {
                            detailRecord = null
                            deleteRecordTarget = rec
                        }) {
                            Text("删除", color = CluTheme.semantic.danger)
                        }
                        TextButton(onClick = {
                            detailRecord = null
                            vm.openEditRecord(rec)
                        }) {
                            Text("编辑")
                        }
                    }
                    TextButton(onClick = { detailRecord = null }) { Text("关闭") }
                }
            },
        )
    }

    // ---- 新增 / 编辑记录弹窗 ----
    if (ui.recordDialogOpen) {
        val types = vm.recordTypeOptions()
        val placeholder = when (ui.recType) {
            "A" -> "IPv4 地址，如 1.2.3.4"
            "AAAA" -> "IPv6 地址，如 2001:db8::1"
            "CNAME" -> "目标域名，如 target.example.com"
            "TXT" -> "文本内容"
            "MX" -> "邮件服务器域名，如 mail.example.com"
            else -> "记录值"
        }
        FormDialog(
            title = if (ui.editingRecord == null) "新增解析记录" else "编辑解析记录",
            onDismiss = { vm.closeRecordDialog() },
            onConfirm = { vm.submitRecord() },
            busy = ui.recBusy,
            confirmEnabled = !ui.recBusy,
            errorText = ui.recError,
        ) {
            Text(
                "所属域名：${ui.selectedZone}（主机记录无需包含主域名）",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            LabeledField(
                value = ui.recSub,
                onValueChange = { vm.onRecSub(it) },
                label = "主机记录 (sub)",
                placeholder = "如 www，根域名填 @",
                supportingText = "留空或 @ 表示根域名本身（无需重复 .${ui.selectedZone}）",
            )
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text("记录类型", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    types.forEach { t ->
                        SelectableChip(text = t, selected = ui.recType == t, onClick = { vm.onRecType(t) })
                    }
                }
            }
            LabeledField(
                value = ui.recValue,
                onValueChange = { vm.onRecValue(it) },
                label = "记录值",
                placeholder = placeholder,
            )
            LabeledField(
                value = ui.recTtl,
                onValueChange = { vm.onRecTtl(it) },
                label = "TTL（秒）",
                keyboardType = KeyboardType.Number,
            )
            if (ui.recType == "MX") {
                LabeledField(
                    value = ui.recPriority,
                    onValueChange = { vm.onRecPriority(it) },
                    label = "MX 优先级",
                    keyboardType = KeyboardType.Number,
                    supportingText = "数值越小优先级越高，默认 10",
                )
            }
        }
    }

    deleteRecordTarget?.let { target ->
        ConfirmDialog(
            title = "删除解析记录",
            message = "确定删除「${target.name}」(${target.type}) 这条解析记录吗？删除后立即生效，请谨慎操作。",
            confirmText = "删除",
            danger = true,
            busy = ui.recordDeleting,
            onConfirm = { vm.deleteRecord(target) { deleteRecordTarget = null } },
            onDismiss = { if (!ui.recordDeleting) deleteRecordTarget = null },
        )
    }
}

@Composable
private fun ColumnScope.RecordsTab(
    ui: DnsUiState,
    vm: DnsViewModel,
    onManageAccounts: () -> Unit,
    onOpenDetail: (DnsRecord) -> Unit,
) {
    when {
        ui.accounts.isEmpty() && ui.loadingAccounts -> {
            BoxLoading(Modifier.weight(1f))
        }
        ui.accounts.isEmpty() && ui.accountsError != null -> {
            ErrorView(
                message = ui.accountsError ?: "加载解析账户失败",
                onRetry = { vm.refresh() },
                modifier = Modifier.weight(1f),
            )
        }
        ui.accounts.isEmpty() -> {
            EmptyView(
                title = "还没有 DNS 解析账户",
                subtitle = "添加阿里云、腾讯云、Cloudflare 等 DNS 服务商账户后，即可在手机上管理域名解析",
                actionText = if (!ui.isViewer) "添加解析账户" else null,
                onAction = if (!ui.isViewer) ({ vm.openAddAccount() }) else null,
                modifier = Modifier.weight(1f),
            )
        }
        else -> {
            // 账户横向芯片行
            Row(
                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 14.dp, vertical = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                ui.accounts.forEach { acc ->
                    SelectableChip(
                        text = acc.name.ifBlank { acc.provider },
                        selected = ui.selectedAccountId == acc.id,
                        onClick = { vm.selectAccount(acc.id) },
                    )
                }
                if (!ui.isViewer) {
                    ActionChip(text = "+ 添加账户", onClick = { vm.openAddAccount() }, primary = true)
                    ActionChip(text = "管理", onClick = onManageAccounts)
                }
            }

            ui.accountsError?.let { err ->
                ErrorBanner(err, modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp))
            }

            val account = ui.selectedAccount
            if (account != null) {
                Spacer(Modifier.height(4.dp))
                Text(
                    providerDisplayName(ui, account.provider) + (if (ui.zones.isNotEmpty()) " · ${ui.zones.size} 个域名" else ""),
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(horizontal = 14.dp),
                )
            }

            // 域名（Zone）横向芯片行
            when {
                ui.zonesLoading && ui.zones.isEmpty() -> {
                    LinearProgressIndicator(Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 6.dp))
                }
                else -> {
                    Row(
                        Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 14.dp, vertical = 6.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("域名:", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        ui.zones.forEach { z ->
                            SelectableChip(
                                text = z.name,
                                selected = ui.selectedZone == z.name,
                                onClick = { vm.selectZone(z.name) },
                            )
                        }
                        if (ui.zones.isNotEmpty()) {
                            ActionChip(text = "刷新列表", onClick = { vm.refresh() }, enabled = !ui.refreshing)
                        }
                    }
                }
            }

            ui.zonesError?.let { err ->
                ErrorBanner(
                    message = err,
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp),
                )
                Row(Modifier.padding(horizontal = 14.dp)) {
                    ActionChip(text = "重试加载域名", onClick = { ui.selectedAccountId?.let { vm.loadZones(it, true) } })
                }
            }

            if (ui.selectedZone.isNotBlank() || ui.zones.isNotEmpty()) {
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 2.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    SearchBar(
                        value = ui.recordSearch,
                        onValueChange = { vm.onRecordSearch(it) },
                        placeholder = "搜索主机记录 / 记录值",
                        modifier = Modifier.weight(1f),
                    )
                }
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        text = if (ui.recordsLoading) "正在刷新记录..." else "共 ${filteredRecords(ui).size} 条记录",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.weight(1f),
                    )
                    if (!ui.isViewer) {
                        ActionChip(
                            text = "+ 新增记录",
                            onClick = { vm.openCreateRecord() },
                            primary = true,
                            enabled = ui.selectedZone.isNotBlank(),
                        )
                    }
                }
            }
            if (ui.recordsLoading && ui.records.isNotEmpty()) {
                LinearProgressIndicator(Modifier.fillMaxWidth().height(2.dp))
            }

            LazyColumn(
                modifier = Modifier.fillMaxWidth().weight(1f),
                contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 6.dp, bottom = 24.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                when {
                    ui.records.isEmpty() && ui.recordsLoading -> item("rec-loading") {
                        LoadingBox(Modifier.height(200.dp), text = "正在加载解析记录...")
                    }
                    ui.records.isEmpty() && ui.recordsError != null -> item("rec-error") {
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            ErrorBanner(ui.recordsError)
                            ActionChip(text = "重试", onClick = { vm.loadRecords(true) }, primary = true)
                        }
                    }
                    ui.selectedZone.isBlank() && !ui.zonesLoading -> item("no-zone") {
                        EmptyView(
                            title = "未获取到可管理的域名",
                            subtitle = ui.zonesError ?: "请检查账户 API 权限或点击右上角刷新重试",
                        )
                    }
                    ui.records.isEmpty() -> item("rec-empty") {
                        EmptyView(
                            title = "该域名下暂无解析记录",
                            subtitle = if (ui.isViewer) "当前账户暂无记录" else "点击下方按钮添加第一条解析记录",
                            actionText = if (!ui.isViewer) "新增记录" else null,
                            onAction = if (!ui.isViewer) ({ vm.openCreateRecord() }) else null,
                        )
                    }
                    else -> {
                        val list = filteredRecords(ui)
                        if (list.isEmpty()) {
                            item("search-empty") {
                                EmptyView(title = "未找到匹配的记录", subtitle = "换个关键词试试，或清空搜索条件")
                            }
                        }
                        itemsIndexed(list, key = { idx, item -> "${item.id}-$idx" }) { _, rec ->
                            RecordCard(rec = rec, onClick = { onOpenDetail(rec) })
                        }
                    }
                }
            }
        }
    }
}

private fun filteredRecords(ui: DnsUiState): List<DnsRecord> {
    val kw = ui.recordSearch.trim()
    if (kw.isEmpty()) return ui.records
    return ui.records.filter {
        it.name.contains(kw, ignoreCase = true) ||
            it.value.contains(kw, ignoreCase = true) ||
            it.type.contains(kw, ignoreCase = true) ||
            it.line.contains(kw, ignoreCase = true)
    }
}

@Composable
private fun RecordCard(rec: DnsRecord, onClick: () -> Unit) {
    PanelCard(onClick = onClick, contentPadding = 12.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            StatusBadge(rec.type, BadgeTone.Info)
            Spacer(Modifier.width(8.dp))
            Text(
                rec.name,
                fontWeight = FontWeight.SemiBold,
                fontSize = 14.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            if (rec.line.isNotBlank()) {
                Spacer(Modifier.width(6.dp))
                StatusBadge(rec.line, BadgeTone.Neutral)
            }
        }
        Spacer(Modifier.height(6.dp))
        Text(
            rec.value,
            fontSize = 13.sp,
            fontFamily = FontFamily.Monospace,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Spacer(Modifier.height(4.dp))
        Text(
            "TTL ${rec.ttl} · 点击查看详情",
            fontSize = 11.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.8f),
        )
    }
}

@Composable
private fun ColumnScope.LogsTab(ui: DnsUiState, vm: DnsViewModel) {
    val stats = ui.logStats
    PanelCard(modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp), contentPadding = 12.dp) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceAround) {
            StatItem("成功", stats?.success, CluTheme.semantic.success)
            StatItem("失败", stats?.failed, CluTheme.semantic.danger)
            StatItem("跳过", stats?.skipped, MaterialTheme.colorScheme.onSurfaceVariant)
            StatItem("总计", stats?.total, MaterialTheme.colorScheme.onSurface)
        }
    }

    Row(
        Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 14.dp, vertical = 6.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        listOf("" to "全部", "success" to "成功", "failed" to "失败", "skipped" to "跳过").forEach { (value, label) ->
            SelectableChip(text = label, selected = ui.logsStatus == value, onClick = { vm.setLogsStatus(value) })
        }
    }

    ui.logsError?.let { ErrorBanner(it, modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp)) }

    LazyColumn(
        modifier = Modifier.fillMaxWidth().weight(1f),
        contentPadding = PaddingValues(start = 14.dp, end = 14.dp, bottom = 8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        when {
            ui.logs.isEmpty() && ui.logsLoading -> item("logs-loading") {
                LoadingBox(Modifier.height(240.dp), text = "正在加载解析日志...")
            }
            ui.logs.isEmpty() -> item("logs-empty") {
                EmptyView(title = "暂无解析日志", subtitle = "手动解析、网站自动解析等操作会记录在这里")
            }
            else -> itemsIndexed(ui.logs, key = { idx, item -> "${item.id}-$idx" }) { _, log ->
                LogCard(log)
            }
        }
    }

    Surface(color = MaterialTheme.colorScheme.surface, tonalElevation = 2.dp) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ActionChip(
                text = "上一页",
                onClick = { vm.logsPrevPage() },
                enabled = !ui.logsLoading && ui.logsOffset > 0,
            )
            Column(Modifier.weight(1f), horizontalAlignment = Alignment.CenterHorizontally) {
                val curPage = if (ui.logsLimit > 0) (ui.logsOffset / ui.logsLimit) + 1 else 1
                val totalPage = if (ui.logsLimit > 0) maxOf(curPage, ((ui.logsTotal + ui.logsLimit - 1) / ui.logsLimit).toInt()) else curPage
                if (ui.logsLoading) {
                    CircularProgressIndicator(Modifier.height(14.dp).width(14.dp), strokeWidth = 2.dp)
                } else {
                    Text(
                        "第 $curPage / $totalPage 页 · 共 ${ui.logsTotal} 条",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            ActionChip(
                text = "下一页",
                onClick = { vm.logsNextPage() },
                enabled = !ui.logsLoading && ui.logsOffset + ui.logsLimit < ui.logsTotal,
            )
        }
    }
}

@Composable
private fun StatItem(label: String, value: Long?, color: androidx.compose.ui.graphics.Color) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Text(value?.toString() ?: "-", fontSize = 17.sp, fontWeight = FontWeight.Bold, color = color)
        Text(label, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun LogCard(log: DnsLog) {
    val (statusText, tone) = when (log.status) {
        "success" -> "成功" to BadgeTone.Success
        "failed" -> "失败" to BadgeTone.Danger
        "skipped" -> "跳过" to BadgeTone.Warning
        else -> (log.status.ifBlank { "未知" }) to BadgeTone.Neutral
    }
    val actionText = when (log.action) {
        "create" -> "新增"
        "update" -> "修改"
        "delete" -> "删除"
        "skip" -> "跳过"
        "set_ttl" -> "改TTL"
        else -> log.action.ifBlank { "操作" }
    }
    PanelCard(contentPadding = 12.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            StatusBadge(statusText, tone)
            Spacer(Modifier.width(6.dp))
            if (log.record_type.isNotBlank()) {
                StatusBadge(log.record_type, BadgeTone.Info)
                Spacer(Modifier.width(6.dp))
            }
            Text(
                "${actionText}${if (log.provider.isNotBlank()) " · ${log.provider}" else ""}",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.weight(1f),
            )
            Text(fmtTime(log.created_at), fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Spacer(Modifier.height(6.dp))
        Text(log.domain.ifBlank { "（无域名）" }, fontWeight = FontWeight.Medium, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        if (log.value.isNotBlank()) {
            Text("值：${log.value}", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        if (log.message.isNotBlank()) {
            Text(
                log.message,
                fontSize = 12.sp,
                color = if (log.status == "failed") CluTheme.semantic.danger else MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (log.site.isNotBlank()) {
            Text("来源站点：${log.site}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun AccountFormDialog(ui: DnsUiState, vm: DnsViewModel) {
    val editing = ui.editingAccount != null
    val supported = ui.providers.filter { it.supported }
    val spec = ui.providers.firstOrNull { it.id == ui.accProvider }
    FormDialog(
        title = if (editing) "编辑 DNS 账户" else "添加 DNS 账户",
        onDismiss = { vm.closeAccountDialog() },
        onConfirm = { vm.submitAccount() },
        busy = ui.accBusy,
        confirmEnabled = !ui.accTesting,
        errorText = ui.accError,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text("服务商", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (editing) {
                Text(
                    providerDisplayName(ui, ui.accProvider),
                    fontSize = 14.sp,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.primary,
                )
            } else {
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    if (supported.isEmpty()) {
                        Text("正在加载支持的服务商...", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    supported.forEach { p ->
                        SelectableChip(text = p.name, selected = ui.accProvider == p.id, onClick = { vm.onAccProvider(p.id) })
                    }
                }
            }
        }
        LabeledField(
            value = ui.accName,
            onValueChange = { vm.onAccName(it) },
            label = "备注名称",
            placeholder = "如：公司主域名账号",
        )
        if (!editing && spec?.doc?.isNotBlank() == true) {
            Text(spec.doc, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        spec?.fields?.forEach { f ->
            LabeledField(
                value = ui.accFields[f.key].orEmpty(),
                onValueChange = { vm.onAccField(f.key, it) },
                label = f.label + (if (f.required && !editing) " *" else ""),
                placeholder = f.placeholder.ifBlank { if (editing) "留空则保持原凭据不变" else null },
                supportingText = if (editing) "敏感凭据不回传，未填写字段保持原值" else null,
                isPassword = f.secret,
            )
        }
        Spacer(Modifier.height(2.dp))
        ActionChip(
            text = "测试连接",
            onClick = { vm.testAccountDialog() },
            busy = ui.accTesting,
            enabled = !ui.accBusy,
        )
        ui.accTestResult?.let { msg ->
            Text(msg, fontSize = 12.sp, color = CluTheme.semantic.success, lineHeight = 17.sp)
        }
    }
}

@Composable
private fun SelectableChip(text: String, selected: Boolean, onClick: () -> Unit) {
    Surface(
        onClick = onClick,
        shape = RoundedCornerShape(9.dp),
        color = if (selected) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant),
    ) {
        Text(
            text,
            modifier = Modifier.padding(horizontal = 11.dp, vertical = 6.dp),
            fontSize = 12.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            color = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun BoxLoading(modifier: Modifier = Modifier) {
    LoadingBox(modifier = modifier, text = "正在加载解析账户...")
}

private fun providerDisplayName(ui: DnsUiState, providerId: String): String =
    ui.providers.firstOrNull { it.id == providerId }?.name ?: providerId
