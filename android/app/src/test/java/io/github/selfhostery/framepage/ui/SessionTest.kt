package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeDown
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.testing.FakeFramepage
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** The session ending on the server, signing in again, and signing out. */
@RunWith(RobolectricTestRunner::class)
class SessionTest : AppTestBase() {
    private fun field(label: String) = compose.onNode(hasSetTextAction() and hasText(label))

    private fun lastOf(text: String) = compose.onAllNodesWithText(text).let { it[it.fetchSemanticsNodes().size - 1] }

    @Test
    fun expiredSessionSignsInAgainAndComesBack() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.sampleMovies()
        launchInLibrary(anna)
        waitForDescription("Arrival", substring = true)
        // Go to a filter, so "the same screen" is more than the start.
        waitForText("Plan to watch", substring = true).performClick()
        // The planning list has come: Arrival, watched, is not in it.
        waitFor("the planning list", 5_000) {
            compose.onAllNodesWithContentDescription("Arrival", substring = true).fetchSemanticsNodes().isEmpty()
        }
        waitForDescription("Past Lives", substring = true)

        fake.endAllSessions()
        compose.onNodeWithContentDescription("Past Lives", substring = true).performTouchInput { swipeDown() }

        waitForText("Signed out")
        waitForText("has ended", substring = true)
        val oldToken = app.container.session.state.value.token
        lastOf("Sign in").performClick()

        waitForText("Your session on this server has ended", substring = true)
        // The e-mail is filled in; only the password is asked.
        assertTrue(exists("anna@example.com"))
        field("Password").performTextReplacement(anna.password)
        lastOf("Sign in").performClick()

        // Back on Library with the filter it had, loaded with the new key.
        waitUntilGone("Your session on this server has ended")
        // (Home, kept underneath, loads its own lists again too.)
        waitFor("the list loaded with the new key", 5_000) {
            val token = app.container.session.state.value.token
            token != oldToken && fake.requests.any {
                it.url.encodedPath == "/api/library" && it.url.queryParameter("status") == "planning" && it.headers["Authorization"] == "Bearer $token"
            }
        }
        waitForDescription("Past Lives", substring = true)
    }

    @Test
    fun signOutEndsTheSessionAndForgetsTheKey() {
        val anna = fake.addAccount("anna@example.com")
        launchSignedIn(anna)
        val token = app.container.session.state.value.token
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("From ${ServerAddress.display(fake.url)} on this phone").performScrollTo().performClick()

        waitForText("Sign out?")
        lastOf("Sign out").performClick()

        // Back on the sign-in screen of the same server, with the e-mail kept.
        waitForText("Change")
        assertTrue(exists("anna@example.com"))
        val logout = fake.lastRequest("/api/auth/logout")!!
        assertEquals("Bearer $token", logout.headers["Authorization"])
        assertTrue(logout.headers["Content-Type"]!!.startsWith("application/json"))
        assertNull(app.container.session.state.value.token)
    }

    @Test
    fun signOutWithoutConnectionStillForgetsTheKey() {
        val anna = fake.addAccount("anna@example.com")
        launchSignedIn(anna)
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("on this phone", substring = true).performScrollTo().performClick()
        waitForText("Sign out?")
        app.serverDown = true
        app.network.online = false
        lastOf("Sign out").performClick()
        waitForText("Change", timeoutMs = 15_000)
        assertNull(app.container.session.state.value.token)
    }
}
