package cn.clupanel.panel.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.ByteArrayInputStream
import java.math.BigInteger
import java.security.KeyPairGenerator
import java.security.PublicKey
import java.security.cert.CertificateException
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.time.Instant
import java.util.Date
import javax.security.auth.x500.X500Principal

class ServerCertTrustTest {
    private val keyPair = KeyPairGenerator.getInstance("RSA").apply { initialize(2048) }.generateKeyPair()

    @Test
    fun firstSightPinsAndSamePinDoesNotInvokeRollover() {
        var stored: String? = null
        var rolloverCalls = 0
        val tm = TofuTrustManager(
            expectedHost = "45.138.70.82",
            pinProvider = { stored },
            pinSetter = { stored = it },
            systemRolloverAllowed = { _, _ -> rolloverCalls++; true },
        )
        val chain = arrayOf(cert(sans = listOf(listOf(7, "45.138.70.82"))))
        tm.checkServerTrusted(chain, "RSA")
        val pinned = stored
        assertEquals(ServerCertTrust.spkiSha256(chain[0]), pinned)
        tm.checkServerTrusted(chain, "RSA")
        assertEquals(0, rolloverCalls)
        assertEquals(pinned, stored)
    }

    @Test
    fun publicCaRolloverAutoUpdatesPinForMatchingHost() {
        var stored: String? = "old-pin"
        val pins = mutableListOf<String>()
        val tm = TofuTrustManager(
            expectedHost = "45.138.70.82",
            pinProvider = { stored },
            pinSetter = { stored = it; pins.add(it) },
            systemRolloverAllowed = { _, host -> host == "45.138.70.82" },
        )
        val renewed = arrayOf(cert(sans = listOf(listOf(7, "45.138.70.82"))))
        tm.checkServerTrusted(renewed, "RSA")
        assertEquals(1, pins.size)
        assertEquals(pins.single(), stored)
    }

    @Test
    fun untrustedOrSelfSignedRolloverStillRejected() {
        var stored: String? = "old-pin"
        val tm = TofuTrustManager(
            expectedHost = "45.138.70.82",
            pinProvider = { stored },
            pinSetter = { stored = it },
            systemRolloverAllowed = { _, _ -> false },
        )
        val err = assertThrows(CertificateException::class.java) {
            tm.checkServerTrusted(arrayOf(cert(sans = listOf(listOf(7, "45.138.70.82")))), "RSA")
        }
        assertTrue(err.message.orEmpty().contains("TOFU_PIN_MISMATCH"))
        assertEquals("old-pin", stored)
    }

    @Test
    fun sanMatchingCoversIpv4Ipv6DnsAndWildcards() {
        val ipCert = cert(sans = listOf(listOf(7, "45.138.70.82"), listOf(7, "2001:db8::1"), listOf(7, "::1"), listOf(2, "45.138.70.82")))
        assertTrue(ServerCertTrust.matchesHost(ipCert, "45.138.70.82"))
        assertTrue(ServerCertTrust.matchesHost(ipCert, "https://45.138.70.82:27958"))
        assertTrue(ServerCertTrust.matchesHost(ipCert, "::1"))
        assertTrue(ServerCertTrust.matchesHost(ipCert, "2001:db8::1"))
        assertTrue(ServerCertTrust.matchesHost(ipCert, "[2001:db8::1]:27958"))
        assertFalse("IP 地址不能匹配 DNS SAN", ServerCertTrust.matchesHost(ipCert, "45.138.70.83"))

        val dnsCert = cert(sans = listOf(listOf(2, "panel.Example.com"), listOf(2, "*.example.com")))
        assertTrue(ServerCertTrust.matchesHost(dnsCert, "PANEL.example.com"))
        assertTrue(ServerCertTrust.matchesHost(dnsCert, "a.example.com"))
        assertFalse(ServerCertTrust.matchesHost(dnsCert, "deep.a.example.com"))
        assertFalse(ServerCertTrust.matchesHost(dnsCert, "example.com"))
        assertFalse(ServerCertTrust.matchesHost(dnsCert, "evilpanel.other.com"))
    }

    @Test
    fun realLetsEncryptIpChainPassesSystemTrustAndSanAtIssueWindow() {
        val pemFiles = listOf("1.pem", "2.pem", "3.pem")
        val chain = pemFiles.map { name ->
            val pem = checkNotNull(javaClass.getResourceAsStream("/le-ip-chain/$name")) { name }.use { it.readBytes() }
            CertificateFactory.getInstance("X.509").generateCertificate(ByteArrayInputStream(pem)) as X509Certificate
        }.toTypedArray()
        val at = Date.from(Instant.parse("2026-12-30T00:00:00Z"))
        assertTrue(ServerCertTrust.systemTrustsForHost(chain, "45.138.70.82", at))
        assertFalse(ServerCertTrust.systemTrustsForHost(chain, "45.138.70.99", at))
        assertFalse(ServerCertTrust.systemTrustsForHost(chain, "45.138.70.82", Date.from(Instant.parse("2027-01-05T00:00:00Z"))))
    }

    private fun cert(sans: List<List<Any>>): X509Certificate = FakeCert(keyPair.public, sans)

    private class FakeCert(
        private val pub: PublicKey,
        private val sans: List<List<Any>>,
    ) : X509Certificate() {
        override fun getVersion(): Int = 3
        override fun getSerialNumber(): BigInteger = BigInteger.ONE
        override fun getIssuerDN(): X500Principal = X500Principal("CN=test")
        override fun getSubjectDN(): X500Principal = X500Principal("CN=test")
        override fun getNotBefore(): Date = Date(0)
        override fun getNotAfter(): Date = Date(4102444800000L)
        override fun getTBSCertificate(): ByteArray = byteArrayOf(1)
        override fun getSignature(): ByteArray = byteArrayOf(1)
        override fun getSigAlgName(): String = "SHA256withRSA"
        override fun getSigAlgOID(): String = "1.2.840.113549.1.1.11"
        override fun getSigAlgParams(): ByteArray? = null
        override fun getIssuerUniqueID(): BooleanArray? = null
        override fun getSubjectUniqueID(): BooleanArray? = null
        override fun getKeyUsage(): BooleanArray = booleanArrayOf(true, false, true)
        override fun getBasicConstraints(): Int = -1
        override fun getSubjectAlternativeNames(): MutableCollection<List<*>> =
            sans.mapTo(mutableListOf()) { it.toMutableList() }
        override fun getEncoded(): ByteArray = byteArrayOf(1, 2, 3)
        override fun verify(key: PublicKey?) {}
        override fun verify(key: PublicKey?, sigProvider: String?) {}
        override fun checkValidity() {}
        override fun checkValidity(date: Date?) {}
        override fun getPublicKey(): PublicKey = pub
        override fun hasUnsupportedCriticalExtension(): Boolean = false
        override fun getCriticalExtensionOIDs(): MutableSet<String> = mutableSetOf()
        override fun getNonCriticalExtensionOIDs(): MutableSet<String> = mutableSetOf()
        override fun getExtensionValue(oid: String?): ByteArray? = null
        override fun toString(): String = "FakeCert"
    }
}
