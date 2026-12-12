package app.daze.night.data.link

import android.util.Base64
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONObject
import java.util.UUID
import java.util.concurrent.TimeUnit

/**
 * Reaching paired devices on another network through the relay worker (`relay/` in this repo).
 *
 * This device keeps a socket to its own inbox there and answers what arrives exactly as it would on the LAN:
 * [LinkRemote.handle] checks the same signed header, so the relay can carry a call but not forge or change one.
 * Off until the user turns it on, because it tells the relay this device is online.
 */
object LinkRelay {
    private const val BASE = "https://link.daze.icu"
    private val client = OkHttpClient.Builder().pingInterval(25, TimeUnit.SECONDS).readTimeout(0, TimeUnit.MILLISECONDS).build()
    private var socket: WebSocket? = null
    @Volatile private var wanted = false

    var enabled: Boolean
        get() = LinkHub.prefs.getBoolean("relay_on", false)
        set(value) { LinkHub.prefs.edit().putBoolean("relay_on", value).apply(); if (value) connect() else stop() }

    private val secret: String
        get() = LinkHub.prefs.getString("relay_secret", null) ?: (UUID.randomUUID().toString() + UUID.randomUUID().toString()).also { LinkHub.prefs.edit().putString("relay_secret", it).apply() }

    /** Called when the app opens; keeps the socket up (and back up after a drop) while enabled. */
    @Synchronized
    fun connect() {
        if (!enabled || socket != null) return
        wanted = true
        val request = Request.Builder().url("$BASE/ws?id=${LinkHub.me}").header("x-relay-secret", secret).build()
        socket = client.newWebSocket(request, object : WebSocketListener() {
            override fun onMessage(webSocket: WebSocket, text: String) {
                val m = runCatching { JSONObject(text) }.getOrNull() ?: return
                val body = Base64.decode(m.optString("body"), Base64.DEFAULT)
                val (code, answer) = runCatching { LinkRemote.handle(m.optString("method"), m.optString("target"), m.optJSONObject("headers")?.optString(LinkAuth.HEADER)?.ifEmpty { null }, body) }
                    .getOrElse { 500 to "error" }
                webSocket.send(JSONObject().put("id", m.optString("id")).put("code", code).put("text", answer).toString())
            }
            override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) = dropped(webSocket)
            override fun onClosed(webSocket: WebSocket, code: Int, reason: String) = dropped(webSocket)
        })
    }

    @Synchronized
    private fun dropped(ws: WebSocket) {
        if (socket !== ws) return
        socket = null
        // shortcut: fixed 30 s retry, no backoff; add backoff if the relay ever needs protecting from it.
        if (wanted) Thread({ Thread.sleep(30_000); connect() }, "daze-relay-retry").apply { isDaemon = true }.start()
    }

    @Synchronized
    private fun stop() { wanted = false; socket?.close(1000, "off"); socket = null }

    /** [LinkRemote.call] through the relay: same signed header, the target and method ride in headers. */
    suspend fun call(device: LinkDevice, method: String, path: String, body: JSONObject?): Result<String> = withContext(Dispatchers.IO) {
        runCatching {
            val bytes = body?.toString()?.toByteArray() ?: ByteArray(0)
            val request = Request.Builder().url("$BASE/r/${device.id}")
                .header(LinkAuth.HEADER, LinkAuth.header(LinkHub.me, device.key, method, "http://relay$path", bytes))
                .header("x-method", method).header("x-target", path)
                .post(bytes.toRequestBody()).build()
            client.newBuilder().readTimeout(20, TimeUnit.SECONDS).build().newCall(request).execute().use { r ->
                val text = r.body?.string().orEmpty()
                if (!r.isSuccessful) error(text.ifEmpty { "HTTP ${r.code}" })
                text
            }
        }
    }
}
