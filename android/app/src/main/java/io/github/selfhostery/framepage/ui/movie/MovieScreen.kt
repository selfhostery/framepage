package io.github.selfhostery.framepage.ui.movie

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.ui.admin.CategoriesSheet
import io.github.selfhostery.framepage.ui.admin.adminView
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.Movie
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.common.countryName
import io.github.selfhostery.framepage.ui.common.dollars
import io.github.selfhostery.framepage.ui.common.languageName
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.ui.library.MOVIE_STATUSES
import io.github.selfhostery.framepage.ui.title.AddedOn
import io.github.selfhostery.framepage.ui.title.CastMember
import io.github.selfhostery.framepage.ui.title.CastRow
import io.github.selfhostery.framepage.ui.title.DataFromTmdb
import io.github.selfhostery.framepage.ui.title.FactsBlock
import io.github.selfhostery.framepage.ui.title.Hero
import io.github.selfhostery.framepage.ui.title.LoadFailure
import io.github.selfhostery.framepage.ui.title.MineFrame
import io.github.selfhostery.framepage.ui.title.AddWithType
import io.github.selfhostery.framepage.ui.title.libraryHoldsType
import io.github.selfhostery.framepage.ui.title.OnYourServer
import io.github.selfhostery.framepage.ui.title.Overview
import io.github.selfhostery.framepage.ui.title.PlanningDialog
import io.github.selfhostery.framepage.ui.title.PlexProgress
import io.github.selfhostery.framepage.ui.title.PlexRatingChip
import io.github.selfhostery.framepage.ui.title.RatingBlock
import io.github.selfhostery.framepage.ui.title.RatingsBlock
import io.github.selfhostery.framepage.ui.title.SectionTitle
import io.github.selfhostery.framepage.ui.title.StatusButton
import io.github.selfhostery.framepage.ui.title.SuggestionBox
import io.github.selfhostery.framepage.ui.title.TitleLoading
import io.github.selfhostery.framepage.ui.title.TitleTopActions
import io.github.selfhostery.framepage.ui.title.WatchHistory
import java.util.Locale

/**
 * The movie page: the hero, Mine (Plex's suggestions, where it is on the
 * user's servers, the status, the rating, Plex's rating, progress and
 * history), then the ratings, the overview, the cast and the facts.
 * [importing]: opened from TMDB's results, so the first open may wait for
 * the import, and the page says so.
 */
@Composable
fun MovieScreen(vm: MovieViewModel, title: String?, importing: Boolean, onBack: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }

    val movie = state.movie
    Box(Modifier.fillMaxSize()) {
        when {
            movie != null -> MovieContent(movie, state, vm, locale)
            state.failure != null -> Column(Modifier.fillMaxSize().statusBarsPadding().padding(top = 56.dp)) {
                LoadFailure(state.failure!!, serverName, "movie_not_found", R.string.error_movie_not_found, Icons.Outlined.Movie, vm::retry)
            }
            else -> TitleLoading(title, importing, stringResource(R.string.movie_loading))
        }
        // A movie when movies are turned off can't be changed: no Remove either.
        TitleTopActions(movie?.let { "movies/${it.id}" }, movie?.entry != null && libraryHoldsType("movie"), onBack, vm::remove)
    }
    CategoriesSheet(vm.categories)
    if (state.confirmPlanning) {
        PlanningDialog(movie?.title.orEmpty(), movie?.entry?.rating, vm::confirmPlanning, vm::cancelPlanning)
    }
}

@Composable
private fun MovieContent(m: Movie, state: MovieState, vm: MovieViewModel, locale: Locale) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        val runtime = m.runtime?.takeIf { it > 0 }?.let { stringResource(R.string.runtime, it / 60, it % 60) }
        val meta = listOfNotNull(m.year?.toString(), m.release?.certification?.takeIf { it.isNotBlank() }, runtime, m.directors.firstOrNull())
        Hero(
            m.title, m.originalTitle, m.posterPath, m.backdropPath, meta, m.categories, m.genres,
            categoriesManual = m.categoriesManual,
            onEditCategories = if (adminView()) { { vm.categories.open(m.categories, m.categoriesManual) } } else null,
        )
        if (libraryHoldsType("movie")) MineCard(m, state, vm, locale) else AddWithType(m.id, "movie", m.title, m.entry)
        RatingsBlock(m.voteAverage, m.voteCount, m.ratings, locale)
        Overview(m.overview)
        if (m.cast.isNotEmpty()) {
            SectionTitle(stringResource(R.string.cast))
            CastRow(m.cast.map { CastMember(it.person.id, it.person.name, it.person.profilePath, listOfNotNull(it.character?.takeIf { c -> c.isNotBlank() })) })
        }
        FactsBlock(
            buildList {
                m.releaseDate?.let { add(stringResource(R.string.release_date) to longDate(it, locale)) }
                if (m.countries.isNotEmpty()) add(stringResource(R.string.countries) to m.countries.joinToString(", ") { countryName(it, locale) })
                m.originalLanguage?.let { add(stringResource(R.string.original_language) to languageName(it, locale)) }
                if (m.companies.isNotEmpty()) add(stringResource(R.string.studios) to m.companies.joinToString(", "))
                m.budget?.let { add(stringResource(R.string.budget) to dollars(it, locale)) }
                m.revenue?.let { add(stringResource(R.string.box_office) to dollars(it, locale)) }
            },
        )
        DataFromTmdb()
    }
}

@Composable
private fun MineCard(m: Movie, state: MovieState, vm: MovieViewModel, locale: Locale) {
    val entry = m.entry
    var sheet by rememberSaveable { mutableStateOf(false) }
    MineFrame {
        for (s in m.suggestions) SuggestionBox(s, entry, state.answering, vm::answer)
        OnYourServer(m.onServers)
        if (entry != null) {
            StatusButton(entry.status) { sheet = true }
            PlexProgress(m.serverProgress)
            RatingBlock(entry, m.serverRating, vm::setRating)
            WatchHistory(m.watches, locale)
            AddedOn(entry, locale)
        } else {
            Text(stringResource(R.string.not_in_library), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            PrimaryButton(
                stringResource(if (state.adding) R.string.adding else R.string.add_to_library),
                onClick = { sheet = true },
                busy = state.adding,
                icon = Icons.Filled.Add,
                modifier = Modifier.fillMaxWidth(),
            )
            m.serverRating?.let { PlexRatingChip(it) }
            PlexProgress(m.serverProgress)
            WatchHistory(m.watches, locale)
        }
    }
    if (sheet) {
        StatusSheet(
            title = stringResource(if (entry == null) R.string.add_to_library else R.string.status),
            subtitle = m.title,
            statuses = MOVIE_STATUSES,
            current = entry?.status,
            onChoose = { s -> if (entry == null) vm.add(s) else vm.setStatus(s) },
            onDismiss = { sheet = false },
            onRemove = if (entry != null) vm::remove else null,
        )
    }
}
