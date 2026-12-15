package io.github.selfhostery.framepage.ui.search

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.SearchOff
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.SearchItem
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.Banner
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.MessageState
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.library.BOOK_STATUSES
import io.github.selfhostery.framepage.ui.library.MOVIE_STATUSES
import io.github.selfhostery.framepage.ui.library.SERIES_STATUSES
import io.github.selfhostery.framepage.ui.library.StatusPill
import io.github.selfhostery.framepage.ui.movie.StatusSheet
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.shell.TopRow

private val TYPES = listOf("all" to R.string.search_all, "movie" to R.string.search_movies, "series" to R.string.search_series, "book" to R.string.search_books)

/**
 * The Search tab: the field, All · Movies · Series (· Books while the library
 * holds books), and the results of the catalog, then of TMDB (of Open Library
 * on the Books tab).
 */
@Composable
fun SearchScreen(vm: SearchViewModel) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val shell = LocalShell.current
    val focus = LocalFocusManager.current
    var addFor by remember { mutableStateOf<SearchItem?>(null) }
    var query by rememberSaveable { mutableStateOf(state.query) }

    val open: (SearchItem, Boolean) -> Unit = { item, fromTmdb ->
        focus.clearFocus()
        shell.openTitle(item.type, item.id, item.title, fromTmdb)
    }
    val account = session.account
    // The hint names what can be found: books too while the library holds them, books alone on the Books tab or with books the only type.
    val withBooks = account?.holds("book") == true
    val onBooks = withBooks && (state.type == "book" || account?.onlyType == "book")
    val types = TYPES.filter { withBooks || it.first != "book" }

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        val searchLabel = stringResource(if (withBooks) R.string.search_label_with_books else R.string.search_label)
        TopRow {
            TextField(
                value = query,
                onValueChange = {
                    query = it
                    vm.setQuery(it)
                },
                placeholder = {
                    Text(
                        stringResource(
                            when {
                                onBooks -> R.string.search_hint_books
                                withBooks -> R.string.search_hint_with_books
                                else -> R.string.search_hint
                            },
                        ),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                },
                leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
                trailingIcon = if (query.isNotEmpty()) {
                    {
                        IconButton(onClick = {
                            query = ""
                            vm.setQuery("")
                        }) { Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.search_clear)) }
                    }
                } else {
                    null
                },
                singleLine = true,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
                shape = RoundedCornerShape(28.dp),
                colors = TextFieldDefaults.colors(
                    focusedIndicatorColor = Color.Transparent,
                    unfocusedIndicatorColor = Color.Transparent,
                    focusedContainerColor = MaterialTheme.colorScheme.surfaceVariant,
                    unfocusedContainerColor = MaterialTheme.colorScheme.surfaceVariant,
                ),
                modifier = Modifier.weight(1f).padding(start = 16.dp, end = 4.dp, top = 8.dp, bottom = 4.dp)
                    .semantics { contentDescription = searchLabel },
            )
        }
        val typeLabel = stringResource(R.string.search_type)
        SingleChoiceSegmentedButtonRow(
            Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp).semantics { contentDescription = typeLabel },
        ) {
            types.forEachIndexed { i, (type, label) ->
                SegmentedButton(
                    selected = state.type == type,
                    onClick = { vm.setType(type) },
                    shape = SegmentedButtonDefaults.itemShape(i, types.size),
                ) { Text(stringResource(label), maxLines = 1, overflow = TextOverflow.Ellipsis) }
            }
        }
        Box(Modifier.fillMaxSize()) {
            Results(state, withBooks, session.account?.adminView == true, session.server?.let(ServerAddress::display).orEmpty(), vm, open, { session.account?.holds(it) != false }) { addFor = it }
        }
    }

    addFor?.let { item ->
        StatusSheet(
            title = stringResource(R.string.add_to_library),
            subtitle = item.title,
            statuses = when {
                item.isSeries -> SERIES_STATUSES
                item.isBook -> BOOK_STATUSES
                else -> MOVIE_STATUSES
            },
            current = null,
            onChoose = { status -> vm.add(item, status) },
            onDismiss = { addFor = null },
            book = item.isBook,
        )
    }
}

@Composable
private fun Results(
    state: SearchState,
    withBooks: Boolean,
    admin: Boolean,
    server: String,
    vm: SearchViewModel,
    open: (SearchItem, Boolean) -> Unit,
    // A title of a type the library doesn't hold has no quick Add: its page asks first and turns the type on.
    holds: (String) -> Boolean,
    onAdd: (SearchItem) -> Unit,
) {
    val catalog = state.catalog
    val tmdb = state.tmdb
    // Below the catalog: TMDB's titles, or Open Library's books on the Books tab.
    val more = if (state.type == "book") R.string.search_from_openlibrary else R.string.search_from_tmdb
    when {
        state.query.isBlank() -> MessageState(
            icon = Icons.Filled.Search,
            title = stringResource(R.string.search_start_title),
            text = stringResource(if (withBooks) R.string.search_start_text_with_books else R.string.search_start_text),
        )
        state.failure != null -> ErrorState(state.failure, server, onRetry = vm::retry)
        catalog != null && catalog.isEmpty() && tmdb != null && tmdb.isEmpty() && !state.tmdbFailed && !state.noKey && !state.tmdbPending -> MessageState(
            icon = Icons.Outlined.SearchOff,
            title = stringResource(R.string.search_nothing_title),
            text = stringResource(R.string.search_nothing_text),
        )
        else -> LazyColumn(Modifier.fillMaxSize()) {
            if (!catalog.isNullOrEmpty()) {
                item(key = "h-catalog") { Section(stringResource(R.string.search_in_catalog)) }
                items(catalog, key = { "c-" + it.id }) { item ->
                    ResultRow(item, holds(item.type), adding = item.id in state.adding, onOpen = { open(item, false) }, onAdd = { onAdd(item) })
                }
            }
            if (catalog == null || state.catalogPending && catalog.isEmpty()) {
                item(key = "searching") { Searching() }
            } else if (state.tmdbPending) {
                item(key = "h-tmdb") { Section(stringResource(more), busy = true) }
            } else if (state.tmdbFailed) {
                item(key = "partial") { Banner(Icons.Outlined.Info, stringResource(R.string.search_partial), error = false, modifier = Modifier.padding(16.dp)) }
            } else if (!tmdb.isNullOrEmpty()) {
                item(key = "h-tmdb") { Section(stringResource(more)) }
                items(tmdb, key = { "t-" + it.id }) { item ->
                    ResultRow(item, holds(item.type), adding = item.id in state.adding, onOpen = { open(item, true) }, onAdd = { onAdd(item) })
                }
            } else if (catalog.isEmpty()) {
                item(key = "nothing") {
                    MessageState(
                        icon = Icons.Outlined.SearchOff,
                        title = stringResource(R.string.search_nothing_title),
                        text = stringResource(R.string.search_nothing_text),
                        modifier = Modifier.heightIn(max = 360.dp),
                    )
                }
            }
            if (state.noKey && admin && !state.tmdbPending) {
                item(key = "no-key") { Banner(Icons.Outlined.Info, stringResource(R.string.search_no_key_admin), error = false, modifier = Modifier.padding(16.dp)) }
            }
            item(key = "end") { Spacer(Modifier.size(24.dp)) }
        }
    }
}

@Composable
private fun Section(text: String, busy: Boolean = false) {
    Row(
        Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(
            text,
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.semantics { heading() },
        )
        if (busy) {
            val searching = stringResource(R.string.search_searching)
            CircularProgressIndicator(Modifier.size(16.dp).semantics { contentDescription = searching }, strokeWidth = 2.dp)
        }
    }
}

@Composable
private fun Searching() {
    Row(Modifier.fillMaxWidth().padding(24.dp), horizontalArrangement = Arrangement.Center, verticalAlignment = Alignment.CenterVertically) {
        CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp)
        Spacer(Modifier.width(10.dp))
        Text(stringResource(R.string.search_searching), color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

@Composable
private fun ResultRow(item: SearchItem, typeOn: Boolean, adding: Boolean, onOpen: () -> Unit, onAdd: () -> Unit) {
    val badge = stringResource(
        when {
            item.isSeries -> R.string.badge_series
            item.isBook -> R.string.badge_book
            else -> R.string.badge_movie
        },
    )
    Row(
        Modifier.fillMaxWidth().heightIn(min = 72.dp).padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            Modifier.weight(1f).clip(RoundedCornerShape(12.dp)).clickable(role = Role.Button, onClick = onOpen).padding(8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            PosterImage(item.posterPath, item.title, Modifier.width(44.dp), size = "w92", corner = 6.dp)
            Column(Modifier.weight(1f)) {
                Text(item.title, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    // A book's line: its authors, then the year (a book has no other title).
                    val first = if (item.isBook) item.authors.joinToString(", ").takeIf { it.isNotEmpty() } else item.originalTitle.takeIf { it.isNotEmpty() && it != item.title }
                    val sub = listOfNotNull(first, item.year?.toString()).joinToString(" · ")
                    if (sub.isNotEmpty()) {
                        Text(
                            sub,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false),
                        )
                    }
                    Text(
                        badge,
                        style = MaterialTheme.typography.labelSmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.clip(RoundedCornerShape(6.dp)).background(MaterialTheme.colorScheme.surfaceVariant)
                            .padding(horizontal = 6.dp, vertical = 1.dp),
                    )
                }
            }
        }
        Box(Modifier.padding(end = 8.dp)) {
            val entry = item.entry
            when {
                !typeOn -> Unit
                entry != null -> StatusPill(entry.status, book = item.isBook)
                adding -> {
                    val label = stringResource(R.string.adding)
                    CircularProgressIndicator(Modifier.padding(12.dp).size(20.dp).semantics { contentDescription = label }, strokeWidth = 2.dp)
                }
                else -> {
                    val label = stringResource(R.string.add_named, item.title)
                    FilledTonalButton(
                        onClick = onAdd,
                        modifier = Modifier.heightIn(min = 48.dp).semantics { contentDescription = label },
                    ) {
                        Icon(Icons.Filled.Add, contentDescription = null, Modifier.size(18.dp))
                        Spacer(Modifier.width(4.dp))
                        Text(stringResource(R.string.add))
                    }
                }
            }
        }
    }
}
