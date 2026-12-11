package app.daze.night.playback

import android.content.Context
import androidx.media3.common.MediaItem
import androidx.media3.common.Player
import androidx.media3.exoplayer.ExoPlayer
import app.daze.night.data.LikeState
import app.daze.night.data.OfflinePlaylists
import app.daze.night.data.model.LikeStatus
import app.daze.night.widget.MediaWidget
import app.daze.night.widget.MediaWidgetSnapshot

internal class PlaybackWidgetPublisher(
    private val context: Context,
    private val player: () -> ExoPlayer?,
    private val reportedPlayer: () -> Player?,
    private val canLike: (MediaItem?) -> Boolean,
) {
    fun publish(playing: Boolean? = null) {
        val exoPlayer = player() ?: return
        val song = exoPlayer.currentMediaItem?.toSong() ?: return
        val liked = (if (song.localUri != null) OfflinePlaylists.isLiked(song) else null)
            ?: LikeState.overrides.value[song.videoId]?.let { it == LikeStatus.LIKE }
            ?: MediaWidgetSnapshot.load(context).takeIf { it.mediaId == song.videoId }?.isLiked
            ?: false
        val reported: Player = reportedPlayer() ?: exoPlayer
        val snapshot = MediaWidgetSnapshot(
            mediaId = song.videoId,
            title = song.title,
            artist = song.artist,
            artworkUrl = song.thumbnailUrl,
            isPlaying = playing ?: reported.playWhenReady,
            hasPrevious = exoPlayer.hasPreviousMediaItem(),
            hasNext = exoPlayer.hasNextMediaItem(),
            isLiked = liked,
            canLike = canLike(exoPlayer.currentMediaItem),
            shuffleEnabled = QueueShuffle.enabled.value,
        )
        MediaWidgetSnapshot.save(context, snapshot)
        MediaWidget.refresh(context)
    }

    fun clear() {
        MediaWidgetSnapshot.save(context, MediaWidgetSnapshot.EMPTY)
        MediaWidget.refresh(context)
    }
}
