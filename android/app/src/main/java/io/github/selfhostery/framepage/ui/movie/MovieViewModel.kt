package io.github.selfhostery.framepage.ui.movie

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ListChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.AddRequest
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.Entry
import io.github.selfhostery.framepage.data.api.EntryRestore
import io.github.selfhostery.framepage.data.api.Movie
import io.github.selfhostery.framepage.data.api.Suggestion
import io.github.selfhostery.framepage.data.api.SuggestionAnswers
import io.github.selfhostery.framepage.data.api.SuggestionRef
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.Message
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.failureText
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
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject

data class MovieState(
    val movie: Movie? = null,
    val loading: Boolean = true,
    /** The movie couldn't be loaded: the page shows why, with "Try again" (but not for a movie that doesn't exist). */
    val failure: ApiFailure? = null,
    /** "Plan to watch" for a rated movie: the page asks first, since the rating goes. */
    val confirmPlanning: Boolean = false,
    /** An answer to a suggestion of Plex is on its way. */
    val answering: Boolean = false,
    val adding: Boolean = false,
)

/**
 * The movie page: the movie from the server's own data (the first open of a
 * movie the catalog doesn't have waits for its import from TMDB, as on the
 * website), and the user's changes to it — status, rating, removal with Undo,
 * Plex's suggestions.
 */
class MovieViewModel(
    private val id: String,
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    private val messages: Messages,
    private val listChanges: ListChanges,
    /** Undo runs here, so it still works after the page was left. */
    private val appScope: CoroutineScope,
) : ViewModel() {
    private val _state = MutableStateFlow(MovieState())
    val state: StateFlow<MovieState> = _state.asStateFlow()
    private var job: Job? = null
    private var loadedLanguage: String? = null

    init {
        load()
        // After signing in again (the session had ended) the page is loaded anew.
        viewModelScope.launch {
            session.state.map { it.generation }.distinctUntilChanged().drop(1).collect { load(quiet = _state.value.movie != null) }
        }
        // A change made elsewhere (an Undo started on an earlier copy of this page) shows here too.
        viewModelScope.launch {
            listChanges.changes.collect { change ->
                if (change.id == id) _state.update { s -> s.copy(movie = s.movie?.copy(entry = change.entry)) }
            }
        }
    }

    fun retry() = load()

    /** The texts come in the app's language: a page loaded in another one is loaded again. */
    fun languageMaybeChanged() {
        if (loadedLanguage != null && loadedLanguage != language.current()) load(quiet = true)
    }

    /** [quiet]: the page stays as it is while it loads, and a failure keeps it. */
    private fun load(quiet: Boolean = false) {
        val server = api.api() ?: return
        val lang = language.current()
        loadedLanguage = lang
        job?.cancel()
        if (!quiet) _state.update { it.copy(loading = true, failure = null) }
        job = viewModelScope.launch {
            val result = apiCall(network) { server.movie(id, lang) }
            _state.update {
                when (result) {
                    is ApiResult.Ok -> it.copy(movie = result.value, loading = false, failure = null)
                    is ApiResult.Err -> if (quiet && it.movie != null) it.copy(loading = false) else it.copy(loading = false, failure = result.failure)
                }
            }
        }
    }

    private val serverName: String get() = session.state.value.server?.let(ServerAddress::display).orEmpty()

    private fun showFailure(failure: ApiFailure) {
        // An ended session has its own dialog.
        if (failure == ApiFailure.SessionExpired) return
        val server = serverName
        messages.show { res -> failureText(res, failure, server) }
    }

    private fun setEntry(entry: Entry?) {
        _state.update { s -> s.copy(movie = s.movie?.copy(entry = entry)) }
        listChanges.changed(id, entry)
    }

    fun add(status: String) {
        val server = api.api() ?: return
        val movie = _state.value.movie ?: return
        if (_state.value.adding) return
        _state.update { it.copy(adding = true) }
        viewModelScope.launch {
            val result = apiCall(network) { server.addToList(AddRequest(id, status), language.current()) }
            _state.update { it.copy(adding = false) }
            when (result) {
                is ApiResult.Ok -> {
                    setEntry(result.value.entry)
                    messages.show { res -> res.getString(R.string.added, movie.title, statusText(res, result.value.entry.status)) }
                    // Plex's suggestions for the movie may have changed with it.
                    load(quiet = true)
                }
                is ApiResult.Err -> showFailure(result.failure)
            }
        }
    }

    /** A rated movie moved to "Plan to watch" loses its rating: that is asked first. */
    fun setStatus(status: String) {
        val entry = _state.value.movie?.entry ?: return
        if (status == entry.status) return
        if (status == "planning" && entry.rating != null) {
            _state.update { it.copy(confirmPlanning = true) }
        } else {
            patch(entry.copy(status = status), "status" to JsonPrimitive(status))
        }
    }

    fun confirmPlanning() {
        _state.update { it.copy(confirmPlanning = false) }
        val entry = _state.value.movie?.entry ?: return
        patch(entry.copy(status = "planning", rating = null), "status" to JsonPrimitive("planning"))
    }

    fun cancelPlanning() = _state.update { it.copy(confirmPlanning = false) }

    /** 0.5 to 10 in halves; null clears it. */
    fun setRating(rating: Double?) {
        val entry = _state.value.movie?.entry ?: return
        if (rating == entry.rating || entry.status == "planning") return
        patch(entry.copy(rating = rating), "rating" to (rating?.let(::JsonPrimitive) ?: JsonNull))
    }

    /** Shown at once; when the server refuses, the entry goes back to what it was and a message says why. */
    private fun patch(shown: Entry, field: Pair<String, kotlinx.serialization.json.JsonElement>) {
        val server = api.api() ?: return
        val before = _state.value.movie?.entry ?: return
        _state.update { s -> s.copy(movie = s.movie?.copy(entry = shown)) }
        viewModelScope.launch {
            val result = apiCall(network) { server.updateEntry(id, buildJsonObject { put(field.first, field.second) }) }
            when (result) {
                is ApiResult.Ok -> setEntry(result.value)
                is ApiResult.Err -> {
                    _state.update { s -> s.copy(movie = s.movie?.copy(entry = before)) }
                    showFailure(result.failure)
                    // Removed meanwhile (on the website): the page follows.
                    if ((result.failure as? ApiFailure.Server)?.code == "not_in_list") load(quiet = true)
                }
            }
        }
    }

    fun remove() {
        val server = api.api() ?: return
        val movie = _state.value.movie ?: return
        val before = movie.entry ?: return
        _state.update { s -> s.copy(movie = s.movie?.copy(entry = null)) }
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
                    messages.show(Message({ res -> res.getString(R.string.removed, movie.title) }, R.string.undo) { restore(movie.title, removed, generation) })
                }
                is ApiResult.Err -> {
                    _state.update { s -> s.copy(movie = s.movie?.copy(entry = before)) }
                    showFailure(result.failure)
                }
            }
        }
    }

    /** Undo of a removal: the entry as the server answered it, back. */
    private fun restore(title: String, removed: Entry, generation: Int) {
        if (session.state.value.generation != generation) return
        val server = api.api() ?: return
        appScope.launch {
            val result = apiCall(network) {
                server.restoreEntry(id, EntryRestore(removed.status, removed.rating, removed.addedAt))
            }
            if (session.state.value.generation != generation) return@launch
            when (result) {
                is ApiResult.Ok -> setEntry(result.value)
                is ApiResult.Err -> {
                    val failure = result.failure
                    if (failure == ApiFailure.SessionExpired) return@launch
                    if ((failure as? ApiFailure.Server)?.code == "already_in_list") {
                        messages.show { res -> res.getString(R.string.already_in_list, title) }
                        load(quiet = true)
                    } else {
                        val server = serverName
                        messages.show(
                            Message({ res -> res.getString(R.string.undo_failed, title, failureText(res, failure, server)) }, R.string.undo) {
                                restore(title, removed, generation)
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
                    reloadAfterAnswer()
                }
                is ApiResult.Err -> {
                    _state.update { it.copy(answering = false) }
                    showFailure(result.failure)
                }
            }
        }
    }

    /** An accepted suggestion changed the list: the page and the screens underneath follow. */
    private suspend fun reloadAfterAnswer() {
        val server = api.api()
        val result = server?.let { apiCall(network) { it.movie(id, language.current()) } }
        _state.update { it.copy(answering = false) }
        if (result is ApiResult.Ok) {
            _state.update { it.copy(movie = result.value) }
            listChanges.changed(id, result.value.entry)
        }
    }
}
