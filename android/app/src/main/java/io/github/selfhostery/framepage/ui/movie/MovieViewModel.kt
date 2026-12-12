package io.github.selfhostery.framepage.ui.movie

import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.Movie
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.title.TitlePageViewModel
import io.github.selfhostery.framepage.ui.title.TitleState
import kotlinx.coroutines.CoroutineScope
import io.github.selfhostery.framepage.data.api.TitleCategories

typealias MovieState = TitleState<Movie>

val MovieState.movie: Movie? get() = title

/** The movie page: the movie and the user's changes to it (see [TitlePageViewModel]). */
class MovieViewModel(
    id: String,
    api: ApiClient,
    session: SessionRepository,
    network: NetworkMonitor,
    language: AppLanguage,
    messages: Messages,
    libraryChanges: LibraryChanges,
    appScope: CoroutineScope,
) : TitlePageViewModel<Movie>(id, api, session, network, language, messages, libraryChanges, appScope) {
    init {
        start()
    }

    override suspend fun fetch(server: FramepageApi, lang: String): Movie = server.movie(id, lang)

    override fun entryOf(title: Movie): LibraryEntry? = title.entry

    override fun withEntry(title: Movie, entry: LibraryEntry?): Movie = title.copy(entry = entry)

    override fun nameOf(title: Movie): String = title.title

    override fun withCategories(title: Movie, categories: TitleCategories): Movie =
        title.copy(categories = categories.categories, categoriesManual = categories.categoriesManual)
}
