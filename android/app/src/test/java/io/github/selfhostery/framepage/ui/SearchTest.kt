package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner

/** Search: the top result and the sections; the type switch; people; adding with a status; opening a title (and its import); the errors. */
@RunWith(RobolectricTestRunner::class)
class SearchTest : AppTestBase() {
    private fun openSearch(role: String = "user") {
        val anna = fake.addAccount("anna@example.com", role = role)
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed", rating = 9.0)
        fake.catalog += Title("m9", "Arrival of the Birds", 2019)
        fake.catalog += Title("s1", "Arrivals", 2022, type = "series")
        fake.tmdb += Title("t1", "Arrival Day", 1999)
        launchSignedIn(anna)
        tab("Search").performClick()
        waitForText("Search movies, series, books and people")
    }

    private fun type(text: String) = compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput(text)

    private fun searches(path: String) = fake.requests.filter { it.url.encodedPath == path }

    @Test
    fun theTopResultThenASectionPerType() {
        openSearch()
        type("Arriv")
        // The library's Arrival is the best match: on top; the other movies and the series in their sections.
        waitForText("Top result")
        waitForText("Arrival")
        waitForText("Watched")
        waitForText("Arrival Day")
        waitForText("Arrivals")
        // Every title once, wherever the server found it.
        assertEquals(1, compose.onAllNodes(androidx.compose.ui.test.hasText("Arrival of the Birds")).fetchSemanticsNodes().size)
        val top = compose.onAllNodesWithText("Arrival")[0].fetchSemanticsNode().boundsInRoot.top
        val day = compose.onAllNodesWithText("Arrival Day")[0].fetchSemanticsNode().boundsInRoot.top
        assertTrue(top < day)
        assertEquals("Arriv", searches("/api/search/sections").last().url.queryParameter("q"))
        assertEquals("en", searches("/api/search/sections").last().url.queryParameter("lang"))
        assertEquals("all", searches("/api/search/sections").last().url.queryParameter("type"))
        // A section that shows all it found has no "All movies →".
        assertFalse(exists("All movies →"))
    }

    @Test
    fun theTypeSwitchNarrowsTheSearch() {
        openSearch()
        type("Arriv")
        waitForText("Arrival Day")
        choose("Series")
        waitFor("a search of series", 5_000) { searches("/api/search/sections").last().url.queryParameter("type") == "series" }
        waitUntilGone("Arrival Day")
        waitForText("Arrivals")
        assertFalse(exists("Arrival of the Birds"))
        assertFalse(exists("Top result"))
    }

    @Test
    fun aSectionWithMoreLinksToItsTab() {
        openSearch()
        for (n in 1..6) fake.catalog += Title("m2$n", "Arrow $n", 2000 + n)
        type("Arrow")
        waitForText("All movies →").performClick()
        waitFor("a search of movies", 5_000) { searches("/api/search/sections").last().url.queryParameter("type") == "movie" }
        waitUntilGone("All movies →")
        waitForText("Arrow 2")
        assertFalse(exists("Top result"))
    }

    @Test
    fun aPersonIsFoundByTheirNameAndOpensTheirPage() {
        openSearch()
        fake.people += FakeFramepage.FakePerson("p1", "Amy Adams", knownFor = "Acting")
        fake.personPages["p1"] = FakeFramepage.FakePersonPage("p1", "Amy Adams", knownFor = "Acting", placeOfBirth = "Example City")
        type("Amy Adams")
        waitForText("Top result")
        // What they are known for, then their best known work.
        waitForText("Actor · Amy Adams's best")
        waitForText("Person")
        // (the field holds the name too: the row is found by its second line)
        waitForText("Actor · Amy Adams's best").performClick()
        waitForText("Example City")
        // People: the people only.
        compose.onNodeWithContentDescription("Back").performClick()
        choose("People")
        waitFor("a search of people", 5_000) { searches("/api/search/sections").last().url.queryParameter("type") == "person" }
        waitForText("Amy Adams")
        assertFalse(exists("Top result"))
    }

    @Test
    fun addWithAStatus() {
        openSearch()
        type("Birds")
        waitForDescription("Add Arrival of the Birds to library")
        compose.onNodeWithContentDescription("Add Arrival of the Birds to library").performClick()
        waitForText("Add to library")
        // A movie can't be paused.
        assertFalse(exists("Paused"))
        choose("Watching")
        waitForText("“Arrival of the Birds” added to your library: Watching")
        waitForText("Watching")
        val body = fake.requests.last { it.method == "POST" && it.url.encodedPath == "/api/library" }.body!!.utf8()
        assertEquals("""{"id":"m9","status":"watching"}""", body)
        assertEquals("watching", fake.movies.first { it.id == "m9" }.status)
    }

    @Test
    fun aSeriesIsAddedWithTheStatusesOfSeries() {
        openSearch()
        type("rrivals")
        waitForDescription("Add Arrivals to library")
        compose.onNodeWithContentDescription("Add Arrivals to library").performClick()
        choose("Paused")
        waitForText("“Arrivals” added to your library: Paused")
    }

    @Test
    fun addingATitleOnlyOnTmdbImportsIt() {
        openSearch()
        type("Day")
        waitForText("Arrival Day")
        compose.onNodeWithContentDescription("Add Arrival Day to library").performClick()
        choose("Plan to watch")
        waitForText("“Arrival Day” added to your library: Plan to watch")
        assertNotNull(fake.catalog.firstOrNull { it.id == "t1" })
    }

    @Test
    fun openingATitleOnlyOnTmdbWaitsForItsImport() {
        openSearch()
        fake.importMillis = 1_500
        type("Day")
        waitForText("Arrival Day").performClick()
        waitForText("Getting “Arrival Day” from TMDB…")
        waitForText("Mine", timeoutMs = 10_000)
        waitForText("This movie isn’t in your library.")
        assertNotNull(fake.catalog.firstOrNull { it.id == "t1" })
    }

    @Test
    fun aSeriesOpensItsPage() {
        openSearch()
        type("rrivals")
        waitForText("Arrivals").performClick()
        waitForText("Mine")
        waitForText("This series isn’t in your library.", substring = true)
        compose.onNodeWithContentDescription("Back").performClick()
        waitForText("Arrivals")
    }

    @Test
    fun nothingFound() {
        openSearch()
        type("Zzz")
        waitForText("Nothing found")
    }

    @Test
    fun aServerThatDoesNotAnswerShowsTheErrorWithRetry() {
        openSearch()
        app.serverDown = true
        type("Arriv")
        waitForText("Can’t reach your server")
        app.serverDown = false
        node("Try again").performClick()
        waitForText("Arrival Day")
    }

    @Test
    fun tmdbDownKeepsTheCatalogsResults() {
        openSearch()
        fake.tmdbDown = true
        type("Arriv")
        waitForText("Not everything could be searched right now.", substring = true)
        waitForText("Arrival of the Birds")
    }

    @Test
    fun withoutATmdbKeyTheAdministratorIsTold() {
        openSearch(role = "admin")
        fake.tmdbKey = false
        type("Birds")
        waitForText("Only the catalog is searched", substring = true)
        waitForText("Arrival of the Birds")
    }

    @Test
    fun withoutATmdbKeyAUserIsNotTold() {
        openSearch()
        fake.tmdbKey = false
        type("Birds")
        waitForText("Arrival of the Birds")
        waitFor("the search's answer", 5_000) { searches("/api/search/sections").isNotEmpty() }
        compose.waitForIdle()
        assertFalse(exists("Only the catalog is searched", substring = true))
    }

    @Test
    fun anAddThatFailsSaysNothingChanged() {
        openSearch()
        type("Birds")
        waitForText("Arrival of the Birds")
        app.serverDown = true
        compose.onNodeWithContentDescription("Add Arrival of the Birds to library").performClick()
        choose("Watching")
        waitForText("Nothing was changed.", substring = true)
        assertTrue(fake.movies.none { it.id == "m9" })
    }

    @Test
    fun clearingTheFieldStartsOver() {
        openSearch()
        type("Birds")
        waitForText("Arrival of the Birds")
        compose.onNodeWithContentDescription("Clear the search").performClick()
        waitForText("Search movies, series, books and people")
        assertFalse(exists("Arrival of the Birds"))
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextReplacement("Day")
        waitForText("Arrival Day")
    }

    @Test
    fun aStatusChangedOnTheMoviePageShowsInTheResults() {
        openSearch()
        type("Birds")
        waitForText("Arrival of the Birds").performClick()
        waitForText("This movie isn’t in your library.")
        node("Add to library").performClick()
        choose("Watched")
        waitForDescription("Status: Watched. Change")
        compose.onNodeWithContentDescription("Back").performClick()
        waitForText("Watched")
    }
}
