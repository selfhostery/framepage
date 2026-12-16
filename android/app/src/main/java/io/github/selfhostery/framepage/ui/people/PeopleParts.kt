package io.github.selfhostery.framepage.ui.people

import android.content.res.Resources
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.api.Person
import io.github.selfhostery.framepage.ui.common.ServerImage
import io.github.selfhostery.framepage.ui.common.imageUrl
import io.github.selfhostery.framepage.ui.common.lowercaseFirst
import io.github.selfhostery.framepage.ui.title.Navy

// TMDB names jobs and departments in English; the common ones are translated
// here, as the website does (web/src/lib/jobs.ts). Anything else shows as TMDB
// names it. Job texts are in sentence case, so a list of jobs reads
// "Director, screenplay, producer".

private val JOBS = mapOf(
    "Actor" to R.string.job_actor,
    "Director" to R.string.job_director,
    "Screenplay" to R.string.job_screenplay,
    "Writer" to R.string.job_writer,
    "Story" to R.string.job_story,
    "Novel" to R.string.job_novel,
    "Producer" to R.string.job_producer,
    "Executive Producer" to R.string.job_executive_producer,
    "Original Music Composer" to R.string.job_composer,
    "Director of Photography" to R.string.job_cinematographer,
    "Editor" to R.string.job_editor,
    "Casting" to R.string.job_casting,
    "Production Design" to R.string.job_production_design,
    "Costume Design" to R.string.job_costume_design,
    "Sound Designer" to R.string.job_sound_designer,
    "Visual Effects Supervisor" to R.string.job_vfx_supervisor,
    "Co-Producer" to R.string.job_co_producer,
    "Associate Producer" to R.string.job_associate_producer,
    "Art Direction" to R.string.job_art_direction,
    "Set Decoration" to R.string.job_set_decoration,
    "Makeup Artist" to R.string.job_makeup_artist,
)

private val DEPARTMENTS = mapOf(
    "Acting" to R.string.department_acting,
    "Directing" to R.string.department_directing,
    "Writing" to R.string.department_writing,
    "Production" to R.string.department_production,
    "Sound" to R.string.department_sound,
    "Camera" to R.string.department_camera,
    "Editing" to R.string.department_editing,
    "Art" to R.string.department_art,
    "Costume & Make-Up" to R.string.department_costume,
    "Visual Effects" to R.string.department_vfx,
    "Lighting" to R.string.department_lighting,
    "Crew" to R.string.department_crew,
)

fun departmentName(res: Resources, department: String): String = DEPARTMENTS[department]?.let(res::getString) ?: department

/** What a person is known for; "Author" for someone known only from books (Open Library says Writing), "Mangaka" only from manga. */
fun knownForName(res: Resources, knownFor: String, onlyBooks: Boolean, onlyManga: Boolean = false): String = when {
    onlyBooks && knownFor == "Writing" -> res.getString(R.string.department_author)
    onlyManga && knownFor == "Writing" -> res.getString(R.string.department_mangaka)
    else -> departmentName(res, knownFor)
}

/**
 * A person's jobs as one line: "Director, screenplay, producer". Translated
 * names that come out the same (Screenplay and Writer in Russian) are written
 * once; the line starts with a capital, a translated name after it with a small letter
 * (not in German, where they are nouns).
 */
fun jobsText(res: Resources, jobs: List<String>): String {
    val locale = res.configuration.locales[0]
    val seen = mutableSetOf<String>()
    val parts = mutableListOf<String>()
    for (job in jobs) {
        val known = JOBS[job]
        val text = known?.let(res::getString) ?: job
        if (!seen.add(text)) continue
        parts +=if (parts.isNotEmpty() && known != null) lowercaseFirst(text, locale) else text
    }
    if (parts.isNotEmpty()) parts[0] = parts[0].replaceFirstChar { it.uppercaseChar() }
    return parts.joinToString(", ")
}

/** "Christopher Nolan" → "CN": the capitals of the first two words, else their first letters. */
fun initials(name: String): String {
    val words = name.split(Regex("\\s+")).filter { it.isNotEmpty() }
    val caps = words.filter { it.first().isUpperCase() }
    return (caps.ifEmpty { words }).take(2).joinToString("") { it.take(1) }
}

/** A person's photo in 2:3 ([round]: a circle) from the server's cache; the initials on a navy gradient when there is none. */
@Composable
fun PersonPhoto(name: String, profilePath: String?, modifier: Modifier = Modifier, round: Boolean = false, size: String = "w185") {
    val shape = if (round) CircleShape else RoundedCornerShape(12.dp)
    val box = modifier.then(if (round) Modifier.aspectRatio(1f) else Modifier.aspectRatio(2f / 3f)).clip(shape)
    val url = imageUrl(profilePath, size)
    if (url != null) {
        ServerImage(url, box.background(MaterialTheme.colorScheme.surfaceVariant))
    } else {
        Box(
            box.background(Brush.linearGradient(listOf(Navy, MaterialTheme.colorScheme.onSurfaceVariant))),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                initials(name),
                color = Color.White.copy(alpha = 0.9f),
                fontWeight = FontWeight.ExtraBold,
                fontSize = if (round) 14.sp else if (size == "h632") 44.sp else 26.sp,
            )
        }
    }
}

/** One person in a row of cards: the photo, the name and a line under it (a character, jobs; [accent]: the key crew's jobs in amber). */
@Composable
fun PersonCard(person: Person, line: String?, onOpen: () -> Unit, accent: Boolean = false, width: Dp = 104.dp) {
    Column(
        Modifier.width(width).clip(RoundedCornerShape(12.dp)).clickable(role = Role.Button, onClick = onOpen).semantics(mergeDescendants = true) { },
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        PersonPhoto(person.name, person.profilePath, Modifier.fillMaxWidth())
        Text(person.name, style = MaterialTheme.typography.labelLarge, maxLines = 2, overflow = TextOverflow.Ellipsis)
        if (!line.isNullOrBlank()) {
            Text(
                line,
                style = MaterialTheme.typography.bodySmall,
                fontWeight = if (accent) FontWeight.SemiBold else null,
                color = if (accent) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 3,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

/** One person in a list: a round photo, the name and a line under it (a character, jobs). */
@Composable
fun PersonRow(person: Person, line: String?, onOpen: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 56.dp).clickable(role = Role.Button, onClick = onOpen)
            .semantics(mergeDescendants = true) { }.padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        PersonPhoto(person.name, person.profilePath, Modifier.size(44.dp), round = true)
        Column(Modifier.weight(1f)) {
            Text(person.name, style = MaterialTheme.typography.titleSmall)
            if (!line.isNullOrBlank()) {
                Text(line, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}
