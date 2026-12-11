package io.github.selfhostery.framepage.ui

import io.github.selfhostery.framepage.data.api.ApiFailure
import io.github.selfhostery.framepage.data.api.User
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.TestApp
import io.github.selfhostery.framepage.testing.awaitUntil
import io.github.selfhostery.framepage.testing.newPassword
import io.github.selfhostery.framepage.ui.connect.ConnectProblem
import io.github.selfhostery.framepage.ui.connect.ConnectViewModel
import io.github.selfhostery.framepage.ui.library.MoviesViewModel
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
        assertEquals("anna@example.com", c.session.state.value.user!!.email)
        assertEquals("", vm.state.value.password)
    }

    @Test
    fun moviesFollowTheFiltersAndKeepTheListWhenAPullFails() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.sampleMovies()
        runBlocking {
            c.session.setServer(fake.url)
            c.session.signedIn(fake.url, fake.sessionFor(anna), User(anna.id, anna.email, "", "user"), anna.email)
        }
        val vm = MoviesViewModel(c.api, c.session, c.network, c.language)
        awaitUntil { vm.state.value.list != null }
        assertEquals(6, vm.state.value.list!!.items.size)

        vm.setStatus("planning")
        awaitUntil { !vm.state.value.loading }
        assertEquals(listOf("Paddington 2", "Past Lives"), vm.state.value.list!!.items.map { it.title })

        vm.setKind("anime")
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
        assertTrue(fake.lastRequest("/api/list")!!.url.queryParameter("sort") == "title")
    }
}
