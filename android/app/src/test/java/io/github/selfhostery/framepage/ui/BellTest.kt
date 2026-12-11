package io.github.selfhostery.framepage.ui

import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeNotification
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeSuggestion
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** The bell: its count on the main screens, kept up to date, and its list. */
@RunWith(RobolectricTestRunner::class)
class BellTest : AppTestBase() {
    private fun anna(): FakeFramepage.Account {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.sampleMovies()
        fake.catalog += Title("m7", "Inception", 2010)
        fake.plexLinked = true
        return anna
    }

    private fun suggestTwoTitles() {
        fake.suggestions += FakeSuggestion(21, "m7", "library", status = "completed")
        fake.suggestions += FakeSuggestion(22, "m3", "library", status = "completed")
    }

    private fun bellRequests() = fake.requests.count { it.url.encodedPath == "/api/me/notifications" }

    private fun openBell() {
        waitForDescription("Notifications", substring = true)
        compose.onAllNodesWithContentDescription("Notifications", substring = true)[0].performClick()
    }

    /** Taps an item of the bell's sheet by its click action (the sheet may still be sliding in). */
    private fun tap(text: String) {
        waitForText(text)
        compose.onAllNodesWithText(text)[0].performSemanticsAction(SemanticsActions.OnClick)
    }

    @Test
    fun theBellCountsTheTitlesWithSuggestionsOnEveryMainScreen() {
        suggestTwoTitles()
        // A rating of a title already counted adds no title.
        fake.suggestions += FakeSuggestion(23, "m3", "rating", rating = 8.0)
        launchSignedIn(anna())
        waitForDescription("Notifications, 2 waiting")
        assertTrue(fake.lastRequest("/api/me/notifications")!!.url.queryParameter("lang") != null)
        for (screen in listOf("Library", "Search")) {
            tab(screen).performClick()
            waitForDescription("Notifications, 2 waiting")
        }
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("Preferences")
        waitForDescription("Notifications, 2 waiting")
    }

    @Test
    fun theListOpensTheSyncScreenAndTheNewestTitles() {
        suggestTwoTitles()
        launchSignedIn(anna())
        openBell()
        waitForText("Waiting for you")
        waitForText("Plex: 2 titles with suggestions")
        waitForText("Inception")
        waitForText("Past Lives")
        tap("Plex: 2 titles with suggestions")
        waitForText("Sync with Plex")
        waitForText("Inception (2010)")
    }

    @Test
    fun aTitleOfTheListOpensItsPage() {
        suggestTwoTitles()
        launchSignedIn(anna())
        openBell()
        tap("Inception")
        waitForText("You watched it on Example Home. Add it as Watched?")
    }

    @Test
    fun theCountFollowsTheAppComingBack() {
        launchSignedIn(anna(), lifecycle = true)
        waitForDescription("Notifications")
        compose.waitForIdle()
        assertTrue(compose.onAllNodesWithContentDescription("Notifications, ", substring = true).fetchSemanticsNodes().isEmpty())
        val before = bellRequests()

        fake.suggestions += FakeSuggestion(21, "m7", "library", status = "completed")
        compose.runOnIdle {
            lifecycle.background()
            lifecycle.foreground()
        }
        waitForDescription("Notifications, 1 waiting")
        assertTrue(bellRequests() > before)
    }

    @Test
    fun theCountFollowsAnAnswerOnATitlePage() {
        fake.suggestions += FakeSuggestion(21, "m7", "library", status = "completed")
        launchSignedIn(anna())
        waitForDescription("Notifications, 1 waiting")
        openBell()
        tap("Inception")
        waitForText("Accept")
        compose.onAllNodesWithText("Accept")[0].performSemanticsAction(SemanticsActions.OnClick)
        waitForText("Accepted.")
        compose.onAllNodesWithContentDescription("Back")[0].performClick()
        waitForDescription("Notifications")
        waitFor("the bell without a count", 5_000) {
            compose.onAllNodesWithContentDescription("Notifications, ", substring = true).fetchSemanticsNodes().isEmpty()
        }
    }

    @Test
    fun withoutPlexNothingIsWaiting() {
        val anna = anna()
        fake.plexLinked = false
        launchSignedIn(anna)
        openBell()
        waitForText("Nothing is waiting for you.")
        waitForText("None")
    }

    @Test
    fun theProblemsOfServersOpenTheWebsitesMediaServers() {
        fake.notifications += FakeNotification(8, "server_down", server = "Example Cabin")
        fake.notifications += FakeNotification(9, "plex_signin", account = "example_user")
        launchSignedIn(anna())
        waitForDescription("Notifications, 2 waiting")
        openBell()
        waitForText("Plex signed you out")
        waitForText("Plex no longer accepts Framepage’s sign-in for example_user. Connect it again in your settings.")
        tap("Example Cabin can’t be reached")
        waitFor("the browser", 5_000) { app.browser.opened.isNotEmpty() }
        assertEquals(fake.url.resolve("settings/media").toString(), app.browser.opened.last())
    }

    @Test
    fun theFirstSyncSaysItIsReady() {
        suggestTwoTitles()
        fake.suggestionsFirst = true
        fake.notifications += FakeNotification(7, "sync_ready")
        launchSignedIn(anna())
        openBell()
        waitForText("Your Plex is read")
        waitForText("2 titles have suggestions from your first sync. Review them.")
        // Instead of the count and the titles.
        assertTrue(!exists("Plex: 2 titles with suggestions"))
        tap("Your Plex is read")
        waitForText("Rows you leave unticked are declined", substring = true)
    }

    @Test
    fun aBellThatFailsOffersTryAgain() {
        suggestTwoTitles()
        fake.bellFailsWith = 500
        launchSignedIn(anna())
        openBell()
        waitForText("Couldn’t load what is waiting for you.")
        fake.bellFailsWith = null
        tap("Try again")
        waitForText("Plex: 2 titles with suggestions")
    }
}
