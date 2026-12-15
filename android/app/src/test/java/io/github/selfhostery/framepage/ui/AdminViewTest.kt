package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * The administrator's view (DESIGN.md, Navigation): the switch beside the bell,
 * for administrators only; off, the app shows exactly what an ordinary user
 * sees (the menu's Administration, search's word about the TMDB key). The
 * choice is the account's on the server.
 */
@RunWith(RobolectricTestRunner::class)
class AdminViewTest : AppTestBase() {
    private fun switch() = compose.onNodeWithContentDescription("Admin view")

    private fun switchShown() = compose.onAllNodesWithContentDescription("Admin view").fetchSemanticsNodes().isNotEmpty()

    private fun openSettings() {
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("Preferences")
    }

    private fun searchWithoutKey() {
        fake.tmdbKey = false
        tab("Search").performClick()
        waitForText("Search movies, series, books and people")
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Birds")
        waitForText("Arrival of the Birds")
        waitFor("the search's answer", 5_000) { fake.requests.any { it.url.encodedPath == "/api/search/sections" } }
        compose.waitForIdle()
    }

    private fun admin(adminView: Boolean = true): FakeFramepage.Account {
        fake.catalog += Title("m9", "Arrival of the Birds", 2019)
        return fake.addAccount("admin@example.com", role = "admin").also { it.adminView = adminView }
    }

    @Test
    fun switchedOffTheAdministratorSeesWhatAUserSees() {
        val a = admin()
        launchSignedIn(a)
        waitFor("the switch", 5_000) { switchShown() }
        switch().assertIsOn()

        switch().performClick()
        waitFor("the view kept on the server", 5_000) { !a.adminView }
        waitForText("Switched to user view: you see the app as a user does")
        switch().assertIsOff()
        assertEquals(a.id, app.container.session.state.value.account?.id)
        assertFalse(app.container.session.state.value.account!!.adminView)

        openSettings()
        waitForText("API & MCP")
        assertFalse(exists("Administration"))
        searchWithoutKey()
        assertFalse(exists("Only the catalog is searched", substring = true))

        // Back on: everything is there again.
        switch().performClick()
        waitFor("the view kept on the server", 5_000) { a.adminView }
        waitForText("Switched to admin view: administration is shown")
        waitForText("Only the catalog is searched", substring = true)
        openSettings()
        waitForText("Administration")
    }

    @Test
    fun aChoiceMadeOnTheWebsiteIsFollowed() {
        val a = admin()
        launchSignedIn(a)
        waitFor("the switch", 5_000) { switchShown() }
        // Switched off on the website; Settings asks for the account again.
        a.adminView = false
        openSettings()
        waitFor("the account read again", 5_000) { app.container.session.state.value.account?.adminView == false }
        waitForText("API & MCP")
        assertFalse(exists("Administration"))
        switch().assertIsOff()
    }

    @Test
    fun settingsOpenedAgainReadsTheAccountAgain() {
        val a = admin()
        launchSignedIn(a)
        openSettings()
        waitForText("Administration")
        tab("Home").performClick()
        // Switched off on the website while the app stayed open.
        a.adminView = false
        openSettings()
        waitFor("the account read again", 5_000) { app.container.session.state.value.account?.adminView == false }
        waitForText("API & MCP")
        assertFalse(exists("Administration"))
    }

    @Test
    fun aRefusedSwitchGoesBackWithAMessage() {
        val a = admin()
        launchSignedIn(a)
        waitFor("the switch", 5_000) { switchShown() }
        fake.meFailsWith = 500
        switch().performClick()
        waitForText("The admin view couldn’t be switched.", substring = true)
        assertFalse(exists("Switched to", substring = true))
        switch().assertIsOn()
        assertTrue(a.adminView)
        assertTrue(app.container.session.state.value.account!!.adminView)
    }

    @Test
    fun aUserHasNoSwitch() {
        fake.catalog += Title("m9", "Arrival of the Birds", 2019)
        launchSignedIn(fake.addAccount("anna@example.com"))
        waitForDescription("Notifications", substring = true)
        assertFalse(switchShown())
        openSettings()
        assertFalse(switchShown())
    }
}
