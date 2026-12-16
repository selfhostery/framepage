package io.github.selfhostery.framepage.ui.title

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.History
import androidx.compose.material.icons.outlined.PlayCircle
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.ui.admin.EditCategoriesButton
import io.github.selfhostery.framepage.ui.librarytypes.AddWithTypeViewModel
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.EpisodeRef
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.OnServer
import io.github.selfhostery.framepage.data.api.Ratings
import io.github.selfhostery.framepage.data.api.ServerProgress
import io.github.selfhostery.framepage.data.api.ServerRating
import io.github.selfhostery.framepage.data.api.Suggestion
import io.github.selfhostery.framepage.data.api.Watches
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.MessageState
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.common.ServerImage
import io.github.selfhostery.framepage.ui.common.clockTime
import io.github.selfhostery.framepage.ui.common.compactNumber
import io.github.selfhostery.framepage.ui.common.decimal
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.common.imageUrl
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.ui.library.formatRating
import io.github.selfhostery.framepage.ui.library.isReadType
import io.github.selfhostery.framepage.ui.library.categoryLabel
import io.github.selfhostery.framepage.ui.library.statusLabel
import io.github.selfhostery.framepage.ui.movie.StarRating
import io.github.selfhostery.framepage.ui.movie.StatusDot
import io.github.selfhostery.framepage.ui.movie.statusColor
import io.github.selfhostery.framepage.ui.theme.LocalExtraColors
import java.util.Locale

// The parts of a title's page shared by the movie and the series pages.

val Navy = Color(0xFF071A33)
val Amber = Color(0xFFFFB91F)

/** The page couldn't be loaded: a title that doesn't exist, TMDB's trouble on the first open, or the usual errors. */
@Composable
fun LoadFailure(failure: ApiFailure, server: String, notFoundCode: String, notFoundText: Int, icon: ImageVector, onRetry: () -> Unit) {
    val code = (failure as? ApiFailure.Server)?.code
    val res = LocalResources.current
    when (code) {
        notFoundCode -> MessageState(icon, stringResource(notFoundText), "")
        "tmdb_unavailable", "tmdb_rate_limited", "tmdb_key_missing", "tmdb_key_rejected", "openlibrary_unavailable", "openlibrary_rate_limited", "anilist_unavailable", "anilist_rate_limited" -> MessageState(
            icon = icon,
            title = stringResource(R.string.error_server_title),
            text = failureText(res, failure, server),
            action = { PrimaryButton(stringResource(R.string.retry), onRetry) },
        )
        else -> ErrorState(failure, server, onRetry)
    }
}

/**
 * The navy hero while the page loads; opened from TMDB's (or Open Library's)
 * results, it says that the title is being imported ([importingTitle]: a book's comes from Open Library).
 */
@Composable
fun TitleLoading(title: String?, importing: Boolean, loading: String, importingTitle: Int = R.string.importing_title) {
    Column(Modifier.fillMaxSize()) {
        Box(Modifier.fillMaxWidth().height(260.dp).background(Navy))
        if (importing && title != null) {
            Column(
                Modifier.fillMaxWidth().padding(28.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                CircularProgressIndicator(Modifier.size(28.dp))
                Text(stringResource(importingTitle, title), style = MaterialTheme.typography.titleMedium)
                Text(
                    stringResource(R.string.importing_text),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        } else {
            LinearProgressIndicator(Modifier.fillMaxWidth().semantics { contentDescription = loading })
        }
    }
}

/** Back and ⋮ (Open in browser, Remove from library) over the hero; [webPath] is the page's address on the website. */
@Composable
fun TitleTopActions(webPath: String?, inLibrary: Boolean, onBack: () -> Unit, onRemove: () -> Unit) {
    val container = LocalAppContainer.current
    val context = LocalContext.current
    var menu by rememberSaveable { mutableStateOf(false) }
    val colors = IconButtonDefaults.iconButtonColors(containerColor = Navy.copy(alpha = 0.55f), contentColor = Color.White)
    Row(Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = 8.dp, vertical = 4.dp)) {
        IconButton(onClick = onBack, colors = colors) {
            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = stringResource(R.string.back))
        }
        Spacer(Modifier.weight(1f))
        if (webPath != null) {
            Box {
                IconButton(onClick = { menu = true }, colors = colors) {
                    Icon(Icons.Filled.MoreVert, contentDescription = stringResource(R.string.more_options))
                }
                DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                    DropdownMenuItem(
                        text = { Text(stringResource(R.string.open_in_browser)) },
                        leadingIcon = { Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null) },
                        onClick = {
                            menu = false
                            container.session.state.value.server?.resolve(webPath)?.let { container.browser.open(context, it.toString()) }
                        },
                    )
                    if (inLibrary) {
                        DropdownMenuItem(
                            text = { Text(stringResource(R.string.remove_from_library), color = MaterialTheme.colorScheme.error) },
                            leadingIcon = { Icon(Icons.Outlined.Delete, contentDescription = null, tint = MaterialTheme.colorScheme.error) },
                            onClick = {
                                menu = false
                                onRemove()
                            },
                        )
                    }
                }
            }
        }
    }
}

/** "Remove your rating?" before a rated title goes to Plan to watch ([explain]: a book's or a manga's goes to Want to read). */
@Composable
fun PlanningDialog(name: String, rating: Double?, onConfirm: () -> Unit, onCancel: () -> Unit, explain: Int = R.string.planning_explain) {
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text(stringResource(R.string.planning_question)) },
        text = { Text(stringResource(explain, name, rating?.let(::formatRating).orEmpty())) },
        confirmButton = { TextButton(onClick = onConfirm) { Text(stringResource(R.string.planning_confirm)) } },
        dismissButton = { TextButton(onClick = onCancel) { Text(stringResource(R.string.cancel)) } },
    )
}

@Composable
fun SectionTitle(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.titleLarge,
        modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 24.dp, bottom = 10.dp).semantics { heading() },
    )
}

/** The backdrop (or the poster, blurred) under a navy scrim, with the poster, the title and the meta line in white. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun Hero(
    title: String,
    originalTitle: String,
    posterPath: String,
    backdropPath: String?,
    meta: List<String>,
    categories: List<String>,
    genres: List<String>,
    /** Administrator's view only: the categories were set by hand (a note under them). */
    categoriesManual: Boolean = false,
    /** Administrator's view only: opens the edit of the categories; null hides the button. */
    onEditCategories: (() -> Unit)? = null,
    /** A line under the title before the meta line: a book's authors or a manga's makers, each a link to their page. */
    byline: (@Composable () -> Unit)? = null,
) {
    val backdrop = imageUrl(backdropPath, "w780")
    val blurred = if (backdrop == null) imageUrl(posterPath, "w342") else null
    Box(Modifier.fillMaxWidth().heightIn(min = 300.dp).background(Navy)) {
        when {
            backdrop != null -> ServerImage(backdrop, Modifier.matchParentSize())
            blurred != null -> ServerImage(blurred, Modifier.matchParentSize().blur(24.dp))
        }
        Box(
            Modifier.matchParentSize().background(
                Brush.verticalGradient(0f to Navy.copy(alpha = 0.35f), 0.45f to Navy.copy(alpha = 0.55f), 1f to Navy.copy(alpha = 0.97f)),
            ),
        )
        Row(
            Modifier.align(Alignment.BottomStart).fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 96.dp, bottom = 16.dp),
            horizontalArrangement = Arrangement.spacedBy(14.dp),
            verticalAlignment = Alignment.Bottom,
        ) {
            PosterImage(posterPath, title, Modifier.width(100.dp), corner = 8.dp)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    title,
                    style = MaterialTheme.typography.headlineSmall,
                    color = Color.White,
                    modifier = Modifier.semantics { heading() },
                )
                if (originalTitle.isNotEmpty() && originalTitle != title) {
                    Text(originalTitle, style = MaterialTheme.typography.bodySmall, color = Color.White.copy(alpha = 0.75f))
                }
                byline?.invoke()
                if (meta.isNotEmpty()) {
                    Text(meta.joinToString(" · "), style = MaterialTheme.typography.bodyMedium, color = Color.White.copy(alpha = 0.85f))
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    for (k in categories.filter { it != "live_action" }) {
                        Text(
                            categoryLabel(k),
                            style = MaterialTheme.typography.labelSmall,
                            color = Navy,
                            modifier = Modifier.clip(RoundedCornerShape(50)).background(Amber).padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                    if (onEditCategories != null) EditCategoriesButton(onEditCategories)
                    if (genres.isNotEmpty()) {
                        Text(genres.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = Color.White.copy(alpha = 0.75f))
                    }
                }
                if (onEditCategories != null && categoriesManual) {
                    Text(stringResource(R.string.category_by_hand), style = MaterialTheme.typography.bodySmall, color = Color.White.copy(alpha = 0.8f))
                }
            }
        }
    }
}

/** The card of Mine: the user's own data for the title. */
@Composable
fun MineFrame(content: @Composable ColumnScope.() -> Unit) {
    Column(
        Modifier.padding(16.dp).fillMaxWidth().clip(RoundedCornerShape(16.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(16.dp))
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Text(stringResource(R.string.mine), style = MaterialTheme.typography.titleLarge, modifier = Modifier.semantics { heading() })
        content()
    }
}

/** The status as a button that opens the sheet of statuses; [book]: named for reading. */
@Composable
fun StatusButton(status: String, book: Boolean = false, onClick: () -> Unit) {
    val label = statusLabel(status, book)
    val description = stringResource(R.string.status_change, label)
    val color = statusColor(status)
    Row(
        Modifier.fillMaxWidth().heightIn(min = 52.dp).clip(RoundedCornerShape(12.dp))
            .border(1.5.dp, color.copy(alpha = 0.7f), RoundedCornerShape(12.dp))
            .clickable(role = Role.Button, onClick = onClick)
            .clearAndSetSemantics {
                contentDescription = description
                role = Role.Button
            }
            .padding(horizontal = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        StatusDot(status)
        Text(label, style = MaterialTheme.typography.titleSmall, color = color, modifier = Modifier.weight(1f))
        Icon(Icons.Filled.ArrowDropDown, contentDescription = null)
    }
}

/** My rating out of ten stars in halves, with Clear; none while planned ([rateAfter] says when it can be: a book's or a manga's once read). */
@Composable
fun RatingBlock(entry: LibraryEntry, plex: ServerRating?, onRate: (Double?) -> Unit, rateAfter: Int = R.string.rate_after_watching) {
    val planning = entry.status == "planning"
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Text(stringResource(R.string.my_rating_label), style = MaterialTheme.typography.titleSmall)
            Spacer(Modifier.width(10.dp))
            Text(
                (entry.rating?.let(::formatRating) ?: "–") + "/10",
                style = MaterialTheme.typography.titleSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.weight(1f))
            if (entry.rating != null && !planning) {
                TextButton(onClick = { onRate(null) }) { Text(stringResource(R.string.rating_clear)) }
            }
        }
        StarRating(entry.rating, enabled = !planning, onChange = onRate)
        if (planning) {
            Text(stringResource(rateAfter), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        plex?.let {
            Spacer(Modifier.height(6.dp))
            PlexRatingChip(it)
        }
    }
}

/** "Plex ★ 8": the user's own rating in Plex, beside the one here and never copied into it. */
@Composable
fun PlexRatingChip(r: ServerRating) {
    val value = formatRating(r.value)
    val description = stringResource(R.string.plex_rating_desc, value, r.server)
    Text(
        stringResource(R.string.plex_rating, value),
        style = MaterialTheme.typography.labelLarge,
        modifier = Modifier.clip(RoundedCornerShape(50)).border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(50))
            .padding(horizontal = 10.dp, vertical = 4.dp)
            .clearAndSetSemantics { contentDescription = description },
    )
}

/** Where the user stopped in Plex; for a series, the episode's code comes first. */
@Composable
fun PlexProgress(p: ServerProgress?) {
    if (p == null) return
    val long = p.duration >= 3600
    val text = stringResource(
        if (p.rewatch) R.string.plex_rewatching else R.string.plex_progress,
        p.percent,
        clockTime(p.position, long),
        clockTime(p.duration, long),
    )
    val episode = if (p.season != null && p.episode != null) stringResource(R.string.episode_code, p.season, p.episode) + " · " else ""
    val label = stringResource(R.string.plex_progress_label)
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Icon(Icons.Outlined.PlayCircle, contentDescription = null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(episode + text, style = MaterialTheme.typography.bodyMedium)
        }
        LinearProgressIndicator(
            progress = { p.percent / 100f },
            color = LocalExtraColors.current.watching,
            modifier = Modifier.fillMaxWidth().semantics { contentDescription = label },
        )
    }
}

/** "Watched 12 March 2025 on Example Home · 3 times"; a tap unfolds the plays. */
@Composable
fun WatchHistory(w: Watches, locale: Locale) {
    val lastAt = w.lastAt
    val lastServer = w.lastServer
    if (w.count == 0 || lastAt == null || lastServer == null) return
    var open by rememberSaveable { mutableStateOf(false) }
    val line = stringResource(R.string.watched_on, longDate(lastAt, locale), lastServer) +
        if (w.count > 1) " · " + pluralStringResource(R.plurals.watch_times, w.count, w.count) else ""
    val expanded = stringResource(if (open) R.string.history_open else R.string.history_closed)
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(
            Modifier.fillMaxWidth().heightIn(min = 48.dp).clip(RoundedCornerShape(8.dp))
                .clickable(role = Role.Button) { open = !open }
                .semantics { stateDescription = expanded },
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Icon(Icons.Outlined.History, contentDescription = null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(line, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.weight(1f))
            Icon(if (open) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (open) {
            Column(Modifier.padding(start = 26.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                for (p in w.plays) {
                    val episode = if (p.season != null && p.episode != null) stringResource(R.string.episode_code, p.season, p.episode) + " · " else ""
                    Text(episode + stringResource(R.string.watch_play, longDate(p.at, locale), p.server), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                val earlier = w.count - w.plays.size
                if (earlier > 0) {
                    Text(pluralStringResource(R.plurals.watch_earlier, earlier, earlier), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
    }
}

/** One row per server the title is on; a tap opens it in Plex (the app when it takes the link). */
@Composable
fun OnYourServer(servers: List<OnServer>) {
    val container = LocalAppContainer.current
    val context = LocalContext.current
    for (s in servers) {
        val description = stringResource(R.string.on_server_open, s.name)
        Row(
            Modifier.fillMaxWidth().heightIn(min = 48.dp).clip(RoundedCornerShape(12.dp))
                .background(MaterialTheme.colorScheme.surfaceVariant)
                .clickable(role = Role.Button) { container.browser.view(context, s.url) }
                .clearAndSetSemantics {
                    contentDescription = description
                    role = Role.Button
                }
                .padding(horizontal = 12.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Icon(Icons.Outlined.Dns, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
            Text(
                stringResource(R.string.on_your_server) + " · " + s.name,
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.weight(1f),
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null, Modifier.size(18.dp))
        }
    }
}

@Composable
fun SuggestionBox(s: Suggestion, entry: LibraryEntry?, answering: Boolean, onAnswer: (Suggestion, Boolean) -> Unit) {
    val waits = s.kind == "rating" && (entry == null || entry.status == "planning")
    Column(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(14.dp))
            .background(Amber.copy(alpha = 0.10f))
            .border(1.5.dp, Amber.copy(alpha = 0.7f), RoundedCornerShape(14.dp))
            .padding(horizontal = 14.dp, vertical = 12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Icon(Icons.Outlined.AutoAwesome, contentDescription = null, Modifier.size(16.dp), tint = MaterialTheme.colorScheme.primary)
            Text(stringResource(R.string.suggest_from), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
        }
        Text(suggestionText(s, entry), style = MaterialTheme.typography.bodyMedium)
        if (waits) {
            Text(stringResource(R.string.suggest_rating_waits), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(onClick = { onAnswer(s, true) }, enabled = !answering && !waits, modifier = Modifier.weight(1f).heightIn(min = 48.dp)) {
                Text(stringResource(R.string.suggest_accept))
            }
            OutlinedButton(onClick = { onAnswer(s, false) }, enabled = !answering, modifier = Modifier.weight(1f).heightIn(min = 48.dp)) {
                Text(stringResource(R.string.suggest_decline))
            }
        }
    }
}

/** "1–3, 5": episode numbers (sorted) as ranges. */
fun numberRanges(numbers: List<Int>): String {
    val runs = mutableListOf<IntArray>()
    for (n in numbers.sorted()) {
        val last = runs.lastOrNull()
        if (last != null && n == last[1] + 1) last[1] = n else runs += intArrayOf(n, n)
    }
    return runs.joinToString(", ") { (a, b) -> if (a == b) "$a" else "$a–$b" }
}

/** "episodes 1–5 of season 1, special 1": what a suggestion ticks, by season. */
@Composable
fun episodesText(episodes: List<EpisodeRef>): String =
    episodes.groupBy { it.season }.map { (season, list) ->
        val numbers = numberRanges(list.map { it.number })
        if (season == 0) {
            pluralStringResource(R.plurals.suggest_specials, list.size, numbers)
        } else {
            pluralStringResource(R.plurals.suggest_episodes, list.size, numbers, season)
        }
    }.joinToString(", ")

/** What Plex saw and what accepting it does, with the current value beside the suggested one (as on the website). */
@Composable
private fun suggestionText(s: Suggestion, entry: LibraryEntry?): String {
    if (s.kind == "rating") {
        val value = s.rating ?: return stringResource(R.string.suggest_rating_remove)
        val mine = entry?.rating
        return if (mine != null) {
            stringResource(R.string.suggest_rating_update, formatRating(value), formatRating(mine))
        } else {
            stringResource(R.string.suggest_rating_copy, formatRating(value))
        }
    }
    val to = statusLabel(s.status ?: "watching")
    val server = s.server ?: "Plex"
    val episodes = if (s.episodes.isNotEmpty()) episodesText(s.episodes) else ""
    if (entry == null) {
        if (episodes.isNotEmpty()) return stringResource(R.string.suggest_add_tick, to, episodes)
        return stringResource(if (s.status == "completed") R.string.suggest_watched_add else R.string.suggest_started_add, server, to)
    }
    if (entry.status == s.status) return stringResource(R.string.suggest_tick, episodes)
    val from = statusLabel(entry.status)
    return if (episodes.isNotEmpty()) stringResource(R.string.suggest_change_tick, from, to, episodes) else stringResource(R.string.suggest_change, from, to)
}

private data class RatingTile(val source: String, val value: String, val note: String)

/** TMDB, IMDb, Rotten Tomatoes and Metacritic, one tile per value, two in a row. */
@Composable
fun RatingsBlock(voteAverage: Double?, voteCount: Long?, ratings: Ratings?, locale: Locale) {
    val tiles = buildList {
        val votesText: @Composable (Long?) -> String = { n -> n?.let { pluralStringResource(R.plurals.votes, it.coerceAtMost(Int.MAX_VALUE.toLong()).toInt(), compactNumber(it, locale)) }.orEmpty() }
        voteAverage?.let { add(RatingTile("TMDB", decimal(it, locale), votesText(voteCount))) }
        val r = ratings
        r?.imdb?.let { add(RatingTile("IMDb", decimal(it.value, locale), votesText(it.votes))) }
        r?.rottenTomatoes?.critics?.let { add(RatingTile("Rotten Tomatoes", "${it.value.toInt()}%", stringResource(R.string.ratings_critics))) }
        r?.rottenTomatoes?.audience?.let { add(RatingTile("Rotten Tomatoes", "${it.value.toInt()}%", stringResource(R.string.ratings_audience))) }
        r?.metacritic?.critics?.let { add(RatingTile("Metacritic", it.value.toInt().toString(), stringResource(R.string.ratings_critics))) }
        r?.metacritic?.users?.let { add(RatingTile("Metacritic", decimal(it.value, locale), stringResource(R.string.ratings_users))) }
    }
    if (tiles.isEmpty()) return
    SectionTitle(stringResource(R.string.ratings_label))
    Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        for (pair in tiles.chunked(2)) {
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                for (t in pair) {
                    val description = listOf(t.source, t.value, t.note).filter { it.isNotEmpty() }.joinToString(", ")
                    Column(
                        Modifier.weight(1f).clip(RoundedCornerShape(12.dp))
                            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(12.dp))
                            .padding(12.dp)
                            .clearAndSetSemantics { contentDescription = description },
                    ) {
                        Text(t.source.uppercase(locale), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(t.value, style = MaterialTheme.typography.headlineSmall)
                        if (t.note.isNotEmpty()) Text(t.note, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
                if (pair.size == 1) Spacer(Modifier.weight(1f))
            }
        }
    }
}

/** Label above value, one per row. */
@Composable
fun FactsBlock(rows: List<Pair<String, String>>) {
    if (rows.isEmpty()) return
    SectionTitle(stringResource(R.string.facts))
    Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        for ((label, value) in rows) {
            Column(Modifier.semantics(mergeDescendants = true) { }) {
                Text(label, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(value, style = MaterialTheme.typography.bodyMedium)
            }
        }
    }
}

@Composable
fun Overview(text: String?, title: Int = R.string.overview) {
    val t = text?.takeIf { it.isNotBlank() } ?: return
    SectionTitle(stringResource(title))
    Text(t, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.padding(horizontal = 16.dp))
}

@Composable
fun DataFromTmdb() {
    Text(
        stringResource(R.string.data_from_tmdb),
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 28.dp, bottom = 24.dp),
    )
}

/** "Added on 29 November 2026". */
@Composable
fun AddedOn(entry: LibraryEntry, locale: Locale) {
    entry.addedAt?.let {
        Text(
            stringResource(R.string.added_on, longDate(it, locale)),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** Whether the user's library holds [type] (`movie`, `series`); a title of a type turned off has no Mine, only [AddWithType]. */
@Composable
fun libraryHoldsType(type: String): Boolean {
    val session by LocalAppContainer.current.session.state.collectAsStateWithLifecycle()
    return session.account?.holds(type) != false
}

/**
 * In place of Mine on a title of a type the user's library doesn't hold. A
 * title the library kept from before ([kept]) shows its status and rating to
 * read only (with [extra]: a series' progress) and "Turn movies on", which
 * turns the type on and adds nothing. Any other title has the ordinary "Add
 * to library" button; after the question it turns the type on and adds it.
 */
@Composable
fun AddWithType(id: String, type: String, name: String, kept: LibraryEntry?, extra: (@Composable () -> Unit)? = null) {
    val container = LocalAppContainer.current
    val vm: AddWithTypeViewModel = viewModel(key = "add-with-type-$id") {
        AddWithTypeViewModel(
            id, type, container.api, container.session, container.network, container.language,
            container.messages, container.libraryChanges,
        )
    }
    val state by vm.state.collectAsStateWithLifecycle()
    val book = isReadType(type)
    // The texts of the type: "Movies are turned off…", "Turn books on", "Add series to your library?".
    val keptText = when (type) {
        "movie" -> R.string.library_types_kept_movies
        "book" -> R.string.library_types_kept_books
        "manga" -> R.string.library_types_kept_manga
        else -> R.string.library_types_kept_series
    }
    val turnOn = when (type) {
        "movie" -> R.string.library_types_turn_on_movies
        "book" -> R.string.library_types_turn_on_books
        "manga" -> R.string.library_types_turn_on_manga
        else -> R.string.library_types_turn_on_series
    }
    if (kept != null) {
        MineFrame {
            Text(
                stringResource(R.string.library_types_in_library, statusLabel(kept.status, book)),
                style = MaterialTheme.typography.titleSmall,
            )
            kept.rating?.let {
                Text(stringResource(R.string.library_types_your_rating, formatRating(it)), style = MaterialTheme.typography.bodyMedium)
            }
            extra?.invoke()
            Text(
                stringResource(keptText),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            PrimaryButton(
                stringResource(turnOn),
                onClick = vm::turnOn,
                busy = state.busy,
                modifier = Modifier.fillMaxWidth(),
            )
        }
        return
    }
    MineFrame {
        PrimaryButton(
            stringResource(if (state.busy) R.string.adding else R.string.add_to_library),
            onClick = vm::ask,
            busy = state.busy,
            icon = Icons.Filled.Add,
            modifier = Modifier.fillMaxWidth(),
        )
    }
    if (state.asking) {
        AlertDialog(
            onDismissRequest = vm::cancel,
            title = {
                Text(
                    stringResource(
                        when (type) {
                            "movie" -> R.string.library_types_add_movies_title
                            "book" -> R.string.library_types_add_books_title
                            "manga" -> R.string.library_types_add_manga_title
                            else -> R.string.library_types_add_series_title
                        },
                    ),
                )
            },
            text = {
                Text(
                    stringResource(
                        when (type) {
                            "movie" -> R.string.library_types_add_movies_text
                            "book" -> R.string.library_types_add_books_text
                            "manga" -> R.string.library_types_add_manga_text
                            else -> R.string.library_types_add_series_text
                        },
                        name,
                    ),
                )
            },
            confirmButton = { TextButton(onClick = { vm.confirm(name, kept) }) { Text(stringResource(R.string.library_types_add_confirm)) } },
            dismissButton = { TextButton(onClick = vm::cancel) { Text(stringResource(R.string.cancel)) } },
        )
    }
}
