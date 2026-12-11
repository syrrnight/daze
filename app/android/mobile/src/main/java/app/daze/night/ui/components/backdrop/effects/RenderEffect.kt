// SPDX-License-Identifier: Apache-2.0
package app.daze.night.ui.components.backdrop.effects

import androidx.compose.ui.graphics.RenderEffect
import app.daze.night.ui.components.backdrop.BackdropEffectScope
import app.daze.night.ui.components.backdrop.internal.chain
import app.daze.night.ui.components.backdrop.isRenderEffectSupported

fun BackdropEffectScope.effect(effect: RenderEffect) {
    if (!isRenderEffectSupported()) return

    renderEffect = renderEffect.chain(effect)
}
