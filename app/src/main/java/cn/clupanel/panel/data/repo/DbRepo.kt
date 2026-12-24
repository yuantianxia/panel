package cn.clupanel.panel.data.repo

import cn.clupanel.panel.data.DbBackup
import cn.clupanel.panel.data.DbStatus
import cn.clupanel.panel.data.DbUserRow
import cn.clupanel.panel.data.PanelClient
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.DbApi
import cn.clupanel.panel.data.clientFor

open class DbRepo(private val clientFactory: (ServerInfo) -> PanelClient = ::clientFor) {
    open suspend fun status(server: ServerInfo): DbStatus = DbApi.status(clientFactory(server))

    open suspend fun databases(server: ServerInfo, engine: String): List<String> =
        DbApi.databases(clientFactory(server), engine)

    open suspend fun createDatabase(server: ServerInfo, engine: String, name: String) =
        DbApi.createDatabase(clientFactory(server), engine, name)

    open suspend fun deleteDatabase(server: ServerInfo, engine: String, name: String) =
        DbApi.deleteDatabase(clientFactory(server), engine, name)

    open suspend fun users(server: ServerInfo, engine: String): List<DbUserRow> =
        DbApi.users(clientFactory(server), engine)

    open suspend fun createUser(server: ServerInfo, engine: String, name: String, host: String, password: String) =
        DbApi.createUser(clientFactory(server), engine, name, host, password)

    open suspend fun grant(server: ServerInfo, engine: String, user: String, host: String, db: String) =
        DbApi.grant(clientFactory(server), engine, user, host, db)

    open suspend fun deleteUser(server: ServerInfo, engine: String, user: String, host: String = "") =
        DbApi.deleteUser(clientFactory(server), engine, user, host)

    open suspend fun backups(server: ServerInfo, engine: String = "", database: String = ""): List<DbBackup> =
        DbApi.backups(clientFactory(server), engine, database)

    open suspend fun createBackup(server: ServerInfo, engine: String, database: String) =
        DbApi.createBackup(clientFactory(server), engine, database)
}
