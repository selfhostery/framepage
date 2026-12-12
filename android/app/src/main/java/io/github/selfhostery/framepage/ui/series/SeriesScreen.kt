package io.github.selfhostery.framepage.ui.series

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.Tv
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.ui.admin.CategoriesSheet
import io.github.selfhostery.framepage.ui.admin.adminView
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.Series
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.common.ServerImage
import io.github.selfhostery.framepage.ui.common.countryName
import io.github.selfhostery.framepage.ui.common.imageUrl
import io.github.selfhostery.framepage.ui.common.languageName
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.ui.library.SERIES_STATUSES
import io.github.selfhostery.framepage.ui.movie.StatusSheet
import io.github.selfhostery.framepage.ui.shell.LocalShell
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
import io.github.selfhostery.framepage.ui.title.TitleState
import io.github.selfhostery.framepage.ui.title.TitleTopActions
import io.github.selfhostery.framepage.ui.title.WatchHistory
import java.util.Locale

/**
 * The series page, like the movie page: the hero, Mine (the status, the
 * rating, Plex's blocks, the progress and Up next with its tick), the seasons,
 * then the ratings, the overview, the cast and the facts.
 */
@Composable
fun SeriesScreen(vm: SeriesViewModel, title: String?, importing: Boolean, onBack: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }

    val series = state.title
    Box(Modifier.fillMaxSize()) {
        when {
            series != null -> SeriesContent(series, state, vm, locale)
            state.failure != null -> Column(Modifier.fillMaxSize().statusBarsPadding().padding(top = 56.dp)) {
                LoadFailure(state.failure!!, serverName, "series_not_found", R.string.error_series_not_found, Icons.Outlined.Tv, vm::retry)
            }
            else -> TitleLoading(title, importing, stringResource(R.string.series_loading))
        }
        // A series when series are turned off can't be changed: no Remove either.
        TitleTopActions(series?.let { "series/${it.id}" }, series?.entry != null && libraryHoldsType("series"), onBack, vm::remove)
    }
    CategoriesSheet(vm.categories)
    if (state.confirmPlanning) {
        PlanningDialog(series?.title.orEmpty(), series?.entry?.rating, vm::confirmPlanning, vm::cancelPlanning)
    }
}

@Composable
private fun SeriesContent(s: Series, state: TitleState<Series>, vm: SeriesViewModel, locale: Locale) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        val meta = listOfNotNull(
            seriesYears(s).takeIf { it.isNotEmpty() },
            s.ageRating?.rating?.takeIf { it.isNotBlank() },
            s.seasonCount.takeIf { it > 0 }?.let { pluralStringResource(R.plurals.seasons_count, it, it) },
            s.networks.firstOrNull(),
        )
        Hero(
            s.title, s.originalTitle, s.posterPath, s.backdropPath, meta, s.categories, s.genres,
            categoriesManual = s.categoriesManual,
            onEditCategories = if (adminView()) { { vm.categories.open(s.categories, s.categoriesManual) } } else null,
        )
        if (libraryHoldsType("series")) MineCard(s, state, vm, locale) else AddWithType(s.id, "series", s.title, s.entry) { Progress(s) }
        Seasons(s)
        RatingsBlock(s.voteAverage, s.voteCount, null, locale)
        Overview(s.overview)
        if (s.cast.isNotEmpty()) {
            SectionTitle(stringResource(R.string.cast))
            CastRow(
                s.cast.map { c ->
                    val lines = listOfNotNull(
                        c.character?.takeIf { it.isNotBlank() },
                        c.episodes?.let { pluralStringResource(R.plurals.episodes_count, it, it) },
                    )
                    CastMember(c.person.id, c.person.name, c.person.profilePath, lines)
                },
            )
        }
        FactsBlock(facts(s, locale))
        DataFromTmdb()
    }
}

@Composable
private fun facts(s: Series, locale: Locale): List<Pair<String, String>> {
    val state = when (s.status) {
        "Returning Series" -> s.nextAirDate?.let { stringResource(R.string.series_state_returning_next, longDate(it, locale)) }
            ?: stringResource(R.string.series_state_returning)
        "Ended" -> stringResource(R.string.series_state_ended)
        "Canceled" -> stringResource(R.string.series_state_canceled)
        "In Production" -> stringResource(R.string.series_state_production)
        "Planned" -> stringResource(R.string.series_state_planned)
        "Pilot" -> stringResource(R.string.series_state_pilot)
        else -> null
    }
    return buildList {
        state?.let { add(stringResource(R.string.series_state) to it) }
        s.firstAirDate?.let { add(stringResource(R.string.first_aired) to longDate(it, locale)) }
        if (s.isOver) s.lastAirDate?.let { add(stringResource(R.string.last_aired) to longDate(it, locale)) }
        if (s.creators.isNotEmpty()) add(stringResource(R.string.created_by) to s.creators.joinToString(", "))
        if (s.networks.isNotEmpty()) add(stringResource(R.string.network) to s.networks.joinToString(", "))
        if (s.countries.isNotEmpty()) add(stringResource(R.string.countries) to s.countries.joinToString(", ") { countryName(it, locale) })
        s.originalLanguage?.let { add(stringResource(R.string.original_language) to languageName(it, locale)) }
        s.episodeRuntime?.takeIf { it > 0 }?.let { add(stringResource(R.string.episode_length) to stringResource(R.string.minutes_short, it)) }
        if (s.companies.isNotEmpty()) add(stringResource(R.string.studios) to s.companies.joinToString(", "))
    }
}

@Composable
private fun MineCard(s: Series, state: TitleState<Series>, vm: SeriesViewModel, locale: Locale) {
    val entry = s.entry
    var sheet by rememberSaveable { mutableStateOf(false) }
    MineFrame {
        for (sg in s.suggestions) SuggestionBox(sg, entry, state.answering, vm::answer)
        OnYourServer(s.onServers)
        if (entry != null) {
            StatusButton(entry.status) { sheet = true }
            PlexProgress(s.serverProgress)
        } else {
            Text(stringResource(R.string.series_not_in_library), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            PrimaryButton(
                stringResource(if (state.adding) R.string.adding else R.string.add_to_library),
                onClick = { sheet = true },
                busy = state.adding,
                icon = Icons.Filled.Add,
                modifier = Modifier.fillMaxWidth(),
            )
            s.serverRating?.let { PlexRatingChip(it) }
            PlexProgress(s.serverProgress)
        }
        if (entry != null || s.progress.watched > 0) Progress(s)
        UpNextBlock(s, vm, locale)
        if (entry != null) RatingBlock(entry, s.serverRating, vm::setRating)
        WatchHistory(s.watches, locale)
        if (entry != null) AddedOn(entry, locale)
    }
    if (sheet) {
        StatusSheet(
            title = stringResource(if (entry == null) R.string.add_to_library else R.string.status),
            subtitle = s.title,
            statuses = SERIES_STATUSES,
            current = entry?.status,
            onChoose = { st -> if (entry == null) vm.add(st) else vm.setStatus(st) },
            onDismiss = { sheet = false },
            onRemove = if (entry != null) vm::remove else null,
        )
    }
}

/** "4 of 19 episodes" and the share of the aired ones watched. */
@Composable
private fun Progress(s: Series) {
    val p = s.progress
    if (p.aired == 0) return
    val text = pluralStringResource(R.plurals.progress_episodes, p.aired, p.watched, p.aired)
    Column(Modifier.clearAndSetSemantics { contentDescription = text }) {
        Row {
            Text(text, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
            Text("${p.watched * 100 / p.aired}%", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Box(Modifier.padding(top = 6.dp)) { ProgressLine(p.watched, p.aired) }
    }
}

/** Up next with "Mark S2 E5 watched", or "You’re up to date" (with the next air date when TMDB knows one). */
@Composable
private fun UpNextBlock(s: Series, vm: SeriesViewModel, locale: Locale) {
    val marking by vm.marking.collectAsStateWithLifecycle()
    val n = s.progress.upNext
    if (n == null) {
        if (s.progress.watched == 0) return
        val next = s.nextAirDate?.let { " " + stringResource(R.string.next_airs, longDate(it, locale)) }.orEmpty()
        Text(
            stringResource(R.string.up_to_date) + next,
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(MaterialTheme.colorScheme.surfaceVariant).padding(12.dp),
        )
        return
    }
    val code = stringResource(R.string.episode_code, n.season, n.episode)
    val name = n.name ?: stringResource(R.string.episode_n, n.episode)
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(MaterialTheme.colorScheme.surfaceVariant).padding(10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            val still = imageUrl(n.stillPath, "w342")
            val frame = Modifier.width(96.dp).aspectRatio(16f / 9f).clip(RoundedCornerShape(6.dp)).background(MaterialTheme.colorScheme.outlineVariant)
            if (still != null) ServerImage(still, frame) else Box(frame)
            Column(Modifier.weight(1f)) {
                Text(stringResource(R.string.up_next).uppercase(locale), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text("$code · $name", style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
        }
        FilledTonalButton(onClick = vm::markNext, enabled = !marking, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
            Icon(Icons.Filled.Check, contentDescription = null, Modifier.size(20.dp))
            Text(stringResource(R.string.mark_episode_watched, code), modifier = Modifier.padding(start = 8.dp))
        }
    }
}

/** One row per season (Specials last) with its progress; a tap opens it. */
@Composable
private fun Seasons(s: Series) {
    if (s.seasons.isEmpty()) return
    val shell = LocalShell.current
    SectionTitle(stringResource(R.string.seasons))
    Column(Modifier.padding(horizontal = 8.dp)) {
        for (season in browseOrder(s.seasons) { it.number }) {
            val name = seasonLabel(season)
            val sub = listOfNotNull(
                season.airDate?.take(4),
                pluralStringResource(R.plurals.episodes_count, season.episodeCount, season.episodeCount),
                stringResource(R.string.season_progress, season.watchedCount, season.episodeCount),
            ).joinToString(" · ")
            val description = "$name, $sub"
            Row(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp))
                    .clickable { shell.openSeason(s.id, season.number) }
                    .clearAndSetSemantics {
                        contentDescription = description
                        role = Role.Button
                    }
                    .padding(8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                PosterImage(season.posterPath ?: s.posterPath, name, Modifier.width(44.dp), corner = 6.dp)
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(name, style = MaterialTheme.typography.titleSmall)
                    Text(sub, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    ProgressLine(season.watchedCount, season.episodeCount, muted = season.number == 0)
                }
                Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}
