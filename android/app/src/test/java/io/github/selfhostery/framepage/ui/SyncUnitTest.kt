package io.github.selfhostery.framepage.ui

import io.github.selfhostery.framepage.data.api.SuggestionRow
import io.github.selfhostery.framepage.data.api.SuggestionsPage
import io.github.selfhostery.framepage.data.api.TitleRef
import io.github.selfhostery.framepage.data.api.Account
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeSuggestion
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import io.github.selfhostery.framepage.testing.TestApp
import io.github.selfhostery.framepage.testing.awaitUntil
import io.github.selfhostery.framepage.ui.sync.Picked
import io.github.selfhostery.framepage.ui.sync.SyncState
import io.github.selfhostery.framepage.ui.sync.SyncViewModel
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

/** The sync screen's state and ViewModel, and the bell's model, without the screens. */
@RunWith(RobolectricTestRunner::class)
class SyncUnitTest {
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

    private fun signIn() {
        val anna = fake.addAccount("anna@example.com")
        runBlocking {
            c.session.setServer(fake.url)
            c.session.signedIn(fake.url, fake.sessionFor(anna), Account(anna.id, anna.email, anna.name, anna.role), anna.email)
        }
    }

    private fun row(id: Long, group: String = "add") =
        SuggestionRow(id, 1, if (group == "rating") "rating" else "library", group = group, title = TitleRef("t$id", "movie", "Title $id"))

    private fun page(total: Int, first: Boolean = false, reading: Boolean = false) =
        SuggestionsPage(asOf = "2026-12-11T10:00:00.000Z", first = first, reading = reading, total = total)

    @Test
    fun theStateTellsEmptyListedAndHiddenTicks() {
        assertFalse(SyncState().empty)
        assertFalse(SyncState().listed)
        assertTrue(SyncState(head = page(0)).empty)
        assertTrue(SyncState(head = page(3)).listed)
        // Plex still read: neither.
        assertFalse(SyncState(head = page(0, reading = true)).empty)
        assertFalse(SyncState(head = page(3, reading = true)).listed)

        val picked = mapOf(1L to Picked(1, "add", "Title 1"), 2L to Picked(1, "add", "Title 2"))
        // Ticks the filters hide are counted once every page is read.
        assertEquals(1, SyncState(head = page(3), rows = listOf(row(1)), picked = picked, complete = true).hidden)
        assertEquals(0, SyncState(head = page(3), rows = listOf(row(1)), picked = picked, complete = false).hidden)
    }

    @Test
    fun theListsChangesGoBeforeTheRatings() {
        signIn()
        fake.movies += FakeFramepage.sampleMovies()
        fake.catalog += Title("m7", "Inception", 2010)
        fake.suggestions += FakeSuggestion(23, "m1", "rating", rating = 8.0)
        fake.suggestions += FakeSuggestion(21, "m7", "library", status = "completed")
        val vm = SyncViewModel(c.api, c.session, c.network, c.language, c.messages, c.libraryChanges, c.bell)
        awaitUntil { vm.state.value.complete }
        // The rating's group comes last in the list; it is ticked first here.
        vm.toggle(vm.state.value.rows.first { it.id == 23L })
        vm.toggle(vm.state.value.rows.first { it.id == 21L })
        vm.sync()
        awaitUntil { fake.lastRequest("/api/me/media/suggestions/apply") != null && !vm.state.value.answering }
        assertEquals("""{"accept":[{"id":21,"version":1},{"id":23,"version":1}]}""", fake.lastRequest("/api/me/media/suggestions/apply")!!.body!!.utf8())
        awaitUntil { vm.state.value.complete && vm.state.value.rows.isEmpty() }
        assertTrue(vm.state.value.picked.isEmpty())
    }

    @Test
    fun theLibrariesOfATypeTurnedOffAreNotOffered() {
        val anna = fake.addAccount("anna@example.com")
        anna.libraryTypes = listOf("movie")
        fake.plexLinked = true
        runBlocking {
            c.session.setServer(fake.url)
            c.session.signedIn(fake.url, fake.sessionFor(anna), Account(anna.id, anna.email, anna.name, anna.role, listOf("movie")), anna.email)
        }
        val vm = SyncViewModel(c.api, c.session, c.network, c.language, c.messages, c.libraryChanges, c.bell)
        awaitUntil { vm.state.value.servers.isNotEmpty() }
        assertEquals(listOf("Movies"), vm.state.value.servers.single().libraries.map { it.title })
    }

    @Test
    fun theBellForgetsTheAccountThatSignedOut() {
        signIn()
        fake.catalog += Title("m7", "Inception", 2010)
        fake.suggestions += FakeSuggestion(21, "m7", "library", status = "completed")
        c.bell.refresh()
        awaitUntil { c.bell.state.value.bell?.count == 1 }
        runBlocking { c.session.signOut() }
        awaitUntil { c.bell.state.value.bell == null }
        assertNull(c.bell.state.value.failure)
    }

    @Test
    fun theBellIsAskedAgainAfterAChangeOfTheList() {
        signIn()
        c.bell.refresh()
        awaitUntil { c.bell.state.value.bell != null }
        val before = fake.requests.count { it.url.encodedPath == "/api/me/notifications" }
        c.libraryChanges.changed("m1", null)
        awaitUntil { fake.requests.count { it.url.encodedPath == "/api/me/notifications" } > before }
    }

    @Test
    fun moreAnswersThanTheServerTakesGoInSeveralRequests() {
        signIn()
        fake.suggestionsFirst = true
        fake.suggestionsPageSize = 6000
        for (i in 1..5001) {
            fake.catalog += Title("x$i", "Title $i", 2000)
            fake.suggestions += FakeSuggestion(i.toLong(), "x$i", "library", status = "completed")
        }
        val vm = SyncViewModel(c.api, c.session, c.network, c.language, c.messages, c.libraryChanges, c.bell)
        awaitUntil(20_000) { vm.state.value.complete && vm.state.value.rows.size == 5001 }
        vm.selectAll()
        vm.sync()
        awaitUntil(20_000) { fake.requests.count { it.url.encodedPath == "/api/me/media/suggestions/apply" } == 2 && !vm.state.value.answering }
        val sent = fake.requests.filter { it.url.encodedPath == "/api/me/media/suggestions/apply" }.map { it.body!!.utf8() }
        assertEquals(5000, Regex("\"id\"").findAll(sent[0]).count())
        assertFalse(sent[0].contains("declineRest"))
        // The last one carries the first connection's "decline the rest".
        assertTrue(sent[1], sent[1].startsWith("""{"accept":[{"id":5001,"version":1}],"declineRest":true"""))
        assertTrue(fake.suggestions.isEmpty())
    }
}
