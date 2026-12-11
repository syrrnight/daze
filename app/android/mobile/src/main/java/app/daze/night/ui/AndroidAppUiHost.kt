package app.daze.night.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.daze.night.data.AppleCatalogue
import app.daze.night.data.YtMusicRepository
import app.daze.night.data.canvas.AppleArtistArtRepository
import app.daze.night.data.canvas.CanvasArtwork
import app.daze.night.data.canvas.CanvasRepository
import app.daze.night.data.canvas.CommunityCanvas
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import app.daze.night.data.settings.AppSettings
import app.daze.night.download.Downloads

object AndroidAppUiHost : AppUiHost {
    override val swipeToPlayNext = AppSettings.swipeToPlayNext
    override val pinnedPlaylists = AppSettings.pinnedPlaylists
    override val librarySort = AppSettings.librarySort

    @Composable
    override fun downloadedIds(): Set<String> {
        val saved by Downloads.saved.collectAsStateWithLifecycle()
        return saved.keys
    }

    override suspend fun releaseMotion(album: String, artist: String, browseId: String?): CanvasArtwork? {
        if (!AppSettings.animatedCanvas.value || album.isBlank() || artist.isBlank()) return null
        return CanvasRepository.canvasForCollection(browseId, album, artist, isAlbum = true)
    }

    override suspend fun artistMotion(browseId: String, artistName: String): CanvasArtwork? {
        if (!AppSettings.animatedCanvas.value) return null
        withContext(Dispatchers.IO) { CommunityCanvas.forTarget("artist", browseId) }?.let { return it }
        val art = AppleArtistArtRepository.artFor(browseId, artistName) {
            YtMusicRepository.artistLanding(browseId).getOrNull()?.let(AppleCatalogue::titlesOf).orEmpty()
        }
        return art?.videoUrl?.let { CanvasArtwork(url = it) }
    }
}
