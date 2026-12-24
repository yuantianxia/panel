package cn.clupanel.panel.ui.navigation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.lifecycle.SavedStateHandle
import androidx.navigation.NavBackStackEntry
import kotlinx.serialization.Serializable

const val SCAN_RESULT_KEY = "clupanel_scan_result"

/** Scanner 用途：global=云枢登录/绑定码（由 AppNavHost 统一分发），text=通用文本（回传 SCAN_RESULT_KEY）。 */
const val SCAN_PURPOSE_GLOBAL = "global"
const val SCAN_PURPOSE_TEXT = "text"

/** 全量类型化路由：参数仅含 String/Long 等可序列化原始值，绝不放 lambda。 */
@Serializable
sealed interface Routes {
    /** 未登录时的服务器列表页（冷启动根页之一）。 */
    @Serializable data object ServerList : Routes

    /** 已登录主工作台（内部含概览/服务/运维/文件/我的 5 个底部 Tab）。 */
    @Serializable data object Home : Routes

    @Serializable data object AddServer : Routes
    @Serializable data class Scanner(val purpose: String = SCAN_PURPOSE_GLOBAL) : Routes
    @Serializable data class Login(val host: String, val qrKey: String = "") : Routes
    @Serializable data class BindLogin(val host: String, val bindKey: String) : Routes
    @Serializable data class QrApprove(val host: String, val key: String) : Routes

    @Serializable data object Sites : Routes
    @Serializable data object Databases : Routes
    @Serializable data object AppStore : Routes
    @Serializable data object Docker : Routes
    @Serializable data object Terminal : Routes
    @Serializable data object Cron : Routes
    @Serializable data object Proc : Routes
    @Serializable data object MultiDevice : Routes
    @Serializable data class NodeDetail(val nodeId: Long, val nodeName: String = "") : Routes
    @Serializable data object Firewall : Routes
    @Serializable data object Certs : Routes
    @Serializable data object Alerts : Routes
    @Serializable data object Audit : Routes
    @Serializable data object Notify : Routes
    @Serializable data object Users : Routes
    @Serializable data object Settings : Routes
    @Serializable data object FunctionSearch : Routes
    @Serializable data class Editor(val path: String) : Routes
}

/**
 * 消费从 Scanner 回传的文本结果（text 用途扫码）：
 * 结果保存在 NavBackStackEntry.savedStateHandle，本 Effect 取出并清空后回调一次。
 */
@Composable
fun CollectScanResult(
    savedStateHandle: SavedStateHandle,
    key: String = SCAN_RESULT_KEY,
    onResult: (String) -> Unit,
) {
    LaunchedEffect(savedStateHandle, key) {
        savedStateHandle.getStateFlow(key, "").collect { value ->
            if (!value.isNullOrEmpty()) {
                savedStateHandle.set(key, "")
                onResult(value)
            }
        }
    }
}

/** 便捷扩展：直接传 NavBackStackEntry。 */
@Composable
fun CollectScanResult(entry: NavBackStackEntry, onResult: (String) -> Unit) {
    CollectScanResult(entry.savedStateHandle, SCAN_RESULT_KEY, onResult)
}
