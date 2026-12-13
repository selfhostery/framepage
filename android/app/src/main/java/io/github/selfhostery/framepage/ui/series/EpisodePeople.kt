package io.github.selfhostery.framepage.ui.series

import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.api.EpisodeCredits
import io.github.selfhostery.framepage.data.api.Maker
import io.github.selfhostery.framepage.ui.people.PersonCard
import io.github.selfhostery.framepage.ui.shell.LocalShell

/** The jobs that make "Directed by", "Written by" and "Story by" (TMDB's names). */
private val DIRECTED = setOf("Director")
private val WRITTEN = setOf("Writer", "Teleplay", "Screenplay")
private val STORY = setOf("Story")

/**
 * An episode's people in its details: who directed and wrote it and its guest
 * stars, each a way to the person's page. They are asked for when the details
 * open; while they load, and when they can't be had, nothing shows. The
 * season's regular cast is not repeated here.
 */
@Composable
fun EpisodePeople(vm: SeasonViewModel, season: Int, episode: Int) {
    var credits by remember(season, episode) { mutableStateOf<EpisodeCredits?>(null) }
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(season, episode, locale) { vm.episodeCredits(season, episode)?.let { credits = it } }
    val c = credits ?: return
    val directed = c.makers.filter { m -> m.jobs.any { it in DIRECTED } }
    val written = c.makers.filter { m -> m.jobs.any { it in WRITTEN } }
    val story = c.makers.filter { m -> m.jobs.any { it in STORY } }
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        MakersLine(R.string.episode_directed_by, directed)
        MakersLine(R.string.episode_written_by, written)
        MakersLine(R.string.episode_story_by, story)
    }
    if (c.guestStars.isNotEmpty()) {
        val shell = LocalShell.current
        Text(
            stringResource(R.string.episode_guest_stars),
            style = MaterialTheme.typography.titleMedium,
            modifier = Modifier.padding(top = 6.dp).semantics { heading() },
        )
        Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            for (g in c.guestStars) {
                PersonCard(g.person, g.character, onOpen = { shell.openPerson(g.person.id, g.person.name) }, width = 88.dp)
            }
        }
    }
}

/** "Directed by A, B": the names open the people's pages; nothing when there are none. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun MakersLine(label: Int, makers: List<Maker>) {
    if (makers.isEmpty()) return
    val shell = LocalShell.current
    FlowRow {
        Text(stringResource(label), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant, modifier = Modifier.padding(top = 10.dp, bottom = 10.dp, end = 4.dp))
        makers.forEachIndexed { i, m ->
            Text(
                m.person.name,
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.SemiBold,
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.heightIn(min = 40.dp).clickable(role = Role.Button) { shell.openPerson(m.person.id, m.person.name) }.padding(vertical = 10.dp),
            )
            if (i < makers.lastIndex) Text(",", style = MaterialTheme.typography.bodyMedium, modifier = Modifier.padding(top = 10.dp, bottom = 10.dp, end = 4.dp))
        }
    }
}
