package app.daze.night.recognition

import android.app.Activity
import android.Manifest
import android.content.Context
import android.media.projection.MediaProjectionManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandHorizontally
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkHorizontally
import androidx.compose.runtime.DisposableEffect
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import coil3.compose.AsyncImage
import app.daze.night.R
import app.daze.night.ui.components.NoticeAction
import app.daze.night.ui.components.NoticeAlert
import app.daze.night.ui.components.RevealIcon
import app.daze.night.ui.haptics.Haptic
import app.daze.night.ui.haptics.rememberHaptics
import app.daze.night.ui.icons.SfIcons
import dev.chrisbanes.haze.HazeState
import kotlinx.coroutines.launch
import kotlinx.coroutines.Job

private enum class RecognitionSource { NearbySound, DeviceAudio }

@Composable
fun TopBarRecognizeButton(visible: Boolean, onClick: () -> Unit) {
    val haptics = rememberHaptics()
    AnimatedVisibility(
        visible = visible,
        enter = expandHorizontally(tween(260), expandFrom = Alignment.End) + fadeIn(tween(160, delayMillis = 100)),
        exit = fadeOut(tween(120)) + shrinkHorizontally(tween(220, delayMillis = 60), shrinkTowards = Alignment.End),
    ) {
        IconButton(onClick = { haptics.play(Haptic.Select); onClick() }) {
            RevealIcon(
                SfIcons.Recognize,
                tint = MaterialTheme.colorScheme.onSurface,
                size = 22.dp,
                contentDescription = stringResource(R.string.recognize_song),
            )
        }
    }
}

@Composable
fun RecognitionSheet(hazeState: HazeState, onSearch: (String) -> Unit, onDismiss: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val status by MusicRecognitionService.recognitionStatus.collectAsState()
    var recognitionJob by remember { mutableStateOf<Job?>(null) }
    var requestedSource by remember { mutableStateOf<RecognitionSource?>(null) }
    var deviceCapture by remember { mutableStateOf(false) }

    val projection = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        val data = result.data
        if (result.resultCode == Activity.RESULT_OK && data != null) {
            deviceCapture = true
            MusicRecognitionService.startOnDeviceCapture(context, result.resultCode, data)
        } else {
            deviceCapture = false
            MusicRecognitionService.captureFailed(context.getString(R.string.recognize_capture_cancelled))
        }
    }
    val requestProjection = {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val manager = context.getSystemService(Context.MEDIA_PROJECTION_SERVICE) as MediaProjectionManager
            projection.launch(manager.createScreenCaptureIntent())
        } else {
            MusicRecognitionService.captureFailed(context.getString(R.string.recognize_device_unsupported))
        }
    }
    val permission = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        val source = requestedSource
        requestedSource = null
        if (!granted) {
            deviceCapture = false
            MusicRecognitionService.captureFailed(context.getString(R.string.recognize_permission_denied))
        } else if (source == RecognitionSource.DeviceAudio) {
            requestProjection()
        } else {
            deviceCapture = false
            recognitionJob?.cancel()
            recognitionJob = scope.launch { MusicRecognitionService.recognize(context) }
        }
    }
    val listenNearby = {
        deviceCapture = false
        recognitionJob?.cancel()
        if (MusicRecognitionService.hasRecordPermission(context)) {
            recognitionJob = scope.launch { MusicRecognitionService.recognize(context) }
        } else {
            requestedSource = RecognitionSource.NearbySound
            permission.launch(Manifest.permission.RECORD_AUDIO)
        }
    }
    val listenToDevice = {
        deviceCapture = true
        if (MusicRecognitionService.hasRecordPermission(context)) {
            requestProjection()
        } else {
            requestedSource = RecognitionSource.DeviceAudio
            permission.launch(Manifest.permission.RECORD_AUDIO)
        }
    }
    LaunchedEffect(Unit) {
        MusicRecognitionService.reset()
    }
    DisposableEffect(context) {
        onDispose {
            recognitionJob?.cancel()
            MusicRecognitionService.stopOnDeviceCapture(context)
            MusicRecognitionService.reset()
        }
    }
    val close = {
        recognitionJob?.cancel()
        MusicRecognitionService.stopOnDeviceCapture(context)
        MusicRecognitionService.reset()
        onDismiss()
    }
    val sourceActions = buildList {
        add(NoticeAction(stringResource(R.string.recognize_nearby_sound), emphasised = true, onClick = listenNearby))
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            add(NoticeAction(stringResource(R.string.recognize_device_audio), onClick = listenToDevice))
        }
        add(NoticeAction(stringResource(R.string.cancel), onClick = close))
    }
    val cancel = NoticeAction(stringResource(R.string.cancel), onClick = close)
    when (val s = status) {
        is RecognitionStatus.Success -> {
            val r = s.result
            Box {
                NoticeAlert(
                    title = r.title,
                    body = r.artist,
                    actions = listOf(
                        NoticeAction(stringResource(R.string.recognize_find), emphasised = true) {
                            close(); onSearch("${r.title} ${r.artist}")
                        },
                        NoticeAction(stringResource(R.string.recognize_again), onClick = { MusicRecognitionService.reset() }),
                        cancel,
                    ),
                    hazeState = hazeState,
                    onDismiss = close,
                )
                (r.coverArtHqUrl ?: r.coverArtUrl)?.let { cover ->
                    AsyncImage(
                        cover,
                        null,
                        Modifier.align(Alignment.Center).graphicsLayer { translationY = -130.dp.toPx() }
                            .size(120.dp).clip(RoundedCornerShape(10.dp)),
                    )
                }
            }
        }
        is RecognitionStatus.NoMatch, is RecognitionStatus.Error -> NoticeAlert(
            title = stringResource(if (s is RecognitionStatus.NoMatch) R.string.recognize_no_match else R.string.recognize_error),
            body = when (s) {
                is RecognitionStatus.NoMatch -> s.message
                is RecognitionStatus.Error -> s.message
            },
            actions = sourceActions,
            hazeState = hazeState,
            onDismiss = close,
        )
        RecognitionStatus.Ready -> NoticeAlert(
            title = stringResource(R.string.recognize_song),
            body = stringResource(R.string.recognize_choose_body),
            actions = sourceActions,
            hazeState = hazeState,
            onDismiss = close,
        )
        RecognitionStatus.Listening, RecognitionStatus.Processing -> Box {
            NoticeAlert(
                title = stringResource(if (s is RecognitionStatus.Processing) R.string.recognize_matching else R.string.recognize_listening),
                body = stringResource(if (deviceCapture) R.string.recognize_device_listening_body else R.string.recognize_listening_body),
                actions = listOf(cancel),
                hazeState = hazeState,
                onDismiss = close,
            )
            ListeningPulse(Modifier.align(Alignment.Center).graphicsLayer { translationY = -120.dp.toPx() })
        }
    }
}

@Composable
private fun ListeningPulse(modifier: Modifier) {
    val t = rememberInfiniteTransition(label = "listen")
    val scale by t.animateFloat(1f, 1.35f, infiniteRepeatable(tween(700, easing = LinearEasing), RepeatMode.Reverse), label = "pulse")
    Box(modifier.size(96.dp), contentAlignment = Alignment.Center) {
        Box(
            Modifier.size(72.dp).graphicsLayer { scaleX = scale; scaleY = scale; alpha = 1.6f - scale }
                .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.35f), CircleShape),
        )
        Box(Modifier.size(64.dp).background(MaterialTheme.colorScheme.primary, CircleShape), contentAlignment = Alignment.Center) {
            Icon(SfIcons.Recognize, null, tint = MaterialTheme.colorScheme.onPrimary, modifier = Modifier.size(30.dp))
        }
    }
}
