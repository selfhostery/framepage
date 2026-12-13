package io.github.selfhostery.framepage.ui.people

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.outlined.Groups
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.title.LoadFailure

/**
 * The whole cast and crew of a movie or a series (the website's
 * /movies/:id/credits): the cast and the crew as two tabs, as the website
 * shows them on a narrow screen; the crew by department. [label] names the
 * title ("Arrival (2016)"). A person opens their page.
 */
@Composable
fun CreditsScreen(vm: CreditsViewModel, label: String, series: Boolean, onBack: () -> Unit, season: Boolean = false, episode: Boolean = false) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }
    var tab by rememberSaveable { mutableIntStateOf(0) }
    val credits = state.credits

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = stringResource(R.string.back)) }
            Column(Modifier.weight(1f)) {
                Text(
                    stringResource(R.string.credits_title),
                    style = MaterialTheme.typography.titleMedium,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.semantics { heading() },
                )
                Text(label, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        when {
            credits != null && credits.cast.isEmpty() && credits.departments.isEmpty() ->
                Text(
                    stringResource(if (episode) R.string.credits_empty_episode else if (season) R.string.credits_empty_season else if (series) R.string.credits_empty_series else R.string.credits_empty),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(16.dp),
                )
            credits != null -> {
                PrimaryTabRow(selectedTabIndex = tab) {
                    Tab(selected = tab == 0, onClick = { tab = 0 }, text = { Text("${stringResource(R.string.credits_cast)} ${credits.cast.size}") })
                    Tab(selected = tab == 1, onClick = { tab = 1 }, text = { Text("${stringResource(R.string.credits_crew)} ${credits.crewCount}") })
                }
                LazyColumn(Modifier.fillMaxSize()) {
                    if (tab == 0) castList(credits) else crewList(credits)
                }
            }
            state.failure != null -> LoadFailure(
                state.failure!!, serverName, if (series) "series_not_found" else "movie_not_found",
                if (series) R.string.error_series_not_found else R.string.error_movie_not_found, Icons.Outlined.Groups, vm::retry,
            )
            else -> {
                val loading = stringResource(R.string.credits_loading)
                LinearProgressIndicator(Modifier.fillMaxWidth().semantics { contentDescription = loading })
            }
        }
    }
}

/** "Character · 12 episodes" for a series' actor, the character alone for a movie's. */
@Composable
fun castLineText(c: CastLine): String? =
    listOfNotNull(
        c.character?.takeIf { it.isNotBlank() },
        c.episodes?.let { pluralStringResource(R.plurals.episodes_count, it, it) },
        if (c.guest) stringResource(R.string.guest_star) else null,
    )
        .joinToString(" · ").ifEmpty { null }

private fun LazyListScope.castList(credits: FullCredits) {
    if (credits.cast.isEmpty()) {
        item { Muted(R.string.credits_no_cast) }
        return
    }
    itemsIndexed(credits.cast, key = { i, c -> "${c.person.id}-$i" }) { _, c ->
        val shell = LocalShell.current
        PersonRow(c.person, castLineText(c)) { shell.openPerson(c.person.id, c.person.name) }
    }
}

private fun LazyListScope.crewList(credits: FullCredits) {
    if (credits.departments.isEmpty()) {
        item { Muted(R.string.credits_no_crew) }
        return
    }
    for (d in credits.departments) {
        item(key = "d-${d.department}") {
            val res = LocalResources.current
            Text(
                departmentName(res, d.department).uppercase(LocalConfiguration.current.locales[0]),
                style = MaterialTheme.typography.labelMedium,
                fontWeight = FontWeight.ExtraBold,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 16.dp, bottom = 4.dp).semantics { heading() },
            )
        }
        itemsIndexed(d.people, key = { i, p -> "${d.department}-${p.person.id}-$i" }) { _, p ->
            val shell = LocalShell.current
            val res = LocalResources.current
            PersonRow(p.person, jobsText(res, p.jobs)) { shell.openPerson(p.person.id, p.person.name) }
        }
    }
}

@Composable
private fun Muted(text: Int) {
    Text(stringResource(text), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(16.dp))
}
