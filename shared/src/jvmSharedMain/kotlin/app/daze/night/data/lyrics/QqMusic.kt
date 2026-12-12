package app.daze.night.data.lyrics

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.util.Base64

/** QQ Music, straight from its own servers (BetterLyrics Portato is the same catalogue through a relay). */
object QqMusic {

    private const val ENDPOINT = "https://u.y.qq.com/cgi-bin/musicu.fcg"

    suspend fun lyrics(title: String, artist: String, durationMs: Long): List<LyricLine>? =
        withContext(Dispatchers.IO) {
            val seconds = (durationMs / 1000).toInt()
            val song = search(title, artist, seconds) ?: return@withContext null
            val request = buildJsonObject {
                put("req", buildJsonObject {
                    put("module", "music.musichallSong.PlayLyricInfo")
                    put("method", "GetPlayLyricInfo")
                    put("param", buildJsonObject {
                        put("songMID", song.second)
                        put("songID", song.first)
                    })
                })
            }.toString()
            val body = lyricsPostJson(ENDPOINT, request) ?: return@withContext null
            val encoded = runCatching { lyricsJson.parseToJsonElement(body) }.getOrNull()
                .at("req").at("data").at("lyric").text()?.trim()?.takeIf { it.isNotEmpty() }
                ?: return@withContext null
            val lrc = runCatching { Base64.getDecoder().decode(encoded).toString(Charsets.UTF_8) }.getOrNull()
                ?: return@withContext null
            LrcLib.parseLrc(lrc).withoutCredits().takeIf { lines -> lines.any { !it.isGap } }
        }

    private fun search(title: String, artist: String, seconds: Int): Pair<Long, String>? {
        val request = buildJsonObject {
            put("req", buildJsonObject {
                put("module", "music.search.SearchCgiService")
                put("method", "DoSearchForQQMusicDesktop")
                put("param", buildJsonObject {
                    put("query", "${title.forLyricsSearch()} ${artist.artistForLyricsSearch()}")
                    put("num_per_page", 10)
                    put("page_num", 1)
                    put("search_type", 0)
                })
            })
        }.toString()
        val body = lyricsPostJson(ENDPOINT, request) ?: return null
        val songs = runCatching { lyricsJson.parseToJsonElement(body) }.getOrNull()
            .at("req").at("data").at("body").at("song").at("list").items()
        return songs.mapNotNull { song ->
            val id = song.at("id").long() ?: return@mapNotNull null
            val mid = song.at("mid").text() ?: return@mapNotNull null
            CatalogHit(
                titles = listOfNotNull(song.at("name").text()),
                artists = song.at("singer").items().mapNotNull { it.at("name").text() },
                seconds = (song.at("interval").long() ?: 0L).toInt(),
                ref = id to mid,
            )
        }.bestFor(title, artist, seconds)
    }
}
