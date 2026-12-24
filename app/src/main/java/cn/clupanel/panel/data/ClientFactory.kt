package cn.clupanel.panel.data

/** 当前服务器的已认证客户端（token 从 ServerStore 读取）。 */
fun clientFor(server: ServerInfo): PanelClient =
    PanelClient(server, ServerStore.token(server.host))

/** JsonObject → Map<String,String>（仅取 primitive 字段，数组/嵌套对象跳过——防强类型 Map 解析遇数组炸）。 */
internal fun jsonObjToMap(o: kotlinx.serialization.json.JsonObject?): Map<String, String> =
    o?.entries?.mapNotNull { (k, v) ->
        (v as? kotlinx.serialization.json.JsonPrimitive)?.let { k to it.content }
    }?.toMap() ?: emptyMap()

/** APP 当前版本号（来自 build.gradle.kts versionName，构建期注入 BuildConfig）。 */
object BuildVersion {
    val CURRENT: String get() = cn.clupanel.panel.BuildConfig.VERSION_NAME
}
