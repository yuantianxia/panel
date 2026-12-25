@file:OptIn(ExperimentalLayoutApi::class)

package cn.clupanel.panel.ui.feature.docker

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import cn.clupanel.panel.data.api.DockerComposeUpgradeResult
import cn.clupanel.panel.data.api.DockerNetworkInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.theme.CluTheme
import cn.clupanel.panel.ui.theme.MonoFont
import kotlinx.serialization.json.JsonPrimitive

// ---- 日志弹窗 ----

@Composable
internal fun DockerLogDialog(
    state: DockerUiState,
    onClose: () -> Unit,
    onTailChange: (Int) -> Unit,
    onReload: () -> Unit,
) {
    val name = state.logTarget ?: return
    AlertDialog(
        onDismissRequest = onClose,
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
                        onClick = { onTailChange(200) },
                        primary = state.logTail == 200,
                        enabled = !state.logLoading,
                    )
                    ActionChip(
                        text = "最近 500 行",
                        onClick = { onTailChange(500) },
                        primary = state.logTail == 500,
                        enabled = !state.logLoading,
                    )
                    Spacer(Modifier.weight(1f))
                    TextButton(onClick = onReload, enabled = !state.logLoading) {
                        Text("刷新", fontSize = 13.sp)
                    }
                }
                if (state.logLoading) LinearProgressIndicator(Modifier.fillMaxWidth())
                if (!state.logErr.isNullOrBlank()) {
                    ErrorBanner(state.logErr)
                    TextButton(onClick = onReload) { Text("重试") }
                }
                CodeBlock(text = state.logText, maxHeight = 360.dp)
            }
        },
        confirmButton = { TextButton(onClick = onClose) { Text("关闭") } },
    )
}

// ---- 容器详情弹窗 ----

@Composable
internal fun DockerDetailDialog(
    state: DockerUiState,
    onClose: () -> Unit,
    onReloadStats: () -> Unit,
    onOpenProxy: (String) -> Unit,
    onOpenCompose: (String) -> Unit,
) {
    val name = state.detailTarget ?: return
    val detail = state.detail
    AlertDialog(
        onDismissRequest = onClose,
        title = { Text("容器详情 · $name", maxLines = 1, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(
                modifier = Modifier.verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (state.detailLoading) {
                    LinearProgressIndicator(Modifier.fillMaxWidth())
                    Text("正在读取容器 inspect 信息…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                if (!state.detailErr.isNullOrBlank()) ErrorBanner(state.detailErr)
                if (detail != null) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        StatusBadge(
                            text = detail.status.ifBlank { "未知" },
                            tone = if (detail.status.equals("running", ignoreCase = true)) BadgeTone.Success else BadgeTone.Neutral,
                        )
                        if (detail.project.isNotBlank()) StatusBadge(text = "Compose: ${detail.project}", tone = BadgeTone.Info)
                    }
                    InfoRow(label = "镜像", value = detail.image)
                    InfoRow(label = "容器 ID", value = detail.id.take(12).ifBlank { "-" })
                    InfoRow(label = "IP 地址", value = detail.ip.ifBlank { "-" })
                    if (detail.ip6.isNotBlank()) InfoRow(label = "IPv6 地址", value = detail.ip6)
                    InfoRow(label = "重启策略", value = detail.restartPolicy.ifBlank { "-" })
                    InfoRow(label = "编排项目", value = detail.project.ifBlank { "非 Compose 容器" })
                    InfoRow(label = "创建时间", value = fmtTime(detail.created))
                    InfoRow(label = "启动时间", value = fmtTime(detail.startedAt))
                    if (detail.finishedAt.isNotBlank() && !detail.finishedAt.startsWith("0001-")) {
                        InfoRow(label = "停止时间", value = fmtTime(detail.finishedAt))
                    }

                    Spacer(Modifier.height(4.dp))
                    Text("端口映射（宿主 -> 容器）", fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                    if (detail.ports.isEmpty()) {
                        Text("暂无端口映射", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    } else {
                        detail.ports.forEach { p ->
                            val host = listOf(p.hostIp.ifBlank { "0.0.0.0" }, p.hostPort).filter { it.isNotBlank() }.joinToString(":")
                            Text(
                                text = "$host  ->  ${p.containerPort}",
                                fontSize = 12.sp,
                                fontFamily = MonoFont,
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                        }
                    }

                    Spacer(Modifier.height(4.dp))
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(
                            "资源占用快照",
                            fontSize = 13.sp,
                            fontWeight = FontWeight.SemiBold,
                            modifier = Modifier.weight(1f),
                        )
                        if (detail.status.equals("running", ignoreCase = true)) {
                            ActionChip(text = "刷新指标", onClick = onReloadStats, busy = state.detailStatsLoading)
                        }
                    }
                    if (state.detailStatsLoading) LinearProgressIndicator(Modifier.fillMaxWidth())
                    val statsLines = statsEntries(state.detailStats)
                    if (statsLines.isEmpty()) {
                        Text(
                            text = if (detail.status.equals("running", ignoreCase = true)) "暂无统计数据，可点击刷新指标重试" else "容器未运行，无实时资源统计",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    } else {
                        statsLines.forEach { (label, value) ->
                            InfoRow(label = label, value = value)
                        }
                    }

                    Spacer(Modifier.height(4.dp))
                    Text("挂载列表", fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                    if (!state.detailMountsErr.isNullOrBlank()) ErrorBanner(state.detailMountsErr)
                    if (state.detailMounts.isEmpty() && state.detailMountsErr.isNullOrBlank()) {
                        Text("无挂载目录或存储卷", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    state.detailMounts.forEach { m ->
                        PanelCard(contentPadding = 10.dp) {
                            Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                StatusBadge(text = m.type.ifBlank { "mount" }, tone = BadgeTone.Neutral)
                                if (m.volumeName.isNotBlank()) {
                                    Text("卷名：${m.volumeName}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            }
                            Spacer(Modifier.height(4.dp))
                            Text(
                                text = "${m.source.ifBlank { "-" }} -> ${m.destination}",
                                fontSize = 11.sp,
                                fontFamily = MonoFont,
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                        }
                    }

                    if (!state.isViewer) {
                        Spacer(Modifier.height(4.dp))
                        FlowRow(
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            if (detail.status.equals("running", ignoreCase = true)) {
                                ActionChip(
                                    text = "一键反向代理",
                                    onClick = { onOpenProxy(name) },
                                    primary = true,
                                )
                            }
                            if (detail.project.isNotBlank()) {
                                ActionChip(
                                    text = "查看/编辑 Compose",
                                    onClick = { onOpenCompose(detail.project) },
                                )
                            }
                        }
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onClose) { Text("关闭") } },
    )
}

private val STAT_LABELS = listOf(
    "CPUPerc" to "CPU 使用率",
    "MemUsage" to "内存用量",
    "MemPerc" to "内存占比",
    "NetIO" to "网络 IO（入/出）",
    "BlockIO" to "磁盘 IO（读/写）",
    "PIDs" to "进程数",
)
private val STAT_SKIP_KEYS = setOf("Container", "Name", "ID")

/** 从 docker stats 单对象 JsonObject 提取可读指标（优先常用键，其余非空指标兜底）。 */
private fun statsEntries(obj: kotlinx.serialization.json.JsonObject?): List<Pair<String, String>> {
    if (obj == null) return emptyList()
    val out = mutableListOf<Pair<String, String>>()
    val used = mutableSetOf<String>()
    for ((key, label) in STAT_LABELS) {
        val v = obj[key]
        if (v is JsonPrimitive && v.content.isNotBlank()) {
            out.add(label to v.content)
            used.add(key)
        }
    }
    for ((k, v) in obj) {
        if (k in used || k in STAT_SKIP_KEYS || k in STAT_LABELS.map { it.first }) continue
        if (v is JsonPrimitive && v.content.isNotBlank()) {
            out.add(k to v.content)
            used.add(k)
            if (out.size >= 12) break
        }
    }
    return out
}

private fun fmtTime(raw: String): String {
    if (raw.isBlank() || raw.startsWith("0001-")) return "-"
    // ISO-8601 2026-12-25T08:30:00.123456789Z -> 2026-12-25 08:30:00
    val cleaned = raw.replace('T', ' ')
    return if (cleaned.length >= 19) cleaned.substring(0, 19) else cleaned
}

// ---- 一键反向代理弹窗 ----

@Composable
internal fun DockerReverseProxyDialog(
    state: DockerUiState,
    onDismiss: () -> Unit,
    onDomainChange: (String) -> Unit,
    onSelectPort: (Int?) -> Unit,
    onSubmit: () -> Unit,
    onRetryPreview: () -> Unit,
    onGoSites: () -> Unit,
) {
    val target = state.proxyTarget ?: return
    val result = state.proxyResult
    if (result != null) {
        FormDialog(
            title = "反向代理已创建",
            onDismiss = onDismiss,
            onConfirm = {
                onDismiss()
                onGoSites()
            },
            confirmText = "前往网站页查看",
            dismissText = "完成",
        ) {
            StatusBadge(text = "创建成功", tone = BadgeTone.Success)
            InfoRow(label = "站点名称", value = result.site)
            InfoRow(label = "反代目标", value = result.upstream)
            if (result.message.isNotBlank()) {
                Text(result.message, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        return
    }

    FormDialog(
        title = "一键反向代理 · $target",
        onDismiss = onDismiss,
        onConfirm = onSubmit,
        confirmText = "创建反代站点",
        busy = state.proxyBusy,
        confirmEnabled = !state.proxyLoading && state.proxyDomain.isNotBlank(),
        errorText = state.proxyErr,
    ) {
        if (state.proxyLoading) {
            LinearProgressIndicator(Modifier.fillMaxWidth())
            Text("正在获取容器已发布端口…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        } else {
            if (state.proxyPorts.isEmpty()) {
                ErrorBanner("未检测到容器已发布的 TCP 端口，反代要求容器先映射端口且处于运行中")
            } else {
                Text(
                    "容器已发布端口：${state.proxyPorts.joinToString(", ")}",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            TextButton(onClick = onRetryPreview) { Text("重新获取端口", fontSize = 12.sp) }
        }

        LabeledField(
            value = state.proxyDomain,
            onValueChange = onDomainChange,
            label = "绑定域名",
            placeholder = "例如 app.example.com",
            supportingText = "需将域名解析到本服务器；仅运行中的容器支持反代",
            enabled = !state.proxyBusy,
        )

        if (state.proxyPorts.isNotEmpty()) {
            Text("选择容器端口（反代至 http://127.0.0.1:端口）", fontSize = 12.sp, fontWeight = FontWeight.Medium)
            FlowRow(
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                state.proxyPorts.forEach { p ->
                    ActionChip(
                        text = p.toString(),
                        onClick = { onSelectPort(p) },
                        primary = state.proxyPort == p,
                        enabled = !state.proxyBusy,
                    )
                }
            }
        }
    }
}

// ---- Compose 编辑器弹窗 ----

@Composable
internal fun DockerComposeEditorDialog(
    state: DockerUiState,
    onDismiss: () -> Unit,
    onContentChange: (String) -> Unit,
    onSaveRequest: () -> Unit,
) {
    val target = state.composeTarget ?: return
    FormDialog(
        title = "编排文件 · $target",
        onDismiss = onDismiss,
        onConfirm = onSaveRequest,
        confirmText = "保存并 up -d",
        busy = state.composeSaving,
        confirmEnabled = !state.composeLoading && state.composeContent.isNotBlank(),
        errorText = state.composeErr,
    ) {
        if (state.composeLoading) {
            LinearProgressIndicator(Modifier.fillMaxWidth())
            Text("正在读取编排文件…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        } else {
            LabeledField(
                value = state.composeContent,
                onValueChange = onContentChange,
                label = "docker-compose.yml",
                singleLine = false,
                minLines = 10,
                modifier = Modifier.heightIn(min = 200.dp),
                supportingText = "保存后写入 compose 文件并执行 docker compose up -d",
                enabled = !state.composeSaving,
            )
        }
    }
}

// ---- 部署新 Compose 栈弹窗 ----

@Composable
internal fun DockerComposeDeployDialog(
    state: DockerUiState,
    onDismiss: () -> Unit,
    onNameChange: (String) -> Unit,
    onContentChange: (String) -> Unit,
    onCpuChange: (String) -> Unit,
    onMemChange: (String) -> Unit,
    onConfirm: () -> Unit,
) {
    FormDialog(
        title = "部署新 Compose 栈",
        onDismiss = onDismiss,
        onConfirm = onConfirm,
        confirmText = "部署并启动",
        busy = state.deployBusy,
        confirmEnabled = state.deployName.isNotBlank() && state.deployContent.contains("services:"),
        errorText = state.deployErr,
    ) {
        LabeledField(
            value = state.deployName,
            onValueChange = onNameChange,
            label = "实例名称",
            placeholder = "例如 mywebapp",
            supportingText = "3-40 位小写字母、数字或短横线（-），首尾须为字母或数字；不可与已有实例同名",
            enabled = !state.deployBusy,
        )
        LabeledField(
            value = state.deployContent,
            onValueChange = onContentChange,
            label = "Compose YAML",
            singleLine = false,
            minLines = 8,
            supportingText = "需包含 services: 段，部署过程可能耗时较长",
            enabled = !state.deployBusy,
        )
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            LabeledField(
                value = state.deployCpu,
                onValueChange = onCpuChange,
                label = "CPU 限额（可选）",
                placeholder = "如 0.5",
                supportingText = "0.1~16",
                modifier = Modifier.weight(1f),
                enabled = !state.deployBusy,
            )
            LabeledField(
                value = state.deployMem,
                onValueChange = onMemChange,
                label = "内存限额（可选）",
                placeholder = "如 512m",
                supportingText = "64m/128m/256m/512m/1g/2g/4g",
                modifier = Modifier.weight(1f),
                enabled = !state.deployBusy,
            )
        }
    }
}

// ---- Compose 升级结果 / 历史弹窗 ----

@Composable
internal fun DockerComposeUpgradeResultDialog(
    title: String,
    result: DockerComposeUpgradeResult?,
    onDismiss: () -> Unit,
) {
    if (result == null) return
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("编排升级结果 · $title", maxLines = 1, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                    StatusBadge(
                        text = if (result.changed) "检测到变更并已重建" else "无镜像或容器变更",
                        tone = if (result.changed) BadgeTone.Success else BadgeTone.Info,
                    )
                    if (result.updatedAt.isNotBlank()) {
                        Text(result.updatedAt, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                Text("拉取与重建输出：", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                CodeBlock(text = result.output.ifBlank { "（无输出）" }, maxHeight = 260.dp)
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text("知道了") } },
    )
}

@Composable
internal fun DockerComposeHistoryDialog(
    state: DockerUiState,
    onDismiss: () -> Unit,
) {
    val target = state.historyTarget ?: return
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("更新历史 · $target", maxLines = 1, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (state.historyLoading) LinearProgressIndicator(Modifier.fillMaxWidth())
                if (!state.historyErr.isNullOrBlank()) ErrorBanner(state.historyErr)
                if (!state.historyLoading && state.historyItems.isEmpty() && state.historyErr.isNullOrBlank()) {
                    Text("暂无更新记录（仅记录通过面板执行的「升级更新」）", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Column(
                    modifier = Modifier.heightIn(max = 360.dp).verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    state.historyItems.forEach { item ->
                        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                            Text(item.at.ifBlank { "-" }, fontSize = 13.sp, modifier = Modifier.weight(1f), fontFamily = MonoFont)
                            StatusBadge(
                                text = if (item.changed) "有更新" else "无变更",
                                tone = if (item.changed) BadgeTone.Success else BadgeTone.Neutral,
                            )
                        }
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text("关闭") } },
    )
}

// ---- 网络新建 / 成员弹窗 ----

@Composable
internal fun DockerNetworkCreateDialog(
    state: DockerUiState,
    onDismiss: () -> Unit,
    onNameChange: (String) -> Unit,
    onDriverChange: (String) -> Unit,
    onConfirm: () -> Unit,
) {
    FormDialog(
        title = "新建 Docker 网络",
        onDismiss = onDismiss,
        onConfirm = onConfirm,
        confirmText = "创建",
        busy = state.networkCreateBusy,
        confirmEnabled = state.networkName.isNotBlank() && state.networkDriver.isNotBlank(),
        errorText = state.networkCreateErr,
    ) {
        LabeledField(
            value = state.networkName,
            onValueChange = onNameChange,
            label = "网络名称",
            placeholder = "例如 myapp-net",
            supportingText = "3-40 位小写字母、数字或短横线（-），首尾须为字母或数字",
            enabled = !state.networkCreateBusy,
        )
        LabeledField(
            value = state.networkDriver,
            onValueChange = onDriverChange,
            label = "网络驱动",
            supportingText = "默认 bridge，可选 macvlan / ipvlan 等",
            enabled = !state.networkCreateBusy,
        )
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            listOf("bridge", "macvlan", "ipvlan").forEach { drv ->
                ActionChip(
                    text = drv,
                    onClick = { onDriverChange(drv) },
                    primary = state.networkDriver == drv,
                    enabled = !state.networkCreateBusy,
                )
            }
        }
    }
}

@Composable
internal fun DockerNetworkMembersDialog(
    target: String?,
    members: List<cn.clupanel.panel.data.api.DockerNetworkMember>,
    loading: Boolean,
    err: String?,
    onDismiss: () -> Unit,
) {
    if (target == null) return
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("网络成员 · $target", maxLines = 1, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (loading) LinearProgressIndicator(Modifier.fillMaxWidth())
                if (!err.isNullOrBlank()) ErrorBanner(err)
                if (!loading && members.isEmpty() && err.isNullOrBlank()) {
                    Text("当前网络下暂无容器接入", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Column(
                    modifier = Modifier.heightIn(max = 360.dp).verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    members.forEach { m ->
                        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                            Text(m.name, fontSize = 13.sp, modifier = Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Spacer(Modifier.width(8.dp))
                            Text(m.ip.ifBlank { "-" }, fontSize = 12.sp, fontFamily = MonoFont, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text("关闭") } },
    )
}

// ---- 存储卷详情弹窗 ----

@Composable
internal fun DockerVolumeDetailDialog(
    state: DockerUiState,
    onDismiss: () -> Unit,
    onDelete: (String) -> Unit,
) {
    val target = state.volumeDetailTarget ?: return
    val detail = state.volumeDetail
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("存储卷详情", maxLines = 1, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (state.volumeDetailLoading) LinearProgressIndicator(Modifier.fillMaxWidth())
                if (!state.volumeDetailErr.isNullOrBlank()) ErrorBanner(state.volumeDetailErr)
                if (detail != null) {
                    Column(
                        modifier = Modifier.verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        InfoRow(label = "卷名", value = detail.name)
                        InfoRow(label = "驱动", value = detail.driver.ifBlank { "-" })
                        Text("挂载点：", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(detail.mountpoint.ifBlank { "-" }, fontSize = 12.sp, fontFamily = MonoFont)
                        Spacer(Modifier.height(4.dp))
                        Text("占用容器（${detail.containers.size}）", fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                        if (detail.containers.isEmpty()) {
                            Text("当前没有容器挂载此存储卷", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        } else {
                            Text(
                                "该卷正在被容器占用，需先删除占用容器后才能删除存储卷。",
                                fontSize = 12.sp,
                                color = CluTheme.semantic.warning,
                            )
                            detail.containers.forEach { cname ->
                                Text("• $cname", fontSize = 12.sp, fontFamily = MonoFont)
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                if (!state.isViewer && detail != null) {
                    TextButton(
                        onClick = { onDelete(detail.name) },
                        enabled = detail.name !in state.volumeBusy,
                    ) {
                        Text("删除卷", color = MaterialTheme.colorScheme.error, fontSize = 13.sp)
                    }
                }
                TextButton(onClick = onDismiss) { Text("关闭") }
            }
        },
    )
}

// ---- 统一确认弹窗集合 ----

@Composable
internal fun DockerConfirmDialogs(
    state: DockerUiState,
    deleteContainerName: String?,
    onCancelDeleteContainer: () -> Unit,
    onConfirmDeleteContainer: () -> Unit,
    pruneConfirm: Boolean,
    onCancelPrune: () -> Unit,
    onConfirmPrune: () -> Unit,
    onCancelNetworkDelete: () -> Unit,
    onConfirmNetworkDelete: () -> Unit,
    onCancelVolumeDelete: () -> Unit,
    onConfirmVolumeDelete: () -> Unit,
    vmCallbacks: DockerVmConfirmCallbacks,
) {
    if (deleteContainerName != null) {
        ConfirmDialog(
            title = "删除容器 $deleteContainerName？",
            message = "将强制删除容器「$deleteContainerName」（force=true），容器内未持久化的数据将一并丢失且不可恢复。",
            confirmText = "强制删除",
            danger = true,
            busy = state.containerBusy.containsKey(deleteContainerName),
            onConfirm = onConfirmDeleteContainer,
            onDismiss = onCancelDeleteContainer,
        )
    }

    if (pruneConfirm) {
        ConfirmDialog(
            title = "清理未使用镜像？",
            message = "将执行 docker image prune -af 删除所有未被容器使用的镜像（prune force=1），此操作不可恢复。",
            confirmText = "确认清理",
            danger = true,
            busy = state.pruneBusy,
            onConfirm = onConfirmPrune,
            onDismiss = onCancelPrune,
        )
    }

    if (state.confirmComposeSave) {
        ConfirmDialog(
            title = "保存并应用编排？",
            message = "将写入实例「${state.composeTarget.orEmpty()}」的 docker-compose.yml 并立即执行 docker compose up -d，相关容器可能被重建。是否继续？",
            confirmText = "保存并执行",
            busy = state.composeSaving,
            onConfirm = vmCallbacks.onConfirmComposeSave,
            onDismiss = vmCallbacks.onCancelComposeSave,
        )
    }

    state.upgradeConfirmTarget?.let { name ->
        ConfirmDialog(
            title = "升级 Compose 实例 $name？",
            message = "将从仓库拉取最新镜像并执行 docker compose up -d 重建变更的容器。拉取大镜像可能耗时较久，请耐心等待。",
            confirmText = "拉取并更新",
            busy = state.upgradeBusyName != null,
            onConfirm = vmCallbacks.onConfirmUpgrade,
            onDismiss = vmCallbacks.onCancelUpgrade,
        )
    }

    val netDelete: DockerNetworkInfo? = state.deleteNetworkTarget
    if (netDelete != null) {
        ConfirmDialog(
            title = "删除网络 ${netDelete.name}？",
            message = "将执行 docker network rm 删除网络「${netDelete.name}」。若有容器仍接入该网络，删除将失败。",
            confirmText = "删除网络",
            danger = true,
            busy = netDelete.name in state.networkBusy,
            onConfirm = onConfirmNetworkDelete,
            onDismiss = onCancelNetworkDelete,
        )
    }

    state.deleteVolumeTarget?.let { name ->
        ConfirmDialog(
            title = "删除存储卷 $name？",
            message = "即将删除存储卷「$name」，删除后数据不可恢复！若存储卷正被容器占用，请先删除相关容器。",
            confirmText = "确认删除（不可恢复）",
            danger = true,
            busy = name in state.volumeBusy,
            onConfirm = onConfirmVolumeDelete,
            onDismiss = onCancelVolumeDelete,
        )
    }
}

internal class DockerVmConfirmCallbacks(
    val onConfirmComposeSave: () -> Unit,
    val onCancelComposeSave: () -> Unit,
    val onConfirmUpgrade: () -> Unit,
    val onCancelUpgrade: () -> Unit,
)
