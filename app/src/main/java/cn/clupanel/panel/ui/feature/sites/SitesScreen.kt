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
import androidx.compose.material.icons.outlined.Lock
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
import cn.clupanel.panel.data.api.SiteDetail
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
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
        title = "网站管理",
        subtitle = if (state.tab == 0) {
            "站点与反向代理 · 共 ${state.sites.count { !it.system }} 个站点" + if (!state.canWrite) "（只读）" else ""
        } else {
            "Web 服务器多引擎管理" + (state.webDefault.takeIf { it.isNotBlank() }?.let { " · 默认 $it" } ?: "")
        },
        onBack = onBack,
        vm = vm,
        isRefreshing = state.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            if (state.tab == 0 && state.canWrite) {
                ActionChip(
                    text = "新建站点",
                    onClick = { vm.openCreate() },
                    primary = true,
                    modifier = Modifier.padding(end = 4.dp),
                )
            }
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
        },
    ) { pad ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(pad)
                .padding(horizontal = 16.dp),
        ) {
            Spacer(Modifier.height(4.dp))
            SegmentedTabs(
                options = listOf("站点", "Web 服务器"),
                selectedIndex = state.tab,
                onSelect = { vm.selectTab(it) },
            )
            Spacer(Modifier.height(10.dp))

            if (state.tab == 0) {
                SitesTabContent(state = state, vm = vm)
            } else {
                WebServersTabContent(state = state, vm = vm)
            }
        }
    }

    // ---- 详情 / 表单 / 业务弹窗 ----
    SitesBusinessDialogs(state = state, vm = vm, onNavigate = onNavigate)
    WebConfigDialog(state = state, vm = vm)
    GlobalConfirmDialog(state = state, vm = vm)

    // ---- 日志弹窗（保留原有功能） ----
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

    state.infoDialog?.let { (title, message) ->
        AlertDialog(
            onDismissRequest = { vm.closeInfoDialog() },
            title = { Text(title, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
            text = {
                Text(
                    message,
                    fontSize = 13.sp,
                    fontFamily = MonoFont,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            },
            confirmButton = {
                TextButton(onClick = { vm.closeInfoDialog() }) { Text("知道了") }
            },
        )
    }
}

@Composable
private fun SitesTabContent(state: SitesUiState, vm: SitesViewModel) {
    val q = state.query.trim().lowercase()
    val filtered = state.sites.filter { s ->
        q.isBlank() || s.name.lowercase().contains(q) ||
            s.domains.lowercase().contains(q) || s.root.lowercase().contains(q) ||
            s.upstream.lowercase().contains(q)
    }

    Column(modifier = Modifier.fillMaxSize()) {
        SearchBar(
            value = state.query,
            onValueChange = { vm.setQuery(it) },
            placeholder = "搜索名称 / 域名 / 根目录 / 上游",
        )
        Spacer(Modifier.height(10.dp))

        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            verticalArrangement = Arrangement.spacedBy(10.dp),
            contentPadding = PaddingValues(bottom = 24.dp),
        ) {
            state.err?.takeIf { it.isNotBlank() }?.let { msg ->
                item { ErrorBanner(msg) }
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
                        subtitle = if (!state.err.isNullOrBlank()) {
                            "列表加载失败，可下拉重试"
                        } else if (state.canWrite) {
                            "点击右上角「新建站点」创建静态、PHP 或反向代理站点"
                        } else {
                            "当前账号为只读角色，暂无可见站点"
                        },
                        actionText = if (!state.err.isNullOrBlank()) "重新加载" else null,
                        onAction = if (!state.err.isNullOrBlank()) ({ vm.refresh() }) else null,
                    )
                }
                else -> itemsIndexed(filtered, key = { idx, s -> "${s.id}-$idx" }) { _, s ->
                    SiteCard(
                        site = s,
                        canWrite = state.canWrite,
                        busy = s.id in state.busyIds,
                        onOpenDetail = { vm.openDetail(s) },
                        onToggle = { vm.toggle(s) },
                        onLogs = { vm.openLogs(s) },
                    )
                }
            }
        }
    }
}

@Composable
private fun SiteCard(
    site: SiteDetail,
    canWrite: Boolean,
    busy: Boolean,
    onOpenDetail: () -> Unit,
    onToggle: () -> Unit,
    onLogs: () -> Unit,
) {
    PanelCard(onClick = onOpenDetail) {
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
            if (site.ssl_cert.isNotBlank() || site.force_https) {
                Icon(
                    imageVector = Icons.Outlined.Lock,
                    contentDescription = "已配置 HTTPS",
                    tint = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.size(16.dp),
                )
                Spacer(Modifier.width(4.dp))
            }
            StatusBadge(
                text = if (site.enabled) "运行中" else "已停用",
                tone = if (site.enabled) BadgeTone.Success else BadgeTone.Neutral,
            )
        }

        Spacer(Modifier.height(6.dp))
        Row(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            val typeLabel = when (site.type) {
                "static" -> "静态"
                "php" -> "PHP"
                "proxy" -> "反代"
                else -> site.type.ifBlank { "站点" }
            }
            StatusBadge(text = typeLabel, tone = BadgeTone.Info)
            StatusBadge(text = site.web_server.ifBlank { "nginx" }, tone = BadgeTone.Neutral)
            if (site.force_https) {
                StatusBadge(text = "强制 HTTPS", tone = BadgeTone.Success)
            } else if (site.ssl_cert.isNotBlank()) {
                StatusBadge(text = "SSL", tone = BadgeTone.Success)
            }
            if (site.system) {
                StatusBadge(text = "系统站", tone = BadgeTone.Warning)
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
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            ActionChip(text = "详情", onClick = onOpenDetail, primary = true, enabled = !busy)
            ActionChip(text = "日志", onClick = onLogs, enabled = !busy)
            Spacer(Modifier.weight(1f))
            if (site.system) {
                Text("系统站已保护", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            } else if (canWrite) {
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

@Composable
private fun GlobalConfirmDialog(state: SitesUiState, vm: SitesViewModel) {
    val req = state.confirm ?: return
    when (req) {
        is SiteConfirmRequest.RestoreBackup -> ConfirmDialog(
            title = "覆盖恢复站点数据",
            message = "确定将备份「${req.backup.file}」恢复至站点 ${req.site.name} 吗？\n\n目标目录：${req.site.root}\n此操作会覆盖当前网站文件（后端会先自动创建 pre-restore 回滚备份）。",
            confirmText = "覆盖恢复",
            danger = true,
            busy = state.confirmBusy,
            onConfirm = { vm.runConfirm() },
            onDismiss = { vm.dismissConfirm() },
        )
        is SiteConfirmRequest.DeleteBackup -> ConfirmDialog(
            title = "删除备份文件",
            message = "确定删除备份文件「${req.backup.file}」吗？删除后不可恢复。",
            confirmText = "删除",
            danger = true,
            busy = state.confirmBusy,
            onConfirm = { vm.runConfirm() },
            onDismiss = { vm.dismissConfirm() },
        )
        is SiteConfirmRequest.EngineAction -> {
            val (title, msg, confirmLabel) = when (req.action) {
                "stop" -> Triple("停止 Web 引擎", "确定停止 ${req.engineLabel} 吗？停止后由该引擎承载的网站将无法访问。", "确认停止")
                "restart" -> Triple("重启 Web 引擎", "确定重启 ${req.engineLabel} 吗？重启期间可能出现短暂连接中断。", "确认重启")
                "activate" -> Triple("切换并设为默认引擎", "将把 ${req.engineLabel} 设为默认引擎：后端会停止其它正在运行的 Web 引擎并启动 ${req.engineLabel}（80/443 端口互斥）。确认切换吗？", "确认切换")
                else -> Triple("Web 引擎操作", "确定对 ${req.engineLabel} 执行 ${req.action} 吗？", "确定")
            }
            ConfirmDialog(
                title = title,
                message = msg,
                confirmText = confirmLabel,
                danger = true,
                busy = state.confirmBusy,
                onConfirm = { vm.runConfirm() },
                onDismiss = { vm.dismissConfirm() },
            )
        }
        is SiteConfirmRequest.SaveConfig -> ConfirmDialog(
            title = "保存并重载配置",
            message = "确定保存对「${req.file}」的修改并重载配置吗？\n\n后端写入后会执行语法检查，检查失败会自动回滚原配置。",
            confirmText = "保存并重载",
            danger = false,
            busy = state.confirmBusy || state.configSaving,
            onConfirm = { vm.runConfirm() },
            onDismiss = { vm.dismissConfirm() },
        )
    }
}
