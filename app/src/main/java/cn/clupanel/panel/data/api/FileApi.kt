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
