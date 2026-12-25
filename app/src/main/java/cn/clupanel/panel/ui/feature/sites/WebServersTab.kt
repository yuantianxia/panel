package cn.clupanel.panel.ui.feature.sites

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import cn.clupanel.panel.core.util.humanSize
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.StatusBadge

@Composable
internal fun WebServersTabContent(state: SitesUiState, vm: SitesViewModel) {
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        verticalArrangement = Arrangement.spacedBy(10.dp),
        contentPadding = PaddingValues(bottom = 24.dp),
    ) {
        state.wsErr?.takeIf { it.isNotBlank() }?.let { msg ->
            item { ErrorBanner(msg) }
        }
        when {
            state.wsLoading && state.webServers.isEmpty() -> item {
                LinearProgressIndicator(Modifier.fillMaxWidth().padding(vertical = 12.dp))
            }
            state.webServers.isEmpty() -> item {
                EmptyView(
                    title = if (!state.wsErr.isNullOrBlank()) "引擎状态加载失败" else "未检测到 Web 服务器引擎",
                    subtitle = if (!state.wsErr.isNullOrBlank()) "可下拉刷新重试" else "服务器支持 Nginx / OpenResty / Tengine / Caddy / Apache",
                    actionText = "重新加载",
                    onAction = { vm.loadWebServers() },
                )
            }
            else -> itemsIndexed(state.webServers, key = { idx, e -> "${e.name}-$idx" }) { _, engine ->
                val busy = engine.name in state.wsBusyNames
                EngineCard(engine = engine, isDefault = engine.name == state.webDefault, canWrite = state.canWrite, busy = busy, vm = vm)
            }
        }
    }
}

@Composable
private fun EngineCard(
    engine: cn.clupanel.panel.data.api.WebEngine,
    isDefault: Boolean,
    canWrite: Boolean,
    busy: Boolean,
    vm: SitesViewModel,
) {
    val title = engine.label.ifBlank { engine.name }
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = Icons.Outlined.Dns,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(20.dp),
            )
            Spacer(Modifier.width(8.dp))
            Column(modifier = Modifier.weight(1f)) {
                Text(title, fontSize = 15.sp, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(engine.name, fontSize = 11.sp, fontFamily = FontFamily.Monospace, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (isDefault) StatusBadge(text = "默认引擎", tone = BadgeTone.Info, modifier = Modifier.padding(end = 4.dp))
            StatusBadge(text = if (engine.installed) "已安装" else "未安装", tone = if (engine.installed) BadgeTone.Success else BadgeTone.Neutral)
            if (engine.installed) {
                Spacer(Modifier.width(4.dp))
                StatusBadge(
                    text = when {
                        !engine.running_known -> "状态未知"
                        engine.running -> "运行中"
                        else -> "已停止"
                    },
                    tone = when {
                        !engine.running_known -> BadgeTone.Warning
                        engine.running -> BadgeTone.Success
                        else -> BadgeTone.Neutral
                    },
                )
            }
        }

        Spacer(Modifier.height(8.dp))
        Text(
            text = buildString {
                append("版本：").append(engine.version.ifBlank { "-" })
                if (engine.conf_dir.isNotBlank()) append("  ·  目录：").append(engine.conf_dir)
            },
            fontSize = 12.sp,
            fontFamily = FontFamily.Monospace,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
        if (engine.installed && !engine.conf_dir_ok && engine.conf_dir.isNotBlank()) {
            Spacer(Modifier.height(4.dp))
            Text("配置目录尚不存在（创建站点或初始化后生成）：${engine.conf_dir}", fontSize = 11.sp, color = MaterialTheme.colorScheme.error)
        }
        if (engine.unit.isNotBlank()) {
            Text("Systemd 服务：${engine.unit}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }

        Spacer(Modifier.height(10.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            ActionChip(
                text = "配置文件",
                onClick = { vm.openEngineConfigs(engine) },
                primary = true,
                enabled = engine.installed,
            )
            if (!engine.installed) {
                Text("安装引擎请使用 Web 端或软件商店", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }

        if (canWrite && engine.installed) {
            Spacer(Modifier.height(8.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                ActionChip(text = "启动", onClick = { vm.requestEngineAction(engine, "start") }, enabled = !busy, primary = !engine.running)
                ActionChip(text = "停止", onClick = { vm.requestEngineAction(engine, "stop") }, enabled = !busy, danger = true)
                ActionChip(text = "重启", onClick = { vm.requestEngineAction(engine, "restart") }, enabled = !busy)
            }
            Spacer(Modifier.height(6.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), modifier = Modifier.fillMaxWidth()) {
                ActionChip(text = "重载配置", onClick = { vm.requestEngineAction(engine, "reload") }, enabled = !busy)
                ActionChip(text = "设为默认并启动", onClick = { vm.requestEngineAction(engine, "activate") }, enabled = !busy, busy = busy)
            }
        }
    }
}

@Composable
internal fun WebConfigDialog(state: SitesUiState, vm: SitesViewModel) {
    if (state.configEngineName == null) return
    val currentFile = state.configFiles.firstOrNull { "${it.dir}/${it.file}" == state.selectedConfigKey }

    AlertDialog(
        onDismissRequest = { vm.closeEngineConfigs() },
        title = { Text("配置文件 · ${state.configEngineLabel}", fontSize = 16.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                // 保存/读取错误固定放在内容首行，语法检查失败后端已自动回滚
                state.configErr?.takeIf { it.isNotBlank() }?.let { ErrorBanner(it) }
                state.configFilesErr?.takeIf { it.isNotBlank() }?.let { ErrorBanner(it) }

                if (state.configFilesLoading) LinearProgressIndicator(Modifier.fillMaxWidth())
                Row(
                    modifier = Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    state.configFiles.forEach { f ->
                        val key = "${f.dir}/${f.file}"
                        ActionChip(
                            text = f.file + if (f.managed) " (站点)" else "",
                            onClick = { vm.selectConfigFile(f) },
                            primary = state.selectedConfigKey == key,
                            enabled = !state.configContentLoading,
                        )
                    }
                    if (state.configFiles.isEmpty() && !state.configFilesLoading) {
                        Text("未找到可编辑的配置文件", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }

                state.configSaveNote?.let { (pending, note) ->
                    Text(
                        text = note,
                        fontSize = 12.sp,
                        color = if (pending) MaterialTheme.colorScheme.tertiary else MaterialTheme.colorScheme.primary,
                    )
                }

                Surface(
                    shape = MaterialTheme.shapes.small,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    OutlinedTextField(
                        value = state.configContent,
                        onValueChange = { vm.setConfigDraft(it) },
                        modifier = Modifier.fillMaxWidth().height(280.dp),
                        textStyle = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 12.sp),
                        placeholder = {
                            Text(
                                if (state.configContentLoading) "正在加载配置内容…" else "选择上方配置文件以编辑内容",
                                fontSize = 12.sp,
                            )
                        },
                        enabled = currentFile != null && !state.configContentLoading,
                    )
                }

                currentFile?.let { f ->
                    Text(
                        "${f.dir}/${f.file} · ${humanSize(f.size)} · ${f.time}" + if (f.managed) "（面板站点生成配置，建议优先用「编辑配置」修改站点）" else "",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        },
        confirmButton = {
            if (state.canWrite) {
                TextButton(
                    onClick = { vm.requestSaveConfig() },
                    enabled = currentFile != null && !state.configContentLoading && !state.configSaving,
                ) {
                    Text(if (state.configSaving) "保存中…" else "保存并重载配置", fontSize = 13.sp)
                }
            }
        },
        dismissButton = {
            TextButton(onClick = { vm.closeEngineConfigs() }, enabled = !state.configSaving) { Text("关闭") }
        },
    )
}
