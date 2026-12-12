package app.daze.night.download

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.widget.Toast
import app.daze.night.R
import app.daze.night.data.YtMusicRepository
import app.daze.night.data.model.DetailPage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch

/**
 * Queues every release on an artist page (albums, singles, EPs) through the
 * ordinary [Downloads] queue, one release at a time, so the batch shows up in
 * the download manager with each track under its own album.
 *
 * shortcut: releases are the shelf items whose browse id is an album id, so an
 * artist whose page lists only "Videos" gets nothing; upgrade by paging the
 * artist's "See all" shelves too.
 */
object ArtistCatalogDownload {
    /** Artist browse ids being queued now, so a second tap is ignored. */
    val running = MutableStateFlow<Set<String>>(emptySet())

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private const val PAUSE_MS = 400L

    fun start(context: Context, page: DetailPage) {
        val app = context.applicationContext
        if (page.browseId in running.value) return
        val releases = page.sections
            .flatMap { it.items }
            .filter { it.browseId?.startsWith("MPREb") == true }
            .distinctBy { it.browseId }
        if (releases.isEmpty()) {
            toast(app, app.getString(R.string.download_catalog_empty))
            return
        }
        running.value = running.value + page.browseId
        toast(app, app.getString(R.string.download_catalog_started, releases.size, page.title))
        scope.launch {
            try {
                for (release in releases) {
                    val songs = YtMusicRepository.browseSongs(release.browseId!!).getOrNull()?.songs.orEmpty()
                    songs.forEach { song ->
                        Downloads.enqueue(app, song.copy(albumName = song.albumName ?: release.title), from = page.title)
                    }
                    delay(PAUSE_MS)
                }
            } finally {
                running.value = running.value - page.browseId
            }
        }
    }

    private fun toast(context: Context, text: String) {
        Handler(Looper.getMainLooper()).post { Toast.makeText(context, text, Toast.LENGTH_SHORT).show() }
    }
}
