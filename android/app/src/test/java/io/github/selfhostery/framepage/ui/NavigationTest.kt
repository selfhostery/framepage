package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.activity.compose.LocalOnBackPressedDispatcherOwner
import androidx.activity.OnBackPressedDispatcher
import io.github.selfhostery.framepage.data.LibrarySection
import io.github.selfhostery.framepage.testing.FakeFramepage
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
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
        launchInLibrary(anna)
        waitForDescription("Arrival", substring = true)
    }

    @Test
    fun bottomBarOpensTheScreens() {
        signedIn()
        tab("Home").performClick()
        waitForText("Continue watching")
        tab("Search").performClick()
        waitForText("The best match first, then a section per type", substring = true)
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
        // Manga and Books are not in a library (they come later): the menu has no item for them.
        assertFalse(exists("Manga"))
        assertFalse(exists("Books"))
        assertFalse(exists("Soon"))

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
    fun sectionTitleSwitchesTheSection() {
        signedIn()
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        waitForText("Library")
        choose("TV Series")
        waitForDescription("Dark, Watching", substring = true)
        compose.onNodeWithContentDescription("TV Series, switch the library section").performClick()
        waitForText("Movies")
        assertFalse(exists("Manga"))
        assertFalse(exists("Books"))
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

    @Test
    fun theSystemBackComesFromThePageToTheList() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.sampleMovies()
        var dispatcher: OnBackPressedDispatcher? = null
        runBlocking {
            app.container.session.load()
            app.container.session.setServer(fake.url)
            val me = io.github.selfhostery.framepage.data.api.Account(
                anna.id, anna.email, anna.name, anna.role, anna.libraryTypes, anna.libraryTypesChosen,
            )
            app.container.session.signedIn(fake.url, fake.sessionFor(anna), me, anna.email)
        }
        compose.setContent {
            dispatcher = LocalOnBackPressedDispatcherOwner.current?.onBackPressedDispatcher
            FramepageApp(app.container)
        }
        tab("Library").performClick()
        waitForDescription("Arrival", substring = true)
        compose.onNodeWithContentDescription("Arrival", substring = true).performClick()
        waitForText("Mine")
        compose.runOnUiThread { dispatcher!!.onBackPressed() }
        waitForDescription("Past Lives", substring = true)
    }
}
