package app.daze.night.data

import java.net.URI

data class MusicShareTarget(val kind: String, val id: String)

object MusicShareLinks {
    fun target(kind: String, id: String): MusicShareTarget? {
        if (!ID.matches(id)) return null
        val valid = when (kind) {
            "song" -> id.length == 11
            "album" -> id.startsWith("MPREb_")
            "artist" -> id.startsWith("UC") && id.length >= 10
            "playlist" -> id != "VL"
            else -> false
        }
        return if (valid) MusicShareTarget(kind, if (kind == "playlist") id.removePrefix("VL") else id) else null
    }

    fun url(kind: String, id: String): String? = target(kind, id)?.let {
        "https://daze.icu/open/${it.kind}/${it.id}"
    }

    fun parse(value: String): MusicShareTarget? {
        val uri = runCatching { URI(value.trim()) }.getOrNull() ?: return null
        if (uri.userInfo != null || uri.port != -1) return null
        val path = uri.rawPath.orEmpty().split('/').drop(1)
        val parts = when {
            uri.scheme.equals("https", true) && uri.host.equals("daze.icu", true) && path.firstOrNull() == "open" -> path.drop(1)
            uri.scheme.equals("daze", true) && uri.host.equals("open", true) -> path
            else -> return null
        }
        return if (parts.size == 2) target(parts[0], parts[1]) else null
    }

    private val ID = Regex("[A-Za-z0-9_-]{1,200}")
}
