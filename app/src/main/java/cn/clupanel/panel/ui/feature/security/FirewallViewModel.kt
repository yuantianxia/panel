package cn.clupanel.panel.ui.feature.security

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.FirewallRule
import cn.clupanel.panel.data.FirewallStatus
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.SecurityRepo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class AddRuleForm(
    val protocol: String = "tcp",
    val ports: String = "",
    val action: String = "accept",
    val source: String = "",
    val remark: String = "",
    val error: String? = null,
)

data class FirewallUiState(
    val status: FirewallStatus? = null,
    val rules: List<FirewallRule> = emptyList(),
    val loading: Boolean = true,
    val hasLoaded: Boolean = false,
    val refreshing: Boolean = false,
    val busy: Boolean = false,
    val antiScanBusy: Boolean = false,
    val error: String? = null,
    val addForm: AddRuleForm = AddRuleForm(),
)

class FirewallViewModel(
    private val server: ServerInfo,
    private val repo: SecurityRepo = SecurityRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(FirewallUiState())
    val ui: StateFlow<FirewallUiState> = _ui.asStateFlow()

    init {
        load()
    }

    fun refresh() = load(pull = true)

    fun load(pull: Boolean = false) {
        _ui.update {
            it.copy(
                loading = !pull && !it.hasLoaded,
                refreshing = pull,
                error = if (pull || !it.hasLoaded) null else it.error,
            )
        }
        viewModelScope.launch {
            var errMsg: String? = null
            var newStatus = _ui.value.status
            var newRules = _ui.value.rules
            when (val rs = safeCall { repo.fwStatus(server) }) {
                is ApiResult.Success -> newStatus = rs.value
                is ApiResult.Failure -> if (!rs.isUnauthorized) errMsg = rs.message
            }
            when (val rr = safeCall { repo.fwRules(server) }) {
                is ApiResult.Success -> newRules = rr.value
                is ApiResult.Failure -> if (!rr.isUnauthorized && errMsg == null) errMsg = rr.message
            }
            _ui.update {
                it.copy(
                    status = newStatus,
                    rules = newRules,
                    loading = false,
                    hasLoaded = true,
                    refreshing = false,
                    error = errMsg,
                )
            }
        }
    }

    fun setAntiScan(enabled: Boolean) {
        if (_ui.value.antiScanBusy) return
        _ui.update { it.copy(antiScanBusy = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.fwAntiScan(server, enabled) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(antiScanBusy = false) }
                    toast(if (enabled) "防端口扫描已开启" else "防端口扫描已关闭", NoticeKind.Success)
                    load() // 后台静默刷新服务端真实状态
                }
                is ApiResult.Failure -> {
                    // Switch 未乐观改值，失败天然回退原状态
                    _ui.update { it.copy(antiScanBusy = false) }
                    if (!r.isUnauthorized) toast("切换失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    fun sync(onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.fwSync(server) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false) }
                    toast("已同步到系统", NoticeKind.Success)
                    onSuccess()
                    load()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false) }
                    if (!r.isUnauthorized) toast("同步失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    fun openAdd() = _ui.update { it.copy(addForm = AddRuleForm()) }

    fun updateAddForm(transform: (AddRuleForm) -> AddRuleForm) {
        _ui.update { it.copy(addForm = transform(it.addForm).copy(error = null)) }
    }

    fun submitAdd(onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        val f = _ui.value.addForm
        val portErr = portsError(f.ports)
        if (portErr != null) {
            _ui.update { it.copy(addForm = it.addForm.copy(error = portErr)) }
            return
        }
        val srcErr = sourceError(f.source)
        if (srcErr != null) {
            _ui.update { it.copy(addForm = it.addForm.copy(error = srcErr)) }
            return
        }
        val normalizedPorts = f.ports.replace('，', ',').trim()
        _ui.update { it.copy(busy = true, addForm = it.addForm.copy(ports = normalizedPorts, error = null), error = null) }
        viewModelScope.launch {
            when (val r = safeCall {
                repo.fwAddRule(server, f.protocol, normalizedPorts, f.action, f.source.trim(), f.remark.trim())
            }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false) }
                    toast("已添加规则（同步到系统后生效）", NoticeKind.Success)
                    onSuccess()
                    load()
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(
                            busy = false,
                            addForm = it.addForm.copy(error = if (r.isUnauthorized) it.addForm.error else r.message),
                        )
                    }
                }
            }
        }
    }

    fun deleteRule(id: Long, onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.fwDeleteRule(server, id) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false) }
                    toast("规则已删除（同步后应用到系统）", NoticeKind.Success)
                    onSuccess()
                    load()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false) }
                    if (!r.isUnauthorized) toast("删除失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }
}

/** 端口格式纯函数校验：支持单个端口、逗号分隔、短横线区间，均须在 1~65535。 */
private fun portsError(raw: String): String? {
    val normalized = raw.replace('，', ',').trim()
    if (normalized.isEmpty()) return "请填写端口（如 80,443 或 8000-9000）"
    val parts = normalized.split(',').map { it.trim() }
    if (parts.any { it.isEmpty() }) return "端口列表存在空项（如 80,443）"
    for (p in parts) {
        val dash = p.split('-')
        if (dash.size > 2) return "端口区间格式不正确：$p"
        val lo = dash[0].toIntOrNull() ?: return "端口须为 1~65535 的数字：$p"
        if (lo !in 1..65535) return "端口需在 1~65535 之间：$p"
        if (dash.size == 2) {
            val hi = dash[1].toIntOrNull() ?: return "端口区间终点须为数字：$p"
            if (hi !in 1..65535) return "端口需在 1~65535 之间：$p"
            if (lo > hi) return "端口区间起点不能大于终点：$p"
        }
    }
    return null
}

/** 来源 IP/CIDR 简单校验（留空合法表示全部来源）。 */
private fun sourceError(raw: String): String? {
    val s = raw.trim()
    if (s.isEmpty()) return null
    val slash = s.split('/')
    if (slash.size > 2) return "来源 CIDR 格式不正确"
    if (slash.size == 2) {
        val prefix = slash[1].toIntOrNull() ?: return "CIDR 掩码须为数字"
        val isV6 = ':' in slash[0]
        if (prefix !in 0..(if (isV6) 128 else 32)) return "CIDR 掩码超出合法范围"
    }
    val ip = slash[0]
    if (':' in ip) {
        if (!ip.matches(Regex("^[0-9a-fA-F:]+$"))) return "IPv6 地址格式不正确"
        return null
    }
    val octets = ip.split('.')
    if (octets.size != 4) return "IPv4 地址需为四段（如 1.2.3.4 或 1.2.0.0/16）"
    for (o in octets) {
        val n = o.toIntOrNull() ?: return "IP 段须为数字：$o"
        if (n !in 0..255) return "IP 段需在 0~255 之间：$o"
    }
    return null
}
