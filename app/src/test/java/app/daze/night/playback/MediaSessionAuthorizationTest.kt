package app.daze.night.playback

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MediaSessionAuthorizationTest {

    @Test
    fun `own app and system media controllers are allowed`() {
        assertTrue(isControllerAllowed("app.daze.night", "app.daze.night", false, false, false))
        assertTrue(isControllerAllowed("com.android.systemui", "app.daze.night", false, false, false))
        assertTrue(isControllerAllowed("com.google.android.projection.gearhead", "app.daze.night", false, false, false))
    }

    @Test
    fun `automotive and trusted controllers keep working`() {
        assertTrue(isControllerAllowed("vendor.car", "app.daze.night", false, true, false))
        assertTrue(isControllerAllowed("vendor.companion", "app.daze.night", false, false, true))
        assertTrue(isControllerAllowed("vendor.trusted", "app.daze.night", true, false, false))
    }

    @Test
    fun `an unknown third-party app is rejected`() {
        assertFalse(isControllerAllowed("com.example.malware", "app.daze.night", false, false, false))
    }
}
