package app.daze.night.data.link

import app.daze.night.data.LibraryMerge
import app.daze.night.data.OfflinePlaylists
import app.daze.night.data.libraryKey
import app.daze.night.data.model.Song
import app.daze.night.download.Downloads
import app.daze.night.data.YtMusicRepository
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

/**
 * Library sync with a paired device, speaking the desktop's `/library.json` and `/changes`.
 *
 * - [export] is what this device shows a device that pulls it (when [sharing] is on).
 * - [import] folds a pulled library into [OfflinePlaylists] with the merge rules in [LibraryMerge].
 * - [apply] takes the likes another device pushes to `/changes`.
 * - [sync] pulls a paired device's library, merges it, then pushes this device's newer like changes.
 *
 * shortcut: the desktop lists only what is liked, so an unlike there is noticed by the song disappearing
 * from the list between two syncs; playlists go desktop -> phone only, as `/changes` has no playlists.
 */
object LibrarySync {
    private const val SHARING = "library_sharing"

    /** Whether paired devices may read this device's library. Off until the user turns it on. */
    var sharing: Boolean
        get() = LinkHub.prefs.getBoolean(SHARING, false)
        set(value) { LinkHub.prefs.edit().putBoolean(SHARING, value).apply() }

    fun lastSync(deviceId: String): Long = LinkHub.prefs.getLong("sync_at_$deviceId", 0L)

    private val mimes = mapOf("m4a" to "audio/mp4", "mp4" to "audio/mp4", "webm" to "audio/webm", "flac" to "audio/flac", "mp3" to "audio/mpeg", "ogg" to "audio/ogg", "opus" to "audio/ogg", "aac" to "audio/aac")

    /** The one-file downloads this device can hand over, with what is needed to record them on the other side. */
    fun files(): JSONObject {
        val ctx = LinkHub.appContext
        val list = JSONArray()
        Downloads.shareable(ctx).forEach { (meta, uri) ->
            // A file:// download has no content type to ask for, so the extension says what it is.
            val ext = (uri.lastPathSegment ?: "").substringAfterLast('.', "").lowercase()
            val mime = mimes[ext] ?: return@forEach
            list.put(JSONObject().put("id", meta.videoId).put("title", meta.title).put("artist", meta.artist).put("ext", ext).put("mime", mime)
                .put("thumbnailUrl", meta.thumbnailUrl?.takeIf { it.startsWith("http") } ?: JSONObject.NULL).put("cover", meta.thumbnailUrl?.startsWith("file:") == true).put("format", meta.downloadFormat ?: JSONObject.NULL).put("duration", meta.durationText ?: JSONObject.NULL).put("album", meta.albumName ?: JSONObject.NULL))
        }
        return JSONObject().put("files", list)
    }

    private val copying = kotlinx.coroutines.sync.Mutex()

    /** On the same network only: copy the downloads this device does not have. Returns how many arrived. */
    private suspend fun copyFiles(device: LinkDevice): Int {
        val list = JSONObject(LinkRemote.callDirect(device, "GET", "/files.json").getOrNull() ?: return 0).optJSONArray("files") ?: return 0
        if (!copying.tryLock()) return 0
        try {
            var n = 0
            for (i in 0 until list.length()) {
                val o = list.getJSONObject(i)
                val id = o.optString("id")
                if (Downloads.saved.value.containsKey(id)) continue
                val song = Song(videoId = id, title = o.optString("title"), artist = o.optString("artist"),
                    thumbnailUrl = o.optString("thumbnailUrl").takeIf { it.startsWith("http") }, durationText = o.optString("duration").ifEmpty { null },
                    albumName = o.optString("album").ifEmpty { null })
                val key = java.net.URLEncoder.encode(id, "UTF-8")
                val ok = runCatching {
                    val cover = if (o.optBoolean("cover")) runCatching { LinkRemote.open(device, "/cover/$key").use { it.readBytes() } }.getOrNull() else null
                    LinkRemote.open(device, "/file/$key").use { Downloads.adopt(LinkHub.appContext, song, o.optString("ext"), o.optString("mime"), it, cover, o.optString("format").ifEmpty { null }) }
                }.isSuccess
                if (ok) n++ else break
            }
            return n
        } finally { copying.unlock() }
    }

    fun export(): JSONObject {
        val songs = LinkedHashMap<String, Song>()
        val playlists = OfflinePlaylists.playlists.value
        playlists.forEach { p -> p.songs.forEach { if (it.localUri == null) songs[it.libraryKey] = it } }
        val marks = OfflinePlaylists.exportMarks()
        val liked = JSONArray()
        marks.filterValues { it.liked }.forEach { (id, m) -> if (id in songs) liked.put(JSONObject().put("id", id).put("at", m.at)) }
        val lists = JSONArray()
        playlists.filterNot { it.isLiked }.forEach { p ->
            lists.put(JSONObject().put("id", p.id).put("name", p.title)
                .put("songIds", JSONArray(p.songs.filter { it.localUri == null }.map { it.libraryKey })))
        }
        return JSONObject().put("songs", JSONArray().apply { songs.values.forEach { put(wire(it)) } })
            .put("liked", liked).put("playlists", lists)
    }

    /** Merges a pulled `/library.json`. [seen] is the ids it listed as liked last time, to notice unlikes. */
    fun import(json: JSONObject, seen: Set<String>, now: Long = System.currentTimeMillis()): Set<String> {
        val songs = songsOf(json.optJSONArray("songs"))
        val remote = HashMap<String, LibraryMerge.Mark>()
        val likedNow = HashSet<String>()
        json.optJSONArray("liked")?.let { a ->
            for (i in 0 until a.length()) {
                val o = a.optJSONObject(i) ?: continue
                val id = o.optString("id")
                if (id in songs) { likedNow += id; remote[id] = LibraryMerge.Mark(true, o.optLong("at", now)) }
            }
        }
        (seen - likedNow).forEach { remote[it] = LibraryMerge.Mark(false, now) }
        val lists = ArrayList<LibraryMerge.Playlist>()
        json.optJSONArray("playlists")?.let { a ->
            for (i in 0 until a.length()) {
                val o = a.optJSONObject(i) ?: continue
                val ids = o.optJSONArray("songIds") ?: continue
                lists += LibraryMerge.Playlist(
                    id = o.optString("id").ifEmpty { continue },
                    title = o.optString("name"),
                    songIds = (0 until ids.length()).map { ids.optString(it) }.filter { it in songs },
                    updatedAt = null,
                )
            }
        }
        OfflinePlaylists.applyRemote(remote, lists, songs)
        return likedNow
    }

    /** A like or unlike pushed to `/changes`: the ids carry no time, so now is the time. */
    fun apply(body: JSONObject, now: Long = System.currentTimeMillis()) {
        val rows = body.optJSONObject("rows")
        val artists = HashMap<String, String>()
        rows?.optJSONArray("artist")?.let { a -> for (i in 0 until a.length()) a.optJSONObject(i)?.let { artists[it.optString("id")] = it.optString("name") } }
        val byArtist = HashMap<String, String>()
        rows?.optJSONArray("song_artist_map")?.let { a ->
            for (i in 0 until a.length()) a.optJSONObject(i)?.let { m -> artists[m.optString("artistId")]?.let { byArtist.putIfAbsent(m.optString("songId"), it) } }
        }
        val songs = HashMap<String, Song>()
        rows?.optJSONArray("song")?.let { a ->
            for (i in 0 until a.length()) {
                val o = a.optJSONObject(i) ?: continue
                val id = o.optString("id").ifEmpty { continue }
                songs[id] = Song(videoId = id, title = o.optString("title"), artist = byArtist[id].orEmpty(),
                    thumbnailUrl = o.optString("thumbnailUrl").takeIf { it.startsWith("http") },
                    durationText = duration(o.optInt("duration", -1)),
                    albumId = o.optString("albumId").ifEmpty { null }, albumName = o.optString("albumName").ifEmpty { null })
            }
        }
        val marks = HashMap<String, LibraryMerge.Mark>()
        fun ids(key: String) = body.optJSONArray(key)?.let { a -> (0 until a.length()).map { a.optString(it) } }.orEmpty()
        ids("liked").forEach { marks[it] = LibraryMerge.Mark(true, now) }
        ids("unliked").forEach { marks[it] = LibraryMerge.Mark(false, now) }
        if (marks.isNotEmpty()) OfflinePlaylists.applyRemote(marks, emptyList(), songs)
    }

    /** Pull [device]'s library, merge it, then push the like changes made here since the last sync. */
    suspend fun sync(device: LinkDevice): Result<String> = withContext(Dispatchers.IO) {
        runCatching {
            val prefs = LinkHub.prefs
            val pulled = JSONObject(LinkRemote.call(device, "GET", "/library.json").getOrThrow())
            val seen = prefs.getStringSet("sync_seen_${device.id}", emptySet()).orEmpty()
            val since = lastSync(device.id)
            val likedNow = import(pulled, seen)
            val changed = OfflinePlaylists.exportMarks().filterValues { it.at > since }
            val items = HashMap<String, Song>()
            OfflinePlaylists.playlists.value.forEach { p -> p.songs.forEach { items[it.libraryKey] = it } }
            val rows = JSONArray()
            val artistRows = JSONArray()
            val map = JSONArray()
            changed.filterValues { it.liked }.keys.mapNotNull { items[it] }.filter { it.localUri == null }.forEach { s ->
                val aid = s.artistId ?: "n:${s.artist.hashCode()}"
                rows.put(JSONObject().put("id", s.videoId).put("title", s.title).put("duration", seconds(s)).put("thumbnailUrl", s.thumbnailUrl ?: JSONObject.NULL)
                    .put("explicit", 0).put("albumId", s.albumId ?: JSONObject.NULL).put("albumName", s.albumName ?: JSONObject.NULL))
                artistRows.put(JSONObject().put("id", aid).put("name", s.artist))
                map.put(JSONObject().put("songId", s.videoId).put("artistId", aid))
            }
            fun ids(liked: Boolean) = JSONArray(changed.filterValues { it.liked == liked }.keys.filter { items[it]?.localUri == null })
            val push = JSONObject().put("rows", JSONObject().put("song", rows).put("artist", artistRows).put("song_artist_map", map))
                .put("liked", ids(true)).put("unliked", ids(false))
            if (changed.isNotEmpty()) LinkRemote.call(device, "POST", "/changes", push).getOrThrow()
            prefs.edit().putLong("sync_at_${device.id}", System.currentTimeMillis()).putStringSet("sync_seen_${device.id}", likedNow).apply()
            val copied = copyFiles(device)
            "Synced ${likedNow.size} liked songs from ${device.name}" + (if (copied > 0) ", copied $copied downloads" else "") + if (changed.isNotEmpty()) ", sent ${changed.size} changes" else ""
        }
    }

    private var auto: kotlinx.coroutines.Job? = null

    /**
     * Every 15 minutes while the app is open: bring in the account's likes once, then sync each paired device
     * that has an address (same Wi-Fi) or, with the relay on, any of them. Failures are silent; the dialog's button reports.
     */
    @Synchronized
    fun startAuto(context: android.content.Context, scope: kotlinx.coroutines.CoroutineScope) {
        if (auto?.isActive == true) return
        val app = context.applicationContext
        auto = scope.launch(Dispatchers.IO) {
            while (true) {
                runCatching { importAccountLikes(app) }
                if (sharing) LinkHub.devices.value.filter { it.kind != "tv" }.forEach { runCatching { sync(it) } }
                delay(15 * 60_000L)
            }
        }
    }

    /** Once, when signed in: every song liked on the account becomes liked here, older than any choice made on this device. */
    suspend fun importAccountLikes(context: android.content.Context) {
        val prefs = LinkHub.prefs
        if (prefs.getBoolean("likes_imported", false) || !app.daze.night.auth.SignedIn.state(context).value) return
        val songs = ArrayList<Song>()
        var page = YtMusicRepository.browseSongs(YtMusicRepository.LIKED_MUSIC).getOrNull() ?: return
        val seen = HashSet<String>()
        while (true) {
            songs += page.songs
            val next = page.continuation?.takeIf { seen.add(it) } ?: break
            page = YtMusicRepository.moreSongs(next).getOrNull() ?: return // incomplete: try again next time
        }
        val unique = songs.distinctBy { it.videoId }
        // Newest first stays newest first: later in YouTube's list means an earlier mark.
        val marks = unique.withIndex().associate { (i, song) -> song.videoId to LibraryMerge.Mark(true, (unique.size - i).toLong()) }
        OfflinePlaylists.applyRemote(marks, emptyList(), unique.associateBy { it.videoId })
        prefs.edit().putBoolean("likes_imported", true).apply()
    }

    private fun songsOf(list: JSONArray?): Map<String, Song> {
        val out = HashMap<String, Song>()
        for (i in 0 until (list?.length() ?: 0)) {
            val o = list?.optJSONObject(i) ?: continue
            if (o.optString("source") == "local") continue // a file on the other device cannot play here
            val id = o.optString("id").ifEmpty { continue }
            val artists = o.optJSONArray("artists")
            val name = (0 until (artists?.length() ?: 0)).mapNotNull { artists?.optJSONObject(it)?.optString("name")?.takeIf { n -> n.isNotEmpty() } }.joinToString(", ")
            val album = o.optJSONObject("album")
            out[id] = Song(videoId = id, title = o.optString("title"), artist = name,
                thumbnailUrl = o.optString("thumbnailUrl").takeIf { it.startsWith("http") },
                durationText = duration(o.optInt("duration", -1)),
                artistId = artists?.optJSONObject(0)?.optString("id")?.takeIf { it.isNotEmpty() && it != "null" },
                albumId = album?.optString("id")?.takeIf { it.isNotEmpty() && it != "null" },
                albumName = album?.optString("title")?.takeIf { it.isNotEmpty() })
        }
        return out
    }

    private fun duration(secs: Int) = if (secs > 0) "%d:%02d".format(secs / 60, secs % 60) else null

    private fun seconds(s: Song): Int = s.durationText?.split(":")?.mapNotNull { it.toIntOrNull() }?.fold(0) { a, b -> a * 60 + b } ?: 0

    private fun wire(s: Song): JSONObject = JSONObject().put("id", s.videoId).put("title", s.title).put("duration", seconds(s))
        .put("thumbnailUrl", s.thumbnailUrl ?: JSONObject.NULL).put("explicit", false)
        .put("artists", JSONArray().put(JSONObject().put("id", s.artistId ?: JSONObject.NULL).put("name", s.artist)))
        .apply { if (s.albumId != null) put("album", JSONObject().put("id", s.albumId).put("title", s.albumName ?: "")) }
}
