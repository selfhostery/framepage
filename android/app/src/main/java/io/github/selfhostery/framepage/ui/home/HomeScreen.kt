package io.github.selfhostery.framepage.ui.home

import io.github.selfhostery.framepage.ui.library.statusLabel
import io.github.selfhostery.framepage.ui.library.StatusPill
import io.github.selfhostery.framepage.data.api.BookLibraryItem
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.Book
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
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
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material.icons.outlined.PlayCircle
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.Tv
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.annotation.DrawableRes
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.MovieLibraryItem
import io.github.selfhostery.framepage.data.api.SeriesLibraryItem
import io.github.selfhostery.framepage.data.api.Account
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.Logo
import io.github.selfhostery.framepage.ui.common.MessageState
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.series.EpisodeTick
import io.github.selfhostery.framepage.ui.series.ProgressLine
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.shell.ScreenTitle
import io.github.selfhostery.framepage.ui.shell.TopRow
import io.github.selfhostery.framepage.ui.title.PlexProgress

/**
 * Home: Continue watching (the movies and the series the user is watching
 * and the books they are reading, the last action first, each type's block
 * as soon as it comes). A new user
 * gets a welcome with the first steps; a user with a library but nothing in
 * progress, a short note with the way to the Library.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun HomeScreen(vm: HomeViewModel) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val account = session.account ?: return
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        TopRow { ScreenTitle(stringResource(R.string.nav_home), Modifier.weight(1f).semantics { heading() }) }
        val failure = state.failure
        when {
            failure != null -> ErrorState(failure, serverName, onRetry = vm::retry)
            state.newUser -> PullToRefreshBox(isRefreshing = state.refreshing, onRefresh = vm::refresh, modifier = Modifier.fillMaxSize()) {
                Welcome(account, state.plexLinked == false)
            }
            state.nothingStarted -> PullToRefreshBox(isRefreshing = state.refreshing, onRefresh = vm::refresh, modifier = Modifier.fillMaxSize()) {
                NothingStarted(account)
            }
            else -> PullToRefreshBox(isRefreshing = state.refreshing, onRefresh = vm::refresh, modifier = Modifier.fillMaxSize()) {
                ContinueWatching(state, vm)
            }
        }
    }
}

@Composable
private fun ContinueWatching(state: HomeState, vm: HomeViewModel) {
    val shell = LocalShell.current
    LazyColumn(contentPadding = PaddingValues(bottom = 24.dp), modifier = Modifier.fillMaxSize()) {
        item(key = "heading") {
            Text(
                stringResource(R.string.home_continue_watching),
                style = MaterialTheme.typography.titleLarge,
                modifier = Modifier.padding(horizontal = 20.dp, vertical = 4.dp).semantics { heading() },
            )
        }
        state.movies?.let { block ->
            block("movies", R.string.nav_movies, block.list?.items, block.failure, vm::retry, { it.id }) { m: MovieLibraryItem ->
                MovieRow(m) { shell.openMovie(m.id) }
            }
        }
        state.series?.let { block ->
            block("series", R.string.nav_series, block.list?.items, block.failure, vm::retry, { it.id }) { s: SeriesLibraryItem ->
                SeriesRow(
                    s,
                    busy = s.id in state.marking,
                    onOpen = { shell.openSeries(s.id) },
                    onOpenEpisode = { season, episode -> shell.openEpisode(s.id, season, episode) },
                    onTick = { vm.markNext(s) },
                )
            }
        }
        state.books?.let { block ->
            block("books", R.string.nav_books, block.list?.items, block.failure, vm::retry, { it.id }) { b: BookLibraryItem ->
                BookRow(b) { shell.openBook(b.id) }
            }
        }
        state.manga?.let { block ->
            block("manga", R.string.nav_manga, block.list?.items, block.failure, vm::retry, { it.id }) { m: BookLibraryItem ->
                BookRow(m) { shell.openManga(m.id) }
            }
        }
    }
}

/** One type's block: its heading, then its rows, its loading or its error; nothing when it has no title. */
private fun <T : Any> LazyListScope.block(
    key: String,
    title: Int,
    items: List<T>?,
    failure: ApiFailure?,
    onRetry: () -> Unit,
    id: (T) -> String,
    row: @Composable (T) -> Unit,
) {
    if (failure == null && items != null && items.isEmpty()) return
    item(key = "h-$key") {
        Text(
            stringResource(title),
            style = MaterialTheme.typography.titleMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 12.dp, bottom = 4.dp).semantics { heading() },
        )
    }
    when {
        failure != null -> item(key = "e-$key") { BlockFailure(failure, onRetry) }
        items == null -> item(key = "l-$key") { LinearProgressIndicator(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 12.dp)) }
        else -> items(items, key = { "$key-${id(it)}" }) { row(it) }
    }
}

/** A block that couldn't be loaded while the other one could: a line with "Try again". */
@Composable
private fun BlockFailure(failure: ApiFailure, onRetry: () -> Unit) {
    val text = when (failure) {
        ApiFailure.Offline -> stringResource(R.string.error_offline_title)
        ApiFailure.Unreachable -> stringResource(R.string.error_unreachable_title)
        else -> stringResource(R.string.error_server_title)
    }
    Row(Modifier.fillMaxWidth().padding(horizontal = 20.dp), verticalAlignment = Alignment.CenterVertically) {
        Text(text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error, modifier = Modifier.weight(1f))
        TextButton(onClick = onRetry) {
            Icon(Icons.Outlined.Refresh, contentDescription = null, Modifier.size(18.dp))
            Text(stringResource(R.string.retry), modifier = Modifier.padding(start = 6.dp))
        }
    }
}

/** A movie in progress: the poster, the title and year, and how far Plex got when it knows. */
@Composable
private fun MovieRow(m: MovieLibraryItem, onOpen: () -> Unit) {
    val progress = m.serverProgress
    val description = listOfNotNull(
        m.title,
        m.year?.toString(),
        progress?.let { stringResource(R.string.in_plex_percent, it.percent) },
    ).joinToString(", ")
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 8.dp).clip(RoundedCornerShape(12.dp)).clickable(onClick = onOpen)
            .clearAndSetSemantics {
                contentDescription = description
                role = Role.Button
            }
            .padding(horizontal = 8.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        PosterImage(m.posterPath, m.title, Modifier.width(60.dp), corner = 6.dp)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(m.title, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
            m.year?.let { Text(it.toString(), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
            PlexProgress(progress)
        }
        Spacer(Modifier.width(48.dp))
    }
}

/** A book or a manga being read: the cover, the title, the authors or makers and the status in words (Reading). */
@Composable
private fun BookRow(b: BookLibraryItem, onOpen: () -> Unit) {
    val status = statusLabel(b.entry.status, book = true)
    val authors = b.authors.joinToString(", ")
    val description = listOf(b.title, authors, status).filter { it.isNotEmpty() }.joinToString(", ")
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 8.dp).clip(RoundedCornerShape(12.dp)).clickable(onClick = onOpen)
            .clearAndSetSemantics {
                contentDescription = description
                role = Role.Button
            }
            .padding(horizontal = 8.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        PosterImage(b.posterPath, b.title, Modifier.width(60.dp), corner = 6.dp)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(b.title, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
            if (authors.isNotEmpty()) {
                Text(authors, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
            StatusPill(b.entry.status, book = true)
        }
        Spacer(Modifier.width(48.dp))
    }
}

/** A series in progress: the next episode (a link to its page) with its name and the tick for it (with Undo), or "You're up to date". */
@Composable
private fun SeriesRow(s: SeriesLibraryItem, busy: Boolean, onOpen: () -> Unit, onOpenEpisode: (Int, Int) -> Unit, onTick: () -> Unit) {
    val p = s.progress
    val next = p.upNext
    val code = next?.let { stringResource(R.string.episode_code, it.season, it.episode) }
    val name = next?.let { it.name ?: stringResource(R.string.episode_n, it.episode) }
    val count = if (p.aired > 0) {
        pluralStringResource(R.plurals.progress_episodes, p.aired, p.watched, p.aired) +
            (if (p.left > 0) " · " + pluralStringResource(R.plurals.episodes_left, p.left, p.left) else "")
    } else {
        null
    }
    val link = if (next != null && code != null) stringResource(R.string.episode_link, code, name.orEmpty()) else null
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 8.dp).clip(RoundedCornerShape(12.dp)).padding(vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            // The poster is the same link as the title: hidden from the accessibility tree.
            PosterImage(
                s.posterPath, s.title,
                Modifier.padding(start = 8.dp).width(60.dp).clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen).clearAndSetSemantics { },
                corner = 6.dp,
            )
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    s.title,
                    style = MaterialTheme.typography.titleSmall,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable(onClick = onOpen).semantics { role = Role.Button },
                )
                if (next != null && link != null) {
                    Text(
                        "$code · $name",
                        style = MaterialTheme.typography.bodyMedium,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable { onOpenEpisode(next.season, next.episode) }
                            .clearAndSetSemantics {
                                contentDescription = link
                                role = Role.Button
                            },
                    )
                } else {
                    Text(stringResource(R.string.up_to_date), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                if (p.aired > 0) ProgressLine(p.watched, p.aired)
                count?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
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

/** A new user's Home: what Framepage is for and the first steps; connecting Plex only while none is connected. */
@Composable
private fun Welcome(account: Account, offerPlex: Boolean) {
    val shell = LocalShell.current
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val only = account.onlyType
    // With books or manga and another type, the texts name them too; with books and manga alone, they are about reading.
    val books = account.holds("book")
    val manga = account.holds("manga")
    val reads = only == null && (books || manga)
    val readsOnly = reads && !account.holds("movie") && !account.holds("series")
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = 16.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
            Logo(52)
            Text(stringResource(R.string.home_welcome_title), style = MaterialTheme.typography.titleLarge, modifier = Modifier.semantics { heading() })
        }
        Text(
            stringResource(
                when (only) {
                    "movie" -> R.string.home_welcome_text_movies
                    "series" -> R.string.home_welcome_text_series
                    "book" -> R.string.home_welcome_text_books
                    "manga" -> R.string.home_welcome_text_manga
                    else -> when {
                        readsOnly -> R.string.home_welcome_text_reads
                        reads -> R.string.home_welcome_text_with_books
                        else -> R.string.home_welcome_text
                    }
                },
            ),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Step(
            1,
            stringResource(
                when (only) {
                    "movie" -> R.string.home_step_find_title_movies
                    "series" -> R.string.home_step_find_title_series
                    "book" -> R.string.home_step_find_title_books
                    "manga" -> R.string.home_step_find_title_manga
                    else -> when {
                        readsOnly -> R.string.home_step_find_title_reads
                        books && manga -> R.string.home_step_find_title_with_books_manga
                        books -> R.string.home_step_find_title_with_books
                        reads -> R.string.home_step_find_title_with_manga
                        else -> R.string.home_step_find_title
                    }
                },
            ),
            stringResource(
                when {
                    only == "book" || only == "manga" || readsOnly -> R.string.home_step_find_text_books
                    reads && books && manga -> R.string.home_step_find_text_with_books_manga
                    reads && books -> R.string.home_step_find_text_with_books
                    reads -> R.string.home_step_find_text_with_manga
                    else -> R.string.home_step_find_text
                },
            ),
        ) {
            PrimaryButton(stringResource(R.string.home_step_find_action), onClick = shell.openSearch, icon = Icons.Filled.Search, modifier = Modifier.fillMaxWidth())
        }
        if (offerPlex) {
            Step(2, stringResource(R.string.home_step_plex_title), stringResource(R.string.home_step_plex_text), titleIcon = R.drawable.ic_plex) {
                OutlinedButton(
                    onClick = { session.server?.let { container.browser.open(context, it.resolve("settings/media").toString()) } },
                    modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                ) {
                    Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null, Modifier.size(20.dp))
                    Text(stringResource(R.string.open_in_browser), modifier = Modifier.padding(start = 8.dp))
                }
            }
        }
    }
}

@Composable
private fun Step(n: Int, title: String, text: String, @DrawableRes titleIcon: Int? = null, action: @Composable () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).background(MaterialTheme.colorScheme.surfaceContainer)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(16.dp)).padding(16.dp),
        horizontalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Box(
            Modifier.size(32.dp).clip(CircleShape).background(MaterialTheme.colorScheme.surfaceVariant).clearAndSetSemantics {},
            contentAlignment = Alignment.Center,
        ) {
            Text(n.toString(), style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.primary)
        }
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Row(Modifier.semantics(mergeDescendants = true) { heading() }, verticalAlignment = Alignment.CenterVertically) {
                if (titleIcon != null) Icon(painterResource(titleIcon), contentDescription = null, tint = Color.Unspecified, modifier = Modifier.padding(end = 8.dp).size(18.dp))
                Text(title, style = MaterialTheme.typography.titleSmall)
            }
            Text(text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            action()
        }
    }
}

/** A library, but nothing Watching: a short note and the way to the library pages of the types in the user's library. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun NothingStarted(account: Account) {
    val shell = LocalShell.current
    val movies = account.holds("movie")
    val series = account.holds("series")
    val books = account.holds("book")
    val manga = account.holds("manga")
    MessageState(
        icon = Icons.Outlined.PlayCircle,
        title = stringResource(R.string.home_continue_watching),
        text = stringResource(
            when {
                (books || manga) && (movies || series) -> R.string.home_nothing_started_mixed
                books && manga -> R.string.home_nothing_started_reads
                manga -> R.string.home_nothing_started_manga
                books -> R.string.home_nothing_started_books
                movies && series -> R.string.home_nothing_started
                movies -> R.string.home_nothing_started_movies
                else -> R.string.home_nothing_started_series
            },
        ),
        action = {
            // Three buttons don't fit a narrow phone in one row.
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterHorizontally), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (movies) {
                    OutlinedButton(onClick = { shell.chooseSection(LibrarySection.MOVIES) }, modifier = Modifier.heightIn(min = 48.dp)) {
                        Icon(Icons.Outlined.Movie, contentDescription = null, Modifier.size(20.dp))
                        Text(stringResource(R.string.nav_movies), modifier = Modifier.padding(start = 8.dp))
                    }
                }
                if (series) {
                    OutlinedButton(onClick = { shell.chooseSection(LibrarySection.SERIES) }, modifier = Modifier.heightIn(min = 48.dp)) {
                        Icon(Icons.Outlined.Tv, contentDescription = null, Modifier.size(20.dp))
                        Text(stringResource(R.string.nav_series), modifier = Modifier.padding(start = 8.dp))
                    }
                }
                if (books) {
                    OutlinedButton(onClick = { shell.chooseSection(LibrarySection.BOOKS) }, modifier = Modifier.heightIn(min = 48.dp)) {
                        Icon(Icons.Outlined.Book, contentDescription = null, Modifier.size(20.dp))
                        Text(stringResource(R.string.nav_books), modifier = Modifier.padding(start = 8.dp))
                    }
                }
                if (manga) {
                    OutlinedButton(onClick = { shell.chooseSection(LibrarySection.MANGA) }, modifier = Modifier.heightIn(min = 48.dp)) {
                        Icon(Icons.AutoMirrored.Outlined.MenuBook, contentDescription = null, Modifier.size(20.dp))
                        Text(stringResource(R.string.nav_manga), modifier = Modifier.padding(start = 8.dp))
                    }
                }
            }
        },
    )
}
