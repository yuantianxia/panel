package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.FileList
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.FileApi
import cn.clupanel.panel.data.api.FileCopyResp
import cn.clupanel.panel.data.api.FileSearchResp
import cn.clupanel.panel.data.api.FileTreeResp
import cn.clupanel.panel.data.api.RecycleItem
import cn.clupanel.panel.data.api.RestoreResp
import cn.clupanel.panel.data.clientFor
import java.io.File
import java.io.OutputStream

open class FileRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun list(server: ServerInfo, path: String): FileList = FileApi.list(clientFactory(server), path)

    open suspend fun mkdir(server: ServerInfo, path: String, name: String) =
        FileApi.mkdir(clientFactory(server), path, name)

    open suspend fun rename(server: ServerInfo, path: String, name: String) =
        FileApi.rename(clientFactory(server), path, name)

    open suspend fun delete(server: ServerInfo, paths: List<String>) =
        FileApi.delete(clientFactory(server), paths)

    open suspend fun read(server: ServerInfo, path: String): String = FileApi.read(clientFactory(server), path)

    open suspend fun save(server: ServerInfo, path: String, content: String) =
        FileApi.save(clientFactory(server), path, content)

    open suspend fun upload(server: ServerInfo, dir: String, file: File, filename: String = file.name, onProgress: (Long) -> Unit = {}) =
        FileApi.upload(clientFactory(server), dir, file, filename, onProgress)

    open suspend fun download(server: ServerInfo, path: String, out: OutputStream, onProgress: (Long, Long) -> Unit = { _, _ -> }) =
        FileApi.download(clientFactory(server), path, out, onProgress)

    open suspend fun recycleList(server: ServerInfo): List<RecycleItem> =
        FileApi.recycleList(clientFactory(server))

    open suspend fun restore(server: ServerInfo, ids: List<String>): RestoreResp =
        FileApi.restore(clientFactory(server), ids)

    open suspend fun recycleClear(server: ServerInfo, all: Boolean, ids: List<String> = emptyList()): Int =
        FileApi.recycleClear(clientFactory(server), all, ids)

    open suspend fun compress(server: ServerInfo, paths: List<String>, format: String): String =
        FileApi.compress(clientFactory(server), paths, format)

    open suspend fun decompress(server: ServerInfo, path: String): String =
        FileApi.decompress(clientFactory(server), path)

    open suspend fun chmod(server: ServerInfo, path: String, mode: String) =
        FileApi.chmod(clientFactory(server), path, mode)

    open suspend fun copy(server: ServerInfo, paths: List<String>, dst: String): FileCopyResp =
        FileApi.copy(clientFactory(server), paths, dst)

    open suspend fun move(server: ServerInfo, src: String, dst: String) =
        FileApi.move(clientFactory(server), src, dst)

    open suspend fun tree(server: ServerInfo, path: String): FileTreeResp =
        FileApi.tree(clientFactory(server), path)

    open suspend fun search(server: ServerInfo, q: String, limit: Int = 200, type: String = "all", root: String? = null): FileSearchResp =
        FileApi.search(clientFactory(server), q, limit, type, root)
}
