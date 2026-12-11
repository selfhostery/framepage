package io.github.selfhostery.framepage.testing

import io.github.selfhostery.framepage.data.api.ApiClient
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.doubleOrNull
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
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

    /** A movie or a series of the catalog, or of TMDB only (not imported yet). */
    data class Title(
        val id: String,
        val title: String,
        val year: Int?,
        val type: String = "movie",
        val originalTitle: String = title,
    )

    /** An open suggestion from Plex for a title. */
    data class FakeSuggestion(
        val id: Long,
        val titleId: String,
        val kind: String,
        val status: String? = null,
        val rating: Double? = null,
        val version: Int = 1,
        val server: String = "Example Home",
    )

    val server = MockWebServer()
    val accounts = CopyOnWriteArrayList<Account>()
    private val sessions = java.util.concurrent.ConcurrentHashMap<String, String>()

    /** The signed-in user's list of movies. */
    val movies = CopyOnWriteArrayList<Movie>()

    /** The shared catalog, and what only TMDB knows (imported on the first open or add). */
    val catalog = CopyOnWriteArrayList<Title>()
    val tmdb = CopyOnWriteArrayList<Title>()

    /** False: the server has no TMDB key (`available: false`). */
    @Volatile var tmdbKey = true

    /** TMDB doesn't answer: its search and the imports fail with `tmdb_unavailable`. */
    @Volatile var tmdbDown = false

    /** How long an import from TMDB takes. */
    @Volatile var importMillis = 0L

    /** More fields of a movie's answer by its id (Plex's data, ratings, cast, facts). */
    val details = java.util.concurrent.ConcurrentHashMap<String, JsonObject>()
    val suggestions = CopyOnWriteArrayList<FakeSuggestion>()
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
            request.method != "GET" && request.headers["Content-Type"]?.startsWith("application/json") != true -> error(415, "json_required")
            path == "/api/me" -> withUser(request) { json(200, userJson(it)) }
            path == "/api/list" && request.method == "POST" -> withUser(request) { add(request) }
            path == "/api/list" -> withUser(request) { list(request) }
            path == "/api/search" -> withUser(request) { searchCatalog(request) }
            path == "/api/search/tmdb" -> withUser(request) { searchTmdb(request) }
            path.startsWith("/api/movies/") -> withUser(request) { movie(path.removePrefix("/api/movies/")) }
            path == "/api/me/media/suggestions/apply" && request.method == "POST" -> withUser(request) { apply(request) }
            path.startsWith("/api/list/") && path.endsWith("/restore") && request.method == "POST" ->
                withUser(request) { restore(path.removePrefix("/api/list/").removeSuffix("/restore"), request) }
            path.startsWith("/api/list/") && request.method == "PATCH" -> withUser(request) { patch(path.removePrefix("/api/list/"), request) }
            path.startsWith("/api/list/") && request.method == "DELETE" -> withUser(request) { remove(path.removePrefix("/api/list/")) }
            else -> error(404, "not_found")
        }
    }

    private fun entryOf(id: String): Movie? = movies.firstOrNull { it.id == id }

    private fun entryJson(m: Movie) = buildJsonObject {
        put("status", m.status)
        put("rating", m.rating)
        put("addedAt", "2026-11-29T14:20:07Z")
        put("updatedAt", "2026-11-29T14:20:07Z")
    }

    private fun summaryJson(t: Title, extra: Pair<String, Double?>? = null) = buildJsonObject {
        put("id", t.id)
        put("type", t.type)
        put("title", t.title)
        put("originalTitle", t.originalTitle)
        put("year", t.year)
        put("posterPath", "")
        val e = entryOf(t.id)
        put("entry", if (e != null) entryJson(e) else JsonNull)
        if (extra != null) put(extra.first, extra.second)
    }

    /** The catalog with the titles of the list (what is in a list is in the catalog). */
    private fun withList(): List<Title> =
        catalog + movies.filter { m -> catalog.none { it.id == m.id } }.map { Title(it.id, it.title, it.year) }

    private fun matches(t: Title, q: String, type: String) =
        (type == "all" || t.type == type) && q.isNotBlank() && t.title.contains(q.trim(), ignoreCase = true)

    private fun searchCatalog(request: RecordedRequest): MockResponse {
        val q = request.url.queryParameter("q").orEmpty()
        val type = request.url.queryParameter("type") ?: "all"
        if (type !in listOf("all", "movie", "series")) return error(422, "validation_failed")
        val found = withList().filter { matches(it, q, type) }.sortedBy { if (entryOf(it.id) != null) 0 else 1 }
        return json(200, buildJsonObject { put("results", JsonArray(found.map { summaryJson(it) })) })
    }

    private fun searchTmdb(request: RecordedRequest): MockResponse {
        if (tmdbDown) return error(502, "tmdb_unavailable")
        if (!tmdbKey) return json(200, buildJsonObject { put("available", false); put("results", JsonArray(emptyList())) })
        val q = request.url.queryParameter("q").orEmpty()
        val type = request.url.queryParameter("type") ?: "all"
        // TMDB knows the catalog's titles too.
        val found = (tmdb + withList()).filter { matches(it, q, type) }.distinctBy { it.id }
        return json(200, buildJsonObject {
            put("available", true)
            put("results", JsonArray(found.map { summaryJson(it, "voteAverage" to 7.5) }))
        })
    }

    /** A title of the catalog; one only TMDB knows is imported (as the real server does on first open or add). */
    private fun catalogTitle(id: String): Title? {
        catalog.firstOrNull { it.id == id }?.let { return it }
        // What is in the list is in the catalog.
        entryOf(id)?.let { m -> return Title(m.id, m.title, m.year).also { catalog += it } }
        val t = tmdb.firstOrNull { it.id == id } ?: return null
        if (tmdbDown) throw TmdbDown()
        if (importMillis > 0) Thread.sleep(importMillis)
        catalog += t
        tmdb.remove(t)
        return t
    }

    private class TmdbDown : Exception()

    private fun movie(id: String): MockResponse {
        val t = try {
            catalogTitle(id)
        } catch (_: TmdbDown) {
            return error(502, "tmdb_unavailable")
        }
        if (t == null || t.type != "movie") return error(404, "movie_not_found")
        val answer = buildJsonObject {
            summaryJson(t).forEach { (k, v) -> put(k, v) }
            put("tmdbId", 100)
            put("releaseDate", t.year?.let { "$it-11-05" })
            put("runtime", 116)
            put("genres", JsonArray(listOf(JsonPrimitive("Drama"))))
            put("kinds", JsonArray(listOf(JsonPrimitive("live_action"))))
            put("countries", JsonArray(listOf(JsonPrimitive("US"))))
            put("overview", "A short example.")
            put("backdropPath", JsonNull)
            put("voteAverage", 7.9)
            put("voteCount", 1200)
            put("onServers", JsonArray(emptyList()))
            put("serverRating", JsonNull)
            put("serverProgress", JsonNull)
            put("watches", buildJsonObject { put("count", 0); put("lastAt", JsonNull); put("lastServer", JsonNull); put("plays", JsonArray(emptyList())) })
            put("cast", JsonArray(emptyList()))
            put("makers", JsonArray(emptyList()))
            details[id]?.forEach { (k, v) -> put(k, v) }
            put("suggestions", JsonArray(suggestions.filter { it.titleId == id }.map(::suggestionJson)))
        }
        return json(200, answer)
    }

    private fun suggestionJson(s: FakeSuggestion) = buildJsonObject {
        put("id", s.id)
        put("version", s.version)
        put("kind", s.kind)
        if (s.kind == "list") {
            put("status", s.status)
            put("episodes", JsonArray(emptyList()))
        } else {
            put("rating", s.rating)
        }
        put("server", s.server)
        put("eventAt", "2026-12-02T20:15:00Z")
    }

    private fun body(request: RecordedRequest): JsonObject =
        ApiClient.json.parseToJsonElement(request.body?.utf8().orEmpty().ifEmpty { "{}" }).jsonObject

    private var added = 100

    private fun add(request: RecordedRequest): MockResponse {
        val b = body(request)
        val id = b["id"]?.jsonPrimitive?.content ?: return error(422, "validation_failed")
        val status = b["status"]?.jsonPrimitive?.content ?: return error(422, "validation_failed")
        val t = try {
            catalogTitle(id)
        } catch (_: TmdbDown) {
            return error(502, "tmdb_unavailable")
        } ?: return error(404, "movie_not_found")
        val statuses = if (t.type == "series") listOf("planning", "watching", "paused", "completed", "dropped") else listOf("planning", "watching", "completed", "dropped")
        if (status !in statuses) return error(422, "validation_failed")
        val existing = entryOf(id)
        if (existing == null) movies += Movie(id, t.title, t.year, status, addedOrder = ++added)
        return json(if (existing == null) 201 else 200, summaryJson(t))
    }

    private fun patch(id: String, request: RecordedRequest): MockResponse {
        val m = entryOf(id) ?: return error(404, "not_in_list")
        val b = body(request)
        if (b.isEmpty()) return error(422, "validation_failed")
        val status = b["status"]?.jsonPrimitive?.content ?: m.status
        val rating = if ("rating" in b) b["rating"]?.jsonPrimitive?.doubleOrNull else if (status == "planning") null else m.rating
        if (status == "planning" && rating != null) return error(422, "validation_failed")
        val changed = m.copy(status = status, rating = rating)
        movies[movies.indexOf(m)] = changed
        return json(200, entryJson(changed))
    }

    private fun remove(id: String): MockResponse {
        val m = entryOf(id) ?: return error(404, "not_in_list")
        // The movie stays in the catalog.
        if (catalog.none { it.id == id }) catalog += Title(m.id, m.title, m.year)
        movies.remove(m)
        return json(200, entryJson(m))
    }

    private fun restore(id: String, request: RecordedRequest): MockResponse {
        if (entryOf(id) != null) return error(409, "already_in_list")
        val t = catalog.firstOrNull { it.id == id } ?: return error(404, "not_in_list")
        val b = body(request)
        val m = Movie(id, t.title, t.year, b["status"]!!.jsonPrimitive.content, b["rating"]?.jsonPrimitive?.doubleOrNull, addedOrder = ++added)
        movies += m
        return json(201, entryJson(m))
    }

    private fun apply(request: RecordedRequest): MockResponse {
        val b = body(request)
        fun refs(key: String) = b[key]?.jsonArray.orEmpty().map { it.jsonObject["id"]!!.jsonPrimitive.long to it.jsonObject["version"]!!.jsonPrimitive.int }
        val skipped = mutableListOf<JsonObject>()
        var declined = 0
        var addedCount = 0
        var changed = 0
        var rated = 0
        for ((id, version) in refs("accept")) {
            val s = suggestions.firstOrNull { it.id == id }
            if (s == null || s.version != version) {
                skipped += buildJsonObject { put("id", id); put("reason", "changed") }
                continue
            }
            val m = entryOf(s.titleId)
            if (s.kind == "rating") {
                if (m == null || m.status == "planning") {
                    skipped += buildJsonObject { put("id", id); put("reason", "not_allowed") }
                    continue
                }
                movies[movies.indexOf(m)] = m.copy(rating = s.rating)
                rated++
            } else if (m == null) {
                val t = catalog.first { it.id == s.titleId }
                movies += Movie(t.id, t.title, t.year, s.status!!, addedOrder = ++added)
                addedCount++
            } else {
                movies[movies.indexOf(m)] = m.copy(status = s.status!!)
                changed++
            }
            suggestions.remove(s)
        }
        for ((id, version) in refs("decline")) {
            val s = suggestions.firstOrNull { it.id == id && it.version == version }
            if (s == null) {
                skipped += buildJsonObject { put("id", id); put("reason", "changed") }
                continue
            }
            suggestions.remove(s)
            declined++
        }
        return json(200, buildJsonObject {
            put("added", addedCount)
            put("changed", changed)
            put("rated", rated)
            put("declined", declined)
            put("skipped", JsonArray(skipped))
        })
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
        /** What Plex says about a movie: on a server, rated, half played, watched twice. */
        fun plexDetails(): JsonObject = ApiClient.json.parseToJsonElement(
            """
            {
              "onServers": [{ "name": "Example Home", "kind": "plex", "url": "https://app.plex.tv/desktop/#!/server/abc/details?key=%2Flibrary%2Fmetadata%2F42" }],
              "serverRating": { "value": 8, "server": "Example Home", "ratedAt": "2026-03-02T21:40:00Z" },
              "serverProgress": { "percent": 42, "position": 4260, "duration": 10140, "server": "Example Home", "at": "2026-12-05T22:10:00Z", "season": null, "episode": null, "rewatch": false },
              "watches": {
                "count": 3, "lastAt": "2025-03-12T20:15:00Z", "lastServer": "Example Home",
                "plays": [
                  { "at": "2025-03-12T20:15:00Z", "server": "Example Home", "season": null, "episode": null },
                  { "at": "2023-01-04T19:00:00Z", "server": "Example Cabin", "season": null, "episode": null }
                ]
              }
            }
            """,
        ).jsonObject

        /** The parts of a movie page below Mine: ratings, cast and facts. */
        fun pageDetails(): JsonObject = ApiClient.json.parseToJsonElement(
            """
            {
              "ratings": {
                "imdb": { "value": 8.8, "votes": 2500000 },
                "rottenTomatoes": { "critics": { "value": 87, "votes": 350 }, "audience": null },
                "metacritic": null,
                "urls": { "rottenTomatoes": null, "metacritic": null }
              },
              "cast": [{ "person": { "id": "p1", "name": "Example Actor", "profilePath": null }, "character": "Example Character" }],
              "makers": [{ "person": { "id": "p2", "name": "Example Director", "profilePath": null }, "jobs": ["Director"] }],
              "release": { "country": "US", "date": "2016-11-11", "certification": "PG-13" },
              "originalLanguage": "en",
              "companies": ["Example Pictures"],
              "budget": 47000000,
              "revenue": null
            }
            """,
        ).jsonObject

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
