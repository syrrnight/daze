package app.daze.night.ui.icons

import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.size
import androidx.compose.material3.LocalContentColor
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.layout.boundsInWindow
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.painter.Painter
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import com.composables.sfsymbols.SfBounceDirection
import com.composables.sfsymbols.SfEffectScope
import com.composables.sfsymbols.SfSymbol
import com.composables.sfsymbols.SfSymbolEffect
import com.composables.sfsymbols.SfSymbolIcon
import com.composables.sfsymbols.SfWeight
import androidx.compose.material3.Icon as MaterialIcon

/**
 * The one icon every screen draws with. A [SfIcons] symbol is drawn by the SF Symbols engine and, as in
 * Apple's apps, bounces layer by layer (each layer 80 ms after the last) when it appears and whenever the
 * symbol it shows changes, a heart turning solid, a play becoming a pause. Anything that is not a symbol
 * (a Painter, a bitmap, a custom vector) is drawn as Material's Icon would.
 *
 */
@Composable
fun Icon(
    imageVector: ImageVector,
    contentDescription: String?,
    modifier: Modifier = Modifier,
    tint: Color = LocalContentColor.current,
) {
    val symbol = remember(imageVector) { SfIcons.symbolFor(imageVector)?.let { SfSymbol.named(it) } }
    if (symbol == null) {
        MaterialIcon(imageVector, contentDescription, modifier, tint)
        return
    }
    // Material's Icon is 24dp unless told otherwise; the engine wants the size spelled out.
    val window = LocalWindowInfo.current.containerSize
    var onScreen by remember { mutableStateOf(false) }
    BoxWithConstraints(
        modifier.onGloballyPositioned { c ->
            val b = c.boundsInWindow()
            val now = b.right > 0f && b.bottom > 0f && b.left < window.width && b.top < window.height
            if (now != onScreen) onScreen = now
        },
        contentAlignment = Alignment.Center,
    ) {
        val side: Dp = if (constraints.hasBoundedWidth && constraints.minWidth == constraints.maxWidth) maxWidth
        else if (constraints.hasBoundedHeight && constraints.minHeight == constraints.maxHeight) maxHeight
        else 24.dp
        var played by remember { mutableIntStateOf(0) }
        // Plays each time the icon scrolls into view (or its symbol changes), not only on first composition.
        LaunchedEffect(symbol, onScreen) { if (onScreen) played += 1 }
        SfSymbolIcon(
            symbol = symbol,
            modifier = Modifier.size(side),
            size = side,
            weight = SfWeight.Bold,
            tint = tint,
            effect = SfSymbolEffect.Bounce(SfBounceDirection.Up, SfEffectScope.ByLayer),
            trigger = played,
            contentDescription = contentDescription,
        )
    }
}

@Composable
fun Icon(painter: Painter, contentDescription: String?, modifier: Modifier = Modifier, tint: Color = LocalContentColor.current) =
    MaterialIcon(painter, contentDescription, modifier, tint)

@Composable
fun Icon(bitmap: ImageBitmap, contentDescription: String?, modifier: Modifier = Modifier, tint: Color = LocalContentColor.current) =
    MaterialIcon(bitmap, contentDescription, modifier, tint)
