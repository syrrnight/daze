package app.daze.night.ui.tv.dialogs

import app.daze.night.ui.icons.SfIcons
import android.app.Activity
import android.view.KeyEvent
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.platform.LocalContext
import app.daze.night.BuildConfig
import app.daze.night.data.lyrics.LyricsSource
import app.daze.night.data.settings.AppSettings
import app.daze.night.data.settings.TvSettings
import app.daze.night.data.sources.SourceConfig
import app.daze.night.data.sources.SourceRegistry
import app.daze.night.ui.tv.TvAppMark
import app.daze.night.ui.tv.components.TvDialog
import app.daze.night.ui.tv.components.TvDialogButton
import app.daze.night.ui.tv.components.TvListRow
import app.daze.night.ui.tv.components.TvTextField
import app.daze.night.ui.tv.components.tvInitialFocus
import app.daze.night.ui.tv.display.TvRefreshRateController
import app.daze.night.ui.tv.display.TvRefreshRatePreference
import app.daze.night.ui.tv.personalization.AppThemeOption
import app.daze.night.ui.tv.theme.TvGlass
import app.daze.night.ui.tv.theme.TvType
import kotlinx.coroutines.launch

@Composable
fun TvDiscordDialog(onDismiss: () -> Unit) {
    val enabled by AppSettings.discordRpcEnabled.collectAsState()
    val savedToken by AppSettings.discordToken.collectAsState()
    var token by remember { mutableStateOf(savedToken) }

    TvDialog(
        title = "Discord",
        message = "Show what you're listening to in your Discord status.",
        onDismissRequest = onDismiss,
    ) {
        TvTextField(
            value = token,
            onValueChange = { token = it },
            placeholder = "Discord Token",
            modifier = Modifier.tvInitialFocus(),
        )
        Spacer(modifier = Modifier.height(16.dp))
        TvDialogButton(
            text = if (enabled) "Turn Off" else "Turn On",
            enabled = enabled || token.isNotBlank(),
            onClick = {
                AppSettings.setDiscordToken(token)
                AppSettings.setDiscordRpcEnabled(!enabled)
                onDismiss()
            },
        )
        Spacer(modifier = Modifier.height(6.dp))
        TvDialogButton(text = "Cancel", onClick = onDismiss)
    }
}

@Composable
fun TvScrobbleDialog(onDismiss: () -> Unit) {
    val lastfmEnabled by AppSettings.lastfmEnabled.collectAsState()
    val lastfmUser by AppSettings.lastfmUsername.collectAsState()
    val listenBrainzEnabled by AppSettings.listenBrainzEnabled.collectAsState()
    val listenBrainzToken by AppSettings.listenBrainzToken.collectAsState()

    TvDialog(
        title = "Scrobbling",
        message = "Connect these on the daze phone app; the TV uses the same accounts.",
        onDismissRequest = onDismiss,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
            TvListRow(
                title = "Last.fm",
                value = if (lastfmEnabled && lastfmUser.isNotBlank()) lastfmUser else "Not Connected",
                enabled = false,
                onClick = {},
            )
            TvListRow(
                title = "ListenBrainz",
                value = if (listenBrainzEnabled && listenBrainzToken.isNotBlank()) "Connected" else "Not Connected",
                enabled = false,
                onClick = {},
            )
        }
        Spacer(modifier = Modifier.height(16.dp))
        TvDialogButton(text = "OK", onClick = onDismiss, initialFocus = true)
    }
}

@Composable
fun TvAboutDialog(onDismiss: () -> Unit) {
    TvDialog(title = "daze", message = "Version ${BuildConfig.VERSION_NAME}", onDismissRequest = onDismiss) {
        TvAppMark(size = 77.dp, modifier = Modifier.padding(bottom = 21.dp))
        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
            TvListRow(title = "Maintained by", value = "night", enabled = false, onClick = {})
            TvListRow(title = "Platform", value = "Android TV", enabled = false, onClick = {})
        }
        Spacer(modifier = Modifier.height(14.dp))
        Text(
            text = "Free software under the GNU GPL v3. Not affiliated with YouTube or Google.",
            style = TvType.Caption,
            color = TvGlass.TextTertiary,
            textAlign = TextAlign.Center,
        )
        Spacer(modifier = Modifier.height(18.dp))
        TvDialogButton(text = "OK", onClick = onDismiss, initialFocus = true)
    }
}

@Composable
fun TvRefreshRateDialog(onDismiss: () -> Unit) {
    val activity = androidx.compose.ui.platform.LocalContext.current as? android.app.Activity
    val capabilities by TvRefreshRateController.capabilities.collectAsState()
    val current by TvRefreshRateController.preference.collectAsState()

    TvDialog(
        title = "Refresh Rate",
        message = "Now ${capabilities.currentPhysicalWidth} × ${capabilities.currentPhysicalHeight} at " +
            String.format(java.util.Locale.US, "%.0f Hz", capabilities.actualRefreshRateHz),
        onDismissRequest = onDismiss,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
            TvRefreshRatePreference.entries.forEach { preference ->
                val supported = preference != TvRefreshRatePreference.SMOOTH_60 || capabilities.is60HzSupported
                TvListRow(
                    title = preference.label,
                    subtitle = preference.description,
                    trailingIcon = if (preference == current) SfIcons.Check else null,
                    enabled = supported,
                    modifier = if (preference == current) Modifier.tvInitialFocus() else Modifier,
                    onClick = {
                        activity?.let { TvRefreshRateController.setPreference(it, preference) }
                        onDismiss()
                    },
                )
            }
        }
    }
}

@Composable
fun TvThemeDialog(onDismiss: () -> Unit) {
    val currentId by TvSettings.tvTheme.collectAsState()
    val current = AppThemeOption.fromId(currentId)

    TvDialog(title = "Appearance", onDismissRequest = onDismiss) {
        Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
            AppThemeOption.entries.forEach { theme ->
                TvListRow(
                    title = theme.title,
                    subtitle = theme.description,
                    trailingIcon = if (theme == current) SfIcons.Check else null,
                    modifier = if (theme == current) Modifier.tvInitialFocus() else Modifier,
                    onClick = {
                        TvSettings.setTvTheme(theme.id)
                        onDismiss()
                    },
                )
            }
        }
    }
}

@Composable
fun TvLyricsSourcesDialog(onDismiss: () -> Unit) {
    val selected by AppSettings.lyricsSources.collectAsState()
    val savedOrder by AppSettings.lyricsSourceOrder.collectAsState()
    val wordFirst by AppSettings.prioritizeSyllableSync.collectAsState()
    val order = remember(savedOrder) { LyricsSource.ordered(savedOrder) }

    TvDialog(
        title = "Lyrics Sources",
        message = "Select to turn a source on or off. Press Left or Right to move it up or down; the first is asked first.",
        width = 512.dp,
        onDismissRequest = onDismiss,
    ) {
        LazyColumn(
            modifier = Modifier.heightIn(max = 304.dp),
            verticalArrangement = Arrangement.spacedBy(5.dp),
        ) {
            itemsIndexed(order, key = { _, source -> source.name }) { index, source ->
                val checked = source in selected
                TvListRow(
                    title = source.label,
                    subtitle = source.detail,
                    value = "${index + 1}",
                    leadingIcon = if (checked) SfIcons.Check else null,
                    modifier = Modifier
                        .tvInitialFocus(enabled = index == 0)
                        .onKeyEvent { event ->
                            if (event.type != KeyEventType.KeyDown) return@onKeyEvent false
                            val target = when (event.nativeKeyEvent.keyCode) {
                                KeyEvent.KEYCODE_DPAD_LEFT -> index - 1
                                KeyEvent.KEYCODE_DPAD_RIGHT -> index + 1
                                else -> return@onKeyEvent false
                            }
                            if (target in order.indices) {
                                AppSettings.setLyricsSourceOrder(
                                    order.toMutableList().apply { add(target, removeAt(index)) },
                                )
                            }
                            true
                        },
                    onClick = {
                        if (checked && selected.size <= 1) return@TvListRow
                        AppSettings.setLyricsSources(if (checked) selected - source else selected + source)
                    },
                )
            }
            item(key = "wordFirst") {
                TvListRow(
                    title = "Prefer Word-Synced",
                    subtitle = "Hold out for word-by-word lyrics before settling for line-by-line.",
                    value = if (wordFirst) "On" else "Off",
                    onClick = { AppSettings.setPrioritizeSyllableSync(!wordFirst) },
                )
            }
        }
        Spacer(modifier = Modifier.height(14.dp))
        TvDialogButton(text = "Reset to Default", onClick = AppSettings::resetLyricsSourceSettings)
        Spacer(modifier = Modifier.height(6.dp))
        TvDialogButton(text = "Done", onClick = onDismiss)
    }
}

@Composable
fun TvSourcesDialog(onDismiss: () -> Unit) {
    val configs by SourceRegistry.configs.collectAsState()
    val scope = rememberCoroutineScope()
    var address by remember { mutableStateOf("") }
    var configuring by remember { mutableStateOf<SourceConfig?>(null) }
    var status by remember { mutableStateOf<String?>(null) }
    var checking by remember { mutableStateOf(false) }

    TvDialog(
        title = "Music Sources",
        message = "Select a source to turn it on or off. Select an unconnected source to add its URL, or add another source below.",
        width = 560.dp,
        onDismissRequest = onDismiss,
    ) {
        LazyColumn(
            modifier = Modifier.heightIn(max = 310.dp),
            verticalArrangement = Arrangement.spacedBy(5.dp),
        ) {
            itemsIndexed(configs, key = { _, config -> config.id }) { index, config ->
                TvListRow(
                    title = config.displayName,
                    subtitle = if (config.kind.needsServer && !config.isComplete) {
                        "Select to connect this source."
                    } else {
                        config.kind.detail
                    },
                    value = if (config.enabled) "On" else "Off",
                    leadingIcon = if (config.enabled) SfIcons.Check else null,
                    modifier = Modifier.tvInitialFocus(enabled = index == 0),
                    onClick = {
                        if (config.kind.needsServer && !config.isComplete) {
                            configuring = config
                            address = config.baseUrl
                            status = null
                        } else {
                            SourceRegistry.setEnabled(config.id, !config.enabled)
                        }
                    },
                )
            }
        }
        Spacer(modifier = Modifier.height(12.dp))
        TvTextField(
            value = address,
            onValueChange = { address = it; status = null },
            placeholder = configuring?.let { "URL for ${it.displayName}" } ?: "Add-on or module URL",
        )
        status?.let { message ->
            Spacer(modifier = Modifier.height(6.dp))
            Text(text = message, style = TvType.Caption, color = TvGlass.TextSecondary)
        }
        Spacer(modifier = Modifier.height(8.dp))
        TvDialogButton(
            text = if (checking) "Checking…" else if (configuring != null) "Connect Source" else "Add Source",
            enabled = address.isNotBlank() && !checking,
            onClick = {
                checking = true
                scope.launch {
                    try {
                        val selected = configuring
                        val duplicate = SourceRegistry.duplicateOf(address, exceptId = selected?.id)
                        if (duplicate != null) {
                            status = "That source is already added."
                        } else {
                            SourceRegistry.identify(address, existing = selected).fold(
                                onSuccess = { config ->
                                    val connected = config.copy(enabled = true)
                                    if (selected == null) SourceRegistry.add(connected) else SourceRegistry.update(connected)
                                    address = ""
                                    configuring = null
                                    status = "Connected ${connected.displayName}."
                                },
                                onFailure = { failure -> status = failure.message ?: "Could not add that source." },
                            )
                        }
                    } finally {
                        checking = false
                    }
                }
            },
        )
        Spacer(modifier = Modifier.height(6.dp))
        TvDialogButton(text = "Done", onClick = onDismiss)
    }
}
