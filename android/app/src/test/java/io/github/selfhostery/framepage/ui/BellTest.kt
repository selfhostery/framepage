package io.github.selfhostery.framepage.ui

import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onAllNodesWithTag
import androidx.compose.ui.test.onRoot
import io.github.selfhostery.framepage.ui.bell.BELL_BADGE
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
import org.robolectric.annotation.Config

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
    fun aBigCountStaysWholeOnTheScreen() {
        // 120 titles: the badge says "99+", and all of it is on the screen, also beside the administrator's view switch.
        for (i in 1..120) fake.suggestions += FakeSuggestion(100L + i, "x$i", "library", status = "completed")
        val admin = anna().copy(role = "admin")
        fake.accounts[0] = admin
        launchSignedIn(admin)
        waitForDescription("Notifications, 120 waiting")
        for (screen in listOf("Home", "Library", "Search")) {
            tab(screen).performClick()
            waitFor("the badge", 5_000) { compose.onAllNodesWithTag(BELL_BADGE, useUnmergedTree = true).fetchSemanticsNodes().isNotEmpty() }
            // Not boundsInRoot: it is clipped to the screen, so it would hide the overflow.
            val badge = compose.onAllNodesWithTag(BELL_BADGE, useUnmergedTree = true)[0].fetchSemanticsNode()
            val right = badge.positionInRoot.x + badge.size.width
            val screenWidth = compose.onRoot().fetchSemanticsNode().size.width
            assertTrue("$screen: the badge ends at $right, the screen at $screenWidth", right <= screenWidth)
            // It ends inside the bell's own button, so a wider count grows toward the left.
            val bell = compose.onAllNodesWithContentDescription("Notifications, 120 waiting")[0].fetchSemanticsNode()
            assertTrue("$screen: the badge ends at $right, the bell at ${bell.positionInRoot.x + bell.size.width}", right <= bell.positionInRoot.x + bell.size.width)
        }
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
    fun anImportReadyRowOpensTheImportPageInTheBrowser() {
        fake.notifications += FakeNotification(7, "import_ready", account = "example_user", accountId = 42, titles = 1)
        launchSignedIn(anna())
        waitForDescription("Notifications, 1 waiting")
        openBell()
        waitForText("Plex is read: example_user")
        waitForText("1 title is ready to import.")
        tap("Plex is read: example_user")
        waitFor("the browser", 5_000) { app.browser.opened.isNotEmpty() }
        assertEquals(fake.url.resolve("media/import/42").toString(), app.browser.opened.last())
    }

    @Test
    fun theImportReadyCountIsSaidInThePlural() {
        fake.notifications += FakeNotification(7, "import_ready", account = "example_user", accountId = 42, titles = 1234)
        launchSignedIn(anna())
        openBell()
        waitForText("1234 titles are ready to import.")
    }

    @Test
    fun aKindOfANewerServerIsNeitherShownNorCounted() {
        suggestTwoTitles()
        fake.notifications += FakeNotification(7, "import_ready", account = "example_user", accountId = 42, titles = 3)
        fake.notifications += FakeNotification(8, "from_the_future")
        launchSignedIn(anna())
        // 2 titles with suggestions and one import_ready: the unknown kind adds nothing.
        waitForDescription("Notifications, 3 waiting")
        openBell()
        waitForText("Plex is read: example_user")
        waitForText("Plex: 2 titles with suggestions")
    }

    @Test
    fun onlyAnUnknownKindLeavesTheBellEmpty() {
        fake.notifications += FakeNotification(8, "from_the_future")
        launchSignedIn(anna())
        openBell()
        waitForText("Nothing is waiting for you.")
        waitForText("None")
    }

    @Test
    @Config(qualifiers = "ru-w320dp-h891dp-port")
    fun theImportReadyRowIsInRussian() {
        app.language.tag = "ru"
        fake.notifications += FakeNotification(7, "import_ready", account = "example_user", accountId = 42, titles = 5)
        launchSignedIn(anna())
        waitFor("the bell", 5_000) { compose.onAllNodesWithContentDescription("Уведомления", substring = true).fetchSemanticsNodes().isNotEmpty() }
        compose.onAllNodesWithContentDescription("Уведомления", substring = true)[0].performClick()
        waitForText("Plex прочитан: example_user")
        waitForText("5 тайтлов готовы к импорту.")
    }

    @Test
    @Config(qualifiers = "de-w320dp-h891dp-port")
    fun theImportReadyRowIsInGerman() {
        app.language.tag = "de"
        fake.notifications += FakeNotification(7, "import_ready", account = "example_user", accountId = 42, titles = 5)
        launchSignedIn(anna())
        waitFor("the bell", 5_000) { compose.onAllNodesWithContentDescription("Benachrichtigungen", substring = true).fetchSemanticsNodes().isNotEmpty() }
        compose.onAllNodesWithContentDescription("Benachrichtigungen", substring = true)[0].performClick()
        waitForText("Plex ist eingelesen: example_user")
        waitForText("5 Titel sind bereit zum Importieren.")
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
