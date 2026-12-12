package app.daze.night.data.link

import org.junit.Test
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull

class LinkAuthTest {
    private val key = "secret-key"

    @Test fun signedCallVerifiesOnceAndOnlyWithTheRightKey() {
        val body = """{"action":"play"}""".toByteArray()
        val header = LinkAuth.header("phone1", key, "POST", "http://10.0.0.2:47801/control?b=2&a=1", body)
        assertNull(LinkAuth.verify("POST", "/control", "b=2&a=1", header, body) { "wrong" })
        assertEquals("phone1", LinkAuth.verify("POST", "/control", "b=2&a=1", header, body) { key })
        assertNull("replay", LinkAuth.verify("POST", "/control", "b=2&a=1", header, body) { key })
    }

    @Test fun pathPlusIsKeptAndPercentIsUndone() {
        assertEquals("/a+b c", LinkAuth.decodePath("/a+b%20c"))
    }
}
