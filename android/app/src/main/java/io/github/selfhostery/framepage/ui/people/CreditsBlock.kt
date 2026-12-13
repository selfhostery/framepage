package io.github.selfhostery.framepage.ui.people

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.FilterChip
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SecondaryScrollableTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.setValue
import androidx.compose.runtime.getValue
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.EpisodeCredits
import io.github.selfhostery.framepage.data.api.Movie
import io.github.selfhostery.framepage.data.api.Season
import io.github.selfhostery.framepage.data.api.Series
import io.github.selfhostery.framepage.data.api.Maker
import io.github.selfhostery.framepage.data.api.Person
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.shell.LocalShell

/** How many cards the Main tab shows, the directors included. */
private const val MAIN_CARDS = 10

private enum class CreditsTab { MAIN, CAST, CREW }

/** Cast & crew on the movie page (see [TitleCreditsBlock]). */
@Composable
fun MovieCreditsBlock(m: Movie) = TitleCreditsBlock(
    m.id, series = false, label = m.year?.let { "${m.title} ($it)" } ?: m.title,
    cast = m.cast.map { CastLine(it.person, it.character) }, makers = m.makers, castCount = m.castCount, crewCount = m.crewCount, lead = "Director",
)

/** Cast & crew on the series page, over all its seasons (see [TitleCreditsBlock]); its creators lead Main. */
@Composable
fun SeriesCreditsBlock(s: Series) = TitleCreditsBlock(
    s.id, series = true, label = s.year?.let { "${s.title} ($it)" } ?: s.title,
    cast = s.cast.map { CastLine(it.person, it.character, it.episodes) }, makers = s.makers, castCount = s.castCount, crewCount = s.crewCount, lead = "Creator",
)

/**
 * Cast & crew on a season's screen (see [TitleCreditsBlock]): the actors in the season, with their
 * episodes of it; [label] names the series and the season for the full list.
 */
@Composable
fun SeasonCreditsBlock(s: Season, label: String) = TitleCreditsBlock(
    s.series.id, series = true, season = s.number, label = label,
    cast = s.cast.map { CastLine(it.person, it.character, it.episodes) }, makers = s.makers, castCount = s.castCount, crewCount = s.crewCount,
    lead = "Original Music Composer",
)

/**
 * Cast & crew on an episode's screen (see [TitleCreditsBlock]): its directors lead Main, then the guest
 * stars, then the season's regular cast. The people come from the screen's own request.
 */
@Composable
fun EpisodeCreditsBlock(seriesId: String, season: Int, episode: Int, c: EpisodeCredits, label: String) {
    val cast = c.guestStars.map { CastLine(it.person, it.character, guest = true) } + c.cast.map { CastLine(it.person, it.character, it.episodes) }
    TitleCreditsBlock(
        seriesId, series = true, season = season, episode = episode, label = label,
        cast = cast, makers = c.makers, castCount = cast.size, crewCount = c.departments.flatMap { d -> d.people.map { it.person.id } }.toSet().size,
        lead = "Director", loaded = FullCredits(cast, c.departments),
    )
}

/**
 * Cast & crew on a title's page, as the website's: the total, the tabs Main,
 * Cast and Crew over one row of cards, a card "All 52 →" at the row's end and
 * "Full cast and crew →" below. Main (the people of the [lead] job — a movie's
 * directors, a series' creators —, then the first actors) and the key crew
 * come with the title; the full lists are asked for when the Cast or Crew tab
 * is first opened, and the Crew tab then has its departments. A card opens
 * the person's page.
 */
@Composable
private fun TitleCreditsBlock(
    id: String,
    series: Boolean,
    label: String,
    cast: List<CastLine>,
    makers: List<Maker>,
    castCount: Int,
    crewCount: Int,
    lead: String,
    season: Int? = null,
    episode: Int? = null,
    /** The full lists when the screen already has them (an episode's): nothing more is asked for. */
    loaded: FullCredits? = null,
) {
    val container = LocalAppContainer.current
    val shell = LocalShell.current
    val res = LocalResources.current
    val total = castCount + crewCount
    if (total == 0) return
    val openList = { shell.openCredits(id, series = series, label = label, season = season, episode = episode) }
    // Credits, but none for the row (only crew outside the key jobs): still a way to the full list.
    if (cast.isEmpty() && makers.isEmpty()) {
        FullLink(R.string.credits_all_link, openList)
        return
    }
    val vm: CreditsViewModel = viewModel(key = "credits-${if (series) "series" else "movie"}-$id${season?.let { "-$it" }.orEmpty()}${episode?.let { "-e$it" }.orEmpty()}") {
        CreditsViewModel(id, series, season, episode, container.api, container.session, container.network, container.language, loadNow = false)
    }
    val state by vm.state.collectAsStateWithLifecycle()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }
    var tab by rememberSaveable { mutableStateOf(CreditsTab.MAIN) }
    /** "" is the Key pill: the title's key crew (TMDB's department names never clash with it). */
    var department by rememberSaveable { mutableStateOf("") }
    val tabs = buildList {
        add(CreditsTab.MAIN to stringResource(R.string.credits_tab_main))
        if (castCount > 0) add(CreditsTab.CAST to "${stringResource(R.string.credits_tab_cast)} $castCount")
        if (crewCount > 0) add(CreditsTab.CREW to "${stringResource(R.string.credits_tab_crew)} $crewCount")
    }
    val full = loaded ?: state.credits
    val departments = full?.departments.orEmpty()
    // Nothing key (a season has little more than its composer): the Key chip is left out and the first department shows.
    val noKey = makers.isEmpty()
    val selected = if (department == "" && noKey) departments.firstOrNull()?.department ?: "" else department

    Column(Modifier.fillMaxWidth().padding(top = 24.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Column(Modifier.padding(horizontal = 16.dp)) {
            Text(stringResource(R.string.credits_section), style = MaterialTheme.typography.titleLarge, modifier = Modifier.semantics { heading() })
            Text(pluralStringResource(R.plurals.credits_total, total, total), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        SecondaryScrollableTabRow(selectedTabIndex = tabs.indexOfFirst { it.first == tab }.coerceAtLeast(0), edgePadding = 8.dp) {
            for ((key, name) in tabs) {
                Tab(
                    selected = tab == key,
                    onClick = {
                        tab = key
                        if (key != CreditsTab.MAIN && loaded == null) vm.open()
                    },
                    text = { Text(name) },
                )
            }
        }
        if (tab == CreditsTab.CREW && departments.isNotEmpty()) {
            Row(
                Modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).padding(horizontal = 16.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                if (!noKey) FilterChip(selected = selected == "", onClick = { department = "" }, label = { Text(stringResource(R.string.credits_key)) })
                for (d in departments) {
                    FilterChip(
                        selected = selected == d.department,
                        onClick = { department = d.department },
                        label = { Text("${departmentName(res, d.department)} ${d.people.size}") },
                    )
                }
            }
        }
        if (tab != CreditsTab.MAIN && loaded == null && state.failure != null) {
            val server = LocalAppContainer.current.session.state.collectAsStateWithLifecycle().value.server?.let(ServerAddress::display).orEmpty()
            Row(Modifier.padding(horizontal = 16.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(failureText(res, state.failure!!, server), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error, modifier = Modifier.weight(1f))
                TextButton(onClick = vm::retry) { Text(stringResource(R.string.retry)) }
            }
        }

        val cards = mutableListOf<Card>()
        val more: String
        when (tab) {
            CreditsTab.MAIN -> {
                val leads = makers.filter { lead in it.jobs }.take(MAIN_CARDS)
                val actors = cast.take((MAIN_CARDS - leads.size).coerceAtLeast(0))
                leads.forEach { cards += Card(it.person.id, it.person, jobsText(res, it.jobs), accent = true) }
                actors.forEach { cards += Card(it.person.id, it.person, castLineText(it)) }
                more = if (total > leads.size + actors.size) stringResource(R.string.credits_more_all, total) else ""
            }
            CreditsTab.CAST -> {
                // While the full list loads, the first actors already here keep the row from jumping to empty.
                (full?.cast ?: cast).forEach { cards += Card(it.person.id, it.person, castLineText(it)) }
                more = pluralStringResource(R.plurals.credits_more_actors_all, castCount, castCount)
            }
            CreditsTab.CREW -> {
                val dept = departments.firstOrNull { it.department == selected }
                (dept?.people ?: makers).forEach { cards += Card(it.person.id, it.person, jobsText(res, it.jobs), accent = dept == null) }
                more = stringResource(R.string.credits_more_crew_all, crewCount)
            }
        }
        LazyRow(contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            itemsIndexed(cards, key = { i, c -> "$tab-${c.id}-$i" }) { _, c ->
                PersonCard(c.person, c.line, onOpen = { shell.openPerson(c.person.id, c.person.name) }, accent = c.accent)
            }
            if (more.isNotEmpty()) {
                item(key = "more") { MoreCard(more, openList) }
            }
        }
        FullLink(R.string.credits_full_link, openList)
    }
}

private data class Card(val id: String, val person: Person, val line: String?, val accent: Boolean = false)

/** The row's last card: a dashed frame with "All 52 →" that opens the full list. */
@Composable
private fun MoreCard(text: String, onOpen: () -> Unit) {
    val line = MaterialTheme.colorScheme.outlineVariant
    Box(
        Modifier.width(104.dp).aspectRatio(2f / 3f).clip(RoundedCornerShape(12.dp))
            .drawBehind {
                drawRoundRect(
                    line,
                    cornerRadius = CornerRadius(12.dp.toPx()),
                    style = Stroke(width = 1.dp.toPx(), pathEffect = PathEffect.dashPathEffect(floatArrayOf(6.dp.toPx(), 4.dp.toPx()))),
                )
            }
            .clickable(role = Role.Button, onClick = onOpen).padding(10.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(text, style = MaterialTheme.typography.labelLarge, fontWeight = FontWeight.Bold, color = MaterialTheme.colorScheme.primary, textAlign = TextAlign.Center)
    }
}

/** "Full cast and crew →": the way to the full list under the row. */
@Composable
fun FullLink(text: Int, onOpen: () -> Unit) {
    TextButton(onClick = onOpen, modifier = Modifier.padding(horizontal = 4.dp)) {
        Text(stringResource(text), fontWeight = FontWeight.Bold)
    }
}
