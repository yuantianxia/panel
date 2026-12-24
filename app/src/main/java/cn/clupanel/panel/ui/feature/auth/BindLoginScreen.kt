package cn.clupanel.panel.ui.feature.auth

import android.os.Build
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.session.SessionManager
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class BindLoginUiState(
    val busy: Boolean = false,
    val error: String? = null,
    val done: Boolean = false,
)

class BindLoginViewModel(
    private val server: ServerInfo,
    private val bindKey: String,
    private val repo: AuthRepo = AuthRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(BindLoginUiState())
    val ui: StateFlow<BindLoginUiState> = _ui.asStateFlow()

    private var started = false

    init {
        startLogin(isAuto = true)
    }

    private fun startLogin(isAuto: Boolean) {
        if (isAuto) {
            if (started) return
            started = true
        }
        val current = _ui.value
        if (current.busy || current.done) return
        viewModelScope.launch {
            _ui.update { it.copy(busy = true, error = null) }
            when (val r = safeCall { repo.bindLogin(server, bindKey, DEVICE_NAME) }) {
                is ApiResult.Success -> {
                    SessionManager.enter(ServerStore.byHost(server.host) ?: server)
                    _ui.update { it.copy(busy = false, done = true, error = null) }
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false, error = r.message) }
                }
            }
        }
    }

    fun retry() = startLogin(isAuto = false)

    fun consumeDone() {
        if (_ui.value.done) _ui.update { it.copy(done = false) }
    }

    companion object {
        private val DEVICE_NAME: String = "${Build.MANUFACTURER} ${Build.MODEL}".trim()
    }
}

@Composable
fun BindLoginScreen(host: String, bindKey: String, onBack: () -> Unit, onLoggedIn: () -> Unit) {
    val server = remember(host) { ServerStore.byHost(host) ?: ServerInfo(host = host) }
    val vm: BindLoginViewModel = screenViewModel(key = "bind-$host-$bindKey") { BindLoginViewModel(server, bindKey) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    LaunchedEffect(ui.done) {
        if (ui.done) {
            vm.consumeDone()
            onLoggedIn()
        }
    }

    PageScaffold(title = "绑定登录", onBack = onBack, vm = vm) { pad ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(pad)
                .padding(16.dp),
            verticalArrangement = androidx.compose.foundation.layout.Arrangement.Center,
        ) {
            PanelCard(contentPadding = 24.dp) {
                Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                    Surface(
                        modifier = Modifier.size(56.dp),
                        shape = RoundedCornerShape(16.dp),
                        color = MaterialTheme.colorScheme.primaryContainer,
                    ) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            Icon(
                                Icons.Outlined.Link,
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.primary,
                                modifier = Modifier
                                    .padding(top = 16.dp)
                                    .size(24.dp),
                            )
                        }
                    }
                    Spacer(Modifier.height(16.dp))
                    Text("绑定密钥免密登录", fontSize = 18.sp, fontWeight = FontWeight.Bold)
                    Spacer(Modifier.height(6.dp))
                    Text(server.host, fontSize = 12.sp, fontFamily = FontFamily.Monospace, color = MaterialTheme.colorScheme.onSurfaceVariant)

                    if (ui.error != null) {
                        Spacer(Modifier.height(18.dp))
                        ErrorBanner(ui.error!!)
                        Spacer(Modifier.height(18.dp))
                        Button(onClick = { vm.retry() }, modifier = Modifier.fillMaxWidth()) { Text("重试") }
                        Spacer(Modifier.height(8.dp))
                        OutlinedButton(onClick = onBack, modifier = Modifier.fillMaxWidth()) { Text("取消") }
                    } else {
                        Spacer(Modifier.height(24.dp))
                        CircularProgressIndicator(modifier = Modifier.size(28.dp), strokeWidth = 2.5.dp)
                        Spacer(Modifier.height(14.dp))
                        Text(
                            if (ui.done) "登录成功，正在进入面板…" else "正在使用绑定密钥免密登录…",
                            fontSize = 14.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            textAlign = TextAlign.Center,
                        )
                        Spacer(Modifier.height(12.dp))
                    }
                }
            }
        }
    }
}
