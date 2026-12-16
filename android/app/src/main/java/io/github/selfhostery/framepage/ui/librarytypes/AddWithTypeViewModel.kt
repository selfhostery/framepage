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
import io.github.selfhostery.framepage.data.api.libraryTypesWith
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.LibraryTypesUpdate
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.platform.AppLanguage
import io.github.selfhostery.framepage.ui.common.Messages
import io.github.selfhostery.framepage.ui.common.failureText
import io.github.selfhostery.framepage.ui.library.isReadType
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
 * "Turn movies on" for a kept entry turns the type on only.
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
        _state.update { it.copy(asking = false) }
        once {
            val server = api.api() ?: return@once false
            if (!turnTypeOn()) return@once false
            var entry = kept
            if (entry == null) {
                when (val added = apiCall(network) { server.addToLibrary(AddRequest(id, "planning"), language.current()) }) {
                    is ApiResult.Ok -> entry = added.value.entry
                    is ApiResult.Err -> {
                        fail(added.failure)
                        return@once false
                    }
                }
                libraryChanges.changed(id, entry)
            }
            val status = entry.status
            messages.show { res -> res.getString(R.string.added, name, statusText(res, status, book = isReadType(type))) }
            true
        }
    }

    /** "Turn movies on" for a title the library kept: the type only, nothing is added. */
    fun turnOn() = once { turnTypeOn() }

    /** Runs [block] once at a time, with the button busy meanwhile. */
    private fun once(block: suspend () -> Boolean) {
        if (api.api() == null || _state.value.busy) return
        _state.update { it.copy(busy = true) }
        viewModelScope.launch {
            try {
                block()
            } finally {
                _state.update { it.copy(busy = false) }
            }
        }
    }

    /** Turns the type on (`PATCH /api/me`); false when it failed or another account signed in meanwhile. */
    private suspend fun turnTypeOn(): Boolean {
        val server = api.api() ?: return false
        val before = session.state.value
        val types = before.account?.libraryTypes ?: listOf("movie", "series")
        val next = libraryTypesWith(types, type, on = true)
        val me = apiCall(network) { server.updateLibraryTypes(LibraryTypesUpdate(next)) }
        if (me is ApiResult.Err) {
            fail(me.failure)
            return false
        }
        val now = session.state.value
        // An answer that comes after another sign-in is of the account before it.
        val account = (me as ApiResult.Ok).value
        if (now.generation != before.generation || now.account?.id != account.id) return false
        session.updateAccount(account)
        return true
    }

    private fun fail(failure: ApiFailure) {
        // An ended session has its own dialog.
        if (failure == ApiFailure.SessionExpired) return
        val server = session.state.value.server?.let(ServerAddress::display).orEmpty()
        messages.show { res -> failureText(res, failure, server) }
    }
}
