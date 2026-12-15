package io.github.selfhostery.framepage.ui

import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.Account
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.TestApp
import io.github.selfhostery.framepage.testing.awaitUntil
import io.github.selfhostery.framepage.testing.newPassword
import io.github.selfhostery.framepage.ui.connect.ConnectProblem
import io.github.selfhostery.framepage.ui.connect.ConnectViewModel
import io.github.selfhostery.framepage.ui.library.MoviesViewModel
import io.github.selfhostery.framepage.ui.library.SeriesListViewModel
import kotlinx.coroutines.launch
import io.github.selfhostery.framepage.ui.movie.MovieViewModel
import io.github.selfhostery.framepage.ui.search.SearchViewModel
import io.github.selfhostery.framepage.ui.search.mergeLate
import io.github.selfhostery.framepage.ui.signin.SignInProblem
import io.github.selfhostery.framepage.ui.signin.SignInViewModel
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** The view models on their own, against the fake server (Robolectric for the main thread). */
@RunWith(RobolectricTestRunner::class)
class ViewModelTest {
    private lateinit var fake: FakeFramepage
    private lateinit var app: TestApp
    private val c get() = app.container

    @Before
    fun setUp() {
        fake = FakeFramepage().start()
        app = TestApp()
        runBlocking { c.session.load() }
    }

    @After
    fun tearDown() {
        fake.stop()
        app.close()
    }

    @Test
    fun connectChecksTheServer() {
        val vm = ConnectViewModel("", c.api, c.session, c.network)
        vm.onAddress(fake.url.toString())
        var connected = false
        vm.connect { connected = true }
        awaitUntil { connected }
        assertEquals(fake.url, c.session.state.value.server)

        fake.healthBody = """{"something":"else"}"""
        val other = ConnectViewModel(fake.url.toString(), c.api, c.session, c.network)
        other.connect { }
        awaitUntil { !other.state.value.checking && other.state.value.problem != null }
        assertEquals(ConnectProblem.NOT_FRAMEPAGE, other.state.value.problem)
    }

    @Test
    fun signInTellsTheProblemsApart() {
        val anna = fake.addAccount("anna@example.com")
        runBlocking { c.session.setServer(fake.url) }
        val vm = SignInViewModel(c.api, c.session, c.network, c.deviceName)

        fun attempt(password: String): SignInProblem? {
            vm.onEmail("anna@example.com")
            vm.onPassword(password)
            vm.signIn()
            awaitUntil { !vm.state.value.busy }
            return vm.state.value.problem
        }

        assertEquals(SignInProblem.WrongPassword, attempt(newPassword()))
        fake.lockedSeconds = 61
        assertEquals(SignInProblem.Locked(2), attempt(anna.password))
        fake.lockedSeconds = null
        anna.blocked = true
        assertEquals(SignInProblem.Blocked, attempt(anna.password))
        anna.blocked = false
        assertNull(attempt(anna.password))
        assertEquals("anna@example.com", c.session.state.value.account!!.email)
        assertEquals("", vm.state.value.password)
    }

    @Test
    fun moviesFollowTheFiltersAndKeepTheListWhenAPullFails() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.sampleMovies()
        runBlocking {
            c.session.setServer(fake.url)
            c.session.signedIn(fake.url, fake.sessionFor(anna), Account(anna.id, anna.email, "", "user"), anna.email)
        }
        val vm = MoviesViewModel(c.api, c.session, c.network, c.language, c.libraryChanges)
        awaitUntil { vm.state.value.list != null }
        assertEquals(6, vm.state.value.list!!.items.size)

        vm.setStatus("planning")
        awaitUntil { !vm.state.value.loading }
        assertEquals(listOf("Paddington 2", "Past Lives"), vm.state.value.list!!.items.map { it.title })

        vm.setCategory("anime")
        awaitUntil { !vm.state.value.loading }
        assertEquals("all", vm.state.value.filters.status)
        assertEquals(listOf("Spirited Away"), vm.state.value.list!!.items.map { it.title })

        app.serverDown = true
        vm.refresh()
        awaitUntil { !vm.state.value.refreshing }
        assertEquals(ApiFailure.Unreachable, vm.state.value.refreshFailure)
        assertNull(vm.state.value.failure)
        assertEquals(listOf("Spirited Away"), vm.state.value.list!!.items.map { it.title })

        // A change of filters that fails shows the error: the old list would be for other filters.
        vm.setSort("title")
        awaitUntil { !vm.state.value.loading }
        assertEquals(ApiFailure.Unreachable, vm.state.value.failure)

        app.serverDown = false
        vm.retry()
        awaitUntil { !vm.state.value.loading }
        assertNull(vm.state.value.failure)
        assertTrue(fake.lastRequest("/api/library")!!.url.queryParameter("sort") == "title")
    }

    private fun signInAnna() {
        val anna = fake.addAccount("anna@example.com")
        runBlocking {
            c.session.setServer(fake.url)
            c.session.signedIn(fake.url, fake.sessionFor(anna), Account(anna.id, anna.email, "", "user"), anna.email)
        }
    }

    @Test
    fun searchShowsTheServersRankedSectionsAndMergesTheBooks() {
        signInAnna()
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed")
        fake.catalog += FakeFramepage.Title("m9", "Arrival of the Birds", 2019)
        fake.catalog += FakeFramepage.Title("s1", "Arrivals", 2022, type = "series")
        fake.tmdb += FakeFramepage.Title("t1", "Arrival Day", 1999)
        fake.openLibrary += FakeFramepage.Title("b9", "Arrival Notes", 2001, type = "book")
        val vm = SearchViewModel(c.api, c.session, c.network, c.language, c.messages, c.libraryChanges)
        vm.setQuery("Arriv")
        awaitUntil { !vm.state.value.mainPending && !vm.state.value.booksPending }
        val view = vm.state.value.view!!
        // The library's Arrival on top; then the sections, the books one from the later books search.
        assertEquals("m1", view.top!!.id)
        assertEquals(listOf("movie", "series", "book"), view.sections.map { it.type })
        assertEquals(setOf("m9", "t1"), view.sections[0].items.map { it.id }.toSet())
        assertEquals(listOf("b9"), view.sections[2].items.map { it.id })

        vm.setType("series")
        awaitUntil { !vm.state.value.mainPending && vm.state.value.main != null }
        assertNull(vm.state.value.view!!.top)
        assertEquals(listOf("s1"), vm.state.value.view!!.sections.single().items.map { it.id })
        // Series don't ask for books.
        assertNull(vm.state.value.books)

        // A change made elsewhere shows in the results.
        c.libraryChanges.changed("s1", io.github.selfhostery.framepage.data.api.LibraryEntry("paused"))
        awaitUntil { vm.state.value.view!!.sections.single().items.single().entry?.status == "paused" }

        fake.tmdbDown = true
        vm.setType("all")
        awaitUntil { !vm.state.value.mainPending && !vm.state.value.booksPending && vm.state.value.main != null }
        assertTrue(vm.state.value.partial)
        assertEquals("m1", vm.state.value.view!!.top!!.id)

        vm.setQuery("")
        assertNull(vm.state.value.main)
        assertNull(vm.state.value.books)
    }

    @Test
    fun aMangaIsTheTopResultAndHasItsSection() {
        val manga = io.github.selfhostery.framepage.data.api.SearchItem("g1", "manga", "Manga")
        val movie = io.github.selfhostery.framepage.data.api.SearchItem("m1", "movie", "Movie")
        val main = io.github.selfhostery.framepage.data.api.SearchSections(
            top = manga,
            sections = listOf(
                io.github.selfhostery.framepage.data.api.SearchSection("movie", listOf(movie)),
                io.github.selfhostery.framepage.data.api.SearchSection("manga", listOf(manga)),
            ),
        )
        // Nothing is left out any more: the answer is what the view shows.
        assertEquals(main, mergeLate(main, null, null, "all"))
    }

    @Test
    fun mergingTheMangaNeverMovesWhatIsShownAndFillsPeopleToo() {
        fun manga(id: String) = io.github.selfhostery.framepage.data.api.SearchItem(id, "manga", "Manga $id")
        val maker = io.github.selfhostery.framepage.data.api.SearchItem("p1", "person", name = "Maker", knownFor = "Writing", onlyManga = true)
        val main = io.github.selfhostery.framepage.data.api.SearchSections(
            top = io.github.selfhostery.framepage.data.api.SearchItem("m1", "movie", "Movie"),
            sections = listOf(io.github.selfhostery.framepage.data.api.SearchSection("manga", listOf(manga("g1")))),
        )
        val found = io.github.selfhostery.framepage.data.api.MangaSearch(
            "ok", manga = listOf(manga("g2"), manga("g1"), manga("g3"), manga("g4"), manga("g5")), people = listOf(maker),
        )
        val merged = mergeLate(main, null, found, "all")
        // The section keeps its first row, gets the new ones once, four at most, and then has more; the maker's section comes last.
        assertEquals(listOf("g1", "g2", "g3", "g4"), merged.sections.first().items.map { it.id })
        assertTrue(merged.sections.first().more)
        assertEquals(listOf("manga", "person"), merged.sections.map { it.type })
        // On the Manga tab every manga and no people; on People only the makers.
        assertEquals(listOf("manga"), mergeLate(main.copy(top = null), null, found, "manga").sections.map { it.type })
        assertEquals(5, mergeLate(main.copy(top = null), null, found, "manga").sections.single().items.size)
        assertEquals(listOf("person"), mergeLate(main.copy(top = null, sections = emptyList()), null, found, "person").sections.map { it.type })
        // Not on Movies.
        assertEquals(main, mergeLate(main, null, found, "movie"))
        // Both late searches at once: the books and the manga each fill their own section.
        val books = io.github.selfhostery.framepage.data.api.BookSearch("ok", books = listOf(io.github.selfhostery.framepage.data.api.SearchItem("b1", "book", "Book")))
        assertEquals(listOf("manga", "book", "person"), mergeLate(main, books, found, "all").sections.map { it.type })
    }

    @Test
    fun mergingTheBooksNeverMovesWhatIsShown() {
        fun book(id: String) = io.github.selfhostery.framepage.data.api.SearchItem(id, "book", "Book $id")
        val main = io.github.selfhostery.framepage.data.api.SearchSections(
            top = io.github.selfhostery.framepage.data.api.SearchItem("m1", "movie", "Movie"),
            sections = listOf(io.github.selfhostery.framepage.data.api.SearchSection("book", listOf(book("b1")))),
        )
        val books = io.github.selfhostery.framepage.data.api.BookSearch("ok", books = listOf(book("b2"), book("b1"), book("b3"), book("b4"), book("b5")))
        val merged = mergeLate(main, books, null, "all")
        // The section keeps its first row, gets the new ones once, four at most, and then has more.
        assertEquals(listOf("b1", "b2", "b3", "b4"), merged.sections.single().items.map { it.id })
        assertTrue(merged.sections.single().more)
        // On the Books tab every book, no limit.
        assertEquals(5, mergeLate(main.copy(top = null), books, null, "book").sections.single().items.size)
        // Not on Movies.
        assertEquals(main, mergeLate(main, books, null, "movie"))
    }

    @Test
    fun theMoviePageAsksBeforePlanningAndGoesBackWhenAChangeFails() {
        signInAnna()
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed", rating = 9.0)
        val vm = MovieViewModel("m1", c.api, c.session, c.network, c.language, c.messages, c.libraryChanges, c.appScope)
        awaitUntil { vm.state.value.title != null }

        vm.setStatus("planning")
        assertTrue(vm.state.value.confirmPlanning)
        vm.cancelPlanning()
        assertTrue(fake.requests.none { it.method == "PATCH" })

        app.serverDown = true
        vm.setRating(4.5)
        assertEquals(4.5, vm.state.value.title!!.entry!!.rating!!, 0.0)
        awaitUntil { vm.state.value.title!!.entry!!.rating == 9.0 }
        app.serverDown = false

        vm.setStatus("planning")
        vm.confirmPlanning()
        awaitUntil { fake.movies.first { it.id == "m1" }.status == "planning" }
        assertNull(vm.state.value.title!!.entry!!.rating)
        // Plan to watch has no rating to set.
        vm.setRating(5.0)
        assertNull(vm.state.value.title!!.entry!!.rating)
    }

    /** The texts of the app's messages from now on. */
    private fun messages(): MutableList<io.github.selfhostery.framepage.ui.common.Message> {
        val got = java.util.concurrent.CopyOnWriteArrayList<io.github.selfhostery.framepage.ui.common.Message>()
        c.appScope.launch { c.messages.messages.collect { got += it } }
        return got
    }

    private fun io.github.selfhostery.framepage.ui.common.Message.string() = text(app.context.resources)

    @Test
    fun mySeriesMarksTheNextEpisodeAndOffersWatchedAfterTheLast() {
        signInAnna()
        FakeFramepage.addSampleSeries(fake)
        // Dark: everything but its last episode watched.
        for (s in 1..2) for (e in 1..3) if (s != 2 || e != 3) fake.watchedEpisodes += "s1/$s/$e"
        val got = messages()
        val vm = SeriesListViewModel(c.api, c.session, c.network, c.language, c.libraryChanges, c.episodeMarks)
        awaitUntil { vm.state.value.list != null }
        val dark = vm.state.value.list!!.items.first { it.id == "s1" }
        assertEquals(1, dark.progress.left)

        vm.markNext(dark)
        assertTrue("s1" in vm.marking.value)
        awaitUntil { got.isNotEmpty() && vm.marking.value.isEmpty() }
        val offer = got.last()
        assertEquals("All episodes watched. Mark Dark as Watched?", offer.string())
        // The status didn't change by itself.
        assertEquals("watching", fake.movies.first { it.id == "s1" }.status)
        awaitUntil { vm.state.value.list!!.items.first { it.id == "s1" }.progress.upNext == null }

        // Undo, beside the offer, takes back the mark only.
        offer.onSecond!!.invoke()
        awaitUntil { "s1/2/3" !in fake.watchedEpisodes }
        assertEquals("watching", fake.movies.first { it.id == "s1" }.status)
        awaitUntil { vm.state.value.list!!.items.first { it.id == "s1" }.progress.upNext?.episode == 3 }

        // Marked again and accepted: Watched.
        vm.markNext(vm.state.value.list!!.items.first { it.id == "s1" })
        awaitUntil { got.size == 2 }
        got.last().onAction!!.invoke()
        awaitUntil { fake.movies.first { it.id == "s1" }.status == "completed" }
    }

    @Test
    fun aMarkQueuedBeforeTheSessionChangedIsNotSent() {
        signInAnna()
        FakeFramepage.addSampleSeries(fake)
        fake.marksDelayMs = 500
        val done = java.util.concurrent.atomic.AtomicInteger()
        c.episodeMarks.mark("s1", "Dark", io.github.selfhostery.framepage.ui.series.WatchTarget.Episode(1, 1), true) { done.incrementAndGet() }
        c.episodeMarks.mark("s1", "Dark", io.github.selfhostery.framepage.ui.series.WatchTarget.Episode(1, 2), true) { done.incrementAndGet() }
        // Another account signs in while the second mark waits for the first.
        val bob = fake.addAccount("bob@example.com")
        runBlocking { c.session.signedIn(fake.url, fake.sessionFor(bob), Account(bob.id, bob.email, "", "user"), bob.email) }
        // Both are answered: the first by the server, the second dropped after its wait.
        awaitUntil { done.get() == 2 }
        assertEquals(1, fake.requests.count { it.method == "PUT" })
        assertTrue("s1/1/2" !in fake.watchedEpisodes)
    }

    @Test
    fun aSeasonShowsAMarkAtOnceAndTakesItBackWhenRefused() {
        signInAnna()
        FakeFramepage.addSampleSeries(fake)
        val got = messages()
        val vm = io.github.selfhostery.framepage.ui.series.SeasonViewModel("s2", 1, c.api, c.session, c.network, c.language, c.libraryChanges, c.episodeMarks)
        awaitUntil { vm.state.value.season != null && vm.state.value.series != null }

        vm.toggle(1)
        assertTrue(vm.state.value.season!!.episodes.first().watchedAt != null)
        awaitUntil { "s2/1/1" in fake.watchedEpisodes }

        // The episode not aired yet can't be marked.
        vm.toggle(3)
        assertNull(vm.state.value.season!!.episodes.last().watchedAt)

        fake.marksFailWith = 500
        vm.toggle(2)
        assertEquals(2, vm.state.value.season!!.watchedCount)
        awaitUntil { vm.state.value.season!!.watchedCount == 1 }
        awaitUntil { got.isNotEmpty() }
        assertEquals("The server couldn’t do it. Try again in a moment.", got.last().string())
        fake.marksFailWith = null

        // The whole season: every aired episode.
        vm.toggleSeason()
        awaitUntil { "s2/1/2" in fake.watchedEpisodes }
        assertTrue("s2/1/3" !in fake.watchedEpisodes)

        // A tick and a quick untick reach the server in that order.
        vm.toggle(1)
        vm.toggle(1)
        awaitUntil { fake.requests.count { it.url.encodedPath == "/api/series/s2/seasons/1/episodes/1/watched" } == 3 }
        val sent = fake.requests.filter { it.url.encodedPath == "/api/series/s2/seasons/1/episodes/1/watched" }.map { it.method }
        assertEquals(listOf("PUT", "DELETE", "PUT"), sent)
        awaitUntil { vm.state.value.season!!.episodes.first().watchedAt != null }
        assertTrue("s2/1/1" in fake.watchedEpisodes)

        vm.choose(2)
        awaitUntil { vm.state.value.failure != null }
        assertEquals("season_not_found", (vm.state.value.failure as ApiFailure.Server).code)
    }
}
