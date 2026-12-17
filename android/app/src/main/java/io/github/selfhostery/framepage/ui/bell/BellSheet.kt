package io.github.selfhostery.framepage.ui.bell

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.AutoAwesome
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.CloudOff
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Warning
import androidx.compose.material3.Badge
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.testTag
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.api.Bell
import io.github.selfhostery.framepage.data.api.Notification
import io.github.selfhostery.framepage.data.api.TitleRef
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.shell.LocalShell

/** The biggest number the badge spells out. */
private const val BADGE_MAX = 99

/** The test tag of the bell's badge. */
const val BELL_BADGE = "bell-badge"

/**
 * The bell at the top right of the main screens (DESIGN.md, Bell): the
 * number of things waiting for the user's decision; a tap opens the list.
 */
@Composable
fun BellButton(modifier: Modifier = Modifier) {
    val container = LocalAppContainer.current
    val state by container.bell.state.collectAsStateWithLifecycle()
    var open by rememberSaveable { mutableStateOf(false) }
    val count = state.bell?.shownCount ?: 0
    val label = if (count > 0) pluralStringResource(R.plurals.bell_open_waiting, count, count) else stringResource(R.string.bell_open)
    // The badge sits inside the button's corner and grows to the left, as on the website: a wide
    // count ("99+") never reaches past the button, so never past the edge of the screen.
    Box(modifier) {
        IconButton(
            onClick = {
                open = true
                container.bell.refresh()
            },
            modifier = Modifier.semantics { contentDescription = label },
        ) {
            Icon(Icons.Outlined.Notifications, contentDescription = null)
        }
        if (count > 0) {
            Badge(
                containerColor = MaterialTheme.colorScheme.primary,
                contentColor = MaterialTheme.colorScheme.onPrimary,
                // end = 4.dp: the button is 40 dp inside its 48 dp touch target, the badge ends with it.
                // The button's name already says the count.
                modifier = Modifier.align(Alignment.TopEnd).padding(top = 2.dp, end = 4.dp).clearAndSetSemantics { testTag = BELL_BADGE },
            ) {
                Text(if (count > BADGE_MAX) "$BADGE_MAX+" else count.toString())
            }
        }
    }
    if (open) BellSheet(state, onRetry = container.bell::refresh, onDismiss = { open = false })
}

/**
 * The list behind the bell, as on the website: "Plex is read" when an account's
 * titles wait to be imported (it opens the website's import page in the
 * browser), the titles with suggestions from Plex (they open the sync screen;
 * each title opens its page), and the problems of media servers that last
 * (they open the website's Media servers in the browser). A kind this app
 * doesn't know is neither shown nor counted.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun BellSheet(state: BellState, onRetry: () -> Unit, onDismiss: () -> Unit) {
    val bell = state.bell
    ModalBottomSheet(onDismissRequest = onDismiss) {
        Column(Modifier.navigationBarsPadding().padding(bottom = 12.dp).verticalScroll(rememberScrollState())) {
            Row(Modifier.fillMaxWidth().padding(horizontal = 24.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(stringResource(R.string.bell_title), style = MaterialTheme.typography.titleMedium, modifier = Modifier.weight(1f).semantics { heading() })
                if (bell != null) {
                    Text(
                        if (bell.shownCount > 0) bell.shownCount.toString() else stringResource(R.string.bell_none),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
            HorizontalDivider()
            when {
                bell != null -> BellItems(bell, onDismiss)
                state.failure != null -> Column(Modifier.fillMaxWidth().padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(stringResource(R.string.bell_failed), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    TextButton(onClick = onRetry) { Text(stringResource(R.string.retry)) }
                }
                else -> Text(
                    stringResource(R.string.loading),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(24.dp),
                )
            }
        }
    }
}

@Composable
private fun BellItems(bell: Bell, close: () -> Unit) {
    val shell = LocalShell.current
    val container = LocalAppContainer.current
    val context = LocalContext.current
    val titles = bell.suggestions.titles
    val notifications = bell.known
    if (titles == 0 && notifications.isEmpty()) {
        Text(
            stringResource(R.string.bell_empty),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.padding(24.dp),
        )
        return
    }
    val openSync = {
        close()
        shell.openSync()
    }
    val browse = { path: String ->
        close()
        val server = container.session.state.value.server
        if (server != null) container.browser.open(context, server.resolve(path).toString())
    }
    for (n in notifications) {
        if (n.kind != "import_ready") continue
        val count = n.titles ?: 0
        val title = n.account?.let { stringResource(R.string.bell_import_ready_account, it) } ?: stringResource(R.string.bell_import_ready)
        Item(
            Icons.Outlined.CheckCircle, title, pluralStringResource(R.plurals.bell_import_ready_text, count, count), browser = true,
            // The import page opens in the browser (opening it marks the notification done); an account that is gone has none.
            onClick = { browse(n.accountId?.let { "media/import/$it" } ?: "settings/media") },
        )
    }
    for (n in notifications) {
        if (n.kind !in PROBLEMS) continue
        Problem(n) { browse("settings/media") }
    }
    if (titles > 0) {
        Item(Icons.Outlined.AutoAwesome, pluralStringResource(R.plurals.bell_plex, titles, titles), stringResource(R.string.bell_plex_hint), onClick = openSync)
        for (t in bell.suggestions.recent) {
            RecentTitle(t) {
                close()
                if (t.isSeries) shell.openSeries(t.id, t.title) else shell.openMovie(t.id, t.title)
            }
        }
        val more = titles - bell.suggestions.recent.size
        if (more > 0) {
            Text(
                pluralStringResource(R.plurals.bell_more, more, more),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(start = ITEM_TEXT_START, top = 6.dp, bottom = 6.dp),
            )
        }
    }
}

private val PROBLEMS = setOf("plex_signin", "server_down")

/** Where the texts of an item start: after its icon. */
private val ITEM_TEXT_START = 76.dp

@Composable
private fun Problem(n: Notification, onClick: () -> Unit) {
    val server = n.server ?: stringResource(R.string.bell_some_server)
    val account = n.account ?: stringResource(R.string.bell_some_account)
    if (n.kind == "plex_signin") {
        Item(Icons.Outlined.Warning, stringResource(R.string.bell_plex_signin), stringResource(R.string.bell_plex_signin_text, account), browser = true, onClick = onClick)
    } else {
        Item(Icons.Outlined.CloudOff, stringResource(R.string.bell_server_down, server), stringResource(R.string.bell_server_down_text), browser = true, onClick = onClick)
    }
}

@Composable
private fun Item(icon: ImageVector, title: String, text: String, browser: Boolean = false, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = onClick).padding(horizontal = 24.dp, vertical = 14.dp),
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Box(
            Modifier.size(36.dp).clip(RoundedCornerShape(10.dp)).background(MaterialTheme.colorScheme.primary.copy(alpha = 0.18f)),
            contentAlignment = Alignment.Center,
        ) {
            Icon(icon, contentDescription = null, Modifier.size(20.dp), tint = MaterialTheme.colorScheme.primary)
        }
        Column(Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.titleSmall)
            Text(text, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (browser) {
            Icon(
                Icons.AutoMirrored.Outlined.OpenInNew,
                contentDescription = stringResource(R.string.opens_in_browser),
                Modifier.size(18.dp),
                tint = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun RecentTitle(t: TitleRef, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).clickable(role = Role.Button, onClick = onClick)
            .padding(start = ITEM_TEXT_START, end = 24.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Text(t.title, style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
        t.year?.let { Text(it.toString(), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant) }
    }
}
