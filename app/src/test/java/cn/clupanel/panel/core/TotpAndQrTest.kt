package cn.clupanel.panel.core

import cn.clupanel.panel.core.session.QrAction
import cn.clupanel.panel.core.session.resolveQrAction
import cn.clupanel.panel.core.util.Totp
import cn.clupanel.panel.data.QrData
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class TotpAndQrTest {
    private val rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

    @Test
    fun totpMatchesRfc6238VectorsModuloSixDigits() {
        // RFC 6238 Appendix B SHA1 8 位结果的后 6 位
        assertEquals("287082", Totp.code(rfcSecret, 59))
        assertEquals("081804", Totp.code(rfcSecret, 1111111109))
        assertEquals("050471", Totp.code(rfcSecret, 1111111111))
        assertEquals("005924", Totp.code(rfcSecret, 1234567890))
        assertEquals("279037", Totp.code(rfcSecret, 2000000000))
    }

    @Test
    fun totpRejectsInvalidSecretWithoutCrashing() {
        assertNull(Totp.code("!!not-base32!!"))
        assertNull(Totp.code(""))
        assertEquals(Totp.code("gez dgnbvgy3tqojqgezdgnbvgy3tqojq", 59), "287082")
    }

    @Test
    fun qrParseAndResolveAction() {
        val loginQr = QrData.parse("clupanel://login?host=https%3A%2F%2F1.2.3.4%3A8888&entrance=abc&key=k123&v2=1")
        assertEquals("https://1.2.3.4:8888", loginQr?.host)
        assertEquals("k123", loginQr?.key)
        assertEquals(QrAction.Approve("https://1.2.3.4:8888", "k123"), resolveQrAction(loginQr!!, hasExistingToken = true))
        assertEquals(QrAction.Login("https://1.2.3.4:8888", "k123"), resolveQrAction(loginQr, hasExistingToken = false))

        val bindQr = QrData.parse("clupanel://bind?host=https://5.6.7.8:8888&entrance=e&key=bk999")!!
        assertEquals("bk999", bindQr.bindKey)
        assertEquals(QrAction.BindLogin("https://5.6.7.8:8888", "bk999"), resolveQrAction(bindQr, hasExistingToken = true))

        val plainBindByUrl = QrData.parse("clupanel://login?host=https://9.9.9.9:8888&entrance=e&key=")!!
        assertEquals(QrAction.Enter("https://9.9.9.9:8888"), resolveQrAction(plainBindByUrl, hasExistingToken = true))

        val otp = QrData.parse("otpauth://totp/CluPanel:admin?secret=GEZDGNBV&issuer=CluPanel")
        assertTrue(otp?.isTotp == true)
        assertNull(QrData.parse("https://evil.example.com"))
    }
}
