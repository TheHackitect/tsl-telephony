package site.tslweb.telephony.client

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import site.tslweb.telephony.client.core.TelephonyCrypto

class TelephonyCryptoTest {
    @Test
    fun gatewaySignatureIsDeterministicAndMatchesCanonicalFormat() {
        val sig1 = TelephonyCrypto.computeGatewaySignature(
            secret = "test-secret-hex",
            method = "get",
            path = "/ws/gateway",
            timestampSec = "1700000000",
            nonce = "abc123",
            body = ByteArray(0),
        )
        val sig2 = TelephonyCrypto.computeGatewaySignature(
            secret = "test-secret-hex",
            method = "GET",
            path = "/ws/gateway",
            timestampSec = "1700000000",
            nonce = "abc123",
            body = ByteArray(0),
        )
        assertEquals(64, sig1.length)
        assertEquals(sig1, sig2)
    }

    @Test
    fun semverComparisonWorks() {
        assertTrue(TelephonyCrypto.isNewerVersion("1.1.0", "1.0.0"))
        assertTrue(TelephonyCrypto.isNewerVersion("v2.0.0", "1.9.9"))
        assertFalse(TelephonyCrypto.isNewerVersion("1.0.0", "1.0.0"))
        assertFalse(TelephonyCrypto.isNewerVersion("0.9.5", "1.0.0"))
    }
}
