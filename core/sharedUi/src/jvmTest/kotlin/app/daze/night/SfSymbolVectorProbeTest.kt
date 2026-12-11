package app.daze.night

import androidx.compose.ui.graphics.vector.*
import com.composables.sfsymbols.SfSymbol
import app.daze.night.ui.components.sfSymbol
import app.daze.night.ui.icons.SfIcons
import kotlin.test.Test

class SfSymbolVectorProbeTest {
    @Test
    fun probeAndroidSymbols() {
        for ((key, vector) in listOf("home" to SfIcons.Home, "explore" to SfIcons.TabExplore, "library" to SfIcons.TabLibrary, "search" to SfIcons.Search, "artist" to SfIcons.Artist, "next" to SfIcons.FastForward, "previous" to SfIcons.FastRewind, "volume" to SfIcons.VolumeUp, "recognize" to SfIcons.Recognize)) {
            val symbol = vector.sfSymbol()
            println("SF_PROBE $key vector=${vector.name} viewport=${vector.viewportWidth}x${vector.viewportHeight} symbol=${symbol?.name} layers=${symbol?.layers?.size} exact=${symbol?.hasExactLayers}")
            fun walk(group: VectorGroup, depth: Int) {
                for (node in group) when (node) {
                    is VectorPath -> {
                        println("SF_PATH $key depth=$depth name=${node.name} nodes=${node.pathData.joinToString()}")
                        if (key == "recognize") println("SF_SVG_PATH d=${node.pathData.joinToString("") { p -> when (p) { is PathNode.MoveTo -> "M${p.x} ${p.y}"; is PathNode.LineTo -> "L${p.x} ${p.y}"; is PathNode.CurveTo -> "C${p.x1} ${p.y1} ${p.x2} ${p.y2} ${p.x3} ${p.y3}"; is PathNode.Close -> "Z"; else -> "" } }}")
                    }
                    is VectorGroup -> walk(node, depth + 1)
                }
            }
            walk(vector.root, 0)
        }
        val recognize = SfSymbol.named("waveform.badge.mic")
        println("SF_NAMED_RECOGNIZE ${recognize?.name} layers=${recognize?.layers?.size} exact=${recognize?.hasExactLayers}")
    }
}
