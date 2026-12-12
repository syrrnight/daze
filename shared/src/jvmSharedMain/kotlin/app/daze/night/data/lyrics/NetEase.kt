package app.daze.night.data.lyrics

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.HttpUrl.Companion.toHttpUrl

/** NetEase Cloud Music: syllable-timed (YRC) lyrics where it has them, whole lines otherwise. */
object NetEase {

    suspend fun lyrics(title: String, artist: String, durationMs: Long): List<LyricLine>? =
        withContext(Dispatchers.IO) {
            val seconds = (durationMs / 1000).toInt()
            val id = search(title, artist, seconds) ?: return@withContext null
            val url = "https://music.163.com/api/song/lyric".toHttpUrl().newBuilder()
                .addQueryParameter("id", id.toString())
                .addQueryParameter("lv", "1")
                .addQueryParameter("yv", "1")
                .build()
            val body = lyricsGet(url.toString()) ?: return@withContext null
            val root = runCatching { lyricsJson.parseToJsonElement(body) }.getOrNull()
                ?: return@withContext null
            val karaoke = root.at("yrc").at("lyric").text()?.let(::parseYrc).orEmpty().withoutCredits()
            if (karaoke.any { it.isWordSynced }) return@withContext karaoke
            root.at("lrc").at("lyric").text()?.let { LrcLib.parseLrc(it).withoutCredits() }
                ?.takeIf { lines -> lines.any { !it.isGap } }
        }

    private fun search(title: String, artist: String, seconds: Int): Long? {
        val url = "https://music.163.com/api/search/get".toHttpUrl().newBuilder()
            .addQueryParameter("s", "${title.forLyricsSearch()} ${artist.artistForLyricsSearch()}")
            .addQueryParameter("type", "1")
            .addQueryParameter("limit", "10")
            .build()
        val body = lyricsGet(url.toString()) ?: return null
        val songs = runCatching { lyricsJson.parseToJsonElement(body) }.getOrNull()
            .at("result").at("songs").items()
        return songs.mapNotNull { song ->
            val id = song.at("id").long() ?: return@mapNotNull null
            CatalogHit(
                titles = listOfNotNull(song.at("name").text()) + song.at("alias").items().mapNotNull { it.text() },
                artists = song.at("artists").items().mapNotNull { it.at("name").text() },
                seconds = ((song.at("duration").long() ?: 0L) / 1000).toInt(),
                ref = id,
            )
        }.bestFor(title, artist, seconds)
    }

    private val LINE = Regex("""^\[(\d+),\d+](.*)$""")
    private val WORD = Regex("""\((\d+),(\d+),-?\d+\)([^(]*)""")

    internal fun parseYrc(yrc: String): List<LyricLine> = yrc.lineSequence().mapNotNull { raw ->
        val line = LINE.matchEntire(raw.trim()) ?: return@mapNotNull null
        val runs = WORD.findAll(line.groupValues[2]).map {
            val start = it.groupValues[1].toLong()
            TimedRun(start, start + it.groupValues[2].toLong(), it.groupValues[3])
        }.toList()
        val words = wordsFromRuns(runs)
        if (words.isEmpty()) return@mapNotNull null
        LyricLine(
            timeMs = minOf(line.groupValues[1].toLong(), words.first().startMs),
            text = words.joinToString(" ") { it.text },
            words = words,
        )
    }.sortedBy { it.timeMs }.toList()
}
