package app.daze.night.data.canvas

import app.daze.night.data.DebugLog as Log
import app.daze.night.data.Http
import app.daze.night.data.MusicShareLinks
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okhttp3.Request
import java.util.concurrent.TimeUnit

object CommunityCanvas {

    private const val TAG = "CommunityCanvas"
    private const val ORIGIN = "https://canvas.daze.icu"
    private const val TTL_MS = 30L * 60 * 1000

    private val json = Json { ignoreUnknownKeys = true }

    @Volatile private var index: Map<String, String> = emptyMap()
    @Volatile private var fetchedAtMs = 0L
    private val client by lazy { Http.client.newBuilder().callTimeout(1500, TimeUnit.MILLISECONDS).build() }
    private val availability = object : LinkedHashMap<String, Pair<Boolean, Long>>(128, 0.75f, true) {
        override fun removeEldestEntry(eldest: MutableMap.MutableEntry<String, Pair<Boolean, Long>>) = size > 128
    }

    fun search(videoId: String, title: String, artist: String): CanvasArtwork? {
        forTarget("song", videoId, title, artist)?.let { return it }
        val id = index()[key(title, artist)] ?: return null
        val url = targetUrl("song", id) ?: return null
        Log.d(TAG, "community canvas $id for '$title'")
        return CanvasArtwork(url = url, title = title, artist = artist)
    }

    fun forTarget(kind: String, id: String, title: String = "", artist: String = ""): CanvasArtwork? {
        val url = targetUrl(kind, id) ?: return null
        return if (exists(url)) CanvasArtwork(url = url, title = title, artist = artist) else null
    }

    internal fun targetUrl(kind: String, id: String): String? = MusicShareLinks.target(kind, id)?.let {
        if (it.kind == "song") "$ORIGIN/${it.id}.mp4" else "$ORIGIN/${it.kind}/${it.id}.mp4"
    }

    internal fun key(title: String, artist: String): String {
        fun clean(value: String) = value.trim().replace(Regex("\\s+"), " ").lowercase()
        return "${clean(title)}|${clean(artist).replace(Regex(" - topic$", RegexOption.IGNORE_CASE), "")}"
    }

    private fun exists(url: String): Boolean {
        val now = System.currentTimeMillis()
        synchronized(availability) { availability[url] }?.let { (found, at) ->
            if (now - at < TTL_MS) return found
        }
        val found = runCatching {
            client.newCall(Request.Builder().url(url).head().build()).execute().use {
                it.isSuccessful && it.header("Content-Type")?.contains("text/html", ignoreCase = true) != true
            }
        }.getOrDefault(false)
        synchronized(availability) { availability[url] = found to now }
        return found
    }

    @Synchronized
    private fun index(): Map<String, String> {
        val now = System.currentTimeMillis()
        if (now - fetchedAtMs < TTL_MS) return index
        fetchedAtMs = now
        val body = canvasGet("$ORIGIN/index.json") ?: return index
        runCatching {
            json.parseToJsonElement(body).jsonObject.mapValues { it.value.jsonPrimitive.content }
        }.getOrNull()?.let { index = it }
        return index
    }
}
