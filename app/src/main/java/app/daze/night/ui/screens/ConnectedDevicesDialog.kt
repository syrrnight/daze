package app.daze.night.ui.screens

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import app.daze.night.data.settings.AppSettings
import app.daze.night.ui.components.ALERT_CORNER
import app.daze.night.ui.components.SCRIM_COLOR
import app.daze.night.ui.components.optimizedHazeEffect
import dev.chrisbanes.haze.HazeState
import dev.chrisbanes.haze.materials.ExperimentalHazeMaterialsApi
import dev.chrisbanes.haze.materials.HazeMaterials
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import app.daze.night.data.link.LibrarySync
import app.daze.night.data.link.LinkDiscovery
import app.daze.night.data.link.LinkHub
import app.daze.night.data.link.LinkRemote
import app.daze.night.ui.components.QrCode
import kotlinx.coroutines.launch

/** Connected devices: always shows a QR (and the code) for this device, lists paired ones, and pairs by address and code. */
@OptIn(ExperimentalHazeMaterialsApi::class)
@Composable
fun ConnectedDevicesDialog(hazeState: HazeState, onDismiss: () -> Unit) {
    val devices by LinkHub.devices.collectAsState()
    val pairing by LinkHub.pairing.collectAsState()
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    val nearby by LinkDiscovery.nearby.collectAsState()
    var address by remember { mutableStateOf("") }
    var code by remember { mutableStateOf("") }
    var note by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }

    DisposableEffect(Unit) {
        val opened = LinkHub.openPairing()
        if (opened != null) LinkDiscovery.start(context, opened.port, opened.id, opened.name, LinkHub.kind)
        onDispose {
            LinkDiscovery.stop()
            LinkHub.closePairing()
        }
    }

    val reduceDynamicBlur by AppSettings.reduceDynamicBlur.collectAsStateWithLifecycle()
    Box(
        Modifier.fillMaxSize().background(SCRIM_COLOR)
            .clickable(indication = null, interactionSource = remember { MutableInteractionSource() }, onClick = onDismiss),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            Modifier.width(320.dp).heightIn(max = 560.dp).clip(RoundedCornerShape(ALERT_CORNER))
                .then(
                    if (reduceDynamicBlur) Modifier.background(MaterialTheme.colorScheme.surface)
                    else Modifier.optimizedHazeEffect(state = hazeState, style = HazeMaterials.regular(MaterialTheme.colorScheme.surface)),
                )
                .clickable(indication = null, interactionSource = remember { MutableInteractionSource() }, onClick = {})
                .padding(horizontal = 16.dp, vertical = 19.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
          androidx.compose.runtime.CompositionLocalProvider(androidx.compose.material3.LocalContentColor provides MaterialTheme.colorScheme.onSurface) {
            Text("Connected Devices", style = MaterialTheme.typography.bodyLarge.copy(fontWeight = FontWeight.SemiBold), modifier = Modifier.padding(bottom = 10.dp))
            Column(
                modifier = Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Text("Scan this with another device's camera, or type the code on it.", style = MaterialTheme.typography.bodyMedium)
                pairing?.let {
                    Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) { QrCode(content = it.link, size = 190.dp) }
                    Text(it.code, style = MaterialTheme.typography.headlineMedium, modifier = Modifier.fillMaxWidth())
                    Text("${it.host ?: "No Wi-Fi address"}:${it.port}", style = MaterialTheme.typography.bodySmall)
                } ?: Text("Couldn't start pairing on this network.", style = MaterialTheme.typography.bodyMedium)

                var sharing by remember { mutableStateOf(LibrarySync.sharing) }
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text("Share this library with paired devices", style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                    Switch(checked = sharing, onCheckedChange = { sharing = it; LibrarySync.sharing = it })
                }
                var relay by remember { mutableStateOf(app.daze.night.data.link.LinkRelay.enabled) }
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Text("Reach this device from anywhere (through daze.icu)", style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
                    Switch(checked = relay, onCheckedChange = { relay = it; app.daze.night.data.link.LinkRelay.enabled = it })
                }
                if (devices.isNotEmpty()) Text("Paired", style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(top = 6.dp))
                devices.forEach { device ->
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(device.name, style = MaterialTheme.typography.bodyLarge)
                            Text(device.kind.replaceFirstChar { it.uppercase() }, style = MaterialTheme.typography.bodySmall)
                        }
                        TextButton(onClick = { LinkHub.unpair(device.id) }) { Text("Remove") }
                    }
                    if (device.host != null) Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                        listOf("previous" to "Prev", "toggle" to "Play/Pause", "next" to "Next").forEach { (action, label) ->
                            TextButton(onClick = {
                                scope.launch {
                                    LinkRemote.call(device, "POST", "/control", org.json.JSONObject().put("action", action))
                                        .onFailure { note = it.message }
                                }
                            }) { Text(label) }
                        }
                    }
                    if (device.host != null || app.daze.night.data.link.LinkRelay.enabled) TextButton(onClick = {
                        scope.launch { note = LibrarySync.sync(device).fold({ it }, { e -> e.message }) }
                    }) { Text("Sync library") }
                }

                val unpaired = nearby.filter { n -> devices.none { it.id == n.id } }
                if (unpaired.isNotEmpty()) Text("Nearby", style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(top = 6.dp))
                unpaired.forEach { device ->
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        Column(Modifier.weight(1f)) {
                            Text(device.name, style = MaterialTheme.typography.bodyLarge)
                            Text("${device.kind.replaceFirstChar { it.uppercase() }} · enter its code below", style = MaterialTheme.typography.bodySmall)
                        }
                        TextButton(onClick = { address = "${device.host}:${device.port}" }) { Text("Use") }
                    }
                }

                Text("Pair by address", style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(top = 6.dp))
                OutlinedTextField(address, { address = it.trim() }, label = { Text("Address, like 192.168.1.5") }, singleLine = true)
                OutlinedTextField(code, { code = it.filter(Char::isDigit).take(6) }, label = { Text("Code") }, singleLine = true)
                note?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
                TextButton(
                    enabled = !busy && address.isNotEmpty() && code.length == 6,
                    onClick = {
                        busy = true
                        note = null
                        scope.launch {
                            val host = address.substringBefore(':')
                            val port = address.substringAfter(':', "").toIntOrNull() ?: LinkHub.PAIR_PORT
                            note = LinkHub.pairWith(host, port, code).fold({ "Connected to ${it.name}." }, { it.message })
                            busy = false
                        }
                    },
                ) { Text(if (busy) "Pairing…" else "Pair") }
            }
            TextButton(onClick = onDismiss, modifier = Modifier.padding(top = 6.dp)) { Text("Done") }
          }
        }
    }
}

/** Keeps the show/back handling out of DazeApp, whose method is at the JVM size limit. */
@Composable
fun ConnectedDevicesHost(hazeState: HazeState) {
    if (!ConnectedDevicesUi.visible) return
    val close = { ConnectedDevicesUi.visible = false }
    androidx.activity.compose.BackHandler(onBack = close)
    ConnectedDevicesDialog(hazeState, close)
}

object ConnectedDevicesUi {
    var visible by mutableStateOf(false)
}
