package cn.clupanel.panel.ui.feature.database

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.DbBackup
import cn.clupanel.panel.data.DbStatus
import cn.clupanel.panel.data.DbUserRow
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.DbRepo
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class DatabaseUiState(
    val engine: String = "mysql",
    val subTab: Int = 0,
    val status: DbStatus? = null,
    val databases: List<String> = emptyList(),
    val users: List<DbUserRow> = emptyList(),
    val backups: List<DbBackup> = emptyList(),
    val statusLoaded: Boolean = false,
    val loadingLists: Boolean = true,
    val refreshing: Boolean = false,
    val err: String? = null,
    val busyKeys: Set<String> = emptySet(),

    val showCreateDb: Boolean = false,
    val createDbName: String = "",
    val createDbErr: String? = null,
    val deleteDbTarget: String? = null,

    val showCreateUser: Boolean = false,
    val userName: String = "",
    val userHost: String = "%",
    val userPass: String = "",
    val userErr: String? = null,
    val grantTarget: DbUserRow? = null,
    val grantDb: String = "",
    val grantErr: String? = null,
    val deleteUserTarget: DbUserRow? = null,

    val showManualBackup: Boolean = false,
    val manualBackupDb: String = "",
    val manualBackupErr: String? = null,
)

class DatabaseViewModel(
    private val server: ServerInfo,
    private val repo: DbRepo = DbRepo(),
) : BaseViewModel() {

    private val _uiState = MutableStateFlow(DatabaseUiState())
    val uiState: StateFlow<DatabaseUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null

    companion object {
        // 与后端 internal/modules/dbmgr identRe 一致：1-63 位，首字符字母/数字/下划线
        val IDENT_RE = Regex("""^[A-Za-z0-9_][A-Za-z0-9_$-]{0,62}$""")
    }

    init {
        loadAll(showRefreshing = false)
    }

    fun engineInstalled(eng: String = _uiState.value.engine, st: DbStatus? = _uiState.value.status): Boolean {
        val s = st ?: return false
        return if (eng == "mysql") s.mysql.installed else s.pg.installed
    }

    private fun loadAll(showRefreshing: Boolean) {
        loadJob?.cancel()
        val eng = _uiState.value.engine
        loadJob = viewModelScope.launch {
            _uiState.update {
                it.copy(refreshing = showRefreshing, loadingLists = true, err = null)
            }
            var firstErr: String? = null
            when (val r = safeCall { repo.status(server) }) {
                is ApiResult.Success -> _uiState.update { it.copy(status = r.value, statusLoaded = true) }
                is ApiResult.Failure -> if (!r.isUnauthorized) firstErr = r.message
            }
            val installed = engineInstalled(eng)
            if (_uiState.value.engine == eng && installed) {
                reloadListsInternal(eng) { msg -> firstErr = firstErr ?: msg }
            } else if (_uiState.value.engine == eng) {
                _uiState.update {
                    it.copy(databases = emptyList(), users = emptyList(), backups = emptyList())
                }
            }
            if (_uiState.value.engine == eng) {
                _uiState.update {
                    it.copy(refreshing = false, loadingLists = false, err = firstErr)
                }
            }
        }
    }

    private suspend fun reloadListsInternal(eng: String, onError: (String) -> Unit) {
        when (val r = safeCall { repo.databases(server, eng) }) {
            is ApiResult.Success -> if (_uiState.value.engine == eng) {
                _uiState.update { it.copy(databases = r.value) }
            }
            is ApiResult.Failure -> if (!r.isUnauthorized) onError(r.message)
        }
        when (val r = safeCall { repo.users(server, eng) }) {
            is ApiResult.Success -> if (_uiState.value.engine == eng) {
                _uiState.update { it.copy(users = r.value) }
            }
            is ApiResult.Failure -> if (!r.isUnauthorized) onError(r.message)
        }
        // database 传空：DbApi 客户端过滤时返回该引擎全部备份
        when (val r = safeCall { repo.backups(server, eng, "") }) {
            is ApiResult.Success -> if (_uiState.value.engine == eng) {
                _uiState.update { it.copy(backups = r.value) }
            }
            is ApiResult.Failure -> if (!r.isUnauthorized) onError(r.message)
        }
    }

    fun refresh() {
        loadAll(showRefreshing = true)
    }

    fun selectEngine(index: Int) {
        val newEngine = if (index == 1) "pg" else "mysql"
        if (newEngine == _uiState.value.engine) return
        _uiState.update {
            it.copy(
                engine = newEngine,
                databases = emptyList(),
                users = emptyList(),
                backups = emptyList(),
                loadingLists = true,
                err = null,
            ).clearDialogs()
        }
        loadAll(showRefreshing = false)
    }

    fun selectSubTab(index: Int) {
        if (index !in 0..2 || index == _uiState.value.subTab) return
        _uiState.update { it.copy(subTab = index) }
    }

    private fun DatabaseUiState.clearDialogs(): DatabaseUiState = copy(
        showCreateDb = false,
        createDbErr = null,
        deleteDbTarget = null,
        showCreateUser = false,
        userErr = null,
        grantTarget = null,
        grantErr = null,
        deleteUserTarget = null,
        showManualBackup = false,
        manualBackupErr = null,
    )

    // ---- 数据库 ----

    fun openCreateDb() {
        if (!engineInstalled()) {
            toast("当前数据库引擎未安装", NoticeKind.Info)
            return
        }
        _uiState.update { it.copy(showCreateDb = true, createDbName = "", createDbErr = null) }
    }

    fun closeCreateDb() {
        if ("createDb" in _uiState.value.busyKeys) return
        _uiState.update { it.copy(showCreateDb = false, createDbErr = null) }
    }

    fun setCreateDbName(v: String) {
        _uiState.update { it.copy(createDbName = v, createDbErr = null) }
    }

    fun confirmCreateDb() {
        val state = _uiState.value
        if ("createDb" in state.busyKeys) return
        val name = state.createDbName.trim()
        if (name.isEmpty()) {
            _uiState.update { it.copy(createDbErr = "请填写数据库名称") }
            return
        }
        if (!IDENT_RE.matches(name)) {
            _uiState.update { it.copy(createDbErr = "库名需为 1-63 位字母、数字、下划线、短横线或 \$，且以字母/数字/下划线开头") }
            return
        }
        val eng = state.engine
        _uiState.update { it.copy(busyKeys = it.busyKeys + "createDb", createDbErr = null) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.createDatabase(server, eng, name) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(showCreateDb = false, createDbName = "", err = null) }
                        toast("数据库 $name 创建成功", NoticeKind.Success)
                        reloadListsInternalIfSame(eng)
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) _uiState.update { it.copy(createDbErr = r.message) }
                    }
                }
            } finally {
                _uiState.update { it.copy(busyKeys = it.busyKeys - "createDb") }
            }
        }
    }

    private suspend fun reloadListsInternalIfSame(eng: String) {
        if (_uiState.value.engine != eng || !engineInstalled(eng)) return
        reloadListsInternal(eng) { msg -> _uiState.update { it.copy(err = msg) } }
    }

    fun requestDeleteDb(name: String) {
        _uiState.update { it.copy(deleteDbTarget = name) }
    }

    fun cancelDeleteDb() {
        val target = _uiState.value.deleteDbTarget
        if (target != null && "delDb:$target" in _uiState.value.busyKeys) return
        _uiState.update { it.copy(deleteDbTarget = null) }
    }

    fun confirmDeleteDb() {
        val target = _uiState.value.deleteDbTarget ?: return
        val key = "delDb:$target"
        if (key in _uiState.value.busyKeys) return
        val eng = _uiState.value.engine
        _uiState.update { it.copy(busyKeys = it.busyKeys + key) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.deleteDatabase(server, eng, target) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(deleteDbTarget = null, err = null) }
                        toast("数据库 $target 已删除", NoticeKind.Success)
                        reloadListsInternalIfSame(eng)
                    }
                    is ApiResult.Failure -> {
                        _uiState.update { it.copy(deleteDbTarget = null) }
                        if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                    }
                }
            } finally {
                _uiState.update { it.copy(busyKeys = it.busyKeys - key) }
            }
        }
    }

    fun backupDatabase(db: String, fromDialog: Boolean = false) {
        if (db.isBlank()) {
            if (fromDialog) _uiState.update { it.copy(manualBackupErr = "请选择要备份的数据库") }
            else toast("请选择要备份的数据库", NoticeKind.Error)
            return
        }
        val key = "backup:$db"
        if (key in _uiState.value.busyKeys) return
        val eng = _uiState.value.engine
        _uiState.update { it.copy(busyKeys = it.busyKeys + key, manualBackupErr = null) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.createBackup(server, eng, db) }) {
                    is ApiResult.Success -> {
                        _uiState.update {
                            it.copy(
                                subTab = 2,
                                showManualBackup = false,
                                manualBackupErr = null,
                                err = null,
                            )
                        }
                        toast("备份任务已提交：$db", NoticeKind.Success)
                        if (_uiState.value.engine == eng) {
                            when (val br = safeCall { repo.backups(server, eng, "") }) {
                                is ApiResult.Success -> _uiState.update { it.copy(backups = br.value) }
                                is ApiResult.Failure -> Unit
                            }
                        }
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) {
                            if (fromDialog) {
                                _uiState.update { it.copy(manualBackupErr = r.message) }
                            } else {
                                toast(r.message, NoticeKind.Error)
                            }
                        }
                    }
                }
            } finally {
                _uiState.update { it.copy(busyKeys = it.busyKeys - key) }
            }
        }
    }

    fun openManualBackup() {
        if (!engineInstalled()) {
            toast("当前数据库引擎未安装", NoticeKind.Info)
            return
        }
        if (_uiState.value.databases.isEmpty()) {
            toast("当前引擎下暂无数据库，请先创建数据库", NoticeKind.Info)
            return
        }
        _uiState.update {
            it.copy(
                showManualBackup = true,
                manualBackupDb = it.databases.firstOrNull().orEmpty(),
                manualBackupErr = null,
            )
        }
    }

    fun closeManualBackup() {
        if ("manualBackup" in _uiState.value.busyKeys || _uiState.value.busyKeys.any { it.startsWith("backup:") }) return
        _uiState.update { it.copy(showManualBackup = false, manualBackupErr = null) }
    }

    fun selectManualBackupDb(db: String) {
        _uiState.update { it.copy(manualBackupDb = db, manualBackupErr = null) }
    }

    // ---- 用户 ----

    fun openCreateUser() {
        if (!engineInstalled()) {
            toast("当前数据库引擎未安装", NoticeKind.Info)
            return
        }
        _uiState.update {
            it.copy(showCreateUser = true, userName = "", userHost = "%", userPass = "", userErr = null)
        }
    }

    fun closeCreateUser() {
        if ("createUser" in _uiState.value.busyKeys) return
        _uiState.update { it.copy(showCreateUser = false, userErr = null, userPass = "") }
    }

    fun setUserName(v: String) = _uiState.update { it.copy(userName = v, userErr = null) }
    fun setUserHost(v: String) = _uiState.update { it.copy(userHost = v, userErr = null) }
    fun setUserPass(v: String) = _uiState.update { it.copy(userPass = v, userErr = null) }

    fun confirmCreateUser() {
        val s = _uiState.value
        if ("createUser" in s.busyKeys) return
        val name = s.userName.trim()
        if (name.isEmpty()) {
            _uiState.update { it.copy(userErr = "请填写用户名") }
            return
        }
        if (!IDENT_RE.matches(name)) {
            _uiState.update { it.copy(userErr = "用户名需为 1-63 位字母、数字、下划线、短横线或 \$，且以字母/数字/下划线开头") }
            return
        }
        if (s.userPass.length < 6) {
            _uiState.update { it.copy(userErr = "密码长度至少 6 位（后端强制要求）") }
            return
        }
        val eng = s.engine
        val host = if (eng == "mysql") s.userHost.trim().ifBlank { "%" } else ""
        val pass = s.userPass
        _uiState.update { it.copy(busyKeys = it.busyKeys + "createUser", userErr = null) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.createUser(server, eng, name, host, pass) }) {
                    is ApiResult.Success -> {
                        _uiState.update {
                            it.copy(showCreateUser = false, userName = "", userPass = "", err = null)
                        }
                        toast("数据库用户 $name 创建成功", NoticeKind.Success)
                        reloadUsersOnly(eng)
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) _uiState.update { it.copy(userErr = r.message) }
                    }
                }
            } finally {
                _uiState.update { it.copy(busyKeys = it.busyKeys - "createUser") }
            }
        }
    }

    private suspend fun reloadUsersOnly(eng: String) {
        if (_uiState.value.engine != eng) return
        when (val r = safeCall { repo.users(server, eng) }) {
            is ApiResult.Success -> if (_uiState.value.engine == eng) {
                _uiState.update { it.copy(users = r.value) }
            }
            is ApiResult.Failure -> Unit
        }
    }

    fun openGrant(row: DbUserRow) {
        _uiState.update {
            it.copy(
                grantTarget = row,
                grantDb = it.databases.firstOrNull().orEmpty(),
                grantErr = null,
            )
        }
    }

    fun closeGrant() {
        if (_uiState.value.busyKeys.any { it.startsWith("grant:") }) return
        _uiState.update { it.copy(grantTarget = null, grantErr = null) }
    }

    fun selectGrantDb(db: String) {
        _uiState.update { it.copy(grantDb = db, grantErr = null) }
    }

    fun confirmGrant() {
        val s = _uiState.value
        val row = s.grantTarget ?: return
        val uKey = "${row.user}@${row.host}"
        val busyKey = "grant:$uKey"
        if (busyKey in s.busyKeys) return
        val db = s.grantDb.trim()
        if (db.isEmpty()) {
            _uiState.update { it.copy(grantErr = "请选择要授权的数据库") }
            return
        }
        val eng = s.engine
        _uiState.update { it.copy(busyKeys = it.busyKeys + busyKey, grantErr = null) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.grant(server, eng, row.user, row.host, db) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(grantTarget = null, err = null) }
                        toast("已授权 ${row.user} 访问数据库 $db", NoticeKind.Success)
                    }
                    is ApiResult.Failure -> {
                        if (!r.isUnauthorized) _uiState.update { it.copy(grantErr = r.message) }
                    }
                }
            } finally {
                _uiState.update { it.copy(busyKeys = it.busyKeys - busyKey) }
            }
        }
    }

    fun requestDeleteUser(row: DbUserRow) {
        _uiState.update { it.copy(deleteUserTarget = row) }
    }

    fun cancelDeleteUser() {
        val row = _uiState.value.deleteUserTarget
        if (row != null && "delUser:${row.user}@${row.host}" in _uiState.value.busyKeys) return
        _uiState.update { it.copy(deleteUserTarget = null) }
    }

    fun confirmDeleteUser() {
        val row = _uiState.value.deleteUserTarget ?: return
        val key = "delUser:${row.user}@${row.host}"
        if (key in _uiState.value.busyKeys) return
        val eng = _uiState.value.engine
        _uiState.update { it.copy(busyKeys = it.busyKeys + key) }
        viewModelScope.launch {
            try {
                when (val r = safeCall { repo.deleteUser(server, eng, row.user, row.host) }) {
                    is ApiResult.Success -> {
                        _uiState.update { it.copy(deleteUserTarget = null, err = null) }
                        toast("已删除用户 ${row.user}", NoticeKind.Success)
                        reloadUsersOnly(eng)
                    }
                    is ApiResult.Failure -> {
                        _uiState.update { it.copy(deleteUserTarget = null) }
                        if (!r.isUnauthorized) toast(r.message, NoticeKind.Error)
                    }
                }
            } finally {
                _uiState.update { it.copy(busyKeys = it.busyKeys - key) }
            }
        }
    }
}
