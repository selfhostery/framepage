package io.github.selfhostery.framepage.ui.library

import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.SeriesList
import io.github.selfhostery.framepage.data.api.SeriesLibraryItem
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.series.EpisodeMarks
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update

/** Library → TV Series (My series): the user's series with their progress and the tick of the next episode. */
class SeriesListViewModel(
    api: ApiClient,
    session: SessionRepository,
    network: NetworkMonitor,
    language: AppLanguage,
    libraryChanges: LibraryChanges,
    private val marks: EpisodeMarks,
) : ListViewModel<SeriesList>(api, session, network, language, libraryChanges) {
    private val _marking = MutableStateFlow<Set<String>>(emptySet())

    /** The series whose next episode is being marked: their tick waits for the answer. */
    val marking: StateFlow<Set<String>> = _marking.asStateFlow()

    init {
        start()
    }

    override suspend fun fetch(server: FramepageApi, f: MovieFilters, lang: String): SeriesList =
        server.seriesList(status = f.status, category = f.category, onServer = f.server, sort = f.sort, lang = lang)

    /** The row shows the next episode at once; the list then follows the server (a status filter may drop it). */
    fun markNext(item: SeriesLibraryItem) {
        val next = item.progress.upNext ?: return
        if (item.id in _marking.value) return
        _marking.update { it + item.id }
        marks.markNext(item.id, item.title, next) { result ->
            _marking.update { it - item.id }
            if (result != null) {
                updateList { list ->
                    list.copy(
                        items = list.items.map { i ->
                            if (i.id == item.id) i.copy(progress = result.progress, entry = result.entry ?: i.entry) else i
                        },
                    )
                }
            }
        }
    }
}
