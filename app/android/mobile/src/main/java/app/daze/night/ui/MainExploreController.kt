package app.daze.night.ui

import app.daze.night.R
import app.daze.night.data.YtMusicRepository
import app.daze.night.data.model.HomeShelf
import app.daze.night.data.model.MoodGenre
import app.daze.night.data.model.MoodGenreSection
import app.daze.night.data.model.UiState
import app.daze.night.data.sources.SourceKind
import app.daze.night.data.sources.SourceRegistry
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit

internal class MainExploreController(
    private val scope: CoroutineScope,
    private val text: (Int) -> String,
    private val friendly: (Throwable) -> String,
) {
    private val _explore = MutableStateFlow<UiState<List<MoodGenreSection>>>(UiState.Loading)
    val explore: StateFlow<UiState<List<MoodGenreSection>>> = _explore.asStateFlow()

    private val _exploreShelves = MutableStateFlow<List<HomeShelf>>(emptyList())
    val exploreShelves: StateFlow<List<HomeShelf>> = _exploreShelves.asStateFlow()

    private val _selectedMoodGenre = MutableStateFlow<MoodGenre?>(null)
    val selectedMoodGenre: StateFlow<MoodGenre?> = _selectedMoodGenre.asStateFlow()

    private val _moodGenreShelves = MutableStateFlow<UiState<List<HomeShelf>>>(UiState.Loading)
    val moodGenreShelves: StateFlow<UiState<List<HomeShelf>>> = _moodGenreShelves.asStateFlow()

    private val _podcasts = MutableStateFlow<UiState<List<HomeShelf>>>(UiState.Loading)
    val podcasts: StateFlow<UiState<List<HomeShelf>>> = _podcasts.asStateFlow()

    fun loadExplore() {
        exploreRequested = true
        _explore.value = UiState.Loading
        scope.launch { fetchExplore() }
    }

    private var exploreRequested = false

    fun onExploreShown() {
        if (!exploreRequested) loadExplore()
    }

    suspend fun fetchExplore() {
        val youtube = youtubeEnabled()
        val sources = SourceRegistry.active().filterNot { it.kind == SourceKind.YOUTUBE }
        _exploreShelves.value = emptyList()
        if (youtube) {
            scope.launch {
                YtMusicRepository.homeSupplement(EXPLORE_BROWSE_ID).onSuccess { mergeExploreShelves(it) }
            }
        }
        if (sources.isNotEmpty()) {
            scope.launch {
                val shelves = SourceDiscovery.shelves(sources, "*", titlePrefix = "Explore")
                mergeExploreShelves(shelves)
            }
        }
        val youtubeState: UiState<List<MoodGenreSection>> = if (youtube) {
            YtMusicRepository.moodAndGenres().fold(
                onSuccess = { sections -> UiState.Success(sections) },
                onFailure = { UiState.Error(friendly(it)) },
            )
        } else {
            UiState.Success(emptyList())
        }
        val sourceSections = if (sources.isEmpty()) emptyList() else listOf(
            MoodGenreSection("Genres", SOURCE_GENRES.map(::sourceCategory)),
            MoodGenreSection("Moods", SOURCE_MOODS.map(::sourceCategory)),
        )
        val state = when (youtubeState) {
            is UiState.Success -> {
                val sections = youtubeState.data + sourceSections
                if (sections.isEmpty()) UiState.Error(text(R.string.nothing_to_explore))
                else UiState.Success(sections)
            }
            is UiState.Error -> if (sourceSections.isNotEmpty()) UiState.Success(sourceSections) else youtubeState
            UiState.Loading -> youtubeState
        }
        _explore.value = state
        (state as? UiState.Success)?.data?.takeIf { youtube }?.let(::loadMoodGenreArtwork)
    }

    private fun mergeExploreShelves(shelves: List<HomeShelf>) {
        val current = _exploreShelves.value
        val titles = current.mapTo(mutableSetOf()) { it.title.lowercase() }
        val added = shelves.filter { titles.add(it.title.lowercase()) }
        if (added.isNotEmpty()) _exploreShelves.value = current + added
    }

    private fun sourceCategory(title: String) = MoodGenre(
        title = title,
        browseId = "$SOURCE_CATEGORY_PREFIX$title",
        params = null,
    )

    private fun youtubeEnabled() = SourceRegistry.configs.value.any {
        it.kind == SourceKind.YOUTUBE && it.enabled
    }

    private fun loadMoodGenreArtwork(sections: List<MoodGenreSection>) {
        scope.launch {
            val limiter = Semaphore(4)
            coroutineScope {
                sections.flatMap(MoodGenreSection::items)
                    .filterNot { it.browseId.startsWith(SOURCE_CATEGORY_PREFIX) }
                    .forEach { item ->
                        launch {
                            val artwork = limiter.withPermit {
                                YtMusicRepository.moodGenreArtwork(item.browseId, item.params).getOrNull()
                            } ?: return@launch
                            val current = (_explore.value as? UiState.Success)?.data ?: return@launch
                            _explore.value = UiState.Success(current.map { section ->
                                section.copy(items = section.items.map { currentItem ->
                                    if (currentItem.browseId == item.browseId && currentItem.params == item.params) {
                                        currentItem.copy(thumbnailUrl = artwork)
                                    } else {
                                        currentItem
                                    }
                                })
                            })
                        }
                    }
            }
        }
    }

    fun openMoodGenre(item: MoodGenre) {
        _selectedMoodGenre.value = item
        _moodGenreShelves.value = UiState.Loading
        scope.launch {
            val sources = SourceRegistry.active().filterNot { it.kind == SourceKind.YOUTUBE }
            val youtube = youtubeEnabled() && !item.browseId.startsWith(SOURCE_CATEGORY_PREFIX)
            val youtubeShelves = if (youtube) {
                YtMusicRepository.moodGenreShelves(item.browseId, item.params).getOrNull().orEmpty()
            } else {
                emptyList()
            }
            val sourceShelves = SourceDiscovery.shelves(sources, item.title, titlePrefix = "From")
            val shelves = youtubeShelves + sourceShelves
            _moodGenreShelves.value = if (shelves.isEmpty()) {
                UiState.Error(text(R.string.nothing_to_explore))
            } else {
                UiState.Success(shelves)
            }
        }
    }

    fun loadPodcasts(force: Boolean = false) {
        if (!force && _podcasts.value is UiState.Success) return
        _podcasts.value = UiState.Loading
        scope.launch {
            _podcasts.value = YtMusicRepository.podcasts().fold(
                onSuccess = { shelves ->
                    if (shelves.isEmpty()) UiState.Error(text(R.string.nothing_to_explore))
                    else UiState.Success(shelves)
                },
                onFailure = { UiState.Error(friendly(it)) },
            )
        }
    }

    fun closeMoodGenre(): Boolean {
        if (_selectedMoodGenre.value == null) return false
        _selectedMoodGenre.value = null
        return true
    }

    private companion object {
        const val SOURCE_CATEGORY_PREFIX = "daze-source:"
        val SOURCE_GENRES = listOf(
            "Pop", "Rock", "Hip-Hop", "R&B", "Electronic", "Jazz", "Classical", "Country", "Metal", "Latin",
        )
        val SOURCE_MOODS = listOf(
            "Chill", "Focus", "Workout", "Sleep", "Party", "Happy", "Sad", "Romantic", "Road Trip",
        )
    }
}

private const val EXPLORE_BROWSE_ID = "FEmusic_explore"
