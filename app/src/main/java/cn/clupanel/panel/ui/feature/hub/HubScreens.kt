package cn.clupanel.panel.ui.feature.hub

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.KeyboardArrowRight
import androidx.compose.material.icons.outlined.Alarm
import androidx.compose.material.icons.outlined.BugReport
import androidx.compose.material.icons.outlined.Cloud
import androidx.compose.material.icons.outlined.Computer
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.GppGood
import androidx.compose.material.icons.outlined.SportsEsports
import androidx.compose.material.icons.outlined.SwapCalls
import androidx.compose.material.icons.outlined.Description
import androidx.compose.material.icons.outlined.Devices
import androidx.compose.material.icons.outlined.Extension
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Memory
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.People
import androidx.compose.material.icons.outlined.Schedule
import androidx.compose.material.icons.outlined.Security
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Storage
import androidx.compose.material.icons.outlined.Terminal
import androidx.compose.material.icons.outlined.VpnKey
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme

private data class HubItem(
    val title: String,
    val group: String,
    val icon: ImageVector,
    val route: Routes,
    val keywords: String = "",
)

private data class HubGroup(val title: String, val items: List<HubItem>)

// 分组与 Web 端侧边栏分组保持一致（站点与服务 / 虚拟化 / 系统运维 / 面板）
private fun serviceGroups(): List<HubGroup> = listOf(
    HubGroup(
        "站点与服务",
        listOf(
            HubItem("网站", "站点与服务", Icons.Outlined.Language, Routes.Sites, "website site wangzhan"),
            HubItem("域名解析", "站点与服务", Icons.Outlined.Dns, Routes.Dns, "dns domain yuming jiexi"),
            HubItem("数据库", "站点与服务", Icons.Outlined.Storage, Routes.Databases, "database mysql pg shujuku"),
            HubItem("软件商店", "站点与服务", Icons.Outlined.Extension, Routes.AppStore, "app store apps store ruanjian"),
            HubItem("MC开服", "站点与服务", Icons.Outlined.SportsEsports, Routes.McServer, "mc minecraft mcserver kaifu"),
            HubItem("Docker", "站点与服务", Icons.Outlined.Cloud, Routes.Docker, "docker container rongqi"),
            HubItem("终端", "站点与服务", Icons.Outlined.Terminal, Routes.Terminal(), "terminal shell ssh zhongduan"),
        ),
    ),
    HubGroup(
        "虚拟化",
        listOf(
            HubItem("虚拟机与容器", "虚拟化", Icons.Outlined.Computer, Routes.Virt, "virt lxc kvm incus xuni"),
        ),
    ),
)

private fun opsGroups(): List<HubGroup> = listOf(
    HubGroup(
        "系统运维",
        listOf(
            HubItem("计划任务", "系统运维", Icons.Outlined.Schedule, Routes.Cron, "cron task jihua"),
            HubItem("告警策略", "系统运维", Icons.Outlined.Alarm, Routes.Alerts, "alert alarm gaojing"),
            HubItem("进程管理", "系统运维", Icons.Outlined.Memory, Routes.Proc, "process service jincheng"),
            HubItem("隧道穿透", "系统运维", Icons.Outlined.SwapCalls, Routes.Tunnel, "tunnel frp retunnel suidao"),
            HubItem("节点管理", "系统运维", Icons.Outlined.Devices, Routes.MultiDevice, "node device duoji jiedian"),
            HubItem("SSH 管理", "系统运维", Icons.Outlined.VpnKey, Routes.SshManage, "ssh localssh sshguanli"),
            HubItem("防火墙", "系统运维", Icons.Outlined.Security, Routes.Firewall, "firewall fw fanghuoqiang"),
            HubItem("云安全组", "系统运维", Icons.Outlined.GppGood, Routes.CloudSg, "cloud sg security group anquan"),
            HubItem("SSL 证书", "系统运维", Icons.Outlined.VpnKey, Routes.Certs, "ssl cert https zhengshu"),
            HubItem("安全盘点", "系统运维", Icons.Outlined.BugReport, Routes.VulnScan, "vuln security scan lou dong saomiao"),
        ),
    ),
    HubGroup(
        "面板",
        listOf(
            HubItem("审计日志", "面板", Icons.Outlined.Description, Routes.Audit, "audit log rizhi"),
            HubItem("通知与存储", "面板", Icons.Outlined.Notifications, Routes.Notify, "notify notice storage tongzhi"),
            HubItem("用户管理", "面板", Icons.Outlined.People, Routes.Users, "user account yonghu"),
            HubItem("系统设置", "面板", Icons.Outlined.Settings, Routes.Settings, "setting system shezhi"),
        ),
    ),
)

private fun allFuncEntries(): List<HubItem> =
    serviceGroups().flatMap { g ->
        g.items.map { it.copy(title = if (it.title == "网站") "网站管理" else if (it.title == "Docker") "Docker 容器" else it.title) }
    } + opsGroups().flatMap { it.items }

@Composable
private fun hubToneColors(index: Int): Pair<Color, Color> {
    val sem = CluTheme.semantic
    val primary = MaterialTheme.colorScheme.primary
    val primaryBg = MaterialTheme.colorScheme.primaryContainer
    return when (index % 4) {
        0 -> primary to primaryBg
        1 -> sem.info to sem.infoSoft
        2 -> sem.success to sem.successSoft
        else -> sem.warning to sem.warningSoft
    }
}

private fun matches(item: HubItem, query: String): Boolean {
    val q = query.trim()
    if (q.isEmpty()) return true
    return item.title.contains(q, ignoreCase = true) ||
        item.group.contains(q, ignoreCase = true) ||
        item.keywords.contains(q, ignoreCase = true)
}

@Composable
fun ServiceHubScreen(server: ServerInfo, onNavigate: (Routes) -> Unit) {
    val groups = remember { serviceGroups() }
    PageScaffold(title = "服务", onBack = null, subtitle = "网站、域名、数据库、Docker 与虚拟化") { pad ->
        LazyColumn(
            modifier = Modifier.fillMaxSize().padding(pad),
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            itemsIndexed(groups, key = { _, g -> g.title }) { _, group ->
                HubGroupCard(group = group, query = "", onNavigate = onNavigate)
            }
        }
    }
}

@Composable
fun OpsHubScreen(server: ServerInfo, onNavigate: (Routes) -> Unit) {
    val groups = remember { opsGroups() }
    var query by remember { mutableStateOf("") }
    val filtered = remember(query) {
        groups.map { g -> g.copy(items = g.items.filter { matches(it, query) }) }.filter { it.items.isNotEmpty() }
    }

    PageScaffold(title = "运维", onBack = null, subtitle = "任务告警、隧道节点、安全与面板设置") { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            SearchBar(
                value = query,
                onValueChange = { query = it },
                placeholder = "搜索运维功能，如：防火墙 / 证书 / 任务",
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp),
            )
            if (filtered.isEmpty()) {
                EmptyView("未找到相关功能", subtitle = "换个关键词试试")
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(16.dp),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    itemsIndexed(filtered, key = { _, g -> g.title }) { _, group ->
                        HubGroupCard(group = group, query = query.trim(), onNavigate = onNavigate)
                    }
                }
            }
        }
    }
}

@Composable
fun FunctionSearchScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val all = remember { allFuncEntries() }
    var query by remember { mutableStateOf("") }
    val filtered = remember(query) { all.filter { matches(it, query) } }
    val focusRequester = remember { FocusRequester() }

    LaunchedEffect(Unit) {
        runCatching { focusRequester.requestFocus() }
    }

    PageScaffold(title = "功能直达", subtitle = "输入名称快速打开面板功能", onBack = onBack) { pad ->
        Column(Modifier.fillMaxSize().padding(pad)) {
            SearchBar(
                value = query,
                onValueChange = { query = it },
                placeholder = "搜索：网站 / 终端 / 防火墙 / SSL …",
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp).focusRequester(focusRequester),
            )
            if (filtered.isEmpty()) {
                EmptyView("未找到相关功能")
            } else {
                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(horizontal = 16.dp, vertical = 6.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    itemsIndexed(filtered, key = { _, e -> e.route.toString() }) { index, e ->
                        val (tint, bg) = hubToneColors(index)
                        PanelCard(
                            contentPadding = 12.dp,
                            onClick = { onNavigate(e.route) },
                        ) {
                            Row(verticalAlignment = Alignment.CenterVertically) {
                                HubIconBox(e.icon, tint, bg)
                                Spacer(Modifier.width(12.dp))
                                Column(Modifier.weight(1f)) {
                                    Text(e.title, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                                    Text(e.group, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                Icon(
                                    imageVector = Icons.AutoMirrored.Outlined.KeyboardArrowRight,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                    modifier = Modifier.size(20.dp),
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun HubGroupCard(group: HubGroup, query: String, onNavigate: (Routes) -> Unit) {
    PanelCard {
        SectionHeader(title = group.title, subtitle = if (query.isNotBlank()) "${group.items.size} 项匹配" else null)
        Spacer(Modifier.height(10.dp))
        group.items.chunked(4).forEachIndexed { rowIdx, rowItems ->
            if (rowIdx > 0) Spacer(Modifier.height(10.dp))
            Row(Modifier.fillMaxWidth()) {
                rowItems.forEachIndexed { colIdx, item ->
                    val (tint, bg) = hubToneColors(rowIdx * 4 + colIdx)
                    Box(modifier = Modifier.weight(1f), contentAlignment = Alignment.Center) {
                        HubTile(item = item, tint = tint, bg = bg, query = query, onClick = { onNavigate(item.route) })
                    }
                }
                repeat(4 - rowItems.size) {
                    Spacer(Modifier.weight(1f))
                }
            }
        }
    }
}

@Composable
private fun HubTile(item: HubItem, tint: Color, bg: Color, query: String, onClick: () -> Unit) {
    Column(
        modifier = Modifier.clickable(onClick = onClick).padding(vertical = 4.dp, horizontal = 2.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        HubIconBox(item.icon, tint, bg)
        Spacer(Modifier.height(6.dp))
        Text(
            text = highlightedTitle(item.title, query, tint),
            fontSize = 12.sp,
            fontWeight = if (query.isNotBlank()) FontWeight.SemiBold else FontWeight.Normal,
            color = MaterialTheme.colorScheme.onSurface,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            textAlign = TextAlign.Center,
        )
    }
}

@Composable
private fun highlightedTitle(title: String, query: String, color: Color) = remember(title, query, color) {
    buildAnnotatedString {
        val q = query.trim()
        if (q.isEmpty()) {
            append(title)
        } else {
            val start = title.lowercase().indexOf(q.lowercase())
            if (start >= 0) {
                append(title.substring(0, start))
                withStyle(SpanStyle(color = color, fontWeight = FontWeight.Bold, background = color.copy(alpha = 0.12f))) {
                    append(title.substring(start, start + q.length))
                }
                append(title.substring(start + q.length))
            } else {
                withStyle(SpanStyle(color = color, fontWeight = FontWeight.Bold)) { append(title) }
            }
        }
    }
}

@Composable
private fun HubIconBox(icon: ImageVector, tint: Color, bg: Color) {
    Box(
        modifier = Modifier.size(48.dp).background(bg, RoundedCornerShape(14.dp)),
        contentAlignment = Alignment.Center,
    ) {
        Icon(imageVector = icon, contentDescription = null, tint = tint, modifier = Modifier.size(24.dp))
    }
}
