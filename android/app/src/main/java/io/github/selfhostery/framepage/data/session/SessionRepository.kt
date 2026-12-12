package io.github.selfhostery.framepage.data.session

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.Account
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

/** Where the app stands: which server, whether signed in, and as whom. */
data class SessionState(
    val loaded: Boolean = false,
    val server: HttpUrl? = null,
    /** The last e-mail signed in with, to fill in the sign-in form. */
    val email: String = "",
    val token: String? = null,
    val account: Account? = null,
    /** The server refused the key (401): the session ended elsewhere or ran out. */
    val expired: Boolean = false,
    /** Grows with every sign-in, so screens know to load their data again. */
    val generation: Int = 0,
)

/**
 * The server's address, the session's key (sealed by [TokenCipher]) and the
 * signed-in user, kept on the phone. The key is held in memory while the app
 * runs, so every request can carry it without reading storage.
 */
class SessionRepository(
    private val store: DataStore<Preferences>,
    private val cipher: TokenCipher,
) {
    private val _state = MutableStateFlow(SessionState())
    val state: StateFlow<SessionState> = _state.asStateFlow()

    suspend fun load() {
        if (_state.value.loaded) return
        val prefs = store.data.first()
        val server = prefs[SERVER]?.toHttpUrlOrNull()
        val token = prefs[TOKEN]?.let(cipher::decrypt)
        val account = prefs[ACCOUNT]?.let { runCatching { ApiClient.json.decodeFromString(Account.serializer(), it) }.getOrNull() }
        val signedIn = server != null && token != null && account != null
        _state.value = SessionState(
            loaded = true,
            server = server,
            email = prefs[EMAIL].orEmpty(),
            token = if (signedIn) token else null,
            account = if (signedIn) account else null,
        )
    }

    /** Changes of the server and sign-ins one at a time, so a key is never kept for another server. */
    private val serverLock = Mutex()

    suspend fun setServer(server: HttpUrl) = serverLock.withLock {
        val changed = server != _state.value.server
        store.edit {
            it[SERVER] = server.toString()
            if (changed) {
                it.remove(TOKEN)
                it.remove(ACCOUNT)
                it.remove(EMAIL)
            }
        }
        _state.update { s ->
            if (changed) s.copy(server = server, token = null, account = null, email = "", expired = false) else s
        }
    }

    /**
     * Keeps the key [server] gave. If another server was chosen while the
     * sign-in was on its way, the key is dropped: it belongs to the old one.
     */
    suspend fun signedIn(server: HttpUrl, token: String, account: Account, email: String): Boolean = serverLock.withLock {
        if (_state.value.server != server) return@withLock false
        store.edit {
            it[TOKEN] = cipher.encrypt(token)
            it[ACCOUNT] = ApiClient.json.encodeToString(Account.serializer(), account)
            it[EMAIL] = email
        }
        _state.update { it.copy(token = token, account = account, email = email, expired = false, generation = it.generation + 1) }
        true
    }

    /**
     * The account as the server gave it: in memory at once, so a check made
     * meanwhile sees it, then kept on the phone (the newest one, when several
     * were on their way).
     */
    suspend fun updateAccount(account: Account) {
        _state.update { it.copy(account = account) }
        store.edit { prefs ->
            _state.value.account?.let { prefs[ACCOUNT] = ApiClient.json.encodeToString(Account.serializer(), it) }
        }
    }

    /** The server refused this key; a newer key (signed in since) is left alone. */
    fun markExpired(token: String) {
        _state.update { if (it.token == token && !it.expired) it.copy(expired = true) else it }
    }

    /** Forgets the key and the user; the server and the e-mail stay for the next sign-in. */
    suspend fun signOut() {
        store.edit {
            it.remove(TOKEN)
            it.remove(ACCOUNT)
        }
        _state.update { it.copy(token = null, account = null, expired = false) }
    }

    private companion object {
        val SERVER = stringPreferencesKey("server")
        val EMAIL = stringPreferencesKey("email")
        val TOKEN = stringPreferencesKey("session_key")
        val ACCOUNT = stringPreferencesKey("account")
    }
}
