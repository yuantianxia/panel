package cn.clupanel.panel.ui.feature.sites

import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.Site
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.MonoFont

@Composable
fun SitesScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: SitesViewModel = screenViewModel(key = "sites-${server.host}") { SitesViewModel(server) }
    val state by vm.uiState.collectAsStateWithLifecycle()

    PageScaffold(
        title = "网站",
        subtitle = "站点与反向代理 · 共 ${state.sites.count { !it.system }} 个站点",
        onBack = onBack,
        vm = vm,
        isRefreshing = state.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
        },
    ) { pad ->
        val q = state.query.trim().lowercase()
        val filtered = state.sites.filter { s ->
            q.isBlank() || s.name.lowercase().contains(q) ||
                s.domains.lowercase().contains(q) || s.root.lowercase().contains(q) ||
                s.upstream.lowercase().contains(q)
        }

        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(pad)
                .padding(horizontal = 16.dp),
        ) {
            Spacer(Modifier.height(4.dp))
            SearchBar(
                value = state.query,
                onValueChange = { vm.setQuery(it) },
                placeholder = "搜索名称 / 域名 / 根目录",
            )
            Spacer(Modifier.height(10.dp))

            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                verticalArrangement = Arrangement.spacedBy(10.dp),
                contentPadding = PaddingValues(bottom = 24.dp),
            ) {
                if (!state.err.isNullOrBlank()) {
                    item { ErrorBanner(state.err!!) }
                }
                when {
                    state.loading && state.sites.isEmpty() -> item {
                        Column(
                            modifier = Modifier.fillMaxWidth().padding(vertical = 40.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            CircularProgressIndicator(Modifier.size(28.dp), strokeWidth = 2.5.dp)
                            Spacer(Modifier.height(10.dp))
                            Text("正在加载站点…", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                    filtered.isEmpty() -> item {
                        EmptyView(
                            title = if (q.isNotBlank()) "没有匹配「${state.query.trim()}」的网站" else "暂无网站",
                            subtitle = if (!state.err.isNullOrBlank()) "列表加载失败，可下拉重试" else "创建与完整编辑站点请使用 Web 端",
                            actionText = if (!state.err.isNullOrBlank()) "重新加载" else null,
                            onAction = if (!state.err.isNullOrBlank()) ({ vm.refresh() }) else null,
                        )
                    }
                    else -> itemsIndexed(filtered, key = { idx, s -> "${s.id}-$idx" }) { _, s ->
                        SiteCard(
                            site = s,
                            busy = s.id in state.busyIds,
                            onToggle = { vm.toggle(s) },
                            onLogs = { vm.openLogs(s) },
                        )
                    }
                }
            }
        }
    }

    state.logTarget?.let { target ->
        AlertDialog(
            onDismissRequest = { vm.closeLogs() },
            title = {
                Text(
                    "日志 · ${target.name}",
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    SegmentedTabs(
                        options = listOf("访问日志", "错误日志"),
                        selectedIndex = if (state.logType == "access") 0 else 1,
                        onSelect = { idx -> vm.selectLogType(if (idx == 0) "access" else "error") },
                    )
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            "行数：",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        ActionChip(
                            text = "200 行",
                            onClick = { vm.setLogLines(200) },
                            primary = state.logLines == 200,
                        )
                        ActionChip(
                            text = "500 行",
                            onClick = { vm.setLogLines(500) },
                            primary = state.logLines == 500,
                        )
                        Spacer(Modifier.weight(1f))
                        TextButton(onClick = { vm.reloadLogs() }, enabled = !state.logLoading) {
                            Text("刷新", fontSize = 13.sp)
                        }
                    }
                    if (state.logLoading) {
                        LinearProgressIndicator(Modifier.fillMaxWidth())
                    }
                    if (!state.logErr.isNullOrBlank()) {
                        ErrorBanner(state.logErr!!)
                        TextButton(onClick = { vm.reloadLogs() }) { Text("重试加载日志") }
                    } else if (!state.logLoading && state.logText.isBlank()) {
                        Text(
                            "日志内容为空（或文件刚创建尚无记录）",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    CodeBlock(text = state.logText, maxHeight = 360.dp)
                }
            },
            confirmButton = {
                TextButton(onClick = { vm.closeLogs() }) { Text("关闭") }
            },
        )
    }
}

@Composable
private fun SiteCard(
    site: Site,
    busy: Boolean,
    onToggle: () -> Unit,
    onLogs: () -> Unit,
) {
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = Icons.Outlined.Language,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(20.dp),
            )
            Spacer(Modifier.width(8.dp))
            Text(
                text = site.name,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold,
                modifier = Modifier.weight(1f),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            StatusBadge(
                text = if (site.enabled) "运行中" else "已停用",
                tone = if (site.enabled) BadgeTone.Success else BadgeTone.Neutral,
            )
        }

        Spacer(Modifier.height(6.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
            if (site.system) {
                StatusBadge(text = "系统站", tone = BadgeTone.Info)
            }
            if (site.force_https) {
                StatusBadge(text = "强制 HTTPS", tone = BadgeTone.Info)
            }
            val typeLabel = listOf(site.type, site.sub_type).filter { it.isNotBlank() }.joinToString(" / ")
            if (typeLabel.isNotBlank()) {
                StatusBadge(text = typeLabel, tone = BadgeTone.Neutral)
            }
        }

        if (site.domains.isNotBlank()) {
            Spacer(Modifier.height(8.dp))
            Text(
                text = "域名：${site.domains}",
                fontSize = 12.sp,
                fontFamily = MonoFont,
                color = MaterialTheme.colorScheme.onSurface,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Spacer(Modifier.height(4.dp))
        Text(
            text = when {
                site.upstream.isNotBlank() -> "反代目标：${site.upstream}"
                site.root.isNotBlank() -> "根目录：${site.root}"
                else -> "未配置上游或根目录"
            },
            fontSize = 12.sp,
            fontFamily = FontFamily.Monospace,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )

        Spacer(Modifier.height(10.dp))
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            ActionChip(text = "日志", onClick = onLogs, enabled = !busy)
            Spacer(Modifier.weight(1f))
            if (site.system) {
                Text("系统站已保护", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            } else {
                ActionChip(
                    text = if (site.enabled) "停用" else "启用",
                    onClick = onToggle,
                    enabled = !busy,
                    busy = busy,
                    primary = !site.enabled,
                    danger = site.enabled,
                )
            }
        }
    }
}
