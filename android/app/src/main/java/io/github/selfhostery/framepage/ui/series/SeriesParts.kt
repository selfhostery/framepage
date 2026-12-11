package io.github.selfhostery.framepage.ui.series

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.disabled
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.api.Season
import io.github.selfhostery.framepage.data.api.SeasonSummary
import io.github.selfhostery.framepage.data.api.Series
import io.github.selfhostery.framepage.ui.theme.LocalExtraColors
import java.time.LocalDate
import java.time.ZoneOffset
import java.time.format.DateTimeParseException

/** Has this day (YYYY-MM-DD) come? The day is UTC's, as the server's; a missing date has not. */
fun hasAired(date: String?, today: LocalDate = LocalDate.now(ZoneOffset.UTC)): Boolean {
    if (date.isNullOrBlank()) return false
    return try {
        !LocalDate.parse(date.take(10)).isAfter(today)
    } catch (_: DateTimeParseException) {
        false
    }
}

/** Seasons in the order people browse them: the regular ones, then Specials. */
fun <T> browseOrder(seasons: List<T>, number: (T) -> Int): List<T> =
    seasons.filter { number(it) > 0 } + seasons.filter { number(it) == 0 }

/** "2022–" while it runs, "2008–2013" when it is over, "2022" for a single year. */
fun seriesYears(s: Series): String {
    val first = s.firstAirDate?.take(4) ?: s.year?.toString() ?: return ""
    if (!s.isOver) return "$first–"
    val last = s.lastAirDate?.take(4).orEmpty()
    return if (last.isNotEmpty() && last != first) "$first–$last" else first
}

/** The season's own name, else "Season 2" or "Specials". */
@Composable
fun seasonLabel(number: Int, name: String?): String = name?.takeIf { it.isNotBlank() }
    ?: if (number == 0) stringResource(R.string.specials) else stringResource(R.string.season_n, number)

@Composable
fun seasonLabel(s: SeasonSummary): String = seasonLabel(s.number, s.name)

@Composable
fun seasonLabel(s: Season): String = seasonLabel(s.number, s.name)

/** A thin bar of the share watched; the text beside it says the numbers. */
@Composable
fun ProgressLine(watched: Int, total: Int, muted: Boolean = false) {
    val share = if (total > 0) watched.toFloat() / total else 0f
    LinearProgressIndicator(
        progress = { share.coerceIn(0f, 1f) },
        color = if (muted) MaterialTheme.colorScheme.onSurfaceVariant else LocalExtraColors.current.watching,
        trackColor = MaterialTheme.colorScheme.surfaceVariant,
        drawStopIndicator = {},
        modifier = Modifier.fillMaxWidth().height(4.dp).clearAndSetSemantics { },
    )
}

/**
 * The round tick of an episode, 48 dp to hit. Watched: filled. Not aired
 * yet: a dashed circle that does nothing. [toggle]: an episode's own tick,
 * read by TalkBack as on or off; otherwise a button ("Mark S2 E5 watched").
 */
@Composable
fun EpisodeTick(
    watched: Boolean,
    aired: Boolean,
    enabled: Boolean,
    description: String,
    onClick: () -> Unit,
    toggle: Boolean = false,
) {
    val done = LocalExtraColors.current.completed
    val line = MaterialTheme.colorScheme.outline
    val active = aired && enabled
    val base = Modifier.size(48.dp).clip(CircleShape)
    val action = when {
        toggle -> base.toggleable(value = watched, enabled = active, role = Role.Checkbox) { onClick() }
            .semantics { contentDescription = description }
        else -> base.clickable(enabled = active, role = Role.Button, onClick = onClick)
            .clearAndSetSemantics {
                contentDescription = description
                role = Role.Button
                if (!active) disabled()
            }
    }
    Box(action, contentAlignment = Alignment.Center) {
        val circle = Modifier.size(40.dp).clip(CircleShape)
        val look = when {
            watched -> circle.background(done)
            !aired -> circle.drawBehind {
                val stroke = 2.dp.toPx()
                drawCircle(
                    color = line.copy(alpha = 0.6f),
                    radius = size.minDimension / 2 - stroke / 2,
                    center = Offset(size.width / 2, size.height / 2),
                    style = Stroke(width = stroke, pathEffect = PathEffect.dashPathEffect(floatArrayOf(6f, 6f))),
                )
            }
            else -> circle.border(2.dp, line, CircleShape)
        }
        Box(look, contentAlignment = Alignment.Center) {
            Icon(
                Icons.Filled.Check,
                contentDescription = null,
                modifier = Modifier.size(22.dp),
                tint = when {
                    watched -> MaterialTheme.colorScheme.surface
                    !aired -> line.copy(alpha = 0.45f)
                    else -> MaterialTheme.colorScheme.onSurfaceVariant
                },
            )
        }
    }
}
