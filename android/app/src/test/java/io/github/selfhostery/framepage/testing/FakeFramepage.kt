package io.github.selfhostery.framepage.testing

import io.github.selfhostery.framepage.data.api.ApiClient
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import mockwebserver3.Dispatcher
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.RecordedRequest
import okhttp3.HttpUrl
import java.util.UUID
import java.util.concurrent.CopyOnWriteArrayList

/** A password made when the test runs: tests carry no password literals. */
fun newPassword(): String = "Pw-" + UUID.randomUUID().toString() + "!aA1"

/**
 * A fake Framepage server for the app's tests: the endpoints of part 1
 * (health, device sessions, logout, me, the movie list) with the answers
 * and error codes of api/openapi.yaml, on a MockWebServer.
 */
class FakeFramepage : Dispatcher() {
    data class Account(val id: Long, val email: String, val password: String, val name: String = "", val role: String = "user", var blocked: Boolean = false)

    data class Movie(
        val id: String,
        val title: String,
        val year: Int?,
        val status: String,
        val rating: Double? = null,
        val kinds: List<String> = listOf("live_action"),
        val onServer: Boolean = false,
        val addedOrder: Int = 0,
    )

    val server = MockWebServer()
    val accounts = CopyOnWriteArrayList<Account>()
    private val sessions = java.util.concurrent.ConcurrentHashMap<String, String>()
    val movies = CopyOnWriteArrayList<Movie>()
    var seriesTotal = 0
    var hasServers = false

    /** Seconds of a sign-in lock: every sign-in is answered 429 while set. */
    @Volatile var lockedSeconds: Long? = null

    /** What `GET /api/health` answers; something else than Framepage when changed. */
    @Volatile var healthBody: String = """{"status":"ok","version":null}"""
    @Volatile var healthContentType: String = "application/json"

    /** Every request the app made, in order. */
    val requests = CopyOnWriteArrayList<RecordedRequest>()

    fun start(): FakeFramepage {
        server.dispatcher = this
        server.start()
        return this
    }

    fun stop() = server.close()

    val url: HttpUrl get() = server.url("/")

    fun addAccount(email: String, role: String = "user", name: String = ""): Account =
        Account(accounts.size + 1L, email, newPassword(), name, role).also { accounts += it }

    /** A session made on the server side, for tests that start signed in. */
    fun sessionFor(account: Account): String = UUID.randomUUID().toString().also { sessions[it] = account.email }

    /** Ends every session, as a password change on the website would. */
    fun endAllSessions() = sessions.clear()

    fun lastRequest(path: String): RecordedRequest? = requests.lastOrNull { it.url.encodedPath == path }

    /** The status of every answer, in the order of [requests]. */
    val statuses = CopyOnWriteArrayList<Int>()

    override fun dispatch(request: RecordedRequest): MockResponse {
        requests += request
        return answer(request).also { statuses += it.code }
    }

    private fun answer(request: RecordedRequest): MockResponse {
        val path = request.url.encodedPath
        return when {
            path == "/api/health" -> MockResponse.Builder().code(200).addHeader("Content-Type", healthContentType).body(healthBody).build()
            path == "/api/auth/sessions" && request.method == "POST" -> signIn(request)
            path == "/api/auth/logout" && request.method == "POST" -> {
                bearer(request)?.let { sessions.remove(it) }
                MockResponse.Builder().code(204).build()
            }
            path == "/api/me" -> withUser(request) { json(200, userJson(it)) }
            path == "/api/list" -> withUser(request) { list(request) }
            else -> error(404, "not_found")
        }
    }

    private fun bearer(request: RecordedRequest): String? =
        request.headers["Authorization"]?.removePrefix("Bearer ")

    private fun withUser(request: RecordedRequest, block: (Account) -> MockResponse): MockResponse {
        val email = bearer(request)?.let { sessions[it] } ?: return error(401, "unauthenticated")
        val account = accounts.first { it.email == email }
        return block(account)
    }

    private fun signIn(request: RecordedRequest): MockResponse {
        if (request.headers["Content-Type"]?.startsWith("application/json") != true) return error(415, "json_required")
        val body = ApiClient.json.decodeFromString(SignIn.serializer(), request.body!!.utf8())
        if (body.deviceName.isBlank()) return error(422, "validation_failed")
        lockedSeconds?.let { secs ->
            return MockResponse.Builder().code(429).addHeader("Content-Type", "application/json").addHeader("Retry-After", secs.toString())
                .body("""{"error":{"code":"too_many_attempts","message":"too many failed attempts; try again later","retryAfter":$secs}}""").build()
        }
        val account = accounts.firstOrNull { it.email == body.email.lowercase() && it.password == body.password }
            ?: return error(401, "invalid_credentials")
        if (account.blocked) return error(403, "account_blocked")
        val token = UUID.randomUUID().toString()
        sessions[token] = account.email
        val answer = buildJsonObject {
            put("token", token)
            put("expiresAt", "2030-01-01T00:00:00Z")
            put("user", userJson(account))
        }
        return json(201, answer)
    }

    private fun userJson(a: Account): JsonObject = buildJsonObject {
        put("id", a.id)
        put("email", a.email)
        put("displayName", a.name)
        put("role", a.role)
        put("preferences", buildJsonObject { put("locale", null as String?); put("theme", "system") })
    }

    private fun list(request: RecordedRequest): MockResponse {
        val url = request.url
        val type = url.queryParameter("type") ?: "movie"
        if (type == "series") return json(200, buildJsonObject {
            put("items", kotlinx.serialization.json.JsonArray(emptyList()))
            put("total", seriesTotal)
            put("hasServers", hasServers)
            put("counts", buildJsonObject { listOf("all", "planning", "watching", "paused", "completed", "dropped").forEach { put(it, 0) } })
            put("kindCounts", buildJsonObject { listOf("all", "live_action", "animation", "anime", "documentary").forEach { put(it, 0) } })
        })
        val status = url.queryParameter("status") ?: "all"
        val kind = url.queryParameter("kind") ?: "all"
        val onServer = url.queryParameter("onServer") ?: "any"
        val sort = url.queryParameter("sort") ?: "added"
        val byServer = movies.filter { onServer == "any" || (onServer == "yes") == it.onServer }
        val byKind = byServer.filter { kind == "all" || kind in it.kinds }
        val shown = byKind.filter { status == "all" || it.status == status }.let { l ->
            when (sort) {
                "title" -> l.sortedBy { it.title }
                "year" -> l.sortedByDescending { it.year ?: Int.MIN_VALUE }
                "rating" -> l.sortedByDescending { it.rating ?: -1.0 }
                else -> l.sortedByDescending { it.addedOrder }
            }
        }
        val answer = buildJsonObject {
            put("items", kotlinx.serialization.json.JsonArray(shown.map(::movieJson)))
            put("total", movies.size)
            put("hasServers", hasServers)
            put("counts", buildJsonObject {
                put("all", byKind.size)
                for (s in listOf("planning", "watching", "completed", "dropped")) put(s, byKind.count { it.status == s })
            })
            put("kindCounts", buildJsonObject {
                put("all", byServer.size)
                for (k in listOf("live_action", "animation", "anime", "documentary")) put(k, byServer.count { k in it.kinds })
            })
        }
        return json(200, answer)
    }

    private fun movieJson(m: Movie) = buildJsonObject {
        put("id", m.id)
        put("title", m.title)
        put("originalTitle", m.title)
        put("year", m.year)
        put("posterPath", "")
        put("kinds", kotlinx.serialization.json.JsonArray(m.kinds.map { kotlinx.serialization.json.JsonPrimitive(it) }))
        put("onServer", m.onServer)
        put("entry", buildJsonObject {
            put("status", m.status)
            put("rating", m.rating)
            put("addedAt", "2026-11-29T14:20:07Z")
            put("updatedAt", "2026-11-29T14:20:07Z")
        })
    }

    private fun json(code: Int, body: JsonObject) =
        MockResponse.Builder().code(code).addHeader("Content-Type", "application/json").body(body.toString()).build()

    private fun error(code: Int, errorCode: String) = json(
        code,
        buildJsonObject { put("error", buildJsonObject { put("code", errorCode); put("message", errorCode) }) },
    )

    @Serializable
    private data class SignIn(val email: String, val password: String, val deviceName: String)

    companion object {
        /** A few movies of every status and kind, for the list's filters. */
        fun sampleMovies() = listOf(
            Movie("m1", "Arrival", 2016, "completed", rating = 9.0, addedOrder = 1),
            Movie("m2", "Spirited Away", 2001, "completed", rating = 10.0, kinds = listOf("animation", "anime"), onServer = true, addedOrder = 2),
            Movie("m3", "Past Lives", 2023, "planning", addedOrder = 3),
            Movie("m4", "Oppenheimer", 2023, "watching", onServer = true, addedOrder = 4),
            Movie("m5", "Paddington 2", 2017, "planning", rating = null, addedOrder = 5),
            Movie("m6", "Cats", 2019, "dropped", rating = 2.5, addedOrder = 6),
        )
    }
}
