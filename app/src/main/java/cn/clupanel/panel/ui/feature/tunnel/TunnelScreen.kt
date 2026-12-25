@file:OptIn(ExperimentalMaterial3Api::class)

package cn.clupanel.panel.ui.feature.tunnel

import androidx.compose.foundation.BorderStroke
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
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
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
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.TunnelInst
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.theme.CluTheme
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@Composable
fun TunnelScreen(server: ServerInfo, onBack: () -> Unit) {
    val vm: TunnelViewModel = screenViewModel("tunnel-" + server.host) { TunnelViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    var restartTarget by remember { mutableStateOf<TunnelInst?>(null) }

    PageScaffold(
        title = "隧道穿透",
        subtitle = "ReTunnel / FRP / NPS / Tailscale",
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "重新扫描")
            }
        },
    ) { pad ->
        Box(Modifier.fillMaxSize().padding(pad)) {
            val items = ui.items
            val err = ui.error
            when {
                items == null && ui.loading -> LoadingBox(Modifier.fillMaxSize(), text = "正在扫描隧道穿透实例...")
                items == null && err != null -> {
                    val friendly = if (err.contains("Linux") || err.contains("仅支持")) {
                        "$err\n\n隧道穿透扫描依赖 Linux 的 systemd / Docker / 进程环境，请在 Linux 服务器上使用此功能。"
                    } else err
                    ErrorView(message = friendly, onRetry = { vm.refresh() }, modifier = Modifier.fillMaxSize())
                }
                items == null -> LoadingBox(Modifier.fillMaxSize(), text = "等待扫描...")
                else -> {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 4.dp, bottom = 24.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        item("intro") {
                            PanelCard {
                                Text("隧道穿透接管", fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
                                Spacer(Modifier.height(4.dp))
                                Text(
                                    "自动扫描面板安装的 ReTunnel（优先置顶）及系统中运行的 ReTunnel、FRP（frps/frpc）、NPS、Tailscale、ddns-go 等实例，支持查看/编辑配置（自动备份与语法校验回滚）、重启与连通性检查。",
                                    fontSize = 12.sp,
                                    lineHeight = 18.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                if (ui.scannedAt > 0) {
                                    Spacer(Modifier.height(6.dp))
                                    Text("上次扫描：${formatScannedAt(ui.scannedAt)}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            }
                        }
                        if (err != null) {
                            item("err-banner") { ErrorBanner(err) }
                        }
                        if (items.isEmpty()) {
                            item("empty") {
                                EmptyView(
                                    title = "未发现隧道穿透实例",
                                    subtitle = "可先在软件商店安装 ReTunnel 或 FRP 等应用，再点击右上角重新扫描",
                                    actionText = "重新扫描",
                                    onAction = { vm.refresh() },
                                )
                            }
                        }
                        itemsIndexed(items, key = { idx, item -> "${item.id}-$idx" }) { _, inst ->
                            TunnelInstCard(
                                inst = inst,
                                isViewer = ui.isViewer,
                                restarting = ui.restartingIds.contains(inst.id),
                                onOpenConfig = { vm.openConfig(inst) },
                                onRestart = { restartTarget = inst },
                                onCheck = { vm.runCheck(inst) },
                            )
                        }
                    }
                }
            }
        }
    }

    restartTarget?.let { target ->
        ConfirmDialog(
            title = "重启隧道服务",
            message = "确定重启「${target.name.ifBlank { target.tool_name }}」吗？\n重启期间隧道连接可能短暂中断。",
            confirmText = "重启",
            danger = true,
            busy = ui.restartingIds.contains(target.id),
            onConfirm = {
                vm.restart(target) { restartTarget = null }
            },
            onDismiss = { restartTarget = null },
        )
    }

    if (ui.configOpen) {
        ConfigEditorDialog(ui = ui, vm = vm)
    }

    if (ui.checkOpen) {
        CheckResultDialog(ui = ui, onClose = { vm.closeCheck() })
    }
}

@Composable
private fun TunnelInstCard(
    inst: TunnelInst,
    isViewer: Boolean,
    restarting: Boolean,
    onOpenConfig: () -> Unit,
    onRestart: () -> Unit,
    onCheck: () -> Unit,
) {
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                inst.name.ifBlank { inst.id },
                fontWeight = FontWeight.SemiBold,
                fontSize = 15.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
        }
        Spacer(Modifier.height(6.dp))
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            modifier = Modifier.horizontalScroll(rememberScrollState()),
        ) {
            StatusBadge(inst.tool_name.ifBlank { inst.tool }, BadgeTone.Info)
            if (inst.primary) StatusBadge("主实例", BadgeTone.Success)
            val st = inst.status.lowercase(Locale.ROOT)
            val stText = when (st) {
                "active", "running", "online" -> "运行中"
                "inactive", "stopped", "exited" -> "未运行"
                "failed" -> "异常"
                "" -> "未知状态"
                else -> inst.status
            }
            val stTone = when (st) {
                "active", "running", "online" -> BadgeTone.Success
                "failed" -> BadgeTone.Danger
                "inactive", "stopped", "exited" -> BadgeTone.Neutral
                else -> BadgeTone.Warning
            }
            StatusBadge(stText, stTone)
            if (inst.read_only) StatusBadge("配置只读", BadgeTone.Warning)
        }
        Spacer(Modifier.height(8.dp))
        InfoRow("来源", sourceLabel(inst.source))
        if (inst.config_dir.isNotBlank()) InfoRow("配置目录", inst.config_dir)
        InfoRow("配置文件数", "${inst.config_files.size} 个")
        if (!inst.manageable) {
            Spacer(Modifier.height(4.dp))
            Text("该实例由外部来源发现，不支持部分管理操作", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (inst.note.isNotBlank()) {
            Spacer(Modifier.height(4.dp))
            Text(inst.note, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Spacer(Modifier.height(10.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.horizontalScroll(rememberScrollState())) {
            ActionChip(text = "配置", onClick = onOpenConfig, primary = true)
            if (!isViewer) {
                ActionChip(
                    text = "重启",
                    onClick = onRestart,
                    danger = true,
                    enabled = inst.restart_kind.isNotBlank() && !restarting,
                    busy = restarting,
                )
            }
            ActionChip(text = "连通性检查", onClick = onCheck)
        }
        if (inst.restart_kind.isBlank() && !isViewer) {
            Spacer(Modifier.height(4.dp))
            Text("当前实例缺少安全重启方式，重启按钮不可用", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun ConfigEditorDialog(ui: TunnelUiState, vm: TunnelViewModel) {
    val inst = ui.configInst ?: return
    var confirmSave by remember(ui.configFile) { mutableStateOf(false) }

    Dialog(
        onDismissRequest = { if (!ui.configSaving) vm.closeConfig() },
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            Column(Modifier.fillMaxSize()) {
                TopAppBar(
                    title = {
                        Column {
                            Text("编辑配置", fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
                            Text(inst.name, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                    },
                    navigationIcon = {
                        IconButton(onClick = { if (!ui.configSaving) vm.closeConfig() }) {
                            Icon(Icons.Outlined.Close, contentDescription = "关闭")
                        }
                    },
                )

                Column(
                    modifier = Modifier.weight(1f).verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    ui.configError?.let { ErrorBanner(it) }

                    if (ui.configReadOnly || inst.read_only) {
                        Surface(shape = RoundedCornerShape(8.dp), color = CluTheme.semantic.warningSoft) {
                            Text(
                                "只读模式：该实例配置仅允许查看，无法保存修改。${inst.note}",
                                modifier = Modifier.padding(10.dp),
                                fontSize = 12.sp,
                                color = CluTheme.semantic.warning,
                            )
                        }
                    }

                    if (ui.configFiles.isNotEmpty()) {
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text("配置文件（${ui.configFiles.size}）", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            Row(
                                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                ui.configFiles.forEach { f ->
                                    FileChip(
                                        name = shortFileName(f, ui.configFiles),
                                        selected = f == ui.configFile,
                                        onClick = { vm.selectConfigFile(f) },
                                    )
                                }
                            }
                            Text(ui.configFile, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                    }

                    if (ui.configLoading) {
                        LoadingBox(Modifier.height(260.dp), text = "正在读取配置文件...")
                    } else {
                        LabeledField(
                            value = ui.configContent,
                            onValueChange = { vm.onConfigContent(it) },
                            label = "配置内容",
                            singleLine = false,
                            minLines = 12,
                            enabled = !ui.configReadOnly && !inst.read_only && !ui.configSaving,
                        )
                    }
                }

                Surface(color = MaterialTheme.colorScheme.surface, tonalElevation = 3.dp) {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Column {
                            Text("保存后重启", fontSize = 12.sp, fontWeight = FontWeight.Medium)
                            if (inst.restart_kind.isBlank()) {
                                Text("不支持自动重启", fontSize = 10.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                        Spacer(Modifier.width(6.dp))
                        Switch(
                            checked = ui.configRestart,
                            onCheckedChange = { vm.onConfigRestart(it) },
                            enabled = !ui.configReadOnly && !inst.read_only && inst.restart_kind.isNotBlank() && !ui.configSaving,
                        )
                        Spacer(Modifier.weight(1f))
                        Button(
                            onClick = { confirmSave = true },
                            enabled = !ui.configLoading && !ui.configSaving && !ui.configReadOnly && !inst.read_only,
                        ) {
                            Text("保存配置")
                        }
                    }
                }
            }
        }
    }

    if (confirmSave) {
        ConfirmDialog(
            title = "确认保存配置",
            message = "确定写入配置文件？\n后端将自动备份并在语法校验失败时回滚${if (ui.configRestart && inst.restart_kind.isNotBlank()) "；保存后会重启服务。" else "，且本次不会重启服务。"}",
            confirmText = "保存",
            busy = ui.configSaving,
            onConfirm = {
                confirmSave = false
                vm.saveConfig()
            },
            onDismiss = { if (!ui.configSaving) confirmSave = false },
        )
    }
}

@Composable
private fun FileChip(name: String, selected: Boolean, onClick: () -> Unit) {
    Surface(
        onClick = onClick,
        shape = RoundedCornerShape(9.dp),
        color = if (selected) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant),
    ) {
        Text(
            name,
            modifier = Modifier.padding(horizontal = 11.dp, vertical = 6.dp),
            fontSize = 12.sp,
            color = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
            maxLines = 1,
        )
    }
}

@Composable
private fun CheckResultDialog(ui: TunnelUiState, onClose: () -> Unit) {
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text("连通性检查 · ${ui.checkTitle}", fontSize = 15.sp, fontWeight = FontWeight.Bold, maxLines = 2, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                if (ui.checkLoading) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        CircularProgressIndicator(Modifier.height(20.dp).width(20.dp), strokeWidth = 2.dp)
                        Spacer(Modifier.width(10.dp))
                        Text("正在检查实例连通性...", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                } else {
                    ui.checkError?.let { err ->
                        ErrorBanner(err)
                        if (!ui.checkIsRetunnel) {
                            Text(
                                "提示：后端的 retunnel/check 接口目前仅支持 ReTunnel（retunnel-server / retunnel-client）实例。",
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    val res = ui.checkResult
                    if (res != null) {
                        val ok = res.ok
                        Text(
                            if (ok) "检查通过" else "检查未通过",
                            fontSize = 14.sp,
                            fontWeight = FontWeight.Bold,
                            color = if (ok) CluTheme.semantic.success else CluTheme.semantic.danger,
                        )
                        CodeBlock(text = res.detail.ifBlank { "（无详细输出）" }, maxHeight = 320.dp)
                    }
                    if (!ui.checkIsRetunnel && ui.checkError == null) {
                        Text("当前实例非 ReTunnel 专属检查目标，结果仅供参考。", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onClose) { Text("关闭") }
        },
    )
}

private fun sourceLabel(source: String): String = when (source) {
    "panel" -> "面板软件商店"
    "system" -> "systemd 服务"
    "docker" -> "Docker 容器"
    "process" -> "系统进程"
    else -> source.ifBlank { "未知" }
}

private fun formatScannedAt(epochSec: Long): String = runCatching {
    SimpleDateFormat("MM-dd HH:mm:ss", Locale.getDefault()).format(Date(epochSec * 1000L))
}.getOrDefault("")

private fun shortFileName(path: String, all: List<String>): String {
    val base = path.substringAfterLast('/').ifBlank { path }
    val duplicates = all.count { it.substringAfterLast('/') == base }
    if (duplicates <= 1) return base
    val dir = path.removeSuffix(base).trimEnd('/').substringAfterLast('/')
    return if (dir.isBlank()) base else "$dir/$base"
}
