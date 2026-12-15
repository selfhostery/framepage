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
import io.github.selfhostery.framepage.data.api.BookSearch
import io.github.selfhostery.framepage.data.api.MangaSearch
import io.github.selfhostery.framepage.data.api.SearchItem
import io.github.selfhostery.framepage.data.api.SearchSection
import io.github.selfhostery.framepage.data.api.SearchSections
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
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class SearchState(
    val query: String = "",
    /** `all`, `movie`, `series`, `book`, `manga` or `person`, as the API names them. */
    val type: String = "all",
    /** The ranked answer for the query shown (`GET /api/search/sections`); null before it came. */
    val main: SearchSections? = null,
    /** The books search's answer for the same query (All, Books, People); null before it came or when not asked. */
    val books: BookSearch? = null,
    val mainPending: Boolean = false,
    val booksPending: Boolean = false,
    /** AniList's manga search's answer for the same query (All, Manga, People); null before it came or when not asked. */
    val manga: MangaSearch? = null,
    val mangaPending: Boolean = false,
    /** The search couldn't be made: the screen shows the error with "Try again". */
    val failure: ApiFailure? = null,
    /** The books search failed (not Open Library's state: the request itself). */
    val booksFailed: Boolean = false,
    /** The manga search failed (not AniList's state: the request itself). */
    val mangaFailed: Boolean = false,
    /** The titles being added right now. */
    val adding: Set<String> = emptySet(),
) {
    /** What the list shows: the main answer with the books and the manga merged in (see [mergeLate]). */
    val view: SearchSections? get() = main?.let { mergeLate(it, books, manga, type) }

    /** TMDB, Open Library or AniList couldn't be searched: what was found stays, with a note. */
    val partial: Boolean get() = main?.tmdb == "failed" || booksFailed || books?.openLibrary == "failed" ||
        mangaFailed || manga?.anilist == "failed"

    /** Open Library asked to slow down: its own note. */
    val openLibraryBusy: Boolean get() = books?.openLibrary == "busy"

    /** AniList asked to slow down: its own note. */
    val anilistBusy: Boolean get() = manga?.anilist == "busy"

    /** The server has no TMDB key: TMDB isn't searched. */
    val noKey: Boolean get() = main?.tmdb == "no_key"
}

/** How many results a section of All shows (the server sends no more). */
const val SECTION_LIMIT = 4

/** Whether the books search goes with a search of the type. */
fun withBooks(type: String) = type == "all" || type == "book" || type == "person"

/** Whether the manga search goes with a search of the type. */
fun withManga(type: String) = type == "all" || type == "manga" || type == "person"

/**
 * The main answer with the late searches merged in: the books search's books
 * fill the books section, the manga search's manga the manga section, the
 * authors and the makers the people section, each added after what is already
 * there, so nothing shown moves; a section that wasn't there goes last. On All
 * a section keeps [SECTION_LIMIT] results and then has more. Nothing is shown
 * twice (by id).
 */
fun mergeLate(main: SearchSections, books: BookSearch?, manga: MangaSearch?, type: String): SearchSections {
    if ((books == null || !withBooks(type)) && (manga == null || !withManga(type))) return main
    val sections = main.sections.toMutableList()
    val shown = (listOfNotNull(main.top) + sections.flatMap { it.items }).map { it.id }.toMutableSet()
    fun add(sectionType: String, more: List<SearchItem>) {
        if (type != "all" && type != sectionType) return
        val fresh = more.filter { shown.add(it.id) }
        val at = sections.indexOfFirst { it.type == sectionType }
        if (at < 0 && fresh.isEmpty()) return
        val old = if (at < 0) SearchSection(sectionType, emptyList()) else sections[at]
        var items = old.items + fresh
        var hasMore = old.more
        if (type == "all" && items.size > SECTION_LIMIT) {
            items = items.take(SECTION_LIMIT)
            hasMore = true
        }
        val merged = SearchSection(sectionType, items, hasMore)
        if (at < 0) sections += merged else sections[at] = merged
    }
    if (books != null && withBooks(type)) {
        add("book", books.books)
        add("person", books.authors)
    }
    if (manga != null && withManga(type)) {
        add("manga", manga.manga)
        add("person", manga.people)
    }
    return main.copy(sections = sections.filter { it.items.isNotEmpty() })
}

/**
 * Search, as in the web app: the server ranks the catalog and TMDB in one
 * answer, asked after a short pause in the typing; books from Open Library
 * (on All, Books and People) and manga from AniList (on All, Manga and People)
 * after a longer one, once per phrase, added below what is shown. A title
 * found only on TMDB (a book only on Open Library, a manga only on AniList, a
 * person not in the catalog) is imported when it is opened or added.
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
        // A title added, changed or removed on its page shows its new status here too.
        viewModelScope.launch {
            libraryChanges.changes.collect { change ->
                // Titles changed on the server (accepted suggestions of Plex): the results are asked again.
                if (!change.known) return@collect search(now = true)
                _state.update { s ->
                    fun SearchItem.with() = if (id == change.id) copy(entry = change.entry) else this
                    fun List<SearchItem>.with() = map { it.with() }
                    s.copy(
                        main = s.main?.let { m -> m.copy(top = m.top?.with(), sections = m.sections.map { it.copy(items = it.items.with()) }) },
                        books = s.books?.let { b -> b.copy(books = b.books.with()) },
                        manga = s.manga?.let { m -> m.copy(manga = m.manga.with()) },
                    )
                }
            }
        }
    }

    fun setQuery(query: String) {
        if (query == _state.value.query) return
        _state.update { it.copy(query = query) }
        search()
    }

    fun setType(type: String) {
        if (type == _state.value.type) return
        _state.update { it.copy(type = type) }
        search()
    }

    fun retry() = search(now = true)

    private fun search(now: Boolean = false) {
        job?.cancel()
        val q = _state.value.query.trim()
        val type = _state.value.type
        if (q.isEmpty()) {
            _state.update {
                it.copy(
                    main = null, books = null, manga = null, mainPending = false, booksPending = false, mangaPending = false,
                    failure = null, booksFailed = false, mangaFailed = false,
                )
            }
            return
        }
        val server = api.api() ?: return
        val lang = language.current()
        val books = withBooks(type)
        val manga = withManga(type)
        // Rows of another phrase or tab never stay on screen: what is shown is what this one found.
        _state.update {
            it.copy(
                main = null, books = null, manga = null, mainPending = true, booksPending = books, mangaPending = manga,
                failure = null, booksFailed = false, mangaFailed = false,
            )
        }
        job = viewModelScope.launch {
            // The server asks TMDB with the catalog: the search waits for a pause in the typing.
            // Open Library and AniList ask for few requests: a longer pause before they are asked.
            if (!now) delay(MAIN_DELAY_MS)
            val booksCall = if (books) {
                async {
                    if (!now) delay(BOOKS_DELAY_MS - MAIN_DELAY_MS)
                    apiCall(network) { server.searchBooks(q, lang) }
                }
            } else {
                null
            }
            val mangaCall = if (manga) {
                async {
                    if (!now) delay(BOOKS_DELAY_MS - MAIN_DELAY_MS)
                    apiCall(network) { server.searchManga(q, lang) }
                }
            } else {
                null
            }
            when (val main = apiCall(network) { server.search(q, type, lang) }) {
                is ApiResult.Ok -> _state.update { it.copy(main = main.value, mainPending = false) }
                is ApiResult.Err -> {
                    booksCall?.cancel()
                    mangaCall?.cancel()
                    _state.update {
                        it.copy(main = null, books = null, manga = null, mainPending = false, booksPending = false, mangaPending = false, failure = main.failure)
                    }
                    return@launch
                }
            }
            // Each late search shows as soon as it comes.
            launch {
                val found = booksCall?.await() ?: return@launch
                _state.update {
                    when (found) {
                        is ApiResult.Ok -> it.copy(books = found.value, booksPending = false)
                        is ApiResult.Err -> it.copy(booksFailed = true, booksPending = false)
                    }
                }
            }
            val found = mangaCall?.await() ?: return@launch
            _state.update {
                when (found) {
                    is ApiResult.Ok -> it.copy(manga = found.value, mangaPending = false)
                    is ApiResult.Err -> it.copy(mangaFailed = true, mangaPending = false)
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
                    messages.show { res -> res.getString(R.string.added, added.title, statusText(res, added.entry.status, book = item.isRead)) }
                }
                is ApiResult.Err -> {
                    val name = session.state.value.server?.let(ServerAddress::display).orEmpty()
                    if (result.failure != ApiFailure.SessionExpired) messages.show { res -> failureText(res, result.failure, name) }
                }
            }
        }
    }

    companion object {
        const val MAIN_DELAY_MS = 250L
        const val BOOKS_DELAY_MS = 700L
    }
}
