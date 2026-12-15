package io.github.selfhostery.framepage.ui.shell

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.DevicePrefs
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.FramepageApi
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
data class LibraryCounts(val movies: Int? = null, val series: Int? = null, val books: Int? = null, val manga: Int? = null) {
    fun of(section: LibrarySection): Int? = when (section) {
        LibrarySection.MOVIES -> movies
        LibrarySection.SERIES -> series
        LibrarySection.BOOKS -> books
        LibrarySection.MANGA -> manga
    }
}

/** The sizes of the catalog beside the administrator's Catalog items; null until known. */
data class CatalogCounts(val movies: Int? = null, val people: Int? = null, val series: Int? = null, val books: Int? = null, val manga: Int? = null)

/** The menu and the library section: which one is open, and the counts beside them; the account kept up to date. */
class ShellViewModel(
    private val api: ApiClient,
    private val network: NetworkMonitor,
    private val prefs: DevicePrefs,
    private val session: SessionRepository,
) : ViewModel() {
    private val _counts = MutableStateFlow(LibraryCounts())
    val counts: StateFlow<LibraryCounts> = _counts.asStateFlow()

    private val _catalog = MutableStateFlow(CatalogCounts())
    val catalog: StateFlow<CatalogCounts> = _catalog.asStateFlow()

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
        if (account.adminView) refreshCatalogCounts(server)
        viewModelScope.launch {
            val movies = async { if (account.holds("movie")) apiCall(network) { server.libraryTotal("movie").total } else null }
            val series = async { if (account.holds("series")) apiCall(network) { server.libraryTotal("series").total } else null }
            val books = async { if (account.holds("book")) apiCall(network) { server.libraryTotal("book").total } else null }
            val manga = async { if (account.holds("manga")) apiCall(network) { server.libraryTotal("manga").total } else null }
            val m = movies.await()
            val s = series.await()
            val b = books.await()
            val g = manga.await()
            _counts.value = LibraryCounts(
                movies = (m as? ApiResult.Ok)?.value ?: _counts.value.movies,
                series = (s as? ApiResult.Ok)?.value ?: _counts.value.series,
                books = (b as? ApiResult.Ok)?.value ?: _counts.value.books,
                manga = (g as? ApiResult.Ok)?.value ?: _counts.value.manga,
            )
        }
    }

    /**
     * The catalog's sizes for the Administration group, asked with the menu's
     * counts; only with the administrator's view on (a user's menu has no such
     * group, and the server would refuse). A failure keeps the old ones.
     */
    private fun refreshCatalogCounts(server: FramepageApi) {
        viewModelScope.launch {
            val movies = async { apiCall(network) { server.adminCatalogTotal("movie").total } }
            val series = async { apiCall(network) { server.adminCatalogTotal("series").total } }
            val books = async { apiCall(network) { server.adminCatalogTotal("book").total } }
            val manga = async { apiCall(network) { server.adminCatalogTotal("manga").total } }
            val people = async { apiCall(network) { server.adminPeopleTotal().total } }
            val m = movies.await()
            val s = series.await()
            val b = books.await()
            val g = manga.await()
            val p = people.await()
            _catalog.value = CatalogCounts(
                movies = (m as? ApiResult.Ok)?.value ?: _catalog.value.movies,
                people = (p as? ApiResult.Ok)?.value ?: _catalog.value.people,
                series = (s as? ApiResult.Ok)?.value ?: _catalog.value.series,
                books = (b as? ApiResult.Ok)?.value ?: _catalog.value.books,
                manga = (g as? ApiResult.Ok)?.value ?: _catalog.value.manga,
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
