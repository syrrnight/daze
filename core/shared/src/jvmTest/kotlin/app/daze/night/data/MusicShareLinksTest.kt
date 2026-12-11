package app.daze.night.data

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class MusicShareLinksTest {
    @Test
    fun publicAndSchemeLinksIdentifyTheSameContent() {
        for ((kind, id) in listOf("song" to "J7p4bzqLvCw", "album" to "MPREb_abc123",
            "artist" to "UClYV6hHlupm_S_ObS1W-DYw", "playlist" to "PL12345")) {
            val url = assertNotNull(MusicShareLinks.url(kind, id))
            assertEquals(MusicShareLinks.parse(url), MusicShareLinks.parse("daze://open/$kind/$id"))
        }
    }

    @Test
    fun rejectsInvalidOrSpoofedLinks() {
        for (value in listOf("https://daze.icu.evil/open/song/J7p4bzqLvCw",
            "https://evil@daze.icu/open/song/J7p4bzqLvCw", "http://daze.icu/open/song/J7p4bzqLvCw",
            "daze://open/song/short", "daze://open/playlist/%2Fetc", "daze://open/playlist/VL")) {
            assertNull(MusicShareLinks.parse(value), value)
        }
    }
}
