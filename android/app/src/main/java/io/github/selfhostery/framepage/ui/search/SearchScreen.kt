package io.github.selfhostery.framepage.ui.search

import androidx.compose.foundation.BorderStroke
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
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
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
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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
import androidx.compose.ui.platform.LocalContext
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
import io.github.selfhostery.framepage.ui.people.PersonPhoto
import io.github.selfhostery.framepage.ui.people.departmentName
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.shell.TopRow

private val TYPES = listOf(
    "all" to R.string.search_all,
    "movie" to R.string.search_movies,
    "series" to R.string.search_series,
    "book" to R.string.search_books,
    "manga" to R.string.search_manga,
    "person" to R.string.search_people,
)

/** A section's heading and its "All movies →", by type. */
private val SECTIONS = mapOf(
    "movie" to (R.string.search_movies to R.string.search_all_movies),
    "series" to (R.string.search_series to R.string.search_all_series),
    "book" to (R.string.search_books to R.string.search_all_books),
    "manga" to (R.string.search_manga to R.string.search_all_manga),
    "person" to (R.string.search_people to R.string.search_all_people),
)

/**
 * The Search tab: the field, All · Movies · Series · Books · Manga · People (every
 * tab always: search finds every type, whatever the library holds), and the
 * server's ranked results: on All the top result, then a section per type
 * (four rows, and "All movies →" to the tab when it found more).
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

    val open: (SearchItem) -> Unit = { item ->
        focus.clearFocus()
        if (item.isPerson) shell.openPerson(item.id, item.name) else shell.openTitle(item.type, item.id, item.title, item.entry == null)
    }
    val account = session.account
    // The hint names what can be found: everything, books (or manga) alone on their tab or when they are the only
    // type; with manga in the library, the general hint and the field's name name them too.
    // The tab chosen comes before the library's only type.
    val onBooks = state.type == "book" || (state.type != "manga" && account?.onlyType == "book")
    val onManga = state.type == "manga" || (state.type != "book" && account?.onlyType == "manga")
    val withManga = account?.holds("manga") == true

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        val searchLabel = stringResource(if (withManga) R.string.search_label_with_manga else R.string.search_label)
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
                                onManga -> R.string.search_hint_manga
                                withManga -> R.string.search_hint_with_manga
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
        // Five tabs don't fit a phone's width as a segmented control: chips that scroll sideways, the chosen one kept in view.
        val tabs = rememberScrollState()
        Row(
            Modifier.fillMaxWidth().horizontalScroll(tabs).padding(horizontal = 16.dp, vertical = 4.dp)
                .selectableGroup().semantics { contentDescription = typeLabel },
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            TYPES.forEach { (type, label) -> TypeTab(stringResource(label), state.type == type) { vm.setType(type) } }
        }
        Box(Modifier.fillMaxSize()) {
            Results(state, session.account?.adminView == true, session.server?.let(ServerAddress::display).orEmpty(), vm, open, { session.account?.holds(it) != false }) { addFor = it }
        }
    }

    addFor?.let { item ->
        StatusSheet(
            title = stringResource(R.string.add_to_library),
            subtitle = item.title,
            statuses = when {
                item.isSeries -> SERIES_STATUSES
                item.isRead -> BOOK_STATUSES
                else -> MOVIE_STATUSES
            },
            current = null,
            onChoose = { status -> vm.add(item, status) },
            onDismiss = { addFor = null },
            book = item.isRead,
        )
    }
}

@Composable
private fun Results(
    state: SearchState,
    admin: Boolean,
    server: String,
    vm: SearchViewModel,
    open: (SearchItem) -> Unit,
    // A title of a type the library doesn't hold has no quick Add: its page asks first and turns the type on.
    holds: (String) -> Boolean,
    onAdd: (SearchItem) -> Unit,
) {
    val view = state.view
    val all = state.type == "all"
    val searching = state.mainPending || state.booksPending || state.mangaPending
    val found = view != null && (view.top != null || view.sections.isNotEmpty())
    @Composable
    fun Row(item: SearchItem) = if (item.isPerson) {
        PersonRow(item, onOpen = { open(item) })
    } else {
        ResultRow(item, holds(item.type), adding = item.id in state.adding, onOpen = { open(item) }, onAdd = { onAdd(item) })
    }
    when {
        state.query.isBlank() -> MessageState(
            icon = Icons.Filled.Search,
            title = stringResource(R.string.search_start_title),
            text = stringResource(R.string.search_start_text),
        )
        state.failure != null -> ErrorState(state.failure, server, onRetry = vm::retry)
        !found && !searching && !state.partial && !state.openLibraryBusy && !state.anilistBusy && !state.noKey -> MessageState(
            icon = Icons.Outlined.SearchOff,
            title = stringResource(R.string.search_nothing_title),
            text = stringResource(R.string.search_nothing_text),
        )
        else -> LazyColumn(Modifier.fillMaxSize()) {
            view?.top?.let { top ->
                item(key = "h-top") { Section(stringResource(R.string.search_top)) }
                item(key = "top-" + top.id) { Row(top) }
            }
            view?.sections.orEmpty().forEach { section ->
                val (heading, more) = SECTIONS[section.type] ?: return@forEach
                if (all) item(key = "h-" + section.type) { Section(stringResource(heading)) }
                items(section.items, key = { section.type + "-" + it.id }) { Row(it) }
                if (all && section.more) {
                    item(key = "more-" + section.type) {
                        TextButton(onClick = { vm.setType(section.type) }, modifier = Modifier.padding(horizontal = 8.dp)) {
                            Text(stringResource(more))
                        }
                    }
                }
            }
            when {
                searching -> item(key = "searching") { Searching() }
                state.partial -> item(key = "partial") { Banner(Icons.Outlined.Info, stringResource(R.string.search_partial), error = false, modifier = Modifier.padding(16.dp)) }
                state.openLibraryBusy -> item(key = "busy") { Banner(Icons.Outlined.Info, stringResource(R.string.search_books_busy), error = false, modifier = Modifier.padding(16.dp)) }
                state.anilistBusy -> item(key = "busy-manga") { Banner(Icons.Outlined.Info, stringResource(R.string.search_manga_busy), error = false, modifier = Modifier.padding(16.dp)) }
                !found -> item(key = "nothing") {
                    MessageState(
                        icon = Icons.Outlined.SearchOff,
                        title = stringResource(R.string.search_nothing_title),
                        text = stringResource(R.string.search_nothing_text),
                        modifier = Modifier.heightIn(max = 360.dp),
                    )
                }
            }
            if (state.noKey && admin && !state.mainPending) {
                item(key = "no-key") { Banner(Icons.Outlined.Info, stringResource(R.string.search_no_key_admin), error = false, modifier = Modifier.padding(16.dp)) }
            }
            item(key = "end") { Spacer(Modifier.size(24.dp)) }
        }
    }
}

/** One of All · Movies · Series · Books · People: a chip chosen like a radio button. */
@Composable
private fun TypeTab(label: String, selected: Boolean, onClick: () -> Unit) {
    Surface(
        shape = RoundedCornerShape(8.dp),
        color = if (selected) MaterialTheme.colorScheme.secondaryContainer else Color.Transparent,
        contentColor = if (selected) MaterialTheme.colorScheme.onSecondaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
        border = if (selected) null else BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
        modifier = Modifier.heightIn(min = 40.dp).selectable(selected = selected, role = Role.RadioButton, onClick = onClick),
    ) {
        Box(Modifier.padding(horizontal = 16.dp, vertical = 10.dp), contentAlignment = Alignment.Center) {
            Text(label, style = MaterialTheme.typography.labelLarge, maxLines = 1)
        }
    }
}

@Composable
private fun Section(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.labelLarge,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 12.dp, bottom = 6.dp).semantics { heading() },
    )
}

/** What a person is, as a search row says it: Actor, Director, Writer, Author (known only from books), Mangaka (only from manga), else the department. */
@Composable
private fun roleOf(p: SearchItem): String? {
    if (p.knownFor.isEmpty()) return null
    val res = LocalContext.current.resources
    return when {
        p.onlyBooks && p.knownFor == "Writing" -> stringResource(R.string.department_author)
        p.onlyManga && p.knownFor == "Writing" -> stringResource(R.string.department_mangaka)
        p.knownFor == "Acting" -> stringResource(R.string.search_role_actor)
        p.knownFor == "Directing" -> stringResource(R.string.search_role_director)
        p.knownFor == "Writing" -> stringResource(R.string.search_role_writer)
        p.knownFor == "Production" -> stringResource(R.string.search_role_producer)
        else -> departmentName(res, p.knownFor)
    }
}

@Composable
private fun PersonRow(p: SearchItem, onOpen: () -> Unit) {
    val sub = listOfNotNull(roleOf(p), p.knownWorks.joinToString(", ").takeIf { it.isNotEmpty() }).joinToString(" · ")
    Row(
        Modifier.fillMaxWidth().heightIn(min = 72.dp).padding(horizontal = 8.dp).clip(RoundedCornerShape(12.dp))
            .clickable(role = Role.Button, onClick = onOpen).padding(8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        PersonPhoto(p.name, p.photoPath.takeIf { it.isNotEmpty() }, Modifier.size(44.dp), round = true)
        Column(Modifier.weight(1f)) {
            Text(p.name, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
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
                Badge(stringResource(R.string.badge_person))
            }
        }
    }
}

@Composable
private fun Badge(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.labelSmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.clip(RoundedCornerShape(6.dp)).background(MaterialTheme.colorScheme.surfaceVariant)
            .padding(horizontal = 6.dp, vertical = 1.dp),
    )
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
            item.isManga -> R.string.badge_manga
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
                    // A book's or a manga's line: its authors or makers, then the year (they have no other title in the row).
                    val first = if (item.isRead) item.authors.joinToString(", ").takeIf { it.isNotEmpty() } else item.originalTitle.takeIf { it.isNotEmpty() && it != item.title }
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
                    Badge(badge)
                }
            }
        }
        Box(Modifier.padding(end = 8.dp)) {
            val entry = item.entry
            when {
                !typeOn -> Unit
                entry != null -> StatusPill(entry.status, book = item.isRead)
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
