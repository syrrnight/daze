package app.daze.night.ui.components.floatingtabbar

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import org.junit.Assert.assertFalse
import org.junit.Test

class FloatingTabBarScrollConnectionTest {
    @Test
    fun neverBehaviorKeepsNavigationExpandedWhileContentScrolls() {
        val connection = FloatingTabBarScrollConnection(
            scrollThresholdPx = 50f,
            inlineBehavior = FloatingTabBarInlineBehavior.Never,
        )

        connection.onPreScroll(Offset(0f, -200f), NestedScrollSource.UserInput)
        connection.onPreScroll(Offset(0f, 200f), NestedScrollSource.UserInput)

        assertFalse(connection.isInline)
    }
}
