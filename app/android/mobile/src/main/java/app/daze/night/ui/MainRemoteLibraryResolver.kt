package app.daze.night.ui

import app.daze.night.R
import app.daze.night.data.model.Song
import app.daze.night.data.model.UiState

internal class MainRemoteLibraryResolver(
    private val text: (Int) -> String,
) {
    private data class RemoteLibrary(
        val emptyRes: Int,
        val songs: suspend () -> List<Song>,
    )

    fun isRemoteLibrary(browseId: String): Boolean = remoteLibrary(browseId) != null

    suspend fun pageState(browseId: String): UiState<List<Song>>? =
        remoteLibrary(browseId)?.let { remoteSongsState(it) }

    private fun remoteLibrary(browseId: String): RemoteLibrary? = when (browseId) {
        app.daze.night.data.webdav.WebDavConfig.BROWSE_ID ->
            RemoteLibrary(
                R.string.webdav_empty,
                app.daze.night.data.webdav.WebDavRepository::getSongs,
            )
        app.daze.night.data.smb.SmbConfig.BROWSE_ID ->
            RemoteLibrary(
                R.string.smb_empty,
                app.daze.night.data.smb.SmbRepository::getSongs,
            )
        else -> null
    }

    private suspend fun remoteSongsState(remote: RemoteLibrary): UiState<List<Song>> =
        app.daze.night.data.remote.RemoteListing.state(runCatching { remote.songs() }, text(remote.emptyRes))
}
