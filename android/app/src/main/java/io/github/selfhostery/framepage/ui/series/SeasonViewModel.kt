package io.github.selfhostery.framepage.ui.series

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.EpisodeCredits
import io.github.selfhostery.framepage.data.api.Season
import io.github.selfhostery.framepage.data.api.Series
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.Instant

data class SeasonState(
    /** The season shown; its tab is chosen. */
    val number: Int,
    /** The series, for its title and the tabs of its seasons. */
    val series: Series? = null,
    /** null while another season's tab loads. */
    val season: Season? = null,
    val failure: ApiFailure? = null,
)

/**
 * A season with its episodes and the user's marks: one episode, the whole
 * season, or everything up to an episode. A mark shows at once and goes back
 * when the server refuses it; the offers of a status come from [EpisodeMarks].
 */
class SeasonViewModel(
    private val seriesId: String,
    number: Int,
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    libraryChanges: LibraryChanges,
    private val marks: EpisodeMarks,
) : ViewModel() {
    private val _state = MutableStateFlow(SeasonState(number))
    val state: StateFlow<SeasonState> = _state.asStateFlow()
    private var job: Job? = null
    private var loadedLanguage: String? = null
    private var seriesLanguage: String? = null

    /** Marks on their way: the season is read again only when the last one is answered. */
    private var pending = 0
    private var stale = false

    init {
        load()
        viewModelScope.launch {
            session.state.map { it.generation }.distinctUntilChanged().drop(1).collect { load(quiet = true) }
        }
        // Marks made here or elsewhere (Undo of the series page's tick): the season follows.
        viewModelScope.launch {
            libraryChanges.changes.collect { change ->
                if (!change.concerns(seriesId)) return@collect
                if (pending > 0) stale = true else load(quiet = true)
            }
        }
    }

    fun retry() = load()

    fun languageMaybeChanged() {
        if (loadedLanguage != null && loadedLanguage != language.current()) load(quiet = true)
    }

    fun choose(number: Int) {
        if (number == _state.value.number) return
        _state.update { it.copy(number = number, season = null, failure = null) }
        load()
    }

    /** [quiet]: what is shown stays while it loads, and a failure keeps it. */
    private fun load(quiet: Boolean = false) {
        val server = api.api() ?: return
        val lang = language.current()
        loadedLanguage = lang
        val number = _state.value.number
        job?.cancel()
        if (!quiet) _state.update { it.copy(failure = null) }
        job = viewModelScope.launch {
            // The series is read from the catalog only for its title and tabs; the season may import it first.
            val season = async { apiCall(network) { server.season(seriesId, number, lang) } }
            val series = if (_state.value.series == null || seriesLanguage != lang) apiCall(network) { server.series(seriesId, lang) } else null
            val seasonResult = season.await()
            _state.update { s ->
                var next = s
                if (series is ApiResult.Ok) {
                    seriesLanguage = lang
                    next = next.copy(series = series.value)
                }
                when (seasonResult) {
                    is ApiResult.Ok -> next.copy(season = seasonResult.value, failure = null)
                    is ApiResult.Err -> if (quiet && next.season != null) next else next.copy(failure = seasonResult.failure)
                }
            }
        }
    }

    /**
     * The people of an episode (its directors and writers, the guest stars) for
     * its details; null when they can't be had: the details do without them.
     */
    suspend fun episodeCredits(season: Int, episode: Int): EpisodeCredits? {
        val server = api.api() ?: return null
        val lang = language.current()
        return (apiCall(network) { server.episodeCredits(seriesId, season, episode, lang) } as? ApiResult.Ok)?.value
    }

    private fun showMarks(target: WatchTarget, watched: Boolean) {
        val now = Instant.now().toString()
        _state.update { s ->
            val season = s.season ?: return@update s
            val episodes = season.episodes.map { e ->
                val hit = when (target) {
                    is WatchTarget.Episode -> e.number == target.episode
                    is WatchTarget.Season -> !watched || hasAired(e.airDate)
                    is WatchTarget.UpTo -> e.number <= target.episode && hasAired(e.airDate)
                }
                when {
                    !hit -> e
                    watched -> if (e.watchedAt == null) e.copy(watchedAt = now) else e
                    else -> e.copy(watchedAt = null)
                }
            }
            s.copy(season = season.copy(episodes = episodes, watchedCount = episodes.count { it.watchedAt != null }))
        }
    }

    private fun send(target: WatchTarget, watched: Boolean) {
        val before = _state.value.season ?: return
        val title = _state.value.series?.title ?: before.series.title
        val generation = session.state.value.generation
        showMarks(target, watched)
        pending++
        marks.mark(seriesId, title, target, watched) { result ->
            pending--
            if (session.state.value.generation != generation) {
                // Another session: what it has is read again, not this one's old marks.
                stale = true
            } else if (result == null && _state.value.season?.number == before.number) {
                // Refused: the marks go back to what the server has.
                _state.update { it.copy(season = before) }
                stale = true
            }
            if (pending == 0 && stale) {
                stale = false
                load(quiet = true)
            }
        }
    }

    fun toggle(episode: Int) {
        val season = _state.value.season ?: return
        val e = season.episodes.firstOrNull { it.number == episode } ?: return
        if (!hasAired(e.airDate)) return
        send(WatchTarget.Episode(season.number, episode), e.watchedAt == null)
    }

    /** Every aired episode of the season, or (when they all are watched) no episode of it. */
    fun toggleSeason() {
        val season = _state.value.season ?: return
        val aired = season.episodes.filter { hasAired(it.airDate) }
        if (aired.isEmpty()) return
        send(WatchTarget.Season(season.number), !aired.all { it.watchedAt != null })
    }

    fun watchedUpTo(episode: Int) {
        val season = _state.value.season ?: return
        if (season.number == 0) return
        send(WatchTarget.UpTo(season.number, episode), true)
    }
}
