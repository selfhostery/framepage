package io.github.selfhostery.framepage.ui

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.click
import androidx.compose.ui.test.swipe
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.isNotEnabled
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import io.github.selfhostery.framepage.testing.FakeFramepage
import io.github.selfhostery.framepage.testing.FakeFramepage.FakeSuggestion
import io.github.selfhostery.framepage.testing.FakeFramepage.Title
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import java.util.concurrent.CountDownLatch

/**
 * The movie page: the status (a sheet, removal with Undo), the rating in
 * halves (tap, drag, Clear, the slider of TalkBack), Plex's blocks and
 * suggestions, Open in browser, the errors.
 */
@RunWith(RobolectricTestRunner::class)
@Config(qualifiers = "w411dp-h891dp")
class MovieTest : AppTestBase() {
    private fun patches() = fake.requests.filter { it.method == "PATCH" && it.url.encodedPath == "/api/library/m1" }

    /** Arrival, in the library as Watched and rated 9, opened from Library. */
    private fun openArrival(status: String = "completed", rating: Double? = 9.0) {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, status, rating = rating, addedOrder = 1)
        fake.movies += FakeFramepage.Movie("m2", "Past Lives", 2023, "planning", addedOrder = 2)
        launchInLibrary(anna)
        waitForDescription("Arrival, 2016", substring = true)
        compose.onNodeWithContentDescription("Arrival, 2016", substring = true).performClick()
        waitForText("Mine")
    }

    /** A movie of the catalog that is not in the library, opened from Search. */
    private fun openNotInLibrary() {
        val anna = fake.addAccount("anna@example.com")
        fake.catalog += Title("m1", "Arrival", 2016)
        launchSignedIn(anna)
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Arriv")
        waitForText("Arrival").performClick()
        waitForText("This movie isn’t in your library.")
    }

    private fun stars() = compose.onNodeWithContentDescription("My rating").also { it.performScrollTo() }

    private fun statusButton(label: String) = compose.onNodeWithContentDescription("Status: $label. Change").also { it.performScrollTo() }

    @Test
    fun theHeroAndTheBlocksBelowMine() {
        fake.details["m1"] = FakeFramepage.pageDetails()
        openArrival()
        waitForText("2016 · PG-13 · 1h 56m · Example Director")
        waitForText("Drama")
        waitForDescription("IMDb, 8.8, 2.5M votes")
        waitForDescription("Rotten Tomatoes, 87%, critics")
        waitForText("A short example.")
        waitForText("Example Actor")
        waitForText("Example Character")
        waitForText("Example Pictures")
        waitForText("$47,000,000")
        waitForText("English")
        waitForText("United States")
        waitForText("Added on November 29, 2026", substring = true)
    }

    @Test
    fun theStatusChangesInASheet() {
        openArrival()
        statusButton("Watched").performClick()
        choose("Watching")
        waitForDescription("Status: Watching. Change")
        waitFor("the change", 5_000) { patches().isNotEmpty() }
        assertEquals("""{"status":"watching"}""", patches().last().body!!.utf8())
        assertEquals("watching", fake.movies.first { it.id == "m1" }.status)
    }

    @Test
    fun planToWatchAsksBeforeTheRatingGoes() {
        openArrival()
        statusButton("Watched").performClick()
        choose("Plan to watch")
        waitForText("Remove your rating?")
        node("Remove rating").performClick()
        waitForDescription("Status: Plan to watch. Change")
        waitForText("You can rate it once you’ve watched it.")
        compose.onNodeWithContentDescription("My rating").assert(SemanticsMatcher.keyIsDefined(SemanticsProperties.Disabled))
        assertEquals("planning", fake.movies.first { it.id == "m1" }.status)
        assertNull(fake.movies.first { it.id == "m1" }.rating)
    }

    @Test
    fun removeWithUndo() {
        openArrival()
        statusButton("Watched").performClick()
        waitForText("Remove from library")
        compose.onNode(hasText("Remove from library")).performClick()
        waitForText("This movie isn’t in your library.")
        waitForText("“Arrival” removed from your library")
        assertTrue(fake.movies.none { it.id == "m1" })
        node("Undo").performClick()
        waitForDescription("Status: Watched. Change")
        val restored = fake.movies.first { it.id == "m1" }
        assertEquals("completed", restored.status)
        assertEquals(9.0, restored.rating)
        assertEquals("""{"status":"completed","rating":9.0,"addedAt":"2026-11-29T14:20:07Z"}""", fake.lastRequest("/api/library/m1/restore")!!.body!!.utf8())
    }

    @Test
    fun removeFromTheMenuAndUndoAfterLeavingThePage() {
        openArrival()
        compose.onNodeWithContentDescription("More options").performClick()
        waitForText("Remove from library").performClick()
        waitForText("“Arrival” removed from your library")
        compose.onNodeWithContentDescription("Back").performClick()
        waitForDescription("Past Lives", substring = true)
        node("Undo").performClick()
        waitFor("the movie back in the library", 5_000) { fake.movies.any { it.id == "m1" } }
        waitForDescription("Arrival, 2016", substring = true)
    }

    @Test
    fun aTapSetsHalves() {
        openArrival(rating = null)
        stars().performTouchInput { click(Offset(width * 0.34f, centerY)) }
        waitFor("the rating", 5_000) { patches().isNotEmpty() }
        assertEquals("""{"rating":3.5}""", patches().last().body!!.utf8())
        waitForText("3.5/10")
    }

    @Test
    fun draggingAlongTheRowSavesOnceWhereItStops() {
        openArrival(rating = null)
        stars().performTouchInput { swipe(Offset(width * 0.05f, centerY), Offset(width * 0.74f, centerY), durationMillis = 600) }
        waitFor("the rating", 5_000) { patches().isNotEmpty() }
        compose.waitForIdle()
        assertEquals(1, patches().size)
        assertEquals("""{"rating":7.5}""", patches().last().body!!.utf8())
        waitForText("7.5/10")
        assertEquals(7.5, fake.movies.first { it.id == "m1" }.rating)
    }

    @Test
    fun clearRemovesTheRating() {
        openArrival()
        waitForText("9/10")
        compose.onNodeWithText("Clear").performScrollTo().performClick()
        waitFor("the rating removed", 5_000) { patches().isNotEmpty() }
        assertEquals("""{"rating":null}""", patches().last().body!!.utf8())
        waitForText("–/10")
        assertFalse(exists("Clear"))
    }

    @Test
    fun forTalkBackTheStarsAreASlider() {
        openArrival()
        val rating = stars()
        rating.assert(SemanticsMatcher.expectValue(SemanticsProperties.StateDescription, "9 out of 10"))
        rating.assert(SemanticsMatcher("a range of 0 to 10 in halves") {
            val info = it.config[SemanticsProperties.ProgressBarRangeInfo]
            info.current == 9f && info.range == 0f..10f && info.steps == 19
        })
        rating.performSemanticsAction(SemanticsActions.SetProgress) { it(6.5f) }
        waitFor("the rating", 5_000) { patches().isNotEmpty() }
        assertEquals("""{"rating":6.5}""", patches().last().body!!.utf8())
        waitFor("the new value", 5_000) {
            compose.onAllNodes(SemanticsMatcher.expectValue(SemanticsProperties.StateDescription, "6.5 out of 10")).fetchSemanticsNodes().isNotEmpty()
        }
    }

    @Test
    fun aRatingThatFailsGoesBack() {
        openArrival()
        app.serverDown = true
        stars().performTouchInput { click(Offset(width * 0.34f, centerY)) }
        waitForText("Nothing was changed.", substring = true, timeoutMs = 15_000)
        waitForText("9/10")
        assertEquals(9.0, fake.movies.first { it.id == "m1" }.rating)
    }

    @Test
    fun plexBlocks() {
        fake.details["m1"] = FakeFramepage.plexDetails()
        openArrival()
        waitForDescription("On your server: Example Home. Opens in Plex")
        compose.onNodeWithContentDescription("On your server: Example Home. Opens in Plex").performClick()
        waitFor("Plex opened", 5_000) { app.browser.viewed.isNotEmpty() }
        assertTrue(app.browser.viewed.single().startsWith("https://app.plex.tv/desktop/"))
        waitForDescription("Your rating in Plex: 8 (Example Home)")
        waitForText("In Plex: 42% · stopped at 1:11:00 of 2:49:00")
        waitForText("Watched March 12, 2025 on Example Home · 3 times").performScrollTo().performClick()
        waitForText("January 4, 2023 · Example Cabin")
        waitForText("and 1 earlier play")
    }

    @Test
    fun plexBlocksForAMovieNotInTheList() {
        fake.details["m1"] = FakeFramepage.plexDetails()
        openNotInLibrary()
        waitForDescription("Your rating in Plex: 8 (Example Home)")
        waitForText("In Plex: 42% · stopped at 1:11:00 of 2:49:00")
        waitForText("Watched March 12, 2025 on Example Home · 3 times")
    }

    @Test
    fun acceptASuggestionToAdd() {
        fake.suggestions += FakeSuggestion(12, "m1", "library", status = "completed")
        openNotInLibrary()
        waitForText("You watched it on Example Home. Add it as Watched?")
        node("Accept").performScrollTo().performClick()
        waitForText("Accepted.")
        waitForDescription("Status: Watched. Change")
        assertFalse(exists("You watched it on Example Home. Add it as Watched?"))
        assertEquals("""{"accept":[{"id":12,"version":1}]}""", fake.lastRequest("/api/me/media/suggestions/apply")!!.body!!.utf8())
        assertEquals("completed", fake.movies.first { it.id == "m1" }.status)
    }

    @Test
    fun declineASuggestion() {
        fake.suggestions += FakeSuggestion(13, "m1", "rating", rating = 7.0)
        openArrival()
        waitForText("In Plex you rated it 7, here 9. Update yours?")
        node("No thanks").performScrollTo().performClick()
        waitForText("Declined. It comes back only if something new happens in Plex.")
        waitUntilGone("In Plex you rated it 7, here 9. Update yours?")
        assertEquals("""{"decline":[{"id":13,"version":1}]}""", fake.lastRequest("/api/me/media/suggestions/apply")!!.body!!.utf8())
        assertEquals(9.0, fake.movies.first { it.id == "m1" }.rating)
    }

    @Test
    fun aRatingSuggestionWaitsForAStatusThatAllowsIt() {
        fake.suggestions += FakeSuggestion(13, "m1", "rating", rating = 7.0)
        openArrival(status = "planning", rating = null)
        waitForText("In Plex you rated it 7. Copy?")
        waitForText("A rating needs a status other than Plan to watch.")
        compose.onNodeWithText("Accept").assert(isNotEnabled())
        compose.onNodeWithText("No thanks").assert(isEnabled())
    }

    @Test
    fun openInBrowser() {
        openArrival()
        compose.onNodeWithContentDescription("More options").performClick()
        waitForText("Open in browser").performClick()
        waitFor("the browser", 5_000) { app.browser.opened.isNotEmpty() }
        assertEquals(fake.url.resolve("movies/m1").toString(), app.browser.opened.single())
    }

    @Test
    fun addFromThePage() {
        openNotInLibrary()
        node("Add to library").performClick()
        choose("Plan to watch")
        waitForDescription("Status: Plan to watch. Change")
        waitForText("“Arrival” added to your library: Plan to watch")
        assertEquals("planning", fake.movies.first { it.id == "m1" }.status)
    }

    @Test
    fun aServerThatDoesNotAnswerShowsTheErrorWithRetry() {
        val anna = fake.addAccount("anna@example.com")
        fake.movies += FakeFramepage.Movie("m1", "Arrival", 2016, "completed")
        launchInLibrary(anna)
        waitForDescription("Arrival", substring = true)
        app.serverDown = true
        compose.onNodeWithContentDescription("Arrival", substring = true).performClick()
        waitForText("Can’t reach your server")
        app.serverDown = false
        node("Try again").performClick()
        waitForText("Mine")
    }

    @Test
    fun tmdbDownOnTheFirstOpenSaysSo() {
        val anna = fake.addAccount("anna@example.com")
        fake.tmdb += Title("t1", "Arrival Day", 1999)
        launchSignedIn(anna)
        tab("Search").performClick()
        compose.onNodeWithContentDescription("Search movies, series, books and people").performTextInput("Day")
        waitForText("Arrival Day")
        fake.tmdbDown = true
        node("Arrival Day").performClick()
        waitForText("Movie data can’t be loaded right now.", substring = true)
        fake.tmdbDown = false
        node("Try again").performClick()
        waitForText("Mine")
    }

    @Test
    fun theLibraryFollowsAChangeMadeOnThePage() {
        openArrival()
        statusButton("Watched").performClick()
        choose("Dropped")
        waitForDescription("Status: Dropped. Change")
        compose.onNodeWithContentDescription("Back").performClick()
        waitForDescription("Arrival, 2016, Dropped", substring = true)
    }

    @Test
    fun aChangeAnsweredAfterThePageWasLeftStillReachesTheLibrary() {
        openArrival()
        val answer = CountDownLatch(1)
        fake.libraryChangesHeld = answer
        statusButton("Watched").performClick()
        choose("Dropped")
        // The page shows the change at once; Back comes before the server's answer, and the page is gone.
        waitForDescription("Status: Dropped. Change")
        compose.onNodeWithContentDescription("Back").performClick()
        waitFor("the page left", 5_000) { !exists("Mine") }
        waitForDescription("Arrival, 2016, Watched", substring = true)
        answer.countDown()
        waitForDescription("Arrival, 2016, Dropped", substring = true)
    }
}
