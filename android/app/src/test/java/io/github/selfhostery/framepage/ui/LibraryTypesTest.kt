package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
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
 * Library types: a type turned off is gone from the menu, the Library and
 * Home (Search still finds it), and a title of it offers "Add to library" (or,
 * kept from before, shows its entry to read with "Turn series on")
 * instead of Mine; "What will your library hold?" for a new account;
 * Settings → Library with at least one type on.
 */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "w411dp-h891dp")
class LibraryTypesTest : AppTestBase() {
    private fun box(label: String) = compose.onNode(hasText(label) and isToggleable())

    private fun signedIn(types: List<String> = listOf("movie", "series"), chosen: Boolean = true): FakeFramepage.Account {
        val anna = fake.addAccount("anna@example.com")
        anna.libraryTypes = types
        anna.libraryTypesChosen = chosen
        fake.movies += FakeFramepage.sampleMovies()
        FakeFramepage.addSampleSeries(fake)
        launchSignedIn(anna)
        return anna
    }

    private fun seriesLists() = fake.requests.filter { it.url.encodedPath == "/api/library" && it.url.queryParameter("type") == "series" }

    @Test
    fun seriesTurnedOffAreGoneFromHomeTheMenuAndTheLibrary() {
        signedIn(types = listOf("movie"))
        waitForDescription("Oppenheimer", substring = true)
        compose.waitForIdle()
        assertFalse(exists("Dark", substring = true))
        // Home only the movies, and the menu only Movies.
        tab("Menu").performClick()
        waitForText("6")
        assertFalse(exists("TV Series"))
        // The menu's items, like the bottom bar's, are tabs.
        tab("Movies").performClick()
        waitForDescription("Arrival", substring = true)
        compose.onNodeWithContentDescription("Movies, switch the library section").performClick()
        waitForText("Library")
        assertFalse(exists("TV Series"))
        assertFalse(exists("Books"))

        // A list of a type turned off is never asked for (the server would refuse it).
        assertTrue(seriesLists().isEmpty())
    }

    @Test
    fun searchFindsATypeTurnedOffAndKeepsTheTypeSwitch() {
        signedIn(types = listOf("movie"))
        tab("Search").performClick()
        waitForText("Find a movie, series, book or person…")
        // One type on, and still the whole switch.
        waitForText("All")
        waitForText("Movies")
        waitForText("Series")
        waitForText("Books")
        waitForText("Manga")
        waitForText("People")
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Dar")
        waitForText("Dark")
        choose("Series")
        waitFor("a search of series", 5_000) {
            fake.requests.filter { it.url.encodedPath == "/api/search/sections" }.last().url.queryParameter("type") == "series"
        }
        waitForText("Dark")
        assertTrue(seriesLists().isEmpty())
        // No quick Add for a series: its page asks first and turns series on.
        assertTrue(compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Add Dark to library")).fetchSemanticsNodes().isEmpty())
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

    private fun addButton() = compose.onAllNodesWithText("Add to library").onFirst()

    @Test
    fun aSeriesKeptWhileSeriesAreOffShowsItsEntryToReadAndTurnsSeriesOn() {
        val anna = signedIn(types = listOf("movie"))
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Far")
        waitForText("Fargo").performClick()
        // Mine shows the kept entry to read only: no status menu, no "Add to library".
        waitForText("In your library: Paused")
        waitForText("Your rating: 8/10")
        waitForText("Series are turned off in your library.")
        waitForText("Turn series on")
        assertFalse(exists("Add to library"))
        assertTrue(compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Status:", substring = true)).fetchSemanticsNodes().isEmpty())
        // A season has no ticks, and says the same.
        compose.onNodeWithContentDescription("Season 1,", substring = true).performScrollTo().performClick()
        waitForText("Episode name", substring = true)
        assertFalse(exists("Mark season watched"))
        assertTrue(compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Watched: S1 E1")).fetchSemanticsNodes().isEmpty())
        waitForText("Series are turned off in your library.")
        assertFalse(exists("Add to library"))
        compose.onAllNodesWithContentDescription("Back").onLast().performClick()

        // The button turns series on, without a question and without adding: Mine is back with the entry as it was.
        node("Turn series on").performScrollTo().performClick()
        waitFor("series turned on", 5_000) { anna.libraryTypes == listOf("movie", "series") }
        val patch = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"libraryTypes":["movie","series"]}""", patch.body!!.utf8())
        waitForDescription("Status: Paused. Change")
        assertFalse(exists("Add series to your library?"))
        assertTrue(fake.requests.none { it.method == "POST" && it.url.encodedPath == "/api/library" })
    }

    @Test
    fun aMovieOfATypeTurnedOffIsAddedAsPlanToWatchAfterTheQuestion() {
        val anna = signedIn(types = listOf("series"))
        fake.catalog += FakeFramepage.Title("m9", "Arrival of the Birds", 2019)
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Birds")
        waitForText("Arrival of the Birds").performClick()
        waitForText("Add to library")
        assertTrue(compose.onAllNodes(androidx.compose.ui.test.hasContentDescription("Status:", substring = true)).fetchSemanticsNodes().isEmpty())
        // Cancel changes nothing.
        addButton().performScrollTo().performClick()
        waitForText("Add movies to your library?")
        node("Cancel").performClick()
        waitUntilGone("Add movies to your library?")
        assertEquals(listOf("series"), anna.libraryTypes)
        assertTrue(fake.requests.none { it.method == "PATCH" && it.url.encodedPath == "/api/me" })

        addButton().performScrollTo().performClick()
        waitForText("Add movies to your library?")
        waitForText("Your library doesn’t hold movies now. Adding “Arrival of the Birds” turns them on", substring = true)
        node("Add").performClick()
        waitFor("movies turned on", 5_000) { anna.libraryTypes == listOf("movie", "series") }
        val patch = fake.requests.last { it.method == "PATCH" && it.url.encodedPath == "/api/me" }
        assertEquals("""{"libraryTypes":["movie","series"]}""", patch.body!!.utf8())
        waitForText("Mine")
        waitForDescription("Status: Plan to watch. Change")
        val post = fake.requests.last { it.method == "POST" && it.url.encodedPath == "/api/library" }
        assertEquals("""{"id":"m9","status":"planning"}""", post.body!!.utf8())
        assertEquals("planning", fake.movies.first { it.id == "m9" }.status)
        waitForText("“Arrival of the Birds” added to your library", substring = true)
    }

    @Test
    fun aNewAccountIsAskedWhatTheLibraryHoldsFirst() {
        val anna = signedIn(chosen = false)
        waitForText("What will your library hold?")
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
        assertEquals("""{"libraryTypes":["movie"]}""", patch.body!!.utf8())
        assertEquals(listOf("movie"), anna.libraryTypes)
        assertTrue(anna.libraryTypesChosen)
        assertEquals(listOf("movie"), app.container.session.state.value.account!!.libraryTypes)
    }

    @Test
    fun settingsLibraryTurnsATypeOffAndOnAgain() {
        val anna = signedIn()
        tab("Menu").performClick()
        waitForText("Settings").performClick()
        waitForText("Library")
        waitForText("What your library holds")
        waitForText("A type you turn off leaves the menu", substring = true)
        box("TV Series").performScrollTo().performClick()
        waitFor("series turned off", 5_000) { app.container.session.state.value.account!!.libraryTypes == listOf("movie") }
        assertEquals(listOf("movie"), anna.libraryTypes)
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
        waitFor("series turned on", 5_000) { anna.libraryTypes == listOf("movie", "series") }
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
        assertEquals(listOf("movie", "series"), app.container.session.state.value.account!!.libraryTypes)
    }
}
