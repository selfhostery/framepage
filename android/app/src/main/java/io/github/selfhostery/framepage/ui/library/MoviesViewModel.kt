package io.github.selfhostery.framepage.ui.library

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.ListCounts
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

/** The filters of a list, as the API names them (`GET /api/library`). */
data class MovieFilters(
    val status: String = "all",
    val category: String = "all",
    val server: String = "any",
    val sort: String = "added",
)

data class ListState<L : ListCounts>(
    val filters: MovieFilters = MovieFilters(),
    val list: L? = null,
    /** The first load (nothing to show yet) or a change of filters. */
    val loading: Boolean = true,
    /** "Pull to refresh": the list stays while it reloads. */
    val refreshing: Boolean = false,
    /** The last load failed: the screen shows the error instead of the list. */
    val failure: ApiFailure? = null,
    /** A pull to refresh failed: the list shown stays, and a short message says why (once). */
    val refreshFailure: ApiFailure? = null,
)

typealias MoviesState = ListState<MovieList>

/**
 * A list of one type of the Library with the web app's filters and sorting.
 * It follows changes made on other screens (a title's page, Search).
 */
abstract class ListViewModel<L : ListCounts>(
    protected val api: ApiClient,
    protected val session: SessionRepository,
    protected val network: NetworkMonitor,
    protected val language: AppLanguage,
    libraryChanges: LibraryChanges,
) : ViewModel() {
    private val _state = MutableStateFlow(ListState<L>())
    val state: StateFlow<ListState<L>> = _state.asStateFlow()
    private var job: Job? = null

    init {
        // After signing in again (the session had ended) the list is loaded anew.
        viewModelScope.launch {
            session.state.map { it.generation }.distinctUntilChanged().drop(1).collect { load() }
        }
        // A title added, changed or removed on its page or in Search: the list follows, without a spinner.
        viewModelScope.launch { libraryChanges.changes.collect { load(quiet = true) } }
    }

    /** The subclass calls it once its own fields are set. */
    protected fun start() = load()

    /** The categories of the list's type, for its filter. */
    open val categories: List<String> get() = CATEGORIES

    protected abstract suspend fun fetch(server: FramepageApi, f: MovieFilters, lang: String): L

    protected fun updateList(change: (L) -> L) = _state.update { s -> s.copy(list = s.list?.let(change)) }

    fun setStatus(status: String) = setFilters(_state.value.filters.copy(status = status))

    /** Choosing a category starts from every status, as in the web app. */
    fun setCategory(category: String) = setFilters(_state.value.filters.copy(category = category, status = "all"))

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
    private var jobQuiet = false
    private var reloadAfter = false

    /** [pull]: pulled to refresh. [quiet]: the list stays as it is while it loads, and a failure keeps it. */
    protected fun load(pull: Boolean = false, quiet: Boolean = false) {
        val server = api.api() ?: return
        val f = _state.value.filters
        val lang = language.current()
        loadedLanguage = lang
        // A quiet reload never cuts a load of new filters short: it comes after it, as the list may have changed meanwhile.
        if (quiet && job?.isActive == true && !jobQuiet) {
            reloadAfter = true
            return
        }
        job?.cancel()
        jobQuiet = quiet
        reloadAfter = false
        val keep = quiet && _state.value.list != null && _state.value.failure == null
        _state.update { if (pull) it.copy(refreshing = true) else if (keep) it else it.copy(loading = true) }
        job = viewModelScope.launch {
            val result = apiCall(network) { fetch(server, f, lang) }
            _state.update {
                when (result) {
                    is ApiResult.Ok -> it.copy(list = result.value, loading = false, refreshing = false, failure = null)
                    is ApiResult.Err ->
                        if (keep) {
                            it
                        } else if (pull && it.list != null && it.failure == null) {
                            // An ended session has its own dialog; the list stays under it.
                            val message = result.failure.takeUnless { f -> f == ApiFailure.SessionExpired }
                            it.copy(refreshing = false, refreshFailure = message)
                        } else {
                            it.copy(loading = false, refreshing = false, failure = result.failure)
                        }
                }
            }
            if (reloadAfter) {
                // This load is over: the guard above must not take it for one still running.
                job = null
                load(quiet = true)
            }
        }
    }
}

/** Library → Movies: the user's movies. */
class MoviesViewModel(
    api: ApiClient,
    session: SessionRepository,
    network: NetworkMonitor,
    language: AppLanguage,
    libraryChanges: LibraryChanges,
) : ListViewModel<MovieList>(api, session, network, language, libraryChanges) {
    init {
        start()
    }

    override suspend fun fetch(server: FramepageApi, f: MovieFilters, lang: String): MovieList =
        server.movies(status = f.status, category = f.category, onServer = f.server, sort = f.sort, lang = lang)
}
