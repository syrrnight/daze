package app.daze.night

import app.daze.night.playback.audio.AudioBlock
import app.daze.night.playback.audio.StereoEffectsProcessor
import app.daze.night.playback.audio.DspChain
import org.junit.Assert.*
import org.junit.Test
import kotlin.math.abs

class StereoEffectsProcessorTest {
    private fun block(frames: Int, channels: Int = 2, value: Float = 0f) =
        AudioBlock(channels, frames).also { it.reset(frames); it.samples.fill(value) }

    @Test fun disabledIsExactBypass() {
        val processor = StereoEffectsProcessor()
        processor.configure(48_000, 2)
        val audio = block(4096)
        audio.samples.indices.forEach { audio.samples[it] = (it % 109 - 54) / 54f }
        val expected = audio.samples.copyOf()
        processor.process(audio)
        assertArrayEquals(expected, audio.samples, 0f)
        assertEquals(4096, audio.frameCount)
    }

    @Test fun rotationMovesBalanceWithoutChangingLengthOrStereoEnergy() {
        val processor = StereoEffectsProcessor()
        processor.setTuning(StereoEffectsProcessor.Tuning(rotation = true, rotationSeconds = 4f))
        processor.configure(48_000, 2)
        val audio = block(192_000, value = 0.25f)
        processor.process(audio)
        assertEquals(192_000, audio.frameCount)
        for (frame in 0 until audio.frameCount) {
            val left = audio.samples[frame * 2]
            val right = audio.samples[frame * 2 + 1]
            assertEquals(0.125f, left * left + right * right, 0.00001f)
        }
        assertTrue(audio.samples[48_000 * 2] < audio.samples[48_000 * 2 + 1])
        assertTrue(audio.samples[144_000 * 2] > audio.samples[144_000 * 2 + 1])
    }

    @Test fun rotationLeavesMonoAndSurroundUnchanged() {
        for (channels in listOf(1, 6, 8)) {
            val processor = StereoEffectsProcessor()
            processor.setTuning(StereoEffectsProcessor.Tuning(rotation = true))
            processor.configure(48_000, channels)
            val audio = block(1024, channels, 0.3f)
            processor.process(audio)
            assertTrue(audio.samples.all { it == 0.3f })
        }
    }

    @Test fun reverbHasDelayedFiniteDecayingTail() {
        val processor = StereoEffectsProcessor()
        processor.setTuning(StereoEffectsProcessor.Tuning(reverb = true, reverbMix = 0.5f))
        processor.configure(48_000, 2)
        val audio = block(192_000)
        audio.samples[0] = 1f
        audio.samples[1] = 1f
        processor.process(audio)
        assertTrue(audio.samples.all { it.isFinite() && abs(it) <= 1f })
        assertTrue(audio.samples.sliceArray(2 until 3408 * 2).all { it == 0f })
        assertTrue(audio.samples[3408 * 2] > 0.1f)
        assertTrue(audio.samples.takeLast(48_000).all { abs(it) < 0.00001f })
    }

    @Test fun flushingOrResettingClearsOldSongTail() {
        val processor = StereoEffectsProcessor()
        processor.setTuning(StereoEffectsProcessor.Tuning(reverb = true))
        processor.configure(48_000, 2)
        processor.process(block(2048, value = 0.4f))
        processor.flush()
        val silence = block(20_000)
        processor.process(silence)
        assertTrue(silence.samples.all { it == 0f })
        processor.reset()
        processor.configure(44_100, 2)
        processor.process(silence)
        assertTrue(silence.samples.all { it == 0f })
    }

    @Test fun turningEffectsOffSettlesToExactBypass() {
        val processor = StereoEffectsProcessor()
        processor.configure(48_000, 2)
        processor.setTuning(StereoEffectsProcessor.Tuning(rotation = true, reverb = true))
        processor.process(block(48_000, value = 0.3f))
        processor.setTuning(StereoEffectsProcessor.Tuning())
        processor.process(block(48_000, value = 0.3f))
        val audio = block(2048, value = 0.3f)
        processor.process(audio)
        assertTrue(audio.samples.all { it == 0.3f })
    }

    @Test fun invalidParametersAndSamplesCannotPoisonAudio() {
        val processor = StereoEffectsProcessor()
        processor.setTuning(StereoEffectsProcessor.Tuning(true, Float.NaN, true, Float.POSITIVE_INFINITY))
        processor.configure(48_000, 2)
        val audio = block(48_000, value = 0.2f)
        audio.samples[0] = Float.NaN
        audio.samples[1] = Float.POSITIVE_INFINITY
        processor.process(audio)
        assertTrue(audio.samples.all { it.isFinite() && abs(it) <= 1f })
    }

    @androidx.annotation.OptIn(androidx.media3.common.util.UnstableApi::class)
    @Test fun playbackChainProcessesEffectsAndFlushesBetweenSongs() {
        val chain = DspChain()
        chain.effects.setTuning(StereoEffectsProcessor.Tuning(reverb = true, reverbMix = 0.5f))
        chain.configure(48_000, 2)
        val audio = block(12_000)
        audio.samples[0] = 0.5f
        audio.samples[1] = 0.5f
        chain.process(audio)
        assertTrue(audio.samples[3408 * 2] > 0.05f)
        chain.flush()
        val nextSong = block(12_000)
        chain.process(nextSong)
        assertTrue(nextSong.samples.all { it == 0f })
        chain.reset()
    }
}
