package app.daze.night.data.link

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.widget.Toast
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** daze://pair?h=<address>&p=<port>&c=<code> — what the pairing QR holds, so a camera scan lands in the app and pairs. */
object LinkInvite {
    private const val EXTRA_CONSUMED = "daze.linkInviteConsumed"
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)

    fun url(pairing: LinkPairing): String = Uri.Builder().scheme("daze").authority("pair")
        .apply { pairing.host?.let { appendQueryParameter("h", it) } }
        .appendQueryParameter("p", pairing.port.toString())
        .appendQueryParameter("c", pairing.code)
        .appendQueryParameter("n", pairing.name)
        .build().toString()

    fun consume(context: Context, intent: Intent?): Boolean {
        if (intent?.action != Intent.ACTION_VIEW || intent.getBooleanExtra(EXTRA_CONSUMED, false)) return false
        val data = intent.data ?: return false
        if (data.scheme != "daze" || data.host != "pair") return false
        intent.putExtra(EXTRA_CONSUMED, true)
        val host = data.getQueryParameter("h")
        val port = data.getQueryParameter("p")?.toIntOrNull()
        val code = data.getQueryParameter("c")
        val app = context.applicationContext
        if (host == null || port == null || code == null) {
            Toast.makeText(app, "That pairing code is incomplete.", Toast.LENGTH_LONG).show()
            return true
        }
        scope.launch {
            val result = LinkHub.pairWith(host, port, code)
            val message = result.fold({ "Connected to ${it.name}." }, { it.message ?: "Couldn't pair." })
            withContext(Dispatchers.Main) { Toast.makeText(app, message, Toast.LENGTH_LONG).show() }
        }
        return true
    }
}
