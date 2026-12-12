package app.daze.night.data.link

import java.security.KeyFactory
import java.security.KeyPair
import java.security.KeyPairGenerator
import java.security.MessageDigest
import java.security.spec.ECGenParameterSpec
import java.security.spec.X509EncodedKeySpec
import java.util.Base64
import javax.crypto.KeyAgreement

/** Same key agreement the desktop uses (ECDH P-256, then SHA-256 over secret, code and both ids), so devices pair across platforms. */
object LinkCrypto {

    // DER head Java puts in front of a P-256 point.
    private val SPKI_HEAD = byteArrayOf(
        0x30, 0x59, 0x30, 0x13, 0x06, 0x07, 0x2a, 0x86.toByte(), 0x48, 0xce.toByte(), 0x3d, 0x02, 0x01, 0x06, 0x08, 0x2a,
        0x86.toByte(), 0x48, 0xce.toByte(), 0x3d, 0x03, 0x01, 0x07, 0x03, 0x42, 0x00,
    )

    fun newKeyPair(): Pair<KeyPair, String> {
        val pair = KeyPairGenerator.getInstance("EC").apply { initialize(ECGenParameterSpec("secp256r1")) }.generateKeyPair()
        return pair to Base64.getEncoder().encodeToString(pair.public.encoded)
    }

    fun sharedKey(private: KeyPair, otherPublic: String, code: String, ids: List<String>): String? = runCatching {
        val der = Base64.getDecoder().decode(otherPublic.trim())
        val point = der.copyOfRange(der.size - 65, der.size)
        if (point[0] != 0x04.toByte()) return null
        val other = KeyFactory.getInstance("EC").generatePublic(X509EncodedKeySpec(SPKI_HEAD + point))
        val secret = KeyAgreement.getInstance("ECDH").run {
            init(private.private)
            doPhase(other, true)
            generateSecret()
        }
        val digest = MessageDigest.getInstance("SHA-256").apply {
            update("daze-link-v2".toByteArray())
            update(secret)
            update(code.trim().toByteArray())
            ids.sorted().forEach { update(it.toByteArray()) }
        }
        digest.digest().joinToString("") { "%02x".format(it) }
    }.getOrNull()
}
