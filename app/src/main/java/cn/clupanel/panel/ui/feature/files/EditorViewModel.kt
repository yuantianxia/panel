package cn.clupanel.panel.ui.feature.files

import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.FileRepo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class EditorUiState(
    val loading: Boolean = true,
    val loaded: Boolean = false,
    val error: String? = null,
    val tooBig: Boolean = false,
    val preview: String = "",
    val content: String = "",
    val dirty: Boolean = false,
    val saving: Boolean = false,
    val confirmDiscard: Boolean = false,
)

class EditorViewModel(
    private val server: ServerInfo,
    private val path: String,
    private val repo: FileRepo = FileRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(EditorUiState())
    val ui: StateFlow<EditorUiState> = _ui.asStateFlow()

    init {
        load()
    }

    fun load() {
        _ui.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.read(server, path) }) {
                is ApiResult.Success -> {
                    val text = r.value
                    if (text.length > MAX_EDITABLE_CHARS) {
                        _ui.update {
                            it.copy(
                                loading = false,
                                loaded = false,
                                tooBig = true,
                                preview = text.take(PREVIEW_CHARS),
                                dirty = false,
                                content = "",
                                error = null,
                            )
                        }
                    } else {
                        savedSnapshot = text
                        _ui.update {
                            it.copy(
                                loading = false,
                                loaded = true,
                                tooBig = false,
                                preview = "",
                                content = text,
                                dirty = false,
                                error = null,
                            )
                        }
                    }
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(
                            loading = false,
                            loaded = false,
                            error = if (r.isUnauthorized) "登录状态已过期" else r.message,
                        )
                    }
                }
            }
        }
    }

    fun onContentChange(value: String) {
        if (_ui.value.tooBig || !_ui.value.loaded) return
        _ui.update { it.copy(content = value, dirty = value != savedSnapshot) }
    }

    private var savedSnapshot: String = ""

    fun save() {
        val st = _ui.value
        if (st.saving || st.tooBig || !st.loaded) return
        _ui.update { it.copy(saving = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.save(server, path, _ui.value.content) }) {
                is ApiResult.Success -> {
                    savedSnapshot = _ui.value.content
                    _ui.update { it.copy(saving = false, dirty = false) }
                    toast("已保存", NoticeKind.Success)
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(saving = false) }
                    if (!r.isUnauthorized) toast("保存失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    fun tryClose(onBack: () -> Unit) {
        val st = _ui.value
        if (st.saving) {
            toast("正在保存，请稍候", NoticeKind.Info)
            return
        }
        if (st.dirty && st.loaded) {
            _ui.update { it.copy(confirmDiscard = true) }
        } else {
            onBack()
        }
    }

    fun discardAndClose(onBack: () -> Unit) {
        _ui.update { it.copy(confirmDiscard = false, dirty = false) }
        onBack()
    }

    fun dismissDiscard() = _ui.update { it.copy(confirmDiscard = false) }

    companion object {
        const val MAX_EDITABLE_CHARS = 2_000_000
        private const val PREVIEW_CHARS = 50_000
    }
}
