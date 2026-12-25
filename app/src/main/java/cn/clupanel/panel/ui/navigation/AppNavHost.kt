package cn.clupanel.panel.ui.navigation

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import androidx.navigation.toRoute
import cn.clupanel.panel.core.session.QrAction
import cn.clupanel.panel.core.session.SessionManager
import cn.clupanel.panel.core.session.resolveQrAction
import cn.clupanel.panel.data.QrData
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.ServerStore
import cn.clupanel.panel.data.repo.AuthRepo
import cn.clupanel.panel.ui.feature.admin.AlertsScreen
import cn.clupanel.panel.ui.feature.admin.AuditScreen
import cn.clupanel.panel.ui.feature.admin.NotifyScreen
import cn.clupanel.panel.ui.feature.admin.UsersScreen
import cn.clupanel.panel.ui.feature.auth.BindLoginScreen
import cn.clupanel.panel.ui.feature.auth.LoginScreen
import cn.clupanel.panel.ui.feature.auth.QrApproveScreen
import cn.clupanel.panel.ui.feature.auth.ScannerScreen
import cn.clupanel.panel.ui.feature.cron.CronScreen
import cn.clupanel.panel.ui.feature.dashboard.DashboardScreen
import cn.clupanel.panel.ui.feature.database.DatabaseScreen
import cn.clupanel.panel.ui.feature.docker.DockerScreen
import cn.clupanel.panel.ui.feature.files.EditorScreen
import cn.clupanel.panel.ui.feature.files.FilesScreen
import cn.clupanel.panel.ui.feature.hub.FunctionSearchScreen
import cn.clupanel.panel.ui.feature.me.MeScreen
import cn.clupanel.panel.ui.feature.nodes.MultiDeviceScreen
import cn.clupanel.panel.ui.feature.nodes.NodeDetailScreen
import cn.clupanel.panel.ui.feature.proc.ProcScreen
import cn.clupanel.panel.ui.feature.security.CertsScreen
import cn.clupanel.panel.ui.feature.security.FirewallScreen
import cn.clupanel.panel.ui.feature.servers.AddServerScreen
import cn.clupanel.panel.ui.feature.servers.ServersScreen
import cn.clupanel.panel.ui.feature.settings.SettingsScreen
import cn.clupanel.panel.ui.feature.dns.DnsScreen
import cn.clupanel.panel.ui.feature.tunnel.TunnelScreen
import cn.clupanel.panel.ui.feature.ssh.SshManageScreen
import cn.clupanel.panel.ui.feature.virt.VirtScreen
import cn.clupanel.panel.ui.feature.mc.McScreen
import cn.clupanel.panel.ui.feature.vuln.VulnScanScreen
import cn.clupanel.panel.ui.feature.cloudsg.CloudSgScreen
import cn.clupanel.panel.ui.feature.sites.SitesScreen
import cn.clupanel.panel.ui.feature.store.AppStoreScreen
import cn.clupanel.panel.ui.feature.terminal.TerminalScreen
import cn.clupanel.panel.ui.shell.MainShellScreen
import kotlinx.coroutines.launch

/** 应用根装配：类型化路由 + 会话生命周期联动（401/退出自动回服务器列表，绝不盲 pop）。 */
@Composable
fun AppNavHost() {
    val navController = rememberNavController()
    val rootSnack = remember { SnackbarHostState() }
    val scope = rememberCoroutineScope()
    val currentServer by SessionManager.currentServer.collectAsStateWithLifecycle()
    val pendingLink by SessionManager.pendingLink.collectAsStateWithLifecycle()

    // 全局扫码/深链分发：把解析后的 QrData 导航到对应目标路由（不盲 pop 用户当前页面，修复 gap auth ①）
    fun dispatchQr(qr: QrData, fromScanner: Boolean) {
        if (qr.isTotp) {
            ServerStore.setTotpSecret(qr.key)
            if (fromScanner && navController.currentDestinationIsScanner()) navController.popBackStack()
            scope.launch { rootSnack.showSnackbar("已导入两步验证密钥") }
            return
        }
        ServerStore.upsert(qr.host, qr.entrance, bindKey = qr.bindKey)
        val action = resolveQrAction(qr, hasExistingToken = ServerStore.token(qr.host) != null)
        if (fromScanner && navController.currentDestinationIsScanner()) {
            navController.popBackStack()
        }
        when (val act = action) {
            is QrAction.BindLogin -> navController.navigate(Routes.BindLogin(act.host, act.bindKey)) { launchSingleTop = true }
            is QrAction.Approve -> navController.navigate(Routes.QrApprove(act.host, act.key)) { launchSingleTop = true }
            is QrAction.Login -> navController.navigate(Routes.Login(act.host, act.qrKey)) { launchSingleTop = true }
            is QrAction.Enter -> {
                ServerStore.byHost(act.host)?.let { SessionManager.enter(it) }
                navController.navigate(Routes.Home) { popUpTo(0) { inclusive = true } }
            }
        }
    }

    fun onRawScanGlobal(text: String) {
        val qr = QrData.parse(text)
        if (qr == null) {
            scope.launch { rootSnack.showSnackbar("无法识别的二维码，请扫描云枢面板的绑定码或登录码") }
            return
        }
        dispatchQr(qr, fromScanner = true)
    }

    // 全局轻提示：跨返回栈展示，不影响当前导航栈
    LaunchedEffect(Unit) {
        SessionManager.globalMessages.collect { msg -> rootSnack.showSnackbar(msg) }
    }

    // 会话 401 通知：仅 handleUnauthorized 会发出，安全清栈回服务器列表
    LaunchedEffect(Unit) {
        SessionManager.sessionEvents.collect { msg ->
            navController.navigate(Routes.ServerList) { popUpTo(0) { inclusive = true } }
            rootSnack.showSnackbar(msg)
        }
    }

    // 冷启动恢复上次会话：有 token 直进主工作台；无 token 但有 bindKey 尝试免密重连；都没有停留服务器列表
    LaunchedEffect(Unit) {
        val lastHost = ServerStore.lastHost() ?: return@LaunchedEffect
        val s = ServerStore.byHost(lastHost) ?: return@LaunchedEffect
        if (ServerStore.token(lastHost) != null) {
            SessionManager.enter(s)
            navController.navigate(Routes.Home) { popUpTo(Routes.ServerList) { inclusive = true } }
        } else if (s.bindKey.isNotBlank()) {
            navController.navigate(Routes.BindLogin(s.host, s.bindKey))
        }
    }

    // Web 端一键唤起深链 clupanel://...
    LaunchedEffect(pendingLink) {
        val link = pendingLink ?: return@LaunchedEffect
        SessionManager.consumePendingLink()
        val qr = QrData.parse(link)
        if (qr != null) {
            dispatchQr(qr, fromScanner = false)
        } else {
            scope.launch { rootSnack.showSnackbar("无法识别的面板链接") }
        }
    }

    Box(Modifier.fillMaxSize()) {
        NavHost(navController = navController, startDestination = Routes.ServerList, modifier = Modifier.fillMaxSize()) {
            composable<Routes.ServerList> {
                ServersScreen(onNavigate = { route -> navController.navigate(route) })
            }

            composable<Routes.Home> {
                RequireServer(navController) { server ->
                    MainShellScreen(
                        server = server,
                        onNavigate = { route -> navController.navigate(route) },
                        onSwitchServer = {
                            SessionManager.leave(clearToken = false)
                            navController.navigate(Routes.ServerList) { popUpTo(0) { inclusive = true } }
                        },
                        onLogout = {
                            scope.launch {
                                runCatching { AuthRepo().logout(server) }
                                SessionManager.leave(clearToken = true)
                                navController.navigate(Routes.ServerList) { popUpTo(0) { inclusive = true } }
                            }
                        },
                    )
                }
            }

            composable<Routes.AddServer> {
                AddServerScreen(onBack = { navController.popBackStack() }, onNavigate = { route -> navController.navigate(route) })
            }

            composable<Routes.Scanner> { entry ->
                val r = entry.toRoute<Routes.Scanner>()
                ScannerScreen(
                    onClose = { navController.popBackStack() },
                    onScanned = { text ->
                        if (r.purpose == SCAN_PURPOSE_TEXT) {
                            navController.previousBackStackEntry?.savedStateHandle?.set(SCAN_RESULT_KEY, text)
                            navController.popBackStack()
                        } else {
                            onRawScanGlobal(text)
                        }
                    },
                )
            }

            composable<Routes.Login> { entry ->
                val r = entry.toRoute<Routes.Login>()
                LoginScreen(
                    host = r.host,
                    qrKey = r.qrKey,
                    onBack = { navController.popBackStack() },
                    onLoggedIn = {
                        if (SessionManager.currentServer.value == null) {
                            ServerStore.byHost(r.host)?.let { SessionManager.enter(it) }
                        }
                        navController.navigate(Routes.Home) { popUpTo(0) { inclusive = true } }
                    },
                )
            }

            composable<Routes.BindLogin> { entry ->
                val r = entry.toRoute<Routes.BindLogin>()
                BindLoginScreen(
                    host = r.host,
                    bindKey = r.bindKey,
                    onBack = { navController.popBackStack() },
                    onLoggedIn = {
                        if (SessionManager.currentServer.value == null) {
                            ServerStore.byHost(r.host)?.let { SessionManager.enter(it) }
                        }
                        navController.navigate(Routes.Home) { popUpTo(0) { inclusive = true } }
                    },
                )
            }

            composable<Routes.QrApprove> { entry ->
                val r = entry.toRoute<Routes.QrApprove>()
                QrApproveScreen(
                    host = r.host,
                    qrKey = r.key,
                    onBack = { navController.popBackStack() },
                    onDone = { navController.popBackStack() },
                )
            }

            composable<Routes.Sites> { RequireServer(navController) { s -> SitesScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Databases> { RequireServer(navController) { s -> DatabaseScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.AppStore> { RequireServer(navController) { s -> AppStoreScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Docker> { RequireServer(navController) { s -> DockerScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Terminal> { entry ->
                val r = entry.toRoute<Routes.Terminal>()
                RequireServer(navController) { s ->
                    TerminalScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }, initialTarget = r.target)
                }
            }
            composable<Routes.Dns> { RequireServer(navController) { s -> DnsScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Tunnel> { RequireServer(navController) { s -> TunnelScreen(s, onBack = { navController.popBackStack() }) } }
            composable<Routes.SshManage> { RequireServer(navController) { s -> SshManageScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Virt> { RequireServer(navController) { s -> VirtScreen(s, onBack = { navController.popBackStack() }) } }
            composable<Routes.McServer> { RequireServer(navController) { s -> McScreen(s, onBack = { navController.popBackStack() }) } }
            composable<Routes.VulnScan> { RequireServer(navController) { s -> VulnScanScreen(s, onBack = { navController.popBackStack() }) } }
            composable<Routes.CloudSg> { RequireServer(navController) { s -> CloudSgScreen(s, onBack = { navController.popBackStack() }) } }
            composable<Routes.Cron> { RequireServer(navController) { s -> CronScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Proc> { RequireServer(navController) { s -> ProcScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.MultiDevice> { RequireServer(navController) { s -> MultiDeviceScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }

            composable<Routes.NodeDetail> { entry ->
                val r = entry.toRoute<Routes.NodeDetail>()
                RequireServer(navController) { s ->
                    NodeDetailScreen(s, nodeId = r.nodeId, nodeName = r.nodeName, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) })
                }
            }

            composable<Routes.Firewall> { RequireServer(navController) { s -> FirewallScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Certs> { RequireServer(navController) { s -> CertsScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Alerts> { RequireServer(navController) { s -> AlertsScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Audit> { RequireServer(navController) { s -> AuditScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Notify> { RequireServer(navController) { s -> NotifyScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Users> { RequireServer(navController) { s -> UsersScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }
            composable<Routes.Settings> { RequireServer(navController) { s -> SettingsScreen(s, onBack = { navController.popBackStack() }) } }
            composable<Routes.FunctionSearch> { RequireServer(navController) { s -> FunctionSearchScreen(s, onBack = { navController.popBackStack() }, onNavigate = { navController.navigate(it) }) } }

            composable<Routes.Editor> { entry ->
                val r = entry.toRoute<Routes.Editor>()
                RequireServer(navController) { s -> EditorScreen(s, path = r.path, onBack = { navController.popBackStack() }) }
            }
        }

        SnackbarHost(hostState = rootSnack, modifier = Modifier.align(Alignment.BottomCenter))
    }
}

@Composable
private fun RequireServer(navController: NavHostController, content: @Composable (ServerInfo) -> Unit) {
    val server by SessionManager.currentServer.collectAsStateWithLifecycle()
    val s = server
    if (s != null) {
        content(s)
    } else {
        LaunchedEffect(Unit) {
            navController.navigate(Routes.ServerList) { popUpTo(0) { inclusive = true } }
        }
    }
}

private fun NavHostController.currentDestinationIsScanner(): Boolean {
    val route = currentBackStackEntry?.destination?.route ?: return false
    return route.contains("Scanner")
}
