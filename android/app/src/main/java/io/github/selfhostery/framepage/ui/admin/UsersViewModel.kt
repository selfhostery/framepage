package io.github.selfhostery.framepage.ui.admin

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.AdminAccount
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.PasswordReset
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.ui.common.Messages
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class UsersState(
    val query: String = "",
    /** The accounts loaded so far (pages of [PAGE_SIZE]); null before the first page came. */
    val accounts: List<AdminAccount>? = null,
    /** Every match of the search, not only the pages loaded. */
    val total: Int? = null,
    val loading: Boolean = true,
    val loadingMore: Boolean = false,
    /** The list couldn't be loaded: the screen shows the error with "Try again". */
    val failure: ApiFailure? = null,
    /** Why the last block, unblock or delete was refused; shown above the list. */
    val actionFailure: ApiFailure? = null,
    /** A block, unblock or delete is on its way: one at a time, as on the website. */
    val busy: Boolean = false,
) {
    val hasMore: Boolean get() = accounts != null && total != null && accounts.size < total
}

/** The password reset link's dialog: the question, then the link (shown once). */
data class ResetState(
    val account: AdminAccount,
    val making: Boolean = false,
    val failure: ApiFailure? = null,
    /** The link's token and when it stops working; kept only while the dialog is open. */
    val made: PasswordReset? = null,
)

/**
 * The administrator's Users, as on the website: every account, the newest
 * first, with the search, the count and "Show more"; a password reset link,
 * blocking and unblocking, deleting. The server decides who may do what
 * (`cannot_delete_self`, `last_admin`, `cannot_block_admin`).
 */
class UsersViewModel(
    private val api: ApiClient,
    private val network: NetworkMonitor,
    private val messages: Messages,
) : ViewModel() {
    private val _state = MutableStateFlow(UsersState())
    val state: StateFlow<UsersState> = _state.asStateFlow()

    private val _reset = MutableStateFlow<ResetState?>(null)
    val reset: StateFlow<ResetState?> = _reset.asStateFlow()

    private var job: Job? = null

    init {
        load(now = true)
    }

    fun setQuery(query: String) {
        if (query == _state.value.query) return
        _state.update { it.copy(query = query) }
        load()
    }

    fun retry() = load(now = true)

    /** The first page for the search; while typing, after a short pause. The list shown stays until the answer. */
    private fun load(now: Boolean = false) {
        job?.cancel()
        val server = api.api() ?: return
        val q = _state.value.query.trim()
        _state.update { it.copy(loading = true, loadingMore = false) }
        job = viewModelScope.launch {
            if (!now) delay(SEARCH_DELAY_MS)
            when (val r = apiCall(network) { server.adminAccounts(q.ifEmpty { null }, 0, PAGE_SIZE) }) {
                is ApiResult.Ok -> _state.update { it.copy(accounts = r.value.accounts, total = r.value.total, loading = false, failure = null) }
                is ApiResult.Err -> _state.update { it.copy(accounts = null, total = null, loading = false, failure = r.failure) }
            }
        }
    }

    fun loadMore() {
        val s = _state.value
        if (!s.hasMore || s.loadingMore || s.loading) return
        val server = api.api() ?: return
        val q = s.query.trim()
        val offset = s.accounts.orEmpty().size
        _state.update { it.copy(loadingMore = true) }
        job = viewModelScope.launch {
            when (val r = apiCall(network) { server.adminAccounts(q.ifEmpty { null }, offset, PAGE_SIZE) }) {
                is ApiResult.Ok -> _state.update { st ->
                    val known = st.accounts.orEmpty().map { it.id }.toSet()
                    st.copy(
                        accounts = st.accounts.orEmpty() + r.value.accounts.filter { it.id !in known },
                        total = r.value.total,
                        loadingMore = false,
                    )
                }
                is ApiResult.Err -> _state.update { it.copy(loadingMore = false, actionFailure = r.failure) }
            }
        }
    }

    fun block(account: AdminAccount) = act(R.string.users_blocked_done, account) { server -> server.blockAccount(account.id) }

    fun unblock(account: AdminAccount) = act(R.string.users_unblocked_done, account) { server -> server.unblockAccount(account.id) }

    fun delete(account: AdminAccount) = act(R.string.users_deleted, account) { server -> server.deleteAccount(account.id) }

    /** One change of an account; then the list is asked again (the pages loaded so far), as the website does. */
    private fun act(done: Int, account: AdminAccount, call: suspend (io.github.selfhostery.framepage.data.api.FramepageApi) -> Unit) {
        if (_state.value.busy) return
        val server = api.api() ?: return
        _state.update { it.copy(busy = true, actionFailure = null) }
        viewModelScope.launch {
            val r = apiCall(network) { call(server) }
            when (r) {
                is ApiResult.Ok -> messages.show { res -> res.getString(done, account.shownName) }
                is ApiResult.Err -> _state.update { it.copy(actionFailure = r.failure) }
            }
            reloadShown()
            _state.update { it.copy(busy = false) }
        }
    }

    /** The accounts shown, asked again after a change: as many as were loaded. */
    private suspend fun reloadShown() {
        val server = api.api() ?: return
        val s = _state.value
        val q = s.query.trim()
        val size = s.accounts.orEmpty().size.coerceAtLeast(PAGE_SIZE)
        val pages = mutableListOf<AdminAccount>()
        var total: Int? = null
        while (pages.size < size) {
            val r = apiCall(network) { server.adminAccounts(q.ifEmpty { null }, pages.size, minOf(MAX_PAGE, size - pages.size)) }
            if (r !is ApiResult.Ok) return
            total = r.value.total
            pages += r.value.accounts
            if (r.value.accounts.isEmpty() || pages.size >= r.value.total) break
        }
        // A search typed meanwhile has its own answer.
        if (_state.value.query.trim() == q) _state.update { it.copy(accounts = pages, total = total) }
    }

    fun openReset(account: AdminAccount) {
        _reset.value = ResetState(account)
    }

    /** Closed: the link is forgotten. Not while it is being made: it would be made and never shown. */
    fun closeReset() {
        if (_reset.value?.making == true) return
        _reset.value = null
    }

    fun makeLink() {
        val r = _reset.value ?: return
        if (r.making) return
        val server = api.api() ?: return
        _reset.value = r.copy(making = true, failure = null)
        viewModelScope.launch {
            val result = apiCall(network) { server.createPasswordReset(r.account.id) }
            _reset.update { now ->
                if (now?.account?.id != r.account.id) return@update now
                when (result) {
                    is ApiResult.Ok -> now.copy(making = false, made = result.value)
                    is ApiResult.Err -> now.copy(making = false, failure = result.failure)
                }
            }
        }
    }

    companion object {
        const val PAGE_SIZE = 50
        private const val MAX_PAGE = 100
        private const val SEARCH_DELAY_MS = 250L
    }
}
