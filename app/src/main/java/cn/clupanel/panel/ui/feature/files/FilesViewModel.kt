package cn.clupanel.panel.ui.feature.files

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.ApiException
import cn.clupanel.panel.data.FileEntry
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.FileTreeNode
import cn.clupanel.panel.data.api.RecycleItem
import cn.clupanel.panel.data.repo.FileRepo
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.File
import java.util.UUID

data class PendingUpload(
    val uri: Uri,
    val tmpFile: File,
    val displayName: String,
    val size: Long,
    val dir: String,
)

data class FileInfoDialog(
    val title: String,
    val message: String,
)

data class FilesUiState(
    val currentPath: String = "/",
    val items: List<FileEntry> = emptyList(),
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: String? = null,
    val forbidden: Boolean = false,
    val busy: Boolean = false,
    val dialogError: String? = null,
    val mode: Int = 0, // 0=浏览，1=回收站
    val selectMode: Boolean = false,
    val selectedPaths: Set<String> = emptySet(),
    val recycleItems: List<RecycleItem> = emptyList(),
    val recycleSelectedIds: Set<String> = emptySet(),
    val infoDialog: FileInfoDialog? = null,
    val dirPickerPath: String = "/",
    val dirPickerDirs: List<FileTreeNode> = emptyList(),
    val dirPickerLoading: Boolean = false,
    val dirPickerError: String? = null,
    val searchLoading: Boolean = false,
    val searchResults: List<FileEntry> = emptyList(),
    val searchError: String? = null,
    val searchTruncated: Boolean = false,
    val searchScanned: Long = 0,
    val searchElapsedMs: Long = 0,
    val searchPerformed: Boolean = false,
    val uploading: Boolean = false,
    val uploadName: String = "",
    val uploadSent: Long = 0L,
    val uploadTotal: Long = 0L,
    val downloadingName: String? = null,
    val downloadSent: Long = 0L,
    val downloadTotal: Long = 0L,
    val downloadCandidate: FileEntry? = null,
    val pendingUpload: PendingUpload? = null,
)

class FilesViewModel(
    private val server: ServerInfo,
    private val repo: FileRepo = FileRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(FilesUiState())
    val ui: StateFlow<FilesUiState> = _ui.asStateFlow()

    private var loadSeq = 0L
    private var treeSeq = 0L
    private var searchSeq = 0L

    init {
        load()
    }

    fun load() {
        if (_ui.value.mode == 1) loadRecycle(pull = false) else loadPath(_ui.value.currentPath, pull = false)
    }

    fun refresh() {
        if (_ui.value.mode == 1) loadRecycle(pull = true) else loadPath(_ui.value.currentPath, pull = true)
    }

    fun setMode(mode: Int) {
        if (mode == _ui.value.mode) return
        _ui.update {
            it.copy(
                mode = mode,
                error = null,
                forbidden = false,
                dialogError = null,
                selectMode = false,
                selectedPaths = emptySet(),
                recycleSelectedIds = emptySet(),
            )
        }
        load()
    }

    private fun loadRecycle(pull: Boolean) {
        val seq = ++loadSeq
        _ui.update {
            it.copy(
                loading = !pull && it.recycleItems.isEmpty(),
                refreshing = pull,
                error = if (pull) it.error else null,
                forbidden = if (pull) it.forbidden else false,
            )
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.recycleList(server) }) {
                is ApiResult.Success -> {
                    if (seq != loadSeq) return@launch
                    val validIds = r.value.map { item -> item.id }.toSet()
                    _ui.update {
                        it.copy(
                            recycleItems = r.value,
                            loading = false,
                            refreshing = false,
                            error = null,
                            forbidden = false,
                            recycleSelectedIds = it.recycleSelectedIds.filter { id -> id in validIds }.toSet(),
                        )
                    }
                }
                is ApiResult.Failure -> {
                    if (seq != loadSeq) return@launch
                    val forbidden = isForbiddenFailure(r)
                    _ui.update {
                        it.copy(
                            loading = false,
                            refreshing = false,
                            error = if (r.isUnauthorized) it.error else r.message,
                            forbidden = forbidden,
                            recycleItems = if (forbidden) emptyList() else it.recycleItems,
                        )
                    }
                }
            }
        }
    }

    fun openPath(path: String) {
        val target = path.trim().ifBlank { "/" }.let { if (it != "/" && it.endsWith('/')) it.trimEnd('/') else it }.ifBlank { "/" }
        if (_ui.value.pendingUpload != null) cancelPendingUpload()
        val changed = target != _ui.value.currentPath
        _ui.update {
            it.copy(
                currentPath = target,
                error = null,
                forbidden = false,
                selectMode = false,
                selectedPaths = emptySet(),
                items = if (changed) emptyList() else it.items,
            )
        }
        if (_ui.value.mode != 0) {
            _ui.update { it.copy(mode = 0) }
        }
        loadPath(target, pull = false)
    }

    fun goUp() {
        val cur = _ui.value.currentPath
        if (cur != "/") openPath(parentPath(cur))
    }

    private fun loadPath(path: String, pull: Boolean) {
        val seq = ++loadSeq
        _ui.update {
            it.copy(
                loading = !pull,
                refreshing = pull,
                error = if (pull) it.error else null,
                forbidden = if (pull) it.forbidden else false,
            )
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.list(server, path) }) {
                is ApiResult.Success -> {
                    if (seq != loadSeq) return@launch
                    val sorted = r.value.items.sortedWith(
                        compareByDescending<FileEntry> { e -> e.is_dir }.thenBy { e -> e.name.lowercase() },
                    )
                    val validPaths = sorted.map { e -> e.path }.toSet()
                    _ui.update {
                        it.copy(
                            currentPath = path,
                            items = sorted,
                            loading = false,
                            refreshing = false,
                            error = null,
                            forbidden = false,
                            selectedPaths = it.selectedPaths.filter { p -> p in validPaths }.toSet(),
                        )
                    }
                }
                is ApiResult.Failure -> {
                    if (seq != loadSeq) return@launch
                    val forbidden = isForbiddenFailure(r)
                    _ui.update {
                        it.copy(
                            loading = false,
                            refreshing = false,
                            error = if (r.isUnauthorized) it.error else r.message,
                            forbidden = forbidden,
                            items = if (forbidden) emptyList() else it.items,
                        )
                    }
                }
            }
        }
    }

    fun clearDialogError() = _ui.update { it.copy(dialogError = null) }

    fun clearError() = _ui.update { it.copy(error = null) }

    fun dismissInfoDialog() = _ui.update { it.copy(infoDialog = null) }

    // ---- 多选 / 回收站选择 ----

    fun setSelectMode(enabled: Boolean) = _ui.update {
        it.copy(selectMode = enabled, selectedPaths = if (enabled) it.selectedPaths else emptySet())
    }

    fun toggleSelect(path: String) = _ui.update {
        val next = it.selectedPaths.toMutableSet().apply { if (!add(path)) remove(path) }
        it.copy(selectedPaths = next)
    }

    fun toggleSelectAllBrowse() = _ui.update {
        val all = it.items.map { e -> e.path }.toSet()
        val next = if (all.isNotEmpty() && it.selectedPaths.containsAll(all)) emptySet() else all
        it.copy(selectedPaths = next)
    }

    fun toggleRecycleSelect(id: String) = _ui.update {
        val next = it.recycleSelectedIds.toMutableSet().apply { if (!add(id)) remove(id) }
        it.copy(recycleSelectedIds = next)
    }

    fun toggleSelectAllRecycle() = _ui.update {
        val all = it.recycleItems.map { e -> e.id }.toSet()
        val next = if (all.isNotEmpty() && it.recycleSelectedIds.containsAll(all)) emptySet() else all
        it.copy(recycleSelectedIds = next)
    }

    private fun clearBrowseSelection() = _ui.update { it.copy(selectMode = false, selectedPaths = emptySet()) }

    private fun nameError(raw: String): String? {
        val n = raw.trim()
        return when {
            n.isEmpty() -> "名称不能为空"
            n == "." || n == ".." -> "名称不能为 . 或 .."
            '/' in n || '\\' in n -> "名称不能包含 / 或 \\"
            n.any { it.code < 32 } -> "名称包含非法控制字符"
            else -> null
        }
    }

    fun mkdir(rawName: String, onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        val err = nameError(rawName)
        if (err != null) {
            _ui.update { it.copy(dialogError = err) }
            return
        }
        _ui.update { it.copy(busy = true, dialogError = null, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.mkdir(server, _ui.value.currentPath, rawName.trim()) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false) }
                    toast("已创建文件夹", NoticeKind.Success)
                    onSuccess()
                    load()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false, dialogError = if (r.isUnauthorized) it.dialogError else r.message) }
                }
            }
        }
    }

    fun rename(entry: FileEntry, rawName: String, onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        val err = nameError(rawName)
        if (err != null) {
            _ui.update { it.copy(dialogError = err) }
            return
        }
        if (rawName.trim() == entry.name) {
            onSuccess()
            return
        }
        val dir = _ui.value.currentPath
        _ui.update { it.copy(busy = true, dialogError = null, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.rename(server, entry.path, rawName.trim()) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false) }
                    toast("已重命名", NoticeKind.Success)
                    onSuccess()
                    if (_ui.value.currentPath == dir) load()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false, dialogError = if (r.isUnauthorized) it.dialogError else r.message) }
                }
            }
        }
    }

    fun delete(entry: FileEntry, onSuccess: () -> Unit) = deletePaths(listOf(entry.path), onSuccess)

    /** 删除会由后端移入回收站；失败时也可能存在部分移入成功，需刷新列表。 */
    fun deletePaths(paths: List<String>, onSuccess: () -> Unit = {}) {
        if (_ui.value.busy || paths.isEmpty()) return
        _ui.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.delete(server, paths) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false, selectMode = false, selectedPaths = emptySet()) }
                    toast("已移入回收站", NoticeKind.Success)
                    onSuccess()
                    if (_ui.value.mode == 0) load()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false, selectMode = false, selectedPaths = emptySet(), error = if (r.isUnauthorized) it.error else r.message) }
                    if (!r.isUnauthorized) toast("删除失败：${r.message}", NoticeKind.Error)
                    onSuccess()
                    if (_ui.value.mode == 0) load()
                }
            }
        }
    }

    // ---- chmod / 复制 / 移动 / 压缩 / 解压 ----

    fun chmod(entry: FileEntry, rawMode: String, onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        val mode = rawMode.trim()
        if (!OCTAL_MODE_RE.matches(mode)) {
            _ui.update { it.copy(dialogError = "权限格式不正确，应为 3-4 位八进制数（如 0644、0755）") }
            return
        }
        _ui.update { it.copy(busy = true, dialogError = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.chmod(server, entry.path, mode) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false) }
                    toast("权限已修改为 $mode", NoticeKind.Success)
                    onSuccess()
                    if (_ui.value.mode == 0) load()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false, dialogError = if (r.isUnauthorized) it.dialogError else r.message) }
                }
            }
        }
    }

    fun copyOrMove(isMove: Boolean, paths: List<String>, rawDst: String, onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        val dst = rawDst.trim()
        if (paths.isEmpty()) {
            _ui.update { it.copy(dialogError = "未选择要操作的项目") }
            return
        }
        if (dst.isEmpty()) {
            _ui.update { it.copy(dialogError = "目标目录不能为空") }
            return
        }
        _ui.update { it.copy(busy = true, dialogError = null, error = null) }
        if (!isMove) {
            viewModelScope.launch {
                when (val r = safeCall { repo.copy(server, paths, dst) }) {
                    is ApiResult.Success -> {
                        _ui.update { it.copy(busy = false, selectMode = false, selectedPaths = emptySet()) }
                        toast("已复制 ${r.value.items.size.coerceAtLeast(1)} 项到目标目录", NoticeKind.Success)
                        onSuccess()
                        load()
                    }
                    is ApiResult.Failure -> {
                        _ui.update { it.copy(busy = false, dialogError = if (r.isUnauthorized) it.dialogError else r.message) }
                        if (_ui.value.mode == 0) load()
                    }
                }
            }
            return
        }
        // 移动：后端一次只接收单个 src，多选串行执行并汇总失败项
        viewModelScope.launch {
            var okCount = 0
            val failed = mutableListOf<String>()
            for (src in paths) {
                val r = safeCall { repo.move(server, src, dst) }
                when (r) {
                    is ApiResult.Success -> okCount++
                    is ApiResult.Failure -> {
                        failed.add("${src.substringAfterLast('/').ifBlank { src }}：${r.message}")
                        if (r.isUnauthorized) break
                    }
                }
            }
            _ui.update { it.copy(busy = false, selectMode = false, selectedPaths = emptySet()) }
            if (_ui.value.mode == 0) load()
            if (failed.isEmpty()) {
                toast("已移动 $okCount 项到目标目录", NoticeKind.Success)
                onSuccess()
            } else {
                val detail = buildString {
                    append("目标目录：$dst\n成功 $okCount 项，失败 ${failed.size} 项：\n")
                    append(failed.take(8).joinToString("\n"))
                    if (failed.size > 8) append("\n…其余 ${failed.size - 8} 项略")
                }
                _ui.update { it.copy(dialogError = detail) }
                toast("部分项目移动失败", NoticeKind.Error)
            }
        }
    }

    fun compressPaths(paths: List<String>, format: String) {
        if (_ui.value.busy || paths.isEmpty()) return
        val fmt = if (format == "targz") "targz" else "zip"
        _ui.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.compress(server, paths, fmt) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false, selectMode = false, selectedPaths = emptySet()) }
                    val out = r.value.ifBlank { "归档已生成" }
                    toast("压缩完成：$out", NoticeKind.Success)
                    load()
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(
                            busy = false,
                            error = if (r.isUnauthorized) it.error else "压缩失败：${r.message}",
                        )
                    }
                    if (!r.isUnauthorized) toast("压缩失败：${r.message}", NoticeKind.Error)
                    load()
                }
            }
        }
    }

    fun decompressEntry(entry: FileEntry) {
        if (_ui.value.busy || entry.is_dir) return
        _ui.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.decompress(server, entry.path) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false) }
                    toast("解压完成：${r.value}", NoticeKind.Success)
                    load()
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(
                            busy = false,
                            error = if (r.isUnauthorized) it.error else "解压失败：${r.message}",
                        )
                    }
                    if (!r.isUnauthorized) toast("解压失败：${r.message}", NoticeKind.Error)
                    load()
                }
            }
        }
    }

    // ---- 回收站还原 / 彻底删除 ----

    fun restoreRecycle(ids: List<String>) {
        if (_ui.value.busy || ids.isEmpty()) return
        _ui.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.restore(server, ids) }) {
                is ApiResult.Success -> {
                    val failedIds = r.value.failed.map { it.id }.toSet()
                    _ui.update { it.copy(busy = false, recycleSelectedIds = failedIds) }
                    if (r.value.failed.isEmpty()) {
                        toast("已还原 ${r.value.restored.size} 项", NoticeKind.Success)
                    } else {
                        val msg = buildString {
                            append("成功 ${r.value.restored.size} 项，失败 ${r.value.failed.size} 项。\n\n")
                            r.value.failed.take(20).forEach { f ->
                                append("• ${f.name.ifBlank { f.id }}\n  ${f.error}\n\n")
                            }
                            if (r.value.failed.size > 20) append("…其余 ${r.value.failed.size - 20} 项失败未列出")
                        }
                        _ui.update {
                            it.copy(
                                infoDialog = FileInfoDialog(
                                    title = if (r.value.restored.isEmpty()) "还原失败" else "部分项目未能还原",
                                    message = msg.trim(),
                                ),
                            )
                        }
                        toast("还原完成：${r.value.restored.size} 项成功，${r.value.failed.size} 项失败", NoticeKind.Error)
                    }
                    loadRecycle(pull = true)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false, error = if (r.isUnauthorized) it.error else r.message) }
                    if (!r.isUnauthorized) toast("还原失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    fun clearRecycle(all: Boolean) {
        if (_ui.value.busy) return
        val ids = if (all) emptyList() else _ui.value.recycleSelectedIds.toList()
        if (!all && ids.isEmpty()) return
        _ui.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.recycleClear(server, all, ids) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false, recycleSelectedIds = if (all) emptySet() else it.recycleSelectedIds - ids.toSet()) }
                    toast("已彻底删除 ${r.value} 项（不可恢复）", NoticeKind.Success)
                    loadRecycle(pull = true)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false, error = if (r.isUnauthorized) it.error else r.message) }
                    if (!r.isUnauthorized) toast("彻底删除失败：${r.message}", NoticeKind.Error)
                    loadRecycle(pull = true)
                }
            }
        }
    }

    // ---- 目录选择器（/api/files/tree） ----

    fun startDirPicker(initialPath: String) {
        val start = initialPath.trim().ifBlank { "/" }
        _ui.update { it.copy(dirPickerPath = start, dirPickerDirs = emptyList(), dirPickerError = null, dialogError = null) }
        loadTreeDir(start)
    }

    fun loadTreeDir(path: String) {
        val target = path.trim()
        if (target.isEmpty()) {
            _ui.update { it.copy(dirPickerError = "目录路径不能为空") }
            return
        }
        val seq = ++treeSeq
        _ui.update {
            it.copy(
                dirPickerPath = target,
                dirPickerDirs = emptyList(),
                dirPickerLoading = true,
                dirPickerError = null,
                dialogError = null,
            )
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.tree(server, target) }) {
                is ApiResult.Success -> {
                    if (seq != treeSeq) return@launch
                    _ui.update {
                        it.copy(
                            dirPickerPath = r.value.path.ifBlank { target },
                            dirPickerDirs = r.value.dirs,
                            dirPickerLoading = false,
                            dirPickerError = null,
                        )
                    }
                }
                is ApiResult.Failure -> {
                    if (seq != treeSeq) return@launch
                    _ui.update {
                        it.copy(
                            dirPickerLoading = false,
                            dirPickerError = if (r.isUnauthorized) it.dirPickerError else r.message,
                        )
                    }
                }
            }
        }
    }

    fun closeDirPicker() {
        treeSeq++
        _ui.update { it.copy(dirPickerLoading = false, dirPickerError = null, dialogError = null) }
    }

    // ---- 文件名搜索（/api/files/search） ----

    fun searchFiles(rawQuery: String, type: String, root: String?) {
        val q = rawQuery.trim()
        if (q.isEmpty()) {
            _ui.update { it.copy(searchError = "请输入搜索关键字", searchLoading = false) }
            return
        }
        val kind = if (type in setOf("all", "file", "dir")) type else "all"
        val seq = ++searchSeq
        _ui.update {
            it.copy(
                searchLoading = true,
                searchError = null,
                searchPerformed = true,
                searchTruncated = false,
            )
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.search(server, q, limit = 200, type = kind, root = root?.takeIf { s -> s.isNotBlank() }) }) {
                is ApiResult.Success -> {
                    if (seq != searchSeq) return@launch
                    _ui.update {
                        it.copy(
                            searchLoading = false,
                            searchResults = r.value.items,
                            searchError = null,
                            searchTruncated = r.value.truncated,
                            searchScanned = r.value.scanned,
                            searchElapsedMs = r.value.elapsed_ms,
                            searchPerformed = true,
                        )
                    }
                }
                is ApiResult.Failure -> {
                    if (seq != searchSeq) return@launch
                    _ui.update {
                        it.copy(
                            searchLoading = false,
                            searchError = if (r.isUnauthorized) it.searchError else r.message,
                        )
                    }
                }
            }
        }
    }

    fun clearSearch() {
        searchSeq++
        _ui.update {
            it.copy(
                searchLoading = false,
                searchResults = emptyList(),
                searchError = null,
                searchTruncated = false,
                searchPerformed = false,
            )
        }
    }

    // ---- 上传（原始文件名 + 同名覆盖确认 + 缓存临时文件必清理） ----

    fun uploadUri(context: Context, uri: Uri, dir: String) {
        val appCtx = context.applicationContext
        if (_ui.value.uploading || _ui.value.downloadingName != null || _ui.value.pendingUpload != null) return
        _ui.update { it.copy(uploading = true, uploadSent = 0L, uploadTotal = 0L, uploadName = "", error = null) }
        viewModelScope.launch {
            var tmp: File? = null
            try {
                val staged = withContext(Dispatchers.IO) {
                    val meta = queryMeta(appCtx, uri)
                    val name = sanitizeDisplayName(meta.first, uri)
                    val dst = File(appCtx.cacheDir, "up-${System.currentTimeMillis()}-${UUID.randomUUID().toString().take(8)}.tmp")
                    try {
                        val input = appCtx.contentResolver.openInputStream(uri)
                            ?: throw IllegalStateException("无法读取所选文件")
                        input.use { ins -> dst.outputStream().use { out -> ins.copyTo(out) } }
                        Triple(name, dst, if (meta.second > 0) meta.second else dst.length())
                    } catch (e: Exception) {
                        runCatching { dst.delete() }
                        throw e
                    }
                }
                tmp = staged.second
                val targetDir = if (dir.isBlank()) _ui.value.currentPath else dir
                val conflict = _ui.value.items.any { !it.is_dir && it.name == staged.first }
                if (conflict && targetDir == _ui.value.currentPath) {
                    // 存在同名文件：暂存 pendingUpload 弹确认框，暂不发起上传
                    _ui.update {
                        it.copy(
                            uploading = false,
                            pendingUpload = PendingUpload(uri, staged.second, staged.first, staged.third, targetDir),
                        )
                    }
                    tmp = null // 所有权移交给 pendingUpload，取消或确认上传时再清理
                    return@launch
                }
                performUpload(staged.second, targetDir, staged.first, staged.third)
                tmp = null
            } catch (ce: CancellationException) {
                throw ce
            } catch (e: Exception) {
                toast("上传失败：${e.message ?: "无法读取文件"}", NoticeKind.Error)
            } finally {
                tmp?.let { f -> withContext(NonCancellable + Dispatchers.IO) { runCatching { f.delete() } } }
                _ui.update { it.copy(uploading = false) }
            }
        }
    }

    fun confirmPendingUpload() {
        val p = _ui.value.pendingUpload ?: return
        if (_ui.value.uploading) return
        _ui.update { it.copy(pendingUpload = null, uploading = true) }
        viewModelScope.launch {
            try {
                performUpload(p.tmpFile, p.dir, p.displayName, p.size)
            } finally {
                withContext(NonCancellable + Dispatchers.IO) { runCatching { p.tmpFile.delete() } }
                _ui.update { it.copy(uploading = false) }
            }
        }
    }

    fun cancelPendingUpload() {
        val p = _ui.value.pendingUpload ?: return
        _ui.update { it.copy(pendingUpload = null) }
        viewModelScope.launch(Dispatchers.IO) { runCatching { p.tmpFile.delete() } }
    }

    private suspend fun performUpload(tmp: File, dir: String, displayName: String, totalSize: Long) {
        _ui.update {
            it.copy(
                uploading = true,
                uploadName = displayName,
                uploadSent = 0L,
                uploadTotal = if (totalSize > 0) totalSize else tmp.length(),
            )
        }
        when (val r = safeCall {
            repo.upload(server, dir, tmp, filename = displayName) { sent ->
                _ui.update { s -> s.copy(uploadSent = sent) }
            }
        }) {
            is ApiResult.Success -> {
                toast("已上传", NoticeKind.Success)
                if (_ui.value.currentPath == dir) load()
            }
            is ApiResult.Failure -> {
                if (!r.isUnauthorized) {
                    _ui.update { it.copy(error = r.message) }
                    toast("上传失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    // ---- 下载（.use{} 关闭 SAF 流 + downloadingName 接 UI） ----

    fun requestDownload(entry: FileEntry) {
        if (_ui.value.downloadingName != null || _ui.value.uploading) return
        _ui.update { it.copy(downloadCandidate = entry) }
    }

    fun clearDownloadCandidate() = _ui.update { it.copy(downloadCandidate = null) }

    fun downloadToUri(context: Context, path: String, uri: Uri) {
        val appCtx = context.applicationContext
        if (_ui.value.downloadingName != null) return
        val name = path.substringAfterLast('/').ifBlank { "download" }
        _ui.update { it.copy(downloadingName = name, downloadSent = 0L, downloadTotal = 0L, error = null) }
        viewModelScope.launch {
            try {
                when (val r = safeCall {
                    withContext(Dispatchers.IO) {
                        val out = appCtx.contentResolver.openOutputStream(uri)
                            ?: throw IllegalStateException("无法写入所选位置（输出流为空）")
                        out.use { stream ->
                            repo.download(server, path, stream) { sent, total ->
                                _ui.update { s -> s.copy(downloadSent = sent, downloadTotal = total) }
                            }
                        }
                    }
                }) {
                    is ApiResult.Success -> toast("已下载 $name", NoticeKind.Success)
                    is ApiResult.Failure -> if (!r.isUnauthorized) {
                        _ui.update { it.copy(error = r.message) }
                        toast("下载失败：${r.message}", NoticeKind.Error)
                    }
                }
            } finally {
                _ui.update { it.copy(downloadingName = null, downloadCandidate = null) }
            }
        }
    }

    override fun onCleared() {
        _ui.value.pendingUpload?.tmpFile?.let { runCatching { it.delete() } }
        super.onCleared()
    }

    private fun queryMeta(context: Context, uri: Uri): Pair<String?, Long> {
        var name: String? = null
        var size = -1L
        runCatching {
            context.contentResolver.query(
                uri,
                arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE),
                null,
                null,
                null,
            )?.use { c ->
                if (c.moveToFirst()) {
                    val ni = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                    val si = c.getColumnIndex(OpenableColumns.SIZE)
                    if (ni >= 0 && !c.isNull(ni)) name = c.getString(ni)
                    if (si >= 0 && !c.isNull(si)) size = c.getLong(si)
                }
            }
        }
        return Pair(name, size)
    }

    private fun sanitizeDisplayName(raw: String?, uri: Uri): String {
        val cleaned = raw?.replace('/', '_')?.replace('\\', '_')?.trim()
        if (!cleaned.isNullOrBlank() && cleaned != "." && cleaned != "..") return cleaned
        return uri.lastPathSegment?.substringAfterLast('/')?.replace(':', '_')?.takeIf { it.isNotBlank() } ?: "file"
    }

    private fun isForbiddenFailure(r: ApiResult.Failure): Boolean {
        if (r.isUnauthorized) return false
        val bizCode = (r.cause as? ApiException)?.bizCode
        return bizCode == 403 ||
            r.message.contains("无权") ||
            r.message.contains("权限不足") ||
            r.message.contains("forbidden", ignoreCase = true) ||
            r.message.contains("403")
    }

    companion object {
        private val OCTAL_MODE_RE = Regex("^[0-7]{3,4}$")
    }
}

internal fun parentPath(path: String): String {
    if (path == "/") return "/"
    val p = path.trimEnd('/')
    val i = p.lastIndexOf('/')
    return if (i <= 0) "/" else p.substring(0, i)
}

/** 将后端 Go Mode().String()（如 -rw-r--r--）或八进制字符串转为 chmod 输入默认值（4 位如 0644）。 */
internal fun modeToOctal(mode: String): String {
    val m = mode.trim()
    if (Regex("^[0-7]{3,4}$").matches(m)) return if (m.length == 3) "0$m" else m
    if (m.length >= 10) {
        val s = m.substring(m.length - 9)
        var special = 0
        if (s[2] == 's' || s[2] == 'S') special += 4
        if (s[5] == 's' || s[5] == 'S') special += 2
        if (s[8] == 't' || s[8] == 'T') special += 1
        var out = ""
        for (g in 0..2) {
            var v = 0
            if (s[g * 3] == 'r') v += 4
            if (s[g * 3 + 1] == 'w') v += 2
            val x = s[g * 3 + 2]
            if (x == 'x' || x == 's' || x == 'S' || x == 't' || x == 'T') v += 1
            out += v.toString()
        }
        return if (special > 0) "$special$out" else "0$out"
    }
    return "0644"
}
