package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import io.github.selfhostery.framepage.testing.FakeFramepage
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * Tracked types: a type turned off is gone from the menu, the Library, Search
 * and Home, and a title of it has no Mine; "What do you want to track?" for a
 * new account; Settings → Tracking with at least one type on.
 */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "w411dp-h891dp")
class TrackedTypesTest : AppTestBase() {
    private fun box(label: String) = compose.onNode(hasText(label) and isToggleable())

    private fun signedIn(types: List<String> = listOf("movie", "series"), chosen: Boolean = true): FakeFramepage.Account {
        val anna = fake.addAccount("anna@example.com")
        anna.trackedTypes = types
        anna.trackedTypesChosen = chosen
        fake.movies += FakeFramepage.sampleMovies()
        FakeFramepage.addSampleSeries(fake)
        launchSignedIn(anna)
        return anna
    }

    private fun seriesLists() = fake.requests.filter { it.url.encodedPath == "/api/library" && it.url.queryParameter("type") == "series" }

    @Test
    fun seriesTurnedOffAreGoneFromHomeTheMenuTheLibraryAndSearch() {
        signedIn(types = listOf("movie"))
        waitForDescription("Oppenheimer", substring = true)
        compose.waitForIdle()
        assertFalse(exists("Dark", substring = true))
        // Home only the movies, and the menu only Movies (Manga and Books stay "Soon").
        tab("Menu").performClick()
        waitForText("Manga")
        assertFalse(exists("TV Series"))
        waitForText("6")
        // The menu's items, like the bottom bar's, are tabs.
        tab("Movies").performClick()
        waitForDescription("Arrival", substring = true)
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        waitForText("Books")
        assertFalse(exists("TV Series"))
        choose("Books")

        tab("Search").performClick()
        waitForText("Search movies")
        // One type left: no choice of type, and the texts name it.
        assertFalse(exists("All"))
        waitForText("Find a movie…")
        compose.onNodeWithContentDescription("Search movies").performTextInput("Ar")
        waitForText("Arrival")
        val searches = fake.requests.filter { it.url.encodedPath.startsWith("/api/search") }
        assertTrue(searches.isNotEmpty() && searches.all { it.url.queryParameter("type") == "all" })
        // A list of a type turned off is never asked for (the server would refuse it).
        assertTrue(seriesLists().isEmpty())
    }

    @Test
    fun theLibraryFallsBackToATypeThatIsOn() {
        runBlocking {
            app.container.session.load()
            app.container.prefs.setLibrarySection(io.github.selfhostery.framepage.data.LibrarySection.SERIES)
        }
        signedIn(types = listOf("movie"))
        tab("Library").performClick()
        waitForDescription("Arrival", substring = true)
        assertTrue(seriesLists().isEmpty())
    }

    @Test
    fun aTitleOfATypeTurnedOffOpensWithoutMine() {
        val anna = signedIn()
        tab("Library").performClick()
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        choose("TV Series")
        waitForDescription("Dark, Watching", substring = true)
        compose.onNodeWithContentDescription("Dark, Watching", substring = true).performClick()
        waitForText("Mine")

        // Turned off on the website; the app learns it when it asks for the account again.
        anna.trackedTypes = listOf("movie")
        val account = app.container.session.state.value.account!!
        runBlocking { app.container.session.updateAccount(account.copy(trackedTypes = listOf("movie"))) }
        waitForText("You don’t track series.")
        assertFalse(exists("Mine"))
        // The page itself still opens: the hero and the seasons are there.
        waitForText("Dark")
        node("Turn them on in Settings → Tracking").performScrollTo().performClick()
        assertTrue(app.browser.opened.last(), app.browser.opened.last().endsWith("/settings/tracking"))
        // A season has no ticks.
        compose.onNodeWithContentDescription("Season 1,", substring = true).performScrollTo().performClick()
        waitForText("Episode name", substring = true)
        assertFalse(exists("Mark season watched"))
        assertTrue(compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Watched: S1 E1")).fetchSemanticsNodes().isEmpty())
    }

    @Test
    fun aMovieOfATypeTurnedOffOpensWithoutMine() {
        signedIn()
        tab("Library").performClick()
        waitForDescription("Arrival", substring = true)
        compose.onNodeWithContentDescription("Arrival", substring = true).performClick()
        waitForText("Mine")
        val account = app.container.session.state.value.account!!
        runBlocking { app.container.session.updateAccount(account.copy(trackedTypes = listOf("series"))) }
        waitForText("You don’t track movies.")
        assertFalse(exists("Mine"))
    }

    @Test
    fun aNewAccountIsAskedWhatToTrackFirst() {
        val anna = signedIn(chosen = false)
        waitForText("What do you want to track?")
        box("Movies").assertIsOn()
        box("TV Series").assertIsOn()
        box("TV Series").performClick()
        box("TV Series").assertIsOff()
        // The last type that is on can't be turned off.
        box("Movies").assertIsNotEnabled()
        waitForText("At least one type stays on.")
        node("Continue").performClick()

        waitForDescription("Oppenheimer", substring = true)
        val patch = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"trackedTypes":["movie"]}""", patch.body!!.utf8())
        assertEquals(listOf("movie"), anna.trackedTypes)
        assertTrue(anna.trackedTypesChosen)
        assertEquals(listOf("movie"), app.container.session.state.value.account!!.trackedTypes)
    }

    @Test
    fun settingsTrackingTurnsATypeOffAndOnAgain() {
        val anna = signedIn()
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("Tracking")
        box("TV Series").performScrollTo().performClick()
        waitFor("series turned off", 5_000) { app.container.session.state.value.account!!.trackedTypes == listOf("movie") }
        assertEquals(listOf("movie"), anna.trackedTypes)
        box("Movies").performScrollTo().assertIsNotEnabled()

        // Home follows: only the movies.
        tab("Home").performClick()
        waitForDescription("Oppenheimer", substring = true)
        waitFor("the series gone from Home", 5_000) {
            compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Dark,", substring = true)).fetchSemanticsNodes().isEmpty()
        }

        tab("Menu").performClick()
        waitForText("Settings").performClick()
        box("TV Series").performScrollTo().performClick()
        waitFor("series turned on", 5_000) { anna.trackedTypes == listOf("movie", "series") }
    }

    @Test
    fun aSaveThatFailsGoesBack() {
        signedIn()
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        fake.meFailsWith = 500
        box("TV Series").performScrollTo().performClick()
        waitForText("The server couldn’t do it.", substring = true)
        box("TV Series").assertIsOn()
        assertEquals(listOf("movie", "series"), app.container.session.state.value.account!!.trackedTypes)
    }
}
