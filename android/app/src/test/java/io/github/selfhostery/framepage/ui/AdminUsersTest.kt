package io.github.selfhostery.framepage.ui

import android.content.ClipboardManager
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import androidx.test.core.app.ApplicationProvider
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import io.github.selfhostery.framepage.ui.admin.resetLink
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/**
 * The administration in the menu and the administrator's Users (DESIGN.md,
 * Navigation): only with the administrator's view on; the actions call the
 * administrator's endpoints and show what the server answers.
 */
@RunWith(RobolectricTestRunner::class)
class AdminUsersTest : AppTestBase() {
    private lateinit var ada: FakeFramepage.Account
    private lateinit var bob: FakeFramepage.Account

    private fun accounts(adminView: Boolean = true) {
        ada = fake.addAccount("ada@example.com", role = "admin", name = "Ada").also { it.adminView = adminView }
        bob = fake.addAccount("bob@example.com", name = "Bob", titles = 3)
        fake.addAccount("cat@example.com")
    }

    private fun adminRequests() = fake.requests.filter { it.url.encodedPath.startsWith("/api/admin/") }

    private fun openUsers() {
        accounts()
        launchSignedIn(ada)
        tab("Menu").performClick()
        waitForText("Users").performScrollTo().performClick()
        waitForText("3 users")
    }

    private fun described(text: String) = compose.onNodeWithContentDescription(text)

    @Test
    fun theMenuHasTheAdministrationAsOnTheWebsite() {
        accounts()
        fake.catalog += listOf(Title("m1", "Arrival", 2016), Title("m2", "Past Lives", 2023), Title("s1", "Dark", 2017, type = "series"))
        fake.peopleTotal = 7
        launchSignedIn(ada)
        tab("Menu").performClick()
        waitForText("Administration")
        waitForText("Catalog")
        waitForText("Manga")
        waitForText("Books")
        assertEquals(2, compose.onAllNodesWithText("Soon").fetchSemanticsNodes().size)
        // The counts of the catalog beside its items.
        waitFor("the counts", 5_000) { exists("7") && exists("2") && exists("1") }
        // Movies, People and TV Series and Server settings open the website for now.
        described("Catalog: Movies").performScrollTo().performClick()
        tab("Menu").performClick()
        described("Catalog: People").performScrollTo().performClick()
        tab("Menu").performClick()
        described("Catalog: TV Series").performScrollTo().performClick()
        tab("Menu").performClick()
        waitForText("Server settings").performScrollTo().performClick()
        val base = fake.url.toString()
        assertEquals(listOf("${base}catalog", "${base}catalog/people", "${base}catalog/series", "${base}server"), app.browser.opened.toList())
    }

    @Test
    fun aUserHasNoAdministration() {
        accounts()
        launchSignedIn(bob)
        tab("Menu").performClick()
        waitForText("Settings")
        compose.waitForIdle()
        assertFalse(exists("Administration"))
        assertFalse(exists("Server settings"))
        assertTrue(adminRequests().isEmpty())
    }

    @Test
    fun anAdministratorWithTheViewOffHasNoAdministration() {
        accounts(adminView = false)
        launchSignedIn(ada)
        tab("Menu").performClick()
        waitForText("Settings")
        compose.waitForIdle()
        assertFalse(exists("Administration"))
        assertFalse(exists("Users"))
        assertTrue(adminRequests().isEmpty())
    }

    @Test
    fun listsTheAccountsWithTheSearch() {
        openUsers()
        waitForText("Ada")
        waitForText("Bob")
        waitForText("cat@example.com")
        waitForText("bob@example.com")
        waitForText("3 titles in the library", substring = true)
        waitForText("You")
        waitForText("You can’t delete your own account.")
        // Their own account can't be deleted; an administrator can't be blocked.
        described("Delete Ada").assertIsNotEnabled()
        assertTrue(compose.onAllNodesWithContentDescription("Block Ada").fetchSemanticsNodes().isEmpty())

        described("Search by e-mail or name").performTextInput("bob")
        waitFor("the search", 5_000) { fake.lastRequest("/api/admin/accounts")?.url?.queryParameter("q") == "bob" }
        waitForText("1 user")
        waitUntilGone("cat@example.com")
        waitForText("Bob")
    }

    @Test
    fun blocksAndUnblocksAnAccount() {
        openUsers()
        described("Block Bob").performScrollTo().performClick()
        waitForText("Block Bob?")
        node("Block account").performClick()
        waitForText("Bob is blocked")
        assertTrue(bob.blocked)
        assertEquals("POST", fake.lastRequest("/api/admin/accounts/${bob.id}/block")?.method)
        waitForText("Blocked")

        described("Unblock Bob").performScrollTo().performClick()
        waitForText("Bob is unblocked")
        assertFalse(bob.blocked)
        assertEquals("POST", fake.lastRequest("/api/admin/accounts/${bob.id}/unblock")?.method)
    }

    @Test
    fun deletesAnAccountAfterTheQuestion() {
        openUsers()
        described("Delete Bob").performScrollTo().performClick()
        waitForText("Delete Bob?")
        // Cancel changes nothing.
        node("Cancel").performClick()
        waitUntilGone("Delete Bob?")
        assertTrue(fake.requests.none { it.method == "DELETE" })

        described("Delete Bob").performScrollTo().performClick()
        node("Delete account").performClick()
        waitForText("Bob is deleted")
        assertEquals("DELETE", fake.lastRequest("/api/admin/accounts/${bob.id}")?.method)
        waitForText("2 users")
        assertFalse(exists("bob@example.com"))
    }

    @Test
    fun aRefusedChangeSaysWhy() {
        openUsers()
        // Deleted on the website meanwhile.
        fake.accounts.remove(bob)
        described("Delete Bob").performScrollTo().performClick()
        node("Delete account").performClick()
        waitForText("There is no such account any more.")
        waitForText("2 users")
    }

    @Test
    fun makesAPasswordResetLinkToCopyOrShare() {
        openUsers()
        described("Reset the password of Bob").performScrollTo().performClick()
        waitForText("New password for Bob")
        node("Make a link").performClick()
        waitForText("The link is shown only now.")
        val token = fake.resetTokens[bob.id]!!
        val link = resetLink(fake.url, token)
        assertTrue(link.endsWith("/reset-password#$token"))
        waitForText(link)

        node("Copy").performClick()
        waitForText("✓ Copied")
        val clipboard = ApplicationProvider.getApplicationContext<android.content.Context>().getSystemService(ClipboardManager::class.java)
        assertEquals(link, clipboard.primaryClip?.getItemAt(0)?.text?.toString())

        node("Done").performClick()
        waitUntilGone("The link is shown only now.")
        // The link is forgotten: a second dialog asks again.
        described("Reset the password of Bob").performScrollTo().performClick()
        waitForText("Make a link")
    }

    @Test
    fun switchingTheViewOffLeavesUsersForHome() {
        openUsers()
        described("Admin view").performClick()
        waitFor("the view kept on the server", 5_000) { !ada.adminView }
        waitUntilGone("Search by e-mail or name")
        assertFalse(exists("3 users"))
    }
}
