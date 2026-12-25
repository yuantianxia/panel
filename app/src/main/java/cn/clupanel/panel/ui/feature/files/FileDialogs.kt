package cn.clupanel.panel.ui.feature.files

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalClipboardManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import cn.clupanel.panel.core.util.humanSize
import cn.clupanel.panel.data.FileEntry
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.SearchBar

@Composable
internal fun FileChmodDialog(
    entry: FileEntry,
    ui: FilesUiState,
    vm: FilesViewModel,
    onDismiss: () -> Unit,
) {
    var mode by remember(entry.path) { mutableStateOf(modeToOctal(entry.mode)) }
    FormDialog(
        title = "权限 chmod",
        onDismiss = { if (!ui.busy) onDismiss() },
        onConfirm = { vm.chmod(entry, mode) { onDismiss() } },
        confirmText = "应用",
        busy = ui.busy,
        errorText = ui.dialogError,
    ) {
        Text(
            "目标：${entry.path}",
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 2,
            overflow = TextOverflow.Ellipsis,
        )
        LabeledField(
            value = mode,
            onValueChange = { v ->
                mode = v.filter { ch -> ch in '0'..'7' }.take(4)
                vm.clearDialogError()
            },
            label = "八进制权限",
            placeholder = "0644",
            supportingText = "3-4 位八进制数，如 0644（普通文件）、0755（目录/脚本）",
            keyboardType = KeyboardType.Number,
        )
        Row(
            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            listOf("0644", "0755", "0600", "0777").forEach { preset ->
                ActionChip(
                    text = preset,
                    onClick = { mode = preset; vm.clearDialogError() },
                    primary = mode == preset,
                    enabled = !ui.busy,
                )
            }
        }
    }
}

@Composable
internal fun FileCopyMoveDialog(
    isMove: Boolean,
    paths: List<String>,
    initialDir: String,
    ui: FilesUiState,
    vm: FilesViewModel,
    onDismiss: () -> Unit,
) {
    var manualPath by remember { mutableStateOf(initialDir) }
    LaunchedEffect(ui.dirPickerPath) { manualPath = ui.dirPickerPath }

    val dismiss = {
        vm.closeDirPicker()
        onDismiss()
    }

    FormDialog(
        title = if (isMove) "移动到…" else "复制到…",
        onDismiss = { if (!ui.busy) dismiss() },
        onConfirm = { vm.copyOrMove(isMove, paths, manualPath, onSuccess = dismiss) },
        confirmText = if (isMove) "移动到此目录" else "复制到此目录",
        confirmEnabled = manualPath.trim().isNotBlank() && !ui.busy,
        busy = ui.busy,
        errorText = ui.dialogError,
    ) {
        Text(
            if (paths.size > 1) "共 ${paths.size} 个项目" else "项目：${paths.firstOrNull().orEmpty()}",
            fontSize = 12.sp,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        Text("点击子目录可进入并将其选为目标目录，也可在下方手动修改目标路径。", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            ActionChip(
                text = "返回上级",
                onClick = { vm.loadTreeDir(parentPath(ui.dirPickerPath)) },
                enabled = ui.dirPickerPath != "/" && !ui.dirPickerLoading,
            )
            ActionChip(
                text = "根目录",
                onClick = { vm.loadTreeDir("/") },
                enabled = ui.dirPickerPath != "/" && !ui.dirPickerLoading,
            )
            Text(
                ui.dirPickerPath,
                fontSize = 11.sp,
                color = MaterialTheme.colorScheme.primary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
        }
        ui.dirPickerError?.let { ErrorBanner(it) }
        Box(Modifier.fillMaxWidth().height(170.dp)) {
            when {
                ui.dirPickerLoading -> LoadingBox(text = "加载目录…")
                ui.dirPickerDirs.isEmpty() && ui.dirPickerError == null ->
                    EmptyView(title = "此目录下无子目录", subtitle = "可直接选择当前目录")
                else -> LazyColumn(
                    modifier = Modifier.fillMaxWidth().height(170.dp),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    itemsIndexed(ui.dirPickerDirs, key = { idx, d -> "${d.path}-$idx" }) { _, d ->
                        Surface(
                            shape = RoundedCornerShape(8.dp),
                            color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                            modifier = Modifier.fillMaxWidth().clickable { vm.loadTreeDir(d.path) },
                        ) {
                            Row(Modifier.padding(horizontal = 10.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                                Icon(Icons.Outlined.Folder, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(18.dp))
                                Spacer(Modifier.width(8.dp))
                                Text(
                                    d.name,
                                    fontSize = 13.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f),
                                )
                                if (d.has_children) {
                                    Text("›", fontSize = 16.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                            }
                        }
                    }
                }
            }
        }
        LabeledField(
            value = manualPath,
            onValueChange = { manualPath = it; vm.clearDialogError() },
            label = "目标目录绝对路径",
            placeholder = "如 /www/wwwroot",
            singleLine = true,
            enabled = !ui.busy,
        )
    }
}

@Composable
internal fun FileSearchDialog(
    initialDir: String,
    ui: FilesUiState,
    vm: FilesViewModel,
    onOpenDir: (String) -> Unit,
    onOpenFile: (FileEntry) -> Unit,
    onDismiss: () -> Unit,
) {
    var query by remember { mutableStateOf("") }
    var scopeIndex by remember { mutableStateOf(0) }
    var typeIndex by remember { mutableStateOf(0) }
    var fileDetail by remember { mutableStateOf<FileEntry?>(null) }
    val clipboard = LocalClipboardManager.current

    fun runSearch() {
        vm.searchFiles(
            rawQuery = query,
            type = listOf("all", "file", "dir")[typeIndex],
            root = if (scopeIndex == 0) initialDir else null,
        )
    }

    val dismiss = {
        vm.clearSearch()
        onDismiss()
    }

    AlertDialog(
        onDismissRequest = { if (!ui.searchLoading) dismiss() },
        title = { Text("搜索服务器文件", fontSize = 16.sp, fontWeight = FontWeight.Bold) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(Modifier.weight(1f)) {
                        SearchBar(
                            value = query,
                            onValueChange = { query = it },
                            placeholder = "文件名关键字，支持 * ?",
                        )
                    }
                    Spacer(Modifier.width(8.dp))
                    ActionChip(
                        text = "搜索",
                        onClick = { runSearch() },
                        primary = true,
                        enabled = query.isNotBlank() && !ui.searchLoading,
                    )
                }
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text("范围", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    ActionChip(text = "当前目录", onClick = { scopeIndex = 0; if (query.isNotBlank()) runSearch() }, primary = scopeIndex == 0)
                    ActionChip(text = "全部磁盘", onClick = { scopeIndex = 1; if (query.isNotBlank()) runSearch() }, primary = scopeIndex == 1)
                    Spacer(Modifier.width(6.dp))
                    Text("类型", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    ActionChip(text = "全部", onClick = { typeIndex = 0; if (query.isNotBlank()) runSearch() }, primary = typeIndex == 0)
                    ActionChip(text = "文件", onClick = { typeIndex = 1; if (query.isNotBlank()) runSearch() }, primary = typeIndex == 1)
                    ActionChip(text = "目录", onClick = { typeIndex = 2; if (query.isNotBlank()) runSearch() }, primary = typeIndex == 2)
                }
                Text(
                    if (scopeIndex == 0) "搜索范围：$initialDir（含子目录）" else "搜索范围：全部磁盘 / 根目录（自动跳过虚拟与面板敏感目录）",
                    fontSize = 11.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                ui.searchError?.let { ErrorBanner(it) }
                if (ui.searchTruncated && !ui.searchLoading) {
                    ErrorBanner("结果过多已截断，仅显示前 ${ui.searchResults.size.coerceAtMost(200)} 条，建议缩小范围或精确关键字")
                }
                when {
                    ui.searchLoading -> Box(Modifier.fillMaxWidth().height(120.dp), contentAlignment = Alignment.Center) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            CircularProgressIndicator(Modifier.size(24.dp), strokeWidth = 2.dp)
                            Spacer(Modifier.height(8.dp))
                            Text("正在扫描文件名，请稍候…", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                    ui.searchResults.isEmpty() -> Box(Modifier.fillMaxWidth().height(120.dp), contentAlignment = Alignment.Center) {
                        Text(
                            if (ui.searchPerformed) "未找到匹配「$query」的文件名，可尝试全部磁盘范围" else "仅按文件名搜索，支持 * 与 ? 通配符（如 *.log）",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    else -> Column {
                        Text(
                            "显示 ${ui.searchResults.size} 条 · 扫描 ${ui.searchScanned} 项 · 耗时 ${ui.searchElapsedMs}ms",
                            fontSize = 11.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Spacer(Modifier.height(4.dp))
                        LazyColumn(
                            modifier = Modifier.fillMaxWidth().height(200.dp),
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            itemsIndexed(ui.searchResults, key = { idx, item -> "${item.path}-$idx" }) { _, item ->
                                Surface(
                                    shape = RoundedCornerShape(8.dp),
                                    color = MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.45f),
                                    modifier = Modifier.fillMaxWidth().clickable {
                                        if (item.is_dir) {
                                            onOpenDir(item.path)
                                            dismiss()
                                        } else {
                                            fileDetail = item
                                        }
                                    },
                                ) {
                                    Row(Modifier.padding(horizontal = 10.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                                        Icon(
                                            imageVector = if (item.is_dir) Icons.Outlined.Folder else Icons.Outlined.Description,
                                            contentDescription = null,
                                            tint = MaterialTheme.colorScheme.primary,
                                            modifier = Modifier.size(18.dp),
                                        )
                                        Spacer(Modifier.width(8.dp))
                                        Column(Modifier.weight(1f)) {
                                            Text(item.name, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                            Text(item.path, fontSize = 10.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        }
                                        if (!item.is_dir) {
                                            Spacer(Modifier.width(6.dp))
                                            Text(humanSize(item.size), fontSize = 10.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            TextButton(onClick = dismiss) { Text("关闭") }
        },
    )

    fileDetail?.let { f ->
        AlertDialog(
            onDismissRequest = { fileDetail = null },
            title = { Text(f.name, fontSize = 16.sp, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text("路径：${f.path}\n大小：${humanSize(f.size)}\n权限：${f.mode.ifBlank { "-" }}", fontSize = 13.sp)
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        ActionChip(
                            text = "复制路径",
                            onClick = {
                                clipboard.setText(AnnotatedString(f.path))
                                vm.toast("已复制路径")
                            },
                        )
                        if (isTextEditable(f)) {
                            ActionChip(
                                text = "打开编辑",
                                primary = true,
                                onClick = {
                                    fileDetail = null
                                    dismiss()
                                    onOpenFile(f)
                                },
                            )
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { fileDetail = null }) { Text("关闭") }
            },
        )
    }
}

@Composable
internal fun FileInfoAlertDialog(dialog: FileInfoDialog, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(dialog.title, fontSize = 16.sp, fontWeight = FontWeight.Bold) },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                Text(dialog.message, fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        },
        confirmButton = {
            TextButton(onClick = onDismiss) { Text("知道了") }
        },
    )
}
