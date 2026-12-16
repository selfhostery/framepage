package io.github.selfhostery.framepage.ui.admin

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.AdminPerson
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.CatalogItem
import io.github.selfhostery.framepage.data.api.RefreshStatus
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.failureText
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** The administrator's catalog: one of its sections, as the website's /catalog, /catalog/people, /catalog/series, /catalog/books and /catalog/manga. */
enum class CatalogSection(val type: String?) { MOVIES("movie"), PEOPLE(null), SERIES("series"), BOOKS("book"), MANGA("manga") }

/** A list of the catalog (titles or people): the rows loaded so far, a page at a time. */
data class CatalogListState<T>(
    val query: String = "",
    /** `all` or one category (titles only). */
    val category: String = "all",
    val rows: List<T>? = null,
    /** Every match, not only the pages loaded. */
    val total: Int? = null,
    /** People only: how many people's pages were loaded, whatever the search. */
    val pagesLoaded: Int? = null,
    val loading: Boolean = true,
    val loadingMore: Boolean = false,
    val failure: ApiFailure? = null,
    /** The title being refreshed from TMDB right now (one at a time, as on the website). */
    val refreshing: String? = null,
) {
    val hasMore: Boolean get() = rows != null && total != null && rows.size < total
}

/**
 * One section of the administrator's catalog with the TMDB refresh above it:
 * the search (after a short pause), the category filter of titles, "Show
 * more", and a title refreshed from TMDB now. Only the server's own data: the
 * lists never ask TMDB.
 */
class CatalogViewModel(
    val section: CatalogSection,
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    private val messages: Messages,
) : ViewModel() {
    private val _titles = MutableStateFlow(CatalogListState<CatalogItem>())
    val titles: StateFlow<CatalogListState<CatalogItem>> = _titles.asStateFlow()

    private val _people = MutableStateFlow(CatalogListState<AdminPerson>())
    val people: StateFlow<CatalogListState<AdminPerson>> = _people.asStateFlow()

    private var job: Job? = null

    /** The TMDB refresh panel. */
    val refresh = RefreshPanelModel(api, session, network, messages, viewModelScope)

    init {
        load(now = true)
        refresh.load()
    }

    private val isPeople get() = section == CatalogSection.PEOPLE

    fun setQuery(query: String) {
        if (isPeople) {
            if (query == _people.value.query) return
            _people.update { it.copy(query = query) }
        } else {
            if (query == _titles.value.query) return
            _titles.update { it.copy(query = query) }
        }
        load()
    }

    fun setCategory(category: String) {
        if (category == _titles.value.category) return
        _titles.update { it.copy(category = category) }
        load(now = true)
    }

    fun retry() = load(now = true)

    private fun load(now: Boolean = false) {
        job?.cancel()
        val server = api.api() ?: return
        val lang = language.current()
        if (isPeople) _people.update { it.copy(loading = true, loadingMore = false) } else _titles.update { it.copy(loading = true, loadingMore = false) }
        job = viewModelScope.launch {
            if (!now) delay(SEARCH_DELAY_MS)
            if (isPeople) {
                val q = _people.value.query.trim().ifEmpty { null }
                when (val r = apiCall(network) { server.adminPeople(q, lang, 0, PAGE_SIZE) }) {
                    is ApiResult.Ok -> _people.update {
                        it.copy(rows = r.value.people, total = r.value.total, pagesLoaded = r.value.pagesLoaded, loading = false, failure = null)
                    }
                    is ApiResult.Err -> _people.update { it.copy(rows = null, total = null, loading = false, failure = r.failure) }
                }
            } else {
                val s = _titles.value
                val q = s.query.trim().ifEmpty { null }
                val category = s.category.takeIf { it != "all" }
                when (val r = apiCall(network) { server.adminCatalog(section.type!!, q, category, lang, 0, PAGE_SIZE) }) {
                    is ApiResult.Ok -> _titles.update { it.copy(rows = r.value.items, total = r.value.total, loading = false, failure = null) }
                    is ApiResult.Err -> _titles.update { it.copy(rows = null, total = null, loading = false, failure = r.failure) }
                }
            }
        }
    }

    fun loadMore() {
        val server = api.api() ?: return
        val lang = language.current()
        if (isPeople) {
            val s = _people.value
            if (!s.hasMore || s.loading || s.loadingMore) return
            _people.update { it.copy(loadingMore = true) }
            job = viewModelScope.launch {
                when (val r = apiCall(network) { server.adminPeople(s.query.trim().ifEmpty { null }, lang, s.rows.orEmpty().size, PAGE_SIZE) }) {
                    is ApiResult.Ok -> _people.update { st ->
                        val known = st.rows.orEmpty().map { it.id }.toSet()
                        st.copy(rows = st.rows.orEmpty() + r.value.people.filter { it.id !in known }, total = r.value.total, loadingMore = false)
                    }
                    is ApiResult.Err -> {
                        _people.update { it.copy(loadingMore = false) }
                        showFailure(r.failure)
                    }
                }
            }
        } else {
            val s = _titles.value
            if (!s.hasMore || s.loading || s.loadingMore) return
            _titles.update { it.copy(loadingMore = true) }
            job = viewModelScope.launch {
                val r = apiCall(network) {
                    server.adminCatalog(section.type!!, s.query.trim().ifEmpty { null }, s.category.takeIf { it != "all" }, lang, s.rows.orEmpty().size, PAGE_SIZE)
                }
                when (r) {
                    is ApiResult.Ok -> _titles.update { st ->
                        val known = st.rows.orEmpty().map { it.id }.toSet()
                        st.copy(rows = st.rows.orEmpty() + r.value.items.filter { it.id !in known }, total = r.value.total, loadingMore = false)
                    }
                    is ApiResult.Err -> {
                        _titles.update { it.copy(loadingMore = false) }
                        showFailure(r.failure)
                    }
                }
            }
        }
    }

    /** Fetches one title from TMDB now; its row is replaced with the answer, and the panel's counts are asked again. */
    fun refreshTitle(id: String) {
        if (_titles.value.refreshing != null) return
        val server = api.api() ?: return
        val lang = language.current()
        _titles.update { it.copy(refreshing = id) }
        viewModelScope.launch {
            when (val r = apiCall(network) { server.refreshTitle(id, lang) }) {
                is ApiResult.Ok -> _titles.update { st -> st.copy(rows = st.rows?.map { if (it.id == r.value.id) r.value else it }, refreshing = null) }
                is ApiResult.Err -> {
                    _titles.update { it.copy(refreshing = null) }
                    showFailure(r.failure)
                }
            }
            refresh.load()
        }
    }

    private fun showFailure(failure: ApiFailure) {
        if (failure == ApiFailure.SessionExpired) return
        val name = session.state.value.server?.let(ServerAddress::display).orEmpty()
        val openLibrary = failure is ApiFailure.Server && failure.code in setOf("openlibrary_unavailable", "openlibrary_rate_limited")
        messages.show { res -> if (openLibrary) res.getString(R.string.error_openlibrary_unavailable_refresh) else failureText(res, failure, name) }
    }

    companion object {
        const val PAGE_SIZE = 50
        private const val SEARCH_DELAY_MS = 250L
    }
}

data class RefreshPanelState(
    val status: RefreshStatus? = null,
    val failure: ApiFailure? = null,
    val running: Boolean = false,
)

/**
 * The TMDB refresh at a glance, above the catalog: what is due, whether a
 * round runs, what the last one did, and "Run now". After "Run now" it is
 * asked again every few seconds for half a minute (a round starts a moment
 * after the answer), then only while a round runs.
 */
class RefreshPanelModel(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val messages: Messages,
    private val scope: kotlinx.coroutines.CoroutineScope,
) {
    private val _state = MutableStateFlow(RefreshPanelState())
    val state: StateFlow<RefreshPanelState> = _state.asStateFlow()
    private var poll: Job? = null
    private var pollUntil = 0L

    fun load() {
        val server = api.api() ?: return
        scope.launch {
            when (val r = apiCall(network) { server.refreshStatus() }) {
                is ApiResult.Ok -> {
                    _state.update { it.copy(status = r.value, failure = null) }
                    if (r.value.running) startPolling()
                }
                is ApiResult.Err -> _state.update { it.copy(failure = r.failure) }
            }
        }
    }

    fun run() {
        val s = _state.value
        val status = s.status ?: return
        if (s.running || status.running) return
        val server = api.api() ?: return
        // As on the website: what the panel showed when "Run now" was pressed.
        val wasRunning = status.running
        _state.update { it.copy(running = true) }
        scope.launch {
            val r = apiCall(network) { server.runRefresh() }
            _state.update { it.copy(running = false) }
            when (r) {
                is ApiResult.Ok -> {
                    _state.update { it.copy(status = r.value) }
                    messages.show { res -> res.getString(if (wasRunning) R.string.refresh_already_running else R.string.refresh_started) }
                }
                is ApiResult.Err -> if (r.failure != ApiFailure.SessionExpired) {
                    val name = session.state.value.server?.let(ServerAddress::display).orEmpty()
                    messages.show { res -> failureText(res, r.failure, name) }
                }
            }
            // Also after a network error: the round may have started.
            pollUntil = System.currentTimeMillis() + POLL_AFTER_RUN_MS
            startPolling()
        }
    }

    private fun startPolling() {
        if (poll?.isActive == true) return
        poll = scope.launch {
            while (true) {
                delay(POLL_MS)
                val server = api.api() ?: return@launch
                val r = apiCall(network) { server.refreshStatus() }
                if (r is ApiResult.Ok) _state.update { it.copy(status = r.value, failure = null) }
                val running = (r as? ApiResult.Ok)?.value?.running == true
                if (!running && System.currentTimeMillis() > pollUntil) return@launch
            }
        }
    }

    companion object {
        private const val POLL_MS = 3_000L
        private const val POLL_AFTER_RUN_MS = 30_000L
    }
}
