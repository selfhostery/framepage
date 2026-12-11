package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeDown
import io.github.selfhostery.framepage.testing.FakeFramepage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** Library → Movies: the list with its status, category, server and sort filters, empty and error states. */
@RunWith(RobolectricTestRunner::class)
class MoviesTest : AppTestBase() {
    private fun shown(title: String) =
        compose.onAllNodesWithContentDescription(title, substring = true).fetchSemanticsNodes().isNotEmpty()

    private fun lastList() = fake.lastRequest("/api/library")!!.url

    private fun signedIn(hasServers: Boolean = false) {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.sampleMovies()
        fake.hasServers = hasServers
        launchInLibrary(anna)
        waitForDescription("Arrival", substring = true)
    }

    @Test
    fun statusChipsWithCountsFilterTheList() {
        signedIn()
        waitForText("All  6")
        waitForText("Plan to watch  2")
        waitForText("Watching  1")
        waitForText("Watched  2")
        waitForText("Dropped  1")

        node("Watched  2").performClick()
        waitFor("the list to change", 5_000) { lastList().queryParameter("status") == "completed" }
        waitFor("the list to change", 5_000) { !shown("Past Lives") }
        assertTrue(shown("Arrival") && shown("Spirited Away"))
    }

    @Test
    fun aCardSaysWhatItShows() {
        signedIn()
        waitForDescription("Spirited Away, 2001, Watched, my rating 10, on your server")
        waitForDescription("Cats, 2019, Dropped, my rating 2.5")
    }

    @Test
    fun categoryFilterStartsFromEveryStatus() {
        signedIn()
        node("Dropped  1").performClick()
        waitFor("the list to change", 5_000) { lastList().queryParameter("status") == "dropped" }
        compose.onNodeWithContentDescription("Filter by category: Category").performClick()
        waitForText("Anime")
        waitForText("1 title")
        choose("Anime")
        waitFor("the list to change", 5_000) { lastList().queryParameter("category") == "anime" }
        assertEquals("all", lastList().queryParameter("status"))
        waitFor("the list to change", 5_000) { shown("Spirited Away") && !shown("Arrival") }
        waitForText("All  1")
    }

    @Test
    fun sortIsAskedFromTheServer() {
        signedIn()
        compose.onNodeWithContentDescription("Sort: Recently added").performClick()
        choose("By title")
        waitFor("the list to change", 5_000) { lastList().queryParameter("sort") == "title" }
        compose.onNodeWithContentDescription("Sort: By title").assertExists()
    }

    @Test
    fun serverFilterOnlyWithAServer() {
        signedIn(hasServers = false)
        assertFalse(compose.onAllNodesWithContentDescription("Media server", substring = true).fetchSemanticsNodes().isNotEmpty())
    }

    @Test
    fun serverFilterNarrowsTheList() {
        signedIn(hasServers = true)
        compose.onNodeWithContentDescription("Media server: Any server").performClick()
        choose("On my server")
        waitFor("the list to change", 5_000) { lastList().queryParameter("onServer") == "yes" }
        waitFor("the list to change", 5_000) { shown("Oppenheimer") && !shown("Arrival") }
    }

    @Test
    fun nothingForTheFiltersOffersShowAll() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.sampleMovies().filter { it.status != "watching" }
        launchInLibrary(anna)
        waitForText("Watching  0").performClick()
        waitForText("No movies match these filters.")
        node("Show all").performClick()
        waitFor("the list to change", 5_000) { lastList().queryParameter("status") == "all" }
        waitForDescription("Arrival", substring = true)
    }

    @Test
    fun emptyList() {
        launchInLibrary(fake.addAccount("anna@example.com"))
        waitForText("Your library is empty")
        // Movies added on the website meanwhile come with a pull.
        fake.movies += FakeFramepage.sampleMovies()
        compose.onRoot().performTouchInput { swipeDown(startY = height * 0.35f, endY = height * 0.8f) }
        waitForDescription("Arrival", substring = true)
    }

    @Test
    fun serverDownShowsErrorAndRetry() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.sampleMovies()
        app.serverDown = true
        launchInLibrary(anna)
        waitForText("Can’t reach your server")
        app.serverDown = false
        node("Try again").performClick()
        waitForDescription("Arrival", substring = true)
    }

    @Test
    fun offlineShowsNoConnection() {
        val anna = fake.addAccount("anna@example.com")
        app.serverDown = true
        app.network.online = false
        launchInLibrary(anna)
        waitForText("No connection", timeoutMs = 15_000)
    }

    @Test
    fun pullToRefreshKeepsTheListWhenItFails() {
        signedIn()
        app.serverDown = true
        compose.onNodeWithContentDescription("Arrival", substring = true).performTouchInput { swipeDown() }
        waitForText("The list is as it was.", substring = true, timeoutMs = 15_000)
        assertTrue(shown("Arrival"))
    }

    @Test
    fun pullToRefreshLoadsAgain() {
        signedIn()
        fake.movies += FakeFramepage.Movie("m7", "Dune: Part Two", 2024, "planning", addedOrder = 7)
        compose.onNodeWithContentDescription("Arrival", substring = true).performTouchInput { swipeDown() }
        waitForDescription("Dune: Part Two", substring = true)
    }
}
