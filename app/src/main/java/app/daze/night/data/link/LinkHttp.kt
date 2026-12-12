package app.daze.night.data.link

import java.net.Socket

/** One request read off a link socket; the pairing and control servers both parse with this. */
internal class LinkRequest(val method: String, val target: String, val headers: Map<String, String>, val body: ByteArray) {
    val path get() = target.substringBefore('?')
    val query get() = target.substringAfter('?', "").ifEmpty { null }
}

internal fun readLinkRequest(client: Socket, maxBody: Int): LinkRequest? {
    val input = client.getInputStream().buffered()
    fun line(): String? {
        val sb = StringBuilder()
        while (true) {
            val b = input.read()
            if (b < 0) return if (sb.isEmpty()) null else sb.toString()
            if (b == '\n'.code) return sb.toString().trimEnd('\r')
            if (sb.length > 8192) return null
            sb.append(b.toChar())
        }
    }
    val first = line()?.split(' ') ?: return null
    if (first.size < 2) return null
    val headers = HashMap<String, String>()
    while (true) {
        val l = line() ?: break
        if (l.isEmpty()) break
        headers[l.substringBefore(':').trim().lowercase()] = l.substringAfter(':').trim()
    }
    val length = headers["content-length"]?.toIntOrNull() ?: 0
    val body = if (length in 1..maxBody) ByteArray(length).also { buf ->
        var read = 0
        while (read < length) { val n = input.read(buf, read, length - read); if (n < 0) break; read += n }
    } else ByteArray(0)
    return LinkRequest(first[0], first[1], headers, body)
}

internal fun writeLinkResponse(client: Socket, status: Int, payload: String) {
    val bytes = payload.toByteArray()
    client.getOutputStream().apply {
        write("HTTP/1.1 $status ${if (status == 200) "OK" else "Error"}\r\nContent-Type: application/json\r\nContent-Length: ${bytes.size}\r\nConnection: close\r\n\r\n".toByteArray())
        write(bytes)
        flush()
    }
}
