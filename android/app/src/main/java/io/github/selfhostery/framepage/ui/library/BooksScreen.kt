package io.github.selfhostery.framepage.ui.library

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.grid.GridCells
import androidx.compose.foundation.lazy.grid.GridItemSpan
import androidx.compose.foundation.lazy.grid.LazyVerticalGrid
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.BookLibraryItem
import io.github.selfhostery.framepage.data.api.BookList
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.theme.LocalExtraColors

/** Library → Books (My books): the covers with the authors, the filters by status and category with their counts, and the sort. */
@Composable
fun BooksScreen(vm: BooksViewModel) {
    ListScreen(
        vm = vm,
        emptyIcon = Icons.Outlined.Book,
        emptyTitle = R.string.books_empty_title,
        emptyText = R.string.books_empty_text,
    ) { state, list, onSheet -> BookGrid(state.filters, list, onSheet, vm) }
}

/** Library → Manga (My manga): as My books, the covers with the makers; the categories are manga, manhwa, manhua, manfra and OEL manga. */
@Composable
fun MangaListScreen(vm: MangaListViewModel) {
    ListScreen(
        vm = vm,
        emptyIcon = Icons.AutoMirrored.Outlined.MenuBook,
        emptyTitle = R.string.manga_empty_title,
        emptyText = R.string.manga_empty_text,
    ) { state, list, onSheet -> BookGrid(state.filters, list, onSheet, vm, manga = true) }
}

@Composable
private fun BookGrid(f: MovieFilters, list: BookList, onSheet: (FilterSheet) -> Unit, vm: ListViewModel<BookList>, manga: Boolean = false) {
    val shell = LocalShell.current
    // At a large font size three columns get too narrow for the titles.
    val columns = if (LocalDensity.current.fontScale >= 1.3f) 2 else 3
    LazyVerticalGrid(
        columns = GridCells.Fixed(columns),
        contentPadding = PaddingValues(start = 16.dp, end = 16.dp, bottom = 24.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
        modifier = Modifier.fillMaxSize(),
    ) {
        item(span = { GridItemSpan(maxLineSpan) }, key = "filters") {
            ListFilters(BOOK_STATUSES, f, list, vm, onSheet, book = true)
        }
        if (list.items.isEmpty()) {
            item(span = { GridItemSpan(maxLineSpan) }, key = "nothing") { NothingMatches(f, list, vm, if (manga) R.string.manga_nothing_text else R.string.books_nothing_text) }
        }
        items(list.items, key = { it.id }) { book ->
            BookCard(book, onClick = { shell.openTitle(if (manga) "manga" else "book", book.id, book.title) })
        }
    }
}

/** A book of My books (or a manga of My manga, with its makers): the cover, the title, the authors, the year with my rating, and the status. */
@Composable
private fun BookCard(book: BookLibraryItem, onClick: () -> Unit) {
    val status = statusLabel(book.entry.status, book = true)
    val rating = book.entry.rating?.let(::formatRating)
    val authors = book.authors.joinToString(", ")
    val ratingText = rating?.let { stringResource(R.string.my_rating, it) }
    val description = listOfNotNull(book.title, authors.ifEmpty { null }, book.year?.toString(), status, ratingText).joinToString(", ")
    Column(
        Modifier.clip(RoundedCornerShape(10.dp)).clickable(onClick = onClick)
            .clearAndSetSemantics {
                contentDescription = description
                role = Role.Button
            },
    ) {
        PosterImage(book.posterPath, book.title)
        Spacer(Modifier.height(6.dp))
        Text(book.title, style = MaterialTheme.typography.titleSmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
        if (authors.isNotEmpty()) {
            Text(authors, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(book.year?.toString().orEmpty(), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (rating != null) {
                Text((if (book.year != null) " · " else "") + "★ ", style = MaterialTheme.typography.bodySmall, color = LocalExtraColors.current.star)
                Text(rating, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
        Spacer(Modifier.height(4.dp))
        StatusPill(book.entry.status, book = true)
    }
}

/** Library → Books: the user's books, with the web app's filters (status and category) and sorting. */
class BooksViewModel(
    api: ApiClient,
    session: SessionRepository,
    network: NetworkMonitor,
    language: AppLanguage,
    libraryChanges: LibraryChanges,
) : ListViewModel<BookList>(api, session, network, language, libraryChanges) {
    init {
        start()
    }

    override val categories: List<String> get() = BOOK_CATEGORIES

    override suspend fun fetch(server: FramepageApi, f: MovieFilters, lang: String): BookList =
        server.bookList(status = f.status, category = f.category, sort = f.sort, lang = lang)
}

/** Library → Manga: the user's manga (the same answer as the books' list), with the filters by status and category and the sort. */
class MangaListViewModel(
    api: ApiClient,
    session: SessionRepository,
    network: NetworkMonitor,
    language: AppLanguage,
    libraryChanges: LibraryChanges,
) : ListViewModel<BookList>(api, session, network, language, libraryChanges) {
    init {
        start()
    }

    override val categories: List<String> get() = MANGA_CATEGORIES

    override suspend fun fetch(server: FramepageApi, f: MovieFilters, lang: String): BookList =
        server.bookList(status = f.status, category = f.category, sort = f.sort, lang = lang, type = "manga")
}
