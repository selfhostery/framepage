package io.github.selfhostery.framepage.ui.sync

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.outlined.DoneAll
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Refresh
import androidx.compose.material.icons.outlined.VideoLibrary
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TriStateCheckbox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.state.ToggleableState
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.SuggestionRow
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.MessageState
import io.github.selfhostery.framepage.ui.common.PosterImage
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.common.longDate
import io.github.selfhostery.framepage.ui.common.lowercaseFirst
import io.github.selfhostery.framepage.ui.library.Option
import io.github.selfhostery.framepage.ui.library.SheetTitle
import io.github.selfhostery.framepage.ui.library.StatusPill
import io.github.selfhostery.framepage.ui.library.formatRating
import io.github.selfhostery.framepage.ui.library.statusLabel
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.title.episodesText
import java.util.Locale

private enum class SyncSheet { SERVER, LIBRARY }

/** The sync screen: Plex's suggestions with ticks, filters, Sync, Decline and Decline all. */
@Composable
fun SyncScreen(vm: SyncViewModel, onBack: () -> Unit) {
    val state by vm.state.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    var menu by rememberSaveable { mutableStateOf(false) }
    var sheet by rememberSaveable { mutableStateOf<SyncSheet?>(null) }
    var query by rememberSaveable { mutableStateOf(state.filters.q) }
    val failure = state.failure

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = stringResource(R.string.back)) }
            Text(
                stringResource(R.string.sync_title),
                style = MaterialTheme.typography.titleLarge,
                modifier = Modifier.weight(1f).semantics { heading() },
            )
            if (state.listed) {
                Column {
                    IconButton(onClick = { menu = true }) { Icon(Icons.Filled.MoreVert, contentDescription = stringResource(R.string.more_options)) }
                    DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                        DropdownMenuItem(
                            text = { Text(stringResource(R.string.sync_select_all)) },
                            enabled = state.complete && state.rows.isNotEmpty(),
                            onClick = {
                                menu = false
                                vm.selectAll()
                            },
                        )
                        DropdownMenuItem(
                            text = { Text(stringResource(R.string.sync_clear_all)) },
                            enabled = state.picked.isNotEmpty(),
                            onClick = {
                                menu = false
                                vm.clearAll()
                            },
                        )
                        DropdownMenuItem(
                            text = { Text(stringResource(R.string.sync_decline_all_more), color = MaterialTheme.colorScheme.error) },
                            enabled = !state.answering,
                            onClick = {
                                menu = false
                                vm.askDeclineAll()
                            },
                        )
                    }
                }
            }
        }
        when {
            failure != null && state.head == null -> ErrorState(failure, serverName, onRetry = vm::retry)
            state.reading -> MessageState(
                icon = Icons.Outlined.Refresh,
                title = stringResource(R.string.sync_reading_title),
                text = stringResource(R.string.sync_reading_text),
                action = {
                    TextButton(onClick = {
                        session.server?.let { container.browser.open(context, it.resolve("settings/media").toString()) }
                    }) { Text(stringResource(R.string.sync_reading_link)) }
                },
            )
            state.empty -> MessageState(
                icon = Icons.Outlined.DoneAll,
                title = stringResource(R.string.sync_empty_title),
                text = stringResource(R.string.sync_empty_text),
            )
            state.head == null -> LinearProgressIndicator(Modifier.fillMaxWidth())
            else -> {
                SyncList(state, vm, query, onQuery = {
                    query = it
                    vm.setQuery(it)
                }, onSheet = { sheet = it }, modifier = Modifier.weight(1f))
                SumBar(state, vm)
            }
        }
    }

    when (sheet) {
        SyncSheet.SERVER -> ChoiceSheet(stringResource(R.string.sync_server), onDismiss = { sheet = null }) {
            Option(stringResource(R.string.sync_all_servers), null, state.filters.server == null) {
                vm.setServer(null)
                sheet = null
            }
            for (s in state.servers) {
                Option(s.name, null, state.filters.server == s.id) {
                    vm.setServer(s.id)
                    sheet = null
                }
            }
        }
        SyncSheet.LIBRARY -> ChoiceSheet(stringResource(R.string.sync_library), onDismiss = { sheet = null }) {
            Option(stringResource(R.string.sync_all_libraries), null, state.filters.library == null) {
                vm.setLibrary(state.filters.server, null)
                sheet = null
            }
            val shown = state.servers.filter { state.filters.server == null || it.id == state.filters.server }
            for (s in shown) {
                for (l in s.libraries) {
                    val label = if (shown.size > 1) "${s.name} · ${l.title}" else l.title
                    Option(label, null, state.filters.server == s.id && state.filters.library == l.key) {
                        vm.setLibrary(s.id, l.key)
                        sheet = null
                    }
                }
            }
        }
        null -> Unit
    }

    if (state.confirmDeclineAll) {
        AlertDialog(
            onDismissRequest = vm::cancelDeclineAll,
            title = { Text(pluralStringResource(R.plurals.sync_decline_all_title, state.total, state.total)) },
            text = { Text(stringResource(R.string.sync_decline_all_text)) },
            confirmButton = { TextButton(onClick = vm::declineAll) { Text(stringResource(R.string.sync_decline_all)) } },
            dismissButton = { TextButton(onClick = vm::cancelDeclineAll) { Text(stringResource(R.string.cancel)) } },
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ChoiceSheet(title: String, onDismiss: () -> Unit, content: @Composable () -> Unit) {
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            SheetTitle(title)
            content()
        }
    }
}

@Composable
private fun SyncList(
    state: SyncState,
    vm: SyncViewModel,
    query: String,
    onQuery: (String) -> Unit,
    onSheet: (SyncSheet) -> Unit,
    modifier: Modifier,
) {
    val shell = LocalShell.current
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val serverName = session.server?.let(ServerAddress::display).orEmpty()
    val locale = LocalConfiguration.current.locales[0]
    val head = state.head ?: return
    LazyColumn(modifier.fillMaxWidth()) {
        item(key = "about") {
            Text(
                if (state.first) {
                    buildAnnotatedString {
                        append(stringResource(R.string.sync_about_first))
                        append(" ")
                        withStyle(SpanStyle(fontWeight = FontWeight.Bold)) { append(stringResource(R.string.sync_about_first_declined)) }
                        append(" ")
                        append(stringResource(R.string.sync_about_first_end))
                    }
                } else {
                    buildAnnotatedString { append(stringResource(R.string.sync_about_later)) }
                },
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 4.dp),
            )
        }
        item(key = "filters") { Filters(state, vm, query, onQuery, onSheet) }
        item(key = "count") {
            Text(
                pluralStringResource(R.plurals.sync_shown, head.total, head.matching, head.total) + " · " +
                    pluralStringResource(R.plurals.sync_titles, head.titles, head.titles),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 6.dp),
            )
        }
        state.stale?.takeIf { it.names.isNotEmpty() }?.let { stale ->
            item(key = "stale") { StaleNote(stale, vm::dismissStale) }
        }
        if (state.failure != null) {
            item(key = "failure") { ErrorState(state.failure, serverName, onRetry = vm::retry, modifier = Modifier.heightIn(max = 420.dp)) }
        } else if (state.rows.isEmpty() && state.complete && state.filters.any && !state.answering) {
            item(key = "nothing") {
                Text(
                    stringResource(R.string.sync_no_match),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.fillMaxWidth().padding(32.dp),
                )
            }
        }
        for (group in SUGGESTION_GROUPS) {
            val rows = state.rows.filter { it.group == group }
            if (rows.isEmpty()) continue
            item(key = "head-$group") { GroupHead(group, rows, state, vm) }
            items(rows, key = { it.id }) { row ->
                SuggestionRowView(
                    row,
                    on = row.id in state.picked,
                    stale = state.stale?.ids?.contains(row.id) == true,
                    locale = locale,
                    onToggle = { vm.toggle(row) },
                    onOpen = { if (row.title.isSeries) shell.openSeries(row.title.id, row.title.title) else shell.openMovie(row.title.id, row.title.title) },
                )
                HorizontalDivider()
            }
        }
        if (state.loading || state.answering) {
            item(key = "loading") { LinearProgressIndicator(Modifier.fillMaxWidth().padding(16.dp)) }
        }
        state.pageFailure?.let { f ->
            item(key = "page-failure") { ErrorState(f, serverName, onRetry = vm::retry, modifier = Modifier.heightIn(max = 420.dp)) }
        }
    }
}

@Composable
private fun Filters(state: SyncState, vm: SyncViewModel, query: String, onQuery: (String) -> Unit, onSheet: (SyncSheet) -> Unit) {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val f = state.filters
    Column(Modifier.padding(vertical = 4.dp)) {
        // With one library type (Settings → Library) there is nothing to choose.
        if ((session.account?.libraryTypes?.size ?: 2) > 1) {
            val types = listOf(null to R.string.sync_all, "movie" to R.string.sync_movies, "series" to R.string.sync_series)
            val typeLabel = stringResource(R.string.sync_type)
            SingleChoiceSegmentedButtonRow(
                Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp).semantics { contentDescription = typeLabel },
            ) {
                types.forEachIndexed { i, (type, label) ->
                    SegmentedButton(
                        selected = f.type == type,
                        onClick = { vm.setType(type) },
                        shape = SegmentedButtonDefaults.itemShape(i, types.size),
                    ) { Text(stringResource(label)) }
                }
            }
        }
        if (state.servers.isNotEmpty()) {
            Row(
                Modifier.horizontalScroll(rememberScrollState()).padding(horizontal = 16.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                val server = state.servers.firstOrNull { it.id == f.server }
                DropChip(
                    label = server?.name ?: stringResource(R.string.sync_all_servers),
                    on = server != null,
                    icon = Icons.Outlined.Dns,
                    description = stringResource(R.string.sync_server),
                ) { onSheet(SyncSheet.SERVER) }
                val library = server?.libraries?.firstOrNull { it.key == f.library }
                DropChip(
                    label = library?.title ?: stringResource(R.string.sync_all_libraries),
                    on = library != null,
                    icon = Icons.Outlined.VideoLibrary,
                    description = stringResource(R.string.sync_library),
                ) { onSheet(SyncSheet.LIBRARY) }
            }
        }
        val searchLabel = stringResource(R.string.sync_search)
        TextField(
            value = query,
            onValueChange = { if (it.length <= MAX_QUERY) onQuery(it) },
            placeholder = { Text(searchLabel) },
            leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
            trailingIcon = if (query.isNotEmpty()) {
                { IconButton(onClick = { onQuery("") }) { Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.search_clear)) } }
            } else {
                null
            },
            singleLine = true,
            keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
            shape = RoundedCornerShape(28.dp),
            colors = androidx.compose.material3.TextFieldDefaults.colors(
                focusedIndicatorColor = androidx.compose.ui.graphics.Color.Transparent,
                unfocusedIndicatorColor = androidx.compose.ui.graphics.Color.Transparent,
            ),
            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp).semantics { contentDescription = searchLabel },
        )
    }
}

/** The longest search the server takes. */
private const val MAX_QUERY = 200

@Composable
private fun DropChip(label: String, on: Boolean, icon: androidx.compose.ui.graphics.vector.ImageVector, description: String, onClick: () -> Unit) {
    FilterChip(
        selected = on,
        onClick = onClick,
        label = { Text(label) },
        leadingIcon = { Icon(icon, contentDescription = null, Modifier.size(FilterChipDefaults.IconSize)) },
        trailingIcon = { Icon(Icons.Filled.ArrowDropDown, contentDescription = null, Modifier.size(FilterChipDefaults.IconSize)) },
        modifier = Modifier.semantics { contentDescription = "$description: $label" },
    )
}

@Composable
private fun StaleNote(stale: Stale, onDismiss: () -> Unit) {
    val names = if (stale.names.size > 3) {
        stringResource(R.string.sync_names_more, stale.names.take(3).joinToString(", "), stale.names.size - 3)
    } else {
        stale.names.joinToString(", ")
    }
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp)
            .background(MaterialTheme.colorScheme.primary.copy(alpha = 0.10f), RoundedCornerShape(12.dp))
            .border(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.6f), RoundedCornerShape(12.dp))
            .padding(start = 12.dp, top = 8.dp, bottom = 8.dp, end = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(Icons.Outlined.Info, contentDescription = null, Modifier.size(20.dp), tint = MaterialTheme.colorScheme.primary)
        Spacer(Modifier.width(10.dp))
        Text(stringResource(R.string.sync_stale_note, names), style = MaterialTheme.typography.bodySmall, modifier = Modifier.weight(1f))
        TextButton(onClick = onDismiss) { Text(stringResource(R.string.sync_stale_dismiss)) }
    }
}

@Composable
private fun GroupHead(group: String, rows: List<SuggestionRow>, state: SyncState, vm: SyncViewModel) {
    val on = rows.count { it.id in state.picked }
    val toggle = when {
        on == 0 -> ToggleableState.Off
        on == rows.size -> ToggleableState.On
        else -> ToggleableState.Indeterminate
    }
    val name = stringResource(groupLabel(group))
    val counted = if (on > 0) stringResource(R.string.sync_group_selected, on, rows.size) else rows.size.toString()
    val description = stringResource(R.string.sync_group_select, name)
    Row(
        Modifier.fillMaxWidth().padding(top = 12.dp).background(MaterialTheme.colorScheme.surfaceVariant)
            .toggleable(value = toggle == ToggleableState.On, enabled = state.complete, role = Role.Checkbox) { vm.toggleGroup(group) }
            .semantics { contentDescription = description }
            .padding(horizontal = 4.dp, vertical = 2.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        TriStateCheckbox(state = toggle, onClick = null, enabled = state.complete, modifier = Modifier.padding(12.dp))
        Text(name, style = MaterialTheme.typography.titleSmall, modifier = Modifier.semantics { heading() })
        Spacer(Modifier.width(8.dp))
        Text(counted, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}

private fun groupLabel(group: String): Int = when (group) {
    "add" -> R.string.sync_group_add
    "status" -> R.string.sync_group_status
    "episodes" -> R.string.sync_group_episodes
    else -> R.string.sync_group_rating
}

@Composable
private fun SuggestionRowView(
    row: SuggestionRow,
    on: Boolean,
    stale: Boolean,
    locale: Locale,
    onToggle: () -> Unit,
    onOpen: () -> Unit,
) {
    val name = row.title.title + (row.title.year?.let { " ($it)" } ?: "")
    Row(
        Modifier.fillMaxWidth()
            .background(if (on) MaterialTheme.colorScheme.primary.copy(alpha = 0.08f) else androidx.compose.ui.graphics.Color.Transparent)
            .toggleable(value = on, role = Role.Checkbox, onValueChange = { onToggle() })
            .padding(start = 4.dp, top = 8.dp, bottom = 8.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Checkbox(checked = on, onCheckedChange = null, modifier = Modifier.padding(12.dp))
        PosterImage(row.title.posterPath, row.title.title, Modifier.width(44.dp).padding(top = 4.dp), size = "w92", corner = 6.dp)
        Column(Modifier.weight(1f).padding(start = 12.dp, top = 4.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(
                buildAnnotatedString {
                    withStyle(SpanStyle(fontWeight = FontWeight.Bold)) { append(row.title.title) }
                    row.title.year?.let { withStyle(SpanStyle(color = MaterialTheme.colorScheme.onSurfaceVariant)) { append(" ($it)") } }
                },
                style = MaterialTheme.typography.bodyLarge,
            )
            if (row.title.isSeries || stale) {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    if (row.title.isSeries) Tag(stringResource(R.string.sync_series_tag), accent = false)
                    if (stale) Tag(stringResource(R.string.sync_stale_tag), accent = true)
                }
            }
            Change(row)
            for (note in rowNotes(row, locale)) {
                Text(note, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Text(
                listOfNotNull(row.server, row.library, source(row, locale)).joinToString(" · "),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        IconButton(onClick = onOpen) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, contentDescription = stringResource(R.string.sync_open, name))
        }
    }
}

@Composable
private fun Tag(text: String, accent: Boolean) {
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = if (accent) MaterialTheme.colorScheme.primary.copy(alpha = 0.2f) else MaterialTheme.colorScheme.surfaceVariant,
    ) {
        Text(
            text,
            style = MaterialTheme.typography.labelSmall,
            color = if (accent) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
        )
    }
}

/** Where and when Plex saw it: "Watched 2 December 2026", with how far a started movie got. */
@Composable
private fun source(row: SuggestionRow, locale: Locale): String {
    val date = longDate(row.eventAt, locale)
    return when {
        row.kind == "rating" -> stringResource(if (row.rating == null) R.string.sync_seen_at else R.string.sync_rated_at, date)
        row.episodes.isNotEmpty() -> stringResource(if (row.episodes.size > 1) R.string.sync_last_episode_at else R.string.sync_watched_at, date)
        row.status == "completed" -> stringResource(R.string.sync_watched_at, date)
        else -> stringResource(R.string.sync_started_at, date) + (row.progress?.let { " · " + stringResource(R.string.sync_in_plex, it) } ?: "")
    }
}

@Composable
private fun rowNotes(row: SuggestionRow, locale: Locale): List<String> = buildList {
    if (row.kind == "library") {
        if (row.removedAt != null && row.current.status == null) add(stringResource(R.string.sync_note_removed, longDate(row.removedAt, locale)))
        if (row.title.isSeries && row.episodes.isEmpty()) add(stringResource(R.string.sync_note_started))
        if (row.group == "episodes" && row.status == "completed" && row.current.status != "completed") add(stringResource(R.string.sync_note_all_ticked))
    } else if (row.rating != null) {
        if (row.current.status == null) {
            add(stringResource(R.string.sync_note_rating_with_add))
        } else if (row.current.status == "planning") {
            add(stringResource(R.string.sync_note_rating_with_status))
        }
    }
}

/** What the row changes: the user's value beside the suggested one. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun Change(row: SuggestionRow) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val style = MaterialTheme.typography.bodyMedium
    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp), itemVerticalAlignment = Alignment.CenterVertically) {
        val arrow = @Composable { Text("→", style = style, color = muted) }
        val star = @Composable { v: Double? -> Text(v?.let { "★ " + formatRating(it) } ?: stringResource(R.string.sync_rating_none), style = style) }
        val both = @Composable { text: String -> Text(text, style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary) }
        if (row.kind == "rating") {
            val to = row.rating
            val mine = row.current.rating
            when {
                to == null -> {
                    Text(stringResource(R.string.sync_rating_removed) + " " + stringResource(R.string.sync_rating_yours), style = style)
                    star(mine)
                    arrow()
                    Text(stringResource(R.string.sync_rating_none), style = style)
                }
                mine == null -> {
                    Text(stringResource(R.string.sync_rating), style = style)
                    Text(stringResource(R.string.sync_rating_none), style = style)
                    arrow()
                    star(to)
                }
                else -> {
                    Text(stringResource(R.string.sync_rating) + " " + stringResource(R.string.sync_rating_yours), style = style)
                    star(mine)
                    arrow()
                    Text(stringResource(R.string.sync_rating_plex), style = style)
                    star(to)
                    both(stringResource(R.string.sync_rating_differs))
                }
            }
            return@FlowRow
        }
        val to = row.status ?: "watching"
        val from = row.current.status
        val eps = if (row.episodes.isNotEmpty()) episodesText(row.episodes) else ""
        if (from != null && from == to && eps.isNotEmpty()) {
            Text(stringResource(R.string.sync_tick, eps), style = style)
            Text("· " + stringResource(R.string.sync_stays, statusLabel(to)), style = style, color = muted)
            return@FlowRow
        }
        if (from == null) Tag(stringResource(R.string.sync_not_in_library), accent = false) else StatusPill(from)
        arrow()
        StatusPill(to)
        if (eps.isNotEmpty()) Text(lowercaseFirst(stringResource(R.string.sync_tick, eps), LocalConfiguration.current.locales[0]), style = style)
        if (from == "dropped" || from == "paused") both(stringResource(R.string.sync_you_set, statusLabel(from)))
    }
}

/** The bottom line: what the ticked rows do, Decline and Sync. */
@Composable
private fun SumBar(state: SyncState, vm: SyncViewModel) {
    if (!state.listed) return
    var add = 0
    var change = 0
    var ratings = 0
    for (p in state.picked.values) {
        when (p.group) {
            "add" -> add++
            "rating" -> ratings++
            else -> change++
        }
    }
    val parts = listOfNotNull(
        add.takeIf { it > 0 }?.let { stringResource(R.string.sync_sum_add, it) },
        change.takeIf { it > 0 }?.let { stringResource(R.string.sync_sum_change, it) },
        ratings.takeIf { it > 0 }?.let { stringResource(R.string.sync_sum_ratings, it) },
    )
    val sum = if (parts.isEmpty()) stringResource(R.string.sync_nothing_selected) else parts.joinToString(", ").replaceFirstChar { it.uppercase() }
    val rest = (state.total - state.picked.size).coerceAtLeast(0)
    val note = (if (state.first) pluralStringResource(R.plurals.sync_will_decline, rest, rest) else stringResource(R.string.sync_stays_open)) +
        (if (state.hidden > 0) " · " + pluralStringResource(R.plurals.sync_hidden_picked, state.hidden, state.hidden) else "")
    Surface(tonalElevation = 3.dp, modifier = Modifier.fillMaxWidth()) {
        Column {
            HorizontalDivider()
            Row(Modifier.padding(horizontal = 16.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(sum, style = MaterialTheme.typography.titleSmall)
                    Text(note, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                OutlinedButton(onClick = vm::decline, enabled = state.picked.isNotEmpty() && !state.answering, modifier = Modifier.heightIn(min = 48.dp)) {
                    Text(stringResource(R.string.sync_decline))
                }
                Spacer(Modifier.width(8.dp))
                PrimaryButton(stringResource(R.string.sync_sync), vm::sync, enabled = state.picked.isNotEmpty() || state.first, busy = state.answering)
            }
        }
    }
}
