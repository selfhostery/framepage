package io.github.selfhostery.framepage.ui.connect

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.Health
import io.github.selfhostery.framepage.data.session.SessionRepository
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.HttpUrl
import java.io.IOException

enum class ConnectProblem { INVALID, OFFLINE, UNREACHABLE, NOT_FRAMEPAGE }

data class ConnectState(
    val address: String = "",
    val checking: Boolean = false,
    val problem: ConnectProblem? = null,
    /** The address the problem is about, for the message. */
    val problemHost: String = "",
) {
    val plainHttp: Boolean get() = ServerAddress.isPlainHttp(address)
}

/** The first screen: the server's address, checked with `GET /api/health`. */
class ConnectViewModel(
    initial: String,
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
) : ViewModel() {
    private val _state = MutableStateFlow(ConnectState(address = initial))
    val state: StateFlow<ConnectState> = _state.asStateFlow()

    fun onAddress(value: String) = _state.update { it.copy(address = value, problem = null) }

    fun connect(onConnected: () -> Unit) {
        val typed = _state.value.address
        val url = ServerAddress.parse(typed)
        if (url == null) {
            _state.update { it.copy(problem = ConnectProblem.INVALID, problemHost = typed.trim()) }
            return
        }
        _state.update { it.copy(checking = true, problem = null) }
        viewModelScope.launch {
            val problem = check(url)
            if (problem == null) {
                session.setServer(url)
                _state.update { it.copy(checking = false) }
                onConnected()
            } else {
                _state.update { it.copy(checking = false, problem = problem, problemHost = ServerAddress.display(url)) }
            }
        }
    }

    /** Null when a Framepage server answers at [url]. */
    private suspend fun check(url: HttpUrl): ConnectProblem? = try {
        val response = api.api(url).health()
        val body = response.body()?.string()
        val health = body?.let { runCatching { ApiClient.json.decodeFromString(Health.serializer(), it) }.getOrNull() }
        if (response.isSuccessful && health?.status == "ok") null else ConnectProblem.NOT_FRAMEPAGE
    } catch (e: CancellationException) {
        throw e
    } catch (_: IOException) {
        if (network.isOnline()) ConnectProblem.UNREACHABLE else ConnectProblem.OFFLINE
    } catch (_: Exception) {
        ConnectProblem.NOT_FRAMEPAGE
    }
}
