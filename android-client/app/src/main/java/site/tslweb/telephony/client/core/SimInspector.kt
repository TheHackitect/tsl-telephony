package site.tslweb.telephony.client.core

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import android.telephony.SubscriptionManager
import android.telephony.TelephonyManager
import androidx.core.content.ContextCompat
import org.json.JSONArray
import org.json.JSONObject

data class SimCardInfo(
    val slotIndex: Int, // 1-based (1 or 2)
    val subscriptionId: Int,
    val carrierName: String,
    val phoneNumber: String,
    val mcc: String,
    val mnc: String,
    val signalDbm: Int,
)

object SimInspector {
    fun listActiveSims(context: Context): List<SimCardInfo> {
        val result = mutableListOf<SimCardInfo>()
        val hasPhoneState = ContextCompat.checkSelfPermission(context, Manifest.permission.READ_PHONE_STATE) == PackageManager.PERMISSION_GRANTED
        if (!hasPhoneState) return result

        val sm = context.getSystemService(Context.TELEPHONY_SUBSCRIPTION_SERVICE) as? SubscriptionManager ?: return result
        val tm = context.getSystemService(Context.TELEPHONY_SERVICE) as? TelephonyManager

        val subs = runCatching { sm.activeSubscriptionInfoList }.getOrNull().orEmpty()
        for (sub in subs.sortedBy { it.simSlotIndex }) {
            val slot1Based = if (sub.simSlotIndex >= 0) sub.simSlotIndex + 1 else 1
            val carrier = (sub.carrierName ?: sub.displayName ?: "SIM $slot1Based").toString().trim()
            val number = runCatching {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                    sm.getPhoneNumber(sub.subscriptionId)
                } else {
                    @Suppress("DEPRECATION")
                    sub.number ?: ""
                }
            }.getOrDefault("")

            val mcc = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) sub.mccString ?: "" else ""
            val mnc = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) sub.mncString ?: "" else ""

            val signalDbm = runCatching {
                val subTm = tm?.createForSubscriptionId(sub.subscriptionId)
                subTm?.signalStrength?.cellSignalStrengths?.firstOrNull()?.dbm ?: 0
            }.getOrDefault(0)

            result.add(
                SimCardInfo(
                    slotIndex = slot1Based,
                    subscriptionId = sub.subscriptionId,
                    carrierName = carrier.ifBlank { "SIM $slot1Based" },
                    phoneNumber = number,
                    mcc = mcc,
                    mnc = mnc,
                    signalDbm = signalDbm,
                ),
            )
        }
        return result
    }

    fun toJsonArray(sims: List<SimCardInfo>): JSONArray {
        val arr = JSONArray()
        for (s in sims) {
            arr.put(
                JSONObject().apply {
                    put("slot_index", s.slotIndex)
                    put("subscription_id", s.subscriptionId)
                    put("carrier_name", s.carrierName)
                    put("phone_number", s.phoneNumber)
                    put("mcc", s.mcc)
                    put("mnc", s.mnc)
                    put("signal_dbm", s.signalDbm)
                    put("enabled", true)
                },
            )
        }
        return arr
    }

    fun resolveSlotForSubId(context: Context, subId: Int): Int {
        if (subId <= 0) return 1
        return listActiveSims(context).firstOrNull { it.subscriptionId == subId }?.slotIndex ?: 1
    }
}
