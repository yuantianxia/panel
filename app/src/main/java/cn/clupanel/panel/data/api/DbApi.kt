package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.*
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

@Serializable
private data class DbNameReq(val name: String)

@Serializable
private data class MysqlCreateUserReq(val name: String, val host: String, val password: String)

@Serializable
private data class PgCreateUserReq(val name: String, val password: String)

@Serializable
private data class MysqlGrantReq(val user: String, val host: String, val db: String)

@Serializable
private data class PgGrantReq(val user: String, val db: String)

@Serializable
private data class BackupCreateReq(val engine: String, val database: String)

private fun JsonArray.stringField(): List<String> = mapNotNull { el ->
    when (el) {
        is JsonObject -> (el["name"] as? JsonPrimitive)?.content?.takeIf { it.isNotEmpty() }
        is JsonPrimitive -> if (el is JsonNull) null else el.content.takeIf { it.isNotEmpty() }
        else -> null
    }
}

object DbApi {
    suspend fun status(c: PanelClient): DbStatus =
        c.request<DbStatus>("GET", "/api/dbmgr/status") ?: DbStatus()

    /** 数据库列表：后端返回 [{name, charset, size_bytes, ...}]（非裸字符串数组），宽松提取 name。 */
    suspend fun databases(c: PanelClient, engine: String): List<String> {
        val arr = c.request<JsonArray>("GET", "/api/dbmgr/${encodePathSegment(engine)}/databases") ?: return emptyList()
        return arr.stringField()
    }

    suspend fun createDatabase(c: PanelClient, engine: String, name: String) {
        c.request<Unit>("POST", "/api/dbmgr/${encodePathSegment(engine)}/databases", Http.json.encodeToString(DbNameReq(name)))
    }

    suspend fun deleteDatabase(c: PanelClient, engine: String, name: String) {
        c.request<Unit>("DELETE", "/api/dbmgr/${encodePathSegment(engine)}/databases/${encodePathSegment(name)}")
    }

    /** 用户列表：mysql 返回 [{user,host,...}]，pg 返回 [{name,superuser,...}]（亦兼容字符串数组）。 */
    suspend fun users(c: PanelClient, engine: String): List<DbUserRow> {
        val arr = c.request<JsonArray>("GET", "/api/dbmgr/${encodePathSegment(engine)}/users") ?: return emptyList()
        return arr.mapNotNull { el ->
            when (el) {
                is JsonObject -> {
                    val u = ((el["user"] as? JsonPrimitive)?.content ?: (el["name"] as? JsonPrimitive)?.content).orEmpty()
                    val h = (el["host"] as? JsonPrimitive)?.content.orEmpty()
                    if (u.isNotEmpty()) DbUserRow(u, h) else null
                }
                is JsonPrimitive -> if (el is JsonNull || el.content.isBlank()) null else DbUserRow(user = el.content)
                else -> null
            }
        }
    }

    suspend fun createUser(c: PanelClient, engine: String, name: String, host: String, password: String) {
        val body = if (engine == "mysql") {
            // 后端 mysqlCreateUser Host 为 binding:"required"，空值须给 %，否则绑定直接 400
            Http.json.encodeToString(MysqlCreateUserReq(name, host.ifBlank { "%" }, password))
        } else {
            Http.json.encodeToString(PgCreateUserReq(name, password))
        }
        c.request<Unit>("POST", "/api/dbmgr/${encodePathSegment(engine)}/users", body)
    }

    suspend fun grant(c: PanelClient, engine: String, user: String, host: String, db: String) {
        // 后端未传 preset/privileges 时默认 preset=all（resolveMysqlPrivs / pgPresetSQL 均如此）
        val body = if (engine == "mysql") {
            Http.json.encodeToString(MysqlGrantReq(user, host.ifBlank { "%" }, db))
        } else {
            Http.json.encodeToString(PgGrantReq(user, db))
        }
        c.request<Unit>("POST", "/api/dbmgr/${encodePathSegment(engine)}/grant", body)
    }

    suspend fun deleteUser(c: PanelClient, engine: String, user: String, host: String = "") {
        if (engine == "mysql") {
            val h = encodePathSegment(host.ifBlank { "%" })
            c.request<Unit>("DELETE", "/api/dbmgr/mysql/users/${encodePathSegment(user)}/$h")
        } else {
            c.request<Unit>("DELETE", "/api/dbmgr/pg/users/${encodePathSegment(user)}")
        }
    }

    /** 备份列表：GET /api/dbmgr/backup/list 后端不支持过滤参数（全量返回），此处按 engine/database 客户端过滤。 */
    suspend fun backups(c: PanelClient, engine: String = "", database: String = ""): List<DbBackup> {
        val all = c.request<List<DbBackup>>("GET", "/api/dbmgr/backup/list") ?: emptyList()
        return all.filter { (engine.isBlank() || it.engine == engine) && (database.isBlank() || it.database == database) }
    }

    /** 创建备份：POST /api/dbmgr/backup body {engine, database}（后端返回 {file, size}，可能耗时较长）。 */
    suspend fun createBackup(c: PanelClient, engine: String, database: String) {
        c.request<Unit>("POST", "/api/dbmgr/backup", Http.json.encodeToString(BackupCreateReq(engine, database)))
    }
}
