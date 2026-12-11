package io.github.selfhostery.framepage.data.api

import kotlinx.serialization.Serializable

// The parts of the API's answers (api/openapi.yaml) the app reads. Fields the
// app doesn't use are left out; unknown fields are ignored (ApiClient.json).

@Serializable
data class Health(val status: String? = null)

@Serializable
data class DeviceCredentials(val email: String, val password: String, val deviceName: String)

@Serializable
data class DeviceSession(val token: String, val expiresAt: String, val user: User)

@Serializable
data class User(
    val id: Long,
    val email: String,
    val displayName: String,
    val role: String,
) {
    val isAdmin: Boolean get() = role == "admin"

    /** The name to show: the display name, or the e-mail until one is set. */
    val shownName: String get() = displayName.ifBlank { email }
}

@Serializable
data class Entry(
    val status: String,
    val rating: Double? = null,
)

@Serializable
data class MovieListItem(
    val id: String,
    val title: String,
    val year: Int? = null,
    val posterPath: String = "",
    val entry: Entry,
    val kinds: List<String> = emptyList(),
    val onServer: Boolean = false,
)

@Serializable
data class MovieList(
    val items: List<MovieListItem>,
    val total: Int,
    val hasServers: Boolean,
    val counts: Map<String, Int>,
    val kindCounts: Map<String, Int>,
)

/** Only the size of a list (`total`), for the counts in the menu. */
@Serializable
data class ListTotal(val total: Int)

@Serializable
data class ErrorBody(val error: ErrorDetail)

@Serializable
data class ErrorDetail(
    val code: String,
    val message: String = "",
    val fields: Map<String, String> = emptyMap(),
    val retryAfter: Long? = null,
)
