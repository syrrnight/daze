package app.daze.night.recognition

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.media.AudioAttributes
import android.media.AudioFormat
import android.media.AudioPlaybackCaptureConfiguration
import android.media.AudioRecord
import android.media.projection.MediaProjection
import android.media.projection.MediaProjectionManager
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.SystemClock
import androidx.core.app.NotificationCompat
import androidx.core.content.IntentCompat
import app.daze.night.R
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream

/** Captures only audio that Android and the playing app allow to be captured. */
class DeviceAudioCaptureService : Service() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var captureJob: Job? = null
    private var projection: MediaProjection? = null
    private var projectionCallback: MediaProjection.Callback? = null
    @Volatile private var recorder: AudioRecord? = null
    @Volatile private var finished = false

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        getSystemService(NotificationManager::class.java)?.createNotificationChannel(
            NotificationChannel(CHANNEL_ID, getString(R.string.recognize_notification_channel), NotificationManager.IMPORTANCE_LOW),
        )
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            MusicRecognitionService.reset()
            finishCapture()
            return START_NOT_STICKY
        }
        if (captureJob != null) return START_NOT_STICKY

        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
            MusicRecognitionService.captureFailed(getString(R.string.recognize_device_unsupported))
            stopSelf(startId)
            return START_NOT_STICKY
        }

        promote()
        val resultCode = intent?.getIntExtra(EXTRA_RESULT_CODE, 0)
        val resultData = intent?.let {
            IntentCompat.getParcelableExtra(it, EXTRA_RESULT_DATA, Intent::class.java)
        }
        if (resultCode == null || resultData == null) {
            MusicRecognitionService.captureFailed(getString(R.string.recognize_capture_cancelled))
            finishCapture()
            return START_NOT_STICKY
        }

        try {
            val manager = getSystemService(MediaProjectionManager::class.java)
            projection = manager.getMediaProjection(resultCode, resultData)
            val activeProjection = projection ?: error("Android did not provide an audio capture session")
            projectionCallback = object : MediaProjection.Callback() {
                override fun onStop() {
                    if (!finished) {
                        MusicRecognitionService.captureFailed(getString(R.string.recognize_capture_stopped))
                        finishCapture(stopProjection = false)
                    }
                }
            }.also { activeProjection.registerCallback(it, Handler(Looper.getMainLooper())) }
            MusicRecognitionService.captureStarted()
            captureJob = scope.launch {
                try {
                    val audio = captureTenSeconds(activeProjection)
                    currentCoroutineContext().ensureActive()
                    MusicRecognitionService.recognizeCapturedAudio(audio)
                } catch (cancelled: CancellationException) {
                    throw cancelled
                } catch (error: Exception) {
                    if (currentCoroutineContext().isActive) {
                        MusicRecognitionService.captureFailed(
                            error.message ?: getString(R.string.recognize_device_capture_failed),
                        )
                    }
                } finally {
                    finishCapture(cancelCaptureJob = false)
                }
            }
        } catch (error: Exception) {
            MusicRecognitionService.captureFailed(error.message ?: getString(R.string.recognize_device_capture_failed))
            finishCapture()
        }
        return START_NOT_STICKY
    }

    private fun promote() {
        val notification: Notification = NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification_logo)
            .setContentTitle(getString(R.string.recognize_notification_title))
            .setContentText(getString(R.string.recognize_notification_body))
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .setOngoing(true)
            .setSilent(true)
            .addAction(
                0,
                getString(R.string.cancel),
                android.app.PendingIntent.getService(
                    this,
                    1,
                    Intent(this, DeviceAudioCaptureService::class.java).setAction(ACTION_STOP),
                    android.app.PendingIntent.FLAG_UPDATE_CURRENT or android.app.PendingIntent.FLAG_IMMUTABLE,
                ),
            )
            .build()
        startForeground(
            NOTIFICATION_ID,
            notification,
            ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION,
        )
    }

    private suspend fun captureTenSeconds(activeProjection: MediaProjection): ByteArray = withContext(Dispatchers.IO) {
        val sampleRate = VibraSignature.REQUIRED_SAMPLE_RATE
        val channelMask = AudioFormat.CHANNEL_IN_MONO
        val encoding = AudioFormat.ENCODING_PCM_16BIT
        val minimumBuffer = AudioRecord.getMinBufferSize(sampleRate, channelMask, encoding)
        require(minimumBuffer > 0) { "Android returned an invalid audio capture buffer size" }
        val config = AudioPlaybackCaptureConfiguration.Builder(activeProjection)
            .addMatchingUsage(AudioAttributes.USAGE_MEDIA)
            .addMatchingUsage(AudioAttributes.USAGE_GAME)
            .addMatchingUsage(AudioAttributes.USAGE_UNKNOWN)
            .build()
        val format = AudioFormat.Builder()
            .setEncoding(encoding)
            .setSampleRate(sampleRate)
            .setChannelMask(channelMask)
            .build()
        val audioRecord = AudioRecord.Builder()
            .setAudioFormat(format)
            .setAudioPlaybackCaptureConfig(config)
            .setBufferSizeInBytes(maxOf(minimumBuffer, sampleRate * 2 / 2))
            .build()
        recorder = audioRecord
        check(audioRecord.state == AudioRecord.STATE_INITIALIZED) {
            audioRecord.release()
            recorder = null
            "Android could not initialize device audio capture"
        }

        val output = ByteArrayOutputStream(sampleRate * 2 * 10)
        val buffer = ByteArray(maxOf(minimumBuffer, sampleRate * 2 / 2))
        val startedAt = SystemClock.elapsedRealtime()
        try {
            audioRecord.startRecording()
            while (SystemClock.elapsedRealtime() - startedAt < RECORDING_DURATION_MS && currentCoroutineContext().isActive) {
                val count = audioRecord.read(buffer, 0, buffer.size, AudioRecord.READ_BLOCKING)
                if (count > 0) output.write(buffer, 0, count)
                else if (count < 0) error("Device audio capture failed: $count")
            }
            currentCoroutineContext().ensureActive()
        } finally {
            runCatching { if (audioRecord.recordingState == AudioRecord.RECORDSTATE_RECORDING) audioRecord.stop() }
            audioRecord.release()
            if (recorder === audioRecord) recorder = null
        }
        output.toByteArray().also {
            require(it.isNotEmpty()) { getString(R.string.recognize_no_capturable_audio) }
        }
    }

    private fun finishCapture(cancelCaptureJob: Boolean = true, stopProjection: Boolean = true) {
        if (finished) return
        finished = true
        val activeJob = captureJob
        captureJob = null
        if (cancelCaptureJob) activeJob?.cancel()
        recorder?.let { audioRecord ->
            runCatching { if (audioRecord.recordingState == AudioRecord.RECORDSTATE_RECORDING) audioRecord.stop() }
        }
        projection?.let { activeProjection ->
            projectionCallback?.let { callback -> runCatching { activeProjection.unregisterCallback(callback) } }
            if (stopProjection) runCatching { activeProjection.stop() }
        }
        projectionCallback = null
        projection = null
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    override fun onDestroy() {
        finishCapture()
        scope.cancel()
        super.onDestroy()
    }

    companion object {
        const val EXTRA_RESULT_CODE = "result_code"
        const val EXTRA_RESULT_DATA = "result_data"
        private const val ACTION_STOP = "app.daze.night.recognition.STOP_CAPTURE"
        private const val CHANNEL_ID = "song_recognition"
        private const val NOTIFICATION_ID = 0x8176
        private const val RECORDING_DURATION_MS = 10_000L

        fun stop(context: android.content.Context) {
            context.stopService(Intent(context, DeviceAudioCaptureService::class.java))
        }
    }
}
