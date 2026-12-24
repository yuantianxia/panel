package cn.clupanel.panel.core

import cn.clupanel.panel.core.util.fmtTime
import cn.clupanel.panel.core.util.fmtUptime
import cn.clupanel.panel.core.util.friendlyError
import cn.clupanel.panel.core.util.humanRate
import cn.clupanel.panel.core.util.humanSize
import cn.clupanel.panel.core.util.isNodeOnline
import cn.clupanel.panel.core.util.pct
import cn.clupanel.panel.core.util.taskStatusLevel
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.net.SocketTimeoutException
import java.util.Locale

class FormatTest {
    @Test
    fun decimalFormatIgnoresCommaLocale() {
        val old = Locale.getDefault()
        try {
            Locale.setDefault(Locale.GERMANY)
            assertEquals("1.5MB", humanSize(1536L * 1024L))
            assertEquals("2.0KB/s", humanRate(2048))
            assertEquals("12.5%", pct(12.5))
        } finally {
            Locale.setDefault(old)
        }
    }

    @Test
    fun humanSizeBoundaries() {
        assertEquals("0B", humanSize(0))
        assertEquals("1023B", humanSize(1023))
        assertEquals("1.0KB", humanSize(1024))
        assertEquals("-", humanSize(-1))
    }

    @Test
    fun nodeOnlineWindowIsFiveMinutesWithBoundedClockSkew() {
        val now = 1_700_000_000_000L
        val iso = java.time.Instant.ofEpochMilli(now - 120_000L).toString()
        assertTrue(isNodeOnline(iso, now))
        assertFalse(isNodeOnline(java.time.Instant.ofEpochMilli(now - 301_000L).toString(), now))
        assertTrue(isNodeOnline(java.time.Instant.ofEpochMilli(now + 30_000L).toString(), now))
        // 客户端时钟快 10 分钟不应把刚上报判为过期，但未来偏移超过 1 分钟视为异常
        assertFalse(isNodeOnline(java.time.Instant.ofEpochMilli(now + 600_000L).toString(), now))
        assertFalse(isNodeOnline("", now))
        assertFalse(isNodeOnline("garbage", now))
    }

    @Test
    fun friendlyErrorsMapTimeoutsAndTofu() {
        assertTrue(friendlyError(SocketTimeoutException("timeout")).contains("超时"))
        assertTrue(friendlyError(Exception("TOFU_PIN_MISMATCH: ...")).contains("指纹"))
        assertEquals("自定义失败", friendlyError(IllegalStateException("自定义失败")))
    }

    @Test
    fun miscFormatters() {
        assertEquals("1天1小时", fmtUptime(90000))
        assertEquals("-", fmtTime(""))
        assertEquals("01-02 03:04", fmtTime("2026-01-02T03:04:05+08:00"))
        assertEquals(cn.clupanel.panel.core.util.StatusLevel.Success, taskStatusLevel("success"))
        assertEquals(cn.clupanel.panel.core.util.StatusLevel.Failed, taskStatusLevel("failed"))
    }
}
