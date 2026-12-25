package cn.clupanel.panel.ui.feature.ssh

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.LoadingBox
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.navigation.Routes

@Composable
fun SshManageScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: SshManageViewModel = screenViewModel(key = "ssh-manage-${server.host}") { SshManageViewModel(server) }
    val ui by vm.ui.collectAsStateWithLifecycle()

    PageScaffold(
        title = "SSH 管理",
        subtitle = "本机 SSH 服务与连接主机收藏",
        onBack = onBack,
        vm = vm,
        isRefreshing = ui.refreshing,
        onRefresh = { vm.refresh() },
        actions = {
            IconButton(onClick = { vm.refresh() }) {
                Icon(Icons.Outlined.Refresh, contentDescription = "刷新")
            }
        },
    ) { pad ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(pad),
        ) {
            SegmentedTabs(
                options = listOf("本机 SSH", "连接主机"),
                selectedIndex = ui.tab.coerceIn(0, 1),
                onSelect = { vm.setTab(it) },
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
            )
            when {
                ui.checkingRole -> LoadingBox(Modifier.weight(1f).fillMaxWidth())
                ui.role == "viewer" -> EmptyView(
                    title = "需要运维或管理员权限",
                    subtitle = "SSH 管理对只读（viewer）角色不可用",
                    modifier = Modifier.weight(1f),
                )
                ui.forbidden -> EmptyView(
                    title = "需要运维或管理员权限",
                    subtitle = "当前角色无权访问 SSH 管理接口，仅运维（operator）或管理员（admin）角色可用。",
                    actionText = "重新检查权限",
                    onAction = { vm.recheckRole() },
                    modifier = Modifier.weight(1f),
                )
                ui.tab == 0 -> LocalSshTab(
                    ui = ui,
                    vm = vm,
                    serverHost = server.host,
                    modifier = Modifier.weight(1f),
                )
                else -> HostsTab(
                    ui = ui,
                    vm = vm,
                    onNavigate = onNavigate,
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}
