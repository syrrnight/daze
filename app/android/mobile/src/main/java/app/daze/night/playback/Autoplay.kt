package app.daze.night.playback

import app.daze.night.data.YtMusicRepository
import app.daze.night.data.listentogether.ListenTogether
import app.daze.night.data.model.SearchFilter
import app.daze.night.data.model.SearchResult
import app.daze.night.data.model.QueueTier
import app.daze.night.data.model.Song
import app.daze.night.data.sources.MusicSource
import app.daze.night.data.sources.SourceKind
import app.daze.night.data.sources.SourceRegistry
import app.daze.night.data.sources.TrackMatcher
import app.daze.night.playback.QueueCoordinator.asQueueEntry
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withTimeoutOrNull

const val MAX_QUEUED_AUTOPLAY = 10

fun autoplayEnabledFor(party: ListenTogether.State, localPreference: Boolean): Boolean =
    if (party.inParty) party.playback.autoplayEnabled else localPreference

fun autoplaySupplierId(party: ListenTogether.State): String? {
    if (!party.inParty) return null
    val host = party.members.firstOrNull { it.isHost && it.connected }?.memberId
    if (party.hostOnlyControl) return host
    return host ?: party.members.asSequence()
        .filter { it.connected }
        .minByOrNull { it.memberId }
        ?.memberId
}

fun autoplayQueueNeedsRefresh(
    enabled: Boolean,
    repeatAll: Boolean,
    currentIndex: Int,
    itemCount: Int,
    loadInProgress: Boolean,
): Boolean = enabled &&
    !repeatAll &&
    !loadInProgress &&
    currentIndex >= 0 &&
    currentIndex == itemCount - 1

suspend fun youtubeSeedFor(song: Song): String? {
    if (SourceRegistry.parseTrackKey(song.videoId) == null) return song.videoId
    val target = TrackMatcher.targetOf(song)
    val query = TrackMatcher.queries(target).firstOrNull() ?: return null
    return YtMusicRepository.search(query, SearchFilter.SONGS)
        .getOrNull()
        ?.filterIsInstance<SearchResult.Track>()
        ?.map { it.song }
        ?.let { TrackMatcher.best(it, target) }
        ?.videoId
}

suspend fun loadAutoplayTracks(
    existing: List<Song>,
    seedSong: Song,
    limit: Int = MAX_QUEUED_AUTOPLAY,
): Result<List<Song>> {
    val active = SourceRegistry.activeForPlayback()
    val youtube = active.firstOrNull { it.kind == SourceKind.YOUTUBE }
    val sourceResults = coroutineScope {
        val sources = active.filterNot { it.kind == SourceKind.YOUTUBE }
        val sourceJobs = sources.map { source ->
            async {
                try {
                    withTimeoutOrNull(AUTOPLAY_SOURCE_SEARCH_TIMEOUT_MS) {
                        val query = seedSong.artist.takeIf { it.isNotBlank() } ?: seedSong.title
                        source.search(query, limit = limit, waitForAll = false)
                    }.orEmpty()
                } catch (cancelled: CancellationException) {
                    throw cancelled
                } catch (_: Exception) {
                    emptyList()
                }
            }
        }
        val youtubeJob = youtube?.let {
            async {
                val seed = youtubeSeedFor(seedSong) ?: return@async Result.success(emptyList())
                val videos = seedSong.isVideo && seed == seedSong.videoId && !MusicOnlyPlayback.isActive()
                YtMusicRepository.radio(seed, preferVideo = videos)
            }
        }
        val grouped = sourceJobs.awaitAll().toMutableList()
        youtubeJob?.await()?.getOrNull()?.let { grouped.add(0, it) }
        val widest = grouped.maxOfOrNull(List<Song>::size) ?: 0
        buildList {
            repeat(widest) { index ->
                grouped.forEach { songs -> songs.getOrNull(index)?.let(::add) }
            }
        }
    }
    val videos = seedSong.isVideo && !MusicOnlyPlayback.isActive()
    val extra = QueueBuilder.extend(existing, sourceResults, limit, preferVideos = videos)
    if (extra.isEmpty()) return Result.success(emptyList())

    return Result.success(extra.map {
        it.copy(
            radioName = seedSong.radioName,
            playbackSource = seedSong.playbackSource,
            playbackSourceType = seedSong.playbackSourceType,
            playbackSourceId = seedSong.playbackSourceId,
        ).asQueueEntry(QueueTier.AUTOPLAY)
    })
}

private const val AUTOPLAY_SOURCE_SEARCH_TIMEOUT_MS = 10_000L
