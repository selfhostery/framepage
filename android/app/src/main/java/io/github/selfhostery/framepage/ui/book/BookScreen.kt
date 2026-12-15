package io.github.selfhostery.framepage.ui.book

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.Book
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.TitleCategories
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.admin.CategoriesSheet
import io.github.selfhostery.framepage.ui.admin.adminView
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.library.BOOK_STATUSES
import io.github.selfhostery.framepage.ui.movie.StatusSheet
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.title.AddWithType
import io.github.selfhostery.framepage.ui.title.AddedOn
import io.github.selfhostery.framepage.ui.title.Hero
import io.github.selfhostery.framepage.ui.title.LoadFailure
import io.github.selfhostery.framepage.ui.title.MineFrame
import io.github.selfhostery.framepage.ui.title.Overview
import io.github.selfhostery.framepage.ui.title.PlanningDialog
import io.github.selfhostery.framepage.ui.title.RatingBlock
import io.github.selfhostery.framepage.ui.title.StatusButton
import io.github.selfhostery.framepage.ui.title.TitleLoading
import io.github.selfhostery.framepage.ui.title.TitlePageViewModel
import io.github.selfhostery.framepage.ui.title.TitleState
import io.github.selfhostery.framepage.ui.title.TitleTopActions
import io.github.selfhostery.framepage.ui.title.libraryHoldsType
import kotlinx.coroutines.CoroutineScope

typealias BookState = TitleState<Book>

/** The book page: the book and the user's changes to it (see [TitlePageViewModel]); a status is named for reading. */
class BookViewModel(
    id: String,
    api: ApiClient,
    session: SessionRepository,
    network: NetworkMonitor,
    language: AppLanguage,
    messages: Messages,
    libraryChanges: LibraryChanges,
    appScope: CoroutineScope,
) : TitlePageViewModel<Book>(id, api, session, network, language, messages, libraryChanges, appScope, titleType = "book") {
    init {
        start()
    }

    override suspend fun fetch(server: FramepageApi, lang: String): Book = server.book(id, lang)

    override fun entryOf(title: Book): LibraryEntry? = title.entry

    override fun withEntry(title: Book, entry: LibraryEntry?): Book = title.copy(entry = entry)

    override fun nameOf(title: Book): String = title.title

    override fun withCategories(title: Book, categories: TitleCategories): Book =
        title.copy(categories = categories.categories, categoriesManual = categories.categoriesManual)
}

/**
 * The book page, as the website's: the hero (the cover, the title, the
 * authors — each opens their page —, the year, the categories and the
 * subjects), then Mine (the status named for reading, half stars from 1 to
 * 10, none while Want to read, the date added, removal with Undo), About the
 * book and the link to Open Library. [importing]: opened from Open Library's
 * results, so the first open may wait for the import, and the page says so.
 */
@Composable
fun BookScreen(vm: BookViewModel, title: String?, importing: Boolean, onBack: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }

    val book = state.title
    Box(Modifier.fillMaxSize()) {
        when {
            book != null -> BookContent(book, state, vm)
            state.failure != null -> Column(Modifier.fillMaxSize().statusBarsPadding().padding(top = 56.dp)) {
                LoadFailure(state.failure!!, serverName, "book_not_found", R.string.error_book_not_found, Icons.Outlined.Book, vm::retry)
            }
            else -> TitleLoading(title, importing, stringResource(R.string.book_loading), R.string.book_importing_title)
        }
        // A book when books are turned off can't be changed: no Remove either.
        TitleTopActions(book?.let { "books/${it.id}" }, book?.entry != null && libraryHoldsType("book"), onBack, vm::remove)
    }
    CategoriesSheet(vm.categories)
    if (state.confirmPlanning) {
        PlanningDialog(book?.title.orEmpty(), book?.entry?.rating, vm::confirmPlanning, vm::cancelPlanning, explain = R.string.book_planning_explain)
    }
}

@Composable
private fun BookContent(b: Book, state: BookState, vm: BookViewModel) {
    val container = LocalAppContainer.current
    val context = LocalContext.current
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        Hero(
            b.title, b.originalTitle, b.posterPath, null, listOfNotNull(b.year?.toString()), b.categories, b.subjects,
            categoriesManual = b.categoriesManual,
            onEditCategories = if (adminView()) { { vm.categories.open(b.categories, b.categoriesManual) } } else null,
            byline = if (b.authors.isNotEmpty()) { { Authors(b) } } else null,
        )
        if (libraryHoldsType("book")) MineCard(b, state, vm) else AddWithType(b.id, "book", b.title, b.entry)
        Overview(b.overview, title = R.string.book_about)
        if (b.openLibraryUrl.isNotEmpty()) {
            TextButton(
                onClick = { container.browser.open(context, b.openLibraryUrl) },
                modifier = Modifier.padding(start = 8.dp, top = 16.dp, bottom = 24.dp).heightIn(min = 48.dp),
            ) {
                Text(stringResource(R.string.book_open_open_library), fontWeight = FontWeight.Bold)
                Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null, Modifier.padding(start = 6.dp))
            }
        }
    }
}

/** The authors in the hero, each a link to their page ("Authors: …" for TalkBack). */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Authors(b: Book) {
    val shell = LocalShell.current
    val label = stringResource(R.string.book_authors)
    FlowRow {
        b.authors.forEachIndexed { i, a ->
            Text(
                a.name + if (i < b.authors.lastIndex) "," else "",
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
                color = Color.White,
                modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable(role = Role.Button) { shell.openPerson(a.id, a.name) }
                    .heightIn(min = 32.dp).padding(end = 6.dp, top = 4.dp, bottom = 4.dp)
                    .semantics { contentDescription = "$label: ${a.name}" },
            )
        }
    }
}

/** Mine: the status (a button that opens the sheet, with Remove), my rating (none while Want to read) and the date added; or Add to library. */
@Composable
private fun MineCard(b: Book, state: BookState, vm: BookViewModel) {
    val entry = b.entry
    var sheet by rememberSaveable { mutableStateOf(false) }
    MineFrame {
        if (entry != null) {
            StatusButton(entry.status, book = true) { sheet = true }
            RatingBlock(entry, null, vm::setRating, rateAfter = R.string.book_rate_after_reading)
            AddedOn(entry, LocalConfiguration.current.locales[0])
        } else {
            Text(stringResource(R.string.book_not_in_library), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            PrimaryButton(
                stringResource(if (state.adding) R.string.adding else R.string.add_to_library),
                onClick = { sheet = true },
                busy = state.adding,
                icon = Icons.Filled.Add,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
    if (sheet) {
        StatusSheet(
            title = stringResource(if (entry == null) R.string.add_to_library else R.string.status),
            subtitle = b.title,
            statuses = BOOK_STATUSES,
            current = entry?.status,
            onChoose = { s -> if (entry == null) vm.add(s) else vm.setStatus(s) },
            onDismiss = { sheet = false },
            onRemove = if (entry != null) vm::remove else null,
            book = true,
        )
    }
}
