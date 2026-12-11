package io.github.selfhostery.framepage.ui.connect

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Close
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import io.github.selfhostery.framepage.BuildConfig
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.Logo
import io.github.selfhostery.framepage.ui.common.PrimaryButton

/** "Connect to your Framepage": the server's address. */
@Composable
fun ConnectScreen(initial: String, onBack: (() -> Unit)?, onConnected: () -> Unit) {
    val container = LocalAppContainer.current
    val vm = viewModel { ConnectViewModel(initial, container.api, container.session, container.network) }
    val state by vm.state.collectAsStateWithLifecycle()
    if (onBack != null) BackHandler(onBack = onBack)

    Surface(Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Column(
            Modifier.fillMaxSize().safeDrawingPadding().imePadding().verticalScroll(rememberScrollState())
                .padding(horizontal = 24.dp, vertical = 32.dp),
        ) {
            Spacer(Modifier.height(24.dp))
            Logo(64)
            Spacer(Modifier.height(24.dp))
            Text(stringResource(R.string.connect_title), style = MaterialTheme.typography.headlineMedium)
            Spacer(Modifier.height(8.dp))
            Text(
                stringResource(R.string.connect_lead),
                style = MaterialTheme.typography.bodyLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(Modifier.height(28.dp))
            val problemText = when (state.problem) {
                ConnectProblem.INVALID -> stringResource(R.string.connect_invalid)
                ConnectProblem.OFFLINE -> stringResource(R.string.connect_offline)
                ConnectProblem.UNREACHABLE -> stringResource(R.string.connect_unreachable, state.problemHost)
                ConnectProblem.NOT_FRAMEPAGE -> stringResource(R.string.connect_not_framepage)
                null -> null
            }
            OutlinedTextField(
                value = state.address,
                onValueChange = vm::onAddress,
                label = { Text(stringResource(R.string.connect_address)) },
                placeholder = { Text("framepage.example.com") },
                singleLine = true,
                isError = problemText != null,
                enabled = !state.checking,
                keyboardOptions = KeyboardOptions(
                    keyboardType = KeyboardType.Uri,
                    capitalization = KeyboardCapitalization.None,
                    autoCorrectEnabled = false,
                    imeAction = ImeAction.Go,
                ),
                keyboardActions = KeyboardActions(onGo = { vm.connect(onConnected) }),
                trailingIcon = if (state.address.isNotEmpty() && !state.checking) {
                    {
                        IconButton(onClick = { vm.onAddress("") }) {
                            Icon(Icons.Outlined.Close, contentDescription = stringResource(R.string.clear))
                        }
                    }
                } else {
                    null
                },
                supportingText = {
                    val text = problemText
                        ?: if (state.plainHttp) stringResource(R.string.connect_http_warning) else stringResource(R.string.connect_hint)
                    Text(text, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                },
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(16.dp))
            PrimaryButton(
                text = stringResource(if (state.checking) R.string.connect_checking else R.string.connect_continue),
                onClick = { vm.connect(onConnected) },
                enabled = state.address.isNotBlank(),
                busy = state.checking,
                modifier = Modifier.fillMaxWidth(),
            )
            Spacer(Modifier.height(40.dp))
            Text(
                stringResource(R.string.app_version, BuildConfig.VERSION_NAME),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}
