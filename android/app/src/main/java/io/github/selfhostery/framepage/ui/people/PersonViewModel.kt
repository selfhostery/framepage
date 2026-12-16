package io.github.selfhostery.framepage.ui.people

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.PersonPage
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

data class PersonState(
    val person: PersonPage? = null,
    val loading: Boolean = true,
    val failure: ApiFailure? = null,
)

/**
 * A person's page from the server's own data; the first open of a person the
 * catalog has no details of waits for their import from TMDB, as on the
 * website. A movie of the filmography (or one of their books or manga) changed on
 * another screen (its status, removed) shows here at once.
 */
class PersonViewModel(
    private val id: String,
    private val api: ApiClient,
    session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    libraryChanges: LibraryChanges,
) : ViewModel() {
    private val _state = MutableStateFlow(PersonState())
    val state: StateFlow<PersonState> = _state.asStateFlow()
    private var job: Job? = null
    private var loadedLanguage: String? = null

    init {
        viewModelScope.launch {
            session.state.map { it.generation }.distinctUntilChanged().drop(1).collect { load(quiet = _state.value.person != null) }
        }
        viewModelScope.launch {
            libraryChanges.changes.collect { change ->
                val person = _state.value.person ?: return@collect
                val changedId = change.id
                when {
                    // Changed on the server (Plex's suggestions accepted): the marks and the counts are asked again.
                    changedId == null -> load(quiet = true)
                    person.filmography.any { g -> g.items.any { it.title.id == changedId } } || person.books.any { it.id == changedId } ||
                        person.manga.any { it.id == changedId } -> {
                        _state.update { it.copy(person = withEntry(person, changedId, change.entry)) }
                        // The counts of "In your library" are the server's.
                        load(quiet = true)
                    }
                }
            }
        }
        load()
    }

    private fun withEntry(p: PersonPage, movieId: String, entry: LibraryEntry?) = p.copy(
        filmography = p.filmography.map { g ->
            g.copy(items = g.items.map { if (it.title.id == movieId) it.copy(title = it.title.copy(entry = entry)) else it })
        },
        books = p.books.map { if (it.id == movieId) it.copy(entry = entry) else it },
        manga = p.manga.map { if (it.id == movieId) it.copy(entry = entry) else it },
    )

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
            val result = apiCall(network) { server.person(id, lang) }
            _state.update {
                when (result) {
                    is ApiResult.Ok -> PersonState(person = result.value, loading = false)
                    is ApiResult.Err -> if (quiet && it.person != null) it.copy(loading = false) else it.copy(loading = false, failure = result.failure)
                }
            }
        }
    }
}
