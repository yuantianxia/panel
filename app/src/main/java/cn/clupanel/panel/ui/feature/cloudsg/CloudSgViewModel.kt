package cn.clupanel.panel.ui.feature.cloudsg

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.CloudSgGroup
import cn.clupanel.panel.data.api.CloudSgResult
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.VulnCloudRepo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class CloudSgAddForm(
    val group: CloudSgGroup? = null,
    val protocol: String = "tcp",
    val port: String = "",
    val source: String = "0.0.0.0/0",
    val description: String = "",
    val error: String? = null,
)

data class CloudSgUiState(
    val role: String = "",
    val node: String = "",
    val result: CloudSgResult? = null,
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val hasLoaded: Boolean = false,
    val cloudBusy: Boolean = false,
    val error: String? = null,
    val addOpen: Boolean = false,
    val addBusy: Boolean = false,
    val addForm: CloudSgAddForm = CloudSgAddForm(),
    val deleteBusy: Boolean = false,
) {
    val canWrite: Boolean get() = role == "admin" || role == "operator"
}

class CloudSgViewModel(
    private val server: ServerInfo,
    private val repo: VulnCloudRepo = VulnCloudRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(CloudSgUiState())
    val ui: StateFlow<CloudSgUiState> = _ui.asStateFlow()

    init {
        load()
        loadRole()
    }

    private fun loadRole() {
        viewModelScope.launch {
            val r = safeCall { authRepo.me(server) }
            if (r is ApiResult.Success) _ui.update { it.copy(role = r.value.role) }
        }
    }

    fun load(refreshCloud: Boolean = false, pull: Boolean = false) {
        if (refreshCloud && _ui.value.cloudBusy) return
        _ui.update {
            it.copy(
                loading = !pull && !refreshCloud && !it.hasLoaded,
                refreshing = pull,
                cloudBusy = refreshCloud,
                error = if (!it.hasLoaded) null else it.error,
            )
        }
        viewModelScope.launch {
            val node = _ui.value.node
            when (val r = safeCall { repo.cloudSgList(server, node, refreshCloud) }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(result = r.value, loading = false, refreshing = false, cloudBusy = false, hasLoaded = true, error = null)
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(
                        loading = false,
                        refreshing = false,
                        cloudBusy = false,
                        hasLoaded = true,
                        error = if (r.isUnauthorized) it.error else r.message,
                    )
                }
            }
        }
    }

    fun refresh() = load(refreshCloud = true, pull = true)

    fun refreshFromCloud() = load(refreshCloud = true, pull = false)

    fun switchNode(rawNode: String) {
        if (_ui.value.cloudBusy) {
            toast("正在刷新云安全组，请稍候", NoticeKind.Info)
            return
        }
        val n = rawNode.trim()
        if (n.isNotEmpty() && n.any { !it.isDigit() }) {
            toast("节点 ID 须为数字，留空表示本机节点", NoticeKind.Error)
            return
        }
        if (n == _ui.value.node) {
            refreshFromCloud()
        } else {
            _ui.update { it.copy(node = n, result = null) }
            load(refreshCloud = true)
        }
    }

    fun openAdd(group: CloudSgGroup) {
        if (!_ui.value.canWrite) return
        _ui.update { it.copy(addOpen = true, addForm = CloudSgAddForm(group = group)) }
    }

    fun closeAdd() {
        if (_ui.value.addBusy) return
        _ui.update { it.copy(addOpen = false, addForm = CloudSgAddForm(error = null)) }
    }

    fun updateAddForm(transform: (CloudSgAddForm) -> CloudSgAddForm) {
        _ui.update { it.copy(addForm = transform(it.addForm).copy(error = null)) }
    }

    fun submitAdd() {
        val st = _ui.value
        val form = st.addForm
        val group = form.group
        if (!st.canWrite || st.addBusy || group == null) return

        val proto = form.protocol.trim().lowercase()
        val port = form.port.trim()
        val source = form.source.trim()
        val desc = form.description.trim()
        val provider = st.result?.provider.orEmpty()

        val err = when {
            proto !in listOf("tcp", "udp", "icmp", "all") -> "协议仅支持 tcp / udp / icmp / all"
            provider == "aliyun" && proto == "all" -> "阿里云轻量不支持 ALL 协议，请分别添加 TCP 与 UDP"
            (proto == "tcp" || proto == "udp") && port.isEmpty() -> "请填写端口或端口范围（如 80、80-90）"
            port.isNotEmpty() && port.uppercase() != "ALL" && !Regex("^[0-9,\\-/\\s]+$").matches(port) -> "端口格式不正确，示例：80、80-90、80,110 或 ALL"
            source.isEmpty() -> "来源 CIDR 不能为空（如 0.0.0.0/0 或具体 IP/32）"
            else -> null
        }
        if (err != null) {
            _ui.update { it.copy(addForm = it.addForm.copy(error = err)) }
            return
        }

        _ui.update { it.copy(addBusy = true, addForm = it.addForm.copy(error = null)) }
        viewModelScope.launch {
            when (val r = safeCall {
                repo.cloudSgCreateRule(
                    server = server,
                    node = st.node,
                    groupId = group.id,
                    protocol = proto,
                    port = if (proto == "all" && port.isEmpty()) "ALL" else port,
                    source = source,
                    description = desc,
                )
            }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(addBusy = false, addOpen = false, addForm = CloudSgAddForm()) }
                    toast("云安全组规则已添加", NoticeKind.Success)
                    load(refreshCloud = true)
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(addBusy = false, addForm = it.addForm.copy(error = if (r.isUnauthorized) null else r.message))
                    }
                }
            }
        }
    }

    fun deleteRule(ref: String) {
        val st = _ui.value
        if (!st.canWrite || st.deleteBusy || ref.isBlank()) return
        _ui.update { it.copy(deleteBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.cloudSgDeleteRule(server, st.node, ref) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(deleteBusy = false) }
                    toast("云安全组规则已删除", NoticeKind.Success)
                    load(refreshCloud = true)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(deleteBusy = false) }
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                }
            }
        }
    }
}
