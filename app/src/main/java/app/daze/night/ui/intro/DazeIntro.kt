// SPDX-License-Identifier: GPL-3.0-or-later
package app.daze.night.ui.intro

import android.provider.Settings
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.ClipOp
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathFillType
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.drawscope.scale
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.graphics.vector.VectorGroup
import androidx.compose.ui.graphics.vector.VectorPath
import androidx.compose.ui.graphics.vector.toPath
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import kotlin.math.hypot
import kotlin.math.pow

@Composable
fun DazeIntro(logo: ImageVector, onFinished: () -> Unit) {
    val context = LocalContext.current
    val reducedMotion = remember {
        Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f
    }
    val clock = remember { mutableFloatStateOf(0f) }
    LaunchedEffect(Unit) {
        if (!reducedMotion) {
            var last = withFrameNanos { it }
            while (clock.floatValue < TOTAL_MS) {
                val now = withFrameNanos { it }
                val after = (clock.floatValue + ((now - last) / 1e6f).coerceAtMost(MAX_STEP_MS)).coerceAtMost(TOTAL_MS)
                last = now
                clock.floatValue = after
            }
        }
        onFinished()
    }
    if (reducedMotion) return

    val path = remember(logo) { Path().apply { fillType = PathFillType.EvenOdd; addGroup(logo.root, Offset.Zero) } }
    val aspect = logo.viewportHeight / logo.viewportWidth
    val hole = remember { Path() }
    Canvas(
        Modifier
            .fillMaxSize()
            .pointerInput(Unit) { awaitPointerEventScope { while (true) awaitPointerEvent().changes.forEach { it.consume() } } },
    ) {
        val t = clock.floatValue
        val c = center
        val r0 = 52.dp.toPx()
        val cover = hypot(size.width, size.height) / 2f * 1.05f

        val holeR = cover * outCubic(phase(t, REVEAL_START, TOTAL_MS))
        hole.reset()
        if (holeR > 0f) hole.addOval(Rect(c, holeR))
        clipPath(hole, ClipOp.Difference) {
            drawRect(Color.Black)

            val zoom = inCubic(phase(t, ZOOM_START, ZOOM_END))
            val discR = r0 * outBack(phase(t, 0f, 450f)) + (cover - r0) * zoom

            // Keep the soft expanding pulse around the logo; the splash has no separate loader.
            val pulseFade = 1f - outCubic(phase(t, 1100f, 1450f))
            if (pulseFade > 0f) {
                val pulseCycle = 620f
                val pulseTravel = 30.dp.toPx()
                for (ring in 0..1) {
                    val pulse = ((t + ring * pulseCycle / 2f) % pulseCycle) / pulseCycle
                    val radius = r0 * 1.18f + pulseTravel * pulse
                    val alpha = (1f - pulse) * 0.34f * pulseFade
                    drawCircle(
                        color = Color.White.copy(alpha = alpha),
                        radius = radius,
                        center = c,
                        style = Stroke(width = 1.6.dp.toPx()),
                    )
                }
            }

            drawCircle(Color.White, radius = discR.coerceAtLeast(0f), center = c)

            val glyphIn = phase(t, 100f, 550f)
            val w = r0 * 2f * 0.36f * outBack(glyphIn) * (1f + 16f * zoom.pow(1.6f))
            if (w > 0f) {
                translate(c.x - w / 2f, c.y - w * aspect / 2f) {
                    scale(w / logo.viewportWidth, pivot = Offset.Zero) { drawPath(path, Color.Black) }
                }
            }
        }
    }
}

private fun Path.addGroup(group: VectorGroup, offset: Offset) {
    val at = offset + Offset(group.translationX, group.translationY)
    for (node in group) when (node) {
        is VectorGroup -> addGroup(node, at)
        is VectorPath -> addPath(node.pathData.toPath(), at)
    }
}

private const val TOTAL_MS = 1950f
private const val ZOOM_START = 1250f
private const val ZOOM_END = 1730f
private const val REVEAL_START = 1650f
private const val MAX_STEP_MS = 34f

private fun phase(t: Float, start: Float, end: Float) = ((t - start) / (end - start)).coerceIn(0f, 1f)

private fun outCubic(x: Float) = 1f - (1f - x).pow(3)

private fun inCubic(x: Float) = x * x * x

private fun outBack(x: Float): Float {
    val c1 = 1.70158f
    val c3 = c1 + 1f
    return 1f + c3 * (x - 1f).pow(3) + c1 * (x - 1f).pow(2)
}
