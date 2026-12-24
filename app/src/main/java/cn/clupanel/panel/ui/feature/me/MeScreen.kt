package cn.clupanel.panel.ui.feature.me

import androidx.biometric.BiometricManager
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ChevronRight
import androidx.compose.material.icons.outlined.Devices
import androidx.compose.material.icons.outlined.Fingerprint
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.automirrored.outlined.Logout
import androidx.compose.material.icons.outlined.PhoneAndroid
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material.icons.outlined.SwapHoriz
import androidx.compose.material.icons.outlined.SystemUpdate
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.BuildConfig
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.Totp
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.shortHost
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.SessionItem
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.QrCodeImage
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme
import cn.clupanel.panel.ui.theme.MonoFont
import kotlinx.coroutines.delay

private fun roleLabel(role: String): String = when (role) {
    "admin" -> "管理员"
    "operator" -> "运维"
    "viewer" -> "只读"
    else -> role.ifBlank { "用户" }
}

private fun roleBadgeTone(role: String): BadgeTone = when (role) {
    "admin" -> BadgeTone.Info
    "operator" -> BadgeTone.Success
    else -> BadgeTone.Neutral
}

@Composable
fun MeScreen(server: ServerInfo, onNavigate: (Routes) -> Unit, onSwitchServer: () -> Unit, onLogout: () -> Unit) {
    val vm: MeViewModel = screenViewModel(key = "me-" + server.host) { MeViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val ctx = LocalContext.current

    PageScaffold(
        title = "我的",
        subtitle = shortHost(server.host),
        vm = vm,
    ) { pad ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(pad),
            contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // 账号卡
            item {
                PanelCard {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(
                            modifier = Modifier.size(52.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primaryContainer),
                            contentAlignment = Alignment.Center,
                        ) {
                            Text(
                                text = ui.username.trim().take(1).uppercase().ifBlank { "管" },
                                fontSize = 22.sp,
                                fontWeight = FontWeight.Bold,
                                color = MaterialTheme.colorScheme.primary,
                            )
                        }
                        Spacer(Modifier.width(14.dp))
                        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(
                                ui.username.ifBlank { "管理员" },
                                fontSize = 18.sp,
                                fontWeight = FontWeight.Bold,
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                StatusBadge(roleLabel(ui.role), roleBadgeTone(ui.role))
                                Text(shortHost(server.host), fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }
                    if (!ui.panelInfo?.version.isNullOrBlank()) {
                        Spacer(Modifier.height(12.dp))
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        Spacer(Modifier.height(10.dp))
                        Text(
                            "面板版本 v${ui.panelInfo?.version} · ${ui.panelInfo?.os.orEmpty()}/${ui.panelInfo?.arch.orEmpty()}",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }

            // 有新版本时的更新横幅卡
            val update = ui.updateInfo
            if (update != null && update.has_update) {
                item {
                    PanelCard {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Icon(Icons.Outlined.SystemUpdate, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
                            Spacer(Modifier.width(8.dp))
                            Text(
                                "发现新版本 v${update.latest}",
                                fontSize = 15.sp,
                                fontWeight = FontWeight.SemiBold,
                                color = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.weight(1f),
                            )
                        }
                        if (update.notes.isNotBlank()) {
                            Spacer(Modifier.height(6.dp))
                            Text(update.notes, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 4)
                        }
                        Spacer(Modifier.height(10.dp))
                        if (ui.downloading) {
                            LinearProgressIndicator(
                                progress = { ui.downloadProgress / 100f },
                                modifier = Modifier.fillMaxWidth(),
                            )
                            Spacer(Modifier.height(4.dp))
                            Text("正在下载 ${ui.downloadProgress}%", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        } else {
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Button(onClick = { vm.requestDownload(ctx) }) { Text("立即更新", fontSize = 13.sp) }
                                TextButton(onClick = { vm.openUpdateDialog() }) { Text("详情", fontSize = 13.sp) }
                            }
                        }
                    }
                }
            }

            // 账号与安全菜单
            item {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text("账号与安全", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    PanelCard(contentPadding = 0.dp) {
                        MenuRow(
                            icon = Icons.Outlined.Devices,
                            title = "登录设备管理",
                            subtitle = "查看并管理当前账号的在线会话",
                            trailing = {
                                Icon(Icons.Outlined.ChevronRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                            },
                            onClick = { vm.openSessions() },
                        )
                        HorizontalDivider(Modifier.padding(horizontal = 14.dp), color = MaterialTheme.colorScheme.outlineVariant)
                        MenuRow(
                            icon = Icons.Outlined.Shield,
                            title = "两因素验证（TOTP）",
                            subtitle = "登录面板时需要的 6 位动态验证码",
                            trailing = {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    when (ui.twoFaEnabled) {
                                        true -> StatusBadge("已启用", BadgeTone.Success)
                                        false -> StatusBadge("未启用", BadgeTone.Neutral)
                                        null -> Unit
                                    }
                                    Icon(Icons.Outlined.ChevronRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            },
                            onClick = { vm.openTwoFa() },
                        )
                        HorizontalDivider(Modifier.padding(horizontal = 14.dp), color = MaterialTheme.colorScheme.outlineVariant)
                        MenuRow(
                            icon = Icons.Outlined.Lock,
                            title = "修改密码",
                            subtitle = "定期修改密码以保障账号安全",
                            trailing = {
                                Icon(Icons.Outlined.ChevronRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                            },
                            onClick = { onNavigate(Routes.Settings) },
                        )
                        HorizontalDivider(Modifier.padding(horizontal = 14.dp), color = MaterialTheme.colorScheme.outlineVariant)
                        MenuRow(
                            icon = Icons.Outlined.Fingerprint,
                            title = "生物识别锁",
                            subtitle = "冷启动 APP 时需指纹或锁屏凭据解锁",
                            trailing = {
                                Switch(
                                    checked = ui.bioEnabled,
                                    onCheckedChange = { v -> toggleBio(ctx, v, vm) },
                                )
                            },
                            onClick = { toggleBio(ctx, !ui.bioEnabled, vm) },
                        )
                    }
                }
            }

            // 通用
            item {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text("通用", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    PanelCard(contentPadding = 0.dp) {
                        MenuRow(
                            icon = Icons.Outlined.Settings,
                            title = "系统设置",
                            subtitle = "面板信息 / 品牌名称 / 开放 API Token",
                            trailing = {
                                Icon(Icons.Outlined.ChevronRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                            },
                            onClick = { onNavigate(Routes.Settings) },
                        )
                        HorizontalDivider(Modifier.padding(horizontal = 14.dp), color = MaterialTheme.colorScheme.outlineVariant)
                        MenuRow(
                            icon = Icons.Outlined.SystemUpdate,
                            title = "检查应用更新",
                            subtitle = "当前版本 ${BuildConfig.VERSION_NAME}",
                            trailing = {
                                if (ui.checkingUpdate) {
                                    CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                                } else {
                                    Icon(Icons.Outlined.ChevronRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            },
                            onClick = { vm.checkUpdate(manual = true) },
                        )
                    }
                }
            }

            // 切换服务器 / 退出登录
            item {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    OutlinedButton(
                        onClick = onSwitchServer,
                        modifier = Modifier.fillMaxWidth().height(46.dp),
                        shape = RoundedCornerShape(12.dp),
                    ) {
                        Icon(Icons.Outlined.SwapHoriz, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                        Text("切换服务器", fontSize = 14.sp, fontWeight = FontWeight.Medium)
                    }
                    OutlinedButton(
                        onClick = { vm.requestLogout() },
                        modifier = Modifier.fillMaxWidth().height(46.dp),
                        shape = RoundedCornerShape(12.dp),
                        border = BorderStroke(1.dp, CluTheme.semantic.danger.copy(alpha = 0.45f)),
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = CluTheme.semantic.danger),
                    ) {
                        Icon(Icons.AutoMirrored.Outlined.Logout, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                        Text("退出登录", fontSize = 14.sp, fontWeight = FontWeight.Medium)
                    }
                    Text(
                        "云枢面板 APP · v${BuildConfig.VERSION_NAME}",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth().padding(top = 4.dp),
                    )
                }
            }
        }
    }

    // 会话管理弹窗与确认弹窗（确认弹窗置于顶层且后组合，避免窗口遮挡）
    if (ui.sessions.open) {
        SessionsDialog(
            state = ui.sessions,
            onRetry = { vm.loadSessions() },
            onKick = { vm.requestKick(it) },
            onKickOthers = { vm.requestKickOthers() },
            onDismiss = { vm.closeSessions() },
        )
    }
    ui.sessions.kickTarget?.let { target ->
        ConfirmDialog(
            title = "踢出该设备",
            message = "确认踢出「${deviceTitle(target)} · ${target.ip}」？该设备的登录会话将立即失效。",
            confirmText = "踢出",
            danger = true,
            onConfirm = { vm.confirmKick() },
            onDismiss = { vm.dismissKick() },
        )
    }
    if (ui.sessions.confirmKickOthers) {
        ConfirmDialog(
            title = "退出其他设备",
            message = "将下线除本机外的全部登录会话，这些设备需重新登录才能继续使用。确认继续？",
            confirmText = "全部退出",
            danger = true,
            busy = ui.sessions.revokeAllBusy,
            onConfirm = { vm.confirmKickOthers() },
            onDismiss = { vm.dismissKickOthers() },
        )
    }

    if (ui.twoFa.open) {
        TwoFaDialog(
            state = ui.twoFa,
            onOneClick = { vm.oneClickEnableTwoFa() },
            onManualMode = { vm.setTwoFaManualMode(it) },
            onManualSecret = { vm.onManualSecretChange(it) },
            onEnableManual = { vm.enableManualTwoFa() },
            onPassword = { vm.onTwoFaPasswordChange(it) },
            onRequestDisable = { vm.requestDisableTwoFa() },
            onRetry = { vm.refreshTwoFa() },
            onDismiss = { vm.closeTwoFa() },
        )
    }
    if (ui.twoFa.confirmDisable) {
        ConfirmDialog(
            title = "解除两因素绑定",
            message = "解除后登录面板将不再校验动态验证码，本机保存的验证器密钥也会清除。确认解除？",
            confirmText = "确认解除",
            danger = true,
            busy = ui.twoFa.busy,
            onConfirm = { vm.confirmDisableTwoFa() },
            onDismiss = { vm.dismissDisableTwoFa() },
        )
    }

    val updateForDialog = ui.updateInfo
    if (ui.updateDialogOpen && updateForDialog != null && updateForDialog.has_update) {
        AlertDialog(
            onDismissRequest = { vm.dismissUpdateDialog() },
            title = { Text("发现新版本 v${updateForDialog.latest}", fontSize = 17.sp, fontWeight = FontWeight.Bold) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("当前版本：${BuildConfig.VERSION_NAME}", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (updateForDialog.notes.isNotBlank()) {
                        Text(updateForDialog.notes, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface)
                    }
                    Text(
                        if (updateForDialog.sha256.isNotBlank()) "已附带 SHA256 校验，下载后自动核对完整性" else "该来源未附带 SHA256 校验值",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    if (ui.downloading) {
                        LinearProgressIndicator(
                            progress = { ui.downloadProgress / 100f },
                            modifier = Modifier.fillMaxWidth(),
                        )
                        Text("下载中 ${ui.downloadProgress}%", fontSize = 12.sp, color = MaterialTheme.colorScheme.primary)
                    }
                }
            },
            confirmButton = {
                TextButton(
                    onClick = { vm.requestDownload(ctx) },
                    enabled = !ui.downloading,
                ) { Text(if (ui.downloading) "下载中…" else "下载并安装") }
            },
            dismissButton = {
                TextButton(onClick = { vm.dismissUpdateDialog() }, enabled = !ui.downloading) { Text("以后再说") }
            },
        )
    }

    if (ui.confirmDownloadWithoutSha) {
        ConfirmDialog(
            title = "继续下载安装包？",
            message = "该更新来源未附带 SHA256 校验值，无法自动核验安装包完整性。是否继续下载并安装？",
            confirmText = "继续下载",
            onConfirm = { vm.confirmNoShaDownload(ctx) },
            onDismiss = { vm.dismissNoShaConfirm() },
        )
    }

    if (ui.confirmLogout) {
        ConfirmDialog(
            title = "退出登录",
            message = "确认退出当前服务器的登录状态？退出后需重新登录或验证才能进入面板。",
            confirmText = "退出登录",
            danger = true,
            onConfirm = {
                vm.dismissLogout()
                onLogout()
            },
            onDismiss = { vm.dismissLogout() },
        )
    }
}

private fun toggleBio(ctx: android.content.Context, enable: Boolean, vm: MeViewModel) {
    val supported = BiometricManager.from(ctx).canAuthenticate(
        BiometricManager.Authenticators.BIOMETRIC_WEAK or BiometricManager.Authenticators.DEVICE_CREDENTIAL,
    ) == BiometricManager.BIOMETRIC_SUCCESS
    vm.onBioChange(enable, supported)
}

private fun deviceTitle(s: SessionItem): String = when {
    s.client == "app" -> "APP · ${s.device_name.ifBlank { "Android" }}"
    s.device_name.isNotBlank() -> s.device_name
    else -> "Web 浏览器"
}

@Composable
private fun MenuRow(
    icon: ImageVector,
    title: String,
    subtitle: String? = null,
    trailing: @Composable () -> Unit,
    onClick: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth().clickable(onClick = onClick).padding(horizontal = 14.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(
            modifier = Modifier.size(36.dp).clip(RoundedCornerShape(9.dp)).background(MaterialTheme.colorScheme.primaryContainer),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(20.dp))
        }
        Spacer(Modifier.width(12.dp))
        Column(Modifier.weight(1f)) {
            Text(title, fontSize = 14.sp, fontWeight = FontWeight.Medium, color = MaterialTheme.colorScheme.onSurface)
            if (subtitle != null) {
                Text(subtitle, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        Spacer(Modifier.width(8.dp))
        trailing()
    }
}

@Composable
private fun SessionsDialog(
    state: SessionsUiState,
    onRetry: () -> Unit,
    onKick: (SessionItem) -> Unit,
    onKickOthers: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = { if (!state.revokeAllBusy) onDismiss() },
        title = { Text("登录设备管理", fontSize = 16.sp, fontWeight = FontWeight.Bold) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                state.error?.let { ErrorBanner(it) }
                state.successMsg?.let {
                    Text(it, fontSize = 12.sp, color = CluTheme.semantic.success)
                }
                val list = state.sessions
                when {
                    // ①-1：仅 sessions == null && error == null 时显示 Loading；失败显示 ErrorBanner + 重试
                    list == null && state.error == null -> {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(vertical = 24.dp),
                            horizontalArrangement = Arrangement.Center,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            CircularProgressIndicator(modifier = Modifier.size(22.dp), strokeWidth = 2.dp)
                            Spacer(Modifier.width(10.dp))
                            Text("正在加载会话…", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                    list == null -> {
                        TextButton(onClick = onRetry, enabled = !state.loading) {
                            Text(if (state.loading) "重试中…" else "重试")
                        }
                    }
                    else -> {
                        if (state.error != null || state.loading) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                if (state.loading) {
                                    CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 2.dp)
                                    Spacer(Modifier.width(6.dp))
                                }
                                TextButton(onClick = onRetry, enabled = !state.loading) { Text("刷新列表") }
                            }
                        }
                        Text(
                            "共 ${list.size} 个会话，可下线除本机外的设备",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        if (list.isEmpty()) {
                            EmptyView(title = "暂无在线会话")
                        } else {
                            LazyColumn(
                                modifier = Modifier.heightIn(max = 300.dp).fillMaxWidth(),
                                verticalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                items(list, key = { it.id }) { s ->
                                    val itemBusy = s.id in state.busyIds
                                    val canKick = !s.current && state.busyIds.isEmpty() && !state.revokeAllBusy
                                    androidx.compose.material3.Surface(
                                        shape = RoundedCornerShape(10.dp),
                                        color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                                    ) {
                                        Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                            Row(verticalAlignment = Alignment.CenterVertically) {
                                                Icon(
                                                    Icons.Outlined.PhoneAndroid,
                                                    contentDescription = null,
                                                    tint = MaterialTheme.colorScheme.primary,
                                                    modifier = Modifier.size(16.dp),
                                                )
                                                Spacer(Modifier.width(6.dp))
                                                Text(
                                                    deviceTitle(s),
                                                    fontSize = 13.sp,
                                                    fontWeight = FontWeight.SemiBold,
                                                    modifier = Modifier.weight(1f),
                                                )
                                                if (s.current) StatusBadge("本机", BadgeTone.Info)
                                            }
                                            Text(
                                                "IP：${s.ip} · 过期：${fmtTime(s.expires, "MM-dd HH:mm")}",
                                                fontSize = 11.sp,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            )
                                            if (s.ua.isNotBlank()) {
                                                Text(
                                                    s.ua,
                                                    fontSize = 10.sp,
                                                    fontFamily = MonoFont,
                                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                    maxLines = 1,
                                                )
                                            }
                                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.End) {
                                                if (itemBusy) {
                                                    CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                                                } else if (!s.current) {
                                                    ActionChip(
                                                        text = "下线",
                                                        danger = true,
                                                        enabled = canKick,
                                                        onClick = { onKick(s) },
                                                    )
                                                }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(
                onClick = onKickOthers,
                enabled = !state.revokeAllBusy && state.busyIds.isEmpty() && state.sessions != null && state.sessions.size > 1,
            ) {
                Text("退出其他设备", color = if (!state.revokeAllBusy && state.busyIds.isEmpty()) CluTheme.semantic.danger else MaterialTheme.colorScheme.onSurfaceVariant)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss, enabled = !state.revokeAllBusy) { Text("关闭") }
        },
    )
}

@Composable
private fun TwoFaDialog(
    state: TwoFaUiState,
    onOneClick: () -> Unit,
    onManualMode: (Boolean) -> Unit,
    onManualSecret: (String) -> Unit,
    onEnableManual: () -> Unit,
    onPassword: (String) -> Unit,
    onRequestDisable: () -> Unit,
    onRetry: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = { if (!state.busy) onDismiss() },
        title = { Text("两因素验证（TOTP）", fontSize = 16.sp, fontWeight = FontWeight.Bold) },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth().verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                // 所有错误均在弹窗内部展示
                state.error?.let { ErrorBanner(it) }
                state.successMsg?.let {
                    Text(it, fontSize = 12.sp, fontWeight = FontWeight.Medium, color = CluTheme.semantic.success)
                }
                if (state.busy) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                        Spacer(Modifier.width(8.dp))
                        Text("处理中，请稍候…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                when {
                    state.enabled == null && state.loading -> {
                        Row(modifier = Modifier.fillMaxWidth().padding(20.dp), horizontalArrangement = Arrangement.Center) {
                            CircularProgressIndicator(modifier = Modifier.size(24.dp), strokeWidth = 2.dp)
                        }
                    }
                    state.enabled == null -> {
                        Text("状态加载失败，请重试", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Button(onClick = onRetry, enabled = !state.busy) { Text("重试") }
                    }
                    state.enabled == true -> {
                        StatusBadge("已启用 TOTP 两因素验证", BadgeTone.Success)
                        if (state.localSecret.isNotBlank()) {
                            Text("本机即验证器，登录面板时使用以下动态码：", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            TotpCodeView(secret = state.localSecret)
                        } else {
                            Text(
                                "本机未保存验证器密钥。当前动态码由你绑定的其它验证器（如手机 Authenticator）生成；若需在本机查看动态码，可解除绑定后重新一键绑定。",
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        if (state.setupUrl.isNotBlank()) {
                            Text("备用二维码（供其它设备扫码或备份）：", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.Center) {
                                QrCodeImage(content = state.setupUrl)
                            }
                        }
                        if (state.setupSecret.isNotBlank()) {
                            Text("备份密钥：${state.setupSecret}", fontSize = 12.sp, fontFamily = MonoFont, color = MaterialTheme.colorScheme.onSurface)
                        }
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        Text("解除绑定", fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                        LabeledField(
                            value = state.password,
                            onValueChange = onPassword,
                            label = "登录密码",
                            isPassword = true,
                            enabled = !state.busy,
                            placeholder = "输入登录密码以验证身份",
                        )
                        OutlinedButton(
                            onClick = onRequestDisable,
                            enabled = !state.busy && state.password.isNotBlank(),
                            modifier = Modifier.fillMaxWidth(),
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = CluTheme.semantic.danger),
                            border = BorderStroke(1.dp, CluTheme.semantic.danger.copy(alpha = 0.5f)),
                        ) { Text("解除绑定") }
                    }
                    else -> {
                        StatusBadge("未启用", BadgeTone.Neutral)
                        Text(
                            "启用后登录面板需输入 6 位动态验证码。推荐「本机一键生成并启用」：APP 自动成为验证器，无需扫描自己的屏幕。",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Button(
                            onClick = onOneClick,
                            enabled = !state.busy,
                            modifier = Modifier.fillMaxWidth(),
                        ) { Text("本机一键生成并启用（推荐）") }
                        OutlinedButton(
                            onClick = { onManualMode(!state.manualMode) },
                            enabled = !state.busy,
                            modifier = Modifier.fillMaxWidth(),
                        ) { Text(if (state.manualMode) "收起手动绑定" else "手动粘贴 Base32 密钥绑定") }
                        if (state.manualMode) {
                            LabeledField(
                                value = state.manualSecret,
                                onValueChange = onManualSecret,
                                label = "Base32 密钥",
                                enabled = !state.busy,
                                placeholder = "例如 JBSWY3DPEHPK3PXP",
                            )
                            val clean = Totp.cleanSecret(state.manualSecret)
                            if (clean.isNotBlank() && Totp.code(clean) != null) {
                                Text("实时预览当前动态码（确认与本机时间同步）：", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                TotpCodeView(secret = clean)
                            }
                            Button(
                                onClick = onEnableManual,
                                enabled = !state.busy && state.manualSecret.isNotBlank(),
                                modifier = Modifier.fillMaxWidth(),
                            ) { Text("使用此密钥启用并绑定本机") }
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss, enabled = !state.busy) { Text("关闭") }
        },
    )
}

@Composable
private fun TotpCodeView(secret: String, modifier: Modifier = Modifier) {
    var code by remember(secret) { mutableStateOf(if (secret.isBlank()) "------" else Totp.code(secret) ?: "------") }
    var remain by remember(secret) { mutableIntStateOf(Totp.remainingSeconds()) }
    LaunchedEffect(secret) {
        while (true) {
            if (secret.isNotBlank()) code = Totp.code(secret) ?: "------"
            remain = Totp.remainingSeconds()
            delay(1000)
        }
    }
    Column(modifier = modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        Text(
            text = code,
            fontSize = 34.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = MonoFont,
            color = MaterialTheme.colorScheme.primary,
            letterSpacing = 4.sp,
        )
        Spacer(Modifier.height(4.dp))
        Text("${remain}s 后刷新", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(6.dp))
        LinearProgressIndicator(
            progress = { (remain / 30f).coerceIn(0f, 1f) },
            modifier = Modifier.fillMaxWidth(0.75f).height(4.dp),
            color = if (remain <= 5) CluTheme.semantic.warning else MaterialTheme.colorScheme.primary,
        )
    }
}
