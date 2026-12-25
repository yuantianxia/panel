@file:OptIn(ExperimentalLayoutApi::class)

package cn.clupanel.panel.ui.feature.virt

import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.KeyboardArrowDown
import androidx.compose.material.icons.outlined.KeyboardArrowUp
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.VirtEngineReport
import cn.clupanel.panel.data.api.VirtForward
import cn.clupanel.panel.data.api.VirtInstance
import cn.clupanel.panel.data.api.VirtTask
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.theme.CluTheme
import cn.clupanel.panel.ui.theme.MonoFont
import java.util.Locale

@Composable
fun VirtScreen(server: ServerInfo, onBack: () -> Unit) {
    val vm: VirtViewModel = screenViewModel(key = "virt-${server.host}") { VirtViewModel(server) }
    val state by vm.uiState.collectAsStateWithLifecycle()
    val lifecycleOwner = LocalLifecycleOwner.current
    val clipboard = LocalClipboardManager.current

    var forceStopTarget by remember { mutableStateOf<VirtInstance?>(null) }

    DisposableEffect(lifecycleOwner, vm) {
        val observer = LifecycleEventObserver { _, event ->
            when (event) {
                Lifecycle.Event.ON_RESUME -> vm.onResume()
                Lifecycle.Event.ON_PAUSE -> vm.onPause()
                else -> Unit
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        if (lifecycleOwner.lifecycle.currentState.isAtLeast(Lifecycle.State.RESUMED)) {
            vm.onResume()
        }
        onDispose {
            lifecycleOwner.lifecycle.removeObserver(observer)
            vm.onPause()
        }
    }

    PageScaffold(
        title = "虚拟机与容器",
        subtitle = state.check?.let { c ->
            val os = c.host.os_pretty.ifBlank { "虚拟化" }
            "$os · 实例 ${state.instances.size}"
        } ?: "LXC / KVM / Incus 虚拟化管理",
        onBack = onBack,
        vm = vm,
        isRefreshing = state.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            if (state.canWrite) {
                TextButton(onClick = { vm.syncInstances() }, enabled = !state.syncBusy) {
                    Text(if (state.syncBusy) "同步中…" else "同步实例", fontSize = 13.sp)
                }
            }
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
        },
    ) { pad ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(pad),
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            item(key = "overview") {
                OverviewCard(state)
            }

            item(key = "engines") {
                EngineCard(engines = state.check?.engines.orEmpty(), installedCount = state.check?.installed_count ?: 0)
            }

            if (state.err != null) {
                item(key = "page-err") {
                    ErrorBanner(state.err!!)
                }
            }

            item(key = "tabs") {
                SegmentedTabs(
                    options = listOf(
                        "实例列表",
                        if (state.activeTaskCount > 0) "任务进度 (${state.activeTaskCount})" else "任务进度",
                    ),
                    selectedIndex = state.tab,
                    onSelect = { vm.selectTab(it) },
                )
            }

            if (state.tab == 0) {
                item(key = "inst-filter") {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            val filters = listOf("" to "全部", "lxc" to "LXC", "kvm" to "KVM", "incus" to "Incus")
                            filters.forEach { (key, label) ->
                                ActionChip(
                                    text = label,
                                    onClick = { vm.setEngineFilter(key) },
                                    primary = state.engineFilter == key,
                                )
                            }
                        }
                        SearchBar(
                            value = state.query,
                            onValueChange = { vm.setQuery(it) },
                            placeholder = "搜索名称 / IP / OS",
                        )
                    }
                }
                if (state.loading) {
                    item(key = "inst-loading") {
                        LoadingBox(text = "加载实例中…", modifier = Modifier.height(200.dp))
                    }
                } else {
                    val filtered = state.filteredInstances
                    if (filtered.isEmpty()) {
                        item(key = "inst-empty") {
                            EmptyView(
                                title = if (state.instances.isEmpty()) "暂无虚拟化实例" else "没有匹配的实例",
                                subtitle = if (state.instances.isEmpty()) {
                                    if (state.canWrite) "可点击右上角「同步实例」从已安装引擎拉取实例" else "当前引擎下暂未发现实例"
                                } else "请调整引擎筛选或搜索关键词",
                                actionText = if (state.canWrite) "同步实例" else "刷新",
                                onAction = { if (state.canWrite) vm.syncInstances() else vm.refresh() },
                            )
                        }
                    } else {
                        itemsIndexed(filtered, key = { idx, it -> "${it.id}-$idx" }) { _, inst ->
                            InstanceCard(
                                inst = inst,
                                canWrite = state.canWrite,
                                isAdmin = state.isAdmin,
                                itemBusy = "inst:${inst.engine}:${inst.id}" in state.busyIds,
                                onPower = { action -> vm.power(inst, action) },
                                onForceStop = { forceStopTarget = inst },
                                onResize = { vm.openResize(inst) },
                                onEjectIso = { vm.ejectIso(inst) },
                                onForwards = { vm.openForwards(inst) },
                                onDelete = { vm.openDelete(inst) },
                                onCopyIps = { ips ->
                                    clipboard.setText(AnnotatedString(ips))
                                    vm.toast("IP 地址已复制", NoticeKind.Success)
                                },
                            )
                        }
                    }
                }
            } else {
                if (state.tasks.isEmpty()) {
                    item(key = "task-empty") {
                        EmptyView(
                            title = "暂无任务",
                            subtitle = "引擎安装/卸载、实例创建、镜像下载等长任务进度会显示在这里",
                            actionText = "刷新任务",
                            onAction = { vm.refreshTasksManual() },
                        )
                    }
                } else {
                    itemsIndexed(state.tasks, key = { idx, it -> "${it.id}-$idx" }) { _, task ->
                        TaskCard(
                            task = task,
                            canWrite = state.canWrite,
                            busy = "task:${task.id}" in state.busyIds,
                            onCancel = { vm.cancelTask(task.id) },
                        )
                    }
                }
            }
        }
    }

    forceStopTarget?.let { target ->
        ConfirmDialog(
            title = "强制停止实例",
            message = "强制停止相当于直接断电，可能导致「${target.name}」内未落盘的数据丢失或文件系统损坏。确定强制停止吗？",
            confirmText = "强制停止",
            danger = true,
            onConfirm = {
                vm.power(target, "force-stop")
                forceStopTarget = null
            },
            onDismiss = { forceStopTarget = null },
        )
    }

    if (state.resizeTarget != null) {
        val target = state.resizeTarget!!
        FormDialog(
            title = "调整规格 · ${target.name}",
            onDismiss = { vm.closeResize() },
            onConfirm = { vm.confirmResize() },
            confirmText = "保存",
            busy = state.resizeBusy,
            errorText = state.resizeErr,
        ) {
            Text(
                "当前规格：${target.vcpu} 核 / ${target.memory_mb} MB。调整后 CPU 与内存上限立即写入配置，重启实例后完全生效。",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            state.check?.max_instance?.let { max ->
                if (max.cpu > 0 || max.mem_gb > 0) {
                    Text(
                        "单台上限参考：${max.cpu} 核 / ${fmtGb(max.mem_gb)} GB 内存",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            LabeledField(
                value = state.resizeVcpu,
                onValueChange = { vm.onResizeVcpuChange(it) },
                label = "CPU 核数 (vcpu)",
                keyboardType = KeyboardType.Number,
                enabled = !state.resizeBusy,
            )
            LabeledField(
                value = state.resizeMem,
                onValueChange = { vm.onResizeMemChange(it) },
                label = "内存 (MB)",
                keyboardType = KeyboardType.Number,
                supportingText = "不小于 128 MB",
                enabled = !state.resizeBusy,
            )
        }
    }

    if (state.deleteTarget != null) {
        val target = state.deleteTarget!!
        val isKvm = target.engine == "kvm"
        FormDialog(
            title = "删除实例 · ${target.name}",
            onDismiss = { vm.closeDelete() },
            onConfirm = { vm.confirmDelete() },
            confirmText = "确认删除",
            danger = true,
            busy = state.deleteBusy,
            errorText = state.deleteErr,
        ) {
            Text(
                if (isKvm) {
                    "默认仅删除虚拟机记录并保留磁盘文件；勾选下方选项将同时删除磁盘文件，数据无法恢复。"
                } else {
                    "${target.engine_name.ifBlank { target.engine }} 引擎删除实例必然连带根盘销毁，无法保留磁盘文件；如需保留数据请先备份。删除后不可恢复。"
                },
                fontSize = 13.sp,
                color = CluTheme.semantic.danger,
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Switch(
                    checked = state.deleteDisks,
                    onCheckedChange = { vm.onDeleteDisksChange(it) },
                    enabled = isKvm && !state.deleteBusy,
                )
                Spacer(Modifier.width(10.dp))
                Column {
                    Text(
                        if (isKvm) "同时删除磁盘文件" else "连带删除根盘（不可关闭）",
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium,
                    )
                    Text(
                        if (isKvm) (if (state.deleteDisks) "将传 disks=1，磁盘文件一并删除" else "保留磁盘文件（disks=0）")
                        else "后端要求非 KVM 删除必须传 disks=1",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }

    if (state.forwardTarget != null) {
        ForwardsDialog(state = state, vm = vm)
    }
}

// ---- 概览与引擎 ----

@Composable
private fun OverviewCard(state: VirtUiState) {
    val c = state.check
    PanelCard(contentPadding = 14.dp) {
        SectionHeader(
            title = "宿主机资源",
            subtitle = c?.let {
                "总内存 ${fmtGb(it.host.mem_total_gb)} GB · 预留 ${fmtGb(it.reserve_gb)} GB"
            },
            trailing = {
                if (c != null) {
                    StatusBadge(
                        if (c.host.kvm_dev) "/dev/kvm 可用" else "无 KVM 设备",
                        if (c.host.kvm_dev) BadgeTone.Success else BadgeTone.Neutral,
                    )
                }
            },
        )
        if (c != null) {
            Spacer(Modifier.height(12.dp))
            Row(modifier = Modifier.fillMaxWidth()) {
                MetricCell("CPU 核数", "${c.host.cpu} 核", Modifier.weight(1f))
                MetricCell("可分配内存", "${fmtGb(c.allocable_mem_gb)} GB", Modifier.weight(1f), CluTheme.semantic.info)
            }
            Spacer(Modifier.height(10.dp))
            Row(modifier = Modifier.fillMaxWidth()) {
                MetricCell("磁盘剩余", "${fmtGb(c.host.disk_free_gb)} GB", Modifier.weight(1f))
                MetricCell("运行中 VM 内存", "${fmtGb(c.running_vm_mem_gb)} GB", Modifier.weight(1f), CluTheme.semantic.warning)
            }
            if (c.max_instance.cpu > 0 || c.max_instance.mem_gb > 0) {
                Spacer(Modifier.height(8.dp))
                Text(
                    "单台实例上限：${c.max_instance.cpu} 核 · ${fmtGb(c.max_instance.mem_gb)} GB 内存 · ${fmtGb(c.max_instance.disk_gb)} GB 磁盘（同装上限 ${c.max_tier} 个引擎）",
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        } else {
            Spacer(Modifier.height(6.dp))
            Text("宿主机检测信息加载中…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun MetricCell(label: String, value: String, modifier: Modifier = Modifier, color: androidx.compose.ui.graphics.Color = MaterialTheme.colorScheme.onSurface) {
    Column(modifier) {
        Text(label, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(2.dp))
        Text(value, fontSize = 16.sp, fontWeight = FontWeight.Bold, color = color)
    }
}

@Composable
private fun EngineCard(engines: List<VirtEngineReport>, installedCount: Int) {
    PanelCard(contentPadding = 14.dp) {
        SectionHeader(
            title = "虚拟化引擎",
            subtitle = "已安装 $installedCount 个入口",
        )
        if (engines.isEmpty()) {
            Spacer(Modifier.height(8.dp))
            Text("暂无引擎检测数据", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        engines.forEachIndexed { idx, e ->
            if (idx > 0) {
                Spacer(Modifier.height(8.dp))
                HorizontalDivider()
                Spacer(Modifier.height(8.dp))
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            e.name.ifBlank { e.kind.uppercase(Locale.US) },
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                        )
                        if (e.version.isNotBlank()) {
                            Spacer(Modifier.width(6.dp))
                            Text(e.version, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                    Text(
                        "实例数 ${e.installed_count}" + if (!e.display) " · 当前发行版不展示此入口" else "",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                StatusBadge(
                    text = when {
                        e.installed -> "已安装"
                        e.state == "installing" -> "安装中"
                        e.state == "failed" -> "安装失败"
                        else -> "未安装"
                    },
                    tone = when {
                        e.installed -> BadgeTone.Success
                        e.state == "installing" -> BadgeTone.Info
                        e.state == "failed" -> BadgeTone.Danger
                        else -> BadgeTone.Neutral
                    },
                )
                Spacer(Modifier.width(6.dp))
                StatusBadge(if (e.usable) "可用" else "受限", if (e.usable) BadgeTone.Info else BadgeTone.Warning)
            }
            if (e.reason.isNotBlank()) {
                Spacer(Modifier.height(4.dp))
                Text(e.reason, fontSize = 11.sp, lineHeight = 15.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

// ---- 实例卡片 ----

@Composable
private fun InstanceCard(
    inst: VirtInstance,
    canWrite: Boolean,
    isAdmin: Boolean,
    itemBusy: Boolean,
    onPower: (String) -> Unit,
    onForceStop: () -> Unit,
    onResize: () -> Unit,
    onEjectIso: () -> Unit,
    onForwards: () -> Unit,
    onDelete: () -> Unit,
    onCopyIps: (String) -> Unit,
) {
    var expanded by rememberSaveable(inst.engine, inst.id) { mutableStateOf(false) }
    val (statusLabel, statusTone) = instanceStatusBadge(inst.status)
    val typeLabel = if (inst.type == "vm") "虚拟机" else "容器"

    PanelCard(modifier = Modifier.fillMaxWidth(), onClick = { expanded = !expanded }, contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(
                    inst.name,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(4.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                    StatusBadge(inst.engine_name.ifBlank { inst.engine.uppercase(Locale.US) }, BadgeTone.Info)
                    Text(
                        "$typeLabel · ${if (expanded) "收起" else "详情"}",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            StatusBadge(statusLabel, statusTone)
            Icon(
                if (expanded) Icons.Outlined.KeyboardArrowUp else Icons.Outlined.KeyboardArrowDown,
                contentDescription = if (expanded) "收起" else "展开",
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Spacer(Modifier.height(8.dp))
        Text(
            "${inst.vcpu} C · ${inst.memory_mb} MB · ${inst.disk_gb} GB",
            fontSize = 13.sp,
            fontWeight = FontWeight.Medium,
        )
        if (inst.ips.isNotEmpty()) {
            Spacer(Modifier.height(4.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    inst.ips.joinToString(" "),
                    fontSize = 12.sp,
                    fontFamily = MonoFont,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(1f),
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                TextButton(onClick = { onCopyIps(inst.ips.joinToString(" ")) }) {
                    Text("复制 IP", fontSize = 11.sp)
                }
            }
        }
        if (inst.os.isNotBlank()) {
            Spacer(Modifier.height(2.dp))
            Text("OS：${inst.os}", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }

        if (expanded) {
            Spacer(Modifier.height(10.dp))
            HorizontalDivider()
            Spacer(Modifier.height(8.dp))
            InfoRow("实例 ID / 引擎", "${inst.id} · ${inst.engine}")
            if (inst.uuid.isNotBlank()) InfoRow("UUID", inst.uuid)
            InfoRow("规格", "${inst.vcpu} 核 / ${inst.memory_mb} MB / ${inst.disk_gb} GB")
            if (inst.updated_at.isNotBlank()) InfoRow("更新时间", formatTimeText(inst.updated_at))

            Spacer(Modifier.height(10.dp))
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (canWrite) {
                    if (inst.status != "running") {
                        ActionChip("启动", onClick = { onPower("start") }, primary = true, enabled = !itemBusy)
                    }
                    if (inst.status != "stopped") {
                        ActionChip("停止", onClick = { onPower("stop") }, enabled = !itemBusy)
                        ActionChip("重启", onClick = { onPower("restart") }, enabled = !itemBusy)
                    }
                    ActionChip("强停", onClick = onForceStop, danger = true, enabled = !itemBusy)
                    ActionChip("规格调整", onClick = onResize, enabled = !itemBusy)
                    if (inst.engine == "kvm" && inst.type == "vm") {
                        ActionChip("弹 ISO", onClick = onEjectIso, enabled = !itemBusy)
                    }
                }
                if (inst.engine == "incus") {
                    ActionChip("端口转发", onClick = onForwards)
                }
                if (isAdmin) {
                    ActionChip("删除实例", onClick = onDelete, danger = true, enabled = !itemBusy)
                }
            }
        }
    }
}

private fun instanceStatusBadge(status: String): Pair<String, BadgeTone> = when (status) {
    "running" -> "运行中" to BadgeTone.Success
    "stopped" -> "已停止" to BadgeTone.Neutral
    "paused" -> "已暂停" to BadgeTone.Warning
    else -> status.ifBlank { "未知" } to BadgeTone.Warning
}

// ---- 任务卡片 ----

@Composable
private fun TaskCard(task: VirtTask, canWrite: Boolean, busy: Boolean, onCancel: () -> Unit) {
    var showLogs by rememberSaveable(task.id) { mutableStateOf(false) }
    var cancelConfirm by remember { mutableStateOf(false) }
    val sem = CluTheme.semantic
    val (label, tone) = when (task.status) {
        "running" -> "运行中" to BadgeTone.Info
        "cancelling" -> "取消中" to BadgeTone.Warning
        "done" -> "已完成" to BadgeTone.Success
        "error" -> "失败" to BadgeTone.Danger
        "canceled" -> "已取消" to BadgeTone.Neutral
        else -> task.status to BadgeTone.Neutral
    }
    val actionLabel = when (task.action) {
        "install" -> "安装引擎"
        "uninstall" -> "卸载引擎"
        "create" -> "创建实例"
        "download" -> "下载镜像"
        "upload" -> "上传镜像"
        else -> task.action
    }
    val progress = (task.progress.coerceIn(0, 100)) / 100f
    val barColor = when (task.status) {
        "done" -> sem.success
        "error" -> sem.danger
        "canceled", "cancelling" -> sem.warning
        else -> MaterialTheme.colorScheme.primary
    }

    PanelCard(modifier = Modifier.fillMaxWidth(), contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text("$actionLabel · ${task.target}", fontSize = 14.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text("任务 ${task.id} · ${formatTimeText(task.start_at)}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            StatusBadge(label, tone)
        }
        Spacer(Modifier.height(8.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                task.step.ifBlank { "进行中" },
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.weight(1f),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text("${task.progress.coerceIn(0, 100)}%", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
        }
        Spacer(Modifier.height(4.dp))
        LinearProgressIndicator(
            progress = { progress },
            modifier = Modifier.fillMaxWidth().height(5.dp),
            color = barColor,
            trackColor = MaterialTheme.colorScheme.surfaceVariant,
        )
        if (task.err.isNotBlank()) {
            Spacer(Modifier.height(6.dp))
            Text(task.err, fontSize = 12.sp, color = sem.danger)
        }
        if (task.logs.isNotEmpty()) {
            Spacer(Modifier.height(6.dp))
            TextButton(onClick = { showLogs = !showLogs }, contentPadding = PaddingValues(0.dp)) {
                Text(
                    if (showLogs) "收起完整日志（${task.logs.size} 行）" else "查看完整日志（${task.logs.size} 行）",
                    fontSize = 11.sp,
                )
            }
            if (showLogs) {
                CodeBlock(text = task.logs.joinToString("\n"), maxHeight = 240.dp)
            } else {
                Text(
                    task.logs.takeLast(3).joinToString("\n"),
                    fontSize = 11.sp,
                    fontFamily = MonoFont,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    lineHeight = 15.sp,
                    maxLines = 3,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        if (canWrite && task.status == "running") {
            Spacer(Modifier.height(8.dp))
            ActionChip("取消任务", onClick = { cancelConfirm = true }, danger = true, busy = busy)
        }
    }

    if (cancelConfirm) {
        ConfirmDialog(
            title = "取消任务",
            message = "确定请求取消任务「$actionLabel · ${task.target}」吗？已执行的部分副作用将按后端对账结果收敛。",
            confirmText = "取消任务",
            dismissText = "再想想",
            danger = true,
            busy = busy,
            onConfirm = {
                cancelConfirm = false
                onCancel()
            },
            onDismiss = { cancelConfirm = false },
        )
    }
}

// ---- 端口转发弹窗 ----

@Composable
private fun ForwardsDialog(state: VirtUiState, vm: VirtViewModel) {
    val target = state.forwardTarget ?: return
    var pendingDelete by remember { mutableStateOf<VirtForward?>(null) }

    FormDialog(
        title = "端口转发 · ${target.name}",
        onDismiss = { vm.closeForwards() },
        onConfirm = { vm.addForward() },
        confirmText = if (state.canWrite) "添加" else "确定",
        confirmEnabled = state.canWrite,
        dismissText = "关闭",
        busy = state.forwardBusy,
        errorText = state.forwardErr,
    ) {
        if (state.forwardsLoading && state.forwards.isEmpty()) {
            Text("正在读取转发规则…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        } else if (state.forwards.isEmpty()) {
            Text("暂无端口转发规则", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        } else {
            state.forwards.forEach { f ->
                val key = "fwd:${target.id}:${f.listen_port}:${f.protocol}"
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        "${f.protocol.uppercase(Locale.US)}  ${f.listen_port} → ${f.target_port}",
                        fontSize = 13.sp,
                        fontFamily = MonoFont,
                        modifier = Modifier.weight(1f),
                    )
                    if (state.canWrite) {
                        ActionChip(
                            text = "删除",
                            onClick = { pendingDelete = f },
                            danger = true,
                            enabled = key !in state.busyIds && !state.forwardBusy,
                        )
                    }
                }
            }
        }

        if (state.canWrite) {
            HorizontalDivider(modifier = Modifier.padding(vertical = 4.dp))
            Text("新增转发（宿主机端口 → 实例端口）", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
            LabeledField(
                value = state.forwardListen,
                onValueChange = { vm.onForwardListenChange(it) },
                label = "宿主机监听端口 (1024-65535)",
                keyboardType = KeyboardType.Number,
                enabled = !state.forwardBusy,
            )
            LabeledField(
                value = state.forwardTargetPort,
                onValueChange = { vm.onForwardTargetPortChange(it) },
                label = "实例目标端口 (1-65535)",
                keyboardType = KeyboardType.Number,
                enabled = !state.forwardBusy,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                ActionChip("TCP", onClick = { vm.onForwardProtoChange("tcp") }, primary = state.forwardProto == "tcp")
                ActionChip("UDP", onClick = { vm.onForwardProtoChange("udp") }, primary = state.forwardProto == "udp")
            }
        } else {
            Text("当前为只读账号，仅可查看转发规则", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }

    pendingDelete?.let { f ->
        ConfirmDialog(
            title = "删除端口转发",
            message = "确定删除 ${f.protocol.uppercase(Locale.US)} 端口转发 ${f.listen_port} → ${f.target_port} 吗？",
            confirmText = "删除",
            danger = true,
            onConfirm = {
                pendingDelete = null
                vm.deleteForward(f.listen_port, f.protocol)
            },
            onDismiss = { pendingDelete = null },
        )
    }
}

private fun fmtGb(v: Double): String =
    if (v % 1.0 == 0.0) v.toLong().toString() else String.format(Locale.US, "%.1f", v)

private fun formatTimeText(raw: String): String =
    if (raw.length >= 19) raw.take(19).replace('T', ' ') else raw
