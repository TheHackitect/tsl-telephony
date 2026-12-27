package site.tslweb.telephony.client.service

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.app.RemoteInput
import site.tslweb.telephony.client.core.SmsNotifier
import site.tslweb.telephony.client.core.SmsRepository

class SmsNotificationActionReceiver : BroadcastReceiver() {
    companion object {
        const val ACTION_MARK_READ = "site.tslweb.telephony.NOTIF_MARK_READ"
        const val ACTION_QUICK_REPLY = "site.tslweb.telephony.NOTIF_QUICK_REPLY"
    }

    override fun onReceive(context: Context, intent: Intent) {
        val address = intent.getStringExtra("address") ?: return
        when (intent.action) {
            ACTION_MARK_READ -> {
                SmsRepository.markThreadRead(context, address)
                SmsNotifier.cancelForAddress(context, address)
            }
            ACTION_QUICK_REPLY -> {
                val replyText = RemoteInput.getResultsFromIntent(intent)
                    ?.getCharSequence(SmsNotifier.KEY_QUICK_REPLY)
                    ?.toString()
                    ?.trim()
                    .orEmpty()
                val subId = intent.getIntExtra("sub_id", -1)
                if (replyText.isNotEmpty()) {
                    TelephonyGatewayService.sendDirectUserSms(context, address, replyText, subId)
                    SmsRepository.markThreadRead(context, address)
                    SmsNotifier.cancelForAddress(context, address)
                }
            }
        }
    }
}
