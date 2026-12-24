package cn.clupanel.panel.core.session

import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.QrData
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServerStore
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow

/** 扫码/深链分发决策（纯函数 resolveQrAction 便于单测）。 */
sealed interface QrAction {
    /** 绑定码：已落库 bindKey，走免密 bind-login。 */
    data class BindLogin(val host: String, val bindKey: String) : QrAction
    /** 已有有效会话且带登录 key：直接扫码授权浏览器登录。 */
    data class Approve(val host: String, val key: String) : QrAction
    /** 已添加服务器且无登录 key，但本机已有会话令牌：直接进入面板。 */
    data class Enter(val host: String) : QrAction
    /** 无会话：先账密登录，登录成功后继续为 qrKey 授权（qrKey 为空则仅进入面板）。 */
    data class Login(val host: String, val qrKey: String) : QrAction
}

fun resolveQrAction(qr: QrData, hasExistingToken: Boolean): QrAction = when {
    qr.bindKey.isNotBlank() -> QrAction.BindLogin(qr.host, qr.bindKey)
    hasExistingToken && qr.key.isBlank() -> QrAction.Enter(qr.host)
    hasExistingToken -> QrAction.Approve(qr.host, qr.key)
    else -> QrAction.Login(qr.host, qr.key)
}

object SessionManager {
    private val _currentServer = MutableStateFlow<ServerInfo?>(null)
    val currentServer: StateFlow<ServerInfo?> = _currentServer.asStateFlow()

    private val _sessionEvents = MutableSharedFlow<String>(extraBufferCapacity = 8)
    val sessionEvents: SharedFlow<String> = _sessionEvents.asSharedFlow()

    /** 跨页面全局提示（不触发清栈/踢出会话），由根 NavHost 的 SnackbarHost 统一展示。 */
    private val _globalMessages = MutableSharedFlow<String>(extraBufferCapacity = 8)
    val globalMessages: SharedFlow<String> = _globalMessages.asSharedFlow()

    fun emitGlobalMessage(text: String) {
        _globalMessages.tryEmit(text)
    }

    /** 冷启动/运行期深链或系统分享进来的原始 clupanel:// 文本，由根 NavHost 消费。 */
    private val _pendingLink = MutableStateFlow<String?>(null)
    val pendingLink: StateFlow<String?> = _pendingLink.asStateFlow()

    fun onDeepLink(raw: String?) {
        val t = raw?.trim().orEmpty()
        if (t.startsWith("clupanel://")) _pendingLink.value = t
    }

    fun consumePendingLink() {
        _pendingLink.value = null
    }

    /** 尝试冷启动恢复上次服务器会话（token 有效或 bindKey 自动重连由上层决定）。 */
    fun restoreLastServer(): ServerInfo? {
        if (_currentServer.value != null) return _currentServer.value
        val last = ServerStore.lastHost() ?: return null
        val s = ServerStore.byHost(last) ?: return null
        if (ServerStore.token(last) != null) {
            enter(s)
            return s
        }
        return null
    }

    fun enter(server: ServerInfo) {
        val fresh = ServerStore.byHost(server.host) ?: server
        _currentServer.value = fresh
        ServerStore.setLastHost(fresh.host)
    }

    fun refreshCurrent(): ServerInfo? {
        val cur = _currentServer.value ?: return null
        val fresh = ServerStore.byHost(cur.host) ?: cur
        _currentServer.value = fresh
        return fresh
    }

    /** 离开当前面板：clearToken=false 仅切换服务器（保留令牌，切回免密）；true 退出并清 token。 */
    fun leave(clearToken: Boolean = false) {
        val cur = _currentServer.value
        if (clearToken && cur != null) {
            ServerStore.setToken(cur.host, null)
            Http.invalidate(cur.host)
        }
        if (cur == null || ServerStore.lastHost() == cur.host) {
            ServerStore.setLastHost(null)
        }
        _currentServer.value = null
    }

    /** 会话 401：仅当仍是当前面板服务器时才清理（防后台旧请求返回 401 误踢新登录会话）。 */
    fun handleUnauthorized(host: String? = null) {
        val cur = _currentServer.value ?: return
        if (host != null && cur.host != host) return
        ServerStore.setToken(cur.host, null)
        Http.invalidate(cur.host)
        if (ServerStore.lastHost() == cur.host) ServerStore.setLastHost(null)
        _currentServer.value = null
        _sessionEvents.tryEmit("登录状态已失效，请重新登录")
    }

    /** 保存扫码/手动录入的绑定服务器并返回最新记录。 */
    fun upsertServer(host: String, entrance: String, name: String = "", bindKey: String = ""): ServerInfo =
        ServerStore.upsert(host, entrance, name, bindKey)
}
