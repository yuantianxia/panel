package cn.clupanel.panel.ui.feature.security

import android.content.Context
import android.net.Uri
import androidx.lifecycle.viewModelScope
import cn.clupanel.panel.core.mvvm.ApiResult
import cn.clupanel.panel.core.mvvm.BaseViewModel
import cn.clupanel.panel.core.mvvm.NoticeKind
import cn.clupanel.panel.data.CertInfo
import cn.clupanel.panel.data.ServerInfo
import cn.clupanel.panel.data.repo.SecurityRepo
import java.net.SocketTimeoutException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

enum class PemTarget { CERT, KEY }

data class CertsUiState(
    val certs: List<CertInfo> = emptyList(),
    val loading: Boolean = true,
    val hasLoaded: Boolean = false,
    val refreshing: Boolean = false,
    val busy: Boolean = false,
    val error: String? = null,
    val resultBanner: String? = null,
    val issueOpen: Boolean = false,
    val issueDomains: String = "",
    val issueEmail: String = "",
    val issueError: String? = null,
    val uploadOpen: Boolean = false,
    val upCertPem: String = "",
    val upKeyPem: String = "",
    val uploadError: String? = null,
    val importingPem: Boolean = false,
)

class CertsViewModel(
    private val server: ServerInfo,
    private val repo: SecurityRepo = SecurityRepo(),
) : BaseViewModel() {

    private val _ui = MutableStateFlow(CertsUiState())
    val ui: StateFlow<CertsUiState> = _ui.asStateFlow()

    init {
        load()
    }

    fun refresh() = load(pull = true)

    fun load(pull: Boolean = false) {
        _ui.update {
            it.copy(
                loading = !pull && !it.hasLoaded,
                refreshing = pull,
                error = if (pull || !it.hasLoaded) null else it.error,
            )
        }
        viewModelScope.launch {
            when (val r = safeCall { repo.certs(server) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            certs = r.value,
                            loading = false,
                            hasLoaded = true,
                            refreshing = false,
                            error = null,
                        )
                    }
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(
                            loading = false,
                            hasLoaded = true,
                            refreshing = false,
                            error = if (r.isUnauthorized) it.error else r.message,
                        )
                    }
                }
            }
        }
    }

    fun dismissResultBanner() = _ui.update { it.copy(resultBanner = null) }

    // ---- 申请证书 ----

    fun openIssue() = _ui.update { it.copy(issueOpen = true, issueError = null) }

    fun dismissIssue() {
        if (_ui.value.busy) return
        _ui.update { it.copy(issueOpen = false, issueError = null) }
    }

    fun updateIssueDomains(v: String) = _ui.update { it.copy(issueDomains = v, issueError = null) }
    fun updateIssueEmail(v: String) = _ui.update { it.copy(issueEmail = v, issueError = null) }

    fun submitIssue() {
        if (_ui.value.busy) return
        val domains = parseDomainList(_ui.value.issueDomains)
        val domainErr = domainListError(domains)
        if (domainErr != null) {
            _ui.update { it.copy(issueError = domainErr) }
            return
        }
        val emailErr = emailError(_ui.value.issueEmail)
        if (emailErr != null) {
            _ui.update { it.copy(issueError = emailErr) }
            return
        }
        val email = _ui.value.issueEmail.trim()
        _ui.update { it.copy(busy = true, issueError = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.certIssue(server, domains, email) }) {
                is ApiResult.Success -> {
                    val map = r.value
                    val summary = buildString {
                        append("证书申请成功")
                        val d = map["domain"]?.takeIf { it.isNotBlank() } ?: domains.joinToString(", ")
                        append("：").append(d).append('\n')
                        append("证书目录：").append(map["dir"]?.takeIf { it.isNotBlank() } ?: "-")
                    }
                    _ui.update {
                        it.copy(
                            busy = false,
                            issueOpen = false,
                            issueDomains = "",
                            issueEmail = "",
                            issueError = null,
                            resultBanner = summary,
                        )
                    }
                    toast("证书申请成功", NoticeKind.Success)
                    load()
                }
                is ApiResult.Failure -> {
                    val timeoutHint = r.cause is SocketTimeoutException || r.message.contains("超时")
                    val msg = if (timeoutHint) "申请超时：证书可能已在后台继续签发，请稍后刷新证书列表确认结果" else r.message
                    _ui.update {
                        it.copy(
                            busy = false,
                            issueError = if (r.isUnauthorized) it.issueError else msg,
                            resultBanner = if (!r.isUnauthorized && timeoutHint) msg else it.resultBanner,
                        )
                    }
                    if (timeoutHint) load()
                }
            }
        }
    }

    // ---- 上传 PEM 证书 ----

    fun openUpload() = _ui.update { it.copy(uploadOpen = true, uploadError = null) }

    fun dismissUpload() {
        if (_ui.value.busy) return
        _ui.update { it.copy(uploadOpen = false, uploadError = null) }
    }

    fun setUpCertPem(v: String) = _ui.update { it.copy(upCertPem = v, uploadError = null) }
    fun setUpKeyPem(v: String) = _ui.update { it.copy(upKeyPem = v, uploadError = null) }

    fun importPemFile(context: Context, uri: Uri, target: PemTarget) {
        val appCtx = context.applicationContext
        if (_ui.value.importingPem) return
        _ui.update { it.copy(importingPem = true, uploadError = null) }
        viewModelScope.launch {
            try {
                val text = withContext(Dispatchers.IO) {
                    val stream = appCtx.contentResolver.openInputStream(uri)
                        ?: throw IllegalStateException("无法打开所选文件")
                    stream.use { ins -> ins.bufferedReader(Charsets.UTF_8).readText() }
                }
                if (text.length > 2_000_000) throw IllegalStateException("所选文件过大，非有效 PEM 文本")
                if (target == PemTarget.CERT) setUpCertPem(text) else setUpKeyPem(text)
                toast("已读取${if (target == PemTarget.CERT) "证书" else "私钥"}文件", NoticeKind.Success)
            } catch (e: Exception) {
                toast("读取 PEM 文件失败：${e.message ?: "未知错误"}", NoticeKind.Error)
            } finally {
                _ui.update { it.copy(importingPem = false) }
            }
        }
    }

    fun submitUpload() {
        if (_ui.value.busy) return
        val cert = _ui.value.upCertPem.trim()
        val key = _ui.value.upKeyPem.trim()
        val err = when {
            cert.isEmpty() || key.isEmpty() -> "证书 PEM 与私钥 PEM 均不能为空"
            !cert.contains("-----BEGIN") || !key.contains("-----BEGIN") -> "PEM 内容需以 -----BEGIN ... 块格式开头（请检查是否粘贴完整）"
            else -> null
        }
        if (err != null) {
            _ui.update { it.copy(uploadError = err) }
            return
        }
        _ui.update { it.copy(busy = true, uploadError = null) }
        viewModelScope.launch {
            when (val r = safeCall { repo.certUpload(server, cert, key) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            busy = false,
                            uploadOpen = false,
                            upCertPem = "",
                            upKeyPem = "",
                            uploadError = null,
                        )
                    }
                    toast("证书已上传", NoticeKind.Success)
                    load()
                }
                is ApiResult.Failure -> {
                    _ui.update {
                        it.copy(uploadError = if (r.isUnauthorized) it.uploadError else r.message)
                    }
                }
            }
        }
    }

    // ---- 续期 / 删除 ----

    fun renew(domain: String, onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.certRenew(server, domain) }) {
                is ApiResult.Success -> {
                    _ui.update {
                        it.copy(
                            busy = false,
                            resultBanner = "续期成功：${r.value.domain.ifBlank { domain }}\n证书目录：${r.value.dir.ifBlank { "-" }}",
                        )
                    }
                    toast("证书续期成功", NoticeKind.Success)
                    onSuccess()
                    load()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false) }
                    if (!r.isUnauthorized) toast("续期失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }

    fun delete(domain: String, onSuccess: () -> Unit) {
        if (_ui.value.busy) return
        _ui.update { it.copy(busy = true) }
        viewModelScope.launch {
            when (val r = safeCall { repo.certDelete(server, domain) }) {
                is ApiResult.Success -> {
                    _ui.update { it.copy(busy = false) }
                    toast("证书已删除", NoticeKind.Success)
                    onSuccess()
                    load()
                }
                is ApiResult.Failure -> {
                    _ui.update { it.copy(busy = false) }
                    if (!r.isUnauthorized) toast("删除失败：${r.message}", NoticeKind.Error)
                }
            }
        }
    }
}

private val DOMAIN_RE = Regex("""^(?:\*\.)?(?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z0-9]{2,63}$""")

private fun parseDomainList(raw: String): List<String> =
    raw.replace('，', ',').split(',').map { it.trim() }.filter { it.isNotEmpty() }

private fun domainListError(domains: List<String>): String? {
    if (domains.isEmpty()) return "请填写至少一个域名"
    for (d in domains) {
        if (!DOMAIN_RE.matches(d)) return "域名格式不正确：$d"
    }
    return null
}

private fun emailError(raw: String): String? {
    val e = raw.trim()
    return when {
        e.isEmpty() -> "请填写邮箱"
        '@' !in e || e.startsWith('@') || e.endsWith('@') || e.any { it.isWhitespace() } -> "邮箱格式不正确（需包含有效 @ 地址）"
        else -> null
    }
}
