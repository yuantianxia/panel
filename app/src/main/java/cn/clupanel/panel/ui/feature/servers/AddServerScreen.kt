package cn.clupanel.panel.ui.feature.servers

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.LocalViewModelStoreOwner
import androidx.navigation.NavBackStackEntry
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.session.SessionManager
import cn.clupanel.panel.core.util.Validators
import cn.clupanel.panel.data.QrData
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.navigation.CollectScanResult
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.navigation.SCAN_PURPOSE_TEXT
import cn.clupanel.panel.ui.navigation.SCAN_RESULT_KEY
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

data class AddServerUiState(
    val host: String = "",
    val entrance: String = "",
    val name: String = "",
    val hostError: String? = null,
    val entranceError: String? = null,
    val error: String? = null,
    val pendingRoute: Routes? = null,
    val savedOnly: Boolean = false,
)

class AddServerViewModel : BaseViewModel() {
    private val _ui = MutableStateFlow(AddServerUiState())
    val ui: StateFlow<AddServerUiState> = _ui.asStateFlow()

    fun onHostChange(value: String) {
        _ui.update { it.copy(host = value, hostError = null, error = null) }
    }

    fun onEntranceChange(value: String) {
        _ui.update { it.copy(entrance = value, entranceError = null, error = null) }
    }

    fun onNameChange(value: String) {
        _ui.update { it.copy(name = value) }
    }

    fun save(loginAfter: Boolean) {
        val s = _ui.value
        val normalized = Validators.normalizeHost(s.host)
        val hostErr = Validators.validateServerUrl(normalized)
        val entranceErr = if (s.entrance.trim().isEmpty()) "请填写安全入口码（Web 地址 /s/ 后的入口码）" else null
        if (hostErr != null || entranceErr != null) {
            _ui.update { it.copy(hostError = hostErr, entranceError = entranceErr) }
            return
        }
        ServerStore.upsert(normalized, s.entrance.trim(), s.name.trim())
        if (loginAfter) {
            _ui.update { it.copy(pendingRoute = Routes.Login(normalized)) }
        } else {
            _ui.update { it.copy(savedOnly = true) }
        }
    }

    fun applyScannedText(raw: String) {
        val text = raw.trim()
        if (text.isEmpty()) {
            _ui.update { it.copy(error = "不是有效的云枢面板二维码") }
            return
        }
        val qr = QrData.parse(text)
        when {
            qr != null && !qr.isTotp -> {
                val h = Validators.normalizeHost(qr.host)
                val urlErr = Validators.validateServerUrl(h)
                if (urlErr != null) {
                    _ui.update { it.copy(error = urlErr) }
                    return
                }
                val name = _ui.value.name.trim()
                _ui.update {
                    it.copy(
                        host = h,
                        entrance = qr.entrance,
                        hostError = null,
                        entranceError = null,
                        error = null,
                    )
                }
                if (qr.bindKey.isNotBlank()) {
                    ServerStore.upsert(h, qr.entrance, name, qr.bindKey)
                    toast("已识别绑定码，正在免密登录", NoticeKind.Success)
                    _ui.update { it.copy(pendingRoute = Routes.BindLogin(h, qr.bindKey)) }
                } else {
                    toast("已填入二维码中的服务器信息", NoticeKind.Success)
                }
            }
            Validators.validateServerUrl(text) == null -> {
                _ui.update { it.copy(host = Validators.normalizeHost(text), hostError = null, error = null) }
                toast("已填入面板地址", NoticeKind.Success)
            }
            else -> {
                _ui.update { it.copy(error = "不是有效的云枢面板二维码") }
            }
        }
    }

    fun consumePendingRoute() {
        _ui.update { it.copy(pendingRoute = null) }
    }

    fun consumeSavedOnly() {
        _ui.update { it.copy(savedOnly = false) }
    }
}

@Composable
fun AddServerScreen(onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: AddServerViewModel = screenViewModel(key = "add-server") { AddServerViewModel() }
    val ui by vm.ui.collectAsStateWithLifecycle()

    val viewModelStoreOwner = LocalViewModelStoreOwner.current
    val scanResultHandle = (viewModelStoreOwner as? NavBackStackEntry)?.savedStateHandle
    if (scanResultHandle != null) {
        CollectScanResult(
            savedStateHandle = scanResultHandle,
            key = SCAN_RESULT_KEY,
            onResult = { text -> vm.applyScannedText(text) },
        )
    }

    LaunchedEffect(ui.pendingRoute) {
        val route = ui.pendingRoute
        if (route != null) {
            vm.consumePendingRoute()
            onNavigate(route)
        }
    }
    LaunchedEffect(ui.savedOnly) {
        if (ui.savedOnly) {
            vm.consumeSavedOnly()
            SessionManager.emitGlobalMessage("已保存到服务器列表")
            onBack()
        }
    }

    PageScaffold(
        title = "添加服务器",
        onBack = onBack,
        vm = vm,
        actions = {
            IconButton(onClick = { onNavigate(Routes.Scanner(SCAN_PURPOSE_TEXT)) }) {
                Icon(Icons.Outlined.QrCodeScanner, contentDescription = "扫码填入")
            }
        },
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
                    Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.width(8.dp))
                    Text("扫码快速填入", fontSize = 15.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                }
                Spacer(Modifier.size(6.dp))
                Text(
                    "扫描 Web 端二维码可自动识别服务器地址与入口码；识别到绑定码时将直接进入免密登录。",
                    fontSize = 12.sp,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Spacer(Modifier.size(10.dp))
                OutlinedButton(onClick = { onNavigate(Routes.Scanner(SCAN_PURPOSE_TEXT)) }, modifier = Modifier.fillMaxWidth()) {
                    Text("扫码填入地址与入口码")
                }
            }

            PanelCard {
                Text("手动填写服务器信息", fontSize = 15.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.size(12.dp))
                LabeledField(
                    value = ui.host,
                    onValueChange = vm::onHostChange,
                    label = "面板地址",
                    placeholder = "https://192.168.1.10:8888",
                    supportingText = ui.hostError ?: if (ui.host.trim().startsWith("http://")) {
                        "明文 HTTP：登录凭据不加密，建议配置 HTTPS"
                    } else {
                        "http 为明文传输，公网建议配置 HTTPS"
                    },
                    enabled = ui.pendingRoute == null,
                )
                Spacer(Modifier.size(8.dp))
                LabeledField(
                    value = ui.entrance,
                    onValueChange = vm::onEntranceChange,
                    label = "安全入口码",
                    placeholder = "入口安全码",
                    supportingText = ui.entranceError ?: "见 Web 登录页地址 /s/<入口码>（必填）",
                )
                Spacer(Modifier.size(8.dp))
                LabeledField(
                    value = ui.name,
                    onValueChange = vm::onNameChange,
                    label = "备注名称（可选）",
                    placeholder = "例如：公司主面板",
                )
                if (ui.error != null) {
                    Spacer(Modifier.size(10.dp))
                    ErrorBanner(ui.error!!)
                }
                Spacer(Modifier.size(14.dp))
                Button(onClick = { vm.save(loginAfter = true) }, modifier = Modifier.fillMaxWidth()) {
                    Text("保存并登录")
                }
                Spacer(Modifier.size(8.dp))
                OutlinedButton(onClick = { vm.save(loginAfter = false) }, modifier = Modifier.fillMaxWidth()) {
                    Text("仅保存到列表")
                }
            }
        }
    }
}
