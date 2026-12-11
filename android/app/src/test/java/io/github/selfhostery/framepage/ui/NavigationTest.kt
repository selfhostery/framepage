package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.testing.FakeFramepage
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** The bottom bar, the menu drawer and the library's sections. */
@RunWith(RobolectricTestRunner::class)
class NavigationTest : AppTestBase() {
    private fun signedIn() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.sampleMovies()
        FakeFramepage.addSampleSeries(fake)
        launchSignedIn(anna)
        waitForDescription("Arrival", substring = true)
    }

    @Test
    fun bottomBarOpensTheLaterScreens() {
        signedIn()
        tab("Home").performClick()
        waitForText("Coming in a later version")
        tab("Search").performClick()
        waitForText("Your server’s catalog first, then TMDB.", substring = true)
        tab("Library").performClick()
        waitForDescription("Arrival", substring = true)
    }

    @Test
    fun menuDrawerHasTheSectionsWithCounts() {
        signedIn()
        tab("Menu").performClick()
        waitForText("TV Series")
        // The counts come from the server when the menu opens.
        waitForText("6")
        waitForText("4")
        assertEquals(2, compose.onAllNodesWithText("Soon").fetchSemanticsNodes().size)

        node("TV Series").performClick()
        waitForDescription("Dark, Watching", substring = true)
        // The section is kept on the phone, so Library opens it next time.
        assertEquals(LibrarySection.SERIES, runBlocking { app.container.prefs.librarySection.first() })

        tab("Menu").performClick()
        waitForText("Movies").performClick()
        waitForDescription("Arrival", substring = true)
        assertEquals(LibrarySection.MOVIES, runBlocking { app.container.prefs.librarySection.first() })
    }

    @Test
    fun mangaAndBooksComeLater() {
        signedIn()
        tab("Menu").performClick()
        waitForText("Manga").performClick()
        waitForText("Manga is coming later.")
    }

    @Test
    fun sectionTitleSwitchesTheSection() {
        signedIn()
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        waitForText("Library")
        choose("TV Series")
        waitForDescription("Dark, Watching", substring = true)
        compose.onNodeWithContentDescription("TV Series, switch the library section").performClick()
        choose("Books")
        waitForText("Books is coming later.")
    }

    @Test
    fun settingsFromTheMenu() {
        signedIn()
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("Preferences")
        waitForText("anna@example.com")
    }

    @Test
    fun aCardOpensTheMoviePageAndBackComesToTheList() {
        signedIn()
        compose.onNodeWithContentDescription("Arrival", substring = true).performClick()
        waitForText("Mine")
        waitForDescription("Status: Watched. Change")
        compose.onNodeWithContentDescription("Back").performClick()
        waitForDescription("Past Lives", substring = true)
    }
}
