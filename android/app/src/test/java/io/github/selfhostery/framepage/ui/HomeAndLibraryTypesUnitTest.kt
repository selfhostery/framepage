package io.github.selfhostery.framepage.ui

import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.MovieList
import io.github.selfhostery.framepage.data.api.MovieLibraryItem
import io.github.selfhostery.framepage.data.api.LibraryEntry
import io.github.selfhostery.framepage.data.api.SeriesList
import io.github.selfhostery.framepage.data.api.Account
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.TestApp
import io.github.selfhostery.framepage.testing.awaitUntil
import io.github.selfhostery.framepage.ui.home.HomeBlock
import io.github.selfhostery.framepage.ui.home.HomeState
import io.github.selfhostery.framepage.ui.home.HomeViewModel
import io.github.selfhostery.framepage.ui.search.SearchViewModel
import io.github.selfhostery.framepage.ui.shell.ShellViewModel
import io.github.selfhostery.framepage.ui.librarytypes.LibraryTypesViewModel
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** Home's states, the library types in the ViewModels, and the account asked again. */
@RunWith(RobolectricTestRunner::class)
class HomeAndLibraryTypesUnitTest {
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

    private fun signIn(types: List<String> = listOf("movie", "series")): FakeFramepage.Account {
        val anna = fake.addAccount("anna@example.com")
        anna.libraryTypes = types
        runBlocking {
            c.session.setServer(fake.url)
            c.session.signedIn(fake.url, fake.sessionFor(anna), Account(anna.id, anna.email, anna.name, anna.role, types), anna.email)
        }
        return anna
    }

    private fun movies(total: Int, watching: Int) = MovieList(
        items = (1..watching).map { MovieLibraryItem("m$it", "Movie $it", entry = LibraryEntry("watching")) },
        total = total,
        hasServers = false,
        counts = emptyMap(),
        categoryCounts = emptyMap(),
    )

    /** Home of a library without books and manga (the third and fourth blocks are off). */
    private fun home(movies: HomeBlock<MovieList>?, series: HomeBlock<SeriesList>?) = HomeState(movies, series, null, null)

    private fun series(total: Int) = SeriesList(emptyList(), total, false, emptyMap(), emptyMap())

    @Test
    fun homeTellsANewUserFromOneWithNothingInProgress() {
        val loading = HomeState()
        assertFalse(loading.newUser)
        assertFalse(loading.nothingStarted)
        assertNull(loading.failure)

        assertTrue(home(HomeBlock(movies(0, 0), false), HomeBlock(series(0), false)).newUser)
        // A type turned off counts as empty.
        assertTrue(home(HomeBlock(movies(0, 0), false), null).newUser)
        val nothing = home(HomeBlock(movies(3, 0), false), HomeBlock(series(0), false))
        assertFalse(nothing.newUser)
        assertTrue(nothing.nothingStarted)
        val watching = home(HomeBlock(movies(3, 1), false), HomeBlock(series(0), false))
        assertFalse(watching.newUser || watching.nothingStarted)
        // One block failed: it says so on its own; only when all failed is the screen the error.
        val one = home(HomeBlock(movies(3, 1), false), HomeBlock(null, false, ApiFailure.Offline))
        assertNull(one.failure)
        assertFalse(one.newUser || one.nothingStarted)
        val all = home(HomeBlock(null, false, ApiFailure.Offline), HomeBlock(null, false, ApiFailure.Offline))
        assertEquals(ApiFailure.Offline, all.failure)
    }

    @Test
    fun homeAsksOnlyTheLibraryTypesAndFollowsAChange() {
        fake.movies += FakeFramepage.sampleMovies()
        FakeFramepage.addSampleSeries(fake)
        signIn(listOf("movie"))
        val vm = HomeViewModel(c.api, c.session, c.network, c.language, c.libraryChanges, c.episodeMarks, c.messages)
        awaitUntil { vm.state.value.movies?.list != null }
        assertNull(vm.state.value.series)
        assertEquals(listOf("Oppenheimer"), vm.state.value.movies!!.list!!.items.map { it.title })

        fake.accounts[0].libraryTypes = listOf("movie", "series")
        val account = c.session.state.value.account!!
        runBlocking { c.session.updateAccount(account.copy(libraryTypes = listOf("movie", "series"))) }
        awaitUntil { vm.state.value.series?.list != null }
        assertEquals(listOf("Severance", "Dark"), vm.state.value.series!!.list!!.items.map { it.title })
    }

    @Test
    fun libraryTypesKeepAtLeastOneType() {
        signIn()
        val vm = LibraryTypesViewModel(c.api, c.session, c.network)
        assertEquals(listOf("movie"), vm.toggled("series", false))
        assertNull(vm.toggled("movie", false))
        assertEquals(listOf("movie"), vm.state.value.types)
        assertEquals(listOf("movie", "series"), vm.toggled("series", true))
    }

    @Test
    fun aSaveAnsweredAfterAnotherSignInIsNotKept() {
        signIn()
        val vm = LibraryTypesViewModel(c.api, c.session, c.network)
        fake.meDelayMs = 500
        vm.toggle("series", false)
        // The session ends and someone else signs in on this phone while the save is on its way.
        val bob = fake.addAccount("bob@example.com")
        runBlocking { c.session.signedIn(fake.url, fake.sessionFor(bob), Account(bob.id, bob.email, bob.name, bob.role), bob.email) }
        awaitUntil { !vm.state.value.saving }
        val account = c.session.state.value.account!!
        assertEquals("bob@example.com", account.email)
        assertEquals(listOf("movie", "series"), account.libraryTypes)
    }

    @Test
    fun theAccountIsAskedAgainForTheLibraryTypes() {
        val anna = signIn()
        val vm = ShellViewModel(c.api, c.network, c.prefs, c.session)
        anna.libraryTypes = listOf("series")
        vm.refreshAccount()
        awaitUntil { c.session.state.value.account!!.libraryTypes == listOf("series") }
    }

    @Test
    fun searchKeepsATypeTurnedOff() {
        val anna = signIn()
        fake.movies += FakeFramepage.sampleMovies()
        FakeFramepage.addSampleSeries(fake)
        val vm = SearchViewModel(c.api, c.session, c.network, c.language, c.messages, c.libraryChanges)
        vm.setQuery("ar")
        awaitUntil { vm.state.value.view?.sections?.flatMap { it.items }.orEmpty().any { it.title == "Dark" } || vm.state.value.view?.top?.title == "Dark" }
        anna.libraryTypes = listOf("movie")
        val account = c.session.state.value.account!!
        runBlocking { c.session.updateAccount(account.copy(libraryTypes = listOf("movie"))) }
        // The search is of the catalog: series can still be chosen and found.
        vm.setType("series")
        assertEquals("series", vm.state.value.type)
        awaitUntil { vm.state.value.view?.sections?.flatMap { it.items }.orEmpty().any { it.title == "Dark" } }
    }
}
