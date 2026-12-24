@file:OptIn(ExperimentalLayoutApi::class)

package cn.clupanel.panel.ui.feature.docker

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.ViewInAr
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.DockerContainer
import cn.clupanel.panel.data.DockerImage
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme
import cn.clupanel.panel.ui.theme.MonoFont
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

@Composable
fun DockerScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: DockerViewModel = screenViewModel(key = "docker-${server.host}") { DockerViewModel(server) }
    val state by vm.uiState.collectAsStateWithLifecycle()

    var deleteTarget by remember { mutableStateOf<DockerContainer?>(null) }
    var pruneConfirm by remember { mutableStateOf(false) }

    PageScaffold(
        title = "Docker",
        subtitle = state.overview?.let { o ->
            if (!o.installed) "Docker 引擎未安装" else "容器与镜像管理"
        } ?: "容器与镜像管理",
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
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(pad)
                .padding(horizontal = 16.dp),
        ) {
            val ov = state.overview
            // 修复 store.md ⑨：overview 未安装且无错误时展示安装引导
            if (ov != null && !ov.installed && state.err == null) {
                Column(
                    modifier = Modifier.fillMaxSize().padding(vertical = 24.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center,
                ) {
                    PanelCard {
                        Column(
                            modifier = Modifier.fillMaxWidth().padding(vertical = 16.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(64.dp)
                                    .background(MaterialTheme.colorScheme.primaryContainer, RoundedCornerShape(18.dp)),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.ViewInAr,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.size(32.dp),
                                )
                            }
                            Spacer(Modifier.height(14.dp))
                            Text("Docker 未安装", fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                            Spacer(Modifier.height(6.dp))
                            Text(
                                text = "Docker 引擎尚未就绪，可前往软件商店一键安装。\n安装完成后回到此页下拉刷新即可。",
                                fontSize = 12.sp,
                                lineHeight = 18.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Spacer(Modifier.height(16.dp))
                            Button(onClick = { onNavigate(Routes.AppStore) }) {
                                Text("去软件商店安装", fontSize = 13.sp)
                            }
                        }
                    }
                }
            } else {
                // 概览统计卡
                ov?.let { o ->
                    Spacer(Modifier.height(4.dp))
                    PanelCard(contentPadding = 14.dp) {
                        Row(modifier = Modifier.fillMaxWidth()) {
                            StatCell(label = "运行中", value = o.running.toString(), color = CluTheme.semantic.success, modifier = Modifier.weight(1f))
                            StatCell(label = "已停止", value = o.stopped.toString(), color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.weight(1f))
                            StatCell(label = "镜像数", value = o.images.toString(), color = MaterialTheme.colorScheme.primary, modifier = Modifier.weight(1f))
                        }
                        val ver = dockerVersionText(o.version)
                        if (!ver.isNullOrBlank()) {
                            Spacer(Modifier.height(8.dp))
                            Text(
                                text = "Docker Engine 版本：$ver",
                                fontSize = 11.sp,
                                fontFamily = MonoFont,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                }

                SegmentedTabs(
                    options = listOf("容器", "镜像"),
                    selectedIndex = state.tab,
                    onSelect = { vm.selectTab(it) },
                )
                Spacer(Modifier.height(10.dp))

                SearchBar(
                    value = state.query,
                    onValueChange = { vm.setQuery(it) },
                    placeholder = if (state.tab == 0) "搜索容器名称 / 镜像" else "搜索镜像仓库 / 标签",
                )
                Spacer(Modifier.height(8.dp))

                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                    contentPadding = PaddingValues(bottom = 24.dp),
                ) {
                    if (!state.err.isNullOrBlank()) {
                        item { ErrorBanner(state.err!!) }
                    }
                    if (state.tab == 0) {
                        val q = state.query.trim().lowercase()
                        val list = state.containers.filter { c ->
                            q.isBlank() || c.name.lowercase().contains(q) || c.image.lowercase().contains(q)
                        }
                        when {
                            state.listLoading && list.isEmpty() -> item { ListLoading("正在加载容器列表…") }
                            list.isEmpty() -> item {
                                EmptyView(
                                    title = if (q.isNotBlank()) "没有匹配的容器" else "暂无容器",
                                    subtitle = if (ov == null) "若长时间未显示请下拉刷新或检查 Docker 状态" else null,
                                )
                            }
                            else -> items(list, key = { it.id.ifBlank { it.name } }) { c ->
                                ContainerCard(
                                    c = c,
                                    currentAction = state.containerBusy[vm.cleanName(c.name)],
                                    onStart = { vm.containerAct(c, "start") },
                                    onStop = { vm.containerAct(c, "stop") },
                                    onRestart = { vm.containerAct(c, "restart") },
                                    onLogs = { vm.openLogs(c) },
                                    onRemove = { deleteTarget = c },
                                )
                            }
                        }
                    } else {
                        item {
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Button(onClick = { vm.openPull() }) {
                                    Icon(Icons.Outlined.Download, contentDescription = null, modifier = Modifier.size(15.dp))
                                    Spacer(Modifier.width(6.dp))
                                    Text("拉取镜像", fontSize = 13.sp)
                                }
                                ActionChip(
                                    text = if (state.pruneBusy) "清理中" else "清理悬空镜像",
                                    onClick = { pruneConfirm = true },
                                    danger = true,
                                    busy = state.pruneBusy,
                                )
                            }
                        }
                        state.pruneResult?.let { out ->
                            item {
                                PanelCard(contentPadding = 12.dp) {
                                    SectionHeader(
                                        title = "悬空镜像清理结果",
                                        trailing = {
                                            TextButton(onClick = { vm.dismissPruneResult() }) {
                                                Text("收起", fontSize = 12.sp)
                                            }
                                        },
                                    )
                                    Spacer(Modifier.height(8.dp))
                                    CodeBlock(text = out, maxHeight = 220.dp)
                                }
                            }
                        }
                        val q = state.query.trim().lowercase()
                        val list = state.images.filter { i ->
                            q.isBlank() || i.repository.lowercase().contains(q) || i.tag.lowercase().contains(q)
                        }
                        when {
                            state.listLoading && list.isEmpty() -> item { ListLoading("正在加载镜像列表…") }
                            list.isEmpty() -> item {
                                EmptyView(title = if (q.isNotBlank()) "没有匹配的镜像" else "暂无镜像")
                            }
                            else -> items(list, key = { "${it.id}:${it.repository}:${it.tag}" }) { img ->
                                ImageCard(img)
                            }
                        }
                    }
                }
            }
        }
    }

    // 删除容器：必须先 ConfirmDialog(danger=true) 确认后再 remove force=true（修复 store.md ⑥）
    deleteTarget?.let { c ->
        val name = vm.cleanName(c.name)
        ConfirmDialog(
            title = "删除容器 $name？",
            message = "将强制删除容器「$name」（force=true），容器内未持久化的数据将一并丢失且不可恢复。",
            confirmText = "强制删除",
            danger = true,
            busy = state.containerBusy.containsKey(name),
            onConfirm = {
                deleteTarget = null
                vm.containerAct(c, "remove", force = true)
            },
            onDismiss = { if (!state.containerBusy.containsKey(name)) deleteTarget = null },
        )
    }

    // 清理悬空镜像：必须先 ConfirmDialog(danger=true) 确认（修复 store.md ⑦）
    if (pruneConfirm) {
        ConfirmDialog(
            title = "清理悬空镜像？",
            message = "将删除全部未被容器使用的悬空（dangling）镜像（prune force=1），此操作不可恢复。",
            confirmText = "确认清理",
            danger = true,
            busy = state.pruneBusy,
            onConfirm = {
                pruneConfirm = false
                vm.prune()
            },
            onDismiss = { if (!state.pruneBusy) pruneConfirm = false },
        )
    }

    // 拉取镜像弹窗：ok=false 时 output 通过 FormDialog errorText（ErrorBanner）展示在弹窗内
    if (state.showPull) {
        FormDialog(
            title = "拉取镜像",
            onDismiss = { vm.closePull() },
            onConfirm = { vm.confirmPull() },
            confirmText = "开始拉取",
            busy = state.pullBusy,
            confirmEnabled = state.pullImage.isNotBlank(),
            errorText = state.pullErr,
        ) {
            LabeledField(
                value = state.pullImage,
                onValueChange = { vm.setPullImage(it) },
                label = "镜像名称",
                placeholder = "例如 nginx:latest 或 registry.example.com/app:1.0",
                supportingText = "拉取过程可能耗时较长，请耐心等待",
                enabled = !state.pullBusy,
            )
        }
    }

    // 日志弹窗：CodeBlock 自带双轴滚动/复制/超长保留末尾与截断提示（修复 store.md ⑧）
    state.logTarget?.let { name ->
        AlertDialog(
            onDismissRequest = { vm.closeLogs() },
            title = { Text("容器日志 · $name", maxLines = 1, overflow = TextOverflow.Ellipsis) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        ActionChip(
                            text = "最近 200 行",
                            onClick = { vm.setLogTail(200) },
                            primary = state.logTail == 200,
                            enabled = !state.logLoading,
                        )
                        ActionChip(
                            text = "最近 500 行",
                            onClick = { vm.setLogTail(500) },
                            primary = state.logTail == 500,
                            enabled = !state.logLoading,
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
                        TextButton(onClick = { vm.reloadLogs() }) { Text("重试") }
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
private fun StatCell(label: String, value: String, color: androidx.compose.ui.graphics.Color, modifier: Modifier = Modifier) {
    Column(modifier = modifier, horizontalAlignment = Alignment.CenterHorizontally) {
        Text(text = value, fontSize = 22.sp, fontWeight = FontWeight.Bold, color = color)
        Spacer(Modifier.height(2.dp))
        Text(text = label, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun ListLoading(text: String) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(vertical = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        CircularProgressIndicator(Modifier.size(26.dp), strokeWidth = 2.5.dp)
        Spacer(Modifier.height(8.dp))
        Text(text, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

/** 修复 store.md ⑩：容器状态细分分色（运行绿 / 退出死亡红 / 暂停重启创建琥珀 / 其它灰）。 */
private fun containerTone(state: String): BadgeTone = when (state.trim().lowercase()) {
    "running" -> BadgeTone.Success
    "exited", "dead" -> BadgeTone.Danger
    "paused", "restarting", "created" -> BadgeTone.Warning
    else -> BadgeTone.Neutral
}

@Composable
private fun ContainerCard(
    c: DockerContainer,
    currentAction: String?,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onRestart: () -> Unit,
    onLogs: () -> Unit,
    onRemove: () -> Unit,
) {
    val name = c.name.removePrefix("/")
    val state = c.state.trim().lowercase()
    val running = state == "running"
    val busy = currentAction != null

    PanelCard(contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(
                    text = name,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = c.image,
                    fontSize = 12.sp,
                    fontFamily = MonoFont,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Spacer(Modifier.width(8.dp))
            StatusBadge(
                text = c.status.ifBlank { c.state.ifBlank { "未知" } },
                tone = containerTone(state),
            )
        }

        if (c.ports.isNotBlank()) {
            Spacer(Modifier.height(6.dp))
            Text(
                text = "端口：${c.ports}",
                fontSize = 11.sp,
                fontFamily = MonoFont,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }

        Spacer(Modifier.height(10.dp))
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            ActionChip(
                text = "启动",
                onClick = onStart,
                enabled = !running && !busy,
                busy = currentAction == "start",
                primary = !running,
            )
            ActionChip(
                text = "停止",
                onClick = onStop,
                enabled = running && !busy,
                busy = currentAction == "stop",
            )
            ActionChip(
                text = "重启",
                onClick = onRestart,
                enabled = running && !busy,
                busy = currentAction == "restart",
            )
            ActionChip(
                text = "日志",
                onClick = onLogs,
                enabled = !busy,
            )
            ActionChip(
                text = "删除",
                onClick = onRemove,
                enabled = !busy,
                busy = currentAction == "remove",
                danger = true,
            )
        }
    }
}

@Composable
private fun ImageCard(img: DockerImage) {
    PanelCard(contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = Icons.Outlined.ViewInAr,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(20.dp),
            )
            Spacer(Modifier.width(8.dp))
            Text(
                text = "${img.repository.ifBlank { "<none>" }}:${img.tag.ifBlank { "-" }}",
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = MonoFont,
                modifier = Modifier.weight(1f),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.width(8.dp))
            StatusBadge(text = img.size.ifBlank { "-" }, tone = BadgeTone.Success)
        }
        Spacer(Modifier.height(6.dp))
        Text(
            text = "ID: ${img.id.removePrefix("sha256:").take(12).ifBlank { "-" }}",
            fontSize = 11.sp,
            fontFamily = MonoFont,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

private fun dockerVersionText(map: Map<String, kotlinx.serialization.json.JsonElement>): String? {
    val serverObj = map["Server"] as? JsonObject
    val serverVer = (serverObj?.get("Version") as? JsonPrimitive)?.content
    if (!serverVer.isNullOrBlank()) return serverVer
    val topVer = (map["Version"] as? JsonPrimitive)?.content
    if (!topVer.isNullOrBlank()) return topVer
    val clientObj = map["Client"] as? JsonObject
    val clientVer = (clientObj?.get("Version") as? JsonPrimitive)?.content
    return clientVer?.takeIf { it.isNotBlank() }
}
