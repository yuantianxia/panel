package cn.clupanel.panel.ui.feature.admin

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.shortHost
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.UserItem
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes

private val ROLE_KEYS = listOf("admin", "operator", "viewer")
private val ROLE_NAMES = listOf("管理员", "运维", "只读")

private fun userRoleLabel(role: String): String = when (role) {
    "admin" -> "管理员"
    "operator" -> "运维"
    "viewer" -> "只读"
    else -> role
}

private fun userRoleTone(role: String): BadgeTone = when (role) {
    "admin" -> BadgeTone.Info
    "operator" -> BadgeTone.Success
    else -> BadgeTone.Neutral
}

@Composable
fun UsersScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: UsersViewModel = screenViewModel(key = "users-" + server.host) { UsersViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    PageScaffold(
        title = "用户管理",
        subtitle = shortHost(server.host),
        onBack = onBack,
        vm = vm,
        actions = {
            IconButton(onClick = { vm.openCreate() }) {
                Icon(Icons.Outlined.Add, contentDescription = "新建用户", tint = MaterialTheme.colorScheme.primary)
            }
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    "角色权限 RBAC · 后端限制修改/删除自身",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.weight(1f),
                )
                ActionChip(text = "新建用户", primary = true, onClick = { vm.openCreate() })
            }

            ui.loadErr?.let {
                Box(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) { ErrorBanner(it) }
            }

            val list = ui.users
            when {
                list == null && ui.loading -> {
                    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator(modifier = Modifier.size(28.dp), strokeWidth = 2.5.dp)
                    }
                }
                list == null -> {
                    EmptyView(
                        title = "用户列表加载失败",
                        subtitle = ui.loadErr,
                        actionText = "重试",
                        onAction = { vm.loadUsers() },
                    )
                }
                list.isEmpty() -> {
                    EmptyView(
                        title = "还没有用户",
                        actionText = "新建用户",
                        onAction = { vm.openCreate() },
                    )
                }
                else -> LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    items(list, key = { it.id }) { u ->
                        UserCard(
                            u = u,
                            busy = u.id in ui.busyIds, // ⑥-2：busyIds 真正接入 UI 禁用与转圈
                            onEdit = { vm.openEdit(u) },
                            onToggleDisabled = { vm.toggleDisabled(u) },
                            onDelete = { vm.requestDelete(u) },
                        )
                    }
                }
            }
        }
    }

    if (ui.form.open) {
        val f = ui.form
        val isEdit = f.editingId != null
        FormDialog(
            title = if (isEdit) "编辑用户" else "新建用户",
            onDismiss = { vm.closeForm() },
            onConfirm = { vm.submitForm() },
            confirmText = if (isEdit) "保存" else "创建",
            confirmEnabled = isUserFormValid(f), // ⑥-3：本地校验双保险
            busy = f.busy,
            errorText = f.dialogErr, // ⑥-4：错误直接显示在 FormDialog 内部首行
        ) {
            LabeledField(
                value = f.username,
                onValueChange = { vm.onFormUsername(it) },
                label = "用户名（2-32 位字母/数字/下划线）",
                enabled = !f.busy && !isEdit,
            )
            LabeledField(
                value = f.password,
                onValueChange = { vm.onFormPassword(it) },
                label = if (isEdit) "重置密码（留空不修改，至少 8 位）" else "登录密码（至少 8 位）",
                isPassword = true,
                enabled = !f.busy,
            )
            Text("账号角色", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            SegmentedTabs(
                options = ROLE_NAMES,
                selectedIndex = ROLE_KEYS.indexOf(f.role).coerceAtLeast(0),
                onSelect = { idx -> vm.onFormRole(ROLE_KEYS[idx]) },
            )
            if (isEdit) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Switch(checked = f.disabled, onCheckedChange = { vm.onFormDisabled(it) }, enabled = !f.busy)
                    Spacer(Modifier.size(8.dp))
                    Text(if (f.disabled) "已禁用登录" else "允许正常登录", fontSize = 13.sp)
                }
            }
        }
    }

    ui.deleteTarget?.let { target ->
        val isBusy = target.id in ui.busyIds // ⑥-2：读取 busyIds 驱动 ConfirmDialog 的 busy
        ConfirmDialog(
            title = "删除用户",
            message = "确认删除用户「${target.username}」？删除后该账号将无法登录面板，操作不可恢复。",
            confirmText = if (isBusy) "删除中…" else "删除",
            danger = true,
            busy = isBusy,
            onConfirm = { vm.confirmDelete() },
            onDismiss = { vm.dismissDelete() },
        )
    }
}

@Composable
private fun UserCard(u: UserItem, busy: Boolean, onEdit: () -> Unit, onToggleDisabled: () -> Unit, onDelete: () -> Unit) {
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(u.username, fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(4.dp))
                Text("创建时间：${fmtTime(u.created_at, "yyyy-MM-dd HH:mm")}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            StatusBadge(text = userRoleLabel(u.role), tone = userRoleTone(u.role))
            Spacer(Modifier.size(6.dp))
            StatusBadge(text = if (u.disabled) "已禁用" else "正常", tone = if (u.disabled) BadgeTone.Neutral else BadgeTone.Success)
        }
        Spacer(Modifier.height(10.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            ActionChip(text = "编辑", enabled = !busy, onClick = onEdit)
            ActionChip(
                text = if (u.disabled) "启用" else "禁用",
                enabled = !busy,
                busy = busy,
                onClick = onToggleDisabled,
            )
            ActionChip(text = "删除", danger = true, enabled = !busy, onClick = onDelete)
        }
    }
}
