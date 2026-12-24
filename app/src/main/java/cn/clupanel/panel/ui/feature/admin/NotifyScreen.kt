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
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.shortHost
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.components.BadgeTone

private val WEBHOOK_TYPES = listOf(
    "dingtalk" to "钉钉 (dingtalk)",
    "wecom" to "企业微信 (wecom)",
    "feishu" to "飞书 (feishu)",
    "telegram" to "Telegram (telegram)",
    "serverchan" to "Server酱 (serverchan)",
    "bark" to "Bark (bark)",
    "generic" to "通用 Webhook (generic)",
)

@Composable
fun NotifyScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: NotifyViewModel = screenViewModel(key = "notify-" + server.host) { NotifyViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    PageScaffold(
        title = "通知与存储",
        subtitle = shortHost(server.host),
        onBack = onBack,
        vm = vm,
    ) { pad ->
        when {
            ui.emailLoading && !ui.loadedOk -> {
                Box(Modifier.fillMaxSize().padding(pad), contentAlignment = Alignment.Center) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        CircularProgressIndicator(modifier = Modifier.size(28.dp), strokeWidth = 2.5.dp)
                        Spacer(Modifier.height(12.dp))
                        Text("正在加载通知配置…", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
            else -> LazyColumn(
                modifier = Modifier.fillMaxSize().padding(pad),
                contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 12.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                if (!ui.loadedOk || ui.loadErr != null) {
                    item {
                        PanelCard {
                            ErrorBanner(ui.loadErr ?: "邮件/Webhook 配置加载失败，已禁止保存以避免覆盖服务端现有配置")
                            Spacer(Modifier.height(8.dp))
                            ActionChip(text = "重试加载配置", onClick = { vm.loadNotifyConfig() })
                        }
                    }
                }

                // 邮件 SMTP 卡
                item {
                    val busy = ui.emailBusy || ui.emailTestBusy || !ui.loadedOk
                    PanelCard {
                        SectionHeader(
                            title = "邮件通知 (SMTP)",
                            subtitle = "配置 SMTP 发送告警与系统通知邮件；密码/授权码留空掩码原样回传保留原密钥",
                        )
                        Spacer(Modifier.height(8.dp))
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Switch(checked = ui.email.enabled, onCheckedChange = { vm.onEmailChange(ui.email.copy(enabled = it)) }, enabled = !busy)
                            Spacer(Modifier.width(8.dp))
                            Text("启用邮件通知", fontSize = 13.sp)
                        }
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            ui.emailErr?.let { ErrorBanner(it) }
                            LabeledField(
                                value = ui.email.host,
                                onValueChange = { vm.onEmailChange(ui.email.copy(host = it)) },
                                label = "SMTP 服务器",
                                enabled = !busy,
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                                LabeledField(
                                    value = ui.emailPortText,
                                    onValueChange = { vm.onEmailPortChange(it) },
                                    label = "端口",
                                    modifier = Modifier.weight(1f),
                                    keyboardType = KeyboardType.Number,
                                    enabled = !busy,
                                )
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Switch(checked = ui.email.ssl, onCheckedChange = { vm.onEmailChange(ui.email.copy(ssl = it)) }, enabled = !busy)
                                    Spacer(Modifier.width(6.dp))
                                    Text("SSL", fontSize = 13.sp)
                                }
                            }
                            LabeledField(
                                value = ui.email.user,
                                onValueChange = { vm.onEmailChange(ui.email.copy(user = it)) },
                                label = "SMTP 账号",
                                enabled = !busy,
                            )
                            LabeledField(
                                value = ui.email.pass,
                                onValueChange = { vm.onEmailChange(ui.email.copy(pass = it)) },
                                label = "密码 / 授权码",
                                isPassword = true,
                                enabled = !busy,
                                supportingText = "显示为 ****** 表示未修改服务端已存密码，保存时自动保留",
                            )
                            LabeledField(
                                value = ui.email.from,
                                onValueChange = { vm.onEmailChange(ui.email.copy(from = it)) },
                                label = "发件人邮箱",
                                enabled = !busy,
                            )
                            LabeledField(
                                value = ui.emailToText,
                                onValueChange = { vm.onEmailToChange(it) },
                                label = "收件人（多个邮箱用逗号分隔）",
                                enabled = !busy,
                            )
                        }
                        Spacer(Modifier.height(10.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Button(
                                onClick = { vm.saveEmail(andTest = false) },
                                enabled = ui.loadedOk && !busy,
                            ) { Text(if (ui.emailBusy) "保存中…" else "保存") }
                            OutlinedButton(
                                onClick = { vm.saveEmail(andTest = true) },
                                enabled = ui.loadedOk && !busy,
                            ) {
                                if (ui.emailTestBusy) {
                                    CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 2.dp)
                                    Spacer(Modifier.width(6.dp))
                                }
                                Text("保存并发送测试", fontSize = 13.sp)
                            }
                        }
                    }
                }

                // Webhook 卡
                item {
                    val busy = ui.hookBusy || ui.hookTestBusy || !ui.loadedOk
                    PanelCard {
                        SectionHeader(
                            title = "IM Webhook 通知",
                            subtitle = "支持钉钉 / 企业微信 / 飞书 / Telegram / Server酱 / Bark / 通用 Webhook",
                        )
                        Spacer(Modifier.height(8.dp))
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Switch(checked = ui.webhook.enabled, onCheckedChange = { vm.onWebhookChange(ui.webhook.copy(enabled = it)) }, enabled = !busy)
                            Spacer(Modifier.width(8.dp))
                            Text("启用 Webhook 通知", fontSize = 13.sp)
                        }
                        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                            ui.hookErr?.let { ErrorBanner(it) }
                            Text("推送平台类型", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            WebhookTypeDropdown(
                                selected = ui.webhook.type,
                                enabled = !busy,
                                onSelect = { vm.onWebhookChange(ui.webhook.copy(type = it)) },
                            )
                            LabeledField(
                                value = ui.webhook.url,
                                onValueChange = { vm.onWebhookChange(ui.webhook.copy(url = it)) },
                                label = if (ui.webhook.type == "telegram") "Bot Token（机器人令牌）" else "Webhook URL",
                                placeholder = if (ui.webhook.type == "telegram") "Telegram 机器人 Token" else "https://...",
                                supportingText = "****** 掩码表示服务端已保存密钥未变，直接保存保留原值",
                                enabled = !busy,
                            )
                            if (ui.webhook.type == "telegram") {
                                LabeledField(
                                    value = ui.webhook.chat_id.orEmpty(),
                                    onValueChange = { vm.onWebhookChange(ui.webhook.copy(chat_id = it)) },
                                    label = "Chat ID（接收会话 ID）",
                                    enabled = !busy,
                                )
                            }
                        }
                        Spacer(Modifier.height(10.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Button(
                                onClick = { vm.saveWebhook(andTest = false) },
                                enabled = ui.loadedOk && !busy,
                            ) { Text(if (ui.hookBusy) "保存中…" else "保存") }
                            OutlinedButton(
                                onClick = { vm.saveWebhook(andTest = true) },
                                enabled = ui.loadedOk && !busy,
                            ) {
                                if (ui.hookTestBusy) {
                                    CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 2.dp)
                                    Spacer(Modifier.width(6.dp))
                                }
                                Text("保存并发送测试", fontSize = 13.sp)
                            }
                        }
                    }
                }

                // S3 卡（独立加载状态）
                item { S3Card(ui = ui, vm = vm) }
            }
        }
    }
}

@Composable
private fun S3Card(ui: NotifyUiState, vm: NotifyViewModel) {
    PanelCard {
        SectionHeader(
            title = "S3 兼容对象存储",
            subtitle = "用于备份文件上传至 S3 / MinIO / OSS / COS 等对象存储",
        )
        Spacer(Modifier.height(8.dp))
        when {
            ui.s3Loading && !ui.s3LoadedOk -> {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp)
                    Spacer(Modifier.width(8.dp))
                    Text("正在加载 S3 配置…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            !ui.s3LoadedOk || ui.s3LoadErr != null -> {
                ErrorBanner(ui.s3LoadErr ?: "S3 配置加载失败，已禁止保存")
                Spacer(Modifier.height(8.dp))
                ActionChip(text = "重试加载 S3 配置", onClick = { vm.loadS3Config() })
            }
            else -> {
                val busy = ui.s3Busy || ui.s3TestBusy || !ui.s3LoadedOk
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Switch(checked = ui.s3.enabled, onCheckedChange = { vm.onS3Change(ui.s3.copy(enabled = it)) }, enabled = !busy)
                    Spacer(Modifier.width(8.dp))
                    Text("启用 S3 存储", fontSize = 13.sp)
                    Spacer(Modifier.weight(1f))
                    StatusBadge(if (ui.s3LoadedOk) "已加载" else "未加载", if (ui.s3LoadedOk) BadgeTone.Success else BadgeTone.Neutral)
                }
                Spacer(Modifier.height(8.dp))
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    ui.s3Err?.let { ErrorBanner(it) }
                    LabeledField(
                        value = ui.s3.endpoint,
                        onValueChange = { vm.onS3Change(ui.s3.copy(endpoint = it)) },
                        label = "Endpoint",
                        placeholder = "如 s3.amazonaws.com 或 oss-cn-hangzhou.aliyuncs.com",
                        enabled = !busy,
                    )
                    LabeledField(
                        value = ui.s3.access_key,
                        onValueChange = { vm.onS3Change(ui.s3.copy(access_key = it)) },
                        label = "AccessKey ID",
                        enabled = !busy,
                    )
                    LabeledField(
                        value = ui.s3.secret_key,
                        onValueChange = { vm.onS3Change(ui.s3.copy(secret_key = it)) },
                        label = "SecretKey",
                        isPassword = true,
                        supportingText = "****** 表示未修改原密钥，直接保存后端保留原值",
                        enabled = !busy,
                    )
                    LabeledField(
                        value = ui.s3.bucket,
                        onValueChange = { vm.onS3Change(ui.s3.copy(bucket = it)) },
                        label = "桶名 (Bucket)",
                        enabled = !busy,
                    )
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Switch(checked = ui.s3.use_ssl, onCheckedChange = { vm.onS3Change(ui.s3.copy(use_ssl = it)) }, enabled = !busy)
                        Spacer(Modifier.width(8.dp))
                        Text("使用 HTTPS (use_ssl)", fontSize = 13.sp)
                    }
                    LabeledField(
                        value = ui.s3.prefix,
                        onValueChange = { vm.onS3Change(ui.s3.copy(prefix = it)) },
                        label = "存储路径前缀",
                        placeholder = "backups/",
                        enabled = !busy,
                    )
                }
                Spacer(Modifier.height(10.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(
                        onClick = { vm.saveS3(andTest = false) },
                        enabled = ui.s3LoadedOk && !busy,
                    ) { Text(if (ui.s3Busy) "保存中…" else "保存") }
                    OutlinedButton(
                        onClick = { vm.saveS3(andTest = true) },
                        enabled = ui.s3LoadedOk && !busy,
                    ) {
                        if (ui.s3TestBusy) {
                            CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 2.dp)
                            Spacer(Modifier.width(6.dp))
                        }
                        Text("保存并测试连通性", fontSize = 13.sp)
                    }
                }
            }
        }
    }
}

@Composable
private fun WebhookTypeDropdown(selected: String, enabled: Boolean, onSelect: (String) -> Unit) {
    var expanded by remember { mutableStateOf(false) }
    val currentLabel = WEBHOOK_TYPES.firstOrNull { it.first == selected }?.second ?: selected
    Box(modifier = Modifier.fillMaxWidth()) {
        OutlinedButton(
            onClick = { expanded = true },
            enabled = enabled,
            modifier = Modifier.fillMaxWidth(),
        ) { Text(currentLabel, modifier = Modifier.fillMaxWidth()) }
        DropdownMenu(
            expanded = expanded,
            onDismissRequest = { expanded = false },
        ) {
            WEBHOOK_TYPES.forEach { (key, label) ->
                DropdownMenuItem(
                    text = { Text(label, fontSize = 13.sp) },
                    onClick = {
                        expanded = false
                        onSelect(key)
                    },
                )
            }
        }
    }
}
