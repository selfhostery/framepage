package io.github.selfhostery.framepage.ui.library

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.ListChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.MovieList
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** The filters of My list, as the API names them (`GET /api/list`). */
data class MovieFilters(
    val status: String = "all",
    val kind: String = "all",
    val server: String = "any",
    val sort: String = "added",
)

data class MoviesState(
    val filters: MovieFilters = MovieFilters(),
    val list: MovieList? = null,
    /** The first load (nothing to show yet) or a change of filters. */
    val loading: Boolean = true,
    /** "Pull to refresh": the list stays while it reloads. */
    val refreshing: Boolean = false,
    /** The last load failed: the screen shows the error instead of the list. */
    val failure: ApiFailure? = null,
    /** A pull to refresh failed: the list shown stays, and a short message says why (once). */
    val refreshFailure: ApiFailure? = null,
)

/** Library → Movies: the user's movies with the web app's filters and sorting. */
class MoviesViewModel(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    listChanges: ListChanges,
) : ViewModel() {
    private val _state = MutableStateFlow(MoviesState())
    val state: StateFlow<MoviesState> = _state.asStateFlow()
    private var job: Job? = null

    init {
        load()
        // After signing in again (the session had ended) the list is loaded anew.
        viewModelScope.launch {
            session.state.map { it.generation }.distinctUntilChanged().drop(1).collect { load() }
        }
        // A movie added, changed or removed on its page or in Search: the list follows.
        viewModelScope.launch { listChanges.changes.collect { load() } }
    }

    fun setStatus(status: String) = setFilters(_state.value.filters.copy(status = status))

    /** Choosing a kind starts from every status, as in the web app. */
    fun setKind(kind: String) = setFilters(_state.value.filters.copy(kind = kind, status = "all"))

    fun setServer(server: String) = setFilters(_state.value.filters.copy(server = server))

    fun setSort(sort: String) = setFilters(_state.value.filters.copy(sort = sort))

    fun showAll() = setFilters(MovieFilters(sort = _state.value.filters.sort))

    private fun setFilters(filters: MovieFilters) {
        if (filters == _state.value.filters) return
        _state.update { it.copy(filters = filters) }
        load()
    }

    /** A pull while the filters' list is still loading just waits for that load. */
    fun refresh() {
        if (!_state.value.loading) load(pull = true)
    }

    fun retry() = load()

    fun refreshFailureShown() = _state.update { it.copy(refreshFailure = null) }

    /** The titles come in the app's language: a list loaded in another one is loaded again. */
    fun languageMaybeChanged() {
        if (loadedLanguage != null && loadedLanguage != language.current()) load()
    }

    private var loadedLanguage: String? = null

    private fun load(pull: Boolean = false) {
        val server = api.api() ?: return
        val f = _state.value.filters
        val lang = language.current()
        loadedLanguage = lang
        job?.cancel()
        _state.update { if (pull) it.copy(refreshing = true) else it.copy(loading = true) }
        job = viewModelScope.launch {
            val result = apiCall(network) {
                server.movies(status = f.status, kind = f.kind, onServer = f.server, sort = f.sort, lang = lang)
            }
            _state.update {
                when (result) {
                    is ApiResult.Ok -> it.copy(list = result.value, loading = false, refreshing = false, failure = null)
                    is ApiResult.Err ->
                        if (pull && it.list != null && it.failure == null) {
                            // An ended session has its own dialog; the list stays under it.
                            val message = result.failure.takeUnless { f -> f == ApiFailure.SessionExpired }
                            it.copy(refreshing = false, refreshFailure = message)
                        } else {
                            it.copy(loading = false, refreshing = false, failure = result.failure)
                        }
                }
            }
        }
    }
}
