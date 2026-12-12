package io.github.selfhostery.framepage.ui.admin

import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.PersistableBundle
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TextField
import androidx.compose.material3.TextFieldDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.AdminAccount
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.Banner
import io.github.selfhostery.framepage.ui.common.ErrorState
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.common.dateTime
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.common.mediumDate
import io.github.selfhostery.framepage.ui.shell.ScreenTitle
import io.github.selfhostery.framepage.ui.shell.TopRow
import okhttp3.HttpUrl
import java.util.Locale

/** The administrator's Users (DESIGN.md, Navigation → Administration), as the website's page at /users. */
@Composable
fun UsersScreen(vm: UsersViewModel) {
    val state by vm.state.collectAsStateWithLifecycle()
    val reset by vm.reset.collectAsStateWithLifecycle()
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val me = session.account ?: return
    val server = session.server ?: return
    val serverName = ServerAddress.display(server)
    val locale = LocalConfiguration.current.locales[0]
    val resources = LocalResources.current
    var query by rememberSaveable { mutableStateOf(state.query) }
    var blocking by rememberSaveable { mutableStateOf<Long?>(null) }
    var deleting by rememberSaveable { mutableStateOf<Long?>(null) }
    val accounts = state.accounts.orEmpty()

    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        TopRow { ScreenTitle(stringResource(R.string.users_title), Modifier.weight(1f).semantics { heading() }) }
        val failure = state.failure
        LazyColumn(Modifier.fillMaxSize()) {
            item {
                Text(
                    stringResource(R.string.users_about),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    modifier = Modifier.padding(horizontal = 20.dp),
                )
                SearchField(query) {
                    query = it
                    vm.setQuery(it)
                }
                state.total?.let {
                    Text(
                        pluralStringResource(R.plurals.users_count, it, it),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(horizontal = 20.dp, vertical = 4.dp),
                    )
                }
                state.actionFailure?.let {
                    Banner(Icons.Outlined.ErrorOutline, failureText(resources, it, serverName), error = true, Modifier.padding(horizontal = 16.dp, vertical = 8.dp))
                }
            }
            when {
                failure != null && state.accounts == null -> item {
                    ErrorState(failure, serverName, onRetry = vm::retry, modifier = Modifier.fillMaxWidth())
                }
                state.accounts == null -> item {
                    Row(Modifier.fillMaxWidth().padding(32.dp), horizontalArrangement = Arrangement.Center) { CircularProgressIndicator() }
                }
                accounts.isEmpty() -> item {
                    Text(
                        stringResource(R.string.users_nobody),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(20.dp),
                    )
                }
                else -> {
                    items(accounts, key = { it.id }) { u ->
                        AccountRow(
                            u,
                            self = u.id == me.id,
                            busy = state.busy,
                            locale = locale,
                            onReset = { vm.openReset(u) },
                            onBlock = { blocking = u.id },
                            onUnblock = { vm.unblock(u) },
                            onDelete = { deleting = u.id },
                        )
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant, modifier = Modifier.padding(horizontal = 16.dp))
                    }
                    if (state.hasMore) {
                        item {
                            Row(Modifier.fillMaxWidth().padding(16.dp), horizontalArrangement = Arrangement.Center) {
                                OutlinedButton(onClick = vm::loadMore, enabled = !state.loadingMore) {
                                    Text(stringResource(if (state.loadingMore) R.string.loading else R.string.show_more))
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    accounts.firstOrNull { it.id == blocking }?.let { u ->
        Confirm(
            title = stringResource(R.string.users_block_title, u.shownName),
            text = stringResource(R.string.users_block_text),
            yes = stringResource(R.string.users_block_yes),
            onCancel = { blocking = null },
        ) {
            blocking = null
            vm.block(u)
        }
    }
    accounts.firstOrNull { it.id == deleting }?.let { u ->
        Confirm(
            title = stringResource(R.string.users_confirm_title, u.shownName),
            text = stringResource(R.string.users_confirm_text),
            yes = stringResource(R.string.users_confirm_yes),
            onCancel = { deleting = null },
        ) {
            deleting = null
            vm.delete(u)
        }
    }
    reset?.let { ResetLinkDialog(it, server, serverName, locale, vm) }
}

@Composable
private fun SearchField(query: String, onQuery: (String) -> Unit) {
    val label = stringResource(R.string.users_search)
    TextField(
        value = query,
        onValueChange = onQuery,
        placeholder = { Text(label) },
        leadingIcon = { Icon(Icons.Filled.Search, contentDescription = null) },
        trailingIcon = if (query.isNotEmpty()) {
            { IconButton(onClick = { onQuery("") }) { Icon(Icons.Filled.Close, contentDescription = stringResource(R.string.search_clear)) } }
        } else {
            null
        },
        singleLine = true,
        keyboardOptions = KeyboardOptions(imeAction = ImeAction.Search),
        shape = RoundedCornerShape(28.dp),
        colors = TextFieldDefaults.colors(focusedIndicatorColor = Color.Transparent, unfocusedIndicatorColor = Color.Transparent),
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp).semantics { contentDescription = label },
    )
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AccountRow(
    u: AdminAccount,
    self: Boolean,
    busy: Boolean,
    locale: Locale,
    onReset: () -> Unit,
    onBlock: () -> Unit,
    onUnblock: () -> Unit,
    onDelete: () -> Unit,
) {
    val muted = MaterialTheme.colorScheme.onSurfaceVariant
    val name = u.shownName
    Column(Modifier.fillMaxWidth().padding(horizontal = 20.dp, vertical = 12.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(4.dp), itemVerticalAlignment = Alignment.CenterVertically) {
            Text(name, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
            if (u.isAdmin) Badge(stringResource(R.string.users_admin), MaterialTheme.colorScheme.primary)
            if (u.blockedAt != null) Badge(stringResource(R.string.users_blocked), MaterialTheme.colorScheme.error)
            if (self) Badge(stringResource(R.string.users_you), muted)
        }
        if (u.displayName.isNotBlank()) Text(u.email, style = MaterialTheme.typography.bodyMedium, color = muted)
        val meta = listOfNotNull(
            stringResource(R.string.users_joined, mediumDate(u.createdAt, locale)),
            u.lastSignInAt?.let { stringResource(R.string.users_last_sign_in, mediumDate(it, locale)) } ?: stringResource(R.string.users_never_signed_in),
            pluralStringResource(R.plurals.users_titles, u.titles, u.titles),
            u.blockedAt?.let { stringResource(R.string.users_blocked_since, mediumDate(it, locale)) },
        ).joinToString(" · ")
        Text(meta, style = MaterialTheme.typography.bodySmall, color = muted)
        if (self) Text(stringResource(R.string.users_self_note), style = MaterialTheme.typography.bodySmall, color = muted)
        FlowRow(Modifier.padding(top = 6.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Action(stringResource(R.string.users_reset_password), stringResource(R.string.users_reset_label, name), enabled = true, onClick = onReset)
            // Administrators can't be blocked (the server refuses it too).
            if (!u.isAdmin) {
                if (u.blockedAt != null) {
                    Action(stringResource(R.string.users_unblock), stringResource(R.string.users_unblock_label, name), enabled = !busy, onClick = onUnblock)
                } else {
                    Action(stringResource(R.string.users_block), stringResource(R.string.users_block_label, name), enabled = !busy, onClick = onBlock)
                }
            }
            Action(stringResource(R.string.users_delete), stringResource(R.string.users_delete_label, name), enabled = !self && !busy, onClick = onDelete)
        }
    }
}

@Composable
private fun Badge(text: String, color: Color) {
    Text(
        text,
        style = MaterialTheme.typography.labelMedium,
        fontWeight = FontWeight.Bold,
        color = color,
        modifier = Modifier.clip(RoundedCornerShape(50)).background(color.copy(alpha = 0.15f)).padding(horizontal = 8.dp, vertical = 2.dp),
    )
}

@Composable
private fun Action(text: String, description: String, enabled: Boolean, onClick: () -> Unit) {
    OutlinedButton(onClick = onClick, enabled = enabled, modifier = Modifier.semantics { contentDescription = description }) { Text(text) }
}

@Composable
private fun Confirm(title: String, text: String, yes: String, onCancel: () -> Unit, onYes: () -> Unit) {
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text(title) },
        text = { Text(text) },
        dismissButton = { TextButton(onClick = onCancel) { Text(stringResource(R.string.cancel)) } },
        confirmButton = { TextButton(onClick = onYes) { Text(yes, color = MaterialTheme.colorScheme.error) } },
    )
}

/**
 * The password reset link, as the website's dialog: first the question (a new
 * link cancels an earlier one), then the link, shown once, with Copy and Share.
 */
@Composable
private fun ResetLinkDialog(r: ResetState, server: HttpUrl, serverName: String, locale: Locale, vm: UsersViewModel) {
    val context = LocalContext.current
    val resources = LocalResources.current
    val made = r.made
    var copied by rememberSaveable(made?.token) { mutableStateOf(false) }
    AlertDialog(
        onDismissRequest = vm::closeReset,
        title = { Text(stringResource(R.string.users_reset_title, r.account.shownName)) },
        text = {
            if (made == null) {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(stringResource(R.string.users_reset_ask))
                    r.failure?.let { Banner(Icons.Outlined.ErrorOutline, failureText(resources, it, serverName), error = true) }
                }
            } else {
                val link = resetLink(server, made.token)
                val linkLabel = stringResource(R.string.users_link_label)
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Text(stringResource(R.string.users_reset_text, dateTime(made.expiresAt, locale)))
                    Text(stringResource(R.string.users_reset_warning), fontWeight = FontWeight.SemiBold)
                    SelectionContainer {
                        Text(
                            link,
                            fontFamily = FontFamily.Monospace,
                            style = MaterialTheme.typography.bodyMedium,
                            modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp))
                                .background(MaterialTheme.colorScheme.surfaceVariant).padding(10.dp)
                                .semantics { contentDescription = linkLabel },
                        )
                    }
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(onClick = {
                            copyLink(context, linkLabel, link)
                            copied = true
                        }) { Text(if (copied) "✓ " + stringResource(R.string.users_copied) else stringResource(R.string.users_copy)) }
                        OutlinedButton(onClick = { shareLink(context, link) }) { Text(stringResource(R.string.users_share)) }
                    }
                }
            }
        },
        dismissButton = if (made == null) {
            { TextButton(onClick = vm::closeReset, enabled = !r.making) { Text(stringResource(R.string.cancel)) } }
        } else {
            null
        },
        confirmButton = {
            if (made == null) {
                PrimaryButton(stringResource(if (r.making) R.string.users_making_link else R.string.users_make_link), vm::makeLink, busy = r.making)
            } else {
                TextButton(onClick = vm::closeReset) { Text(stringResource(R.string.users_done)) }
            }
        },
    )
}

/** The website's page where the user sets the new password; the token is after `#`, so it never reaches a server's log. */
fun resetLink(server: HttpUrl, token: String): String =
    server.resolve("reset-password")!!.newBuilder().fragment(token).build().toString()

/** On the clipboard marked as sensitive, so Android 13 and newer don't show it in the copy preview. */
private fun copyLink(context: Context, label: String, link: String) {
    val clip = ClipData.newPlainText(label, link)
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        clip.description.extras = PersistableBundle().apply { putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true) }
    }
    context.getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
}

private fun shareLink(context: Context, link: String) {
    val send = Intent(Intent.ACTION_SEND).apply {
        type = "text/plain"
        putExtra(Intent.EXTRA_TEXT, link)
    }
    context.startActivity(Intent.createChooser(send, null))
}
