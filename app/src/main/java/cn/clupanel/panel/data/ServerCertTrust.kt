package cn.clupanel.panel.data

import java.net.Inet6Address
import java.net.InetAddress
import java.security.KeyStore
import java.security.MessageDigest
import java.security.cert.CertPathValidator
import java.security.cert.Certificate
import java.security.cert.CertificateFactory
import java.security.cert.PKIXParameters
import java.security.cert.TrustAnchor
import java.security.cert.X509Certificate
import java.util.Base64
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

/** 面板证书信任：自签/私有 CA 走 TOFU 指纹；公网受信 CA + 匹配 SAN 的换证允许自动续信。 */
internal object ServerCertTrust {
    private const val EKU_SERVER_AUTH = "1.3.6.1.5.5.7.3.1"
    private const val EKU_ANY_USAGE = "2.5.29.37.0"

    fun spkiSha256(cert: X509Certificate): String =
        Base64.getEncoder().encodeToString(MessageDigest.getInstance("SHA-256").digest(cert.publicKey.encoded))

    fun systemTrustsForHost(chain: Array<X509Certificate>, host: String, at: java.util.Date? = null): Boolean {
        val leaf = chain.firstOrNull() ?: return false
        if (!matchesHost(leaf, host) || !allowsServerAuth(leaf)) return false
        return runCatching { validateSystemChain(chain, at) }.isSuccess
    }

    private fun validateSystemChain(chain: Array<X509Certificate>, at: java.util.Date?) {
        val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
        tmf.init(null as KeyStore?)
        val anchors = HashSet<TrustAnchor>()
        val anchorCerts = HashSet<X509Certificate>()
        for (tm in tmf.trustManagers) {
            if (tm is X509TrustManager) {
                for (c in tm.acceptedIssuers) {
                    anchors.add(TrustAnchor(c, null))
                    anchorCerts.add(c)
                }
            }
        }
        val pathCerts = ArrayList<Certificate>()
        for (c in chain) if (c !in anchorCerts) pathCerts.add(c)
        if (pathCerts.isEmpty()) throw java.security.cert.CertificateException("证书链不含终端证书")
        val certPath = CertificateFactory.getInstance("X.509").generateCertPath(pathCerts)
        val params = PKIXParameters(anchors)
        if (at != null) params.date = at
        params.isRevocationEnabled = false
        CertPathValidator.getInstance("PKIX").validate(certPath, params)
    }

    private fun allowsServerAuth(leaf: X509Certificate): Boolean {
        val eku = leaf.extendedKeyUsage
        if (eku != null && eku.isNotEmpty() && EKU_SERVER_AUTH !in eku && EKU_ANY_USAGE !in eku) return false
        val ku = leaf.keyUsage
        if (ku != null && ku.isNotEmpty()) {
            val digitalSig = ku.getOrElse(0) { false }
            val nonRepudiation = ku.getOrElse(1) { false }
            val keyEncipherment = ku.getOrElse(2) { false }
            if (!digitalSig && !nonRepudiation && !keyEncipherment) return false
        }
        return true
    }

    fun matchesHost(cert: X509Certificate, rawHost: String): Boolean {
        val host = normalizeHost(rawHost)
        if (host.isEmpty()) return false
        val targetIp = parseIpLiteral(host)
        val sans = runCatching { cert.subjectAlternativeNames }.getOrNull() ?: return false
        for (san in sans) {
            if (san.size < 2) continue
            val type = (san[0] as? Number)?.toInt() ?: continue
            when (type) {
                7 -> {
                    if (targetIp == null) continue
                    val ip = when (val v = san[1]) {
                        is String -> parseIpLiteral(v)
                        is ByteArray -> runCatching { InetAddress.getByAddress(v) }.getOrNull()
                        else -> null
                    }
                    if (ip != null && ip.address.contentEquals(targetIp.address)) return true
                }
                2 -> {
                    if (targetIp != null) continue
                    val dns = (san[1] as? String)?.lowercase()?.trimEnd('.') ?: continue
                    if (dnsMatches(dns, host.lowercase())) return true
                }
            }
        }
        return false
    }

    private fun normalizeHost(raw: String): String {
        val s = raw.trim().removePrefix("https://").removePrefix("http://").substringBefore('/').trimEnd('.')
        if (s.startsWith("[")) return s.substringAfter('[').substringBefore(']')
        return if (s.count { it == ':' } <= 1) s.substringBefore(':') else s
    }

    private fun dnsMatches(san: String, host: String): Boolean {
        if (san == host) return true
        if (!san.startsWith("*.")) return false
        val suffix = san.removePrefix("*.")
        if (suffix.split('.').size < 2) return false
        val hostLabels = host.split('.')
        return hostLabels.size == suffix.split('.').size + 1 && host.endsWith(".$suffix")
    }

    private fun parseIpLiteral(value: String): InetAddress? {
        val s = value.trim().removeSurrounding("[", "]").substringBefore('%')
        if (s.contains(':')) {
            if (!s.matches(Regex("[0-9A-Fa-f:.]+"))) return null
            return runCatching { InetAddress.getByName(s) }.getOrNull()?.takeIf { it is Inet6Address || s.contains(':') }
        }
        if (!s.matches(Regex("\\d{1,3}(\\.\\d{1,3}){3}"))) return null
        val parts = s.split('.').map { it.toIntOrNull() ?: return null }
        if (parts.any { it !in 0..255 }) return null
        return runCatching { InetAddress.getByName(s) }.getOrNull()
    }
}
