package site.tslweb.telephony.client.service

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.provider.Telephony
import site.tslweb.telephony.client.core.SimInspector
import site.tslweb.telephony.client.core.SmsDeleter
import java.util.concurrent.ConcurrentHashMap

class SmsIncomingReceiver : BroadcastReceiver() {
    companion object {
        // Prevent duplicate ingestion when both SMS_DELIVER and SMS_RECEIVED fire for the Default SMS App
        private val recentKeys = ConcurrentHashMap<String, Long>()
    }

    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        if (action != Telephony.Sms.Intents.SMS_RECEIVED_ACTION && action != Telephony.Sms.Intents.SMS_DELIVER_ACTION) {
            return
        }
        // If we are Default SMS App, rely on SMS_DELIVER and skip duplicate SMS_RECEIVED
        if (action == Telephony.Sms.Intents.SMS_RECEIVED_ACTION && SmsDeleter.isDefaultSmsApp(context)) {
            return
        }

        val messages = Telephony.Sms.Intents.getMessagesFromIntent(intent) ?: return
        if (messages.isEmpty()) return

        val subId = intent.getIntExtra("subscription", intent.getIntExtra("android.telephony.extra.SUBSCRIPTION_INDEX", -1))
        val simSlot = SimInspector.resolveSlotForSubId(context, subId)

        // Group multipart PDUs by originating address
        val grouped = LinkedHashMap<String, StringBuilder>()
        for (msg in messages) {
            val from = msg.displayOriginatingAddress ?: msg.originatingAddress ?: continue
            val sb = grouped.getOrPut(from) { StringBuilder() }
            sb.append(msg.displayMessageBody ?: msg.messageBody ?: "")
        }

        val now = System.currentTimeMillis()
        recentKeys.entries.removeIf { now - it.value > 15_000L }

        for ((from, bodySb) in grouped) {
            val body = bodySb.toString().trim()
            if (body.isEmpty()) continue
            val dedupKey = "$from|$body"
            if (recentKeys.putIfAbsent(dedupKey, now) != null) continue
            TelephonyGatewayService.enqueueInboundSms(context, from, body, simSlot, subId)
        }
    }
}
