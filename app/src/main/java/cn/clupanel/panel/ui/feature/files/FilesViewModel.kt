package cn.clupanel.panel.ui.feature.files

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.FileEntry
import cn.clupanel.panel.data.ServerInfo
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

data class FilesUiState(
    val currentPath: String = "/",
    val items: List<FileEntry> = emptyList(),
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: String? = null,
    val busy: Boolean = false,
    val dialogError: String? = null,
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

    init {
        load()
    }

    fun load() = loadPath(_ui.value.currentPath, pull = false)

    fun refresh() = loadPath(_ui.value.currentPath, pull = true)

    fun openPath(path: String) {
        val target = path.trim().ifBlank { "/" }.let { if (it != "/" && it.endsWith('/')) it.trimEnd('/') else it }.ifBlank { "/" }
        if (_ui.value.pendingUpload != null) cancelPendingUpload()
        val changed = target != _ui.value.currentPath
        _ui.update { it.copy(currentPath = target, error = null, items = if (changed) emptyList() else it.items) }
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
            )
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.list(server, path) }) {
                is ApiResult.Success -> {
                    if (seq != loadSeq) return@launch
                    val sorted = r.value.items.sortedWith(
                        compareByDescending<FileEntry> { e -> e.is_dir }.thenBy { e -> e.name.lowercase() },
                    )
                    _ui.update {
                        it.copy(
                            currentPath = path,
                            items = sorted,
                            loading = false,
                            refreshing = false,
                            error = null,
                        )
                    }
                }
                is ApiResult.Failure -> {
                    if (seq != loadSeq) return@launch
                    _ui.update {
                        it.copy(
                            loading = false,
                            refreshing = false,
                            error = if (r.isUnauthorized) it.error else r.message,
                        )
                    }
                }
            }
        }
    }

    fun clearDialogError() = _ui.update { it.copy(dialogError = null) }

    fun clearError() = _ui.update { it.copy(error = null) }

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

    fun delete(entry: FileEntry, onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        val dir = _ui.value.currentPath
        _ui.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.delete(server, listOf(entry.path)) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false) }
                    toast("已删除", NoticeKind.Success)
                    onSuccess()
                    if (_ui.value.currentPath == dir) load()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false) }
                    if (!r.isUnauthorized) toast("删除失败：${r.message}", NoticeKind.Error)
                }
            }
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
}

internal fun parentPath(path: String): String {
    if (path == "/") return "/"
    val p = path.trimEnd('/')
    val i = p.lastIndexOf('/')
    return if (i <= 0) "/" else p.substring(0, i)
}
