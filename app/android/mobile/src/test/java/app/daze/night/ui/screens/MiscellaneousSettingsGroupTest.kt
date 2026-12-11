package app.daze.night.ui.screens

import app.daze.night.PodcastsSymbol
import app.daze.night.ui.components.TAB_SYMBOL_SIZE
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

class MiscellaneousSettingsGroupTest {
    @Test
    fun hidePodcastsTabUsesNavigationGlyph() {
        assertSame(PodcastsSymbol, hidePodcastsTabSymbol())
    }

    @Test
    fun hidePodcastsTabGlyphMatchesNavigationSize() {
        assertEquals(TAB_SYMBOL_SIZE, hidePodcastsTabGlyphSize())
    }
}
