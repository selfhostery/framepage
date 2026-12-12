package io.github.selfhostery.framepage.ui.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.DevicePrefs
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ThemeMode
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** Settings: the account (refreshed from `GET /api/me`), the phone's language and theme, signing out. */
class SettingsViewModel(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val prefs: DevicePrefs,
    private val language: AppLanguage,
) : ViewModel() {
    val theme: StateFlow<ThemeMode> = prefs.theme.stateIn(viewModelScope, SharingStarted.Eagerly, ThemeMode.SYSTEM)

    private val _language = MutableStateFlow(language.chosen())
    /** `en`, `ru`, or null for the phone's language. */
    val chosenLanguage: StateFlow<String?> = _language.asStateFlow()

    private val _signingOut = MutableStateFlow(false)
    val signingOut: StateFlow<Boolean> = _signingOut.asStateFlow()

    /**
     * The account again, each time Settings is opened (the screen calls it; the
     * ViewModel itself is kept while another tab is shown): the role or the
     * administrator's view may have changed since (Administration is for
     * administrators with the view on).
     */
    fun refreshAccount() {
        viewModelScope.launch {
            val server = api.api() ?: return@launch
            val before = session.state.value
            val me = apiCall(network) { server.me() }
            // An answer older than a change made meanwhile (Settings → Library) or than another sign-in is dropped.
            val now = session.state.value
            if (me is ApiResult.Ok && now.generation == before.generation && now.account == before.account && now.account?.id == me.value.id) {
                session.updateAccount(me.value)
            }
        }
    }

    fun setTheme(mode: ThemeMode) {
        viewModelScope.launch { prefs.setTheme(mode) }
    }

    fun setLanguage(tag: String?) {
        _language.value = tag
        language.choose(tag)
    }

    /**
     * Ends the session on the server, then forgets the key. Without a
     * connection the key is forgotten all the same: the person asked to be
     * signed out of this phone, and the session runs out on the server.
     */
    fun signOut() {
        if (_signingOut.value) return
        _signingOut.value = true
        viewModelScope.launch {
            try {
                api.api()?.let { server -> apiCall(network) { server.logout() } }
            } finally {
                // Leaving Settings cancels the request, never the forgetting of the key.
                withContext(NonCancellable) { session.signOut() }
                _signingOut.value = false
            }
        }
    }
}
