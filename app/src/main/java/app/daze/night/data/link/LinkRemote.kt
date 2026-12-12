package app.daze.night.data.link

import android.os.Handler
import android.os.Looper
import androidx.media3.common.Player
import androidx.media3.session.MediaController
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import app.daze.night.data.model.Song
import app.daze.night.playback.toMediaItem
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.ServerSocket
import java.net.Socket
import java.net.URL
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit

/**
 * Remote control between paired devices, the desktop's `/hello`, `/now` and `/control` calls.
 * This device answers them while the app is open (the UI hands over its player as [controller]) and can
 * place them on another device with [call]. Every call carries [LinkAuth]'s header.
 * Library sync lives in [LibrarySync]. shortcut: no settings sync; add when asked for.
 */
object LinkRemote {
    private val main = Handler(Looper.getMainLooper())
    private var server: ServerSocket? = null

    /** Set by the UI while the app is open; null means "daze isn't open here". */
    @Volatile var controller: MediaController? = null

    @Synchronized
    fun start(): Int? {
        server?.let { return it.localPort }
        val socket = runCatching { ServerSocket(LinkHub.LINK_PORT) }.recoverCatching { ServerSocket(0) }.getOrNull() ?: return null
        server = socket
        Thread({
            while (!socket.isClosed) {
                val client = runCatching { socket.accept() }.getOrNull() ?: break
                Thread({ runCatching { client.soTimeout = 5000; serve(client) }; runCatching { client.close() } }, "daze-link-call")
                    .apply { isDaemon = true }.start()
            }
        }, "daze-link-remote").apply { isDaemon = true }.start()
        return socket.localPort
    }

    private fun serve(client: Socket) {
        val request = readLinkRequest(client, 65536) ?: return
        if (request.method == "GET" && (request.path.startsWith("/file/") || request.path.startsWith("/cover/"))) return serveFile(client, request)
        val (code, text) = handle(request.method, request.target, request.headers[LinkAuth.HEADER], request.body)
        writeLinkResponse(client, code, text)
    }

    /** A downloaded file, streamed. LAN only: the relay carries small JSON, never music. */
    private fun serveFile(client: Socket, request: LinkRequest) {
        val devices = LinkHub.devices.value
        val ok = LibrarySync.sharing && LinkAuth.verify(request.method, request.path, request.query, request.headers[LinkAuth.HEADER], request.body) { id -> devices.firstOrNull { it.id == id }?.key } != null
        val cover = request.path.startsWith("/cover/")
        val id = java.net.URLDecoder.decode(request.path.substringAfter('/').substringAfter('/'), "UTF-8")
        val found = if (ok) app.daze.night.download.Downloads.shareable(LinkHub.appContext).firstOrNull { it.first.videoId == id } else null
        // The cover is the artwork saved beside the download; only a local copy is sent, never a web address.
        val uri = if (cover) found?.first?.thumbnailUrl?.takeIf { it.startsWith("file:") }?.let(android.net.Uri::parse) else found?.second
        val input = uri?.let { runCatching { LinkHub.appContext.contentResolver.openInputStream(it) }.getOrNull() }
        if (input == null) return writeLinkResponse(client, if (ok) 404 else 401, "")
        input.use { src ->
            val out = client.getOutputStream()
            out.write("HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nConnection: close\r\n\r\n".toByteArray())
            src.copyTo(out)
            out.flush()
        }
    }

    /** One call, from the LAN socket or the relay: checked against the paired devices' keys, then routed. */
    internal fun handle(method: String, target: String, auth: String?, body: ByteArray): Pair<Int, String> {
        val path = target.substringBefore('?')
        val devices = LinkHub.devices.value
        val caller = LinkAuth.verify(method, path, target.substringAfter('?', "").ifEmpty { null }, auth, body) { id ->
            devices.firstOrNull { it.id == id }?.key
        }
        return if (caller == null) 401 to "unknown" else route(path, body)
    }

    private fun route(path: String, body: ByteArray): Pair<Int, String> = when (path) {
        "/hello" -> 200 to JSONObject().put("id", LinkHub.me).put("name", LinkHub.name).put("kind", "phone").put("protocol", 2).toString()
        "/now", "/control", "/play", "/queue", "/next" -> {
            val player = controller
            if (player == null) 409 to "daze isn't open on this device"
            else if (path != "/now" && app.daze.night.data.listentogether.ListenTogether.state.value.inParty) 409 to "in a Listen Together party"
            else onMain {
                if (path == "/now") 200 to now(player) else if (path == "/control") control(player, runCatching { JSONObject(String(body)) }.getOrDefault(JSONObject()))
                else enqueue(player, path, runCatching { JSONObject(String(body)) }.getOrDefault(JSONObject()))
            }
        }
        "/files.json" -> if (LibrarySync.sharing) 200 to LibrarySync.files().toString() else 403 to "library sharing is off"
        "/library.json" -> if (LibrarySync.sharing) 200 to LibrarySync.export().toString() else 403 to "library sharing is off"
        "/changes" -> if (LibrarySync.sharing) { runCatching { LibrarySync.apply(JSONObject(String(body))) }; 200 to "{}" } else 403 to "library sharing is off"
        else -> 404 to ""
    }

    private fun <T> onMain(block: () -> T): T {
        val done = CompletableFuture<T>()
        main.post { done.complete(runCatching(block).getOrElse { error -> @Suppress("UNCHECKED_CAST") (500 to (error.message ?: "error")) as T }) }
        return done.get(4, TimeUnit.SECONDS)
    }

    private fun now(p: MediaController): String {
        val item = p.currentMediaItem
        val meta = item?.mediaMetadata
        val song = item?.let { wireSong(it, if (p.duration > 0) p.duration / 1000 else -1) }
        val next = JSONArray()
        for (i in (p.currentMediaItemIndex + 1) until minOf(p.mediaItemCount, p.currentMediaItemIndex + 26)) {
            val m = p.getMediaItemAt(i)
            next.put(JSONObject().put("index", i).put("song", wireSong(m, -1)))
        }
        return JSONObject().put("playing", p.isPlaying).put("position", p.currentPosition).put("duration", maxOf(p.duration, 0L))
            .put("index", p.currentMediaItemIndex).put("upNext", next).put("liked", false).put("shuffle", p.shuffleModeEnabled)
            .put("repeat", if (p.repeatMode == Player.REPEAT_MODE_OFF) 0 else 1).put("volume", p.volume.toDouble())
            .put("style", "FLAGSHIP").put("styles", JSONArray()).apply { song?.let { put("song", it) } }.toString()
    }

    private fun wireSong(item: androidx.media3.common.MediaItem, seconds: Long): JSONObject {
        val m = item.mediaMetadata
        return JSONObject().put("id", item.mediaId).put("title", m.title?.toString() ?: "").put("duration", seconds)
            .put("thumbnailUrl", m.artworkUri?.toString() ?: JSONObject.NULL)
            .put("artists", JSONArray().put(JSONObject().put("id", JSONObject.NULL).put("name", m.artist?.toString() ?: "")))
    }

    private fun songsOf(body: JSONObject): List<Song> {
        val list = body.optJSONArray("songs") ?: return emptyList()
        return (0 until list.length()).mapNotNull { i ->
            val o = list.optJSONObject(i) ?: return@mapNotNull null
            val id = o.optString("id").ifEmpty { return@mapNotNull null }
            val artists = o.optJSONArray("artists")
            val name = (0 until (artists?.length() ?: 0)).mapNotNull { artists?.optJSONObject(it)?.optString("name")?.takeIf { n -> n.isNotEmpty() } }.joinToString(", ")
            val thumb = o.optString("thumbnailUrl").takeIf { it.startsWith("http") }
            val secs = o.optInt("duration", -1)
            Song(videoId = id, title = o.optString("title"), artist = name, thumbnailUrl = thumb,
                durationText = if (secs > 0) "%d:%02d".format(secs / 60, secs % 60) else null)
        }
    }

    private fun enqueue(p: MediaController, path: String, body: JSONObject): Pair<Int, String> {
        val songs = songsOf(body)
        if (songs.isEmpty()) return 400 to "no songs"
        val items = songs.map { it.toMediaItem() }
        when (path) {
            "/play" -> {
                p.setMediaItems(items, body.optInt("index", 0).coerceIn(0, items.lastIndex), body.optLong("position", 0))
                p.prepare(); p.play()
            }
            "/next" -> p.addMediaItems(p.currentMediaItemIndex + 1, items)
            else -> p.addMediaItems(items)
        }
        return 200 to "{}"
    }

    /** Hands this device's whole queue to [device], starting at the current song and position. */
    suspend fun playOn(device: LinkDevice): Result<String> {
        if (app.daze.night.data.listentogether.ListenTogether.state.value.inParty) return Result.failure(IllegalStateException("Leave the Listen Together party first."))
        val p = controller ?: return Result.failure(IllegalStateException("Nothing is playing here."))
        val (songs, index, position) = withContext(Dispatchers.Main) {
            Triple((0 until p.mediaItemCount).map { p.getMediaItemAt(it) }, p.currentMediaItemIndex, p.currentPosition)
        }
        if (songs.isEmpty()) return Result.failure(IllegalStateException("Nothing is playing here."))
        val wire = JSONArray()
        songs.forEach { wire.put(wireSong(it, -1)) }
        return call(device, "POST", "/play", JSONObject().put("songs", wire).put("index", index).put("position", position))
    }

    private fun control(p: MediaController, body: JSONObject): Pair<Int, String> {
        when (body.optString("action")) {
            "play" -> p.play()
            "pause" -> p.pause()
            "toggle" -> if (p.isPlaying) p.pause() else p.play()
            "next" -> p.seekToNextMediaItem()
            "previous" -> p.seekToPreviousMediaItem()
            "seek" -> p.seekTo(body.optLong("position", 0))
            "shuffle" -> p.shuffleModeEnabled = body.optBoolean("value", !p.shuffleModeEnabled)
            "repeat" -> p.repeatMode = if (body.optInt("value", 0) == 0) Player.REPEAT_MODE_OFF else Player.REPEAT_MODE_ALL
            "volume" -> p.volume = body.optDouble("value", p.volume.toDouble()).toFloat().coerceIn(0f, 1f)
            else -> return 400 to "unknown action"
        }
        return 200 to "{}"
    }

    /** One signed call to a paired device; its answer, or the reason it failed. */
    /** A signed GET answered with raw bytes, opened for the caller to read (and close); LAN only. */
    suspend fun open(device: LinkDevice, path: String): java.io.InputStream = withContext(Dispatchers.IO) {
        val url = "http://${device.host ?: error("No address for ${device.name}")}:${device.port}$path"
        val conn = URL(url).openConnection() as HttpURLConnection
        conn.connectTimeout = 4000
        conn.readTimeout = 30000
        conn.setRequestProperty(LinkAuth.HEADER, LinkAuth.header(LinkHub.me, device.key, "GET", url, ByteArray(0)))
        if (conn.responseCode !in 200..299) error("HTTP ${conn.responseCode}")
        conn.inputStream
    }

    suspend fun call(device: LinkDevice, method: String, path: String, body: JSONObject? = null): Result<String> {
        val direct = callDirect(device, method, path, body)
        // Not on the same network (or no address): go through the relay when this device has it on.
        return if (direct.isSuccess || !LinkRelay.enabled) direct else LinkRelay.call(device, method, path, body).let { if (it.isSuccess) it else direct }
    }

    internal suspend fun callDirect(device: LinkDevice, method: String, path: String, body: JSONObject? = null): Result<String> = withContext(Dispatchers.IO) {
        runCatching {
            val host = device.host ?: error("No address for ${device.name}; open Connected Devices on both.")
            val url = "http://$host:${device.port}$path"
            val bytes = body?.toString()?.toByteArray() ?: ByteArray(0)
            val conn = URL(url).openConnection() as HttpURLConnection
            conn.requestMethod = method
            conn.connectTimeout = 4000
            conn.readTimeout = 6000
            conn.setRequestProperty(LinkAuth.HEADER, LinkAuth.header(LinkHub.me, device.key, method, url, bytes))
            if (bytes.isNotEmpty()) { conn.doOutput = true; conn.setRequestProperty("Content-Type", "application/json"); conn.outputStream.use { it.write(bytes) } }
            val code = conn.responseCode
            val text = (if (code in 200..299) conn.inputStream else conn.errorStream)?.bufferedReader()?.readText().orEmpty()
            if (code !in 200..299) error(text.ifEmpty { "HTTP $code" })
            text
        }
    }
}
