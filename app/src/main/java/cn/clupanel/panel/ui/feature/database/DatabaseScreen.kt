package cn.clupanel.panel.ui.feature.database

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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Backup
import androidx.compose.material.icons.outlined.People
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Storage
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.humanSize
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.MonoFont

@Composable
fun DatabaseScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: DatabaseViewModel = screenViewModel(key = "database-${server.host}") { DatabaseViewModel(server) }
    val state by vm.uiState.collectAsStateWithLifecycle()

    val isMysql = state.engine == "mysql"
    val engineLabel = if (isMysql) "MySQL" else "PostgreSQL"
    val engStatus = if (isMysql) state.status?.mysql else state.status?.pg
    val installed = engStatus?.installed == true

    PageScaffold(
        title = "数据库",
        subtitle = "MySQL / PostgreSQL 库、用户与备份管理",
        onBack = onBack,
        vm = vm,
        isRefreshing = state.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
        },
    ) { pad ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(pad)
                .padding(horizontal = 16.dp),
        ) {
            Spacer(Modifier.height(4.dp))
            SegmentedTabs(
                options = listOf("MySQL", "PostgreSQL"),
                selectedIndex = if (isMysql) 0 else 1,
                onSelect = { vm.selectEngine(it) },
            )

            Spacer(Modifier.height(10.dp))
            PanelCard(contentPadding = 14.dp) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        text = "$engineLabel 引擎状态",
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.weight(1f),
                    )
                    when {
                        engStatus == null && !state.statusLoaded -> StatusBadge("检测中", BadgeTone.Info)
                        installed -> StatusBadge("已安装", BadgeTone.Success)
                        else -> StatusBadge("未安装", BadgeTone.Neutral)
                    }
                }
                if (engStatus != null && installed) {
                    Spacer(Modifier.height(6.dp))
                    InfoRow("监听地址", engStatus.addr.ifBlank { "-" })
                }
                if (engStatus != null && !installed) {
                    Spacer(Modifier.height(8.dp))
                    Text(
                        text = "当前引擎未安装。可前往软件商店安装 ${engineLabel}，或在 Web 端数据库模块安装；下方仍可切换查看标签。",
                        fontSize = 12.sp,
                        lineHeight = 18.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(6.dp))
                    ActionChip(
                        text = "去软件商店安装",
                        onClick = { onNavigate(Routes.AppStore) },
                        primary = true,
                    )
                }
            }

            Spacer(Modifier.height(10.dp))
            SegmentedTabs(
                options = listOf("数据库", "用户", "备份"),
                selectedIndex = state.subTab,
                onSelect = { vm.selectSubTab(it) },
            )
            Spacer(Modifier.height(10.dp))

            Box(modifier = Modifier.fillMaxWidth().weight(1f)) {
                if (state.subTab == 0) {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        contentPadding = PaddingValues(bottom = 24.dp),
                    ) {
                        item {
                            SectionHeader(
                                title = "数据库列表（${state.databases.size}）",
                                trailing = {
                                    ActionChip(
                                        text = "新建数据库",
                                        onClick = { vm.openCreateDb() },
                                        primary = true,
                                        enabled = installed,
                                    )
                                },
                            )
                        }
                        if (!state.err.isNullOrBlank()) {
                            item { ErrorBanner(state.err!!) }
                        }
                        when {
                            !installed -> item {
                                EngineTabEmpty(
                                    engineLabel = engineLabel,
                                    engStatusLoaded = engStatus != null,
                                    stateErr = state.err,
                                    onRetry = { vm.refresh() },
                                    noun = "数据库",
                                )
                            }
                            state.loadingLists && state.databases.isEmpty() -> item {
                                TabLoading()
                            }
                            state.databases.isEmpty() -> item {
                                EmptyView(
                                    title = "暂无数据库",
                                    subtitle = "点击右上角「新建数据库」创建第一个库",
                                )
                            }
                            else -> items(state.databases, key = { it }) { db ->
                                PanelCard(contentPadding = 14.dp) {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Icon(
                                            imageVector = Icons.Outlined.Storage,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.size(19.dp),
                                        )
                                        Spacer(Modifier.width(8.dp))
                                        Text(
                                            text = db,
                                            fontSize = 14.sp,
                                            fontWeight = FontWeight.SemiBold,
                                            fontFamily = MonoFont,
                                            modifier = Modifier.weight(1f),
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                    Spacer(Modifier.height(10.dp))
                                    Row(
                                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        val backupBusy = "backup:$db" in state.busyKeys
                                        ActionChip(
                                            text = if (backupBusy) "备份中" else "备份",
                                            onClick = { vm.backupDatabase(db) },
                                            busy = backupBusy,
                                            primary = true,
                                        )
                                        ActionChip(
                                            text = "删除",
                                            onClick = { vm.requestDeleteDb(db) },
                                            danger = true,
                                            enabled = !backupBusy && "delDb:$db" !in state.busyKeys,
                                            busy = "delDb:$db" in state.busyKeys,
                                        )
                                    }
                                }
                            }
                        }
                    }
                } else if (state.subTab == 1) {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        contentPadding = PaddingValues(bottom = 24.dp),
                    ) {
                        item {
                            SectionHeader(
                                title = "数据库用户（${state.users.size}）",
                                trailing = {
                                    ActionChip(
                                        text = "新建用户",
                                        onClick = { vm.openCreateUser() },
                                        primary = true,
                                        enabled = installed,
                                    )
                                },
                            )
                        }
                        if (!state.err.isNullOrBlank()) {
                            item { ErrorBanner(state.err!!) }
                        }
                        when {
                            !installed -> item {
                                EngineTabEmpty(
                                    engineLabel = engineLabel,
                                    engStatusLoaded = engStatus != null,
                                    stateErr = state.err,
                                    onRetry = { vm.refresh() },
                                    noun = "用户",
                                )
                            }
                            state.loadingLists && state.users.isEmpty() -> item { TabLoading() }
                            state.users.isEmpty() -> item {
                                EmptyView(title = "暂无数据库用户", subtitle = "点击右上角「新建用户」添加")
                            }
                            else -> items(state.users, key = { "${it.user}@${it.host}" }) { row ->
                                val uKey = "${row.user}@${row.host}"
                                val rowBusy = "grant:$uKey" in state.busyKeys || "delUser:$uKey" in state.busyKeys
                                PanelCard(contentPadding = 14.dp) {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Icon(
                                            imageVector = Icons.Outlined.People,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.size(19.dp),
                                        )
                                        Spacer(Modifier.width(8.dp))
                                        Column(Modifier.weight(1f)) {
                                            Text(
                                                text = if (isMysql) "${row.user}@${row.host}" else row.user,
                                                fontSize = 14.sp,
                                                fontWeight = FontWeight.SemiBold,
                                                fontFamily = MonoFont,
                                                maxLines = 1,
                                                overflow = TextOverflow.Ellipsis,
                                            )
                                            if (isMysql) {
                                                Text(
                                                    text = "允许来源主机：${row.host.ifBlank { "%" }}",
                                                    fontSize = 11.sp,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                )
                                            }
                                        }
                                    }
                                    Spacer(Modifier.height(10.dp))
                                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                        ActionChip(
                                            text = "授权",
                                            onClick = { vm.openGrant(row) },
                                            enabled = !rowBusy,
                                            busy = "grant:$uKey" in state.busyKeys,
                                        )
                                        ActionChip(
                                            text = "删除",
                                            onClick = { vm.requestDeleteUser(row) },
                                            danger = true,
                                            enabled = !rowBusy,
                                            busy = "delUser:$uKey" in state.busyKeys,
                                        )
                                    }
                                }
                            }
                        }
                    }
                } else {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                        contentPadding = PaddingValues(bottom = 24.dp),
                    ) {
                        item {
                            SectionHeader(
                                title = "备份列表（${state.backups.size}）",
                                subtitle = "当前引擎全部数据库的备份文件",
                                trailing = {
                                    ActionChip(
                                        text = "手动备份",
                                        onClick = { vm.openManualBackup() },
                                        primary = true,
                                        enabled = installed,
                                    )
                                },
                            )
                        }
                        if (!state.err.isNullOrBlank()) {
                            item { ErrorBanner(state.err!!) }
                        }
                        when {
                            !installed -> item {
                                EngineTabEmpty(
                                    engineLabel = engineLabel,
                                    engStatusLoaded = engStatus != null,
                                    stateErr = state.err,
                                    onRetry = { vm.refresh() },
                                    noun = "备份",
                                )
                            }
                            state.loadingLists && state.backups.isEmpty() -> item { TabLoading() }
                            state.backups.isEmpty() -> item {
                                EmptyView(
                                    title = "暂无备份文件",
                                    subtitle = "点击「手动备份」或在数据库行点击「备份」生成备份",
                                )
                            }
                            else -> items(state.backups, key = { it.file }) { b ->
                                PanelCard(contentPadding = 14.dp) {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        Icon(
                                            imageVector = Icons.Outlined.Backup,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.size(19.dp),
                                        )
                                        Spacer(Modifier.width(8.dp))
                                        Text(
                                            text = b.file,
                                            fontSize = 13.sp,
                                            fontWeight = FontWeight.Medium,
                                            fontFamily = MonoFont,
                                            modifier = Modifier.weight(1f),
                                            maxLines = 2,
                                            overflow = TextOverflow.Ellipsis,
                                        )
                                    }
                                    Spacer(Modifier.height(8.dp))
                                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                        StatusBadge(text = b.database.ifBlank { "-" }, tone = BadgeTone.Info)
                                        StatusBadge(text = humanSize(b.size), tone = BadgeTone.Success)
                                    }
                                    Spacer(Modifier.height(6.dp))
                                    Text(
                                        text = "备份时间：${fmtTime(b.time, "yyyy-MM-dd HH:mm")}",
                                        fontSize = 12.sp,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    // ---- 对话框 ----

    if (state.showCreateDb) {
        FormDialog(
            title = "新建数据库（$engineLabel）",
            onDismiss = { vm.closeCreateDb() },
            onConfirm = { vm.confirmCreateDb() },
            confirmText = "创建",
            busy = "createDb" in state.busyKeys,
            errorText = state.createDbErr,
        ) {
            LabeledField(
                value = state.createDbName,
                onValueChange = { vm.setCreateDbName(it) },
                label = "数据库名称",
                placeholder = "例如 blog_db",
                supportingText = "1-63 位字母、数字、下划线等，首字符须为字母/数字/下划线",
                enabled = "createDb" !in state.busyKeys,
            )
        }
    }

    state.deleteDbTarget?.let { target ->
        ConfirmDialog(
            title = "删除数据库？",
            message = "确定删除数据库「$target」吗？\n库内全部表与数据将被永久删除且不可恢复，请确认已做好备份。",
            confirmText = "永久删除",
            danger = true,
            busy = "delDb:$target" in state.busyKeys,
            onConfirm = { vm.confirmDeleteDb() },
            onDismiss = { vm.cancelDeleteDb() },
        )
    }

    if (state.showCreateUser) {
        FormDialog(
            title = "新建用户（$engineLabel）",
            onDismiss = { vm.closeCreateUser() },
            onConfirm = { vm.confirmCreateUser() },
            confirmText = "创建",
            busy = "createUser" in state.busyKeys,
            errorText = state.userErr,
        ) {
            LabeledField(
                value = state.userName,
                onValueChange = { vm.setUserName(it) },
                label = "用户名",
                placeholder = "例如 blog_user",
                enabled = "createUser" !in state.busyKeys,
            )
            if (isMysql) {
                LabeledField(
                    value = state.userHost,
                    onValueChange = { vm.setUserHost(it) },
                    label = "来源主机 Host",
                    placeholder = "%",
                    supportingText = "% 表示允许任意主机连接；后端要求非空，默认 %",
                    enabled = "createUser" !in state.busyKeys,
                )
            } else {
                Text(
                    text = "PostgreSQL 用户通过角色认证，连接来源由 pg_hba.conf 控制（无需填写 host）。",
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            LabeledField(
                value = state.userPass,
                onValueChange = { vm.setUserPass(it) },
                label = "登录密码",
                supportingText = "密码长度至少 6 位",
                isPassword = true,
                enabled = "createUser" !in state.busyKeys,
            )
        }
    }

    state.grantTarget?.let { row ->
        FormDialog(
            title = "授权数据库权限",
            onDismiss = { vm.closeGrant() },
            onConfirm = { vm.confirmGrant() },
            confirmText = "授权",
            confirmEnabled = state.grantDb.isNotBlank(),
            busy = "grant:${row.user}@${row.host}" in state.busyKeys,
            errorText = state.grantErr,
        ) {
            PanelCard(contentPadding = 10.dp) {
                InfoRow("用户", row.user)
                if (isMysql) {
                    Spacer(Modifier.height(4.dp))
                    InfoRow("主机", row.host.ifBlank { "%" })
                }
            }
            Text(
                text = "选择要授权的数据库（默认授予该库全部权限）",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (state.databases.isEmpty()) {
                Text(
                    text = "当前引擎下暂无数据库，请先创建数据库后再授权。",
                    fontSize = 13.sp,
                    color = MaterialTheme.colorScheme.error,
                )
            } else {
                DbPicker(
                    options = state.databases,
                    selected = state.grantDb,
                    onSelect = { vm.selectGrantDb(it) },
                )
            }
        }
    }

    state.deleteUserTarget?.let { row ->
        val uKey = "${row.user}@${row.host}"
        ConfirmDialog(
            title = "删除数据库用户？",
            message = if (isMysql) {
                "确定删除用户 ${row.user}@${row.host.ifBlank { "%" }} 吗？删除后该账号将无法连接数据库。"
            } else {
                "确定删除用户 ${row.user} 吗？删除后该角色将无法登录数据库。"
            },
            confirmText = "删除用户",
            danger = true,
            busy = "delUser:$uKey" in state.busyKeys,
            onConfirm = { vm.confirmDeleteUser() },
            onDismiss = { vm.cancelDeleteUser() },
        )
    }

    if (state.showManualBackup) {
        val backupBusy = state.busyKeys.any { it.startsWith("backup:") }
        FormDialog(
            title = "手动备份数据库（$engineLabel）",
            onDismiss = { vm.closeManualBackup() },
            onConfirm = { vm.backupDatabase(state.manualBackupDb, fromDialog = true) },
            confirmText = "开始备份",
            confirmEnabled = state.manualBackupDb.isNotBlank(),
            busy = backupBusy,
            errorText = state.manualBackupErr,
        ) {
            Text(
                text = "选择要备份的数据库，备份完成后文件将出现在备份列表中（大库可能耗时较长）：",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            DbPicker(
                options = state.databases,
                selected = state.manualBackupDb,
                onSelect = { vm.selectManualBackupDb(it) },
            )
        }
    }
}

@Composable
private fun DbPicker(options: List<String>, selected: String, onSelect: (String) -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        options.take(20).forEach { db ->
            val sel = db == selected
            Surface(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable { onSelect(db) },
                shape = RoundedCornerShape(8.dp),
                color = if (sel) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.4f),
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    RadioButton(selected = sel, onClick = { onSelect(db) }, modifier = Modifier.size(32.dp))
                    Spacer(Modifier.width(4.dp))
                    Text(
                        text = db,
                        fontSize = 13.sp,
                        fontFamily = MonoFont,
                        color = MaterialTheme.colorScheme.onSurface,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }
        if (options.size > 20) {
            Text(
                text = "共 ${options.size} 个库，仅显示前 20 个可选项",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun TabLoading() {
    Column(
        modifier = Modifier.fillMaxWidth().padding(vertical = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        CircularProgressIndicator(Modifier.size(26.dp), strokeWidth = 2.5.dp)
        Spacer(Modifier.height(8.dp))
        Text("正在加载…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun EngineTabEmpty(
    engineLabel: String,
    engStatusLoaded: Boolean,
    stateErr: String?,
    onRetry: () -> Unit,
    noun: String,
) {
    when {
        !engStatusLoaded && !stateErr.isNullOrBlank() -> EmptyView(
            title = "状态检测失败",
            subtitle = stateErr,
            actionText = "重试",
            onAction = onRetry,
        )
        !engStatusLoaded -> EmptyView(title = "正在检测 $engineLabel 安装状态…")
        else -> EmptyView(
            title = "$engineLabel 未安装",
            subtitle = "安装 $engineLabel 后即可查看和管理$noun；也可切换上方标签查看其它引擎。",
            actionText = "重新检测",
            onAction = onRetry,
        )
    }
}
