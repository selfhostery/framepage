package io.github.selfhostery.framepage.ui.series

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.PrimaryScrollableTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.Episode
import io.github.selfhostery.framepage.data.api.Season
import io.github.selfhostery.framepage.data.api.Series
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.common.ServerImage
import io.github.selfhostery.framepage.ui.common.decimal
import io.github.selfhostery.framepage.ui.common.imageUrl
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.ui.people.SeasonCreditsBlock
import io.github.selfhostery.framepage.ui.title.AddWithType
import io.github.selfhostery.framepage.ui.title.libraryHoldsType
import java.util.Locale

/**
 * A season: the tabs of the series' seasons, the header with the progress and
 * "Mark season watched", the episodes with their ticks and ⋮ (Episode
 * details, Watched up to here); an episode opens a sheet.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SeasonScreen(vm: SeasonViewModel, onBack: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }
    var open by rememberSaveable(state.number) { mutableStateOf<Int?>(null) }
    val series = state.series
    val season = state.season

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = stringResource(R.string.back)) }
            Column(Modifier.weight(1f)) {
                Text(
                    series?.title ?: season?.series?.title.orEmpty(),
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.semantics { heading() },
                )
                Text(seasonLabel(state.number, season?.name), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        val tabs = series?.let { browseOrder(it.seasons) { s -> s.number } }.orEmpty()
        if (tabs.size > 1) {
            val selected = tabs.indexOfFirst { it.number == state.number }.coerceAtLeast(0)
            PrimaryScrollableTabRow(selectedTabIndex = selected, edgePadding = 8.dp) {
                for (t in tabs) {
                    Tab(selected = t.number == state.number, onClick = { vm.choose(t.number) }, text = { Text(seasonLabel(t)) })
                }
            }
        }
        when {
            season != null && season.number == state.number -> Episodes(season, series, vm, locale) { open = it }
            state.failure != null -> ErrorState(state.failure!!, serverName, vm::retry)
            else -> LinearProgressIndicator(Modifier.fillMaxWidth())
        }
    }
    val episode = season?.episodes?.firstOrNull { it.number == open }
    if (season != null && episode != null) {
        EpisodeSheet(season, episode, vm, locale, onDismiss = { open = null })
    }
}

@Composable
private fun Episodes(season: Season, series: Series?, vm: SeasonViewModel, locale: Locale, onOpen: (Int) -> Unit) {
    val aired = season.episodes.count { hasAired(it.airDate) }
    val allWatched = aired > 0 && season.episodes.filter { hasAired(it.airDate) }.all { it.watchedAt != null }
    // Series turned off: the season shows, but nothing in it can be ticked.
    val held = libraryHoldsType("series")
    LazyColumn(Modifier.fillMaxSize()) {
        item(key = "header") {
            val name = seasonLabel(season)
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(14.dp), verticalAlignment = Alignment.CenterVertically) {
                    PosterImage(season.posterPath ?: series?.posterPath.orEmpty(), name, Modifier.width(72.dp), corner = 8.dp)
                    Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        val toAir = season.episodes.size - aired
                        Text(
                            listOfNotNull(
                                season.airDate?.take(4),
                                pluralStringResource(R.plurals.episodes_count, season.episodes.size, season.episodes.size),
                                if (toAir > 0) pluralStringResource(R.plurals.still_to_air, toAir, toAir) else null,
                            ).joinToString(" · "),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        if (season.episodes.isNotEmpty()) {
                            Text(stringResource(R.string.season_progress, season.watchedCount, season.episodes.size), style = MaterialTheme.typography.titleSmall)
                            ProgressLine(season.watchedCount, season.episodes.size)
                        }
                    }
                }
                if (aired > 0 && held) {
                    val label = stringResource(if (allWatched) R.string.unmark_season else R.string.mark_season)
                    if (allWatched) {
                        OutlinedButton(onClick = vm::toggleSeason, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                            Icon(Icons.Filled.DoneAll, contentDescription = null, Modifier.size(20.dp))
                            Text(label, modifier = Modifier.padding(start = 8.dp))
                        }
                    } else {
                        FilledTonalButton(onClick = vm::toggleSeason, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                            Icon(Icons.Filled.DoneAll, contentDescription = null, Modifier.size(20.dp))
                            Text(label, modifier = Modifier.padding(start = 8.dp))
                        }
                    }
                }
                season.overview?.takeIf { it.isNotBlank() }?.let {
                    Text(it, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                if (season.episodes.isEmpty()) {
                    Text(stringResource(R.string.no_episodes), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
        if (!held && series != null) item(key = "add-with-type") { AddWithType(series.id, "series", series.title, series.entry) }
        items(season.episodes, key = { it.number }) { e ->
            EpisodeRow(season, e, vm, locale, held, onOpen = { onOpen(e.number) })
        }
        item(key = "credits") {
            // Hidden when the season has no people (Specials).
            SeasonCreditsBlock(season, "${series?.title ?: season.series.title} · ${seasonLabel(season)}")
        }
        item(key = "end") { Spacer(Modifier.height(24.dp)) }
    }
}

/** "12 March 2025 · 50 min", "Airs 3 January 2027" or "Not aired yet". */
@Composable
private fun whenText(e: Episode, locale: Locale): String {
    val date = e.airDate
    val day = when {
        date == null -> stringResource(R.string.not_aired)
        hasAired(date) -> longDate(date, locale)
        else -> stringResource(R.string.airs_on, longDate(date, locale))
    }
    val runtime = e.runtime?.takeIf { it > 0 && hasAired(date) }?.let { stringResource(R.string.minutes_short, it) }
    return listOfNotNull(day, runtime).joinToString(" · ")
}

@Composable
private fun EpisodeRow(season: Season, e: Episode, vm: SeasonViewModel, locale: Locale, held: Boolean, onOpen: () -> Unit) {
    val aired = hasAired(e.airDate)
    val code = stringResource(R.string.episode_code, season.number, e.number)
    val name = e.name ?: stringResource(R.string.episode_n, e.number)
    var menu by rememberSaveable { mutableStateOf(false) }
    Row(
        Modifier.fillMaxWidth().padding(start = 8.dp, end = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            Modifier.weight(1f).clip(RoundedCornerShape(10.dp)).clickable(onClickLabel = stringResource(R.string.episode_details), onClick = onOpen)
                .padding(8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Still(e.stillPath, Modifier.width(112.dp).alpha(if (aired) 1f else 0.55f))
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    "${e.number}. $name",
                    style = MaterialTheme.typography.titleSmall,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    color = if (aired) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
                )
                kindLabel(e.kind)?.let { Text(it.uppercase(locale), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.primary) }
                Text(whenText(e, locale), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                e.serverProgress?.let {
                    Text(stringResource(R.string.in_plex_percent, it.percent), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.primary)
                }
            }
        }
        if (held) {
            EpisodeTick(
                watched = e.watchedAt != null,
                aired = aired,
                enabled = true,
                description = stringResource(R.string.tick_episode, code),
                onClick = { vm.toggle(e.number) },
                toggle = true,
            )
        }
        Box {
            IconButton(onClick = { menu = true }, enabled = aired) {
                Icon(Icons.Filled.MoreVert, contentDescription = stringResource(R.string.more_for, code))
            }
            DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                DropdownMenuItem(
                    text = { Text(stringResource(R.string.episode_details)) },
                    onClick = {
                        menu = false
                        onOpen()
                    },
                )
                // Specials have no order to mark up to.
                if (season.number > 0 && held) {
                    DropdownMenuItem(
                        text = { Text(stringResource(R.string.watched_up_to)) },
                        leadingIcon = { Icon(Icons.Filled.DoneAll, contentDescription = null) },
                        onClick = {
                            menu = false
                            vm.watchedUpTo(e.number)
                        },
                    )
                }
            }
        }
    }
}

@Composable
private fun Still(path: String?, modifier: Modifier) {
    val url = imageUrl(path, "w342")
    val frame = modifier.aspectRatio(16f / 9f).clip(RoundedCornerShape(8.dp)).background(MaterialTheme.colorScheme.surfaceVariant)
    if (url != null) ServerImage(url, frame) else Box(frame)
}

@Composable
private fun kindLabel(kind: String?): String? = when (kind) {
    "finale" -> stringResource(R.string.finale)
    "mid_season" -> stringResource(R.string.mid_season)
    else -> null
}

/** An episode in a sheet: the still, the name, the date, the length, TMDB's rating, the overview and the tick. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun EpisodeSheet(season: Season, e: Episode, vm: SeasonViewModel, locale: Locale, onDismiss: () -> Unit) {
    val aired = hasAired(e.airDate)
    val watched = e.watchedAt != null
    val held = libraryHoldsType("series")
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(
            Modifier.navigationBarsPadding().verticalScroll(rememberScrollState()).padding(start = 20.dp, end = 20.dp, bottom = 20.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            val url = imageUrl(e.stillPath, "w780")
            if (url != null) ServerImage(url, Modifier.fillMaxWidth().aspectRatio(16f / 9f).clip(RoundedCornerShape(12.dp)))
            val code = stringResource(R.string.episode_code, season.number, e.number)
            Text(
                listOfNotNull(code, kindLabel(e.kind)).joinToString(" · "),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(e.name ?: stringResource(R.string.episode_n, e.number), style = MaterialTheme.typography.titleLarge, modifier = Modifier.semantics { heading() })
            Text(
                listOfNotNull(whenText(e, locale), e.voteAverage?.takeIf { it > 0 }?.let { stringResource(R.string.tmdb_rating, decimal(it, locale)) }).joinToString(" · "),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            e.overview?.takeIf { it.isNotBlank() }?.let { Text(it, style = MaterialTheme.typography.bodyMedium) }
            EpisodePeople(vm, season.number, e.number)
            e.watchedAt?.let {
                Text(stringResource(R.string.episode_watched_on, longDate(it, locale)), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (aired && held) {
                if (watched) {
                    OutlinedButton(onClick = { vm.toggle(e.number) }, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                        Text(stringResource(R.string.episode_unmark))
                    }
                } else {
                    Button(onClick = { vm.toggle(e.number) }, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                        Icon(Icons.Filled.Check, contentDescription = null, Modifier.size(20.dp))
                        Text(stringResource(R.string.episode_mark), modifier = Modifier.padding(start = 8.dp))
                    }
                }
            }
        }
    }
}
