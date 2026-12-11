package app.daze.night.ui

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import app.daze.night.R
import app.daze.night.auth.AuthStore
import app.daze.night.auth.SignedIn
import app.daze.night.auth.GoogleAccountSession
import app.daze.night.auth.YouTubeProfile
import app.daze.night.data.AppUpdateChecker
import app.daze.night.data.LocalMediaRepository
import app.daze.night.data.model.TopPick
import kotlinx.coroutines.flow.first
import app.daze.night.data.lyrics.LyricLine
import app.daze.night.data.lyrics.LyricsSource
import app.daze.night.data.settings.AppSettings
import app.daze.night.ui.navigation.AppNavigator
import app.daze.night.data.innertube.PlaybackTracker
import app.daze.night.auth.CapturedSession
import app.daze.night.auth.WebSessionMode
import app.daze.night.data.model.Account
import app.daze.night.data.model.AccountChannel
import app.daze.night.data.model.BrowseType
import app.daze.night.data.model.DetailPage
import app.daze.night.data.model.HomeShelf
import app.daze.night.data.model.catalogReleases
import app.daze.night.data.model.LibraryPage
import app.daze.night.data.model.LibraryState
import app.daze.night.data.model.LikeStatus
import app.daze.night.data.model.MoodGenre
import app.daze.night.data.model.MoodGenreSection
import app.daze.night.data.model.PlaylistPrivacy
import app.daze.night.data.model.SearchFilter
import app.daze.night.data.model.SearchResult
import app.daze.night.data.model.ShelfItem
import app.daze.night.data.model.Song
import app.daze.night.data.model.SongMenu
import app.daze.night.data.model.UiState
import app.daze.night.data.model.UserPlaylist
import app.daze.night.data.model.SearchHistoryEntity
import app.daze.night.data.settings.SearchHistory
import app.daze.night.download.Downloads
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import app.daze.night.playback.BoundedContextRequests
import app.daze.night.data.LocalGroup
import app.daze.night.data.LocalGroups
import app.daze.night.data.OfflinePlaylists

enum class SearchSource { YOUTUBE, LIBRARY, ADDONS }

class MainViewModel(app: Application) : AndroidViewModel(app) {

    private val authStore = AuthStore(app)

    private val _signedIn = SignedIn.state(app)
    val signedIn: StateFlow<Boolean> = _signedIn.asStateFlow()

    private val homeFeed = MainHomeFeed(
        scope = viewModelScope,
        application = app,
        signedIn = _signedIn,
        listenerKey = ::listenerKey,
        friendly = { it.friendly() },
    )

    val home: StateFlow<UiState<List<HomeShelf>>> = homeFeed.home
    val homeLoadingMore: StateFlow<Boolean> = homeFeed.homeLoadingMore
    val homeRecentlyPlayedLoading: StateFlow<Boolean> = homeFeed.homeRecentlyPlayedLoading
    val topPicks: StateFlow<List<TopPick>?> = homeFeed.topPicks
    val topPicksLoading: StateFlow<Boolean> = homeFeed.topPicksLoading

    private val exploreFeed = MainExploreController(
        viewModelScope,
        { text(it) },
        { it.friendly() },
    )
    val explore: StateFlow<UiState<List<MoodGenreSection>>> = exploreFeed.explore
    val exploreShelves: StateFlow<List<HomeShelf>> = exploreFeed.exploreShelves
    val selectedMoodGenre: StateFlow<MoodGenre?> = exploreFeed.selectedMoodGenre
    val moodGenreShelves: StateFlow<UiState<List<HomeShelf>>> = exploreFeed.moodGenreShelves
    val podcasts: StateFlow<UiState<List<HomeShelf>>> = exploreFeed.podcasts

    private val search = MainSearch(
        scope = viewModelScope,
        application = app,
        text = ::text,
        friendly = { it.friendly() },
    )

    val query: StateFlow<String> = search.query
    val results: StateFlow<UiState<List<SearchResult>>?> = search.results
    val filter: StateFlow<SearchFilter> = search.filter
    val searchLoadingMore: StateFlow<Boolean> = search.searchLoadingMore
    val searchScrollReset: StateFlow<Int> = search.searchScrollReset
    val suggestions: StateFlow<List<String>> = search.suggestions
    val typeaheadResults: StateFlow<List<SearchResult>> = search.typeaheadResults
    val searchSource: StateFlow<SearchSource> = search.searchSource
    val addonResults: StateFlow<UiState<List<Song>>?> = search.addonResults
    val libraryResults: StateFlow<UiState<List<Song>>?> = search.libraryResults

    val addonSearchHistory: StateFlow<List<String>> = SearchHistory.addonRecent

    fun removeAddonSearch(query: String) = SearchHistory.removeAddonQuery(query)

    fun clearAddonSearchHistory() = SearchHistory.clearAddonQueries()

    private val lyricsController = MainLyricsController(
        viewModelScope = viewModelScope,
        getApplication = { getApplication() },
    )
    val lyrics: StateFlow<List<LyricLine>?> = lyricsController.lyrics
    val lyricsSource: StateFlow<LyricsSource?> = lyricsController.lyricsSource
    val lyricsChecked: StateFlow<Boolean> = lyricsController.lyricsChecked
    val lyricsProviderStates: StateFlow<Map<LyricsSource, LyricsProviderState>> =
        lyricsController.lyricsProviderStates

    fun loadLyrics(
        videoId: String,
        title: String,
        artist: String,
        durationMs: Long,
        album: String? = null,
        localUri: String? = null,
    ) = lyricsController.loadLyrics(videoId, title, artist, durationMs, album, localUri)

    fun selectLyricsProvider(source: LyricsSource) = lyricsController.selectLyricsProvider(source)
    private val libraryHistory = MainLibraryHistoryController(
        scope = viewModelScope,
        isSignedIn = { _signedIn.value },
        listenerKey = ::listenerKey,
        text = ::text,
        friendly = { it.friendly() },
    )
    val history: StateFlow<UiState<List<Song>>> = libraryHistory.history
    val library: StateFlow<UiState<LibraryPage>> = libraryHistory.library

    private val detailNavigationController = MainDetailNavigationController(
        scope = viewModelScope,
        localPageState = ::localPageState,
        text = ::text,
    )
    val detailStack: StateFlow<List<DetailPage>> = detailNavigationController.detailStack
    private val detailInvalidationController = MainDetailInvalidationController(
        scope = viewModelScope,
        detailStack = detailNavigationController.mutableDetailStack,
        reloadLocalDetail = detailNavigationController::reloadLocal,
        reloadRemoteDetail = detailNavigationController::reloadRemote,
    )

    val navigator = AppNavigator(
        detailDepth = { detailNavigationController.detailStack.value.size },
        popDetail = ::closeDetail,
        clearDetails = ::clearDetail,
    )

    fun loadReleaseLibrary(browseId: String) = collectionController.loadReleaseLibrary(browseId)

    fun toggleReleaseLibrary(browseId: String) = collectionController.toggleReleaseLibrary(browseId)
    val updateAvailable: StateFlow<AppUpdateChecker.UpdateInfo?> = AppUpdateChecker.available

    fun likeStatusOf(videoId: String): LikeStatus = collectionController.likeStatusOf(videoId)

    fun setLike(videoId: String, status: LikeStatus) = collectionController.setLike(videoId, status)

    fun toggleLike(videoId: String) = collectionController.toggleLike(videoId)

    fun toggleDislike(videoId: String): LikeStatus? = collectionController.toggleDislike(videoId)

    fun toggleLibrary(browseId: String) = collectionController.toggleLibrary(browseId)

    fun toggleSubscription(browseId: String) = collectionController.toggleSubscription(browseId)
    private val songMenuController = MainSongMenuController(
        scope = viewModelScope,
        signedIn = { _signedIn.value },
    )
    val songMenu: StateFlow<SongMenu?> = songMenuController.songMenu
    private val feedRefreshController: MainFeedRefreshController = MainFeedRefreshController(
        scope = viewModelScope,
        signedIn = { _signedIn.value },
        home = home,
        library = libraryHistory.library,
        listenerKey = ::listenerKey,
        refreshHome = homeFeed::refreshHome,
        refreshExplore = ::fetchExplore,
        refreshLibrary = ::fetchLibrary,
        refreshHomeRecents = homeFeed::refreshHomeRecents,
        loadPlaylists = ::loadPlaylists,
    )
    private val collectionController = MainCollectionController(
        scope = viewModelScope,
        requireSignIn = ::requireSignIn,
        markLibraryStale = feedRefreshController::markLibraryStale,
        _library = libraryHistory.mutableLibrary,
        _detailStack = detailNavigationController.mutableDetailStack,
        _songMenu = songMenuController.mutableSongMenu,
    )
    val releaseLibrary: StateFlow<Map<String, LibraryState>> = collectionController.releaseLibrary
    val likeStatuses: StateFlow<Map<String, LikeStatus>> = collectionController.likeStatuses

    fun loadSongMenu(videoId: String?) = songMenuController.loadSongMenu(videoId)

    fun loadPlaylists() = playlistController.loadPlaylists()

    fun addToPlaylists(
        playlists: List<UserPlaylist>,
        song: Song,
        onResult: (added: Int, alreadyThere: Int, failed: Int) -> Unit = { _, _, _ -> },
    ) = playlistController.addToPlaylists(playlists, song, onResult)

    fun createPlaylist(title: String, privacy: PlaylistPrivacy, song: Song? = null) =
        playlistController.createPlaylist(title, privacy, song)

    fun createPlaylistWithVideoIds(
        title: String,
        privacy: PlaylistPrivacy,
        videoIds: List<String>,
        songs: List<Song> = emptyList(),
        onResult: ((browseId: String?, title: String, savedLocally: Boolean) -> Unit)? = null,
    ) = playlistController.createPlaylistWithVideoIds(title, privacy, videoIds, songs, onResult)

    fun removeFromPlaylist(browseId: String, song: Song) =
        playlistController.removeFromPlaylist(browseId, song)

    fun addSuggestedSong(browseId: String, song: Song) =
        playlistController.addSuggestedSong(browseId, song)

    fun renamePlaylist(playlist: UserPlaylist, title: String) =
        playlistController.renamePlaylist(playlist, title)

    fun loadPlaylistEntries(playlist: UserPlaylist, onResult: (Result<List<Song>>) -> Unit) =
        playlistController.loadPlaylistEntries(playlist, onResult)

    fun reorderPlaylist(
        playlist: UserPlaylist,
        original: List<Song>,
        reordered: List<Song>,
        onResult: (Boolean) -> Unit = {},
    ) = playlistController.reorderPlaylist(playlist, original, reordered, onResult)

    fun deletePlaylist(playlist: UserPlaylist) = playlistController.deletePlaylist(playlist)

    fun editablePlaylist(browseId: String?): UserPlaylist? =
        playlistController.editablePlaylist(browseId)

    private val playlistController = MainPlaylistController(
        scope = viewModelScope,
        authStore = authStore,
        listenerKey = ::listenerKey,
        requireSignIn = ::requireSignIn,
        markLibraryStale = feedRefreshController::markLibraryStale,
        text = ::text,
        withArtwork = { songs, fallback -> songs.withArtwork(fallback) },
        navigator = navigator,
        _library = libraryHistory.mutableLibrary,
        _detailStack = detailNavigationController.mutableDetailStack,
    )
    val playlists: StateFlow<List<UserPlaylist>> = playlistController.playlists
    val playlistsLoading: StateFlow<Boolean> = playlistController.playlistsLoading
    val playlistOwned: StateFlow<Map<String, Boolean>> = playlistController.playlistOwned

    fun resolvePlaylistOwnership(browseId: String?) = playlistController.resolvePlaylistOwnership(browseId)

    private val accountController = MainAccountController(
        scope = viewModelScope,
        authStore = authStore,
        signedIn = _signedIn,
        _library = libraryHistory.mutableLibrary,
        _history = libraryHistory.mutableHistory,
        _playlists = playlistController.mutablePlaylists,
        _playlistsLoading = playlistController.mutablePlaylistsLoading,
        _playlistOwned = playlistController.mutablePlaylistOwned,
        _songMenu = songMenuController.mutableSongMenu,
        homeFeed = homeFeed,
        libraryHistory = libraryHistory,
        playlistController = playlistController,
    )
    val account: StateFlow<Account?> = accountController.account
    val channels: StateFlow<List<AccountChannel>> = accountController.channels
    val channelsLoading: StateFlow<Boolean> = accountController.channelsLoading
    val selectedChannelKey: StateFlow<String?> = accountController.selectedChannelKey
    val selectedChannelName: StateFlow<String?> = accountController.selectedChannelName
    val googleAccounts: StateFlow<List<GoogleAccountSession>> = accountController.googleAccounts
    val activeAccountId: StateFlow<String?> = accountController.activeAccountId
    val activeProfileId: StateFlow<String?> = accountController.activeProfileId
    private val remoteLibraryResolver = MainRemoteLibraryResolver(::text)
    private val detailContextController = MainDetailContextController(
        scope = viewModelScope,
        _detailStack = detailNavigationController.mutableDetailStack,
        localPageState = ::localPageState,
        withArtwork = { songs, fallback -> songs.withArtwork(fallback) },
        text = ::text,
    )
    private val spotifyPageResolver = MainSpotifyPageResolver(
        scope = viewModelScope,
        _detailStack = detailNavigationController.mutableDetailStack,
        text = ::text,
    )
    private val detailPageResolver = MainDetailPageResolver(
        application = app,
        scope = viewModelScope,
        _detailStack = detailNavigationController.mutableDetailStack,
        browseTypeOf = { browseId, fallback -> browseTypeOf(browseId, fallback) },
        downloadedCopyOf = ::downloadedCopyOf,
        isRemoteLibrary = remoteLibraryResolver::isRemoteLibrary,
        localPageState = ::localPageState,
        withArtwork = { songs, fallback -> songs.withArtwork(fallback) },
        setPlaylistOwned = playlistController::setPlaylistOwned,
        fillIn = { browseId, token, fallback -> detailContextController.fillIn(browseId, token, fallback) },
        openSpotifyPage = { browseId, title, subtitle, thumbnailUrl ->
            spotifyPageResolver.openPage(browseId, title, subtitle, thumbnailUrl)
        },
        text = ::text,
        friendly = { it.friendly() },
    )

    private fun requireSignIn(): Boolean = _signedIn.value

    fun onLibraryShown() = feedRefreshController.onLibraryShown()

    init {
        search.start()
        loadHome()
        if (_signedIn.value) {
            loadLibrary()
            accountController.loadAccount()
            loadPlaylists()
        }
        viewModelScope.launch {
            PlaybackTracker.registeredPlays.drop(1).collect { feedRefreshController.markHomeStale() }
        }
        viewModelScope.launch {
            BoundedContextRequests.snapshot.collect { snapshot ->
                snapshot?.let(::applyBoundedContextSnapshot)
            }
        }
        detailInvalidationController.start()
        viewModelScope.launch {
            AppUpdateChecker.clearCache(getApplication())
            AppUpdateChecker.check()
        }
    }

    fun onHomeShown() = feedRefreshController.onHomeShown()

    enum class Feed { HOME, EXPLORE, LIBRARY }

    val refreshing: StateFlow<Set<Feed>> = feedRefreshController.refreshing

    fun refresh(feed: Feed) = feedRefreshController.refresh(feed)

    fun loadExplore() = exploreFeed.loadExplore()

    private suspend fun fetchExplore() = exploreFeed.fetchExplore()

    fun onExploreShown() = exploreFeed.onExploreShown()

    fun openMoodGenre(item: MoodGenre) = exploreFeed.openMoodGenre(item)

    fun loadPodcasts(force: Boolean = false) = exploreFeed.loadPodcasts(force)

    fun closeMoodGenre(): Boolean = exploreFeed.closeMoodGenre()

    fun clearDetail() {
        detailNavigationController.clear(navigator)
    }

    fun loadHome() = homeFeed.loadHome()

    fun refreshTopPicksIfStale() = homeFeed.refreshTopPicksIfStale()

    fun loadMoreHome() = homeFeed.loadMoreHome()

    fun loadLibrary() = libraryHistory.loadLibrary()

    private suspend fun fetchLibrary(identity: String?) = libraryHistory.fetchLibrary(identity)

    fun loadHistory() = libraryHistory.loadHistory()

    fun removeFromHistory(
        token: String,
        onSuccess: () -> Unit = {},
        onFailure: (Throwable) -> Unit = {},
    ) = libraryHistory.removeFromHistory(token, onSuccess, onFailure)

    val searchHistory: StateFlow<List<SearchHistoryEntity>> = SearchHistory.recent

    fun recordEntity(entity: SearchHistoryEntity) = SearchHistory.record(entity)

    fun recordSearch() = search.recordSearch()

    fun searchFor(term: String) = search.searchFor(term)

    fun removeSearch(id: String) = SearchHistory.remove(id)

    fun clearSearchHistory() = SearchHistory.clear()

    fun onQueryChange(newValue: String) = search.onQueryChange(newValue)

    fun submitSearch() = search.submitSearch()

    fun setSearchSource(source: SearchSource) = search.setSearchSource(source)

    fun loadLibrarySongs() = search.loadLibrarySongs()

    fun onFilterChange(value: SearchFilter) = search.onFilterChange(value)

    fun loadMoreSearchResults() = search.loadMoreSearchResults()

    companion object {
        const val SUGGEST_DEBOUNCE_MS = 180L

        const val TYPEAHEAD_MEDIA_DEBOUNCE_MS = 350L

        const val TYPEAHEAD_MAX_RESULTS = 15

        const val SEARCH_CACHE_ENTRIES = 100

        const val SOURCE_SEARCH_TIMEOUT_MS = 4000L

        const val SOURCE_SEARCH_LIMIT = 12

        fun browseTypeOf(browseId: String, fallback: BrowseType = BrowseType.OTHER): BrowseType = when {
            browseId.startsWith(Downloads.PLAYLIST_PREFIX) ->
                Downloads.recordIdOf(browseId)
                    ?.let { Downloads.collections.value[it] }
                    ?.takeIf { !it.playlist }
                    ?.let { BrowseType.ALBUM }
                    ?: BrowseType.PLAYLIST
            browseId.startsWith(LocalGroups.PREFIX) -> LocalGroups.typeOf(browseId) ?: fallback
            browseId.startsWith(OfflinePlaylists.PREFIX) -> BrowseType.PLAYLIST
            browseId.startsWith("UC") -> BrowseType.ARTIST
            browseId.startsWith("MPREb") || browseId.startsWith("VLOLAK") || browseId.startsWith("OLAK") -> BrowseType.ALBUM
            browseId.startsWith("VL") || browseId.startsWith("PL") -> BrowseType.PLAYLIST
            else -> fallback
        }
    }

    fun openDetail(
        browseId: String,
        title: String,
        subtitle: String = "",
        thumbnailUrl: String? = null,
        type: BrowseType = BrowseType.OTHER,
    ) = detailPageResolver.openDetail(browseId, title, subtitle, thumbnailUrl, type)

    fun openLocalGroup(group: LocalGroup) = detailNavigationController.openLocalGroup(group)

    fun retitleDetail(browseId: String, title: String) = detailNavigationController.retitle(browseId, title)

    fun reloadLocalDetail(browseId: String) = detailNavigationController.reloadLocal(browseId)

    private val localPageResolver = MainLocalPageResolver(
        application = getApplication(),
        text = ::text,
        remotePageState = remoteLibraryResolver::pageState,
    )

    private suspend fun localPageState(browseId: String): UiState<List<Song>>? =
        localPageResolver.localPageState(browseId)

    private suspend fun downloadedCopyOf(browseId: String): List<Song> =
        localPageResolver.downloadedCopyOf(browseId)
    private fun applyBoundedContextSnapshot(snapshot: BoundedContextRequests.Snapshot) =
        detailContextController.applyBoundedContextSnapshot(snapshot)

    fun takePlaybackContext(browseId: String): DetailPage? =
        detailContextController.takePlaybackContext(browseId)

    private fun List<Song>.withArtwork(fallback: String?): List<Song> {
        if (fallback == null) return this
        return map { if (it.thumbnailUrl == null) it.copy(thumbnailUrl = fallback) else it }
    }

    fun browseTypeOf(browseId: String, fallback: BrowseType = BrowseType.OTHER): BrowseType =
        Companion.browseTypeOf(browseId, fallback)

    fun collectSongs(
        browseId: String,
        artworkFallback: String? = null,
        onResult: (Result<List<Song>>) -> Unit,
    ) = detailContextController.collectSongs(browseId, artworkFallback, onResult)

    private val catalogController = MainCatalogController(
        scope = viewModelScope,
        withArtwork = { songs, fallback -> songs.withArtwork(fallback) },
    )
    val catalogLoading: StateFlow<Set<String>> = catalogController.catalogLoading

    fun collectCatalog(page: DetailPage, onResult: (List<Pair<ShelfItem, List<Song>>>) -> Unit) =
        catalogController.collectCatalog(page, onResult)
    fun closeDetail(): Boolean {
        return detailNavigationController.close(navigator)
    }

    fun loadChannels(force: Boolean = false) = accountController.loadChannels(force)

    fun selectChannel(channel: AccountChannel) = accountController.selectChannel(channel)

    fun onWebSession(
        session: CapturedSession,
        mode: WebSessionMode,
        onComplete: (Boolean) -> Unit = {},
    ) = accountController.onWebSession(session, mode, onComplete)

    fun selectProfile(accountId: String, selectedProfileId: String, supplied: YouTubeProfile? = null) =
        accountController.selectProfile(accountId, selectedProfileId, supplied)

    fun stepProfile(forward: Boolean): Boolean = accountController.stepProfile(forward)

    fun removeAccount(accountId: String) = accountController.removeAccount(accountId)

    private fun listenerKey(): String? = accountController.listenerKey()

    fun signOut() = accountController.signOut()

    private fun Throwable.friendly(): String = when {
        message?.contains("resolve host", true) == true ||
            message?.contains("Unable to resolve", true) == true -> text(R.string.no_internet_connection)
        message?.contains("401") == true || message?.contains("403") == true ->
            text(R.string.youtube_request_rejected)
        else -> message ?: text(R.string.something_went_wrong)
    }

    private fun text(id: Int): String = getApplication<Application>().getString(id)
}

internal fun lyricsLookupKey(
    videoId: String,
    sources: Set<LyricsSource>,
    order: List<LyricsSource>,
    prioritizeSyllableSync: Boolean,
): List<Any> = listOf(videoId, sources, order, prioritizeSyllableSync)
