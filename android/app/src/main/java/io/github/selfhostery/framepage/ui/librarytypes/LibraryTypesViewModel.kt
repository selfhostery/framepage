package io.github.selfhostery.framepage.ui.librarytypes

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.LIBRARY_TYPES
import io.github.selfhostery.framepage.data.api.LibraryTypesUpdate
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class LibraryTypesState(
    /** The choice shown: the account's, or the one being saved. */
    val types: List<String> = LIBRARY_TYPES,
    val saving: Boolean = false,
    /** The last save failed (the choice went back to the account's). */
    val failure: ApiFailure? = null,
)

/**
 * The library types: "What will your library hold?" (the choice is sent with
 * Continue) and Settings → Library (each change is sent at once). The account
 * that comes back replaces the one on the phone, so every screen follows.
 */
class LibraryTypesViewModel(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
) : ViewModel() {
    private val _state = MutableStateFlow(LibraryTypesState(types = session.state.value.account?.libraryTypes ?: LIBRARY_TYPES))
    val state: StateFlow<LibraryTypesState> = _state.asStateFlow()
    private var job: Job? = null

    init {
        // A change made elsewhere (the website, seen when the app comes back) shows here too, unless one is being saved.
        viewModelScope.launch {
            session.state.collect { s ->
                val types = s.account?.libraryTypes ?: return@collect
                _state.update { if (it.saving || job?.isActive == true) it else it.copy(types = types) }
            }
        }
    }

    /** Turns [type] on or off in the choice; the last type that is on stays on. */
    fun toggled(type: String, on: Boolean): List<String>? {
        val now = _state.value.types
        val next = LIBRARY_TYPES.filter { if (it == type) on else it in now }
        if (next.isEmpty() || next == now) return null
        _state.update { it.copy(types = next, failure = null) }
        return next
    }

    /** Settings → Library: the change is saved at once. */
    fun toggle(type: String, on: Boolean) {
        toggled(type, on)?.let { save(it, revert = true) }
    }

    /** "What will your library hold?": Continue sends the choice. */
    fun saveChoice() = save(_state.value.types, revert = false)

    /** [revert]: a failure shows the account's types again (Settings); the question keeps the choice to try again. */
    private fun save(types: List<String>, revert: Boolean) {
        val server = api.api() ?: return
        job?.cancel()
        _state.update { it.copy(saving = true, failure = null) }
        val before = session.state.value
        job = viewModelScope.launch {
            val result = apiCall(network) { server.updateLibraryTypes(LibraryTypesUpdate(types)) }
            when (result) {
                is ApiResult.Ok -> {
                    // An answer that comes after another sign-in (the session ended meanwhile) is of the account before it.
                    val now = session.state.value
                    if (now.generation != before.generation || now.account?.id != result.value.id) {
                        _state.update { it.copy(saving = false) }
                        return@launch
                    }
                    session.updateAccount(result.value)
                    _state.update { it.copy(saving = false, types = result.value.libraryTypes) }
                }
                is ApiResult.Err -> _state.update {
                    it.copy(
                        saving = false,
                        types = if (revert) session.state.value.account?.libraryTypes ?: it.types else it.types,
                        // An ended session has its own dialog.
                        failure = result.failure.takeUnless { f -> f == ApiFailure.SessionExpired },
                    )
                }
            }
        }
    }
}
