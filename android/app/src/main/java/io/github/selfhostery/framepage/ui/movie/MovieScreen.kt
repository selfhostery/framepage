package io.github.selfhostery.framepage.ui.movie

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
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
import androidx.compose.material.icons.outlined.Movie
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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.blur
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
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
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.Entry
import io.github.selfhostery.framepage.data.api.Movie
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
import io.github.selfhostery.framepage.ui.common.countryName
import io.github.selfhostery.framepage.ui.common.decimal
import io.github.selfhostery.framepage.ui.common.dollars
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.common.imageUrl
import io.github.selfhostery.framepage.ui.common.languageName
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.ui.library.MOVIE_STATUSES
import io.github.selfhostery.framepage.ui.library.formatRating
import io.github.selfhostery.framepage.ui.library.kindLabel
import io.github.selfhostery.framepage.ui.library.statusLabel
import io.github.selfhostery.framepage.ui.theme.LocalExtraColors
import java.util.Locale

private val Navy = Color(0xFF071A33)
private val Amber = Color(0xFFFFB91F)

/**
 * The movie page: the hero, Mine (Plex's suggestions, where it is on the
 * user's servers, the status, the rating, Plex's rating, progress and
 * history), then the ratings, the overview, the cast and the facts.
 * [importing]: opened from TMDB's results, so the first open may wait for
 * the import, and the page says so.
 */
@Composable
fun MovieScreen(vm: MovieViewModel, title: String?, importing: Boolean, onBack: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    LaunchedEffect(locale) { vm.languageMaybeChanged() }

    val movie = state.movie
    Box(Modifier.fillMaxSize()) {
        when {
            movie != null -> MovieContent(movie, state, vm, locale)
            state.failure != null -> Column(Modifier.fillMaxSize().statusBarsPadding().padding(top = 56.dp)) {
                LoadFailure(state.failure!!, serverName, vm::retry)
            }
            else -> Loading(title, importing)
        }
        TopActions(movie, onBack, vm)
    }
    if (state.confirmPlanning) {
        val entry = movie?.entry
        AlertDialog(
            onDismissRequest = vm::cancelPlanning,
            title = { Text(stringResource(R.string.planning_question)) },
            text = { Text(stringResource(R.string.planning_explain, movie?.title.orEmpty(), entry?.rating?.let(::formatRating).orEmpty())) },
            confirmButton = { TextButton(onClick = vm::confirmPlanning) { Text(stringResource(R.string.planning_confirm)) } },
            dismissButton = { TextButton(onClick = vm::cancelPlanning) { Text(stringResource(R.string.cancel)) } },
        )
    }
}

@Composable
private fun LoadFailure(failure: ApiFailure, server: String, onRetry: () -> Unit) {
    val code = (failure as? ApiFailure.Server)?.code
    val res = LocalResources.current
    when (code) {
        "movie_not_found" -> MessageState(Icons.Outlined.Movie, stringResource(R.string.error_movie_not_found), "")
        "tmdb_unavailable", "tmdb_rate_limited", "tmdb_key_missing", "tmdb_key_rejected" -> MessageState(
            icon = Icons.Outlined.Movie,
            title = stringResource(R.string.error_server_title),
            text = failureText(res, failure, server),
            action = { PrimaryButton(stringResource(R.string.retry), onRetry) },
        )
        else -> ErrorState(failure, server, onRetry)
    }
}

@Composable
private fun Loading(title: String?, importing: Boolean) {
    Column(Modifier.fillMaxSize()) {
        Box(Modifier.fillMaxWidth().height(260.dp).background(Navy))
        if (importing && title != null) {
            Column(
                Modifier.fillMaxWidth().padding(28.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                CircularProgressIndicator(Modifier.size(28.dp))
                Text(stringResource(R.string.importing_title, title), style = MaterialTheme.typography.titleMedium)
                Text(
                    stringResource(R.string.importing_text),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        } else {
            val loading = stringResource(R.string.movie_loading)
            LinearProgressIndicator(Modifier.fillMaxWidth().semantics { contentDescription = loading })
        }
    }
}

/** Back and ⋮ (Open in browser, Remove from my list) over the hero. */
@Composable
private fun TopActions(movie: Movie?, onBack: () -> Unit, vm: MovieViewModel) {
    val container = LocalAppContainer.current
    val context = LocalContext.current
    var menu by rememberSaveable { mutableStateOf(false) }
    val colors = IconButtonDefaults.iconButtonColors(containerColor = Navy.copy(alpha = 0.55f), contentColor = Color.White)
    Row(Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = 8.dp, vertical = 4.dp)) {
        IconButton(onClick = onBack, colors = colors) {
            Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = stringResource(R.string.back))
        }
        Spacer(Modifier.weight(1f))
        if (movie != null) {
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
                            container.session.state.value.server?.resolve("movies/${movie.id}")?.let { container.browser.open(context, it.toString()) }
                        },
                    )
                    if (movie.entry != null) {
                        DropdownMenuItem(
                            text = { Text(stringResource(R.string.remove_from_list), color = MaterialTheme.colorScheme.error) },
                            leadingIcon = { Icon(Icons.Outlined.Delete, contentDescription = null, tint = MaterialTheme.colorScheme.error) },
                            onClick = {
                                menu = false
                                vm.remove()
                            },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun MovieContent(m: Movie, state: MovieState, vm: MovieViewModel, locale: Locale) {
    Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState())) {
        Hero(m)
        MineCard(m, state, vm, locale)
        RatingsBlock(m, locale)
        m.overview?.takeIf { it.isNotBlank() }?.let { text ->
            SectionTitle(stringResource(R.string.overview))
            Text(text, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.padding(horizontal = 16.dp))
        }
        if (m.cast.isNotEmpty()) {
            SectionTitle(stringResource(R.string.cast))
            CastRow(m)
        }
        Facts(m, locale)
        Text(
            stringResource(R.string.data_from_tmdb),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 28.dp, bottom = 24.dp),
        )
    }
}

@Composable
private fun SectionTitle(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.titleLarge,
        modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 24.dp, bottom = 10.dp).semantics { heading() },
    )
}

/** The backdrop (or the poster, blurred) under a navy scrim, with the poster, the title and the meta line in white. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Hero(m: Movie) {
    val backdrop = imageUrl(m.backdropPath, "w780")
    val blurred = if (backdrop == null) imageUrl(m.posterPath, "w342") else null
    val runtime = m.runtime?.takeIf { it > 0 }?.let { stringResource(R.string.runtime, it / 60, it % 60) }
    val meta = listOfNotNull(m.year?.toString(), m.release?.certification?.takeIf { it.isNotBlank() }, runtime, m.directors.firstOrNull())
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
            PosterImage(m.posterPath, m.title, Modifier.width(100.dp), corner = 8.dp)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(
                    m.title,
                    style = MaterialTheme.typography.headlineSmall,
                    color = Color.White,
                    modifier = Modifier.semantics { heading() },
                )
                if (m.originalTitle.isNotEmpty() && m.originalTitle != m.title) {
                    Text(m.originalTitle, style = MaterialTheme.typography.bodySmall, color = Color.White.copy(alpha = 0.75f))
                }
                if (meta.isNotEmpty()) {
                    Text(meta.joinToString(" · "), style = MaterialTheme.typography.bodyMedium, color = Color.White.copy(alpha = 0.85f))
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    for (k in m.kinds.filter { it != "live_action" }) {
                        Text(
                            kindLabel(k),
                            style = MaterialTheme.typography.labelSmall,
                            color = Navy,
                            modifier = Modifier.clip(RoundedCornerShape(50)).background(Amber).padding(horizontal = 8.dp, vertical = 2.dp),
                        )
                    }
                    if (m.genres.isNotEmpty()) {
                        Text(m.genres.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = Color.White.copy(alpha = 0.75f))
                    }
                }
            }
        }
    }
}

@Composable
private fun MineCard(m: Movie, state: MovieState, vm: MovieViewModel, locale: Locale) {
    val entry = m.entry
    var sheet by rememberSaveable { mutableStateOf(false) }
    Column(
        Modifier.padding(16.dp).fillMaxWidth().clip(RoundedCornerShape(16.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer)
            .border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(16.dp))
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Text(stringResource(R.string.mine), style = MaterialTheme.typography.titleLarge, modifier = Modifier.semantics { heading() })
        for (s in m.suggestions) SuggestionBox(s, entry, state.answering, locale, vm)
        OnYourServer(m)
        if (entry != null) {
            StatusButton(entry.status) { sheet = true }
            PlexProgress(m.serverProgress)
            RatingBlock(entry, m.serverRating, vm)
            WatchHistory(m.watches, locale)
            entry.addedAt?.let {
                Text(
                    stringResource(R.string.added_on, longDate(it, locale)),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        } else {
            Text(stringResource(R.string.not_in_list), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            PrimaryButton(
                stringResource(if (state.adding) R.string.adding else R.string.add_to_list),
                onClick = { sheet = true },
                busy = state.adding,
                icon = Icons.Filled.Add,
                modifier = Modifier.fillMaxWidth(),
            )
            m.serverRating?.let { PlexRatingChip(it) }
            PlexProgress(m.serverProgress)
            WatchHistory(m.watches, locale)
        }
    }
    if (sheet) {
        StatusSheet(
            title = stringResource(if (entry == null) R.string.add_to_list else R.string.status),
            subtitle = m.title,
            statuses = MOVIE_STATUSES,
            current = entry?.status,
            onChoose = { s -> if (entry == null) vm.add(s) else vm.setStatus(s) },
            onDismiss = { sheet = false },
            onRemove = if (entry != null) vm::remove else null,
        )
    }
}

@Composable
private fun StatusButton(status: String, onClick: () -> Unit) {
    val label = statusLabel(status)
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

@Composable
private fun RatingBlock(entry: Entry, plex: ServerRating?, vm: MovieViewModel) {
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
                TextButton(onClick = { vm.setRating(null) }) { Text(stringResource(R.string.rating_clear)) }
            }
        }
        StarRating(entry.rating, enabled = !planning, onChange = vm::setRating)
        if (planning) {
            Text(stringResource(R.string.rate_after_watching), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        plex?.let {
            Spacer(Modifier.height(6.dp))
            PlexRatingChip(it)
        }
    }
}

/** "Plex ★ 8": the user's own rating in Plex, beside the one here and never copied into it. */
@Composable
private fun PlexRatingChip(r: ServerRating) {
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

@Composable
private fun PlexProgress(p: ServerProgress?) {
    if (p == null) return
    val long = p.duration >= 3600
    val text = stringResource(
        if (p.rewatch) R.string.plex_rewatching else R.string.plex_progress,
        p.percent,
        clockTime(p.position, long),
        clockTime(p.duration, long),
    )
    val label = stringResource(R.string.plex_progress_label)
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Icon(Icons.Outlined.PlayCircle, contentDescription = null, Modifier.size(18.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(text, style = MaterialTheme.typography.bodyMedium)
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
private fun WatchHistory(w: Watches, locale: Locale) {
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
                    Text(stringResource(R.string.watch_play, longDate(p.at, locale), p.server), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                val earlier = w.count - w.plays.size
                if (earlier > 0) {
                    Text(pluralStringResource(R.plurals.watch_earlier, earlier, earlier), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        }
    }
}

/** One row per server the movie is on; a tap opens it in Plex (the app when it takes the link). */
@Composable
private fun OnYourServer(m: Movie) {
    val container = LocalAppContainer.current
    val context = LocalContext.current
    for (s in m.onServers) {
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
private fun SuggestionBox(s: Suggestion, entry: Entry?, answering: Boolean, locale: Locale, vm: MovieViewModel) {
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
            Button(onClick = { vm.answer(s, accept = true) }, enabled = !answering && !waits, modifier = Modifier.weight(1f).heightIn(min = 48.dp)) {
                Text(stringResource(R.string.suggest_accept))
            }
            OutlinedButton(onClick = { vm.answer(s, accept = false) }, enabled = !answering, modifier = Modifier.weight(1f).heightIn(min = 48.dp)) {
                Text(stringResource(R.string.suggest_decline))
            }
        }
    }
}

/** What Plex saw and what accepting it does, with the current value beside the suggested one (as on the website). */
@Composable
private fun suggestionText(s: Suggestion, entry: Entry?): String {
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
    if (entry == null) {
        return stringResource(if (s.status == "completed") R.string.suggest_watched_add else R.string.suggest_started_add, server, to)
    }
    return stringResource(R.string.suggest_change, statusLabel(entry.status), to)
}

private data class RatingTile(val source: String, val value: String, val note: String)

/** TMDB, IMDb, Rotten Tomatoes and Metacritic, one tile per value, two in a row. */
@Composable
private fun RatingsBlock(m: Movie, locale: Locale) {
    val tiles = buildList {
        val votesText: @Composable (Long?) -> String = { n -> n?.let { pluralStringResource(R.plurals.votes, it.coerceAtMost(Int.MAX_VALUE.toLong()).toInt(), compactNumber(it, locale)) }.orEmpty() }
        m.voteAverage?.let { add(RatingTile("TMDB", decimal(it, locale), votesText(m.voteCount))) }
        val r = m.ratings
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

/** The first actors with their characters; people have no pages in the app. */
@Composable
private fun CastRow(m: Movie) {
    LazyRow(contentPadding = PaddingValues(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        items(m.cast, key = { it.person.id + it.character.orEmpty() }) { c ->
            Column(Modifier.width(96.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                val photo = imageUrl(c.person.profilePath, "w185")
                val circle = Modifier.size(72.dp).clip(CircleShape).background(MaterialTheme.colorScheme.surfaceVariant)
                if (photo != null) {
                    ServerImage(photo, circle)
                } else {
                    Box(circle, contentAlignment = Alignment.Center) {
                        Text(
                            c.person.name.split(" ").filter { it.isNotEmpty() }.take(2).joinToString("") { it.take(1) },
                            style = MaterialTheme.typography.titleMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                Spacer(Modifier.height(6.dp))
                Text(c.person.name, style = MaterialTheme.typography.labelLarge, maxLines = 2, overflow = TextOverflow.Ellipsis)
                c.character?.takeIf { it.isNotBlank() }?.let {
                    Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
                }
            }
        }
    }
}

@Composable
private fun Facts(m: Movie, locale: Locale) {
    val rows = buildList {
        m.releaseDate?.let { add(stringResource(R.string.release_date) to longDate(it, locale)) }
        if (m.countries.isNotEmpty()) add(stringResource(R.string.countries) to m.countries.joinToString(", ") { countryName(it, locale) })
        m.originalLanguage?.let { add(stringResource(R.string.original_language) to languageName(it, locale)) }
        if (m.companies.isNotEmpty()) add(stringResource(R.string.studios) to m.companies.joinToString(", "))
        m.budget?.let { add(stringResource(R.string.budget) to dollars(it, locale)) }
        m.revenue?.let { add(stringResource(R.string.box_office) to dollars(it, locale)) }
    }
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
