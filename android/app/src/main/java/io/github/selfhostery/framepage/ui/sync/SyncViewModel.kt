package io.github.selfhostery.framepage.ui.sync

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.SuggestionAnswers
import io.github.selfhostery.framepage.data.api.SuggestionRef
import io.github.selfhostery.framepage.data.api.SuggestionRow
import io.github.selfhostery.framepage.data.api.SuggestionsApplied
import io.github.selfhostery.framepage.data.api.SuggestionsPage
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.bell.BellModel
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.failureText
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** The groups of the sync screen, in its order. */
val SUGGESTION_GROUPS = listOf("add", "status", "episodes", "rating")

/** The filters of the sync screen; null: all. A library belongs to [server]. */
data class SyncFilters(
    val type: String? = null,
    val server: Long? = null,
    val library: String? = null,
    val q: String = "",
) {
    val any: Boolean get() = type != null || server != null || q.isNotBlank()
}

/** A ticked row: the version the user saw, its group, and its title's name (to name what wasn't applied). */
data class Picked(val version: Int, val group: String, val title: String)

/** The rows an answer couldn't apply: named above the list and marked in it. */
data class Stale(val ids: Set<Long>, val names: List<String>)

/** A server and its libraries of the library types, for the filters. */
data class ServerChoice(val id: Long, val name: String, val libraries: List<LibraryChoice>)

data class LibraryChoice(val key: String, val title: String)

data class SyncState(
    val filters: SyncFilters = SyncFilters(),
    /** The first page's head: the moment, the first connection, the counts. */
    val head: SuggestionsPage? = null,
    val rows: List<SuggestionRow> = emptyList(),
    /** Every page of what matches is here: the group ticks and Select all act on all of it. */
    val complete: Boolean = false,
    val loading: Boolean = true,
    /** The list couldn't be read: the screen says why, with "Try again". */
    val failure: ApiFailure? = null,
    /** A next page failed: the rows read stay, with "Try again" under them. */
    val pageFailure: ApiFailure? = null,
    val picked: Map<Long, Picked> = emptyMap(),
    val stale: Stale? = null,
    val servers: List<ServerChoice> = emptyList(),
    /** An answer is on its way: its rows are already gone from the list. */
    val answering: Boolean = false,
    val confirmDeclineAll: Boolean = false,
) {
    val first: Boolean get() = head?.first == true
    val reading: Boolean get() = head?.reading == true
    val total: Int get() = head?.total ?: 0
    val empty: Boolean get() = head != null && !reading && total == 0
    val listed: Boolean get() = head != null && !reading && total > 0

    /** Ticked rows the filters hide now: Clear all takes them away too, so they are counted. */
    val hidden: Int get() = if (!complete) 0 else rows.map { it.id }.toSet().let { shown -> picked.keys.count { it !in shown } }
}

/**
 * The sync screen (docs/media-servers.md, "Screens"): what Plex would change
 * in the list, one row per suggestion in groups, with filters and a tick on
 * every row (none ticked at first). Sync accepts the ticked rows (on the first
 * connection it declines the others too); Decline declines the ticked rows,
 * Decline all every row. The list is read as of the moment the screen opened
 * (`asOf`), from the server's database only. An answer takes its rows away at
 * once; when the server refuses, they come back with a message.
 */
class SyncViewModel(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    private val messages: Messages,
    private val libraryChanges: LibraryChanges,
    private val bell: BellModel,
) : ViewModel() {
    private val _state = MutableStateFlow(SyncState())
    val state: StateFlow<SyncState> = _state.asStateFlow()
    private var job: Job? = null

    /** The next change of the list is this screen's own answer (it reads the list again by itself). */
    private var ownChange = false

    /** The moment the list is read as of: kept for other filters, a new one after an answer. */
    private var asOf: String? = null

    init {
        load()
        loadServers()
        // A change of the list made elsewhere (a suggestion answered on a title's page opened from a row): read again.
        viewModelScope.launch {
            libraryChanges.changes.collect { if (!_state.value.answering && !ownChange) reread() else ownChange = false }
        }
        // After signing in again (the session had ended) the list is read anew.
        viewModelScope.launch {
            session.state.map { it.generation }.distinctUntilChanged().drop(1).collect { reread() }
        }
    }

    fun retry() {
        if (_state.value.servers.isEmpty()) loadServers()
        load()
    }

    /** The search waits for a pause in the typing. */
    fun setQuery(q: String) = setFilters(_state.value.filters.copy(q = q), wait = SEARCH_DELAY_MS)

    fun setType(type: String?) = setFilters(_state.value.filters.copy(type = type))

    /** A server; its library filter goes. */
    fun setServer(server: Long?) = setFilters(_state.value.filters.copy(server = server, library = null))

    fun setLibrary(server: Long?, library: String?) =
        setFilters(_state.value.filters.copy(server = server ?: _state.value.filters.server, library = library))

    private fun setFilters(filters: SyncFilters, wait: Long = 0) {
        if (filters == _state.value.filters) return
        _state.update { it.copy(filters = filters) }
        load(wait)
    }

    /** Reads every page of what matches the filters, as of [asOf]. */
    private fun load(wait: Long = 0) {
        val server = api.api() ?: return
        val f = _state.value.filters
        val lang = language.current()
        job?.cancel()
        _state.update { it.copy(loading = true, failure = null, pageFailure = null) }
        job = viewModelScope.launch {
            if (wait > 0) delay(wait)
            val rows = mutableListOf<SuggestionRow>()
            var offset = 0
            var head: SuggestionsPage? = null
            while (true) {
                val result = apiCall(network) {
                    server.suggestions(f.type, f.server, f.library?.takeIf { f.server != null }, f.q.trim().ifEmpty { null }, asOf, offset, lang)
                }
                when (result) {
                    is ApiResult.Err -> {
                        _state.update {
                            // The rows of other filters are not shown under the error.
                            if (head == null) it.copy(loading = false, failure = result.failure, rows = emptyList(), complete = false)
                            else it.copy(loading = false, pageFailure = result.failure)
                        }
                        return@launch
                    }
                    is ApiResult.Ok -> {
                        val page = result.value
                        if (head == null) {
                            head = page
                            // Not while Plex is still read: the suggestions come after.
                            if (asOf == null && !page.reading) asOf = page.asOf
                        }
                        rows += page.items
                        val done = page.next == null
                        _state.update { it.copy(head = head, rows = rows.toList(), complete = done, loading = !done, failure = null) }
                        offset = page.next ?: return@launch
                    }
                }
            }
        }
    }

    /** The servers and their libraries for the filters: not a library of a type the library does not hold. */
    private fun loadServers() {
        val server = api.api() ?: return
        viewModelScope.launch {
            val result = apiCall(network) { server.myMedia() }
            if (result !is ApiResult.Ok) return@launch
            val account = session.state.value.account
            val seen = LinkedHashMap<Long, ServerChoice>()
            for (a in result.value.accounts) {
                for (s in a.servers) {
                    if (s.id in seen) continue
                    val libraries = s.libraries.filter { account?.holds(it.titleType) != false }.map { LibraryChoice(it.key, it.title) }
                    seen[s.id] = ServerChoice(s.id, s.name, libraries)
                }
            }
            _state.update { it.copy(servers = seen.values.toList()) }
        }
    }

    fun toggle(row: SuggestionRow) = setPicked(listOf(row), row.id !in _state.value.picked)

    /** A group's tick: all its rows on, or (when they all are) off. */
    fun toggleGroup(group: String) {
        val rows = _state.value.rows.filter { it.group == group }
        setPicked(rows, rows.any { it.id !in _state.value.picked })
    }

    fun selectAll() = setPicked(_state.value.rows, true)

    fun clearAll() = _state.update { it.copy(picked = emptyMap()) }

    private fun setPicked(rows: List<SuggestionRow>, on: Boolean) = _state.update { s ->
        val next = s.picked.toMutableMap()
        for (r in rows) if (on) next[r.id] = Picked(r.version, r.group, r.title.title) else next.remove(r.id)
        s.copy(picked = next)
    }

    fun dismissStale() = _state.update { it.copy(stale = null) }

    fun askDeclineAll() = _state.update { it.copy(confirmDeclineAll = true) }

    fun cancelDeclineAll() = _state.update { it.copy(confirmDeclineAll = false) }

    /** The ticked rows, the library changes before the ratings: a rating may need its title in the library. */
    private fun refs(): List<SuggestionRef> =
        _state.value.picked.entries.sortedBy { if (it.value.group == "rating") 1 else 0 }.map { SuggestionRef(it.key, it.value.version) }

    /** Accepts the ticked rows; on the first connection the others are declined. */
    fun sync() {
        val s = _state.value
        if (s.picked.isEmpty() && !s.first) return
        val first = s.first
        val asOf = s.head?.asOf
        // On the first connection the last request declines the rest too.
        answer(
            batches(refs()) { part, last ->
                if (first && last) SuggestionAnswers(accept = part.ifEmpty { null }, declineRest = true, asOf = asOf) else SuggestionAnswers(accept = part)
            },
            gone = { if (first) true else it.id in s.picked },
        ) { r, res ->
            val parts = listOfNotNull(
                r.added.takeIf { it > 0 }?.let { res.getString(R.string.sync_done_added, it) },
                r.changed.takeIf { it > 0 }?.let { res.getString(R.string.sync_done_changed, it) },
                r.rated.takeIf { it > 0 }?.let { res.getString(R.string.sync_done_rated, it) },
                r.declined.takeIf { it > 0 }?.let { res.getString(R.string.sync_done_declined, it) },
            )
            if (parts.isEmpty()) res.getString(R.string.sync_done_nothing) else res.getString(R.string.sync_done, parts.joinToString(", "))
        }
    }

    /** Declines the ticked rows. */
    fun decline() {
        val s = _state.value
        if (s.picked.isEmpty()) return
        answer(batches(refs()) { part, _ -> SuggestionAnswers(decline = part) }, gone = { it.id in s.picked }) { r, res ->
            res.getQuantityString(R.plurals.sync_declined, r.declined, r.declined)
        }
    }

    /** Declines every row of the list read as of its moment. */
    fun declineAll() {
        val s = _state.value
        _state.update { it.copy(confirmDeclineAll = false) }
        val at = s.head?.asOf ?: return
        answer(listOf(SuggestionAnswers(declineRest = true, asOf = at)), gone = { true }, clearsStale = true) { _, res ->
            res.getString(R.string.sync_all_declined)
        }
    }

    /** The answers in requests the server takes (at most [MAX_ANSWERS] each), in their order; one when there are none. */
    private fun batches(refs: List<SuggestionRef>, make: (List<SuggestionRef>, Boolean) -> SuggestionAnswers): List<SuggestionAnswers> {
        val parts = refs.chunked(MAX_ANSWERS).ifEmpty { listOf(emptyList()) }
        return parts.mapIndexed { i, part -> make(part, i == parts.lastIndex) }
    }

    /**
     * Sends [answers], one request after another: the rows they take away
     * ([gone]) go at once and the ticks with them; when the server refuses the
     * first request, they come back with the reason (after a later one, the
     * list is read again: some were applied). After the answer the list is
     * read again, as of now, with nothing ticked; what wasn't applied is named
     * and marked.
     */
    private fun answer(
        answers: List<SuggestionAnswers>,
        gone: (SuggestionRow) -> Boolean,
        clearsStale: Boolean = false,
        done: (SuggestionsApplied, android.content.res.Resources) -> String,
    ) {
        val server = api.api() ?: return
        val before = _state.value
        if (before.answering) return
        val names = before.picked.mapValues { it.value.title }
        job?.cancel()
        _state.update { s -> s.copy(rows = s.rows.filterNot(gone), picked = emptyMap(), answering = true, loading = false, pageFailure = null) }
        viewModelScope.launch {
            var total = SuggestionsApplied()
            var failure: ApiFailure? = null
            // A later request failed after the first ones were applied.
            var partly = false
            for ((i, batch) in answers.withIndex()) {
                when (val result = apiCall(network) { server.applySuggestions(batch) }) {
                    is ApiResult.Err -> {
                        failure = result.failure
                        partly = i > 0
                    }
                    is ApiResult.Ok -> {
                        val r = result.value
                        total = SuggestionsApplied(
                            total.added + r.added, total.changed + r.changed, total.rated + r.rated, total.declined + r.declined, total.skipped + r.skipped,
                        )
                    }
                }
                if (failure != null) break
            }
            when (failure) {
                null -> {
                    val r = total
                    val skipped = r.skipped
                    messages.show { res ->
                        val text = done(r, res)
                        if (skipped.isEmpty()) text else text + " " + res.getQuantityString(R.plurals.sync_skipped, skipped.size, skipped.size)
                    }
                    val stale = if (clearsStale || skipped.isEmpty()) {
                        null
                    } else {
                        val ids = skipped.map { it.id }.toSet()
                        Stale(ids, ids.mapNotNull { names[it] }.distinct())
                    }
                    _state.update { it.copy(answering = false, stale = stale) }
                    // The lists and the pages underneath follow what was accepted; the bell its count.
                    if (r.added + r.changed + r.rated > 0) {
                        ownChange = true
                        libraryChanges.changedOnServer()
                    } else {
                        bell.refresh()
                    }
                    reread()
                }
                else -> {
                    val refused: ApiFailure = failure
                    if (!partly) {
                        _state.update { it.copy(rows = before.rows, picked = before.picked, answering = false, complete = before.complete) }
                    } else {
                        // Some requests were applied: the list, the screens underneath and the bell follow.
                        _state.update { it.copy(answering = false) }
                        ownChange = true
                        libraryChanges.changedOnServer()
                        reread()
                    }
                    if (refused != ApiFailure.SessionExpired) {
                        val name = session.state.value.server?.let(ServerAddress::display).orEmpty()
                        messages.show { res -> failureText(res, refused, name) }
                    }
                }
            }
        }
    }

    /** A new list, as of now, with nothing ticked. */
    private fun reread() {
        asOf = null
        _state.update { it.copy(picked = emptyMap()) }
        load()
    }

    private companion object {
        const val SEARCH_DELAY_MS = 300L

        /** The most answers the server takes in one request (api/openapi.yaml). */
        const val MAX_ANSWERS = 5000
    }
}
