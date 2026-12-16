package io.github.selfhostery.framepage.ui.library

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material.icons.outlined.Tv
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.data.api.Account
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.shell.LocalShell
import io.github.selfhostery.framepage.ui.shell.TopRow

/**
 * Library: the section chosen last (Movies, TV Series, Books or Manga), switched by
 * its title ("Movies ▾") or in the menu.
 */
@Composable
fun LibraryScreen() {
    val container = LocalAppContainer.current
    val section by container.prefs.librarySection.collectAsStateWithLifecycle(initialValue = null)
    val session by container.session.state.collectAsStateWithLifecycle()
    val account = session.account
    // A section of a type turned off falls back to one that is on.
    val current = section?.let { shownSection(it, account) } ?: return
    var picking by rememberSaveable { mutableStateOf(false) }
    val title = stringResource(current.label)

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        val switchLabel = stringResource(R.string.library_switch, title)
        TopRow {
            TextButton(
                onClick = { picking = true },
                modifier = Modifier.padding(start = 8.dp, top = 6.dp).semantics { contentDescription = switchLabel },
            ) {
                Text(title, style = MaterialTheme.typography.headlineSmall, color = MaterialTheme.colorScheme.onSurface)
                Icon(Icons.Filled.ArrowDropDown, contentDescription = null, tint = MaterialTheme.colorScheme.onSurface)
            }
            Spacer(Modifier.weight(1f))
        }
        when (current) {
            LibrarySection.MOVIES -> {
                val vm = viewModel {
                    MoviesViewModel(container.api, container.session, container.network, container.language, container.libraryChanges)
                }
                MoviesScreen(vm)
            }
            LibrarySection.SERIES -> {
                val vm = viewModel {
                    SeriesListViewModel(container.api, container.session, container.network, container.language, container.libraryChanges, container.episodeMarks)
                }
                SeriesListScreen(vm)
            }
            LibrarySection.BOOKS -> {
                val vm = viewModel {
                    BooksViewModel(container.api, container.session, container.network, container.language, container.libraryChanges)
                }
                BooksScreen(vm)
            }
            LibrarySection.MANGA -> {
                val vm = viewModel {
                    MangaListViewModel(container.api, container.session, container.network, container.language, container.libraryChanges)
                }
                MangaListScreen(vm)
            }
        }
    }
    if (picking) SectionSheet(current, account, onDismiss = { picking = false })
}

/** The type of titles of a section, as the API names it. */
val LibrarySection.type: String get() = when (this) {
    LibrarySection.MOVIES -> "movie"
    LibrarySection.SERIES -> "series"
    LibrarySection.BOOKS -> "book"
    LibrarySection.MANGA -> "manga"
}

/** The section's name in the menu and over its list. */
val LibrarySection.label: Int get() = when (this) {
    LibrarySection.MOVIES -> R.string.nav_movies
    LibrarySection.SERIES -> R.string.nav_series
    LibrarySection.BOOKS -> R.string.nav_books
    LibrarySection.MANGA -> R.string.nav_manga
}

val LibrarySection.icon: androidx.compose.ui.graphics.vector.ImageVector get() = when (this) {
    LibrarySection.MOVIES -> Icons.Outlined.Movie
    LibrarySection.SERIES -> Icons.Outlined.Tv
    LibrarySection.BOOKS -> Icons.Outlined.Book
    LibrarySection.MANGA -> Icons.AutoMirrored.Outlined.MenuBook
}

/** The section to show: the one chosen, or, when its type is turned off, the first one that is on. */
fun shownSection(chosen: LibrarySection, account: Account?): LibrarySection =
    if (account == null || account.holds(chosen.type)) chosen else LibrarySection.entries.firstOrNull { account.holds(it.type) } ?: chosen

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SectionSheet(current: LibrarySection, account: Account?, onDismiss: () -> Unit) {
    val shell = LocalShell.current
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
            Text(
                stringResource(R.string.nav_library),
                style = MaterialTheme.typography.titleMedium,
                modifier = Modifier.padding(horizontal = 24.dp, vertical = 8.dp),
            )
            // Only the types the library holds.
            for (s in LibrarySection.entries.filter { account?.holds(it.type) != false }) {
                SectionRow(s.icon, stringResource(s.label), current == s) {
                    onDismiss()
                    shell.chooseSection(s)
                }
            }
        }
    }
}

@Composable
private fun SectionRow(icon: androidx.compose.ui.graphics.vector.ImageVector, label: String, selected: Boolean, onClick: () -> Unit) {
    ListItem(
        headlineContent = { Text(label, color = MaterialTheme.colorScheme.onSurface) },
        leadingContent = { Icon(icon, contentDescription = null, tint = MaterialTheme.colorScheme.onSurface) },
        trailingContent = {
            if (selected) Icon(Icons.Filled.Check, contentDescription = null, tint = MaterialTheme.colorScheme.primary)
        },
        colors = ListItemDefaults.colors(containerColor = androidx.compose.ui.graphics.Color.Transparent),
        modifier = Modifier.semantics(mergeDescendants = true) { role = Role.RadioButton }.clickable(onClick = onClick)
            .semantics { this.selected = selected },
    )
}
