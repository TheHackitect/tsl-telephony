package site.tslweb.telephony.client.core

import java.security.MessageDigest
import java.security.SecureRandom
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

object TelephonyCrypto {
    private val rng = SecureRandom()

    fun sha256Hex(bytes: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(bytes)
        return digest.joinToString("") { "%02x".format(it) }
    }

    fun hmacSha256Hex(secret: String, payload: String): String {
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(secret.toByteArray(Charsets.UTF_8), "HmacSHA256"))
        return mac.doFinal(payload.toByteArray(Charsets.UTF_8)).joinToString("") { "%02x".format(it) }
    }

    fun randomNonceHex(numBytes: Int = 16): String {
        val b = ByteArray(numBytes)
        rng.nextBytes(b)
        return b.joinToString("") { "%02x".format(it) }
    }

    /**
     * Exact match with Go server's security.ComputeGatewaySignature:
     * METHOD + "\n" + PATH + "\n" + TS + "\n" + NONCE + "\n" + SHA256(BODY)
     */
    fun computeGatewaySignature(
        secret: String,
        method: String,
        path: String,
        timestampSec: String,
        nonce: String,
        body: ByteArray = ByteArray(0),
    ): String {
        val bodyHash = sha256Hex(body)
        val canonical = "${method.uppercase()}\n$path\n$timestampSec\n$nonce\n$bodyHash"
        return hmacSha256Hex(secret, canonical)
    }

    fun isNewerVersion(remoteVersion: String, localVersion: String): Boolean {
        val r = remoteVersion.trim().removePrefix("v").split(".").mapNotNull { it.toIntOrNull() }
        val l = localVersion.trim().removePrefix("v").split(".").mapNotNull { it.toIntOrNull() }
        val maxLen = maxOf(r.size, l.size)
        for (i in 0 until maxLen) {
            val rv = r.getOrElse(i) { 0 }
            val lv = l.getOrElse(i) { 0 }
            if (rv != lv) return rv > lv
        }
        return false
    }
}
