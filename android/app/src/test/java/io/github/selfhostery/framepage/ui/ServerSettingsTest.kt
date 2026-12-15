package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.assert
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextClearance
import androidx.compose.ui.test.performTextInput
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import java.util.UUID

/**
 * The administrator's Server settings, as the website's page: registration,
 * sign-in protection, the TMDB and MDBList keys; each saved by its button
 * with the administrator's endpoints. The keys are never shown back.
 */
@RunWith(RobolectricTestRunner::class)
class ServerSettingsTest : AppTestBase() {
    private fun field(label: String) = compose.onNode(hasSetTextAction() and hasText(label))

    private fun clickable(label: String) = compose.onNode(hasText(label) and hasClickAction())

    /** The key's card has its form once the server has said no key is set. */
    private fun waitForForm(count: Int) = waitFor("the key's form", 5_000) {
        compose.onAllNodes(hasText("Check and save") and hasClickAction()).fetchSemanticsNodes().size == count
    }

    /** A key of the API Key's shape, made for the test: never a real one. */
    private fun newKey(): String = UUID.randomUUID().toString().replace("-", "")

    private fun openServerSettings() {
        val ada = fake.addAccount("ada@example.com", role = "admin", name = "Ada").also { it.adminView = true }
        launchSignedIn(ada)
        tab("Menu").performClick()
        waitForText("Server settings").performScrollTo().performClick()
        waitForText("Registration")
        // Each card is read on its own and grows when its answer comes: a card above that came late would move
        // the one a test scrolled to and taps, and the tap would miss it. So every card is waited for first.
        waitFor("every card read", 5_000) { !exists("Loading…") && (exists("Closed") || exists("Open")) }
    }

    @Test
    fun registrationIsOpenedWithItsLink() {
        openServerSettings()
        waitForText("Closed")
        waitForText("Nobody can create an account. Open registration to let new people join.")
        compose.onNodeWithContentDescription("Registration").performClick()
        waitForText("Open")
        assertTrue(fake.registrationOpen)
        assertEquals("PUT", fake.lastRequest("/api/admin/registration")?.method)
        compose.onNodeWithContentDescription("The registration link").assert(hasText("${fake.url}register"))
        node("Copy").performClick()
        waitForText("Copied")

        compose.onNodeWithContentDescription("Registration").performClick()
        waitForText("Closed")
        assertFalse(fake.registrationOpen)
        assertFalse(exists("Copy"))
    }

    @Test
    fun signInProtectionIsSavedByItsButton() {
        openServerSettings()
        waitForText("After 5 failed attempts in a row", substring = true)
        field("Failed attempts before a lock").performTextClearance()
        field("Failed attempts before a lock").performTextInput("2")
        clickable("Save").performScrollTo().performClick()
        waitForText("Enter a whole number from 3 to 20.")
        assertEquals(5, fake.maxLoginAttempts)

        field("Failed attempts before a lock").performTextClearance()
        field("Failed attempts before a lock").performTextInput("8")
        waitForText("After 8 failed attempts in a row", substring = true)
        waitForText("at most 32 failed attempts", substring = true)
        clickable("Save").performScrollTo().performClick()
        waitForText("✓ Saved")
        assertEquals(8, fake.maxLoginAttempts)
        assertEquals("PUT", fake.lastRequest("/api/admin/security")?.method)
    }

    @Test
    fun aTmdbKeyIsCheckedSavedReplacedAndDeleted() {
        openServerSettings()
        waitForForm(2)
        val save = compose.onAllNodes(hasText("Check and save") and hasClickAction())[0]
        save.performScrollTo().performClick()
        waitForText("Fill this in.")
        assertNull(fake.lastRequest("/api/admin/tmdb")?.takeIf { it.method == "PUT" })

        fake.keyCheck = "rejected"
        compose.onAllNodes(hasSetTextAction() and hasText("TMDB key"))[0].performTextInput(newKey())
        save.performClick()
        waitForText("TMDB didn’t accept this key. Check that you copied all of it.")
        assertNull(fake.tmdbSettingsKey.last4)

        fake.keyCheck = null
        val key = newKey()
        compose.onAllNodes(hasSetTextAction() and hasText("TMDB key"))[0].performTextClearance()
        compose.onAllNodes(hasSetTextAction() and hasText("TMDB key"))[0].performTextInput(key)
        save.performClick()
        waitForText("✓ Key saved")
        waitForText("✓ Key works · API Key")
        waitForText("••••••••••••" + key.takeLast(4))
        assertEquals(key.takeLast(4), fake.tmdbSettingsKey.last4)
        // The key itself is never shown back.
        assertFalse(exists(key, substring = true))

        compose.onAllNodes(hasText("Replace key") and hasClickAction())[0].performScrollTo().performClick()
        waitForText("Check and save")
        clickable("Cancel").performScrollTo().performClick()
        waitForText("✓ Key works · API Key")

        compose.onAllNodes(hasText("Delete key") and hasClickAction())[0].performScrollTo().performClick()
        waitForText("Delete the TMDB key?")
        waitForText("Everything that needs TMDB stops until a new key is set.")
        clickable("Delete").performScrollTo().performClick()
        waitForText("TMDB key deleted")
        assertEquals("DELETE", fake.lastRequest("/api/admin/tmdb")?.method)
        assertNull(fake.tmdbSettingsKey.last4)
    }

    @Test
    fun anMdblistKeyNotCheckedSaysWhy() {
        fake.tmdbSettingsKey.last4 = "wxyz"
        openServerSettings()
        waitForForm(1)
        fake.keyCheck = "mdblist_unavailable"
        field("MDBList key").performScrollTo().performTextInput(newKey())
        clickable("Check and save").performScrollTo().performClick()
        waitForText("MDBList is not responding right now. The key was not saved: try again in a minute.")
        assertNull(fake.mdblistSettingsKey.last4)
        assertEquals("PUT", fake.lastRequest("/api/admin/mdblist")?.method)
    }

    @Test
    fun theCatalogsKeyLinkOpensServerSettings() {
        val ada = fake.addAccount("ada@example.com", role = "admin", name = "Ada").also { it.adminView = true }
        fake.refreshKeySet = false
        launchSignedIn(ada)
        tab("Menu").performClick()
        compose.onNodeWithContentDescription("Catalog: Movies").performScrollTo().performClick()
        waitForText("Movies and series are paused: there is no TMDB key.", substring = true)
        node("Server settings →").performScrollTo().performClick()
        waitForText("Sign-in protection")
        assertTrue(app.browser.opened.isEmpty())
        node("How the catalog fills up →").performScrollTo().performClick()
        waitForText("Catalog · Movies")
    }

    @Test
    fun aUserHasNoServerSettings() {
        val bob = fake.addAccount("bob@example.com")
        launchSignedIn(bob)
        tab("Menu").performClick()
        waitForText("Settings")
        assertFalse(exists("Server settings"))
        assertTrue(fake.requests.none { it.url.encodedPath.startsWith("/api/admin/") })
    }
}
