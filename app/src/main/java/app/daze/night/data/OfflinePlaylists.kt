package app.daze.night.data

import android.content.Context
import android.content.SharedPreferences
import app.daze.night.data.model.Song
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

/**
 * A playlist of files on this device, made in the Local Music folder's
 * Playlists tab — the offline player's own playlists, which never touch the
 * account. [LIKED_ID] is always there and always first.
 *
 * Tracks are held by [libraryKey]: [Song.localUri] for a file (the one thing
 * the folder, the player and a download all agree on), the video id for an
 * online song, so likes and playlists also hold streamed music and can sync. A track's row is kept whole
 * so the page can be drawn without listing the device first; whether the file
 * is still there is asked when the page is read (see
 * [LocalMediaRepository.present]), not by rewriting the record.
 */
/** What a song is called in the library: its file for a device track, its video id for an online one. */
val Song.libraryKey: String get() = localUri ?: videoId

data class OfflinePlaylist(
    val id: String,
    val title: String,
    /** In the order they were added; the newest like first for [LIKED_ID]. */
    val songs: List<Song>,
    /** When it last changed on this device (ms); the other side's copy is only taken if it is newer. */
    val updatedAt: Long = 0L,
) {
    val browseId: String get() = OfflinePlaylists.PREFIX + id
    val isLiked: Boolean get() = id == OfflinePlaylists.LIKED_ID
}

/**
 * The store behind [OfflinePlaylist]: in memory as a [StateFlow], on disk as
 * one JSON document written off the main thread.
 *
 * Writes are conflated — ten likes in a row are ten state updates and at most
 * a couple of disk writes, each of the newest state — so nothing here ever
 * waits on the disk.
 */
object OfflinePlaylists {
    /**
     * Under `local:` like every other page whose tracks are on the device —
     * which keeps the download button off it — in a segment of its own.
     */
    const val PREFIX = "local:offline:"
    const val LIKED_ID = "liked"

    private const val PREF_NAME = "daze_offline_playlists"
    private const val KEY_PLAYLISTS = "playlists_json"

    private lateinit var prefs: SharedPreferences
    private val lock = Any()
    private val io = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    /** Set by [init] to the app's own wording for the built-in playlist. */
    private var likedTitle = "Liked songs"

    private val _playlists = MutableStateFlow(listOf(OfflinePlaylist(LIKED_ID, likedTitle, emptyList())))
    val playlists: StateFlow<List<OfflinePlaylist>> = _playlists.asStateFlow()

    /** Like and unlike times by [libraryKey], so an unlike survives to be merged. */
    private var marks: Map<String, LibraryMerge.Mark> = emptyMap()

    /** Playlists deleted on this device, by id, with the time. */
    private var deleted: Map<String, Long> = emptyMap()

    private val _liked = MutableStateFlow<Set<String>>(emptySet())

    /** The [Song.localUri]s in [LIKED_ID], for a heart to be drawn without a scan. */
    val liked: StateFlow<Set<String>> = _liked.asStateFlow()

    fun init(context: Context, likedTitle: String) {
        if (this::prefs.isInitialized) return
        this.likedTitle = likedTitle
        prefs = context.applicationContext.getSharedPreferences(PREF_NAME, Context.MODE_PRIVATE)
        publish(load())
        // Everything after what was just read, however soon it comes: a like
        // made before this collector is up is still the newest state when it is.
        val loaded = _playlists.value
        io.launch {
            playlists.filter { it !== loaded }.conflate().collect { persist(it) }
        }
    }

    fun isOfflinePlaylist(browseId: String?): Boolean = browseId?.startsWith(PREFIX) == true

    fun isLikedPage(browseId: String?): Boolean = browseId == PREFIX + LIKED_ID

    fun get(browseId: String?): OfflinePlaylist? {
        val id = browseId?.takeIf { it.startsWith(PREFIX) }?.removePrefix(PREFIX) ?: return null
        return _playlists.value.firstOrNull { it.id == id }
    }

    fun isLiked(song: Song): Boolean = song.libraryKey in _liked.value

    /** Likes or unlikes a song; returns whether it is liked now. */
    fun toggleLike(song: Song): Boolean {
        val key = song.libraryKey
        var nowLiked = false
        mutate { list ->
            nowLiked = key !in _liked.value
            list.map { playlist ->
                if (!playlist.isLiked) return@map playlist
                val rest = playlist.songs.filterNot { it.libraryKey == key }
                playlist.copy(songs = if (nowLiked) listOf(song.stored()) + rest else rest)
            }
        }
        return nowLiked
    }

    /** A new, empty playlist — or one holding [songs], when it was made to take them. */
    fun create(title: String, songs: List<Song> = emptyList()): OfflinePlaylist {
        val playlist = OfflinePlaylist(
            id = "p" + System.currentTimeMillis().toString(36),
            title = title.trim(),
            songs = songs.distinctBy { it.libraryKey }.map { it.stored() },
        )
        mutate { it + playlist }
        return playlist
    }

    class AddResult(val added: Int, val alreadyThere: Int)

    /**
     * Adds [songs] to every playlist in [ids], each at most once per playlist.
     * [AddResult.added] counts the playlists that took at least one of them.
     */
    fun add(ids: Collection<String>, songs: List<Song>): AddResult {
        val incoming = songs.distinctBy { it.libraryKey }
        var added = 0
        var alreadyThere = 0
        mutate { list ->
            list.map { playlist ->
                if (playlist.id !in ids) return@map playlist
                val known = playlist.songs.mapTo(HashSet()) { it.libraryKey }
                val fresh = incoming.filter { known.add(it.libraryKey) }.map { it.stored() }
                if (fresh.isEmpty()) {
                    alreadyThere++
                    return@map playlist
                }
                added++
                // Liked keeps its newest first, as a like from the menu does.
                playlist.copy(songs = if (playlist.isLiked) fresh + playlist.songs else playlist.songs + fresh)
            }
        }
        return AddResult(added, alreadyThere)
    }

    fun remove(browseId: String, song: Song) {
        val id = browseId.removePrefix(PREFIX)
        val key = song.libraryKey
        mutate { list ->
            list.map { if (it.id == id) it.copy(songs = it.songs.filterNot { s -> s.libraryKey == key }) else it }
        }
    }

    /** Liked is the app's, not the user's: it can't be renamed or deleted. */
    fun rename(browseId: String, title: String) {
        val id = browseId.removePrefix(PREFIX)
        if (id == LIKED_ID || title.isBlank()) return
        mutate { list -> list.map { if (it.id == id) it.copy(title = title.trim()) else it } }
    }

    fun delete(browseId: String) {
        val id = browseId.removePrefix(PREFIX)
        if (id == LIKED_ID) return
        synchronized(lock) { deleted = deleted + (id to System.currentTimeMillis()) }
        mutate { list -> list.filterNot { it.id == id } }
    }

    /**
     * Applies a change made on this device: playlists it touched get a new edit time, and any song whose liked
     * state flipped gets a new mark, which is what the other device merges against.
     */
    private inline fun mutate(change: (List<OfflinePlaylist>) -> List<OfflinePlaylist>) {
        synchronized(lock) {
            val before = _playlists.value
            val now = System.currentTimeMillis()
            val byId = before.associateBy { it.id }
            val after = change(before).map { p -> if (byId[p.id] === p) p else p.copy(updatedAt = now) }
            val wasLiked = _liked.value
            val isLiked = after.firstOrNull { it.isLiked }?.songs?.mapTo(HashSet()) { it.libraryKey } ?: emptySet<String>()
            val flips = (wasLiked - isLiked).associateWith { LibraryMerge.Mark(false, now) } +
                (isLiked - wasLiked).associateWith { LibraryMerge.Mark(true, now) }
            if (flips.isNotEmpty()) marks = marks + flips
            publish(after)
        }
    }

    /** What another device should be told: every song's mark, and the current playlists. */
    fun exportMarks(): Map<String, LibraryMerge.Mark> = synchronized(lock) { marks }

    /**
     * Folds another device's library into this one with [LibraryMerge]. [songs] is how to show any song the
     * other side mentions that this device has not seen; a like or playlist entry with no song is skipped.
     */
    fun applyRemote(
        remoteMarks: Map<String, LibraryMerge.Mark>,
        remotePlaylists: List<LibraryMerge.Playlist>,
        songs: Map<String, Song>,
    ) {
        synchronized(lock) {
            val current = _playlists.value
            val known = HashMap<String, Song>()
            current.forEach { p -> p.songs.forEach { known[it.libraryKey] = it } }
            songs.forEach { (k, v) -> known.putIfAbsent(k, v) }

            val mergedMarks = LibraryMerge.likes(marks, remoteMarks)
            val likedKeys = mergedMarks.filterValues { it.liked }.entries.sortedByDescending { it.value.at }.map { it.key }
            val liked = current.first { it.isLiked }.copy(songs = likedKeys.mapNotNull { known[it] })

            val local = current.filterNot { it.isLiked }.map { LibraryMerge.Playlist(it.id, it.title, it.songs.map { s -> s.libraryKey }, it.updatedAt) }
            val titles = current.associateBy { it.id }
            val mergedLists = LibraryMerge.playlists(local, remotePlaylists, deleted).map { m ->
                OfflinePlaylist(
                    id = m.id,
                    title = m.title,
                    songs = m.songIds.mapNotNull { known[it] },
                    updatedAt = m.updatedAt ?: titles[m.id]?.updatedAt ?: 0L,
                )
            }
            marks = mergedMarks
            publish(listOf(liked) + mergedLists)
        }
    }

    /** Sets the list and the liked set together, Liked pinned first. */
    private fun publish(list: List<OfflinePlaylist>) {
        val liked = list.firstOrNull { it.isLiked } ?: OfflinePlaylist(LIKED_ID, likedTitle, emptyList())
        val ordered = listOf(liked.copy(title = likedTitle)) + list.filterNot { it.isLiked }
        _playlists.value = ordered
        _liked.value = liked.songs.mapTo(HashSet()) { it.libraryKey }
    }

    /**
     * Only what playing and drawing a row needs. The queue fields a song picks
     * up on its way through the player are left behind: they describe where it
     * was played from last, not the file.
     */
    private fun Song.stored(): Song = Song(
        videoId = videoId,
        title = title,
        artist = artist,
        thumbnailUrl = thumbnailUrl,
        durationText = durationText,
        artistId = artistId,
        albumId = albumId,
        albumName = albumName,
        localUri = localUri,
        localPath = localPath,
        localDateAddedSeconds = localDateAddedSeconds,
        localDateModifiedSeconds = localDateModifiedSeconds,
        trackNumber = trackNumber,
    )

    private fun load(): List<OfflinePlaylist> {
        val raw = prefs.getString(KEY_PLAYLISTS, null) ?: return emptyList()
        return runCatching {
            // Older builds wrote a bare array of playlists; newer ones an object that also carries marks.
            val root = raw.trimStart().takeIf { it.startsWith("{") }?.let { JSONObject(it) }
            val array = root?.getJSONArray("playlists") ?: JSONArray(raw)
            root?.optJSONObject("marks")?.let { m ->
                marks = m.keys().asSequence().associateWith { k -> m.getJSONObject(k).let { LibraryMerge.Mark(it.getBoolean("liked"), it.getLong("at")) } }
            }
            root?.optJSONObject("deleted")?.let { d -> deleted = d.keys().asSequence().associateWith { d.getLong(it) } }
            (0 until array.length()).map { i ->
                val obj = array.getJSONObject(i)
                val songs = obj.getJSONArray("songs")
                OfflinePlaylist(
                    id = obj.getString("id"),
                    title = obj.optString("title"),
                    songs = (0 until songs.length()).mapNotNull { songFrom(songs.getJSONObject(it)) },
                    updatedAt = obj.optLong("updatedAt", 0L),
                )
            }
        }.getOrElse {
            DebugLog.w("Daze", "Offline playlists unreadable: ${it.message}")
            emptyList()
        }
    }

    private fun persist(list: List<OfflinePlaylist>) {
        runCatching {
            val array = JSONArray()
            list.forEach { playlist ->
                val songs = JSONArray()
                playlist.songs.forEach { songs.put(it.toJson()) }
                array.put(
                    JSONObject()
                        .put("id", playlist.id)
                        .put("title", playlist.title)
                        .put("updatedAt", playlist.updatedAt)
                        .put("songs", songs),
                )
            }
            val markJson = JSONObject()
            exportMarks().forEach { (k, m) -> markJson.put(k, JSONObject().put("liked", m.liked).put("at", m.at)) }
            val deletedJson = JSONObject()
            synchronized(lock) { deleted }.forEach { (k, at) -> deletedJson.put(k, at) }
            val root = JSONObject().put("playlists", array).put("marks", markJson).put("deleted", deletedJson)
            prefs.edit().putString(KEY_PLAYLISTS, root.toString()).apply()
        }.onFailure { DebugLog.w("Daze", "Offline playlists not saved: ${it.message}") }
    }

    private fun Song.toJson(): JSONObject = JSONObject().apply {
        put("videoId", videoId)
        put("title", title)
        put("artist", artist)
        putOpt("thumbnailUrl", thumbnailUrl)
        putOpt("durationText", durationText)
        putOpt("artistId", artistId)
        putOpt("albumId", albumId)
        putOpt("albumName", albumName)
        putOpt("localUri", localUri)
        putOpt("localPath", localPath)
        localDateAddedSeconds?.let { put("added", it) }
        localDateModifiedSeconds?.let { put("modified", it) }
        trackNumber?.let { put("track", it) }
    }

    private fun songFrom(obj: JSONObject): Song? {
        fun JSONObject.text(key: String): String? = if (isNull(key)) null else optString(key).takeIf { it.isNotEmpty() }
        val uri = obj.text("localUri")
        val videoId = obj.text("videoId") ?: uri ?: return null
        return Song(
            videoId = videoId,
            title = obj.optString("title"),
            artist = obj.optString("artist"),
            thumbnailUrl = obj.text("thumbnailUrl"),
            durationText = obj.text("durationText"),
            artistId = obj.text("artistId"),
            albumId = obj.text("albumId"),
            albumName = obj.text("albumName"),
            localUri = uri,
            localPath = obj.text("localPath"),
            localDateAddedSeconds = if (obj.has("added")) obj.getLong("added") else null,
            localDateModifiedSeconds = if (obj.has("modified")) obj.getLong("modified") else null,
            trackNumber = if (obj.has("track")) obj.getInt("track") else null,
        )
    }
}

/**
 * As the Playlists tab lists it and its page opens — the same [LocalGroup]
 * an album out of the folder is. Liked keeps its heart rather than borrowing
 * the sleeve of whatever was liked last.
 */
fun OfflinePlaylist.toGroup(): LocalGroup = LocalGroup(
    browseId = browseId,
    title = title,
    subtitle = "",
    thumbnailUrl = if (isLiked) null else songs.firstNotNullOfOrNull { it.thumbnailUrl },
    type = app.daze.night.data.model.BrowseType.PLAYLIST,
    songs = songs,
)
