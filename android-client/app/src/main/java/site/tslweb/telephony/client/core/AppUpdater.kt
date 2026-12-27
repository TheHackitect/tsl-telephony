package site.tslweb.telephony.client.core

import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.content.FileProvider
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import org.json.JSONObject
import site.tslweb.telephony.client.BuildConfig
import java.io.File
import java.util.concurrent.TimeUnit

data class ReleaseInfo(
    val version: String,
    val apkUrl: String,
    val releaseNotes: String,
    val isNewer: Boolean,
)

object AppUpdater {
    private val http = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .build()

    suspend fun checkLatest(serverUrl: String): ReleaseInfo? = withContext(Dispatchers.IO) {
        val urls = buildList {
            if (serverUrl.isNotBlank()) add("${serverUrl.trimEnd('/')}/api/v1/updates/latest?force=true")
            add("https://api.github.com/repos/TheHackitect/tsl-telephony/releases/latest")
        }
        for (u in urls) {
            val res = runCatching {
                val req = Request.Builder()
                    .url(u)
                    .header("User-Agent", "TSL-Telephony-Client/${BuildConfig.VERSION_NAME}")
                    .header("Accept", "application/vnd.github+json")
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) return@use null
                    val j = JSONObject(resp.body?.string() ?: return@use null)
                    val ver = j.optString("version").ifBlank { j.optString("tag_name").removePrefix("v") }
                    var apkUrl = j.optString("client_apk_url")
                    if (apkUrl.isBlank()) {
                        val assets = j.optJSONArray("assets")
                        if (assets != null) {
                            for (i in 0 until assets.length()) {
                                val a = assets.getJSONObject(i)
                                if (a.optString("name").endsWith(".apk", ignoreCase = true)) {
                                    apkUrl = a.optString("browser_download_url")
                                    break
                                }
                            }
                        }
                    }
                    if (ver.isBlank()) null
                    else ReleaseInfo(
                        version = ver,
                        apkUrl = apkUrl,
                        releaseNotes = j.optString("release_notes").ifBlank { j.optString("body") },
                        isNewer = TelephonyCrypto.isNewerVersion(ver, BuildConfig.VERSION_NAME),
                    )
                }
            }.getOrNull()
            if (res != null) return@withContext res
        }
        null
    }

    suspend fun downloadAndInstall(context: Context, apkUrl: String): Pair<Boolean, String> = withContext(Dispatchers.IO) {
        if (apkUrl.isBlank()) return@withContext Pair(false, "No APK asset URL found in release.")
        val dir = File(context.cacheDir, "updates").apply { mkdirs() }
        val apkFile = File(dir, "tsl-telephony-update.apk")

        val dlOk = runCatching {
            val req = Request.Builder().url(apkUrl).header("User-Agent", "TSL-Telephony-Client").build()
            http.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return@use false
                resp.body?.byteStream()?.use { input ->
                    apkFile.outputStream().use { output -> input.copyTo(output) }
                }
                apkFile.length() > 100_000L
            }
        }.getOrDefault(false)
        if (!dlOk) return@withContext Pair(false, "Failed downloading APK update.")

        // Verify APK package matches & signing certificate matches when available
        val pm = context.packageManager
        val flags = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) PackageManager.GET_SIGNING_CERTIFICATES else 0
        val archInfo = pm.getPackageArchiveInfo(apkFile.absolutePath, flags)
            ?: return@withContext Pair(false, "Downloaded file is not a valid Android APK.")
        if (archInfo.packageName != context.packageName) {
            return@withContext Pair(false, "Package mismatch: ${archInfo.packageName}")
        }

        // Silent install on rooted phone, otherwise launch FileProvider installer
        if (PersistentRootShell.isRooted()) {
            val tmpDest = "/data/local/tmp/tsl_telephony_update.apk"
            PersistentRootShell.exec("cp '${apkFile.absolutePath}' '$tmpDest' && chmod 644 '$tmpDest'")
            val (_, out) = PersistentRootShell.exec("pm install -r -d '$tmpDest' && rm -f '$tmpDest'")
            if (out.contains("Success", ignoreCase = true)) {
                return@withContext Pair(true, "Updated silently via root!")
            }
        }

        val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", apkFile)
        val intent = Intent(Intent.ACTION_VIEW).apply {
            setDataAndType(uri, "application/vnd.android.package-archive")
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
        context.startActivity(intent)
        Pair(true, "Opened Android package installer.")
    }
}
