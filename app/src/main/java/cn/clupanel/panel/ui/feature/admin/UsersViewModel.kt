package cn.clupanel.panel.ui.feature.admin

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.UserItem
import cn.clupanel.panel.data.repo.AdminRepo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class UserFormState(
    val open: Boolean = false,
    val editingId: Long? = null,
    val username: String = "",
    val password: String = "",
    val role: String = "viewer",
    val disabled: Boolean = false,
    val busy: Boolean = false,
    val dialogErr: String? = null,
)

data class UsersUiState(
    val users: List<UserItem>? = null,
    val loading: Boolean = false,
    val loadErr: String? = null,
    val form: UserFormState = UserFormState(),
    val deleteTarget: UserItem? = null,
    val busyIds: Set<Long> = emptySet(),
)

private val USERNAME_RE = Regex("^[a-zA-Z0-9_]{2,32}$")
private val VALID_ROLES = setOf("admin", "operator", "viewer")

fun isUserFormValid(form: UserFormState): Boolean {
    if (form.editingId == null) {
        if (!USERNAME_RE.matches(form.username.trim())) return false
        if (Validators.passwordLengthError(form.password) != null) return false
    } else {
        if (form.password.isNotEmpty() && Validators.passwordLengthError(form.password) != null) return false
    }
    return form.role in VALID_ROLES
}

private fun userFormError(form: UserFormState): String? {
    if (form.editingId == null) {
        if (!USERNAME_RE.matches(form.username.trim())) return "用户名需为 2-32 位字母、数字或下划线"
        Validators.passwordLengthError(form.password)?.let { return it }
    } else if (form.password.isNotEmpty()) {
        Validators.passwordLengthError(form.password)?.let { return it }
    }
    if (form.role !in VALID_ROLES) return "请选择合法的角色（admin/operator/viewer）"
    return null
}

class UsersViewModel(
    private val server: ServerInfo,
    private val repo: AdminRepo = AdminRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(UsersUiState())
    val ui: StateFlow<UsersUiState> = _ui.asStateFlow()

    init {
        loadUsers()
    }

    fun loadUsers() {
        _ui.update { it.copy(loading = true, loadErr = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.users(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(users = r.value, loading = false, loadErr = null) }
                is ApiResult.Failure -> _ui.update {
                    it.copy(loading = false, loadErr = if (r.isUnauthorized) it.loadErr else r.message)
                }
            }
        }
    }

    // ---- 新建 / 编辑 ----

    fun openCreate() {
        if (_ui.value.form.busy) return
        _ui.update { it.copy(form = UserFormState(open = true, role = "viewer")) }
    }

    fun openEdit(u: UserItem) {
        if (_ui.value.form.busy) return
        _ui.update {
            it.copy(
                form = UserFormState(
                    open = true,
                    editingId = u.id,
                    username = u.username,
                    role = u.role,
                    disabled = u.disabled,
                ),
            )
        }
    }

    fun closeForm() {
        if (_ui.value.form.busy) return
        _ui.update { it.copy(form = UserFormState()) }
    }

    fun onFormUsername(v: String) = updateForm { it.copy(username = v) }
    fun onFormPassword(v: String) = updateForm { it.copy(password = v) }
    fun onFormRole(v: String) = updateForm { it.copy(role = v) }
    fun onFormDisabled(v: Boolean) = updateForm { it.copy(disabled = v) }

    private fun updateForm(block: (UserFormState) -> UserFormState) {
        _ui.update { s -> s.copy(form = block(s.form).copy(dialogErr = null)) }
    }

    fun submitForm() {
        val f = _ui.value.form
        if (!f.open || f.busy) return
        val err = userFormError(f)
        if (err != null) {
            _ui.update { it.copy(form = it.form.copy(dialogErr = err)) }
            return
        }
        val editingId = f.editingId
        val username = f.username.trim()
        val password = f.password
        val role = f.role
        val disabled = f.disabled
        _ui.update { it.copy(form = it.form.copy(busy = true, dialogErr = null)) }
        viewModelScope.launch {
            val res = safeCall {
                if (editingId == null) {
                    repo.userCreate(server, username, password, role)
                } else {
                    repo.userUpdate(
                        server,
                        id = editingId,
                        role = role,
                        password = password.takeIf { pw -> pw.isNotBlank() },
                        disabled = disabled,
                    )
                }
            }
            when (res) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(form = UserFormState()) }
                    loadUsers()
                    toast(if (editingId == null) "已创建用户 $username" else "已保存用户修改", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { s ->
                        s.copy(form = s.form.copy(busy = false, dialogErr = if (res.isUnauthorized) s.form.dialogErr else res.message))
                    }
                }
            }
        }
    }

    // ---- 启用 / 禁用 / 删除（⑥-1 / ⑥-2） ----

    fun toggleDisabled(u: UserItem) {
        if (_ui.value.busyIds.contains(u.id)) return
        _ui.update { it.copy(busyIds = it.busyIds + u.id) }
        viewModelScope.launch {
            val res = safeCall { repo.userUpdate(server, id = u.id, disabled = !u.disabled) }
            _ui.update { s ->
                val newList = if (res is ApiResult.Success) {
                    s.users?.map { item -> if (item.id == u.id) item.copy(disabled = !u.disabled) else item }
                } else {
                    s.users
                }
                s.copy(busyIds = s.busyIds - u.id, users = newList)
            }
            when (res) {
                is ApiResult.Success -> toast(if (u.disabled) "已启用 ${u.username}" else "已禁用 ${u.username}", NoticeKind.Success)
                is ApiResult.Failure -> if (!res.isUnauthorized) toast(res.message, NoticeKind.Error)
            }
        }
    }

    fun requestDelete(u: UserItem) {
        if (_ui.value.busyIds.isNotEmpty()) return
        _ui.update { it.copy(deleteTarget = u) }
    }

    fun dismissDelete() {
        val t = _ui.value.deleteTarget ?: return
        if (t.id in _ui.value.busyIds) return
        _ui.update { it.copy(deleteTarget = null) }
    }

    fun confirmDelete() {
        val target = _ui.value.deleteTarget ?: return
        if (_ui.value.busyIds.contains(target.id)) return
        _ui.update { it.copy(busyIds = it.busyIds + target.id) }
        viewModelScope.launch {
            val res = safeCall { repo.userDelete(server, target.id) }
            _ui.update { s ->
                s.copy(
                    busyIds = s.busyIds - target.id,
                    deleteTarget = null,
                    users = if (res is ApiResult.Success) s.users?.filterNot { it.id == target.id } else s.users,
                )
            }
            when (res) {
                // ⑥-1：成功走绿色 Success Notice，绝不混入红色 ErrorBanner
                is ApiResult.Success -> toast("已删除用户 ${target.username}", NoticeKind.Success)
                is ApiResult.Failure -> if (!res.isUnauthorized) toast("删除失败：${res.message}", NoticeKind.Error)
            }
        }
    }
}
