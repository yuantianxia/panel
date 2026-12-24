package cn.clupanel.panel.ui.feature.admin

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.shortHost
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.MonoFont

@Composable
fun AuditScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: AuditViewModel = screenViewModel(key = "audit-" + server.host) { AuditViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()
    val total = if (ui.tab == 0) ui.opsTotal else ui.ttyTotal

    PageScaffold(
        title = "审计日志",
        subtitle = shortHost(server.host),
        onBack = onBack,
        vm = vm,
    ) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            SegmentedTabs(
                options = listOf("操作审计", "终端命令"),
                selectedIndex = ui.tab,
                onSelect = { vm.selectTab(it) },
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
            )
            if (ui.loading) {
                LinearProgressIndicator(modifier = Modifier.fillMaxWidth().height(3.dp))
            }

            // ④-3：草稿输入独立，只有查询按钮/键盘搜索才提交 applied*
            if (ui.tab == 0) {
                Column(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp),
                    verticalArrangement = Arrangement.spacedBy(6.dp),
                ) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            value = ui.draftMethod,
                            onValueChange = { vm.onDraftMethodChange(it) },
                            label = { Text("方法", fontSize = 12.sp) },
                            placeholder = { Text("GET/POST", fontSize = 12.sp) },
                            singleLine = true,
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                            keyboardActions = KeyboardActions(onSearch = { vm.search() }),
                            modifier = Modifier.weight(1f),
                        )
                        OutlinedTextField(
                            value = ui.draftPath,
                            onValueChange = { vm.onDraftPathChange(it) },
                            label = { Text("路径关键词", fontSize = 12.sp) },
                            singleLine = true,
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                            keyboardActions = KeyboardActions(onSearch = { vm.search() }),
                            modifier = Modifier.weight(2f),
                        )
                    }
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        OutlinedTextField(
                            value = ui.draftUser,
                            onValueChange = { vm.onDraftUserChange(it) },
                            label = { Text("操作人", fontSize = 12.sp) },
                            singleLine = true,
                            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                            keyboardActions = KeyboardActions(onSearch = { vm.search() }),
                            modifier = Modifier.weight(1f),
                        )
                        // ④-2：只调用 vm.search() 一次；busy 绑定真实 loading
                        ActionChip(
                            text = "查询",
                            primary = true,
                            busy = ui.loading,
                            enabled = !ui.loading,
                            onClick = { vm.search() },
                        )
                    }
                }
            } else {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    OutlinedTextField(
                        value = ui.draftUser,
                        onValueChange = { vm.onDraftUserChange(it) },
                        label = { Text("操作人", fontSize = 12.sp) },
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                        keyboardActions = KeyboardActions(onSearch = { vm.search() }),
                        modifier = Modifier.weight(1f),
                    )
                    ActionChip(
                        text = "查询",
                        primary = true,
                        busy = ui.loading,
                        enabled = !ui.loading,
                        onClick = { vm.search() },
                    )
                }
            }

            ui.error?.let {
                Box(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) { ErrorBanner(it) }
            }

            // ④-1：两个 Tab 分别渲染各自类型化列表（key = it.id，绝不强转）
            Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
                if (ui.tab == 0) {
                    val list = ui.opsItems
                    if (!ui.loading && list.isEmpty()) {
                        EmptyView(title = if (ui.error != null) "加载失败" else "暂无操作审计记录")
                    } else {
                        LazyColumn(
                            modifier = Modifier.fillMaxSize(),
                            contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            items(list, key = { it.id }) { item ->
                                PanelCard {
                                    Row(verticalAlignment = Alignment.CenterVertically) {
                                        StatusBadge(text = item.method, tone = methodTone(item.method))
                                        Spacer(Modifier.width(8.dp))
                                        StatusBadge(text = item.status.toString(), tone = statusCodeTone(item.status))
                                        Spacer(Modifier.width(8.dp))
                                        Text("${item.cost_ms}ms", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                        Spacer(Modifier.weight(1f))
                                        Text(fmtTime(item.created_at, "MM-dd HH:mm:ss"), fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                    }
                                    Spacer(Modifier.height(6.dp))
                                    Text(item.path, fontSize = 12.sp, fontFamily = MonoFont, maxLines = 2)
                                    Spacer(Modifier.height(4.dp))
                                    Text(
                                        listOfNotNull(
                                            item.username?.takeIf { u -> u.isNotBlank() }?.let { "操作人：$it" },
                                            item.action?.takeIf { a -> a.isNotBlank() && a != "${item.method} ${item.path}" },
                                            item.ip?.takeIf { ip -> ip.isNotBlank() }?.let { "IP：$it" },
                                        ).joinToString(" · "),
                                        fontSize = 11.sp,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                        }
                    }
                } else {
                    val list = ui.ttyItems
                    if (!ui.loading && list.isEmpty()) {
                        EmptyView(title = if (ui.error != null) "加载失败" else "暂无终端命令记录")
                    } else {
                        LazyColumn(
                            modifier = Modifier.fillMaxSize(),
                            contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 16.dp, vertical = 8.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            items(list, key = { it.id }) { item ->
                                PanelCard {
                                    Text(item.line, fontSize = 13.sp, fontFamily = MonoFont, color = MaterialTheme.colorScheme.onSurface)
                                    Spacer(Modifier.height(6.dp))
                                    Text(
                                        listOfNotNull(
                                            item.username?.takeIf { u -> u.isNotBlank() }?.let { "用户：$it" },
                                            fmtTime(item.created_at, "yyyy-MM-dd HH:mm:ss"),
                                        ).joinToString(" · "),
                                        fontSize = 11.sp,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // 分页底栏：翻页只读取 VM applied*，加载中禁用
            Surface(color = MaterialTheme.colorScheme.surface, shadowElevation = 2.dp) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    TextButton(
                        onClick = { vm.prevPage() },
                        enabled = ui.currentPage > 1 && !ui.loading,
                    ) { Text("上一页", fontSize = 13.sp) }
                    Text(
                        text = "第 ${ui.currentPage} 页 · 共 $total 条",
                        fontSize = 12.sp,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.weight(1f),
                    )
                    TextButton(
                        onClick = { vm.nextPage() },
                        enabled = ui.currentPage * ui.pageSize < total && !ui.loading,
                    ) { Text("下一页", fontSize = 13.sp) }
                }
            }
        }
    }
}

private fun methodTone(method: String): BadgeTone = when (method.uppercase()) {
    "GET", "HEAD" -> BadgeTone.Info
    "POST" -> BadgeTone.Success
    "PUT", "PATCH" -> BadgeTone.Warning
    "DELETE" -> BadgeTone.Danger
    else -> BadgeTone.Neutral
}

private fun statusCodeTone(status: Int): BadgeTone = when (status) {
    in 200..299 -> BadgeTone.Success
    in 400..499 -> BadgeTone.Warning
    in 500..599 -> BadgeTone.Danger
    else -> BadgeTone.Neutral
}
