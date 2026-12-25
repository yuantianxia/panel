package cn.clupanel.panel.ui.feature.terminal

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.util.friendlyError
import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.data.TermHost
import cn.clupanel.panel.data.repo.SettingRepo
import java.lang.ref.WeakReference
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import okio.ByteString

data class TerminalUiState(
    val output: String = "",
    val connected: Boolean = false,
    val connecting: Boolean = false,
    val statusText: String = "连接中…",
    val target: String = "local", // "local" 或 "ssh:<hostId>"
    val hosts: List<TermHost> = emptyList(),
    val input: String = "",
    val history: List<String> = emptyList(),
    val histIndex: Int = -1,
)

class TerminalViewModel(
    private val server: ServerInfo,
    private val settingRepo: SettingRepo = SettingRepo(),
    private val initialTarget: String = "local",
) : BaseViewModel() {

    private val _ui = MutableStateFlow(TerminalUiState())
    val ui: StateFlow<TerminalUiState> = _ui.asStateFlow()

    @Volatile private var webSocket: WebSocket? = null
    @Volatile private var wsClient: OkHttpClient? = null
    @Volatile private var cleared = false
    private var connectGen = 0L
    private var heartbeatJob: Job? = null
    private val outputChannel = Channel<Pair<Long, String>>(Channel.UNLIMITED)

    init {
        // 批量合并 WS 高频小块输出，避免每条消息触发一次 UI 重组
        viewModelScope.launch(Dispatchers.Main) {
            for (item in outputChannel) {
                val sb = StringBuilder(item.second)
                while (true) {
                    val next = outputChannel.tryReceive().getOrNull() ?: break
                    if (next.first == item.first) sb.append(next.second)
                }
                if (item.first == connectGen && !cleared) {
                    _ui.update { st -> st.copy(output = capBuffer(st.output + sb.toString())) }
                }
            }
        }
        loadHosts()
        connect(initialTarget)
    }

    fun loadHosts() {
        viewModelScope.launch {
            when (val r = safeCall { settingRepo.termHosts(server) }) {
                is ApiResult.Success -> _ui.update { it.copy(hosts = r.value) }
                is ApiResult.Failure -> Unit // 主机列表非关键，失败静默保留本机终端
            }
        }
    }

    fun selectTarget(target: String) {
        if (target == _ui.value.target) return
        connect(target)
    }

    fun reconnect() = connect(_ui.value.target)

    fun connect(target: String) {
        if (cleared) return
        val gen = ++connectGen
        heartbeatJob?.cancel()
        heartbeatJob = null
        runCatching { webSocket?.close(1000, "bye") }
        webSocket = null

        val hostId = target.removePrefix("ssh:").toLongOrNull() ?: 0L
        val containerName = if (target.startsWith("docker:")) target.removePrefix("docker:") else ""
        val label = when {
            target == "local" -> "本机"
            target.startsWith("ssh:") -> "SSH"
            target.startsWith("docker:") -> "容器:$containerName"
            target.startsWith("node:") -> "节点#${target.removePrefix("node:")}"
            else -> "本机"
        }
        _ui.update {
            it.copy(
                target = target,
                output = "",
                connected = false,
                connecting = true,
                statusText = "正在连接$label…",
            )
        }

        val token = ServerStore.token(server.host)
        val httpUrl = server.host.trimEnd('/').toHttpUrl().newBuilder()
            .encodedPath(
                when {
                    target == "local" -> "/api/ws/terminal"
                    target.startsWith("ssh:") -> "/api/ws/ssh"
                    target.startsWith("docker:") -> "/api/ws/docker-exec"
                    target.startsWith("node:") -> "/api/ws/nodeterm/${target.removePrefix("node:").toLongOrNull() ?: 0L}"
                    else -> "/api/ws/terminal"
                },
            )
            .addQueryParameter("cols", "120")
            .addQueryParameter("rows", "32")
            .apply {
                when {
                    target.startsWith("ssh:") -> addQueryParameter("host_id", hostId.toString())
                    target.startsWith("docker:") -> {
                        addQueryParameter("name", containerName)
                        addQueryParameter("sh", "bash")
                    }
                }
            }
            .build()
        // 复用 Http.clientFor 确保 TOFU 自签证书信任、SSLContext 与鉴权拦截器一致；OkHttp 内部将 https 升级为 wss
        val client = Http.clientFor(server, token).newBuilder()
            .pingInterval(30, TimeUnit.SECONDS)
            .readTimeout(0, TimeUnit.SECONDS)
            .build()
        wsClient = client

        val reqBuilder = Request.Builder().url(httpUrl)
        if (!token.isNullOrBlank()) reqBuilder.header("Authorization", "Bearer $token")
        if (server.entrance.isNotBlank()) reqBuilder.header("Cookie", "wm_entrance=${server.entrance}")

        val listener = TermListener(WeakReference(this), gen, label)
        webSocket = client.newWebSocket(reqBuilder.build(), listener)
    }

    fun onInputChange(v: String) = _ui.update { it.copy(input = v) }

    fun sendCommand() {
        val cmd = _ui.value.input
        if (cmd.isBlank()) return
        val ok = sendRaw(cmd + "\n")
        if (ok) {
            _ui.update { st ->
                val h = (st.history + cmd.trim()).takeLast(MAX_HISTORY)
                st.copy(input = "", history = h, histIndex = -1)
            }
        }
    }

    /** 发送控制字节/按键序列（Tab、Esc、方向键、快捷符号等），不带换行。 */
    fun sendKeys(seq: String) {
        sendRaw(seq)
    }

    private fun sendRaw(data: String): Boolean {
        val w = webSocket
        if (w == null || !_ui.value.connected) {
            toast("未连接或发送失败，连接可能已断开", NoticeKind.Error)
            return false
        }
        val frame = buildJsonObject {
            put("type", JsonPrimitive("input"))
            put("data", JsonPrimitive(data))
        }.toString()
        val ok = w.send(frame)
        if (!ok) {
            // OkHttp 返回 false：连接已断或发送队列满，明示用户而非静默丢弃
            toast("未连接或发送失败，连接可能已断开", NoticeKind.Error)
            _ui.update { it.copy(connected = false, statusText = "连接已断开，可点击重连") }
            heartbeatJob?.cancel()
        }
        return ok
    }

    fun resendHistory(cmd: String) {
        onInputChange(cmd)
        sendCommand()
    }

    fun histMove(dir: Int) {
        val st = _ui.value
        if (st.history.isEmpty()) return
        val next = if (dir < 0) {
            // 向上翻更早历史
            if (st.histIndex == -1) st.history.lastIndex else (st.histIndex - 1).coerceAtLeast(0)
        } else {
            // 向下翻回当前输入
            if (st.histIndex < 0 || st.histIndex >= st.history.lastIndex) -1 else st.histIndex + 1
        }
        _ui.update {
            it.copy(histIndex = next, input = if (next < 0) "" else st.history[next])
        }
    }

    private fun isCurrent(gen: Long): Boolean = !cleared && gen == connectGen

    private fun markDisconnected(gen: Long, status: String) {
        if (!isCurrent(gen)) return
        heartbeatJob?.cancel()
        heartbeatJob = null
        _ui.update { it.copy(connected = false, connecting = false, statusText = status) }
    }

    private fun startHeartbeat(gen: Long) {
        heartbeatJob?.cancel()
        heartbeatJob = viewModelScope.launch {
            while (isActive) {
                // 应用层保活：每 4 分钟发一次空 input，防后端 10 分钟空闲计时断开（对齐 Web keepAlive）
                delay(4 * 60 * 1000L)
                if (!isCurrent(gen) || !_ui.value.connected) break
                webSocket?.send("""{"type":"input","data":""}""")
            }
        }
    }

    override fun onCleared() {
        cleared = true
        connectGen++
        heartbeatJob?.cancel()
        heartbeatJob = null
        runCatching { webSocket?.close(1000, null) }
        webSocket = null
        wsClient = null
        outputChannel.close()
        super.onCleared()
    }

    private class TermListener(
        private val ref: WeakReference<TerminalViewModel>,
        private val gen: Long,
        private val label: String,
    ) : WebSocketListener() {
        override fun onOpen(webSocket: WebSocket, response: Response) {
            val vm = ref.get()
            if (vm == null || !vm.isCurrent(gen)) {
                webSocket.close(1000, null)
                return
            }
            vm.webSocket = webSocket
            vm._ui.update {
                it.copy(
                    connected = true,
                    connecting = false,
                    statusText = "已连接（$label）",
                )
            }
            webSocket.send("""{"type":"resize","cols":120,"rows":32}""")
            vm.startHeartbeat(gen)
        }

        override fun onMessage(webSocket: WebSocket, text: String) {
            val vm = ref.get() ?: return
            if (!vm.isCurrent(gen)) return
            val jsonObj = runCatching {
                Http.json.parseToJsonElement(text) as? JsonObject
            }.getOrNull()
            val type = ((jsonObj?.get("type")) as? JsonPrimitive)?.content
            if (type != null) {
                // 控制帧白名单正向处理：避免 banner/pong/title 等未知类型混入 PTY 输出
                when (type) {
                    "exit" -> {
                        val msg = (jsonObj["data"] as? JsonPrimitive)?.content?.takeIf { it.isNotBlank() } ?: "连接已断开"
                        vm.markDisconnected(gen, "已断开：$msg")
                        vm.outputChannel.trySend(gen to "\n[$msg]\n")
                        runCatching { webSocket.close(1000, "bye") }
                        if (vm.webSocket === webSocket) vm.webSocket = null
                    }
                    "data", "output" -> {
                        val data = (jsonObj["data"] as? JsonPrimitive)?.content
                        if (!data.isNullOrEmpty()) vm.outputChannel.trySend(gen to cleanAnsi(data))
                    }
                    "connected", "pong", "banner", "title" -> Unit
                    "idle" -> {
                        val msg = (jsonObj["data"] as? JsonPrimitive)?.content.orEmpty()
                        if (msg.isNotBlank()) vm.toast(msg, NoticeKind.Info)
                    }
                    else -> Unit // 其它带 type 的扩展控制帧忽略，不写入终端
                }
            } else {
                // 兼容旧版服务端非 JSON 的纯文本 PTY 输出帧（服务端现版本 PTY 输出走二进制帧）
                vm.outputChannel.trySend(gen to cleanAnsi(text))
            }
        }

        override fun onMessage(webSocket: WebSocket, bytes: ByteString) {
            val vm = ref.get() ?: return
            if (!vm.isCurrent(gen)) return
            vm.outputChannel.trySend(gen to cleanAnsi(bytes.utf8()))
        }

        override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
            val vm = ref.get() ?: return
            if (!vm.isCurrent(gen)) return
            if (vm.webSocket === webSocket) vm.webSocket = null
            vm.markDisconnected(gen, "连接失败：${friendlyError(t)}")
        }

        override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
            val vm = ref.get() ?: return
            if (!vm.isCurrent(gen)) return
            if (vm.webSocket === webSocket) vm.webSocket = null
            vm.markDisconnected(gen, "已断开")
        }
    }

    companion object {
        private const val MAX_HISTORY = 50
        private const val MAX_BUFFER_CHARS = 200_000
        private const val MAX_BUFFER_LINES = 2_000

        private val ANSI_OSC = Regex("\u001B\\][^\u0007\u001B]*(?:\u0007|\u001B\\\\)")
        private val ANSI_CSI = Regex("\u001B\\[[0-9;?]*[ -/]*[@-~]")
        private val ANSI_ESC = Regex("\u001B[@-_]")

        private fun cleanAnsi(s: String): String {
            val stripped = s.replace(ANSI_OSC, "").replace(ANSI_CSI, "").replace(ANSI_ESC, "")
            val sb = StringBuilder(stripped.length)
            var prevCr = false
            for (ch in stripped) {
                when {
                    ch == '\r' -> {
                        sb.append('\n')
                        prevCr = true
                    }
                    ch == '\n' -> {
                        if (!prevCr) sb.append('\n')
                        prevCr = false
                    }
                    ch == '\t' || ch.code >= 32 -> {
                        sb.append(ch)
                        prevCr = false
                    }
                    else -> prevCr = false
                }
            }
            return sb.toString()
        }

        private fun capBuffer(text: String): String {
            var s = text
            if (s.length > MAX_BUFFER_CHARS) s = s.takeLast(MAX_BUFFER_CHARS)
            // 快速估算行数：仅在字符截断后或长度接近上限时统计换行，防止长期会话行数无限膨胀
            var lines = 1
            for (ch in s) if (ch == '\n') lines++
            if (lines > MAX_BUFFER_LINES + 200) {
                var idx = 0
                var dropLines = lines - MAX_BUFFER_LINES
                while (idx < s.length && dropLines > 0) {
                    if (s[idx] == '\n') dropLines--
                    idx++
                }
                s = s.substring(idx)
            }
            return s
        }
    }
}
