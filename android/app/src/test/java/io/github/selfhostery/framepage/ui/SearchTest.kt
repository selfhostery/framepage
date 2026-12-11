package io.github.selfhostery.framepage.ui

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

/** Search: the catalog, then TMDB; the type switch; adding with a status; opening a title (and its import); the errors. */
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
        waitForText("Search movies and series")
    }

    private fun type(text: String) = compose.onNodeWithContentDescription("Search movies and series").performTextInput(text)

    private fun searches(path: String) = fake.requests.filter { it.url.encodedPath == path }

    @Test
    fun theCatalogFirstThenTmdbBelowIt() {
        openSearch()
        type("Arriv")
        waitForText("In the catalog")
        waitForText("From TMDB")
        waitForText("Arrival Day")
        // Library first, with its status; the catalog's titles are not repeated from TMDB.
        waitForText("Arrival")
        waitForText("Watched")
        assertEquals(1, compose.onAllNodes(androidx.compose.ui.test.hasText("Arrival of the Birds")).fetchSemanticsNodes().size)
        val catalogAt = fake.requests.indexOfLast { it.url.encodedPath == "/api/search" }
        val tmdbAt = fake.requests.indexOfLast { it.url.encodedPath == "/api/search/tmdb" }
        assertTrue(catalogAt < tmdbAt)
        assertEquals("Arriv", searches("/api/search").last().url.queryParameter("q"))
        assertEquals("en", searches("/api/search").last().url.queryParameter("lang"))
    }

    @Test
    fun theTypeSwitchNarrowsTheSearch() {
        openSearch()
        type("Arriv")
        waitForText("Arrival Day")
        choose("Series")
        waitFor("a search of series", 5_000) { searches("/api/search").last().url.queryParameter("type") == "series" }
        waitUntilGone("Arrival Day")
        waitForText("Arrivals")
        assertFalse(exists("Arrival of the Birds"))
        waitFor("a search of TMDB's series", 5_000) { searches("/api/search/tmdb").last().url.queryParameter("type") == "series" }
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
        waitFor("TMDB's answer", 5_000) { searches("/api/search/tmdb").isNotEmpty() }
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
        waitForText("Search movies and series")
        assertFalse(exists("Arrival of the Birds"))
        compose.onNodeWithContentDescription("Search movies and series").performTextReplacement("Day")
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
