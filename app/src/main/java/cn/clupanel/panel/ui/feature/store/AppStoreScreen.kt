@file:OptIn(ExperimentalLayoutApi::class)

package cn.clupanel.panel.ui.feature.store

import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.material.icons.outlined.Build
import androidx.compose.material.icons.outlined.Code
import androidx.compose.material.icons.outlined.Extension
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Storage
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.AppInst
import cn.clupanel.panel.data.AppTemplate
import cn.clupanel.panel.data.InstalledApp
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme
import cn.clupanel.panel.ui.theme.MonoFont

@Composable
fun AppStoreScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: AppStoreViewModel = screenViewModel(key = "store-${server.host}") { AppStoreViewModel(server) }
    val state by vm.uiState.collectAsStateWithLifecycle()

    PageScaffold(
        title = "软件商店",
        subtitle = "应用模板一键安装 · 已装应用运维管理",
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
                options = listOf("应用商店", "已安装"),
                selectedIndex = state.tab,
                onSelect = { vm.selectTab(it) },
            )
            Spacer(Modifier.height(10.dp))
            SearchBar(
                value = state.query,
                onValueChange = { vm.setQuery(it) },
                placeholder = if (state.tab == 0) "搜索应用名称 / 描述 / 分类" else "搜索已安装应用名称",
            )

            val q = state.query.trim().lowercase()
            LazyColumn(
                modifier = Modifier.fillMaxSize(),
                verticalArrangement = Arrangement.spacedBy(10.dp),
                contentPadding = PaddingValues(top = 10.dp, bottom = 24.dp),
            ) {
                if (!state.err.isNullOrBlank()) {
                    item { ErrorBanner(state.err!!) }
                }
                if (state.tab == 0) {
                    val list = state.templates.filter { t ->
                        q.isBlank() || t.name.lowercase().contains(q) ||
                            t.desc.lowercase().contains(q) || t.key.lowercase().contains(q) ||
                            t.kind.lowercase().contains(q)
                    }
                    when {
                        state.loadingTemplates && state.templates.isEmpty() -> item {
                            ListLoading("正在加载应用模板…")
                        }
                        list.isEmpty() -> item {
                            EmptyView(
                                title = if (q.isNotBlank()) "没有匹配「${state.query.trim()}」的模板" else "暂无应用模板",
                                actionText = if (!state.err.isNullOrBlank()) "重新加载" else null,
                                onAction = if (!state.err.isNullOrBlank()) ({ vm.loadTemplates() }) else null,
                            )
                        }
                        else -> items(list, key = { it.key }) { t ->
                            TemplateCard(tpl = t, onInstall = { vm.openInstall(t) })
                        }
                    }
                } else {
                    val list = state.installed.filter { item ->
                        q.isBlank() || item.app.name.lowercase().contains(q) ||
                            item.app.app_key.lowercase().contains(q) || item.app.kind.lowercase().contains(q)
                    }
                    when {
                        state.loadingInstalled && state.installed.isEmpty() -> item {
                            ListLoading("正在加载已安装应用…")
                        }
                        list.isEmpty() -> item {
                            EmptyView(
                                title = if (q.isNotBlank()) "没有匹配的已安装应用" else "还没有安装应用",
                                subtitle = if (q.isBlank()) "前往「应用商店」标签页选择模板一键安装" else null,
                                actionText = if (q.isBlank()) "去应用商店看看" else null,
                                onAction = if (q.isBlank()) ({ vm.selectTab(0) }) else null,
                            )
                        }
                        else -> items(list, key = { it.app.id }) { item ->
                            InstalledAppCard(
                                item = item,
                                busy = item.app.id in state.busyIds,
                                onStart = { vm.requestAppAction(item, "start") },
                                onStop = { vm.requestAppAction(item, "stop") },
                                onRestart = { vm.requestAppAction(item, "restart") },
                                onLogs = { vm.openAppLogs(item) },
                                onLoginInfo = { vm.openLoginInfo(item) },
                                onUpgrade = { vm.upgrade(item) },
                                onUninstall = { vm.openUninstall(item) },
                            )
                        }
                    }
                }
            }
        }
    }

    // ---- 安装弹窗：密码参数自动掩码（②）+ 实例名正则校验（⑤） ----
    state.installTarget?.let { tpl ->
        FormDialog(
            title = "安装 ${tpl.name}",
            onDismiss = { vm.closeInstall() },
            onConfirm = { vm.confirmInstall() },
            confirmText = "开始安装",
            busy = state.installBusy,
            confirmEnabled = state.installName.isNotBlank(),
            errorText = state.installErr,
        ) {
            if (tpl.desc.isNotBlank()) {
                Text(tpl.desc, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            LabeledField(
                value = state.installName,
                onValueChange = { vm.setInstallName(it) },
                label = "实例名称 *",
                placeholder = "如 my-app-01",
                supportingText = "3-40 位小写字母、数字或短横线，首尾须为字母或数字",
                enabled = !state.installBusy,
            )
            LabeledField(
                value = state.installVersion,
                onValueChange = { vm.setInstallVersion(it) },
                label = "版本",
                placeholder = tpl.default_version.ifBlank { "默认版本" },
                enabled = !state.installBusy,
            )
            tpl.params.forEach { p ->
                key(p.key) {
                    val isSecret = p.key.lowercase().let { k ->
                        k.contains("pass") || k.contains("pwd") || k.contains("secret") ||
                            k.contains("token") || k.contains("key")
                    }
                    LabeledField(
                        value = state.installParams[p.key].orEmpty(),
                        onValueChange = { v -> vm.setInstallParam(p.key, v) },
                        label = p.label.ifBlank { p.key } + if (p.required) " *" else "",
                        isPassword = isSecret,
                        supportingText = if (p.required) "必填参数" else null,
                        enabled = !state.installBusy,
                    )
                }
            }
            Text(
                text = "安装为后台长任务，提交后可在「已安装」标签页刷新查看状态。",
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }

    // ---- 卸载确认（含 removeData 勾选） ----
    state.uninstallTarget?.let { item ->
        val id = item.app.id
        val busy = id in state.busyIds
        FormDialog(
            title = "卸载 ${dispName(item.app)}？",
            onDismiss = { vm.closeUninstall() },
            onConfirm = { vm.confirmUninstall() },
            confirmText = "确认卸载",
            danger = true,
            busy = busy,
        ) {
            Text(
                text = "将卸载应用 ${dispName(item.app)}（${item.app.app_key}）。若该组件正被面板站点依赖，会进一步要求确认是否强制卸载。",
                fontSize = 13.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clickable(enabled = !busy) { vm.setUninstallRemoveData(!state.uninstallRemoveData) },
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Checkbox(
                    checked = state.uninstallRemoveData,
                    onCheckedChange = { v -> vm.setUninstallRemoveData(v) },
                    enabled = !busy,
                )
                Spacer(Modifier.width(4.dp))
                Text(
                    text = "同时删除数据（不可恢复）",
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    color = if (state.uninstallRemoveData) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface,
                )
            }
            if (state.uninstallRemoveData) {
                ErrorBanner("已勾选删除数据：应用数据库、配置与持久化目录将被一并清除，操作不可撤销！")
            }
        }
    }

    // ---- 二段式强卸确认：仅 AppInUseException 进入，展示后端真实原因（①） ----
    state.strongUninstallTarget?.let { item ->
        ConfirmDialog(
            title = "强制卸载 ${dispName(item.app)}？",
            message = buildString {
                append(state.strongUninstallReason.ifBlank { "面板正在使用该应用，依赖保护阻止了普通卸载。" })
                append("\n\n强制卸载可能导致面板域名或关联网站无法访问，请确认了解风险后再继续。")
                if (state.strongRemoveData) append("\n（已选择同时删除应用数据）")
            },
            confirmText = "强制卸载",
            danger = true,
            busy = item.app.id in state.busyIds,
            onConfirm = { vm.confirmStrongUninstall() },
            onDismiss = { vm.dismissStrongUninstall() },
        )
    }

    // ---- 停止 / 重启确认 ----
    state.pendingActionApp?.let { item ->
        val action = state.pendingAction
        ConfirmDialog(
            title = if (action == "stop") "停止应用？" else "重启应用？",
            message = if (action == "stop") {
                "确定停止应用「${dispName(item.app)}」吗？停止后其提供的网站或服务将暂时不可用。"
            } else {
                "确定重启应用「${dispName(item.app)}」吗？重启过程中服务会短暂中断。"
            },
            confirmText = if (action == "stop") "停止" else "重启",
            danger = action == "stop",
            busy = item.app.id in state.busyIds,
            onConfirm = { vm.confirmPendingAction() },
            onDismiss = { vm.cancelPendingAction() },
        )
    }

    // ---- 应用日志弹窗 ----
    state.logsTarget?.let { item ->
        AlertDialog(
            onDismissRequest = { vm.closeAppLogs() },
            title = {
                Text(
                    "应用日志 · ${dispName(item.app)}",
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.End,
                    ) {
                        TextButton(onClick = { vm.reloadAppLogs() }, enabled = !state.appLogLoading) {
                            Text("刷新日志", fontSize = 13.sp)
                        }
                    }
                    if (state.appLogLoading) LinearProgressIndicator(Modifier.fillMaxWidth())
                    if (!state.appLogErr.isNullOrBlank()) {
                        ErrorBanner(state.appLogErr!!)
                        TextButton(onClick = { vm.reloadAppLogs() }) { Text("重试") }
                    }
                    CodeBlock(text = state.appLogText, maxHeight = 360.dp)
                }
            },
            confirmButton = {
                TextButton(onClick = { vm.closeAppLogs() }) { Text("关闭") }
            },
        )
    }

    // ---- 登录信息弹窗：密码掩码+眼睛+复制、复制链接/浏览器打开、关闭即清敏感 state ----
    state.loginTarget?.let { item ->
        val context = LocalContext.current
        val clipboard = LocalClipboardManager.current
        AlertDialog(
            onDismissRequest = { vm.closeLoginInfo() },
            title = {
                Text(
                    "登录信息 · ${dispName(item.app)}",
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    if (state.loginLoading) {
                        Column(
                            modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            CircularProgressIndicator(Modifier.size(26.dp), strokeWidth = 2.5.dp)
                            Spacer(Modifier.height(10.dp))
                            Text("正在获取登录信息…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                    if (!state.loginErr.isNullOrBlank()) {
                        ErrorBanner(state.loginErr!!)
                        TextButton(onClick = { vm.retryLoginInfo() }) { Text("重试获取") }
                    }
                    val info = state.loginInfo
                    if (info != null) {
                        var passVisible by remember(item.app.id) { mutableStateOf(false) }
                        val url = info.login_url.trim()
                        val canOpen = isSafeHttpUrl(url)

                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text("访问地址", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            Text(
                                text = url.ifBlank { "（该应用未上报访问地址）" },
                                fontSize = 13.sp,
                                fontFamily = MonoFont,
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                ActionChip(
                                    text = "复制链接",
                                    onClick = {
                                        clipboard.setText(AnnotatedString(url))
                                        vm.toast("链接已复制", NoticeKind.Success)
                                    },
                                    enabled = url.isNotBlank(),
                                )
                                ActionChip(
                                    text = "用浏览器打开",
                                    onClick = {
                                        if (canOpen) {
                                            try {
                                                val uri = Uri.parse(url)
                                                context.startActivity(Intent(Intent.ACTION_VIEW, uri))
                                            } catch (e: ActivityNotFoundException) {
                                                vm.toast("未找到可打开该链接的浏览器", NoticeKind.Error)
                                            } catch (e: Exception) {
                                                vm.toast("无法打开链接：${e.message ?: "未知错误"}", NoticeKind.Error)
                                            }
                                        } else {
                                            vm.toast("链接格式无效（仅允许 http/https 地址）", NoticeKind.Error)
                                        }
                                    },
                                    primary = canOpen,
                                    enabled = canOpen,
                                )
                            }
                        }

                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f),
                        ) {
                            Column(Modifier.fillMaxWidth().padding(10.dp)) {
                                Text("用户名", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(
                                        text = info.login_user.ifBlank { "（未上报）" },
                                        fontSize = 14.sp,
                                        fontFamily = MonoFont,
                                        color = MaterialTheme.colorScheme.onSurface,
                                        modifier = Modifier.weight(1f),
                                    )
                                    if (info.login_user.isNotBlank()) {
                                        TextButton(onClick = {
                                            clipboard.setText(AnnotatedString(info.login_user))
                                            vm.toast("用户名已复制", NoticeKind.Success)
                                        }) { Text("复制", fontSize = 12.sp) }
                                    }
                                }
                            }
                        }

                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f),
                        ) {
                            Column(Modifier.fillMaxWidth().padding(start = 10.dp, end = 4.dp, top = 8.dp, bottom = 8.dp)) {
                                Text("密码", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(
                                        text = when {
                                            info.login_pass.isBlank() -> "（未上报）"
                                            passVisible -> info.login_pass
                                            else -> "••••••••"
                                        },
                                        fontSize = 14.sp,
                                        fontFamily = MonoFont,
                                        fontWeight = FontWeight.Medium,
                                        color = MaterialTheme.colorScheme.onSurface,
                                        modifier = Modifier.weight(1f),
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                    IconButton(
                                        onClick = { passVisible = !passVisible },
                                        enabled = info.login_pass.isNotBlank(),
                                        modifier = Modifier.size(36.dp),
                                    ) {
                                        Icon(
                                            imageVector = if (passVisible) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                                            contentDescription = if (passVisible) "隐藏密码" else "显示密码",
                                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                            modifier = Modifier.size(18.dp),
                                        )
                                    }
                                    TextButton(
                                        onClick = {
                                            clipboard.setText(AnnotatedString(info.login_pass))
                                            vm.toast("密码已复制，请注意保密", NoticeKind.Success)
                                        },
                                        enabled = info.login_pass.isNotBlank(),
                                    ) { Text("复制", fontSize = 12.sp) }
                                }
                            }
                        }

                        if (info.login_hint.isNotBlank()) {
                            Surface(
                                shape = RoundedCornerShape(8.dp),
                                color = CluTheme.semantic.warningSoft,
                            ) {
                                Text(
                                    text = info.login_hint,
                                    fontSize = 12.sp,
                                    lineHeight = 17.sp,
                                    color = CluTheme.semantic.warning,
                                    modifier = Modifier.padding(10.dp),
                                )
                            }
                        }
                        Text(
                            text = "敏感凭据仅在弹窗内展示，关闭后自动从页面状态清除。",
                            fontSize = 11.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { vm.closeLoginInfo() }) { Text("关闭") }
            },
        )
    }
}

private fun isSafeHttpUrl(raw: String): Boolean {
    if (raw.isBlank()) return false
    val uri = runCatching { Uri.parse(raw) }.getOrNull() ?: return false
    val scheme = uri.scheme?.lowercase() ?: return false
    return (scheme == "http" || scheme == "https") && !uri.host.isNullOrBlank()
}

private fun dispName(a: AppInst): String = a.name.ifBlank { a.app_key.ifBlank { "应用 #${a.id}" } }

private fun kindIcon(kind: String): ImageVector = when {
    kind.contains("web", ignoreCase = true) || kind.contains("site", ignoreCase = true) -> Icons.Outlined.Language
    kind.contains("runtime", ignoreCase = true) || kind.contains("php", ignoreCase = true) -> Icons.Outlined.Code
    kind.contains("db", ignoreCase = true) || kind.contains("sql", ignoreCase = true) -> Icons.Outlined.Storage
    kind.contains("tool", ignoreCase = true) || kind.contains("sys", ignoreCase = true) -> Icons.Outlined.Build
    else -> Icons.Outlined.Extension
}

@Composable
private fun TemplateCard(tpl: AppTemplate, onInstall: () -> Unit) {
    PanelCard {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                modifier = Modifier
                    .size(36.dp)
                    .background(MaterialTheme.colorScheme.primaryContainer, RoundedCornerShape(10.dp)),
                contentAlignment = Alignment.Center,
            ) {
                Icon(
                    imageVector = kindIcon(tpl.kind),
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.size(19.dp),
                )
            }
            Spacer(Modifier.width(10.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    text = tpl.name.ifBlank { tpl.key },
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = tpl.key,
                    fontSize = 11.sp,
                    fontFamily = MonoFont,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            ActionChip(text = "安装", onClick = onInstall, primary = true)
        }
        if (tpl.desc.isNotBlank()) {
            Spacer(Modifier.height(8.dp))
            Text(
                text = tpl.desc,
                fontSize = 12.sp,
                lineHeight = 17.sp,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Spacer(Modifier.height(8.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            if (tpl.kind.isNotBlank()) StatusBadge(text = tpl.kind, tone = BadgeTone.Neutral)
            StatusBadge(text = "版本 ${tpl.default_version.ifBlank { "-" }}", tone = BadgeTone.Info)
        }
    }
}

private fun appStatusTone(status: String, item: InstalledApp): BadgeTone {
    val s = status.lowercase()
    if (item.app.tool || item.app.kind == "script") return BadgeTone.Info
    return when {
        s.startsWith("active") || s == "up" || s.startsWith("up ") || s.contains("running") || s.contains("运行中") -> BadgeTone.Success
        s.startsWith("inactive") || s.startsWith("exited") || s.contains("stopped") || s.contains("已停止") -> BadgeTone.Neutral
        s.contains("failed") || s.contains("dead") || s.contains("error") -> BadgeTone.Danger
        s.contains("installing") || s.contains("upgrading") || s.contains("restarting") || s.contains("starting") -> BadgeTone.Warning
        s.contains("unknown") || s.contains("未知") -> BadgeTone.Warning
        else -> BadgeTone.Neutral
    }
}

@Composable
private fun InstalledAppCard(
    item: InstalledApp,
    busy: Boolean,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onRestart: () -> Unit,
    onLogs: () -> Unit,
    onLoginInfo: () -> Unit,
    onUpgrade: () -> Unit,
    onUninstall: () -> Unit,
) {
    val a = item.app
    PanelCard(contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = kindIcon(a.kind),
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(20.dp),
            )
            Spacer(Modifier.width(8.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    text = dispName(a),
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = a.app_key,
                    fontSize = 11.sp,
                    fontFamily = MonoFont,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Spacer(Modifier.width(6.dp))
            StatusBadge(
                text = item.status.ifBlank { "未知" },
                tone = appStatusTone(item.status, item),
            )
        }

        Spacer(Modifier.height(8.dp))
        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            StatusBadge(text = "版本 ${a.version.ifBlank { "-" }}", tone = BadgeTone.Info)
            if (a.kind.isNotBlank()) StatusBadge(text = a.kind, tone = BadgeTone.Neutral)
        }

        Spacer(Modifier.height(10.dp))
        if (busy) {
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.padding(vertical = 4.dp)) {
                CircularProgressIndicator(Modifier.size(14.dp), strokeWidth = 2.dp)
                Spacer(Modifier.width(8.dp))
                Text("操作执行中，请稍候…", fontSize = 12.sp, color = MaterialTheme.colorScheme.primary)
            }
            Spacer(Modifier.height(6.dp))
        }
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            ActionChip(text = "启动", onClick = onStart, enabled = !busy, primary = true)
            ActionChip(text = "停止", onClick = onStop, enabled = !busy)
            ActionChip(text = "重启", onClick = onRestart, enabled = !busy)
            ActionChip(text = "日志", onClick = onLogs, enabled = !busy)
            ActionChip(text = "登录信息", onClick = onLoginInfo, enabled = !busy)
            ActionChip(text = "升级", onClick = onUpgrade, enabled = !busy)
            ActionChip(text = "卸载", onClick = onUninstall, enabled = !busy, danger = true)
        }
    }
}

@Composable
private fun ListLoading(text: String) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(vertical = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        CircularProgressIndicator(Modifier.size(26.dp), strokeWidth = 2.5.dp)
        Spacer(Modifier.height(8.dp))
        Text(text, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
