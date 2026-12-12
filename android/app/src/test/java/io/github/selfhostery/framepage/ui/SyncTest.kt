package io.github.selfhostery.framepage.ui

import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextInput
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeSuggestion
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** The sync screen: the suggestions in groups, the ticks, Sync, Decline, Decline all, the filters. */
@RunWith(RobolectricTestRunner::class)
class SyncTest : AppTestBase() {
    /** Inception to add, Past Lives Plan to watch → Watched, Arrival's rating 9 → 8, Dark (a series) to add. */
    private fun openSync(types: List<String> = listOf("movie", "series")) {
        val anna = fake.addAccount("anna@example.com")
        anna.libraryTypes = types
        fake.movies += FakeFramepage.sampleMovies()
        fake.catalog += Title("m7", "Inception", 2010)
        fake.catalog += Title("s9", "Dark", 2017, type = "series")
        fake.plexLinked = true
        fake.suggestions += FakeSuggestion(21, "m7", "library", status = "completed")
        fake.suggestions += FakeSuggestion(22, "m3", "library", status = "completed")
        fake.suggestions += FakeSuggestion(23, "m1", "rating", rating = 8.0)
        fake.suggestions += FakeSuggestion(24, "s9", "library", status = "watching", library = "TV Shows")
        launchSignedIn(anna)
        waitForDescription("Notifications", substring = true)
        compose.onAllNodesWithContentDescription("Notifications", substring = true)[0].performClick()
        waitForText("Waiting for you")
        waitForText("Plex: ", substring = true)
        compose.onAllNodesWithText("Plex: ", substring = true)[0].performSemanticsAction(SemanticsActions.OnClick)
        waitForText("Sync with Plex")
    }

    private fun applied() = fake.lastRequest("/api/me/media/suggestions/apply")?.body?.utf8()

    /** Scrolls the list to [text]: a row below the screen is not composed until then. */
    private fun scrollTo(text: String) {
        waitFor("the list", 5_000) { compose.onAllNodes(hasScrollToIndexAction()).fetchSemanticsNodes().isNotEmpty() }
        waitFor("text \"$text\" in the list", 5_000) {
            runCatching { compose.onNode(hasScrollToIndexAction()).performScrollToNode(hasText(text)) }.isSuccess
        }
        waitForText(text)
    }

    private fun tick(row: String) {
        scrollTo(row)
        waitForText(row).performScrollTo().performClick()
    }

    private fun syncButton() = compose.onAllNodesWithText("Sync")[0]

    @Test
    fun listsTheSuggestionsInGroupsWithWhatTheyChange() {
        openSync()
        waitForText("Inception (2010)")
        waitForText("Add to your library")
        waitForText("4 of 4 suggestions shown · 4 titles")
        waitForText("What happened in Plex since you last looked", substring = true)
        assertTrue(exists("Not in your library"))
        assertTrue(exists("Dark (2017)"))
        scrollTo("Status")
        scrollTo("Past Lives (2023)")
        scrollTo("Ratings")
        scrollTo("Arrival (2016)")
        waitForText("Different here")
        waitForText("Nothing selected")
        waitForText("Unticked rows stay open")
    }

    @Test
    fun everyPageIsRead() {
        fake.suggestionsPageSize = 2
        openSync()
        waitFor("every page", 10_000) { fake.requests.count { it.url.encodedPath == "/api/me/media/suggestions" } >= 2 }
        scrollTo("Arrival (2016)")
        val pages = fake.requests.filter { it.url.encodedPath == "/api/me/media/suggestions" }
        assertEquals(listOf("0", "2"), pages.map { it.url.queryParameter("offset") })
        // The next pages are read as of the first one's moment.
        assertEquals(fake.asOf, pages.last().url.queryParameter("asOf"))
    }

    @Test
    fun syncAcceptsTheTickedRowsAndTheListsFollow() {
        openSync()
        tick("Inception (2010)")
        waitForText("Add 1")
        tick("Arrival (2016)")
        waitForText("Add 1, ratings 1")
        syncButton().performClick()
        waitForText("Synced: added 1, rated 1.")
        // The library changes go before the ratings.
        assertEquals("""{"accept":[{"id":21,"version":1},{"id":23,"version":1}]}""", applied())
        assertEquals("completed", fake.movies.first { it.id == "m7" }.status)
        assertEquals(8.0, fake.movies.first { it.id == "m1" }.rating)
        waitUntilGone("Inception (2010)")
        scrollTo("2 of 2 suggestions shown · 2 titles")
        // The bell follows.
        compose.onNodeWithContentDescription("Back").performClick()
        waitForDescription("Notifications, 2 waiting")
    }

    @Test
    fun declineTheTickedRows() {
        openSync()
        tick("Dark (2017)")
        waitForText("Add 1")
        compose.onAllNodesWithText("Decline")[0].performClick()
        waitForText("Declined 1. It comes back only if something new happens in Plex.")
        assertEquals("""{"decline":[{"id":24,"version":1}]}""", applied())
        waitUntilGone("Dark (2017)")
        assertFalse(fake.movies.any { it.id == "s9" })
    }

    @Test
    fun aGroupIsTickedAtOnce() {
        openSync()
        waitForText("Inception (2010)")
        compose.onNodeWithContentDescription("Select the group Add to your library").performClick()
        waitForText("Add 2")
        waitForText("2 of 2 selected")
        compose.onNodeWithContentDescription("Select the group Add to your library").assertIsOn()
        compose.onNodeWithContentDescription("Select the group Add to your library").performClick()
        waitForText("Nothing selected")
        compose.onNodeWithContentDescription("Select the group Add to your library").assertIsOff()
        // Select all and Clear all in ⋮.
        compose.onNodeWithContentDescription("More options").performClick()
        waitForText("Select all").performClick()
        waitForText("Add 2, change 1, ratings 1")
        compose.onNodeWithContentDescription("More options").performClick()
        waitForText("Clear all").performClick()
        waitForText("Nothing selected")
    }

    @Test
    fun declineAllAsksFirst() {
        openSync()
        waitForText("Inception (2010)")
        compose.onNodeWithContentDescription("More options").performClick()
        waitForText("Decline all…").performClick()
        waitForText("Decline all 4 suggestions?")
        compose.onAllNodesWithText("Decline all")[0].performClick()
        waitForText("All suggestions declined.")
        waitForText("Nothing is waiting")
        val body = applied()!!
        assertTrue(body, body.contains("\"declineRest\":true") && body.contains("\"asOf\":\"${fake.asOf}\""))
        assertTrue(fake.suggestions.isEmpty())
    }

    @Test
    fun theFirstSyncDeclinesWhatIsLeftUnticked() {
        fake.suggestionsFirst = true
        openSync()
        waitForText("Rows you leave unticked are declined", substring = true)
        waitForText("4 unticked will be declined")
        tick("Inception (2010)")
        waitForText("3 unticked will be declined")
        syncButton().performClick()
        waitForText("Synced: added 1, 3 declined.")
        val body = applied()!!
        assertTrue(body, body.startsWith("""{"accept":[{"id":21,"version":1}],"declineRest":true"""))
        waitForText("Nothing is waiting")
    }

    @Test
    fun aRefusedAnswerPutsTheRowsBack() {
        openSync()
        tick("Inception (2010)")
        waitForText("Add 1")
        fake.applyFailsWith = 500
        syncButton().performClick()
        waitForText("The server couldn’t do it. Try again in a moment.")
        waitForText("Inception (2010)")
        waitForText("Add 1")
        assertFalse(fake.movies.any { it.id == "m7" })
        assertTrue(fake.suggestions.any { it.id == 21L })
    }

    @Test
    fun aRowOpensItsTitle() {
        openSync()
        waitForText("Inception (2010)")
        compose.onNodeWithContentDescription("Open Inception (2010)").performClick()
        waitForText("You watched it on Example Home. Add it as Watched?")
        // Answered on the title's page: the screen kept underneath reads its list again.
        waitForText("No thanks").performScrollTo().performClick()
        waitForText("Declined. It comes back only if something new happens in Plex.")
        compose.onNodeWithContentDescription("Back").performClick()
        waitForText("Sync with Plex")
        waitUntilGone("Inception (2010)")
        waitForText("Dark (2017)")
    }

    @Test
    fun theFiltersAskTheServer() {
        openSync()
        waitForText("Inception (2010)")
        compose.onAllNodesWithText("Series")[0].performClick()
        waitUntilGone("Inception (2010)")
        waitForText("Dark (2017)")
        assertEquals("series", fake.requests.last { it.url.encodedPath == "/api/me/media/suggestions" }.url.queryParameter("type"))
        compose.onAllNodesWithText("All")[0].performClick()
        waitForText("Inception (2010)")

        compose.onNodeWithContentDescription("Plex library: All Plex libraries").performClick()
        choose("TV Shows")
        waitUntilGone("Inception (2010)")
        waitForText("Dark (2017)")
        val last = fake.requests.last { it.url.encodedPath == "/api/me/media/suggestions" }.url
        assertEquals("3", last.queryParameter("server"))
        assertEquals("2", last.queryParameter("library"))
        waitForDescription("Server: Example Home")

        compose.onNodeWithContentDescription("Server: Example Home").performClick()
        choose("All servers")
        waitForText("Inception (2010)")
        compose.onNodeWithContentDescription("Search titles").performTextInput("ark")
        waitUntilGone("Inception (2010)")
        waitForText("Dark (2017)")
        assertEquals("ark", fake.requests.last { it.url.encodedPath == "/api/me/media/suggestions" }.url.queryParameter("q"))
    }

    @Test
    fun oneLibraryTypeHasNoTypeChoiceAndOnlyItsLibraries() {
        openSync(types = listOf("movie"))
        waitForText("Inception (2010)")
        assertFalse(exists("Dark (2017)"))
        assertFalse(exists("All"))
        // The filters come with the servers, read after the suggestions.
        waitForDescription("Plex library: All Plex libraries")
        compose.onNodeWithContentDescription("Plex library: All Plex libraries").performClick()
        choose("Movies")
        assertFalse(exists("TV Shows"))
    }

    @Test
    fun anEmptyListSaysSo() {
        openSync()
        waitForText("Inception (2010)")
        compose.onNodeWithContentDescription("More options").performClick()
        waitForText("Decline all…").performClick()
        compose.onAllNodesWithText("Decline all")[0].performClick()
        waitForText("Nothing is waiting")
        waitForText("New plays and ratings in Plex show up here within a few minutes.")
    }

    @Test
    fun aListThatFailsOffersTryAgain() {
        fake.suggestionsFailWith = 500
        openSync()
        waitForText("Something went wrong")
        fake.suggestionsFailWith = null
        waitForText("Try again").performClick()
        waitForText("Inception (2010)")
    }

    @Test
    fun withoutANetworkTheScreenSaysSo() {
        openSync()
        waitForText("Inception (2010)")
        app.network.online = false
        fake.stop()
        compose.onAllNodesWithText("Series")[0].performClick()
        waitForText("No connection")
    }

    @Test
    fun plexStillReadSaysSo() {
        openSync()
        waitForText("Inception (2010)")
        fake.suggestionsReading = true
        compose.onAllNodesWithText("Series")[0].performClick()
        waitForText("Plex is still being read")
        waitForText("See the progress in the browser").performClick()
        waitFor("the browser", 5_000) { app.browser.opened.isNotEmpty() }
        assertEquals(fake.url.resolve("settings/media").toString(), app.browser.opened.last())
    }
}
