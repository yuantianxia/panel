package cn.clupanel.panel.ui.feature.admin

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.data.AlertEvent
import cn.clupanel.panel.data.AlertRule
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.AdminRepo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class AlertFormState(
    val open: Boolean = false,
    val editingId: Long? = null,
    val name: String = "",
    val metric: String = "cpu",
    val op: String = ">",
    val threshold: String = "90",
    val durationMin: String = "1",
    val cooldownMin: String = "10",
    val enabled: Boolean = true,
    val nodeId: Long = 0L,
    val busy: Boolean = false,
    val dialogErr: String? = null,
)

data class AlertsUiState(
    val tab: Int = 0,
    val refreshing: Boolean = false,
    val rules: List<AlertRule>? = null,
    val rulesLoading: Boolean = false,
    val rulesErr: String? = null,
    val toggleBusyIds: Set<Long> = emptySet(),
    val form: AlertFormState = AlertFormState(),
    val deleteTarget: AlertRule? = null,
    val deleteBusy: Boolean = false,
    val events: List<AlertEvent> = emptyList(),
    val eventTotal: Long = 0L,
    val eventPage: Int = 1,
    val eventsInitialLoading: Boolean = false,
    val eventsLoadingMore: Boolean = false,
    val eventsLoadedOnce: Boolean = false,
    val eventsErr: String? = null,
)

class AlertsViewModel(
    private val server: ServerInfo,
    private val repo: AdminRepo = AdminRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(AlertsUiState())
    val ui: StateFlow<AlertsUiState> = _ui.asStateFlow()

    init {
        loadRules()
    }

    fun loadRules() {
        _ui.update { it.copy(rulesLoading = true, rulesErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.alertRules(server) }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(rules = r.value, rulesLoading = false, refreshing = false, rulesErr = null)
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(
                        rulesLoading = false,
                        refreshing = false,
                        rulesErr = if (r.isUnauthorized) it.rulesErr else r.message,
                    )
                }
            }
        }
    }

    fun onPullRefresh() {
        if (_ui.value.refreshing) return
        _ui.update { it.copy(refreshing = true) }
        if (_ui.value.tab == 0) loadRules() else loadEventsFirstPage()
    }

    fun selectTab(tab: Int) {
        if (_ui.value.tab == tab) return
        _ui.update { it.copy(tab = tab) }
        if (tab == 1 && !_ui.value.eventsLoadedOnce) loadEventsFirstPage()
    }

    // ---- 规则启停 / 删除 ----

    fun toggleRule(r: AlertRule) {
        if (_ui.value.toggleBusyIds.contains(r.id)) return
        _ui.update { it.copy(toggleBusyIds = it.toggleBusyIds + r.id) }
        viewModelScope.launch {
            val res = safeCall { repo.alertRuleToggle(server, r.id) }
            _ui.update { s ->
                val updated = if (res is ApiResult.Success) {
                    s.rules?.map { item -> if (item.id == r.id) item.copy(enabled = !r.enabled) else item }
                } else {
                    s.rules // 失败不改本地 enabled，Switch 自动恢复原状态
                }
                s.copy(toggleBusyIds = s.toggleBusyIds - r.id, rules = updated)
            }
            if (res is ApiResult.Failure && !res.isUnauthorized) {
                toast("切换失败：${res.message}", NoticeKind.Error)
            }
        }
    }

    fun requestDelete(r: AlertRule) {
        if (_ui.value.deleteBusy) return
        _ui.update { it.copy(deleteTarget = r) }
    }

    fun dismissDelete() {
        if (_ui.value.deleteBusy) return
        _ui.update { it.copy(deleteTarget = null) }
    }

    fun confirmDelete() {
        val target = _ui.value.deleteTarget ?: return
        if (_ui.value.deleteBusy) return
        _ui.update { it.copy(deleteBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.alertRuleDelete(server, target.id) }) {
                is ApiResult.Success -> {
                    _ui.update { s ->
                        s.copy(
                            deleteBusy = false,
                            deleteTarget = null,
                            rules = s.rules?.filterNot { it.id == target.id },
                        )
                    }
                    toast("已删除告警规则", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(deleteBusy = false, deleteTarget = null) }
                    if (!r.isUnauthorized) toast("删除失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    // ---- 新建 / 编辑表单 ----

    fun openCreate() {
        if (_ui.value.form.busy) return
        _ui.update { it.copy(form = AlertFormState(open = true)) }
    }

    fun openEdit(r: AlertRule) {
        if (_ui.value.form.busy) return
        _ui.update {
            it.copy(
                form = AlertFormState(
                    open = true,
                    editingId = r.id,
                    name = r.name,
                    metric = r.metric,
                    op = r.op.ifBlank { ">" },
                    threshold = formatThreshold(r.threshold),
                    durationMin = r.duration_min.toString(),
                    cooldownMin = r.cooldown_min.toString(),
                    enabled = r.enabled,
                    nodeId = r.node_id,
                ),
            )
        }
    }

    fun closeForm() {
        if (_ui.value.form.busy) return
        _ui.update { it.copy(form = AlertFormState(open = false)) }
    }

    fun onFormName(v: String) = updateForm { it.copy(name = v) }
    fun onFormMetric(v: String) = updateForm { it.copy(metric = v) }
    fun onFormOp(v: String) = updateForm { it.copy(op = v) }
    fun onFormThreshold(v: String) = updateForm { it.copy(threshold = v) }
    fun onFormDuration(v: String) = updateForm { it.copy(durationMin = v) }
    fun onFormCooldown(v: String) = updateForm { it.copy(cooldownMin = v) }

    private fun updateForm(block: (AlertFormState) -> AlertFormState) {
        _ui.update { s -> s.copy(form = block(s.form).copy(dialogErr = null)) }
    }

    fun submitForm() {
        val f = _ui.value.form
        if (!f.open || f.busy) return
        val err = Validators.alertRuleError(f.name, f.metric, f.op, f.threshold, f.durationMin, f.cooldownMin)
        if (err != null) {
            _ui.update { it.copy(form = it.form.copy(dialogErr = err)) }
            return
        }
        val rule = AlertRule(
            id = f.editingId ?: 0L,
            name = f.name.trim(),
            metric = f.metric,
            op = f.op,
            threshold = f.threshold.trim().toDouble(),
            node_id = f.nodeId,
            duration_min = f.durationMin.trim().toInt(),
            cooldown_min = f.cooldownMin.trim().toInt(),
            enabled = f.enabled,
        )
        val editing = f.editingId
        _ui.update { it.copy(form = it.form.copy(busy = true, dialogErr = null)) }
        viewModelScope.launch {
            val res = safeCall {
                if (editing != null) repo.alertRuleUpdate(server, editing, rule) else repo.alertRuleCreate(server, rule)
            }
            when (res) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(form = AlertFormState(open = false)) }
                    loadRules()
                    toast(if (editing != null) "告警规则已更新" else "告警规则已创建", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { s ->
                        s.copy(form = s.form.copy(busy = false, dialogErr = if (res.isUnauthorized) s.form.dialogErr else res.message))
                    }
                }
            }
        }
    }

    // ---- 触发历史分页（③-2） ----

    private fun loadEventsFirstPage() {
        if (_ui.value.eventsInitialLoading) {
            _ui.update { it.copy(refreshing = false) }
            return
        }
        _ui.update { it.copy(eventsInitialLoading = true, eventsErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.alertEvents(server, page = 1, size = EVENTS_PAGE_SIZE) }) {
                is ApiResult.Success -> _ui.update { s ->
                    s.copy(
                        events = r.value.items.distinctBy { it.id },
                        eventTotal = r.value.total,
                        eventPage = 1,
                        eventsInitialLoading = false,
                        eventsLoadedOnce = true,
                        refreshing = false,
                        eventsErr = null,
                    )
                }
                is ApiResult.Failure -> _ui.update { s ->
                    s.copy(
                        eventsInitialLoading = false,
                        refreshing = false,
                        eventsErr = if (r.isUnauthorized) s.eventsErr else r.message,
                    )
                }
            }
        }
    }

    fun retryEvents() = loadEventsFirstPage()

    fun loadMoreEvents() {
        val s = _ui.value
        if (s.eventsLoadingMore || s.eventsInitialLoading || !s.eventsLoadedOnce || s.events.size >= s.eventTotal) return
        val nextPage = s.eventPage + 1
        _ui.update { it.copy(eventsLoadingMore = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.alertEvents(server, page = nextPage, size = EVENTS_PAGE_SIZE) }) {
                is ApiResult.Success -> _ui.update { cur ->
                    val merged = (cur.events + r.value.items).distinctBy { it.id }
                    cur.copy(
                        events = merged,
                        eventTotal = r.value.total,
                        eventPage = nextPage,
                        eventsLoadingMore = false,
                    )
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(eventsLoadingMore = false) }
                    if (!r.isUnauthorized) toast("加载更多失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    companion object {
        const val EVENTS_PAGE_SIZE = 20
    }
}

fun formatThreshold(v: Double): String =
    if (v.isFinite() && v % 1.0 == 0.0) v.toLong().toString() else v.toString()

fun metricLabel(metric: String): String = when (metric) {
    "cpu" -> "CPU 使用率"
    "mem" -> "内存使用率"
    "disk" -> "磁盘使用率"
    "load1" -> "1分钟负载"
    else -> metric.ifBlank { "-" }
}
