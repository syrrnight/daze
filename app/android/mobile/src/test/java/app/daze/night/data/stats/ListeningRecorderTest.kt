package app.daze.night.data.stats

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ListeningRecorderTest {
    @Test
    fun qualifyingPlayThresholdMatchesTrackLengthAndFourMinuteCap() {
        assertFalse(ListeningRecorder.qualifies(120_000, 59_999))
        assertTrue(ListeningRecorder.qualifies(120_000, 60_000))
        assertFalse(ListeningRecorder.qualifies(600_000, 239_999))
        assertTrue(ListeningRecorder.qualifies(600_000, 240_000))
        assertFalse(ListeningRecorder.qualifies(0, 29_999))
        assertTrue(ListeningRecorder.qualifies(0, 30_000))
    }
}
