package io.github.selfhostery.framepage.ui.home

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.ListCounts
import io.github.selfhostery.framepage.data.api.BookList
import io.github.selfhostery.framepage.data.api.MovieList
import io.github.selfhostery.framepage.data.api.SeriesList
import io.github.selfhostery.framepage.data.api.SeriesLibraryItem
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.series.EpisodeMarks
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** One type's part of Continue watching: its list of Watching, loaded on its own. */
data class HomeBlock<L : ListCounts>(
    val list: L? = null,
    val loading: Boolean = true,
    val failure: ApiFailure? = null,
) {}

data class HomeState(
    /** Null: the type is turned off, its list is never asked for. */
    val movies: HomeBlock<MovieList>? = HomeBlock(),
    val series: HomeBlock<SeriesList>? = HomeBlock(),
    /** The books with the status Reading (a book's Watching). */
    val books: HomeBlock<BookList>? = HomeBlock(),
    /** The manga with the status Reading (the same answer as the books'). */
    val manga: HomeBlock<BookList>? = HomeBlock(),
    /** Whether a Plex account is connected, for the new user's steps; null until known. */
    val plexLinked: Boolean? = null,
    /** The series whose next episode is being marked: their tick waits for the answer. */
    val marking: Set<String> = emptySet(),
    val refreshing: Boolean = false,
) {
    private val blocks: List<HomeBlock<*>> get() = listOfNotNull(movies, series, books, manga)

    /** Every list asked for came: Home can tell a new user from one with nothing in progress. */
    private val loaded: Boolean get() = blocks.all { it.list != null && it.failure == null }

    /** Every list is empty (a type turned off counts as empty): the welcome and the first steps. */
    val newUser: Boolean get() = loaded && blocks.all { (it.list as ListCounts).total == 0 }

    /** A library, but nothing Watching. */
    val nothingStarted: Boolean get() = loaded && !newUser && movies?.list?.items.orEmpty().isEmpty() && series?.list?.items.orEmpty().isEmpty() &&
            books?.list?.items.orEmpty().isEmpty() && manga?.list?.items.orEmpty().isEmpty()

    /** Every list asked for failed, with nothing shown: the whole screen is the error. */
    val failure: ApiFailure? get() = blocks.takeIf { b -> b.isNotEmpty() && b.all { it.failure != null && it.list == null } }?.first()?.failure
}

/**
 * Home: Continue watching, the movies and the series with the status Watching
 * and the books and the manga with Reading,
 * the user's last action first (`sort=activity`). Each type's list loads and
 * shows on its own; only the types in the user's library are asked. It follows
 * changes made elsewhere (a title's page, Search, a tick here).
 */
class HomeViewModel(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    libraryChanges: LibraryChanges,
    private val marks: EpisodeMarks,
    private val messages: Messages,
) : ViewModel() {
    /** Why the last pull to refresh failed, while what was shown stays. */
    private var refreshFailure: ApiFailure? = null

    private val _state = MutableStateFlow(HomeState())
    val state: StateFlow<HomeState> = _state.asStateFlow()
    private var moviesJob: Job? = null
    private var seriesJob: Job? = null
    private var booksJob: Job? = null
    private var mangaJob: Job? = null
    private var plexJob: Job? = null
    private var loadedLanguage: String? = null

    init {
        load()
        // After signing in again, and when the library types change (Settings, the website), Home is loaded anew.
        viewModelScope.launch {
            session.state.map { it.generation to it.account?.libraryTypes }.distinctUntilChanged().drop(1).collect { load() }
        }
        viewModelScope.launch { libraryChanges.changes.collect { load(quiet = true) } }
    }

    fun retry() = load()

    /** Pulled to refresh: what is shown stays while it loads. */
    fun refresh() {
        _state.update { it.copy(refreshing = true) }
        refreshFailure = null
        load(quiet = true)
        val jobs = listOfNotNull(moviesJob, seriesJob, booksJob, mangaJob)
        viewModelScope.launch {
            jobs.forEach { it.join() }
            _state.update { it.copy(refreshing = false) }
            // What was shown stays; a short message says the pull didn't work (an ended session has its own dialog).
            val failure = refreshFailure?.takeUnless { it == ApiFailure.SessionExpired } ?: return@launch
            refreshFailure = null
            val server = session.state.value.server?.let(ServerAddress::display).orEmpty()
            messages.show { res -> res.getString(if (failure == ApiFailure.Offline) R.string.refresh_failed_offline else R.string.refresh_failed, server) }
        }
    }

    /** The titles come in the app's language: Home loaded in another one is loaded again. */
    fun languageMaybeChanged() {
        if (loadedLanguage != null && loadedLanguage != language.current()) load()
    }

    /** [quiet]: what is shown stays as it is while it loads, and a failure keeps it. */
    private fun load(quiet: Boolean = false) {
        val server = api.api() ?: return
        val account = session.state.value.account ?: return
        val lang = language.current()
        loadedLanguage = lang
        moviesJob?.cancel()
        seriesJob?.cancel()
        booksJob?.cancel()
        mangaJob?.cancel()
        _state.update { s ->
            s.copy(
                movies = if (!account.holds("movie")) null else s.movies?.takeIf { quiet } ?: HomeBlock(),
                series = if (!account.holds("series")) null else s.series?.takeIf { quiet } ?: HomeBlock(),
                books = if (!account.holds("book")) null else s.books?.takeIf { quiet } ?: HomeBlock(),
                manga = if (!account.holds("manga")) null else s.manga?.takeIf { quiet } ?: HomeBlock(),
            )
        }
        moviesJob = if (account.holds("movie")) {
            loadBlock(server, { s -> s.movies }, { s, b -> s.copy(movies = b) }) {
                server.movies(status = "watching", category = "all", onServer = "any", sort = "activity", lang = lang)
            }
        } else {
            null
        }
        seriesJob = if (account.holds("series")) {
            loadBlock(server, { s -> s.series }, { s, b -> s.copy(series = b) }) {
                server.seriesList(status = "watching", category = "all", onServer = "any", sort = "activity", lang = lang)
            }
        } else {
            null
        }
        booksJob = if (account.holds("book")) {
            loadBlock(server, { s -> s.books }, { s, b -> s.copy(books = b) }) {
                server.bookList(status = "watching", category = "all", sort = "activity", lang = lang)
            }
        } else {
            null
        }
        mangaJob = if (account.holds("manga")) {
            loadBlock(server, { s -> s.manga }, { s, b -> s.copy(manga = b) }) {
                server.bookList(status = "watching", category = "all", sort = "activity", lang = lang, type = "manga")
            }
        } else {
            null
        }
    }

    private fun <L : ListCounts> loadBlock(
        server: FramepageApi,
        get: (HomeState) -> HomeBlock<L>?,
        set: (HomeState, HomeBlock<L>) -> HomeState,
        fetch: suspend () -> L,
    ): Job = viewModelScope.launch {
        val result = apiCall(network) { fetch() }
        _state.update { s ->
            val block = get(s) ?: HomeBlock<L>()
            val next = when (result) {
                is ApiResult.Ok -> HomeBlock<L>(result.value, loading = false)
                // A quiet reload that failed keeps the list shown.
                is ApiResult.Err -> if (block.list != null && block.failure == null) {
                    refreshFailure = result.failure
                    block.copy(loading = false)
                } else {
                    HomeBlock<L>(null, false, result.failure)
                }
            }
            set(s, next)
        }
        if (_state.value.newUser) checkPlex(server)
    }

    /** A new user's steps offer connecting Plex only while no Plex account is connected. */
    private fun checkPlex(server: FramepageApi) {
        if (plexJob?.isActive == true || _state.value.plexLinked == true) return
        plexJob = viewModelScope.launch {
            val result = apiCall(network) { server.myMedia() }
            // Shown also when it can't be asked, as on the website.
            _state.update { it.copy(plexLinked = (result as? ApiResult.Ok)?.value?.accounts?.isNotEmpty() ?: false) }
        }
    }

    /** The card shows the next episode at once when the server answers; Home then follows the list. */
    fun markNext(item: SeriesLibraryItem) {
        val next = item.progress.upNext ?: return
        if (item.id in _state.value.marking) return
        _state.update { it.copy(marking = it.marking + item.id) }
        marks.markNext(item.id, item.title, next) { result ->
            _state.update { s ->
                val series = s.series
                val list = series?.list
                s.copy(
                    marking = s.marking - item.id,
                    series = if (result != null && list != null) {
                        series.copy(
                            list = list.copy(
                                items = list.items.map { i ->
                                    if (i.id == item.id) i.copy(progress = result.progress, entry = result.entry ?: i.entry) else i
                                },
                            ),
                        )
                    } else {
                        series
                    },
                )
            }
        }
    }
}
