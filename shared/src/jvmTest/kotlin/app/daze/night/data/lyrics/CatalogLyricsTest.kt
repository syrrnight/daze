package app.daze.night.data.lyrics

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class CatalogLyricsTest {
    private fun hit(title: String, artist: String, seconds: Int, ref: Int) =
        CatalogHit(listOf(title), listOf(artist), seconds, ref)

    @Test
    fun matcherNeedsTitleAndArtistOrLength() {
        val hits = listOf(
            hit("Blinding Lights (Cover)", "Some Band", 200, 1),
            hit("Blinding Lights", "The Weeknd", 201, 2),
            hit("Blinding Lights", "Karaoke Crew", 260, 3),
        )
        assertEquals(2, hits.bestFor("Blinding Lights", "The Weeknd", 200))
        assertNull(listOf(hit("Other Song", "The Weeknd", 200, 4)).bestFor("Blinding Lights", "The Weeknd", 200))
        assertNull(listOf(hit("Blinding Lights", "Karaoke Crew", 260, 5)).bestFor("Blinding Lights", "The Weeknd", 200))
    }

    @Test
    fun neteaseYrcKeepsSyllableTimings() {
        val lines = NetEase.parseYrc("[1000,2000](1000,500,0)Hel(1500,500,0)lo (2000,800,0)world")
        assertEquals(1, lines.size)
        assertEquals(1000L, lines[0].timeMs)
        assertTrue(lines[0].isWordSynced)
        assertEquals("Hello world", lines[0].text.replace("  ", " "))
    }

    @Test
    fun creditRowsAreDropped() {
        val kept = listOf(LyricLine(0, "作词 : Someone"), LyricLine(1000, "real line")).withoutCredits()
        assertEquals(listOf("real line"), kept.map { it.text })
    }
}
