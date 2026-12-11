package app.daze.night.recognition

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.media.AudioFormat
import android.media.AudioRecord
import android.media.MediaRecorder
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream
import java.nio.ByteOrder

object MusicRecognitionService {
    
    private const val RECORDING_SAMPLE_RATE = VibraSignature.REQUIRED_SAMPLE_RATE
    private const val CHANNEL_CONFIG = AudioFormat.CHANNEL_IN_MONO
    private const val AUDIO_FORMAT = AudioFormat.ENCODING_PCM_16BIT
    private const val RECORDING_DURATION_MS = 10000L
    
    private val _recognitionStatus = MutableStateFlow<RecognitionStatus>(RecognitionStatus.Ready)
    val recognitionStatus: StateFlow<RecognitionStatus> = _recognitionStatus.asStateFlow()
    
    fun hasRecordPermission(context: Context): Boolean {
        return ContextCompat.checkSelfPermission(
            context, 
            Manifest.permission.RECORD_AUDIO
        ) == PackageManager.PERMISSION_GRANTED
    }
    
    @SuppressLint("MissingPermission")
    suspend fun recognize(context: Context): RecognitionStatus = withContext(Dispatchers.IO) {
        if (!hasRecordPermission(context)) {
            return@withContext RecognitionStatus.Error("Microphone permission not granted")
        }
        
        _recognitionStatus.value = RecognitionStatus.Listening
        
        try {
            val audioData = recordAudio()
            currentCoroutineContext().ensureActive()
            recognizeCapturedAudio(audioData)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _recognitionStatus.value = RecognitionStatus.Error(e.message ?: "Recognition failed")
            _recognitionStatus.value
        }
    }

    internal suspend fun recognizeCapturedAudio(audioData: ByteArray): RecognitionStatus = withContext(Dispatchers.IO) {
        _recognitionStatus.value = RecognitionStatus.Processing
        try {
            val decodedAudio = DecodedAudio(
                data = audioData,
                channelCount = 1,
                sampleRate = RECORDING_SAMPLE_RATE,
                pcmEncoding = AUDIO_FORMAT,
            )
            val resampledAudio = AudioResampler.resample(
                decodedAudio,
                VibraSignature.REQUIRED_SAMPLE_RATE,
            ).getOrElse { error ->
                _recognitionStatus.value = RecognitionStatus.Error("Failed to resample audio: ${error.message}")
                return@withContext _recognitionStatus.value
            }
            require(
                resampledAudio.channelCount == 1 &&
                    resampledAudio.sampleRate == VibraSignature.REQUIRED_SAMPLE_RATE &&
                    resampledAudio.pcmEncoding == AudioFormat.ENCODING_PCM_16BIT &&
                    ByteOrder.nativeOrder() == ByteOrder.LITTLE_ENDIAN &&
                    resampledAudio.data.isNotEmpty() &&
                    resampledAudio.data.size % 2 == 0,
            ) { "Invalid audio format for fingerprint generation" }
            val signature = VibraSignature.fromI16(resampledAudio.data)
            val sampleDurationMs = (resampledAudio.data.size / 2) * 1000L / VibraSignature.REQUIRED_SAMPLE_RATE
            Shazam.recognize(signature, sampleDurationMs).fold(
                onSuccess = { RecognitionStatus.Success(it) },
                onFailure = { error ->
                    val message = error.message ?: "Unknown error"
                    if (message.contains("No match", ignoreCase = true)) {
                        RecognitionStatus.NoMatch("No matches found. Try again with clearer audio.")
                    } else {
                        RecognitionStatus.Error(message)
                    }
                },
            ).also { _recognitionStatus.value = it }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            RecognitionStatus.Error(e.message ?: "Recognition failed").also { _recognitionStatus.value = it }
        }
    }

    fun startOnDeviceCapture(context: Context, resultCode: Int, resultData: Intent) {
        _recognitionStatus.value = RecognitionStatus.Listening
        val intent = Intent(context, DeviceAudioCaptureService::class.java)
            .putExtra(DeviceAudioCaptureService.EXTRA_RESULT_CODE, resultCode)
            .putExtra(DeviceAudioCaptureService.EXTRA_RESULT_DATA, resultData)
        runCatching { ContextCompat.startForegroundService(context, intent) }
            .onFailure { _recognitionStatus.value = RecognitionStatus.Error(it.message ?: "Could not start device audio capture") }
    }

    fun stopOnDeviceCapture(context: Context) {
        DeviceAudioCaptureService.stop(context)
    }

    internal fun captureStarted() {
        _recognitionStatus.value = RecognitionStatus.Listening
    }

    internal fun captureFailed(message: String) {
        _recognitionStatus.value = RecognitionStatus.Error(message)
    }
    
    @SuppressLint("MissingPermission")
    private suspend fun recordAudio(): ByteArray = withContext(Dispatchers.IO) {
        val bufferSize = AudioRecord.getMinBufferSize(
            RECORDING_SAMPLE_RATE, 
            CHANNEL_CONFIG, 
            AUDIO_FORMAT
        )
        if (bufferSize <= 0) error("Invalid audio buffer size: $bufferSize")
        val audioRecord = AudioRecord(
            MediaRecorder.AudioSource.MIC,
            RECORDING_SAMPLE_RATE,
            CHANNEL_CONFIG,
            AUDIO_FORMAT,
            bufferSize
        )
        if (audioRecord.state != AudioRecord.STATE_INITIALIZED) {
            audioRecord.release()
            error("Microphone could not be initialized")
        }
        
        val outputStream = ByteArrayOutputStream()
        val buffer = ByteArray(bufferSize)
        val startTime = android.os.SystemClock.elapsedRealtime()
        
        try {
            audioRecord.startRecording()
            
            while (android.os.SystemClock.elapsedRealtime() - startTime < RECORDING_DURATION_MS && isActive) {
                val bytesRead = audioRecord.read(buffer, 0, bufferSize)
                if (bytesRead > 0) {
                    outputStream.write(buffer, 0, bytesRead)
                } else if (bytesRead < 0) {
                    error("Microphone recording failed: $bytesRead")
                }
            }
        } finally {
            runCatching { audioRecord.stop() }
            audioRecord.release()
        }
        
        currentCoroutineContext().ensureActive()
        outputStream.toByteArray().also { require(it.isNotEmpty()) { "No audio was recorded" } }
    }
    
    fun reset() {
        _recognitionStatus.value = RecognitionStatus.Ready
    }
}
