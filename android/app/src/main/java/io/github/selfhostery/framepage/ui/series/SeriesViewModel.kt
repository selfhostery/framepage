package io.github.selfhostery.framepage.ui.series

import io.github.selfhostery.framepage.data.LibraryChange
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.Series
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.title.TitlePageViewModel
import kotlinx.coroutines.CoroutineScope
import io.github.selfhostery.framepage.data.api.TitleCategories
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * The series page: the series and the user's changes to it (see
 * [TitlePageViewModel]), and "Mark S2 E5 watched" of Up next.
 */
class SeriesViewModel(
    id: String,
    api: ApiClient,
    session: SessionRepository,
    network: NetworkMonitor,
    language: AppLanguage,
    messages: Messages,
    libraryChanges: LibraryChanges,
    appScope: CoroutineScope,
    private val marks: EpisodeMarks,
) : TitlePageViewModel<Series>(id, api, session, network, language, messages, libraryChanges, appScope) {
    private val _marking = MutableStateFlow(false)

    /** The next episode is being marked: its button waits for the answer. */
    val marking: StateFlow<Boolean> = _marking.asStateFlow()

    init {
        start()
    }

    override suspend fun fetch(server: FramepageApi, lang: String): Series = server.series(id, lang)

    override fun entryOf(title: Series): LibraryEntry? = title.entry

    override fun withEntry(title: Series, entry: LibraryEntry?): Series = title.copy(entry = entry)

    override fun nameOf(title: Series): String = title.title

    override fun withCategories(title: Series, categories: TitleCategories): Series =
        title.copy(categories = categories.categories, categoriesManual = categories.categoriesManual)

    /** Marks of episodes change the progress and the seasons as well: the page is read again. */
    override fun onLibraryChange(change: LibraryChange) {
        super.onLibraryChange(change)
        load(quiet = true)
    }

    fun markNext() {
        val series = state.value.title ?: return
        val next = series.progress.upNext ?: return
        if (_marking.value) return
        _marking.value = true
        marks.markNext(id, series.title, next) { result ->
            _marking.value = false
            if (result != null) updateTitle { it.copy(progress = result.progress, entry = result.entry ?: it.entry) }
        }
    }
}
