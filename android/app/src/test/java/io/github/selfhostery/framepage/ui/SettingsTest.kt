package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import io.github.selfhostery.framepage.data.ServerAddress
import io.github.selfhostery.framepage.data.ThemeMode
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** Settings: the account, the phone's language and theme, the website's pages, TMDB's notice. */
@RunWith(RobolectricTestRunner::class)
class SettingsTest : AppTestBase() {
    private fun openSettings(role: String = "user", name: String = "") {
        launchSignedIn(fake.addAccount("anna@example.com", role = role, name = name))
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("Preferences")
    }

    @Test
    fun showsTheAccountAndTheServer() {
        openSettings(name = "Anna K.")
        waitForText("Anna K.")
        waitForText("anna@example.com")
        waitForText(ServerAddress.display(fake.url), substring = true)
        waitForText("This product uses the TMDB API but is not endorsed or certified by TMDB.", substring = true)
    }

    @Test
    fun websitePagesOpenInTheBrowser() {
        openSettings()
        node("Password").performScrollTo().performClick()
        node("Media servers").performScrollTo().performClick()
        node("API & MCP").performScrollTo().performClick()
        val base = fake.url.toString()
        assertEquals(listOf("${base}settings/security", "${base}settings/media", "${base}settings/api"), app.browser.opened.toList())
        // Administration is for administrators only.
        assertFalse(exists("Administration"))
    }

    @Test
    fun administrationIsInTheMenuNotInSettings() {
        openSettings(role = "admin")
        waitForText("API & MCP")
        assertFalse(exists("Users, catalog, server settings"))
        // The menu's group (the drawer is composed while closed too).
        waitForText("Administration")
    }

    @Test
    fun roleIsReadAgainFromTheServer() {
        // Signed in as a user; the administrator made the account an administrator since.
        val anna = fake.addAccount("anna@example.com")
        launchSignedIn(anna)
        fake.accounts[0] = anna.copy(role = "admin")
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        // The menu has the Administration group now.
        waitForText("Administration")
    }

    @Test
    fun themeIsKeptOnThePhone() {
        openSettings()
        node("Theme").performClick()
        waitForText("Follows your phone")
        choose("Dark")
        waitFor("the dark theme kept", 5_000) { runBlocking { app.container.prefs.theme.first() } == ThemeMode.DARK }
        waitForText("Dark")
    }

    @Test
    fun languageIsChosenOnThePhone() {
        openSettings()
        waitForText("System default (English)")
        node("Language").performClick()
        choose("Русский")
        assertEquals("ru", app.language.tag)
        node("Language").performClick()
        choose("Deutsch")
        assertEquals("de", app.language.tag)
        node("Language").performClick()
        choose("System default")
        assertEquals(null, app.language.tag)
    }
}
