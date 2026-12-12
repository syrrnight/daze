package app.daze.night.playback.audio

import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.exp
import kotlin.math.roundToInt
import kotlin.math.sin
import kotlin.math.sqrt

class StereoEffectsProcessor : FloatAudioProcessor {
    data class Tuning(
        val rotation: Boolean = false,
        val rotationSeconds: Float = 8f,
        val reverb: Boolean = false,
        val reverbMix: Float = 0.2f,
    )

    @Volatile private var tuning = Tuning()
    private var rate = 0
    private var channels = 0
    private var history = FloatArray(0)
    private var historyFrames = 0
    private var writeFrame = 0
    private var taps = IntArray(3)
    private var phase = 0.0
    private var smoothing = 0f
    private var rotationMix = 0f
    private var reverbMix = 0f
    private var idle = true

    fun setTuning(value: Tuning) {
        tuning = value.copy(
            rotationSeconds = value.rotationSeconds.takeIf(Float::isFinite)?.coerceIn(4f, 30f) ?: 8f,
            reverbMix = value.reverbMix.takeIf(Float::isFinite)?.coerceIn(0f, 0.5f) ?: 0.2f,
        )
    }

    override fun configure(sampleRate: Int, channelCount: Int) {
        rate = sampleRate
        channels = channelCount
        if (rate <= 0 || channels !in 1..8) {
            history = FloatArray(0)
            return
        }
        taps = floatArrayOf(0.071f, 0.113f, 0.173f).map { (rate * it).roundToInt().coerceAtLeast(1) }.toIntArray()
        historyFrames = taps[2] + 1
        if (history.size != historyFrames * channels) history = FloatArray(historyFrames * channels)
        smoothing = (1.0 - exp(-1.0 / (0.02 * rate))).toFloat()
        flush()
    }

    override fun process(block: AudioBlock) {
        if (history.isEmpty() || block.channelCount != channels || block.frameCount == 0) return
        val settings = tuning
        val rotation = if (settings.rotation && channels == 2) 1f else 0f
        val reverb = if (settings.reverb) settings.reverbMix else 0f
        if (rotation == 0f && reverb == 0f && abs(rotationMix) < 0.0001f && abs(reverbMix) < 0.0001f) {
            if (!idle) flush()
            return
        }
        idle = false
        var frame = 0
        while (frame < block.frameCount) {
            rotationMix += smoothing * (rotation - rotationMix)
            reverbMix += smoothing * (reverb - reverbMix)
            val base = frame * channels
            if (channels == 2 && rotationMix > 0.0001f) {
                val pan = sin(phase).toFloat() * 0.95f * rotationMix
                block.samples[base] *= sqrt(1f - pan)
                block.samples[base + 1] *= sqrt(1f + pan)
                phase = (phase + 2 * PI / (rate * settings.rotationSeconds)) % (2 * PI)
            }
            val tapA = (writeFrame + historyFrames - taps[0]) % historyFrames * channels
            val tapB = (writeFrame + historyFrames - taps[1]) % historyFrames * channels
            val tapC = (writeFrame + historyFrames - taps[2]) % historyFrames * channels
            var channel = 0
            while (channel < channels) {
                val index = base + channel
                val dry = block.samples[index].takeIf(Float::isFinite) ?: 0f
                val tail = (history[tapA + channel] + history[tapB + channel] + history[tapC + channel]) / 3f
                history[writeFrame * channels + channel] = dry + tail * 0.45f
                block.samples[index] = (dry * (1f - reverbMix) + tail * reverbMix).coerceIn(-1f, 1f)
                channel++
            }
            writeFrame = (writeFrame + 1) % historyFrames
            frame++
        }
    }

    override fun flush() {
        history.fill(0f)
        writeFrame = 0
        phase = 0.0
        rotationMix = 0f
        reverbMix = 0f
        idle = true
    }

    override fun reset() {
        flush()
        history = FloatArray(0)
        rate = 0
        channels = 0
    }
}
