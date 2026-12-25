package cn.clupanel.panel.ui.feature.ssh

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import cn.clupanel.panel.data.api.SshHost
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme

@Composable
internal fun LocalSshTab(
    ui: SshManageUiState,
    vm: SshManageViewModel,
    serverHost: String,
    modifier: Modifier = Modifier,
) {
    val clipboard = LocalClipboardManager.current
    val st = ui.status
    val ci = ui.configInfo
    val keys = st?.auth_keys.orEmpty()
    var confirmDisablePwd by remember { mutableStateOf(false) }
    var confirmDeployKey by remember { mutableStateOf(false) }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item(key = "local-status-card") {
            PanelCard {
                SectionHeader(
                    title = "本机 SSH 服务",
                    subtitle = "面板所在服务器的 sshd 状态",
                    trailing = {
                        StatusBadge(
                            text = if (st?.running == true) "运行中" else "未运行",
                            tone = if (st?.running == true) BadgeTone.Success else BadgeTone.Neutral,
                        )
                    },
                )
                Spacer(Modifier.size(10.dp))
                if (ui.localError != null) {
                    ErrorBanner(ui.localError)
                    Spacer(Modifier.size(6.dp))
                    Text(
                        if (ui.localError.contains("Linux")) "本机 SSH 服务管理仅支持 Linux；仍可切换到「连接主机」管理远程主机收藏。"
                        else "无法读取本机 SSH 状态，可下拉刷新重试；若「连接主机」可用则仅本机管理受限。",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    Spacer(Modifier.size(10.dp))
                }
                if (st == null) {
                    if (ui.loading) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                            Spacer(Modifier.width(8.dp))
                            Text("正在读取本机 SSH 状态…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    } else {
                        Text("暂无本机 SSH 状态数据", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                } else {
                    InfoRow("服务名称", st.service_name.ifBlank { "-" })
                    Spacer(Modifier.size(6.dp))
                    InfoRow("监听端口", st.port.toString())
                    Spacer(Modifier.size(6.dp))
                    InfoRow("当前运行用户", st.current_user.ifBlank { "-" })
                    Spacer(Modifier.size(6.dp))
                    InfoRow("配置文件", st.config_path.ifBlank { "/etc/ssh/sshd_config" })
                    Spacer(Modifier.size(8.dp))
                    Row(
                        modifier = Modifier.horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        StatusBadge(
                            text = if (st.password_auth) "密码登录 开" else "密码登录 关",
                            tone = if (st.password_auth) BadgeTone.Success else BadgeTone.Warning,
                        )
                        StatusBadge(
                            text = if (st.pubkey_auth) "密钥登录 开" else "密钥登录 关",
                            tone = if (st.pubkey_auth) BadgeTone.Success else BadgeTone.Warning,
                        )
                        StatusBadge(
                            text = "Root: ${st.permit_root_login.ifBlank { "-" }}",
                            tone = when (st.permit_root_login.lowercase()) {
                                "yes" -> BadgeTone.Warning
                                "no" -> BadgeTone.Neutral
                                else -> BadgeTone.Info
                            },
                        )
                    }
                }

                Spacer(Modifier.size(12.dp))
                SectionHeader(
                    title = "连接地址",
                    subtitle = "点击命令一键复制 ssh 登录命令",
                    trailing = {
                        ActionChip(
                            text = if (ui.configInfoLoading) "探测中" else "探测公网",
                            onClick = { vm.refreshConfigInfo() },
                            enabled = !ui.configInfoLoading && st != null,
                        )
                    },
                )
                Spacer(Modifier.size(6.dp))
                if (ui.configInfoError != null && ci == null) {
                    Text("地址探测失败：${ui.configInfoError}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Spacer(Modifier.size(4.dp))
                }
                val connList = buildList {
                    val port = ci?.port ?: st?.port ?: 22
                    val user = (ci?.username ?: st?.current_user).orEmpty().ifBlank { "root" }
                    if (ci != null && ci.addresses.isNotEmpty()) {
                        ci.addresses.forEach { a ->
                            val kindLabel = when (a.kind) {
                                "public" -> "公网"
                                "private" -> "内网"
                                "ipv6" -> "IPv6"
                                else -> a.kind.ifBlank { "地址" }
                            }
                            add(Triple(kindLabel, a.ip, Triple(sshCommandText(user, a.ip, port), a.note, hostPortText(a.ip, port))))
                        }
                    } else {
                        val fallbackHost = serverHost.removePrefix("https://").removePrefix("http://").substringBefore("/").substringBefore(":")
                        if (fallbackHost.isNotBlank()) {
                            add(Triple("面板地址", fallbackHost, Triple(sshCommandText(user, fallbackHost, port), "未获取到地址列表，暂按面板地址生成", hostPortText(fallbackHost, port))))
                        }
                    }
                }
                if (connList.isEmpty()) {
                    Text("暂无可用连接地址", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        connList.forEachIndexed { _, item ->
                            val kind = item.first
                            val cmd = item.third.first
                            val note = item.third.second
                            Surface(
                                onClick = {
                                    clipboard.setText(AnnotatedString(cmd))
                                    vm.copied("已复制连接命令：$cmd")
                                },
                                shape = RoundedCornerShape(8.dp),
                                color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f),
                            ) {
                                Row(Modifier.fillMaxWidth().padding(horizontal = 10.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                                    Column(Modifier.weight(1f)) {
                                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                            StatusBadge(kind, tone = BadgeTone.Neutral)
                                            Text(item.third.third, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                        }
                                        Text(cmd, fontSize = 13.sp, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Medium)
                                        if (note.isNotBlank()) Text(note, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                    Spacer(Modifier.width(8.dp))
                                    Text("复制", fontSize = 12.sp, color = MaterialTheme.colorScheme.primary)
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "password-auth-card") {
            PanelCard {
                SectionHeader(
                    title = "密码登录开关",
                    subtitle = "控制 sshd 的 PasswordAuthentication",
                    trailing = {
                        StatusBadge(
                            text = if (st?.password_auth == true) "已开启" else "已关闭",
                            tone = if (st?.password_auth == true) BadgeTone.Success else BadgeTone.Warning,
                        )
                    },
                )
                Spacer(Modifier.size(8.dp))
                Text(
                    "后端防自锁保护：关闭密码登录前会校验已部署可用公钥且公钥认证已开启；配置修改经 sshd -t 校验失败会自动回滚。",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    lineHeight = 17.sp,
                )
                if (st != null && st.password_auth && !st.pubkey_auth) {
                    Spacer(Modifier.size(6.dp))
                    Text("当前公钥认证（PubkeyAuthentication）未开启，请先通过下方密钥部署开启密钥登录。", fontSize = 12.sp, color = CluTheme.semantic.warning)
                }
                Spacer(Modifier.size(10.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    val enabledNow = st?.password_auth == true
                    ActionChip(
                        text = if (enabledNow) "关闭密码登录" else "开启密码登录",
                        primary = !enabledNow,
                        danger = enabledNow,
                        busy = ui.pwdAuthBusy,
                        enabled = st != null && !ui.pwdAuthBusy,
                        onClick = {
                            if (enabledNow) confirmDisablePwd = true else vm.setPasswordAuth(true)
                        },
                    )
                }
            }
        }

        item(key = "auth-keys-card") {
            PanelCard {
                SectionHeader(
                    title = "已授权公钥",
                    subtitle = "${st?.home_dir?.ifBlank { "~" } ?: "~"}/.ssh/authorized_keys · ${keys.size} 条",
                )
                Spacer(Modifier.size(8.dp))
                if (keys.isEmpty()) {
                    Text("暂无已授权公钥，可在下方生成并部署密钥。", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        keys.forEachIndexed { _, k ->
                            Surface(shape = RoundedCornerShape(8.dp), color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f)) {
                                Column(Modifier.fillMaxWidth().padding(10.dp)) {
                                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                                        StatusBadge(k.type.ifBlank { "ssh-key" }, tone = BadgeTone.Info)
                                        if (k.comment.isNotBlank()) {
                                            Text(k.comment, fontSize = 12.sp, fontWeight = FontWeight.Medium, maxLines = 1)
                                        }
                                    }
                                    Spacer(Modifier.size(4.dp))
                                    Text(k.fingerprint.ifBlank { "-" }, fontSize = 11.sp, fontFamily = FontFamily.Monospace, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "keygen-card") {
            PanelCard {
                SectionHeader(
                    title = "生成并部署密钥",
                    subtitle = "生成 OpenSSH 密钥对（私钥不落库、仅本次返回）",
                )
                Spacer(Modifier.size(8.dp))
                SegmentedTabs(
                    options = listOf("ed25519（推荐）", "rsa"),
                    selectedIndex = if (ui.keyType == "rsa") 1 else 0,
                    onSelect = { idx -> vm.setKeyType(if (idx == 1) "rsa" else "ed25519") },
                )
                Spacer(Modifier.size(8.dp))
                LabeledField(
                    value = ui.keyComment,
                    onValueChange = { vm.setKeyComment(it) },
                    label = "密钥备注 comment（可选）",
                    placeholder = "如 my-laptop",
                    supportingText = "仅允许字母数字与 @ . _ -（最长 64 位）",
                    enabled = !ui.keygenBusy,
                )
                Spacer(Modifier.size(8.dp))
                ActionChip(
                    text = "生成密钥对",
                    primary = true,
                    busy = ui.keygenBusy,
                    enabled = !ui.keygenBusy && !ui.enableKeyBusy,
                    onClick = { vm.generateKey() },
                )
                ui.keygenError?.let {
                    Spacer(Modifier.size(8.dp))
                    ErrorBanner(it)
                }

                ui.generatedKey?.let { g ->
                    Spacer(Modifier.size(12.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                        StatusBadge("类型 ${g.key_type.ifBlank { ui.keyType }}", tone = BadgeTone.Info)
                        if (ui.keyDeployed) StatusBadge("已部署", tone = BadgeTone.Success)
                    }
                    Spacer(Modifier.size(4.dp))
                    Text("指纹：${g.fingerprint.ifBlank { "-" }}", fontSize = 11.sp, fontFamily = FontFamily.Monospace, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Spacer(Modifier.size(8.dp))
                    Text("公钥（public_key）", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                    Spacer(Modifier.size(4.dp))
                    CodeBlock(text = g.public_key, maxHeight = 120.dp)

                    Spacer(Modifier.size(10.dp))
                    Surface(shape = RoundedCornerShape(8.dp), color = CluTheme.semantic.warningSoft) {
                        Text(
                            "私钥仅显示这一次，请立即复制保存到本机或密码管理器。清除或离开页面后将无法再次获取。",
                            fontSize = 12.sp,
                            fontWeight = FontWeight.Medium,
                            color = CluTheme.semantic.warning,
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
                        )
                    }
                    Spacer(Modifier.size(8.dp))
                    Text("私钥（private_key）", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                    Spacer(Modifier.size(4.dp))
                    CodeBlock(text = g.private_key, maxHeight = 200.dp)
                    Spacer(Modifier.size(8.dp))
                    Row(
                        modifier = Modifier.horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        ActionChip(
                            text = "复制私钥",
                            primary = true,
                            enabled = !ui.enableKeyBusy,
                            onClick = {
                                clipboard.setText(AnnotatedString(g.private_key))
                                vm.copied("已复制私钥，请妥善保存")
                            },
                        )
                        ActionChip(
                            text = "清除私钥显示",
                            danger = true,
                            enabled = !ui.enableKeyBusy,
                            onClick = { vm.clearGeneratedKey() },
                        )
                    }

                    Spacer(Modifier.size(8.dp))
                    LabeledField(
                        value = ui.deployPassphrase,
                        onValueChange = { vm.setDeployPassphrase(it) },
                        label = "私钥口令 passphrase（可选）",
                        supportingText = "新生成的密钥默认无口令，留空即可；若私钥带加密口令可在此填写",
                        isPassword = true,
                        enabled = !ui.enableKeyBusy,
                    )
                    Spacer(Modifier.size(8.dp))
                    Text(
                        "部署目标：面板运行用户「${st?.current_user?.ifBlank { "当前系统用户" } ?: "当前系统用户"}」的家目录 ~/.ssh/authorized_keys（不支持指定其它系统用户），部署后会自动确保 PubkeyAuthentication 开启并重载 sshd。",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        lineHeight = 16.sp,
                    )
                    Spacer(Modifier.size(8.dp))
                    ActionChip(
                        text = "部署到服务器以启用密钥登录",
                        primary = true,
                        busy = ui.enableKeyBusy,
                        enabled = !ui.keygenBusy && !ui.enableKeyBusy && g.private_key.isNotBlank(),
                        onClick = { confirmDeployKey = true },
                    )
                    ui.deployError?.let {
                        Spacer(Modifier.size(8.dp))
                        ErrorBanner(it)
                    }
                    if (ui.keyDeployed) {
                        Spacer(Modifier.size(8.dp))
                        Surface(shape = RoundedCornerShape(8.dp), color = CluTheme.semantic.successSoft) {
                            Text(
                                "密钥已部署成功。请先用私钥验证能正常 SSH 登录后，再前往上方关闭密码登录。",
                                fontSize = 12.sp,
                                color = CluTheme.semantic.success,
                                modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
                            )
                        }
                    }
                }
            }
        }

        item(key = "change-password-card") {
            PanelCard {
                SectionHeader(title = "修改本机登录密码", subtitle = "通过系统 chpasswd 修改指定 Linux 用户密码")
                Spacer(Modifier.size(8.dp))
                Text(
                    "修改立即生效，会影响该用户的 SSH 密码登录及系统认证。若已开启密钥登录，修改密码不影响密钥认证。",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(Modifier.size(10.dp))
                ActionChip(
                    text = "修改本机登录密码",
                    danger = true,
                    enabled = st != null && !ui.passwordBusy,
                    onClick = { vm.openPasswordDialog() },
                )
            }
        }
    }

    if (ui.pwdForm.open) {
        val f = ui.pwdForm
        FormDialog(
            title = "修改本机登录密码",
            onDismiss = { vm.closePasswordDialog() },
            onConfirm = { vm.requestPasswordChange() },
            confirmText = "下一步",
            busy = ui.passwordBusy,
            errorText = f.error,
        ) {
            LabeledField(
                value = f.username,
                onValueChange = { v -> vm.updatePasswordForm { it.copy(username = v) } },
                label = "系统用户名",
                supportingText = "默认面板运行用户；1-32 位小写字母、数字、下划线或短横线",
                enabled = !ui.passwordBusy,
            )
            LabeledField(
                value = f.newPassword,
                onValueChange = { v -> vm.updatePasswordForm { it.copy(newPassword = v) } },
                label = "新密码",
                supportingText = "长度 6-128 位，不能包含换行或控制字符",
                isPassword = true,
                enabled = !ui.passwordBusy,
            )
            LabeledField(
                value = f.confirmPassword,
                onValueChange = { v -> vm.updatePasswordForm { it.copy(confirmPassword = v) } },
                label = "确认新密码",
                isPassword = true,
                enabled = !ui.passwordBusy,
            )
        }
    }

    if (ui.confirmPasswordChange) {
        ConfirmDialog(
            title = "确认修改系统密码？",
            message = "即将通过 chpasswd 修改服务器系统用户「${ui.pwdForm.username.trim()}」的登录密码。修改立即生效，会影响该用户的 SSH 密码登录和其它系统认证，请确认新密码已妥善记录且无误。",
            confirmText = "确认修改",
            danger = true,
            busy = ui.passwordBusy,
            onConfirm = { vm.confirmPasswordChange() },
            onDismiss = { vm.cancelPasswordConfirm() },
        )
    }

    if (confirmDisablePwd) {
        ConfirmDialog(
            title = "关闭密码登录？",
            message = "关闭密码登录后请确保密钥已可正常登录，否则可能无法 SSH 连接。\n\n后端会在关闭前检查 authorized_keys 是否已有公钥及 PubkeyAuthentication 是否开启（防自锁保护），但不会替你验证本机是否已保存对应私钥。建议先在另一终端窗口测试密钥登录成功后再关闭。",
            confirmText = "确认关闭",
            danger = true,
            busy = ui.pwdAuthBusy,
            onConfirm = {
                confirmDisablePwd = false
                vm.setPasswordAuth(false)
            },
            onDismiss = { if (!ui.pwdAuthBusy) confirmDisablePwd = false },
        )
    }

    if (confirmDeployKey) {
        ConfirmDialog(
            title = "部署公钥并启用密钥登录？",
            message = "将把公钥部署到面板运行用户（${ui.status?.current_user?.ifBlank { "当前用户" }}）的 ~/.ssh/authorized_keys，并在需要时开启 PubkeyAuthentication、校验 sshd 配置并重载服务。\n\n请确认已复制保存私钥到本机，否则后续将只能使用私钥连接却无法找回。",
            confirmText = "确认部署",
            busy = ui.enableKeyBusy,
            onConfirm = {
                confirmDeployKey = false
                vm.deployGeneratedKey()
            },
            onDismiss = { if (!ui.enableKeyBusy) confirmDeployKey = false },
        )
    }
}

private fun sshCommandText(user: String, ip: String, port: Int): String {
    val hostPart = if (ip.contains(":") && !ip.startsWith("[")) "[$ip]" else ip
    return "ssh $user@$hostPart -p $port"
}

private fun hostPortText(ip: String, port: Int): String =
    if (ip.contains(":") && !ip.startsWith("[")) "[$ip]:$port" else "$ip:$port"

@Composable
internal fun HostsTab(
    ui: SshManageUiState,
    vm: SshManageViewModel,
    onNavigate: (Routes) -> Unit,
    modifier: Modifier = Modifier,
) {
    var deleteTarget by remember { mutableStateOf<SshHost?>(null) }
    var resetFpConfirm by remember { mutableStateOf(false) }
    val q = ui.query.trim()
    val filtered = remember(ui.hosts, q) {
        if (q.isEmpty()) ui.hosts
        else ui.hosts.filter {
            it.name.contains(q, ignoreCase = true) ||
                it.host.contains(q, ignoreCase = true) ||
                it.username.contains(q, ignoreCase = true) ||
                "${it.host}:${it.port}".contains(q, ignoreCase = true)
        }
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        item(key = "hosts-search-bar") {
            Row(verticalAlignment = Alignment.CenterVertically) {
                SearchBar(
                    value = ui.query,
                    onValueChange = { vm.setQuery(it) },
                    placeholder = "搜索名称、IP 或用户名",
                    modifier = Modifier.weight(1f),
                )
                Spacer(Modifier.width(8.dp))
                ActionChip(text = "添加主机", primary = true, enabled = !ui.hostBusy, onClick = { vm.openAddHost() })
            }
        }

        if (ui.hostsError != null) {
            item(key = "hosts-error-banner") {
                ErrorBanner(ui.hostsError)
            }
        }

        when {
            ui.loading && ui.hosts.isEmpty() -> item(key = "hosts-loading") {
                Box(Modifier.fillMaxWidth().padding(vertical = 36.dp), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(Modifier.size(26.dp), strokeWidth = 2.5.dp)
                }
            }
            filtered.isEmpty() -> item(key = "hosts-empty") {
                EmptyView(
                    title = if (q.isEmpty()) "暂无连接主机" else "没有匹配的主机",
                    subtitle = if (q.isEmpty()) "点击右上角「添加主机」收藏常用 SSH 服务器，凭据加密保存在面板" else "换个关键词试试",
                    actionText = if (q.isEmpty()) "添加主机" else null,
                    onAction = if (q.isEmpty()) ({ vm.openAddHost() }) else null,
                )
            }
            else -> itemsIndexed(filtered, key = { idx, it -> "${it.id}-$idx" }) { idx, h ->
                PanelCard {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(h.name.ifBlank { h.host }, fontSize = 15.sp, fontWeight = FontWeight.Bold, maxLines = 1)
                            Spacer(Modifier.size(2.dp))
                            Text("${h.username}@${h.host}:${h.port}", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, fontFamily = FontFamily.Monospace, maxLines = 1)
                        }
                    }
                    Spacer(Modifier.size(6.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                        StatusBadge(
                            text = if (h.auth_type == "key") "密钥认证" else "密码认证",
                            tone = if (h.auth_type == "key") BadgeTone.Info else BadgeTone.Neutral,
                        )
                        if (h.has_password) StatusBadge("已存密码", tone = BadgeTone.Neutral)
                        if (h.has_key) StatusBadge("已存密钥", tone = BadgeTone.Success)
                    }
                    Spacer(Modifier.size(10.dp))
                    Row(
                        modifier = Modifier.horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        ActionChip(
                            text = "连接终端",
                            primary = true,
                            onClick = { onNavigate(Routes.Terminal(target = "ssh:${h.id}")) },
                        )
                        ActionChip(text = "编辑", enabled = !ui.hostBusy, onClick = { vm.openEditHost(h) })
                        ActionChip(text = "指纹", onClick = { vm.openFingerprint(h) })
                        if (q.isEmpty() && ui.hosts.size > 1) {
                            ActionChip(text = "上移", enabled = idx > 0 && !ui.reorderBusy, onClick = { vm.moveHost(h.id, -1) })
                            ActionChip(text = "下移", enabled = idx < ui.hosts.size - 1 && !ui.reorderBusy, onClick = { vm.moveHost(h.id, 1) })
                        }
                        ActionChip(text = "删除", danger = true, enabled = !ui.hostBusy, onClick = { deleteTarget = h })
                    }
                }
            }
        }
    }

    if (ui.hostForm.open) {
        val f = ui.hostForm
        FormDialog(
            title = if (f.isEdit) "编辑主机" else "添加主机",
            onDismiss = { vm.closeHostDialog() },
            onConfirm = { vm.submitHost() },
            confirmText = if (f.isEdit) "保存" else "添加",
            busy = ui.hostBusy,
            errorText = f.error,
        ) {
            LabeledField(
                value = f.name,
                onValueChange = { v -> vm.updateHostForm { it.copy(name = v) } },
                label = "名称（可选）",
                placeholder = "如 生产环境 1 号机",
            )
            LabeledField(
                value = f.host,
                onValueChange = { v -> vm.updateHostForm { it.copy(host = v) } },
                label = "主机 IP / 域名",
                placeholder = "如 192.168.1.10 或 ssh.example.com",
            )
            LabeledField(
                value = f.port,
                onValueChange = { v -> vm.updateHostForm { it.copy(port = v.filter { ch -> ch.isDigit() }.take(5)) } },
                label = "端口",
                keyboardType = KeyboardType.Number,
                supportingText = "默认 22，范围 1-65535",
            )
            LabeledField(
                value = f.username,
                onValueChange = { v -> vm.updateHostForm { it.copy(username = v) } },
                label = "用户名",
                placeholder = "如 root",
            )
            Text("认证方式", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            SegmentedTabs(
                options = listOf("密码", "密钥"),
                selectedIndex = if (f.authType == "key") 1 else 0,
                onSelect = { idx -> vm.updateHostForm { it.copy(authType = if (idx == 1) "key" else "password") } },
            )
            if (f.authType == "password") {
                LabeledField(
                    value = f.password,
                    onValueChange = { v -> vm.updateHostForm { it.copy(password = v) } },
                    label = if (f.isEdit) "登录密码（留空不修改）" else "登录密码",
                    isPassword = true,
                    supportingText = if (f.isEdit) {
                        "留空保持原密码/密钥不变" + if (f.hasSavedPassword) "（当前已存密码）" else "（当前未存密码，需填写）"
                    } else "密码仅加密存储，不会回显",
                )
            } else {
                LabeledField(
                    value = f.privateKey,
                    onValueChange = { v -> vm.updateHostForm { it.copy(privateKey = v) } },
                    label = if (f.isEdit) "私钥 private_key（留空不修改）" else "私钥 private_key",
                    singleLine = false,
                    minLines = 4,
                    supportingText = if (f.isEdit) {
                        "留空保持原密码/密钥不变" + if (f.hasSavedKey) "（当前已存私钥）" else "（当前未存私钥，需填写）"
                    } else "粘贴 OpenSSH / PEM 私钥内容，或密钥引用",
                )
                LabeledField(
                    value = f.passphrase,
                    onValueChange = { v -> vm.updateHostForm { it.copy(passphrase = v) } },
                    label = "私钥口令 passphrase（可选）",
                    isPassword = true,
                    supportingText = if (f.isEdit) "留空保持原口令不变" else "私钥未加密可留空",
                )
            }
        }
    }

    deleteTarget?.let { h ->
        ConfirmDialog(
            title = "删除连接主机？",
            message = "将删除「${h.name.ifBlank { h.host }}」（${h.username}@${h.host}:${h.port}）的收藏记录及面板保存的凭据，不会影响远端服务器本身。",
            confirmText = "删除",
            danger = true,
            busy = ui.hostBusy,
            onConfirm = {
                val target = deleteTarget
                deleteTarget = null
                if (target != null) vm.deleteHost(target.id)
            },
            onDismiss = { if (!ui.hostBusy) deleteTarget = null },
        )
    }

    ui.fpHost?.let { h ->
        FormDialog(
            title = "主机指纹信任",
            onDismiss = { vm.closeFingerprint() },
            onConfirm = { vm.loadFingerprint() },
            confirmText = "重新查询",
            dismissText = "关闭",
            confirmEnabled = !ui.fpLoading,
            errorText = ui.fpError,
        ) {
            InfoRow("主机地址", "${h.username}@${h.host}:${h.port}")
            Spacer(Modifier.size(4.dp))
            Text(
                "此处显示的是面板已信任的 TOFU 指纹（首次通过终端成功连接时自动记录），不是实时连接远端服务器探测的指纹。",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                lineHeight = 16.sp,
            )
            Spacer(Modifier.size(8.dp))
            when {
                ui.fpLoading -> Row(verticalAlignment = Alignment.CenterVertically) {
                    CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                    Spacer(Modifier.width(8.dp))
                    Text("正在读取指纹…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                ui.fpInfo?.fingerprint.isNullOrBlank() -> Text(
                    "尚未记录指纹（首次成功连接后自动记录）",
                    fontSize = 13.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                else -> CodeBlock(text = ui.fpInfo?.fingerprint.orEmpty(), maxHeight = 120.dp)
            }
            Spacer(Modifier.size(12.dp))
            ActionChip(
                text = "重置指纹信任",
                danger = true,
                enabled = !ui.fpBusy,
                onClick = { resetFpConfirm = true },
            )
        }
    }

    if (resetFpConfirm) {
        val h = ui.fpHost
        ConfirmDialog(
            title = "重置指纹信任？",
            message = if (h != null) {
                "将清除 ${h.host}:${h.port} 在面板中保存的可信指纹。下次连接时将把首次连接到的指纹作为新信任基准。\n\n仅在服务器重装系统、更换 SSH 密钥等导致指纹变更的场景使用；若不确定变更原因，请先排查中间人攻击风险。"
            } else "将清除该主机保存的可信指纹。",
            confirmText = "重置信任",
            danger = true,
            busy = ui.fpBusy,
            onConfirm = {
                resetFpConfirm = false
                vm.resetFingerprint()
            },
            onDismiss = { if (!ui.fpBusy) resetFpConfirm = false },
        )
    }
}
