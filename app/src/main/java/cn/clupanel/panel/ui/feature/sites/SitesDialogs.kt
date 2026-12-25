package cn.clupanel.panel.ui.feature.sites

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import cn.clupanel.panel.core.util.humanSize
import cn.clupanel.panel.data.api.SiteDetail
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.InfoRow
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.MonoFont

@Composable
internal fun SitesBusinessDialogs(
    state: SitesUiState,
    vm: SitesViewModel,
    onNavigate: (Routes) -> Unit,
) {
    if (state.showCreate) {
        CreateSiteDialog(state = state, vm = vm)
    }

    state.editTarget?.let { target ->
        key(target.id) {
            EditSiteDialog(site = target, state = state, vm = vm)
        }
    }

    state.deleteTarget?.let { target ->
        key(target.id) {
            DeleteSiteDialog(site = target, state = state, vm = vm)
        }
    }

    val detail = state.detailId?.let { id -> state.sites.firstOrNull { it.id == id } }
    if (detail != null) {
        SiteDetailDialog(site = detail, state = state, vm = vm)
    }

    state.certSiteId?.let { certSiteId ->
        val site = state.sites.firstOrNull { it.id == certSiteId }
        key(certSiteId) {
            CertBindDialog(
                siteName = site?.name ?: "站点 #$certSiteId",
                state = state,
                vm = vm,
                onGoCerts = {
                    vm.closeCertDialog()
                    onNavigate(Routes.Certs)
                },
            )
        }
    }

    state.backupSiteId?.let { backupSiteId ->
        val site = state.sites.firstOrNull { it.id == backupSiteId }
        if (site != null) {
            key(backupSiteId) {
                BackupListDialog(site = site, state = state, vm = vm)
            }
        }
    }

    state.realIpSiteId?.let { realIpSiteId ->
        val site = state.sites.firstOrNull { it.id == realIpSiteId }
        if (site != null) {
            key(site.id) {
                RealIpDialog(site = site, state = state, vm = vm)
            }
        }
    }
}

@Composable
private fun CheckRow(
    checked: Boolean,
    onChange: (Boolean) -> Unit,
    text: String,
    supporting: String? = null,
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { onChange(!checked) }
            .padding(vertical = 4.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Checkbox(checked = checked, onCheckedChange = null)
            Spacer(Modifier.width(8.dp))
            Text(text, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurface)
        }
        if (supporting != null) {
            Text(
                supporting,
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(start = 42.dp, top = 2.dp),
            )
        }
    }
}

@Composable
private fun ChipGroup(
    label: String,
    options: List<Pair<String, String>>,
    selected: String,
    onSelect: (String) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Text(label, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        options.chunked(3).forEach { rowItems ->
            Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                rowItems.forEach { (value, text) ->
                    ActionChip(text = text, onClick = { onSelect(value) }, primary = selected == value)
                }
            }
        }
    }
}

// ---- 新建站点 ----

@Composable
private fun CreateSiteDialog(state: SitesUiState, vm: SitesViewModel) {
    var name by remember { mutableStateOf("") }
    var type by remember { mutableStateOf("static") }
    var domains by remember { mutableStateOf("") }
    var root by remember { mutableStateOf("") }
    var phpSocket by remember { mutableStateOf("") }
    var upstream by remember { mutableStateOf("") }
    var webServer by remember { mutableStateOf("") }
    var forceHttps by remember { mutableStateOf(false) }
    var accessMode by remember { mutableStateOf("") }

    FormDialog(
        title = "新建站点",
        onDismiss = { vm.closeCreate() },
        onConfirm = {
            vm.createSite(name, type, domains, root, phpSocket, upstream, webServer, forceHttps, accessMode)
        },
        confirmText = "创建",
        busy = state.createBusy,
        errorText = state.createErr,
    ) {
        LabeledField(
            value = name,
            onValueChange = { name = it.trim().lowercase() },
            label = "站点标识 name（必填）",
            placeholder = "如 blog.example.com",
            supportingText = "2-64 位小写字母/数字/点/短横线，首尾需为字母或数字",
        )
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text("站点类型", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            SegmentedTabs(
                options = listOf("静态 HTML", "PHP", "反向代理"),
                selectedIndex = when (type) {
                    "static" -> 0
                    "php" -> 1
                    else -> 2
                },
                onSelect = { idx ->
                    type = when (idx) {
                        0 -> "static"
                        1 -> "php"
                        else -> "proxy"
                    }
                },
            )
        }
        LabeledField(
            value = domains,
            onValueChange = { domains = it },
            label = "域名（必填，多个用空格分隔）",
            placeholder = "example.com www.example.com",
        )
        if (type == "static" || type == "php") {
            LabeledField(
                value = root,
                onValueChange = { root = it },
                label = "网站根目录（可留空）",
                placeholder = if (name.isBlank()) "留空自动生成 /www/wwwroot/<站点标识>" else "留空自动生成 /www/wwwroot/$name",
                supportingText = "新建站点根目录需位于 /www/wwwroot/ 下；留空由后端自动生成并初始化占位页",
            )
        }
        if (type == "php") {
            LabeledField(
                value = phpSocket,
                onValueChange = { phpSocket = it },
                label = "PHP Socket / 地址（可留空自动）",
                placeholder = "如 unix:/run/php/php8.2-fpm.sock",
                supportingText = "留空由后端按已安装 PHP 版本自动匹配",
            )
        }
        if (type == "proxy") {
            LabeledField(
                value = upstream,
                onValueChange = { upstream = it },
                label = "反代目标 upstream（必填）",
                placeholder = "http://127.0.0.1:8080",
                supportingText = "需以 http://、https:// 或 unix: 开头",
            )
        }
        ChipGroup(
            label = "Web 引擎（留空=系统默认引擎）",
            options = listOf(
                "" to "系统默认",
                "nginx" to "Nginx",
                "openresty" to "OpenResty",
                "tengine" to "Tengine",
                "caddy" to "Caddy",
                "apache" to "Apache",
            ),
            selected = webServer,
            onSelect = { webServer = it },
        )
        ChipGroup(
            label = "域名接入方式",
            options = listOf(
                "" to "默认",
                "none" to "仅建站",
                "direct" to "直连",
                "cdn" to "CDN",
            ),
            selected = accessMode,
            onSelect = { accessMode = it },
        )
        CheckRow(
            checked = forceHttps,
            onChange = { forceHttps = it },
            text = "强制跳转 HTTPS",
            supporting = if (forceHttps) {
                "注意：新建时未绑定 SSL 证书，开启后需立即在详情中「绑定 SSL」才能正常 HTTPS 访问"
            } else {
                "需先绑定 SSL 证书后开启才有意义；也可建站后再配置"
            },
        )
    }
}

// ---- 编辑站点配置（PUT 白名单字段） ----

@Composable
private fun EditSiteDialog(site: SiteDetail, state: SitesUiState, vm: SitesViewModel) {
    var type by remember { mutableStateOf(site.type.ifBlank { "static" }) }
    var domains by remember { mutableStateOf(site.domains) }
    var root by remember { mutableStateOf(site.root) }
    var phpSocket by remember { mutableStateOf(site.php_socket) }
    var upstream by remember { mutableStateOf(site.upstream) }
    var locations by remember { mutableStateOf(site.locations) }
    var forceHttps by remember { mutableStateOf(site.force_https) }
    var accessMode by remember { mutableStateOf(site.access_mode) }

    FormDialog(
        title = "编辑配置 · ${site.name}",
        onDismiss = { vm.closeEdit() },
        onConfirm = {
            vm.updateSite(type, domains, root, phpSocket, upstream, locations, forceHttps, accessMode)
        },
        confirmText = "保存配置",
        busy = state.editBusy,
        errorText = state.editErr,
    ) {
        InfoRow(label = "站点名称（不可改）", value = site.name)
        InfoRow(label = "Web 引擎（不可改）", value = site.web_server.ifBlank { "nginx" })
        InfoRow(
            label = "SSL 证书（通过「绑定 SSL」更换）",
            value = if (site.ssl_cert.isNotBlank()) "已绑定，保存保留原证书" else "未绑定",
        )
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text("站点类型", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            SegmentedTabs(
                options = listOf("静态", "PHP", "反代"),
                selectedIndex = when (type) {
                    "static" -> 0
                    "php" -> 1
                    else -> 2
                },
                onSelect = { idx ->
                    type = when (idx) {
                        0 -> "static"
                        1 -> "php"
                        else -> "proxy"
                    }
                },
            )
        }
        LabeledField(
            value = domains,
            onValueChange = { domains = it },
            label = "域名（多个用空格分隔）",
            placeholder = "example.com www.example.com",
        )
        if (type == "static" || type == "php") {
            LabeledField(
                value = root,
                onValueChange = { root = it },
                label = "网站根目录（绝对路径）",
                placeholder = "/www/wwwroot/example.com",
            )
        }
        if (type == "php") {
            LabeledField(
                value = phpSocket,
                onValueChange = { phpSocket = it },
                label = "PHP Socket / 地址",
                placeholder = "unix:/run/php/php-fpm.sock 或 127.0.0.1:9000",
            )
        }
        if (type == "proxy") {
            LabeledField(
                value = upstream,
                onValueChange = { upstream = it },
                label = "反代目标 upstream",
                placeholder = "http://127.0.0.1:8080",
            )
        }
        LabeledField(
            value = locations,
            onValueChange = { locations = it },
            label = "附加反代规则 locations（JSON 数组，可空）",
            placeholder = "[{\"prefix\":\"/api\",\"target\":\"http://127.0.0.1:9000\"}]",
            supportingText = "非空时必须是合法 JSON 数组，如 [{\"prefix\":\"/api\",\"target\":\"http://...\"}]",
            singleLine = false,
            minLines = 3,
        )
        ChipGroup(
            label = "域名接入方式",
            options = listOf(
                "" to "默认",
                "none" to "不解析",
                "direct" to "直连",
                "cdn" to "CDN",
            ),
            selected = accessMode,
            onSelect = { accessMode = it },
        )
        CheckRow(
            checked = forceHttps,
            onChange = { forceHttps = it },
            text = "强制跳转 HTTPS",
            supporting = if (site.ssl_cert.isBlank() && forceHttps) "当前站点尚未绑定证书，请先绑定 SSL" else null,
        )
    }
}

// ---- 删除站点（勾选 files=1 + danger 确认） ----

@Composable
private fun DeleteSiteDialog(site: SiteDetail, state: SitesUiState, vm: SitesViewModel) {
    var deleteFiles by remember { mutableStateOf(false) }

    FormDialog(
        title = "删除站点 ${site.name}",
        onDismiss = { vm.closeDeleteSite() },
        onConfirm = { vm.deleteSite(deleteFiles) },
        confirmText = if (deleteFiles) "删除站点及文件" else "仅删除站点",
        danger = true,
        busy = state.deleteBusy,
        errorText = state.deleteErr,
    ) {
        Text(
            "此操作将删除站点配置并停止该域名服务，不可撤销。是否同时删除网站根目录文件由下方选项决定。",
            fontSize = 13.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (site.root.isNotBlank()) {
            InfoRow(label = "根目录", value = site.root)
        }
        CheckRow(
            checked = deleteFiles,
            onChange = { deleteFiles = it },
            text = "同时删除网站根目录文件",
            supporting = if (deleteFiles) {
                "危险：将永久删除根目录文件（仅限 /www/wwwroot/ 下目录生效，不可恢复）"
            } else {
                "默认关闭：files=0，仅删除站点配置，保留网站文件"
            },
        )
    }
}

// ---- 站点详情与操作面板 ----

@Composable
private fun SiteDetailDialog(site: SiteDetail, state: SitesUiState, vm: SitesViewModel) {
    AlertDialog(
        onDismissRequest = { vm.closeDetail() },
        title = {
            Text(
                "站点详情 · ${site.name}",
                fontSize = 16.sp,
                fontWeight = FontWeight.Bold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 520.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                state.detailErr?.takeIf { it.isNotBlank() }?.let { ErrorBanner(it) }
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                    StatusBadge(
                        text = if (site.enabled) "已启用" else "已停用",
                        tone = if (site.enabled) BadgeTone.Success else BadgeTone.Neutral,
                    )
                    StatusBadge(text = typeText(site.type), tone = BadgeTone.Info)
                    StatusBadge(text = site.web_server.ifBlank { "nginx" }, tone = BadgeTone.Neutral)
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                InfoRow(label = "域名", value = site.domains.ifBlank { "-" })
                if (site.root.isNotBlank()) InfoRow(label = "根目录", value = site.root)
                if (site.upstream.isNotBlank()) InfoRow(label = "反代目标", value = site.upstream)
                if (site.php_socket.isNotBlank()) InfoRow(label = "PHP Socket", value = site.php_socket)
                InfoRow(label = "Web 引擎", value = site.web_server.ifBlank { "默认" })
                InfoRow(label = "SSL 证书", value = site.ssl_cert.ifBlank { "未绑定" })
                InfoRow(label = "强制 HTTPS", value = if (site.force_https) "已开启" else "未开启")
                InfoRow(label = "接入模式", value = accessModeText(site.access_mode))
                InfoRow(label = "反测绘", value = if (site.antimap) "已开启" else "未开启")
                InfoRow(label = "真实 IP 请求头", value = site.real_ip_header.ifBlank { "未启用" })
                if (site.real_ip_header.isNotBlank()) {
                    InfoRow(label = "真实 IP 信任网段", value = site.real_ip_from.ifBlank { "全部来源" })
                }
                if (site.locations.isNotBlank()) {
                    Text("附加反代规则：", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(site.locations, fontSize = 11.sp, fontFamily = MonoFont)
                }
                if (site.sub_type.isNotBlank()) InfoRow(label = "子类型", value = site.sub_type)

                ActionChip(
                    text = "查看运行日志",
                    onClick = { vm.openLogs(site) },
                    modifier = Modifier.fillMaxWidth(),
                    primary = true,
                )

                if (state.canWrite && !site.system) {
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    Text("运维操作", fontSize = 12.sp, fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                        ActionChip(text = "编辑配置", onClick = { vm.openEdit(site) }, modifier = Modifier.weight(1f), primary = true)
                        ActionChip(text = "绑定 SSL", onClick = { vm.openCertDialog(site) }, modifier = Modifier.weight(1f))
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                        ActionChip(
                            text = "站点备份",
                            onClick = { vm.createBackup(site, fromDialog = false) },
                            modifier = Modifier.weight(1f),
                            enabled = !state.backupActionBusy,
                            busy = state.backupActionBusy,
                        )
                        ActionChip(text = "备份管理", onClick = { vm.openBackups(site) }, modifier = Modifier.weight(1f))
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), modifier = Modifier.fillMaxWidth()) {
                        ActionChip(
                            text = if (site.antimap) "反测绘：开" else "反测绘：关",
                            onClick = { vm.toggleAntimap(site) },
                            modifier = Modifier.weight(1f),
                            enabled = site.id !in state.busyIds,
                            busy = site.id in state.busyIds,
                        )
                        ActionChip(text = "真实 IP", onClick = { vm.openRealIp(site) }, modifier = Modifier.weight(1f))
                    }
                    ActionChip(
                        text = "删除站点",
                        onClick = { vm.openDeleteSite(site) },
                        danger = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                    Text(
                        "提示：反测绘仅支持静态/PHP 站点与 Nginx/OpenResty 家族；反代站点无根目录不可打包备份。",
                        fontSize = 11.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else if (site.system && state.canWrite) {
                    Text("系统保护站点不支持删除或修改启停", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        },
        confirmButton = {
            TextButton(onClick = { vm.closeDetail() }) { Text("关闭") }
        },
    )
}

private fun typeText(t: String): String = when (t) {
    "static" -> "静态站"
    "php" -> "PHP 站"
    "proxy" -> "反向代理"
    else -> t.ifBlank { "未知" }
}

private fun accessModeText(m: String): String = when (m) {
    "" -> "默认"
    "direct" -> "直连 (direct)"
    "cdn" -> "CDN 接入"
    "none" -> "不解析/仅建站"
    else -> m
}

// ---- 绑定 SSL 证书 ----

@Composable
private fun CertBindDialog(
    siteName: String,
    state: SitesUiState,
    vm: SitesViewModel,
    onGoCerts: () -> Unit,
) {
    var selectedDomain by remember { mutableStateOf("") }
    var forceHttps by remember { mutableStateOf(true) }

    LaunchedEffect(state.certs) {
        if (state.certs.none { it.domain == selectedDomain }) {
            selectedDomain = state.certs.firstOrNull()?.domain.orEmpty()
        }
    }

    AlertDialog(
        onDismissRequest = { vm.closeCertDialog() },
        title = { Text("绑定 SSL 证书 · $siteName", fontSize = 16.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(max = 460.dp)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                state.certErr?.takeIf { it.isNotBlank() }?.let { ErrorBanner(it) }
                if (state.certLoading || state.certBusy) LinearProgressIndicator(Modifier.fillMaxWidth())

                if (!state.certLoading && state.certs.isEmpty()) {
                    Text(
                        "当前面板还没有已签发的托管证书。可前往「SSL 证书」页申请或上传证书后再绑定。",
                        fontSize = 13.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else if (state.certs.isNotEmpty()) {
                    Text("选择证书（将校验 SAN 是否覆盖站点域名）：", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    state.certs.forEach { cert ->
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable(enabled = !state.certBusy) { selectedDomain = cert.domain }
                                .padding(vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            RadioButton(
                                selected = selectedDomain == cert.domain,
                                onClick = { if (!state.certBusy) selectedDomain = cert.domain },
                            )
                            Spacer(Modifier.width(6.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(cert.domain, fontSize = 13.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                val sub = buildList {
                                    if (cert.domains.isNotEmpty()) add("SAN: ${cert.domains.joinToString(", ")}")
                                    if (cert.days_left > 0 || cert.not_after.isNotBlank()) add("剩余 ${cert.days_left} 天")
                                }.joinToString(" · ")
                                if (sub.isNotBlank()) {
                                    Text(sub, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                }
                            }
                        }
                    }
                    CheckRow(
                        checked = forceHttps,
                        onChange = { forceHttps = it },
                        text = "同时开启强制跳转 HTTPS",
                    )
                }

                state.certResult?.let { result ->
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    Text("证书部署结果（${result.cert}）：", fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                    result.results.forEach { item ->
                        Surface(
                            shape = MaterialTheme.shapes.small,
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(Modifier.padding(8.dp)) {
                                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                                    StatusBadge(
                                        text = if (item.ok) "成功" else "失败",
                                        tone = if (item.ok) BadgeTone.Success else BadgeTone.Danger,
                                    )
                                    Text(item.site.ifBlank { "站点 #${item.site_id}" }, fontSize = 12.sp)
                                }
                                if (!item.ok && item.error.isNotBlank()) {
                                    Spacer(Modifier.padding(top = 2.dp))
                                    Text(item.error, fontSize = 12.sp, color = MaterialTheme.colorScheme.error)
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            if (state.certs.isEmpty() && !state.certLoading) {
                TextButton(onClick = onGoCerts) { Text("去 SSL 证书页申请") }
            } else {
                TextButton(
                    onClick = { vm.applyCert(selectedDomain, forceHttps) },
                    enabled = selectedDomain.isNotBlank() && !state.certBusy && !state.certLoading,
                ) { Text("绑定并部署") }
            }
        },
        dismissButton = {
            Row {
                if (state.certs.isNotEmpty() && !state.certLoading) {
                    TextButton(onClick = onGoCerts, enabled = !state.certBusy) { Text("证书页") }
                }
                TextButton(onClick = { vm.closeCertDialog() }, enabled = !state.certBusy) { Text("关闭") }
            }
        },
    )
}

// ---- 备份管理弹窗 ----

@Composable
private fun BackupListDialog(site: SiteDetail, state: SitesUiState, vm: SitesViewModel) {
    var onlyCurrent by remember { mutableStateOf(true) }
    val list = state.backups.filter { !onlyCurrent || it.site == site.name }

    AlertDialog(
        onDismissRequest = { vm.closeBackups() },
        title = { Text("备份管理 · ${site.name}", fontSize = 16.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis) },
        text = {
            Column(
                modifier = Modifier.fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                state.backupErr?.takeIf { it.isNotBlank() }?.let { ErrorBanner(it) }
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                    if (state.canWrite) {
                        ActionChip(
                            text = "立即备份本站",
                            onClick = { vm.createBackup(site, fromDialog = true) },
                            primary = true,
                            busy = state.backupActionBusy,
                            enabled = !state.backupActionBusy,
                        )
                    }
                    ActionChip(
                        text = "刷新",
                        onClick = { vm.reloadBackups() },
                        enabled = !state.backupsLoading,
                    )
                    Spacer(Modifier.weight(1f))
                    ActionChip(
                        text = if (onlyCurrent) "仅本站" else "全部站点",
                        onClick = { onlyCurrent = !onlyCurrent },
                    )
                }
                if (state.backupsLoading) LinearProgressIndicator(Modifier.fillMaxWidth())
                Column(
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(max = 340.dp)
                        .verticalScroll(rememberScrollState()),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    if (list.isEmpty() && !state.backupsLoading) {
                        Text(
                            if (state.backups.isEmpty()) "暂无备份文件，可点击上方「立即备份本站」创建" else "当前筛选下没有备份文件，可切换「全部站点」查看",
                            fontSize = 13.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    list.forEach { b ->
                        Surface(
                            shape = MaterialTheme.shapes.medium,
                            color = MaterialTheme.colorScheme.surface,
                            border = androidx.compose.foundation.BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                            modifier = Modifier.fillMaxWidth(),
                        ) {
                            Column(Modifier.padding(10.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                                Text(b.file, fontSize = 12.sp, fontFamily = MonoFont, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                                Text(
                                    "${humanSize(b.size)} · ${b.time} · 归属 ${b.site}",
                                    fontSize = 11.sp,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                if (state.canWrite) {
                                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                        ActionChip(
                                            text = "恢复到此站点",
                                            onClick = { vm.requestRestore(b) },
                                            danger = true,
                                            enabled = !state.confirmBusy && !state.backupActionBusy,
                                        )
                                        ActionChip(
                                            text = "删除备份",
                                            onClick = { vm.requestDeleteBackup(b) },
                                            danger = true,
                                            enabled = !state.confirmBusy && !state.backupActionBusy,
                                        )
                                    }
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = { vm.closeBackups() }) { Text("关闭") }
        },
    )
}

// ---- 真实 IP 设置弹窗 ----

@Composable
private fun RealIpDialog(site: SiteDetail, state: SitesUiState, vm: SitesViewModel) {
    var header by remember { mutableStateOf(site.real_ip_header.ifBlank { "X-Forwarded-For" }) }
    var from by remember { mutableStateOf(site.real_ip_from) }

    FormDialog(
        title = "真实 IP 设置 · ${site.name}",
        onDismiss = { vm.closeRealIp() },
        onConfirm = { vm.setRealIp(header, from) },
        confirmText = "保存",
        busy = state.realIpBusy,
        errorText = state.realIpErr,
    ) {
        Text(
            "适用于经 CDN 回源的站点：Nginx 从指定请求头还原访客真实 IP。仅支持 Nginx / OpenResty 引擎站点。",
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        LabeledField(
            value = header,
            onValueChange = { header = it },
            label = "真实 IP 请求头（留空=关闭）",
            placeholder = "X-Forwarded-For",
            supportingText = "默认 X-Forwarded-For；清空保存即关闭该功能",
        )
        LabeledField(
            value = from,
            onValueChange = { from = it },
            label = "信任来源 IP / CIDR（空格分隔）",
            placeholder = "如 173.245.48.0/20 103.21.244.0/22",
            supportingText = "留空表示信任所有来源（0.0.0.0/0, ::/0）；仅接受 IP 或 CIDR",
            singleLine = false,
            minLines = 2,
        )
    }
}
