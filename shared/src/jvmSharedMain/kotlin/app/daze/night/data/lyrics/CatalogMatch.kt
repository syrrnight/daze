package app.daze.night.data.lyrics

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.longOrNull
import java.util.Locale
import kotlin.math.abs

/** One search result from a catalogue, with whatever ids are needed to fetch its lyrics. */
internal class CatalogHit<T>(val titles: List<String>, val artists: List<String>, val seconds: Int, val ref: T)

private const val DURATION_SLACK_SECONDS = 3

private fun String.folded(): String =
    lowercase(Locale.ROOT).filter { it.isLetterOrDigit() }

/**
 * Picks the hit that is really this recording. A title match is mandatory, and it has to be backed by
 * the artist or by the length, so a cover or a same-named song never lends its words to the wrong track.
 */
internal fun <T> List<CatalogHit<T>>.bestFor(title: String, artist: String, seconds: Int): T? {
    val wantTitle = title.forLyricsSearch().folded()
    val wantArtist = artist.artistForLyricsSearch().folded()
    if (wantTitle.isEmpty()) return null
    return mapNotNull { hit ->
        val names = hit.titles.map { it.forLyricsSearch().folded() }.filter { it.isNotEmpty() }
        val titleScore = when {
            names.any { it == wantTitle } -> 2
            names.any { it.contains(wantTitle) || wantTitle.contains(it) } -> 1
            else -> 0
        }
        if (titleScore == 0) return@mapNotNull null
        val artistMatch = wantArtist.isNotEmpty() && hit.artists.map { it.folded() }.any {
            it.isNotEmpty() && (it.contains(wantArtist) || wantArtist.contains(it))
        }
        val lengthMatch = seconds > 0 && hit.seconds > 0 && abs(hit.seconds - seconds) <= DURATION_SLACK_SECONDS
        if (!artistMatch && !lengthMatch) return@mapNotNull null
        val score = titleScore * 10 + (if (artistMatch) 5 else 0) + (if (lengthMatch) 3 else 0)
        score to hit.ref
    }.maxByOrNull { it.first }?.second
}

internal fun JsonElement?.at(key: String): JsonElement? = (this as? JsonObject)?.get(key)
internal fun JsonElement?.items(): List<JsonElement> = (this as? JsonArray) ?: emptyList()
internal fun JsonElement?.text(): String? = (this as? JsonPrimitive)?.contentOrNull
internal fun JsonElement?.long(): Long? = (this as? JsonPrimitive)?.longOrNull

private val CREDIT_LINE = Regex(
    """^\s*(作词|作曲|编曲|制作人?|词|曲|混音|母带|和声|监制|出品|发行|录音|吉他|贝斯|鼓|弦乐|""" +
        """lyrics?|lyricist|composer|composed|written|arranger|arranged|producer|produced|""" +
        """mix(ed|ing)?|master(ed|ing)?|op|sp)\s*(by)?\s*[:：]""",
    RegexOption.IGNORE_CASE,
)

/** Catalogue LRC files open with "作词 : someone" style credit rows that are not part of the song. */
internal fun List<LyricLine>.withoutCredits(): List<LyricLine> =
    filterNot { CREDIT_LINE.containsMatchIn(it.text) }
