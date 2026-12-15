package io.github.selfhostery.framepage.ui.librarytypes

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.MenuBook
import androidx.compose.material.icons.outlined.Book
import androidx.compose.material.icons.outlined.Movie
import androidx.compose.material.icons.outlined.Tv
import androidx.compose.material3.Checkbox
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.LIBRARY_TYPES
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.Logo
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.common.failureText

/** The ViewModel of the library types, one per account. */
@Composable
fun libraryTypesViewModel(): LibraryTypesViewModel {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    return viewModel(key = "library-types-${session.server}-${session.account?.id}") {
        LibraryTypesViewModel(container.api, container.session, container.network)
    }
}

/**
 * "What will your library hold?": asked once, before the app, of an account
 * that hasn't answered it (a new one, signing in on the phone first), as the
 * website asks it. Movies and TV Series are on to begin with; Continue saves
 * the choice and the app opens.
 */
@Composable
fun LibraryStepScreen() {
    val vm = libraryTypesViewModel()
    val state by vm.state.collectAsStateWithLifecycle()
    Column(
        Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().verticalScroll(rememberScrollState())
            .padding(horizontal = 24.dp, vertical = 32.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Logo(56)
        Text(stringResource(R.string.library_types_title), style = MaterialTheme.typography.headlineSmall, modifier = Modifier.semantics { heading() })
        LibraryTypesFailure(state.failure)
        LibraryTypesPicker(state.types, enabled = !state.saving) { type, on -> vm.toggled(type, on) }
        Text(stringResource(R.string.library_types_later), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Spacer(Modifier.height(4.dp))
        PrimaryButton(
            stringResource(if (state.saving) R.string.library_types_saving else R.string.library_types_continue),
            onClick = vm::saveChoice,
            busy = state.saving,
            modifier = Modifier.fillMaxWidth(),
        )
    }
}

/** Why the last save failed, in the error's color. */
@Composable
fun LibraryTypesFailure(failure: ApiFailure?) {
    failure ?: return
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val server = session.server?.let(ServerAddress::display).orEmpty()
    val res = androidx.compose.ui.platform.LocalResources.current
    Text(failureText(res, failure, server), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)
}

/**
 * The library types with a checkbox each: Movies, TV Series and Books, then
 * Manga marked "Soon". The last type that is on can't be turned off (its
 * box is disabled and says why). Used by the question and by Settings.
 */
@Composable
fun LibraryTypesPicker(types: List<String>, enabled: Boolean, onToggle: (String, Boolean) -> Unit) {
    val atLeastOne = stringResource(R.string.library_types_at_least_one)
    Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
        for (type in LIBRARY_TYPES) {
            val on = type in types
            val last = on && types.count { it in LIBRARY_TYPES } == 1
            TypeRow(
                icon = when (type) {
                    "movie" -> Icons.Outlined.Movie
                    "book" -> Icons.Outlined.Book
                    else -> Icons.Outlined.Tv
                },
                label = stringResource(
                    when (type) {
                        "movie" -> R.string.nav_movies
                        "book" -> R.string.nav_books
                        else -> R.string.nav_series
                    },
                ),
                note = if (last) atLeastOne else null,
                checked = on,
                enabled = enabled && !last,
                onChange = { onToggle(type, it) },
            )
        }
        val soon = stringResource(R.string.nav_soon)
        TypeRow(Icons.AutoMirrored.Outlined.MenuBook, stringResource(R.string.nav_manga), soon, checked = false, enabled = false, onChange = {})
    }
}

@Composable
private fun TypeRow(icon: ImageVector, label: String, note: String?, checked: Boolean, enabled: Boolean, onChange: (Boolean) -> Unit) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    Row(
        Modifier.fillMaxWidth().heightIn(min = 56.dp)
            .toggleable(value = checked, enabled = enabled, role = Role.Checkbox, onValueChange = onChange)
            .padding(horizontal = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Checkbox(checked = checked, onCheckedChange = null, enabled = enabled)
        Icon(icon, contentDescription = null, Modifier.size(22.dp), tint = muted)
        Column(Modifier.weight(1f)) {
            Text(label, style = MaterialTheme.typography.titleSmall)
            if (note != null) Text(note, style = MaterialTheme.typography.bodySmall, color = muted)
        }
    }
}
