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
import androidx.compose.foundation.lazy.itemsIndexed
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
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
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
import cn.clupanel.panel.data.api.RecycleItem
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme

private val TEXT_EXTENSIONS = setOf(
    "txt", "conf", "cnf", "cfg", "ini", "json", "yml", "yaml", "xml", "sh", "bash",
    "properties", "log", "env", "nginx", "service", "py", "php", "js", "ts", "css",
    "html", "htm", "md", "toml", "sql", "csv", "conf.example", "service",
)

internal fun isTextEditable(entry: FileEntry): Boolean {
    if (entry.is_dir || entry.size > 2_000_000L) return false
    val name = entry.name.lowercase()
    if (name.startsWith(".") && '.' !in name.drop(1)) return true // .env / .htaccess 等点文件
    val ext = name.substringAfterLast('.', "")
    return ext.isEmpty() || ext in TEXT_EXTENSIONS
}

private fun isArchiveFile(entry: FileEntry): Boolean {
    if (entry.is_dir) return false
    val n = entry.name.lowercase()
    return n.endsWith(".zip") || n.endsWith(".tar.gz") || n.endsWith(".tgz")
}

private fun fmtDeletedAt(raw: String): String {
    if (raw.isBlank() || raw.startsWith("0001-")) return "-"
    return fmtTime(raw, "yyyy-MM-dd HH:mm")
}

private data class CopyMoveRequest(val isMove: Boolean, val paths: List<String>)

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
    var deletePathsConfirm by remember { mutableStateOf<List<String>?>(null) }
    var chmodTarget by remember { mutableStateOf<FileEntry?>(null) }
    var copyMoveRequest by remember { mutableStateOf<CopyMoveRequest?>(null) }
    var searchOpen by remember { mutableStateOf(false) }
    var recycleClearAll by remember { mutableStateOf<Boolean?>(null) }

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

    BackHandler(enabled = menuFor != null || ui.selectMode || ui.mode == 1 || ui.currentPath != "/") {
        when {
            menuFor != null -> menuFor = null
            ui.selectMode -> vm.setSelectMode(false)
            ui.mode == 1 -> vm.setMode(0)
            else -> vm.goUp()
        }
    }

    PageScaffold(
        title = "文件管理",
        subtitle = if (ui.mode == 1) "回收站" else ui.currentPath,
        onBack = null,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            if (ui.uploading || ui.downloadingName != null || (ui.busy && ui.mode == 0)) {
                CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
                Spacer(Modifier.width(4.dp))
            }
            if (ui.mode == 0) {
                IconButton(onClick = { vm.clearSearch(); searchOpen = true }, enabled = !ui.forbidden) {
                    Icon(Icons.Outlined.Search, contentDescription = "搜索服务器文件")
                }
            }
            IconButton(onClick = { vm.refresh() }, enabled = !ui.uploading && ui.downloadingName == null && !ui.busy) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
            if (ui.mode == 0) {
                IconButton(
                    onClick = { uploadLauncher.launch("*/*") },
                    enabled = !ui.uploading && ui.downloadingName == null && !ui.busy && !ui.forbidden,
                ) {
                    Icon(Icons.Outlined.CloudUpload, contentDescription = "上传")
                }
                IconButton(
                    onClick = {
                        mkdirInput = ""
                        vm.clearDialogError()
                        mkdirOpen = true
                    },
                    enabled = !ui.busy && !ui.forbidden,
                ) {
                    Icon(Icons.Outlined.CreateNewFolder, contentDescription = "新建文件夹")
                }
            }
        },
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            SegmentedTabs(
                options = listOf("浏览", "回收站"),
                selectedIndex = ui.mode,
                onSelect = { vm.setMode(it) },
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp),
            )

            if (ui.mode == 0) {
                // 面包屑与上级返回 + 多选开关
                Surface(color = MaterialTheme.colorScheme.surface, tonalElevation = 0.dp) {
                    Row(
                        Modifier.fillMaxWidth().padding(end = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(
                            Modifier.weight(1f).horizontalScroll(rememberScrollState()).padding(horizontal = 8.dp, vertical = 6.dp),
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
                        Spacer(Modifier.width(6.dp))
                        ActionChip(
                            text = if (ui.selectMode) "退出多选" else "多选",
                            onClick = { vm.setSelectMode(!ui.selectMode) },
                            primary = ui.selectMode,
                            enabled = !ui.forbidden && ui.items.isNotEmpty(),
                        )
                    }
                }
            } else {
                // 回收站批量工具栏
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 6.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    val allSelected = ui.recycleItems.isNotEmpty() && ui.recycleItems.all { it.id in ui.recycleSelectedIds }
                    ActionChip(
                        text = if (allSelected) "取消全选" else "全选",
                        onClick = { vm.toggleSelectAllRecycle() },
                        enabled = ui.recycleItems.isNotEmpty() && !ui.busy,
                    )
                    ActionChip(
                        text = "还原选中 (${ui.recycleSelectedIds.size})",
                        onClick = { vm.restoreRecycle(ui.recycleSelectedIds.toList()) },
                        primary = true,
                        enabled = ui.recycleSelectedIds.isNotEmpty() && !ui.busy,
                    )
                    ActionChip(
                        text = "彻底删除选中",
                        onClick = { recycleClearAll = false },
                        danger = true,
                        enabled = ui.recycleSelectedIds.isNotEmpty() && !ui.busy,
                    )
                    ActionChip(
                        text = "清空回收站",
                        onClick = { recycleClearAll = true },
                        danger = true,
                        enabled = ui.recycleItems.isNotEmpty() && !ui.busy,
                    )
                }
            }

            Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (ui.mode == 0 && ui.uploading) {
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
                if (ui.busy && ui.mode == 0) {
                    Text("正在执行文件操作（压缩/移动等大任务请稍候）…", fontSize = 11.sp, color = MaterialTheme.colorScheme.primary)
                }
                if (ui.error != null && !ui.loading && !ui.forbidden) {
                    ErrorBanner(ui.error!!)
                }
            }

            Box(Modifier.weight(1f).fillMaxWidth()) {
                when {
                    ui.forbidden -> ErrorView(
                        "文件管理仅对管理员与运维（operator）开放\n\n${ui.error ?: "当前角色无文件管理权限"}",
                        onRetry = { vm.load() },
                    )
                    ui.mode == 1 -> when {
                        ui.loading && ui.recycleItems.isEmpty() -> LoadingBox()
                        ui.recycleItems.isEmpty() && ui.error == null -> EmptyView(
                            title = "回收站为空",
                            subtitle = "删除的文件会先移入回收站，可在此还原或彻底清理",
                        )
                        ui.recycleItems.isEmpty() && ui.error != null -> ErrorView(ui.error!!, onRetry = { vm.load() })
                        else -> LazyColumn(
                            modifier = Modifier.fillMaxSize(),
                            contentPadding = PaddingValues(horizontal = 16.dp, vertical = 10.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            itemsIndexed(ui.recycleItems, key = { idx, item -> "${item.path}-${item.id}-$idx" }) { _, item ->
                                RecycleRow(
                                    item = item,
                                    checked = item.id in ui.recycleSelectedIds,
                                    busy = ui.busy,
                                    onToggle = { vm.toggleRecycleSelect(item.id) },
                                    onRestore = { vm.restoreRecycle(listOf(item.id)) },
                                )
                            }
                        }
                    }
                    ui.loading && ui.items.isEmpty() -> LoadingBox()
                    ui.items.isEmpty() && ui.error == null -> EmptyView(title = "空目录", subtitle = ui.currentPath)
                    ui.items.isEmpty() && ui.error != null -> ErrorView(ui.error!!, onRetry = { vm.load() })
                    else -> LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 10.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        itemsIndexed(ui.items, key = { idx, item -> "${item.path}-$idx" }) { _, entry ->
                            FileRow(
                                entry = entry,
                                selectMode = ui.selectMode,
                                selected = entry.path in ui.selectedPaths,
                                menuExpanded = menuFor?.path == entry.path,
                                busy = ui.busy,
                                onClick = {
                                    if (ui.selectMode) {
                                        vm.toggleSelect(entry.path)
                                    } else if (entry.is_dir) {
                                        vm.openPath(entry.path)
                                    } else if (isTextEditable(entry)) {
                                        onNavigate(Routes.Editor(entry.path))
                                    } else {
                                        menuFor = entry
                                    }
                                },
                                onToggleSelect = { vm.toggleSelect(entry.path) },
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
                                onChmod = {
                                    menuFor = null
                                    vm.clearDialogError()
                                    chmodTarget = entry
                                },
                                onCopyTo = {
                                    menuFor = null
                                    vm.clearDialogError()
                                    vm.startDirPicker(ui.currentPath)
                                    copyMoveRequest = CopyMoveRequest(false, listOf(entry.path))
                                },
                                onMoveTo = {
                                    menuFor = null
                                    vm.clearDialogError()
                                    vm.startDirPicker(ui.currentPath)
                                    copyMoveRequest = CopyMoveRequest(true, listOf(entry.path))
                                },
                                onCompressZip = {
                                    menuFor = null
                                    vm.compressPaths(listOf(entry.path), "zip")
                                },
                                onCompressTarGz = {
                                    menuFor = null
                                    vm.compressPaths(listOf(entry.path), "targz")
                                },
                                onDecompress = {
                                    menuFor = null
                                    vm.decompressEntry(entry)
                                },
                                onDelete = {
                                    menuFor = null
                                    deletePathsConfirm = listOf(entry.path)
                                },
                            )
                        }
                    }
                }
            }

            // 多选批量操作栏（放在内容底部，不遮挡主底部 Tab）
            if (ui.selectMode && ui.mode == 0) {
                val selPaths = ui.items.filter { it.path in ui.selectedPaths }.map { it.path }
                val allSelected = ui.items.isNotEmpty() && ui.selectedPaths.containsAll(ui.items.map { it.path })
                Surface(color = MaterialTheme.colorScheme.surface, shadowElevation = 6.dp) {
                    Column(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text("已选 ${selPaths.size} 项", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                            ActionChip(if (allSelected) "取消全选" else "全选", onClick = { vm.toggleSelectAllBrowse() }, enabled = !ui.busy)
                            Spacer(Modifier.width(6.dp))
                            ActionChip("退出", onClick = { vm.setSelectMode(false) }, enabled = !ui.busy)
                        }
                        Row(Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            val enabled = selPaths.isNotEmpty() && !ui.busy
                            ActionChip("压缩 zip", onClick = { vm.compressPaths(selPaths, "zip") }, primary = true, enabled = enabled)
                            ActionChip("压缩 tar.gz", onClick = { vm.compressPaths(selPaths, "targz") }, enabled = enabled)
                            ActionChip("复制", onClick = { vm.clearDialogError(); vm.startDirPicker(ui.currentPath); copyMoveRequest = CopyMoveRequest(false, selPaths) }, enabled = enabled)
                            ActionChip("移动", onClick = { vm.clearDialogError(); vm.startDirPicker(ui.currentPath); copyMoveRequest = CopyMoveRequest(true, selPaths) }, enabled = enabled)
                            ActionChip("删除", onClick = { deletePathsConfirm = selPaths }, danger = true, enabled = enabled)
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

    deletePathsConfirm?.let { paths ->
        ConfirmDialog(
            title = if (paths.size > 1) "删除选中的 ${paths.size} 个项目？" else "删除「${paths.firstOrNull()?.substringAfterLast('/') ?: ""}」？",
            message = "删除后移入回收站（可在「回收站」标签页还原）：\n" +
                paths.take(3).joinToString("\n") + if (paths.size > 3) "\n…等 ${paths.size} 项" else "",
            confirmText = "删除",
            danger = true,
            busy = ui.busy,
            onConfirm = {
                val target = paths
                deletePathsConfirm = null
                vm.deletePaths(target)
            },
            onDismiss = { deletePathsConfirm = null },
        )
    }

    recycleClearAll?.let { all ->
        val count = if (all) ui.recycleItems.size else ui.recycleSelectedIds.size
        ConfirmDialog(
            title = if (all) "清空整个回收站？" else "彻底删除选中的 $count 项？",
            message = "将永久彻底删除 $count 个回收站条目，删除后不可恢复、无法还原！",
            confirmText = "彻底删除",
            danger = true,
            busy = ui.busy,
            onConfirm = {
                recycleClearAll = null
                vm.clearRecycle(all)
            },
            onDismiss = { recycleClearAll = null },
        )
    }

    chmodTarget?.let { target ->
        FileChmodDialog(
            entry = target,
            ui = ui,
            vm = vm,
            onDismiss = { vm.clearDialogError(); chmodTarget = null },
        )
    }

    copyMoveRequest?.let { req ->
        FileCopyMoveDialog(
            isMove = req.isMove,
            paths = req.paths,
            initialDir = ui.currentPath,
            ui = ui,
            vm = vm,
            onDismiss = { vm.clearDialogError(); copyMoveRequest = null },
        )
    }

    if (searchOpen) {
        FileSearchDialog(
            initialDir = ui.currentPath,
            ui = ui,
            vm = vm,
            onOpenDir = { path -> vm.openPath(path) },
            onOpenFile = { entry -> onNavigate(Routes.Editor(entry.path)) },
            onDismiss = { searchOpen = false },
        )
    }

    ui.infoDialog?.let { info ->
        FileInfoAlertDialog(info, onDismiss = { vm.dismissInfoDialog() })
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
    selectMode: Boolean,
    selected: Boolean,
    menuExpanded: Boolean,
    busy: Boolean,
    onClick: () -> Unit,
    onToggleSelect: () -> Unit,
    onMoreClick: () -> Unit,
    onDismissMenu: () -> Unit,
    onEdit: () -> Unit,
    onDownload: () -> Unit,
    onRename: () -> Unit,
    onChmod: () -> Unit,
    onCopyTo: () -> Unit,
    onMoveTo: () -> Unit,
    onCompressZip: () -> Unit,
    onCompressTarGz: () -> Unit,
    onDecompress: () -> Unit,
    onDelete: () -> Unit,
) {
    val sem = CluTheme.semantic
    PanelCard(contentPadding = 12.dp) {
        Row(
            Modifier.fillMaxWidth().clickable(onClick = onClick),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            if (selectMode) {
                Checkbox(checked = selected, onCheckedChange = { onToggleSelect() })
                Spacer(Modifier.width(4.dp))
            } else {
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
            }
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
            if (!selectMode) {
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
                        DropdownMenuItem(text = { Text("重命名") }, onClick = onRename, enabled = !busy)
                        DropdownMenuItem(text = { Text("权限 chmod") }, onClick = onChmod, enabled = !busy)
                        DropdownMenuItem(text = { Text("复制到…") }, onClick = onCopyTo, enabled = !busy)
                        DropdownMenuItem(text = { Text("移动到…") }, onClick = onMoveTo, enabled = !busy)
                        DropdownMenuItem(text = { Text("压缩为 zip") }, onClick = onCompressZip, enabled = !busy)
                        DropdownMenuItem(text = { Text("压缩为 tar.gz") }, onClick = onCompressTarGz, enabled = !busy)
                        if (isArchiveFile(entry)) {
                            DropdownMenuItem(text = { Text("解压") }, onClick = onDecompress, enabled = !busy)
                        }
                        DropdownMenuItem(
                            text = { Text("删除", color = MaterialTheme.colorScheme.error) },
                            onClick = onDelete,
                            enabled = !busy,
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun RecycleRow(
    item: RecycleItem,
    checked: Boolean,
    busy: Boolean,
    onToggle: () -> Unit,
    onRestore: () -> Unit,
) {
    PanelCard(contentPadding = 12.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Checkbox(checked = checked, onCheckedChange = { onToggle() }, enabled = !busy)
            Spacer(Modifier.width(8.dp))
            Column(Modifier.weight(1f)) {
                Text(item.name, fontSize = 14.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Spacer(Modifier.size(2.dp))
                Text(
                    "原路径：${item.path.ifBlank { "未知（缺少还原元数据）" }}",
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    "${if (item.is_dir) "目录" else humanSize(item.size)} · 删除于 ${fmtDeletedAt(item.deleted_at)}",
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Spacer(Modifier.width(8.dp))
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                ActionChip(
                    text = if (item.restorable) "还原" else "不可还原",
                    onClick = onRestore,
                    primary = item.restorable,
                    enabled = item.restorable && !busy,
                )
            }
        }
    }
}
