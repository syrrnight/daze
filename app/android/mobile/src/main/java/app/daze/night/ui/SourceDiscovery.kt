package app.daze.night.ui

import app.daze.night.data.model.HomeShelf
import app.daze.night.data.model.ShelfItem
import app.daze.night.data.model.shelfLayoutFor
import app.daze.night.data.sources.MusicSource
import app.daze.night.data.sources.SourceKind
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withTimeoutOrNull

internal object SourceDiscovery {
    suspend fun shelves(
        sources: List<MusicSource>,
        query: String,
        titlePrefix: String = "From",
        limit: Int = 18,
    ): List<HomeShelf> = coroutineScope {
        val providers = sources.filterNot { it.kind == SourceKind.YOUTUBE }
        val names = providers.groupingBy(MusicSource::displayName).eachCount()
        val seenNames = mutableMapOf<String, Int>()
        val titled = providers.map { source ->
            val name = source.displayName.ifBlank { source.kind.label }
            val occurrence = (seenNames[name] ?: 0) + 1
            seenNames[name] = occurrence
            val disambiguated = if ((names[name] ?: 0) > 1) "$name $occurrence" else name
            source to "$titlePrefix $disambiguated"
        }
        titled.map { (source, title) ->
            async {
                val songs = try {
                    withTimeoutOrNull(SOURCE_DISCOVERY_TIMEOUT_MS) {
                        source.search(query, limit = limit)
                    }.orEmpty()
                } catch (cancelled: CancellationException) {
                    throw cancelled
                } catch (_: Exception) {
                    emptyList()
                }
                val items = songs.map { song ->
                    ShelfItem(
                        title = song.title,
                        subtitle = song.artist,
                        thumbnailUrl = song.thumbnailUrl,
                        videoId = song.videoId,
                        browseId = null,
                        isVideo = song.isVideo,
                    )
                }
                if (items.isEmpty()) null else HomeShelf(
                    title = title,
                    subtitle = source.displayName.ifBlank { source.kind.label },
                    items = items,
                    layout = shelfLayoutFor(title, items, fromList = false),
                )
            }
        }.awaitAll().filterNotNull()
    }
}

private const val SOURCE_DISCOVERY_TIMEOUT_MS = 12_000L
