package io.github.selfhostery.framepage.ui.library

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Tv
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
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
import io.github.selfhostery.framepage.data.api.SeriesList
import io.github.selfhostery.framepage.data.api.SeriesLibraryItem
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.series.EpisodeTick
import io.github.selfhostery.framepage.ui.series.ProgressLine
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.theme.LocalExtraColors

/** Library → TV Series: rows with the poster, the status, the progress and the tick of the next episode. */
@Composable
fun SeriesListScreen(vm: SeriesListViewModel) {
    ListScreen(
        vm = vm,
        emptyIcon = Icons.Outlined.Tv,
        emptyTitle = R.string.series_library_empty_title,
        emptyText = R.string.series_library_empty_text,
    ) { state, list, onSheet -> SeriesRows(state, list, onSheet, vm) }
}

@Composable
private fun SeriesRows(state: ListState<SeriesList>, list: SeriesList, onSheet: (FilterSheet) -> Unit, vm: SeriesListViewModel) {
    val shell = LocalShell.current
    val marking by vm.marking.collectAsStateWithLifecycle()
    val f = state.filters
    LazyColumn(contentPadding = PaddingValues(bottom = 24.dp), modifier = Modifier.fillMaxSize()) {
        item(key = "filters") {
            Box(Modifier.padding(horizontal = 16.dp)) { ListFilters(SERIES_STATUSES, f, list, vm, onSheet) }
        }
        if (list.items.isEmpty()) {
            item(key = "nothing") { NothingMatches(f, list, vm, R.string.series_nothing_text) }
        }
        items(list.items, key = { it.id }) { s ->
            SeriesRow(
                s,
                busy = s.id in marking,
                onOpen = { shell.openSeries(s.id) },
                onOpenEpisode = { season, episode -> shell.openEpisode(s.id, season, episode) },
                onTick = { vm.markNext(s) },
            )
        }
    }
}

@Composable
private fun SeriesRow(s: SeriesLibraryItem, busy: Boolean, onOpen: () -> Unit, onOpenEpisode: (Int, Int) -> Unit, onTick: () -> Unit) {
    val p = s.progress
    val next = p.upNext
    val status = statusLabel(s.entry.status)
    val rating = s.entry.rating?.let(::formatRating)
    val code = next?.let { stringResource(R.string.episode_code, it.season, it.episode) }
    val name = next?.let { it.name ?: stringResource(R.string.episode_n, it.episode) }
    val line = when {
        p.aired == 0 -> null
        code != null -> stringResource(R.string.next_short, code) + " · " + pluralStringResource(R.plurals.episodes_left, p.left, p.left)
        else -> stringResource(R.string.up_to_date)
    }
    val description = buildList {
        add(s.title)
        add(status)
        rating?.let { add(stringResource(R.string.my_rating, it)) }
        if (p.aired > 0) add(pluralStringResource(R.plurals.progress_episodes, p.aired, p.watched, p.aired))
    }.joinToString(", ")
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 8.dp).clip(RoundedCornerShape(12.dp)),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            Modifier.weight(1f).padding(horizontal = 8.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            // The poster, the title, the status and the progress are one link to the series; the next episode is another.
            PosterImage(
                s.posterPath, s.title,
                Modifier.width(60.dp).clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen).clearAndSetSemantics { },
                corner = 6.dp,
            )
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Column(
                    Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen)
                        .clearAndSetSemantics {
                            contentDescription = description
                            role = Role.Button
                        },
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(s.title, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        StatusPill(s.entry.status)
                        if (rating != null) {
                            Row {
                                Text("★ ", style = MaterialTheme.typography.bodySmall, color = LocalExtraColors.current.star)
                                Text(rating, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }
                    if (p.aired > 0) ProgressLine(p.watched, p.aired)
                }
                if (next != null && code != null) {
                    val link = stringResource(R.string.episode_link, code, name.orEmpty())
                    Column(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(6.dp)).clickable { onOpenEpisode(next.season, next.episode) }
                            .clearAndSetSemantics {
                                contentDescription = link
                                role = Role.Button
                            },
                    ) {
                        if (line != null) Text(line, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(name.orEmpty(), style = MaterialTheme.typography.bodyMedium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    }
                } else if (line != null) {
                    Text(line, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
        if (next != null && code != null) {
            EpisodeTick(
                watched = false,
                aired = true,
                enabled = !busy,
                description = stringResource(R.string.mark_episode_watched, code),
                onClick = onTick,
            )
        } else {
            Spacer(Modifier.size(48.dp))
        }
        Spacer(Modifier.width(4.dp))
    }
}
