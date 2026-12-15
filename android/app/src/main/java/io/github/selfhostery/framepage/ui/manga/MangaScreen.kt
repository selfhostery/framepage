package io.github.selfhostery.framepage.ui.manga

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
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.filled.Add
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
import androidx.compose.ui.res.pluralStringResource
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
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.Manga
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

typealias MangaState = TitleState<Manga>

/** The manga page: the manga and the user's changes to it (see [TitlePageViewModel]); a status is named for reading. */
class MangaViewModel(
    id: String,
    api: ApiClient,
    session: SessionRepository,
    network: NetworkMonitor,
    language: AppLanguage,
    messages: Messages,
    libraryChanges: LibraryChanges,
    appScope: CoroutineScope,
) : TitlePageViewModel<Manga>(id, api, session, network, language, messages, libraryChanges, appScope, titleType = "manga") {
    init {
        start()
    }

    override suspend fun fetch(server: FramepageApi, lang: String): Manga = server.manga(id, lang)

    override fun entryOf(title: Manga): LibraryEntry? = title.entry

    override fun withEntry(title: Manga, entry: LibraryEntry?): Manga = title.copy(entry = entry)

    override fun nameOf(title: Manga): String = title.title

    override fun withCategories(title: Manga, categories: TitleCategories): Manga =
        title.copy(categories = categories.categories, categoriesManual = categories.categoriesManual)
}

/**
 * The manga page, as the website's: the hero (the cover, the title, the
 * original title, the romaji when it is neither, the makers — each opens
 * their page, with the job in words —, the years and the facts, the
 * categories, the genres and the tags), then Mine (the status named for
 * reading, half stars from 1 to 10, none while Want to read, the date added,
 * removal with Undo), About and the link to AniList. [importing]: opened from
 * AniList's results, so the first open may wait for the import, and the page says so.
 */
@Composable
fun MangaScreen(vm: MangaViewModel, title: String?, importing: Boolean, onBack: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }

    val manga = state.title
    Box(Modifier.fillMaxSize()) {
        when {
            manga != null -> MangaContent(manga, state, vm)
            state.failure != null -> Column(Modifier.fillMaxSize().statusBarsPadding().padding(top = 56.dp)) {
                LoadFailure(state.failure!!, serverName, "manga_not_found", R.string.error_manga_not_found, Icons.AutoMirrored.Outlined.MenuBook, vm::retry)
            }
            else -> TitleLoading(title, importing, stringResource(R.string.manga_loading), R.string.manga_importing_title)
        }
        // A manga when manga are turned off can't be changed: no Remove either.
        TitleTopActions(manga?.let { "manga/${it.id}" }, manga?.entry != null && libraryHoldsType("manga"), onBack, vm::remove)
    }
    CategoriesSheet(vm.categories)
    if (state.confirmPlanning) {
        PlanningDialog(manga?.title.orEmpty(), manga?.entry?.rating, vm::confirmPlanning, vm::cancelPlanning, explain = R.string.manga_planning_explain)
    }
}

/** The years: "1999–2023", "1999–" while it is still coming out, else the year it started (a one-shot has one). */
fun mangaYears(m: Manga): String? {
    val year = m.year ?: return null
    if (m.publication == "releasing" && m.format == "manga") return "$year–"
    val end = m.endYear
    return if (end != null && end != year) "$year–$end" else year.toString()
}

/** A maker's job in words. */
@Composable
fun mangaJobName(job: String): String = stringResource(
    when (job) {
        "Story" -> R.string.manga_job_story
        "Art" -> R.string.manga_job_art
        else -> R.string.manga_job_story_art
    },
)

/** The publication in words. */
@Composable
private fun publicationName(publication: String): String = stringResource(
    when (publication) {
        "finished" -> R.string.manga_publication_finished
        "releasing" -> R.string.manga_publication_releasing
        "not_yet_released" -> R.string.manga_publication_not_yet_released
        "cancelled" -> R.string.manga_publication_cancelled
        else -> R.string.manga_publication_hiatus
    },
)

@Composable
private fun MangaContent(m: Manga, state: MangaState, vm: MangaViewModel) {
    val container = LocalAppContainer.current
    val context = LocalContext.current
    // The years, then one-shot, chapters, volumes and how it is going, in words.
    val facts = buildList {
        mangaYears(m)?.let { add(it) }
        if (m.format == "one_shot") add(stringResource(R.string.manga_one_shot))
        m.chapters?.let { add(pluralStringResource(R.plurals.manga_chapters, it, it)) }
        m.volumes?.let { add(pluralStringResource(R.plurals.manga_volumes, it, it)) }
        m.publication?.let { add(publicationName(it)) }
    }
    // The romaji is a third line when it is neither of the two above.
    val romaji = m.titleRomaji?.takeIf { it != m.title && it != m.originalTitle }
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        Hero(
            m.title, m.originalTitle, m.posterPath, null, facts, m.categories, (m.genres + m.tags).distinct(),
            categoriesManual = m.categoriesManual,
            onEditCategories = if (adminView()) { { vm.categories.open(m.categories, m.categoriesManual) } } else null,
            byline = if (romaji != null || m.creators.isNotEmpty()) { { Makers(m, romaji) } } else null,
        )
        if (libraryHoldsType("manga")) MineCard(m, state, vm) else AddWithType(m.id, "manga", m.title, m.entry)
        Overview(m.overview, title = R.string.manga_about)
        if (m.anilistUrl.isNotEmpty()) {
            TextButton(
                onClick = { container.browser.open(context, m.anilistUrl) },
                modifier = Modifier.padding(start = 8.dp, top = 16.dp, bottom = 24.dp).heightIn(min = 48.dp),
            ) {
                Text(stringResource(R.string.manga_open_anilist), fontWeight = FontWeight.Bold)
                Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null, Modifier.padding(start = 6.dp))
            }
        }
    }
}

/** The romaji title and the makers in the hero, each a link to their page with the job ("Makers: …" for TalkBack). */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Makers(m: Manga, romaji: String?) {
    val shell = LocalShell.current
    val label = stringResource(R.string.manga_makers)
    if (romaji != null) {
        Text(romaji, style = MaterialTheme.typography.bodySmall, color = Color.White.copy(alpha = 0.6f))
    }
    FlowRow {
        m.creators.forEachIndexed { i, c ->
            val job = mangaJobName(c.job)
            Text(
                "${c.person.name} ($job)" + if (i < m.creators.lastIndex) "," else "",
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
                color = Color.White,
                modifier = Modifier.clip(RoundedCornerShape(6.dp)).clickable(role = Role.Button) { shell.openPerson(c.person.id, c.person.name) }
                    .heightIn(min = 32.dp).padding(end = 6.dp, top = 4.dp, bottom = 4.dp)
                    .semantics { contentDescription = "$label: ${c.person.name}, $job" },
            )
        }
    }
}

/** Mine: the status (a button that opens the sheet, with Remove), my rating (none while Want to read) and the date added; or Add to library. */
@Composable
private fun MineCard(m: Manga, state: MangaState, vm: MangaViewModel) {
    val entry = m.entry
    var sheet by rememberSaveable { mutableStateOf(false) }
    MineFrame {
        if (entry != null) {
            StatusButton(entry.status, book = true) { sheet = true }
            RatingBlock(entry, null, vm::setRating, rateAfter = R.string.manga_rate_after_reading)
            AddedOn(entry, LocalConfiguration.current.locales[0])
        } else {
            Text(stringResource(R.string.manga_not_in_library), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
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
            subtitle = m.title,
            statuses = BOOK_STATUSES,
            current = entry?.status,
            onChoose = { s -> if (entry == null) vm.add(s) else vm.setStatus(s) },
            onDismiss = { sheet = false },
            onRemove = if (entry != null) vm::remove else null,
            book = true,
        )
    }
}
