package app.daze.night.data.listentogether

import app.daze.night.data.listentogether.ListenTogether.Health
import app.daze.night.data.listentogether.ListenTogether.HealthResolution
import app.daze.night.data.listentogether.ListenTogether.PartyException

internal object ListenTogetherServerHealth {
    fun isEligibleForFallback(error: Throwable): Boolean = when (error) {
        is java.net.UnknownHostException,
        is java.net.ConnectException,
        is java.net.NoRouteToHostException,
        is java.net.PortUnreachableException,
        is java.net.SocketTimeoutException,
        is io.ktor.client.plugins.HttpRequestTimeoutException,
        is io.ktor.client.network.sockets.SocketTimeoutException,
        is io.ktor.client.network.sockets.ConnectTimeoutException -> true
        is PartyException -> (error.statusCode ?: 0) in 500..599
        else -> {
            val cause = error.cause
            if (cause != null && cause !== error && isEligibleForFallback(cause)) true
            else false
        }
    }

    internal fun shouldSkipIdleProbe(
        screenActive: Boolean,
        connectionLive: Boolean,
        inParty: Boolean,
        metered: Boolean?,
    ): Boolean {
        if (!screenActive) return true
        if (connectionLive) return true
        if (!inParty && metered == true) return true
        return false
    }

    internal fun orderedServerCandidates(
        primaryServer: String,
        defaultServer: String,
        renderFallbackServer: String,
    ): List<String> = buildList {
        for (raw in listOf(primaryServer, defaultServer, renderFallbackServer)) {
            val normalized = when (val result = ListenTogetherServerUrl.parseAndNormalizeServerUrl(raw)) {
                is ServerUrlValidationResult.Valid -> result.normalizedUrl
                is ServerUrlValidationResult.Invalid -> ""
            }
            if (normalized.isNotBlank() && normalized !in this) add(normalized)
        }
    }

    suspend fun resolveServerConnection(
        customServer: String,
        defaultServer: String,
        probeCustom: suspend () -> ProbeResult,
        probeDefault: suspend () -> ProbeResult,
        renderFallbackServer: String = "",
        probeRenderFallback: suspend () -> ProbeResult = { ProbeResult(isOnline = false) },
    ): Pair<String, ServerConnectionState> {
        val normCustom = when (val res = ListenTogetherServerUrl.parseAndNormalizeServerUrl(customServer)) {
            is ServerUrlValidationResult.Valid -> res.normalizedUrl
            is ServerUrlValidationResult.Invalid -> ""
        }
        val fallback = when (val result = ListenTogetherServerUrl.parseAndNormalizeServerUrl(renderFallbackServer)) {
            is ServerUrlValidationResult.Valid -> result.normalizedUrl
            is ServerUrlValidationResult.Invalid -> ""
        }
        val default = when (val result = ListenTogetherServerUrl.parseAndNormalizeServerUrl(defaultServer)) {
            is ServerUrlValidationResult.Valid -> result.normalizedUrl
            is ServerUrlValidationResult.Invalid -> ""
        }
        val hasCustom = normCustom.isNotBlank() && normCustom != default
        val candidates = orderedServerCandidates(if (hasCustom) normCustom else default, default, fallback)
        for (candidate in candidates) {
            val result = when {
                hasCustom && candidate == normCustom -> probeCustom()
                candidate == default -> probeDefault()
                else -> probeRenderFallback()
            }
            if (!result.isOnline) continue
            val state = when {
                hasCustom && candidate == normCustom -> ServerConnectionState.CustomOnline(result.latencyMs)
                !hasCustom && candidate == default -> ServerConnectionState.DefaultOnline(result.latencyMs)
                else -> ServerConnectionState.CustomFallback(result.latencyMs)
            }
            return candidate to state
        }
        return (default.ifBlank { candidates.firstOrNull() ?: defaultServer }) to ServerConnectionState.Offline
    }

    suspend fun computeHealthResolution(
        customServer: String,
        defaultServer: String,
        probeCustom: suspend () -> Boolean,
        probeDefault: suspend () -> Boolean,
        renderFallbackServer: String = "",
        probeRenderFallback: suspend () -> Boolean = { false },
    ): HealthResolution {
        val custom = ListenTogether.normalizeServerBase(customServer)
        val fallback = ListenTogether.normalizeServerBase(renderFallbackServer)
        val default = ListenTogether.normalizeServerBase(defaultServer)
        val hasCustom = custom.isNotBlank() && custom != default
        val candidates = orderedServerCandidates(if (hasCustom) custom else default, default, fallback)
        for (candidate in candidates) {
            val online = when {
                hasCustom && candidate == custom -> probeCustom()
                candidate == default -> probeDefault()
                else -> probeRenderFallback()
            }
            if (online) return HealthResolution(
                resolvedServer = candidate,
                health = Health.ONLINE,
                isFallback = candidate != custom && (hasCustom || candidate != default),
            )
        }
        return HealthResolution(
            resolvedServer = default.ifBlank { candidates.firstOrNull() ?: defaultServer },
            health = Health.OFFLINE,
            isFallback = false,
        )
    }
}
