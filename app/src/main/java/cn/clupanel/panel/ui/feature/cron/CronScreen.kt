package cn.clupanel.panel.ui.feature.cron

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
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
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.StatusLevel
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.taskStatusLevel
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.Task
import cn.clupanel.panel.data.TaskLog
import cn.clupanel.panel.data.repo.CronRepo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.MonoFont
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

private const val DEFAULT_CRON_SPEC = "0 3 * * *"

// ============ ViewModel ============

data class LogsUiState(
    val task: Task,
    val page: Int = 1,
    val size: Int = 20,
    val total: Long = 0,
    val items: List<TaskLog> = emptyList(),
    val loading: Boolean = false,
    val error: String? = null,
    val detail: TaskLog? = null,
    val detailLoading: Boolean = false,
    val detailError: String? = null,
)

data class CronUiState(
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val tasks: List<Task>? = null,
    val error: String? = null,
    val busyIds: Set<Long> = emptySet(),
    val createOpen: Boolean = false,
    val createBusy: Boolean = false,
    val nName: String = "",
    val nSpec: String = DEFAULT_CRON_SPEC,
    val nCmd: String = "",
    val dialogErr: String? = null,
    val logs: LogsUiState? = null,
)

class CronViewModel(
    private val server: ServerInfo,
    private val repo: CronRepo = CronRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(CronUiState())
    val ui: StateFlow<CronUiState> = _ui.asStateFlow()

    private var listJob: Job? = null
    private var logsJob: Job? = null
    private var detailJob: Job? = null

    init {
        loadTasks(manual = false)
    }

    fun refresh() = loadTasks(manual = true)

    private fun loadTasks(manual: Boolean) {
        listJob?.cancel()
        listJob = viewModelScope.launch {
            _ui.update { it.copy(loading = it.tasks == null, refreshing = manual) }
            when (val r = safeCall { repo.list(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(tasks = r.value, loading = false, refreshing = false, error = null) }
                is ApiResult.Failure -> _ui.update {
                    it.copy(
                        loading = false,
                        refreshing = false,
                        error = if (r.isUnauthorized) null else r.message,
                    )
                }
            }
        }
    }

    // ---- 新建任务（每次打开/关闭/成功后全部重置，含 spec 恢复默认） ----

    fun openCreate() {
        if (_ui.value.createBusy) return
        _ui.update {
            it.copy(createOpen = true, createBusy = false, nName = "", nSpec = DEFAULT_CRON_SPEC, nCmd = "", dialogErr = null)
        }
    }

    fun closeCreate() {
        if (_ui.value.createBusy) return
        resetCreateFields()
    }

    private fun resetCreateFields() {
        _ui.update {
            it.copy(createOpen = false, createBusy = false, nName = "", nSpec = DEFAULT_CRON_SPEC, nCmd = "", dialogErr = null)
        }
    }

    fun onCreateName(v: String) {
        _ui.update { it.copy(nName = v, dialogErr = null) }
    }

    fun onCreateSpec(v: String) {
        _ui.update { it.copy(nSpec = v, dialogErr = null) }
    }

    fun onCreateCmd(v: String) {
        _ui.update { it.copy(nCmd = v, dialogErr = null) }
    }

    fun submitCreate() {
        val s = _ui.value
        if (s.createBusy) return
        val name = s.nName.trim()
        val spec = s.nSpec.trim()
        val cmd = s.nCmd.trim()
        val err = when {
            name.isEmpty() -> "请填写任务名称"
            else -> Validators.cronSpecError(spec) ?: if (cmd.isEmpty()) "请填写执行命令" else null
        }
        if (err != null) {
            _ui.update { it.copy(dialogErr = err) }
            return
        }
        _ui.update { it.copy(createBusy = true, dialogErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.create(server, name, spec, cmd) }) {
                is ApiResult.Success -> {
                    toast("任务创建成功", NoticeKind.Success)
                    resetCreateFields()
                    loadTasks(manual = false)
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(
                            createBusy = false,
                            dialogErr = if (r.isUnauthorized) null else r.message,
                        )
                    }
                }
            }
        }
    }

    // ---- 任务写操作（全部经 safeCall，401 不吞） ----

    fun toggleTask(task: Task) {
        if (_ui.value.busyIds.contains(task.id)) return
        markBusy(task.id, true)
        viewModelScope.launch {
            when (val r = safeCall { repo.toggle(server, task.id) }) {
                is ApiResult.Success -> {
                    toast(if (task.enabled) "已停用「${task.name}」" else "已启用「${task.name}」", NoticeKind.Success)
                    loadTasks(manual = false)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
            }
            markBusy(task.id, false)
        }
    }

    fun runTask(task: Task) {
        if (_ui.value.busyIds.contains(task.id)) return
        markBusy(task.id, true)
        viewModelScope.launch {
            when (val r = safeCall { repo.run(server, task.id) }) {
                is ApiResult.Success -> {
                    toast("已触发执行", NoticeKind.Success)
                    delay(1_500L)
                    loadTasks(manual = false)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
            }
            markBusy(task.id, false)
        }
    }

    fun deleteTask(task: Task) {
        if (_ui.value.busyIds.contains(task.id)) return
        markBusy(task.id, true)
        viewModelScope.launch {
            when (val r = safeCall { repo.delete(server, task.id) }) {
                is ApiResult.Success -> {
                    toast("已删除「${task.name}」", NoticeKind.Success)
                    loadTasks(manual = false)
                }
                is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
            }
            markBusy(task.id, false)
        }
    }

    private fun markBusy(id: Long, busy: Boolean) {
        _ui.update { s -> s.copy(busyIds = if (busy) s.busyIds + id else s.busyIds - id) }
    }

    // ---- 任务日志：独立状态管理，绝不触发 loadTasks ----

    fun openLogs(task: Task) {
        detailJob?.cancel()
        logsJob?.cancel()
        _ui.update { it.copy(logs = LogsUiState(task = task, page = 1, loading = true)) }
        fetchLogPage(1)
    }

    fun closeLogs() {
        logsJob?.cancel()
        detailJob?.cancel()
        _ui.update { it.copy(logs = null) }
    }

    fun prevLogPage() {
        val l = _ui.value.logs ?: return
        if (l.loading || l.page <= 1) return
        fetchLogPage(l.page - 1)
    }

    fun nextLogPage() {
        val l = _ui.value.logs ?: return
        if (l.loading || l.page * l.size >= l.total) return
        fetchLogPage(l.page + 1)
    }

    private fun fetchLogPage(page: Int) {
        val cur = _ui.value.logs ?: return
        detailJob?.cancel()
        logsJob?.cancel()
        logsJob = viewModelScope.launch {
            _ui.update { s ->
                s.copy(logs = s.logs?.copy(loading = true, error = null, detail = null, detailError = null))
            }
            when (val r = safeCall { repo.logs(server, cur.task.id, page, cur.size) }) {
                is ApiResult.Success -> _ui.update { s ->
                    s.copy(
                        logs = s.logs?.copy(
                            page = page,
                            total = r.value.total,
                            items = r.value.items,
                            loading = false,
                            error = null,
                        ),
                    )
                }
                is ApiResult.Failure -> _ui.update { s ->
                    s.copy(logs = s.logs?.copy(loading = false, error = if (r.isUnauthorized) null else r.message))
                }
            }
        }
    }

    fun openLogDetail(log: TaskLog) {
        val cur = _ui.value.logs ?: return
        detailJob?.cancel()
        _ui.update { s ->
            s.copy(logs = s.logs?.copy(detail = log, detailLoading = true, detailError = null))
        }
        detailJob = viewModelScope.launch {
            when (val r = safeCall { repo.logDetail(server, log.id) }) {
                is ApiResult.Success -> _ui.update { s ->
                    s.copy(logs = s.logs?.copy(detail = r.value ?: log, detailLoading = false, detailError = null))
                }
                is ApiResult.Failure -> _ui.update { s ->
                    s.copy(logs = s.logs?.copy(detailLoading = false, detailError = if (r.isUnauthorized) null else r.message))
                }
            }
        }
    }

    fun backToLogsList() {
        detailJob?.cancel()
        _ui.update { s ->
            s.copy(logs = s.logs?.copy(detail = null, detailLoading = false, detailError = null))
        }
    }
}

// ============ Screen ============

private val TASK_TYPES = mapOf(
    "shell" to "脚本", "backup_dir" to "目录备份", "visit_url" to "访问URL",
    "backup_db" to "数据库备份", "log_rotate" to "日志轮转", "sys_update" to "系统更新",
)

private fun statusLevelToTone(level: StatusLevel): BadgeTone = when (level) {
    StatusLevel.Success -> BadgeTone.Success
    StatusLevel.Running -> BadgeTone.Warning
    StatusLevel.Failed -> BadgeTone.Danger
    StatusLevel.Neutral -> BadgeTone.Neutral
}

@Composable
fun CronScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: CronViewModel = screenViewModel("cron-" + server.host) { CronViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    var runTarget by remember { mutableStateOf<Task?>(null) }
    var deleteTarget by remember { mutableStateOf<Task?>(null) }

    PageScaffold(
        title = "计划任务",
        subtitle = "定时脚本与备份",
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { vm.openCreate() }) {
                Icon(Icons.Outlined.Add, contentDescription = "新建任务")
            }
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
        },
    ) { pad ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(pad),
            contentPadding = PaddingValues(start = 14.dp, end = 14.dp, top = 4.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            item("create-btn") {
                ActionChip(
                    text = "+ 新建脚本任务",
                    onClick = { vm.openCreate() },
                    primary = true,
                    enabled = !ui.createBusy,
                )
            }

            val err = ui.error
            if (err != null && ui.tasks != null) {
                item("err-banner") { ErrorBanner(err) }
            }

            val tasks = ui.tasks
            when {
                tasks == null && ui.loading -> item("loading") { LoadingBox(Modifier.height(280.dp)) }
                tasks == null -> item("error") {
                    ErrorView(message = ui.error ?: "加载任务失败", onRetry = { vm.refresh() }, modifier = Modifier.height(280.dp))
                }
                tasks.isEmpty() -> item("empty") {
                    EmptyView(title = "没有计划任务", subtitle = "新建定时脚本，按 Cron 周期自动运行", actionText = "新建脚本任务", onAction = { vm.openCreate() })
                }
                else -> items(tasks, key = { it.id }) { t ->
                    val busy = ui.busyIds.contains(t.id)
                    val statusText = if (t.last_status.isBlank() || t.last_status == "-") "未运行" else t.last_status
                    val tone = if (statusText == "未运行") BadgeTone.Neutral else statusLevelToTone(taskStatusLevel(t.last_status))
                    PanelCard {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Column(
                                Modifier.weight(1f).clickable { vm.openLogs(t) },
                            ) {
                                Text(t.name, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                                Text(TASK_TYPES[t.type] ?: t.type, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                            Switch(
                                checked = t.enabled,
                                enabled = !busy,
                                onCheckedChange = { vm.toggleTask(t) },
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Surface(shape = RoundedCornerShape(6.dp), color = MaterialTheme.colorScheme.surfaceVariant) {
                                Text(
                                    t.spec.ifBlank { "-" },
                                    fontFamily = MonoFont,
                                    fontSize = 12.sp,
                                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 3.dp),
                                )
                            }
                            Spacer(Modifier.width(8.dp))
                            StatusBadge(statusText, tone)
                        }
                        Spacer(Modifier.height(6.dp))
                        Text(
                            t.command,
                            fontFamily = MonoFont,
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                        Spacer(Modifier.height(6.dp))
                        Text(
                            "下次执行：${fmtTime(t.next_run)} · 上次：${t.last_run_at?.let { fmtTime(it) } ?: "-"}",
                            fontSize = 11.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Spacer(Modifier.height(10.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            ActionChip("执行", onClick = { runTarget = t }, primary = true, enabled = !busy, busy = busy)
                            ActionChip("日志", onClick = { vm.openLogs(t) }, enabled = true)
                            ActionChip("删除", onClick = { deleteTarget = t }, danger = true, enabled = !busy)
                        }
                    }
                }
            }
        }
    }

    // 立即执行确认（gap ops ③）
    runTarget?.let { t ->
        ConfirmDialog(
            title = "立即执行",
            message = "立即执行任务「${t.name}」？任务将在服务器上运行一次，结果可在执行日志中查看。",
            confirmText = "执行",
            onConfirm = {
                runTarget = null
                vm.runTask(t)
            },
            onDismiss = { runTarget = null },
        )
    }

    // 删除确认
    deleteTarget?.let { t ->
        ConfirmDialog(
            title = "删除任务",
            message = "将删除任务「${t.name}」及其执行日志。此操作不可撤销。",
            confirmText = "删除",
            danger = true,
            onConfirm = {
                deleteTarget = null
                vm.deleteTask(t)
            },
            onDismiss = { deleteTarget = null },
        )
    }

    // 新建任务对话框：所有错误展示在 FormDialog 内部（gap ops ⑥）
    if (ui.createOpen) {
        FormDialog(
            title = "新建脚本任务",
            onDismiss = { vm.closeCreate() },
            onConfirm = { vm.submitCreate() },
            confirmText = "创建",
            busy = ui.createBusy,
            errorText = ui.dialogErr,
        ) {
            LabeledField(
                value = ui.nName,
                onValueChange = { vm.onCreateName(it) },
                label = "任务名称",
                enabled = !ui.createBusy,
            )
            LabeledField(
                value = ui.nSpec,
                onValueChange = { vm.onCreateSpec(it) },
                label = "Cron 表达式",
                placeholder = "0 3 * * *",
                supportingText = "分 时 日 月 周，默认每天 3:00（0 3 * * *）",
                enabled = !ui.createBusy,
            )
            LabeledField(
                value = ui.nCmd,
                onValueChange = { vm.onCreateCmd(it) },
                label = "Shell 命令",
                singleLine = false,
                minLines = 3,
                enabled = !ui.createBusy,
            )
        }
    }

    // 任务日志对话框（独立状态，分页 + 详情，不触发任务列表重载）
    ui.logs?.let { ls ->
        AlertDialog(
            onDismissRequest = { vm.closeLogs() },
            title = {
                Text(
                    if (ls.detail != null) "日志详情" else "执行日志 · ${ls.task.name}",
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold,
                )
            },
            text = {
                Column(Modifier.fillMaxWidth()) {
                    val detail = ls.detail
                    if (detail != null) {
                        TextButton(onClick = { vm.backToLogsList() }, modifier = Modifier.padding(bottom = 4.dp)) {
                            Text("‹ 返回日志列表", fontSize = 13.sp)
                        }
                        val tone = statusLevelToTone(taskStatusLevel(detail.status))
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            StatusBadge(detail.status.ifBlank { "-" }, tone)
                            Spacer(Modifier.width(8.dp))
                            Text("退出码 ${detail.exit_code} · ${detail.cost_ms}ms", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Spacer(Modifier.height(4.dp))
                        Text("开始：${fmtTime(detail.start_at, "MM-dd HH:mm:ss")} · 触发：${detail.trigger.ifBlank { "-" }}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        if (ls.detailLoading) {
                            Spacer(Modifier.height(8.dp))
                            LinearProgressIndicator(Modifier.fillMaxWidth())
                        }
                        if (ls.detailError != null) {
                            Spacer(Modifier.height(8.dp))
                            ErrorBanner(ls.detailError ?: "")
                        }
                        Spacer(Modifier.height(8.dp))
                        CodeBlock(text = detail.output, modifier = Modifier.fillMaxWidth(), maxHeight = 260.dp)
                    } else {
                        ls.error?.let { ErrorBanner(it) }
                        Spacer(Modifier.height(4.dp))
                        Box(Modifier.fillMaxWidth().heightIn(min = 120.dp, max = 280.dp)) {
                            when {
                                ls.items.isEmpty() && ls.loading -> LoadingBox(text = "加载日志…")
                                ls.items.isEmpty() -> EmptyView(title = "暂无执行日志")
                                else -> LazyColumn(
                                    modifier = Modifier.fillMaxSize(),
                                    verticalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    items(ls.items, key = { it.id }) { log ->
                                        Surface(
                                            shape = RoundedCornerShape(8.dp),
                                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                                            modifier = Modifier.clickable { vm.openLogDetail(log) },
                                        ) {
                                            Column(Modifier.padding(10.dp)) {
                                                Row(verticalAlignment = Alignment.CenterVertically) {
                                                    StatusBadge(log.status.ifBlank { "-" }, statusLevelToTone(taskStatusLevel(log.status)))
                                                    Spacer(Modifier.width(8.dp))
                                                    Text(
                                                        fmtTime(log.start_at, "MM-dd HH:mm:ss"),
                                                        fontSize = 12.sp,
                                                        fontWeight = FontWeight.Medium,
                                                        modifier = Modifier.weight(1f),
                                                    )
                                                    Text("查看", fontSize = 11.sp, color = MaterialTheme.colorScheme.primary)
                                                }
                                                Spacer(Modifier.height(4.dp))
                                                Text(
                                                    "${log.trigger.ifBlank { "-" }} · 耗时 ${log.cost_ms}ms · 退出码 ${log.exit_code}",
                                                    fontSize = 11.sp,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                )
                                            }
                                        }
                                    }
                                }
                            }
                        }
                        if (ls.loading && ls.items.isNotEmpty()) {
                            Spacer(Modifier.height(6.dp))
                            LinearProgressIndicator(Modifier.fillMaxWidth())
                        }
                        Spacer(Modifier.height(8.dp))
                        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                "第 ${ls.page} 页 · 共 ${ls.total} 条",
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.weight(1f),
                            )
                            TextButton(onClick = { vm.prevLogPage() }, enabled = !ls.loading && ls.page > 1) {
                                Text("上一页", fontSize = 12.sp)
                            }
                            TextButton(onClick = { vm.nextLogPage() }, enabled = !ls.loading && ls.page * ls.size < ls.total) {
                                Text("下一页", fontSize = 12.sp)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { vm.closeLogs() }) { Text("关闭") }
            },
        )
    }
}
