package io.github.selfhostery.framepage.ui.admin

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.R
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.FramepageApi
import io.github.selfhostery.framepage.data.api.Registration
import io.github.selfhostery.framepage.data.api.SecuritySettings
import io.github.selfhostery.framepage.data.api.ServiceKey
import io.github.selfhostery.framepage.data.api.ServiceKeyInput
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.ui.common.Messages
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class RegistrationState(
    /** Null until the server has answered: unknown is not "closed". */
    val open: Boolean? = null,
    val failure: ApiFailure? = null,
    val saving: Boolean = false,
    val saveFailure: ApiFailure? = null,
)

data class SecurityState(
    val saved: SecuritySettings? = null,
    val failure: ApiFailure? = null,
    /** What is typed; null while untouched, then the saved value is shown. */
    val draft: String? = null,
    val saving: Boolean = false,
    /** The field's problem: `required`, `invalid`. */
    val problem: String? = null,
    val saveFailure: ApiFailure? = null,
    val done: Boolean = false,
) {
    val shown: String get() = draft ?: saved?.maxLoginAttempts?.toString().orEmpty()

    /** The hint names real numbers: what is typed when it is a valid limit, else the saved one. */
    val limit: Int get() = shown.toIntOrNull()?.takeIf { it in 3..20 } ?: saved?.maxLoginAttempts ?: 5
}

data class KeyState(
    val info: ServiceKey? = null,
    val failure: ApiFailure? = null,
    /** "Replace key": the form is shown though a key is set. */
    val replacing: Boolean = false,
    val key: String = "",
    val saving: Boolean = false,
    /** The key's problem: `required`, `invalid`, `rejected`. */
    val problem: String? = null,
    val saveFailure: ApiFailure? = null,
    val saved: Boolean = false,
    val confirmDelete: Boolean = false,
    val deleting: Boolean = false,
    val deleteFailure: ApiFailure? = null,
) {
    val editing: Boolean get() = info != null && (!info.configured || replacing)
}

/**
 * The administrator's Server settings, as on the website: registration open
 * or closed, sign-in protection, the TMDB and the MDBList key. Saved only by
 * a button, never while typing; a key is checked by the server with its
 * service first and only a working one is kept. The key is never shown back.
 */
class ServerSettingsViewModel(
    private val api: ApiClient,
    private val network: NetworkMonitor,
    private val messages: Messages,
) : ViewModel() {
    private val _registration = MutableStateFlow(RegistrationState())
    val registration: StateFlow<RegistrationState> = _registration.asStateFlow()

    private val _security = MutableStateFlow(SecurityState())
    val security: StateFlow<SecurityState> = _security.asStateFlow()

    val tmdb = KeyModel(api, network, messages, viewModelScope, R.string.tmdb_deleted, FramepageApi::tmdbKey, FramepageApi::setTmdbKey) { deleteTmdbKey() }
    val mdblist = KeyModel(api, network, messages, viewModelScope, R.string.mdblist_deleted, FramepageApi::mdblistKey, FramepageApi::setMdblistKey) { deleteMdblistKey() }

    init {
        loadRegistration()
        loadSecurity()
    }

    fun loadRegistration() {
        val server = api.api() ?: return
        _registration.update { it.copy(failure = null) }
        viewModelScope.launch {
            when (val r = apiCall(network) { server.registration() }) {
                is ApiResult.Ok -> _registration.update { it.copy(open = r.value.open) }
                is ApiResult.Err -> _registration.update { it.copy(failure = r.failure) }
            }
        }
    }

    fun toggleRegistration() {
        val s = _registration.value
        val open = s.open ?: return
        if (s.saving) return
        val server = api.api() ?: return
        _registration.update { it.copy(saving = true, saveFailure = null) }
        viewModelScope.launch {
            when (val r = apiCall(network) { server.setRegistration(Registration(!open)) }) {
                is ApiResult.Ok -> _registration.update { it.copy(open = r.value.open, saving = false) }
                is ApiResult.Err -> _registration.update { it.copy(saving = false, saveFailure = r.failure) }
            }
        }
    }

    fun loadSecurity() {
        val server = api.api() ?: return
        _security.update { it.copy(failure = null) }
        viewModelScope.launch {
            when (val r = apiCall(network) { server.security() }) {
                is ApiResult.Ok -> _security.update { it.copy(saved = r.value) }
                is ApiResult.Err -> _security.update { it.copy(failure = r.failure) }
            }
        }
    }

    fun typeAttempts(text: String) = _security.update { it.copy(draft = text, problem = null, saveFailure = null, done = false) }

    fun saveSecurity() {
        val s = _security.value
        if (s.saving) return
        val n = s.shown.trim().toIntOrNull()
        if (s.shown.isBlank()) return _security.update { it.copy(problem = "required") }
        // Not a whole number: the server's rule ("from 3 to 20") says it.
        if (n == null) return _security.update { it.copy(problem = "invalid") }
        val server = api.api() ?: return
        _security.update { it.copy(saving = true, problem = null, saveFailure = null, done = false) }
        viewModelScope.launch {
            when (val r = apiCall(network) { server.setSecurity(SecuritySettings(n)) }) {
                is ApiResult.Ok -> _security.update { it.copy(saved = r.value, draft = null, saving = false, done = true) }
                is ApiResult.Err -> {
                    val field = (r.failure as? ApiFailure.Server)?.fields?.get("maxLoginAttempts")
                    _security.update { it.copy(saving = false, problem = field, saveFailure = r.failure.takeIf { field == null }) }
                }
            }
        }
    }
}

/** One service key (TMDB or MDBList): what is set, "Check and save", "Replace key", "Delete key". */
class KeyModel(
    private val api: ApiClient,
    private val network: NetworkMonitor,
    private val messages: Messages,
    private val scope: CoroutineScope,
    private val deletedText: Int,
    private val get: suspend FramepageApi.() -> ServiceKey,
    private val set: suspend FramepageApi.(ServiceKeyInput) -> ServiceKey,
    private val delete: suspend FramepageApi.() -> Unit,
) {
    private val _state = MutableStateFlow(KeyState())
    val state: StateFlow<KeyState> = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        val server = api.api() ?: return
        _state.update { it.copy(failure = null) }
        scope.launch {
            when (val r = apiCall(network) { server.get() }) {
                is ApiResult.Ok -> _state.update { it.copy(info = r.value) }
                is ApiResult.Err -> _state.update { it.copy(failure = r.failure) }
            }
        }
    }

    fun type(key: String) = _state.update { it.copy(key = key, problem = null, saveFailure = null) }

    fun replace() = _state.update { it.copy(replacing = true, saved = false, saveFailure = null, problem = null) }

    fun cancelReplace() = _state.update { if (it.saving) it else it.copy(replacing = false, key = "", problem = null, saveFailure = null) }

    fun save() {
        val s = _state.value
        if (s.saving) return
        val key = s.key.trim()
        if (key.isEmpty()) return _state.update { it.copy(problem = "required") }
        val server = api.api() ?: return
        _state.update { it.copy(saving = true, problem = null, saveFailure = null) }
        scope.launch {
            when (val r = apiCall(network) { server.set(ServiceKeyInput(key)) }) {
                is ApiResult.Ok -> _state.update { it.copy(info = r.value, key = "", replacing = false, saving = false, saved = true) }
                is ApiResult.Err -> {
                    val field = (r.failure as? ApiFailure.Server)?.fields?.get("key")
                    _state.update { it.copy(saving = false, problem = field, saveFailure = r.failure.takeIf { field == null }) }
                }
            }
        }
    }

    fun askDelete() = _state.update { it.copy(confirmDelete = true, deleteFailure = null) }

    /** Not while deleting: the request can't be called back. */
    fun cancelDelete() = _state.update { if (it.deleting) it else it.copy(confirmDelete = false, deleteFailure = null) }

    fun confirmDelete() {
        if (_state.value.deleting) return
        val server = api.api() ?: return
        _state.update { it.copy(deleting = true, deleteFailure = null) }
        scope.launch {
            when (val r = apiCall(network) { server.delete() }) {
                is ApiResult.Ok -> {
                    _state.update { KeyState(info = ServiceKey(configured = false)) }
                    messages.show { res -> res.getString(deletedText) }
                }
                is ApiResult.Err -> _state.update { it.copy(deleting = false, deleteFailure = r.failure) }
            }
        }
    }
}
