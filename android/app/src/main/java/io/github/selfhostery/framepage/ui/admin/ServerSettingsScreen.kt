package io.github.selfhostery.framepage.ui.admin

import android.content.ClipData
import android.content.ClipboardManager
import androidx.annotation.StringRes
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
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
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.Banner
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import io.github.selfhostery.framepage.ui.common.dateTime
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.shell.ScreenTitle
import io.github.selfhostery.framepage.ui.shell.TopRow
import kotlinx.coroutines.delay

/** The texts of one service key's part: TMDB's or MDBList's. */
private class KeyTexts(
    @StringRes val title: Int,
    @StringRes val label: Int,
    @StringRes val placeholder: Int,
    @StringRes val check: Int,
    @StringRes val checking: Int,
    @StringRes val where: Int,
    @StringRes val works: Int,
    @StringRes val checkedAt: Int,
    @StringRes val saved: Int,
    @StringRes val replace: Int,
    @StringRes val delete: Int,
    @StringRes val deleteQuestion: Int,
    @StringRes val deleteExplain: Int,
    @StringRes val deleteConfirm: Int,
    @StringRes val invalid: Int,
    @StringRes val rejected: Int,
    @StringRes val unavailable: Int,
    @StringRes val rateLimited: Int,
    val service: String,
)

private val TMDB = KeyTexts(
    R.string.tmdb_title, R.string.tmdb_key_label, R.string.tmdb_key_placeholder, R.string.tmdb_check, R.string.tmdb_checking,
    R.string.tmdb_where, R.string.tmdb_works, R.string.tmdb_checked_at, R.string.tmdb_saved, R.string.tmdb_replace, R.string.tmdb_delete,
    R.string.tmdb_delete_question, R.string.tmdb_delete_explain, R.string.tmdb_delete_confirm, R.string.tmdb_key_invalid,
    R.string.tmdb_key_rejected, R.string.tmdb_key_unavailable, R.string.tmdb_key_rate_limited, "tmdb",
)

private val MDBLIST = KeyTexts(
    R.string.mdblist_title, R.string.mdblist_key_label, R.string.mdblist_key_placeholder, R.string.mdblist_check, R.string.mdblist_checking,
    R.string.mdblist_where, R.string.mdblist_works, R.string.mdblist_checked_at, R.string.mdblist_saved, R.string.mdblist_replace, R.string.mdblist_delete,
    R.string.mdblist_delete_question, R.string.mdblist_delete_explain, R.string.mdblist_delete_confirm, R.string.mdblist_key_invalid,
    R.string.mdblist_key_rejected, R.string.mdblist_key_unavailable, R.string.mdblist_key_rate_limited, "mdblist",
)

/**
 * The administrator's Server settings, as the website's page: Registration,
 * Sign-in protection, the TMDB key and the MDBList key, one card each.
 */
@Composable
fun ServerSettingsScreen(vm: ServerSettingsViewModel, onCatalog: () -> Unit) {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val server = session.server ?: return
    val serverName = ServerAddress.display(server)
    Column(Modifier.fillMaxSize().statusBarsPadding()) {
        TopRow { ScreenTitle(stringResource(R.string.nav_server), Modifier.weight(1f).semantics { heading() }) }
        Column(Modifier.fillMaxSize().verticalScroll(rememberScrollState()).navigationBarsPadding().padding(bottom = 16.dp)) {
            RegistrationCard(vm, server.resolve("register")!!.toString(), serverName)
            SecurityCard(vm, serverName)
            KeyCard(vm.tmdb, TMDB, serverName) {
                Body(stringResource(R.string.tmdb_about), muted = true)
                Link(stringResource(R.string.tmdb_catalog_link), onCatalog)
            }
            KeyCard(vm.mdblist, MDBLIST, serverName) { Body(stringResource(R.string.mdblist_about), muted = true) }
        }
    }
}

@Composable
private fun ErrorLine(failure: ApiFailure, serverName: String) {
    Banner(Icons.Outlined.ErrorOutline, failureText(LocalResources.current, failure, serverName), error = true)
}

@Composable
private fun Retry(failure: ApiFailure, serverName: String, onRetry: () -> Unit) {
    Body(failureText(LocalResources.current, failure, serverName), color = MaterialTheme.colorScheme.error, bold = true)
    OutlinedButton(onClick = onRetry) { Text(stringResource(R.string.retry)) }
}

@Composable
private fun Done(text: String) {
    Text("✓ $text", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.tertiary)
}

@Composable
private fun RegistrationCard(vm: ServerSettingsViewModel, link: String, serverName: String) {
    val s by vm.registration.collectAsStateWithLifecycle()
    val context = LocalContext.current
    var copied by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(copied) {
        if (copied) {
            delay(2_000)
            copied = false
        }
    }
    Card {
        val title = stringResource(R.string.server_registration)
        CardTitle(title)
        s.saveFailure?.let { ErrorLine(it, serverName) }
        val open = s.open
        if (open == null && s.failure != null) Retry(s.failure!!, serverName, vm::loadRegistration)
        val state = open?.let { stringResource(if (it) R.string.server_registration_open else R.string.server_registration_closed) }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Switch(
                checked = open == true,
                onCheckedChange = { vm.toggleRegistration() },
                enabled = open != null && !s.saving,
                modifier = Modifier.semantics {
                    contentDescription = title
                    state?.let { stateDescription = it }
                },
            )
            state?.let { Text(it, fontWeight = FontWeight.Bold) }
        }
        open?.let {
            Body(stringResource(if (it) R.string.server_registration_open_hint else R.string.server_registration_closed_hint), muted = true)
        }
        if (open == true) {
            val label = stringResource(R.string.server_registration_link)
            Row(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(MaterialTheme.colorScheme.surface).padding(horizontal = 12.dp, vertical = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                SelectionContainer(Modifier.weight(1f)) {
                    Text(link, fontFamily = FontFamily.Monospace, style = MaterialTheme.typography.bodyMedium, modifier = Modifier.semantics { contentDescription = label })
                }
                TextButton(onClick = {
                    context.getSystemService(ClipboardManager::class.java).setPrimaryClip(ClipData.newPlainText(label, link))
                    copied = true
                }) { Text(stringResource(if (copied) R.string.server_copied else R.string.server_copy)) }
            }
        }
    }
}

@Composable
private fun SecurityCard(vm: ServerSettingsViewModel, serverName: String) {
    val s by vm.security.collectAsStateWithLifecycle()
    Card {
        CardTitle(stringResource(R.string.security_title))
        when {
            s.saved == null && s.failure != null -> Retry(s.failure!!, serverName, vm::loadSecurity)
            s.saved == null -> Body(stringResource(R.string.loading), muted = true)
            else -> {
                s.saveFailure?.let { ErrorLine(it, serverName) }
                val problem = s.problem?.let { stringResource(if (it == "required") R.string.security_required else R.string.security_invalid) }
                OutlinedTextField(
                    value = s.shown,
                    onValueChange = vm::typeAttempts,
                    label = { Text(stringResource(R.string.security_attempts)) },
                    singleLine = true,
                    enabled = !s.saving,
                    isError = problem != null,
                    supportingText = { Text(problem ?: stringResource(R.string.security_hint, s.limit, s.limit * 4)) },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    modifier = Modifier.fillMaxWidth(),
                )
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    PrimaryButton(stringResource(R.string.security_save), vm::saveSecurity, busy = s.saving)
                    if (s.done) Done(stringResource(R.string.security_saved))
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun KeyCard(model: KeyModel, t: KeyTexts, serverName: String, about: @Composable () -> Unit) {
    val s by model.state.collectAsStateWithLifecycle()
    val locale = LocalConfiguration.current.locales[0]
    val resources = LocalResources.current
    val info = s.info
    Card {
        CardTitle(stringResource(t.title))
        about()
        when {
            info == null && s.failure != null -> Retry(s.failure!!, serverName, model::load)
            info == null -> Body(stringResource(R.string.loading), muted = true)
            !s.editing -> {
                val format = when (info.format) {
                    "token" -> " · " + stringResource(R.string.tmdb_format_token)
                    "api_key" -> " · " + stringResource(R.string.tmdb_format_api_key)
                    else -> ""
                }
                Done(stringResource(t.works) + format)
                Text(
                    "••••••••••••" + info.last4.orEmpty(),
                    fontFamily = FontFamily.Monospace,
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.clip(RoundedCornerShape(12.dp)).background(MaterialTheme.colorScheme.surface).padding(horizontal = 12.dp, vertical = 8.dp),
                )
                info.checkedAt?.let { Body(stringResource(t.checkedAt, dateTime(it, locale)), muted = true) }
                if (s.saved) Done(stringResource(t.saved))
                if (s.confirmDelete) {
                    Column(
                        Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(MaterialTheme.colorScheme.errorContainer).padding(12.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(stringResource(t.deleteQuestion), fontWeight = FontWeight.SemiBold, color = MaterialTheme.colorScheme.onErrorContainer)
                        Text(stringResource(t.deleteExplain), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onErrorContainer)
                        s.deleteFailure?.let { Text(failureText(resources, it, serverName), color = MaterialTheme.colorScheme.error, fontWeight = FontWeight.SemiBold) }
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            androidx.compose.material3.Button(
                                onClick = model::confirmDelete,
                                enabled = !s.deleting,
                                colors = androidx.compose.material3.ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error),
                            ) { Text(stringResource(t.deleteConfirm)) }
                            TextButton(onClick = model::cancelDelete, enabled = !s.deleting) { Text(stringResource(R.string.cancel)) }
                        }
                    }
                } else {
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedButton(onClick = model::replace) { Text(stringResource(t.replace)) }
                        OutlinedButton(onClick = model::askDelete) { Text(stringResource(t.delete), color = MaterialTheme.colorScheme.error) }
                    }
                }
            }
            else -> {
                s.saveFailure?.let { f ->
                    val code = (f as? ApiFailure.Server)?.code
                    val text = when (code) {
                        "${t.service}_unavailable" -> stringResource(t.unavailable)
                        "${t.service}_rate_limited" -> stringResource(t.rateLimited)
                        else -> failureText(resources, f, serverName)
                    }
                    Banner(Icons.Outlined.ErrorOutline, text, error = true)
                }
                val problem = when (s.problem) {
                    null -> null
                    "required" -> stringResource(R.string.security_required)
                    "rejected" -> stringResource(t.rejected)
                    else -> stringResource(t.invalid)
                }
                OutlinedTextField(
                    value = s.key,
                    onValueChange = model::type,
                    label = { Text(stringResource(t.label)) },
                    placeholder = { Text(stringResource(t.placeholder)) },
                    singleLine = true,
                    enabled = !s.saving,
                    isError = problem != null,
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, autoCorrectEnabled = false),
                    textStyle = MaterialTheme.typography.bodyMedium.copy(fontFamily = FontFamily.Monospace),
                    supportingText = { Text(problem ?: if (s.saving) stringResource(t.checking) else stringResource(t.where)) },
                    modifier = Modifier.fillMaxWidth(),
                )
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    PrimaryButton(stringResource(t.check), model::save, busy = s.saving)
                    if (s.replacing) TextButton(onClick = model::cancelReplace, enabled = !s.saving) { Text(stringResource(R.string.cancel)) }
                }
            }
        }
    }
}
