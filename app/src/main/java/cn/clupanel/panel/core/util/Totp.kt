package cn.clupanel.panel.core.util

import java.io.ByteArrayOutputStream
import java.security.MessageDigest
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/** RFC 6238 TOTP（HmacSHA1 / 6 位 / 30s）。纯 JVM 实现，便于标准向量单测。 */
object Totp {
    private val ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"

    fun cleanSecret(secret: String): String = secret.trim().replace(" ", "").replace("-", "").uppercase()

    fun decodeBase32(secret: String): ByteArray? {
        val s = cleanSecret(secret).trimEnd('=')
        if (s.isEmpty()) return null
        val out = ByteArrayOutputStream()
        var buffer = 0
        var bitsLeft = 0
        for (c in s) {
            val v = ALPHABET.indexOf(c)
            if (v < 0) return null
            buffer = (buffer shl 5) or v
            bitsLeft += 5
            if (bitsLeft >= 8) {
                bitsLeft -= 8
                out.write((buffer shr bitsLeft) and 0xFF)
            }
        }
        return out.toByteArray().takeIf { it.isNotEmpty() }
    }

    /** 返回 6 位动态码；密钥无效返回 null（UI 自行展示占位符，绝不崩）。 */
    fun code(secretBase32: String, timeSec: Long = System.currentTimeMillis() / 1000): String? {
        return try {
            val key = decodeBase32(secretBase32) ?: return null
            val counter = Math.floorDiv(timeSec, 30L)
            val buf = ByteArray(8)
            for (k in 0 until 8) buf[k] = (counter shr ((7 - k) * 8)).toByte()
            val mac = Mac.getInstance("HmacSHA1")
            mac.init(SecretKeySpec(key, "HmacSHA1"))
            val digest = mac.doFinal(buf)
            val offset = digest[digest.size - 1].toInt() and 0x0F
            val binary = ((digest[offset].toInt() and 0x7F) shl 24) or
                ((digest[offset + 1].toInt() and 0xFF) shl 16) or
                ((digest[offset + 2].toInt() and 0xFF) shl 8) or
                (digest[offset + 3].toInt() and 0xFF)
            (binary % 1_000_000).toString().padStart(6, '0')
        } catch (_: Exception) {
            null
        }
    }

    fun remainingSeconds(nowMs: Long = System.currentTimeMillis()): Int =
        (30 - (nowMs / 1000 % 30)).toInt().coerceIn(1, 30)

    /** 常量时间摘要工具（预留测试与校验扩展）。 */
    fun sha1(input: ByteArray): ByteArray = MessageDigest.getInstance("SHA-1").digest(input)
}
