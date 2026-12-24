package cn.clupanel.panel.core.mvvm

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.session.SessionManager
import cn.clupanel.panel.core.util.friendlyError
import cn.clupanel.panel.data.UnauthorizedException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.launch

enum class NoticeKind { Success, Error, Info }

data class Notice(val text: String, val kind: NoticeKind = NoticeKind.Info, val id: Long = System.nanoTime())

sealed interface ApiResult<out T> {
    data class Success<T>(val value: T) : ApiResult<T>
    data class Failure(val message: String, val cause: Throwable? = null, val isUnauthorized: Boolean = false) : ApiResult<Nothing>
}

/** 通用页面加载态：loading=首次无数据加载；refreshing=下拉/手动刷新；error=页面级加载错误。 */
data class Loadable<T>(
    val data: T? = null,
    val loading: Boolean = true,
    val refreshing: Boolean = false,
    val error: String? = null,
)

abstract class BaseViewModel : ViewModel() {
    private val _notices = MutableSharedFlow<Notice>(extraBufferCapacity = 16)
    val notices: SharedFlow<Notice> = _notices.asSharedFlow()

    fun toast(text: String, kind: NoticeKind = NoticeKind.Info) {
        _notices.tryEmit(Notice(text, kind))
    }

    /** 统一挂起调用包装：401 自动清理当前会话并回服务器列表（其它异常转中文提示，不崩协程）。 */
    suspend fun <T> safeCall(block: suspend () -> T): ApiResult<T> = try {
        ApiResult.Success(block())
    } catch (ce: CancellationException) {
        throw ce
    } catch (e: UnauthorizedException) {
        SessionManager.handleUnauthorized()
        ApiResult.Failure(e.message ?: "登录状态已过期", e, isUnauthorized = true)
    } catch (e: Exception) {
        ApiResult.Failure(friendlyError(e), e)
    }

    /**
     * 执行一个动作（写操作或后台刷新）：
     * - 不传 onError：失败自动弹顶部/底部错误提示（401 已由 safeCall 全局处理）。
     * - 传 onError：错误文案交给调用方（如放进 dialogErr 在弹窗内展示）。
     * - successMessage 非空时成功后弹成功提示。
     */
    protected fun launchAction(
        onError: ((String) -> Unit)? = null,
        successMessage: String? = null,
        block: suspend () -> Unit,
    ): Job = viewModelScope.launch {
        when (val r = safeCall(block)) {
            is ApiResult.Success -> if (successMessage != null) toast(successMessage, NoticeKind.Success)
            is ApiResult.Failure -> when {
                r.isUnauthorized -> Unit
                onError != null -> onError(r.message)
                else -> toast(r.message, NoticeKind.Error)
            }
        }
    }
}
