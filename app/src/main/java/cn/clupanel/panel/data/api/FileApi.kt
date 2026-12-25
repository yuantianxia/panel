package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.decodeFromString
import kotlinx.serialization.encodeToString
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MultipartBody
import okio.BufferedSink
import java.io.File
import java.io.OutputStream

@Serializable
private data class MkdirReq(val path: String, val name: String)

@Serializable
private data class RenameReq(val path: String, val name: String)

@Serializable
private data class DeleteFilesReq(val paths: List<String>)

@Serializable
private data class SaveFileReq(val path: String, val content: String)

// ---- 回收站 / 压缩解压 / chmod / 复制移动 / 目录树 / 搜索 DTO（不改 Models.kt） ----

@Serializable
data class RecycleItem(
    val id: String = "",
    val name: String = "",
    val path: String = "",
    val is_dir: Boolean = false,
    val size: Long = 0,
    val deleted_at: String = "",
    val restorable: Boolean = false,
)

@Serializable
data class RecycleListResp(val items: List<RecycleItem> = emptyList())

@Serializable
data class RestoreFailedItem(
    val id: String = "",
    val name: String = "",
    val error: String = "",
)

@Serializable
data class RestoreResp(
    val restored: List<String> = emptyList(),
    val failed: List<RestoreFailedItem> = emptyList(),
)

@Serializable
data class RecycleClearResp(val removed: Int = 0)

@Serializable
data class FilePathResp(val path: String = "")

@Serializable
data class FileCopyItem(val src: String = "", val dst: String = "")

@Serializable
data class FileCopyResp(val items: List<FileCopyItem> = emptyList())

@Serializable
data class FileTreeNode(
    val name: String = "",
    val path: String = "",
    val has_children: Boolean = false,
)

@Serializable
data class FileTreeResp(
    val path: String = "",
    val dirs: List<FileTreeNode> = emptyList(),
)

@Serializable
data class FileSearchResp(
    val query: String = "",
    val roots: List<String> = emptyList(),
    val items: List<FileEntry> = emptyList(),
    val truncated: Boolean = false,
    val scanned: Long = 0,
    val elapsed_ms: Long = 0,
)

@Serializable
private data class RestoreReq(val ids: List<String>)

@Serializable
private data class RecycleClearReq(val all: Boolean = false, val ids: List<String> = emptyList())

@Serializable
private data class CompressReq(val paths: List<String>, val format: String)

@Serializable
private data class DecompressReq(val path: String)

@Serializable
private data class ChmodReq(val path: String, val mode: String)

@Serializable
private data class CopyReq(val paths: List<String>, val dst: String)

@Serializable
private data class MoveReq(val src: String, val dst: String)

object FileApi {
    suspend fun list(c: PanelClient, path: String): FileList =
        c.request<FileList>("GET", "/api/files/list", query = listOf("path" to path)) ?: FileList(path = path)

    suspend fun mkdir(c: PanelClient, path: String, name: String) {
        c.request<Unit>("POST", "/api/files/mkdir", Http.json.encodeToString(MkdirReq(path, name)))
    }

    /** 重命名：后端 filem.go rename 绑定字段确认为 path（原完整路径）+ name（新文件名，非路径）。 */
    suspend fun rename(c: PanelClient, path: String, name: String) {
        c.request<Unit>("POST", "/api/files/rename", Http.json.encodeToString(RenameReq(path, name)))
    }

    suspend fun delete(c: PanelClient, paths: List<String>) {
        c.request<Unit>("POST", "/api/files/delete", Http.json.encodeToString(DeleteFilesReq(paths)))
    }

    suspend fun read(c: PanelClient, path: String): String {
        val d = c.request<Map<String, String>>("GET", "/api/files/read", query = listOf("path" to path))
        return d?.get("content") ?: ""
    }

    suspend fun save(c: PanelClient, path: String, content: String) {
        c.request<Unit>("POST", "/api/files/save", Http.json.encodeToString(SaveFileReq(path, content)))
    }

    /** 回收站列表：id 为字符串 "<纳秒时间戳>-<原文件名>"。 */
    suspend fun recycleList(c: PanelClient): List<RecycleItem> =
        c.request<RecycleListResp>("GET", "/api/files/recycle")?.items.orEmpty()

    /** 批量还原：可能部分成功，返回 restored 与 failed 明细。 */
    suspend fun restore(c: PanelClient, ids: List<String>): RestoreResp =
        c.request<RestoreResp>("POST", "/api/files/restore", Http.json.encodeToString(RestoreReq(ids)))
            ?: RestoreResp()

    /** 彻底删除回收站条目：all=true 清空全部，否则按 ids 删除。 */
    suspend fun recycleClear(c: PanelClient, all: Boolean, ids: List<String> = emptyList()): Int =
        c.request<RecycleClearResp>(
            "POST",
            "/api/files/recycle-clear",
            Http.json.encodeToString(RecycleClearReq(all = all, ids = ids)),
        )?.removed ?: 0

    /** 压缩：format 仅支持 "zip" / "targz"，返回输出归档绝对路径。 */
    suspend fun compress(c: PanelClient, paths: List<String>, format: String): String =
        c.request<FilePathResp>("POST", "/api/files/compress", Http.json.encodeToString(CompressReq(paths, format)))
            ?.path.orEmpty()

    /** 解压 .zip / .tar.gz / .tgz，返回解压目标目录绝对路径。 */
    suspend fun decompress(c: PanelClient, path: String): String =
        c.request<FilePathResp>("POST", "/api/files/decompress", Http.json.encodeToString(DecompressReq(path)))
            ?.path.orEmpty()

    /** 修改权限，mode 为八进制字符串如 "0644"。 */
    suspend fun chmod(c: PanelClient, path: String, mode: String) {
        c.request<Unit>("POST", "/api/files/chmod", Http.json.encodeToString(ChmodReq(path, mode)))
    }

    /** 复制到目标目录 dst（重名后端自动加 (n) 不覆盖）。 */
    suspend fun copy(c: PanelClient, paths: List<String>, dst: String): FileCopyResp =
        c.request<FileCopyResp>("POST", "/api/files/copy", Http.json.encodeToString(CopyReq(paths, dst)))
            ?: FileCopyResp()

    /** 移动单个源路径 src 到目标目录 dst。 */
    suspend fun move(c: PanelClient, src: String, dst: String) {
        c.request<Unit>("POST", "/api/files/move", Http.json.encodeToString(MoveReq(src, dst)))
    }

    /** 目录树（仅子目录，供目录选择器懒加载）。 */
    suspend fun tree(c: PanelClient, path: String): FileTreeResp =
        c.request<FileTreeResp>("GET", "/api/files/tree", query = listOf("path" to path))
            ?: FileTreeResp(path = path)

    /** 文件名搜索：type 为 all / file / dir；root 为空时搜全盘/所有磁盘。 */
    suspend fun search(c: PanelClient, q: String, limit: Int = 200, type: String = "all", root: String? = null): FileSearchResp {
        val query = mutableListOf("q" to q, "limit" to limit.toString(), "type" to type)
        if (!root.isNullOrBlank()) query.add("root" to root)
        return c.request<FileSearchResp>("GET", "/api/files/search", query = query)
            ?: FileSearchResp()
    }

    suspend fun upload(c: PanelClient, dir: String, file: File, filename: String = file.name, onProgress: (Long) -> Unit = {}) {
        val body = MultipartBody.Builder()
            .setType(MultipartBody.FORM)
            .addFormDataPart("path", dir)
            .addFormDataPart(
                "file", filename,
                object : okhttp3.RequestBody() {
                    override fun contentType() = "application/octet-stream".toMediaType()
                    override fun contentLength(): Long = file.length()
                    override fun writeTo(sink: BufferedSink) {
                        file.inputStream().use { input ->
                            val buf = ByteArray(64 * 1024)
                            var sent = 0L
                            while (true) {
                                val n = input.read(buf)
                                if (n < 0) break
                                sink.write(buf, 0, n)
                                sent += n
                                onProgress(sent)
                            }
                        }
                    }
                },
            )
            .build()
        val raw = c.requestRaw("POST", "/api/files/upload", body)
        if (!raw.isSuccessful) {
            val msg = runCatching { Http.json.decodeFromString<Resp<Unit>>(raw.text).msg }.getOrNull()
            if (raw.code == 401) throw UnauthorizedException(msg ?: "未登录或会话已过期")
            throw ApiException(raw.code, msg ?: "上传失败 HTTP ${raw.code}")
        }
        val parsed = runCatching { Http.json.decodeFromString<Resp<Unit>>(raw.text) }.getOrNull()
        if (parsed != null) {
            if (parsed.code == 401) throw UnauthorizedException(parsed.msg ?: "未登录或会话已过期")
            if (parsed.code != 0) throw ApiException(parsed.code, parsed.msg ?: "上传失败")
        }
    }

    suspend fun download(c: PanelClient, path: String, out: OutputStream, onProgress: (Long, Long) -> Unit = { _, _ -> }) {
        withContext(Dispatchers.IO) {
            val resp = c.streamRaw("GET", "/api/files/download", query = listOf("path" to path))
            resp.use { r ->
                if (!r.isSuccessful) {
                    val text = r.body?.string().orEmpty()
                    val msg = runCatching { Http.json.decodeFromString<Resp<Unit>>(text).msg }.getOrNull()?.takeIf { it.isNotBlank() }
                    if (r.code == 401) throw UnauthorizedException(msg ?: "未登录或会话已过期")
                    throw ApiException(r.code, msg ?: "下载失败 HTTP ${r.code}")
                }
                val total = r.body?.contentLength() ?: -1
                val src = r.body?.byteStream() ?: throw ApiException(-1, "空响应")
                src.use { input ->
                    val buf = ByteArray(64 * 1024)
                    var sent = 0L
                    while (true) {
                        val n = input.read(buf)
                        if (n < 0) break
                        out.write(buf, 0, n)
                        sent += n
                        onProgress(sent, total)
                    }
                    out.flush()
                }
            }
        }
    }
}
