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
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.outlined.Tv
import androidx.compose.material3.Button
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.getValue
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.Episode
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.MessageState
import io.github.selfhostery.framepage.ui.common.ServerImage
import io.github.selfhostery.framepage.ui.common.decimal
import io.github.selfhostery.framepage.ui.common.imageUrl
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.ui.people.EpisodeCreditsBlock
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.title.AddWithType
import io.github.selfhostery.framepage.ui.title.LoadFailure
import io.github.selfhostery.framepage.ui.title.libraryHoldsType
import java.util.Locale

/**
 * An episode (the website's /series/:id/seasons/:n/episodes/:e): the still, the
 * name, the date, the length, TMDB's rating, the overview, Mine (the tick and
 * "Watched up to here"), who made it, Cast & crew, and the episodes before and
 * after it. Back returns to where it was opened from, also after those.
 */
@Composable
fun EpisodeScreen(vm: EpisodeViewModel, onBack: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }
    val shell = LocalShell.current
    val series = state.series
    val season = state.season?.takeIf { it.number == state.seasonNumber }
    val episode = state.episode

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
                val seriesId = series?.id ?: season?.series?.id
                val label = seasonLabel(state.seasonNumber, season?.name)
                Text(
                    label,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.let { if (seriesId != null) it.clickable { shell.openSeason(seriesId, state.seasonNumber) } else it },
                )
            }
        }
        when {
            episode != null && season != null -> Content(vm, state, episode, locale)
            state.failure != null -> LoadFailure(state.failure!!, serverName, "season_not_found", R.string.error_season_not_found, Icons.Outlined.Tv, vm::retry)
            season != null -> MessageState(Icons.Outlined.Tv, stringResource(R.string.error_episode_not_found), "")
            else -> LinearProgressIndicator(Modifier.fillMaxWidth())
        }
    }
}

@Composable
private fun Content(vm: EpisodeViewModel, state: EpisodeState, e: Episode, locale: Locale) {
    val season = state.season ?: return
    val series = state.series
    val seriesId = season.series.id
    val seriesTitle = series?.title ?: season.series.title
    val aired = hasAired(e.airDate)
    val held = libraryHoldsType("series")
    Column(Modifier.fillMaxSize().verticalScroll(rememberSaveable(state.seasonNumber, state.episodeNumber, saver = ScrollState.Saver) { ScrollState(0) })) {
        Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            val frame = Modifier.fillMaxWidth().aspectRatio(16f / 9f).clip(RoundedCornerShape(12.dp)).background(MaterialTheme.colorScheme.surfaceVariant)
            val url = imageUrl(e.stillPath, "w780")
            if (url != null) ServerImage(url, frame) else Box(frame)
            Text(
                listOfNotNull(stringResource(R.string.episode_code_dot, season.number, e.number), kindLabel(e.kind)).joinToString(" · "),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(e.name ?: stringResource(R.string.episode_n, e.number), style = MaterialTheme.typography.headlineSmall, modifier = Modifier.semantics { heading() })
            Text(
                listOfNotNull(whenText(e, locale), e.voteAverage?.takeIf { it > 0 }?.let { stringResource(R.string.tmdb_rating, decimal(it, locale)) }).joinToString(" · "),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            e.serverProgress?.let {
                Text(stringResource(R.string.in_plex_percent, it.percent), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.primary)
            }
            e.overview?.takeIf { it.isNotBlank() }?.let { Text(it, style = MaterialTheme.typography.bodyMedium) }
        }
        if (held) {
            Column(Modifier.padding(horizontal = 16.dp, vertical = 8.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text(stringResource(R.string.mine), style = MaterialTheme.typography.titleLarge, modifier = Modifier.semantics { heading() })
                if (!aired) {
                    val date = e.airDate
                    Text(
                        if (date == null) stringResource(R.string.not_aired) else stringResource(R.string.airs_on, longDate(date, locale)),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                } else {
                    if (e.watchedAt == null) {
                        Button(onClick = vm::toggle, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                            Icon(Icons.Filled.Check, contentDescription = null, Modifier.size(20.dp))
                            Text(stringResource(R.string.episode_mark), modifier = Modifier.padding(start = 8.dp))
                        }
                    } else {
                        OutlinedButton(onClick = vm::toggle, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                            Text(stringResource(R.string.episode_unmark))
                        }
                        Text(
                            stringResource(R.string.episode_watched_on, longDate(e.watchedAt, locale)),
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    // Specials have no order to mark up to.
                    if (season.number > 0) {
                        TextButton(onClick = vm::watchedUpTo) {
                            Icon(Icons.Filled.DoneAll, contentDescription = null, Modifier.size(20.dp))
                            Text(stringResource(R.string.watched_up_to), modifier = Modifier.padding(start = 8.dp))
                        }
                    }
                }
            }
        } else if (series != null) {
            Column(Modifier.padding(horizontal = 16.dp)) { AddWithType(series.id, "series", series.title, series.entry) }
        }
        Column(Modifier.padding(horizontal = 16.dp)) { EpisodePeople(state.credits) }
        state.credits?.let {
            EpisodeCreditsBlock(
                seriesId, season.number, e.number, it,
                "$seriesTitle · ${stringResource(R.string.episode_code, season.number, e.number)}",
            )
        }
        Row(Modifier.fillMaxWidth().padding(16.dp).padding(top = 8.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Box(Modifier.weight(1f)) { state.previous?.let { n -> NeighbourButton(n, previous = true) { vm.go(n.season, n.episode) } } }
            Box(Modifier.weight(1f)) { state.next?.let { n -> NeighbourButton(n, previous = false) { vm.go(n.season, n.episode) } } }
        }
        Spacer(Modifier.height(24.dp))
    }
}

/** "‹ S1 E2" with the episode's name under it, or "S1 E4 ›". */
@Composable
private fun NeighbourButton(n: Neighbour, previous: Boolean, onClick: () -> Unit) {
    val code = stringResource(R.string.episode_code, n.season, n.episode)
    val description = "${stringResource(if (previous) R.string.episode_previous else R.string.episode_next)}: $code"
    OutlinedButton(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp).semantics { contentDescription = description },
    ) {
        Column(Modifier.fillMaxWidth(), horizontalAlignment = if (previous) Alignment.Start else Alignment.End) {
            Text(if (previous) "‹ $code" else "$code ›", style = MaterialTheme.typography.labelLarge)
            n.name?.let { Text(it, style = MaterialTheme.typography.bodySmall, maxLines = 1, overflow = TextOverflow.Ellipsis, color = MaterialTheme.colorScheme.onSurfaceVariant) }
        }
    }
}
