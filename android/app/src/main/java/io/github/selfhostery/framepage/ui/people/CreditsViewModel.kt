package io.github.selfhostery.framepage.ui.people

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.Department
import io.github.selfhostery.framepage.data.api.Person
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

/** An actor of a movie or a series: the character (a series: all of them) and, for a series, their episodes; [guest]: a guest star of an episode. */
data class CastLine(val person: Person, val character: String?, val episodes: Int? = null, val guest: Boolean = false)

/** The whole cast and crew of a movie, a series or one of its seasons, as one shape. */
data class FullCredits(val cast: List<CastLine>, val departments: List<Department>) {
    /** How many different people are in the crew (a person in two departments counts once). */
    val crewCount: Int get() = departments.flatMap { d -> d.people.map { it.person.id } }.toSet().size
}

data class CreditsState(
    val credits: FullCredits? = null,
    val loading: Boolean = false,
    val failure: ApiFailure? = null,
)

/**
 * The full cast and crew of a title ([series] or a movie), or of one of a
 * series' seasons ([season]) or one of its episodes ([episode], with [season]), from the catalog only: the title's own request imports one it doesn't have. The block on a
 * title's page asks for it when its Cast or Crew tab is first opened
 * ([open]); the full list's screen at once.
 */
class CreditsViewModel(
    private val id: String,
    private val series: Boolean,
    private val season: Int?,
    private val episode: Int?,
    private val api: ApiClient,
    session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    loadNow: Boolean,
) : ViewModel() {
    private val _state = MutableStateFlow(CreditsState())
    val state: StateFlow<CreditsState> = _state.asStateFlow()
    private var job: Job? = null
    private var loadedLanguage: String? = null

    init {
        // After signing in again (the session had ended) what was asked is asked again.
        viewModelScope.launch {
            session.state.map { it.generation }.distinctUntilChanged().drop(1).collect { if (loadedLanguage != null) load() }
        }
        if (loadNow) load()
    }

    /** Asks for the lists the first time only. */
    fun open() {
        if (loadedLanguage == null) load()
    }

    fun retry() = load()

    /** The names come in the app's language: lists loaded in another one are asked again. */
    fun languageMaybeChanged() {
        if (loadedLanguage != null && loadedLanguage != language.current()) load()
    }

    private fun load() {
        val server = api.api() ?: return
        val lang = language.current()
        loadedLanguage = lang
        job?.cancel()
        _state.update { it.copy(loading = true, failure = null) }
        job = viewModelScope.launch {
            val result = apiCall(network) {
                if (season != null && episode != null) {
                    server.episodeCredits(id, season, episode, lang).let { c ->
                        FullCredits(c.guestStars.map { CastLine(it.person, it.character, guest = true) } + c.cast.map { CastLine(it.person, it.character, it.episodes) }, c.departments)
                    }
                } else if (season != null) {
                    server.seasonCredits(id, season, lang).let { c -> FullCredits(c.cast.map { CastLine(it.person, it.character, it.episodes) }, c.departments) }
                } else if (series) {
                    server.seriesCredits(id, lang).let { c -> FullCredits(c.cast.map { CastLine(it.person, it.character, it.episodes) }, c.departments) }
                } else {
                    server.movieCredits(id, lang).let { c -> FullCredits(c.cast.map { CastLine(it.person, it.character) }, c.departments) }
                }
            }
            _state.update {
                when (result) {
                    is ApiResult.Ok -> CreditsState(credits = result.value)
                    // Lists already shown stay when asking again fails.
                    is ApiResult.Err -> it.copy(loading = false, failure = result.failure)
                }
            }
        }
    }
}
