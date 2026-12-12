package io.github.selfhostery.framepage.ui.signin

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.selfhostery.framepage.data.NetworkMonitor
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.DeviceCredentials
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** What went wrong on the last attempt to sign in. */
sealed interface SignInProblem {
    data object WrongPassword : SignInProblem
    data class Locked(val minutes: Long) : SignInProblem
    data object Blocked : SignInProblem
    data object Offline : SignInProblem
    data object Unreachable : SignInProblem
    data object Failed : SignInProblem
}

data class SignInState(
    val email: String = "",
    val password: String = "",
    val busy: Boolean = false,
    val problem: SignInProblem? = null,
) {
    val canSubmit: Boolean get() = email.isNotBlank() && password.isNotEmpty() && !busy
}

/** Sign-in on the app: `POST /api/auth/sessions` with the phone's name; the key goes to [SessionRepository]. */
class SignInViewModel(
    private val api: ApiClient,
    private val session: SessionRepository,
    private val network: NetworkMonitor,
    private val deviceName: String,
) : ViewModel() {
    private val _state = MutableStateFlow(SignInState(email = session.state.value.email))
    val state: StateFlow<SignInState> = _state.asStateFlow()

    fun onEmail(value: String) = _state.update { it.copy(email = value, problem = clearedProblem(it.problem)) }

    fun onPassword(value: String) = _state.update { it.copy(password = value, problem = clearedProblem(it.problem)) }

    // A lock or a block isn't solved by typing; the other messages go away.
    private fun clearedProblem(p: SignInProblem?) = if (p is SignInProblem.Locked || p == SignInProblem.Blocked) p else null

    fun signIn() {
        val s = _state.value
        val server = session.state.value.server ?: return
        if (!s.canSubmit) return
        val email = s.email.trim()
        _state.update { it.copy(busy = true, problem = null) }
        viewModelScope.launch {
            val result = apiCall(network, signedIn = false) {
                api.api(server).createSession(DeviceCredentials(email, s.password, deviceName))
            }
            when (result) {
                is ApiResult.Ok -> {
                    session.signedIn(server, result.value.token, result.value.account, email)
                    _state.update { it.copy(busy = false, password = "") }
                }
                is ApiResult.Err -> {
                    val problem = problemOf(result.failure)
                    _state.update { it.copy(busy = false, problem = problem) }
                    // The lock ends on the server by itself; so does the message, and Sign in works again.
                    if (problem is SignInProblem.Locked) {
                        delay(problem.minutes * 60_000)
                        _state.update { if (it.problem === problem) it.copy(problem = null) else it }
                    }
                }
            }
        }
    }

    private fun problemOf(f: ApiFailure): SignInProblem = when (f) {
        ApiFailure.Offline -> SignInProblem.Offline
        ApiFailure.Unreachable -> SignInProblem.Unreachable
        is ApiFailure.Server -> when {
            f.code == "invalid_credentials" -> SignInProblem.WrongPassword
            f.code == "too_many_attempts" -> SignInProblem.Locked(minutesOf(f.retryAfterSeconds))
            f.code == "account_blocked" -> SignInProblem.Blocked
            else -> SignInProblem.Failed
        }
        else -> SignInProblem.Failed
    }

    /** Whole minutes to wait, rounded up; 15 (the server's lock) when the server didn't say. */
    private fun minutesOf(seconds: Long?): Long = if (seconds == null || seconds <= 0) 15 else (seconds + 59) / 60
}
