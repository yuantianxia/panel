package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.FileList
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.FileApi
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
}
