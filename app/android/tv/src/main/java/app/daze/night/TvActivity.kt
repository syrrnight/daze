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
import app.daze.night.ui.intro.DazeIntro
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.vectorResource
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.Modifier
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import app.daze.night.R

class TvActivity : ComponentActivity() {

    private val viewModel: MainViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        TvRefreshRateController.attach(this)

        WindowCompat.setDecorFitsSystemWindows(window, false)
        window.addFlags(WindowManager.LayoutParams.FLAG_DRAWS_SYSTEM_BAR_BACKGROUNDS)

        val playIntro = savedInstanceState == null && intent?.categories.orEmpty()
            .any { it == Intent.CATEGORY_LAUNCHER || it == Intent.CATEGORY_LEANBACK_LAUNCHER }
        setContent {
            var showIntro by rememberSaveable { mutableStateOf(playIntro) }
            DazeTvTheme {
                DazeTheme(darkTheme = true) {
                    val mediaController = rememberMediaController()
                    val playerState = rememberPlayerState(mediaController)

                    Box(Modifier.fillMaxSize()) {
                        TvApp(
                            viewModel = viewModel,
                            mediaController = mediaController,
                            playerState = playerState,
                        )
                        if (showIntro) DazeIntro(
                            logo = ImageVector.vectorResource(R.drawable.ic_logo),
                            onFinished = { showIntro = false },
                        )
                    }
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
