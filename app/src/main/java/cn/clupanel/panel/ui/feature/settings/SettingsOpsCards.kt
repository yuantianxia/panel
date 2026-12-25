@file:OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)

package cn.clupanel.panel.ui.feature.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ContentCopy
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.theme.MonoFont
import java.util.Locale

@Composable
fun UsernameSettingsCard(ui: SettingsUiState, vm: SettingsViewModel) {
    PanelCard {
        SectionHeader(
            title = "当前登录账号",
            subtitle = "使用当前用户自己的会话凭证修改登录用户名（后端禁止 viewer 写操作）",
        )
        Spacer(Modifier.height(10.dp))
        InfoRow("当前用户名", ui.meUsername.ifBlank { "-" })
        InfoRow(
            "当前角色",
            when (ui.meRole) {
                "admin" -> "管理员（admin）"
                "operator" -> "运维（operator）"
                "viewer" -> "只读（viewer）"
                else -> "-"
            },
        )
        if (ui.meRole != "viewer") {
            Spacer(Modifier.height(10.dp))
            ActionChip("修改用户名", onClick = { vm.openUsernameDialog() }, primary = true)
        }
    }
}

@Composable
fun TlsSettingsCard(ui: SettingsUiState, vm: SettingsViewModel) {
    PanelCard {
        SectionHeader(
            title = "面板 HTTPS / TLS",
            subtitle = "配置面板 TLS 证书（应用后立即生效并重启面板服务）",
            trailing = {
                when {
                    ui.tlsRestarting -> StatusBadge("重启中", BadgeTone.Warning)
                    ui.tlsStatus?.tls == true -> StatusBadge("HTTPS 已开启", BadgeTone.Success)
                    ui.tlsStatus != null -> StatusBadge("未开启 TLS", BadgeTone.Neutral)
                    else -> Unit
                }
            },
        )
        Spacer(Modifier.height(10.dp))
        ui.tlsLoadErr?.let {
            ErrorBanner(it)
            Spacer(Modifier.height(8.dp))
            ActionChip("重新加载 TLS 状态", onClick = { vm.loadTlsStatus() })
            Spacer(Modifier.height(8.dp))
        }
        val st = ui.tlsStatus
        if (st != null) {
            InfoRow("监听地址", st.listen.ifBlank { "-" })
            InfoRow("HTTPS 状态", if (st.tls) "已启用" else "未启用")
            if (st.cert_source.isNotBlank()) {
                InfoRow(
                    "证书来源",
                    when (st.cert_source) {
                        "builtin" -> "内置 CA 签发"
                        "ca" -> "自定义 CA 签发"
                        "acme" -> "Let's Encrypt（ACME）"
                        "upload" -> "手动上传证书"
                        else -> st.cert_source
                    },
                )
            }
            InfoRow(
                "CA 状态",
                when {
                    !st.has_ca -> "未保存 CA"
                    st.ca_source == "custom" -> "已保存自定义 CA"
                    else -> "已保存内置 CA"
                },
            )
            if (st.cert_subject.isNotBlank()) InfoRow("证书主题", st.cert_subject)
            if (st.cert_not_after.isNotBlank()) InfoRow("证书到期日", st.cert_not_after)
            st.acme_managed?.let { m ->
                InfoRow("ACME 托管证书", "${m.domain.ifBlank { "-" }}（${m.not_after} 到期，剩 ${m.days_left} 天，自动续期${if (m.auto_renew) "开" else "关"}）")
            }
        }

        if (ui.tlsRestarting) {
            Spacer(Modifier.height(10.dp))
            Surface(shape = RoundedCornerShape(10.dp), color = MaterialTheme.colorScheme.surfaceVariant) {
                Column(Modifier.fillMaxWidth().padding(12.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                        Spacer(Modifier.width(10.dp))
                        Text("面板重启等待中（每 3 秒尝试恢复连接）…", fontSize = 13.sp, fontWeight = FontWeight.Medium)
                    }
                    Spacer(Modifier.height(6.dp))
                    Text(
                        "已等待 ${ui.tlsRestartSeconds} 秒 / 最长约 60 秒。若新证书域名或 HTTPS 入口与原地址不同，原地址可能无法恢复。",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(8.dp))
                    ActionChip("刷新状态（停止自动轮询）", onClick = { vm.refreshTlsStatusManual() })
                }
            }
        } else if (ui.tlsRestartTimedOut) {
            Spacer(Modifier.height(10.dp))
            ErrorBanner("面板暂未在原地址自动恢复：如更换了证书域名或入口，请手动检查面板地址连接（若更换证书导致指纹变化，请在服务器管理中重置信任）")
            Spacer(Modifier.height(8.dp))
            ActionChip("刷新状态", onClick = { vm.refreshTlsStatusManual() }, primary = true)
        }

        if (ui.meRole != "viewer") {
            Spacer(Modifier.height(12.dp))
            Text("应用新的 HTTPS 证书", fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.height(8.dp))
            SegmentedTabs(
                options = listOf("内置证书", "自有 CA", "免费证书", "上传证书"),
                selectedIndex = SettingsViewModel.TLS_MODES.indexOf(ui.tlsMode).coerceAtLeast(0),
                onSelect = { idx -> vm.selectTlsMode(SettingsViewModel.TLS_MODES[idx]) },
            )
            Spacer(Modifier.height(10.dp))
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                when (ui.tlsMode) {
                    "builtin" -> {
                        Text(
                            "使用面板内置中间 CA 签发 HTTPS 证书（自动包含公网 IP SAN），可追加自定义 SAN。",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        TlsSanFields(ui, vm)
                    }
                    "ca" -> {
                        Text(
                            "ca 模式通过自定义中间 CA 签发给面板使用：需填写 CA 证书（ca_cert）与配套 CA 私钥（ca_key），并非叶子证书对；已保存 CA 时可留空复用。",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        LabeledField(
                            value = ui.tlsCaCert,
                            onValueChange = { vm.onTlsCaCertChange(it) },
                            label = "CA 证书 PEM（ca_cert）",
                            singleLine = false,
                            minLines = 4,
                            enabled = !ui.tlsBusy,
                            placeholder = "-----BEGIN CERTIFICATE-----\n...",
                        )
                        LabeledField(
                            value = ui.tlsCaKey,
                            onValueChange = { vm.onTlsCaKeyChange(it) },
                            label = "CA 私钥 PEM（ca_key）",
                            singleLine = false,
                            minLines = 4,
                            enabled = !ui.tlsBusy,
                            placeholder = "-----BEGIN PRIVATE KEY----- 或 RSA PRIVATE KEY",
                        )
                        TlsSanFields(ui, vm)
                    }
                    "acme" -> {
                        LabeledField(
                            value = ui.tlsAcmeDomain,
                            onValueChange = { vm.onTlsAcmeDomainChange(it) },
                            label = "签发域名或公网 IP（acme_domain）",
                            placeholder = "panel.example.com",
                            supportingText = "域名需已解析到本服务器，HTTP-01 验证要求 80 端口公网可达（IP 证书为短期证书并自动续期）",
                            enabled = !ui.tlsBusy,
                        )
                        LabeledField(
                            value = ui.tlsAcmeEmail,
                            onValueChange = { vm.onTlsAcmeEmailChange(it) },
                            label = "ACME 邮箱（acme_email，可选）",
                            placeholder = "留空默认 admin@域名；纯 IP 场景留空",
                            enabled = !ui.tlsBusy,
                        )
                        st?.acme_ip?.reason?.takeIf { it.isNotBlank() }?.let {
                            Text(it, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                    "upload" -> {
                        LabeledField(
                            value = ui.tlsCertPem,
                            onValueChange = { vm.onTlsCertPemChange(it) },
                            label = "叶子证书 PEM（cert_pem）",
                            singleLine = false,
                            minLines = 4,
                            enabled = !ui.tlsBusy,
                            placeholder = "-----BEGIN CERTIFICATE-----\n...",
                        )
                        LabeledField(
                            value = ui.tlsKeyPem,
                            onValueChange = { vm.onTlsKeyPemChange(it) },
                            label = "私钥 PEM（key_pem）",
                            singleLine = false,
                            minLines = 4,
                            enabled = !ui.tlsBusy,
                            placeholder = "-----BEGIN PRIVATE KEY----- 或 RSA PRIVATE KEY",
                        )
                    }
                }
            }
            ui.tlsErr?.let {
                Spacer(Modifier.height(8.dp))
                ErrorBanner(it)
            }
            Spacer(Modifier.height(12.dp))
            Button(
                onClick = { vm.requestTlsApply() },
                enabled = !ui.tlsBusy && !ui.tlsRestarting,
            ) {
                if (ui.tlsBusy) {
                    CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                    Spacer(Modifier.width(6.dp))
                }
                Text("应用 HTTPS 配置并重启")
            }
        }
    }
}

@Composable
private fun TlsSanFields(ui: SettingsUiState, vm: SettingsViewModel) {
    LabeledField(
        value = ui.tlsExtraIps,
        onValueChange = { vm.onTlsExtraIpsChange(it) },
        label = "额外 SAN IP（extra_ips，逗号分隔，可选）",
        placeholder = "1.2.3.4, 5.6.7.8",
        enabled = !ui.tlsBusy,
    )
    LabeledField(
        value = ui.tlsExtraDns,
        onValueChange = { vm.onTlsExtraDnsChange(it) },
        label = "额外 SAN 域名（extra_dns，逗号分隔，可选）",
        placeholder = "panel.example.com, ops.example.com",
        enabled = !ui.tlsBusy,
    )
}

private fun stageLabel(stage: String): String = when (stage) {
    "download" -> "下载升级包"
    "verify" -> "SHA256 校验"
    "backup" -> "备份当前二进制"
    "replace" -> "替换二进制"
    "restart" -> "重启面板"
    "done" -> "已完成"
    "error" -> "升级出错"
    else -> stage.ifBlank { "准备中" }
}

private fun humanBytes(n: Long): String = when {
    n < 0 -> "-"
    n < 1024 -> "$n B"
    n < 1024 * 1024 -> String.format(Locale.US, "%.1f KB", n / 1024.0)
    else -> String.format(Locale.US, "%.1f MB", n / (1024.0 * 1024.0))
}

@Composable
fun UpgradeSettingsCard(ui: SettingsUiState, vm: SettingsViewModel) {
    PanelCard {
        SectionHeader(
            title = "面板版本升级",
            subtitle = "在线检查 CNB Release 清单并自升级面板服务端二进制（非本 APP 安装包）",
        )
        Spacer(Modifier.height(10.dp))
        val curVer = ui.panelInfo?.version.orEmpty().let { if (it.isBlank()) "-" else if (it.startsWith("v")) it else "v$it" }
        InfoRow("当前面板版本", curVer)
        ui.upgradeErr?.let {
            Spacer(Modifier.height(8.dp))
            ErrorBanner(it)
        }
        val chk = ui.upgradeCheck
        if (chk != null) {
            Spacer(Modifier.height(8.dp))
            if (!chk.reachable) {
                ErrorBanner(chk.err.ifBlank { "升级清单不可达" })
            } else {
                InfoRow("远端最新版本", chk.remote.ifBlank { "-" })
                if (chk.arch.isNotBlank()) InfoRow("目标架构", chk.arch)
                Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                    Text("校验和状态", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Spacer(Modifier.weight(1f))
                    if (chk.sha256.isNotBlank()) StatusBadge("SHA256 已就绪", BadgeTone.Success)
                    else StatusBadge("缺少 SHA256（禁止升级）", BadgeTone.Danger)
                }
                if (chk.has_update) {
                    Spacer(Modifier.height(6.dp))
                    Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                        Text("更新状态", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Spacer(Modifier.weight(1f))
                        StatusBadge("发现新版本", BadgeTone.Success)
                    }
                }
                if (chk.notes.isNotBlank()) {
                    Spacer(Modifier.height(8.dp))
                    Surface(shape = RoundedCornerShape(10.dp), color = MaterialTheme.colorScheme.surfaceVariant) {
                        Column(Modifier.fillMaxWidth().padding(10.dp)) {
                            Text("更新说明", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                            Spacer(Modifier.height(4.dp))
                            Text(chk.notes, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        }

        val prog = ui.upgradeProgress
        if (prog != null && (prog.running || prog.stage.isNotBlank()) && ui.upgradeCheck != null) {
            Spacer(Modifier.height(10.dp))
            val ratio = if (prog.percent >= 0) (prog.percent / 100f).coerceIn(0f, 1f) else 0f
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(stageLabel(prog.stage), fontSize = 13.sp, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
                Text(
                    if (prog.percent >= 0) "${prog.percent.coerceIn(0, 100)}%" else humanBytes(prog.downloaded),
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Spacer(Modifier.height(4.dp))
            if (prog.percent >= 0) {
                LinearProgressIndicator(progress = { ratio }, modifier = Modifier.fillMaxWidth().height(5.dp))
            } else {
                LinearProgressIndicator(modifier = Modifier.fillMaxWidth().height(5.dp))
            }
            if (prog.message.isNotBlank() || prog.total > 0) {
                Spacer(Modifier.height(4.dp))
                Text(
                    buildString {
                        append(prog.message.ifBlank { "正在处理…" })
                        if (prog.total > 0) append("（${humanBytes(prog.downloaded)} / ${humanBytes(prog.total)}）")
                    },
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }

        if (ui.upgradeRestarting) {
            Spacer(Modifier.height(10.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                Spacer(Modifier.width(8.dp))
                Text("升级二进制已替换，正在等待面板重启恢复…（${ui.upgradeRestartSeconds}s）", fontSize = 12.sp)
            }
            Spacer(Modifier.height(6.dp))
            ActionChip("刷新面板信息", onClick = { vm.refreshAfterUpgradeRestart() })
        } else if (ui.upgradeRestartTimedOut) {
            Spacer(Modifier.height(10.dp))
            ErrorBanner("面板重启后暂未在原地址恢复连接，请稍后手动检查连接并刷新版本。")
            Spacer(Modifier.height(6.dp))
            ActionChip("刷新面板信息", onClick = { vm.refreshAfterUpgradeRestart() }, primary = true)
        }

        if (ui.meRole != "viewer") {
            Spacer(Modifier.height(12.dp))
            FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(
                    onClick = { vm.checkUpgrade() },
                    enabled = !ui.upgradeCheckBusy && !ui.upgradePolling && !ui.upgradeRestarting,
                ) {
                    if (ui.upgradeCheckBusy) {
                        CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp)
                        Spacer(Modifier.width(6.dp))
                    }
                    Text("检查面板更新")
                }
                if (chk?.has_update == true) {
                    Button(
                        onClick = { vm.requestUpgradeApply() },
                        enabled = !ui.upgradeCheckBusy && !ui.upgradePolling && !ui.upgradeRestarting,
                    ) {
                        val remote = chk.remote.ifBlank { "" }
                        Text("立即升级到 ${if (remote.startsWith("v")) remote else "v$remote"}")
                    }
                }
            }
        }
    }
}

@Composable
fun BackupRestoreCard(
    ui: SettingsUiState,
    vm: SettingsViewModel,
    onExportBackup: () -> Unit,
    onPickRestoreFile: () -> Unit,
) {
    PanelCard {
        SectionHeader(
            title = "面板数据备份 / 恢复 / 回滚",
            subtitle = "导出数据库快照、配置文件与托管证书（仅管理员可用）",
        )
        Spacer(Modifier.height(10.dp))
        ui.backupErr?.let {
            ErrorBanner(it)
            Spacer(Modifier.height(8.dp))
        }
        Button(onClick = onExportBackup, enabled = !ui.backupBusy) {
            if (ui.backupBusy) {
                CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                Spacer(Modifier.width(6.dp))
            }
            Text(if (ui.backupBusy) "正在打包并导出…" else "导出面板完整备份 (.zip)")
        }

        Spacer(Modifier.height(16.dp))
        Text("从备份包恢复（高危）", fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
        Text("勾选恢复项后选择本地备份 zip 包（后端请求体上限 64MiB，单包请控制在 63MB 内）。", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(6.dp))
        Column {
            RestoreCheckRow("数据库（panel.db）", ui.restoreItemDb, !ui.restoreBusy) { vm.toggleRestoreItem("db") }
            RestoreCheckRow("配置文件（config.yaml）", ui.restoreItemConfig, !ui.restoreBusy) { vm.toggleRestoreItem("config") }
            RestoreCheckRow("托管证书（certs-managed）", ui.restoreItemCerts, !ui.restoreBusy) { vm.toggleRestoreItem("certs") }
        }
        ui.restoreErr?.let {
            Spacer(Modifier.height(8.dp))
            ErrorBanner(it)
        }
        Spacer(Modifier.height(10.dp))
        val hasItem = ui.restoreItemDb || ui.restoreItemConfig || ui.restoreItemCerts
        FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedButton(
                onClick = onPickRestoreFile,
                enabled = hasItem && !ui.restoreBusy && !ui.restorePolling,
            ) {
                if (ui.restoreBusy) {
                    CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp)
                    Spacer(Modifier.width(6.dp))
                }
                Text("选择备份包并恢复")
            }
            val st = ui.tlsStatus
            val canRollback = (st?.rollback_available == true || st?.rollback_points?.isNotEmpty() == true) &&
                !ui.rollbackBusy && !ui.restoreBusy && !ui.restorePolling
            OutlinedButton(onClick = { vm.requestRollback() }, enabled = canRollback) {
                if (ui.rollbackBusy) {
                    CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp)
                    Spacer(Modifier.width(6.dp))
                }
                Text("用最近回滚点回滚", color = if (canRollback) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        val points = ui.tlsStatus?.rollback_points.orEmpty()
        if (points.isNotEmpty()) {
            Spacer(Modifier.height(6.dp))
            Text("可用回滚点：${points.size} 个，最近 ${points.first().time}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }

        if (ui.restoreTask.isNotBlank()) {
            Spacer(Modifier.height(10.dp))
            Surface(shape = RoundedCornerShape(10.dp), color = MaterialTheme.colorScheme.surfaceVariant) {
                Column(Modifier.fillMaxWidth().padding(12.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        if (ui.restorePolling || ui.restoreConnLost) {
                            CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                            Spacer(Modifier.width(8.dp))
                        }
                        Text("恢复任务 ${ui.restoreTask}", fontSize = 13.sp, fontWeight = FontWeight.Medium)
                    }
                    Spacer(Modifier.height(6.dp))
                    Text("状态：${ui.restoreStatus.ifBlank { "-" }}　阶段：${ui.restorePhase.ifBlank { "-" }}", fontSize = 12.sp)
                    if (ui.restoreConnLost) {
                        Spacer(Modifier.height(6.dp))
                        Text("连接暂时中断：面板可能正在停止服务并替换数据后重启，稍后请手动刷新确认。", fontSize = 12.sp, color = MaterialTheme.colorScheme.primary)
                    }
                    if (ui.restoreManual) {
                        Spacer(Modifier.height(6.dp))
                        Text("任务标记为需要人工介入（manual），请登录服务器核对 data/restore-tasks 状态。", fontSize = 12.sp, color = MaterialTheme.colorScheme.error)
                    }
                    Spacer(Modifier.height(6.dp))
                    ActionChip("手动刷新恢复状态", onClick = { vm.refreshRestoreStatus() })
                }
            }
        }
    }
}

@Composable
private fun RestoreCheckRow(label: String, checked: Boolean, enabled: Boolean, onToggle: () -> Unit) {
    Row(
        modifier = Modifier.fillMaxWidth().clickable(enabled = enabled, onClick = onToggle),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Checkbox(checked = checked, onCheckedChange = { onToggle() }, enabled = enabled)
        Text(label, fontSize = 13.sp)
    }
}

@Composable
fun SessionPolicyCard(ui: SettingsUiState, vm: SettingsViewModel) {
    PanelCard {
        SectionHeader(
            title = "会话自动踢出策略",
            subtitle = "超过指定分钟数不在线或未重新登录时自动注销会话（仅管理员可修改）",
        )
        Spacer(Modifier.height(10.dp))
        ui.sessionPolicyErr?.let {
            ErrorBanner(it)
            Spacer(Modifier.height(8.dp))
        }
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            LabeledField(
                value = ui.sessionOfflineMinutes,
                onValueChange = { vm.onSessionOfflineChange(it) },
                label = "不在线超时分钟数（offline_minutes）",
                keyboardType = KeyboardType.Number,
                supportingText = "0 表示不启用；非 0 取值范围为 10~2880 分钟",
                enabled = !ui.sessionPolicyBusy,
            )
            LabeledField(
                value = ui.sessionNotLoginMinutes,
                onValueChange = { vm.onSessionNotLoginChange(it) },
                label = "不登录超时分钟数（not_login_minutes）",
                keyboardType = KeyboardType.Number,
                supportingText = "0 表示不启用；非 0 取值范围为 10~2880 分钟",
                enabled = !ui.sessionPolicyBusy,
            )
        }
        Spacer(Modifier.height(10.dp))
        Button(onClick = { vm.saveSessionPolicy() }, enabled = !ui.sessionPolicyBusy) {
            if (ui.sessionPolicyBusy) {
                CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                Spacer(Modifier.width(6.dp))
            }
            Text("保存会话策略")
        }
    }
}

@Composable
fun ApiTokenSettingsCard(ui: SettingsUiState, vm: SettingsViewModel) {
    val clipboard = LocalClipboardManager.current
    PanelCard {
        SectionHeader(
            title = "开放 API Token（REST 接口调用）",
            subtitle = "供外部脚本 / 自动化携带 Authorization: Bearer 调用面板 REST API（wap_ 前缀，与 MCP Token 相互独立）",
            trailing = {
                if (ui.apiTokenLoaded) {
                    if (ui.apiTokenEnabled) StatusBadge("已启用", BadgeTone.Success) else StatusBadge("未启用", BadgeTone.Neutral)
                }
            },
        )
        Spacer(Modifier.height(10.dp))
        when {
            ui.apiTokenLoading && !ui.apiTokenLoaded -> {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                    Spacer(Modifier.width(8.dp))
                    Text("正在读取开放 API Token 状态…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            !ui.apiTokenLoaded || ui.apiTokenLoadErr != null -> {
                ErrorBanner(ui.apiTokenLoadErr ?: "开放 API Token 状态读取失败（需要管理员权限）")
                Spacer(Modifier.height(8.dp))
                ActionChip("重试加载状态", onClick = { vm.loadApiToken() })
            }
            else -> {
                ui.apiTokenErr?.let {
                    ErrorBanner(it)
                    Spacer(Modifier.height(8.dp))
                }
                if (ui.apiTokenPlain.isNotBlank()) {
                    val shown = if (ui.apiTokenShown) ui.apiTokenPlain else ui.apiTokenPlain.take(12) + "••••••••••••"
                    Surface(shape = RoundedCornerShape(10.dp), color = MaterialTheme.colorScheme.surfaceVariant) {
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
                            IconButton(onClick = { vm.toggleApiTokenShown() }) {
                                Icon(
                                    if (ui.apiTokenShown) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                    contentDescription = if (ui.apiTokenShown) "隐藏 Token" else "显示 Token",
                                    modifier = Modifier.size(20.dp),
                                )
                            }
                            IconButton(onClick = {
                                clipboard.setText(AnnotatedString(ui.apiTokenPlain))
                                vm.onApiTokenCopied()
                            }) {
                                Icon(Icons.Outlined.ContentCopy, contentDescription = "复制 Token", modifier = Modifier.size(19.dp))
                            }
                        }
                    }
                    Spacer(Modifier.height(4.dp))
                    Text(
                        if (!ui.apiTokenHashed) "当前显示的是刚签发的明文 Token，请立即复制保存；离开或刷新后将只显示哈希占位。"
                        else "当前 Token 采用哈希存储，明文不可从服务端再次读取。",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(8.dp))
                } else if (ui.apiTokenEnabled) {
                    Text(
                        "Token 已启用（hashed=true，服务端只保存 SHA-256 哈希，明文不可回显；忘记明文请重新生成）。",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.height(8.dp))
                }

                SegmentedTabs(
                    options = listOf("全部权限 (full)", "自定义权限 (custom)"),
                    selectedIndex = if (ui.apiTokenMode == "custom") 1 else 0,
                    onSelect = { idx -> vm.onApiTokenModeChange(if (idx == 1) "custom" else "full") },
                )
                if (ui.apiTokenMode == "custom") {
                    Spacer(Modifier.height(8.dp))
                    FlowRow(
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                        verticalArrangement = Arrangement.spacedBy(2.dp),
                    ) {
                        ui.apiTokenScopesKnown.forEach { sc ->
                            FilterChip(
                                selected = sc in ui.apiTokenScopes,
                                onClick = { vm.toggleApiTokenScope(sc) },
                                label = { Text(sc, fontSize = 12.sp) },
                            )
                        }
                    }
                }
                Spacer(Modifier.height(6.dp))
                Row(
                    modifier = Modifier.fillMaxWidth().clickable { vm.onApiTokenReadonlyChange(!ui.apiTokenReadonly) },
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Checkbox(checked = ui.apiTokenReadonly, onCheckedChange = { vm.onApiTokenReadonlyChange(it) })
                    Column {
                        Text("只读 Token（readonly）", fontSize = 13.sp)
                        Text("仅允许读取请求，禁止写操作与交互式终端执行", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                Spacer(Modifier.height(10.dp))
                FlowRow(horizontalArrangement = Arrangement.spacedBy(10.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Button(onClick = { vm.requestApiTokenGenerate() }, enabled = !ui.apiTokenBusy) {
                        if (ui.apiTokenBusy) {
                            CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                            Spacer(Modifier.width(6.dp))
                        }
                        Text(if (ui.apiTokenEnabled) "重新生成 Token" else "生成开放 API Token")
                    }
                    if (ui.apiTokenEnabled) {
                        OutlinedButton(onClick = { vm.saveApiTokenPerm() }, enabled = !ui.apiTokenBusy) {
                            Text("保存权限（不换 Token）")
                        }
                        OutlinedButton(onClick = { vm.requestApiTokenDisable() }, enabled = !ui.apiTokenBusy) {
                            Text("禁用", color = MaterialTheme.colorScheme.error)
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun AppConfigSettingsCard(ui: SettingsUiState, vm: SettingsViewModel) {
    PanelCard {
        SectionHeader(
            title = "APP 分发与自更新源",
            subtitle = if (ui.meRole == "admin") "配置 APP 对外访问地址、APK 分发地址与自更新元数据（仅管理员可写）" else "只读展示（仅管理员可修改）",
        )
        Spacer(Modifier.height(10.dp))
        if (ui.meRole == "admin") {
            ui.appConfigErr?.let {
                ErrorBanner(it)
                Spacer(Modifier.height(8.dp))
            }
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                LabeledField(
                    value = ui.appPublicUrl,
                    onValueChange = { vm.onAppPublicUrlChange(it) },
                    label = "对外访问地址（public_url）",
                    placeholder = "https://panel.example.com",
                    supportingText = "非空时需以 http:// 或 https:// 开头",
                    enabled = !ui.appConfigBusy,
                )
                LabeledField(
                    value = ui.appApkUrl,
                    onValueChange = { vm.onAppApkUrlChange(it) },
                    label = "APK 下载地址（apk_url）",
                    placeholder = "https://example.com/clupanel.apk",
                    supportingText = "非空时需以 http:// 或 https:// 开头",
                    enabled = !ui.appConfigBusy,
                )
                LabeledField(
                    value = ui.appLatestVersion,
                    onValueChange = { vm.onAppLatestVersionChange(it) },
                    label = "最新版本号（latest_version）",
                    placeholder = "1.4.0",
                    enabled = !ui.appConfigBusy,
                )
                LabeledField(
                    value = ui.appSha256,
                    onValueChange = { vm.onAppSha256Change(it) },
                    label = "APK SHA256（sha256）",
                    enabled = !ui.appConfigBusy,
                )
                LabeledField(
                    value = ui.appReleaseNotes,
                    onValueChange = { vm.onAppReleaseNotesChange(it) },
                    label = "更新说明（release_notes）",
                    singleLine = false,
                    minLines = 2,
                    enabled = !ui.appConfigBusy,
                )
            }
            Spacer(Modifier.height(10.dp))
            Button(onClick = { vm.saveAppConfig() }, enabled = !ui.appConfigBusy) {
                if (ui.appConfigBusy) {
                    CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                    Spacer(Modifier.width(6.dp))
                }
                Text("保存 APP 分发配置")
            }
        } else {
            InfoRow("对外访问地址", ui.appPublicUrl.ifBlank { "-" })
            InfoRow("APK 下载地址", ui.appApkUrl.ifBlank { "-" })
            InfoRow("最新版本号", ui.appLatestVersion.ifBlank { "-" })
            InfoRow("APK SHA256", ui.appSha256.ifBlank { "-" })
            if (ui.appReleaseNotes.isNotBlank()) {
                Spacer(Modifier.height(6.dp))
                Text("更新说明", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(ui.appReleaseNotes, fontSize = 13.sp)
            }
            ui.appConfigErr?.let {
                Spacer(Modifier.height(8.dp))
                ErrorBanner(it)
                Spacer(Modifier.height(6.dp))
                ActionChip("重新加载", onClick = { vm.loadAppConfig() })
            }
        }
    }
}

@Composable
fun SettingsOpsDialogs(ui: SettingsUiState, vm: SettingsViewModel) {
    val context = androidx.compose.ui.platform.LocalContext.current
    if (ui.usernameDialogOpen) {
        val ok = SettingsViewModel.USERNAME_RE.matches(ui.usernameInput.trim()) && !ui.usernameBusy
        FormDialog(
            title = "修改当前用户名",
            onDismiss = { vm.dismissUsernameDialog() },
            onConfirm = { vm.submitUsernameChange() },
            confirmText = "确认修改",
            confirmEnabled = ok,
            busy = ui.usernameBusy,
            errorText = ui.usernameErr,
        ) {
            LabeledField(
                value = ui.usernameInput,
                onValueChange = { vm.onUsernameInput(it) },
                label = "新用户名",
                placeholder = "3~64 位字母、数字、_ 或 -",
                supportingText = "仅允许字母、数字、下划线与短横线，长度 3~64 位",
                enabled = !ui.usernameBusy,
            )
        }
    }

    if (ui.confirmTlsApply) {
        ConfirmDialog(
            title = "应用 HTTPS 配置并重启面板",
            message = "应用后 HTTPS 配置立即生效，面板服务将重启，期间 10~30 秒无法访问，请确认域名解析已指向本服务器（ACME 模式需 80/443 公网可达）。\n\n当前模式：${ui.tlsMode}\n确认应用？",
            confirmText = "确认应用",
            danger = true,
            onConfirm = { vm.confirmTlsApply() },
            onDismiss = { vm.dismissTlsApply() },
        )
    }

    if (ui.confirmUpgradeApply) {
        val chk = ui.upgradeCheck
        ConfirmDialog(
            title = "确认升级面板到 ${chk?.remote.orEmpty()}",
            message = "确认后服务端将自动下载升级包（HTTPS 校验 SHA256）、备份当前二进制、原子替换并重启面板服务，重启期间面板短暂无法访问。\n\n目标版本：${chk?.remote.orEmpty()}\nSHA256：${chk?.sha256.orEmpty().take(24)}…\n确认升级？",
            confirmText = "开始升级",
            danger = true,
            onConfirm = { vm.confirmUpgradeApply() },
            onDismiss = { vm.dismissUpgradeApply() },
        )
    }

    val restoreUri = ui.confirmRestoreUri
    if (restoreUri != null) {
        val itemsLabel = buildList {
            if (ui.restoreItemDb) add("数据库")
            if (ui.restoreItemConfig) add("配置")
            if (ui.restoreItemCerts) add("证书")
        }.joinToString("、")
        ConfirmDialog(
            title = "确认执行面板数据恢复",
            message = "备份包：${ui.restoreFileName}\n恢复项：$itemsLabel\n\n将用备份覆盖数据库/配置/证书，恢复过程中面板会停止并重启，期间无法访问。恢复前系统会自动留存最近回滚点。确认继续？",
            confirmText = "确认恢复",
            danger = true,
            onConfirm = { vm.confirmRestore(context) },
            onDismiss = { vm.dismissRestoreConfirm() },
        )
    }

    if (ui.confirmRollback) {
        ConfirmDialog(
            title = "确认回滚到最近备份点",
            message = "将使用服务器上最近一次的自动回滚点覆盖当前数据，面板服务会停止并重启，期间无法访问。确认执行回滚？",
            confirmText = "确认回滚",
            danger = true,
            onConfirm = { vm.confirmRollback() },
            onDismiss = { vm.dismissRollback() },
        )
    }

    if (ui.confirmApiTokenRegen) {
        ConfirmDialog(
            title = "重新生成开放 API Token",
            message = "重新生成后旧开放 API Token 将立即失效，所有使用旧 Token 的外部脚本与自动化任务需更新为新 Token。权限范围将按当前表单配置签发。确认重新生成？",
            confirmText = "确认重新生成",
            danger = true,
            onConfirm = { vm.confirmApiTokenRegen() },
            onDismiss = { vm.dismissApiTokenRegen() },
        )
    }

    if (ui.confirmApiTokenDisable) {
        ConfirmDialog(
            title = "禁用开放 API Token",
            message = "禁用后开放 API Token 将立即失效，使用它调用面板 REST API 的外部脚本将全部被拒绝（不影响 MCP Token）。确认禁用？",
            confirmText = "确认禁用",
            danger = true,
            onConfirm = { vm.confirmApiTokenDisable() },
            onDismiss = { vm.dismissApiTokenDisable() },
        )
    }
}
