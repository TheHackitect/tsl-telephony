package site.tslweb.telephony.client.core

import android.Manifest
import android.content.ContentValues
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.provider.ContactsContract
import android.provider.Telephony
import androidx.core.content.ContextCompat
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap

data class ContactMatch(
    val displayName: String,
    val lookupUri: Uri?,
    val isSaved: Boolean,
)

data class SmsThreadSummary(
    val key: String,
    val address: String,
    val displayName: String,
    val isSavedContact: Boolean,
    val lastBody: String,
    val lastDateMs: Long,
    val unreadCount: Int,
    val messageCount: Int,
)

data class SmsItem(
    val id: Long,
    val address: String,
    val body: String,
    val dateMs: Long,
    val isSent: Boolean,
    val read: Boolean,
    val subId: Int,
)

data class PhoneContact(
    val name: String,
    val number: String,
    val lookupUri: Uri?,
)

object SmsRepository {
    const val ACTION_SMS_DB_CHANGED = "site.tslweb.telephony.SMS_DB_CHANGED"

    private val contactCache = ConcurrentHashMap<String, ContactMatch>()

    fun clearContactCache() {
        contactCache.clear()
    }

    fun normalizeKey(address: String): String {
        val trimmed = address.trim()
        val digits = trimmed.filter { it.isDigit() }
        if (digits.length >= 10) return digits.takeLast(10)
        if (digits.length >= 6) return digits
        return trimmed.lowercase(Locale.US)
    }

    fun notifySmsDbChanged(context: Context) {
        runCatching {
            context.sendBroadcast(Intent(ACTION_SMS_DB_CHANGED).setPackage(context.packageName))
        }
    }

    fun resolveContact(context: Context, address: String): ContactMatch {
        if (address.isBlank()) return ContactMatch("Unknown", null, false)
        val cacheKey = normalizeKey(address)
        contactCache[cacheKey]?.let { return it }

        val hasContacts = ContextCompat.checkSelfPermission(context, Manifest.permission.READ_CONTACTS) == PackageManager.PERMISSION_GRANTED
        if (!hasContacts) return ContactMatch(address, null, false)

        val match = runCatching {
            val uri = Uri.withAppendedPath(ContactsContract.PhoneLookup.CONTENT_FILTER_URI, Uri.encode(address))
            val proj = arrayOf(
                ContactsContract.PhoneLookup._ID,
                ContactsContract.PhoneLookup.LOOKUP_KEY,
                ContactsContract.PhoneLookup.DISPLAY_NAME,
            )
            context.contentResolver.query(uri, proj, null, null, null)?.use { c ->
                if (c.moveToFirst()) {
                    val id = c.getLong(0)
                    val lookupKey = c.getString(1)
                    val name = c.getString(2) ?: address
                    val lookupUri = ContactsContract.Contacts.getLookupUri(id, lookupKey)
                    ContactMatch(name, lookupUri, true)
                } else {
                    ContactMatch(address, null, false)
                }
            }
        }.getOrNull() ?: ContactMatch(address, null, false)

        contactCache[cacheKey] = match
        return match
    }

    fun listThreads(context: Context, query: String = "", limitRows: Int = 800): List<SmsThreadSummary> {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.READ_SMS) != PackageManager.PERMISSION_GRANTED) {
            return emptyList()
        }
        val grouped = LinkedHashMap<String, SmsThreadSummary>()
        runCatching {
            val proj = arrayOf(
                Telephony.Sms._ID,
                Telephony.Sms.ADDRESS,
                Telephony.Sms.BODY,
                Telephony.Sms.DATE,
                Telephony.Sms.TYPE,
                Telephony.Sms.READ,
            )
            context.contentResolver.query(
                Telephony.Sms.CONTENT_URI,
                proj,
                null,
                null,
                "${Telephony.Sms.DATE} DESC",
            )?.use { c ->
                var scanned = 0
                while (c.moveToNext() && scanned < limitRows) {
                    scanned++
                    val addr = c.getString(1)?.trim().orEmpty()
                    if (addr.isEmpty()) continue
                    val body = c.getString(2).orEmpty()
                    val date = c.getLong(3)
                    val type = c.getInt(4)
                    val read = c.getInt(5) == 1
                    val key = normalizeKey(addr)
                    val isUnread = type == Telephony.Sms.MESSAGE_TYPE_INBOX && !read

                    val existing = grouped[key]
                    if (existing == null) {
                        val contact = resolveContact(context, addr)
                        grouped[key] = SmsThreadSummary(
                            key = key,
                            address = addr,
                            displayName = contact.displayName,
                            isSavedContact = contact.isSaved,
                            lastBody = body,
                            lastDateMs = date,
                            unreadCount = if (isUnread) 1 else 0,
                            messageCount = 1,
                        )
                    } else {
                        grouped[key] = existing.copy(
                            unreadCount = existing.unreadCount + if (isUnread) 1 else 0,
                            messageCount = existing.messageCount + 1,
                        )
                    }
                }
            }
        }
        val q = query.trim().lowercase(Locale.US)
        val all = grouped.values.toList()
        if (q.isEmpty()) return all
        return all.filter {
            it.displayName.lowercase(Locale.US).contains(q) ||
                it.address.lowercase(Locale.US).contains(q) ||
                it.lastBody.lowercase(Locale.US).contains(q)
        }
    }

    fun listThreadMessages(context: Context, address: String, maxCount: Int = 250): List<SmsItem> {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.READ_SMS) != PackageManager.PERMISSION_GRANTED) {
            return emptyList()
        }
        val targetKey = normalizeKey(address)
        val items = mutableListOf<SmsItem>()
        runCatching {
            val proj = arrayOf(
                Telephony.Sms._ID,
                Telephony.Sms.ADDRESS,
                Telephony.Sms.BODY,
                Telephony.Sms.DATE,
                Telephony.Sms.TYPE,
                Telephony.Sms.READ,
                Telephony.Sms.SUBSCRIPTION_ID,
            )
            context.contentResolver.query(
                Telephony.Sms.CONTENT_URI,
                proj,
                null,
                null,
                "${Telephony.Sms.DATE} DESC",
            )?.use { c ->
                while (c.moveToNext() && items.size < maxCount) {
                    val addr = c.getString(1)?.trim().orEmpty()
                    if (normalizeKey(addr) != targetKey) continue
                    val type = c.getInt(4)
                    items.add(
                        SmsItem(
                            id = c.getLong(0),
                            address = addr,
                            body = c.getString(2).orEmpty(),
                            dateMs = c.getLong(3),
                            isSent = type != Telephony.Sms.MESSAGE_TYPE_INBOX,
                            read = c.getInt(5) == 1,
                            subId = runCatching { c.getInt(6) }.getOrDefault(-1),
                        ),
                    )
                }
            }
        }
        return items.reversed()
    }

    fun insertInboxSms(context: Context, from: String, body: String, subId: Int, dateMs: Long = System.currentTimeMillis()): Uri? {
        val values = ContentValues().apply {
            put(Telephony.Sms.ADDRESS, from)
            put(Telephony.Sms.BODY, body)
            put(Telephony.Sms.DATE, dateMs)
            put(Telephony.Sms.DATE_SENT, dateMs)
            put(Telephony.Sms.READ, 0)
            put(Telephony.Sms.SEEN, 0)
            put(Telephony.Sms.TYPE, Telephony.Sms.MESSAGE_TYPE_INBOX)
            if (subId > 0) put(Telephony.Sms.SUBSCRIPTION_ID, subId)
        }
        val uri = runCatching { context.contentResolver.insert(Telephony.Sms.Inbox.CONTENT_URI, values) }.getOrNull()
        notifySmsDbChanged(context)
        return uri
    }

    fun insertSentSms(context: Context, to: String, body: String, subId: Int, dateMs: Long = System.currentTimeMillis()): Uri? {
        val values = ContentValues().apply {
            put(Telephony.Sms.ADDRESS, to)
            put(Telephony.Sms.BODY, body)
            put(Telephony.Sms.DATE, dateMs)
            put(Telephony.Sms.READ, 1)
            put(Telephony.Sms.SEEN, 1)
            put(Telephony.Sms.TYPE, Telephony.Sms.MESSAGE_TYPE_SENT)
            if (subId > 0) put(Telephony.Sms.SUBSCRIPTION_ID, subId)
        }
        val uri = runCatching { context.contentResolver.insert(Telephony.Sms.Sent.CONTENT_URI, values) }.getOrNull()
        notifySmsDbChanged(context)
        return uri
    }

    fun markThreadRead(context: Context, address: String) {
        val digits = address.filter { it.isDigit() }
        val tail = if (digits.length >= 9) digits.takeLast(9) else address.trim()
        if (tail.isEmpty()) return
        runCatching {
            val cv = ContentValues().apply {
                put(Telephony.Sms.READ, 1)
                put(Telephony.Sms.SEEN, 1)
            }
            context.contentResolver.update(
                Telephony.Sms.Inbox.CONTENT_URI,
                cv,
                "${Telephony.Sms.ADDRESS} LIKE ? AND ${Telephony.Sms.READ} = 0",
                arrayOf("%$tail%"),
            )
            notifySmsDbChanged(context)
        }
    }

    fun deleteMessage(context: Context, id: Long): Boolean {
        val deleted = runCatching {
            context.contentResolver.delete(Telephony.Sms.CONTENT_URI, "${Telephony.Sms._ID} = ?", arrayOf(id.toString())) > 0
        }.getOrDefault(false)
        if (deleted) {
            notifySmsDbChanged(context)
            return true
        }
        if (PersistentRootShell.isRooted()) {
            val (ok, _) = PersistentRootShell.exec("content delete --uri content://sms --where \"_id=$id\"")
            if (ok) notifySmsDbChanged(context)
            return ok
        }
        return false
    }

    fun deleteThread(context: Context, address: String): Boolean {
        val digits = address.filter { it.isDigit() }
        val tail = if (digits.length >= 9) digits.takeLast(9) else address.trim()
        if (tail.isEmpty()) return false
        val deleted = runCatching {
            context.contentResolver.delete(Telephony.Sms.CONTENT_URI, "${Telephony.Sms.ADDRESS} LIKE ?", arrayOf("%$tail%")) > 0
        }.getOrDefault(false)
        if (deleted) {
            notifySmsDbChanged(context)
            return true
        }
        if (PersistentRootShell.isRooted()) {
            val safeTail = tail.replace("'", "")
            val (ok, _) = PersistentRootShell.exec("content delete --uri content://sms --where \"address LIKE '%$safeTail%'\"")
            if (ok) notifySmsDbChanged(context)
            return ok
        }
        return false
    }

    fun listContacts(context: Context, query: String = "", limit: Int = 250): List<PhoneContact> {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.READ_CONTACTS) != PackageManager.PERMISSION_GRANTED) {
            return emptyList()
        }
        val out = mutableListOf<PhoneContact>()
        val seen = HashSet<String>()
        val q = query.trim().lowercase(Locale.US)
        runCatching {
            val proj = arrayOf(
                ContactsContract.CommonDataKinds.Phone.CONTACT_ID,
                ContactsContract.CommonDataKinds.Phone.LOOKUP_KEY,
                ContactsContract.CommonDataKinds.Phone.DISPLAY_NAME,
                ContactsContract.CommonDataKinds.Phone.NUMBER,
            )
            context.contentResolver.query(
                ContactsContract.CommonDataKinds.Phone.CONTENT_URI,
                proj,
                null,
                null,
                "${ContactsContract.CommonDataKinds.Phone.DISPLAY_NAME} ASC",
            )?.use { c ->
                while (c.moveToNext() && out.size < limit) {
                    val cid = c.getLong(0)
                    val lkey = c.getString(1)
                    val name = c.getString(2)?.trim().orEmpty()
                    val num = c.getString(3)?.trim().orEmpty()
                    if (num.isEmpty()) continue
                    if (q.isNotEmpty() && !name.lowercase(Locale.US).contains(q) && !num.lowercase(Locale.US).contains(q)) {
                        continue
                    }
                    val dedup = "${name.lowercase(Locale.US)}|${normalizeKey(num)}"
                    if (!seen.add(dedup)) continue
                    out.add(
                        PhoneContact(
                            name = name.ifBlank { num },
                            number = num,
                            lookupUri = ContactsContract.Contacts.getLookupUri(cid, lkey),
                        ),
                    )
                }
            }
        }
        return out
    }

    fun formatShortTimestamp(ms: Long): String {
        val now = Calendar.getInstance()
        val target = Calendar.getInstance().apply { timeInMillis = ms }
        return when {
            now.get(Calendar.YEAR) == target.get(Calendar.YEAR) &&
                now.get(Calendar.DAY_OF_YEAR) == target.get(Calendar.DAY_OF_YEAR) ->
                SimpleDateFormat("h:mm a", Locale.getDefault()).format(Date(ms))
            now.get(Calendar.YEAR) == target.get(Calendar.YEAR) ->
                SimpleDateFormat("MMM d, h:mm a", Locale.getDefault()).format(Date(ms))
            else ->
                SimpleDateFormat("dd/MM/yy", Locale.getDefault()).format(Date(ms))
        }
    }
}
