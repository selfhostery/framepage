package io.github.selfhostery.framepage.data.api

import io.github.selfhostery.framepage.data.NetworkMonitor
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.SerializationException
import retrofit2.HttpException
import java.io.IOException

/** Why a call to the server didn't give an answer the screen can use. */
sealed interface ApiFailure {
    /** The phone has no network at all. */
    data object Offline : ApiFailure

    /** The phone is online, but the server didn't answer (down, wrong address, VPN off, TLS). */
    data object Unreachable : ApiFailure

    /** The session's key no longer works (401 on a signed-in call): sign in again. */
    data object SessionExpired : ApiFailure

    /** The server answered with an error; `code` is the API's stable error code. */
    data class Server(
        val status: Int,
        val code: String?,
        val retryAfterSeconds: Long? = null,
        val fields: Map<String, String> = emptyMap(),
    ) : ApiFailure

    /** The answer couldn't be read (not the API's shape). */
    data object Unexpected : ApiFailure
}

sealed interface ApiResult<out T> {
    data class Ok<T>(val value: T) : ApiResult<T>
    data class Err(val failure: ApiFailure) : ApiResult<Nothing>
}

/**
 * Runs one API call and turns what can go wrong into an [ApiFailure].
 * `signedIn` says whether the call was made with the session's key: only then
 * is a 401 an ended session (on sign-in it is a wrong password).
 */
suspend fun <T> apiCall(network: NetworkMonitor, signedIn: Boolean = true, block: suspend () -> T): ApiResult<T> =
    try {
        ApiResult.Ok(block())
    } catch (e: CancellationException) {
        throw e
    } catch (e: HttpException) {
        ApiResult.Err(httpFailure(e, signedIn))
    } catch (e: IOException) {
        ApiResult.Err(if (network.isOnline()) ApiFailure.Unreachable else ApiFailure.Offline)
    } catch (e: SerializationException) {
        ApiResult.Err(ApiFailure.Unexpected)
    } catch (e: IllegalArgumentException) {
        // kotlinx.serialization reports a missing field this way too.
        ApiResult.Err(ApiFailure.Unexpected)
    }

private fun httpFailure(e: HttpException, signedIn: Boolean): ApiFailure {
    val status = e.code()
    if (status == 401 && signedIn) return ApiFailure.SessionExpired
    val response = e.response()
    val detail = response?.errorBody()?.let { body ->
        try {
            ApiClient.json.decodeFromString(ErrorBody.serializer(), body.string()).error
        } catch (_: Exception) {
            null
        }
    }
    val retryAfter = detail?.retryAfter ?: response?.headers()?.get("Retry-After")?.toLongOrNull()
    return ApiFailure.Server(status, detail?.code, retryAfter, detail?.fields ?: emptyMap())
}
