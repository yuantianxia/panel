package cn.clupanel.panel.core

import cn.clupanel.panel.core.update.compareVersions
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class AppUpdaterTest {
    @Test
    fun semanticVersionSegmentsCompareNumerically() {
        assertTrue(compareVersions("1.10.0", "1.9.9") > 0)
        assertEquals(0, compareVersions("v1.5.8", "1.5.8"))
        assertEquals(0, compareVersions("1.5", "1.5.0"))
        assertTrue(compareVersions("1.5.8", "1.5.9") < 0)
    }
}
