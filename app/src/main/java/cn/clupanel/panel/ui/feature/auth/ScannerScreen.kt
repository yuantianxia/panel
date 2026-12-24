package cn.clupanel.panel.ui.feature.auth

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.core.CameraSelector
import androidx.camera.core.FocusMeteringAction
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.core.resolutionselector.ResolutionSelector
import androidx.camera.core.resolutionselector.ResolutionStrategy
import androidx.camera.core.SurfaceOrientedMeteringPointFactory
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.view.PreviewView
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ArrowBack
import androidx.compose.material.icons.outlined.CameraAlt
import androidx.compose.material.icons.outlined.Edit
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.LocalLifecycleOwner
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PanelCard
import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.common.HybridBinarizer
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.suspendCancellableCoroutine
import java.util.concurrent.Executors

data class ScannerUiState(
    val manualOpen: Boolean = false,
    val manualText: String = "",
    val manualError: String? = null,
)

class ScannerViewModel : BaseViewModel() {
    private val _ui = MutableStateFlow(ScannerUiState())
    val ui: StateFlow<ScannerUiState> = _ui.asStateFlow()

    fun openManual() = _ui.update { it.copy(manualOpen = true, manualError = null) }

    fun closeManual() = _ui.update { it.copy(manualOpen = false, manualError = null) }

    fun onManualTextChange(value: String) = _ui.update { it.copy(manualText = value, manualError = null) }

    fun submitManual(): String? {
        val text = _ui.value.manualText.trim()
        if (text.isEmpty()) {
            _ui.update { it.copy(manualError = "请输入二维码内容或服务器链接") }
            return null
        }
        _ui.update { it.copy(manualOpen = false, manualText = "", manualError = null) }
        return text
    }
}

@Composable
fun ScannerScreen(onClose: () -> Unit, onScanned: (String) -> Unit) {
    val context = LocalContext.current
    val lifecycleOwner = LocalLifecycleOwner.current
    val vm: ScannerViewModel = screenViewModel(key = "scanner") { ScannerViewModel() }
    val ui by vm.ui.collectAsStateWithLifecycle()

    var hasPermission by remember {
        mutableStateOf(ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED)
    }
    var cameraError by remember { mutableStateOf<String?>(null) }
    val permLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
        onResult = { granted -> hasPermission = granted },
    )
    LaunchedEffect(Unit) {
        if (!hasPermission) permLauncher.launch(Manifest.permission.CAMERA)
    }

    BackHandler(enabled = true) {
        if (ui.manualOpen) vm.closeManual() else onClose()
    }

    val previewView = remember { PreviewView(context) }
    val analyzerExecutor = remember { java.util.concurrent.Executors.newSingleThreadExecutor() }
    val providerHolder = remember { arrayOfNulls<ProcessCameraProvider>(1) }

    DisposableEffect(Unit) {
        onDispose {
            // 先解绑相机（停止向分析线程投递帧），再关闭分析线程池
            runCatching { providerHolder[0]?.unbindAll() }
            providerHolder[0] = null
            analyzerExecutor.shutdown()
        }
    }

    val currentOnScanned by rememberUpdatedState(onScanned)

    Box(Modifier.fillMaxSize().background(Color.Black)) {
        if (hasPermission) {
            AndroidView(factory = { previewView }, modifier = Modifier.fillMaxSize())

            LaunchedEffect(hasPermission, lifecycleOwner) {
                val provider = try {
                    awaitProcessCameraProvider(context)
                } catch (ce: CancellationException) {
                    throw ce
                } catch (e: Exception) {
                    cameraError = "无法获取相机服务：${e.message ?: "设备可能无可用摄像头"}"
                    return@LaunchedEffect
                }
                ensureActive()

                val preview = Preview.Builder().build().also { it.setSurfaceProvider(previewView.surfaceProvider) }
                val reader = MultiFormatReader().apply {
                    setHints(
                        mapOf(
                            DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
                            DecodeHintType.TRY_HARDER to true,
                        ),
                    )
                }
                val analysis = ImageAnalysis.Builder()
                    .setResolutionSelector(
                        ResolutionSelector.Builder()
                            .setResolutionStrategy(
                                ResolutionStrategy(
                                    android.util.Size(1280, 720),
                                    ResolutionStrategy.FALLBACK_RULE_CLOSEST_HIGHER_THEN_LOWER,
                                ),
                            )
                            .build(),
                    )
                    .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
                    .build()

                // 仅由单线程分析 executor 访问的局部变量；绝不读写 Compose snapshot 状态
                var delivered = false
                val mainExecutor = ContextCompat.getMainExecutor(context)
                analysis.setAnalyzer(analyzerExecutor) { proxy ->
                    try {
                        if (!delivered) {
                            val text = decodeQrFrame(reader, proxy)
                            if (!text.isNullOrBlank()) {
                                delivered = true
                                mainExecutor.execute { currentOnScanned(text) }
                            }
                        }
                    } finally {
                        proxy.close()
                    }
                }

                try {
                    provider.unbindAll()
                    providerHolder[0] = provider
                    val camera = provider.bindToLifecycle(lifecycleOwner, CameraSelector.DEFAULT_BACK_CAMERA, preview, analysis)
                    cameraError = null
                    runCatching {
                        camera.cameraControl.startFocusAndMetering(
                            FocusMeteringAction.Builder(
                                SurfaceOrientedMeteringPointFactory(1f, 1f).createPoint(0.5f, 0.5f),
                                FocusMeteringAction.FLAG_AF or FocusMeteringAction.FLAG_AE,
                            ).disableAutoCancel().build(),
                        )
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: Exception) {
                    analysis.clearAnalyzer()
                    cameraError = "相机启动失败：${e.message ?: "请检查摄像头权限"}"
                }

                try {
                    kotlinx.coroutines.awaitCancellation()
                } finally {
                    runCatching { provider.unbindAll() }
                    analysis.clearAnalyzer()
                    if (providerHolder[0] === provider) providerHolder[0] = null
                }
            }
        }

        val frameSize = 260.dp
        if (hasPermission && cameraError == null) {
            Canvas(Modifier.fillMaxSize()) {
                val f = frameSize.toPx()
                val left = (size.width - f) / 2f
                val top = (size.height - f) / 2f - 24.dp.toPx()
                val right = left + f
                val bottom = top + f
                val mask = Color.Black.copy(alpha = 0.48f)
                drawRect(mask, size = Size(size.width, top))
                drawRect(mask, topLeft = Offset(0f, bottom), size = Size(size.width, size.height - bottom))
                drawRect(mask, topLeft = Offset(0f, top), size = Size(left, f))
                drawRect(mask, topLeft = Offset(right, top), size = Size(size.width - right, f))
            }
            Box(
                Modifier
                    .align(Alignment.Center)
                    .offset(y = (-24).dp)
                    .size(frameSize)
                    .border(2.dp, Color(0xFF60A5FA), RoundedCornerShape(20.dp)),
            )
            Text(
                "对准云枢面板二维码扫描",
                color = Color.White,
                fontSize = 13.sp,
                modifier = Modifier
                    .align(Alignment.Center)
                    .offset(y = 140.dp)
                    .background(Color.Black.copy(alpha = 0.65f), RoundedCornerShape(8.dp))
                    .padding(horizontal = 14.dp, vertical = 8.dp),
            )
        }

        if (!hasPermission || cameraError != null) {
            PanelCard(
                modifier = Modifier
                    .align(Alignment.Center)
                    .fillMaxWidth()
                    .padding(horizontal = 24.dp),
            ) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Icon(Icons.Outlined.CameraAlt, contentDescription = null, tint = MaterialTheme.colorScheme.primary, modifier = Modifier.size(38.dp))
                    Spacer(Modifier.height(10.dp))
                    Text(
                        if (!hasPermission) "需要相机权限才能扫码" else "暂时无法使用相机",
                        fontSize = 16.sp,
                        fontWeight = FontWeight.Bold,
                    )
                    Spacer(Modifier.height(6.dp))
                    Text(
                        cameraError ?: "云枢面板仅使用相机识别屏幕或纸面二维码；你也可以点击下方手动输入内容。",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                    )
                    Spacer(Modifier.height(14.dp))
                    Button(
                        onClick = { permLauncher.launch(Manifest.permission.CAMERA) },
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text("授权相机") }
                }
            }
        }

        Row(
            modifier = Modifier
                .align(Alignment.TopStart)
                .statusBarsPadding()
                .padding(horizontal = 8.dp, vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            IconButton(
                onClick = onClose,
                modifier = Modifier.background(Color.Black.copy(alpha = 0.45f), CircleShape),
            ) {
                Icon(Icons.AutoMirrored.Outlined.ArrowBack, contentDescription = "返回", tint = Color.White)
            }
            Spacer(Modifier.width(8.dp))
            Text("扫描二维码", color = Color.White, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
        }

        Column(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .fillMaxWidth()
                .padding(horizontal = 24.dp, vertical = 18.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            TextButton(
                onClick = { vm.openManual() },
                colors = ButtonDefaults.textButtonColors(contentColor = Color.White),
                modifier = Modifier.background(Color.Black.copy(alpha = 0.6f), RoundedCornerShape(10.dp)),
            ) {
                Icon(Icons.Outlined.Edit, contentDescription = null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(6.dp))
                Text("手动输入码/链接")
            }
            TextButton(onClick = onClose, colors = ButtonDefaults.textButtonColors(contentColor = Color.White.copy(alpha = 0.85f))) {
                Text("取消")
            }
        }
    }

    if (ui.manualOpen) {
        FormDialog(
            title = "手动输入二维码内容",
            onDismiss = { vm.closeManual() },
            onConfirm = {
                val text = vm.submitManual()
                if (text != null) onScanned(text)
            },
            confirmText = "确认",
            errorText = ui.manualError,
        ) {
            LabeledField(
                value = ui.manualText,
                onValueChange = vm::onManualTextChange,
                label = "二维码内容 / 链接 / 绑定码",
                placeholder = "例如 clupanel://bind?…",
                singleLine = false,
                minLines = 3,
            )
        }
    }
}

private suspend fun awaitProcessCameraProvider(context: Context): ProcessCameraProvider =
    suspendCancellableCoroutine { cont ->
        val future = ProcessCameraProvider.getInstance(context)
        future.addListener({
            if (!cont.isActive) return@addListener
            try {
                cont.resumeWith(Result.success(future.get()))
            } catch (e: Throwable) {
                cont.resumeWith(Result.failure(e))
            }
        }, ContextCompat.getMainExecutor(context))
        cont.invokeOnCancellation { future.cancel(true) }
    }

/** YUV_420_888 → 亮度平面 → ZXing 解码，尝试四个旋转角；proxy 由调用方关闭。 */
private fun decodeQrFrame(reader: MultiFormatReader, image: ImageProxy): String? {
    return try {
        val plane = image.planes.firstOrNull() ?: return null
        val buf = plane.buffer.duplicate()
        val w = image.width
        val h = image.height
        val rowStride = plane.rowStride
        val pixelStride = plane.pixelStride
        val data = ByteArray(w * h)
        var pos = 0
        for (row in 0 until h) {
            val start = row * rowStride
            if (start >= buf.limit()) break
            buf.position(start)
            if (pixelStride == 1) {
                val count = minOf(w, buf.remaining())
                buf.get(data, pos, count)
                pos += count
                if (count < w) pos += w - count
            } else {
                for (col in 0 until w) {
                    val idx = start + col * pixelStride
                    data[pos + col] = if (idx < buf.limit()) buf.get(idx) else 0
                }
                pos += w
            }
        }
        var bitmap = BinaryBitmap(HybridBinarizer(PlanarYUVLuminanceSource(data, w, h, 0, 0, w, h, false)))
        repeat(4) {
            try {
                return reader.decode(bitmap)?.text
            } catch (_: Exception) {
                bitmap = bitmap.rotateCounterClockwise()
            }
        }
        null
    } catch (_: Exception) {
        null
    } finally {
        reader.reset()
    }
}
