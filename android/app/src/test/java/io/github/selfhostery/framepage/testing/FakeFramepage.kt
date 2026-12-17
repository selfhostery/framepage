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
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

/** A password made when the test runs: tests carry no password literals. */
fun newPassword(): String = "Pw-" + UUID.randomUUID().toString() + "!aA1"

/**
 * A fake Framepage server for the app's tests: the endpoints of part 1
 * (health, device sessions, logout, me, the movie list) with the answers
 * and error codes of api/openapi.yaml, on a MockWebServer.
 */
class FakeFramepage : Dispatcher() {
    data class Account(
        val id: Long,
        val email: String,
        val password: String,
        val name: String = "",
        val role: String = "user",
        var blocked: Boolean = false,
        /** The library types; a type that is not here is off: its library and suggestions are refused. */
        @Volatile var libraryTypes: List<String> = listOf("movie", "series"),
        @Volatile var libraryTypesChosen: Boolean = true,
        /** The administrator's view (`preferences.adminView`); always false in the answers for a user. */
        @Volatile var adminView: Boolean = true,
        /** How many titles the administrator's list of users says are in the library. */
        val titles: Int = 0,
    )

    data class Movie(
        val id: String,
        val title: String,
        val year: Int?,
        val status: String,
        val rating: Double? = null,
        val categories: List<String> = listOf("live_action"),
        val onServer: Boolean = false,
        val addedOrder: Int = 0,
        /** "movie" or "series": the library holds both, as the real one does. */
        val type: String = "movie",
        /** The order of the user's last action with it (`sort=activity`): the highest first. */
        val activity: Int = 0,
        /** The movie's play in progress on a media server (`serverProgress`). */
        val serverProgress: JsonObject? = null,
    )

    /** An episode of a fake series; [airDate] in the past has aired. */
    data class FakeEpisode(val season: Int, val number: Int, val name: String? = null, val airDate: String? = "2020-01-01")

    /** What the catalog knows of a series beyond its title: its TMDB status and its episodes. */
    data class FakeSeries(val id: String, val status: String = "Ended", val episodes: List<FakeEpisode>)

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
        /** The title's library on [server] (`Movies` or `TV Shows` on Example Home). */
        val library: String = "Movies",
        val eventAt: String = "2026-12-02T20:15:00Z",
    )

    /** A notification of the bell: `import_ready`, `plex_signin` or `server_down` (or a kind of a newer server). */
    data class FakeNotification(
        val id: Long,
        val kind: String,
        val server: String? = null,
        val account: String? = null,
        val accountId: Long? = null,
        val titles: Int? = null,
    )

    val server = MockWebServer()
    val accounts = CopyOnWriteArrayList<Account>()
    private val sessions = java.util.concurrent.ConcurrentHashMap<String, String>()

    /** The signed-in user's list of movies. */
    val movies = CopyOnWriteArrayList<Movie>()

    /** The shared catalog, and what only TMDB knows (imported on the first open or add). */
    val catalog = CopyOnWriteArrayList<Title>()
    val tmdb = CopyOnWriteArrayList<Title>()

    /** A book's author: opens the person page [id]. */
    data class FakeAuthor(val id: String, val name: String)

    /** The books only Open Library knows (type `book`; imported on the first open or add), and the authors of every book by its id. */
    val openLibrary = CopyOnWriteArrayList<Title>()
    val bookAuthors = java.util.concurrent.ConcurrentHashMap<String, List<FakeAuthor>>()

    /** Open Library's search fails with this error code (`openlibrary_rate_limited`, `openlibrary_unavailable`) while set. */
    @Volatile var openLibraryError: String? = null

    /** A manga's maker: opens the person page [id]; [job] is `Story`, `Art` or `Story & Art`. */
    data class FakeMaker(val id: String, val name: String, val job: String = "Story & Art")

    /** The manga only AniList knows (type `manga`; imported on the first open or add), and the makers of every manga by its id. */
    val anilist = CopyOnWriteArrayList<Title>()
    val mangaMakers = java.util.concurrent.ConcurrentHashMap<String, List<FakeMaker>>()

    /** AniList's search fails with this error code (`anilist_rate_limited`, `anilist_unavailable`) while set. */
    @Volatile var anilistError: String? = null

    /** A manga's page (`GET /api/manga/{id}`) fails with this error code (`manga_not_found`, `anilist_rate_limited`, `anilist_unavailable`) while set. */
    @Volatile var mangaError: String? = null

    /** The late searches asked so far (`GET /api/search/books`, `/api/search/manga`), by their phrase, to check they are asked once. */
    val lateSearches = CopyOnWriteArrayList<String>()

    /** A book's page (`GET /api/books/{id}`) fails with this error code (`book_not_found`, `openlibrary_rate_limited`, `openlibrary_unavailable`) while set. */
    @Volatile var bookError: String? = null

    /** False: the server has no TMDB key (`available: false`). */
    @Volatile var tmdbKey = true

    /** TMDB doesn't answer: its search and the imports fail with `tmdb_unavailable`. */
    @Volatile var tmdbDown = false

    /** How long an import from TMDB takes. */
    @Volatile var importMillis = 0L

    /** More fields of a movie's answer by its id (Plex's data, ratings, cast, facts). */
    val details = java.util.concurrent.ConcurrentHashMap<String, JsonObject>()
    val suggestions = CopyOnWriteArrayList<FakeSuggestion>()

    /** The series of the catalog (and of TMDB) by id: their status and episodes. */
    val seriesData = java.util.concurrent.ConcurrentHashMap<String, FakeSeries>()

    /** The user's watched episodes: "id/season/episode". */
    val watchedEpisodes: MutableSet<String> = java.util.concurrent.ConcurrentHashMap.newKeySet()

    /** Marks fail with this status (and `internal`) while set. */
    @Volatile var marksFailWith: Int? = null

    /** Marks are answered this much later. */
    @Volatile var marksDelayMs = 0L
    var hasServers = false

    /** A Plex account is connected (`GET /api/me/media`), with Example Home (id 3: Movies "1", TV Shows "2"). */
    @Volatile var plexLinked = false

    /** The bell's notifications besides the suggestions. */
    val notifications = CopyOnWriteArrayList<FakeNotification>()

    /** The bell (`GET /api/me/notifications`) fails with this status while set. */
    @Volatile var bellFailsWith: Int? = null

    /** The sync screen's list fails with this status while set. */
    @Volatile var suggestionsFailWith: Int? = null

    /** Answers to suggestions fail with this status while set. */
    @Volatile var applyFailsWith: Int? = null

    /** The first connection's suggestions wait (`first`), or the account is still read (`reading`). */
    @Volatile var suggestionsFirst = false
    @Volatile var suggestionsReading = false

    /** The size of a page of the sync screen's list. */
    @Volatile var suggestionsPageSize = 200

    /** The moment the sync screen's list is read as of. */
    val asOf = "2026-12-11T10:00:00.000Z"

    /** The administrator's endpoints fail with this status (and `internal`) while set. */
    @Volatile var adminFailsWith: Int? = null

    /** A person of the shared catalog, for the administrator's list. */
    data class FakePerson(val id: String, val name: String, val knownFor: String? = "Acting", val movies: Int = 1, val pageLoaded: Boolean = false, val books: Int = 0, val manga: Int = 0)

    /** The people of the catalog (the administrator's list), the newest last. */
    val people = CopyOnWriteArrayList<FakePerson>()

    /** A movie of a person's filmography: [job] is the group (`Actor` or a crew job). */
    data class FakeCredit(
        val movieId: String,
        val title: String,
        val year: Int?,
        val job: String = "Actor",
        val character: String? = null,
        val jobs: List<String> = emptyList(),
        /** "movie" or "series"; a series has its [episodes] and, when the catalog has it, its [seasons]. */
        val type: String = "movie",
        val episodes: Int? = null,
        val seasons: Int? = null,
    )

    /** A person's page; the filmography's groups come in the order of their first credit. */
    data class FakePersonPage(
        val id: String,
        val name: String,
        val credits: List<FakeCredit> = emptyList(),
        val knownFor: String? = "Acting",
        val originalName: String? = null,
        val birthday: String? = null,
        val deathday: String? = null,
        val placeOfBirth: String? = null,
        val biography: String? = null,
        val imdbId: String? = null,
        /** An author's books (ids of the catalog or of Open Library), shown as the Books group. */
        val bookIds: List<String> = emptyList(),
        val openLibraryUrl: String? = null,
        /** A mangaka's manga: the id (of the catalog or of AniList) and the person's role on it. */
        val manga: List<Pair<String, String>> = emptyList(),
        val anilistUrl: String? = null,
        /** False: an author TMDB doesn't know (`tmdbId` null). */
        val onTmdb: Boolean = true,
    )

    /** The people whose details the catalog has, and those only TMDB has yet (imported on the first open). */
    val personPages = java.util.concurrent.ConcurrentHashMap<String, FakePersonPage>()
    val tmdbPersonPages = java.util.concurrent.ConcurrentHashMap<String, FakePersonPage>()

    /** The whole cast and crew (`Credits`) of a movie or a series by its id; none when missing. */
    val credits = java.util.concurrent.ConcurrentHashMap<String, JsonObject>()

    /** More fields of a season's answer (`cast`, `makers`, counts) by "series/season", and its full list (`credits`). */
    val seasonDetails = java.util.concurrent.ConcurrentHashMap<String, JsonObject>()
    val seasonCredits = java.util.concurrent.ConcurrentHashMap<String, JsonObject>()

    /** An episode's people (`EpisodeCredits`) by "series/season/episode"; none when missing. */
    val episodeCredits = java.util.concurrent.ConcurrentHashMap<String, JsonObject>()

    /** The full cast and crew fail with this status (and `internal`) while set. */
    @Volatile var creditsFailWith: Int? = null

    /** The categories set by hand, and the automatic ones other than live action, by title id. */
    val titleCategories = java.util.concurrent.ConcurrentHashMap<String, List<String>>()
    val autoCategories = java.util.concurrent.ConcurrentHashMap<String, List<String>>()
    val manualCategories: MutableSet<String> = java.util.concurrent.ConcurrentHashMap.newKeySet()

    /** The catalog refresh: the key, a round running, its runs asked for, the titles refreshed by hand, the failed ones. */
    @Volatile var refreshKeySet = true

    /** Server settings: registration, the failed sign-ins before a lock, the TMDB and MDBList keys (described, never kept). */
    @Volatile var registrationOpen = false
    @Volatile var maxLoginAttempts = 5

    /** A service key as the server describes it; [last4] null: none set. */
    class ServiceKey(@Volatile var last4: String? = null, @Volatile var format: String? = null)

    val tmdbSettingsKey = ServiceKey()
    val mdblistSettingsKey = ServiceKey()

    /** What the service answers to the next key checked: null (it works), `rejected`, `invalid`, or an error code (`tmdb_unavailable`…). */
    @Volatile var keyCheck: String? = null
    @Volatile var refreshRunning = false
    @Volatile var refreshRuns = 0
    @Volatile var refreshStoppedBy: String? = null
    val refreshedTitles = CopyOnWriteArrayList<String>()
    val refreshErrors = java.util.concurrent.ConcurrentHashMap<String, String>()

    /** The last password reset token made for an account, by its id. */
    val resetTokens = java.util.concurrent.ConcurrentHashMap<Long, String>()

    /** `PATCH /api/me` fails with this status (and `internal`) while set. */
    @Volatile var meFailsWith: Int? = null

    /** `PATCH /api/me` is answered this much later. */
    @Volatile var meDelayMs = 0L

    /** While set, a change of a library entry (`PATCH /api/library/{id}`) is answered only once it is counted down (10 s at most). */
    @Volatile var libraryChangesHeld: CountDownLatch? = null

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

    fun addAccount(email: String, role: String = "user", name: String = "", titles: Int = 0): Account =
        Account((accounts.maxOfOrNull { it.id } ?: 0L) + 1L, email, newPassword(), name, role, titles = titles).also { accounts += it }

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
            path == "/api/me" && request.method == "PATCH" -> withAccount(request) { updateMe(it, request) }
            path == "/api/me" -> withAccount(request) { json(200, accountJson(it)) }
            path == "/api/me/notifications" -> withAccount(request) { bell(it) }
            path == "/api/me/media/suggestions" -> withAccount(request) { suggestionsPage(it, request) }
            path == "/api/me/media" -> withAccount(request) {
                json(200, buildJsonObject {
                    put("accounts", JsonArray(if (plexLinked) listOf(mediaServerAccountJson()) else emptyList()))
                    put("syncing", false)
                    put("unmatched", 0)
                })
            }
            path == "/api/library" && request.method == "POST" -> withAccount(request) { add(it, request) }
            path == "/api/library" -> withAccount(request) { list(it, request) }
            path == "/api/search/sections" -> withAccount(request) { searchSections(request) }
            path == "/api/search/books" -> withAccount(request) { searchBooks(request) }
            path == "/api/search/manga" -> withAccount(request) { searchManga(request) }
            path.startsWith("/api/manga/") -> withAccount(request) { mangaPage(path.removePrefix("/api/manga/")) }
            path.startsWith("/api/books/") -> withAccount(request) { book(path.removePrefix("/api/books/")) }
            path.startsWith("/api/movies/") && path.endsWith("/credits") ->
                withAccount(request) { fullCredits(path.removePrefix("/api/movies/").removeSuffix("/credits"), "movie") }
            path.startsWith("/api/series/") && path.endsWith("/credits") && path.removePrefix("/api/series/").count { it == '/' } == 1 ->
                withAccount(request) { fullCredits(path.removePrefix("/api/series/").removeSuffix("/credits"), "series") }
            path.startsWith("/api/people/") -> withAccount(request) { person(path.removePrefix("/api/people/")) }
            path.startsWith("/api/movies/") -> withAccount(request) { movie(path.removePrefix("/api/movies/")) }
            path.startsWith("/api/series/") -> withAccount(request) { seriesRoute(path.removePrefix("/api/series/").split("/"), request) }
            path == "/api/me/media/suggestions/apply" && request.method == "POST" -> withAccount(request) { a ->
                applyFailsWith?.let { error(it, "internal") } ?: apply(a, request)
            }
            path.startsWith("/api/library/") && path.endsWith("/restore") && request.method == "POST" ->
                withAccount(request) { restore(path.removePrefix("/api/library/").removeSuffix("/restore"), request) }
            path.startsWith("/api/library/") && request.method == "PATCH" -> {
                libraryChangesHeld?.await(10, TimeUnit.SECONDS)
                withAccount(request) { patch(path.removePrefix("/api/library/"), request) }
            }
            path.startsWith("/api/library/") && request.method == "DELETE" -> withAccount(request) { remove(path.removePrefix("/api/library/")) }
            path == "/api/registration" && request.method == "GET" -> json(200, buildJsonObject { put("open", registrationOpen) })
            path.startsWith("/api/admin/") -> withAccount(request) { a ->
                // The role, never the view: the server answers an administrator whatever the app shows.
                if (a.role != "admin") error(403, "forbidden") else adminFailsWith?.let { error(it, "internal") } ?: admin(a, request)
            }
            else -> error(404, "not_found")
        }
    }

    /** The whole cast and crew of a title of the catalog (never imported here): [credits], or none. */
    private fun fullCredits(id: String, type: String): MockResponse {
        val known = catalog.any { it.id == id && it.type == type } || movies.any { it.id == id && it.type == type }
        if (!known) return error(404, if (type == "series") "series_not_found" else "movie_not_found")
        if (creditsFailWith != null) return error(creditsFailWith!!, "internal")
        return json(200, credits[id] ?: buildJsonObject { put("cast", JsonArray(emptyList())); put("departments", JsonArray(emptyList())) })
    }

    /** A person's page; one only TMDB has the details of is imported first (it waits [importMillis], fails while [tmdbDown]). */
    private fun person(id: String): MockResponse {
        val p = personPages[id] ?: tmdbPersonPages[id]?.let { p ->
            if (tmdbDown) return error(502, "tmdb_unavailable")
            if (importMillis > 0) Thread.sleep(importMillis)
            tmdbPersonPages.remove(id)
            personPages[id] = p
            p
        } ?: return error(404, "person_not_found")
        val groups = p.credits.groupBy { it.job }
        val inLibrary = p.credits.map { it.movieId }.distinct().mapNotNull { entryOf(it) }
        val bookEntries = p.bookIds.mapNotNull { entryOf(it) }
        val books = p.bookIds.mapNotNull { titleOf(it) }.sortedByDescending { it.year ?: Int.MIN_VALUE }
        val mangaEntries = p.manga.mapNotNull { entryOf(it.first) }
        return json(200, buildJsonObject {
            put("id", p.id)
            put("name", p.name)
            put("originalName", p.originalName)
            put("knownFor", p.knownFor)
            put("profilePath", JsonNull)
            put("birthday", p.birthday)
            put("deathday", p.deathday)
            put("placeOfBirth", p.placeOfBirth)
            put("biography", p.biography)
            put("tmdbId", if (p.onTmdb) JsonPrimitive(525) else JsonNull)
            put("imdbId", p.imdbId)
            put("openLibraryUrl", p.openLibraryUrl)
            put("books", JsonArray(books.map { summaryJson(it) }))
            put("anilistUrl", p.anilistUrl)
            put("manga", JsonArray(p.manga.mapNotNull { (id, role) -> titleOf(id)?.let { t -> JsonObject(summaryJson(t) + ("role" to JsonPrimitive(role))) } }))
            put("inLibrary", buildJsonObject {
                put("total", inLibrary.size + bookEntries.size + mangaEntries.size)
                put("completed", inLibrary.count { it.status == "completed" } + bookEntries.count { it.status == "completed" } + mangaEntries.count { it.status == "completed" })
                put("manga", buildJsonObject { put("total", mangaEntries.size); put("completed", mangaEntries.count { it.status == "completed" }) })
                put("moviesAndSeries", buildJsonObject { put("total", inLibrary.size); put("completed", inLibrary.count { it.status == "completed" }) })
                put("books", buildJsonObject { put("total", bookEntries.size); put("completed", bookEntries.count { it.status == "completed" }) })
            })
            put("filmography", JsonArray(groups.map { (job, items) ->
                buildJsonObject {
                    put("job", job)
                    put("department", if (job == "Actor") "Acting" else "Directing")
                    put("items", JsonArray(items.map { c ->
                        buildJsonObject {
                            put("title", buildJsonObject {
                                put("id", c.movieId)
                                put("type", c.type)
                                put("title", c.title)
                                put("originalTitle", c.title)
                                put("year", c.year)
                                put("posterPath", "")
                                put("entry", entryOf(c.movieId)?.let(::entryJson) ?: JsonNull)
                            })
                            put("episodes", c.episodes)
                            put("seasons", c.seasons)
                            put("character", if (job == "Actor") c.character else null)
                            put("jobs", JsonArray(if (job == "Actor") emptyList() else c.jobs.ifEmpty { listOf(job) }.map { JsonPrimitive(it) }))
                        }
                    }))
                }
            }))
        })
    }

    /** The administrator's endpoints: the accounts and the catalog's totals. */
    private fun admin(me: Account, request: RecordedRequest): MockResponse {
        val path = request.url.encodedPath
        val q = request.url.queryParameter("q").orEmpty().trim().lowercase()
        val offset = request.url.queryParameter("offset")?.toIntOrNull() ?: 0
        val limit = request.url.queryParameter("limit")?.toIntOrNull() ?: 50
        if (path == "/api/admin/catalog" && request.method == "GET") {
            val type = request.url.queryParameter("type") ?: "movie"
            val category = request.url.queryParameter("category") ?: "all"
            // The newest first: the last added to the fake's catalog.
            val matching = withList().filter { it.type == type && (q.isEmpty() || q in it.title.lowercase()) && (category == "all" || category in categoriesOf(it.id)) }.reversed()
            return json(200, buildJsonObject {
                put("total", matching.size)
                put("items", JsonArray(matching.drop(offset).take(limit).map { catalogRowJson(it) }))
            })
        }
        if (path == "/api/admin/people" && request.method == "GET") {
            val matching = people.filter { q.isEmpty() || q in it.name.lowercase() }.reversed()
            return json(200, buildJsonObject {
                put("total", matching.size)
                put("pagesLoaded", people.count { it.pageLoaded })
                put("people", JsonArray(matching.drop(offset).take(limit).map { personJson(it) }))
            })
        }
        if (path == "/api/admin/registration" && request.method == "PUT") {
            registrationOpen = body(request)["open"]?.jsonPrimitive?.content?.toBooleanStrictOrNull() ?: return validation("open", "required")
            return json(200, buildJsonObject { put("open", registrationOpen) })
        }
        if (path == "/api/admin/security") {
            if (request.method == "PUT") {
                val n = body(request)["maxLoginAttempts"]?.jsonPrimitive?.content?.toIntOrNull() ?: return validation("maxLoginAttempts", "required")
                if (n !in 3..20) return validation("maxLoginAttempts", "invalid")
                maxLoginAttempts = n
            }
            return json(200, buildJsonObject { put("maxLoginAttempts", maxLoginAttempts) })
        }
        if (path == "/api/admin/tmdb" || path == "/api/admin/mdblist") {
            val k = if (path == "/api/admin/tmdb") tmdbSettingsKey else mdblistSettingsKey
            when (request.method) {
                "PUT" -> {
                    val key = body(request)["key"]?.jsonPrimitive?.content?.trim().orEmpty()
                    if (key.isEmpty()) return validation("key", "required")
                    when (val c = keyCheck) {
                        null -> Unit
                        "rejected", "invalid" -> return validation("key", c)
                        else -> return error(if (c.endsWith("rate_limited")) 429 else 502, c)
                    }
                    k.last4 = key.takeLast(4)
                    k.format = if (path == "/api/admin/tmdb") (if (key.length > 40) "token" else "api_key") else null
                }
                "DELETE" -> {
                    k.last4 = null
                    k.format = null
                    return MockResponse.Builder().code(204).build()
                }
            }
            return json(200, buildJsonObject {
                put("configured", k.last4 != null)
                put("format", k.format)
                put("last4", k.last4)
                put("checkedAt", if (k.last4 != null) "2026-11-29T14:20:07Z" else null)
            })
        }
        if (path == "/api/admin/refresh" && request.method == "GET") return json(200, refreshStatusJson())
        if (path == "/api/admin/refresh/run" && request.method == "POST") {
            refreshRuns++
            val answer = refreshStatusJson()
            // Books are refreshed without a TMDB key, so a round starts all the same.
            refreshRunning = true
            return json(202, answer)
        }
        if (path.startsWith("/api/admin/catalog/")) {
            val parts = path.removePrefix("/api/admin/catalog/").split("/")
            val t = withList().firstOrNull { it.id == parts[0] } ?: return error(404, "title_not_found")
            return when {
                parts.getOrNull(1) == "refresh" && request.method == "POST" -> {
                    if (!refreshKeySet && t.type != "book" && t.type != "manga") return error(409, "tmdb_key_missing")
                    refreshedTitles += t.id
                    json(200, catalogRowJson(t, refreshedAt = "2026-12-12T09:00:00Z"))
                }
                parts.getOrNull(1) == "categories" && request.method == "PUT" -> {
                    val wanted = body(request)["categories"]?.jsonArray?.map { it.jsonPrimitive.content } ?: return validation("categories", "required")
                    val known = categoryKinds(t.type)
                    if (wanted.isEmpty() || wanted.any { it !in known }) return validation("categories", "invalid")
                    titleCategories[t.id] = known.filter { it in wanted }
                    manualCategories += t.id
                    json(200, categoriesJson(t.id))
                }
                parts.getOrNull(1) == "categories" && request.method == "DELETE" -> {
                    titleCategories.remove(t.id)
                    manualCategories -= t.id
                    json(200, categoriesJson(t.id))
                }
                else -> error(404, "not_found")
            }
        }
        if (path == "/api/admin/accounts" && request.method == "GET") {
            val q = request.url.queryParameter("q").orEmpty().lowercase()
            val offset = request.url.queryParameter("offset")?.toIntOrNull() ?: 0
            val limit = request.url.queryParameter("limit")?.toIntOrNull() ?: 50
            if (offset < 0 || limit !in 1..100) return validation("limit", "invalid")
            val matching = accounts.filter { q.isEmpty() || q in it.email || q in it.name.lowercase() }.sortedByDescending { it.id }
            return json(200, buildJsonObject {
                put("total", matching.size)
                put("accounts", JsonArray(matching.drop(offset).take(limit).map { adminAccountJson(it) }))
            })
        }
        val parts = path.removePrefix("/api/admin/accounts/").split("/")
        val target = parts[0].toLongOrNull()?.let { id -> accounts.firstOrNull { it.id == id } } ?: return error(404, "account_not_found")
        return when {
            parts.size == 1 && request.method == "DELETE" -> when {
                target.id == me.id -> error(422, "cannot_delete_self")
                target.role == "admin" && accounts.count { it.role == "admin" } == 1 -> error(422, "last_admin")
                else -> {
                    accounts.remove(target)
                    MockResponse.Builder().code(204).build()
                }
            }
            parts.getOrNull(1) == "block" && request.method == "POST" -> {
                if (target.role == "admin") return error(403, "cannot_block_admin")
                target.blocked = true
                sessions.values.removeAll { it == target.email }
                MockResponse.Builder().code(204).build()
            }
            parts.getOrNull(1) == "unblock" && request.method == "POST" -> {
                target.blocked = false
                MockResponse.Builder().code(204).build()
            }
            parts.getOrNull(1) == "password-reset" && request.method == "POST" -> {
                val token = UUID.randomUUID().toString()
                resetTokens[target.id] = token
                json(201, buildJsonObject { put("token", token); put("expiresAt", "2026-12-13T10:00:00Z") })
            }
            else -> error(404, "not_found")
        }
    }

    /** A title's categories: those set by hand, else the automatic ones (live action). */
    fun categoriesOf(id: String): List<String> =
        titleCategories[id] ?: autoCategories[id]
            ?: listOf(categoryKinds((catalog + movies.map { Title(it.id, it.title, it.year, it.type) }).firstOrNull { it.id == id }?.type ?: "movie").first())

    /** The categories of a type, in the server's order. */
    private fun categoryKinds(type: String) = when (type) {
        "book" -> BOOK_CATEGORIES
        "manga" -> MANGA_CATEGORIES
        else -> listOf("live_action", "animation", "anime", "documentary")
    }

    private fun categoriesJson(id: String) = buildJsonObject {
        put("categories", JsonArray(categoriesOf(id).map { JsonPrimitive(it) }))
        put("categoriesManual", id in manualCategories)
    }

    private fun catalogRowJson(t: Title, refreshedAt: String = "2026-12-01T10:00:00Z") = buildJsonObject {
        put("id", t.id)
        if (t.type != "book" && t.type != "manga") put("tmdbId", 100)
        put("title", t.title)
        put("originalTitle", t.originalTitle)
        put("year", t.year)
        put("posterPath", "")
        put("categories", JsonArray(categoriesOf(t.id).map { JsonPrimitive(it) }))
        put("addedAt", "2026-11-29T12:00:00Z")
        put("refreshedAt", refreshedAt)
        put("nextRefreshAt", "2099-01-01T12:00:00Z")
        val err = refreshErrors[t.id]
        put("refreshError", if (err != null) buildJsonObject { put("code", err); put("at", "2026-12-10T10:00:00Z") } else JsonNull)
        if (t.type == "series") {
            put("firstAirDate", t.year?.let { "$it-01-01" })
            put("lastAirDate", t.year?.let { "${it + 2}-01-01" })
            put("status", seriesData[t.id]?.status ?: "Ended")
            put("seasonCount", 2)
            put("episodeCount", 16)
        }
    }

    private fun personJson(p: FakePerson) = buildJsonObject {
        put("id", p.id)
        put("name", p.name)
        put("originalName", JsonNull)
        put("knownFor", p.knownFor)
        put("profilePath", JsonNull)
        put("movies", p.movies)
        put("books", p.books)
        put("manga", p.manga)
        put("pageLoaded", p.pageLoaded)
        put("addedAt", "2026-11-29T12:00:00Z")
    }

    private fun refreshStatusJson() = buildJsonObject {
        put("keySet", refreshKeySet)
        put("running", refreshRunning)
        put("dueNow", 12)
        put("dueIn24Hours", 140)
        put("dueIn7Days", 820)
        put("failed", refreshErrors.size)
        put("lastRound", buildJsonObject {
            put("startedAt", "2026-12-07T14:05:00Z")
            put("finishedAt", "2026-12-07T14:07:00Z")
            put("refreshed", 37)
            put("failed", 1)
            put("stoppedBy", refreshStoppedBy)
        })
    }

    private fun adminAccountJson(a: Account) = buildJsonObject {
        put("id", a.id)
        put("email", a.email)
        put("displayName", a.name)
        put("role", a.role)
        put("createdAt", "2026-12-01T10:00:00.000Z")
        put("lastSignInAt", if (a.id == 1L) "2026-12-04T19:30:00.000Z" else null)
        put("titles", a.titles)
        put("blockedAt", if (a.blocked) "2026-12-05T10:00:00.000Z" else null)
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
        if (t.type == "book" || t.type == "manga") put("authors", JsonArray(authorsOf(t.id).map { JsonPrimitive(it) }))
        if (extra != null) put(extra.first, extra.second)
    }

    /** The names of a book's authors or a manga's makers. */
    private fun authorsOf(id: String): List<String> = bookAuthors[id].orEmpty().map { it.name } + mangaMakers[id].orEmpty().map { it.name }

    /** The catalog with the titles of the library (what is in a library is in the catalog). */
    private fun withList(): List<Title> =
        catalog + movies.filter { m -> catalog.none { it.id == m.id } }.map { Title(it.id, it.title, it.year, it.type) }

    /** Search finds every type, whatever the user's library holds (as the server does). */
    private fun matches(t: Title, q: String, type: String) =
        (type == "all" || t.type == type) && q.isNotBlank() && t.title.contains(q.trim(), ignoreCase = true)

    /** As the server ranks: the exact title, then one starting with the words, then one having them; the library's first. */
    private fun rank(label: String, q: String, inLibrary: Boolean): Int {
        val l = label.lowercase()
        val w = q.trim().lowercase()
        val match = when {
            l == w -> 0
            l.startsWith(w) -> 1
            else -> 2
        }
        return match * 2 + if (inLibrary) 0 else 1
    }

    private fun personHitJson(p: FakePerson) = buildJsonObject {
        put("type", "person")
        put("id", p.id)
        put("name", p.name)
        put("originalName", JsonNull)
        put("photoPath", "")
        put("knownFor", p.knownFor ?: "")
        put("onlyBooks", p.movies == 0 && p.books > 0 && p.manga == 0)
        put("onlyManga", p.movies == 0 && p.books == 0 && p.manga > 0)
        put("knownWorks", JsonArray(listOf(JsonPrimitive(p.name + "'s best"))))
    }

    /** How many results a section of All has (as the server). */
    private val sectionLimit = 4

    /**
     * `GET /api/search/sections`: the catalog with TMDB (unless it is down or has
     * no key), ranked; on All the best on top and a section per type, the one
     * with the best match first. Open Library's books come from [searchBooks].
     */
    private fun searchSections(request: RecordedRequest): MockResponse {
        val q = request.url.queryParameter("q").orEmpty()
        val type = request.url.queryParameter("type") ?: "all"
        if (type !in listOf("all", "movie", "series", "book", "manga", "person")) return error(422, "validation_failed")
        val tmdbState = when {
            type == "book" || type == "manga" -> null
            tmdbDown -> "failed"
            !tmdbKey -> "no_key"
            else -> "ok"
        }
        val titles = (withList() + if (tmdbState == "ok") tmdb else emptyList()).filter { matches(it, q, type) }.distinctBy { it.id }
        data class Hit(val key: Int, val type: String, val json: kotlinx.serialization.json.JsonObject)
        val hits = titles.map { Hit(rank(it.title, q, entryOf(it.id) != null), it.type, summaryJson(it)) } +
            if (type == "all" || type == "person") {
                people.filter { q.isNotBlank() && it.name.contains(q.trim(), ignoreCase = true) }.map { Hit(rank(it.name, q, false), "person", personHitJson(it)) }
            } else {
                emptyList()
            }
        val order = listOf("movie", "series", "book", "manga", "person")
        var sections = order.mapNotNull { t -> hits.filter { it.type == t }.sortedBy { it.key }.takeIf { it.isNotEmpty() }?.let { t to it } }
            .sortedBy { it.second.first().key / 2 }
        var top: Hit? = null
        if (type == "all" && sections.isNotEmpty()) {
            top = sections.minBy { it.second.first().key / 2 }.second.first()
            sections = sections.map { (t, hs) -> t to hs.filter { it !== top } }.filter { it.second.isNotEmpty() }
        }
        val limit = if (type == "all") sectionLimit else 20
        return json(200, buildJsonObject {
            put("top", top?.json ?: JsonNull)
            put("sections", JsonArray(sections.map { (t, hs) ->
                buildJsonObject {
                    put("type", t)
                    put("items", JsonArray(hs.take(limit).map { it.json }))
                    put("more", hs.size > limit)
                }
            }))
            put("tmdb", tmdbState?.let(::JsonPrimitive) ?: JsonNull)
        })
    }

    /** `GET /api/search/books`: the catalog's books with Open Library's (its own and the catalog's), with the user's entries. */
    private fun searchBooks(request: RecordedRequest): MockResponse {
        val q = request.url.queryParameter("q").orEmpty()
        val state = when (openLibraryError) {
            null -> "ok"
            "openlibrary_rate_limited" -> "busy"
            else -> "failed"
        }
        lateSearches += "books:$q"
        val found = (withList() + if (state == "ok") openLibrary else emptyList()).filter { matches(it, q, "book") }.distinctBy { it.id }
        return json(200, buildJsonObject {
            put("openLibrary", state)
            put("books", JsonArray(found.map { summaryJson(it) }))
            put("authors", JsonArray(emptyList()))
        })
    }

    /** `GET /api/search/manga`: the catalog's manga with AniList's (its own and the catalog's), the makers who match, with the user's entries. */
    private fun searchManga(request: RecordedRequest): MockResponse {
        val q = request.url.queryParameter("q").orEmpty()
        lateSearches += "manga:$q"
        val state = when (anilistError) {
            null -> "ok"
            "anilist_rate_limited" -> "busy"
            else -> "failed"
        }
        val found = (withList() + if (state == "ok") anilist else emptyList()).filter { matches(it, q, "manga") }.distinctBy { it.id }
        val makers = if (state == "ok") {
            people.filter { it.manga > 0 && q.isNotBlank() && it.name.contains(q.trim(), ignoreCase = true) }
        } else {
            emptyList()
        }
        return json(200, buildJsonObject {
            put("anilist", state)
            put("manga", JsonArray(found.map { summaryJson(it) }))
            put("people", JsonArray(makers.map { personHitJson(it) }))
        })
    }

    private fun statusOf(code: String) = when (code) {
        "book_not_found", "manga_not_found" -> 404
        "openlibrary_rate_limited", "anilist_rate_limited" -> 429
        else -> 502
    }

    /** A book of the catalog (or only on Open Library: imported on this first open); the page's answer. */
    private fun book(id: String): MockResponse {
        bookError?.let { return error(statusOf(it), it) }
        val t = catalogTitle(id)
        if (t == null || t.type != "book") return error(404, "book_not_found")
        val answer = buildJsonObject {
            summaryJson(t).forEach { (k, v) -> if (k != "authors") put(k, v) }
            put("openLibraryUrl", "https://openlibrary.org/works/OL${t.id}W")
            put("authors", JsonArray(bookAuthors[t.id].orEmpty().map { a ->
                buildJsonObject { put("id", a.id); put("name", a.name); put("profilePath", JsonNull) }
            }))
            put("overview", "A short example.")
            put("subjects", JsonArray(emptyList()))
            put("categories", JsonArray(categoriesOf(t.id).map { JsonPrimitive(it) }))
            put("categoriesManual", t.id in manualCategories)
            details[id]?.forEach { (k, v) -> put(k, v) }
        }
        return json(200, answer)
    }

    /** A manga of the catalog (or only on AniList: imported on this first open); the page's answer. */
    private fun mangaPage(id: String): MockResponse {
        mangaError?.let { return error(statusOf(it), it) }
        val t = catalogTitle(id)
        if (t == null || t.type != "manga") return error(404, "manga_not_found")
        val answer = buildJsonObject {
            summaryJson(t).forEach { (k, v) -> if (k != "authors" && k != "type") put(k, v) }
            put("anilistId", 30001)
            put("anilistUrl", "https://anilist.co/manga/30001")
            put("titleEnglish", t.title)
            put("titleRomaji", JsonNull)
            put("titleNative", JsonNull)
            put("creators", JsonArray(mangaMakers[t.id].orEmpty().map { m ->
                buildJsonObject {
                    put("person", buildJsonObject { put("id", m.id); put("name", m.name); put("profilePath", JsonNull) })
                    put("job", m.job)
                }
            }))
            put("format", "manga")
            put("publication", JsonNull)
            put("startDate", JsonNull)
            put("endYear", JsonNull)
            put("chapters", JsonNull)
            put("volumes", JsonNull)
            put("country", "JP")
            put("genres", JsonArray(emptyList()))
            put("tags", JsonArray(emptyList()))
            put("overview", "A short example.")
            put("categories", JsonArray(categoriesOf(t.id).map { JsonPrimitive(it) }))
            put("categoriesManual", t.id in manualCategories)
            details[id]?.forEach { (k, v) -> put(k, v) }
        }
        return json(200, answer)
    }

    /** A title of the catalog, the library, Open Library or AniList, by id (no import). */
    private fun titleOf(id: String): Title? =
        catalog.firstOrNull { it.id == id } ?: entryOf(id)?.let { Title(it.id, it.title, it.year, it.type) } ?: openLibrary.firstOrNull { it.id == id } ?: anilist.firstOrNull { it.id == id }

    /** A title of the catalog; one only TMDB knows is imported (as the real server does on first open or add). */
    private fun catalogTitle(id: String): Title? {
        catalog.firstOrNull { it.id == id }?.let { return it }
        // What is in the library is in the catalog.
        entryOf(id)?.let { m -> return Title(m.id, m.title, m.year, m.type).also { catalog += it } }
        openLibrary.firstOrNull { it.id == id }?.let { t ->
            if (importMillis > 0) Thread.sleep(importMillis)
            catalog += t
            openLibrary.remove(t)
            return t
        }
        anilist.firstOrNull { it.id == id }?.let { t ->
            if (importMillis > 0) Thread.sleep(importMillis)
            catalog += t
            anilist.remove(t)
            return t
        }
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
            put("categories", JsonArray(categoriesOf(t.id).map { JsonPrimitive(it) }))
            put("categoriesManual", t.id in manualCategories)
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
        if (s.kind == "library") {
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

    private fun add(a: Account, request: RecordedRequest): MockResponse {
        val b = body(request)
        val id = b["id"]?.jsonPrimitive?.content ?: return error(422, "validation_failed")
        val status = b["status"]?.jsonPrimitive?.content ?: return error(422, "validation_failed")
        val t = try {
            catalogTitle(id)
        } catch (_: TmdbDown) {
            return error(502, "tmdb_unavailable")
        } ?: return error(404, "movie_not_found")
        // The library of a type that is off is not changed.
        if (t.type !in a.libraryTypes) return validation("type", "not_allowed")
        val statuses = if (t.type != "movie") listOf("planning", "watching", "paused", "completed", "dropped") else listOf("planning", "watching", "completed", "dropped")
        if (status !in statuses) return error(422, "validation_failed")
        val existing = entryOf(id)
        if (existing == null) movies += Movie(id, t.title, t.year, status, categories = categoriesOf(id), addedOrder = ++added, type = t.type)
        return json(if (existing == null) 201 else 200, summaryJson(t))
    }

    private fun patch(id: String, request: RecordedRequest): MockResponse {
        val m = entryOf(id) ?: return error(404, "not_in_library")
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
        val m = entryOf(id) ?: return error(404, "not_in_library")
        // The movie stays in the catalog.
        if (catalog.none { it.id == id }) catalog += Title(m.id, m.title, m.year, m.type)
        movies.remove(m)
        return json(200, entryJson(m))
    }

    private fun restore(id: String, request: RecordedRequest): MockResponse {
        if (entryOf(id) != null) return error(409, "already_in_library")
        val t = catalog.firstOrNull { it.id == id } ?: return error(404, "not_in_library")
        val b = body(request)
        val m = Movie(id, t.title, t.year, b["status"]!!.jsonPrimitive.content, b["rating"]?.jsonPrimitive?.doubleOrNull, categories = categoriesOf(id), addedOrder = ++added, type = t.type)
        movies += m
        return json(201, entryJson(m))
    }

    private fun apply(account: Account, request: RecordedRequest): MockResponse {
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
                movies += Movie(t.id, t.title, t.year, s.status!!, addedOrder = ++added, type = t.type)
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
        // Decline all, or Sync on the first connection: the rest of what the screen showed (of the library types).
        if (b["declineRest"]?.jsonPrimitive?.content == "true") {
            if (b["asOf"] == null) return validation("asOf", "required")
            for (s in suggestions.filter { titleType(it) in account.libraryTypes }) {
                suggestions.remove(s)
                declined++
            }
            suggestionsFirst = false
        }
        return json(200, buildJsonObject {
            put("added", addedCount)
            put("changed", changed)
            put("rated", rated)
            put("declined", declined)
            put("skipped", JsonArray(skipped))
        })
    }

    private fun titleRef(id: String): Title? =
        catalog.firstOrNull { it.id == id } ?: entryOf(id)?.let { Title(it.id, it.title, it.year, it.type) }

    private fun titleType(s: FakeSuggestion): String = titleRef(s.titleId)?.type ?: "movie"

    private fun titleRefJson(t: Title) = buildJsonObject {
        put("id", t.id)
        put("type", t.type)
        put("title", t.title)
        put("year", t.year)
        put("posterPath", "")
    }

    private fun mediaServerAccountJson() = buildJsonObject {
        put("id", 1)
        put("kind", "plex")
        put("name", "example_user")
        put("servers", JsonArray(listOf(buildJsonObject {
            put("id", 3)
            put("kind", "plex")
            put("name", "Example Home")
            put("libraries", JsonArray(listOf(
                buildJsonObject { put("key", "1"); put("title", "Movies"); put("type", "movie") },
                buildJsonObject { put("key", "2"); put("title", "TV Shows"); put("type", "show") },
            )))
        })))
    }

    /** The bell: the titles with suggestions (of the library types) and the notifications, both counted. */
    private fun bell(a: Account): MockResponse {
        bellFailsWith?.let { return error(it, "internal") }
        val titles = if (suggestionsReading) emptyList() else suggestions.filter { titleType(it) in a.libraryTypes }.map { it.titleId }.distinct()
        return json(200, buildJsonObject {
            put("count", titles.size + notifications.size)
            put("suggestions", buildJsonObject {
                put("titles", titles.size)
                put("recent", JsonArray(titles.take(5).mapNotNull { titleRef(it)?.let(::titleRefJson) }))
            })
            put("notifications", JsonArray(notifications.map { n ->
                buildJsonObject {
                    put("id", n.id)
                    put("kind", n.kind)
                    put("createdAt", "2026-12-09T09:00:00.000Z")
                    put("server", n.server)
                    put("account", n.account)
                    put("accountId", n.accountId)
                    put("titles", n.titles)
                }
            }))
        })
    }

    /** The group of a suggestion on the sync screen. */
    private fun groupOf(s: FakeSuggestion): String = when {
        s.kind == "rating" -> "rating"
        entryOf(s.titleId) == null -> "add"
        else -> "status"
    }

    /** One page of the sync screen, with the filters of api/openapi.yaml. */
    private fun suggestionsPage(a: Account, request: RecordedRequest): MockResponse {
        suggestionsFailWith?.let { return error(it, "internal") }
        val u = request.url
        val type = u.queryParameter("type")
        if (type != null && type !in a.libraryTypes) return validation("type", "not_allowed")
        val server = u.queryParameter("server")?.toLong()
        val library = u.queryParameter("library")
        if (library != null && server == null) return validation("server", "required")
        val q = u.queryParameter("q").orEmpty().lowercase()
        val offset = u.queryParameter("offset")?.toInt() ?: 0
        val groups = listOf("add", "status", "episodes", "rating")
        val all = if (suggestionsReading) emptyList() else suggestions.filter { titleType(it) in a.libraryTypes }
        val matching = all.filter { s ->
            (type == null || titleType(s) == type) &&
                (server == null || (server == 3L && s.server == "Example Home")) &&
                (library == null || (library == "1" && s.library == "Movies") || (library == "2" && s.library == "TV Shows")) &&
                (q.isEmpty() || titleRef(s.titleId)?.title?.lowercase()?.contains(q) == true)
        }.sortedBy { groups.indexOf(groupOf(it)) }
        val page = matching.drop(offset).take(suggestionsPageSize)
        val next = offset + page.size
        return json(200, buildJsonObject {
            put("asOf", asOf)
            put("first", suggestionsFirst)
            put("reading", suggestionsReading)
            put("total", all.size)
            put("titles", all.map { it.titleId }.distinct().size)
            put("matching", matching.size)
            put("groups", buildJsonObject { for (g in groups) put(g, matching.count { groupOf(it) == g }) })
            put("items", JsonArray(page.map { s ->
                val m = entryOf(s.titleId)
                buildJsonObject {
                    suggestionJson(s).forEach { (k, v) -> put(k, v) }
                    put("eventAt", s.eventAt)
                    put("group", groupOf(s))
                    put("title", titleRef(s.titleId)?.let(::titleRefJson) ?: JsonNull)
                    put("current", buildJsonObject {
                        put("status", m?.status)
                        put("rating", m?.rating)
                    })
                    put("library", s.library)
                    put("removedAt", JsonNull)
                    put("progress", JsonNull)
                }
            }))
            if (next < matching.size) put("next", next) else put("next", JsonNull)
        })
    }

    private fun bearer(request: RecordedRequest): String? =
        request.headers["Authorization"]?.removePrefix("Bearer ")

    private fun withAccount(request: RecordedRequest, block: (Account) -> MockResponse): MockResponse {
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
            put("account", accountJson(account))
        }
        return json(201, answer)
    }

    private fun accountJson(a: Account): JsonObject = buildJsonObject {
        put("id", a.id)
        put("email", a.email)
        put("displayName", a.name)
        put("role", a.role)
        put("preferences", buildJsonObject { put("locale", null as String?); put("theme", "system"); put("adminView", a.role == "admin" && a.adminView) })
        put("libraryTypes", JsonArray(a.libraryTypes.map { JsonPrimitive(it) }))
        put("libraryTypesChosen", a.libraryTypesChosen)
    }

    /** `PATCH /api/me` with `libraryTypes` (at least one, of the known types) or `adminView` (administrators only). */
    private fun updateMe(a: Account, request: RecordedRequest): MockResponse {
        if (meDelayMs > 0) Thread.sleep(meDelayMs)
        meFailsWith?.let { return error(it, "internal") }
        val b = body(request)
        b["adminView"]?.let { v ->
            if (a.role != "admin") return validation("adminView", "not_allowed")
            a.adminView = v.jsonPrimitive.content.toBoolean()
            if (b["libraryTypes"] == null) return json(200, accountJson(a))
        }
        val types = b["libraryTypes"]?.jsonArray?.map { it.jsonPrimitive.content } ?: return validation("body", "required")
        if (types.isEmpty()) return validation("libraryTypes", "required")
        if (types.any { it !in LIBRARY_TYPES }) return validation("libraryTypes", "invalid")
        a.libraryTypes = LIBRARY_TYPES.filter { it in types }
        a.libraryTypesChosen = true
        return json(200, accountJson(a))
    }

    private fun list(a: Account, request: RecordedRequest): MockResponse {
        val url = request.url
        val type = url.queryParameter("type") ?: "movie"
        if (type !in a.libraryTypes) return validation("type", "not_allowed")
        val status = url.queryParameter("status") ?: "all"
        val category = url.queryParameter("category") ?: "all"
        val onServer = url.queryParameter("onServer") ?: "any"
        val sort = url.queryParameter("sort") ?: "added"
        val ofType = movies.filter { it.type == type }
        val byServer = ofType.filter { onServer == "any" || (onServer == "yes") == it.onServer }
        val byCategory = byServer.filter { category == "all" || category in it.categories }
        val shown = byCategory.filter { status == "all" || it.status == status }.let { l ->
            when (sort) {
                "title" -> l.sortedBy { it.title }
                "year" -> l.sortedByDescending { it.year ?: Int.MIN_VALUE }
                "rating" -> l.sortedByDescending { it.rating ?: -1.0 }
                "activity" -> l.sortedWith(compareByDescending<Movie> { it.activity }.thenByDescending { it.addedOrder })
                else -> l.sortedByDescending { it.addedOrder }
            }
        }
        val kinds = categoryKinds(type)
        val answer = buildJsonObject {
            put("items", JsonArray(shown.map { if (type == "series") seriesItemJson(it) else if (type == "book" || type == "manga") bookItemJson(it) else movieJson(it) }))
            put("total", ofType.size)
            put("hasServers", hasServers)
            put("counts", buildJsonObject {
                put("all", byCategory.size)
                for (s in listOf("planning", "watching", "paused", "completed", "dropped")) put(s, byCategory.count { it.status == s })
            })
            put("categoryCounts", buildJsonObject {
                put("all", byServer.size)
                for (k in kinds) put(k, byServer.count { k in it.categories })
            })
        }
        return json(200, answer)
    }

    private fun bookItemJson(m: Movie) = buildJsonObject {
        put("id", m.id)
        put("title", m.title)
        put("originalTitle", m.title)
        put("year", m.year)
        put("posterPath", "")
        put("entry", entryJson(m))
        put("categories", JsonArray(m.categories.map { JsonPrimitive(it) }))
        put("onServer", false)
        put("authors", JsonArray(authorsOf(m.id).map { JsonPrimitive(it) }))
    }

    // ---- Series ----

    private val today: String get() = java.time.LocalDate.now(java.time.ZoneOffset.UTC).toString()

    private fun aired(e: FakeEpisode) = e.airDate != null && e.airDate <= today

    private fun isWatched(id: String, e: FakeEpisode) = "$id/${e.season}/${e.number}" in watchedEpisodes

    /** Regular episodes only, as the real progress (Specials don't count). */
    private fun progressJson(id: String) = buildJsonObject {
        val regular = seriesData[id]?.episodes.orEmpty().filter { it.season > 0 }.sortedWith(compareBy({ it.season }, { it.number }))
        val aired = regular.filter(::aired)
        put("watched", regular.count { isWatched(id, it) })
        put("aired", aired.size)
        put("total", regular.size)
        val next = aired.firstOrNull { !isWatched(id, it) }
        put("upNext", if (next == null) JsonNull else buildJsonObject {
            put("season", next.season)
            put("episode", next.number)
            put("name", next.name)
            put("airDate", next.airDate)
            put("stillPath", JsonNull)
        })
    }

    private fun seriesItemJson(m: Movie) = buildJsonObject {
        movieJson(m).forEach { (k, v) -> put(k, v) }
        put("progress", progressJson(m.id))
    }

    private fun seriesRoute(parts: List<String>, request: RecordedRequest): MockResponse {
        val id = parts[0]
        val t = try {
            catalogTitle(id)
        } catch (_: TmdbDown) {
            return error(502, "tmdb_unavailable")
        }
        if (t == null || t.type != "series") return error(404, "series_not_found")
        val data = seriesData[id] ?: FakeSeries(id, episodes = emptyList()).also { seriesData[id] = it }
        val rest = parts.drop(1)
        if (request.method != "GET" && marksDelayMs > 0) Thread.sleep(marksDelayMs)
        if (request.method != "GET" && marksFailWith != null) return error(marksFailWith!!, "internal")
        return when {
            rest.isEmpty() && request.method == "GET" -> json(200, seriesJson(t, data))
            rest.size == 2 && rest[0] == "seasons" && request.method == "GET" -> season(t, data, rest[1].toInt())
            rest.size == 3 && rest[0] == "seasons" && rest[2] == "credits" && request.method == "GET" -> {
                if (data.episodes.none { it.season == rest[1].toInt() }) return error(404, "season_not_found")
                if (creditsFailWith != null) return error(creditsFailWith!!, "internal")
                json(200, seasonCredits["${t.id}/${rest[1]}"] ?: buildJsonObject { put("cast", JsonArray(emptyList())); put("departments", JsonArray(emptyList())) })
            }
            rest.size == 5 && rest[0] == "seasons" && rest[2] == "episodes" && rest[4] == "credits" && request.method == "GET" -> {
                if (data.episodes.none { it.season == rest[1].toInt() && it.number == rest[3].toInt() }) return error(404, "episode_not_found")
                if (creditsFailWith != null) return error(creditsFailWith!!, "internal")
                json(200, episodeCredits["${t.id}/${rest[1]}/${rest[3]}"] ?: buildJsonObject {
                    put("cast", JsonArray(emptyList())); put("guestStars", JsonArray(emptyList()))
                    put("makers", JsonArray(emptyList())); put("departments", JsonArray(emptyList()))
                })
            }
            rest.size == 5 && rest[0] == "seasons" && rest[2] == "episodes" && rest[4] == "watched" -> {
                val e = data.episodes.firstOrNull { it.season == rest[1].toInt() && it.number == rest[3].toInt() }
                    ?: return error(404, "episode_not_found")
                if (request.method == "PUT") mark(t, listOf(e)) else unmark(t, listOf(e))
            }
            rest.size == 3 && rest[0] == "seasons" && rest[2] == "watched" -> {
                val list = data.episodes.filter { it.season == rest[1].toInt() }
                if (list.isEmpty()) return error(404, "season_not_found")
                if (request.method == "PUT") mark(t, list) else unmark(t, list)
            }
            rest == listOf("watched-up-to") && request.method == "POST" -> {
                val b = body(request)
                val s = b["season"]!!.jsonPrimitive.int
                val n = b["episode"]!!.jsonPrimitive.int
                val target = data.episodes.firstOrNull { it.season == s && it.number == n } ?: return error(404, "episode_not_found")
                if (!aired(target)) return validation("episode", "not_allowed")
                mark(t, data.episodes.filter { it.season > 0 && (it.season < s || (it.season == s && it.number <= n)) })
            }
            else -> error(404, "not_found")
        }
    }

    private fun seriesJson(t: Title, data: FakeSeries) = buildJsonObject {
        summaryJson(t).forEach { (k, v) -> put(k, v) }
        put("tmdbId", 200)
        put("firstAirDate", t.year?.let { "$it-01-10" })
        put("lastAirDate", t.year?.let { "${it + 1}-03-21" })
        put("nextAirDate", JsonNull)
        put("status", data.status)
        put("kind", "Scripted")
        val seasons = data.episodes.groupBy { it.season }
        put("seasonCount", seasons.keys.count { it > 0 })
        put("episodeCount", data.episodes.count { it.season > 0 })
        put("episodeRuntime", 50)
        put("genres", JsonArray(listOf(JsonPrimitive("Drama"))))
        put("categories", JsonArray(categoriesOf(t.id).map { JsonPrimitive(it) }))
        put("categoriesManual", t.id in manualCategories)
        put("countries", JsonArray(listOf(JsonPrimitive("DE"))))
        put("originalLanguage", "de")
        put("networks", JsonArray(listOf(JsonPrimitive("Example Network"))))
        put("companies", JsonArray(emptyList()))
        put("ageRating", buildJsonObject { put("country", "US"); put("rating", "TV-MA") })
        put("overview", "A short example.")
        put("backdropPath", JsonNull)
        put("voteAverage", 8.4)
        put("voteCount", 2900)
        put("cast", JsonArray(emptyList()))
        put("makers", JsonArray(emptyList()))
        put("seasons", JsonArray(seasons.keys.sorted().map { n ->
            val eps = seasons.getValue(n)
            buildJsonObject {
                put("number", n)
                put("name", JsonNull)
                put("posterPath", JsonNull)
                put("airDate", eps.first().airDate)
                put("episodeCount", eps.size)
                put("voteAverage", JsonNull)
                put("watchedCount", eps.count { isWatched(t.id, it) })
            }
        }))
        put("progress", progressJson(t.id))
        put("onServers", JsonArray(emptyList()))
        put("serverRating", JsonNull)
        put("serverProgress", JsonNull)
        put("watches", buildJsonObject { put("count", 0); put("lastAt", JsonNull); put("lastServer", JsonNull); put("plays", JsonArray(emptyList())) })
        details[t.id]?.forEach { (k, v) -> put(k, v) }
        put("suggestions", JsonArray(suggestions.filter { it.titleId == t.id }.map(::suggestionJson)))
    }

    private fun season(t: Title, data: FakeSeries, n: Int): MockResponse {
        val eps = data.episodes.filter { it.season == n }.sortedBy { it.number }
        if (eps.isEmpty()) return error(404, "season_not_found")
        return json(200, buildJsonObject {
            put("series", buildJsonObject { put("id", t.id); put("title", t.title) })
            put("number", n)
            put("name", JsonNull)
            put("posterPath", JsonNull)
            put("airDate", eps.first().airDate)
            put("episodeCount", eps.size)
            put("voteAverage", JsonNull)
            put("watchedCount", eps.count { isWatched(t.id, it) })
            put("overview", JsonNull)
            put("cast", JsonArray(emptyList()))
            put("makers", JsonArray(emptyList()))
            put("castCount", 0)
            put("crewCount", 0)
            seasonDetails["${t.id}/$n"]?.forEach { (k, v) -> put(k, v) }
            put("episodes", JsonArray(eps.map { e ->
                buildJsonObject {
                    put("number", e.number)
                    put("name", e.name)
                    put("overview", "What happens in episode ${e.number}.")
                    put("airDate", e.airDate)
                    put("runtime", 50)
                    put("stillPath", JsonNull)
                    put("voteAverage", 7.8)
                    put("voteCount", 120)
                    put("kind", if (e.number == eps.last().number) "finale" else "standard")
                    put("watchedAt", if (isWatched(t.id, e)) "2026-12-02T20:15:00Z" else null)
                    put("serverProgress", JsonNull)
                }
            }))
        })
    }

    /** All regular episodes have aired and are watched. */
    private fun allDone(id: String): Boolean {
        val regular = seriesData[id]?.episodes.orEmpty().filter { it.season > 0 }
        return regular.isNotEmpty() && regular.all { aired(it) && isWatched(id, it) }
    }

    /** The real server's rules: a mark adds the series as Watching or moves it there; Watched is only offered. */
    private fun mark(t: Title, episodes: List<FakeEpisode>): MockResponse {
        val aired = episodes.filter(::aired)
        if (aired.isEmpty()) return validation("episode", "not_allowed")
        aired.forEach { watchedEpisodes += "${t.id}/${it.season}/${it.number}" }
        val m = entryOf(t.id)
        if (m == null) {
            movies += Movie(t.id, t.title, t.year, "watching", addedOrder = ++added, type = "series")
        } else if (m.status in listOf("planning", "paused", "dropped")) {
            movies[movies.indexOf(m)] = m.copy(status = "watching")
        }
        val entry = entryOf(t.id)!!
        val over = seriesData[t.id]?.status in listOf("Ended", "Canceled")
        return watchResult(t.id, allWatched = over && allDone(t.id) && entry.status != "completed", notAllWatched = false)
    }

    private fun unmark(t: Title, episodes: List<FakeEpisode>): MockResponse {
        episodes.forEach { watchedEpisodes -= "${t.id}/${it.season}/${it.number}" }
        val entry = entryOf(t.id)
        val regularAired = seriesData[t.id]?.episodes.orEmpty().filter { it.season > 0 && aired(it) }
        val notAll = entry?.status == "completed" && regularAired.any { !isWatched(t.id, it) }
        return watchResult(t.id, allWatched = false, notAllWatched = notAll)
    }

    private fun watchResult(id: String, allWatched: Boolean, notAllWatched: Boolean) = json(200, buildJsonObject {
        val e = entryOf(id)
        put("entry", if (e != null) entryJson(e) else JsonNull)
        put("progress", progressJson(id))
        put("allWatched", allWatched)
        put("notAllWatched", notAllWatched)
    })

    private fun validation(field: String, code: String) = json(
        422,
        buildJsonObject {
            put("error", buildJsonObject {
                put("code", "validation_failed")
                put("message", "some fields are invalid")
                put("fields", buildJsonObject { put(field, code) })
            })
        },
    )

    private fun movieJson(m: Movie) = buildJsonObject {
        put("id", m.id)
        put("title", m.title)
        put("originalTitle", m.title)
        put("year", m.year)
        put("posterPath", "")
        put("categories", kotlinx.serialization.json.JsonArray(m.categories.map { kotlinx.serialization.json.JsonPrimitive(it) }))
        put("onServer", m.onServer)
        put("serverProgress", m.serverProgress ?: JsonNull)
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
        val BOOK_CATEGORIES = listOf("fiction", "non_fiction", "light_novel")
        val MANGA_CATEGORIES = listOf("manga", "manhwa", "manhua", "manfra", "oel_manga")
        val LIBRARY_TYPES = listOf("movie", "series", "book", "manga")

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
              "castCount": 1,
              "crewCount": 1,
              "release": { "country": "US", "date": "2016-11-11", "certification": "PG-13" },
              "originalLanguage": "en",
              "companies": ["Example Pictures"],
              "budget": 47000000,
              "revenue": null
            }
            """,
        ).jsonObject

        /** A few movies of every status and category, for the list's filters. */
        fun sampleMovies() = listOf(
            Movie("m1", "Arrival", 2016, "completed", rating = 9.0, addedOrder = 1),
            Movie("m2", "Spirited Away", 2001, "completed", rating = 10.0, categories = listOf("animation", "anime"), onServer = true, addedOrder = 2),
            Movie("m3", "Past Lives", 2023, "planning", addedOrder = 3),
            Movie("m4", "Oppenheimer", 2023, "watching", onServer = true, addedOrder = 4),
            Movie("m5", "Paddington 2", 2017, "planning", rating = null, addedOrder = 5),
            Movie("m6", "Cats", 2019, "dropped", rating = 2.5, addedOrder = 6),
        )

        /** Episodes 1..[count] of a season, aired long ago (or, from [futureFrom], not yet). */
        fun episodes(season: Int, count: Int, futureFrom: Int? = null) = (1..count).map { n ->
            FakeEpisode(season, n, "Episode name $season-$n", if (futureFrom != null && n >= futureFrom) "2099-01-01" else "2020-01-1$season")
        }

        /**
         * A few series in the library: Dark (ended, two seasons of 3 and Specials),
         * Severance (returning, its last episode not aired yet), Fargo (paused,
         * rated), Lost (planning).
         */
        fun addSampleSeries(fake: FakeFramepage) {
            fake.movies += Movie("s1", "Dark", 2017, "watching", addedOrder = 11, type = "series")
            fake.movies += Movie("s2", "Severance", 2022, "watching", addedOrder = 12, type = "series")
            fake.movies += Movie("s3", "Fargo", 2014, "paused", rating = 8.0, addedOrder = 13, type = "series")
            fake.movies += Movie("s4", "Lost", 2004, "planning", addedOrder = 14, type = "series")
            fake.seriesData["s1"] = FakeSeries("s1", "Ended", episodes(1, 3) + episodes(2, 3) + episodes(0, 1))
            fake.seriesData["s2"] = FakeSeries("s2", "Returning Series", episodes(1, 3, futureFrom = 3))
            fake.seriesData["s3"] = FakeSeries("s3", "Returning Series", episodes(1, 2))
            fake.seriesData["s4"] = FakeSeries("s4", "Ended", episodes(1, 2))
        }
    }
}
