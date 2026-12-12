package io.github.selfhostery.framepage.ui.search

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.AddRequest
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.SearchItem
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.library.statusText
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class SearchState(
    val query: String = "",
    /** `all`, `movie` or `series`, as the API names them. */
    val type: String = "all",
    /** The catalog's answer for the query shown, the library first; null before it came. */
    val catalog: List<SearchItem>? = null,
    /** TMDB's titles that the catalog's answer doesn't have; null before they came. */
    val tmdb: List<SearchItem>? = null,
    val catalogPending: Boolean = false,
    val tmdbPending: Boolean = false,
    /** The catalog couldn't be searched: the screen shows the error with "Try again". */
    val failure: ApiFailure? = null,
    /** TMDB couldn't be searched: the catalog's results stay, with a note. */
    val tmdbFailed: Boolean = false,
    /** The server has no TMDB key: only the catalog is searched. */
    val noKey: Boolean = false,
    /** The titles being added right now. */
    val adding: Set<String> = emptySet(),
)

/**
 * Search, as in the web app: the catalog at once (it never calls TMDB), then
 * TMDB when the typing pauses, its titles below the catalog's so nothing
 * shown moves. A title found only on TMDB is imported when it is opened or
 * added.
 */
class SearchViewModel(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    private val messages: Messages,
    private val libraryChanges: LibraryChanges,
) : ViewModel() {
    private val _state = MutableStateFlow(SearchState())
    val state: StateFlow<SearchState> = _state.asStateFlow()
    private var job: Job? = null

    init {
        // Other tracked types (Settings, the website): a type turned off is never searched for (the choice goes
        // back to all), and the query shown is searched again, as `all` now covers other types.
        viewModelScope.launch {
            session.state.map { it.account?.trackedTypes }.distinctUntilChanged().drop(1).collect {
                val type = _state.value.type
                if (type != allowedType(type)) _state.update { it.copy(type = "all") }
                search(now = true)
            }
        }
        // A title added, changed or removed on its page shows its new status here too.
        viewModelScope.launch {
            libraryChanges.changes.collect { change ->
                // Titles changed on the server (accepted suggestions of Plex): the results are asked again.
                if (!change.known) return@collect search(now = true)
                _state.update { s ->
                    fun List<SearchItem>?.with() = this?.map { if (it.id == change.id) it.copy(entry = change.entry) else it }
                    s.copy(catalog = s.catalog.with(), tmdb = s.tmdb.with())
                }
            }
        }
    }

    fun setQuery(query: String) {
        if (query == _state.value.query) return
        _state.update { it.copy(query = query) }
        search()
    }

    /**
     * [type] when the user may search it: a type turned off is refused by the
     * server, and with one type left there is no choice (`all` searches only
     * the types the user tracks).
     */
    private fun allowedType(type: String): String {
        val account = session.state.value.account ?: return type
        return if (type == "all" || (account.tracks(type) && account.onlyType == null)) type else "all"
    }

    fun setType(type: String) {
        if (allowedType(type) == _state.value.type) return
        _state.update { it.copy(type = allowedType(type)) }
        search()
    }

    fun retry() = search(now = true)

    private fun search(now: Boolean = false) {
        job?.cancel()
        val q = _state.value.query.trim()
        val type = _state.value.type
        if (q.isEmpty()) {
            _state.update { it.copy(catalog = null, tmdb = null, catalogPending = false, tmdbPending = false, failure = null, tmdbFailed = false) }
            return
        }
        val server = api.api() ?: return
        val lang = language.current()
        _state.update { it.copy(catalogPending = true, tmdbPending = true) }
        job = viewModelScope.launch {
            // The catalog follows the typing closely; TMDB is asked only when it pauses.
            if (!now) delay(CATALOG_DELAY_MS)
            val tmdbCall = async {
                if (!now) delay(TMDB_DELAY_MS - CATALOG_DELAY_MS)
                apiCall(network) { server.searchTmdb(q, type, lang) }
            }
            when (val catalog = apiCall(network) { server.search(q, type, lang) }) {
                is ApiResult.Ok -> _state.update {
                    it.copy(catalog = catalog.value.results.filter { r -> type == "all" || r.type == type }, tmdb = null, catalogPending = false, failure = null)
                }
                is ApiResult.Err -> {
                    tmdbCall.cancel()
                    _state.update { it.copy(catalog = null, tmdb = null, catalogPending = false, tmdbPending = false, failure = catalog.failure) }
                    return@launch
                }
            }
            val tmdb = tmdbCall.await()
            _state.update { s ->
                val shown = s.catalog.orEmpty().map { it.id }.toSet()
                when (tmdb) {
                    is ApiResult.Ok -> s.copy(
                        tmdb = tmdb.value.results.filter { (type == "all" || it.type == type) && it.id !in shown },
                        noKey = !tmdb.value.available,
                        tmdbFailed = false,
                        tmdbPending = false,
                    )
                    is ApiResult.Err -> s.copy(tmdb = emptyList(), tmdbFailed = true, noKey = false, tmdbPending = false)
                }
            }
        }
    }

    /** Adds a title with [status]; a title found only on TMDB is imported first (the server does it). */
    fun add(item: SearchItem, status: String) {
        val server = api.api() ?: return
        if (item.id in _state.value.adding) return
        _state.update { it.copy(adding = it.adding + item.id) }
        viewModelScope.launch {
            val result = apiCall(network) { server.addToLibrary(AddRequest(item.id, status), language.current()) }
            _state.update { it.copy(adding = it.adding - item.id) }
            when (result) {
                is ApiResult.Ok -> {
                    val added = result.value
                    libraryChanges.changed(item.id, added.entry)
                    messages.show { res -> res.getString(R.string.added, added.title, statusText(res, added.entry.status)) }
                }
                is ApiResult.Err -> {
                    val name = session.state.value.server?.let(ServerAddress::display).orEmpty()
                    if (result.failure != ApiFailure.SessionExpired) messages.show { res -> failureText(res, result.failure, name) }
                }
            }
        }
    }

    companion object {
        const val CATALOG_DELAY_MS = 120L
        const val TMDB_DELAY_MS = 400L
    }
}
