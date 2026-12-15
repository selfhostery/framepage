package io.github.selfhostery.framepage.ui.title

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibraryChange
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.AddRequest
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.LibraryEntryRestore
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.Suggestion
import io.github.selfhostery.framepage.data.api.SuggestionAnswers
import io.github.selfhostery.framepage.data.api.SuggestionRef
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.Message
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.library.isReadType
import io.github.selfhostery.framepage.ui.library.statusText
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import io.github.selfhostery.framepage.data.api.TitleCategories
import io.github.selfhostery.framepage.ui.admin.CategoriesEditor
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject

data class TitleState<T>(
    val title: T? = null,
    val loading: Boolean = true,
    /** The title couldn't be loaded: the page shows why, with "Try again" (but not for one that doesn't exist). */
    val failure: ApiFailure? = null,
    /** "Plan to watch" for a rated title: the page asks first, since the rating goes. */
    val confirmPlanning: Boolean = false,
    /** An answer to a suggestion of Plex is on its way. */
    val answering: Boolean = false,
    val adding: Boolean = false,
)

/**
 * A title's page (a movie, a series): the title from the server's own data
 * (the first open of one the catalog doesn't have waits for its import from
 * TMDB, as on the website), and the user's changes to it — status, rating,
 * removal with Undo, Plex's suggestions.
 */
abstract class TitlePageViewModel<T : Any>(
    protected val id: String,
    protected val api: ApiClient,
    protected val session: SessionRepository,
    protected val network: NetworkMonitor,
    protected val language: AppLanguage,
    protected val messages: Messages,
    protected val libraryChanges: LibraryChanges,
    /** Changes of the entry and Undo run here, so their answers still count after the page was left. */
    protected val appScope: CoroutineScope,
    /** `movie`, `series`, `book` or `manga`: whose categories the administrator edits, and how a status is named. */
    protected val titleType: String = "movie",
) : ViewModel() {
    private val _state = MutableStateFlow(TitleState<T>())
    val state: StateFlow<TitleState<T>> = _state.asStateFlow()
    private var job: Job? = null
    private var loadedLanguage: String? = null

    protected abstract suspend fun fetch(server: FramepageApi, lang: String): T

    protected abstract fun entryOf(title: T): LibraryEntry?

    protected abstract fun withEntry(title: T, entry: LibraryEntry?): T

    protected abstract fun nameOf(title: T): String

    protected abstract fun withCategories(title: T, categories: TitleCategories): T

    /** The administrator's edit of the title's categories; the page shows it only with the administrator's view on. */
    val categories = CategoriesEditor(id, api, network, messages, viewModelScope, titleType) { c -> updateTitle { withCategories(it, c) } }

    init {
        // After signing in again (the session had ended) the page is loaded anew.
        viewModelScope.launch {
            session.state.map { it.generation }.distinctUntilChanged().drop(1).collect { load(quiet = _state.value.title != null) }
        }
        viewModelScope.launch {
            libraryChanges.changes.collect { change ->
                when {
                    !change.concerns(id) -> Unit
                    change.known -> onLibraryChange(change)
                    // Changed on the server (an accepted suggestion of Plex): asked again, unless this page's own answer reads it already.
                    else -> if (!_state.value.answering) load(quiet = true)
                }
            }
        }
    }

    /** A change of this title made elsewhere (or an Undo started on an earlier copy of this page) shows here too. */
    protected open fun onLibraryChange(change: LibraryChange) = updateTitle { withEntry(it, change.entry) }

    /** The subclass calls it once its own fields are set. */
    protected fun start() = load()

    protected fun updateTitle(change: (T) -> T) = _state.update { s -> s.copy(title = s.title?.let(change)) }

    fun retry() = load()

    /** The texts come in the app's language: a page loaded in another one is loaded again. */
    fun languageMaybeChanged() {
        if (loadedLanguage != null && loadedLanguage != language.current()) load(quiet = true)
    }

    /** [quiet]: the page stays as it is while it loads, and a failure keeps it. */
    protected fun load(quiet: Boolean = false) {
        val server = api.api() ?: return
        val lang = language.current()
        loadedLanguage = lang
        job?.cancel()
        if (!quiet) _state.update { it.copy(loading = true, failure = null) }
        job = viewModelScope.launch {
            val result = apiCall(network) { fetch(server, lang) }
            _state.update {
                when (result) {
                    is ApiResult.Ok -> it.copy(title = result.value, loading = false, failure = null)
                    is ApiResult.Err -> if (quiet && it.title != null) it.copy(loading = false) else it.copy(loading = false, failure = result.failure)
                }
            }
        }
    }

    protected val serverName: String get() = session.state.value.server?.let(ServerAddress::display).orEmpty()

    protected fun showFailure(failure: ApiFailure) {
        // An ended session has its own dialog.
        if (failure == ApiFailure.SessionExpired) return
        val server = serverName
        messages.show { res -> failureText(res, failure, server) }
    }

    protected fun setEntry(entry: LibraryEntry?) {
        updateTitle { withEntry(it, entry) }
        libraryChanges.changed(id, entry)
    }

    private val entry: LibraryEntry? get() = _state.value.title?.let(::entryOf)

    fun add(status: String) {
        val server = api.api() ?: return
        val title = _state.value.title ?: return
        if (_state.value.adding) return
        _state.update { it.copy(adding = true) }
        val generation = session.state.value.generation
        // appScope: an answer that comes after the page was left still reaches the lists (Library, Search, Home).
        appScope.launch {
            val result = apiCall(network) { server.addToLibrary(AddRequest(id, status), language.current()) }
            _state.update { it.copy(adding = false) }
            if (session.state.value.generation != generation) return@launch
            when (result) {
                is ApiResult.Ok -> {
                    setEntry(result.value.entry)
                    val name = nameOf(title)
                    messages.show { res -> res.getString(R.string.added, name, statusText(res, result.value.entry.status, book = isReadType(titleType))) }
                    // Plex's suggestions for the title may have changed with it.
                    load(quiet = true)
                }
                is ApiResult.Err -> showFailure(result.failure)
            }
        }
    }

    /** A rated title moved to "Plan to watch" loses its rating: that is asked first. */
    fun setStatus(status: String) {
        val entry = entry ?: return
        if (status == entry.status) return
        if (status == "planning" && entry.rating != null) {
            _state.update { it.copy(confirmPlanning = true) }
        } else {
            patch(entry.copy(status = status), "status" to JsonPrimitive(status))
        }
    }

    fun confirmPlanning() {
        _state.update { it.copy(confirmPlanning = false) }
        val entry = entry ?: return
        patch(entry.copy(status = "planning", rating = null), "status" to JsonPrimitive("planning"))
    }

    fun cancelPlanning() = _state.update { it.copy(confirmPlanning = false) }

    /** 0.5 to 10 in halves; null clears it. */
    fun setRating(rating: Double?) {
        val entry = entry ?: return
        if (rating == entry.rating || entry.status == "planning") return
        patch(entry.copy(rating = rating), "rating" to (rating?.let(::JsonPrimitive) ?: JsonNull))
    }

    /** Shown at once; when the server refuses, the entry goes back to what it was and a message says why. */
    private fun patch(shown: LibraryEntry, field: Pair<String, JsonElement>) {
        val server = api.api() ?: return
        val before = entry ?: return
        updateTitle { withEntry(it, shown) }
        val generation = session.state.value.generation
        // appScope: the page shows the change at once, so Back may come before the answer; the lists still follow it.
        appScope.launch {
            val result = apiCall(network) { server.updateEntry(id, buildJsonObject { put(field.first, field.second) }) }
            if (session.state.value.generation != generation) return@launch
            when (result) {
                is ApiResult.Ok -> setEntry(result.value)
                is ApiResult.Err -> {
                    updateTitle { withEntry(it, before) }
                    showFailure(result.failure)
                    // Removed meanwhile (on the website): the page follows.
                    if ((result.failure as? ApiFailure.Server)?.code == "not_in_library") load(quiet = true)
                }
            }
        }
    }

    fun remove() {
        val server = api.api() ?: return
        val title = _state.value.title ?: return
        val before = entryOf(title) ?: return
        val name = nameOf(title)
        updateTitle { withEntry(it, null) }
        // The answer and its Undo belong to the session that removed: after signing in again they are dropped.
        val generation = session.state.value.generation
        // appScope: a removal answered after the page was left still updates the lists and offers Undo.
        appScope.launch {
            val result = apiCall(network) { server.removeEntry(id) }
            if (session.state.value.generation != generation) return@launch
            when (result) {
                is ApiResult.Ok -> {
                    setEntry(null)
                    val removed = result.value
                    messages.show(Message({ res -> res.getString(R.string.removed, name) }, R.string.undo) { restore(name, removed, generation) })
                }
                is ApiResult.Err -> {
                    updateTitle { withEntry(it, before) }
                    showFailure(result.failure)
                }
            }
        }
    }

    /** Undo of a removal: the entry as the server answered it, back. */
    private fun restore(name: String, removed: LibraryEntry, generation: Int) {
        if (session.state.value.generation != generation) return
        val server = api.api() ?: return
        appScope.launch {
            val result = apiCall(network) {
                server.restoreEntry(id, LibraryEntryRestore(removed.status, removed.rating, removed.addedAt))
            }
            if (session.state.value.generation != generation) return@launch
            when (result) {
                is ApiResult.Ok -> setEntry(result.value)
                is ApiResult.Err -> {
                    val failure = result.failure
                    if (failure == ApiFailure.SessionExpired) return@launch
                    if ((failure as? ApiFailure.Server)?.code == "already_in_library") {
                        messages.show { res -> res.getString(R.string.already_in_library, name) }
                        load(quiet = true)
                    } else {
                        val server = serverName
                        messages.show(
                            Message({ res -> res.getString(R.string.undo_failed, name, failureText(res, failure, server)) }, R.string.undo) {
                                restore(name, removed, generation)
                            },
                        )
                    }
                }
            }
        }
    }

    /** Accept or "No thanks" for one of Plex's suggestions; the page then shows what changed. */
    fun answer(suggestion: Suggestion, accept: Boolean) {
        val server = api.api() ?: return
        if (_state.value.answering) return
        _state.update { it.copy(answering = true) }
        val ref = listOf(SuggestionRef(suggestion.id, suggestion.version))
        viewModelScope.launch {
            val result = apiCall(network) {
                server.applySuggestions(if (accept) SuggestionAnswers(accept = ref) else SuggestionAnswers(decline = ref))
            }
            when (result) {
                is ApiResult.Ok -> {
                    val text = when {
                        result.value.skipped.isNotEmpty() -> R.string.suggest_changed
                        accept -> R.string.suggest_accepted
                        else -> R.string.suggest_declined
                    }
                    messages.show { res -> res.getString(text) }
                    // At once, not after the page is read again: the page may be left before that (the sync screen, Home and the bell follow).
                    libraryChanges.changedOnServer()
                    reloadAfterAnswer(server)
                }
                is ApiResult.Err -> {
                    _state.update { it.copy(answering = false) }
                    showFailure(result.failure)
                }
            }
        }
    }

    /** An accepted suggestion changed the library: the page shows what it has now (the screens underneath were told already). */
    private suspend fun reloadAfterAnswer(server: FramepageApi) {
        val result = apiCall(network) { fetch(server, language.current()) }
        _state.update { it.copy(answering = false) }
        if (result is ApiResult.Ok) _state.update { it.copy(title = result.value) }
    }
}
