package cn.clupanel.panel.ui.feature.security

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.CertInfo
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes

@Composable
fun CertsScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: CertsViewModel = screenViewModel(key = "certs-${server.host}") { CertsViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val appContext = LocalContext.current.applicationContext

    var renewTarget by remember { mutableStateOf<CertInfo?>(null) }
    var deleteTarget by remember { mutableStateOf<CertInfo?>(null) }

    val certPemLauncher = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) vm.importPemFile(appContext, uri, PemTarget.CERT)
    }
    val keyPemLauncher = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) vm.importPemFile(appContext, uri, PemTarget.KEY)
    }

    PageScaffold(
        title = "SSL 证书",
        subtitle = "Let's Encrypt HTTP-01 · 到期自动续期以 ACME 证书标识为准",
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Button(onClick = { vm.openIssue() }, enabled = !ui.busy) {
                    Text("申请证书", fontSize = 13.sp)
                }
                OutlinedButton(onClick = { vm.openUpload() }, enabled = !ui.busy) {
                    Text("上传证书", fontSize = 13.sp)
                }
            }
            Text(
                "仅标记「自动续期」的 ACME 证书参与自动续期；手动上传证书需在到期前更换。",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 2.dp),
            )

            ui.resultBanner?.let { msg ->
                Spacer(Modifier.height(6.dp))
                PanelCard(modifier = Modifier.padding(horizontal = 16.dp), contentPadding = 12.dp) {
                    SelectionContainer {
                        Text(msg, fontSize = 12.sp, fontFamily = FontFamily.Monospace, color = MaterialTheme.colorScheme.onSurface)
                    }
                    TextButton(onClick = { vm.dismissResultBanner() }) { Text("知道了", fontSize = 12.sp) }
                }
            }

            if (ui.error != null && ui.hasLoaded) {
                Spacer(Modifier.height(6.dp))
                ErrorBanner(ui.error!!, Modifier.padding(horizontal = 16.dp))
            }

            when {
                ui.loading -> LoadingBox(Modifier.weight(1f))
                ui.certs.isEmpty() && ui.error != null -> ErrorView(
                    message = ui.error!!,
                    onRetry = { vm.load() },
                    modifier = Modifier.weight(1f),
                )
                ui.certs.isEmpty() -> LazyColumn(Modifier.weight(1f).fillMaxWidth()) {
                    item { EmptyView(title = "暂无证书", subtitle = "可点击上方「申请证书」或「上传证书」添加") }
                }
                else -> LazyColumn(
                    modifier = Modifier.weight(1f).fillMaxWidth(),
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    items(ui.certs, key = { it.domain }) { c ->
                        CertCard(
                            cert = c,
                            busy = ui.busy,
                            onRenew = { renewTarget = c },
                            onDelete = { deleteTarget = c },
                        )
                    }
                }
            }
        }
    }

    if (ui.issueOpen) {
        FormDialog(
            title = "申请证书（HTTP-01）",
            onDismiss = { vm.dismissIssue() },
            onConfirm = { vm.submitIssue() },
            confirmText = "申请",
            busy = ui.busy,
            errorText = ui.issueError,
        ) {
            LabeledField(
                value = ui.issueDomains,
                onValueChange = { vm.updateIssueDomains(it) },
                label = "域名（多个用逗号分隔）",
                placeholder = "example.com, www.example.com",
            )
            LabeledField(
                value = ui.issueEmail,
                onValueChange = { vm.updateIssueEmail(it) },
                label = "ACME 邮箱（必填）",
                placeholder = "admin@example.com",
            )
            Text(
                "HTTP-01 验证需服务器 80 端口公网可达且域名已解析到本机，申请过程约 1~2 分钟请勿离开。",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                lineHeight = 16.sp,
            )
        }
    }

    if (ui.uploadOpen) {
        FormDialog(
            title = "上传 SSL 证书（PEM）",
            onDismiss = { vm.dismissUpload() },
            onConfirm = { vm.submitUpload() },
            confirmText = "上传",
            busy = ui.busy || ui.importingPem,
            errorText = ui.uploadError,
        ) {
            OutlinedButton(
                onClick = { certPemLauncher.launch("*/*") },
                enabled = !ui.busy && !ui.importingPem,
                modifier = Modifier.fillMaxWidth(),
            ) { Text("从本地文件选择证书 PEM", fontSize = 12.sp) }
            LabeledField(
                value = ui.upCertPem,
                onValueChange = { vm.setUpCertPem(it) },
                label = "证书 PEM",
                placeholder = "-----BEGIN CERTIFICATE-----",
                singleLine = false,
                minLines = 4,
                enabled = !ui.busy,
            )
            OutlinedButton(
                onClick = { keyPemLauncher.launch("*/*") },
                enabled = !ui.busy && !ui.importingPem,
                modifier = Modifier.fillMaxWidth(),
            ) { Text("从本地文件选择私钥 PEM", fontSize = 12.sp) }
            LabeledField(
                value = ui.upKeyPem,
                onValueChange = { vm.setUpKeyPem(it) },
                label = "私钥 PEM",
                placeholder = "-----BEGIN PRIVATE KEY-----",
                supportingText = "私钥为敏感信息，请勿泄露给不可信来源",
                singleLine = false,
                minLines = 4,
                enabled = !ui.busy,
            )
        }
    }

    renewTarget?.let { c ->
        ConfirmDialog(
            title = "续期证书？",
            message = "将对 ${c.domain} 执行 ACME 续期（当前到期 ${c.not_after.take(10)}，剩 ${c.days_left} 天）。续期过程需 80 端口可访问。",
            confirmText = "续期",
            busy = ui.busy,
            onConfirm = { vm.renew(c.domain) { renewTarget = null } },
            onDismiss = { renewTarget = null },
        )
    }

    deleteTarget?.let { c ->
        val boundMsg = if (c.bound_sites.isNotEmpty()) "当前绑定站点：${c.bound_sites.joinToString(", ")}，删除后相关站点 HTTPS 将失效。" else "已引用它的站点 HTTPS 将失效。"
        ConfirmDialog(
            title = "删除证书 ${c.domain}？",
            message = boundMsg,
            confirmText = "删除",
            danger = true,
            busy = ui.busy,
            onConfirm = { vm.delete(c.domain) { deleteTarget = null } },
            onDismiss = { deleteTarget = null },
        )
    }
}

@Composable
private fun CertCard(
    cert: CertInfo,
    busy: Boolean,
    onRenew: () -> Unit,
    onDelete: () -> Unit,
) {
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                cert.domain,
                fontSize = 15.sp,
                fontWeight = FontWeight.Bold,
                modifier = Modifier.weight(1f),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.width(8.dp))
            ActionChip(text = "续期", enabled = !busy, onClick = onRenew)
            Spacer(Modifier.width(6.dp))
            ActionChip(text = "删除", danger = true, enabled = !busy, onClick = onDelete)
        }
        Spacer(Modifier.height(8.dp))
        Row(
            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            when {
                cert.days_left < 0 -> StatusBadge("已过期", BadgeTone.Danger)
                cert.days_left < 15 -> StatusBadge("剩 ${cert.days_left} 天", BadgeTone.Danger)
                cert.days_left < 30 -> StatusBadge("剩 ${cert.days_left} 天", BadgeTone.Warning)
                else -> StatusBadge("有效 · 剩 ${cert.days_left} 天", BadgeTone.Success)
            }
            if (cert.auto_renew) StatusBadge("自动续期", BadgeTone.Info)
            if (cert.panel_tls) StatusBadge("面板证书", BadgeTone.Info)
            if (cert.staging) StatusBadge("测试环境", BadgeTone.Warning)
        }
        Spacer(Modifier.height(8.dp))
        Text(
            "到期：${cert.not_after.take(10).ifBlank { "-" }}  ·  来源：${cert.source.ifBlank { "-" }}${if (cert.challenge.isNotBlank()) "  ·  验证：${cert.challenge}" else ""}",
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (cert.domains.isNotEmpty()) {
            Spacer(Modifier.height(3.dp))
            Text(
                if (cert.domains.size > 1) "SAN 共 ${cert.domains.size} 个域名：${cert.domains.joinToString(", ")}"
                else "域名：${cert.domains.first()}",
                fontSize = 12.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (cert.bound_sites.isNotEmpty()) {
            Spacer(Modifier.height(3.dp))
            Text(
                "绑定站点：${cert.bound_sites.joinToString(", ")}",
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
                color = MaterialTheme.colorScheme.primary,
            )
        }
        if (cert.ca.isNotBlank()) {
            Spacer(Modifier.height(3.dp))
            Text("CA：${cert.ca}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}
