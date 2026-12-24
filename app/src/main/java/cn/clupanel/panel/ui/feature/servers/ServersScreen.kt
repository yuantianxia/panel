package cn.clupanel.panel.ui.feature.servers

import androidx.compose.foundation.background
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
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.outlined.Add
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material.icons.outlined.Key
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material.icons.outlined.SystemUpdate
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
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
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.session.SessionManager
import cn.clupanel.panel.core.update.AppUpdater
import cn.clupanel.panel.core.update.downloadAppUpdate
import cn.clupanel.panel.core.update.launchApkInstaller
import cn.clupanel.panel.core.util.friendlyError
import cn.clupanel.panel.core.util.shortHost
import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.data.UpdateInfo
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.navigation.SCAN_PURPOSE_GLOBAL
import cn.clupanel.panel.ui.theme.CluTheme
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import android.content.Context

data class ServersUiState(
    val update: UpdateInfo? = null,
    val checkingUpdate: Boolean = false,
    val downloadingUpdate: Boolean = false,
    val updateProgress: Int = 0,
    val confirmUnverifiedDownload: Boolean = false,
)

class ServersViewModel : BaseViewModel() {
    private val _ui = MutableStateFlow(ServersUiState())
    val ui: StateFlow<ServersUiState> = _ui.asStateFlow()

    init {
        checkUpdate()
    }

    fun checkUpdate() {
        if (_ui.value.checkingUpdate) return
        viewModelScope.launch {
            _ui.update { it.copy(checkingUpdate = true) }
            when (val r = safeCall { AppUpdater.checkPublic() }) {
                is ApiResult.Success -> _ui.update {
                    it.copy(
                        update = r.value.takeIf { info -> info.has_update && info.apk_url.isNotBlank() },
                        checkingUpdate = false,
                    )
                }
                is ApiResult.Failure -> _ui.update { it.copy(checkingUpdate = false) }
            }
        }
    }

    fun requestUpdate(context: Context) {
        val info = _ui.value.update ?: return
        if (_ui.value.downloadingUpdate) return
        if (info.sha256.isBlank()) {
            _ui.update { it.copy(confirmUnverifiedDownload = true) }
        } else {
            startDownload(context.applicationContext, info)
        }
    }

    fun dismissUnverifiedConfirm() {
        _ui.update { it.copy(confirmUnverifiedDownload = false) }
    }

    fun confirmUnverifiedDownload(context: Context) {
        val info = _ui.value.update ?: return
        _ui.update { it.copy(confirmUnverifiedDownload = false) }
        if (!_ui.value.downloadingUpdate) startDownload(context.applicationContext, info)
    }

    private fun startDownload(context: Context, info: UpdateInfo) {
        viewModelScope.launch {
            _ui.update { it.copy(downloadingUpdate = true, updateProgress = 0) }
            val result = downloadAppUpdate(context, info.apk_url, info.sha256) { p ->
                _ui.update { it.copy(updateProgress = p.coerceIn(0, 100)) }
            }
            result.onSuccess { apk ->
                _ui.update { it.copy(downloadingUpdate = false, updateProgress = 100) }
                runCatching { launchApkInstaller(context, apk) }
                    .onSuccess { toast("更新包已就绪，请在系统安装器中确认", NoticeKind.Success) }
                    .onFailure { e -> toast("无法启动安装器：${friendlyError(e)}", NoticeKind.Error) }
            }.onFailure { e ->
                _ui.update { it.copy(downloadingUpdate = false, updateProgress = 0) }
                toast("更新下载失败：${friendlyError(e)}", NoticeKind.Error)
            }
        }
    }

    fun renameServer(server: ServerInfo, newName: String) {
        ServerStore.upsert(server.host, server.entrance, newName.trim())
        toast("服务器备注已更新", NoticeKind.Success)
    }

    fun resetPin(host: String) {
        ServerStore.resetPin(host)
        Http.invalidate(host)
        toast("已重置证书信任指纹，下次连接将重新记录", NoticeKind.Success)
    }

    fun removeServer(host: String) {
        ServerStore.remove(host)
        Http.invalidate(host)
        toast("已删除本机服务器记录", NoticeKind.Success)
    }
}

@Composable
fun ServersScreen(onNavigate: (Routes) -> Unit) {
    val vm: ServersViewModel = screenViewModel(key = "servers-home") { ServersViewModel() }
    val servers by ServerStore.servers.collectAsStateWithLifecycle()
    val ui by vm.ui.collectAsStateWithLifecycle()
    val context = LocalContext.current.applicationContext

    var renaming by remember { mutableStateOf<ServerInfo?>(null) }
    var renameText by remember { mutableStateOf("") }
    var renameError by remember { mutableStateOf<String?>(null) }
    var resettingPin by remember { mutableStateOf<ServerInfo?>(null) }
    var deleting by remember { mutableStateOf<ServerInfo?>(null) }

    PageScaffold(
        title = "云枢面板",
        onBack = null,
        subtitle = "选择服务器进入工作台",
        vm = vm,
        actions = {
            IconButton(onClick = { onNavigate(Routes.Scanner(SCAN_PURPOSE_GLOBAL)) }) {
                Icon(Icons.Outlined.QrCodeScanner, contentDescription = "扫码")
            }
            IconButton(onClick = { onNavigate(Routes.AddServer) }) {
                Icon(Icons.Outlined.Add, contentDescription = "添加服务器")
            }
        },
    ) { pad ->
        LazyColumn(
            modifier = Modifier
                .fillMaxSize()
                .padding(pad),
            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item(key = "brand") {
                PanelCard {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Box(
                            modifier = Modifier
                                .size(44.dp)
                                .background(MaterialTheme.colorScheme.primaryContainer, RoundedCornerShape(12.dp)),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(
                                Icons.Outlined.Dns,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(24.dp),
                            )
                        }
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text("云枢面板", fontSize = 20.sp, fontWeight = FontWeight.Bold)
                            Text(
                                if (servers.isEmpty()) "选择服务器进入工作台" else "共 ${servers.size} 台服务器 · 选择服务器进入工作台",
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    Spacer(Modifier.height(14.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        OutlinedButton(
                            onClick = { onNavigate(Routes.Scanner(SCAN_PURPOSE_GLOBAL)) },
                            modifier = Modifier.weight(1f),
                        ) {
                            Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("扫码绑定")
                        }
                        Button(
                            onClick = { onNavigate(Routes.AddServer) },
                            modifier = Modifier.weight(1f),
                        ) {
                            Icon(Icons.Outlined.Add, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("添加服务器")
                        }
                    }
                }
            }

            val info = ui.update
            if (info != null && info.has_update) {
                item(key = "app-update") {
                    PanelCard {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Icon(
                                Icons.Outlined.SystemUpdate,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier.size(20.dp),
                            )
                            Spacer(Modifier.width(8.dp))
                            Column(Modifier.weight(1f)) {
                                Text("发现新版本 v${info.latest}", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                                Text("当前版本 v${info.current}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                        if (info.notes.isNotBlank()) {
                            Spacer(Modifier.height(8.dp))
                            Text(
                                info.notes,
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 4,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Spacer(Modifier.height(10.dp))
                        if (ui.downloadingUpdate) {
                            LinearProgressIndicator(
                                progress = { ui.updateProgress / 100f },
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(6.dp),
                            )
                            Spacer(Modifier.height(6.dp))
                            Text("正在下载更新包… ${ui.updateProgress}%", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        } else {
                            Button(onClick = { vm.requestUpdate(context) }, modifier = Modifier.fillMaxWidth()) {
                                Text("立即更新")
                            }
                        }
                    }
                }
            }

            if (servers.isEmpty()) {
                item(key = "empty") {
                    PanelCard {
                        EmptyView(
                            title = "还没有添加服务器",
                            subtitle = "扫描面板 Web 登录页的二维码一键绑定，或手动填写服务器地址",
                            icon = Icons.Outlined.QrCodeScanner,
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(10.dp), modifier = Modifier.fillMaxWidth()) {
                            OutlinedButton(
                                onClick = { onNavigate(Routes.Scanner(SCAN_PURPOSE_GLOBAL)) },
                                modifier = Modifier.weight(1f),
                            ) { Text("扫码绑定") }
                            Button(
                                onClick = { onNavigate(Routes.AddServer) },
                                modifier = Modifier.weight(1f),
                            ) { Text("手动添加") }
                        }
                    }
                }
            } else {
                items(servers, key = { it.host }) { s ->
                    ServerCardItem(
                        server = s,
                        onClick = {
                            when {
                                ServerStore.token(s.host) != null -> {
                                    SessionManager.enter(s)
                                    onNavigate(Routes.Home)
                                }
                                s.bindKey.isNotBlank() -> onNavigate(Routes.BindLogin(s.host, s.bindKey))
                                else -> onNavigate(Routes.Login(s.host))
                            }
                        },
                        onRename = {
                            renaming = s
                            renameText = s.name.ifBlank { shortHost(s.host) }
                            renameError = null
                        },
                        onResetPin = { resettingPin = s },
                        onDelete = { deleting = s },
                    )
                }
            }
        }
    }

    renaming?.let { target ->
        FormDialog(
            title = "重命名服务器",
            onDismiss = { renaming = null },
            onConfirm = {
                if (renameText.trim().isEmpty()) {
                    renameError = "备注名称不能为空"
                } else {
                    vm.renameServer(target, renameText)
                    renaming = null
                }
            },
            confirmText = "保存",
            errorText = renameError,
        ) {
            Text(target.host, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, fontFamily = FontFamily.Monospace)
            LabeledField(value = renameText, onValueChange = { renameText = it; renameError = null }, label = "备注名称")
        }
    }

    resettingPin?.let { target ->
        ConfirmDialog(
            title = "重置证书信任指纹",
            message = "将清除 ${target.host} 已固定的 TOFU 证书指纹，下次连接时重新记录首次证书指纹。请确认服务器证书确已更换，谨防中间人攻击。",
            confirmText = "重置信任",
            danger = true,
            onConfirm = {
                vm.resetPin(target.host)
                resettingPin = null
            },
            onDismiss = { resettingPin = null },
        )
    }

    deleting?.let { target ->
        ConfirmDialog(
            title = "删除服务器",
            message = "将删除 ${target.host} 的本机记录与登录令牌，只删除本机数据，不影响面板本身。",
            confirmText = "删除",
            danger = true,
            onConfirm = {
                vm.removeServer(target.host)
                deleting = null
            },
            onDismiss = { deleting = null },
        )
    }

    if (ui.confirmUnverifiedDownload) {
        ConfirmDialog(
            title = "缺少 SHA256 校验信息",
            message = "当前版本未提供安装包 SHA256 校验值，下载后将跳过完整性哈希校验。请确认更新来源可信后再继续。",
            confirmText = "仍要下载",
            onConfirm = { vm.confirmUnverifiedDownload(context) },
            onDismiss = { vm.dismissUnverifiedConfirm() },
        )
    }
}

@Composable
private fun ServerCardItem(
    server: ServerInfo,
    onClick: () -> Unit,
    onRename: () -> Unit,
    onResetPin: () -> Unit,
    onDelete: () -> Unit,
) {
    val hasToken = ServerStore.token(server.host) != null
    val (badgeText, badgeTone) = when {
        hasToken -> "已登录 · 免密进入" to BadgeTone.Success
        server.bindKey.isNotBlank() -> "免密绑定" to BadgeTone.Info
        else -> "需登录" to BadgeTone.Neutral
    }
    PanelCard(onClick = onClick) {
        Row(verticalAlignment = Alignment.Top) {
            Column(Modifier.weight(1f)) {
                Text(
                    server.name.ifBlank { shortHost(server.host) },
                    fontSize = 16.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.height(4.dp))
                Text(
                    server.host,
                    fontSize = 12.sp,
                    fontFamily = FontFamily.Monospace,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Box {
                var menuOpen by remember { mutableStateOf(false) }
                IconButton(onClick = { menuOpen = true }, modifier = Modifier.size(36.dp)) {
                    Icon(Icons.Filled.MoreVert, contentDescription = "更多", tint = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                DropdownMenu(expanded = menuOpen, onDismissRequest = { menuOpen = false }) {
                    DropdownMenuItem(
                        text = { Text("重命名备注") },
                        leadingIcon = { Icon(Icons.Outlined.Edit, contentDescription = null, modifier = Modifier.size(18.dp)) },
                        onClick = { menuOpen = false; onRename() },
                    )
                    DropdownMenuItem(
                        text = { Text("重置证书信任指纹") },
                        leadingIcon = { Icon(Icons.Outlined.Shield, contentDescription = null, modifier = Modifier.size(18.dp)) },
                        onClick = { menuOpen = false; onResetPin() },
                    )
                    DropdownMenuItem(
                        text = { Text("删除服务器", color = MaterialTheme.colorScheme.error) },
                        leadingIcon = {
                            Icon(Icons.Outlined.Delete, contentDescription = null, tint = MaterialTheme.colorScheme.error, modifier = Modifier.size(18.dp))
                        },
                        onClick = { menuOpen = false; onDelete() },
                    )
                }
            }
        }
        Spacer(Modifier.height(8.dp))
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            StatusBadge(text = badgeText, tone = badgeTone)
            if (server.entrance.isNotBlank()) {
                StatusBadge(text = "入口: ${server.entrance}", tone = BadgeTone.Neutral)
            }
        }
        if (server.certPin.isNotBlank()) {
            Spacer(Modifier.height(8.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Outlined.Shield, contentDescription = null, tint = CluTheme.semantic.success, modifier = Modifier.size(13.dp))
                Spacer(Modifier.width(4.dp))
                Text("已固定证书指纹（TOFU）", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        } else if (server.bindKey.isBlank()) {
            Spacer(Modifier.height(6.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Outlined.Key, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.size(12.dp))
                Spacer(Modifier.width(4.dp))
                Text("点击卡片进入登录", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}
