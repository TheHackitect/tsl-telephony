package site.tslweb.telephony.client.ui

import android.Manifest
import android.app.role.RoleManager
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.provider.Settings
import android.provider.Telephony
import android.text.InputType
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import site.tslweb.telephony.client.BuildConfig
import site.tslweb.telephony.client.core.AppUpdater
import site.tslweb.telephony.client.core.PersistentRootShell
import site.tslweb.telephony.client.core.SimInspector
import site.tslweb.telephony.client.core.SmsDeleter
import site.tslweb.telephony.client.core.TelephonyPrefs
import site.tslweb.telephony.client.service.GatewayLiveState
import site.tslweb.telephony.client.service.TelephonyGatewayService
import java.util.concurrent.TimeUnit

class MainActivity : AppCompatActivity() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private lateinit var prefs: TelephonyPrefs
    private val http = OkHttpClient.Builder().connectTimeout(15, TimeUnit.SECONDS).readTimeout(20, TimeUnit.SECONDS).build()

    private var unlocked = false
    private var activeTab = "GATEWAY"
    private var showReEnrollForm = false

    private lateinit var rootContainer: LinearLayout
    private lateinit var contentContainer: LinearLayout
    private lateinit var tabBar: LinearLayout

    private val permLauncher = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        refreshUI()
        if (prefs.isEnrolled) TelephonyGatewayService.triggerSync(this)
    }

    private val roleLauncher = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        refreshUI()
        if (prefs.isEnrolled) TelephonyGatewayService.triggerSync(this)
    }

    private val liveListener: () -> Unit = { runOnUiThread { if (unlocked) renderActiveTab() } }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        prefs = TelephonyPrefs(this)
        if (prefs.isEnrolled) TelephonyGatewayService.start(this)

        rootContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(Color.parseColor("#050914"))
        }
        setContentView(rootContainer)

        GatewayLiveState.addListener(liveListener)
        refreshUI()
    }

    override fun onDestroy() {
        super.onDestroy()
        GatewayLiveState.removeListener(liveListener)
        scope.cancel()
    }

    private fun dp(v: Int): Int = (v * resources.displayMetrics.density).toInt()

    private fun cardBg(borderHex: String = "#1E293B", fillHex: String = "#0B1325"): GradientDrawable =
        GradientDrawable().apply {
            cornerRadius = dp(14).toFloat()
            setColor(Color.parseColor(fillHex))
            setStroke(dp(1), Color.parseColor(borderHex))
        }

    private fun btnBg(hex: String): GradientDrawable =
        GradientDrawable().apply {
            cornerRadius = dp(10).toFloat()
            setColor(Color.parseColor(hex))
        }

    private fun styledInput(hintText: String, prefill: String = ""): EditText =
        EditText(this).apply {
            hint = hintText
            setText(prefill)
            setTextColor(Color.parseColor("#F1F5F9"))
            setHintTextColor(Color.parseColor("#64748B"))
            textSize = 13f
            setPadding(dp(12), dp(10), dp(12), dp(10))
            background = cardBg("#334155", "#020617")
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = dp(8) }
        }

    private fun passwordFieldWithEye(hintText: String): Pair<LinearLayout, EditText> {
        val row = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            background = cardBg("#334155", "#020617")
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = dp(8) }
        }
        val input = EditText(this).apply {
            hint = hintText
            setTextColor(Color.parseColor("#F1F5F9"))
            setHintTextColor(Color.parseColor("#64748B"))
            textSize = 13f
            background = null
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD
            setPadding(dp(12), dp(10), dp(8), dp(10))
            layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
        }
        var shown = false
        val eye = TextView(this).apply {
            text = "SHOW"
            textSize = 11f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
            setPadding(dp(10), dp(10), dp(12), dp(10))
            setOnClickListener {
                shown = !shown
                input.inputType = if (shown) {
                    InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD
                } else {
                    InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD
                }
                input.setSelection(input.text.length)
                text = if (shown) "HIDE" else "SHOW"
            }
        }
        row.addView(input)
        row.addView(eye)
        return Pair(row, input)
    }

    private fun styledButton(label: String, bgHex: String = "#06B6D4", textHex: String = "#040914", onClick: () -> Unit): Button =
        Button(this).apply {
            text = label
            isAllCaps = false
            textSize = 12f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor(textHex))
            background = btnBg(bgHex)
            setPadding(dp(14), dp(10), dp(14), dp(10))
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = dp(6) }
            setOnClickListener { onClick() }
        }

    private fun refreshUI() {
        rootContainer.removeAllViews()
        if (!unlocked) {
            renderLockScreen()
            return
        }

        // Top HUD Header
        val header = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setBackgroundColor(Color.parseColor("#080F20"))
            setPadding(dp(16), dp(14), dp(16), dp(12))
        }
        val titleCol = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
        }
        titleCol.addView(TextView(this).apply {
            text = "TSL TELEPHONY GATEWAY"
            textSize = 15f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
        })
        titleCol.addView(TextView(this).apply {
            text = "v${BuildConfig.VERSION_NAME} • Thehackitect Solutions Limited"
            textSize = 10f
            setTextColor(Color.parseColor("#94A3B8"))
        })
        header.addView(titleCol)
        header.addView(TextView(this).apply {
            text = if (GatewayLiveState.connected) "● ONLINE" else "● ${GatewayLiveState.statusText}"
            textSize = 11f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor(if (GatewayLiveState.connected) "#10B981" else "#F59E0B"))
        })
        rootContainer.addView(header)

        // 4-Tab Bar
        tabBar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            setBackgroundColor(Color.parseColor("#0B1325"))
            setPadding(dp(8), dp(6), dp(8), dp(6))
        }
        for (t in listOf("GATEWAY", "SIMS", "LOGS", "SERVER")) {
            val active = activeTab == t
            tabBar.addView(TextView(this).apply {
                text = t
                gravity = Gravity.CENTER
                textSize = 11f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor(if (active) "#040914" else "#94A3B8"))
                background = btnBg(if (active) "#06B6D4" else "#0F172A")
                setPadding(dp(8), dp(9), dp(8), dp(9))
                layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginStart = dp(3); marginEnd = dp(3)
                }
                setOnClickListener {
                    activeTab = t
                    refreshUI()
                }
            })
        }
        rootContainer.addView(tabBar)

        val scroll = ScrollView(this).apply {
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f)
        }
        contentContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(14), dp(14), dp(14), dp(24))
        }
        scroll.addView(contentContainer)
        rootContainer.addView(scroll)

        renderActiveTab()
    }

    private fun renderLockScreen() {
        val scroll = ScrollView(this)
        val box = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(20), dp(48), dp(20), dp(24))
        }
        box.addView(TextView(this).apply {
            text = "TSL TELEPHONY"
            textSize = 22f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
        })
        box.addView(TextView(this).apply {
            text = if (prefs.hasLockProfile) "Unlock Gateway Console (${prefs.profileEmail})" else "Create Local Gateway Access Profile"
            textSize = 12f
            setTextColor(Color.parseColor("#94A3B8"))
            setPadding(0, dp(4), 0, dp(16))
        })

        val card = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            background = cardBg("#1E293B", "#0B1325")
            setPadding(dp(16), dp(16), dp(16), dp(16))
        }

        if (!prefs.hasLockProfile) {
            val emailIn = styledInput("Owner Email (e.g. admin@tslweb.site)")
            val (pwRow, pwIn) = passwordFieldWithEye("Set Local App Password (6+ chars)")
            val (cfRow, cfIn) = passwordFieldWithEye("Confirm Password")
            card.addView(emailIn)
            card.addView(pwRow)
            card.addView(cfRow)
            card.addView(styledButton("Create Profile & Unlock") {
                val em = emailIn.text.toString().trim()
                val pw = pwIn.text.toString()
                if (!em.contains("@") || pw.length < 6) {
                    toast("Enter a valid email and 6+ char password.")
                    return@styledButton
                }
                if (pw != cfIn.text.toString()) {
                    toast("Passwords do not match.")
                    return@styledButton
                }
                prefs.setLockProfile(em, pw)
                unlocked = true
                refreshUI()
            })
        } else {
            val (pwRow, pwIn) = passwordFieldWithEye("Enter Gateway Password")
            card.addView(pwRow)
            card.addView(styledButton("Unlock Gateway") {
                if (prefs.verifyLockPassword(pwIn.text.toString())) {
                    unlocked = true
                    refreshUI()
                } else {
                    toast("Incorrect password.")
                }
            })
        }
        box.addView(card)
        scroll.addView(box)
        rootContainer.addView(scroll)
    }

    private fun renderActiveTab() {
        if (!::contentContainer.isInitialized) return
        contentContainer.removeAllViews()
        when (activeTab) {
            "GATEWAY" -> renderGatewayTab()
            "SIMS" -> renderSimsTab()
            "LOGS" -> renderLogsTab()
            "SERVER" -> renderServerTab()
        }
    }

    private fun renderGatewayTab() {
        val isDefSms = SmsDeleter.isDefaultSmsApp(this)
        val rooted = PersistentRootShell.isRooted()
        val smsGranted = ContextCompat.checkSelfPermission(this, Manifest.permission.SEND_SMS) == PackageManager.PERMISSION_GRANTED &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.RECEIVE_SMS) == PackageManager.PERMISSION_GRANTED &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.READ_PHONE_STATE) == PackageManager.PERMISSION_GRANTED

        // Telemetry Stats Card
        val statCard = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            background = cardBg("#0891B2", "#0B1325")
            setPadding(dp(16), dp(14), dp(16), dp(14))
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(12) }
        }
        statCard.addView(TextView(this).apply {
            text = "LIVE TELEPHONY TELEMETRY"
            textSize = 11f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
        })
        statCard.addView(TextView(this).apply {
            text = "Sent: ${prefs.sentCount}   •   Inbound: ${prefs.inboundCount}   •   OTPs Purged: ${prefs.deletedCount}"
            textSize = 14f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#F8FAFC"))
            setPadding(0, dp(6), 0, dp(4))
        })
        statCard.addView(TextView(this).apply {
            text = "Status: ${GatewayLiveState.statusText} • Root: ${if (rooted) "YES" else "NO"} • Default SMS App: ${if (isDefSms) "YES" else "NO"}"
            textSize = 11f
            setTextColor(Color.parseColor("#94A3B8"))
        })
        contentContainer.addView(statCard)

        // Capabilities & Setup Card
        val capCard = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            background = cardBg()
            setPadding(dp(16), dp(14), dp(16), dp(14))
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(12) }
        }
        capCard.addView(TextView(this).apply {
            text = "GATEWAY PERMISSIONS & OTP AUTO-DELETE"
            textSize = 11f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#10B981"))
        })
        capCard.addView(TextView(this).apply {
            text = if (isDefSms || rooted) {
                "✓ Instant OTP Auto-Deletion is ACTIVE (${if (isDefSms) "via Default SMS App role" else "via persistent Root shell"})."
            } else {
                "⚠ To immediately delete sent OTPs from this phone's SMS inbox without root, grant the Default SMS App role below."
            }
            textSize = 12f
            setTextColor(Color.parseColor(if (isDefSms || rooted) "#34D399" else "#FBBF24"))
            setPadding(0, dp(6), 0, dp(6))
        })

        if (!smsGranted) {
            capCard.addView(styledButton("Grant SMS & Dual-SIM Permissions", "#06B6D4") { requestAllPermissions() })
        }
        if (!isDefSms) {
            capCard.addView(styledButton("Enable Default SMS App Role (Non-Root OTP Purge)", "#10B981") { requestDefaultSmsRole() })
        }
        val pm = getSystemService(POWER_SERVICE) as PowerManager
        if (!pm.isIgnoringBatteryOptimizations(packageName)) {
            capCard.addView(styledButton("Disable Battery Optimization (24/7 Uptime)", "#334155", "#F8FAFC") {
                runCatching {
                    startActivity(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:$packageName")))
                }
            })
        }
        capCard.addView(styledButton("Sync SIM Telemetry & Reconnect Now", "#1E293B", "#22D3EE") {
            if (prefs.isEnrolled) {
                TelephonyGatewayService.triggerSync(this)
                toast("Syncing SIM slots with server...")
            } else {
                activeTab = "SERVER"
                refreshUI()
            }
        })
        contentContainer.addView(capCard)
    }

    private fun renderSimsTab() {
        val sims = SimInspector.listActiveSims(this)
        contentContainer.addView(TextView(this).apply {
            text = "DETECTED ACTIVE SIM SLOTS (${sims.size})"
            textSize = 12f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
            setPadding(0, 0, 0, dp(8))
        })
        if (sims.isEmpty()) {
            contentContainer.addView(TextView(this).apply {
                text = "No active SIMs detected (or READ_PHONE_STATE permission not yet granted)."
                textSize = 12f
                setTextColor(Color.parseColor("#94A3B8"))
            })
            contentContainer.addView(styledButton("Grant Phone/SIM Permissions") { requestAllPermissions() })
            return
        }
        for (s in sims) {
            val c = LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                background = cardBg("#0E7490", "#0B1325")
                setPadding(dp(14), dp(12), dp(14), dp(12))
                layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(10) }
            }
            c.addView(TextView(this).apply {
                text = "SIM SLOT ${s.slotIndex} — ${s.carrierName}"
                textSize = 14f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor("#F8FAFC"))
            })
            c.addView(TextView(this).apply {
                text = "Number: ${s.phoneNumber.ifBlank { "Carrier-hidden (editable in Web Admin)" }}\nSubscription ID: ${s.subscriptionId} • MCC/MNC: ${s.mcc}/${s.mnc} • Signal: ${if (s.signalDbm != 0) "${s.signalDbm} dBm" else "N/A"}"
                textSize = 11f
                setTextColor(Color.parseColor("#94A3B8"))
                setPadding(0, dp(4), 0, 0)
            })
            contentContainer.addView(c)
        }
    }

    private fun renderLogsTab() {
        contentContainer.addView(TextView(this).apply {
            text = "LIVE GATEWAY DISPATCH & INBOUND LOGS"
            textSize = 12f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
            setPadding(0, 0, 0, dp(8))
        })
        val logBox = TextView(this).apply {
            text = if (GatewayLiveState.logs.isEmpty()) "No activity logged yet." else GatewayLiveState.logs.joinToString("\n")
            textSize = 11f
            typeface = Typeface.MONOSPACE
            setTextColor(Color.parseColor("#CBD5E1"))
            background = cardBg("#1E293B", "#020617")
            setPadding(dp(12), dp(12), dp(12), dp(12))
        }
        contentContainer.addView(logBox)
    }

    private fun renderServerTab() {
        if (prefs.isEnrolled && !showReEnrollForm) {
            val card = LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                background = cardBg("#10B981", "#0B1325")
                setPadding(dp(16), dp(14), dp(16), dp(14))
                layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(12) }
            }
            card.addView(TextView(this).apply {
                text = "✓ ENROLLED IN TSL TELEPHONY POOL"
                textSize = 13f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor("#34D399"))
            })
            card.addView(TextView(this).apply {
                text = "Server: ${prefs.serverUrl}\nGateway Name: ${prefs.gatewayName}\nGateway ID: ${prefs.gatewayId}\nPool ID: ${prefs.poolId}"
                textSize = 11f
                typeface = Typeface.MONOSPACE
                setTextColor(Color.parseColor("#CBD5E1"))
                setPadding(0, dp(8), 0, dp(8))
            })
            card.addView(styledButton("Check GitHub Releases & Self-Update", "#06B6D4") { checkUpdate() })
            card.addView(styledButton("Re-Enroll / Switch Server", "#334155", "#F8FAFC") {
                showReEnrollForm = true
                renderActiveTab()
            })
            contentContainer.addView(card)
            return
        }

        val form = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            background = cardBg()
            setPadding(dp(16), dp(14), dp(16), dp(14))
        }
        form.addView(TextView(this).apply {
            text = "ENROLL PHONE INTO TELEPHONY POOL"
            textSize = 13f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
            setPadding(0, 0, 0, dp(8))
        })
        val urlIn = styledInput("Server URL (e.g. https://sms.yourdomain.com or http://IP:8450)", prefs.serverUrl)
        val tokIn = styledInput("Enrollment Code (TEL-XXXX-XXXX-XXXX)")
        val nameIn = styledInput("Phone Display Name", "${Build.MANUFACTURER} ${Build.MODEL}")
        form.addView(urlIn)
        form.addView(tokIn)
        form.addView(nameIn)
        form.addView(styledButton("Connect & Enroll Phone Gateway", "#10B981") {
            enrollGateway(urlIn.text.toString().trim(), tokIn.text.toString().trim(), nameIn.text.toString().trim())
        })
        if (prefs.isEnrolled) {
            form.addView(styledButton("Cancel", "#334155", "#F8FAFC") {
                showReEnrollForm = false
                renderActiveTab()
            })
        }
        contentContainer.addView(form)
    }

    private fun enrollGateway(serverUrl: String, code: String, name: String) {
        if (serverUrl.isBlank() || code.isBlank()) {
            toast("Server URL and TEL-... enrollment code are required.")
            return
        }
        val cleanUrl = serverUrl.trimEnd('/')
        scope.launch {
            val result = withContext(Dispatchers.IO) {
                runCatching {
                    val sims = SimInspector.listActiveSims(this@MainActivity)
                    val body = JSONObject().apply {
                        put("enrollment_token", code.uppercase())
                        put("name", name.ifBlank { "${Build.MANUFACTURER} ${Build.MODEL}" })
                        put("manufacturer", Build.MANUFACTURER)
                        put("model", Build.MODEL)
                        put("os_version", Build.VERSION.RELEASE)
                        put("app_version", BuildConfig.VERSION_NAME)
                        put("root_status", if (PersistentRootShell.isRooted()) "rooted" else "unrooted")
                        put("is_default_sms_app", SmsDeleter.isDefaultSmsApp(this@MainActivity))
                        put("battery_pct", 100)
                        put("network_type", "WIFI")
                        put("sims", SimInspector.toJsonArray(sims))
                    }
                    val req = Request.Builder()
                        .url("$cleanUrl/api/v1/gateway/enroll")
                        .post(body.toString().toRequestBody("application/json".toMediaType()))
                        .build()
                    http.newCall(req).execute().use { resp ->
                        val txt = resp.body?.string() ?: "{}"
                        val j = JSONObject(txt)
                        if (!resp.isSuccessful) error(j.optString("error", "HTTP ${resp.code}"))
                        j
                    }
                }
            }
            result.onSuccess { j ->
                prefs.serverUrl = cleanUrl
                prefs.gatewayId = j.getString("gateway_id")
                prefs.gatewaySecret = j.getString("gateway_secret")
                prefs.poolId = j.optString("pool_id")
                prefs.gatewayName = name.ifBlank { "${Build.MANUFACTURER} ${Build.MODEL}" }
                showReEnrollForm = false
                GatewayLiveState.log("Enrolled gateway ${prefs.gatewayId}")
                TelephonyGatewayService.start(this@MainActivity)
                toast("Enrolled successfully! Connecting gateway...")
                activeTab = "GATEWAY"
                refreshUI()
            }.onFailure { err ->
                toast("Enrollment failed: ${err.message}")
            }
        }
    }

    private fun requestAllPermissions() {
        val list = mutableListOf(
            Manifest.permission.SEND_SMS,
            Manifest.permission.RECEIVE_SMS,
            Manifest.permission.READ_SMS,
            Manifest.permission.READ_PHONE_STATE,
            Manifest.permission.READ_PHONE_NUMBERS,
        )
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            list.add(Manifest.permission.POST_NOTIFICATIONS)
        }
        permLauncher.launch(list.toTypedArray())
    }

    private fun requestDefaultSmsRole() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val rm = getSystemService(RoleManager::class.java)
            if (rm != null && rm.isRoleAvailable(RoleManager.ROLE_SMS) && !rm.isRoleHeld(RoleManager.ROLE_SMS)) {
                roleLauncher.launch(rm.createRequestRoleIntent(RoleManager.ROLE_SMS))
                return
            }
        }
        @Suppress("DEPRECATION")
        val intent = Intent(Telephony.Sms.Intents.ACTION_CHANGE_DEFAULT).apply {
            putExtra(Telephony.Sms.Intents.EXTRA_PACKAGE_NAME, packageName)
        }
        roleLauncher.launch(intent)
    }

    private fun checkUpdate() {
        toast("Checking GitHub releases...")
        scope.launch {
            val info = AppUpdater.checkLatest(prefs.serverUrl)
            if (info == null) {
                toast("Could not reach update server.")
                return@launch
            }
            if (!info.isNewer) {
                toast("Up to date (v${BuildConfig.VERSION_NAME}).")
                return@launch
            }
            toast("Downloading v${info.version}...")
            val (_, msg) = AppUpdater.downloadAndInstall(this@MainActivity, info.apkUrl)
            toast(msg)
        }
    }

    private fun toast(msg: String) = Toast.makeText(this, msg, Toast.LENGTH_LONG).show()
}
