package cn.clupanel.panel.ui.shell

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Build
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Language
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.Speed
import androidx.compose.material.icons.outlined.Build
import androidx.compose.material.icons.outlined.Folder
import androidx.compose.material.icons.outlined.Language
import androidx.compose.material.icons.outlined.Person
import androidx.compose.material.icons.outlined.Speed
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.dp
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.ui.feature.dashboard.DashboardScreen
import cn.clupanel.panel.ui.feature.files.FilesScreen
import cn.clupanel.panel.ui.feature.hub.OpsHubScreen
import cn.clupanel.panel.ui.feature.hub.ServiceHubScreen
import cn.clupanel.panel.ui.feature.me.MeScreen
import cn.clupanel.panel.ui.navigation.Routes

private data class ShellTab(val label: String, val outlined: ImageVector, val filled: ImageVector)

private val TABS = listOf(
    ShellTab("概览", Icons.Outlined.Speed, Icons.Filled.Speed),
    ShellTab("服务", Icons.Outlined.Language, Icons.Filled.Language),
    ShellTab("运维", Icons.Outlined.Build, Icons.Filled.Build),
    ShellTab("文件", Icons.Outlined.Folder, Icons.Filled.Folder),
    ShellTab("我的", Icons.Outlined.Person, Icons.Filled.Person),
)

/** 已登录主工作台：底部 5 Tab + SaveableStateHolder 保留各 Tab 滚动与表单草稿。 */
@Composable
fun MainShellScreen(
    server: ServerInfo,
    onNavigate: (Routes) -> Unit,
    onSwitchServer: () -> Unit,
    onLogout: () -> Unit,
) {
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val stateHolder = rememberSaveableStateHolder()

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        bottomBar = {
            NavigationBar(
                containerColor = MaterialTheme.colorScheme.surface,
                tonalElevation = 0.dp,
            ) {
                TABS.forEachIndexed { index, item ->
                    val selected = tab == index
                    NavigationBarItem(
                        selected = selected,
                        onClick = { tab = index },
                        icon = { Icon(if (selected) item.filled else item.outlined, contentDescription = item.label) },
                        label = { Text(item.label) },
                        colors = NavigationBarItemDefaults.colors(
                            selectedIconColor = MaterialTheme.colorScheme.primary,
                            selectedTextColor = MaterialTheme.colorScheme.primary,
                            indicatorColor = MaterialTheme.colorScheme.primaryContainer,
                            unselectedIconColor = MaterialTheme.colorScheme.onSurfaceVariant,
                            unselectedTextColor = MaterialTheme.colorScheme.onSurfaceVariant,
                        ),
                    )
                }
            }
        },
    ) { pad ->
        Box(Modifier.fillMaxSize().padding(pad)) {
            stateHolder.SaveableStateProvider(tab) {
                when (tab) {
                    0 -> DashboardScreen(server = server, onNavigate = onNavigate)
                    1 -> ServiceHubScreen(server = server, onNavigate = onNavigate)
                    2 -> OpsHubScreen(server = server, onNavigate = onNavigate)
                    3 -> FilesScreen(server = server, onNavigate = onNavigate)
                    else -> MeScreen(server = server, onNavigate = onNavigate, onSwitchServer = onSwitchServer, onLogout = onLogout)
                }
            }
        }
    }
}
