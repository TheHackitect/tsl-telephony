package site.tslweb.telephony.client.core

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.RemoteInput
import androidx.core.content.ContextCompat
import site.tslweb.telephony.client.service.SmsNotificationActionReceiver
import site.tslweb.telephony.client.ui.MainActivity

object SmsNotifier {
    const val CHANNEL_INCOMING_SMS = "tsl_telephony_incoming_sms"
    const val KEY_QUICK_REPLY = "key_quick_reply_text"

    fun ensureChannel(context: Context) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
            val ch = NotificationChannel(
                CHANNEL_INCOMING_SMS,
                "SMS Messages",
                NotificationManager.IMPORTANCE_HIGH,
            ).apply {
                description = "Incoming SMS message alerts with quick reply"
                enableVibration(true)
                setShowBadge(true)
            }
            nm.createNotificationChannel(ch)
        }
    }

    fun notificationIdFor(address: String): Int =
        10000 + (SmsRepository.normalizeKey(address).hashCode() and 0x7FFF)

    fun cancelForAddress(context: Context, address: String) {
        runCatching {
            NotificationManagerCompat.from(context).cancel(notificationIdFor(address))
        }
    }

    fun notifyIncomingSms(context: Context, from: String, body: String, subId: Int) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED
        ) {
            return
        }
        ensureChannel(context)
        val contact = SmsRepository.resolveContact(context, from)
        val notifId = notificationIdFor(from)

        val openIntent = Intent(context, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP
            putExtra(MainActivity.EXTRA_OPEN_ADDRESS, from)
        }
        val openPi = PendingIntent.getActivity(
            context,
            notifId,
            openIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val markReadIntent = Intent(context, SmsNotificationActionReceiver::class.java).apply {
            action = SmsNotificationActionReceiver.ACTION_MARK_READ
            putExtra("address", from)
        }
        val markReadPi = PendingIntent.getBroadcast(
            context,
            notifId + 1,
            markReadIntent,
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )

        val remoteInput = RemoteInput.Builder(KEY_QUICK_REPLY).setLabel("Reply to ${contact.displayName}").build()
        val replyIntent = Intent(context, SmsNotificationActionReceiver::class.java).apply {
            action = SmsNotificationActionReceiver.ACTION_QUICK_REPLY
            putExtra("address", from)
            putExtra("sub_id", subId)
        }
        val replyFlags = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE
        } else {
            PendingIntent.FLAG_UPDATE_CURRENT
        }
        val replyPi = PendingIntent.getBroadcast(context, notifId + 2, replyIntent, replyFlags)
        val replyAction = NotificationCompat.Action.Builder(
            android.R.drawable.ic_menu_send,
            "Reply",
            replyPi,
        ).addRemoteInput(remoteInput).build()

        val notif = NotificationCompat.Builder(context, CHANNEL_INCOMING_SMS)
            .setSmallIcon(android.R.drawable.sym_action_chat)
            .setContentTitle(contact.displayName)
            .setContentText(body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(body))
            .setCategory(NotificationCompat.CATEGORY_MESSAGE)
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setAutoCancel(true)
            .setContentIntent(openPi)
            .addAction(replyAction)
            .addAction(android.R.drawable.ic_menu_view, "Mark Read", markReadPi)
            .build()

        runCatching {
            NotificationManagerCompat.from(context).notify(notifId, notif)
        }
    }
}
