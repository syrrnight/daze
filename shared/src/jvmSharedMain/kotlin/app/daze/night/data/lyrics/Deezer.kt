package app.daze.night.data.lyrics

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.HttpUrl.Companion.toHttpUrl
import java.util.Base64

/** Deezer: word-timed lyrics for a lot of mainstream releases, read with its anonymous guest token. */
object Deezer {

    @Volatile private var token: Pair<String, Long>? = null

    suspend fun lyrics(title: String, artist: String, durationMs: Long): List<LyricLine>? =
        withContext(Dispatchers.IO) {
            val seconds = (durationMs / 1000).toInt()
            val id = search(title, artist, seconds) ?: return@withContext null
            val jwt = guestToken() ?: return@withContext null
            val query = "query { track(trackId: \"$id\") { lyrics { text synchronizedLines " +
                "{ milliseconds line } synchronizedWordByWordLines { start words { start end word } } } } }"
            val body = lyricsPostJson(
                "https://pipe.deezer.com/api",
                buildJsonObject { put("query", query) }.toString(),
                bearer = jwt,
            )
            if (body == null) {
                token = null
                return@withContext null
            }
            val lyrics = runCatching { lyricsJson.parseToJsonElement(body) }.getOrNull()
                .at("data").at("track").at("lyrics")

            val words = lyrics.at("synchronizedWordByWordLines").items().mapNotNull { line ->
                val parts = line.at("words").items().mapNotNull { word ->
                    val text = word.at("word").text()?.trim()?.takeIf { it.isNotEmpty() } ?: return@mapNotNull null
                    LyricWord(word.at("start").long() ?: 0L, word.at("end").long() ?: 0L, text)
                }
                if (parts.isEmpty()) return@mapNotNull null
                LyricLine(
                    timeMs = minOf(line.at("start").long() ?: parts.first().startMs, parts.first().startMs),
                    text = join(parts.map { it.text }),
                    words = parts,
                )
            }
            if (words.isNotEmpty()) return@withContext words

            val lines = lyrics.at("synchronizedLines").items().mapNotNull { line ->
                val text = line.at("line").text()?.trim().orEmpty()
                LyricLine(line.at("milliseconds").long() ?: return@mapNotNull null, text)
            }
            if (lines.any { !it.isGap }) return@withContext lines

            lyrics.at("text").text()?.replace("\r\n", "\n")?.trim()?.takeIf { it.isNotEmpty() }
                ?.lines()?.map { LyricLine(0L, it.trim()) }
        }

    private fun search(title: String, artist: String, seconds: Int): Long? {
        val url = "https://api.deezer.com/search".toHttpUrl().newBuilder()
            .addQueryParameter("q", "${title.forLyricsSearch()} ${artist.artistForLyricsSearch()}")
            .addQueryParameter("limit", "10")
            .build()
        val body = lyricsGet(url.toString()) ?: return null
        val tracks = runCatching { lyricsJson.parseToJsonElement(body) }.getOrNull().at("data").items()
        return tracks.mapNotNull { track ->
            val id = track.at("id").long() ?: return@mapNotNull null
            CatalogHit(
                titles = listOfNotNull(track.at("title").text(), track.at("title_short").text()),
                artists = listOfNotNull(track.at("artist").at("name").text()),
                seconds = (track.at("duration").long() ?: 0L).toInt(),
                ref = id,
            )
        }.bestFor(title, artist, seconds)
    }

    private fun guestToken(): String? {
        val now = System.currentTimeMillis() / 1000
        token?.let { (jwt, expires) -> if (now < expires) return jwt }
        val body = lyricsGet("https://auth.deezer.com/login/anonymous?jo=p&rto=c") ?: return null
        val jwt = runCatching { lyricsJson.parseToJsonElement(body) }.getOrNull().at("jwt").text() ?: return null
        val expires = runCatching {
            val payload = Base64.getUrlDecoder().decode(jwt.split('.')[1]).toString(Charsets.UTF_8)
            lyricsJson.parseToJsonElement(payload).at("exp").long()
        }.getOrNull() ?: (now + 300)
        token = jwt to expires - 30
        return jwt
    }

    private fun join(words: List<String>): String {
        val out = StringBuilder()
        for (word in words) {
            val first = word.first()
            val attached = first in ",.!?;:)]}…" ||
                (out.isNotEmpty() && out.last().isUnspaced() && first.isUnspaced())
            if (out.isNotEmpty() && !attached) out.append(' ')
            out.append(word)
        }
        return out.toString()
    }

    private fun Char.isUnspaced(): Boolean = Character.UnicodeScript.of(code) in UNSPACED

    private val UNSPACED = setOf(
        Character.UnicodeScript.HAN, Character.UnicodeScript.HIRAGANA, Character.UnicodeScript.KATAKANA,
        Character.UnicodeScript.THAI, Character.UnicodeScript.LAO, Character.UnicodeScript.KHMER,
    )
}
