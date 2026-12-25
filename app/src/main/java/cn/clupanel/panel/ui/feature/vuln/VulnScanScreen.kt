package cn.clupanel.panel.ui.feature.vuln

import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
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
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.VulnFinding
import cn.clupanel.panel.data.api.VulnScan
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.theme.CluTheme
import java.util.Locale

private fun sevLabel(sev: String): String = when (sev) {
    "high" -> "高危"
    "medium" -> "中危"
    "low" -> "低危"
    else -> sev.ifBlank { "未知" }
}

private fun sevTone(sev: String): BadgeTone = when (sev) {
    "high" -> BadgeTone.Danger
    "medium" -> BadgeTone.Warning
    "low" -> BadgeTone.Info
    else -> BadgeTone.Neutral
}

private fun scanStatusLabel(st: String): String = when (st) {
    "running" -> "扫描中"
    "done" -> "已完成"
    "failed" -> "失败"
    "none", "" -> "未扫描"
    else -> st
}

private fun scanStatusTone(st: String): BadgeTone = when (st) {
    "running" -> BadgeTone.Info
    "done" -> BadgeTone.Success
    "failed" -> BadgeTone.Danger
    else -> BadgeTone.Neutral
}

private fun kindLabel(kind: String): String = when (kind) {
    "system_pkg" -> "系统包"
    "docker_image" -> "Docker 镜像"
    "runtime" -> "运行时"
    "app" -> "应用"
    "kernel" -> "内核"
    "service" -> "服务"
    "library" -> "库"
    "panel" -> "面板"
    else -> kind.ifBlank { "-" }
}

@Composable
fun VulnScanScreen(server: ServerInfo, onBack: () -> Unit) {
    val vm: VulnScanViewModel = screenViewModel(key = "vulnscan-${server.host}") { VulnScanViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    var runConfirm by remember { mutableStateOf(false) }

    PageScaffold(
        title = "安全盘点",
        subtitle = "组件漏洞扫描与风险盘点",
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
            if (ui.canWrite && !ui.isRunning) {
                ActionChip(
                    text = if (ui.runBusy) "发起中" else "发起扫描",
                    primary = true,
                    busy = ui.runBusy,
                    enabled = ui.canWrite,
                    onClick = { runConfirm = true },
                    modifier = Modifier.padding(end = 10.dp),
                )
            }
        },
    ) { pad ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(pad),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            item { OverviewCard(ui) }

            if (ui.isRunning) {
                item {
                    PanelCard {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("正在后台扫描", fontSize = 14.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                            StatusBadge("扫描中", BadgeTone.Info)
                        }
                        Spacer(Modifier.height(10.dp))
                        LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                        Spacer(Modifier.height(8.dp))
                        Text(
                            ui.status?.step?.ifBlank { "正在初始化扫描任务…" } ?: "正在初始化扫描任务…",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }

            if (!ui.error.isNullOrBlank()) {
                item { ErrorBanner(ui.error.orEmpty()) }
            }

            item {
                SegmentedTabs(
                    options = listOf("漏洞列表", "扫描历史"),
                    selectedIndex = ui.tab,
                    onSelect = { vm.setTab(it) },
                )
            }

            if (ui.tab == 0) {
                item {
                    SegmentedTabs(
                        options = listOf("全部", "高危", "中危", "低危"),
                        selectedIndex = ui.severityTab,
                        onSelect = { vm.setSeverityTab(it) },
                    )
                }
                item {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Switch(checked = ui.showIgnored, onCheckedChange = { vm.setShowIgnored(it) })
                        Spacer(Modifier.width(6.dp))
                        Text("显示已忽略", fontSize = 13.sp)
                        Spacer(Modifier.weight(1f))
                        if (ui.selectedScanId != null) {
                            ActionChip(text = "历史 #${ui.selectedScanId} ×", onClick = { vm.clearSelectedScan() })
                        }
                    }
                }
                item {
                    SearchBar(value = ui.query, onValueChange = { vm.setQuery(it) }, placeholder = "搜索组件 / CVE / 标题")
                }

                val q = ui.query.trim().lowercase(Locale.ROOT)
                val filtered = ui.findings.filter {
                    q.isEmpty() || it.component.lowercase(Locale.ROOT).contains(q) ||
                        it.cve_ids.lowercase(Locale.ROOT).contains(q) ||
                        it.title.lowercase(Locale.ROOT).contains(q)
                }

                when {
                    ui.loading || (ui.findingsLoading && ui.findings.isEmpty()) -> item {
                        Box(Modifier.height(200.dp), contentAlignment = Alignment.Center) {
                            LoadingBox(Modifier.height(200.dp), text = "正在加载漏洞列表…")
                        }
                    }
                    filtered.isEmpty() -> item {
                        EmptyView(
                            title = if (ui.summary?.scan == null) "尚未进行漏洞扫描" else "暂无匹配的漏洞发现",
                            subtitle = if (ui.canWrite) "可点击右上角「发起扫描」盘点服务器组件" else "当前筛选条件下没有漏洞记录",
                        )
                    }
                    else -> itemsIndexed(filtered, key = { idx, it -> "${it.id}-$idx" }) { _, f ->
                        FindingCard(
                            f = f,
                            canWrite = ui.canWrite,
                            busy = ui.ignoringIds.contains(f.id),
                            onClick = { vm.setDetail(f) },
                            onToggleIgnore = { vm.toggleIgnore(f) },
                        )
                    }
                }
            } else {
                if (ui.history.isEmpty() && !ui.loading) {
                    item { EmptyView(title = "暂无扫描历史", subtitle = "完成一次漏洞扫描后将在此保留最近 20 次记录") }
                } else {
                    itemsIndexed(ui.history, key = { idx, it -> "${it.id}-$idx" }) { _, h ->
                        HistoryCard(h, onClick = { vm.viewHistoryScan(h) })
                    }
                }
            }
        }
    }

    if (runConfirm) {
        ConfirmDialog(
            title = "发起全量安全盘点？",
            message = "将盘点系统包、内核、OpenSSH、Docker 镜像及运行时等组件，并联网比对 OSV 漏洞库（若已配置 AI 还会执行 AI 分析补全）。后台扫描可能耗时数十秒至数分钟，期间可离开本页面。",
            confirmText = "开始扫描",
            onConfirm = {
                runConfirm = false
                vm.startScan()
            },
            onDismiss = { runConfirm = false },
        )
    }

    val detail = ui.detail
    if (detail != null) {
        FormDialog(
            title = detail.component,
            onDismiss = { vm.setDetail(null) },
            onConfirm = { vm.setDetail(null) },
            confirmText = "关闭",
        ) {
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                StatusBadge(sevLabel(detail.severity), sevTone(detail.severity))
                StatusBadge(if (detail.source == "ai") "AI 分析" else "OSV 匹配", BadgeTone.Info)
                if (detail.ignored) StatusBadge("已忽略", BadgeTone.Neutral)
            }
            SelectionContainer {
                Text(
                    "${detail.component}  ${detail.version}",
                    fontSize = 14.sp,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                )
            }
            InfoRow("类型 / 生态", "${kindLabel(detail.kind)} / ${detail.ecosystem.ifBlank { "-" }}")
            InfoRow("CVSS 评分", String.format(Locale.US, "%.1f", detail.cvss))
            if (detail.title.isNotBlank()) {
                Text(detail.title, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface)
            }
            Text("CVE 编号（点击复制）", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
            CodeBlock(detail.cve_ids.ifBlank { "（无 CVE 编号）" }, maxHeight = 110.dp)
            if (detail.fix.isNotBlank()) {
                Text("修复建议", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                CodeBlock(detail.fix, maxHeight = 170.dp)
            }
            if (detail.note.isNotBlank()) {
                Text("备注与利用条件", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                CodeBlock(detail.note, maxHeight = 150.dp)
            }
            if (ui.canWrite) {
                ActionChip(
                    text = if (detail.ignored) "恢复此漏洞" else "忽略此漏洞",
                    primary = detail.ignored,
                    danger = !detail.ignored,
                    busy = ui.ignoringIds.contains(detail.id),
                    onClick = { vm.toggleIgnore(detail) },
                )
            }
        }
    }
}

@Composable
private fun OverviewCard(ui: VulnScanUiState) {
    val sem = CluTheme.semantic
    val scan = ui.summary?.scan
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("最近一次扫描", fontSize = 15.sp, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
            StatusBadge(
                scanStatusLabel(scan?.status ?: ui.status?.status ?: "none"),
                scanStatusTone(scan?.status ?: ui.status?.status ?: "none"),
            )
        }
        Spacer(Modifier.height(8.dp))
        InfoRow("开始时间", fmtTime(scan?.started_at ?: ui.status?.started_at, "yyyy-MM-dd HH:mm"))
        if (!scan?.finished_at.isNullOrBlank()) {
            Spacer(Modifier.height(4.dp))
            InfoRow("完成时间", fmtTime(scan?.finished_at, "yyyy-MM-dd HH:mm"))
        }
        Spacer(Modifier.height(12.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            CountBlock("高危", scan?.high_count ?: 0, sem.danger, sem.dangerSoft, Modifier.weight(1f))
            CountBlock("中危", scan?.med_count ?: 0, sem.warning, sem.warningSoft, Modifier.weight(1f))
            CountBlock("低危", scan?.low_count ?: 0, sem.info, sem.infoSoft, Modifier.weight(1f))
        }
        Spacer(Modifier.height(10.dp))
        InfoRow("盘点组件总数", "${scan?.component_count ?: 0} 个")
        Spacer(Modifier.height(4.dp))
        InfoRow("已忽略漏洞", "${ui.summary?.ignored_count ?: 0} 项")
        Spacer(Modifier.height(10.dp))
        Row(
            modifier = Modifier.horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            val aiReady = ui.summary?.ai_ready == true
            StatusBadge(if (aiReady) "AI 辅助已就绪" else "AI 辅助未配置", if (aiReady) BadgeTone.Success else BadgeTone.Neutral)
            if (scan?.osv_attempted == true) {
                StatusBadge(if (scan.osv_ok) "OSV 数据源正常" else "OSV 数据源异常", if (scan.osv_ok) BadgeTone.Success else BadgeTone.Warning)
            }
        }
        if (!scan?.summary.isNullOrBlank() && scan?.status != "running") {
            Spacer(Modifier.height(8.dp))
            Text(
                scan?.summary.orEmpty(),
                fontSize = 12.sp,
                lineHeight = 18.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 6,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (scan?.status == "failed" && scan.error.isNotBlank()) {
            Spacer(Modifier.height(8.dp))
            ErrorBanner(scan.error)
        }
    }
}

@Composable
private fun CountBlock(label: String, count: Int, fg: androidx.compose.ui.graphics.Color, bg: androidx.compose.ui.graphics.Color, modifier: Modifier = Modifier) {
    Surface(modifier = modifier, shape = RoundedCornerShape(10.dp), color = bg) {
        Column(Modifier.padding(vertical = 10.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Text("$count", fontSize = 20.sp, fontWeight = FontWeight.Bold, color = fg)
            Text(label, fontSize = 12.sp, color = fg)
        }
    }
}

@Composable
private fun FindingCard(f: VulnFinding, canWrite: Boolean, busy: Boolean, onClick: () -> Unit, onToggleIgnore: () -> Unit) {
    PanelCard(onClick = onClick, contentPadding = 12.dp) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            StatusBadge(sevLabel(f.severity), sevTone(f.severity))
            StatusBadge(if (f.source == "ai") "AI" else "OSV", BadgeTone.Info)
            if (f.ignored) StatusBadge("已忽略", BadgeTone.Neutral)
            Spacer(Modifier.weight(1f))
            Text(
                "CVSS " + String.format(Locale.US, "%.1f", f.cvss),
                fontSize = 12.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = FontFamily.Monospace,
            )
        }
        Spacer(Modifier.height(6.dp))
        Text(
            "${f.component}  ${f.version}",
            fontSize = 14.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        val cves = f.cve_ids.split(",").map { it.trim() }.filter { it.isNotEmpty() }
        if (cves.isNotEmpty()) {
            Spacer(Modifier.height(6.dp))
            Row(
                modifier = Modifier.horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                cves.take(4).forEach { cve ->
                    Text(
                        cve,
                        fontSize = 10.sp,
                        fontFamily = FontFamily.Monospace,
                        color = MaterialTheme.colorScheme.primary,
                        modifier = Modifier
                            .background(MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f), RoundedCornerShape(4.dp))
                            .padding(horizontal = 5.dp, vertical = 2.dp),
                    )
                }
                if (cves.size > 4) {
                    Text("+${cves.size - 4}", fontSize = 10.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(vertical = 2.dp))
                }
            }
        }
        if (f.title.isNotBlank()) {
            Spacer(Modifier.height(6.dp))
            Text(f.title, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        if (canWrite) {
            Spacer(Modifier.height(8.dp))
            Row(horizontalArrangement = Arrangement.End, modifier = Modifier.fillMaxWidth()) {
                ActionChip(
                    text = if (f.ignored) "恢复" else "忽略",
                    danger = !f.ignored,
                    primary = f.ignored,
                    busy = busy,
                    onClick = onToggleIgnore,
                )
            }
        }
    }
}

@Composable
private fun HistoryCard(h: VulnScan, onClick: () -> Unit) {
    PanelCard(onClick = if (h.status == "done" && h.id > 0) onClick else null, contentPadding = 12.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("#${h.id}  " + fmtTime(h.started_at, "MM-dd HH:mm"), fontSize = 13.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
            StatusBadge(scanStatusLabel(h.status), scanStatusTone(h.status))
        }
        Spacer(Modifier.height(6.dp))
        InfoRow("组件 / 高 / 中 / 低", "${h.component_count} / ${h.high_count} / ${h.med_count} / ${h.low_count}")
        if (h.status == "done") {
            Spacer(Modifier.height(4.dp))
            Text("点击查看本次扫描漏洞列表", fontSize = 11.sp, color = MaterialTheme.colorScheme.primary)
        }
        if (h.error.isNotBlank()) {
            Spacer(Modifier.height(4.dp))
            Text(h.error, fontSize = 11.sp, color = CluTheme.semantic.danger, maxLines = 3, overflow = TextOverflow.Ellipsis)
        }
    }
}
