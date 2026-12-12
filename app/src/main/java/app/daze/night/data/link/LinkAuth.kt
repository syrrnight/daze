package app.daze.night.data.link

import java.net.URI
import java.net.URLDecoder
import java.security.MessageDigest
import java.security.SecureRandom
import javax.crypto.Mac
import javax.crypto.spec.SecretKeySpec

/**
 * How paired devices prove a call is theirs, byte-compatible with the desktop's `link/auth.rs`:
 * `x-daze-auth: v2 <id> <time> <nonce> <hmac>` where the HMAC-SHA256 (key = the pairing key text) covers
 * METHOD, path, sorted query fields, time, nonce and the body's SHA-256.
 */
object LinkAuth {
    const val HEADER = "x-daze-auth"
    private const val SCHEME = "v2"
    private const val WINDOW_MS = 10 * 60_000L
    private const val SEEN_KEPT = 2048
    private val LINK_FIELDS = setOf("d", "e", "s")
    private val seen = LinkedHashSet<String>()

    private fun hex(bytes: ByteArray) = bytes.joinToString("") { "%02x".format(it) }

    internal fun canonical(method: String, path: String, query: Map<String, String>, time: Long, nonce: String, body: ByteArray): String {
        val fields = query.filterKeys { it !in LINK_FIELDS }.toSortedMap().entries.joinToString("&") { "${it.key}=${it.value}" }
        val bodyHash = hex(MessageDigest.getInstance("SHA-256").digest(body))
        return listOf(method.uppercase(), path, fields, time.toString(), nonce, bodyHash).joinToString("\n")
    }

    internal fun sign(key: String, text: String): String {
        val mac = Mac.getInstance("HmacSHA256")
        mac.init(SecretKeySpec(key.toByteArray(), "HmacSHA256"))
        return hex(mac.doFinal(text.toByteArray()))
    }

    /** Only %xx is undone in a path; a plus stays a plus (the desktop's `percent_decode_path`). */
    internal fun decodePath(raw: String): String = URLDecoder.decode(raw.replace("+", "%2B"), "UTF-8")

    private fun parseQuery(raw: String?): Map<String, String> =
        raw.orEmpty().split('&').filter { it.isNotEmpty() }.associate {
            val k = it.substringBefore('=')
            val v = it.substringAfter('=', "")
            URLDecoder.decode(k, "UTF-8") to URLDecoder.decode(v, "UTF-8")
        }

    /** The header for one call to a paired device. [skewMs] is how far the other clock runs ahead of ours. */
    fun header(me: String, key: String, method: String, url: String, body: ByteArray, skewMs: Long = 0): String {
        val uri = URI(url)
        val time = System.currentTimeMillis() + skewMs
        val nonce = ByteArray(12).also { SecureRandom().nextBytes(it) }.let(::hex)
        val mac = sign(key, canonical(method, decodePath(uri.rawPath ?: "/"), parseQuery(uri.rawQuery), time, nonce, body))
        return "$SCHEME $me $time $nonce $mac"
    }

    /** The caller's id when the call checks out against the key [keyOf] gives for it; null when it is refused. */
    @Synchronized
    fun verify(method: String, path: String, rawQuery: String?, header: String?, body: ByteArray, keyOf: (String) -> String?): String? {
        val parts = header?.split(' ') ?: return null
        if (parts.size != 5 || parts[0] != SCHEME) return null
        val (id, timeText, nonce, given) = parts.drop(1)
        val key = keyOf(id) ?: return null
        val time = timeText.toLongOrNull() ?: return null
        if (kotlin.math.abs(System.currentTimeMillis() - time) > WINDOW_MS) return null
        val expected = sign(key, canonical(method, decodePath(path), parseQuery(rawQuery), time, nonce, body))
        if (!MessageDigest.isEqual(expected.toByteArray(), given.toByteArray())) return null
        if (!seen.add("$id:$nonce")) return null
        if (seen.size > SEEN_KEPT) seen.remove(seen.first())
        return id
    }
}
