@file:OptIn(ExperimentalLayoutApi::class)

package cn.clupanel.panel.ui.feature.docker

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.material.icons.outlined.Download
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.ViewInAr
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import cn.clupanel.panel.core.mvvm.screenViewModel
import cn.clupanel.panel.data.DockerContainer
import cn.clupanel.panel.data.DockerImage
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.api.DockerComposeProject
import cn.clupanel.panel.data.api.DockerNetworkInfo
import cn.clupanel.panel.data.api.DockerVolumeInfo
import cn.clupanel.panel.ui.components.ActionChip
import cn.clupanel.panel.ui.components.BadgeTone
import cn.clupanel.panel.ui.components.CodeBlock
import cn.clupanel.panel.ui.components.EmptyView
import cn.clupanel.panel.ui.components.ErrorBanner
import cn.clupanel.panel.ui.components.FormDialog
import cn.clupanel.panel.ui.components.LabeledField
import cn.clupanel.panel.ui.components.PageScaffold
import cn.clupanel.panel.ui.components.PanelCard
import cn.clupanel.panel.ui.components.SectionHeader
import cn.clupanel.panel.ui.components.SearchBar
import cn.clupanel.panel.ui.components.SegmentedTabs
import cn.clupanel.panel.ui.components.StatusBadge
import cn.clupanel.panel.ui.navigation.Routes
import cn.clupanel.panel.ui.theme.CluTheme
import cn.clupanel.panel.ui.theme.MonoFont
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

private val TAB_OPTIONS = listOf("容器", "编排", "网络", "存储卷", "镜像")

@Composable
fun DockerScreen(server: ServerInfo, onBack: () -> Unit, onNavigate: (Routes) -> Unit) {
    val vm: DockerViewModel = screenViewModel(key = "docker-${server.host}") { DockerViewModel(server) }
    val state by vm.uiState.collectAsStateWithLifecycle()

    var deleteTarget by remember { mutableStateOf<DockerContainer?>(null) }
    var pruneConfirm by remember { mutableStateOf(false) }

    PageScaffold(
        title = "Docker",
        subtitle = state.overview?.let { o ->
            if (!o.installed) "Docker 引擎未安装" else if (state.isViewer) "容器与镜像管理（viewer 只读）" else "容器、Compose、网络与存储管理"
        } ?: "容器与镜像管理",
        onBack = onBack,
        vm = vm,
        isRefreshing = state.refreshing,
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
                .padding(pad)
                .padding(horizontal = 16.dp),
        ) {
            val ov = state.overview
            if (ov != null && !ov.installed && state.err == null) {
                Column(
                    modifier = Modifier.fillMaxSize().padding(vertical = 24.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center,
                ) {
                    PanelCard {
                        Column(
                            modifier = Modifier.fillMaxWidth().padding(vertical = 16.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                        ) {
                            Box(
                                modifier = Modifier
                                    .size(64.dp)
                                    .background(MaterialTheme.colorScheme.primaryContainer, RoundedCornerShape(18.dp)),
                                contentAlignment = Alignment.Center,
                            ) {
                                Icon(
                                    imageVector = Icons.Outlined.ViewInAr,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.size(32.dp),
                                )
                            }
                            Spacer(Modifier.height(14.dp))
                            Text("Docker 未安装", fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                            Spacer(Modifier.height(6.dp))
                            Text(
                                text = "Docker 引擎尚未就绪，可前往软件商店一键安装。\n安装完成后回到此页下拉刷新即可。",
                                fontSize = 12.sp,
                                lineHeight = 18.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                            Spacer(Modifier.height(16.dp))
                            Button(onClick = { onNavigate(Routes.AppStore) }) {
                                Text("去软件商店安装", fontSize = 13.sp)
                            }
                        }
                    }
                }
            } else {
                ov?.let { o ->
                    Spacer(Modifier.height(4.dp))
                    PanelCard(contentPadding = 14.dp) {
                        Row(modifier = Modifier.fillMaxWidth()) {
                            StatCell(label = "运行中", value = o.running.toString(), color = CluTheme.semantic.success, modifier = Modifier.weight(1f))
                            StatCell(label = "已停止", value = o.stopped.toString(), color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.weight(1f))
                            StatCell(label = "镜像数", value = o.images.toString(), color = MaterialTheme.colorScheme.primary, modifier = Modifier.weight(1f))
                        }
                        val ver = dockerVersionText(o.version)
                        if (!ver.isNullOrBlank()) {
                            Spacer(Modifier.height(8.dp))
                            Text(
                                text = "Docker Engine 版本：$ver",
                                fontSize = 11.sp,
                                fontFamily = MonoFont,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                }

                SegmentedTabs(
                    options = TAB_OPTIONS,
                    selectedIndex = state.tab,
                    onSelect = { vm.selectTab(it) },
                )
                Spacer(Modifier.height(10.dp))

                if (state.tab != DockerUiState.TAB_COMPOSE) {
                    SearchBar(
                        value = state.query,
                        onValueChange = { vm.setQuery(it) },
                        placeholder = when (state.tab) {
                            DockerUiState.TAB_CONTAINERS -> "搜索容器名称 / 镜像"
                            DockerUiState.TAB_NETWORKS -> "搜索网络名称 / 驱动"
                            DockerUiState.TAB_VOLUMES -> "搜索存储卷名称"
                            else -> "搜索本地镜像仓库 / 标签"
                        },
                    )
                    Spacer(Modifier.height(8.dp))
                }

                LazyColumn(
                    modifier = Modifier.fillMaxSize(),
                    verticalArrangement = Arrangement.spacedBy(10.dp),
                    contentPadding = PaddingValues(bottom = 24.dp),
                ) {
                    if (!state.err.isNullOrBlank()) {
                        item { ErrorBanner(state.err ?: "") }
                    }

                    when (state.tab) {
                        DockerUiState.TAB_CONTAINERS -> {
                            if (state.isViewer) {
                                item { ReadOnlyHint("当前为 viewer 只读角色，启停/删除/终端等写操作已隐藏") }
                            }
                            val q = state.query.trim().lowercase()
                            val list = state.containers.filter { c ->
                                q.isBlank() || c.name.lowercase().contains(q) || c.image.lowercase().contains(q)
                            }
                            when {
                                state.listLoading && list.isEmpty() -> item { ListLoading("正在加载容器列表…") }
                                list.isEmpty() -> item {
                                    EmptyView(
                                        title = if (q.isNotBlank()) "没有匹配的容器" else "暂无容器",
                                        subtitle = if (ov == null) "若长时间未显示请下拉刷新或检查 Docker 状态" else null,
                                    )
                                }
                                else -> itemsIndexed(list, key = { idx, c -> "${c.id.ifBlank { c.name }}-$idx" }) { _, c ->
                                    val name = vm.cleanName(c.name)
                                    ContainerCard(
                                        c = c,
                                        currentAction = state.containerBusy[name],
                                        isViewer = state.isViewer,
                                        onStart = { vm.containerAct(c, "start") },
                                        onStop = { vm.containerAct(c, "stop") },
                                        onRestart = { vm.containerAct(c, "restart") },
                                        onLogs = { vm.openLogs(c) },
                                        onDetail = { vm.openDetail(c) },
                                        onTerminal = { onNavigate(Routes.Terminal(target = "docker:$name")) },
                                        onRemove = { deleteTarget = c },
                                    )
                                }
                            }
                        }

                        DockerUiState.TAB_COMPOSE -> {
                            if (state.isViewer) {
                                item {
                                    EmptyView(
                                        title = "查看编排需要更高权限",
                                        subtitle = "Compose 编排文件接口仅向 operator / admin 角色开放，当前 viewer 角色不可访问。",
                                    )
                                }
                            } else {
                                item {
                                    PanelCard(contentPadding = 14.dp) {
                                        SectionHeader(
                                            title = "Compose 编排项目",
                                            subtitle = state.dockerStatus?.let { st ->
                                                "Compose 插件：" + (if (st.compose) "已就绪" else "未检测到") +
                                                    (if (st.version.isNotBlank()) " · ${st.version}" else "")
                                            } ?: "聚合带 Compose 项目标签的容器",
                                        )
                                        Spacer(Modifier.height(10.dp))
                                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                                            Button(onClick = { vm.openDeploy() }) {
                                                Text("部署新 Compose 栈", fontSize = 13.sp)
                                            }
                                            ActionChip(
                                                text = "刷新",
                                                onClick = { vm.reloadCurrentTab() },
                                                enabled = !state.listLoading,
                                            )
                                        }
                                        Spacer(Modifier.height(8.dp))
                                        Text(
                                            text = "「查看/编辑编排」与「升级更新」仅支持通过面板商店安装或本页部署的 Compose 实例。",
                                            fontSize = 11.sp,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                }
                                val list = state.composeProjects
                                when {
                                    state.listLoading && list.isEmpty() -> item { ListLoading("正在分析 Compose 项目…") }
                                    list.isEmpty() -> item {
                                        EmptyView(
                                            title = "暂无 Compose 项目",
                                            subtitle = "未发现带 com.docker.compose.project 标签的容器，可点击上方按钮部署新 Compose 栈",
                                        )
                                    }
                                    else -> itemsIndexed(list, key = { idx, p -> "${p.project}-$idx" }) { _, p ->
                                        ComposeProjectCard(
                                            p = p,
                                            upgrading = state.upgradeBusyName == p.project,
                                            anyUpgrading = state.upgradeBusyName != null,
                                            onEdit = { vm.openComposeEditor(p.project) },
                                            onUpgrade = { vm.requestUpgrade(p.project) },
                                            onHistory = { vm.openHistory(p.project) },
                                        )
                                    }
                                }
                            }
                        }

                        DockerUiState.TAB_NETWORKS -> {
                            if (!state.isViewer) {
                                item {
                                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                        Button(onClick = { vm.openNetworkCreate() }) {
                                            Text("新建网络", fontSize = 13.sp)
                                        }
                                    }
                                }
                            }
                            when {
                                state.networksUnavailable -> item {
                                    EmptyView(
                                        title = "无法获取 Docker 网络",
                                        subtitle = "Docker 引擎未安装或未在运行（接口返回 installed=false）",
                                    )
                                }
                                else -> {
                                    val q = state.query.trim().lowercase()
                                    val list = state.networks.filter { n ->
                                        q.isBlank() || n.name.lowercase().contains(q) || n.driver.lowercase().contains(q)
                                    }
                                    when {
                                        state.listLoading && list.isEmpty() -> item { ListLoading("正在加载网络列表…") }
                                        list.isEmpty() -> item {
                                            EmptyView(title = if (q.isNotBlank()) "没有匹配的网络" else "暂无网络")
                                        }
                                        else -> itemsIndexed(list, key = { idx, n -> "${n.name}-$idx" }) { _, n ->
                                            NetworkCard(
                                                n = n,
                                                isViewer = state.isViewer,
                                                busy = n.name in state.networkBusy,
                                                onMembers = { vm.openNetworkMembers(n.name) },
                                                onDelete = { vm.requestDeleteNetwork(n) },
                                            )
                                        }
                                    }
                                }
                            }
                        }

                        DockerUiState.TAB_VOLUMES -> {
                            if (state.volumesUnavailable) {
                                item {
                                    EmptyView(
                                        title = "无法获取 Docker 存储卷",
                                        subtitle = "Docker 引擎未安装或未在运行（接口返回 installed=false）",
                                    )
                                }
                            } else {
                                val q = state.query.trim().lowercase()
                                val list = state.volumes.filter { v ->
                                    q.isBlank() || v.name.lowercase().contains(q) || v.driver.lowercase().contains(q)
                                }
                                when {
                                    state.listLoading && list.isEmpty() -> item { ListLoading("正在加载存储卷列表…") }
                                    list.isEmpty() -> item {
                                        EmptyView(title = if (q.isNotBlank()) "没有匹配的存储卷" else "暂无存储卷")
                                    }
                                    else -> itemsIndexed(list, key = { idx, v -> "${v.name}-$idx" }) { _, v ->
                                        VolumeCard(
                                            v = v,
                                            isViewer = state.isViewer,
                                            busy = v.name in state.volumeBusy,
                                            onDetail = { vm.openVolumeDetail(v.name) },
                                            onDelete = { vm.requestDeleteVolume(v.name) },
                                        )
                                    }
                                }
                            }
                        }

                        DockerUiState.TAB_IMAGES -> {
                            if (!state.isViewer) {
                                item {
                                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                        Button(onClick = { vm.openPull() }) {
                                            Icon(Icons.Outlined.Download, contentDescription = null, modifier = Modifier.size(15.dp))
                                            Spacer(Modifier.width(6.dp))
                                            Text("拉取镜像", fontSize = 13.sp)
                                        }
                                        ActionChip(
                                            text = if (state.pruneBusy) "清理中" else "清理未使用镜像",
                                            onClick = { pruneConfirm = true },
                                            danger = true,
                                            busy = state.pruneBusy,
                                        )
                                    }
                                }
                            }
                            state.pruneResult?.let { out ->
                                item {
                                    PanelCard(contentPadding = 12.dp) {
                                        SectionHeader(
                                            title = "镜像清理结果",
                                            trailing = {
                                                TextButton(onClick = { vm.dismissPruneResult() }) {
                                                    Text("收起", fontSize = 12.sp)
                                                }
                                            },
                                        )
                                        Spacer(Modifier.height(8.dp))
                                        CodeBlock(text = out, maxHeight = 220.dp)
                                    }
                                }
                            }

                            // Docker Hub 在线搜索
                            item {
                                PanelCard(contentPadding = 12.dp) {
                                    SectionHeader(title = "Docker Hub 搜索", subtitle = "在线搜索镜像仓库，一键拉取到本地")
                                    Spacer(Modifier.height(8.dp))
                                    LabeledField(
                                        value = state.hubQuery,
                                        onValueChange = { vm.setHubQuery(it) },
                                        label = "镜像关键词",
                                        placeholder = "例如 nginx、redis、grafana",
                                        singleLine = true,
                                    )
                                    Spacer(Modifier.height(8.dp))
                                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                                        ActionChip(
                                            text = "搜索",
                                            onClick = { vm.searchHub() },
                                            primary = true,
                                            busy = state.hubSearching,
                                            enabled = state.hubQuery.isNotBlank(),
                                        )
                                    }
                                    if (!state.hubErr.isNullOrBlank()) {
                                        Spacer(Modifier.height(8.dp))
                                        ErrorBanner(state.hubErr ?: "")
                                    }
                                }
                            }
                            if (state.hubSearching) {
                                item { ListLoading("正在搜索 Docker Hub…") }
                            } else if (state.hubSearched) {
                                if (state.hubResults.isEmpty()) {
                                    item { EmptyView(title = "未找到匹配镜像", modifier = Modifier) }
                                } else {
                                    itemsIndexed(state.hubResults, key = { idx, r -> "hub-${r.name}-$idx" }) { _, item ->
                                        PanelCard(contentPadding = 12.dp) {
                                            Row(verticalAlignment = Alignment.CenterVertically) {
                                                Column(Modifier.weight(1f)) {
                                                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalAlignment = Alignment.CenterVertically) {
                                                        Text(
                                                            text = item.name,
                                                            fontSize = 14.sp,
                                                            fontWeight = FontWeight.SemiBold,
                                                            fontFamily = MonoFont,
                                                        )
                                                        if (item.official) StatusBadge(text = "官方", tone = BadgeTone.Success)
                                                    }
                                                    if (item.description.isNotBlank()) {
                                                        Spacer(Modifier.height(4.dp))
                                                        Text(
                                                            text = item.description,
                                                            fontSize = 12.sp,
                                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                                            maxLines = 3,
                                                            overflow = TextOverflow.Ellipsis,
                                                        )
                                                    }
                                                    if (item.stars.isNotBlank()) {
                                                        Spacer(Modifier.height(4.dp))
                                                        Text("Star ${item.stars}", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                                    }
                                                }
                                                if (!state.isViewer) {
                                                    Spacer(Modifier.width(8.dp))
                                                    ActionChip(
                                                        text = "拉取",
                                                        onClick = { vm.pullFromHub(item.name) },
                                                        primary = true,
                                                        busy = item.name in state.hubPulling,
                                                    )
                                                }
                                            }
                                        }
                                    }
                                }
                            }

                            item {
                                Spacer(Modifier.height(4.dp))
                                SectionHeader(title = "本地镜像", subtitle = "${state.images.size} 个镜像")
                            }
                            val q = state.query.trim().lowercase()
                            val list = state.images.filter { i ->
                                q.isBlank() || i.repository.lowercase().contains(q) || i.tag.lowercase().contains(q)
                            }
                            when {
                                state.listLoading && list.isEmpty() -> item { ListLoading("正在加载镜像列表…") }
                                list.isEmpty() -> item {
                                    EmptyView(title = if (q.isNotBlank()) "没有匹配的镜像" else "暂无镜像")
                                }
                                else -> itemsIndexed(list, key = { idx, img -> "${img.id}:${img.repository}:${img.tag}-$idx" }) { _, img ->
                                    ImageCard(img)
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    // ---- 各弹窗与确认框 ----
    DockerLogDialog(
        state = state,
        onClose = { vm.closeLogs() },
        onTailChange = { vm.setLogTail(it) },
        onReload = { vm.reloadLogs() },
    )
    DockerDetailDialog(
        state = state,
        onClose = { vm.closeDetail() },
        onReloadStats = { vm.reloadStats() },
        onOpenProxy = { name -> vm.openReverseProxy(name) },
        onOpenCompose = { project ->
            vm.closeDetail()
            vm.openComposeEditor(project)
        },
    )
    DockerReverseProxyDialog(
        state = state,
        onDismiss = { vm.closeReverseProxy() },
        onDomainChange = { vm.setProxyDomain(it) },
        onSelectPort = { vm.selectProxyPort(it) },
        onSubmit = { vm.submitReverseProxy() },
        onRetryPreview = { vm.retryProxyPreview() },
        onGoSites = { onNavigate(Routes.Sites) },
    )
    DockerComposeEditorDialog(
        state = state,
        onDismiss = { vm.closeComposeEditor() },
        onContentChange = { vm.setComposeContent(it) },
        onSaveRequest = { vm.requestComposeSave() },
    )
    DockerComposeDeployDialog(
        state = state,
        onDismiss = { vm.closeDeploy() },
        onNameChange = { vm.setDeployName(it) },
        onContentChange = { vm.setDeployContent(it) },
        onCpuChange = { vm.setDeployCpu(it) },
        onMemChange = { vm.setDeployMem(it) },
        onConfirm = { vm.confirmDeploy() },
    )
    DockerComposeUpgradeResultDialog(
        title = state.upgradeResultTitle,
        result = state.upgradeResult,
        onDismiss = { vm.dismissUpgradeResult() },
    )
    DockerComposeHistoryDialog(
        state = state,
        onDismiss = { vm.closeHistory() },
    )
    DockerNetworkCreateDialog(
        state = state,
        onDismiss = { vm.closeNetworkCreate() },
        onNameChange = { vm.setNetworkName(it) },
        onDriverChange = { vm.setNetworkDriver(it) },
        onConfirm = { vm.confirmCreateNetwork() },
    )
    DockerNetworkMembersDialog(
        target = state.networkMembersTarget,
        members = state.networkMembers,
        loading = state.networkMembersLoading,
        err = state.networkMembersErr,
        onDismiss = { vm.closeNetworkMembers() },
    )
    DockerVolumeDetailDialog(
        state = state,
        onDismiss = { vm.closeVolumeDetail() },
        onDelete = { name -> vm.requestDeleteVolume(name) },
    )

    if (state.showPull) {
        FormDialog(
            title = "拉取镜像",
            onDismiss = { vm.closePull() },
            onConfirm = { vm.confirmPull() },
            confirmText = "开始拉取",
            busy = state.pullBusy,
            confirmEnabled = state.pullImage.isNotBlank(),
            errorText = state.pullErr,
        ) {
            LabeledField(
                value = state.pullImage,
                onValueChange = { vm.setPullImage(it) },
                label = "镜像名称",
                placeholder = "例如 nginx:latest 或 registry.example.com/app:1.0",
                supportingText = "拉取过程可能耗时较长，请耐心等待",
                enabled = !state.pullBusy,
            )
        }
    }

    val deleteContainerName = deleteTarget?.let { vm.cleanName(it.name) }
    DockerConfirmDialogs(
        state = state,
        deleteContainerName = deleteContainerName,
        onCancelDeleteContainer = { if (deleteContainerName == null || !state.containerBusy.containsKey(deleteContainerName)) deleteTarget = null },
        onConfirmDeleteContainer = {
            val c = deleteTarget
            deleteTarget = null
            if (c != null) vm.containerAct(c, "remove", force = true)
        },
        pruneConfirm = pruneConfirm,
        onCancelPrune = { if (!state.pruneBusy) pruneConfirm = false },
        onConfirmPrune = {
            pruneConfirm = false
            vm.prune()
        },
        onCancelNetworkDelete = { vm.cancelDeleteNetwork() },
        onConfirmNetworkDelete = { vm.confirmDeleteNetwork() },
        onCancelVolumeDelete = { vm.cancelDeleteVolume() },
        onConfirmVolumeDelete = { vm.confirmDeleteVolume() },
        vmCallbacks = DockerVmConfirmCallbacks(
            onConfirmComposeSave = { vm.confirmComposeSaveNow() },
            onCancelComposeSave = { vm.cancelComposeSave() },
            onConfirmUpgrade = { vm.confirmUpgrade() },
            onCancelUpgrade = { vm.cancelUpgrade() },
        ),
    )
}

@Composable
private fun ReadOnlyHint(text: String) {
    PanelCard(contentPadding = 10.dp) {
        Text(text, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun StatCell(label: String, value: String, color: androidx.compose.ui.graphics.Color, modifier: Modifier = Modifier) {
    Column(modifier = modifier, horizontalAlignment = Alignment.CenterHorizontally) {
        Text(text = value, fontSize = 22.sp, fontWeight = FontWeight.Bold, color = color)
        Spacer(Modifier.height(2.dp))
        Text(text = label, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun ListLoading(text: String) {
    Column(
        modifier = Modifier.fillMaxWidth().padding(vertical = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        CircularProgressIndicator(Modifier.size(26.dp), strokeWidth = 2.5.dp)
        Spacer(Modifier.height(8.dp))
        Text(text, fontSize = 12.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

private fun containerTone(state: String): BadgeTone = when (state.trim().lowercase()) {
    "running" -> BadgeTone.Success
    "exited", "dead" -> BadgeTone.Danger
    "paused", "restarting", "created" -> BadgeTone.Warning
    else -> BadgeTone.Neutral
}

@Composable
private fun ContainerCard(
    c: DockerContainer,
    currentAction: String?,
    isViewer: Boolean,
    onStart: () -> Unit,
    onStop: () -> Unit,
    onRestart: () -> Unit,
    onLogs: () -> Unit,
    onDetail: () -> Unit,
    onTerminal: () -> Unit,
    onRemove: () -> Unit,
) {
    val name = c.name.removePrefix("/")
    val state = c.state.trim().lowercase()
    val running = state == "running"
    val busy = currentAction != null

    PanelCard(contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(
                    text = name,
                    fontSize = 15.sp,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = c.image,
                    fontSize = 12.sp,
                    fontFamily = MonoFont,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            Spacer(Modifier.width(8.dp))
            StatusBadge(
                text = c.status.ifBlank { c.state.ifBlank { "未知" } },
                tone = containerTone(state),
            )
        }

        if (c.ports.isNotBlank()) {
            Spacer(Modifier.height(6.dp))
            Text(
                text = "端口：${c.ports}",
                fontSize = 11.sp,
                fontFamily = MonoFont,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }

        Spacer(Modifier.height(10.dp))
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            if (!isViewer) {
                ActionChip(
                    text = "启动",
                    onClick = onStart,
                    enabled = !running && !busy,
                    busy = currentAction == "start",
                    primary = !running,
                )
                ActionChip(
                    text = "停止",
                    onClick = onStop,
                    enabled = running && !busy,
                    busy = currentAction == "stop",
                )
                ActionChip(
                    text = "重启",
                    onClick = onRestart,
                    enabled = running && !busy,
                    busy = currentAction == "restart",
                )
            }
            ActionChip(text = "详情", onClick = onDetail, enabled = !busy, primary = true)
            ActionChip(text = "日志", onClick = onLogs, enabled = !busy)
            if (running && !isViewer) {
                ActionChip(text = "终端", onClick = onTerminal, enabled = !busy)
            }
            if (!isViewer) {
                ActionChip(
                    text = "删除",
                    onClick = onRemove,
                    enabled = !busy,
                    busy = currentAction == "remove",
                    danger = true,
                )
            }
        }
    }
}

@Composable
private fun ComposeProjectCard(
    p: DockerComposeProject,
    upgrading: Boolean,
    anyUpgrading: Boolean,
    onEdit: () -> Unit,
    onUpgrade: () -> Unit,
    onHistory: () -> Unit,
) {
    PanelCard(contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                text = p.project,
                fontSize = 15.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = MonoFont,
                modifier = Modifier.weight(1f),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            StatusBadge(text = "${p.containers.size} 个容器", tone = BadgeTone.Info)
        }
        if (p.containers.isNotEmpty()) {
            Spacer(Modifier.height(6.dp))
            Text(
                text = p.containers.joinToString("、"),
                fontSize = 11.sp,
                fontFamily = MonoFont,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
        }
        if (upgrading) {
            Spacer(Modifier.height(8.dp))
            LinearProgressIndicator(Modifier.fillMaxWidth())
            Spacer(Modifier.height(4.dp))
            Text("正在拉取镜像并重建容器，请稍候…", fontSize = 11.sp, color = CluTheme.semantic.warning)
        }
        Spacer(Modifier.height(10.dp))
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            ActionChip(text = "查看/编辑编排", onClick = onEdit, primary = true, enabled = !upgrading)
            ActionChip(text = "升级更新", onClick = onUpgrade, enabled = !anyUpgrading, busy = upgrading)
            ActionChip(text = "变更历史", onClick = onHistory, enabled = !upgrading)
        }
    }
}

@Composable
private fun NetworkCard(
    n: DockerNetworkInfo,
    isViewer: Boolean,
    busy: Boolean,
    onMembers: () -> Unit,
    onDelete: () -> Unit,
) {
    PanelCard(contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                text = n.name.ifBlank { "<unnamed>" },
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = MonoFont,
                modifier = Modifier.weight(1f),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.width(8.dp))
            StatusBadge(text = n.driver.ifBlank { "bridge" }, tone = BadgeTone.Info)
            if (n.builtin) {
                Spacer(Modifier.width(4.dp))
                StatusBadge(text = "内置", tone = BadgeTone.Neutral)
            }
        }
        Spacer(Modifier.height(6.dp))
        val meta = buildList {
            if (n.scope.isNotBlank()) add("范围 ${n.scope}")
            if (n.id.isNotBlank()) add("ID ${n.id.take(12)}")
            if (n.internal.equals("true", ignoreCase = true)) add("Internal")
            if (n.ipv6.equals("true", ignoreCase = true)) add("IPv6")
        }.joinToString(" · ")
        if (meta.isNotBlank()) {
            Text(text = meta, fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        Spacer(Modifier.height(10.dp))
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            ActionChip(text = "查看成员", onClick = onMembers)
            if (!isViewer) {
                ActionChip(
                    text = if (n.builtin) "内置禁删" else "删除",
                    onClick = onDelete,
                    enabled = !n.builtin && !busy,
                    busy = busy,
                    danger = !n.builtin,
                )
            }
        }
    }
}

@Composable
private fun VolumeCard(
    v: DockerVolumeInfo,
    isViewer: Boolean,
    busy: Boolean,
    onDetail: () -> Unit,
    onDelete: () -> Unit,
) {
    PanelCard(contentPadding = 14.dp, onClick = onDetail) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                text = v.name.ifBlank { "<unnamed>" },
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = MonoFont,
                modifier = Modifier.weight(1f),
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.width(8.dp))
            StatusBadge(text = v.driver.ifBlank { "local" }, tone = BadgeTone.Neutral)
        }
        if (v.mountpoint.isNotBlank() || (v.size.isNotBlank() && v.size != "-1")) {
            Spacer(Modifier.height(6.dp))
            Text(
                text = buildString {
                    if (v.mountpoint.isNotBlank()) append(v.mountpoint)
                    if (v.size.isNotBlank() && v.size != "-1") {
                        if (isNotEmpty()) append(" · ")
                        append("大小 $v.size")
                    }
                },
                fontSize = 11.sp,
                fontFamily = MonoFont,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
        }
        Spacer(Modifier.height(10.dp))
        FlowRow(
            horizontalArrangement = Arrangement.spacedBy(6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            ActionChip(text = "详情 / 占用", onClick = onDetail, primary = true)
            if (!isViewer) {
                ActionChip(text = "删除", onClick = onDelete, enabled = !busy, busy = busy, danger = true)
            }
        }
    }
}

@Composable
private fun ImageCard(img: DockerImage) {
    PanelCard(contentPadding = 14.dp) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                imageVector = Icons.Outlined.ViewInAr,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(20.dp),
            )
            Spacer(Modifier.width(8.dp))
            Text(
                text = "${img.repository.ifBlank { "<none>" }}:${img.tag.ifBlank { "-" }}",
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = MonoFont,
                modifier = Modifier.weight(1f),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Spacer(Modifier.width(8.dp))
            StatusBadge(text = img.size.ifBlank { "-" }, tone = BadgeTone.Success)
        }
        Spacer(Modifier.height(6.dp))
        Text(
            text = "ID: ${img.id.removePrefix("sha256:").take(12).ifBlank { "-" }}",
            fontSize = 11.sp,
            fontFamily = MonoFont,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

private fun dockerVersionText(map: Map<String, kotlinx.serialization.json.JsonElement>): String? {
    val serverObj = map["Server"] as? JsonObject
    val serverVer = (serverObj?.get("Version") as? JsonPrimitive)?.content
    if (!serverVer.isNullOrBlank()) return serverVer
    val topVer = (map["Version"] as? JsonPrimitive)?.content
    if (!topVer.isNullOrBlank()) return topVer
    val clientObj = map["Client"] as? JsonObject
    val clientVer = (clientObj?.get("Version") as? JsonPrimitive)?.content
    return clientVer?.takeIf { it.isNotBlank() }
}
