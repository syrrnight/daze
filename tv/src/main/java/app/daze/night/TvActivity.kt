package app.daze.night

import android.content.Intent
import android.os.Bundle
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.viewModels
import androidx.core.view.WindowCompat
import app.daze.night.data.listentogether.JamInviteLink
import app.daze.night.playback.MusicLink
import app.daze.night.playback.PlayerDeepLink
import app.daze.night.playback.rememberMediaController
import app.daze.night.playback.rememberPlayerState
import app.daze.night.ui.MainViewModel
import app.daze.night.ui.theme.DazeTheme
import app.daze.night.ui.tv.TvApp
import app.daze.night.ui.tv.display.TvRefreshRateController
import app.daze.night.ui.tv.theme.DazeTvTheme

/**
 * Dedicated TV Activity for Android TV, Google TV, and Fire TV devices.
 * Launched via `android.intent.category.LEANBACK_LAUNCHER`.
 */
class TvActivity : ComponentActivity() {

    private val viewModel: MainViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        // Attach TV Refresh Rate and Display Controller
        TvRefreshRateController.attach(this)

        // Make window full edge-to-edge for 1080p/4K television screens
        WindowCompat.setDecorFitsSystemWindows(window, false)
        window.addFlags(WindowManager.LayoutParams.FLAG_DRAWS_SYSTEM_BAR_BACKGROUNDS)

        app.daze.night.data.link.LinkHub.init(applicationContext, "tv")
        app.daze.night.data.link.LinkRemote.start()
        setContent {
            DazeTvTheme {
                // The phone's Material theme too, so the components shared with
                // it (lyrics, mood sleeves) are set in SF Pro on its type scale.
                DazeTheme(darkTheme = true) {
                    val mediaController = rememberMediaController()
                    androidx.compose.runtime.DisposableEffect(mediaController) {
                        app.daze.night.data.link.LinkRemote.controller = mediaController
                        onDispose { if (app.daze.night.data.link.LinkRemote.controller === mediaController) app.daze.night.data.link.LinkRemote.controller = null }
                    }
                    val playerState = rememberPlayerState(mediaController)

                    TvApp(
                        viewModel = viewModel,
                        mediaController = mediaController,
                        playerState = playerState,
                    )
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        consumeLinks(intent)
    }

    private fun consumeLinks(intent: Intent) {
        PlayerDeepLink.consume(intent)
        JamInviteLink.consume(intent)
        MusicLink.consume(intent)
    }

    override fun onDestroy() {
        // Closing the app (back out of Home, or the task being swiped away)
        // pauses the music rather than leaving it playing behind the launcher.
        if (isFinishing) {
            runCatching {
                val future = androidx.media3.session.MediaController.Builder(
                    applicationContext,
                    androidx.media3.session.SessionToken(
                        applicationContext,
                        android.content.ComponentName(
                            applicationContext,
                            app.daze.night.playback.PlaybackService::class.java,
                        ),
                    ),
                ).buildAsync()
                future.addListener({
                    runCatching { future.get().run { pause(); release() } }
                }, androidx.core.content.ContextCompat.getMainExecutor(applicationContext))
            }
        }
        super.onDestroy()
        TvRefreshRateController.detach()
    }
}
