package cn.clupanel.panel.ui.feature.dns

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.DnsAccount
import cn.clupanel.panel.data.api.DnsLog
import cn.clupanel.panel.data.api.DnsLogStats
import cn.clupanel.panel.data.api.DnsProvider
import cn.clupanel.panel.data.api.DnsRecord
import cn.clupanel.panel.data.api.DnsZone
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.DnsRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class DnsUiState(
    val role: String = "",
    val tab: Int = 0,
    val loadingAccounts: Boolean = true,
    val refreshing: Boolean = false,
    val providers: List<DnsProvider> = emptyList(),
    val accounts: List<DnsAccount> = emptyList(),
    val selectedAccountId: Long? = null,
    val accountsError: String? = null,
    val zones: List<DnsZone> = emptyList(),
    val selectedZone: String = "",
    val zonesLoading: Boolean = false,
    val zonesError: String? = null,
    val records: List<DnsRecord> = emptyList(),
    val recordsLoading: Boolean = false,
    val recordsError: String? = null,
    val recordSearch: String = "",
    // 解析日志
    val logsLoaded: Boolean = false,
    val logStats: DnsLogStats? = null,
    val logs: List<DnsLog> = emptyList(),
    val logsTotal: Long = 0,
    val logsLimit: Int = 20,
    val logsOffset: Int = 0,
    val logsStatus: String = "",
    val logsLoading: Boolean = false,
    val logsError: String? = null,
    // 账户表单弹窗
    val accountDialogOpen: Boolean = false,
    val editingAccount: DnsAccount? = null,
    val accName: String = "",
    val accProvider: String = "",
    val accFields: Map<String, String> = emptyMap(),
    val accBusy: Boolean = false,
    val accTesting: Boolean = false,
    val accError: String? = null,
    val accTestResult: String? = null,
    val accountDeleteBusy: Boolean = false,
    val savedTestAccountId: Long? = null,
    // 记录表单弹窗
    val recordDialogOpen: Boolean = false,
    val editingRecord: DnsRecord? = null,
    val recSub: String = "",
    val recType: String = "A",
    val recValue: String = "",
    val recTtl: String = "600",
    val recPriority: String = "10",
    val recBusy: Boolean = false,
    val recError: String? = null,
    val recordDeleting: Boolean = false,
) {
    val isViewer: Boolean get() = role == "viewer"
    val selectedAccount: DnsAccount? get() = accounts.firstOrNull { it.id == selectedAccountId }
}

class DnsViewModel(
    private val server: ServerInfo,
    private val repo: DnsRepo = DnsRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(DnsUiState())
    val ui: StateFlow<DnsUiState> = _ui.asStateFlow()

    private var refreshJob: Job? = null
    private var zonesJob: Job? = null
    private var recordsJob: Job? = null
    private var logsJob: Job? = null

    init {
        loadRole()
        loadInitial()
    }

    private fun loadRole() {
        viewModelScope.launch {
            when (val r = safeCall { authRepo.me(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(role = r.value.role) }
                is ApiResult.Failure -> Unit // 角色未知时按非 viewer 显示，写操作失败由后端兜底
            }
        }
    }

    private suspend fun loadProvidersInternal() {
        if (_ui.value.providers.isNotEmpty()) return
        when (val r = safeCall { repo.providers(server) }) {
            is ApiResult.Success -> _ui.update { it.copy(providers = r.value) }
            is ApiResult.Failure -> if (!r.isUnauthorized) {
                // 服务商元数据失败不阻塞账户列表，但给出轻提示便于排查
                toast("服务商列表加载失败：${r.message}", NoticeKind.Info)
            }
        }
    }

    private fun loadInitial() {
        viewModelScope.launch {
            _ui.update { it.copy(loadingAccounts = true) }
            loadProvidersInternal()
            when (val r = safeCall { repo.accounts(server) }) {
                is ApiResult.Success -> {
                    val accs = r.value
                    val sel = _ui.value.selectedAccountId?.takeIf { id -> accs.any { it.id == id } }
                        ?: accs.firstOrNull()?.id
                    _ui.update {
                        it.copy(
                            accounts = accs,
                            selectedAccountId = sel,
                            loadingAccounts = false,
                            accountsError = null,
                        )
                    }
                    if (sel != null) loadZones(sel, refresh = false) else clearZoneState()
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(
                        loadingAccounts = false,
                        accountsError = if (r.isUnauthorized) null else r.message,
                    )
                }
            }
        }
    }

    fun refresh() {
        if (_ui.value.refreshing) return
        refreshJob?.cancel()
        refreshJob = viewModelScope.launch {
            _ui.update { it.copy(refreshing = true) }
            if (_ui.value.tab == 0) {
                refreshProvidersIfEmpty()
                when (val r = safeCall { repo.accounts(server) }) {
                    is ApiResult.Success -> {
                        val accs = r.value
                        val sel = _ui.value.selectedAccountId?.takeIf { id -> accs.any { it.id == id } }
                            ?: accs.firstOrNull()?.id
                        _ui.update {
                            it.copy(
                                accounts = accs,
                                selectedAccountId = sel,
                                accountsError = null,
                                loadingAccounts = false,
                            )
                        }
                        if (sel != null) fetchZonesInternal(sel, refresh = true) else clearZoneState()
                    }
                    is ApiResult.Failure -> if (!r.isUnauthorized) _ui.update { it.copy(accountsError = r.message) }
                }
            } else {
                loadLogStatsInternal()
                fetchLogsInternal(resetPage = false)
            }
            _ui.update { it.copy(refreshing = false) }
        }
    }

    private suspend fun refreshProvidersIfEmpty() {
        if (_ui.value.providers.isNotEmpty()) return
        when (val r = safeCall { repo.providers(server) }) {
            is ApiResult.Success -> _ui.update { it.copy(providers = r.value) }
            is ApiResult.Failure -> Unit
        }
    }

    fun selectTab(index: Int) {
        _ui.update { it.copy(tab = index) }
        if (index == 1 && !_ui.value.logsLoaded && !_ui.value.logsLoading) {
            loadLogs()
        }
    }

    // ---- 账户选择 / Zone / 记录加载 ----

    fun selectAccount(accountId: Long) {
        if (_ui.value.selectedAccountId == accountId && !_ui.value.selectedZone.isBlank()) return
        zonesJob?.cancel()
        recordsJob?.cancel()
        clearZoneState()
        _ui.update { it.copy(selectedAccountId = accountId) }
        loadZones(accountId, refresh = false)
    }

    private fun clearZoneState() {
        _ui.update {
            it.copy(
                zones = emptyList(),
                selectedZone = "",
                zonesLoading = false,
                zonesError = null,
                records = emptyList(),
                recordsLoading = false,
                recordsError = null,
                recordSearch = "",
            )
        }
    }

    fun loadZones(accountId: Long, refresh: Boolean) {
        zonesJob?.cancel()
        zonesJob = viewModelScope.launch {
            fetchZonesInternal(accountId, refresh)
        }
    }

    private suspend fun fetchZonesInternal(accountId: Long, refresh: Boolean) {
        if (_ui.value.selectedAccountId != accountId) return
        _ui.update { it.copy(zonesLoading = true, zonesError = null) }
        when (val r = safeCall { repo.zones(server, accountId, refresh) }) {
            is ApiResult.Success -> {
                if (_ui.value.selectedAccountId != accountId) return
                val zs = r.value
                val selZone = _ui.value.selectedZone.takeIf { cur -> cur.isNotBlank() && zs.any { z -> z.name == cur } }
                    ?: zs.firstOrNull()?.name.orEmpty()
                _ui.update { it.copy(zones = zs, selectedZone = selZone, zonesLoading = false, zonesError = null) }
                if (selZone.isNotBlank()) fetchRecordsInternal(accountId, selZone, refresh)
                else _ui.update { it.copy(records = emptyList(), recordsLoading = false, recordsError = null) }
            }
            is ApiResult.Failure -> {
                if (_ui.value.selectedAccountId != accountId) return
                _ui.update {
                    it.copy(
                        zonesLoading = false,
                        zonesError = if (r.isUnauthorized) null else r.message,
                        recordsLoading = false,
                    )
                }
            }
        }
    }

    fun selectZone(zoneName: String) {
        if (zoneName == _ui.value.selectedZone && _ui.value.recordsError == null) return
        _ui.update { it.copy(selectedZone = zoneName, recordSearch = "") }
        loadRecords(refresh = false)
    }

    fun loadRecords(refresh: Boolean = false) {
        val accountId = _ui.value.selectedAccountId ?: return
        val zone = _ui.value.selectedZone
        if (zone.isBlank()) return
        recordsJob?.cancel()
        recordsJob = viewModelScope.launch {
            fetchRecordsInternal(accountId, zone, refresh)
        }
    }

    private suspend fun fetchRecordsInternal(accountId: Long, zone: String, refresh: Boolean) {
        _ui.update { it.copy(recordsLoading = true, recordsError = null) }
        when (val r = safeCall { repo.records(server, accountId, zone, refresh) }) {
            is ApiResult.Success -> {
                if (_ui.value.selectedAccountId != accountId || _ui.value.selectedZone != zone) return
                _ui.update { it.copy(records = r.value, recordsLoading = false, recordsError = null) }
            }
            is ApiResult.Failure -> {
                if (_ui.value.selectedAccountId != accountId || _ui.value.selectedZone != zone) return
                _ui.update {
                    it.copy(
                        recordsLoading = false,
                        recordsError = if (r.isUnauthorized) null else r.message,
                    )
                }
            }
        }
    }

    fun onRecordSearch(v: String) {
        _ui.update { it.copy(recordSearch = v) }
    }

    // ---- 解析日志 ----

    fun loadLogs() {
        loadLogStats()
        fetchLogs(resetPage = true)
    }

    fun loadLogStats() {
        viewModelScope.launch { loadLogStatsInternal() }
    }

    private suspend fun loadLogStatsInternal() {
        when (val r = safeCall { repo.logsStats(server) }) {
            is ApiResult.Success -> _ui.update { it.copy(logStats = r.value) }
            is ApiResult.Failure -> Unit
        }
    }

    fun setLogsStatus(status: String) {
        if (_ui.value.logsStatus == status) return
        _ui.update { it.copy(logsStatus = status, logsOffset = 0) }
        fetchLogs(resetPage = false)
    }

    fun logsPrevPage() {
        val s = _ui.value
        if (s.logsLoading || s.logsOffset <= 0) return
        _ui.update { it.copy(logsOffset = maxOf(0, it.logsOffset - it.logsLimit)) }
        fetchLogs(resetPage = false)
    }

    fun logsNextPage() {
        val s = _ui.value
        if (s.logsLoading || s.logsOffset + s.logsLimit >= s.logsTotal) return
        _ui.update { it.copy(logsOffset = it.logsOffset + it.logsLimit) }
        fetchLogs(resetPage = false)
    }

    private fun fetchLogs(resetPage: Boolean) {
        if (resetPage) _ui.update { it.copy(logsOffset = 0) }
        logsJob?.cancel()
        logsJob = viewModelScope.launch { fetchLogsInternal(resetPage) }
    }

    private suspend fun fetchLogsInternal(resetPage: Boolean) {
        val offset = if (resetPage) 0 else _ui.value.logsOffset
        val limit = _ui.value.logsLimit
        val status = _ui.value.logsStatus
        _ui.update { it.copy(logsLoading = true, logsError = null) }
        when (val r = safeCall { repo.logsPage(server, limit, offset, status, "", "") }) {
            is ApiResult.Success -> _ui.update {
                it.copy(
                    logs = r.value.items,
                    logsTotal = r.value.total,
                    logsOffset = r.value.offset,
                    logsLimit = if (r.value.limit > 0) r.value.limit else limit,
                    logsLoading = false,
                    logsError = null,
                    logsLoaded = true,
                )
            }
            is ApiResult.Failure -> _ui.update {
                it.copy(
                    logsLoading = false,
                    logsError = if (r.isUnauthorized) null else r.message,
                    logsLoaded = true,
                )
            }
        }
    }

    // ---- 账户新增 / 编辑 / 测试 / 删除 ----

    fun openAddAccount() {
        if (_ui.value.isViewer) return
        val supported = _ui.value.providers.filter { it.supported }
        val first = supported.firstOrNull()
        _ui.update {
            it.copy(
                accountDialogOpen = true,
                editingAccount = null,
                accName = "",
                accProvider = first?.id.orEmpty(),
                accFields = emptyMap(),
                accBusy = false,
                accTesting = false,
                accError = null,
                accTestResult = null,
            )
        }
    }

    fun openEditAccount(account: DnsAccount) {
        if (_ui.value.isViewer) return
        _ui.update {
            it.copy(
                accountDialogOpen = true,
                editingAccount = account,
                accName = account.name,
                accProvider = account.provider,
                accFields = emptyMap(),
                accBusy = false,
                accTesting = false,
                accError = null,
                accTestResult = null,
            )
        }
    }

    fun closeAccountDialog() {
        if (_ui.value.accBusy || _ui.value.accTesting) return
        _ui.update { it.copy(accountDialogOpen = false, editingAccount = null, accError = null, accTestResult = null) }
    }

    fun onAccName(v: String) = _ui.update { it.copy(accName = v, accError = null) }

    fun onAccProvider(pid: String) {
        if (_ui.value.editingAccount != null) return
        _ui.update { it.copy(accProvider = pid, accFields = emptyMap(), accTestResult = null, accError = null) }
    }

    fun onAccField(key: String, value: String) {
        _ui.update { it.copy(accFields = it.accFields + (key to value), accTestResult = null, accError = null) }
    }

    private fun validateAccountForm(s: DnsUiState): String? {
        val name = s.accName.trim()
        if (name.isEmpty()) return "请填写账户备注名称"
        if (s.accProvider.isBlank()) return "请选择 DNS 服务商"
        val spec = s.providers.firstOrNull { it.id == s.accProvider }
        if (s.editingAccount == null && spec != null) {
            val missing = spec.fields.filter { f ->
                f.required && s.accFields[f.key].orEmpty().trim().isEmpty()
            }.map { f -> f.label }
            if (missing.isNotEmpty()) return "请填写必填凭据：${missing.joinToString("、")}"
        }
        return null
    }

    fun submitAccount() {
        val s = _ui.value
        if (s.accBusy || s.accTesting || s.isViewer) return
        val err = validateAccountForm(s)
        if (err != null) {
            _ui.update { it.copy(accError = err) }
            return
        }
        val nonBlankFields = s.accFields.filterValues { it.trim().isNotEmpty() }
            .mapValues { it.value.trim() }
        _ui.update { it.copy(accBusy = true, accError = null) }
        viewModelScope.launch {
            val result = if (s.editingAccount == null) {
                safeCall<DnsAccount?> { repo.createAccount(server, s.accName.trim(), s.accProvider, nonBlankFields) }
            } else {
                safeCall<DnsAccount?> {
                    repo.updateAccount(
                        server,
                        s.editingAccount.id,
                        name = s.accName.trim(),
                        fields = nonBlankFields.ifEmpty { null },
                    )
                    null
                }
            }
            when (result) {
                is ApiResult.Success -> {
                    val isEdit = s.editingAccount != null
                    toast(if (isEdit) "账户已更新" else "DNS 账户已添加", NoticeKind.Success)
                    val newAccId = if (!isEdit) result.value?.id else s.editingAccount?.id
                    _ui.update { it.copy(accountDialogOpen = false, editingAccount = null, accBusy = false) }
                    // 刷新账户列表并选中刚新增/编辑的账户
                    reloadAccountsAfterMutation(preferAccountId = newAccId)
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(accBusy = false, accError = if (result.isUnauthorized) null else result.message)
                }
            }
        }
    }

    private fun reloadAccountsAfterMutation(preferAccountId: Long?) {
        viewModelScope.launch {
            _ui.update { it.copy(loadingAccounts = it.accounts.isEmpty()) }
            when (val r = safeCall { repo.accounts(server) }) {
                is ApiResult.Success -> {
                    val accs = r.value
                    val sel = preferAccountId?.takeIf { id -> id > 0 && accs.any { a -> a.id == id } }
                        ?: _ui.value.selectedAccountId?.takeIf { id -> accs.any { a -> a.id == id } }
                        ?: accs.firstOrNull()?.id
                    clearZoneState()
                    _ui.update {
                        it.copy(
                            accounts = accs,
                            selectedAccountId = sel,
                            loadingAccounts = false,
                            accountsError = null,
                        )
                    }
                    if (sel != null) loadZones(sel, refresh = false)
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) toast("刷新账户列表失败：${r.message}", NoticeKind.Error)
                    _ui.update { it.copy(loadingAccounts = false) }
                }
            }
        }
    }

    fun testAccountDialog() {
        val s = _ui.value
        if (s.accTesting || s.accBusy) return
        val fields = s.accFields.filterValues { it.trim().isNotEmpty() }.mapValues { it.value.trim() }
        if (s.accProvider.isBlank()) {
            _ui.update { it.copy(accError = "请先选择 DNS 服务商") }
            return
        }
        if (s.editingAccount == null) {
            val spec = s.providers.firstOrNull { it.id == s.accProvider }
            val missing = spec?.fields.orEmpty()
                .filter { f -> f.required && fields[f.key].orEmpty().isBlank() }
                .map { it.label }
            if (missing.isNotEmpty()) {
                _ui.update { it.copy(accError = "请先填写必填凭据：${missing.joinToString("、")}") }
                return
            }
        }
        _ui.update { it.copy(accTesting = true, accError = null, accTestResult = null) }
        viewModelScope.launch {
            val editId = s.editingAccount?.id?.takeIf { it > 0 }
            when (val r = safeCall { repo.testAccountPrecheck(server, s.accProvider, editId, fields.ifEmpty { null }) }) {
                is ApiResult.Success -> {
                    val z = r.value
                    val sample = z.zones.take(3).joinToString("、")
                    val msg = buildString {
                        append("连接成功，可管理 ").append(z.count).append(" 个域名")
                        if (sample.isNotBlank()) append("（").append(sample).append(if (z.count > 3) " 等）" else "）")
                    }
                    _ui.update { it.copy(accTesting = false, accTestResult = msg, accError = null) }
                    toast("连接测试通过", NoticeKind.Success)
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(accTesting = false, accTestResult = null, accError = if (r.isUnauthorized) null else r.message)
                }
            }
        }
    }

    fun testSavedAccount(account: DnsAccount) {
        if (_ui.value.savedTestAccountId != null) return
        _ui.update { it.copy(savedTestAccountId = account.id) }
        viewModelScope.launch {
            when (val r = safeCall { repo.testSavedAccount(server, account.id) }) {
                is ApiResult.Success -> toast("「${account.name}」连接成功，共 ${r.value.count} 个域名", NoticeKind.Success)
                is ApiResult.Failure -> if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
            }
            _ui.update { it.copy(savedTestAccountId = null) }
        }
    }

    fun deleteAccount(account: DnsAccount, onDone: () -> Unit = {}) {
        if (_ui.value.accountDeleteBusy || _ui.value.isViewer) return
        _ui.update { it.copy(accountDeleteBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.deleteAccount(server, account.id) }) {
                is ApiResult.Success -> {
                    toast("已删除账户「${account.name}」", NoticeKind.Success)
                    _ui.update { it.copy(accountDeleteBusy = false) }
                    onDone()
                    val nextId = if (_ui.value.selectedAccountId == account.id) null else _ui.value.selectedAccountId
                    reloadAccountsAfterMutation(nextId)
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                    _ui.update { it.copy(accountDeleteBusy = false) }
                }
            }
        }
    }

    // ---- 解析记录新增 / 编辑 / 删除 ----

    private fun supportedRecordTypes(): List<String> {
        val defaults = listOf("A", "AAAA", "CNAME", "TXT", "MX")
        val acc = _ui.value.selectedAccount ?: return defaults
        val providerTypes = _ui.value.providers.firstOrNull { it.id == acc.provider }?.types.orEmpty()
        if (providerTypes.isEmpty()) return defaults
        val filtered = defaults.filter { it in providerTypes }
        return filtered.ifEmpty { defaults }
    }

    fun openCreateRecord() {
        val s = _ui.value
        if (s.isViewer || s.selectedAccountId == null || s.selectedZone.isBlank()) return
        _ui.update {
            it.copy(
                recordDialogOpen = true,
                editingRecord = null,
                recSub = "",
                recType = "A",
                recValue = "",
                recTtl = "600",
                recPriority = "10",
                recBusy = false,
                recError = null,
            )
        }
    }

    fun openEditRecord(rec: DnsRecord) {
        val s = _ui.value
        if (s.isViewer) return
        val zone = s.selectedZone
        val fullName = rec.name.trim().removeSuffix(".")
        val sub = when {
            fullName.equals(zone, ignoreCase = true) || fullName == "@" -> "@"
            fullName.endsWith(".$zone", ignoreCase = true) -> fullName.dropLast(zone.length + 1)
            else -> fullName
        }
        var value = rec.value
        var priority = "10"
        if (rec.type.equals("MX", ignoreCase = true)) {
            val parts = rec.value.trim().split(Regex("\\s+"))
            if (parts.size == 2 && parts[0].toIntOrNull() != null) {
                priority = parts[0]
                value = parts[1]
            }
        }
        _ui.update {
            it.copy(
                recordDialogOpen = true,
                editingRecord = rec,
                recSub = sub,
                recType = rec.type.uppercase().ifBlank { "A" },
                recValue = value,
                recTtl = rec.ttl.takeIf { t -> t > 0 }?.toString() ?: "600",
                recPriority = priority,
                recBusy = false,
                recError = null,
            )
        }
    }

    fun closeRecordDialog() {
        if (_ui.value.recBusy) return
        _ui.update { it.copy(recordDialogOpen = false, editingRecord = null, recError = null) }
    }

    fun onRecSub(v: String) = _ui.update { it.copy(recSub = v, recError = null) }
    fun onRecType(v: String) = _ui.update { it.copy(recType = v, recError = null) }
    fun onRecValue(v: String) = _ui.update { it.copy(recValue = v, recError = null) }
    fun onRecTtl(v: String) = _ui.update { it.copy(recTtl = v.filter(Char::isDigit), recError = null) }
    fun onRecPriority(v: String) = _ui.update { it.copy(recPriority = v.filter(Char::isDigit), recError = null) }

    fun submitRecord() {
        val s = _ui.value
        if (s.recBusy || s.isViewer) return
        val accountId = s.selectedAccountId ?: return
        val zone = s.selectedZone
        if (zone.isBlank()) return
        val value = s.recValue.trim()
        val ttl = s.recTtl.trim().toIntOrNull()
        val priority = if (s.recType == "MX") s.recPriority.trim().ifEmpty { "10" }.toIntOrNull() else 0
        val err = when {
            value.isEmpty() -> "请填写记录值"
            ttl == null || ttl <= 0 || ttl > 604800 -> "TTL 应为 1 ~ 604800 之间的整数"
            s.recType == "MX" && (priority == null || priority < 0 || priority > 65535) -> "MX 优先级应为 0 ~ 65535 之间的整数"
            else -> null
        }
        if (err != null) {
            _ui.update { it.copy(recError = err) }
            return
        }
        val sub = s.recSub.trim().removeSuffix(".")
        val cleanTtl = ttl ?: 600
        val cleanPriority = priority ?: 10
        val editing = s.editingRecord
        _ui.update { it.copy(recBusy = true, recError = null) }
        viewModelScope.launch {
            val r = if (editing == null) {
                safeCall { repo.createRecord(server, accountId, zone, sub, s.recType, value, cleanTtl, cleanPriority) }
            } else {
                safeCall { repo.updateRecord(server, accountId, editing.id, zone, sub, s.recType, value, cleanTtl, cleanPriority) }
            }
            when (r) {
                is ApiResult.Success -> {
                    toast(if (editing == null) "解析记录已添加" else "解析记录已更新", NoticeKind.Success)
                    _ui.update { it.copy(recordDialogOpen = false, editingRecord = null, recBusy = false) }
                    loadRecords(refresh = false)
                }
                is ApiResult.Failure -> _ui.update {
                    it.copy(recBusy = false, recError = if (r.isUnauthorized) null else r.message)
                }
            }
        }
    }

    fun recordTypeOptions(): List<String> = supportedRecordTypes()

    fun deleteRecord(rec: DnsRecord, onDone: () -> Unit = {}) {
        val s = _ui.value
        val accountId = s.selectedAccountId ?: return
        val zone = s.selectedZone
        if (s.recordDeleting || s.isViewer || zone.isBlank()) return
        _ui.update { it.copy(recordDeleting = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.deleteRecord(server, accountId, rec.id, zone) }) {
                is ApiResult.Success -> {
                    toast("已删除解析记录 ${rec.name}", NoticeKind.Success)
                    _ui.update { it.copy(recordDeleting = false) }
                    onDone()
                    loadRecords(refresh = false)
                    loadLogStatsInternalIfLogsLoaded()
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                    _ui.update { it.copy(recordDeleting = false) }
                }
            }
        }
    }

    private fun loadLogStatsInternalIfLogsLoaded() {
        if (_ui.value.logsLoaded) loadLogStats()
    }
}
