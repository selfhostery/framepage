package io.github.selfhostery.framepage.ui.signin

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.Block
import androidx.compose.material.icons.outlined.CloudOff
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Info
import androidx.compose.material.icons.outlined.Lock
import androidx.compose.material.icons.outlined.Visibility
import androidx.compose.material.icons.outlined.VisibilityOff
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.Banner
import io.github.selfhostery.framepage.ui.common.Logo
import io.github.selfhostery.framepage.ui.common.PrimaryButton
import okhttp3.HttpUrl

/**
 * "Sign in" with e-mail and password. With [relogin] it is drawn over the app
 * after the session ended, says so, and has no "Change" (the server stays).
 */
@Composable
fun SignInScreen(server: HttpUrl, relogin: Boolean, onChangeServer: (() -> Unit)?, onBack: (() -> Unit)?) {
    val container = LocalAppContainer.current
    val vm = viewModel(key = "signin-$relogin") {
        SignInViewModel(container.api, container.session, container.network, container.deviceName)
    }
    val state by vm.state.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val host = ServerAddress.display(server)
    var showPassword by rememberSaveable { mutableStateOf(false) }
    if (onBack != null) BackHandler(onBack = onBack)

    Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Column(
            Modifier.fillMaxSize().safeDrawingPadding().imePadding().verticalScroll(rememberScrollState())
                .padding(horizontal = 24.dp, vertical = 24.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Spacer(Modifier.height(12.dp))
            Logo(48)
            Text(stringResource(R.string.signin_title), style = MaterialTheme.typography.headlineMedium)
            ServerChip(host, onChangeServer)

            val banner: Triple<androidx.compose.ui.graphics.vector.ImageVector, String, Boolean>? = when (val p = state.problem) {
                is SignInProblem.Locked -> Triple(
                    Icons.Outlined.Lock,
                    stringResource(R.string.signin_locked, pluralStringResource(R.plurals.minutes, p.minutes.toInt(), p.minutes.toInt())),
                    true,
                )
                SignInProblem.Blocked -> Triple(Icons.Outlined.Block, stringResource(R.string.signin_blocked), true)
                SignInProblem.Offline -> Triple(Icons.Outlined.CloudOff, stringResource(R.string.signin_offline, host), true)
                SignInProblem.Unreachable -> Triple(Icons.Outlined.CloudOff, stringResource(R.string.signin_unreachable, host), true)
                SignInProblem.Failed -> Triple(Icons.Outlined.ErrorOutline, stringResource(R.string.error_server_text), true)
                else -> if (relogin) Triple(Icons.Outlined.Info, stringResource(R.string.signin_expired), false) else null
            }
            if (banner != null) {
                Banner(banner.first, banner.second, banner.third, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
            }

            OutlinedTextField(
                value = state.email,
                onValueChange = vm::onEmail,
                label = { Text(stringResource(R.string.signin_email)) },
                singleLine = true,
                enabled = !state.busy,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email, autoCorrectEnabled = false, imeAction = ImeAction.Next),
                modifier = Modifier.fillMaxWidth().semantics { contentType = ContentType.Username + ContentType.EmailAddress },
            )
            val wrong = state.problem == SignInProblem.WrongPassword
            OutlinedTextField(
                value = state.password,
                onValueChange = vm::onPassword,
                label = { Text(stringResource(R.string.signin_password)) },
                singleLine = true,
                enabled = !state.busy,
                isError = wrong,
                supportingText = if (wrong) {
                    { Text(stringResource(R.string.signin_wrong), Modifier.semantics { liveRegion = LiveRegionMode.Polite }) }
                } else {
                    null
                },
                visualTransformation = if (showPassword) VisualTransformation.None else PasswordVisualTransformation(),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, autoCorrectEnabled = false, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { vm.signIn() }),
                trailingIcon = {
                    IconButton(onClick = { showPassword = !showPassword }) {
                        Icon(
                            if (showPassword) Icons.Outlined.VisibilityOff else Icons.Outlined.Visibility,
                            contentDescription = stringResource(if (showPassword) R.string.signin_hide_password else R.string.signin_show_password),
                        )
                    }
                },
                modifier = Modifier.fillMaxWidth().semantics { contentType = ContentType.Password },
            )
            PrimaryButton(
                text = stringResource(if (state.busy) R.string.signin_progress else R.string.signin_button),
                onClick = vm::signIn,
                enabled = state.canSubmit && state.problem !is SignInProblem.Locked,
                busy = state.busy,
                modifier = Modifier.fillMaxWidth(),
            )
            if (!relogin) {
                Row(
                    Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(
                        stringResource(R.string.signin_no_account),
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    TextButton(onClick = { container.browser.open(context, server.resolve("register").toString()) }) {
                        Text(stringResource(R.string.signin_register))
                        Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null, Modifier.padding(start = 4.dp).size(16.dp))
                    }
                }
            }
            Text(
                stringResource(R.string.signin_forgot),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
private fun ServerChip(host: String, onChange: (() -> Unit)?) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(12.dp)).background(MaterialTheme.colorScheme.surfaceVariant)
            .padding(start = 14.dp, end = 4.dp, top = 6.dp, bottom = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Icon(Icons.Outlined.Dns, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        Column(Modifier.weight(1f).padding(vertical = 6.dp)) {
            Text(stringResource(R.string.signin_server), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(host, style = MaterialTheme.typography.bodyLarge)
        }
        if (onChange != null) {
            TextButton(onClick = onChange) { Text(stringResource(R.string.signin_change)) }
        }
    }
}

/** The server refused the session's key: sign in again, then back to the same screen. */
@Composable
fun SessionExpiredDialog(server: HttpUrl, onSignIn: () -> Unit) {
    AlertDialog(
        // Only signing in goes on: the screens under it can't load without a session.
        onDismissRequest = {},
        icon = { Icon(Icons.Outlined.Lock, contentDescription = null) },
        title = { Text(stringResource(R.string.expired_title)) },
        text = { Text(stringResource(R.string.expired_text, ServerAddress.display(server))) },
        confirmButton = { TextButton(onClick = onSignIn) { Text(stringResource(R.string.expired_action)) } },
    )
}
