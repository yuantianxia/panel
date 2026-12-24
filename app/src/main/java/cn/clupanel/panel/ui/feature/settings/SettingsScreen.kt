package cn.clupanel.panel.ui.feature.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.core.util.shortHost
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.theme.MonoFont

@Composable
fun SettingsScreen(server: ServerInfo, onBack: () -> Unit) {
    val vm: SettingsViewModel = screenViewModel(key = "settings-" + server.host) { SettingsViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val clipboard = LocalClipboardManager.current

    PageScaffold(
        title = "系统设置",
        subtitle = shortHost(server.host),
        onBack = onBack,
        vm = vm,
    ) { pad ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(pad),
            contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // 面板信息卡
            item {
                PanelCard {
                    SectionHeader(title = "面板信息", subtitle = "当前连接服务器的运行参数与品牌信息")
                    Spacer(Modifier.height(10.dp))
                    val info = ui.panelInfo
                    if (info != null) {
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            InfoRow("面板版本", info.version.ifBlank { "-" }.let { if (it.startsWith("v")) it else "v$it" })
                            InfoRow("监听地址", info.listen.ifBlank { "-" })
                            InfoRow("TLS / HTTPS", if (info.tls) "已开启" else "未开启")
                            InfoRow("系统架构", listOf(info.os, info.arch).filter { it.isNotBlank() }.joinToString(" / ").ifBlank { "-" })
                        }
                    }
                    ui.brand?.let { b ->
                        Spacer(Modifier.height(6.dp))
                        InfoRow("品牌名称", b.name.ifBlank { "云枢面板" })
                        if (b.version.isNotBlank()) InfoRow("品牌版本", b.version)
                    }
                    ui.infoErr?.let {
                        Spacer(Modifier.height(8.dp))
                        ErrorBanner(it)
                        Spacer(Modifier.height(6.dp))
                        ActionChip("重新加载", onClick = { vm.loadPanelAndBrand() })
                    }
                }
            }

            // 品牌名称设置（②-1：失败保留输入）
            item {
                PanelCard {
                    SectionHeader(title = "品牌名称", subtitle = "自定义面板侧栏与登录页显示名称；留空恢复默认品牌名")
                    Spacer(Modifier.height(10.dp))
                    ui.brandErr?.let {
                        ErrorBanner(it)
                        Spacer(Modifier.height(8.dp))
                    }
                    LabeledField(
                        value = ui.brandName,
                        onValueChange = { vm.onBrandNameChange(it) },
                        label = "品牌名称",
                        placeholder = "云枢面板",
                        enabled = !ui.brandBusy,
                    )
                    Spacer(Modifier.height(10.dp))
                    Button(
                        onClick = { vm.saveBrandName() },
                        enabled = !ui.brandBusy,
                    ) {
                        if (ui.brandBusy) {
                            CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                            Spacer(Modifier.width(6.dp))
                        }
                        Text("保存品牌名称")
                    }
                }
            }

            // 修改密码（②-3：≥8 位 + 卡内 ErrorBanner）
            item {
                val pwdFormOk = !ui.pwdBusy &&
                    ui.oldPwd.isNotBlank() &&
                    ui.newPwd.isNotBlank() &&
                    ui.confirmPwd.isNotBlank() &&
                    ui.newPwd == ui.confirmPwd &&
                    Validators.passwordLengthError(ui.newPwd) == null
                PanelCard {
                    SectionHeader(title = "修改密码", subtitle = "新密码至少 8 位，修改后当前会话保持有效")
                    Spacer(Modifier.height(10.dp))
                    ui.pwdErr?.let {
                        ErrorBanner(it)
                        Spacer(Modifier.height(8.dp))
                    }
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        LabeledField(
                            value = ui.oldPwd,
                            onValueChange = { vm.onOldPwdChange(it) },
                            label = "当前密码",
                            isPassword = true,
                            enabled = !ui.pwdBusy,
                        )
                        LabeledField(
                            value = ui.newPwd,
                            onValueChange = { vm.onNewPwdChange(it) },
                            label = "新密码",
                            isPassword = true,
                            enabled = !ui.pwdBusy,
                            supportingText = if (ui.newPwd.isNotEmpty() && Validators.passwordLengthError(ui.newPwd) != null) "新密码长度至少 8 位" else null,
                        )
                        LabeledField(
                            value = ui.confirmPwd,
                            onValueChange = { vm.onConfirmPwdChange(it) },
                            label = "确认新密码",
                            isPassword = true,
                            enabled = !ui.pwdBusy,
                            supportingText = if (ui.confirmPwd.isNotEmpty() && ui.newPwd != ui.confirmPwd) "两次输入的新密码不一致" else null,
                        )
                    }
                    Spacer(Modifier.height(10.dp))
                    Button(
                        onClick = { vm.changePassword() },
                        enabled = pwdFormOk,
                    ) {
                        if (ui.pwdBusy) {
                            CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                            Spacer(Modifier.width(6.dp))
                        }
                        Text("修改密码")
                    }
                }
            }

            // MCP / 开放 API Token 卡
            item {
                PanelCard {
                    SectionHeader(
                        title = "开放 API Token（MCP）",
                        subtitle = "供外部脚本 / MCP 客户端调用面板 API（具备管理员权限，请妥善保管）",
                        trailing = {
                            if (ui.mcpLoaded) {
                                if (ui.tokenEnabled) StatusBadge("已启用", BadgeTone.Success) else StatusBadge("未启用", BadgeTone.Neutral)
                            }
                        },
                    )
                    Spacer(Modifier.height(10.dp))
                    when {
                        ui.mcpLoading -> {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                                Spacer(Modifier.width(8.dp))
                                Text("正在读取 Token 状态…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                        !ui.mcpLoaded || ui.mcpLoadErr != null -> {
                            ErrorBanner(ui.mcpLoadErr ?: "Token 状态不可用（可能需要管理员权限）")
                            Spacer(Modifier.height(8.dp))
                            ActionChip("重试加载状态", onClick = { vm.loadMcpStatus() })
                        }
                        else -> {
                            ui.mcpActionErr?.let {
                                ErrorBanner(it)
                                Spacer(Modifier.height(8.dp))
                            }
                            if (ui.tokenEnabled && ui.tokenValue.isNotBlank()) {
                                val shown = if (ui.tokenShown) ui.tokenValue else ui.tokenValue.take(8) + "••••••••"
                                Surface(
                                    shape = RoundedCornerShape(10.dp),
                                    color = MaterialTheme.colorScheme.surfaceVariant,
                                ) {
                                    Row(
                                        modifier = Modifier.fillMaxWidth().padding(start = 12.dp, end = 4.dp, top = 4.dp, bottom = 4.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Text(
                                            shown,
                                            fontSize = 13.sp,
                                            fontFamily = MonoFont,
                                            color = MaterialTheme.colorScheme.onSurface,
                                            modifier = Modifier.weight(1f),
                                            maxLines = 1,
                                        )
                                        IconButton(onClick = { vm.toggleTokenShown() }) {
                                            Icon(
                                                if (ui.tokenShown) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                                contentDescription = if (ui.tokenShown) "隐藏 Token" else "显示 Token",
                                                modifier = Modifier.size(20.dp),
                                            )
                                        }
                                        IconButton(onClick = {
                                            clipboard.setText(AnnotatedString(ui.tokenValue))
                                            vm.onTokenCopied()
                                        }) {
                                            Icon(Icons.Outlined.ContentCopy, contentDescription = "复制 Token", modifier = Modifier.size(19.dp))
                                        }
                                    }
                                }
                                Spacer(Modifier.height(8.dp))
                            } else {
                                Text("当前未启用开放 API Token", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                Spacer(Modifier.height(8.dp))
                            }
                            Row(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalAlignment = Alignment.CenterVertically) {
                                Button(
                                    onClick = { vm.requestTokenReset() },
                                    enabled = !ui.tokenBusy,
                                ) {
                                    if (ui.tokenBusy) {
                                        CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                                        Spacer(Modifier.width(6.dp))
                                    }
                                    Text(if (ui.tokenEnabled) "重置 Token" else "生成 Token")
                                }
                                if (ui.tokenEnabled) {
                                    OutlinedButton(
                                        onClick = { vm.requestTokenDisable() },
                                        enabled = !ui.tokenBusy,
                                    ) { Text("禁用", color = MaterialTheme.colorScheme.error) }
                                }
                            }
                            Spacer(Modifier.height(10.dp))
                            // ②-6：原假按钮改为纯说明小字
                            Text(
                                "重置后旧 Token 立即失效，客户端需同步更新配置",
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            }
        }
    }

    if (ui.confirmTokenReset) {
        ConfirmDialog(
            title = if (ui.tokenEnabled) "重置 Token" else "生成并启用 Token",
            message = if (ui.tokenEnabled) {
                "旧 Token 将立即失效，使用旧 Token 的外部脚本/MCP 客户端需更新配置。确认重置？"
            } else {
                "将生成一枚具备管理员 API 权限的新 Token 并启用开放 API。确认生成？"
            },
            confirmText = if (ui.tokenEnabled) "确认重置" else "确认生成",
            danger = ui.tokenEnabled,
            onConfirm = { vm.confirmTokenReset() },
            onDismiss = { vm.dismissTokenReset() },
        )
    }

    if (ui.confirmTokenDisable) {
        ConfirmDialog(
            title = "禁用开放 API Token",
            message = "禁用后旧 Token 将立即失效，使用旧 Token 的外部脚本/MCP 客户端将无法再调用 API，需重新生成并更新配置。确认禁用？",
            confirmText = "确认禁用",
            danger = true,
            onConfirm = { vm.confirmTokenDisable() },
            onDismiss = { vm.dismissTokenDisable() },
        )
    }
}
