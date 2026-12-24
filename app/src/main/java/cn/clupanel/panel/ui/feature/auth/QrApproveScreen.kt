package cn.clupanel.panel.ui.feature.auth

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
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
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.theme.CluTheme
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class QrApproveUiState(
    val busy: Boolean = false,
    val approved: Boolean = false,
    val error: String? = null,
)

class QrApproveViewModel(
    private val server: ServerInfo,
    private val qrKey: String,
    private val repo: AuthRepo = AuthRepo(),
) : BaseViewModel() {
    private val _ui = MutableStateFlow(QrApproveUiState())
    val ui: StateFlow<QrApproveUiState> = _ui.asStateFlow()

    fun approve() {
        val current = _ui.value
        if (current.busy || current.approved) return
        viewModelScope.launch {
            _ui.update { it.copy(busy = true, error = null) }
            when (val r = safeCall { repo.qrApprove(server, qrKey) }) {
                is ApiResult.Success -> _ui.update { it.copy(busy = false, approved = true, error = null) }
                is ApiResult.Failure -> _ui.update { it.copy(busy = false, approved = false, error = r.message) }
            }
        }
    }
}

@Composable
fun QrApproveScreen(host: String, qrKey: String, onBack: () -> Unit, onDone: () -> Unit) {
    val server = androidx.compose.runtime.remember(host) { ServerStore.byHost(host) ?: ServerInfo(host = host) }
    val vm: QrApproveViewModel = screenViewModel(key = "qr-approve-$host-$qrKey") { QrApproveViewModel(server, qrKey) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    PageScaffold(title = "扫码登录确认", onBack = onBack, vm = vm) { pad ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(pad)
                .padding(16.dp),
            verticalArrangement = Arrangement.Center,
        ) {
            PanelCard(contentPadding = 24.dp) {
                Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                    if (ui.approved) {
                        Icon(Icons.Outlined.CheckCircle, contentDescription = null, tint = CluTheme.semantic.success, modifier = Modifier.size(56.dp))
                        Spacer(Modifier.height(16.dp))
                        Text("已确认，浏览器即将自动登录", fontSize = 18.sp, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
                        Spacer(Modifier.height(8.dp))
                        Text(server.host, fontSize = 12.sp, fontFamily = FontFamily.Monospace, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Spacer(Modifier.height(24.dp))
                        Button(onClick = onDone, modifier = Modifier.fillMaxWidth()) { Text("完成") }
                    } else {
                        Surface(
                            modifier = Modifier.size(60.dp),
                            shape = RoundedCornerShape(16.dp),
                            color = MaterialTheme.colorScheme.primaryContainer,
                        ) {
                            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                Icon(
                                    Icons.Outlined.Shield,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier
                                        .padding(top = 17.dp)
                                        .size(26.dp),
                                )
                            }
                        }
                        Spacer(Modifier.height(16.dp))
                        Text("扫码登录确认", fontSize = 19.sp, fontWeight = FontWeight.Bold)
                        Spacer(Modifier.height(10.dp))
                        Text("服务器地址", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Spacer(Modifier.height(4.dp))
                        Text(server.host, fontSize = 14.sp, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.Medium, textAlign = TextAlign.Center)
                        Spacer(Modifier.height(10.dp))
                        RowServerEntrance(server.entrance)
                        Spacer(Modifier.height(10.dp))
                        Text(
                            "即将允许浏览器免密登录面板。请核对服务器地址无误，确认后该浏览器将获得完整会话。",
                            fontSize = 13.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            textAlign = TextAlign.Center,
                        )
                        if (ui.error != null) {
                            Spacer(Modifier.height(14.dp))
                            ErrorBanner(ui.error!!)
                        }
                        Spacer(Modifier.height(20.dp))
                        Button(onClick = { vm.approve() }, enabled = !ui.busy, modifier = Modifier.fillMaxWidth()) {
                            if (ui.busy) {
                                CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                                Spacer(Modifier.size(8.dp))
                            }
                            Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.size(6.dp))
                            Text(if (ui.busy) "正在授权…" else if (ui.error != null) "重试确认" else "确认登录")
                        }
                        Spacer(Modifier.height(8.dp))
                        OutlinedButton(onClick = onBack, enabled = !ui.busy, modifier = Modifier.fillMaxWidth()) { Text("取消") }
                    }
                }
            }
        }
    }
}

@Composable
private fun RowServerEntrance(entrance: String) {
    if (entrance.isNotBlank()) {
        Text("安全入口码：$entrance", fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
