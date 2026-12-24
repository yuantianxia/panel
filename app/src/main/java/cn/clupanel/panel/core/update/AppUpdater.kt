package cn.clupanel.panel.core.update

import android.content.Context
import android.content.Intent
import androidx.core.content.FileProvider
import cn.clupanel.panel.BuildConfig
import cn.clupanel.panel.data.Http
import cn.clupanel.panel.data.UpdateInfo
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.decodeFromString
import java.io.File
import java.io.InputStream
import java.security.MessageDigest
import java.util.concurrent.TimeUnit

/** 版本比较：a > b 返回 1，a < b 返回 -1，相等返回 0（按数值段比较，1.10.0 > 1.9.9）。 */
fun compareVersions(a: String, b: String): Int {
    val cleanA = a.trim().removePrefix("v").substringBefore('-').substringBefore('+')
    val cleanB = b.trim().removePrefix("v").substringBefore('-').substringBefore('+')
    val pa = cleanA.split('.').map { it.toIntOrNull() ?: 0 }
    val pb = cleanB.split('.').map { it.toIntOrNull() ?: 0 }
    for (i in 0 until maxOf(pa.size, pb.size)) {
        val x = pa.getOrElse(i) { 0 }
        val y = pb.getOrElse(i) { 0 }
        if (x != y) return if (x > y) 1 else -1
    }
    return 0
}

fun sha256Of(input: InputStream): String {
    val md = MessageDigest.getInstance("SHA-256")
    val buf = ByteArray(8192)
    var n: Int
    while (input.read(buf).also { n = it } > 0) md.update(buf, 0, n)
    return md.digest().joinToString("") { "%02x".format(it) }
}

@Serializable
private data class RemoteVer(val latest_version: String = "", val release_notes: String = "", val sha256: String = "")

/** 免登录更新检查（CNB 公开源），无需面板会话。 */
object AppUpdater {
    private const val REPO_RAW_BASE = "https://cnb.cool/hanyuxin/panel/-/raw"
    private const val REPO_ASSET_BASE = "https://cnb.cool/hanyuxin/panel/-/releases/download/app-release"

    internal val updateHttp: okhttp3.OkHttpClient by lazy {
        okhttp3.OkHttpClient.Builder()
            .connectTimeout(30, TimeUnit.SECONDS)
            .readTimeout(180, TimeUnit.SECONDS)
            .followRedirects(true)
            .build()
    }

    suspend fun checkPublic(): UpdateInfo = withContext(Dispatchers.IO) {
        val cur = BuildConfig.VERSION_NAME
        val sources = listOf(
            "$REPO_ASSET_BASE/VERSION.json",
            "$REPO_RAW_BASE/app-release/VERSION.json",
            "$REPO_RAW_BASE/azapp/VERSION.json",
        )
        for (url in sources) {
            try {
                val body = updateHttp.newCall(okhttp3.Request.Builder().url(url).build()).execute().use { r ->
                    if (!r.isSuccessful) throw java.io.IOException("HTTP " + r.code)
                    r.body?.string() ?: ""
                }
                val v = Http.json.decodeFromString<RemoteVer>(body)
                val latest = v.latest_version.trim().removePrefix("v")
                if (latest.isNotBlank()) {
                    return@withContext UpdateInfo(
                        has_update = compareVersions(latest, cur) > 0,
                        current = cur,
                        latest = latest,
                        apk_url = "$REPO_ASSET_BASE/clupanel-panel-$latest.apk",
                        notes = v.release_notes,
                        sha256 = v.sha256,
                    )
                }
            } catch (_: Exception) {
                // 尝试下一个源
            }
        }
        UpdateInfo(current = cur)
    }
}

/** 下载完成回调；进度 0..100。全程在 IO 线程执行。 */
suspend fun downloadAppUpdate(
    ctx: Context,
    url: String,
    expectSha: String,
    onProgress: (Int) -> Unit,
): Result<File> = withContext(Dispatchers.IO) {
    runCatching {
        val dir = ctx.getExternalFilesDir("updates") ?: ctx.cacheDir
        val f = File(dir, "clupanel-panel-update.apk")
        f.parentFile?.mkdirs()
        if (f.exists()) f.delete()
        try {
            val resp = AppUpdater.updateHttp.newCall(okhttp3.Request.Builder().url(url).build()).execute()
            resp.use { r ->
                if (!r.isSuccessful) throw java.io.IOException("下载失败 HTTP ${r.code}")
                val body = r.body ?: throw java.io.IOException("下载响应为空")
                val total = body.contentLength()
                body.byteStream().use { ins ->
                    f.outputStream().use { out ->
                        val buf = ByteArray(64 * 1024)
                        var n: Int
                        var done = 0L
                        var lastPct = -1
                        while (ins.read(buf).also { n = it } > 0) {
                            out.write(buf, 0, n)
                            done += n
                            if (total > 0) {
                                val p = ((done * 100) / total).toInt().coerceIn(0, 99)
                                if (p != lastPct) {
                                    lastPct = p
                                    onProgress(p)
                                }
                            }
                        }
                    }
                }
            }
            onProgress(100)
            if (expectSha.isNotBlank()) {
                val got = f.inputStream().use { sha256Of(it) }
                if (!got.equals(expectSha, ignoreCase = true)) {
                    f.delete()
                    throw java.io.IOException("更新包 SHA256 校验不符，已删除安装包并取消安装")
                }
            }
            f
        } catch (e: Exception) {
            throw e
        }
    }
}

fun launchApkInstaller(ctx: Context, apk: File) {
    val uri = FileProvider.getUriForFile(ctx, ctx.packageName + ".fileprovider", apk)
    ctx.startActivity(
        Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_ACTIVITY_NEW_TASK)
        },
    )
}
