package io.github.selfhostery.framepage.ui.adminview

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.RemoveModerator
import androidx.compose.material.icons.outlined.VerifiedUser
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.IconToggleButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.AdminViewUpdate
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.ui.LocalAppContainer
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.failureText
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

/**
 * The administrator's view (DESIGN.md, Navigation): an administrator can
 * switch the administration off and see the app exactly as an ordinary user
 * does (`Account.adminView`). The choice is the account's on the server
 * (`PATCH /api/me {adminView}`), so the website follows it too. It is shown at
 * once, on the account kept on the phone, and says in a message what it did once the
 * server has kept it, and goes back with a message when the server refuses it or can't be reached.
 */
class AdminViewSwitch(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val messages: Messages,
    private val scope: CoroutineScope,
) {
    private var job: Job? = null

    fun set(on: Boolean) {
        val server = api.api() ?: return
        val before = session.state.value
        val account = before.account ?: return
        if (!account.isAdmin) return
        job?.cancel()
        job = scope.launch {
            session.updateAccount(account.copy(preferences = account.preferences.copy(adminView = on)))
            val result = apiCall(network) { server.updateAdminView(AdminViewUpdate(on)) }
            // An answer that comes after another sign-in belongs to the session before it.
            val now = session.state.value
            val current = now.account
            if (now.generation != before.generation || current?.id != account.id) return@launch
            when (result) {
                // Only the preferences: a change of the library types saved meanwhile stays.
                is ApiResult.Ok -> {
                    session.updateAccount(current.copy(preferences = result.value.preferences))
                    messages.show { res -> res.getString(if (on) R.string.admin_view_switched_on else R.string.admin_view_switched_off) }
                }
                is ApiResult.Err -> {
                    session.updateAccount(current.copy(preferences = current.preferences.copy(adminView = account.preferences.adminView)))
                    // An ended session has its own dialog.
                    if (result.failure != ApiFailure.SessionExpired) {
                        val name = now.server?.let(ServerAddress::display).orEmpty()
                        messages.show { res -> res.getString(R.string.admin_view_failed, failureText(res, result.failure, name)) }
                    }
                }
            }
        }
    }
}

/**
 * The switch in the top bar, just before the bell; only an administrator has
 * it, in both views. Pressed (a shield with a tick on an amber ground) while
 * the administration is shown, a struck-out shield when not.
 */
@Composable
fun AdminViewButton(modifier: Modifier = Modifier) {
    val container = LocalAppContainer.current
    val session by container.session.state.collectAsStateWithLifecycle()
    val account = session.account ?: return
    if (!account.isAdmin) return
    val on = account.adminView
    val label = stringResource(R.string.admin_view)
    val state = stringResource(if (on) R.string.admin_view_on else R.string.admin_view_off)
    IconToggleButton(
        checked = on,
        onCheckedChange = { container.adminView.set(it) },
        colors = IconButtonDefaults.iconToggleButtonColors(
            contentColor = MaterialTheme.colorScheme.onSurfaceVariant,
            checkedContainerColor = MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.2f),
            checkedContentColor = MaterialTheme.colorScheme.primary,
        ),
        modifier = modifier.semantics {
            contentDescription = label
            stateDescription = state
        },
    ) {
        Icon(if (on) Icons.Outlined.VerifiedUser else Icons.Outlined.RemoveModerator, contentDescription = null)
    }
}
