package app.daze.night.ui

import android.content.Context
import android.widget.Toast
import app.daze.night.R
import app.daze.night.data.YtMusicRepository
import app.daze.night.data.model.BrowseType
import app.daze.night.data.model.SearchFilter
import app.daze.night.data.model.SearchResult
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch

internal class MainBrowseOpener(
    private val context: Context,
    private val scope: CoroutineScope,
    private val openDetail: (String, String, String, String?, BrowseType) -> Unit,
) {
    fun openByName(
        browseId: String?,
        name: String,
        subtitle: String?,
        type: BrowseType,
        artwork: String? = null,
    ) {
        if (browseId != null) {
            val credit = subtitle ?: context.getString(
                if (type == BrowseType.ARTIST) R.string.artist else R.string.album,
            )
            openDetail(browseId, name, credit, artwork, type)
            return
        }
        scope.launch {
            val filter = if (type == BrowseType.ARTIST) {
                SearchFilter.ARTISTS
            } else {
                SearchFilter.ALBUMS
            }
            val query = listOfNotNull(name, subtitle).joinToString(" ")
            val hit = YtMusicRepository.search(query, filter).getOrNull()
                ?.filterIsInstance<SearchResult.Browse>()
                ?.firstOrNull()
                ?.item
            if (hit == null) {
                Toast.makeText(
                    context,
                    context.getString(R.string.couldnt_find, name),
                    Toast.LENGTH_SHORT,
                ).show()
            } else {
                openDetail(
                    hit.browseId,
                    hit.title,
                    hit.subtitle,
                    hit.thumbnailUrl ?: artwork,
                    hit.type,
                )
            }
        }
    }
}
