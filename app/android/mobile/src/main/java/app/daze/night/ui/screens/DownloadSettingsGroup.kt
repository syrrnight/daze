package app.daze.night.ui.screens

import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import app.daze.night.R
import app.daze.night.data.settings.AppSettings
import app.daze.night.data.settings.DownloadQuality
import app.daze.night.ui.icons.SfIcons

@Composable
internal fun DownloadSettingsGroup(
    search: SettingsSearch,
    downloadQuality: DownloadQuality,
    autoDownloadListenedSongs: Boolean,
    wifiOnlyDownloads: Boolean,
    metered: Boolean?,
    exportDownloads: Boolean,
    syncDownloadedPlaylists: Boolean,
    onOpenChoice: (SettingsChoiceKind) -> Unit,
) {
    SearchableSettingsGroup(search, header = stringResource(R.string.downloads)) {
        val autoDownloadTitle = stringResource(R.string.auto_download_listened_songs)
        row(autoDownloadTitle, "listening history", "offline", "automatic") {
            SettingsRow(
                icon = SfIcons.Download,
                title = autoDownloadTitle,
                subtitle = stringResource(R.string.auto_download_listened_songs_subtitle),
                trailing = {
                    app.daze.night.ui.components.IosSwitch(
                        checked = autoDownloadListenedSongs,
                        onCheckedChange = AppSettings::setAutoDownloadListenedSongs,
                    )
                },
                onClick = { AppSettings.setAutoDownloadListenedSongs(!autoDownloadListenedSongs) },
            )
        }
        val downloadQualityTitle = stringResource(R.string.download_quality)
        row(downloadQualityTitle, "offline", "lossless") {
            SettingsRow(
                icon = SfIcons.Download,
                title = downloadQualityTitle,
                subtitle = stringResource(R.string.download_quality_subtitle, downloadQuality.perTrack),
                value = downloadQuality.localizedLabel(),
                onClick = { onOpenChoice(SettingsChoiceKind.DOWNLOAD_QUALITY) },
            )
        }
        val downloadWifiOnlyTitle = stringResource(R.string.download_wifi_only)
        row(downloadWifiOnlyTitle, "wi-fi", "cellular", divided = false) {
            SettingsSubRow(
                title = downloadWifiOnlyTitle,
                checked = wifiOnlyDownloads,
                onCheckedChange = AppSettings::setWifiOnlyDownloads,
                badge = stringResource(R.string.blocking).takeIf { wifiOnlyDownloads && metered == true },
            )
        }
        val exportDownloadsTitle = stringResource(R.string.export_compatible_downloads)
        row(exportDownloadsTitle, "music folder") {
            SettingsSubRow(
                title = exportDownloadsTitle,
                checked = exportDownloads,
                onCheckedChange = AppSettings::setExportDownloads,
                subtitle = "Music/daze".takeIf { exportDownloads },
            )
        }
        val syncPlaylistsTitle = stringResource(R.string.sync_downloaded_playlists)
        row(syncPlaylistsTitle, "playlist", "new songs", "background", "automatic") {
            SettingsSubRow(
                title = syncPlaylistsTitle,
                checked = syncDownloadedPlaylists,
                onCheckedChange = AppSettings::setSyncDownloadedPlaylists,
                subtitle = stringResource(R.string.sync_downloaded_playlists_subtitle),
            )
        }
    }
}
