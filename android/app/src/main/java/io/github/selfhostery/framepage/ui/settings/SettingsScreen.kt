package io.github.selfhostery.framepage.ui.settings

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.Logout
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.AdminPanelSettings
import androidx.compose.material.icons.outlined.DarkMode
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.Translate
import androidx.compose.material.icons.outlined.Tune
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.core.app.LocaleManagerCompat
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.selfhostery.framepage.BuildConfig
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.ThemeMode
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.library.Option
import io.github.selfhostery.framepage.ui.library.SheetTitle
import io.github.selfhostery.framepage.ui.shell.ScreenTitle
import io.github.selfhostery.framepage.ui.shell.TopRow
import androidx.compose.runtime.remember
import io.github.selfhostery.framepage.ui.librarytypes.LibraryTypesPicker
import io.github.selfhostery.framepage.ui.librarytypes.LibraryTypesFailure
import io.github.selfhostery.framepage.ui.librarytypes.libraryTypesViewModel

private enum class SettingsSheet { LANGUAGE, THEME }

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun SettingsScreen() {
    val container = LocalAppContainer.current
    val vm = viewModel {
        SettingsViewModel(container.api, container.session, container.network, container.prefs, container.language)
    }
    LaunchedEffect(Unit) { vm.refreshAccount() }
    val session by container.session.state.collectAsStateWithLifecycle()
    val theme by vm.theme.collectAsStateWithLifecycle()
    val chosenLanguage by vm.chosenLanguage.collectAsStateWithLifecycle()
    val signingOut by vm.signingOut.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val server = session.server ?: return
    val account = session.account ?: return
    val host = ServerAddress.display(server)
    var sheet by rememberSaveable { mutableStateOf<SettingsSheet?>(null) }
    var confirmSignOut by rememberSaveable { mutableStateOf(false) }
    val open = { path: String -> container.browser.open(context, server.resolve(path).toString()) }

    Column(Modifier.fillMaxSize().statusBarsPadding().verticalScroll(rememberScrollState())) {
        TopRow { ScreenTitle(stringResource(R.string.nav_settings), Modifier.weight(1f).semantics { heading() }) }

        Group {
            Row(Modifier.padding(16.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(14.dp)) {
                Box(
                    Modifier.size(48.dp).clip(CircleShape).background(MaterialTheme.colorScheme.surfaceVariant),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(initials(account.shownName), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.primary)
                }
                Column {
                    Text(account.shownName, style = MaterialTheme.typography.titleMedium)
                    if (account.displayName.isNotBlank()) {
                        Text(account.email, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(Icons.Outlined.Dns, contentDescription = null, Modifier.size(16.dp), tint = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(" $host", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }

        SectionTitle(stringResource(R.string.settings_preferences))
        Group {
            // The phone's own language, not the one chosen for the app.
            val configuration = LocalConfiguration.current
            val phoneLanguage = remember(configuration) { LocaleManagerCompat.getSystemLocales(context)[0]?.language.orEmpty() }
            val systemLanguage = stringResource(R.string.language_system_now, languageName(phoneLanguage))
            Item(
                Icons.Outlined.Translate,
                stringResource(R.string.settings_language),
                when (chosenLanguage) {
                    "en" -> "English"
                    "ru" -> "Русский"
                    else -> systemLanguage
                },
            ) { sheet = SettingsSheet.LANGUAGE }
            Divider()
            Item(Icons.Outlined.DarkMode, stringResource(R.string.settings_theme), themeLabel(theme)) { sheet = SettingsSheet.THEME }
        }

        SectionTitle(stringResource(R.string.settings_library))
        Text(
            stringResource(R.string.settings_library_sub),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(start = 16.dp, end = 16.dp, bottom = 8.dp),
        )
        Group {
            val libraryTypes = libraryTypesViewModel()
            val libraryState by libraryTypes.state.collectAsStateWithLifecycle()
            Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(stringResource(R.string.settings_library_hint), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                LibraryTypesFailure(libraryState.failure)
                LibraryTypesPicker(libraryState.types, enabled = true, onToggle = libraryTypes::toggle)
            }
        }

        SectionTitle(stringResource(R.string.settings_in_browser))
        Group {
            Item(Icons.Outlined.Lock, stringResource(R.string.settings_password), stringResource(R.string.settings_password_sub), external = true) {
                open("settings/security")
            }
            Divider()
            Item(Icons.Outlined.Dns, stringResource(R.string.settings_media), stringResource(R.string.settings_media_sub), external = true) {
                open("settings/media")
            }
            Divider()
            Item(Icons.Outlined.Tune, stringResource(R.string.settings_api), stringResource(R.string.settings_api_sub), external = true) {
                open("settings/api")
            }
            if (account.adminView) {
                Divider()
                Item(Icons.Outlined.AdminPanelSettings, stringResource(R.string.settings_admin), stringResource(R.string.settings_admin_sub), external = true) {
                    open("server")
                }
            }
        }

        Spacer(Modifier.height(16.dp))
        Group {
            Item(
                Icons.AutoMirrored.Outlined.Logout,
                stringResource(R.string.sign_out),
                stringResource(R.string.sign_out_sub, host),
                danger = true,
            ) { confirmSignOut = true }
        }

        Text(
            stringResource(R.string.settings_version, BuildConfig.VERSION_NAME) + "\n" + stringResource(R.string.tmdb_attribution),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(horizontal = 24.dp, vertical = 20.dp),
        )
    }

    when (sheet) {
        SettingsSheet.LANGUAGE -> ModalBottomSheet(onDismissRequest = { sheet = null }) {
            Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
                SheetTitle(stringResource(R.string.settings_language))
                for ((tag, label) in listOf(null to stringResource(R.string.language_system), "en" to "English", "ru" to "Русский")) {
                    Option(label, null, chosenLanguage == tag) {
                        sheet = null
                        vm.setLanguage(tag)
                    }
                }
            }
        }
        SettingsSheet.THEME -> ModalBottomSheet(onDismissRequest = { sheet = null }) {
            Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp)) {
                SheetTitle(stringResource(R.string.settings_theme))
                for (mode in ThemeMode.entries) {
                    Option(
                        themeLabel(mode),
                        if (mode == ThemeMode.SYSTEM) stringResource(R.string.theme_system_sub) else null,
                        theme == mode,
                    ) {
                        sheet = null
                        vm.setTheme(mode)
                    }
                }
            }
        }
        null -> Unit
    }

    if (confirmSignOut) {
        AlertDialog(
            onDismissRequest = { confirmSignOut = false },
            title = { Text(stringResource(R.string.sign_out_title)) },
            text = { Text(stringResource(R.string.sign_out_text, host)) },
            dismissButton = { TextButton(onClick = { confirmSignOut = false }) { Text(stringResource(R.string.cancel)) } },
            confirmButton = {
                TextButton(
                    onClick = {
                        confirmSignOut = false
                        vm.signOut()
                    },
                    enabled = !signingOut,
                ) { Text(stringResource(R.string.sign_out)) }
            },
        )
    }
}

@Composable
private fun themeLabel(mode: ThemeMode) = stringResource(
    when (mode) {
        ThemeMode.SYSTEM -> R.string.theme_system
        ThemeMode.LIGHT -> R.string.theme_light
        ThemeMode.DARK -> R.string.theme_dark
    },
)

private fun languageName(tag: String) = if (tag == "ru") "Русский" else "English"

private fun initials(name: String): String =
    name.split(' ', '.', '@').filter { it.isNotBlank() }.take(2).joinToString("") { it.first().uppercase() }

@Composable
private fun SectionTitle(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.labelLarge,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(start = 32.dp, top = 20.dp, bottom = 8.dp).semantics { heading() },
    )
}

@Composable
private fun Group(content: @Composable () -> Unit) {
    Column(
        Modifier.padding(horizontal = 16.dp).fillMaxWidth().clip(RoundedCornerShape(16.dp))
            .background(MaterialTheme.colorScheme.surfaceContainer),
    ) { content() }
}

@Composable
private fun Divider() = HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)

@Composable
private fun Item(
    icon: ImageVector,
    title: String,
    sub: String,
    external: Boolean = false,
    danger: Boolean = false,
    onClick: () -> Unit,
) {
    val color = if (danger) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface
    val opensInBrowser = stringResource(R.string.opens_in_browser)
    ListItem(
        headlineContent = { Text(title, color = color) },
        supportingContent = { Text(sub) },
        leadingContent = { Icon(icon, contentDescription = null, tint = if (danger) color else MaterialTheme.colorScheme.onSurfaceVariant) },
        trailingContent = if (external) {
            { Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = opensInBrowser, Modifier.size(20.dp)) }
        } else {
            null
        },
        colors = ListItemDefaults.colors(containerColor = Color.Transparent),
        modifier = Modifier.clickable(onClick = onClick).semantics(mergeDescendants = true) { role = Role.Button },
    )
}
