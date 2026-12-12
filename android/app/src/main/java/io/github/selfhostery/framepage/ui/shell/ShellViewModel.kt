package io.github.selfhostery.framepage.ui.shell

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.DevicePrefs
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/** The sizes of the user's library sections, next to the sections in the menu; null until known. */
data class LibraryCounts(val movies: Int? = null, val series: Int? = null)

/** The menu and the library section: which one is open, and the counts beside them; the account kept up to date. */
class ShellViewModel(
    private val api: ApiClient,
    private val network: NetworkMonitor,
    private val prefs: DevicePrefs,
    private val session: SessionRepository,
) : ViewModel() {
    private val _counts = MutableStateFlow(LibraryCounts())
    val counts: StateFlow<LibraryCounts> = _counts.asStateFlow()

    val section: StateFlow<LibrarySection> =
        prefs.librarySection.stateIn(viewModelScope, SharingStarted.Eagerly, LibrarySection.MOVIES)

    fun chooseSection(section: LibrarySection) {
        viewModelScope.launch { prefs.setLibrarySection(section) }
    }

    /**
     * Asked whenever the menu opens, so the numbers follow the lists; only of
     * the types in the user's library (the server refuses the others' lists). A
     * failure keeps the old ones.
     */
    fun refreshCounts() {
        val server = api.api() ?: return
        val account = session.state.value.account ?: return
        viewModelScope.launch {
            val movies = async { if (account.holds("movie")) apiCall(network) { server.libraryTotal("movie").total } else null }
            val series = async { if (account.holds("series")) apiCall(network) { server.libraryTotal("series").total } else null }
            val m = movies.await()
            val s = series.await()
            _counts.value = LibraryCounts(
                movies = (m as? ApiResult.Ok)?.value ?: _counts.value.movies,
                series = (s as? ApiResult.Ok)?.value ?: _counts.value.series,
            )
        }
    }

    /**
     * The account again (`GET /api/me`) whenever the app comes to the front:
     * the library types (or the role) may have changed on the website. A
     * failure keeps what the phone has.
     */
    fun refreshAccount() {
        val server = api.api() ?: return
        val before = session.state.value
        viewModelScope.launch {
            val me = apiCall(network) { server.me() }
            // An answer that comes after another sign-in belongs to the session before it; and when the account
            // changed on the phone meanwhile (Settings → Library), the answer may be older than that change.
            val now = session.state.value
            if (me is ApiResult.Ok && now.generation == before.generation && now.account == before.account && now.account?.id == me.value.id && now.account != me.value) {
                session.updateAccount(me.value)
            }
        }
    }
}
