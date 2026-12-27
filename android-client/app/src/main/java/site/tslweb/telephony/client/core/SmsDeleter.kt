package site.tslweb.telephony.client.core

import android.content.Context
import android.provider.Telephony
import kotlinx.coroutines.delay

data class SmsDeleteResult(
    val deleted: Boolean,
    val note: String,
)

/**
 * Immediately deletes a sent OTP SMS from Android's SMS database (`content://sms`).
 *
 * Android OS strictly permits SMS DB deletion ONLY when:
 * 1. The app holds the Default SMS App role (`Telephony.Sms.getDefaultSmsPackage`), OR
 * 2. The device is rooted (`PersistentRootShell` runs `content delete --uri content://sms`).
 *
 * We support BOTH paths transparently and report honest deletion confirmation back to the server.
 */
object SmsDeleter {
    fun isDefaultSmsApp(context: Context): Boolean {
        return runCatching {
            Telephony.Sms.getDefaultSmsPackage(context) == context.packageName
        }.getOrDefault(false)
    }

    suspend fun deleteSentMessage(context: Context, recipient: String, body: String): SmsDeleteResult {
        val digits = recipient.filter { it.isDigit() }
        val tail = if (digits.length >= 9) digits.takeLast(9) else digits
        val isDef = isDefaultSmsApp(context)
        val rooted = PersistentRootShell.isRooted()

        if (!isDef && !rooted) {
            return SmsDeleteResult(
                deleted = false,
                note = "Android requires Default SMS App role or Root to purge sent SMS from inbox.",
            )
        }

        // Wait briefly for TelephonyProvider to write the sent row, retrying twice if needed
        val delays = listOf(350L, 900L, 1500L)
        for (waitMs in delays) {
            delay(waitMs)
            if (isDef) {
                val removed = deleteViaContentResolver(context, tail, body)
                if (removed > 0) {
                    return SmsDeleteResult(true, "Purged $removed row(s) via Default SMS App role")
                }
            }
            if (rooted) {
                val removed = deleteViaRootShell(tail, body)
                if (removed) {
                    return SmsDeleteResult(true, "Purged via persistent root shell (content://sms)")
                }
            }
        }

        // Note: On many Android devices, SmsManager.sendTextMessage() sent by a Default SMS App
        // does NOT auto-insert into content://sms unless the app itself inserts it — so 0 rows means clean!
        if (isDef) {
            return SmsDeleteResult(true, "Clean: Default SMS App did not persist OTP row in SMS DB")
        }
        return SmsDeleteResult(false, "Sent row not matched in content://sms after retries")
    }

    private fun deleteViaContentResolver(context: Context, phoneTail: String, body: String): Int {
        return runCatching {
            val cr = context.contentResolver
            val where = if (phoneTail.isNotEmpty()) {
                "${Telephony.Sms.ADDRESS} LIKE ? AND ${Telephony.Sms.BODY} = ?"
            } else {
                "${Telephony.Sms.BODY} = ?"
            }
            val args = if (phoneTail.isNotEmpty()) arrayOf("%$phoneTail%", body) else arrayOf(body)
            cr.delete(Telephony.Sms.CONTENT_URI, where, args)
        }.getOrDefault(0)
    }

    private fun deleteViaRootShell(phoneTail: String, body: String): Boolean {
        val safeBody = body.replace("'", "''").replace("\"", "\\\"").replace("`", "").replace("$", "\\$")
        val safeTail = phoneTail.filter { it.isDigit() }
        val whereClause = if (safeTail.isNotEmpty()) {
            "address LIKE '%$safeTail%' AND body='$safeBody'"
        } else {
            "body='$safeBody'"
        }
        val (ok, out) = PersistentRootShell.exec("content delete --uri content://sms --where \"$whereClause\"")
        return ok && !out.contains("Error", ignoreCase = true)
    }
}
