package cn.clupanel.panel.ui.feature.mc

import androidx.compose.foundation.clickable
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
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.core.util.fmtUptime
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.McServerItem
import cn.clupanel.panel.data.api.McTask
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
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
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.theme.MonoFont

private val ConsoleBg = Color(0xFF0F172A)
private val ConsoleFg = Color(0xFFE2E8F0)
private val ConsoleHeaderBg = Color(0xFF1E293B)

@Composable
fun McScreen(server: ServerInfo, onBack: () -> Unit) {
    val vm: McViewModel = screenViewModel(key = "mc-${server.host}") { McViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    PageScaffold(
        title = "MC 开服",
        subtitle = "${ui.servers.size} 个实例 · ${ui.servers.count { it.running }} 运行中",
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refreshAll(manual = true) },
        actions = {
            IconButton(onClick = { vm.refreshAll(manual = true) }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
            if (ui.canWrite) {
                Spacer(Modifier.width(4.dp))
                ActionChip(text = "新建服务器", onClick = vm::openCreate, primary = true)
            }
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            SegmentedTabs(
                options = listOf("服务器", "安装任务"),
                selectedIndex = ui.tab,
                onSelect = vm::selectTab,
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
            )
            if (ui.tab == 0) {
                ServersTab(ui = ui, vm = vm)
            } else {
                TasksTab(ui = ui, vm = vm)
            }
        }
    }

    if (ui.createOpen) {
        McCreateDialog(ui = ui, vm = vm)
    }
    if (ui.backupTarget != null) {
        McBackupDialog(ui = ui, vm = vm)
    }
    if (ui.deleteTarget != null) {
        McDeleteDialog(ui = ui, vm = vm)
    }
    val restart = ui.restartTarget
    if (restart != null) {
        ConfirmDialog(
            title = "重启实例",
            message = "确认重启「${restart.server.name}」？重启期间在线玩家会短暂断线。",
            confirmText = "重启",
            danger = false,
            busy = restart.server.id in ui.busyIds,
            onConfirm = vm::confirmRestart,
            onDismiss = vm::dismissRestart,
        )
    }
    if (ui.console.open) {
        McConsoleDialog(ui = ui, vm = vm)
    }
}

@Composable
private fun ServersTab(ui: McUiState, vm: McViewModel) {
    Box(Modifier.fillMaxSize()) {
        when {
            ui.loading && ui.servers.isEmpty() -> LoadingBox(text = "加载实例列表…")
            ui.error != null && ui.servers.isEmpty() ->
                ErrorView(message = ui.error.orEmpty(), onRetry = { vm.refreshAll(manual = true) })
            ui.servers.isEmpty() -> EmptyView(
                title = "还没有 MC 实例",
                subtitle = "选择核心与版本一键安装，自动准备 Java 环境、配置 EULA 并下载核心",
                actionText = if (ui.canWrite) "新建服务器" else null,
                onAction = if (ui.canWrite) vm::openCreate else null,
            )
            else -> LazyColumn(
                modifier = Modifier.fillMaxSize(),
                contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 4.dp, bottom = 24.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                if (ui.error != null) {
                    item(key = "err") {
                        ErrorBanner(message = ui.error.orEmpty(), modifier = Modifier.padding(bottom = 8.dp))
                    }
                }
                itemsIndexed(ui.servers, key = { idx, it -> "${it.server.id}-$idx" }) { _, item ->
                    McServerCard(item = item, ui = ui, vm = vm)
                }
            }
        }
    }
}

@Composable
private fun McServerCard(item: McServerItem, ui: McUiState, vm: McViewModel) {
    val s = item.server
    var moreOpen by remember { mutableStateOf(false) }
    val installing = item.task != null || s.status == "installing"
    val (statusLabel, statusTone) = when {
        installing -> "安装中" to BadgeTone.Info
        item.running || s.status == "running" -> "运行中" to BadgeTone.Success
        s.status == "error" -> "异常" to BadgeTone.Danger
        else -> "已停止" to BadgeTone.Neutral
    }
    val busy = s.id in ui.busyIds
    val fwBusy = s.id in ui.firewallBusyIds

    PanelCard(modifier = Modifier.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(s.name, fontSize = 16.sp, fontWeight = FontWeight.Bold, maxLines = 1)
                Spacer(Modifier.height(4.dp))
                Text(
                    text = "${s.core} ${s.mc_version}" + (if (s.core_version.isNotBlank()) " (${s.core_version})" else ""),
                    fontSize = 12.sp,
                    fontFamily = MonoFont,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Spacer(Modifier.width(8.dp))
            StatusBadge(text = statusLabel, tone = statusTone)
        }

        Spacer(Modifier.height(8.dp))
        InfoRow(label = "端口", value = "${s.port}" + if (s.kind == "bedrock") " (UDP)" else "")
        InfoRow(label = "内存", value = "${s.min_mem} – ${s.max_mem} MB")
        InfoRow(label = "Java 主版本", value = if (s.java_major > 0) "Java ${s.java_major}" else "自动")
        InfoRow(label = "运行时长", value = if (item.running) fmtUptime(item.uptime) else "-")
        if (s.offline_mode) {
            InfoRow(label = "正版验证", value = "离线模式（已关闭）", valueColor = MaterialTheme.colorScheme.primary)
        }

        val task = item.task
        if (task != null) {
            Spacer(Modifier.height(8.dp))
            Text(
                text = "${task.step.ifBlank { "安装中" }} · ${task.progress}%",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.primary,
            )
            Spacer(Modifier.height(4.dp))
            LinearProgressIndicator(
                progress = { (task.progress.coerceIn(0, 100)) / 100f },
                modifier = Modifier.fillMaxWidth(),
            )
        } else if (s.status == "error" && s.last_exit.isNotBlank()) {
            Spacer(Modifier.height(6.dp))
            Text(s.last_exit, fontSize = 12.sp, color = MaterialTheme.colorScheme.error)
        } else if (!item.running && s.last_exit.isNotBlank()) {
            Spacer(Modifier.height(6.dp))
            Text("上次退出：${s.last_exit}", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }

        Spacer(Modifier.height(12.dp))
        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            ActionChip(text = "控制台", onClick = { vm.openConsole(item) }, primary = item.running)
            if (ui.canWrite) {
                if (item.running) {
                    ActionChip(text = "停止", onClick = { vm.lifecycle(s.id, "stop") }, enabled = !busy, busy = busy)
                    ActionChip(text = "重启", onClick = { vm.requestRestart(item) }, enabled = !busy)
                } else {
                    ActionChip(text = "启动", onClick = { vm.lifecycle(s.id, "start") }, enabled = !busy && !installing, primary = !installing)
                }
                ActionChip(text = if (moreOpen) "收起" else "更多", onClick = { moreOpen = !moreOpen })
            }
        }

        if (moreOpen && ui.canWrite) {
            Spacer(Modifier.height(8.dp))
            Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                ActionChip(text = "放行防火墙", onClick = { vm.openFirewall(s.id) }, enabled = !fwBusy, busy = fwBusy)
                ActionChip(text = "创建定时备份", onClick = { vm.openBackup(s) }, enabled = !installing)
                ActionChip(text = "删除服务器", onClick = { vm.openDelete(s) }, danger = true, enabled = !installing)
            }
        }
    }
}

@Composable
private fun TasksTab(ui: McUiState, vm: McViewModel) {
    Box(Modifier.fillMaxSize()) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = androidx.compose.foundation.layout.PaddingValues(
                start = 16.dp, end = 16.dp, top = 4.dp, bottom = 24.dp,
            ),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item(key = "header") {
                SectionHeader(
                    title = "安装任务（内存态，最多保留近期记录）",
                    trailing = {
                        ActionChip(text = "手动刷新", onClick = { vm.refreshAll(manual = true) }, busy = ui.refreshing)
                    },
                    modifier = Modifier.padding(bottom = 4.dp),
                )
            }
            if (ui.tasksError != null) {
                item(key = "tasksErr") { ErrorBanner(message = ui.tasksError.orEmpty()) }
            }
            if (ui.tasks.isEmpty() && !ui.refreshing) {
                item(key = "emptyTasks") {
                    EmptyView(
                        title = "暂无安装任务",
                        subtitle = "新建服务器后会自动生成异步安装任务并实时轮询进度",
                        actionText = "刷新",
                        onAction = { vm.refreshAll(manual = true) },
                    )
                }
            }
            itemsIndexed(ui.tasks, key = { idx, it -> "${it.id}-$idx" }) { _, t ->
                McTaskCard(t)
            }
        }
    }
}

@Composable
private fun McTaskCard(t: McTask) {
    val (label, tone) = when (t.status) {
        "running" -> "执行中" to BadgeTone.Info
        "done" -> "已完成" to BadgeTone.Success
        "error" -> "失败" to BadgeTone.Danger
        else -> t.status to BadgeTone.Neutral
    }
    PanelCard(modifier = Modifier.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text("任务 ${t.id} · 实例 #${t.server_id}", fontSize = 14.sp, fontWeight = FontWeight.Bold)
                if (t.start_at.isNotBlank()) {
                    Text(cn.clupanel.panel.core.util.fmtTime(t.start_at), fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            StatusBadge(text = label, tone = tone)
        }
        Spacer(Modifier.height(8.dp))
        Text(t.step.ifBlank { "-" }, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface)
        Spacer(Modifier.height(6.dp))
        LinearProgressIndicator(
            progress = { (t.progress.coerceIn(0, 100)) / 100f },
            modifier = Modifier.fillMaxWidth(),
        )
        Text("${t.progress}%", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 2.dp))
        if (t.err.isNotBlank()) {
            Spacer(Modifier.height(8.dp))
            ErrorBanner(message = t.err)
        }
        if (t.logs.isNotEmpty()) {
            Spacer(Modifier.height(8.dp))
            CodeBlock(text = t.logs.joinToString("\n"), maxHeight = 220.dp)
        }
    }
}

// ---- 创建 / 备份 / 删除弹窗 ----

@Composable
private fun McCreateDialog(ui: McUiState, vm: McViewModel) {
    val f = ui.createForm
    FormDialog(
        title = "创建 MC 服务器",
        onDismiss = vm::closeCreate,
        onConfirm = vm::submitCreate,
        confirmText = "创建并安装",
        confirmEnabled = f.eula && !ui.createBusy,
        busy = ui.createBusy,
        errorText = ui.dialogErr,
    ) {
        // 核心选择
        SectionHeader(title = "服务端核心", subtitle = ui.meta.root.takeIf { it.isNotBlank() }?.let { "根目录：$it" })
        if (ui.metaError != null) {
            ErrorBanner(message = ui.metaError.orEmpty())
            ActionChip(text = "重试加载核心", onClick = { vm.loadMeta() })
        }
        if (ui.metaLoading && ui.meta.cores.isEmpty()) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                Spacer(Modifier.width(8.dp))
                Text("加载核心清单…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        val cores = if (ui.meta.cores.isNotEmpty()) ui.meta.cores else listOf(
            cn.clupanel.panel.data.api.McCore(key = "paper", name = "Paper 插件服", default_port = 25565),
        )
        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            cores.forEach { c ->
                FilterChip(
                    selected = f.core == c.key,
                    onClick = { vm.selectCore(c.key) },
                    label = { Text(c.name) },
                )
            }
        }
        val selectedCore = cores.firstOrNull { it.key == f.core }
        if (selectedCore != null && selectedCore.desc.isNotBlank()) {
            Text(selectedCore.desc, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }

        // 下载源
        Text("下载源", fontSize = 13.sp, fontWeight = FontWeight.Medium)
        val sources = ui.meta.sources.ifEmpty {
            listOf(cn.clupanel.panel.data.api.McSource("bmclapi", "国内镜像"), cn.clupanel.panel.data.api.McSource("official", "官方源"))
        }
        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            sources.forEach { s ->
                val shortName = when (s.id) {
                    "bmclapi" -> "BMCLAPI 国内镜像"
                    "official" -> "官方源直连"
                    else -> s.name
                }
                FilterChip(
                    selected = f.source == s.id,
                    onClick = { vm.selectSource(s.id) },
                    label = { Text(shortName) },
                )
            }
        }

        // 版本选择
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text("游戏版本", fontSize = 13.sp, fontWeight = FontWeight.Medium)
            if (ui.versionsLoading) {
                Spacer(Modifier.width(8.dp))
                CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp)
                Spacer(Modifier.width(6.dp))
                Text("加载中…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        if (ui.versionsError != null) {
            ErrorBanner(message = ui.versionsError.orEmpty())
            ActionChip(text = "重试加载版本", onClick = vm::retryVersions)
        }
        if (ui.versions.isNotEmpty()) {
            SearchBar(value = ui.versionQuery, onValueChange = vm::onVersionQueryChange, placeholder = "搜索版本号，如 1.21")
            val q = ui.versionQuery.trim()
            val filtered = (if (q.isBlank()) ui.versions else ui.versions.filter { it.version.contains(q, ignoreCase = true) || it.label.contains(q, ignoreCase = true) }).take(40)
            Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                filtered.forEach { v ->
                    FilterChip(
                        selected = f.mcVersion == v.version,
                        onClick = { vm.updateCreateForm { st -> st.copy(mcVersion = v.version) } },
                        label = { Text(v.version) },
                    )
                }
            }
        }
        LabeledField(
            value = f.mcVersion,
            onValueChange = { v -> vm.updateCreateForm { it.copy(mcVersion = v) } },
            label = "游戏版本号",
            placeholder = "如 1.21.4",
            supportingText = "默认选最新版本，也可手动输入版本号",
        )

        LabeledField(
            value = f.name,
            onValueChange = { v -> vm.updateCreateForm { it.copy(name = v) } },
            label = "实例名称",
            placeholder = "survival",
            supportingText = "2-32 位小写字母/数字/短横线，且以字母或数字开头",
        )
        LabeledField(
            value = f.port,
            onValueChange = { v -> vm.updateCreateForm { it.copy(port = v) } },
            label = "端口",
            keyboardType = KeyboardType.Number,
            supportingText = "1024-65535 之间的整数",
        )
        LabeledField(
            value = f.minMem,
            onValueChange = { v -> vm.updateCreateForm { it.copy(minMem = v) } },
            label = "最低内存（MB）",
            keyboardType = KeyboardType.Number,
            supportingText = "单位 MB，例如 1024 = 1GB",
        )
        LabeledField(
            value = f.maxMem,
            onValueChange = { v -> vm.updateCreateForm { it.copy(maxMem = v) } },
            label = "最高内存（MB）",
            keyboardType = KeyboardType.Number,
            supportingText = "需不小于最低内存",
        )

        val recJava = recommendMcJava(f.core, f.mcVersion)
        Text("Java 主版本（0 为自动）", fontSize = 13.sp, fontWeight = FontWeight.Medium)
        val javaOptions = (listOf(0, 8, 11, 17, 21) + ui.javas.map { it.major } + (f.javaMajor.toIntOrNull() ?: 0))
            .filter { it >= 0 }.distinct().sorted()
        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            javaOptions.forEach { mj ->
                val label = if (mj == 0) {
                    "自动" + if (recJava > 0) " (Java $recJava)" else ""
                } else "Java $mj"
                FilterChip(
                    selected = (f.javaMajor.toIntOrNull() ?: 0) == mj,
                    onClick = { vm.updateCreateForm { it.copy(javaMajor = mj.toString()) } },
                    label = { Text(label) },
                )
            }
        }
        if (ui.javas.isNotEmpty()) {
            Text(
                "已检测环境：" + ui.javas.joinToString("；") { "Java ${it.major} (${it.origin})" },
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        LabeledField(
            value = f.seed,
            onValueChange = { v -> vm.updateCreateForm { it.copy(seed = v) } },
            label = "世界种子（可选）",
            placeholder = "留空随机生成",
        )
        LabeledField(
            value = f.jvmOpts,
            onValueChange = { v -> vm.updateCreateForm { it.copy(jvmOpts = v) } },
            label = "额外 JVM 参数（可选）",
            placeholder = "-XX:+UseG1GC ...",
        )
        LabeledField(
            value = f.notes,
            onValueChange = { v -> vm.updateCreateForm { it.copy(notes = v) } },
            label = "备注（可选）",
        )

        McCheckRow(f.offlineMode, { v -> vm.updateCreateForm { it.copy(offlineMode = v) } }, "离线模式（关闭正版验证，仅在私域内网开启）")
        McCheckRow(f.autoRestart, { v -> vm.updateCreateForm { it.copy(autoRestart = v) } }, "崩溃自动重启")
        McCheckRow(f.autoStart, { v -> vm.updateCreateForm { it.copy(autoStart = v) } }, "面板启动时自动运行（开机自启）")
        McCheckRow(f.openFirewall, { v -> vm.updateCreateForm { it.copy(openFirewall = v) } }, "自动放行防火墙端口")
        McCheckRow(f.eula, { v -> vm.updateCreateForm { it.copy(eula = v) } }, "我已阅读并同意 Minecraft EULA")
        if (!f.eula) {
            Text("需勾选同意 EULA 后才能创建", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun McCheckRow(checked: Boolean, onChange: (Boolean) -> Unit, label: String) {
    Row(
        Modifier.fillMaxWidth().clickable { onChange(!checked) }.padding(vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Checkbox(checked = checked, onCheckedChange = null)
        Spacer(Modifier.width(8.dp))
        Text(label, fontSize = 13.sp)
    }
}

@Composable
private fun McBackupDialog(ui: McUiState, vm: McViewModel) {
    val target = ui.backupTarget ?: return
    FormDialog(
        title = "创建定时备份 · ${target.name}",
        onDismiss = vm::closeBackup,
        onConfirm = vm::submitBackup,
        confirmText = "创建备份任务",
        busy = ui.backupBusy,
        errorText = ui.backupErr,
    ) {
        Text("将在「计划任务」模块创建目录备份任务（同名任务已存在时需先处理旧任务）。", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        LabeledField(
            value = ui.backupSpec,
            onValueChange = vm::onBackupSpecChange,
            label = "Cron 表达式",
            supportingText = Validators.cronSpecError(ui.backupSpec) ?: "5 段表达式，默认每日 04:00",
        )
        LabeledField(
            value = ui.backupKeep,
            onValueChange = vm::onBackupKeepChange,
            label = "保留份数",
            keyboardType = KeyboardType.Number,
            supportingText = "需为正整数，默认 7",
        )
        McCheckRow(ui.backupRemote, vm::onBackupRemoteChange, "同时上传到对象存储（remote，需已配置对象存储）")
    }
}

@Composable
private fun McDeleteDialog(ui: McUiState, vm: McViewModel) {
    val target = ui.deleteTarget ?: return
    FormDialog(
        title = "删除服务器",
        onDismiss = vm::closeDelete,
        onConfirm = vm::submitDelete,
        confirmText = "确认删除",
        danger = true,
        busy = ui.deleteBusy,
        errorText = ui.deleteErr,
    ) {
        Text("确认删除实例「${target.name}」？", fontSize = 14.sp, fontWeight = FontWeight.Medium)
        Text("运行中的实例需先停止；安装中的实例需等待安装完成才能删除。", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        McCheckRow(ui.deletePurge, vm::onDeletePurgeChange, "同时删除服务器文件目录（purge，世界数据不可恢复）")
        Text("目录：${target.dir}", fontSize = 11.sp, fontFamily = MonoFont, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

// ---- 控制台弹窗 ----

@Composable
private fun McConsoleDialog(ui: McUiState, vm: McViewModel) {
    val c = ui.console
    val listState = rememberLazyListState()

    LaunchedEffect(c.lines.size, c.open) {
        if (c.open && c.lines.isNotEmpty()) {
            listState.scrollToItem(c.lines.lastIndex)
        }
    }

    Dialog(
        onDismissRequest = vm::closeConsole,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
            Column(Modifier.fillMaxSize().imePadding()) {
                // 顶栏
                Row(
                    Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    IconButton(onClick = vm::closeConsole) {
                        Icon(Icons.Outlined.Close, contentDescription = "关闭控制台")
                    }
                    Column(Modifier.weight(1f)) {
                        Text("控制台 · ${c.serverName}", fontSize = 16.sp, fontWeight = FontWeight.Bold, maxLines = 1)
                        Text(
                            c.statusText.ifBlank { if (c.running) "运行中" else "已停止" },
                            fontSize = 11.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                        )
                    }
                    val (badgeText, tone) = when {
                        c.wsConnected -> "已连接" to BadgeTone.Success
                        c.wsConnecting -> "连接中" to BadgeTone.Info
                        else -> "未连接" to BadgeTone.Neutral
                    }
                    StatusBadge(text = badgeText, tone = tone)
                    IconButton(onClick = { vm.refreshConsoleSnapshot(autoConnect = false) }) {
                        if (c.loadingSnapshot) {
                            CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                        } else {
                            Icon(Icons.Outlined.Refresh, contentDescription = "刷新快照")
                        }
                    }
                }

                if (c.error != null) {
                    ErrorBanner(message = c.error.orEmpty(), modifier = Modifier.padding(horizontal = 12.dp, vertical = 4.dp))
                }
                if (c.canWs && !c.wsConnected && !c.wsConnecting) {
                    Row(
                        Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 2.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text("实时通道已断开，可手动重连或仅刷新 HTTP 快照。", fontSize = 12.sp, modifier = Modifier.weight(1f), color = MaterialTheme.colorScheme.onSurfaceVariant)
                        ActionChip(text = "重连", onClick = vm::reconnectConsoleWs, primary = true)
                    }
                }
                if (!c.canWs) {
                    Text(
                        "当前账号仅支持 HTTP 快照只读查看，点击右上角刷新按钮获取最新日志。",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 2.dp),
                    )
                }

                // 日志区
                Surface(
                    modifier = Modifier.fillMaxWidth().weight(1f).padding(12.dp),
                    shape = RoundedCornerShape(12.dp),
                    color = ConsoleBg,
                ) {
                    if (c.lines.isEmpty()) {
                        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                            Text(if (c.loadingSnapshot) "加载快照中…" else "暂无日志输出", color = ConsoleFg.copy(alpha = 0.6f), fontSize = 13.sp)
                        }
                    } else {
                        SelectionContainer {
                            LazyColumn(
                                state = listState,
                                modifier = Modifier.fillMaxSize().padding(10.dp),
                            ) {
                                itemsIndexed(c.lines) { _, line ->
                                    Text(
                                        text = line.ifEmpty { " " },
                                        fontSize = 12.sp,
                                        fontFamily = MonoFont,
                                        color = ConsoleFg,
                                        lineHeight = 17.sp,
                                    )
                                }
                            }
                        }
                    }
                }

                // 快捷命令与输入
                if (c.canWrite && c.canWs) {
                    Row(
                        Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 12.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        ActionChip(text = "list", onClick = { vm.sendConsoleCommand("list") }, enabled = c.wsConnected)
                        ActionChip(text = "tps", onClick = { vm.sendConsoleCommand("tps") }, enabled = c.wsConnected)
                        ActionChip(text = "say ", onClick = { vm.onConsoleInputChange("say ") }, enabled = c.wsConnected)
                    }
                }

                Row(
                    Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedTextField(
                        value = c.input,
                        onValueChange = vm::onConsoleInputChange,
                        modifier = Modifier.weight(1f),
                        placeholder = {
                            Text(
                                if (c.wsConnected) "输入命令，如 list / say hello" else "实时通道未连接，仅可查看日志",
                                fontSize = 13.sp,
                            )
                        },
                        singleLine = true,
                        enabled = c.canWrite && c.wsConnected,
                        textStyle = MaterialTheme.typography.bodyMedium.copy(fontFamily = MonoFont),
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                        keyboardActions = KeyboardActions(onSend = { vm.sendConsoleCommand() }),
                    )
                    Spacer(Modifier.width(8.dp))
                    ActionChip(text = "发送", onClick = { vm.sendConsoleCommand() }, enabled = c.canWrite && c.wsConnected && c.input.isNotBlank(), primary = true)
                }
            }
        }
    }

    if (c.confirmStopCmd) {
        ConfirmDialog(
            title = "执行 stop 命令",
            message = "确认向「${c.serverName}」发送 stop 关闭服务器？",
            confirmText = "执行 stop",
            danger = true,
            onConfirm = vm::confirmSendStop,
            onDismiss = vm::dismissSendStop,
        )
    }
}
