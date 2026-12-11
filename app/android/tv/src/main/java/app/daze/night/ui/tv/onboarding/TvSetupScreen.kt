package app.daze.night.ui.tv.onboarding

import app.daze.night.ui.icons.SfIcons
import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.res.vectorResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import app.daze.night.R
import app.daze.night.data.settings.AppSettings
import app.daze.night.data.settings.TvSettings
import app.daze.night.ui.MainViewModel
import app.daze.night.ui.intro.DazeIntro
import app.daze.night.ui.tv.TvAppMark
import app.daze.night.ui.tv.audio.TvSpatialAudioEngine
import app.daze.night.ui.tv.components.TvButton
import app.daze.night.ui.tv.components.TvListRow
import app.daze.night.ui.tv.components.tvClick
import app.daze.night.ui.tv.components.tvInitialFocus
import app.daze.night.ui.tv.components.tvLift
import app.daze.night.ui.tv.dialogs.TvAccountDialog
import app.daze.night.ui.tv.personalization.AppThemeOption
import app.daze.night.ui.tv.theme.TvDarkPalette
import app.daze.night.ui.tv.theme.TvGlass
import app.daze.night.ui.tv.theme.TvMidnightPalette
import app.daze.night.ui.tv.theme.TvOledPalette
import app.daze.night.ui.tv.theme.TvType

private enum class SetupStep { Welcome, SignIn, Appearance, Preferences, Done }

@Composable
fun TvSetupScreen(
    viewModel: MainViewModel,
    onComplete: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var step by remember { mutableStateOf(SetupStep.Welcome) }
    var theme by remember { mutableStateOf(AppThemeOption.fromId(TvSettings.tvTheme.value)) }
    var finishing by remember { mutableStateOf(false) }

    val finish: () -> Unit = { if (!finishing) finishing = true }

    BackHandler(enabled = step != SetupStep.Welcome && !finishing) {
        step = SetupStep.entries[step.ordinal - 1]
    }

    Box(modifier = modifier.fillMaxSize()) {
        AnimatedContent(
            targetState = step,
            transitionSpec = {
                val forward = targetState.ordinal > initialState.ordinal
                (slideInHorizontally(tween(320)) { if (forward) it / 6 else -it / 6 } + fadeIn(tween(320)))
                    .togetherWith(slideOutHorizontally(tween(240)) { if (forward) -it / 6 else it / 6 } + fadeOut(tween(200)))
            },
            label = "setupStep",
            modifier = Modifier.fillMaxSize(),
        ) { current ->
            when (current) {
            SetupStep.Welcome -> TvSetupPage(
                title = "Welcome to daze",
                message = "Your music, made for the big screen.",
                hero = { TvAppMark(size = 106.dp) },
            ) {
                TvSetupButton("Continue", initialFocus = true) { step = SetupStep.SignIn }
                TvSetupButton("Set Up Later") { finish() }
            }
            SetupStep.SignIn -> TvSignInStep(
                viewModel = viewModel,
                onContinue = { step = SetupStep.Appearance },
            )
            SetupStep.Appearance -> TvSetupPage(
                title = "Choose a Look",
                message = "You can change this later in Settings.",
                hero = {
                    Row(horizontalArrangement = Arrangement.spacedBy(22.dp)) {
                        AppThemeOption.entries.forEach { option ->
                            TvThemeSwatch(
                                option = option,
                                selected = option == theme,
                                initialFocus = option == theme,
                                onClick = { theme = option },
                            )
                        }
                    }
                },
            ) {
                TvSetupButton("Continue") {
                    TvSettings.setTvTheme(theme.id)
                    step = SetupStep.Preferences
                }
            }
            SetupStep.Preferences -> TvPreferencesStep(onContinue = { step = SetupStep.Done })
            SetupStep.Done -> TvSetupPage(
                title = "You're All Set",
                message = "Find music in Home and Explore. Everything you save is in Library.",
                hero = {
                    Icon(
                        imageVector = SfIcons.CheckCircle,
                        contentDescription = null,
                        tint = Color.White,
                        modifier = Modifier.size(77.dp),
                    )
                },
            ) {
                TvSetupButton("Start Listening", initialFocus = true) { finish() }
            }
            }
        }
        if (finishing) {
            DazeIntro(
                logo = ImageVector.vectorResource(R.drawable.ic_logo),
                onFinished = {
                    TvSettings.setTvPersonalization(
                        nickname = TvSettings.tvNickname.value,
                        themeId = theme.id,
                        version = 1,
                    )
                    onComplete()
                },
            )
        }
    }
}

@Composable
private fun TvSetupPage(
    title: String,
    message: String,
    hero: @Composable () -> Unit,
    buttons: @Composable ColumnScope.() -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(horizontal = 38.dp, vertical = 35.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) { hero() }
        Spacer(modifier = Modifier.height(29.dp))
        Text(text = title, style = TvType.LargeTitle, color = TvGlass.TextPrimary, textAlign = TextAlign.Center)
        Spacer(modifier = Modifier.height(8.dp))
        Text(
            text = message,
            style = TvType.Body.copy(fontWeight = androidx.compose.ui.text.font.FontWeight.W400),
            color = TvGlass.TextSecondary,
            textAlign = TextAlign.Center,
            modifier = Modifier.widthIn(max = 448.dp),
        )
        Spacer(modifier = Modifier.height(24.dp))
        Column(
            modifier = Modifier.width(304.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
            content = buttons,
        )
    }
}

@Composable
private fun TvSetupButton(text: String, initialFocus: Boolean = false, onClick: () -> Unit) {
    TvButton(
        text = text,
        onClick = onClick,
        modifier = Modifier
            .fillMaxWidth()
            .tvInitialFocus(initialFocus),
    )
}

@Composable
private fun TvSignInStep(viewModel: MainViewModel, onContinue: () -> Unit) {
    val signedIn by viewModel.signedIn.collectAsState()
    val account by viewModel.account.collectAsState()
    var signingIn by remember { mutableStateOf(false) }

    LaunchedEffect(signedIn) {
        if (signedIn && signingIn) {
            signingIn = false
            onContinue()
        }
    }

    TvSetupPage(
        title = if (signedIn) "Signed In" else "Sign In to YouTube Music",
        message = if (signedIn) {
            "daze will use ${account?.name ?: "your account"}'s library and recommendations."
        } else {
            "Bring your library, playlists and recommendations. You can also do this later in Settings."
        },
        hero = { TvAppMark(size = 77.dp) },
    ) {
        if (signedIn) {
            TvSetupButton("Continue", initialFocus = true, onClick = onContinue)
        } else {
            TvSetupButton("Sign In", initialFocus = true) { signingIn = true }
            TvSetupButton("Not Now", onClick = onContinue)
        }
    }

    if (signingIn && !signedIn) {
        TvAccountDialog(viewModel = viewModel, onDismiss = { signingIn = false }, allowPhoneSignIn = false)
    }
}

@Composable
private fun TvPreferencesStep(onContinue: () -> Unit) {
    val lyrics by AppSettings.syncedLyrics.collectAsState()
    val canvas by AppSettings.animatedCanvas.collectAsState()
    val automix by AppSettings.smartFadeEnabled.collectAsState()
    val autoDownloadListenedSongs by AppSettings.autoDownloadListenedSongs.collectAsState()
    val spatial by TvSettings.spatialAudioEnabled.collectAsState()
    val rotation by AppSettings.rotationAudio.collectAsState()
    val rotationSeconds by AppSettings.rotationSeconds.collectAsState()
    val reverb by AppSettings.reverb.collectAsState()
    val reverbMix by AppSettings.reverbMix.collectAsState()

    TvSetupPage(
        title = "Listening",
        message = "Select a row to turn it on or off.",
        hero = {
            Column(
                modifier = Modifier.width(416.dp).verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(5.dp),
            ) {
                TvListRow(
                    title = "Synced Lyrics",
                    value = if (lyrics) "On" else "Off",
                    modifier = Modifier.tvInitialFocus(),
                    onClick = { AppSettings.setSyncedLyrics(!lyrics) },
                )
                TvListRow(
                    title = "Motion Artwork",
                    value = if (canvas) "On" else "Off",
                    onClick = { AppSettings.setAnimatedCanvas(!canvas) },
                )
                TvListRow(
                    title = "Automix",
                    value = if (automix) "On" else "Off",
                    onClick = { AppSettings.setSmartFadeEnabled(!automix) },
                )
                TvListRow(
                    title = stringResource(R.string.auto_download_listened_songs),
                    value = if (autoDownloadListenedSongs) "On" else "Off",
                    subtitle = stringResource(R.string.auto_download_listened_songs_subtitle),
                    onClick = { AppSettings.setAutoDownloadListenedSongs(!autoDownloadListenedSongs) },
                )
                TvListRow(
                    title = "Spatial Audio",
                    value = if (spatial) "On" else "Off",
                    onClick = {
                        TvSettings.setSpatialAudioEnabled(!spatial)
                        TvSpatialAudioEngine.setEnabled(!spatial)
                    },
                )
                TvListRow(title = "8D Rotation", value = if (rotation) "On" else "Off",
                    onClick = { AppSettings.setRotationAudio(!rotation) })
                if (rotation) TvListRow(
                    title = "Rotation Time",
                    value = "${rotationSeconds.toInt()} s",
                    subtitle = "Select to cycle the rotation time from 4 to 30 seconds.",
                    onClick = { AppSettings.setRotationSeconds(if (rotationSeconds >= 30f) 4f else rotationSeconds + 1f) },
                )
                TvListRow(title = "Reverb", value = if (reverb) "On" else "Off",
                    onClick = { AppSettings.setReverb(!reverb) })
                if (reverb) TvListRow(
                    title = "Room Mix",
                    value = "${(reverbMix * 100).toInt()}%",
                    subtitle = "Select to cycle the room mix from 0 to 50 percent.",
                    onClick = { AppSettings.setReverbMix(if (reverbMix >= 0.499f) 0f else (reverbMix + 0.05f).coerceAtMost(0.5f)) },
                )
            }
        },
    ) {
        TvSetupButton("Continue", onClick = onContinue)
    }
}

@Composable
private fun TvThemeSwatch(
    option: AppThemeOption,
    selected: Boolean,
    initialFocus: Boolean,
    onClick: () -> Unit,
) {
    val palette = when (option) {
        AppThemeOption.MIDNIGHT -> TvMidnightPalette
        AppThemeOption.PURE_BLACK -> TvOledPalette
        AppThemeOption.DYNAMIC_ARTWORK -> TvDarkPalette
    }
    val interaction = remember { MutableInteractionSource() }
    val focused by interaction.collectIsFocusedAsState()
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        Box(
            modifier = Modifier
                .width(168.dp)
                .aspectRatio(16f / 10f)
                .tvInitialFocus(initialFocus)
                .tvLift(interaction, RoundedCornerShape(11.dp), focusedScale = 1.08f, elevation = 18.dp)
                .tvClick(interaction, onClick = onClick)
                .background(
                    Brush.verticalGradient(
                        listOf(
                            if (option == AppThemeOption.DYNAMIC_ARTWORK) Color(0xFF3A2A44) else palette.canvasTop,
                            palette.canvasBottom,
                        ),
                    ),
                )
                .padding(13.dp),
        ) {
            Row(
                modifier = Modifier.align(Alignment.BottomStart),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                repeat(3) {
                    Box(
                        modifier = Modifier
                            .size(34.dp)
                            .clip(RoundedCornerShape(5.dp))
                            .background(Color.White.copy(alpha = 0.16f)),
                    )
                }
            }
            if (selected) {
                Icon(
                    imageVector = SfIcons.CheckCircle,
                    contentDescription = "Selected",
                    tint = Color.White,
                    modifier = Modifier
                        .align(Alignment.TopEnd)
                        .size(19.dp)
                        .clip(CircleShape),
                )
            }
        }
        Spacer(modifier = Modifier.height(11.dp))
        Text(
            text = option.title,
            style = TvType.CardTitle,
            color = if (focused || selected) TvGlass.TextPrimary else TvGlass.TextSecondary,
        )
    }
}
