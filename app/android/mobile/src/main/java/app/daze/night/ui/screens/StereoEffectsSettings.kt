package app.daze.night.ui.screens

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.daze.night.R
import app.daze.night.data.settings.AppSettings
import app.daze.night.ui.components.IosSwitch
import app.daze.night.ui.icons.SfIcons
import kotlin.math.roundToInt

@Composable
internal fun StereoEffectsSettings(search: SettingsSearch, bitPerfectReady: Boolean) {
    val rotation by AppSettings.rotationAudio.collectAsStateWithLifecycle()
    val seconds by AppSettings.rotationSeconds.collectAsStateWithLifecycle()
    val reverb by AppSettings.reverb.collectAsStateWithLifecycle()
    val mix by AppSettings.reverbMix.collectAsStateWithLifecycle()
    val spatialAudio by AppSettings.spatialAudio.collectAsStateWithLifecycle()
    SearchableSettingsGroup(search, header = stringResource(R.string.audio_effects)) {
        val spatialAudioTitle = stringResource(R.string.spatial_audio)
        row(spatialAudioTitle, "surround", "3d") {
            BypassedByBitPerfect(bitPerfectReady) {
                SettingsRow(
                    icon = SfIcons.SurroundSound,
                    title = spatialAudioTitle,
                    subtitle = stringResource(R.string.spatial_audio_subtitle),
                    trailing = {
                        IosSwitch(checked = spatialAudio, onCheckedChange = AppSettings::setSpatialAudio)
                    },
                    onClick = { AppSettings.setSpatialAudio(!spatialAudio) },
                )
            }
        }
        val rotationTitle = stringResource(R.string.audio_rotation)
        row(rotationTitle, "8d", "pan", "rotate") {
            BypassedByBitPerfect(bitPerfectReady) {
                SettingsRow(icon = SfIcons.SurroundSound, title = rotationTitle,
                    subtitle = stringResource(R.string.audio_rotation_subtitle),
                    trailing = { IosSwitch(checked = rotation, onCheckedChange = AppSettings::setRotationAudio) },
                    onClick = { AppSettings.setRotationAudio(!rotation) })
            }
        }
        if (rotation) {
            val durationTitle = stringResource(R.string.audio_rotation_time)
            row(durationTitle, "8d", "speed", "rotation") {
                BypassedByBitPerfect(bitPerfectReady) {
                    SliderRow(icon = SfIcons.SurroundSound, title = durationTitle,
                        value = stringResource(R.string.audio_effect_seconds, seconds.roundToInt()),
                        sliderValue = seconds, onSliderValue = AppSettings::setRotationSeconds,
                        valueRange = 4f..30f, steps = 25)
                }
            }
        }
        val reverbTitle = stringResource(R.string.audio_reverb)
        row(reverbTitle, "reverb", "room", "ambience") {
            BypassedByBitPerfect(bitPerfectReady) {
                SettingsRow(icon = SfIcons.Waves, title = reverbTitle,
                    subtitle = stringResource(R.string.audio_reverb_subtitle),
                    trailing = { IosSwitch(checked = reverb, onCheckedChange = AppSettings::setReverb) },
                    onClick = { AppSettings.setReverb(!reverb) })
            }
        }
        if (reverb) {
            val amountTitle = stringResource(R.string.audio_reverb_amount)
            row(amountTitle, "reverb", "wet", "mix") {
                BypassedByBitPerfect(bitPerfectReady) {
                    SliderRow(icon = SfIcons.Waves, title = amountTitle,
                        value = "${(mix * 100).roundToInt()}%", sliderValue = mix,
                        onSliderValue = AppSettings::setReverbMix, valueRange = 0f..0.5f, steps = 49)
                }
            }
        }
    }
}
