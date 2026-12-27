package site.tslweb.telephony.client.ui

import android.Manifest
import android.app.AlertDialog
import android.app.role.RoleManager
import android.content.BroadcastReceiver
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.PowerManager
import android.provider.ContactsContract
import android.provider.Settings
import android.provider.Telephony
import android.text.Editable
import android.text.TextWatcher
import android.view.Gravity
import android.view.View
import android.widget.Button
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import androidx.activity.OnBackPressedCallback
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
import site.tslweb.telephony.client.core.SimCardInfo
import site.tslweb.telephony.client.core.SimInspector
import site.tslweb.telephony.client.core.SmsDeleter
import site.tslweb.telephony.client.core.SmsNotifier
import site.tslweb.telephony.client.core.SmsRepository
import site.tslweb.telephony.client.core.TelephonyPrefs
import site.tslweb.telephony.client.service.GatewayLiveState
import site.tslweb.telephony.client.service.TelephonyGatewayService
import java.util.concurrent.TimeUnit

/**
 * TSL Telephony v1.1.0 — Full Standard Android SMS App + Integrated Multi-SIM Gateway Console.
 * Launches directly into SMS Messaging (no local password lock) and requests Default SMS App Role.
 */
class MainActivity : AppCompatActivity() {
    companion object {
        const val EXTRA_OPEN_ADDRESS = "extra_open_address"
        const val EXTRA_DRAFT_BODY = "extra_draft_body"
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private lateinit var prefs: TelephonyPrefs
    private val http = OkHttpClient.Builder().connectTimeout(15, TimeUnit.SECONDS).readTimeout(20, TimeUnit.SECONDS).build()

    // Navigation: MESSAGES (primary SMS app) | CONTACTS | TSL_SYSTEM (gateway/sims/logs/server)
    private var mainTab = "MESSAGES"
    private var systemSubTab = "GATEWAY" // GATEWAY | SIMS | LOGS | SERVER
    private var activeChatAddress: String? = null
    private var composeDraftBody: String = ""
    private var showNewMessageComposer = false
    private var showReEnrollForm = false
    private var selectedSubId: Int = -1
    private var msgSearchQuery: String = ""
    private var contactSearchQuery: String = ""
    private var promptedDefaultRoleThisSession = false

    private lateinit var rootContainer: LinearLayout
    private lateinit var bodyContainer: LinearLayout
    private lateinit var chatMessagesContainer: LinearLayout
    private var chatScrollView: ScrollView? = null

    private val permLauncher = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        SmsRepository.clearContactCache()
        renderScreen()
        if (prefs.isEnrolled) TelephonyGatewayService.triggerSync(this)
    }

    private val roleLauncher = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        renderScreen()
        if (prefs.isEnrolled) TelephonyGatewayService.triggerSync(this)
    }

    private val liveListener: () -> Unit = {
        runOnUiThread {
            if (mainTab == "TSL_SYSTEM" && activeChatAddress == null && !showNewMessageComposer) {
                renderScreen()
            }
        }
    }

    private val smsDbReceiver = object : BroadcastReceiver() {
        override fun onReceive(context: Context?, intent: Intent?) {
            runOnUiThread {
                if (activeChatAddress != null) {
                    reloadActiveChatBubbles()
                } else if (mainTab == "MESSAGES" && !showNewMessageComposer) {
                    renderScreen()
                }
            }
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        prefs = TelephonyPrefs(this)
        SmsNotifier.ensureChannel(this)
        if (prefs.isEnrolled) TelephonyGatewayService.start(this)

        rootContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(Color.parseColor("#050914"))
        }
        setContentView(rootContainer)

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                when {
                    activeChatAddress != null -> {
                        activeChatAddress = null
                        composeDraftBody = ""
                        renderScreen()
                    }
                    showNewMessageComposer -> {
                        showNewMessageComposer = false
                        renderScreen()
                    }
                    mainTab != "MESSAGES" -> {
                        mainTab = "MESSAGES"
                        renderScreen()
                    }
                    else -> finish()
                }
            }
        })

        handleLaunchIntent(intent)
        GatewayLiveState.addListener(liveListener)

        // Request required SMS + Contacts permissions on first launch, and prompt Default SMS Role
        if (!hasCoreSmsPermissions()) {
            requestAllPermissions()
        } else if (!SmsDeleter.isDefaultSmsApp(this) && !promptedDefaultRoleThisSession) {
            promptedDefaultRoleThisSession = true
            requestDefaultSmsRole()
        }

        renderScreen()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleLaunchIntent(intent)
        renderScreen()
    }

    override fun onResume() {
        super.onResume()
        SmsRepository.clearContactCache()
        val filter = IntentFilter(SmsRepository.ACTION_SMS_DB_CHANGED)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            registerReceiver(smsDbReceiver, filter, Context.RECEIVER_NOT_EXPORTED)
        } else {
            @Suppress("UnspecifiedRegisterReceiverFlag")
            registerReceiver(smsDbReceiver, filter)
        }
        renderScreen()
    }

    override fun onPause() {
        super.onPause()
        runCatching { unregisterReceiver(smsDbReceiver) }
    }

    override fun onDestroy() {
        super.onDestroy()
        GatewayLiveState.removeListener(liveListener)
        scope.cancel()
    }

    private fun handleLaunchIntent(intent: Intent?) {
        val addr = intent?.getStringExtra(EXTRA_OPEN_ADDRESS)?.trim().orEmpty()
        val draft = intent?.getStringExtra(EXTRA_DRAFT_BODY)?.trim().orEmpty()
        if (addr.isNotEmpty()) {
            mainTab = "MESSAGES"
            showNewMessageComposer = false
            activeChatAddress = addr
            composeDraftBody = draft
            SmsNotifier.cancelForAddress(this, addr)
            SmsRepository.markThreadRead(this, addr)
        }
    }

    private fun hasCoreSmsPermissions(): Boolean =
        ContextCompat.checkSelfPermission(this, Manifest.permission.READ_SMS) == PackageManager.PERMISSION_GRANTED &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.SEND_SMS) == PackageManager.PERMISSION_GRANTED &&
            ContextCompat.checkSelfPermission(this, Manifest.permission.RECEIVE_SMS) == PackageManager.PERMISSION_GRANTED

    private fun dp(v: Int): Int = (v * resources.displayMetrics.density).toInt()

    private fun cardBg(borderHex: String = "#1E293B", fillHex: String = "#0B1325", radiusDp: Int = 14): GradientDrawable =
        GradientDrawable().apply {
            cornerRadius = dp(radiusDp).toFloat()
            setColor(Color.parseColor(fillHex))
            setStroke(dp(1), Color.parseColor(borderHex))
        }

    private fun pillBg(hex: String, radiusDp: Int = 10): GradientDrawable =
        GradientDrawable().apply {
            cornerRadius = dp(radiusDp).toFloat()
            setColor(Color.parseColor(hex))
        }

    private fun styledInput(hintText: String, prefill: String = ""): EditText =
        EditText(this).apply {
            hint = hintText
            setText(prefill)
            setTextColor(Color.parseColor("#F1F5F9"))
            setHintTextColor(Color.parseColor("#64748B"))
            textSize = 13.5f
            setPadding(dp(12), dp(10), dp(12), dp(10))
            background = cardBg("#334155", "#020617", 10)
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = dp(8) }
        }

    private fun styledButton(label: String, bgHex: String = "#06B6D4", textHex: String = "#040914", onClick: () -> Unit): Button =
        Button(this).apply {
            text = label
            isAllCaps = false
            textSize = 12.5f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor(textHex))
            background = pillBg(bgHex)
            setPadding(dp(14), dp(10), dp(14), dp(10))
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = dp(6) }
            setOnClickListener { onClick() }
        }

    private fun renderScreen() {
        rootContainer.removeAllViews()

        // If inside a specific SMS conversation thread, render full native Chat screen
        val chatAddr = activeChatAddress
        if (chatAddr != null) {
            renderChatScreen(chatAddr)
            return
        }

        // If composing a brand-new SMS
        if (showNewMessageComposer) {
            renderNewMessageScreen()
            return
        }

        // Top App Bar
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
            text = when (mainTab) {
                "MESSAGES" -> "TSL Messages"
                "CONTACTS" -> "Contacts"
                else -> "TSL Telephony System"
            }
            textSize = 18f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#F8FAFC"))
        })
        titleCol.addView(TextView(this).apply {
            text = if (prefs.isEnrolled) {
                "Gateway: ${if (GatewayLiveState.connected) "ONLINE" else GatewayLiveState.statusText} • v${BuildConfig.VERSION_NAME}"
            } else {
                "SMS App & Telephony Gateway • v${BuildConfig.VERSION_NAME}"
            }
            textSize = 10.5f
            setTextColor(Color.parseColor(if (GatewayLiveState.connected) "#34D399" else "#94A3B8"))
        })
        header.addView(titleCol)

        if (mainTab == "MESSAGES") {
            header.addView(TextView(this).apply {
                text = "+ NEW SMS"
                textSize = 11.5f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor("#040914"))
                background = pillBg("#06B6D4", 18)
                setPadding(dp(12), dp(7), dp(12), dp(7))
                setOnClickListener {
                    showNewMessageComposer = true
                    renderScreen()
                }
            })
        } else if (mainTab == "CONTACTS") {
            header.addView(TextView(this).apply {
                text = "+ ADD"
                textSize = 11.5f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor("#040914"))
                background = pillBg("#10B981", 18)
                setPadding(dp(12), dp(7), dp(12), dp(7))
                setOnClickListener { openSaveContactIntent("") }
            })
        }
        rootContainer.addView(header)

        // Default SMS App Requirement Banner (visible whenever not yet Default SMS App)
        if (!SmsDeleter.isDefaultSmsApp(this)) {
            val banner = LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setBackgroundColor(Color.parseColor("#1E293B"))
                setPadding(dp(14), dp(10), dp(14), dp(10))
            }
            banner.addView(TextView(this).apply {
                text = "Set TSL Telephony as your Default SMS App for full messaging, notifications & OTP auto-delete."
                textSize = 11.5f
                setTextColor(Color.parseColor("#FDE68A"))
                layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply { marginEnd = dp(8) }
            })
            banner.addView(TextView(this).apply {
                text = "SET DEFAULT"
                textSize = 11f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor("#040914"))
                background = pillBg("#F59E0B", 8)
                setPadding(dp(10), dp(6), dp(10), dp(6))
                setOnClickListener { requestDefaultSmsRole() }
            })
            rootContainer.addView(banner)
        }

        // Scrollable Body
        val scroll = ScrollView(this).apply {
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f)
        }
        bodyContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(12), dp(10), dp(12), dp(20))
        }
        scroll.addView(bodyContainer)
        rootContainer.addView(scroll)

        when (mainTab) {
            "MESSAGES" -> renderMessagesInbox()
            "CONTACTS" -> renderContactsTab()
            else -> renderTslSystemTab()
        }

        // Bottom Primary Navigation Bar (Messages | Contacts | TSL System)
        val bottomNav = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            setBackgroundColor(Color.parseColor("#080F20"))
            setPadding(dp(8), dp(8), dp(8), dp(12))
        }
        val navItems = listOf(
            Triple("MESSAGES", "MESSAGES", "#06B6D4"),
            Triple("CONTACTS", "CONTACTS", "#10B981"),
            Triple("TSL_SYSTEM", "TSL SYSTEM", "#38BDF8"),
        )
        for ((key, lbl, accent) in navItems) {
            val active = mainTab == key
            bottomNav.addView(TextView(this).apply {
                text = lbl
                gravity = Gravity.CENTER
                textSize = 11.5f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor(if (active) "#040914" else "#94A3B8"))
                background = pillBg(if (active) accent else "#0F172A", 10)
                setPadding(dp(8), dp(10), dp(8), dp(10))
                layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginStart = dp(4); marginEnd = dp(4)
                }
                setOnClickListener {
                    mainTab = key
                    renderScreen()
                }
            })
        }
        rootContainer.addView(bottomNav)
    }

    // ==================== TAB 1: STANDARD SMS MESSAGES INBOX ====================

    private fun renderMessagesInbox() {
        if (!hasCoreSmsPermissions()) {
            bodyContainer.addView(TextView(this).apply {
                text = "SMS & Contacts permissions are required to load and send text messages."
                textSize = 13f
                setTextColor(Color.parseColor("#CBD5E1"))
                setPadding(dp(6), dp(12), dp(6), dp(8))
            })
            bodyContainer.addView(styledButton("Grant SMS & Contacts Permissions", "#06B6D4") { requestAllPermissions() })
            return
        }

        // Search input
        val searchBox = styledInput("Search conversations, contacts, or message text...", msgSearchQuery)
        val listHolder = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        bodyContainer.addView(searchBox)
        bodyContainer.addView(listHolder)

        fun populateThreads(q: String) {
            listHolder.removeAllViews()
            scope.launch(Dispatchers.IO) {
                val threads = SmsRepository.listThreads(this@MainActivity, q)
                withContext(Dispatchers.Main) {
                    listHolder.removeAllViews()
                    if (threads.isEmpty()) {
                        listHolder.addView(TextView(this@MainActivity).apply {
                            text = if (q.isBlank()) "No SMS conversations yet. Tap '+ NEW SMS' to start messaging." else "No messages matching \"$q\"."
                            textSize = 12.5f
                            setTextColor(Color.parseColor("#64748B"))
                            gravity = Gravity.CENTER
                            setPadding(dp(16), dp(36), dp(16), dp(36))
                        })
                        return@withContext
                    }
                    for (t in threads) {
                        val row = LinearLayout(this@MainActivity).apply {
                            orientation = LinearLayout.HORIZONTAL
                            gravity = Gravity.CENTER_VERTICAL
                            background = cardBg(if (t.unreadCount > 0) "#0891B2" else "#1E293B", "#0B1325", 12)
                            setPadding(dp(12), dp(11), dp(12), dp(11))
                            layoutParams = LinearLayout.LayoutParams(
                                LinearLayout.LayoutParams.MATCH_PARENT,
                                LinearLayout.LayoutParams.WRAP_CONTENT,
                            ).apply { bottomMargin = dp(8) }
                            setOnClickListener {
                                activeChatAddress = t.address
                                composeDraftBody = ""
                                SmsNotifier.cancelForAddress(this@MainActivity, t.address)
                                SmsRepository.markThreadRead(this@MainActivity, t.address)
                                renderScreen()
                            }
                            setOnLongClickListener {
                                confirmDeleteThread(t.address, t.displayName)
                                true
                            }
                        }

                        // Avatar circle
                        val initial = t.displayName.firstOrNull { it.isLetterOrDigit() }?.uppercaseChar()?.toString() ?: "#"
                        row.addView(TextView(this@MainActivity).apply {
                            text = initial
                            gravity = Gravity.CENTER
                            textSize = 15f
                            setTypeface(null, Typeface.BOLD)
                            setTextColor(Color.parseColor("#040914"))
                            background = pillBg(if (t.isSavedContact) "#06B6D4" else "#64748B", 24)
                            layoutParams = LinearLayout.LayoutParams(dp(42), dp(42)).apply { marginEnd = dp(12) }
                        })

                        val mid = LinearLayout(this@MainActivity).apply {
                            orientation = LinearLayout.VERTICAL
                            layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
                        }
                        val topLine = LinearLayout(this@MainActivity).apply {
                            orientation = LinearLayout.HORIZONTAL
                            gravity = Gravity.CENTER_VERTICAL
                        }
                        topLine.addView(TextView(this@MainActivity).apply {
                            text = t.displayName
                            textSize = 14f
                            setTypeface(null, Typeface.BOLD)
                            setTextColor(Color.parseColor("#F8FAFC"))
                            maxLines = 1
                            layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
                        })
                        topLine.addView(TextView(this@MainActivity).apply {
                            text = SmsRepository.formatShortTimestamp(t.lastDateMs)
                            textSize = 10.5f
                            setTextColor(Color.parseColor(if (t.unreadCount > 0) "#22D3EE" else "#64748B"))
                        })
                        mid.addView(topLine)

                        val botLine = LinearLayout(this@MainActivity).apply {
                            orientation = LinearLayout.HORIZONTAL
                            gravity = Gravity.CENTER_VERTICAL
                            setPadding(0, dp(3), 0, 0)
                        }
                        botLine.addView(TextView(this@MainActivity).apply {
                            text = t.lastBody.replace("\n", " ")
                            textSize = 12f
                            maxLines = 2
                            setTextColor(Color.parseColor(if (t.unreadCount > 0) "#E2E8F0" else "#94A3B8"))
                            layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
                        })
                        if (t.unreadCount > 0) {
                            botLine.addView(TextView(this@MainActivity).apply {
                                text = t.unreadCount.toString()
                                textSize = 10.5f
                                setTypeface(null, Typeface.BOLD)
                                setTextColor(Color.parseColor("#040914"))
                                background = pillBg("#22D3EE", 12)
                                setPadding(dp(7), dp(2), dp(7), dp(2))
                                layoutParams = LinearLayout.LayoutParams(
                                    LinearLayout.LayoutParams.WRAP_CONTENT,
                                    LinearLayout.LayoutParams.WRAP_CONTENT,
                                ).apply { marginStart = dp(6) }
                            })
                        }
                        mid.addView(botLine)
                        row.addView(mid)
                        listHolder.addView(row)
                    }
                }
            }
        }

        populateThreads(msgSearchQuery)
        searchBox.addTextChangedListener(object : TextWatcher {
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {
                msgSearchQuery = s?.toString().orEmpty()
                populateThreads(msgSearchQuery)
            }
            override fun afterTextChanged(s: Editable?) {}
        })
    }

    // ==================== CONVERSATION CHAT THREAD SCREEN ====================

    private fun renderChatScreen(address: String) {
        val contact = SmsRepository.resolveContact(this, address)
        val sims = SimInspector.listActiveSims(this)
        if (selectedSubId <= 0 && sims.isNotEmpty()) selectedSubId = sims.first().subscriptionId

        // Chat Top Bar with Back, Name/Number, Save Contact / View Contact, Call, Delete
        val bar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setBackgroundColor(Color.parseColor("#080F20"))
            setPadding(dp(10), dp(12), dp(10), dp(12))
        }
        bar.addView(TextView(this).apply {
            text = "←"
            textSize = 20f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
            setPadding(dp(8), dp(4), dp(12), dp(4))
            setOnClickListener {
                activeChatAddress = null
                composeDraftBody = ""
                renderScreen()
            }
        })
        val infoCol = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
        }
        infoCol.addView(TextView(this).apply {
            text = contact.displayName
            textSize = 15f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#F8FAFC"))
            maxLines = 1
        })
        if (contact.isSaved) {
            infoCol.addView(TextView(this).apply {
                text = address
                textSize = 11f
                setTextColor(Color.parseColor("#94A3B8"))
            })
        }
        bar.addView(infoCol)

        // Save Contact OR View Contact button
        bar.addView(TextView(this).apply {
            text = if (contact.isSaved) "CONTACT" else "+ SAVE"
            textSize = 10.5f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#040914"))
            background = pillBg(if (contact.isSaved) "#38BDF8" else "#10B981", 8)
            setPadding(dp(8), dp(6), dp(8), dp(6))
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { marginEnd = dp(6) }
            setOnClickListener {
                if (contact.isSaved && contact.lookupUri != null) {
                    runCatching { startActivity(Intent(Intent.ACTION_VIEW, contact.lookupUri)) }
                } else {
                    openSaveContactIntent(address)
                }
            }
        })
        // Call button
        bar.addView(TextView(this).apply {
            text = "CALL"
            textSize = 10.5f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#E2E8F0"))
            background = pillBg("#1E293B", 8)
            setPadding(dp(8), dp(6), dp(8), dp(6))
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { marginEnd = dp(6) }
            setOnClickListener {
                runCatching { startActivity(Intent(Intent.ACTION_DIAL, Uri.parse("tel:$address"))) }
            }
        })
        // Delete thread
        bar.addView(TextView(this).apply {
            text = "DEL"
            textSize = 10.5f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#FCA5A5"))
            background = pillBg("#450A0A", 8)
            setPadding(dp(8), dp(6), dp(8), dp(6))
            setOnClickListener { confirmDeleteThread(address, contact.displayName) }
        })
        rootContainer.addView(bar)

        // Scrollable chat bubbles
        val scroll = ScrollView(this).apply {
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f)
        }
        chatScrollView = scroll
        chatMessagesContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(12), dp(12), dp(12), dp(12))
        }
        scroll.addView(chatMessagesContainer)
        rootContainer.addView(scroll)
        reloadActiveChatBubbles()

        // SIM Selector Strip (if Dual-SIM detected)
        if (sims.size > 1) {
            rootContainer.addView(buildSimSelectorBar(sims))
        }

        // Reply Input Composer
        val composer = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setBackgroundColor(Color.parseColor("#080F20"))
            setPadding(dp(10), dp(8), dp(10), dp(12))
        }
        val input = EditText(this).apply {
            hint = "Text message..."
            setText(composeDraftBody)
            setTextColor(Color.parseColor("#F8FAFC"))
            setHintTextColor(Color.parseColor("#64748B"))
            textSize = 14f
            maxLines = 4
            background = cardBg("#334155", "#020617", 20)
            setPadding(dp(14), dp(10), dp(14), dp(10))
            layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply { marginEnd = dp(8) }
        }
        val sendBtn = TextView(this).apply {
            text = "SEND"
            textSize = 12f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#040914"))
            background = pillBg("#06B6D4", 20)
            setPadding(dp(16), dp(11), dp(16), dp(11))
            setOnClickListener {
                val txt = input.text.toString().trim()
                if (txt.isEmpty()) return@setOnClickListener
                val (ok, msg) = TelephonyGatewayService.sendDirectUserSms(this@MainActivity, address, txt, selectedSubId)
                if (ok) {
                    input.setText("")
                    composeDraftBody = ""
                    reloadActiveChatBubbles()
                } else {
                    toast(msg)
                }
            }
        }
        composer.addView(input)
        composer.addView(sendBtn)
        rootContainer.addView(composer)
    }

    private fun reloadActiveChatBubbles() {
        val addr = activeChatAddress ?: return
        if (!::chatMessagesContainer.isInitialized) return
        scope.launch(Dispatchers.IO) {
            val items = SmsRepository.listThreadMessages(this@MainActivity, addr)
            withContext(Dispatchers.Main) {
                chatMessagesContainer.removeAllViews()
                if (items.isEmpty()) {
                    chatMessagesContainer.addView(TextView(this@MainActivity).apply {
                        text = "Start a conversation with $addr"
                        gravity = Gravity.CENTER
                        textSize = 12.5f
                        setTextColor(Color.parseColor("#64748B"))
                        setPadding(dp(16), dp(40), dp(16), dp(40))
                    })
                    return@withContext
                }
                for (m in items) {
                    val row = LinearLayout(this@MainActivity).apply {
                        orientation = LinearLayout.HORIZONTAL
                        gravity = if (m.isSent) Gravity.END else Gravity.START
                        layoutParams = LinearLayout.LayoutParams(
                            LinearLayout.LayoutParams.MATCH_PARENT,
                            LinearLayout.LayoutParams.WRAP_CONTENT,
                        ).apply { bottomMargin = dp(8) }
                    }
                    val bubble = LinearLayout(this@MainActivity).apply {
                        orientation = LinearLayout.VERTICAL
                        background = cardBg(
                            if (m.isSent) "#0891B2" else "#1E293B",
                            if (m.isSent) "#0E3A4D" else "#111B30",
                            14,
                        )
                        setPadding(dp(12), dp(9), dp(12), dp(8))
                        layoutParams = LinearLayout.LayoutParams(
                            LinearLayout.LayoutParams.WRAP_CONTENT,
                            LinearLayout.LayoutParams.WRAP_CONTENT,
                        ).apply {
                            if (m.isSent) marginStart = dp(48) else marginEnd = dp(48)
                        }
                        setOnLongClickListener {
                            AlertDialog.Builder(this@MainActivity)
                                .setTitle("Message Options")
                                .setItems(arrayOf("Copy Text", "Delete Message")) { _, which ->
                                    if (which == 0) {
                                        val cm = getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                                        cm.setPrimaryClip(ClipData.newPlainText("SMS", m.body))
                                        toast("Copied to clipboard")
                                    } else {
                                        val ok = SmsRepository.deleteMessage(this@MainActivity, m.id)
                                        toast(if (ok) "Message deleted" else "Set as Default SMS App to delete messages")
                                        reloadActiveChatBubbles()
                                    }
                                }
                                .show()
                            true
                        }
                    }
                    bubble.addView(TextView(this@MainActivity).apply {
                        text = m.body
                        textSize = 14f
                        setTextColor(Color.parseColor("#F8FAFC"))
                    })
                    bubble.addView(TextView(this@MainActivity).apply {
                        text = SmsRepository.formatShortTimestamp(m.dateMs)
                        textSize = 10f
                        setTextColor(Color.parseColor("#94A3B8"))
                        gravity = Gravity.END
                        setPadding(0, dp(4), 0, 0)
                    })
                    row.addView(bubble)
                    chatMessagesContainer.addView(row)
                }
                chatScrollView?.post { chatScrollView?.fullScroll(View.FOCUS_DOWN) }
            }
        }
    }

    private fun buildSimSelectorBar(sims: List<SimCardInfo>): LinearLayout {
        val bar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            setBackgroundColor(Color.parseColor("#0B1325"))
            setPadding(dp(10), dp(6), dp(10), dp(6))
        }
        bar.addView(TextView(this).apply {
            text = "Send via: "
            textSize = 11f
            setTextColor(Color.parseColor("#94A3B8"))
            gravity = Gravity.CENTER_VERTICAL
            setPadding(0, 0, dp(6), 0)
        })
        for (s in sims) {
            val active = selectedSubId == s.subscriptionId
            bar.addView(TextView(this).apply {
                text = "SIM ${s.slotIndex} (${s.carrierName})"
                textSize = 11f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor(if (active) "#040914" else "#CBD5E1"))
                background = pillBg(if (active) "#06B6D4" else "#1E293B", 8)
                setPadding(dp(10), dp(5), dp(10), dp(5))
                layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { marginEnd = dp(6) }
                setOnClickListener {
                    selectedSubId = s.subscriptionId
                    renderScreen()
                }
            })
        }
        return bar
    }

    // ==================== NEW MESSAGE COMPOSER SCREEN ====================

    private fun renderNewMessageScreen() {
        val bar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setBackgroundColor(Color.parseColor("#080F20"))
            setPadding(dp(12), dp(14), dp(12), dp(12))
        }
        bar.addView(TextView(this).apply {
            text = "← Cancel"
            textSize = 13f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
            setPadding(dp(4), dp(4), dp(14), dp(4))
            setOnClickListener {
                showNewMessageComposer = false
                renderScreen()
            }
        })
        bar.addView(TextView(this).apply {
            text = "New Message"
            textSize = 16f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#F8FAFC"))
        })
        rootContainer.addView(bar)

        val scroll = ScrollView(this).apply {
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f)
        }
        val col = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(14), dp(14), dp(14), dp(24))
        }
        scroll.addView(col)
        rootContainer.addView(scroll)

        val toInput = styledInput("Recipient phone number (e.g. +23480...)")
        val msgInput = styledInput("Write SMS message...").apply { minLines = 3 }
        val sims = SimInspector.listActiveSims(this)
        if (selectedSubId <= 0 && sims.isNotEmpty()) selectedSubId = sims.first().subscriptionId

        col.addView(toInput)
        if (sims.size > 1) col.addView(buildSimSelectorBar(sims))
        col.addView(msgInput)
        col.addView(styledButton("Send SMS", "#06B6D4") {
            val to = toInput.text.toString().trim()
            val txt = msgInput.text.toString().trim()
            val (ok, res) = TelephonyGatewayService.sendDirectUserSms(this, to, txt, selectedSubId)
            if (ok) {
                showNewMessageComposer = false
                activeChatAddress = to
                renderScreen()
            } else {
                toast(res)
            }
        })

        // Quick pick from Contacts
        col.addView(TextView(this).apply {
            text = "QUICK PICK FROM CONTACTS"
            textSize = 11f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#38BDF8"))
            setPadding(0, dp(18), 0, dp(8))
        })
        val contacts = SmsRepository.listContacts(this, "", 60)
        for (c in contacts) {
            col.addView(LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                background = cardBg("#1E293B", "#0B1325", 10)
                setPadding(dp(12), dp(9), dp(12), dp(9))
                layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(6) }
                addView(TextView(this@MainActivity).apply {
                    text = c.name
                    textSize = 13.5f
                    setTypeface(null, Typeface.BOLD)
                    setTextColor(Color.parseColor("#F8FAFC"))
                })
                addView(TextView(this@MainActivity).apply {
                    text = c.number
                    textSize = 11.5f
                    setTextColor(Color.parseColor("#94A3B8"))
                })
                setOnClickListener {
                    toInput.setText(c.number)
                    msgInput.requestFocus()
                }
            })
        }
    }

    // ==================== TAB 2: CONTACTS DIRECTORY ====================

    private fun renderContactsTab() {
        val hasContacts = ContextCompat.checkSelfPermission(this, Manifest.permission.READ_CONTACTS) == PackageManager.PERMISSION_GRANTED
        if (!hasContacts) {
            bodyContainer.addView(TextView(this).apply {
                text = "Grant Contacts permission to view, search, and save phone contacts."
                textSize = 13f
                setTextColor(Color.parseColor("#CBD5E1"))
                setPadding(dp(4), dp(12), dp(4), dp(8))
            })
            bodyContainer.addView(styledButton("Grant Contacts Permission", "#10B981") { requestAllPermissions() })
            return
        }

        val searchBox = styledInput("Search contacts by name or phone number...", contactSearchQuery)
        val holder = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        bodyContainer.addView(searchBox)
        bodyContainer.addView(holder)

        fun populateContacts(q: String) {
            scope.launch(Dispatchers.IO) {
                val list = SmsRepository.listContacts(this@MainActivity, q)
                withContext(Dispatchers.Main) {
                    holder.removeAllViews()
                    if (list.isEmpty()) {
                        holder.addView(TextView(this@MainActivity).apply {
                            text = "No matching contacts found."
                            textSize = 12.5f
                            setTextColor(Color.parseColor("#64748B"))
                            gravity = Gravity.CENTER
                            setPadding(dp(16), dp(30), dp(16), dp(30))
                        })
                        return@withContext
                    }
                    for (c in list) {
                        val row = LinearLayout(this@MainActivity).apply {
                            orientation = LinearLayout.HORIZONTAL
                            gravity = Gravity.CENTER_VERTICAL
                            background = cardBg("#1E293B", "#0B1325", 12)
                            setPadding(dp(12), dp(10), dp(12), dp(10))
                            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(7) }
                            setOnClickListener {
                                activeChatAddress = c.number
                                mainTab = "MESSAGES"
                                renderScreen()
                            }
                        }
                        val col = LinearLayout(this@MainActivity).apply {
                            orientation = LinearLayout.VERTICAL
                            layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f)
                        }
                        col.addView(TextView(this@MainActivity).apply {
                            text = c.name
                            textSize = 14f
                            setTypeface(null, Typeface.BOLD)
                            setTextColor(Color.parseColor("#F8FAFC"))
                        })
                        col.addView(TextView(this@MainActivity).apply {
                            text = c.number
                            textSize = 12f
                            setTextColor(Color.parseColor("#94A3B8"))
                        })
                        row.addView(col)
                        row.addView(TextView(this@MainActivity).apply {
                            text = "SMS"
                            textSize = 11f
                            setTypeface(null, Typeface.BOLD)
                            setTextColor(Color.parseColor("#040914"))
                            background = pillBg("#06B6D4", 8)
                            setPadding(dp(10), dp(6), dp(10), dp(6))
                        })
                        holder.addView(row)
                    }
                }
            }
        }

        populateContacts(contactSearchQuery)
        searchBox.addTextChangedListener(object : TextWatcher {
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) {}
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) {
                contactSearchQuery = s?.toString().orEmpty()
                populateContacts(contactSearchQuery)
            }
            override fun afterTextChanged(s: Editable?) {}
        })
    }

    // ==================== TAB 3: TSL TELEPHONY SYSTEM (GATEWAY / SIMS / LOGS / SERVER) ====================

    private fun renderTslSystemTab() {
        val subBar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(12) }
        }
        for (st in listOf("GATEWAY", "SIMS", "LOGS", "SERVER")) {
            val active = systemSubTab == st
            subBar.addView(TextView(this).apply {
                text = st
                gravity = Gravity.CENTER
                textSize = 11f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor(if (active) "#040914" else "#CBD5E1"))
                background = pillBg(if (active) "#06B6D4" else "#1E293B", 8)
                setPadding(dp(6), dp(8), dp(6), dp(8))
                layoutParams = LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply { marginStart = dp(2); marginEnd = dp(2) }
                setOnClickListener {
                    systemSubTab = st
                    renderScreen()
                }
            })
        }
        bodyContainer.addView(subBar)

        when (systemSubTab) {
            "GATEWAY" -> renderGatewayControlPanel()
            "SIMS" -> renderSimsPanel()
            "LOGS" -> renderLogsPanel()
            "SERVER" -> renderServerPanel()
        }
    }

    private fun renderGatewayControlPanel() {
        val isDefSms = SmsDeleter.isDefaultSmsApp(this)
        val rooted = PersistentRootShell.isRooted()

        val statCard = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            background = cardBg("#0891B2", "#0B1325")
            setPadding(dp(16), dp(14), dp(16), dp(14))
            layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(12) }
        }
        statCard.addView(TextView(this).apply {
            text = "TSL TELEPHONY GATEWAY TELEMETRY"
            textSize = 11f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
        })
        statCard.addView(TextView(this).apply {
            text = "API Sent: ${prefs.sentCount}   •   Synced Inbound: ${prefs.inboundCount}   •   OTPs Purged: ${prefs.deletedCount}"
            textSize = 13.5f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#F8FAFC"))
            setPadding(0, dp(6), 0, dp(4))
        })
        statCard.addView(TextView(this).apply {
            text = "Uplink: ${GatewayLiveState.statusText} • Default SMS App: ${if (isDefSms) "ACTIVE" else "NO"} • Root: ${if (rooted) "YES" else "NO"}"
            textSize = 11f
            setTextColor(Color.parseColor("#94A3B8"))
        })
        bodyContainer.addView(statCard)

        val capCard = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            background = cardBg()
            setPadding(dp(16), dp(14), dp(16), dp(14))
        }
        capCard.addView(TextView(this).apply {
            text = "SYSTEM CONTROLS & OTP AUTO-DELETION"
            textSize = 11f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#10B981"))
        })
        capCard.addView(TextView(this).apply {
            text = if (isDefSms || rooted) {
                "✓ Instant OTP Auto-Deletion ACTIVE (${if (isDefSms) "Default SMS App Role" else "Persistent Root Shell"})."
            } else {
                "⚠ Set as Default SMS App below for full native messaging + instant OTP auto-delete."
            }
            textSize = 12f
            setTextColor(Color.parseColor(if (isDefSms || rooted) "#34D399" else "#FBBF24"))
            setPadding(0, dp(6), 0, dp(8))
        })
        if (!isDefSms) {
            capCard.addView(styledButton("Set as Default SMS App", "#10B981") { requestDefaultSmsRole() })
        }
        capCard.addView(styledButton("Grant SMS, Contacts & Dual-SIM Permissions", "#06B6D4") { requestAllPermissions() })
        val pm = getSystemService(POWER_SERVICE) as PowerManager
        if (!pm.isIgnoringBatteryOptimizations(packageName)) {
            capCard.addView(styledButton("Disable Battery Optimization (24/7 Uptime)", "#334155", "#F8FAFC") {
                runCatching { startActivity(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:$packageName"))) }
            })
        }
        capCard.addView(styledButton("Sync SIM Telemetry & Reconnect Gateway", "#1E293B", "#22D3EE") {
            if (prefs.isEnrolled) {
                TelephonyGatewayService.triggerSync(this)
                toast("Syncing dual-SIM status with server...")
            } else {
                systemSubTab = "SERVER"
                renderScreen()
            }
        })
        bodyContainer.addView(capCard)
    }

    private fun renderSimsPanel() {
        val sims = SimInspector.listActiveSims(this)
        if (sims.isEmpty()) {
            bodyContainer.addView(TextView(this).apply {
                text = "No active SIM slots detected (or READ_PHONE_STATE permission pending)."
                textSize = 12.5f
                setTextColor(Color.parseColor("#94A3B8"))
            })
            bodyContainer.addView(styledButton("Grant Phone/SIM Permissions") { requestAllPermissions() })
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
                text = "Number: ${s.phoneNumber.ifBlank { "Carrier-hidden (editable in Web Admin)" }}\nSub ID: ${s.subscriptionId} • MCC/MNC: ${s.mcc}/${s.mnc} • Signal: ${if (s.signalDbm != 0) "${s.signalDbm} dBm" else "N/A"}"
                textSize = 11.5f
                setTextColor(Color.parseColor("#94A3B8"))
                setPadding(0, dp(4), 0, 0)
            })
            bodyContainer.addView(c)
        }
    }

    private fun renderLogsPanel() {
        bodyContainer.addView(TextView(this).apply {
            text = if (GatewayLiveState.logs.isEmpty()) "No gateway activity logged yet." else GatewayLiveState.logs.joinToString("\n")
            textSize = 11f
            typeface = Typeface.MONOSPACE
            setTextColor(Color.parseColor("#CBD5E1"))
            background = cardBg("#1E293B", "#020617")
            setPadding(dp(12), dp(12), dp(12), dp(12))
        })
    }

    private fun renderServerPanel() {
        if (prefs.isEnrolled && !showReEnrollForm) {
            val card = LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                background = cardBg("#10B981", "#0B1325")
                setPadding(dp(16), dp(14), dp(16), dp(14))
            }
            card.addView(TextView(this).apply {
                text = "✓ ENROLLED IN TSL TELEPHONY POOL"
                textSize = 13f
                setTypeface(null, Typeface.BOLD)
                setTextColor(Color.parseColor("#34D399"))
            })
            card.addView(TextView(this).apply {
                text = "Server: ${prefs.serverUrl}\nName: ${prefs.gatewayName}\nGateway ID: ${prefs.gatewayId}\nPool ID: ${prefs.poolId}"
                textSize = 11f
                typeface = Typeface.MONOSPACE
                setTextColor(Color.parseColor("#CBD5E1"))
                setPadding(0, dp(8), 0, dp(8))
            })
            card.addView(styledButton("Check GitHub Releases & Self-Update", "#06B6D4") { checkUpdate() })
            card.addView(styledButton("Switch Server / Re-Enroll", "#334155", "#F8FAFC") {
                showReEnrollForm = true
                renderScreen()
            })
            bodyContainer.addView(card)
            return
        }

        val form = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            background = cardBg()
            setPadding(dp(16), dp(14), dp(16), dp(14))
        }
        form.addView(TextView(this).apply {
            text = "CONNECT TO TSL TELEPHONY SERVER"
            textSize = 13f
            setTypeface(null, Typeface.BOLD)
            setTextColor(Color.parseColor("#22D3EE"))
            setPadding(0, 0, 0, dp(8))
        })
        val urlIn = styledInput("Server URL (https://telephony.tslweb.site)", prefs.serverUrl.ifBlank { "https://telephony.tslweb.site" })
        val tokIn = styledInput("Enrollment Code (TEL-XXXX-XXXX-XXXX)")
        val nameIn = styledInput("Gateway Phone Name", "${Build.MANUFACTURER} ${Build.MODEL}")
        form.addView(urlIn)
        form.addView(tokIn)
        form.addView(nameIn)
        form.addView(styledButton("Connect & Enroll Phone Gateway", "#10B981") {
            enrollGateway(urlIn.text.toString().trim(), tokIn.text.toString().trim(), nameIn.text.toString().trim())
        })
        if (prefs.isEnrolled) {
            form.addView(styledButton("Cancel", "#334155", "#F8FAFC") {
                showReEnrollForm = false
                renderScreen()
            })
        }
        bodyContainer.addView(form)
    }

    // ==================== HELPERS ====================

    private fun openSaveContactIntent(phoneNumber: String) {
        val intent = Intent(ContactsContract.Intents.Insert.ACTION).apply {
            type = ContactsContract.RawContacts.CONTENT_TYPE
            if (phoneNumber.isNotBlank()) {
                putExtra(ContactsContract.Intents.Insert.PHONE, phoneNumber)
            }
        }
        runCatching { startActivity(intent) }.onFailure { toast("No contacts app available to save contact.") }
    }

    private fun confirmDeleteThread(address: String, displayName: String) {
        AlertDialog.Builder(this)
            .setTitle("Delete Conversation?")
            .setMessage("Delete all SMS messages with $displayName ($address)?")
            .setPositiveButton("Delete") { _, _ ->
                val ok = SmsRepository.deleteThread(this, address)
                toast(if (ok) "Conversation deleted" else "Set TSL Telephony as Default SMS App to delete threads")
                if (activeChatAddress == address) activeChatAddress = null
                renderScreen()
            }
            .setNegativeButton("Cancel", null)
            .show()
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
                toast("Enrolled successfully! Gateway connecting...")
                systemSubTab = "GATEWAY"
                renderScreen()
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
            Manifest.permission.READ_CONTACTS,
            Manifest.permission.WRITE_CONTACTS,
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
