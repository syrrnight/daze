package app.daze.night.data

import app.daze.night.data.LibraryMerge.Mark
import app.daze.night.data.LibraryMerge.Playlist
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class LibraryMergeTest {
    @Test fun newestLikeWins() {
        val merged = LibraryMerge.likes(
            mapOf("a" to Mark(true, 10), "b" to Mark(true, 50)),
            mapOf("a" to Mark(false, 20), "b" to Mark(false, 5), "c" to Mark(true, 1)),
        )
        assertEquals(Mark(false, 20), merged["a"]) // unlike travels
        assertEquals(Mark(true, 50), merged["b"]) // local is newer
        assertEquals(Mark(true, 1), merged["c"])
    }

    @Test fun tieKeepsLocal() {
        val merged = LibraryMerge.likes(mapOf("a" to Mark(true, 7)), mapOf("a" to Mark(false, 7)))
        assertEquals(Mark(true, 7), merged["a"])
    }

    @Test fun newerPlaylistReplacesOlder() {
        val out = LibraryMerge.playlists(
            listOf(Playlist("p", "Old", listOf("1"), 10)),
            listOf(Playlist("p", "New", listOf("1", "2"), 20)),
            emptyMap(),
        )
        assertEquals(listOf("1", "2"), out.single().songIds)
        assertEquals("New", out.single().title)
    }

    @Test fun untimedRemoteOnlyAppends() {
        val out = LibraryMerge.playlists(
            listOf(Playlist("p", "Mine", listOf("2", "1"), 10)),
            listOf(Playlist("p", "Theirs", listOf("1", "3"), null)),
            emptyMap(),
        )
        assertEquals(listOf("2", "1", "3"), out.single().songIds)
        assertEquals("Mine", out.single().title)
    }

    @Test fun deleteBeatsOlderEditButNotNewer() {
        val remote = listOf(Playlist("p", "P", listOf("1"), 20))
        assertTrue(LibraryMerge.playlists(emptyList(), remote, mapOf("p" to 30L)).isEmpty())
        assertEquals(1, LibraryMerge.playlists(emptyList(), remote, mapOf("p" to 10L)).size)
    }

    @Test fun missingRemotePlaylistIsKept() {
        val local = listOf(Playlist("p", "P", listOf("1"), 5))
        assertEquals(local, LibraryMerge.playlists(local, emptyList(), emptyMap()))
    }
}
