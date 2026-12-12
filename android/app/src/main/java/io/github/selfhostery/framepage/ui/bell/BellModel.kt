package io.github.selfhostery.framepage.ui.bell

import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.Bell
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** The bell's answer, or why it is missing; [bell] stays while a new one is asked. */
data class BellState(val bell: Bell? = null, val failure: ApiFailure? = null)

/**
 * The bell (GLOSSARY.md): what waits for the user's decision, read from the
 * server (`GET /api/me/notifications`, the database only). It is asked again
 * when the app comes to the front, when the bell is opened, after an answer
 * to suggestions and after any change of the library (a tick or a status may
 * close a suggestion). No polling, no push.
 */
class BellModel(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    libraryChanges: LibraryChanges,
    private val scope: CoroutineScope,
) {
    private val _state = MutableStateFlow(BellState())
    val state: StateFlow<BellState> = _state.asStateFlow()
    private var job: Job? = null

    init {
        scope.launch { libraryChanges.changes.collect { refresh() } }
        scope.launch {
            // Another account, or a new sign-in: nothing of the one before is shown. The library types change the count.
            var before = session.state.value.let { it.generation to it.account?.id }
            session.state.map { Triple(it.generation, it.account?.id, it.account?.libraryTypes) }.distinctUntilChanged().drop(1).collect { (generation, account, _) ->
                if (generation to account != before) {
                    job?.cancel()
                    _state.value = BellState()
                    before = generation to account
                }
                refresh()
            }
        }
    }

    fun refresh() {
        val server = api.api() ?: return
        val now = session.state.value
        if (now.account == null) return
        val generation = now.generation
        val account = now.account.id
        job?.cancel()
        job = scope.launch {
            val result = apiCall(network) { server.notifications(language.current()) }
            // An answer for the session before is dropped.
            val after = session.state.value
            if (after.generation != generation || after.account?.id != account) return@launch
            _state.update {
                when (result) {
                    is ApiResult.Ok -> BellState(result.value)
                    is ApiResult.Err -> it.copy(failure = result.failure)
                }
            }
        }
    }
}
