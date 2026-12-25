package cn.clupanel.panel.data.api

import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.PanelClient
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString

// ---- 主机收藏（/api/term/hosts，凭据不回传） ----

@Serializable
data class SshHost(
    val id: Long = 0,
    val name: String = "",
    val host: String = "",
    val port: Int = 22,
    val username: String = "",
    val auth_type: String = "password",
    val has_password: Boolean = false,
    val has_key: Boolean = false,
    val sort: Int = 0,
    val created_at: String = "",
)

@Serializable
data class SshHostFingerprint(
    val host: String = "",
    val port: Int = 22,
    val fingerprint: String = "",
)

// ---- 本机 SSH（/api/term/localssh） ----

@Serializable
data class SshAuthKey(
    val type: String = "",
    val fingerprint: String = "",
    val comment: String = "",
)

@Serializable
data class SshLocalStatus(
    val supported: Boolean = true,
    val running: Boolean = false,
    val service_name: String = "",
    val port: Int = 22,
    val password_auth: Boolean = true,
    val pubkey_auth: Boolean = true,
    val permit_root_login: String = "",
    val current_user: String = "",
    val home_dir: String = "",
    val auth_keys: List<SshAuthKey> = emptyList(),
    val config_path: String = "",
)

@Serializable
data class SshKeyPair(
    val public_key: String = "",
    val private_key: String = "",
    val fingerprint: String = "",
    val key_type: String = "",
)

@Serializable
data class SshAddr(
    val ip: String = "",
    val kind: String = "",
    val source: String = "",
    val note: String = "",
)

@Serializable
data class SshConfigInfo(
    val addresses: List<SshAddr> = emptyList(),
    val port: Int = 22,
    val username: String = "root",
    val password_auth: Boolean = true,
    val pubkey_auth: Boolean = true,
)

@Serializable
data class SshEnableKeyResult(
    val ok: Boolean = false,
    val public_key: String = "",
)

@Serializable
private data class SshHostSaveReq(
    val name: String,
    val host: String,
    val port: Int,
    val username: String,
    val auth_type: String,
    val password: String = "",
    val private_key: String = "",
    val passphrase: String = "",
)

@Serializable
private data class SshReorderReq(val ids: List<Long>)

@Serializable
private data class SshPasswordReq(val username: String, val new_password: String)

@Serializable
private data class SshKeygenReq(val key_type: String, val comment: String)

@Serializable
private data class SshEnableKeyReq(val private_key: String, val passphrase: String = "")

@Serializable
private data class SshPasswordAuthReq(val enable: Boolean)

object SshOpsApi {
    // ---- 主机收藏 ----

    suspend fun hosts(c: PanelClient): List<SshHost> =
        c.request<List<SshHost>>("GET", "/api/term/hosts") ?: emptyList()

    suspend fun createHost(
        c: PanelClient,
        name: String,
        host: String,
        port: Int,
        username: String,
        authType: String,
        password: String,
        privateKey: String,
        passphrase: String,
    ): SshHost? = c.request<SshHost>(
        "POST",
        "/api/term/hosts",
        Http.json.encodeToString(SshHostSaveReq(name, host, port, username, authType, password, privateKey, passphrase)),
    )

    /** 编辑主机：password/private_key/passphrase 传空字符串时后端保持原值不变。 */
    suspend fun updateHost(
        c: PanelClient,
        id: Long,
        name: String,
        host: String,
        port: Int,
        username: String,
        authType: String,
        password: String,
        privateKey: String,
        passphrase: String,
    ): SshHost? = c.request<SshHost>(
        "PUT",
        "/api/term/hosts/$id",
        Http.json.encodeToString(SshHostSaveReq(name, host, port, username, authType, password, privateKey, passphrase)),
    )

    suspend fun deleteHost(c: PanelClient, id: Long) {
        c.request<Unit>("DELETE", "/api/term/hosts/$id")
    }

    suspend fun reorderHosts(c: PanelClient, ids: List<Long>) {
        c.request<Unit>("POST", "/api/term/hosts/reorder", Http.json.encodeToString(SshReorderReq(ids)))
    }

    /** 返回数据库中已信任的 TOFU 指纹（未连接过时为空串），不是实时连接远端探测。 */
    suspend fun hostFingerprint(c: PanelClient, id: Long): SshHostFingerprint =
        c.request<SshHostFingerprint>("GET", "/api/term/hosts/$id/fingerprint") ?: SshHostFingerprint()

    suspend fun resetHostFingerprint(c: PanelClient, id: Long) {
        c.request<Unit>("DELETE", "/api/term/hosts/$id/fingerprint")
    }

    // ---- 本机 SSH（仅 Linux） ----

    suspend fun localStatus(c: PanelClient): SshLocalStatus =
        c.request<SshLocalStatus>("GET", "/api/term/localssh/status") ?: SshLocalStatus()

    suspend fun changePassword(c: PanelClient, username: String, newPassword: String) {
        c.request<Unit>("POST", "/api/term/localssh/password", Http.json.encodeToString(SshPasswordReq(username, newPassword)))
    }

    suspend fun keygen(c: PanelClient, keyType: String, comment: String): SshKeyPair =
        c.request<SshKeyPair>("POST", "/api/term/localssh/keygen", Http.json.encodeToString(SshKeygenReq(keyType, comment)))
            ?: SshKeyPair(key_type = keyType)

    /** 部署私钥对应公钥到面板运行用户的 ~/.ssh/authorized_keys，并确保 PubkeyAuthentication=yes。 */
    suspend fun enableKey(c: PanelClient, privateKey: String, passphrase: String): SshEnableKeyResult =
        c.request<SshEnableKeyResult>(
            "POST",
            "/api/term/localssh/enable-key",
            Http.json.encodeToString(SshEnableKeyReq(privateKey, passphrase)),
        ) ?: SshEnableKeyResult()

    suspend fun setPasswordAuth(c: PanelClient, enable: Boolean) {
        c.request<Unit>("POST", "/api/term/localssh/password-auth", Http.json.encodeToString(SshPasswordAuthReq(enable)))
    }

    suspend fun configInfo(c: PanelClient): SshConfigInfo =
        c.request<SshConfigInfo>("GET", "/api/term/localssh/config-info") ?: SshConfigInfo()
}
