package io.github.selfhostery.framepage.ui

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextInput
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.FakePerson
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeSeries
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The administrator's catalog (Movies, People, TV Series with the TMDB
 * refresh) and the edit of a title's categories on its page: only with the
 * administrator's view on; the actions call the administrator's endpoints.
 */
@RunWith(RobolectricTestRunner::class)
class AdminCatalogTest : AppTestBase() {
    private fun described(text: String) = compose.onNodeWithContentDescription(text)

    private fun admin(adminView: Boolean = true): FakeFramepage.Account =
        fake.addAccount("ada@example.com", role = "admin", name = "Ada").also { it.adminView = adminView }

    private fun openSection(label: String, title: String) {
        tab("Menu").performClick()
        waitForText("Administration")
        described("Catalog: $label").performScrollTo().performClick()
        waitForText(title)
    }

    /**
     * A row of the list, scrolled into view: the list sits under the cards
     * (how the catalog fills up, the TMDB refresh), so its rows are not
     * composed until it is scrolled.
     */
    private fun row(text: String, substring: Boolean = false): androidx.compose.ui.test.SemanticsNodeInteraction {
        val matcher = androidx.compose.ui.test.hasText(text, substring = substring)
        waitFor("row \"$text\"", 5_000) {
            runCatching { compose.onNode(androidx.compose.ui.test.hasScrollToIndexAction()).performScrollToNode(matcher) }.isSuccess
        }
        return compose.onAllNodes(matcher)[0]
    }

    private fun lastCatalogRequest() = fake.requests.lastOrNull { it.url.encodedPath == "/api/admin/catalog" && it.url.queryParameter("limit") != "1" }

    @Test
    fun moviesWithTheSearchAndTheCategories() {
        fake.catalog += listOf(Title("m1", "Arrival", 2016), Title("m2", "Spirited Away", 2001), Title("s1", "Dark", 2017, type = "series"))
        fake.autoCategories["m2"] = listOf("animation", "anime")
        launchSignedIn(admin())
        openSection("Movies", "Catalog · Movies")
        waitForText("How the catalog fills up")
        waitForText("Movies: 2")
        row("Arrival")
        row("Spirited Away")
        assertFalse(exists("Dark"))
        assertEquals("movie", lastCatalogRequest()?.url?.queryParameter("type"))

        // The category filter asks the server.
        compose.onAllNodesWithText("Anime")[0].performScrollTo().performClick()
        waitFor("the category", 5_000) { lastCatalogRequest()?.url?.queryParameter("category") == "anime" }
        waitForText("Movies: 1")
        waitUntilGone("Arrival")

        compose.onAllNodesWithText("All")[0].performScrollTo().performClick()
        waitForText("Movies: 2")
        described("Search the catalog").performTextInput("arr")
        waitFor("the search", 5_000) { lastCatalogRequest()?.url?.queryParameter("q") == "arr" }
        waitForText("Movies: 1")
        waitUntilGone("Spirited Away")
    }

    /** On a narrow phone the filter scrolls sideways; the chosen category is brought into view, also when the screen comes back. */
    @Test
    @Config(qualifiers = "w320dp-h891dp-port")
    fun theChosenCategoryIsInViewOnANarrowPhone() {
        fake.catalog += listOf(Title("m1", "Arrival", 2016), Title("m2", "Free Solo", 2018))
        fake.autoCategories["m2"] = listOf("documentary")
        launchSignedIn(admin())
        openSection("Movies", "Catalog · Movies")
        compose.onAllNodesWithText("Documentary")[0].performScrollTo().performClick()
        waitFor("the category", 5_000) { lastCatalogRequest()?.url?.queryParameter("category") == "documentary" }
        compose.onAllNodesWithText("Documentary")[0].assertIsDisplayed()

        // Open a title and come back: the filter keeps its choice and shows it.
        row("Free Solo").performClick()
        waitFor("the movie page", 5_000) { fake.lastRequest("/api/movies/m2") != null }
        waitForText("Mine")
        compose.onNodeWithContentDescription("Back").performClick()
        waitForText("Catalog · Movies")
        compose.onAllNodesWithText("Documentary")[0].assertIsDisplayed()
    }

    @Test
    fun seriesShowTheirStateAndSize() {
        fake.catalog += listOf(Title("m1", "Arrival", 2016), Title("s1", "Dark", 2017, type = "series"))
        fake.seriesData["s1"] = FakeSeries("s1", "Ended", FakeFramepage.episodes(1, 3))
        launchSignedIn(admin())
        openSection("TV Series", "Catalog · TV Series")
        waitForText("Series: 1")
        row("Dark")
        row("Ended")
        row("2017–2019 · 2 seasons · 16 episodes")
        assertFalse(exists("Arrival"))
        assertEquals("series", lastCatalogRequest()?.url?.queryParameter("type"))
    }

    @Test
    fun aTitleIsRefreshedFromTmdbAndOpensItsPage() {
        fake.catalog += Title("m1", "Arrival", 2016)
        fake.refreshErrors["m1"] = "not_found"
        launchSignedIn(admin())
        openSection("Movies", "Catalog · Movies")
        row("Not found on TMDB", substring = true)
        fake.refreshErrors.clear()
        described("Refresh from TMDB now").performClick()
        waitFor("the refresh", 5_000) { fake.refreshedTitles == listOf("m1") }
        assertEquals("POST", fake.lastRequest("/api/admin/catalog/m1/refresh")?.method)
        waitFor("the new row", 5_000) { !exists("Not found on TMDB", substring = true) }

        row("Arrival").performClick()
        waitFor("the movie page", 5_000) { fake.lastRequest("/api/movies/m1") != null }
        waitForText("Mine")
    }

    @Test
    fun theRefreshPanelRunsARound() {
        fake.catalog += Title("m1", "Arrival", 2016)
        launchSignedIn(admin())
        openSection("Movies", "Catalog · Movies")
        waitForText("Due now: 12 · next 24 hours: 140 · next 7 days: 820")
        waitForText("37 refreshed", substring = true)
        node("Run now").performScrollTo().performClick()
        waitForText("The refresh has started")
        assertEquals(1, fake.refreshRuns)
        // Asked again while the round runs.
        waitForText("Refreshing…", timeoutMs = 10_000)
        fake.refreshRunning = false
    }

    @Test
    fun withoutAKeyMoviesArePausedButBooksAreRefreshed() {
        fake.refreshKeySet = false
        launchSignedIn(admin())
        openSection("Movies", "Catalog · Movies")
        waitForText("Movies and series are paused: there is no TMDB key.", substring = true)
        // Books need no key, so a round can still be started and the last one shows.
        waitForText("37 refreshed", substring = true)
        compose.onNode(androidx.compose.ui.test.hasText("Run now") and androidx.compose.ui.test.hasClickAction()).assertIsEnabled()
        node("Server settings →").performScrollTo().performClick()
        waitForText("Sign-in protection")
        assertEquals(0, fake.refreshRuns)
    }

    @Test
    fun peopleOpenTheirPageInTheApp() {
        fake.people += listOf(FakePerson("p1", "Example Actor", pageLoaded = true, movies = 2), FakePerson("p2", "Example Director", knownFor = "Directing"))
        fake.tmdbPersonPages["p2"] = FakeFramepage.FakePersonPage("p2", "Example Director", knownFor = "Directing", placeOfBirth = "Example City")
        launchSignedIn(admin())
        openSection("People", "Catalog · People")
        waitForText("2 people · pages loaded for 1")
        row("2 movies in the catalog")
        row("page loaded")
        row("only from credits")
        row("Directing")
        described("Search people").performTextInput("direct")
        waitFor("the search", 5_000) { fake.lastRequest("/api/admin/people")?.url?.queryParameter("q") == "direct" }
        waitUntilGone("Example Actor")
        row("Example Director").performClick()
        // Only from credits so far: its page is imported on this first open.
        waitForText("Example City")
        assertEquals(200, fake.statuses[fake.requests.indexOfLast { it.url.encodedPath == "/api/people/p2" }])
        assertTrue(app.browser.opened.isEmpty())
    }

    @Test
    fun anAdministratorEditsTheCategoriesOfATitle() {
        fake.catalog += Title("m1", "Arrival", 2016)
        launchSignedIn(admin())
        openSection("Movies", "Catalog · Movies")
        row("Arrival").performClick()
        waitForText("Edit categories").performClick()
        waitForText("Set automatically from the genres and the original language.")
        node("Japanese animation").performClick()
        node("Save").performClick()
        waitForText("Categories saved")
        assertEquals("PUT", fake.lastRequest("/api/admin/catalog/m1/categories")?.method)
        assertEquals(listOf("live_action", "anime"), fake.titleCategories["m1"])
        waitForText("Categories set by hand")
        waitForText("Anime")

        // Unticking every category can't be saved.
        node("Edit categories").performClick()
        waitForText("Set by hand: updates from TMDB keep them.")
        node("Filmed with actors").performClick()
        node("Japanese animation").performClick()
        waitForText("Choose at least one category.")
        node("Back to automatic").performClick()
        waitForText("Categories are set automatically again")
        assertEquals("DELETE", fake.lastRequest("/api/admin/catalog/m1/categories")?.method)
        waitUntilGone("Categories set by hand")
        assertFalse(exists("Anime"))
    }

    @Test
    fun aSeriesPageHasTheEditToo() {
        FakeFramepage.addSampleSeries(fake)
        launchSignedIn(admin())
        openSection("TV Series", "Catalog · TV Series")
        row("Dark").performClick()
        waitForText("Edit categories").performClick()
        node("Drawn, stop-motion or computer animated").performClick()
        node("Save").performClick()
        waitForText("Categories saved")
        assertEquals(listOf("live_action", "animation"), fake.titleCategories["s1"])
    }

    @Test
    fun aUserOrTheViewOffHasNoEdit() {
        fake.catalog += Title("m1", "Arrival", 2016)
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed")
        val a = admin(adminView = false)
        launchSignedIn(a)
        tab("Library").performClick()
        waitForDescription("Arrival, 2016", substring = true)
        compose.onNodeWithContentDescription("Arrival, 2016", substring = true).performClick()
        waitForText("Mine")
        compose.waitForIdle()
        assertFalse(exists("Edit categories"))
        assertTrue(fake.requests.none { it.url.encodedPath.startsWith("/api/admin/") })
    }
}
