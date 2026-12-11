package app.daze.night.ui

import app.daze.night.data.LikeState
import app.daze.night.data.YtMusicRepository
import app.daze.night.data.model.SongMenu
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

internal class MainSongMenuController(
    private val scope: CoroutineScope,
    private val signedIn: () -> Boolean,
) {
    private val _songMenu = MutableStateFlow<SongMenu?>(null)
    val songMenu: StateFlow<SongMenu?> = _songMenu.asStateFlow()
    val mutableSongMenu: MutableStateFlow<SongMenu?> = _songMenu

    private var songMenuJob: Job? = null

    fun loadSongMenu(videoId: String?) {
        songMenuJob?.cancel()
        _songMenu.value = null
        if (videoId == null || !signedIn()) return
        songMenuJob = scope.launch {
            val menu = YtMusicRepository.songMenu(videoId).getOrNull() ?: return@launch
            _songMenu.value = menu
            LikeState.rememberStated(videoId, menu.likeStatus)
        }
    }
}
