package io.github.selfhostery.framepage.ui.library

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.Sort
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.api.ListCounts
import io.github.selfhostery.framepage.ui.common.MessageState

enum class FilterSheet { CATEGORY, SERVER, SORT }

/**
 * The status chips with their counts, then Category, the media server and the
 * sort, as in the web app. [book]: the statuses are named for reading (books
 * are never on a media server, so that filter never shows).
 */
@Composable
fun ListFilters(statuses: List<String>, f: MovieFilters, list: ListCounts, vm: ListViewModel<*>, onSheet: (FilterSheet) -> Unit, book: Boolean = false) {
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            StatusChip(stringResource(R.string.status_all), list.counts["all"] ?: 0, f.status == "all") { vm.setStatus("all") }
            for (s in statuses) {
                StatusChip(statusLabel(s, book), list.counts[s] ?: 0, f.status == s) { vm.setStatus(s) }
            }
        }
        Row(Modifier.horizontalScroll(rememberScrollState()), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            DropChip(
                label = if (f.category == "all") stringResource(R.string.category_label) else categoryLabel(f.category),
                on = f.category != "all",
                icon = null,
                description = stringResource(R.string.category_filter),
            ) { onSheet(FilterSheet.CATEGORY) }
            // Only for someone who can open a server's library, or while the filter is on.
            if (list.hasServers || f.server != "any") {
                DropChip(
                    label = serverLabel(f.server),
                    on = f.server != "any",
                    icon = Icons.Outlined.Dns,
                    description = stringResource(R.string.server_filter),
                ) { onSheet(FilterSheet.SERVER) }
            }
            DropChip(
                label = sortLabel(f.sort),
                on = false,
                icon = Icons.AutoMirrored.Filled.Sort,
                description = stringResource(R.string.sort_title),
            ) { onSheet(FilterSheet.SORT) }
        }
    }
}

/** No title matches the filters: why, and "Show all". */
@Composable
fun NothingMatches(f: MovieFilters, list: ListCounts, vm: ListViewModel<*>, text: Int = R.string.list_nothing_text) {
    val why = when {
        f.server != "any" && (list.counts["all"] ?: 0) == 0 -> R.string.server_nothing
        f.category != "all" && (list.counts["all"] ?: 0) == 0 -> R.string.category_empty
        else -> text
    }
    MessageState(
        icon = Icons.Outlined.Tune,
        title = stringResource(R.string.list_nothing),
        text = stringResource(why),
        modifier = Modifier.height(360.dp),
        action = { OutlinedButton(onClick = vm::showAll) { Text(stringResource(R.string.show_all)) } },
    )
}

@Composable
private fun StatusChip(label: String, count: Int, selected: Boolean, onClick: () -> Unit) {
    FilterChip(
        selected = selected,
        onClick = onClick,
        label = { Text("$label  $count") },
        leadingIcon = if (selected) {
            { Icon(Icons.Filled.Check, contentDescription = null, Modifier.size(FilterChipDefaults.IconSize)) }
        } else {
            null
        },
    )
}

@Composable
private fun DropChip(label: String, on: Boolean, icon: androidx.compose.ui.graphics.vector.ImageVector?, description: String, onClick: () -> Unit) {
    FilterChip(
        selected = on,
        onClick = onClick,
        label = { Text(label) },
        leadingIcon = icon?.let { { Icon(it, contentDescription = null, Modifier.size(FilterChipDefaults.IconSize)) } },
        trailingIcon = { Icon(Icons.Filled.ArrowDropDown, contentDescription = null, Modifier.size(FilterChipDefaults.IconSize)) },
        modifier = Modifier.semantics { contentDescription = "$description: $label" },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FilterSheetView(sheet: FilterSheet, f: MovieFilters, list: ListCounts, vm: ListViewModel<*>, onDismiss: () -> Unit) {
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            when (sheet) {
                FilterSheet.CATEGORY -> {
                    SheetTitle(stringResource(R.string.category_label))
                    for (k in listOf("all") + vm.categories) {
                        val n = list.categoryCounts[k] ?: 0
                        Option(
                            label = if (k == "all") stringResource(R.string.category_all) else categoryLabel(k),
                            sub = pluralStringResource(R.plurals.titles, n, n),
                            selected = f.category == k,
                        ) {
                            vm.setCategory(k)
                            onDismiss()
                        }
                    }
                }
                FilterSheet.SERVER -> {
                    SheetTitle(stringResource(R.string.server_filter))
                    for (s in SERVER_FILTERS) {
                        Option(serverLabel(s), null, f.server == s) {
                            vm.setServer(s)
                            onDismiss()
                        }
                    }
                }
                FilterSheet.SORT -> {
                    SheetTitle(stringResource(R.string.sort_title))
                    for (s in SORTS) {
                        Option(sortLabel(s), null, f.sort == s) {
                            vm.setSort(s)
                            onDismiss()
                        }
                    }
                }
            }
        }
    }
}
