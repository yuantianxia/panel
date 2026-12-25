package cn.clupanel.panel.ui.feature.sites

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.util.humanSize
import cn.clupanel.panel.data.CertInfo
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.ApplyCertResult
import cn.clupanel.panel.data.api.SiteBackupItem
import cn.clupanel.panel.data.api.SiteCreateReq
import cn.clupanel.panel.data.api.SiteDetail
import cn.clupanel.panel.data.api.SiteUpdateReq
import cn.clupanel.panel.data.api.WebConfigFile
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.data.repo.SiteRepo
import cn.clupanel.panel.data.Http
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonArray

sealed interface SiteConfirmRequest {
    data class RestoreBackup(val site: SiteDetail, val backup: SiteBackupItem) : SiteConfirmRequest
    data class DeleteBackup(val backup: SiteBackupItem) : SiteConfirmRequest
    data class EngineAction(val engineName: String, val engineLabel: String, val action: String) : SiteConfirmRequest
    data class SaveConfig(val engineName: String, val file: String, val dir: String, val content: String) : SiteConfirmRequest
}

data class SitesUiState(
    val tab: Int = 0,
    val role: String = "",
    val sites: List<SiteDetail> = emptyList(),
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val err: String? = null,
    val query: String = "",
    val busyIds: Set<Long> = emptySet(),
    val detailId: Long? = null,
    val detailErr: String? = null,
    val showCreate: Boolean = false,
    val createBusy: Boolean = false,
    val createErr: String? = null,
    val editTarget: SiteDetail? = null,
    val editBusy: Boolean = false,
    val editErr: String? = null,
    val deleteTarget: SiteDetail? = null,
    val deleteBusy: Boolean = false,
    val deleteErr: String? = null,
    val certSiteId: Long? = null,
    val certs: List<CertInfo> = emptyList(),
    val certLoading: Boolean = false,
    val certBusy: Boolean = false,
    val certErr: String? = null,
    val certResult: ApplyCertResult? = null,
    val backupSiteId: Long? = null,
    val backups: List<SiteBackupItem> = emptyList(),
    val backupsLoading: Boolean = false,
    val backupActionBusy: Boolean = false,
    val backupErr: String? = null,
    val realIpSiteId: Long? = null,
    val realIpBusy: Boolean = false,
    val realIpErr: String? = null,
    val confirm: SiteConfirmRequest? = null,
    val confirmBusy: Boolean = false,
    val infoDialog: Pair<String, String>? = null,
    val webServers: List<WebEngineUi> = emptyList(),
    val webDefault: String = "",
    val wsLoading: Boolean = false,
    val wsLoaded: Boolean = false,
    val wsErr: String? = null,
    val wsBusyNames: Set<String> = emptySet(),
    val configEngineName: String? = null,
    val configEngineLabel: String = "",
    val configFiles: List<WebConfigFile> = emptyList(),
    val configFilesLoading: Boolean = false,
    val configFilesErr: String? = null,
    val selectedConfigKey: String? = null,
    val configContent: String = "",
    val configContentLoading: Boolean = false,
    val configSaving: Boolean = false,
    val configErr: String? = null,
    val configSaveNote: Pair<Boolean, String>? = null,
    val logTarget: SiteDetail? = null,
    val logType: String = "access",
    val logLines: Int = 200,
    val logText: String = "",
    val logLoading: Boolean = false,
    val logErr: String? = null,
) {
    val canWrite: Boolean get() = role != "viewer"
}

/** 别名便于 UI 引用引擎类型（直接映射 data.api.WebEngine）。 */
typealias WebEngineUi = cn.clupanel.panel.data.api.WebEngine

class SitesViewModel(
    private val server: ServerInfo,
    private val repo: SiteRepo = SiteRepo(),
    private val authRepo: AuthRepo = AuthRepo(),
) : BaseViewModel() {

    private val _uiState = MutableStateFlow(SitesUiState())
    val uiState: StateFlow<SitesUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null
    private var logJob: Job? = null
    private var wsJob: Job? = null

    init {
        loadRole()
        loadSites(initial = true)
    }

    private fun loadRole() {
        viewModelScope.launch {
            when (val r = safeCall { authRepo.me(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(role = r.value.role) }
                is ApiResult.Failure -> Unit // 401 已由 safeCall 全局处理；其余失败不阻断浏览
            }
        }
    }

    // ---- 站点列表与启停 ----

    fun loadSites(initial: Boolean = false, showRefreshing: Boolean = false) {
        loadJob?.cancel()
        loadJob = viewModelScope.launch {
            _uiState.update {
                it.copy(
                    loading = initial && it.sites.isEmpty(),
                    refreshing = showRefreshing,
                )
            }
            when (val r = safeCall { repo.siteDetails(server) }) {
                is ApiResult.Success -> _uiState.update {
                    it.copy(sites = r.value, loading = false, refreshing = false, err = null)
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(
                        loading = false,
                        refreshing = false,
                        err = if (r.isUnauthorized) it.err else r.message,
                    )
                }
            }
        }
    }

    private suspend fun refreshSitesQuietly(): List<SiteDetail>? {
        return when (val r = safeCall { repo.siteDetails(server) }) {
            is ApiResult.Success -> {
                _uiState.update { it.copy(sites = r.value, err = null, loading = false, refreshing = false) }
                r.value
            }
            is ApiResult.Failure -> {
                if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                null
            }
        }
    }

    fun refresh() {
        if (_uiState.value.tab == 1) {
            loadWebServers(showRefreshing = true)
        } else {
            loadSites(showRefreshing = true)
        }
    }

    fun selectTab(index: Int) {
        _uiState.update { it.copy(tab = index) }
        if (index == 1 && !_uiState.value.wsLoaded && !_uiState.value.wsLoading) {
            loadWebServers()
        }
    }

    fun setQuery(q: String) {
        _uiState.update { it.copy(query = q) }
    }

    fun toggle(site: SiteDetail) {
        if (site.system || !_uiState.value.canWrite) return
        if (site.id in _uiState.value.busyIds) return
        _uiState.update { it.copy(busyIds = it.busyIds + site.id) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.toggleSite(server, site.id) }) {
                    is ApiResult.Success -> {
                        toast(if (site.enabled) "已停用 ${site.name}" else "已启用 ${site.name}", NoticeKind.Success)
                        refreshSitesQuietly()
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                    }
                }
            } finally {
                _uiState.update { it.copy(busyIds = it.busyIds - site.id) }
            }
        }
    }

    // ---- 详情与删除 ----

    fun openDetail(site: SiteDetail) {
        _uiState.update { it.copy(detailId = site.id, detailErr = null) }
    }

    fun closeDetail() {
        _uiState.update { it.copy(detailId = null, detailErr = null) }
    }

    fun openDeleteSite(site: SiteDetail) {
        if (!_uiState.value.canWrite || site.system) return
        _uiState.update { it.copy(deleteTarget = site, deleteBusy = false, deleteErr = null) }
    }

    fun closeDeleteSite() {
        if (_uiState.value.deleteBusy) return
        _uiState.update { it.copy(deleteTarget = null, deleteErr = null) }
    }

    fun deleteSite(deleteFiles: Boolean) {
        val target = _uiState.value.deleteTarget ?: return
        if (_uiState.value.deleteBusy) return
        _uiState.update { it.copy(deleteBusy = true, deleteErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.deleteSite(server, target.id, deleteFiles) }) {
                is ApiResult.Success -> {
                    _uiState.update {
                        it.copy(
                            deleteTarget = null,
                            deleteBusy = false,
                            deleteErr = null,
                            detailId = if (it.detailId == target.id) null else it.detailId,
                        )
                    }
                    toast("已删除站点 ${target.name}", NoticeKind.Success)
                    val extras = buildList {
                        if (r.value.warn.isNotBlank()) add(r.value.warn)
                        r.value.dns_errors.orEmpty().takeIf { it.isNotEmpty() }?.let { add("DNS 清理提示：\n" + it.joinToString("\n")) }
                        r.value.cdn_errors.orEmpty().takeIf { it.isNotEmpty() }?.let { add("CDN 清理提示：\n" + it.joinToString("\n")) }
                    }
                    if (extras.isNotEmpty()) {
                        _uiState.update { it.copy(infoDialog = "站点已删除（含注意事项）" to extras.joinToString("\n\n")) }
                    }
                    refreshSitesQuietly()
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(deleteBusy = false, deleteErr = if (r.isUnauthorized) it.deleteErr else r.message)
                }
            }
        }
    }

    // ---- 新建站点 ----

    fun openCreate() {
        if (!_uiState.value.canWrite) return
        _uiState.update { it.copy(showCreate = true, createErr = null, createBusy = false) }
    }

    fun closeCreate() {
        if (_uiState.value.createBusy) return
        _uiState.update { it.copy(showCreate = false, createErr = null) }
    }

    fun createSite(
        name: String,
        type: String,
        domains: String,
        root: String,
        phpSocket: String,
        upstream: String,
        webServer: String,
        forceHttps: Boolean,
        accessMode: String,
    ) {
        if (!_uiState.value.canWrite || _uiState.value.createBusy) return
        val cleanName = name.trim()
        if (!SITE_NAME_RE.matches(cleanName)) {
            _uiState.update { it.copy(createErr = "站点名称需为 2-64 位小写字母/数字/点/短横线，且首尾为字母或数字") }
            return
        }
        val normDomains = normalizeDomainList(domains)
        if (normDomains.isBlank()) {
            _uiState.update { it.copy(createErr = "请至少填写一个域名（多个域名用空格分隔）") }
            return
        }
        val cleanRoot = root.trim()
        val cleanUpstream = upstream.trim()
        when (type) {
            "static", "php" -> {
                if (cleanRoot.isNotEmpty() && (!cleanRoot.startsWith("/www/wwwroot/") || cleanRoot.trimEnd('/') == "/www/wwwroot")) {
                    _uiState.update { it.copy(createErr = "新建网站根目录需位于 /www/wwwroot/ 下，或留空自动生成") }
                    return
                }
            }
            "proxy" -> {
                if (cleanUpstream.isEmpty() || !(cleanUpstream.startsWith("http://") || cleanUpstream.startsWith("https://") || cleanUpstream.startsWith("unix:"))) {
                    _uiState.update { it.copy(createErr = "反向代理目标需以 http://、https:// 或 unix: 开头") }
                    return
                }
            }
            else -> {
                _uiState.update { it.copy(createErr = "请选择站点类型") }
                return
            }
        }
        val req = SiteCreateReq(
            name = cleanName,
            web_server = webServer,
            type = type,
            root = cleanRoot,
            php_socket = phpSocket.trim(),
            upstream = cleanUpstream,
            domains = normDomains,
            force_https = forceHttps,
            access_mode = accessMode,
        )
        _uiState.update { it.copy(createBusy = true, createErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.createSite(server, req) }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(showCreate = false, createBusy = false, createErr = null) }
                    toast(
                        if (forceHttps) "已创建 ${r.value.name}；未绑定证书时请先绑定 SSL 后再访问 HTTPS" else "已创建站点 ${r.value.name}",
                        NoticeKind.Success,
                    )
                    refreshSitesQuietly()
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(createBusy = false, createErr = if (r.isUnauthorized) it.createErr else r.message)
                }
            }
        }
    }

    // ---- 编辑站点配置 ----

    fun openEdit(site: SiteDetail) {
        if (!_uiState.value.canWrite) return
        _uiState.update { it.copy(editTarget = site, editBusy = false, editErr = null) }
    }

    fun closeEdit() {
        if (_uiState.value.editBusy) return
        _uiState.update { it.copy(editTarget = null, editErr = null) }
    }

    fun updateSite(
        type: String,
        domains: String,
        root: String,
        phpSocket: String,
        upstream: String,
        locations: String,
        forceHttps: Boolean,
        accessMode: String,
    ) {
        val target = _uiState.value.editTarget ?: return
        if (!_uiState.value.canWrite || _uiState.value.editBusy) return
        val normDomains = normalizeDomainList(domains)
        if (normDomains.isBlank()) {
            _uiState.update { it.copy(editErr = "请至少填写一个域名") }
            return
        }
        val cleanRoot = root.trim()
        val cleanUpstream = upstream.trim()
        when (type) {
            "static", "php" -> {
                if (!cleanRoot.startsWith("/")) {
                    _uiState.update { it.copy(editErr = "站点根目录必须为绝对路径（以 / 开头）") }
                    return
                }
            }
            "proxy" -> {
                if (!(cleanUpstream.startsWith("http://") || cleanUpstream.startsWith("https://") || cleanUpstream.startsWith("unix:"))) {
                    _uiState.update { it.copy(editErr = "反代目标需以 http://、https:// 或 unix: 开头") }
                    return
                }
            }
            else -> {
                _uiState.update { it.copy(editErr = "站点类型非法") }
                return
            }
        }
        val cleanLocations = locations.trim()
        if (cleanLocations.isNotEmpty()) {
            val ok = runCatching { Http.json.parseToJsonElement(cleanLocations) is JsonArray }.getOrDefault(false)
            if (!ok) {
                _uiState.update { it.copy(editErr = "附加反代规则 locations 必须是非空或合法的 JSON 数组，如 [{\"prefix\":\"/api\",\"target\":\"http://127.0.0.1:9000\"}]") }
                return
            }
        }
        // 回填后端会整体覆盖但本弹窗不改的字段，避免 SSL 证书与 DNS 配置被清空
        val req = SiteUpdateReq(
            type = type,
            root = cleanRoot,
            php_socket = phpSocket.trim(),
            upstream = cleanUpstream,
            locations = cleanLocations,
            domains = normDomains,
            ssl_cert = target.ssl_cert,
            ssl_key = target.ssl_key,
            force_https = forceHttps,
            dns_account_id = target.dns_account_id,
            access_mode = accessMode,
        )
        _uiState.update { it.copy(editBusy = true, editErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.updateSite(server, target.id, req) }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(editTarget = null, editBusy = false, editErr = null) }
                    toast("已保存 ${target.name} 配置", NoticeKind.Success)
                    refreshSitesQuietly()
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(editBusy = false, editErr = if (r.isUnauthorized) it.editErr else r.message)
                }
            }
        }
    }

    // ---- SSL 证书绑定 ----

    fun openCertDialog(site: SiteDetail) {
        if (!_uiState.value.canWrite) return
        _uiState.update {
            it.copy(certSiteId = site.id, certErr = null, certResult = null, certLoading = true, certs = emptyList())
        }
        loadCerts()
    }

    private fun loadCerts() {
        viewModelScope.launch {
            when (val r = safeCall { repo.certs(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(certs = r.value, certLoading = false, certErr = null) }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(certLoading = false, certErr = if (r.isUnauthorized) it.certErr else r.message)
                }
            }
        }
    }

    fun closeCertDialog() {
        if (_uiState.value.certBusy) return
        _uiState.update { it.copy(certSiteId = null, certErr = null, certResult = null) }
    }

    fun applyCert(certDomain: String, forceHttps: Boolean) {
        val siteId = _uiState.value.certSiteId ?: return
        if (_uiState.value.certBusy) return
        if (certDomain.isBlank()) {
            _uiState.update { it.copy(certErr = "请选择要绑定的证书域名") }
            return
        }
        _uiState.update { it.copy(certBusy = true, certErr = null, certResult = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.applyCert(server, siteId, certDomain, forceHttps) }) {
                is ApiResult.Success -> {
                    val item = r.value.results.firstOrNull { it.site_id == siteId } ?: r.value.results.firstOrNull()
                    _uiState.update { it.copy(certBusy = false, certResult = r.value, certErr = null) }
                    if (item?.ok == true) {
                        toast("证书已部署到站点", NoticeKind.Success)
                    } else if (item != null) {
                        toast(item.error.ifBlank { "证书部署失败" }, NoticeKind.Error)
                    } else {
                        toast("证书部署接口已返回，请查看详情", NoticeKind.Info)
                    }
                    refreshSitesQuietly()
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(certBusy = false, certErr = if (r.isUnauthorized) it.certErr else r.message)
                }
            }
        }
    }

    // ---- 备份、恢复与删除备份 ----

    fun createBackup(site: SiteDetail, fromDialog: Boolean = false) {
        if (!_uiState.value.canWrite || _uiState.value.backupActionBusy) return
        _uiState.update {
            it.copy(
                backupActionBusy = true,
                backupErr = if (fromDialog) null else it.backupErr,
                detailErr = null,
            )
        }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.createSiteBackup(server, site.id) }) {
                    is ApiResult.Success -> {
                        val text = buildString {
                            append("备份文件：").append(r.value.file.ifBlank { "-" }).append('\n')
                            append("文件大小：").append(humanSize(r.value.size))
                            if (r.value.warning.isNotBlank()) append("\n\n注意：").append(r.value.warning)
                        }
                        _uiState.update {
                            it.copy(
                                infoDialog = "站点备份成功" to text,
                                backupActionBusy = false,
                            )
                        }
                        toast("备份完成：${humanSize(r.value.size)}", NoticeKind.Success)
                        if (fromDialog || _uiState.value.backupSiteId == site.id) loadBackups()
                    }
                    is ApiResult.Failure -> {
                        _uiState.update { it.copy(backupActionBusy = false) }
                        if (!r.isUnauthorized) {
                            if (fromDialog) {
                                _uiState.update { it.copy(backupErr = r.message) }
                            } else if (_uiState.value.detailId == site.id) {
                                _uiState.update { it.copy(detailErr = r.message) }
                            } else {
                                toast(r.message, NoticeKind.Error)
                            }
                        }
                    }
                }
            } finally {
                _uiState.update { it.copy(backupActionBusy = false) }
            }
        }
    }

    fun openBackups(site: SiteDetail) {
        _uiState.update { it.copy(backupSiteId = site.id, backups = emptyList(), backupErr = null, backupsLoading = true) }
        loadBackups()
    }

    fun closeBackups() {
        if (_uiState.value.confirmBusy || _uiState.value.backupActionBusy) return
        _uiState.update { it.copy(backupSiteId = null, backups = emptyList(), backupErr = null) }
    }

    fun reloadBackups() {
        if (_uiState.value.backupSiteId != null) loadBackups()
    }

    private fun loadBackups() {
        viewModelScope.launch {
            _uiState.update { it.copy(backupsLoading = true) }
            when (val r = safeCall { repo.siteBackups(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(backups = r.value, backupsLoading = false, backupErr = null) }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(backupsLoading = false, backupErr = if (r.isUnauthorized) it.backupErr else r.message)
                }
            }
        }
    }

    // ---- 反测绘与真实 IP ----

    fun toggleAntimap(site: SiteDetail) {
        if (!_uiState.value.canWrite) return
        if (site.id in _uiState.value.busyIds) return
        _uiState.update { it.copy(busyIds = it.busyIds + site.id, detailErr = null) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.setAntimap(server, site.id, !site.antimap) }) {
                    is ApiResult.Success -> {
                        toast(if (r.value) "已部署站点反测绘规则" else "已移除站点反测绘规则", NoticeKind.Success)
                        refreshSitesQuietly()
                    }
                    is ApiResult.Failure -> if (!r.isUnauthorized) {
                        if (_uiState.value.detailId == site.id) {
                            _uiState.update { it.copy(detailErr = r.message) }
                        }
                        toast(r.message, NoticeKind.Error)
                    }
                }
            } finally {
                _uiState.update { it.copy(busyIds = it.busyIds - site.id) }
            }
        }
    }

    fun openRealIp(site: SiteDetail) {
        if (!_uiState.value.canWrite) return
        _uiState.update { it.copy(realIpSiteId = site.id, realIpErr = null, realIpBusy = false) }
    }

    fun closeRealIp() {
        if (_uiState.value.realIpBusy) return
        _uiState.update { it.copy(realIpSiteId = null, realIpErr = null) }
    }

    fun setRealIp(header: String, from: String) {
        val siteId = _uiState.value.realIpSiteId ?: return
        if (_uiState.value.realIpBusy) return
        val h = header.trim()
        if (h.isNotEmpty() && !HEADER_RE.matches(h)) {
            _uiState.update { it.copy(realIpErr = "请求头名称需以字母开头，仅含字母/数字/中划线/下划线") }
            return
        }
        _uiState.update { it.copy(realIpBusy = true, realIpErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.setRealIp(server, siteId, h, from.trim()) }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(realIpSiteId = null, realIpBusy = false, realIpErr = null) }
                    toast(if (h.isBlank()) "已关闭该站点真实 IP 透传" else "已保存真实 IP 设置", NoticeKind.Success)
                    refreshSitesQuietly()
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(realIpBusy = false, realIpErr = if (r.isUnauthorized) it.realIpErr else r.message)
                }
            }
        }
    }

    // ---- 通用确认弹窗（恢复/删备份/引擎操作/保存配置） ----

    fun requestRestore(backup: SiteBackupItem) {
        if (!_uiState.value.canWrite) return
        val site = _uiState.value.sites.firstOrNull { it.id == _uiState.value.backupSiteId } ?: return
        _uiState.update { it.copy(confirm = SiteConfirmRequest.RestoreBackup(site, backup)) }
    }

    fun requestDeleteBackup(backup: SiteBackupItem) {
        if (!_uiState.value.canWrite) return
        _uiState.update { it.copy(confirm = SiteConfirmRequest.DeleteBackup(backup)) }
    }

    fun requestEngineAction(engine: WebEngineUi, action: String) {
        if (!_uiState.value.canWrite || !engine.installed) return
        if (action in setOf("stop", "restart", "activate")) {
            _uiState.update { it.copy(confirm = SiteConfirmRequest.EngineAction(engine.name, engine.label, action)) }
        } else {
            executeEngineAction(engine.name, engine.label, action)
        }
    }

    fun requestSaveConfig() {
        val st = _uiState.value
        val engineName = st.configEngineName ?: return
        val selected = st.configFiles.firstOrNull { "${it.dir}/${it.file}" == st.selectedConfigKey } ?: return
        _uiState.update {
            it.copy(confirm = SiteConfirmRequest.SaveConfig(engineName, selected.file, selected.dir, st.configContent))
        }
    }

    fun dismissConfirm() {
        if (_uiState.value.confirmBusy) return
        _uiState.update { it.copy(confirm = null) }
    }

    fun runConfirm() {
        val req = _uiState.value.confirm ?: return
        if (_uiState.value.confirmBusy) return
        when (req) {
            is SiteConfirmRequest.RestoreBackup -> doRestoreBackup(req.site, req.backup)
            is SiteConfirmRequest.DeleteBackup -> doDeleteBackup(req.backup)
            is SiteConfirmRequest.EngineAction -> {
                _uiState.update { it.copy(confirm = null) }
                executeEngineAction(req.engineName, req.engineLabel, req.action)
            }
            is SiteConfirmRequest.SaveConfig -> doSaveConfig(req)
        }
    }

    private fun doRestoreBackup(site: SiteDetail, backup: SiteBackupItem) {
        _uiState.update { it.copy(confirmBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.restoreSiteBackup(server, site.id, backup.file) }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(confirm = null, confirmBusy = false) }
                    toast(r.value.message.ifBlank { "站点数据已恢复" }, NoticeKind.Success)
                    loadBackups()
                }
                is ApiResult.Failure -> {
                    _uiState.update { it.copy(confirmBusy = false, confirm = null) }
                    if (!r.isUnauthorized) {
                        _uiState.update { it.copy(backupErr = r.message) }
                        toast(r.message, NoticeKind.Error)
                    }
                }
            }
        }
    }

    private fun doDeleteBackup(backup: SiteBackupItem) {
        _uiState.update { it.copy(confirmBusy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.deleteSiteBackup(server, backup.file) }) {
                is ApiResult.Success -> {
                    _uiState.update { it.copy(confirm = null, confirmBusy = false) }
                    toast("已删除备份 ${backup.file}", NoticeKind.Success)
                    loadBackups()
                }
                is ApiResult.Failure -> {
                    _uiState.update { it.copy(confirmBusy = false, confirm = null) }
                    if (!r.isUnauthorized) {
                        _uiState.update { it.copy(backupErr = r.message) }
                        toast(r.message, NoticeKind.Error)
                    }
                }
            }
        }
    }

    // ---- Web 服务器多引擎 ----

    fun loadWebServers(showRefreshing: Boolean = false) {
        wsJob?.cancel()
        wsJob = viewModelScope.launch {
            _uiState.update {
                it.copy(
                    wsLoading = true,
                    refreshing = showRefreshing && it.tab == 1,
                    wsErr = if (showRefreshing) null else it.wsErr,
                )
            }
            when (val r = safeCall { repo.webservers(server) }) {
                is ApiResult.Success -> _uiState.update {
                    it.copy(
                        webServers = r.value.engines,
                        webDefault = r.value.default,
                        wsLoading = false,
                        wsLoaded = true,
                        wsErr = null,
                        refreshing = false,
                    )
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(
                        wsLoading = false,
                        wsLoaded = true,
                        wsErr = if (r.isUnauthorized) it.wsErr else r.message,
                        refreshing = false,
                    )
                }
            }
        }
    }

    private fun executeEngineAction(name: String, label: String, action: String) {
        if (!_uiState.value.canWrite || name in _uiState.value.wsBusyNames) return
        _uiState.update { it.copy(wsBusyNames = it.wsBusyNames + name) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.webserverAction(server, name, action) }) {
                    is ApiResult.Success -> {
                        val text = when (action) {
                            "start" -> "$label 已启动"
                            "stop" -> "$label 已停止"
                            "restart" -> "$label 已重启"
                            "reload" -> "$label 配置已重载"
                            "activate" -> "已切换到 $label（其他引擎已停止）"
                            else -> "$label 操作完成"
                        }
                        toast(text, NoticeKind.Success)
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                    }
                }
            } finally {
                _uiState.update { it.copy(wsBusyNames = it.wsBusyNames - name) }
                loadWebServers()
            }
        }
    }

    fun openEngineConfigs(engine: WebEngineUi) {
        _uiState.update {
            it.copy(
                configEngineName = engine.name,
                configEngineLabel = engine.label.ifBlank { engine.name },
                configFiles = emptyList(),
                configFilesLoading = true,
                configFilesErr = null,
                selectedConfigKey = null,
                configContent = "",
                configContentLoading = false,
                configErr = null,
                configSaveNote = null,
            )
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.webserverConfigs(server, engine.name) }) {
                is ApiResult.Success -> {
                    val files = r.value
                    _uiState.update { it.copy(configFiles = files, configFilesLoading = false, configFilesErr = null) }
                    val first = files.firstOrNull()
                    if (first != null && _uiState.value.selectedConfigKey == null) {
                        selectConfigFile(first)
                    }
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(configFilesLoading = false, configFilesErr = if (r.isUnauthorized) it.configFilesErr else r.message)
                }
            }
        }
    }

    fun closeEngineConfigs() {
        if (_uiState.value.configSaving) return
        _uiState.update {
            it.copy(
                configEngineName = null,
                configFiles = emptyList(),
                selectedConfigKey = null,
                configContent = "",
                configErr = null,
                configSaveNote = null,
            )
        }
    }

    fun selectConfigFile(file: WebConfigFile) {
        val engineName = _uiState.value.configEngineName ?: return
        val key = "${file.dir}/${file.file}"
        _uiState.update {
            it.copy(
                selectedConfigKey = key,
                configContent = "",
                configContentLoading = true,
                configErr = null,
                configSaveNote = null,
            )
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.webserverConfig(server, engineName, file.file, file.dir) }) {
                is ApiResult.Success -> {
                    if (_uiState.value.selectedConfigKey == key) {
                        _uiState.update { it.copy(configContent = r.value.content, configContentLoading = false, configErr = null) }
                    }
                }
                is ApiResult.Failure -> {
                    if (_uiState.value.selectedConfigKey == key) {
                        _uiState.update {
                            it.copy(
                                configContentLoading = false,
                                configErr = if (r.isUnauthorized) it.configErr else r.message,
                            )
                        }
                    }
                }
            }
        }
    }

    fun setConfigDraft(text: String) {
        _uiState.update { it.copy(configContent = text, configSaveNote = null) }
    }

    private fun doSaveConfig(req: SiteConfirmRequest.SaveConfig) {
        _uiState.update { it.copy(confirm = null, confirmBusy = false, configSaving = true, configErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.saveWebserverConfig(server, req.engineName, req.file, req.dir, req.content, true) }) {
                is ApiResult.Success -> {
                    val pending = r.value.pending_reload
                    _uiState.update {
                        it.copy(
                            configSaving = false,
                            configSaveNote = if (pending) {
                                true to "配置已保存并通过语法检查；引擎当前未运行，将在启动后生效"
                            } else {
                                false to "配置已保存并语法检查通过，重载已执行"
                            },
                        )
                    }
                    toast(if (pending) "配置已保存（引擎未运行，重启后生效）" else "配置已保存并重载", NoticeKind.Success)
                    loadWebServers()
                }
                is ApiResult.Failure -> _uiState.update {
                    it.copy(
                        configSaving = false,
                        configErr = if (r.isUnauthorized) it.configErr else r.message,
                    )
                }
            }
        }
    }

    fun closeInfoDialog() {
        _uiState.update { it.copy(infoDialog = null) }
    }

    // ---- 日志弹窗 ----

    fun openLogs(site: SiteDetail) {
        logJob?.cancel()
        _uiState.update {
            it.copy(logTarget = site, logType = "access", logText = "", logErr = null, logLoading = true)
        }
        fetchLogs()
    }

    fun closeLogs() {
        logJob?.cancel()
        logJob = null
        _uiState.update { it.copy(logTarget = null, logText = "", logErr = null, logLoading = false) }
    }

    fun selectLogType(type: String) {
        if (type != "access" && type != "error") return
        if (_uiState.value.logType == type) return
        _uiState.update { it.copy(logType = type, logText = "", logErr = null) }
        fetchLogs()
    }

    fun setLogLines(lines: Int) {
        if (lines <= 0 || lines == _uiState.value.logLines) return
        _uiState.update { it.copy(logLines = lines) }
        fetchLogs()
    }

    fun reloadLogs() {
        fetchLogs()
    }

    private fun fetchLogs() {
        val target = _uiState.value.logTarget ?: return
        val type = _uiState.value.logType
        val lines = _uiState.value.logLines
        logJob?.cancel()
        logJob = viewModelScope.launch {
            _uiState.update { it.copy(logLoading = true, logErr = null) }
            when (val r = safeCall { repo.siteLog(server, target.id, lines, type) }) {
                is ApiResult.Success -> {
                    if (_uiState.value.logTarget?.id == target.id) {
                        _uiState.update { it.copy(logText = r.value, logLoading = false, logErr = null) }
                    }
                }
                is ApiResult.Failure -> {
                    if (!r.isUnauthorized && _uiState.value.logTarget?.id == target.id) {
                        _uiState.update { it.copy(logLoading = false, logErr = r.message) }
                    }
                }
            }
        }
    }

    private fun normalizeDomainList(raw: String): String =
        raw.split(Regex("[\\s,;]+")).map { it.trim() }.filter { it.isNotEmpty() }.joinToString(" ")

    companion object {
        private val SITE_NAME_RE = Regex("^[a-z0-9][a-z0-9.-]{0,62}[a-z0-9]$")
        private val HEADER_RE = Regex("^[A-Za-z][A-Za-z0-9_-]*$")
    }
}
