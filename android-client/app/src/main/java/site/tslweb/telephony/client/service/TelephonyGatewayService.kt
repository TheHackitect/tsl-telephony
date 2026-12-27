package site.tslweb.telephony.client.service

import android.app.Activity
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.os.BatteryManager
import android.os.Build
import android.os.IBinder
import android.telephony.SmsManager
import androidx.core.app.NotificationCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONObject
import site.tslweb.telephony.client.BuildConfig
import site.tslweb.telephony.client.core.PersistentRootShell
import site.tslweb.telephony.client.core.SimInspector
import site.tslweb.telephony.client.core.SmsDeleter
import site.tslweb.telephony.client.core.SmsRepository
import site.tslweb.telephony.client.core.TelephonyCrypto
import site.tslweb.telephony.client.core.TelephonyPrefs
import site.tslweb.telephony.client.ui.MainActivity
import java.net.URLEncoder
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.ConcurrentLinkedQueue
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.TimeUnit

object GatewayLiveState {
    @Volatile var connected: Boolean = false
    @Volatile var statusText: String = "STANDBY"
    val logs = CopyOnWriteArrayList<String>()
    private val listeners = CopyOnWriteArrayList<() -> Unit>()

    fun log(msg: String) {
        val ts = SimpleDateFormat("HH:mm:ss", Locale.US).format(Date())
        logs.add(0, "[$ts] $msg")
        while (logs.size > 120) logs.removeAt(logs.lastIndex)
        notifyAllListeners()
    }

    fun updateStatus(isConn: Boolean, label: String) {
        connected = isConn
        statusText = label
        notifyAllListeners()
    }

    fun addListener(cb: () -> Unit) { listeners.add(cb) }
    fun removeListener(cb: () -> Unit) { listeners.remove(cb) }
    private fun notifyAllListeners() { listeners.forEach { runCatching { it() } } }
}

class TelephonyGatewayService : Service() {
    companion object {
        private const val CHANNEL_ID = "tsl_telephony_gateway_silent"
        private const val NOTIF_ID = 8450
        const val ACTION_START = "site.tslweb.telephony.START"
        const val ACTION_SYNC_NOW = "site.tslweb.telephony.SYNC_NOW"
        const val ACTION_INBOUND_SMS = "site.tslweb.telephony.INBOUND_SMS"

        private val pendingInbound = ConcurrentLinkedQueue<JSONObject>()

        fun start(context: Context) {
            val intent = Intent(context, TelephonyGatewayService::class.java).setAction(ACTION_START)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }

        fun triggerSync(context: Context) {
            val intent = Intent(context, TelephonyGatewayService::class.java).setAction(ACTION_SYNC_NOW)
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                context.startForegroundService(intent)
            } else {
                context.startService(intent)
            }
        }

        fun enqueueInboundSms(context: Context, from: String, body: String, simSlot: Int, subId: Int) {
            if (!TelephonyPrefs(context).isEnrolled) return
            pendingInbound.add(
                JSONObject().apply {
                    put("from", from)
                    put("body", body)
                    put("sim_slot", simSlot)
                    put("subscription_id", subId)
                },
            )
            val intent = Intent(context, TelephonyGatewayService::class.java).setAction(ACTION_INBOUND_SMS)
            runCatching {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    context.startForegroundService(intent)
                } else {
                    context.startService(intent)
                }
            }
        }

        fun resolveSmsManagerStatic(context: Context, subscriptionId: Int, simSlot: Int = 1): SmsManager {
            var subId = subscriptionId
            if (subId <= 0) {
                val sims = SimInspector.listActiveSims(context)
                subId = sims.firstOrNull { it.slotIndex == simSlot }?.subscriptionId
                    ?: sims.firstOrNull()?.subscriptionId
                    ?: -1
            }
            return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                val base = context.getSystemService(SmsManager::class.java)
                if (subId > 0) base.createForSubscriptionId(subId) else base
            } else {
                @Suppress("DEPRECATION")
                if (subId > 0) SmsManager.getSmsManagerForSubscriptionId(subId) else SmsManager.getDefault()
            }
        }

        /**
         * Sends a normal user-initiated SMS from the native SMS messenger UI / quick reply,
         * and persists it into content://sms/sent when TSL Telephony is the Default SMS App.
         */
        fun sendDirectUserSms(context: Context, to: String, body: String, subId: Int): Pair<Boolean, String> {
            val cleanTo = to.trim()
            val cleanBody = body.trim()
            if (cleanTo.isEmpty() || cleanBody.isEmpty()) return Pair(false, "Recipient and message required.")
            return try {
                val mgr = resolveSmsManagerStatic(context, subId)
                val parts = mgr.divideMessage(cleanBody)
                if (parts.size > 1) {
                    mgr.sendMultipartTextMessage(cleanTo, null, parts, null, null)
                } else {
                    mgr.sendTextMessage(cleanTo, null, cleanBody, null, null)
                }
                if (SmsDeleter.isDefaultSmsApp(context)) {
                    SmsRepository.insertSentSms(context, cleanTo, cleanBody, subId)
                } else {
                    SmsRepository.notifySmsDbChanged(context)
                }
                GatewayLiveState.log("User SMS sent -> $cleanTo")
                Pair(true, "Message sent")
            } catch (t: Throwable) {
                Pair(false, t.message ?: "Failed to send SMS")
            }
        }
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private lateinit var prefs: TelephonyPrefs
    private val httpClient = OkHttpClient.Builder()
        .pingInterval(25, TimeUnit.SECONDS)
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS)
        .build()

    @Volatile private var webSocket: WebSocket? = null
    @Volatile private var connecting = false
    private val activeReceivers = ConcurrentHashMap<String, BroadcastReceiver>()

    override fun onCreate() {
        super.onCreate()
        prefs = TelephonyPrefs(this)
        startForeground(NOTIF_ID, buildSilentNotification())

        scope.launch {
            PersistentRootShell.isRooted()
            PersistentRootShell.whitelistDoze(packageName)
            connectLoop()
        }
        scope.launch {
            heartbeatLoop()
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_SYNC_NOW -> scope.launch {
                if (webSocket == null) connectOnce()
                sendHeartbeat()
                flushPendingInbound()
            }
            ACTION_INBOUND_SMS -> scope.launch {
                flushPendingInbound()
            }
            else -> scope.launch {
                if (webSocket == null) connectOnce()
            }
        }
        return START_STICKY
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onDestroy() {
        super.onDestroy()
        webSocket?.close(1000, "service_stopped")
        activeReceivers.values.forEach { runCatching { unregisterReceiver(it) } }
        activeReceivers.clear()
        scope.cancel()
        GatewayLiveState.updateStatus(false, "STOPPED")
    }

    private fun buildSilentNotification(): Notification {
        val nm = getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val ch = NotificationChannel(CHANNEL_ID, "TSL Telephony Gateway", NotificationManager.IMPORTANCE_LOW).apply {
                setShowBadge(false)
                setSound(null, null)
                enableVibration(false)
                description = "Maintains persistent multi-SIM SMS gateway connection"
            }
            nm.createNotificationChannel(ch)
        }
        val pi = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(android.R.drawable.stat_notify_sync_noanim)
            .setContentTitle("TSL Telephony Gateway")
            .setContentText("Multi-SIM relay active")
            .setPriority(NotificationCompat.PRIORITY_LOW)
            .setSilent(true)
            .setOngoing(true)
            .setContentIntent(pi)
            .build()
    }

    private suspend fun connectLoop() {
        var backoffMs = 3000L
        while (scope.isActive) {
            if (!prefs.isEnrolled) {
                GatewayLiveState.updateStatus(false, "NOT ENROLLED")
                delay(5000)
                continue
            }
            if (webSocket == null && !connecting) {
                connectOnce()
                delay(backoffMs)
                backoffMs = (backoffMs * 2).coerceAtMost(15000L)
            } else {
                backoffMs = 3000L
                delay(5000)
            }
        }
    }

    private suspend fun heartbeatLoop() {
        while (scope.isActive) {
            delay(25000)
            if (webSocket != null && prefs.isEnrolled) {
                sendHeartbeat()
                flushPendingInbound()
            }
        }
    }

    private fun connectOnce() {
        if (!prefs.isEnrolled || connecting) return
        connecting = true
        GatewayLiveState.updateStatus(false, "CONNECTING")
        val gwId = prefs.gatewayId
        val secret = prefs.gatewaySecret
        val ts = (System.currentTimeMillis() / 1000L).toString()
        val nonce = TelephonyCrypto.randomNonceHex(16)
        val sig = TelephonyCrypto.computeGatewaySignature(secret, "GET", "/ws/gateway", ts, nonce, ByteArray(0))

        val wsBase = prefs.serverUrl
            .replaceFirst(Regex("^https://", RegexOption.IGNORE_CASE), "wss://")
            .replaceFirst(Regex("^http://", RegexOption.IGNORE_CASE), "ws://")
        val url = "$wsBase/ws/gateway?gateway_id=${URLEncoder.encode(gwId, "UTF-8")}&ts=$ts&nonce=$nonce&sig=$sig"

        val req = Request.Builder().url(url).build()
        httpClient.newWebSocket(
            req,
            object : WebSocketListener() {
                override fun onOpen(ws: WebSocket, response: Response) {
                    webSocket = ws
                    connecting = false
                    GatewayLiveState.updateStatus(true, "ONLINE")
                    GatewayLiveState.log("Connected to TSL Telephony server")
                    scope.launch {
                        sendHeartbeat()
                        flushPendingInbound()
                    }
                }

                override fun onMessage(ws: WebSocket, text: String) {
                    handleServerFrame(text)
                }

                override fun onClosing(ws: WebSocket, code: Int, reason: String) {
                    ws.close(1000, null)
                    webSocket = null
                    connecting = false
                    GatewayLiveState.updateStatus(false, "RECONNECTING")
                }

                override fun onFailure(ws: WebSocket, t: Throwable, response: Response?) {
                    webSocket = null
                    connecting = false
                    GatewayLiveState.updateStatus(false, "OFFLINE (${t.message?.take(28) ?: "retry"})")
                    GatewayLiveState.log("WS reconnect scheduled: ${t.message}")
                }
            },
        )
    }

    private fun sendEnvelope(type: String, payload: JSONObject): Boolean {
        val ws = webSocket ?: return false
        val env = JSONObject().apply {
            put("type", type)
            put("payload", payload)
        }
        return ws.send(env.toString())
    }

    private fun sendHeartbeat() {
        val bm = getSystemService(Context.BATTERY_SERVICE) as? BatteryManager
        val pct = bm?.getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY) ?: 100
        val charging = bm?.isCharging ?: false
        val sims = SimInspector.listActiveSims(this)

        val payload = JSONObject().apply {
            put("battery_pct", pct.coerceIn(0, 100))
            put("charging", charging)
            put("network_type", currentNetworkType())
            put("root_status", if (PersistentRootShell.isRooted()) "rooted" else "unrooted")
            put("is_default_sms_app", SmsDeleter.isDefaultSmsApp(this@TelephonyGatewayService))
            put("app_version", BuildConfig.VERSION_NAME)
            put("sims", SimInspector.toJsonArray(sims))
        }
        sendEnvelope("heartbeat", payload)
    }

    private fun flushPendingInbound() {
        while (pendingInbound.isNotEmpty()) {
            val peek = pendingInbound.peek() ?: break
            if (!sendEnvelope("sms.inbound", peek)) break
            pendingInbound.poll()
            prefs.inboundCount = prefs.inboundCount + 1
            GatewayLiveState.log("Synced inbound SMS from ${peek.optString("from")} (SIM ${peek.optInt("sim_slot")})")
        }
    }

    private fun handleServerFrame(raw: String) {
        runCatching {
            val env = JSONObject(raw)
            if (env.optString("type") == "sms.send") {
                val p = env.optJSONObject("payload") ?: return
                dispatchOutboundSms(
                    messageId = p.optString("message_id"),
                    to = p.optString("to"),
                    body = p.optString("body"),
                    simSlot = p.optInt("sim_slot", 1),
                    subscriptionId = p.optInt("subscription_id", -1),
                    deleteAfterSend = p.optBoolean("delete_after_send", false),
                )
            }
        }
    }

    private fun dispatchOutboundSms(
        messageId: String,
        to: String,
        body: String,
        simSlot: Int,
        subscriptionId: Int,
        deleteAfterSend: Boolean,
    ) {
        if (messageId.isBlank() || to.isBlank() || body.isBlank()) return
        GatewayLiveState.log("API SMS -> $to via SIM $simSlot (delete=$deleteAfterSend)")

        try {
            val smsManager = resolveSmsManagerStatic(this, subscriptionId, simSlot)
            val sentAction = "site.tslweb.telephony.SENT.$messageId"
            val delivAction = "site.tslweb.telephony.DELIV.$messageId"

            val sentReceiver = object : BroadcastReceiver() {
                override fun onReceive(ctx: Context?, intent: Intent?) {
                    val rc = resultCode
                    unregisterQuietly(sentAction)
                    scope.launch {
                        if (rc == Activity.RESULT_OK) {
                            prefs.sentCount = prefs.sentCount + 1
                            var deleted = false
                            var note = ""
                            if (deleteAfterSend) {
                                val res = SmsDeleter.deleteSentMessage(this@TelephonyGatewayService, to, body)
                                deleted = res.deleted
                                note = res.note
                                if (deleted) prefs.deletedCount = prefs.deletedCount + 1
                                GatewayLiveState.log("OTP purge ($to): deleted=$deleted ($note)")
                            } else if (SmsDeleter.isDefaultSmsApp(this@TelephonyGatewayService)) {
                                // Persist non-OTP follow-up/marketing SMS into the native SMS conversation DB
                                SmsRepository.insertSentSms(this@TelephonyGatewayService, to, body, subscriptionId)
                            }
                            reportStatus(messageId, "sent", "", deleted, note)
                        } else {
                            val errDesc = smsErrorLabel(rc)
                            GatewayLiveState.log("SMS failed ($to): $errDesc")
                            reportStatus(messageId, "failed", errDesc, false, "")
                        }
                    }
                }
            }

            val delivReceiver = object : BroadcastReceiver() {
                override fun onReceive(ctx: Context?, intent: Intent?) {
                    val rc = resultCode
                    unregisterQuietly(delivAction)
                    if (rc == Activity.RESULT_OK) {
                        scope.launch {
                            GatewayLiveState.log("Carrier delivery confirmed -> $to")
                            reportStatus(messageId, "delivered", "", false, "")
                        }
                    }
                }
            }

            registerDynamicReceiver(sentAction, sentReceiver)
            registerDynamicReceiver(delivAction, delivReceiver)

            val piFlags = PendingIntent.FLAG_ONE_SHOT or PendingIntent.FLAG_IMMUTABLE
            val sentPi = PendingIntent.getBroadcast(this, messageId.hashCode(), Intent(sentAction).setPackage(packageName), piFlags)
            val delivPi = PendingIntent.getBroadcast(this, messageId.hashCode() + 1, Intent(delivAction).setPackage(packageName), piFlags)

            val parts = smsManager.divideMessage(body)
            if (parts.size > 1) {
                val sentList = ArrayList<PendingIntent>().apply { repeat(parts.size) { add(sentPi) } }
                val delivList = ArrayList<PendingIntent>().apply { repeat(parts.size) { add(delivPi) } }
                smsManager.sendMultipartTextMessage(to, null, parts, sentList, delivList)
            } else {
                smsManager.sendTextMessage(to, null, body, sentPi, delivPi)
            }
        } catch (t: Throwable) {
            GatewayLiveState.log("Dispatch exception ($to): ${t.message}")
            reportStatus(messageId, "failed", t.message ?: "SmsManager exception", false, "")
        }
    }

    private fun reportStatus(messageId: String, status: String, error: String, deletedFromDevice: Boolean, deleteNote: String) {
        sendEnvelope(
            "sms.report",
            JSONObject().apply {
                put("message_id", messageId)
                put("status", status)
                put("error", error)
                put("deleted_from_device", deletedFromDevice)
                put("delete_note", deleteNote)
            },
        )
    }

    private fun registerDynamicReceiver(action: String, receiver: BroadcastReceiver) {
        activeReceivers[action] = receiver
        val filter = IntentFilter(action)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            registerReceiver(receiver, filter, Context.RECEIVER_NOT_EXPORTED)
        } else {
            @Suppress("UnspecifiedRegisterReceiverFlag")
            registerReceiver(receiver, filter)
        }
    }

    private fun unregisterQuietly(action: String) {
        activeReceivers.remove(action)?.let { runCatching { unregisterReceiver(it) } }
    }

    private fun smsErrorLabel(code: Int): String = when (code) {
        SmsManager.RESULT_ERROR_GENERIC_FAILURE -> "Carrier generic failure (check SIM credit/signal)"
        SmsManager.RESULT_ERROR_NO_SERVICE -> "SIM has no cellular service"
        SmsManager.RESULT_ERROR_NULL_PDU -> "Null PDU"
        SmsManager.RESULT_ERROR_RADIO_OFF -> "Cellular radio is off / airplane mode"
        SmsManager.RESULT_ERROR_LIMIT_EXCEEDED -> "Android SMS per-window OS limit exceeded"
        else -> "SMS send error code $code"
    }

    private fun currentNetworkType(): String {
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return "NONE"
        val caps = cm.getNetworkCapabilities(cm.activeNetwork) ?: return "OFFLINE"
        return when {
            caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "WIFI"
            caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> "CELLULAR"
            caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> "ETHERNET"
            else -> "ONLINE"
        }
    }
}
