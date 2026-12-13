package io.github.selfhostery.framepage.ui.series

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.Episode
import io.github.selfhostery.framepage.data.api.EpisodeCredits
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.Season
import io.github.selfhostery.framepage.data.api.Series
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.Instant

/** The episode before or after the one shown, with its name when it is known. */
data class Neighbour(val season: Int, val episode: Int, val name: String?)

data class EpisodeState(
    val seasonNumber: Int,
    val episodeNumber: Int,
    val series: Series? = null,
    /** The season of the episode shown; null while it loads. */
    val season: Season? = null,
    /** The episode's people; null while they load and when they can't be had: the screen does without. */
    val credits: EpisodeCredits? = null,
    val failure: ApiFailure? = null,
    val previous: Neighbour? = null,
    val next: Neighbour? = null,
) {
    val episode: Episode? get() = season?.takeIf { it.number == seasonNumber }?.episodes?.firstOrNull { it.number == episodeNumber }
}

/**
 * One episode with the user's marks (its own and "up to here"), as the season's
 * view model keeps them: a mark shows at once and goes back when the server
 * refuses it. The episode shown can be changed in place ([go]): the neighbours
 * are the episodes around it in its season; a regular season goes on into the
 * adjacent regular season that has episodes, Specials stay among themselves.
 */
class EpisodeViewModel(
    private val seriesId: String,
    season: Int,
    episode: Int,
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    libraryChanges: LibraryChanges,
    private val marks: EpisodeMarks,
) : ViewModel() {
    private val _state = MutableStateFlow(EpisodeState(season, episode))
    val state: StateFlow<EpisodeState> = _state.asStateFlow()
    private var job: Job? = null

    /** The people and the neighbours of an episode reached by [go] within the loaded season. */
    private var aroundJob: Job? = null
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

    /** Shows another episode in place: of the loaded season at once, of another season after it loads. */
    fun go(season: Int, episode: Int) {
        val s = _state.value
        if (season == s.seasonNumber && episode == s.episodeNumber) return
        val loaded = s.season
        val server = api.api()
        if (season == s.seasonNumber && loaded != null && loaded.number == season && server != null) {
            _state.update { it.copy(episodeNumber = episode, credits = null, previous = null, next = null) }
            // A reload of the season still on its way (after a mark) is kept: it brings this episode's people too.
            aroundJob?.cancel()
            aroundJob = viewModelScope.launch { around(server, language.current(), loaded, s.series, episode, quiet = false) }
        } else {
            _state.update { it.copy(seasonNumber = season, episodeNumber = episode, season = null, credits = null, previous = null, next = null, failure = null) }
            load()
        }
    }

    /** [quiet]: what is shown stays while it loads, and a failure keeps it. */
    private fun load(quiet: Boolean = false) {
        val server = api.api() ?: return
        val lang = language.current()
        loadedLanguage = lang
        val number = _state.value.seasonNumber
        val episode = _state.value.episodeNumber
        job?.cancel()
        if (!quiet) _state.update { it.copy(failure = null) }
        job = viewModelScope.launch {
            // The season may import the series first; the series is read from the catalog only for its list of seasons.
            val seasonRequest = async { apiCall(network) { server.season(seriesId, number, lang) } }
            val seriesResult = if (_state.value.series == null || seriesLanguage != lang) apiCall(network) { server.series(seriesId, lang) } else null
            val seasonResult = seasonRequest.await()
            if (seriesResult is ApiResult.Ok) seriesLanguage = lang
            val series = (seriesResult as? ApiResult.Ok)?.value ?: _state.value.series
            when (seasonResult) {
                is ApiResult.Ok -> {
                    _state.update { it.copy(series = series, season = seasonResult.value, failure = null) }
                    // The episode shown now: [go] may have moved within the season meanwhile.
                    around(server, lang, seasonResult.value, series, _state.value.episodeNumber, quiet)
                }
                is ApiResult.Err -> _state.update { s ->
                    val next = s.copy(series = series)
                    if (quiet && s.season != null) next else next.copy(failure = seasonResult.failure)
                }
            }
        }
    }

    /** The people of the episode and its neighbours, once its season is known. */
    private suspend fun around(server: FramepageApi, lang: String, season: Season, series: Series?, episode: Int, quiet: Boolean) {
        if (season.episodes.none { it.number == episode }) return
        fun shown(s: EpisodeState) = s.seasonNumber == season.number && s.episodeNumber == episode
        // The neighbours inside the season at once; the people and a neighbouring season's episode as they come.
        val list = season.episodes
        val at = list.indexOfFirst { it.number == episode }
        val inside = list.getOrNull(at - 1)?.let { Neighbour(season.number, it.number, it.name) } to list.getOrNull(at + 1)?.let { Neighbour(season.number, it.number, it.name) }
        _state.update { s -> if (shown(s)) s.copy(previous = inside.first ?: s.previous, next = inside.second ?: s.next) else s }
        coroutineScope {
            launch {
                val (previous, next) = neighbours(server, lang, season, series, inside)
                _state.update { s -> if (shown(s)) s.copy(previous = previous, next = next) else s }
            }
            val credits = (apiCall(network) { server.episodeCredits(seriesId, season.number, episode, lang) } as? ApiResult.Ok)?.value
            _state.update { s -> if (shown(s)) s.copy(credits = credits ?: if (quiet) s.credits else null) else s }
        }
    }

    private suspend fun neighbours(server: FramepageApi, lang: String, season: Season, series: Series?, inside: Pair<Neighbour?, Neighbour?>): Pair<Neighbour?, Neighbour?> {
        fun of(n: Int, e: Episode) = Neighbour(n, e.number, e.name)
        var (previous, next) = inside
        // Specials have neighbours only among themselves.
        if (season.number < 1 || series == null) return previous to next
        val regular = series.seasons.filter { it.number >= 1 && it.episodeCount > 0 }
        if (previous == null) {
            val s = regular.filter { it.number < season.number }.maxByOrNull { it.number }
            if (s != null) previous = fetch(server, lang, s.number)?.episodes?.lastOrNull()?.let { of(s.number, it) }
        }
        if (next == null) {
            val s = regular.filter { it.number > season.number }.minByOrNull { it.number }
            if (s != null) next = fetch(server, lang, s.number)?.episodes?.firstOrNull()?.let { of(s.number, it) }
        }
        return previous to next
    }

    private suspend fun fetch(server: FramepageApi, lang: String, number: Int): Season? =
        (apiCall(network) { server.season(seriesId, number, lang) } as? ApiResult.Ok)?.value

    private fun send(target: WatchTarget, watched: Boolean) {
        val before = _state.value.season ?: return
        val title = _state.value.series?.title ?: before.series.title
        val generation = session.state.value.generation
        val now = Instant.now().toString()
        _state.update { s -> s.copy(season = s.season?.withMarks(target, watched, now)) }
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

    /** This episode watched or not; one that hasn't aired can't be. */
    fun toggle() {
        val s = _state.value
        val e = s.episode ?: return
        if (!hasAired(e.airDate)) return
        send(WatchTarget.Episode(s.seasonNumber, e.number), e.watchedAt == null)
    }

    fun watchedUpTo() {
        val s = _state.value
        val e = s.episode ?: return
        if (s.seasonNumber == 0) return
        send(WatchTarget.UpTo(s.seasonNumber, e.number), true)
    }
}
