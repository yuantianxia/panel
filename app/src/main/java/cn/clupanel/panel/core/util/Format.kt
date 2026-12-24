package cn.clupanel.panel.core.util

import java.net.ConnectException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import java.security.cert.CertificateException
import java.time.Duration
import java.time.Instant
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import javax.net.ssl.SSLException
import kotlin.math.abs

/** 固定 Locale.US：防止德语/土耳其语等逗号小数点区域把 1.2MB 显示成 1,2MB。 */
private val US = Locale.US

fun humanSize(bytes: Long): String {
    if (bytes < 0) return "-"
    if (bytes < 1024) return "${bytes}B"
    val units = arrayOf("KB", "MB", "GB", "TB", "PB")
    var v = bytes.toDouble() / 1024.0
    var i = 0
    while (v >= 1024 && i < units.lastIndex) {
        v /= 1024.0
        i++
    }
    return String.format(US, "%.1f%s", v, units[i])
}

fun humanRate(bps: Long): String = humanSize(bps) + "/s"

fun pct(v: Double): String = String.format(US, "%.1f%%", v)

fun fmtInt(v: Long): String = String.format(US, "%,d", v)

fun fmtUptime(seconds: Long): String {
    if (seconds <= 0) return "-"
    val d = seconds / 86400
    val h = (seconds % 86400) / 3600
    val m = (seconds % 3600) / 60
    return when {
        d > 0 -> "${d}天${h}小时"
        h > 0 -> "${h}小时${m}分"
        else -> "${maxOf(1, m)}分钟"
    }
}

/** 将 ISO-8601 或后端常见时间字符串压缩为 "MM-dd HH:mm"，解析失败截断原串。 */
fun fmtTime(raw: String?, pattern: String = "MM-dd HH:mm"): String {
    val s = raw?.trim().orEmpty()
    if (s.isEmpty()) return "-"
    val fmts = listOf(
        "yyyy-MM-dd HH:mm:ss",
        "yyyy-MM-dd'T'HH:mm:ss",
    )
    for (p in fmts) {
        runCatching {
            val ldt = LocalDateTime.parse(s.take(19), DateTimeFormatter.ofPattern(p))
            return ldt.format(DateTimeFormatter.ofPattern(pattern))
        }
    }
    runCatching {
        val inst = Instant.parse(s)
        return DateTimeFormatter.ofPattern(pattern).withZone(ZoneId.systemDefault()).format(inst)
    }
    return s.take(16).replace('T', ' ')
}

private val NODE_TIME_FORMATS = listOf(
    DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss"),
    DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm:ss"),
)

/**
 * 节点是否在线：5 分钟内有上报视为在线（容忍最多 1 分钟时钟未来偏移；修复旧版 `.abs()` 把远古时间戳也判在线的边界）。
 */
fun isNodeOnline(lastSeen: String?, nowMs: Long = System.currentTimeMillis()): Boolean {
    val s = lastSeen?.trim().orEmpty()
    if (s.isEmpty()) return false
    val epochMs: Long? = runCatching { Instant.parse(s).toEpochMilli() }.getOrNull() ?: run {
        val zone = ZoneId.systemDefault()
        for (f in NODE_TIME_FORMATS) {
            val v = runCatching { LocalDateTime.parse(s.take(19), f).atZone(zone).toInstant().toEpochMilli() }.getOrNull()
            if (v != null) return@run v
        }
        null
    }
    val ts = epochMs ?: return false
    val diffMs = nowMs - ts
    return diffMs in -60_000L..300_000L
}

/** 后端返回字符串状态（任务 last_status 等）→ 语义色档位。 */
enum class StatusLevel { Success, Running, Failed, Neutral }

fun taskStatusLevel(status: String?): StatusLevel = when (status?.lowercase().orEmpty()) {
    "success", "ok", "active" -> StatusLevel.Success
    "running", "pending" -> StatusLevel.Running
    "failed", "error", "fail", "dead" -> StatusLevel.Failed
    else -> StatusLevel.Neutral
}

/** 把底层异常翻译为对用户可读的中文提示（网络超时/断网/TOFU 指纹异常给出明确指引）。 */
fun friendlyError(t: Throwable): String {
    val raw = t.message.orEmpty()
    if (raw.contains("TOFU_PIN_MISMATCH") || (t is CertificateException && raw.contains("指纹"))) {
        return "服务器证书指纹与首次记录不一致，可能存在中间人风险；若确认服务器已换证书，请在服务器管理中重置信任"
    }
    return when (t) {
        is SocketTimeoutException -> "请求超时：操作可能已在服务器后台执行，请稍后刷新状态确认"
        is UnknownHostException -> "无法解析服务器地址，请检查域名或网络连接"
        is ConnectException -> "无法连接服务器，请检查面板地址、端口与服务状态"
        is SSLException -> "TLS 握手失败：${raw.ifBlank { "请检查证书或协议（http/https）" }}"
        else -> raw.ifBlank { t.javaClass.simpleName.ifBlank { "未知错误" } }
    }
}

fun shortHost(host: String): String = host.removePrefix("https://").removePrefix("http://").trimEnd('/')

fun uptimeText(seconds: Long): String = fmtUptime(seconds)

fun absDurationText(ms: Long): String {
    val sec = abs(ms) / 1000
    return fmtUptime(sec)
}
