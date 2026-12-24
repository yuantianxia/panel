package cn.clupanel.panel.ui.feature.files

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.ConfirmDialog
import cn.clupanel.panel.ui.components.ErrorView
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard

@Composable
fun EditorScreen(server: ServerInfo, path: String, onBack: () -> Unit) {
    val vm: EditorViewModel = screenViewModel(key = "editor-${server.host}-$path") { EditorViewModel(server, path) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    BackHandler(enabled = ui.dirty || ui.saving) {
        vm.tryClose(onBack)
    }

    PageScaffold(
        title = path.substringAfterLast('/').ifBlank { path },
        subtitle = path,
        onBack = { vm.tryClose(onBack) },
        vm = vm,
        actions = {
            if (!ui.tooBig && ui.loaded) {
                ActionChip(
                    text = if (ui.dirty) "保存*" else "已保存",
                    onClick = { vm.save() },
                    primary = ui.dirty,
                    enabled = ui.dirty && !ui.saving,
                    busy = ui.saving,
                    modifier = Modifier.padding(end = 8.dp),
                )
            }
        },
    ) { pad ->
        Box(Modifier.fillMaxSize().padding(pad)) {
            when {
                ui.loading -> LoadingBox(text = "正在读取文件…")
                ui.error != null && !ui.loaded && !ui.tooBig -> ErrorView(
                    message = ui.error!!,
                    onRetry = { vm.load() },
                )
                ui.tooBig -> Column(
                    Modifier.fillMaxSize().padding(16.dp),
                    verticalArrangement = androidx.compose.foundation.layout.Arrangement.spacedBy(12.dp),
                ) {
                    PanelCard {
                        Text(
                            "文件超过 2MB，为避免卡顿不支持在线编辑",
                            fontSize = 14.sp,
                            fontWeight = androidx.compose.ui.text.font.FontWeight.SemiBold,
                            color = MaterialTheme.colorScheme.onSurface,
                        )
                        Spacer(Modifier.height(6.dp))
                        Text(
                            "以下为文件头部只读预览，请前往 Web 端使用专业编辑器修改，以免损坏文件。",
                            fontSize = 12.sp,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    CodeBlock(text = ui.preview, maxHeight = 380.dp, maxChars = 50_000)
                    OutlinedButton(onClick = onBack, modifier = Modifier.fillMaxWidth()) {
                        Text("返回文件列表")
                    }
                }
                else -> OutlinedTextField(
                    value = ui.content,
                    onValueChange = { vm.onContentChange(it) },
                    modifier = Modifier.fillMaxSize().padding(horizontal = 12.dp, vertical = 8.dp),
                    textStyle = TextStyle(
                        fontFamily = FontFamily.Monospace,
                        fontSize = 13.sp,
                        lineHeight = 19.sp,
                        color = MaterialTheme.colorScheme.onSurface,
                    ),
                )
            }
        }
    }

    if (ui.confirmDiscard) {
        ConfirmDialog(
            title = "放弃未保存修改？",
            message = "当前文件有未保存的修改，返回后将丢失这些更改。",
            confirmText = "放弃",
            dismissText = "继续编辑",
            danger = true,
            onConfirm = { vm.discardAndClose(onBack) },
            onDismiss = { vm.dismissDiscard() },
        )
    }
}
