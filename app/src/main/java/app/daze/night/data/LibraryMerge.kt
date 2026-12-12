package app.daze.night.data

/**
 * The rules for merging this device's library with another device's, kept free of Android so they can be tested.
 *
 * Likes are per song: the newest change wins, and an unlike is a [Mark] too, so it travels instead of being
 * forgotten. Playlists are per playlist: the newest edit wins whole. A playlist the other side has no edit time
 * for (the desktop keeps none) only has its missing songs appended, so nothing either side added is lost.
 */
object LibraryMerge {
    data class Mark(val liked: Boolean, val at: Long)

    data class Playlist(val id: String, val title: String, val songIds: List<String>, val updatedAt: Long?)

    /** Newest mark per song; on a tie the local one stays. */
    fun likes(local: Map<String, Mark>, remote: Map<String, Mark>): Map<String, Mark> {
        val out = HashMap(local)
        for ((key, mark) in remote) {
            val mine = out[key]
            if (mine == null || mark.at > mine.at) out[key] = mark
        }
        return out
    }

    /**
     * @param deleted playlists removed on this device and when; a delete newer than the other side's edit wins.
     * Playlists missing from [remote] are kept: a remote that merely does not list one has not deleted it.
     */
    fun playlists(local: List<Playlist>, remote: List<Playlist>, deleted: Map<String, Long>): List<Playlist> {
        val byId = LinkedHashMap<String, Playlist>()
        local.forEach { byId[it.id] = it }
        for (theirs in remote) {
            val mine = byId[theirs.id]
            byId[theirs.id] = when {
                mine == null -> theirs
                theirs.updatedAt == null -> mine.copy(songIds = mine.songIds + theirs.songIds.filter { it !in mine.songIds })
                theirs.updatedAt > (mine.updatedAt ?: 0L) -> theirs
                else -> mine
            }
        }
        return byId.values.filter { p ->
            val gone = deleted[p.id] ?: return@filter true
            (p.updatedAt ?: 0L) > gone
        }
    }
}
