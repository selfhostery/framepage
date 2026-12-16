package io.github.selfhostery.framepage.ui.admin

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.LayoutCoordinates
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.AdminPerson
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.CatalogItem
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.people.knownForName
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.common.ServerImage
import io.github.selfhostery.framepage.ui.common.imageUrl
import io.github.selfhostery.framepage.ui.common.mediumDate
import io.github.selfhostery.framepage.ui.library.categoriesOf
import io.github.selfhostery.framepage.ui.library.categoryLabel
import io.github.selfhostery.framepage.ui.shell.ScreenTitle
import io.github.selfhostery.framepage.ui.shell.TopRow
import java.text.NumberFormat
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle
import java.util.Locale
import kotlin.math.roundToInt

/**
 * The administrator's catalog (DESIGN.md, Navigation → Administration), as the
 * website's /catalog, /catalog/people and /catalog/series: how the catalog
 * fills up, the TMDB refresh, then the section's list. A movie or a series
 * opens its page in the app, and so does a person.
 */
@Composable
fun CatalogScreen(
    vm: CatalogViewModel,
    onOpenTitle: (CatalogItem) -> Unit,
    /** A person's page in the app. */
    onOpenPerson: (AdminPerson) -> Unit,
    /** The app's Server settings, for the TMDB key. */
    onServer: () -> Unit,
) {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val section = vm.section
    val sectionName = stringResource(
        when (section) {
            CatalogSection.MOVIES -> R.string.nav_movies
            CatalogSection.PEOPLE -> R.string.nav_people
            CatalogSection.SERIES -> R.string.nav_series
            CatalogSection.BOOKS -> R.string.nav_books
            CatalogSection.MANGA -> R.string.nav_manga
        },
    )
    val titles by vm.titles.collectAsStateWithLifecycle()
    val people by vm.people.collectAsStateWithLifecycle()
    val locale = LocalConfiguration.current.locales[0]
    var query by rememberSaveable { mutableStateOf(if (section == CatalogSection.PEOPLE) people.query else titles.query) }

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        TopRow { ScreenTitle(stringResource(R.string.catalog_title_in, sectionName), Modifier.weight(1f).semantics { heading() }) }
        LazyColumn(Modifier.fillMaxSize()) {
            item {
                HowCard(section, onKey = onServer)
                RefreshPanel(vm.refresh, locale, onServer = onServer)
            }
            if (section == CatalogSection.PEOPLE) {
                item {
                    SearchField(query, stringResource(R.string.catalog_search_people_placeholder), stringResource(R.string.catalog_search_people)) {
                        query = it
                        vm.setQuery(it)
                    }
                    val total = people.total
                    if (total != null) {
                        val n = NumberFormat.getIntegerInstance(locale)
                        Summary(pluralStringResource(R.plurals.catalog_people_summary, total, n.format(total), n.format(people.pagesLoaded ?: 0)))
                    }
                }
                list(
                    state = people,
                    serverName = serverName,
                    empty = if (people.query.isNotBlank()) R.string.catalog_people_nobody else R.string.catalog_people_empty,
                    onRetry = vm::retry,
                    onMore = vm::loadMore,
                    key = { it.id },
                ) { p -> PersonRow(p, locale) { onOpenPerson(p) } }
                item {
                    Text(
                        stringResource(R.string.catalog_people_note),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(20.dp),
                    )
                }
            } else {
                val series = section == CatalogSection.SERIES
                val book = section == CatalogSection.BOOKS
                val manga = section == CatalogSection.MANGA
                item {
                    SearchField(query, stringResource(R.string.catalog_search), stringResource(R.string.catalog_search)) {
                        query = it
                        vm.setQuery(it)
                    }
                    titles.total?.let {
                        Summary(
                            pluralStringResource(
                                when {
                                    series -> R.plurals.catalog_count_series
                                    book -> R.plurals.catalog_count_books
                                    manga -> R.plurals.catalog_count_manga
                                    else -> R.plurals.catalog_count
                                },
                                it,
                                it,
                            ),
                        )
                    }
                    CategoryFilter(titles.category, categoriesOf(section.type ?: "movie"), vm::setCategory)
                }
                list(
                    state = titles,
                    serverName = serverName,
                    empty = when {
                        titles.query.isNotBlank() -> R.string.catalog_nothing
                        titles.category != "all" -> R.string.catalog_category_empty
                        series -> R.string.catalog_empty_series
                        book -> R.string.catalog_empty_books
                        manga -> R.string.catalog_empty_manga
                        else -> R.string.catalog_empty
                    },
                    onRetry = vm::retry,
                    onMore = vm::loadMore,
                    key = { it.id },
                ) { m ->
                    TitleRow(m, series, book, manga, locale, refreshing = titles.refreshing, onOpen = { onOpenTitle(m) }, onRefresh = { vm.refreshTitle(m.id) })
                }
            }
        }
    }
}

/** The rows of a list with its states: the error with "Try again", loading, empty, and "Show more". */
private fun <T> androidx.compose.foundation.lazy.LazyListScope.list(
    state: CatalogListState<T>,
    serverName: String,
    empty: Int,
    onRetry: () -> Unit,
    onMore: () -> Unit,
    key: (T) -> Any,
    row: @Composable (T) -> Unit,
) {
    val rows = state.rows
    val failure = state.failure
    when {
        rows == null && failure != null -> item { ErrorState(failure, serverName, onRetry = onRetry, modifier = Modifier.fillMaxWidth()) }
        rows == null -> item {
            Box(Modifier.fillMaxWidth().padding(32.dp), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        }
        rows.isEmpty() -> item {
            Text(stringResource(empty), color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(20.dp))
        }
        else -> {
            items(rows, key = key) { r ->
                row(r)
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant, modifier = Modifier.padding(horizontal = 16.dp))
            }
            if (state.hasMore) {
                item {
                    Box(Modifier.fillMaxWidth().padding(16.dp), contentAlignment = Alignment.Center) {
                        OutlinedButton(onClick = onMore, enabled = !state.loadingMore) {
                            Text(stringResource(if (state.loadingMore) R.string.loading else R.string.show_more))
                        }
                    }
                }
            }
        }
    }
}

@Composable
internal fun Card(content: @Composable () -> Unit) {
    Column(
        Modifier.padding(horizontal = 16.dp, vertical = 6.dp).fillMaxWidth().clip(RoundedCornerShape(16.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(16.dp))
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) { content() }
}

@Composable
internal fun CardTitle(text: String) {
    Text(text, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold, modifier = Modifier.semantics { heading() })
}

@Composable
internal fun Body(text: String, muted: Boolean = false, color: Color? = null, bold: Boolean = false) {
    Text(
        text,
        style = MaterialTheme.typography.bodyMedium,
        fontWeight = if (bold) FontWeight.SemiBold else null,
        color = color ?: if (muted) MaterialTheme.colorScheme.onSurfaceVariant else MaterialTheme.colorScheme.onSurface,
    )
}

/** A link in a text, such as "TMDB key →": the accent's colour, a button for TalkBack. */
@Composable
internal fun Link(text: String, onClick: () -> Unit) {
    TextButton(onClick = onClick, contentPadding = androidx.compose.foundation.layout.PaddingValues(horizontal = 0.dp)) {
        Text(text, fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.primary)
    }
}

/** "How the catalog fills up", as on the website. */
@Composable
private fun HowCard(section: CatalogSection, onKey: () -> Unit) {
    Card {
        CardTitle(stringResource(R.string.catalog_how_title))
        if (section == CatalogSection.BOOKS) {
            // Books need no key: their own text, from Open Library.
            Body(stringResource(R.string.catalog_how1_books))
            Body(stringResource(R.string.catalog_how2_books))
            Body(stringResource(R.string.catalog_how_authors))
        } else if (section == CatalogSection.MANGA) {
            // Manga need no key either: from AniList.
            Body(stringResource(R.string.catalog_how1_manga))
            Body(stringResource(R.string.catalog_how2_manga))
            Body(stringResource(R.string.catalog_how_makers))
        } else {
            Body(stringResource(R.string.catalog_how1))
            Body(stringResource(R.string.catalog_how2))
            Body(stringResource(R.string.catalog_how_people))
            Body(stringResource(R.string.catalog_how3), muted = true)
            Link(stringResource(R.string.catalog_key_link), onKey)
        }
    }
}

/** The TMDB refresh at a glance, with "Run now" and how it works (folded, as on the website). */
@Composable
private fun RefreshPanel(model: RefreshPanelModel, locale: Locale, onServer: () -> Unit) {
    val state by model.state.collectAsStateWithLifecycle()
    val s = state.status
    val warn = MaterialTheme.colorScheme.primary
    var how by rememberSaveable { mutableStateOf(false) }
    Card {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(Modifier.weight(1f)) { CardTitle(stringResource(R.string.refresh_title)) }
            OutlinedButton(onClick = model::run, enabled = s != null && !s.running && !state.running) {
                Text(stringResource(R.string.refresh_run))
            }
        }
        val failure = state.failure
        when {
            s == null && failure != null -> Body(failureLine(failure), color = MaterialTheme.colorScheme.error, bold = true)
            s == null -> Body(stringResource(R.string.loading), muted = true)
            else -> {
                val n = NumberFormat.getIntegerInstance(locale)
                Body(stringResource(R.string.refresh_counts, n.format(s.dueNow), n.format(s.dueIn24Hours), n.format(s.dueIn7Days)))
                if (s.running) Body(stringResource(R.string.refresh_running), bold = true, color = MaterialTheme.colorScheme.tertiary)
                val round = s.lastRound
                // Without a TMDB key books and manga are still refreshed: the round and its stop show anyway.
                if (!s.keySet) {
                    Body(stringResource(R.string.refresh_no_key), color = warn, bold = true)
                    Link(stringResource(R.string.refresh_server_settings), onServer)
                }
                if (round != null) {
                    val finished = round.finishedAt
                    Body(
                        if (finished != null) {
                            stringResource(R.string.refresh_last_round, time(round.startedAt, locale), time(finished, locale), round.refreshed, round.failed)
                        } else {
                            stringResource(R.string.refresh_last_round_running, time(round.startedAt, locale), round.refreshed, round.failed)
                        },
                        muted = true,
                    )
                }
                val stop = round?.stoppedBy?.let { stoppedText(it) }
                if (stop != null) {
                    Body("⚠ $stop", color = warn, bold = true)
                    if (round.stoppedBy == "tmdb_key_rejected") Link(stringResource(R.string.refresh_server_settings), onServer)
                }
                if (s.failed > 0) Body(pluralStringResource(R.plurals.refresh_failed, s.failed, s.failed), color = warn)
            }
        }
        Row(
            Modifier.fillMaxWidth().clickable { how = !how }.semantics { role = Role.Button }.padding(vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(stringResource(R.string.refresh_how_title), fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.primary, modifier = Modifier.weight(1f))
            Icon(if (how) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
        }
        if (how) {
            Body(stringResource(R.string.refresh_how_what), muted = true)
            for (line in listOf(R.string.refresh_how_movies, R.string.refresh_how_series, R.string.refresh_how_ended, R.string.refresh_how_other)) {
                Body("•  " + stringResource(line), muted = true)
            }
            Body(stringResource(R.string.refresh_how_kept), muted = true)
            Body(stringResource(R.string.refresh_how_limits), muted = true)
        }
    }
}

@Composable
private fun failureLine(failure: ApiFailure): String {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val res = androidx.compose.ui.platform.LocalResources.current
    return io.github.selfhostery.framepage.ui.common.failureText(res, failure, session.server?.let(ServerAddress::display).orEmpty())
}

@Composable
private fun stoppedText(code: String): String? = when (code) {
    "tmdb_rate_limited" -> stringResource(R.string.refresh_stopped_tmdb_rate_limited)
    "tmdb_unavailable" -> stringResource(R.string.refresh_stopped_tmdb_unavailable)
    "tmdb_key_rejected" -> stringResource(R.string.refresh_stopped_tmdb_key_rejected)
    "openlibrary_rate_limited" -> stringResource(R.string.refresh_stopped_openlibrary_rate_limited)
    "openlibrary_unavailable" -> stringResource(R.string.refresh_stopped_openlibrary_unavailable)
    "anilist_rate_limited" -> stringResource(R.string.refresh_stopped_anilist_rate_limited)
    "anilist_unavailable" -> stringResource(R.string.refresh_stopped_anilist_unavailable)
    "internal" -> stringResource(R.string.refresh_stopped_internal)
    else -> null
}

private fun time(value: String, locale: Locale): String =
    runCatching { Instant.parse(value).atZone(ZoneId.systemDefault()).format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(locale)) }
        .getOrDefault(value)

@Composable
private fun SearchField(query: String, placeholder: String, label: String, onQuery: (String) -> Unit) {
    TextField(
        value = query,
        onValueChange = onQuery,
        placeholder = { Text(placeholder) },
        leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
        trailingIcon = if (query.isNotEmpty()) {
            { IconButton(onClick = { onQuery("") }) { Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.search_clear)) } }
        } else {
            null
        },
        singleLine = true,
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        shape = RoundedCornerShape(28.dp),
        colors = TextFieldDefaults.colors(focusedIndicatorColor = Color.Transparent, unfocusedIndicatorColor = Color.Transparent),
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp).semantics { contentDescription = label },
    )
}

@Composable
private fun Summary(text: String) {
    Text(text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(horizontal = 20.dp, vertical = 4.dp))
}

/** All · Live action · Animation · Anime · Documentary: one at a time; it scrolls sideways, the chosen one to the middle (the row only, not the list; no animation). */
@Composable
private fun CategoryFilter(value: String, categories: List<String>, onChange: (String) -> Unit) {
    val label = stringResource(R.string.category_filter)
    val scroll = rememberScrollState()
    var bar by remember { mutableStateOf<LayoutCoordinates?>(null) }
    var width by remember { mutableIntStateOf(0) }
    val chips = remember { mutableMapOf<String, LayoutCoordinates>() }
    LaunchedEffect(value, width, scroll.maxValue) {
        val b = bar
        val c = chips[value]
        if (b == null || c == null || !b.isAttached || !c.isAttached) return@LaunchedEffect
        val x = c.positionInRoot().x - b.positionInRoot().x + scroll.value
        scroll.scrollTo((x + c.size.width / 2f - width / 2f).roundToInt().coerceIn(0, scroll.maxValue))
    }
    Row(
        Modifier
            .onGloballyPositioned {
                bar = it
                width = it.size.width
            }
            .horizontalScroll(scroll)
            .padding(horizontal = 16.dp, vertical = 4.dp)
            .semantics { contentDescription = label },
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        for (k in listOf("all") + categories) {
            FilterChip(
                selected = value == k,
                onClick = { onChange(k) },
                label = { Text(if (k == "all") stringResource(R.string.category_all) else categoryLabel(k)) },
                modifier = Modifier.onGloballyPositioned { chips[k] = it },
            )
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun TitleRow(m: CatalogItem, series: Boolean, book: Boolean, manga: Boolean, locale: Locale, refreshing: String?, onOpen: () -> Unit, onRefresh: () -> Unit) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onOpen).padding(start = 16.dp, end = 4.dp, top = 10.dp, bottom = 10.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        PosterImage(m.posterPath, m.title, Modifier.width(44.dp), size = "w92", corner = 6.dp)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(m.title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold, maxLines = 2, overflow = TextOverflow.Ellipsis)
            val meta = buildList {
                if (m.originalTitle.isNotEmpty() && m.originalTitle != m.title) add(m.originalTitle)
                if (series) {
                    years(m).takeIf { it.isNotEmpty() }?.let(::add)
                    if (m.seasonCount > 0) add(pluralStringResource(R.plurals.seasons_count, m.seasonCount, m.seasonCount))
                    if (m.episodeCount > 0) add(pluralStringResource(R.plurals.episodes_count, m.episodeCount, m.episodeCount))
                } else {
                    m.year?.let { add(it.toString()) }
                }
            }
            if (meta.isNotEmpty()) Text(meta.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                if (series) StateChip(m.status)
                for (k in m.categories.filter { it != "live_action" }) Chip(categoryLabel(k), MaterialTheme.colorScheme.primary)
            }
            Text(stringResource(R.string.catalog_added, mediumDate(m.addedAt, locale)), style = MaterialTheme.typography.bodySmall, color = muted)
            val error = m.refreshError
            if (error != null) {
                val what = stringResource(
                    when {
                        error.code == "wrong_answer" -> when {
                            book -> R.string.catalog_refresh_error_wrong_answer_book
                            manga -> R.string.catalog_refresh_error_wrong_answer_manga
                            else -> R.string.catalog_refresh_error_wrong_answer
                        }
                        book -> R.string.catalog_refresh_error_not_found_book
                        manga -> R.string.catalog_refresh_error_not_found_manga
                        else -> R.string.catalog_refresh_error_not_found
                    },
                )
                Text(
                    "⚠ " + stringResource(R.string.catalog_error_line, what, mediumDate(error.at, locale)),
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.SemiBold,
                    color = MaterialTheme.colorScheme.primary,
                )
            } else {
                Text(stringResource(R.string.catalog_refreshed, mediumDate(m.refreshedAt, locale)), style = MaterialTheme.typography.bodySmall, color = muted)
            }
            Text(stringResource(R.string.catalog_next, nextText(m.nextRefreshAt, locale)), style = MaterialTheme.typography.bodySmall, color = muted)
        }
        val busy = refreshing == m.id
        val label = stringResource(
            when {
                book -> R.string.catalog_refresh_now_book
                manga -> R.string.catalog_refresh_now_manga
                else -> R.string.catalog_refresh_now
            },
        )
        IconButton(onClick = onRefresh, enabled = refreshing == null, modifier = Modifier.semantics { contentDescription = label }) {
            if (busy) CircularProgressIndicator(Modifier.size(20.dp), strokeWidth = 2.dp) else Icon(Icons.Filled.Refresh, contentDescription = null)
        }
    }
}

/** "2022–" while a series runs, "2008–2013" when it is over, as on the website. */
private fun years(m: CatalogItem): String {
    val first = m.firstAirDate?.take(4) ?: m.year?.toString() ?: return ""
    val over = m.status == "Ended" || m.status == "Canceled"
    val last = m.lastAirDate?.take(4).orEmpty()
    if (!over) return "$first–"
    return if (last.isNotEmpty() && last != first) "$first–$last" else first
}

/** "due now", "today 18:30", "tomorrow" or the date. */
@Composable
private fun nextText(value: String, locale: Locale): String {
    val at = runCatching { Instant.parse(value).atZone(ZoneId.systemDefault()) }.getOrNull() ?: return value
    if (!at.toInstant().isAfter(Instant.now())) return stringResource(R.string.catalog_next_due_now)
    val days = java.time.temporal.ChronoUnit.DAYS.between(LocalDate.now(ZoneId.systemDefault()), at.toLocalDate())
    return when (days) {
        0L -> stringResource(R.string.catalog_next_today, at.format(DateTimeFormatter.ofLocalizedTime(FormatStyle.SHORT).withLocale(locale)))
        1L -> stringResource(R.string.catalog_next_tomorrow)
        else -> at.format(DateTimeFormatter.ofLocalizedDate(FormatStyle.MEDIUM).withLocale(locale))
    }
}

/** TMDB's status of a series: coloured while it airs or is coming, outlined once it is over. */
@Composable
private fun StateChip(status: String?) {
    val text = when (status) {
        null -> return
        "Returning Series" -> stringResource(R.string.series_state_returning)
        "Ended" -> stringResource(R.string.series_state_ended)
        "Canceled" -> stringResource(R.string.series_state_canceled)
        "In Production" -> stringResource(R.string.series_state_production)
        "Planned" -> stringResource(R.string.series_state_planned)
        "Pilot" -> stringResource(R.string.series_state_pilot)
        else -> status
    }
    val over = status == "Ended" || status == "Canceled"
    if (over) {
        Text(
            text,
            style = MaterialTheme.typography.labelSmall,
            fontWeight = FontWeight.Bold,
            modifier = Modifier.border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(50)).padding(horizontal = 8.dp, vertical = 2.dp),
        )
    } else {
        Chip(text, MaterialTheme.colorScheme.tertiary)
    }
}

@Composable
private fun Chip(text: String, color: Color) {
    Text(
        text,
        style = MaterialTheme.typography.labelSmall,
        fontWeight = FontWeight.Bold,
        color = color,
        modifier = Modifier.clip(RoundedCornerShape(50)).background(color.copy(alpha = 0.15f)).padding(horizontal = 8.dp, vertical = 2.dp),
    )
}

@Composable
private fun PersonRow(p: AdminPerson, locale: Locale, onOpen: () -> Unit) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Row(
        Modifier.fillMaxWidth().clickable(onClick = onOpen).padding(horizontal = 16.dp, vertical = 10.dp),
        horizontalArrangement = Arrangement.spacedBy(14.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val circle = Modifier.size(44.dp).clip(CircleShape).background(MaterialTheme.colorScheme.surfaceVariant)
        val photo = imageUrl(p.profilePath, "w185")
        if (photo != null) {
            ServerImage(photo, circle)
        } else {
            Box(circle, contentAlignment = Alignment.Center) {
                Text(p.name.split(" ").filter { it.isNotEmpty() }.take(2).joinToString("") { it.take(1) }, color = muted)
            }
        }
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(p.name, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            val sub = listOfNotNull(p.originalName, p.knownFor?.let { knownForName(LocalResources.current, it, p.onlyBooks, p.onlyManga) })
            if (sub.isNotEmpty()) Text(sub.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = muted, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(pluralStringResource(R.plurals.catalog_person_movies, p.movies, p.movies), style = MaterialTheme.typography.bodySmall, color = muted)
            if (p.books > 0) Text(pluralStringResource(R.plurals.catalog_person_books, p.books, p.books), style = MaterialTheme.typography.bodySmall, color = muted)
            if (p.manga > 0) Text(pluralStringResource(R.plurals.catalog_person_manga, p.manga, p.manga), style = MaterialTheme.typography.bodySmall, color = muted)
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                if (p.pageLoaded) {
                    Chip(stringResource(R.string.catalog_page_loaded), MaterialTheme.colorScheme.tertiary)
                } else {
                    Text(
                        stringResource(
                            when {
                                p.onlyBooks -> R.string.catalog_from_books
                                p.onlyManga -> R.string.catalog_from_manga
                                else -> R.string.catalog_from_credits
                            },
                        ),
                        style = MaterialTheme.typography.labelSmall,
                        fontWeight = FontWeight.Bold,
                        modifier = Modifier.border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(50)).padding(horizontal = 8.dp, vertical = 2.dp),
                    )
                }
                Text(stringResource(R.string.catalog_added, mediumDate(p.addedAt, locale)), style = MaterialTheme.typography.bodySmall, color = muted)
            }
        }
    }
}
