package app.daze.night.data

import android.content.Context
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/**
 * Artists followed on this device alone, for someone with no YouTube account.
 * A signed-in listener's follows are the account's own subscriptions instead.
 */
object LocalFollows {
    private const val PREFS = "daze_local_follows"
    private const val KEY = "ids"
    private var appContext: Context? = null
    private val _ids = MutableStateFlow<Set<String>>(emptySet())
    val ids: StateFlow<Set<String>> = _ids

    fun init(context: Context) {
        appContext = context.applicationContext
        _ids.value = prefs()?.getStringSet(KEY, emptySet()).orEmpty().toSet()
    }

    fun toggle(browseId: String) {
        val next = if (browseId in _ids.value) _ids.value - browseId else _ids.value + browseId
        _ids.value = next
        prefs()?.edit()?.putStringSet(KEY, next)?.apply()
    }

    private fun prefs() = appContext?.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
}
