package io.github.selfhostery.framepage.ui.library

import android.content.res.Resources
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
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ListCounts
import io.github.selfhostery.framepage.data.api.MovieList
import io.github.selfhostery.framepage.data.api.MovieLibraryItem
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.MessageState
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.theme.LocalExtraColors

val MOVIE_STATUSES = listOf("planning", "watching", "completed", "dropped")
val SERIES_STATUSES = listOf("planning", "watching", "paused", "completed", "dropped")
/** A book's or a manga's statuses: the series' five codes, named for reading (Want to read, Reading, Paused, Read, Dropped). */
val BOOK_STATUSES = SERIES_STATUSES
/** The categories of movies and series, in the server's order (each title type has its own set; these two share one). */
val CATEGORIES = listOf("live_action", "animation", "anime", "documentary")
/** The categories of books, in the server's order. */
val BOOK_CATEGORIES = listOf("fiction", "non_fiction", "light_novel")

/** The categories of manga, in the server's order. */
val MANGA_CATEGORIES = listOf("manga", "manhwa", "manhua", "manfra", "oel_manga")

/** The categories of a title type (`movie`, `series`, `book`, `manga`). */
fun categoriesOf(type: String): List<String> = when (type) {
    "book" -> BOOK_CATEGORIES
    "manga" -> MANGA_CATEGORIES
    else -> CATEGORIES
}

/** Whether a type of title is read, and its statuses named so (Want to read, Reading, Read): a book or a manga. */
fun isReadType(type: String): Boolean = type == "book" || type == "manga"
val SORTS = listOf("added", "title", "year", "rating")
val SERVER_FILTERS = listOf("any", "yes", "no")

@Composable
fun MoviesScreen(vm: MoviesViewModel) {
    ListScreen(
        vm = vm,
        emptyIcon = Icons.Outlined.Movie,
        emptyTitle = R.string.library_empty_title,
        emptyText = R.string.library_empty_text,
    ) { state, list, onSheet -> MovieGrid(state, list, onSheet, vm) }
}

/**
 * A list of the Library: the error with "Try again", the empty list, pull to
 * refresh and the filter sheets; [content] draws the list with its filters.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun <L : ListCounts> ListScreen(
    vm: ListViewModel<L>,
    emptyIcon: androidx.compose.ui.graphics.vector.ImageVector,
    emptyTitle: Int,
    emptyText: Int,
    content: @Composable (ListState<L>, L, (FilterSheet) -> Unit) -> Unit,
) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    var sheet by rememberSaveable { mutableStateOf<FilterSheet?>(null) }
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
            // Pulled to see the titles added on the website.
            list.total == 0 -> PullToRefreshBox(isRefreshing = state.refreshing, onRefresh = vm::refresh, modifier = Modifier.fillMaxSize()) {
                MessageState(icon = emptyIcon, title = stringResource(emptyTitle), text = stringResource(emptyText))
            }
            else -> PullToRefreshBox(isRefreshing = state.refreshing, onRefresh = vm::refresh, modifier = Modifier.fillMaxSize()) {
                content(state, list) { sheet = it }
            }
        }
        if (state.loading && list != null && state.failure == null) {
            LinearProgressIndicator(Modifier.fillMaxWidth().align(Alignment.TopCenter))
        }
        SnackbarHost(snackbar, Modifier.align(Alignment.BottomCenter))
    }

    if (sheet != null && list != null) {
        FilterSheetView(sheet!!, state.filters, list, vm, onDismiss = { sheet = null })
    }
}

@Composable
private fun MovieGrid(state: MoviesState, list: MovieList, onSheet: (FilterSheet) -> Unit, vm: MoviesViewModel) {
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
            ListFilters(MOVIE_STATUSES, f, list, vm, onSheet)
        }
        if (list.items.isEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }, key = "nothing") { NothingMatches(f, list, vm) }
        }
        items(list.items, key = { it.id }) { movie ->
            MovieCard(movie, onClick = { shell.openMovie(movie.id) })
        }
    }
}

@Composable
private fun MovieCard(movie: MovieLibraryItem, onClick: () -> Unit) {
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
private fun Poster(movie: MovieLibraryItem) = PosterImage(movie.posterPath, movie.title)

/** A status as a small chip; [book]: named for reading (Reading, Read). */
@Composable
fun StatusPill(status: String, book: Boolean = false) {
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
        Text(statusLabel(status, book), style = MaterialTheme.typography.labelSmall, color = color, maxLines = 1)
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

/** The text of a status; a book's are named for reading (the codes are the series'). */
fun statusRes(status: String, book: Boolean = false): Int = if (book) {
    when (status) {
        "planning" -> R.string.status_book_planning
        "watching" -> R.string.status_book_watching
        "completed" -> R.string.status_book_completed
        "dropped" -> R.string.status_book_dropped
        else -> R.string.status_book_paused
    }
} else {
    when (status) {
        "planning" -> R.string.status_planning
        "watching" -> R.string.status_watching
        "completed" -> R.string.status_completed
        "dropped" -> R.string.status_dropped
        else -> R.string.status_paused
    }
}

@Composable
fun statusLabel(status: String, book: Boolean = false): String = stringResource(statusRes(status, book))

fun statusText(res: Resources, status: String, book: Boolean = false): String = res.getString(statusRes(status, book))

@Composable
fun categoryLabel(category: String): String = stringResource(
    when (category) {
        "live_action" -> R.string.category_live_action
        "animation" -> R.string.category_animation
        "anime" -> R.string.category_anime
        "documentary" -> R.string.category_documentary
        "fiction" -> R.string.category_fiction
        "non_fiction" -> R.string.category_non_fiction
        "light_novel" -> R.string.category_light_novel
        "manga" -> R.string.category_manga
        "manhwa" -> R.string.category_manhwa
        "manhua" -> R.string.category_manhua
        "manfra" -> R.string.category_manfra
        "oel_manga" -> R.string.category_oel_manga
        else -> R.string.category_all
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
