package io.github.selfhostery.framepage.ui.series

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.api.EpisodeCredits
import io.github.selfhostery.framepage.data.api.Maker
import io.github.selfhostery.framepage.ui.shell.LocalShell

/** The jobs that make "Directed by", "Written by" and "Story by" (TMDB's names). */
private val DIRECTED = setOf("Director")
private val WRITTEN = setOf("Writer", "Teleplay", "Screenplay")
private val STORY = setOf("Story")

/**
 * Who directed and wrote an episode, each name a way to the person's page. Nothing shows while
 * the people load or when they can't be had. The guest stars and the cast are in Cast & crew.
 */
@Composable
fun EpisodePeople(credits: EpisodeCredits?) {
    val c = credits ?: return
    val directed = c.makers.filter { m -> m.jobs.any { it in DIRECTED } }
    val written = c.makers.filter { m -> m.jobs.any { it in WRITTEN } }
    val story = c.makers.filter { m -> m.jobs.any { it in STORY } }
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        MakersLine(R.string.episode_directed_by, directed)
        MakersLine(R.string.episode_written_by, written)
        MakersLine(R.string.episode_story_by, story)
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
