package app.daze.night.ui.tv.dialogs

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import app.daze.night.data.link.LinkDiscovery
import app.daze.night.data.link.LinkHub
import app.daze.night.ui.components.QrCode
import app.daze.night.ui.tv.components.TvDialog
import app.daze.night.ui.tv.components.TvDialogButton
import app.daze.night.ui.tv.components.TvListRow

/** Pairing on TV: the QR and code for another device to scan or type, and the devices already paired. */
@Composable
fun TvDevicesDialog(onDismiss: () -> Unit) {
    val pairing by LinkHub.pairing.collectAsState()
    val devices by LinkHub.devices.collectAsState()
    val context = LocalContext.current
    DisposableEffect(Unit) {
        val opened = LinkHub.openPairing()
        if (opened != null) LinkDiscovery.start(context, opened.port, opened.id, opened.name, LinkHub.kind)
        onDispose { LinkDiscovery.stop(); LinkHub.closePairing() }
    }
    TvDialog(title = "Connected devices", message = "Scan this with the Daze app on your phone, or type the code there.", onDismissRequest = onDismiss) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            pairing?.let {
                Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) { QrCode(content = it.link, size = 140.dp) }
                Text(it.code, modifier = Modifier.fillMaxWidth(), color = androidx.compose.ui.graphics.Color.White)
                Text("${it.host ?: "No Wi-Fi address"}:${it.port}", color = androidx.compose.ui.graphics.Color.White.copy(alpha = 0.6f))
            } ?: Text("Couldn't start pairing on this network.", color = androidx.compose.ui.graphics.Color.White)
            devices.forEach { TvListRow(title = it.name, value = "Remove", onClick = { LinkHub.unpair(it.id) }) }
        }
        Spacer(Modifier.height(16.dp))
        TvDialogButton(text = "Done", onClick = onDismiss, initialFocus = true)
    }
}
