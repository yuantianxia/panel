package cn.clupanel.panel.ui.feature.files

import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ArrowUpward
import androidx.compose.material.icons.outlined.CloudUpload
import androidx.compose.material.icons.outlined.CreateNewFolder
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.MoreVert
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.humanSize
import cn.clupanel.panel.data.FileEntry
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme

private val TEXT_EXTENSIONS = setOf(
    "txt", "conf", "cnf", "cfg", "ini", "json", "yml", "yaml", "xml", "sh", "bash",
    "properties", "log", "env", "nginx", "service", "py", "php", "js", "ts", "css",
    "html", "htm", "md", "toml", "sql", "csv", "conf.example", "service",
)

private fun isTextEditable(entry: FileEntry): Boolean {
    if (entry.is_dir || entry.size > 2_000_000L) return false
    val name = entry.name.lowercase()
    if (name.startsWith(".") && '.' !in name.drop(1)) return true // .env / .htaccess 等点文件
    val ext = name.substringAfterLast('.', "")
    return ext.isEmpty() || ext in TEXT_EXTENSIONS
}

@Composable
fun FilesScreen(server: ServerInfo, onNavigate: (Routes) -> Unit) {
    val vm: FilesViewModel = screenViewModel(key = "files-${server.host}") { FilesViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val appContext = LocalContext.current.applicationContext

    var menuFor by remember { mutableStateOf<FileEntry?>(null) }
    var mkdirOpen by remember { mutableStateOf(false) }
    var mkdirInput by remember { mutableStateOf("") }
    var renameTarget by remember { mutableStateOf<FileEntry?>(null) }
    var renameInput by remember { mutableStateOf("") }
    var deleteTarget by remember { mutableStateOf<FileEntry?>(null) }

    val uploadLauncher = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri != null) vm.uploadUri(appContext, uri, vm.ui.value.currentPath)
    }
    val downloadLauncher = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("*/*")) { uri ->
        val target = vm.ui.value.downloadCandidate
        if (uri != null && target != null) {
            vm.downloadToUri(appContext, target.path, uri)
        } else {
            vm.clearDownloadCandidate()
        }
    }

    BackHandler(enabled = ui.currentPath != "/" || menuFor != null) {
        if (menuFor != null) menuFor = null else vm.goUp()
    }

    PageScaffold(
        title = "文件管理",
        subtitle = ui.currentPath,
        onBack = null,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            if (ui.uploading || ui.downloadingName != null) {
                CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                Spacer(Modifier.width(4.dp))
            }
            IconButton(onClick = { vm.refresh() }, enabled = !ui.uploading && ui.downloadingName == null) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
            IconButton(
                onClick = { uploadLauncher.launch("*/*") },
                enabled = !ui.uploading && ui.downloadingName == null,
            ) {
                Icon(Icons.Outlined.CloudUpload, contentDescription = "上传")
            }
            IconButton(onClick = {
                mkdirInput = ""
                vm.clearDialogError()
                mkdirOpen = true
            }) {
                Icon(Icons.Outlined.CreateNewFolder, contentDescription = "新建文件夹")
            }
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            // 面包屑与上级返回
            Surface(color = MaterialTheme.colorScheme.surface, tonalElevation = 0.dp) {
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 8.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    if (ui.currentPath != "/") {
                        IconButton(onClick = { vm.goUp() }, modifier = Modifier.size(32.dp)) {
                            Icon(Icons.Outlined.ArrowUpward, contentDescription = "返回上级", modifier = Modifier.size(18.dp))
                        }
                        Spacer(Modifier.width(2.dp))
                    }
                    Text(
                        "根目录",
                        fontSize = 13.sp,
                        fontWeight = if (ui.currentPath == "/") FontWeight.SemiBold else FontWeight.Normal,
                        color = if (ui.currentPath == "/") MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.clickable { vm.openPath("/") }.padding(horizontal = 6.dp, vertical = 4.dp),
                    )
                    val segs = ui.currentPath.trim('/').split('/').filter { it.isNotBlank() }
                    segs.forEachIndexed { idx, seg ->
                        val segPath = "/" + segs.take(idx + 1).joinToString("/")
                        Text("/", fontSize = 13.sp, color = MaterialTheme.colorScheme.outline)
                        Text(
                            seg,
                            fontSize = 13.sp,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            fontWeight = if (idx == segs.lastIndex) FontWeight.SemiBold else FontWeight.Normal,
                            color = if (idx == segs.lastIndex) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.clickable { vm.openPath(segPath) }.padding(horizontal = 4.dp, vertical = 4.dp),
                        )
                    }
                }
            }

            Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (ui.uploading) {
                    PanelCard(contentPadding = 12.dp) {
                        val pct = if (ui.uploadTotal > 0) (ui.uploadSent.toFloat() / ui.uploadTotal).coerceIn(0f, 1f) else null
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(
                                "正在上传 ${ui.uploadName} · ${humanSize(ui.uploadSent)}${if (ui.uploadTotal > 0) " / ${humanSize(ui.uploadTotal)}" else ""}",
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurface,
                                modifier = Modifier.weight(1f),
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        Spacer(Modifier.height(8.dp))
                        if (pct != null) LinearProgressIndicator(progress = { pct }, modifier = Modifier.fillMaxWidth()) else LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                    }
                }
                ui.downloadingName?.let { name ->
                    PanelCard(contentPadding = 12.dp) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                            Spacer(Modifier.width(8.dp))
                            Text(
                                "正在下载 $name" + if (ui.downloadSent > 0) "（${humanSize(ui.downloadSent)}${if (ui.downloadTotal > 0) " / ${humanSize(ui.downloadTotal)}" else ""}）" else "",
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                        if (ui.downloadTotal > 0) {
                            Spacer(Modifier.size(6.dp))
                            LinearProgressIndicator(
                                progress = { (ui.downloadSent.toFloat() / ui.downloadTotal).coerceIn(0f, 1f) },
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }
                if (ui.error != null && !ui.loading) {
                    ErrorBanner(ui.error!!)
                }
            }

            Box(Modifier.weight(1f).fillMaxWidth()) {
                when {
                    ui.loading && ui.items.isEmpty() -> LoadingBox()
                    ui.items.isEmpty() && ui.error == null -> EmptyView(title = "空目录", subtitle = ui.currentPath)
                    ui.items.isEmpty() && ui.error != null -> ErrorView(ui.error!!, onRetry = { vm.load() })
                    else -> LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 10.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        items(ui.items, key = { it.path }) { entry ->
                            FileRow(
                                entry = entry,
                                menuExpanded = menuFor?.path == entry.path,
                                onClick = {
                                    if (entry.is_dir) vm.openPath(entry.path)
                                    else if (isTextEditable(entry)) onNavigate(Routes.Editor(entry.path))
                                    else menuFor = entry
                                },
                                onMoreClick = { menuFor = entry },
                                onDismissMenu = { if (menuFor?.path == entry.path) menuFor = null },
                                onEdit = {
                                    menuFor = null
                                    onNavigate(Routes.Editor(entry.path))
                                },
                                onDownload = {
                                    menuFor = null
                                    vm.requestDownload(entry)
                                    downloadLauncher.launch(entry.name)
                                },
                                onRename = {
                                    menuFor = null
                                    vm.clearDialogError()
                                    renameInput = entry.name
                                    renameTarget = entry
                                },
                                onDelete = {
                                    menuFor = null
                                    deleteTarget = entry
                                },
                            )
                        }
                    }
                }
            }
        }
    }

    if (mkdirOpen) {
        FormDialog(
            title = "新建文件夹",
            onDismiss = { mkdirOpen = false; vm.clearDialogError() },
            onConfirm = { vm.mkdir(mkdirInput) { mkdirOpen = false } },
            confirmText = "创建",
            busy = ui.busy,
            errorText = ui.dialogError,
        ) {
            LabeledField(
                value = mkdirInput,
                onValueChange = { mkdirInput = it; vm.clearDialogError() },
                label = "文件夹名称",
                singleLine = true,
            )
        }
    }

    renameTarget?.let { target ->
        FormDialog(
            title = "重命名",
            onDismiss = { renameTarget = null; vm.clearDialogError() },
            onConfirm = { vm.rename(target, renameInput) { renameTarget = null } },
            busy = ui.busy,
            errorText = ui.dialogError,
        ) {
            LabeledField(
                value = renameInput,
                onValueChange = { renameInput = it; vm.clearDialogError() },
                label = "新名称",
                singleLine = true,
            )
        }
    }

    deleteTarget?.let { target ->
        ConfirmDialog(
            title = "删除「${target.name}」？",
            message = if (target.is_dir) "将删除目录及其内容（路径 ${target.path}）。" else "将删除文件（路径 ${target.path}），操作不可撤销。",
            confirmText = "删除",
            danger = true,
            busy = ui.busy,
            onConfirm = { vm.delete(target) { deleteTarget = null } },
            onDismiss = { deleteTarget = null },
        )
    }

    ui.pendingUpload?.let { p ->
        ConfirmDialog(
            title = "覆盖同名文件？",
            message = "目录 ${p.dir} 下已存在同名文件「${p.displayName}」（${humanSize(p.size)}），上传将覆盖远端文件。",
            confirmText = "覆盖",
            danger = true,
            busy = ui.uploading,
            onConfirm = { vm.confirmPendingUpload() },
            onDismiss = { vm.cancelPendingUpload() },
        )
    }
}

@Composable
private fun FileRow(
    entry: FileEntry,
    menuExpanded: Boolean,
    onClick: () -> Unit,
    onMoreClick: () -> Unit,
    onDismissMenu: () -> Unit,
    onEdit: () -> Unit,
    onDownload: () -> Unit,
    onRename: () -> Unit,
    onDelete: () -> Unit,
) {
    val sem = CluTheme.semantic
    PanelCard(contentPadding = 12.dp) {
        Row(
            Modifier.fillMaxWidth().clickable(onClick = onClick),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Surface(
                shape = RoundedCornerShape(10.dp),
                color = if (entry.is_dir) sem.warningSoft else MaterialTheme.colorScheme.primaryContainer,
                modifier = Modifier.size(40.dp),
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(
                        imageVector = if (entry.is_dir) Icons.Outlined.Folder else Icons.Outlined.Description,
                        contentDescription = null,
                        tint = if (entry.is_dir) sem.warning else MaterialTheme.colorScheme.primary,
                        modifier = Modifier.size(22.dp),
                    )
                }
            }
            Spacer(Modifier.width(12.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    entry.name,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Spacer(Modifier.size(2.dp))
                Text(
                    if (entry.is_dir) "目录 · ${entry.mode.ifBlank { "-" }}" else "${humanSize(entry.size)} · ${entry.mode} · ${fmtTime(entry.mtime)}",
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Box {
                IconButton(onClick = onMoreClick) {
                    Icon(Icons.Outlined.MoreVert, contentDescription = "更多操作", tint = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                DropdownMenu(expanded = menuExpanded, onDismissRequest = onDismissMenu) {
                    if (!entry.is_dir && isTextEditable(entry)) {
                        DropdownMenuItem(text = { Text("编辑") }, onClick = onEdit)
                    }
                    if (!entry.is_dir) {
                        DropdownMenuItem(text = { Text("下载") }, onClick = onDownload)
                    }
                    DropdownMenuItem(text = { Text("重命名") }, onClick = onRename)
                    DropdownMenuItem(
                        text = { Text("删除", color = MaterialTheme.colorScheme.error) },
                        onClick = onDelete,
                    )
                }
            }
        }
    }
}
