package cn.clupanel.panel.ui.feature.terminal

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Button
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import androidx.compose.foundation.text.selection.SelectionContainer

private val TermBg = Color(0xFF0B1220)
private val TermFg = Color(0xFFD8E2F0)
private val TermDim = Color(0xFF6B7A94)

private val TERM_KEYS: List<Pair<String, String>> = listOf(
    "ESC" to "\u001B",
    "TAB" to "\t",
    "Ctrl+C" to "\u0003",
    "Ctrl+D" to "\u0004",
    "Ctrl+L" to "\u000C",
    "Ctrl+U" to "\u0015",
    "↑" to "\u001B[A",
    "↓" to "\u001B[B",
    "←" to "\u001B[D",
    "→" to "\u001B[C",
    "|" to "|",
    "~" to "~",
    "-" to "-",
    "/" to "/",
)

@Composable
fun TerminalScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit, initialTarget: String = "local") {
    val vm: TerminalViewModel = screenViewModel(key = "term-${server.host}-$initialTarget") { TerminalViewModel(server, initialTarget = initialTarget) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val scrollState = rememberScrollState()

    LaunchedEffect(ui.output.length) {
        if (ui.output.isNotEmpty()) scrollState.scrollTo(scrollState.maxValue)
    }

    PageScaffold(
        title = "终端",
        subtitle = ui.statusText,
        onBack = onBack,
        vm = vm,
        actions = {
            StatusBadge(
                text = when {
                    ui.connected -> "已连接"
                    ui.connecting -> "连接中"
                    else -> "未连接"
                },
                tone = when {
                    ui.connected -> BadgeTone.Success
                    ui.connecting -> BadgeTone.Info
                    else -> BadgeTone.Neutral
                },
            )
            IconButton(onClick = { vm.reconnect() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "重连")
            }
        },
    ) { pad ->
        Column(
            Modifier
                .fillMaxSize()
                .padding(pad)
                .padding(horizontal = 12.dp)
                .imePadding(),
        ) {
            // 连接目标：本机面板 / SSH 主机收藏
            Row(
                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(vertical = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                FilterChip(
                    selected = ui.target == "local",
                    onClick = { vm.selectTarget("local") },
                    label = { Text("本机面板", fontSize = 12.sp) },
                )
                ui.hosts.forEach { h ->
                    val t = "ssh:${h.id}"
                    FilterChip(
                        selected = ui.target == t,
                        onClick = { vm.selectTarget(t) },
                        label = { Text(h.name.ifBlank { h.host }, fontSize = 12.sp) },
                    )
                }
                // 外部跳转进入的容器 exec / 节点终端目标（不在本机/SSH 芯片中）也显示为可辨识的选中项
                val knownTargets = setOf("local") + ui.hosts.map { "ssh:${it.id}" }.toSet()
                if (ui.target !in knownTargets) {
                    val label = when {
                        ui.target.startsWith("docker:") -> "容器: ${ui.target.removePrefix("docker:")}"
                        ui.target.startsWith("node:") -> "节点 #${ui.target.removePrefix("node:")}"
                        ui.target.startsWith("ssh:") -> "主机 #${ui.target.removePrefix("ssh:")}"
                        else -> ui.target
                    }
                    FilterChip(selected = true, onClick = { vm.selectTarget(ui.target) }, label = { Text(label, fontSize = 12.sp) })
                }
            }

            Surface(
                modifier = Modifier.fillMaxWidth().weight(1f),
                shape = RoundedCornerShape(12.dp),
                color = TermBg,
            ) {
                Box(Modifier.fillMaxSize().verticalScroll(scrollState).padding(12.dp)) {
                    SelectionContainer {
                        Text(
                            text = ui.output.ifBlank {
                                if (ui.connected) "已连接，输入命令开始…" else ui.statusText
                            },
                            style = TextStyle(
                                fontFamily = FontFamily.Monospace,
                                fontSize = 12.sp,
                                lineHeight = 18.sp,
                                color = if (ui.output.isBlank()) TermDim else TermFg,
                            ),
                        )
                    }
                }
            }

            if (ui.history.isNotEmpty()) {
                Spacer(Modifier.height(6.dp))
                Row(
                    Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    ui.history.takeLast(4).reversed().forEach { cmd ->
                        ActionChip(
                            text = cmd.take(16),
                            onClick = { vm.resendHistory(cmd) },
                        )
                    }
                }
            }

            Spacer(Modifier.height(6.dp))
            // 快捷键工具条：发送控制字节序列
            Row(
                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()),
                horizontalArrangement = Arrangement.spacedBy(5.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                TERM_KEYS.forEach { (label, seq) ->
                    ActionChip(
                        text = label,
                        onClick = { vm.sendKeys(seq) },
                        enabled = ui.connected,
                    )
                }
                ActionChip(text = "历史↑", onClick = { vm.histMove(-1) }, enabled = ui.history.isNotEmpty())
                ActionChip(text = "历史↓", onClick = { vm.histMove(1) }, enabled = ui.history.isNotEmpty() && ui.histIndex >= 0)
            }

            Spacer(Modifier.height(6.dp))
            Row(
                Modifier.fillMaxWidth().padding(bottom = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                OutlinedTextField(
                    value = ui.input,
                    onValueChange = { vm.onInputChange(it) },
                    modifier = Modifier.weight(1f),
                    placeholder = { Text("输入命令…", fontSize = 13.sp) },
                    singleLine = true,
                    textStyle = TextStyle(fontFamily = FontFamily.Monospace, fontSize = 13.sp),
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Send),
                    keyboardActions = KeyboardActions(onSend = { vm.sendCommand() }),
                )
                Button(
                    onClick = { vm.sendCommand() },
                    enabled = ui.connected && ui.input.isNotBlank(),
                ) { Text("执行") }
            }
        }
    }
}
