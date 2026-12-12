package app.daze.night.data.link

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** A device found on the Wi-Fi that is in pairing mode. */
data class NearbyDevice(val id: String, val name: String, val host: String, val port: Int, val kind: String)

/**
 * The Wi-Fi side of the link, wire-compatible with the desktop's: a device in pairing mode registers
 * `_dazetv._tcp` with TXT id / n / k, and every device browses that type to list the others.
 * shortcut: one resolve at a time and no IPv6, enough for a home LAN; revisit if lists look stale.
 */
object LinkDiscovery {
    private const val SERVICE = "_dazetv._tcp."

    private val _nearby = MutableStateFlow<List<NearbyDevice>>(emptyList())
    val nearby: StateFlow<List<NearbyDevice>> = _nearby.asStateFlow()

    private var nsd: NsdManager? = null
    private var registration: NsdManager.RegistrationListener? = null
    private var discovery: NsdManager.DiscoveryListener? = null
    private val pending = ArrayDeque<NsdServiceInfo>()
    private var resolving = false

    @Synchronized
    fun start(context: Context, port: Int, id: String, name: String, kind: String) {
        val manager = nsd ?: (context.applicationContext.getSystemService(Context.NSD_SERVICE) as? NsdManager)?.also { nsd = it } ?: return
        if (registration == null) {
            val info = NsdServiceInfo().apply {
                serviceName = name.take(40)
                serviceType = SERVICE
                setPort(port)
                setAttribute("id", id)
                setAttribute("n", name)
                setAttribute("k", kind)
            }
            val listener = object : NsdManager.RegistrationListener {
                override fun onServiceRegistered(info: NsdServiceInfo) = Unit
                override fun onRegistrationFailed(info: NsdServiceInfo, code: Int) { registration = null }
                override fun onServiceUnregistered(info: NsdServiceInfo) = Unit
                override fun onUnregistrationFailed(info: NsdServiceInfo, code: Int) = Unit
            }
            registration = listener
            runCatching { manager.registerService(info, NsdManager.PROTOCOL_DNS_SD, listener) }.onFailure { registration = null }
        }
        if (discovery == null) {
            val listener = object : NsdManager.DiscoveryListener {
                override fun onDiscoveryStarted(type: String) = Unit
                override fun onStartDiscoveryFailed(type: String, code: Int) { discovery = null }
                override fun onStopDiscoveryFailed(type: String, code: Int) = Unit
                override fun onDiscoveryStopped(type: String) = Unit
                override fun onServiceFound(info: NsdServiceInfo) = enqueue(info)
                override fun onServiceLost(info: NsdServiceInfo) {
                    _nearby.value = _nearby.value.filterNot { it.name == info.serviceName }
                }
            }
            discovery = listener
            runCatching { manager.discoverServices(SERVICE, NsdManager.PROTOCOL_DNS_SD, listener) }.onFailure { discovery = null }
        }
    }

    @Synchronized
    fun stop() {
        val manager = nsd ?: return
        registration?.let { runCatching { manager.unregisterService(it) } }
        discovery?.let { runCatching { manager.stopServiceDiscovery(it) } }
        registration = null
        discovery = null
        pending.clear()
        resolving = false
        _nearby.value = emptyList()
    }

    @Synchronized
    private fun enqueue(info: NsdServiceInfo) {
        pending.add(info)
        next()
    }

    @Synchronized
    private fun next() {
        if (resolving) return
        val manager = nsd ?: return
        val info = pending.removeFirstOrNull() ?: return
        resolving = true
        @Suppress("DEPRECATION")
        runCatching {
            manager.resolveService(info, object : NsdManager.ResolveListener {
                override fun onResolveFailed(info: NsdServiceInfo, code: Int) = done()
                override fun onServiceResolved(info: NsdServiceInfo) {
                    val attrs = info.attributes
                    fun attr(key: String) = attrs[key]?.toString(Charsets.UTF_8)
                    val id = attr("id")
                    val host = info.host?.hostAddress
                    if (id != null && host != null && id != LinkHub.me) {
                        val device = NearbyDevice(id, attr("n") ?: info.serviceName, host, info.port, attr("k") ?: "tv")
                        _nearby.value = _nearby.value.filterNot { it.id == id } + device
                    }
                    done()
                }
            })
        }.onFailure { done() }
    }

    @Synchronized
    private fun done() {
        resolving = false
        next()
    }
}
