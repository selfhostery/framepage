package io.github.selfhostery.framepage.data

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import io.github.selfhostery.framepage.data.api.ApiClient
import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.ApiResult
import io.github.selfhostery.framepage.data.api.DeviceCredentials
import io.github.selfhostery.framepage.data.api.Account
import io.github.selfhostery.framepage.data.api.apiCall
import io.github.selfhostery.framepage.data.session.SessionRepository
import io.github.selfhostery.framepage.testing.FakeCipher
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeNetwork
import io.github.selfhostery.framepage.testing.newPassword
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.Request
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.File
import java.nio.file.Files

/** The API client against the fake server: the key, where it goes, and how failures are told apart. */
class ApiClientTest {
    private lateinit var fake: FakeFramepage
    private lateinit var dir: File
    private lateinit var session: SessionRepository
    private lateinit var client: ApiClient
    private val network = FakeNetwork()

    @Before
    fun setUp() {
        fake = FakeFramepage().start()
        dir = Files.createTempDirectory("api-test").toFile()
        session = SessionRepository(PreferenceDataStoreFactory.create { File(dir, "s.preferences_pb") }, FakeCipher())
        client = ApiClient(session)
        runBlocking {
            session.load()
            session.setServer(fake.url)
        }
    }

    @After
    fun tearDown() {
        fake.stop()
        dir.deleteRecursively()
    }

    private fun signIn(): String = runBlocking {
        val anna = fake.addAccount("anna@example.com")
        val answer = client.api(fake.url).createSession(DeviceCredentials(anna.email, anna.password, "Android · Test"))
        session.signedIn(fake.url, answer.token, answer.account, anna.email)
        answer.token
    }

    @Test
    fun signedInRequestsCarryTheKey() {
        val token = signIn()
        runBlocking { client.api()!!.me() }
        assertEquals("Bearer $token", fake.lastRequest("/api/me")!!.headers["Authorization"])
        assertNull(fake.lastRequest("/api/auth/sessions")!!.headers["Authorization"])
    }

    @Test
    fun theKeyNeverGoesToAnotherServer() {
        signIn()
        MockWebServer().use { other ->
            other.enqueue(MockResponse.Builder().code(200).body("{}").build())
            other.start()
            client.okHttp.newCall(Request.Builder().url(other.url("/api/me")).build()).execute().close()
            assertNull(other.takeRequest().headers["Authorization"])
        }
    }

    @Test
    fun aRedirectToAnotherSchemeIsNotFollowed() {
        // Such a redirect could carry the sign-in's password from https to plain http.
        MockWebServer().use { other ->
            other.start()
            val elsewhere = other.url("/api/auth/sessions").newBuilder().scheme("https").build()
            other.enqueue(MockResponse.Builder().code(307).addHeader("Location", elsewhere.toString()).build())
            val answer = client.okHttp.newCall(Request.Builder().url(other.url("/api/auth/sessions")).build()).execute()
            answer.use { assertEquals(307, it.code) }
            assertEquals(1, other.requestCount)
        }
    }

    @Test
    fun aRefusedKeyEndsTheSession() {
        signIn()
        fake.endAllSessions()
        val result = runBlocking { apiCall(network) { client.api()!!.me() } }
        assertEquals(ApiResult.Err(ApiFailure.SessionExpired), result)
        assertTrue(session.state.value.expired)
    }

    @Test
    fun aWrongPasswordIsNotAnEndedSession() {
        fake.addAccount("anna@example.com")
        val result = runBlocking {
            apiCall(network, signedIn = false) {
                client.api(fake.url).createSession(DeviceCredentials("anna@example.com", newPassword(), "Android · Test"))
            }
        }
        assertEquals(ApiResult.Err(ApiFailure.Server(401, "invalid_credentials")), result)
        assertFalse(session.state.value.expired)
    }

    @Test
    fun lockReadsRetryAfter() {
        val anna = fake.addAccount("anna@example.com")
        fake.lockedSeconds = 900
        val result = runBlocking {
            apiCall(network, signedIn = false) {
                client.api(fake.url).createSession(DeviceCredentials(anna.email, anna.password, "Android · Test"))
            }
        }
        val failure = (result as ApiResult.Err).failure as ApiFailure.Server
        assertEquals(429, failure.status)
        assertEquals("too_many_attempts", failure.code)
        assertEquals(900L, failure.retryAfterSeconds)
    }

    @Test
    fun noAnswerIsUnreachableOrOffline() {
        signIn()
        fake.stop()
        val unreachable = runBlocking { apiCall(network) { client.api()!!.me() } }
        assertEquals(ApiResult.Err(ApiFailure.Unreachable), unreachable)
        network.online = false
        val offline = runBlocking { apiCall(network) { client.api()!!.me() } }
        assertEquals(ApiResult.Err(ApiFailure.Offline), offline)
    }

    @Test
    fun logoutSendsJson() {
        val token = signIn()
        runBlocking { client.api()!!.logout() }
        val request = fake.lastRequest("/api/auth/logout")!!
        assertEquals("Bearer $token", request.headers["Authorization"])
        assertTrue(request.headers["Content-Type"]!!.startsWith("application/json"))
    }

    @Test
    fun searchAsksWithTheTypeAndLanguage() {
        signIn()
        fake.catalog += FakeFramepage.Title("m1", "Arrival", 2016)
        fake.tmdb += FakeFramepage.Title("t1", "Arrival Day", 1999)
        fake.people += FakeFramepage.FakePerson("p1", "Amy Arrington")
        val movies = runBlocking { client.api()!!.search("arr", "movie", "ru") }
        assertEquals(null, movies.top)
        assertEquals(listOf("movie"), movies.sections.map { it.type })
        assertEquals(setOf("m1", "t1"), movies.sections.single().items.map { it.id }.toSet())
        assertEquals("ok", movies.tmdb)
        assertEquals("movie", fake.lastRequest("/api/search/sections")!!.url.queryParameter("type"))
        assertEquals("ru", fake.lastRequest("/api/search/sections")!!.url.queryParameter("lang"))
        // All: the best on top, and a person is read with what they are known for.
        val all = runBlocking { client.api()!!.search("arr", "all", "en") }
        assertEquals("m1", all.top!!.id)
        val person = all.sections.first { it.type == "person" }.items.single()
        assertTrue(person.isPerson)
        assertEquals("Amy Arrington", person.label)
        assertEquals("Acting", person.knownFor)
        val books = runBlocking { client.api()!!.searchBooks("arr", "en") }
        assertEquals("ok", books.openLibrary)
    }

    @Test
    fun aMovieIsReadWithItsPlexData() {
        signIn()
        fake.catalog += FakeFramepage.Title("m1", "Arrival", 2016)
        fake.details["m1"] = FakeFramepage.plexDetails()
        fake.suggestions += FakeFramepage.FakeSuggestion(12, "m1", "rating", rating = null)
        val movie = runBlocking { client.api()!!.movie("m1", "en") }
        assertEquals("Example Home", movie.onServers.single().name)
        assertEquals(8.0, movie.serverRating!!.value, 0.0)
        assertEquals(42, movie.serverProgress!!.percent)
        assertEquals(3, movie.watches.count)
        assertEquals(2, movie.watches.plays.size)
        val suggestion = movie.suggestions.single()
        assertEquals("rating", suggestion.kind)
        assertNull(suggestion.rating)
        assertNull(movie.entry)
    }

    @Test
    fun aMangaAndItsSearchAreAskedWithTheLanguage() {
        signIn()
        fake.accounts.first().libraryTypes = listOf("movie", "series", "manga")
        fake.catalog += FakeFramepage.Title("g1", "Iron Lotus", 2018, type = "manga")
        fake.anilist += FakeFramepage.Title("g2", "Iron Lotus Side Story", 2020, type = "manga")
        fake.mangaMakers["g1"] = listOf(FakeFramepage.FakeMaker("a1", "Min Seo-jun", "Story"), FakeFramepage.FakeMaker("a2", "Park Ha-eun", "Art"))
        fake.people += FakeFramepage.FakePerson("a1", "Min Seo-jun", knownFor = "Writing", movies = 0, manga = 1)
        fake.details["g1"] = ApiClient.json.parseToJsonElement(
            """{"format":"one_shot","publication":"releasing","chapters":201,"volumes":14,"endYear":2023,"titleRomaji":"Tetsu no Hasu","tags":["Revenge"]}""",
        ) as kotlinx.serialization.json.JsonObject
        val manga = runBlocking { client.api()!!.manga("g1", "ru") }
        assertEquals("Iron Lotus", manga.title)
        assertEquals(listOf("Min Seo-jun" to "Story", "Park Ha-eun" to "Art"), manga.creators.map { it.person.name to it.job })
        assertEquals("one_shot", manga.format)
        assertEquals("releasing", manga.publication)
        assertEquals(201, manga.chapters)
        assertEquals(14, manga.volumes)
        assertEquals(2023, manga.endYear)
        assertEquals("Tetsu no Hasu", manga.titleRomaji)
        assertEquals(listOf("Revenge"), manga.tags)
        assertEquals(listOf("manga"), manga.categories)
        assertEquals("https://anilist.co/manga/30001", manga.anilistUrl)
        assertNull(manga.entry)
        assertEquals("ru", fake.lastRequest("/api/manga/g1")!!.url.queryParameter("lang"))

        val found = runBlocking { client.api()!!.searchManga("iron", "en") }
        assertEquals("ok", found.anilist)
        assertEquals(setOf("g1", "g2"), found.manga.map { it.id }.toSet())
        assertTrue(found.manga.all { it.isManga && it.isRead })
        assertEquals(listOf("Min Seo-jun", "Park Ha-eun"), found.manga.first { it.id == "g1" }.authors)
        assertEquals("iron", fake.lastRequest("/api/search/manga")!!.url.queryParameter("q"))
        assertEquals("en", fake.lastRequest("/api/search/manga")!!.url.queryParameter("lang"))
        // The makers who match: known only from manga.
        val makers = runBlocking { client.api()!!.searchManga("min", "en") }.people
        assertTrue(makers.single().onlyManga)
        // The library of manga is the books' list with the type manga.
        val list = runBlocking { client.api()!!.bookList("all", "all", "added", "en", type = "manga") }
        assertEquals(0, list.total)
        assertEquals("manga", fake.lastRequest("/api/library")!!.url.queryParameter("type"))
    }

    @Test
    fun aRatingIsRemovedWithAnExplicitNull() {
        signIn()
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed", rating = 9.0)
        val entry = runBlocking {
            client.api()!!.updateEntry("m1", kotlinx.serialization.json.buildJsonObject { put("rating", kotlinx.serialization.json.JsonNull) })
        }
        assertNull(entry.rating)
        assertEquals("""{"rating":null}""", fake.lastRequest("/api/library/m1")!!.body!!.utf8())
    }

    @Test
    fun aRemovalSendsJsonAndAnswersTheEntryForUndo() {
        signIn()
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed", rating = 7.5)
        val removed = runBlocking { client.api()!!.removeEntry("m1") }
        val request = fake.lastRequest("/api/library/m1")!!
        assertEquals("DELETE", request.method)
        assertTrue(request.headers["Content-Type"]!!.startsWith("application/json"))
        assertEquals("completed", removed.status)
        assertEquals(7.5, removed.rating!!, 0.0)
        assertEquals("2026-11-29T14:20:07Z", removed.addedAt)
        val restored = runBlocking {
            client.api()!!.restoreEntry("m1", io.github.selfhostery.framepage.data.api.LibraryEntryRestore(removed.status, removed.rating, removed.addedAt))
        }
        assertEquals(7.5, restored.rating!!, 0.0)
        val again = runBlocking {
            apiCall(network) { client.api()!!.restoreEntry("m1", io.github.selfhostery.framepage.data.api.LibraryEntryRestore("completed")) }
        }
        assertEquals("already_in_library", ((again as ApiResult.Err).failure as ApiFailure.Server).code)
    }

    @Test
    fun theSeriesListASeriesAndASeason() {
        signIn()
        FakeFramepage.addSampleSeries(fake)
        val list = runBlocking { client.api()!!.seriesList(status = "all", category = "all", onServer = "any", sort = "added", lang = "ru") }
        val request = fake.lastRequest("/api/library")!!
        assertEquals("series", request.url.queryParameter("type"))
        assertEquals("ru", request.url.queryParameter("lang"))
        assertEquals(listOf("s4", "s3", "s2", "s1"), list.items.map { it.id })
        val dark = list.items.last()
        assertEquals(6, dark.progress.aired)
        assertEquals(1, dark.progress.upNext!!.episode)
        assertEquals(1, list.counts["paused"])

        val series = runBlocking { client.api()!!.series("s1", "en") }
        assertEquals("Ended", series.status)
        assertEquals(listOf(0, 1, 2), series.seasons.map { it.number })
        assertEquals("TV-MA", series.ageRating!!.rating)
        val season = runBlocking { client.api()!!.season("s1", 2, "en") }
        assertEquals("/api/series/s1/seasons/2", fake.requests.last().url.encodedPath)
        assertEquals(listOf(1, 2, 3), season.episodes.map { it.number })
        assertEquals("finale", season.episodes.last().kind)
    }

    @Test
    fun marksSendJsonAndAnswerTheProgressAndTheOffers() {
        signIn()
        FakeFramepage.addSampleSeries(fake)
        val api = client.api()!!
        val marked = runBlocking { api.markEpisode("s1", 1, 1, "en") }
        val put = fake.lastRequest("/api/series/s1/seasons/1/episodes/1/watched")!!
        assertEquals("PUT", put.method)
        assertTrue(put.headers["Content-Type"]!!.startsWith("application/json"))
        assertEquals("{}", put.body!!.utf8())
        assertEquals(1, marked.progress.watched)
        assertEquals(2, marked.progress.upNext!!.episode)

        val season = runBlocking { api.markSeason("s1", 1, "en") }
        assertEquals(3, season.progress.watched)
        val upTo = runBlocking { api.markWatchedUpTo("s1", io.github.selfhostery.framepage.data.api.WatchedUpTo(2, 3), "en") }
        assertEquals("""{"season":2,"episode":3}""", fake.lastRequest("/api/series/s1/watched-up-to")!!.body!!.utf8())
        // The last episode of an ended series: Watched is offered, not set.
        assertTrue(upTo.allWatched)
        assertEquals("watching", upTo.entry!!.status)

        fake.movies.replaceAll { if (it.id == "s1") it.copy(status = "completed") else it }
        val unmarked = runBlocking { api.unmarkEpisode("s1", 2, 3, "en") }
        assertEquals("DELETE", fake.requests.last().method)
        assertTrue(unmarked.notAllWatched)
        assertEquals("completed", unmarked.entry!!.status)
        val unmarkedSeason = runBlocking { api.unmarkSeason("s1", 2, "en") }
        assertEquals(3, unmarkedSeason.progress.watched)

        // A future episode can't be marked.
        val future = runBlocking { apiCall(network) { api.markEpisode("s2", 1, 3, "en") } }
        val failure = (future as ApiResult.Err).failure as ApiFailure.Server
        assertEquals(422, failure.status)
        assertEquals("not_allowed", failure.fields["episode"])
    }

    @Test
    fun theBellAndTheSyncScreenAskTheirPaths() {
        signIn()
        fake.plexLinked = true
        fake.catalog += FakeFramepage.Title("m7", "Inception", 2010)
        fake.suggestions += FakeFramepage.FakeSuggestion(21, "m7", "library", status = "completed")
        fake.notifications += FakeFramepage.FakeNotification(8, "server_down", server = "Example Cabin")
        val api = client.api()!!

        val bell = runBlocking { api.notifications("ru") }
        val asked = fake.lastRequest("/api/me/notifications")!!
        assertEquals("ru", asked.url.queryParameter("lang"))
        assertEquals(2, bell.count)
        assertEquals(1, bell.suggestions.titles)
        assertEquals("Inception", bell.suggestions.recent.single().title)
        assertEquals("Example Cabin", bell.notifications.single().server)

        // The filters left out are not sent.
        val page = runBlocking { api.suggestions(null, null, null, null, null, 0, "en") }
        val first = fake.lastRequest("/api/me/media/suggestions")!!.url
        assertEquals(setOf("offset", "lang"), first.queryParameterNames)
        assertEquals(fake.asOf, page.asOf)
        val row = page.items.single()
        assertEquals("add", row.group)
        assertEquals("Inception", row.title.title)
        assertNull(row.current.status)
        assertEquals("Movies", row.library)

        runBlocking { api.suggestions("movie", 3, "1", "inc", page.asOf, 0, "en") }
        val filtered = fake.lastRequest("/api/me/media/suggestions")!!.url
        assertEquals("movie", filtered.queryParameter("type"))
        assertEquals("3", filtered.queryParameter("server"))
        assertEquals("1", filtered.queryParameter("library"))
        assertEquals("inc", filtered.queryParameter("q"))
        assertEquals(fake.asOf, filtered.queryParameter("asOf"))

        val media = runBlocking { api.myMedia() }
        assertEquals(listOf("Movies", "TV Shows"), media.accounts.single().servers.single().libraries.map { it.title })
        assertEquals("series", media.accounts.single().servers.single().libraries.last().titleType)

        // Decline all: the rest of the list read as of its moment.
        val done = runBlocking {
            api.applySuggestions(io.github.selfhostery.framepage.data.api.SuggestionAnswers(declineRest = true, asOf = page.asOf))
        }
        assertEquals("""{"declineRest":true,"asOf":"${fake.asOf}"}""", fake.lastRequest("/api/me/media/suggestions/apply")!!.body!!.utf8())
        assertEquals(1, done.declined)
    }
}
