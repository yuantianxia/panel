package cn.clupanel.panel.ui.feature.auth

import android.os.Build
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.session.SessionManager
import cn.clupanel.panel.core.util.Totp
import cn.clupanel.panel.core.util.shortHost
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.theme.CluTheme
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class LoginUiState(
    val username: String = "",
    val password: String = "",
    val code: String = "",
    val need2fa: Boolean = false,
    val busy: Boolean = false,
    val error: String? = null,
    val qrAuthFailed: String? = null,
    val qrApproved: Boolean = false,
    val loggedInReady: Boolean = false,
    val successMessage: String? = null,
)

class LoginViewModel(
    private val server: ServerInfo,
    private val qrKey: String,
    private val repo: AuthRepo = AuthRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(LoginUiState())
    val ui: StateFlow<LoginUiState> = _ui.asStateFlow()

    fun onUsernameChange(value: String) {
        if (_ui.value.busy) return
        _ui.update { it.copy(username = value, error = null) }
    }

    fun onPasswordChange(value: String) {
        if (_ui.value.busy) return
        _ui.update { it.copy(password = value, error = null) }
    }

    fun onCodeChange(value: String) {
        if (_ui.value.busy) return
        _ui.update { it.copy(code = value.filter { c -> c.isDigit() }.take(6), error = null) }
    }

    fun fillLocalTotp() {
        val current = Totp.code(ServerStore.totpSecret())
        if (current == null) {
            toast("本机未绑定有效的验证器密钥", NoticeKind.Info)
        } else {
            _ui.update { it.copy(code = current, error = null) }
        }
    }

    fun login() {
        val s = _ui.value
        if (s.busy || s.qrApproved) return
        when {
            s.username.trim().isEmpty() -> {
                _ui.update { it.copy(error = "请输入用户名") }
                return
            }
            s.password.isEmpty() -> {
                _ui.update { it.copy(error = "请输入密码") }
                return
            }
            s.need2fa && s.code.trim().length != 6 -> {
                _ui.update { it.copy(error = "请输入 6 位两因素验证码") }
                return
            }
        }
        viewModelScope.launch {
            _ui.update { it.copy(busy = true, error = null, qrAuthFailed = null, successMessage = null) }
            val deviceName = "${Build.MANUFACTURER} ${Build.MODEL}".trim()
            when (val r = safeCall { repo.login(server, s.username.trim(), s.password, s.code.trim(), deviceName) }) {
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false, error = r.message) }
                }
                is ApiResult.Success -> {
                    if (r.value.need_2fa) {
                        val current = s.code
                        val auto = if (current.isBlank()) Totp.code(ServerStore.totpSecret()) else current
                        _ui.update {
                            it.copy(
                                busy = false,
                                need2fa = true,
                                code = auto.orEmpty(),
                                error = if (auto.isNullOrBlank()) "该账号已启用两因素验证，请输入 6 位验证码" else null,
                            )
                        }
                    } else if (qrKey.isBlank()) {
                        _ui.update { it.copy(busy = false, loggedInReady = true, successMessage = "登录成功") }
                    } else {
                        _ui.update { it.copy(successMessage = "登录成功，正在为浏览器授权…", error = null) }
                        approveQr()
                    }
                }
            }
        }
    }

    fun retryQrApprove() {
        if (_ui.value.busy || qrKey.isBlank()) return
        viewModelScope.launch {
            _ui.update { it.copy(busy = true, error = null, qrAuthFailed = null, successMessage = "正在为浏览器重新授权…") }
            approveQr()
        }
    }

    private suspend fun approveQr() {
        when (val r = safeCall { repo.qrApprove(server, qrKey) }) {
            is ApiResult.Success -> {
                _ui.update {
                    it.copy(
                        busy = false,
                        qrApproved = true,
                        qrAuthFailed = null,
                        successMessage = "已确认，浏览器将自动登录",
                    )
                }
            }
            is ApiResult.Failure -> {
                _ui.update {
                    it.copy(
                        busy = false,
                        qrApproved = false,
                        qrAuthFailed = r.message,
                        successMessage = null,
                    )
                }
            }
        }
    }

    fun requestEnter() {
        _ui.update { it.copy(loggedInReady = true) }
    }

    fun consumeLoggedIn() {
        if (_ui.value.loggedInReady) _ui.update { it.copy(loggedInReady = false) }
    }
}

@Composable
fun LoginScreen(host: String, qrKey: String, onBack: () -> Unit, onLoggedIn: () -> Unit) {
    val server = remember(host) { ServerStore.byHost(host) ?: ServerInfo(host = host) }
    val vm: LoginViewModel = screenViewModel(key = "login-$host-$qrKey") { LoginViewModel(server, qrKey) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    LaunchedEffect(ui.loggedInReady) {
        if (ui.loggedInReady) {
            vm.consumeLoggedIn()
            SessionManager.enter(ServerStore.byHost(host) ?: server)
            onLoggedIn()
        }
    }

    PageScaffold(
        title = "登录服务器",
        onBack = onBack,
        vm = vm,
    ) { pad ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(pad)
                .verticalScroll(rememberScrollState())
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            PanelCard {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Outlined.Dns, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(22.dp))
                    Spacer(Modifier.width(10.dp))
                    Column(Modifier.weight(1f)) {
                        Text(server.name.ifBlank { shortHost(server.host) }, fontWeight = FontWeight.SemiBold, fontSize = 16.sp)
                        Text(server.host, fontSize = 12.sp, fontFamily = FontFamily.Monospace, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    if (qrKey.isNotBlank()) StatusBadge("扫码授权", BadgeTone.Info)
                }
                if (server.entrance.isNotBlank()) {
                    Spacer(Modifier.height(8.dp))
                    StatusBadge("入口: ${server.entrance}", BadgeTone.Neutral)
                }
            }

            when {
                ui.qrApproved -> {
                    PanelCard(contentPadding = 24.dp) {
                        Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                            Icon(Icons.Outlined.CheckCircle, contentDescription = null, tint = CluTheme.semantic.success, modifier = Modifier.size(56.dp))
                            Spacer(Modifier.height(14.dp))
                            Text("已确认，浏览器将自动登录", fontSize = 18.sp, fontWeight = FontWeight.Bold)
                            Spacer(Modifier.height(6.dp))
                            Text("授权已生成，点击下方按钮进入面板工作台", fontSize = 13.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            Spacer(Modifier.height(20.dp))
                            Button(onClick = { vm.requestEnter() }, modifier = Modifier.fillMaxWidth()) {
                                Text("进入面板")
                            }
                        }
                    }
                }
                ui.qrAuthFailed != null -> {
                    PanelCard {
                        Text("登录已成功", fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(Modifier.height(10.dp))
                        ErrorBanner("登录成功，但为浏览器授权失败：${ui.qrAuthFailed}；请在 Web 端重新扫码")
                        Spacer(Modifier.height(16.dp))
                        Button(onClick = { vm.requestEnter() }, enabled = !ui.busy, modifier = Modifier.fillMaxWidth()) {
                            Text("仍然进入面板")
                        }
                        Spacer(Modifier.height(8.dp))
                        OutlinedButton(onClick = { vm.retryQrApprove() }, enabled = !ui.busy, modifier = Modifier.fillMaxWidth()) {
                            if (ui.busy) {
                                CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                                Spacer(Modifier.width(8.dp))
                            }
                            Text(if (ui.busy) "正在重新授权…" else "重试浏览器授权")
                        }
                    }
                }
                else -> {
                    if (qrKey.isNotBlank()) {
                        Surface(
                            modifier = Modifier.fillMaxWidth(),
                            shape = RoundedCornerShape(12.dp),
                            color = MaterialTheme.colorScheme.primaryContainer,
                        ) {
                            Row(Modifier.padding(14.dp), verticalAlignment = Alignment.CenterVertically) {
                                Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(20.dp))
                                Spacer(Modifier.width(10.dp))
                                Text(
                                    "登录成功后将为扫码的浏览器授权登录。授权未完成前不会显示已确认。",
                                    fontSize = 12.sp,
                                    color = MaterialTheme.colorScheme.onPrimaryContainer,
                                )
                            }
                        }
                    }
                    PanelCard {
                        if (ui.need2fa) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                Icon(Icons.Outlined.Shield, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(16.dp))
                                Spacer(Modifier.width(6.dp))
                                Text("两因素验证已启用", fontSize = 13.sp, fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.primary)
                            }
                            Spacer(Modifier.height(8.dp))
                        }
                        LabeledField(
                            value = ui.username,
                            onValueChange = vm::onUsernameChange,
                            label = "用户名",
                            enabled = !ui.busy,
                        )
                        Spacer(Modifier.height(8.dp))
                        LabeledField(
                            value = ui.password,
                            onValueChange = vm::onPasswordChange,
                            label = "密码",
                            isPassword = true,
                            enabled = !ui.busy,
                        )
                        if (ui.need2fa) {
                            Spacer(Modifier.height(8.dp))
                            LabeledField(
                                value = ui.code,
                                onValueChange = vm::onCodeChange,
                                label = "两因素验证码（6 位）",
                                placeholder = "000000",
                                keyboardType = KeyboardType.Number,
                                enabled = !ui.busy,
                            )
                            LocalTotpHint(enabled = !ui.busy, onFill = { vm.fillLocalTotp() })
                        }
                        if (ui.error != null) {
                            Spacer(Modifier.height(10.dp))
                            ErrorBanner(ui.error!!)
                        }
                        if (ui.successMessage != null) {
                            Spacer(Modifier.height(10.dp))
                            Text(ui.successMessage!!, fontSize = 13.sp, color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.Medium)
                        }
                        Spacer(Modifier.height(16.dp))
                        Button(onClick = { vm.login() }, enabled = !ui.busy, modifier = Modifier.fillMaxWidth()) {
                            if (ui.busy) {
                                CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                                Spacer(Modifier.width(8.dp))
                            }
                            Text(if (ui.busy) (ui.successMessage ?: "登录中…") else if (ui.need2fa) "验证并登录" else "登录")
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun LocalTotpHint(enabled: Boolean, onFill: () -> Unit) {
    var nowCode by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(Unit) {
        while (true) {
            nowCode = ServerStore.totpSecret().takeIf { it.isNotBlank() }?.let { Totp.code(it) }
            delay(1000)
        }
    }
    val code = nowCode
    if (code != null) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text("本机验证器当前动态码：$code", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.weight(1f))
            TextButton(onClick = onFill, enabled = enabled) { Text("一键填入", fontSize = 12.sp) }
        }
    } else {
        TextButton(onClick = onFill, enabled = enabled) { Text("尝试使用本机验证器填入") }
    }
}
