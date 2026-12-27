package site.tslweb.telephony.client.service

import android.app.Activity
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.os.IBinder
import site.tslweb.telephony.client.core.TelephonyPrefs
import site.tslweb.telephony.client.ui.MainActivity

class MmsPushReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        // Required receiver for Android RoleManager.ROLE_SMS eligibility
    }
}

class HeadlessSmsSendService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == "android.intent.action.RESPOND_VIA_MESSAGE") {
            val recipient = extractRecipient(intent.data)
            val body = intent.getStringExtra(Intent.EXTRA_TEXT)?.trim().orEmpty()
            if (recipient.isNotBlank() && body.isNotBlank()) {
                TelephonyGatewayService.sendDirectUserSms(this, recipient, body, -1)
            }
        }
        stopSelf(startId)
        return START_NOT_STICKY
    }

    private fun extractRecipient(uri: Uri?): String {
        val ssp = uri?.schemeSpecificPart ?: return ""
        return ssp.substringBefore("?").trim()
    }
}

class ComposeSmsActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val recipient = intent?.data?.schemeSpecificPart?.substringBefore("?")?.trim().orEmpty()
        val draftBody = intent?.getStringExtra("sms_body")
            ?: intent?.getStringExtra(Intent.EXTRA_TEXT)
            ?: ""

        val launch = Intent(this, MainActivity::class.java).apply {
            flags = Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP
            if (recipient.isNotBlank()) putExtra(MainActivity.EXTRA_OPEN_ADDRESS, recipient)
            if (draftBody.isNotBlank()) putExtra(MainActivity.EXTRA_DRAFT_BODY, draftBody)
        }
        startActivity(launch)
        finish()
    }
}

class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val action = intent.action ?: return
        if (action == Intent.ACTION_BOOT_COMPLETED || action == Intent.ACTION_MY_PACKAGE_REPLACED) {
            if (TelephonyPrefs(context).isEnrolled) {
                TelephonyGatewayService.start(context)
            }
        }
    }
}
