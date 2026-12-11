package app.daze.night.data

import android.content.Context
import androidx.startup.Initializer
import app.daze.night.data.settings.TvSettings
import app.daze.night.ui.player.CanvasPlaybackLimits
import app.daze.night.ui.tv.DeviceType

class TvStartup : Initializer<Unit> {
    override fun create(context: Context) {
        TvSettings.init(context)
        TvUsbMusic.install()
        if (DeviceType.isTv(context)) CanvasPlaybackLimits.maxFrameRate = 24
    }

    override fun dependencies(): List<Class<out Initializer<*>>> = emptyList()
}
