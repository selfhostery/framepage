package io.github.selfhostery.framepage.ui.library

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.RadioButton
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.AsyncImage
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.MovieList
import io.github.selfhostery.framepage.data.api.MovieListItem
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.MessageState
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.theme.LocalExtraColors

val MOVIE_STATUSES = listOf("planning", "watching", "completed", "dropped")
val KINDS = listOf("live_action", "animation", "anime", "documentary")
val SORTS = listOf("added", "title", "year", "rating")
val SERVER_FILTERS = listOf("any", "yes", "no")

private enum class Sheet { KIND, SERVER, SORT }

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun MoviesScreen(vm: MoviesViewModel) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    var sheet by rememberSaveable { mutableStateOf<Sheet?>(null) }
    val snackbar = remember { SnackbarHostState() }
    val resources = LocalResources.current
    val list = state.list

    // A new language in Settings recreates the screen; the list follows it.
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }

    LaunchedEffect(state.refreshFailure) {
        val f = state.refreshFailure ?: return@LaunchedEffect
        val text = if (f == ApiFailure.Offline) R.string.refresh_failed_offline else R.string.refresh_failed
        snackbar.showSnackbar(resources.getString(text, serverName))
        vm.refreshFailureShown()
    }

    Box(Modifier.fillMaxSize()) {
        when {
            state.failure != null -> ErrorState(state.failure!!, serverName, onRetry = vm::retry)
            list == null -> LinearProgressIndicator(Modifier.fillMaxWidth().padding(horizontal = 16.dp))
            // Pulled to see the movies added on the website (the app's search comes later).
            list.total == 0 -> PullToRefreshBox(isRefreshing = state.refreshing, onRefresh = vm::refresh, modifier = Modifier.fillMaxSize()) {
                MessageState(
                    icon = Icons.Outlined.Movie,
                    title = stringResource(R.string.list_empty_title),
                    text = stringResource(R.string.list_empty_text),
                )
            }
            else -> PullToRefreshBox(isRefreshing = state.refreshing, onRefresh = vm::refresh, modifier = Modifier.fillMaxSize()) {
                MovieGrid(state, list, onSheet = { sheet = it }, vm = vm)
            }
        }
        if (state.loading && list != null && state.failure == null) {
            LinearProgressIndicator(Modifier.fillMaxWidth().align(Alignment.TopCenter))
        }
        SnackbarHost(snackbar, Modifier.align(Alignment.BottomCenter))
    }

    if (sheet != null && list != null) {
        FilterSheet(sheet!!, state.filters, list, vm, onDismiss = { sheet = null })
    }
}

@Composable
private fun MovieGrid(state: MoviesState, list: MovieList, onSheet: (Sheet) -> Unit, vm: MoviesViewModel) {
    val shell = LocalShell.current
    // At a large font size three columns get too narrow for the titles.
    val columns = if (LocalDensity.current.fontScale >= 1.3f) 2 else 3
    val f = state.filters
    LazyVerticalGrid(
        columns = GridCells.Fixed(columns),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 24.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
        modifier = Modifier.fillMaxSize(),
    ) {
        item(span = { GridItemSpan(maxLineSpan) }, key = "filters") {
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    StatusChip(stringResource(R.string.status_all), list.counts["all"] ?: 0, f.status == "all") { vm.setStatus("all") }
                    for (s in MOVIE_STATUSES) {
                        StatusChip(statusLabel(s), list.counts[s] ?: 0, f.status == s) { vm.setStatus(s) }
                    }
                }
                Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    DropChip(
                        label = if (f.kind == "all") stringResource(R.string.kind_label) else kindLabel(f.kind),
                        on = f.kind != "all",
                        icon = null,
                        description = stringResource(R.string.kind_filter),
                    ) { onSheet(Sheet.KIND) }
                    // Only for someone who can open a server's library, or while the filter is on.
                    if (list.hasServers || f.server != "any") {
                        DropChip(
                            label = serverLabel(f.server),
                            on = f.server != "any",
                            icon = Icons.Outlined.Dns,
                            description = stringResource(R.string.server_filter),
                        ) { onSheet(Sheet.SERVER) }
                    }
                    DropChip(
                        label = sortLabel(f.sort),
                        on = false,
                        icon = Icons.AutoMirrored.Filled.Sort,
                        description = stringResource(R.string.sort_title),
                    ) { onSheet(Sheet.SORT) }
                }
            }
        }
        if (list.items.isEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }, key = "nothing") {
                val text = when {
                    f.server != "any" && (list.counts["all"] ?: 0) == 0 -> R.string.server_nothing
                    f.kind != "all" && (list.counts["all"] ?: 0) == 0 -> R.string.kind_empty
                    else -> R.string.list_nothing_text
                }
                MessageState(
                    icon = Icons.Outlined.Tune,
                    title = stringResource(R.string.list_nothing),
                    text = stringResource(text),
                    modifier = Modifier.height(360.dp),
                    action = { OutlinedButton(onClick = vm::showAll) { Text(stringResource(R.string.show_all)) } },
                )
            }
        }
        items(list.items, key = { it.id }) { movie ->
            MovieCard(movie, onClick = { shell.openMovie(movie.id) })
        }
    }
}

@Composable
private fun StatusChip(label: String, count: Int, selected: Boolean, onClick: () -> Unit) {
    FilterChip(
        selected = selected,
        onClick = onClick,
        label = { Text("$label  $count") },
        leadingIcon = if (selected) {
            { Icon(Icons.Filled.Check, contentDescription = null, Modifier.size(FilterChipDefaults.IconSize)) }
        } else {
            null
        },
    )
}

@Composable
private fun DropChip(label: String, on: Boolean, icon: androidx.compose.ui.graphics.vector.ImageVector?, description: String, onClick: () -> Unit) {
    FilterChip(
        selected = on,
        onClick = onClick,
        label = { Text(label) },
        leadingIcon = icon?.let { { Icon(it, contentDescription = null, Modifier.size(FilterChipDefaults.IconSize)) } },
        trailingIcon = { Icon(Icons.Filled.ArrowDropDown, contentDescription = null, Modifier.size(FilterChipDefaults.IconSize)) },
        modifier = Modifier.semantics { contentDescription = "$description: $label" },
    )
}

@Composable
private fun MovieCard(movie: MovieListItem, onClick: () -> Unit) {
    val status = statusLabel(movie.entry.status)
    val rating = movie.entry.rating?.let(::formatRating)
    val description = buildList {
        add(movie.title)
        movie.year?.let { add(it.toString()) }
        add(status)
        rating?.let { add(stringResourceText(R.string.my_rating, it)) }
        if (movie.onServer) add(stringResourceText(R.string.on_server))
    }.joinToString(", ")
    Column(
        Modifier.clip(RoundedCornerShape(10.dp)).clickable(onClick = onClick)
            .clearAndSetSemantics {
                contentDescription = description
                role = Role.Button
            },
    ) {
        Box {
            Poster(movie)
            if (movie.onServer) {
                Box(
                    Modifier.align(Alignment.TopEnd).padding(6.dp).clip(RoundedCornerShape(6.dp))
                        .background(Color.Black.copy(alpha = 0.6f)).padding(3.dp),
                ) {
                    Icon(Icons.Outlined.Dns, contentDescription = null, tint = Color(0xFFFFB91F), modifier = Modifier.size(16.dp))
                }
            }
        }
        Spacer(Modifier.height(6.dp))
        Text(movie.title, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(
                listOfNotNull(movie.year?.toString()).joinToString(),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            if (rating != null) {
                Text(
                    (if (movie.year != null) " · " else "") + "★ ",
                    style = MaterialTheme.typography.bodySmall,
                    color = LocalExtraColors.current.star,
                )
                Text(rating, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        Spacer(Modifier.height(4.dp))
        StatusPill(movie.entry.status)
    }
}

@Composable
private fun stringResourceText(id: Int, vararg args: Any): String = stringResource(id, *args)

@Composable
private fun Poster(movie: MovieListItem) {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val shape = RoundedCornerShape(10.dp)
    val modifier = Modifier.fillMaxWidth().aspectRatio(2f / 3f).clip(shape).background(MaterialTheme.colorScheme.surfaceVariant)
    val server = session.server
    if (movie.posterPath.isNotEmpty() && server != null) {
        AsyncImage(
            model = server.resolve("api/images/w342${movie.posterPath}")?.toString(),
            imageLoader = container.imageLoader,
            contentDescription = null,
            contentScale = ContentScale.Crop,
            modifier = modifier,
        )
    } else {
        Box(modifier.padding(8.dp), contentAlignment = Alignment.BottomStart) {
            Text(movie.title, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 3)
        }
    }
}

@Composable
fun StatusPill(status: String) {
    val extra = LocalExtraColors.current
    val color = when (status) {
        "planning" -> extra.planning
        "watching" -> extra.watching
        "completed" -> extra.completed
        "dropped" -> extra.dropped
        else -> extra.paused
    }
    Row(
        Modifier.border(1.dp, color.copy(alpha = 0.6f), RoundedCornerShape(6.dp)).padding(horizontal = 6.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(7.dp).clip(CircleShape).background(color))
        Spacer(Modifier.size(5.dp))
        Text(statusLabel(status), style = MaterialTheme.typography.labelSmall, color = color, maxLines = 1)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun FilterSheet(sheet: Sheet, f: MovieFilters, list: MovieList, vm: MoviesViewModel, onDismiss: () -> Unit) {
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            when (sheet) {
                Sheet.KIND -> {
                    SheetTitle(stringResource(R.string.kind_label))
                    for (k in listOf("all") + KINDS) {
                        val n = list.kindCounts[k] ?: 0
                        Option(
                            label = if (k == "all") stringResource(R.string.kind_all) else kindLabel(k),
                            sub = pluralStringResource(R.plurals.titles, n, n),
                            selected = f.kind == k,
                        ) {
                            vm.setKind(k)
                            onDismiss()
                        }
                    }
                }
                Sheet.SERVER -> {
                    SheetTitle(stringResource(R.string.server_filter))
                    for (s in SERVER_FILTERS) {
                        Option(serverLabel(s), null, f.server == s) {
                            vm.setServer(s)
                            onDismiss()
                        }
                    }
                }
                Sheet.SORT -> {
                    SheetTitle(stringResource(R.string.sort_title))
                    for (s in SORTS) {
                        Option(sortLabel(s), null, f.sort == s) {
                            vm.setSort(s)
                            onDismiss()
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun SheetTitle(text: String) {
    Text(text, style = MaterialTheme.typography.titleMedium, modifier = Modifier.padding(horizontal = 24.dp, vertical = 8.dp))
}

/** One choice of a sheet: a radio button and its label, the whole row tappable. */
@Composable
fun Option(label: String, sub: String?, selected: Boolean, onClick: () -> Unit) {
    ListItem(
        headlineContent = { Text(label) },
        supportingContent = sub?.let { { Text(it) } },
        leadingContent = { RadioButton(selected = selected, onClick = null) },
        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
        modifier = Modifier.selectable(selected = selected, role = Role.RadioButton, onClick = onClick),
    )
}

@Composable
fun statusLabel(status: String): String = stringResource(
    when (status) {
        "planning" -> R.string.status_planning
        "watching" -> R.string.status_watching
        "completed" -> R.string.status_completed
        "dropped" -> R.string.status_dropped
        else -> R.string.status_paused
    },
)

@Composable
fun kindLabel(kind: String): String = stringResource(
    when (kind) {
        "live_action" -> R.string.kind_live_action
        "animation" -> R.string.kind_animation
        "anime" -> R.string.kind_anime
        "documentary" -> R.string.kind_documentary
        else -> R.string.kind_all
    },
)

@Composable
fun serverLabel(filter: String): String = stringResource(
    when (filter) {
        "yes" -> R.string.server_yes
        "no" -> R.string.server_no
        else -> R.string.server_any
    },
)

@Composable
fun sortLabel(sort: String): String = stringResource(
    when (sort) {
        "title" -> R.string.sort_by_title
        "year" -> R.string.sort_by_year
        "rating" -> R.string.sort_by_rating
        else -> R.string.sort_added
    },
)

/** 7.5 → "7.5", 8.0 → "8". */
fun formatRating(r: Double): String = if (r % 1.0 == 0.0) r.toInt().toString() else r.toString()
