package io.github.selfhostery.framepage.ui.librarytypes

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.LibraryChanges
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.AddRequest
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.LIBRARY_TYPES
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.LibraryTypesUpdate
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.library.statusText
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class AddWithTypeState(
    /** "Add movies to your library?" is on screen. */
    val asking: Boolean = false,
    val busy: Boolean = false,
)

/**
 * "Add to library" on the page of a title whose type is off: after the
 * confirmation the type is turned on (`PATCH /api/me`), then the title is
 * added as Plan to watch, unless an entry kept from before is still there.
 */
class AddWithTypeViewModel(
    private val id: String,
    private val type: String,
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val language: AppLanguage,
    private val messages: Messages,
    private val libraryChanges: LibraryChanges,
) : ViewModel() {
    private val _state = MutableStateFlow(AddWithTypeState())
    val state: StateFlow<AddWithTypeState> = _state.asStateFlow()

    fun ask() = _state.update { it.copy(asking = true) }

    fun cancel() = _state.update { it.copy(asking = false) }

    /** [kept]: the entry the title still has from before the type was turned off, if any. */
    fun confirm(name: String, kept: LibraryEntry?) {
        val server = api.api() ?: return
        if (_state.value.busy) return
        _state.update { it.copy(asking = false, busy = true) }
        val before = session.state.value
        viewModelScope.launch {
            try {
                val types = before.account?.libraryTypes ?: LIBRARY_TYPES
                val next = LIBRARY_TYPES.filter { it == type || it in types }
                val me = apiCall(network) { server.updateLibraryTypes(LibraryTypesUpdate(next)) }
                if (me is ApiResult.Err) return@launch fail(me.failure)
                val now = session.state.value
                // An answer that comes after another sign-in is of the account before it.
                val user = (me as ApiResult.Ok).value
                if (now.generation != before.generation || now.account?.id != user.id) return@launch
                session.updateAccount(user)
                var entry = kept
                if (entry == null) {
                    when (val added = apiCall(network) { server.addToLibrary(AddRequest(id, "planning"), language.current()) }) {
                        is ApiResult.Ok -> entry = added.value.entry
                        is ApiResult.Err -> return@launch fail(added.failure)
                    }
                    libraryChanges.changed(id, entry)
                }
                val status = entry.status
                messages.show { res -> res.getString(R.string.added, name, statusText(res, status)) }
            } finally {
                _state.update { it.copy(busy = false) }
            }
        }
    }

    private fun fail(failure: ApiFailure) {
        // An ended session has its own dialog.
        if (failure == ApiFailure.SessionExpired) return
        val server = session.state.value.server?.let(ServerAddress::display).orEmpty()
        messages.show { res -> failureText(res, failure, server) }
    }
}
