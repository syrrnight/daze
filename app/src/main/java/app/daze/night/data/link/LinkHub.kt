package app.daze.night.data.link

import android.content.Context
import android.content.SharedPreferences
import android.os.Build
import app.daze.night.BuildConfig
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.net.Inet4Address
import java.net.HttpURLConnection
import java.net.NetworkInterface
import java.net.ServerSocket
import java.net.Socket
import java.net.URL
import java.security.SecureRandom
import java.util.UUID

data class LinkDevice(
    val id: String,
    val name: String,
    val key: String,
    val kind: String,
    val host: String?,
    val port: Int,
    val pairedAt: Long,
)

data class LinkPairing(val code: String, val host: String?, val port: Int, val id: String, val name: String) {
    /** What the QR carries: a daze:// link any phone camera can open in the app. */
    val link: String get() = LinkInvite.url(this)
}

/**
 * Connected devices, wire-compatible with the desktop's pairing: a device in pairing mode shows a code
 * (and now a QR), the other side posts its public key to /pair and both derive the same key. Sync and
 * remote control are not ported yet; this is pairing and the device list.
 */
object LinkHub {
    const val PAIR_PORT = 47802
    const val LINK_PORT = 47801
    private const val PROTOCOL = 2
    private const val MAX_DEVICES = 10
    private const val MAX_WRONG = 5

    internal lateinit var prefs: SharedPreferences
    var kind = "phone"
        private set
    private var server: ServerSocket? = null

    private val _devices = MutableStateFlow<List<LinkDevice>>(emptyList())
    val devices: StateFlow<List<LinkDevice>> = _devices.asStateFlow()
    private val _pairing = MutableStateFlow<LinkPairing?>(null)
    val pairing: StateFlow<LinkPairing?> = _pairing.asStateFlow()

    lateinit var me: String
        private set
    val name: String get() = Build.MODEL?.takeIf { it.isNotBlank() } ?: "Android"

    internal lateinit var appContext: Context

    fun init(context: Context, kind: String) {
        if (::prefs.isInitialized) return
        appContext = context.applicationContext
        this.kind = kind
        prefs = context.applicationContext.getSharedPreferences("daze_link", Context.MODE_PRIVATE)
        me = prefs.getString("me", null) ?: UUID.randomUUID().toString().also { prefs.edit().putString("me", it).apply() }
        _devices.value = runCatching { parseDevices(prefs.getString("devices", "[]")!!) }.getOrDefault(emptyList())
    }

    // ----- pairing mode (this device shows a code, and a QR for it) -----

    @Synchronized
    fun openPairing(): LinkPairing? {
        _pairing.value?.let { return it }
        val socket = runCatching { ServerSocket(PAIR_PORT) }.recoverCatching { ServerSocket(0) }.getOrNull() ?: return null
        server = socket
        val info = LinkPairing(newCode(), localAddress(), socket.localPort, me, name)
        _pairing.value = info
        var wrong = 0
        Thread({
            while (!socket.isClosed) {
                val client = runCatching { socket.accept() }.getOrNull() ?: break
                runCatching {
                    client.soTimeout = 5000
                    wrong = serve(client, wrong)
                }
                runCatching { client.close() }
            }
        }, "daze-link-pairing").apply { isDaemon = true }.start()
        return info
    }

    @Synchronized
    fun closePairing() {
        runCatching { server?.close() }
        server = null
        _pairing.value = null
    }

    private fun serve(client: Socket, wrongSoFar: Int): Int {
        val request = readLinkRequest(client, 16_384) ?: return wrongSoFar
        val method = request.method
        val path = request.path
        val body = String(request.body)
        var wrong = wrongSoFar
        val (status, payload) = when {
            path == "/pair/hello" -> 200 to JSONObject().put("id", me).put("name", name).put("kind", kind).put("protocol", PROTOCOL).toString()
            method == "POST" && path == "/pair" -> onPair(body).also { if (it.first == 403) wrong++ }
            else -> 404 to ""
        }
        if (wrong >= MAX_WRONG) { // a few wrong guesses and the screen shows a new code
            _pairing.value = _pairing.value?.copy(code = newCode())
            wrong = 0
        }
        writeLinkResponse(client, status, payload)
        return wrong
    }

    private fun onPair(body: String): Pair<Int, String> {
        val json = runCatching { JSONObject(body) }.getOrNull() ?: return 400 to ""
        val current = _pairing.value ?: return 409 to "not pairing"
        if (!constantTimeEquals(json.optString("code").trim(), current.code)) return 403 to "wrong code"
        val id = json.optString("phoneId").takeIf { it.isNotEmpty() } ?: return 400 to ""
        val other = json.optString("pub").takeIf { it.isNotEmpty() } ?: return 426 to "update daze on the other device"
        if (_devices.value.size >= MAX_DEVICES && _devices.value.none { it.id == id }) return 409 to "full"
        val (pair, public) = LinkCrypto.newKeyPair()
        val key = LinkCrypto.sharedKey(pair, other, current.code, listOf(id, me)) ?: return 400 to ""
        save(LinkDevice(
            id = id,
            name = json.optString("phoneName").ifEmpty { "Device" },
            key = key,
            kind = json.optString("kind").ifEmpty { "phone" },
            host = null,
            port = json.optInt("port", LINK_PORT),
            pairedAt = System.currentTimeMillis(),
        ))
        _pairing.value = current.copy(code = newCode()) // a used code is never good twice
        return 200 to JSONObject().put("tvId", me).put("tvName", name).put("kind", kind).put("port", LINK_PORT).put("pub", public).toString()
    }

    // ----- pairing client (this device enters or scans another's code) -----

    suspend fun pairWith(host: String, port: Int, code: String): Result<LinkDevice> = withContext(Dispatchers.IO) {
        runCatching {
            if (_devices.value.size >= MAX_DEVICES) error("This device already has $MAX_DEVICES connected devices.")
            val (pair, public) = LinkCrypto.newKeyPair()
            val payload = JSONObject()
                .put("code", code.trim()).put("phoneId", me).put("phoneName", name).put("kind", kind)
                .put("port", LINK_PORT).put("pub", public).put("protocol", PROTOCOL).toString()
            val connection = (URL("http://$host:$port/pair").openConnection() as HttpURLConnection).apply {
                connectTimeout = 5000; readTimeout = 8000; requestMethod = "POST"; doOutput = true
                setRequestProperty("Content-Type", "application/json")
            }
            try {
                connection.outputStream.use { it.write(payload.toByteArray()) }
                when (val status = connection.responseCode) {
                    200 -> Unit
                    403 -> error("That code didn't match. Check the other screen and try again.")
                    426 -> error("The other device runs an older Daze. Update it, then try again.")
                    409 -> error("The other device isn't pairing, or has all the devices it takes.")
                    else -> error("Couldn't pair (error $status).")
                }
                val reply = JSONObject(connection.inputStream.bufferedReader().readText())
                val peerId = reply.optString("tvId").ifEmpty { error("Couldn't pair with that device.") }
                val peerPublic = reply.optString("pub").ifEmpty { error("The other device runs an older Daze. Update it, then try again.") }
                val key = LinkCrypto.sharedKey(pair, peerPublic, code, listOf(me, peerId)) ?: error("Couldn't pair with that device.")
                LinkDevice(peerId, reply.optString("tvName").ifEmpty { "Device" }, key, reply.optString("kind").ifEmpty { "desktop" },
                    host, reply.optInt("port", LINK_PORT), System.currentTimeMillis()).also(::save)
            } finally {
                connection.disconnect()
            }
        }
    }

    fun unpair(id: String) {
        _devices.value = _devices.value.filterNot { it.id == id }
        persist()
    }

    private fun save(device: LinkDevice) {
        _devices.value = _devices.value.filterNot { it.id == device.id } + device
        persist()
    }

    private fun persist() {
        val array = JSONArray()
        _devices.value.forEach {
            array.put(JSONObject().put("id", it.id).put("name", it.name).put("key", it.key).put("kind", it.kind)
                .put("host", it.host ?: JSONObject.NULL).put("port", it.port).put("at", it.pairedAt))
        }
        prefs.edit().putString("devices", array.toString()).apply()
    }

    private fun parseDevices(text: String): List<LinkDevice> {
        val array = JSONArray(text)
        return (0 until array.length()).map {
            val o = array.getJSONObject(it)
            LinkDevice(o.getString("id"), o.getString("name"), o.getString("key"), o.getString("kind"),
                o.optString("host").takeIf { h -> h.isNotEmpty() && h != "null" }, o.getInt("port"), o.optLong("at"))
        }
    }

    private fun newCode(): String = (SecureRandom().nextInt(900_000) + 100_000).toString()

    private fun constantTimeEquals(a: String, b: String): Boolean =
        java.security.MessageDigest.isEqual(a.toByteArray(), b.toByteArray())

    /** The address a device on the same Wi-Fi can reach this one at; virtual and tunnel adapters are skipped. */
    fun localAddress(): String? = runCatching {
        NetworkInterface.getNetworkInterfaces().toList()
            .filter { it.isUp && !it.isLoopback && listOf("tun", "tap", "ppp", "wg", "docker", "veth", "dummy").none { p -> it.name.startsWith(p) } }
            .flatMap { it.inetAddresses.toList() }
            .filterIsInstance<Inet4Address>()
            .firstOrNull { it.isSiteLocalAddress }?.hostAddress
    }.getOrNull()
}
