package app.daze.night

import app.daze.night.data.canvas.CommunityCanvas
import org.junit.Assert.assertEquals
import org.junit.Test

class CommunityCanvasTest {
    @Test
    fun keyMatchesWorker() {
        assertEquals("blinding lights|the weeknd", CommunityCanvas.key("  Blinding   Lights ", "The Weeknd - Topic"))
        assertEquals("a|b - topic x", CommunityCanvas.key("A", "B - Topic X"))
    }

    @Test
    fun targetPathsMatchUploader() {
        assertEquals("https://canvas.daze.icu/9qnqYL0eNNI.mp4", CommunityCanvas.targetUrl("song", "9qnqYL0eNNI"))
        assertEquals("https://canvas.daze.icu/album/MPREb_test.mp4", CommunityCanvas.targetUrl("album", "MPREb_test"))
        assertEquals("https://canvas.daze.icu/playlist/PL123.mp4", CommunityCanvas.targetUrl("playlist", "VLPL123"))
        assertEquals("https://canvas.daze.icu/artist/UC123456789.mp4", CommunityCanvas.targetUrl("artist", "UC123456789"))
        assertEquals(null, CommunityCanvas.targetUrl("playlist", "../secret"))
    }
}
