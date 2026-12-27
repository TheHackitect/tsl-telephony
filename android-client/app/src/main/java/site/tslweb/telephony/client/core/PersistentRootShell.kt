package site.tslweb.telephony.client.core

import java.io.BufferedReader
import java.io.BufferedWriter
import java.io.InputStreamReader
import java.io.OutputStreamWriter
import java.util.UUID

/**
 * Single long-lived persistent `su` root shell so Magisk/KernelSU NEVER spams
 * "granted Superuser rights" toasts during repeated OTP auto-delete commands.
 */
object PersistentRootShell {
    @Volatile
    private var proc: Process? = null
    private var writer: BufferedWriter? = null
    private var reader: BufferedReader? = null
    @Volatile
    private var cachedRooted: Boolean? = null

    private fun ensureOpen(): Boolean {
        val p = proc
        if (p != null && p.isAlive && writer != null && reader != null) return true
        return try {
            val newProc = ProcessBuilder("su").redirectErrorStream(true).start()
            val w = BufferedWriter(OutputStreamWriter(newProc.outputStream))
            val r = BufferedReader(InputStreamReader(newProc.inputStream))
            proc = newProc
            writer = w
            reader = r
            true
        } catch (_: Throwable) {
            cachedRooted = false
            false
        }
    }

    @Synchronized
    fun isRooted(forceRecheck: Boolean = false): Boolean {
        if (!forceRecheck && cachedRooted != null) return cachedRooted == true
        val out = execInternal("id")
        val ok = out.contains("uid=0")
        cachedRooted = ok
        return ok
    }

    @Synchronized
    fun exec(cmd: String): Pair<Boolean, String> {
        if (cachedRooted == false) return Pair(false, "device not rooted")
        val out = execInternal(cmd)
        val ok = cachedRooted != false
        return Pair(ok, out)
    }

    private fun execInternal(cmd: String): String {
        if (!ensureOpen()) return ""
        val marker = "__TSL_TEL_END_${UUID.randomUUID().toString().replace("-", "")}__"
        return try {
            val w = writer ?: return ""
            val r = reader ?: return ""
            w.write(cmd)
            w.newLine()
            w.write("echo $marker")
            w.newLine()
            w.flush()

            val sb = StringBuilder()
            while (true) {
                val line = r.readLine() ?: break
                if (line.trim() == marker) break
                if (sb.isNotEmpty()) sb.append('\n')
                sb.append(line)
            }
            sb.toString().trim()
        } catch (_: Throwable) {
            closeQuietly()
            ""
        }
    }

    @Synchronized
    fun closeQuietly() {
        runCatching { writer?.close() }
        runCatching { reader?.close() }
        runCatching { proc?.destroy() }
        writer = null
        reader = null
        proc = null
    }

    fun whitelistDoze(packageName: String) {
        if (isRooted()) {
            exec("dumpsys deviceidle whitelist +$packageName")
        }
    }
}
