package site.tslweb.telephony.client.core

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.security.KeyStore
import java.security.SecureRandom
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.SecretKeyFactory
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.PBEKeySpec

class TelephonyPrefs(context: Context) {
    private val prefs = context.applicationContext.getSharedPreferences("tsl_telephony_prefs", Context.MODE_PRIVATE)
    private val keyAlias = "tsl_telephony_master_aes_v1"

    private fun getOrCreateKey(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(keyAlias, null) as? SecretKey)?.let { return it }
        val kg = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        kg.init(
            KeyGenParameterSpec.Builder(
                keyAlias,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        return kg.generateKey()
    }

    private fun encrypt(plain: String): String {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, getOrCreateKey())
        val iv = cipher.iv
        val ct = cipher.doFinal(plain.toByteArray(Charsets.UTF_8))
        val out = ByteArray(iv.size + ct.size)
        System.arraycopy(iv, 0, out, 0, iv.size)
        System.arraycopy(ct, 0, out, iv.size, ct.size)
        return Base64.encodeToString(out, Base64.NO_WRAP)
    }

    private fun decrypt(encoded: String): String {
        val raw = Base64.decode(encoded, Base64.NO_WRAP)
        val iv = raw.copyOfRange(0, 12)
        val ct = raw.copyOfRange(12, raw.size)
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.DECRYPT_MODE, getOrCreateKey(), GCMParameterSpec(128, iv))
        return String(cipher.doFinal(ct), Charsets.UTF_8)
    }

    var serverUrl: String
        get() = prefs.getString("server_url", "") ?: ""
        set(v) { prefs.edit().putString("server_url", v.trim().trimEnd('/')).apply() }

    var gatewayId: String
        get() = prefs.getString("gateway_id", "") ?: ""
        set(v) { prefs.edit().putString("gateway_id", v).apply() }

    var gatewayName: String
        get() = prefs.getString("gateway_name", "") ?: ""
        set(v) { prefs.edit().putString("gateway_name", v).apply() }

    var poolId: String
        get() = prefs.getString("pool_id", "") ?: ""
        set(v) { prefs.edit().putString("pool_id", v).apply() }

    var gatewaySecret: String
        get() {
            val enc = prefs.getString("gateway_secret_enc", null) ?: return ""
            return runCatching { decrypt(enc) }.getOrDefault("")
        }
        set(v) {
            if (v.isEmpty()) prefs.edit().remove("gateway_secret_enc").apply()
            else prefs.edit().putString("gateway_secret_enc", encrypt(v)).apply()
        }

    val isEnrolled: Boolean
        get() = serverUrl.isNotBlank() && gatewayId.isNotBlank() && gatewaySecret.isNotBlank()

    fun clearEnrollment() {
        prefs.edit()
            .remove("gateway_id")
            .remove("gateway_secret_enc")
            .remove("pool_id")
            .apply()
    }

    // Counters
    var sentCount: Int
        get() = prefs.getInt("stat_sent", 0)
        set(v) { prefs.edit().putInt("stat_sent", v).apply() }

    var inboundCount: Int
        get() = prefs.getInt("stat_inbound", 0)
        set(v) { prefs.edit().putInt("stat_inbound", v).apply() }

    var deletedCount: Int
        get() = prefs.getInt("stat_deleted", 0)
        set(v) { prefs.edit().putInt("stat_deleted", v).apply() }

    // Internal App Lock (Email + PBKDF2-HMAC-SHA256)
    var profileEmail: String
        get() = prefs.getString("profile_email", "") ?: ""
        set(v) { prefs.edit().putString("profile_email", v.trim().lowercase()).apply() }

    val hasLockProfile: Boolean
        get() = !prefs.getString("profile_pw_hash", null).isNullOrBlank()

    fun setLockProfile(email: String, password: String) {
        val salt = ByteArray(16).also { SecureRandom().nextBytes(it) }
        val hash = pbkdf2(password, salt)
        prefs.edit()
            .putString("profile_email", email.trim().lowercase())
            .putString("profile_pw_salt", Base64.encodeToString(salt, Base64.NO_WRAP))
            .putString("profile_pw_hash", Base64.encodeToString(hash, Base64.NO_WRAP))
            .apply()
    }

    fun verifyLockPassword(password: String): Boolean {
        val saltB64 = prefs.getString("profile_pw_salt", null) ?: return false
        val hashB64 = prefs.getString("profile_pw_hash", null) ?: return false
        val salt = Base64.decode(saltB64, Base64.NO_WRAP)
        val expected = Base64.decode(hashB64, Base64.NO_WRAP)
        val computed = pbkdf2(password, salt)
        return computed.contentEquals(expected)
    }

    private fun pbkdf2(password: String, salt: ByteArray): ByteArray {
        val spec = PBEKeySpec(password.toCharArray(), salt, 65536, 256)
        return SecretKeyFactory.getInstance("PBKDF2WithHmacSHA256").generateSecret(spec).encoded
    }
}
